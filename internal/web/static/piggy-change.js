'use strict';
// How the piggy goes from one size to another, and what each size is like under a hand. Loaded after its bones, its size
// and its coming apart, and before what keeps every pose from jumping.
{
  const { BITS, line, oval, hull } = PiggyArt;
  const { GRAVITY, clamp, smooth, easeOut, set } = Piggy;
  const TAU = Math.PI * 2;
  const NS = 'http://www.w3.org/2000/svg';
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const mix = (from, to, u) => from + (to - from) * u;
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));
  const part = (u, a, b) => clamp((u - a) / (b - a), 0, 1);

  // Its sizes, from starving to its fattest: a change is from one to the next.
  const STAGES = [-1, -0.5, 0, 0.6, 1];
  // A note for each rib, the left flank's from the top, then the right one's.
  const TONES = ['#ff7fa5', '#ff9d5c', '#ffd166', '#8fdcae', '#7fd3ff', '#c3a6ff'];
  const RIBS = [
    'M-20-17Q-15.500-15-11-15.700', 'M-19.200-13.300Q-14.500-11.200-10.100-12', 'M-17.500-9.700Q-13.300-8-9.300-8.700',
    'M20-17Q15.500-15 11-15.700', 'M19.200-13.300Q14.500-11.200 10.100-12', 'M17.500-9.700Q13.300-8 9.300-8.700',
  ];
  const BUTTON = `${oval(0, 0.5, 4.7, 4.7, '#a8690c')}${oval(0, 0, 4.5, 4.5, '#ffd166')}${oval(0, 0, 3.200, 3.200, '#f4b93a')}${oval(-1.1, 0, 0.7, 0.8, '#7a4a2a')}${oval(1.1, 0, 0.7, 0.8, '#7a4a2a')}${line('M-2.900-2.100Q-1.700-3.500.3-3.600', 0.9, '#fffbe8')}`;
  const STRAP = `${line('M-8 0Q0-2.500 8 0', 4.2, '#5b3218')}${line('M-8 0Q0-2.500 8 0', 3, '#8a5530')}`;
  const said = (text) => `<text text-anchor="middle" font-size="12" fill="#fff">${text}</text>`;

  const group = (into, art = '') => {
    const g = document.createElementNS(NS, 'g');
    g.innerHTML = art;
    into.append(g);
    return g;
  };

  // Where its outline runs, all the way round, with its belly where that has swung to.
  const STEPS = 18;
  function outline(build, x, down) {
    const [, , uw, uy, tw, top, , , , , w, y, lw, ly, bw, low] = hull(build).d.match(/-?[\d.]+/g).map(Number);
    const [ww, wy] = [w, y + down * 0.4];
    const [wide, bottom] = [lw + down * 0.7, ly + down * 0.5];
    const curves = [
      [[-ww + x * 0.3, wy], [-Math.abs(uw), uy], [-Math.abs(tw), top], [0, top]],
      [[0, top], [Math.abs(tw), top], [Math.abs(uw), uy], [ww + x * 0.3, wy]],
      [[ww + x * 0.3, wy], [wide + x, bottom], [bw + x, low], [x * 0.6, low]],
      [[x * 0.6, low], [-bw + x * 0.2, low], [-wide + x, bottom], [-ww + x * 0.3, wy]],
    ];
    return curves.flatMap(([a, b, c, d]) => Array.from({ length: STEPS }, (_, i) => {
      const t = i / STEPS;
      const s = 1 - t;
      return [0, 1].map((k) => s * s * s * a[k] + 3 * s * s * t * b[k] + 3 * s * t * t * c[k] + t * t * t * d[k]);
    }));
  }

  const Before = Piggy;
  window.Piggy = class ChangePiggy extends Before {
    constructor(box) {
      super(box);
      const { squash, chins, hull: own } = this.parts;
      const { id } = this.svg.dataset;
      const inside = document.createElementNS(NS, 'g');
      inside.setAttribute('clip-path', `url(#${id}w)`);
      chins[0].parentNode.after(inside);
      this.rings_ = group(inside, `${line('', 2.2, '#fff', 'opacity="0"')}${line('', 1.6, '#c9446f', 'opacity="0"')}`);
      this.band_ = group(inside, `${line('', 6.2, '#5b3218')}${line('', 4.8, '#8a5530')}${line('', 0.7, '#e0b070', 'stroke-dasharray="1.500 2"')}`);
      this.buckle_ = group(squash[0], BUTTON);
      this.tongue_ = group(squash[0], `${line('', 4.6, '#5b3218')}${line('', 3.200, '#8a5530')}`);
      const bones = this.bones.own.parts;
      this.bars_ = group(bones.squash[0], RIBS.map((d, i) => `<g>${line(d, 4.4, '#3d1630')}${line(d, 3, TONES[i])}</g>`).join(''));
      this.coin_ = group(bones.squash[0], BITS.COIN);
      // Both under its face, and over what it is made of.
      bones.ribs[0].parentNode.after(this.bars_);
      bones.slot[0].before(this.coin_);
      for (const el of [this.rings_, this.band_, this.buckle_, this.tongue_, this.bars_, this.coin_]) el.style.display = 'none';
      Object.assign(this, {
        ready_: true, bent: new Set(), lumps: [], waves: [], struck: [], bars: 0, barsUntil: -1, touch: null, thanks: -1,
        // the belt: how much of it is round the belly, how far it is drawn in, and how long its end is
        belt: { on: 0, to: 0, y: -13, pinch: { x: 0, v: 0 }, pull: 0 },
        leaning: { x: 0, v: 0 }, leans: 0, skin: null, swelling: false, rush: false, leg_: null, stays: -1, pump: 0,
      });
      own.length && this.paint();
    }

    // ---- its outline: a wave across it, a bump going down it, and a belt drawn in

    get bends() {
      return this.lumps.length > 0 || this.waves.length > 0 || Math.abs(this.belt.pinch.x) > 0.004;
    }

    paintBuild() {
      super.paintBuild();
      if (!this.ready_) return;
      const { hull: drawn } = this.parts;
      if (!this.bends) {
        if (!this.bent.delete(drawn)) return;
        for (const el of drawn) set(el, 'd', hull(this.shaped).d);
        this.slid = '';
        super.paintBuild();
        return;
      }
      this.bent.add(drawn);
      const { pinch, y: at } = this.belt;
      const points = outline(this.shaped, this.bony ? 0 : this.Q.x, this.bony ? 0 : this.R.x);
      const d = points.map(([x, y]) => {
        for (const { u, big = 1 } of this.lumps) x += Math.sign(x) * Math.min(1, Math.abs(x) / 9) * 4.4 * big * swell(u, 0.22) * Math.exp(-(((y - this.sinks(u)) / 5.6) ** 2));
        x *= 1 - pinch.x * Math.exp(-(((y - at) / 5.5) ** 2));
        const far = Math.hypot(x, y + 21) || 1;
        for (const wave of this.waves) {
          const by = this.ripples(wave, Math.hypot(x - wave.x, y - wave.y));
          x += (x / far) * by;
          y += ((y + 21) / far) * by;
        }
        return `${n(x)} ${n(Math.min(y, 0))}`;
      });
      for (const el of drawn) set(el, 'd', `M${d.join('L')}Z`);
    }

    // How high a bump is, from the slot down into the belly.
    sinks(u) {
      return mix(-37 + this.crest, -9, smooth(u));
    }

    // How far a wave lifts what is that far from where it was poked.
    ripples({ t, much }, far) {
      return much * Math.sin(far * 0.34 - t * 24) * clamp((t * 150 - far) / 16, 0, 1) * Math.exp(-t * 3.1) * Math.exp(-far / 70);
    }

    ripple(x, y, much = 3.2 * this.fat) {
      if (much < 0.6) return;
      this.waves = [...this.waves.slice(-2), { x: clamp(x, -this.wide, this.wide), y: clamp(y, -40, -3), t: 0, much }];
      this.wake();
    }

    swallow(done, big) {
      if (!this.ready_) return;
      this.lumps.push({ u: 0, done, big });
      this.wake();
    }

    // ---- a step of time

    springs() {
      const all = super.springs();
      if (!this.ready_) return all;
      // About to go off, it is blown up tight.
      if (this.pump) all[4][1] = this.pump;
      all.push([this.belt.pinch, this.belt.pull * 0.3, 190, 15, 0.004], [this.leaning, this.leans, 90, 15, 0.05]);
      return all;
    }

    settle(dt) {
      let moves = false;
      if (this.ready_) {
        const { belt } = this;
        moves = this.lumps.length > 0 || this.waves.length > 0 || this.bars > 0 || belt.on !== belt.to || !!this.leg_;
        for (const lump of this.lumps) lump.u += dt / 0.55;
        const down = this.lumps.filter((lump) => lump.u >= 1);
        this.lumps = this.lumps.filter((lump) => lump.u < 1);
        for (const lump of down) {
          this.R.v += 34;
          this.S.v += 1.3;
          lump.done?.();
        }
        for (const wave of this.waves) wave.t += dt;
        this.waves = this.waves.filter((wave) => wave.t < 1.15);
        belt.on += clamp(belt.to - belt.on, -dt * 5, dt * 5);
        this.bars = clamp(this.bars + (this.t < this.barsUntil ? dt * 14 : -dt * 4), 0, 1);
        for (const hit of this.struck) hit.t += dt;
        this.struck = this.struck.filter((hit) => hit.t < 0.6);
        if (this.leg_) this.legFlies(dt);
      }
      const settled = super.settle(dt);
      if (this.ready_ && !this.busy) this.leans = 0;
      return settled || moves;
    }

    tick(dt) {
      // Its filling was cut short: the rest of it comes in one go.
      if (this.rush) {
        this.flesh = Math.min(1, this.flesh + dt * 4.5);
        if (this.flesh >= 1) Object.assign(this, { rush: false, reviving: false, flesh: 1 });
        this.wake();
      }
      super.tick(dt);
      if (this.skin) {
        this.skinFlies(dt);
        this.moved = true;
      }
    }

    now(...acts) {
      this.lets();
      super.now(...acts);
      this.resizing = acts.some((act) => act.resizes);
      return this;
    }

    seize(...acts) {
      this.lets();
      super.seize(...acts);
      this.resizing = acts.some((act) => act.resizes);
      return this;
    }

    // An act that failed leaves nothing on it either.
    drop() {
      this.lets();
      super.drop();
    }

    // A change of size that is over, or is not to be, leaves it to the figures again.
    releases() {
      if (this.resizing) Object.assign(this, { resizing: false, asked: undefined, goal_: undefined });
    }

    // A hand, or news, has cut in. Nothing of what was under way is taken back at once: it comes to its own end by itself.
    lets() {
      if (!this.ready_) return;
      if (this.swelling) this.pops();
      else if (this.skin) this.skin.hurry = true;
      else if (this.filling && this.reviving) Object.assign(this, { filling: false, rush: true, sent: 1 });
      if (this.goal_ !== undefined) Object.assign(this, { asked: this.goal_, goal_: undefined });
      this.releases();
      if (this.belt.on > 0.3) this.unbelt();
      Object.assign(this.belt, { to: 0, pull: 0 });
      Object.assign(this, { leans: 0, leg_: null });
    }

    hold() {
      this.skin?.svg.remove();
      const { goal_ } = this;
      Object.assign(this, { skin: null, swelling: false, pump: 0, rush: false, lumps: [], waves: [], struck: [], bars: 0, barsUntil: -1, leg_: null, leans: 0 });
      if (this.belt) Object.assign(this.belt, { on: 0, to: 0, pull: 0 });
      super.hold();
      if (goal_ !== undefined) Object.assign(this, { asked: goal_, goal_: undefined });
      this.releases();
    }

    // ---- drawing what is new

    paint() {
      if (!this.ready_) return super.paint();
      const { pose } = this;
      const { roll, sway } = pose;
      pose.roll += this.leaning.x;
      pose.sway += this.leaning.x * 0.28;
      super.paint();
      Object.assign(pose, { roll, sway });
      this.paintBelt();
      this.paintRings();
      this.paintBars();
    }

    paintBelt() {
      const { on, y, pull } = this.belt;
      const shown = on > 0.01 && !this.bony;
      for (const el of [this.band_, this.buckle_]) el.style.display = shown ? '' : 'none';
      this.tongue_.style.display = shown && on > 0.95 ? '' : 'none';
      if (!shown) return;
      const { wide } = this;
      const front = this.T.x * 6;
      // It goes round from its left to its right.
      const to = mix(-wide - 6, wide + 6, smooth(on));
      const sag = (x) => y + 7.6 * (1 - (x / (wide + 6)) ** 2);
      const d = `M${n(-wide - 6)} ${n(y)}${Array.from({ length: 12 }, (_, i) => mix(-wide - 6, to, (i + 1) / 12)).map((x) => `L${n(x)} ${n(sag(x))}`).join('')}`;
      for (const el of this.band_.children) set(el, 'd', d);
      set(this.buckle_, 'transform', `translate(${n(front * 0.6)} ${n(y + 7.2)}) scale(${n(smooth(part(on, 0.5, 1)))})`);
      // Its end, held out to the side and pulled at.
      const edge = wide * (1 - 0.8 * this.belt.pinch.x) - 1;
      const long = pull > 0 ? 7 + 13 * pull : 6;
      const end = `M${n(edge)} ${n(sag(edge) + 0.5)}Q${n(edge + long * 0.5)} ${n(sag(edge) + (pull > 0.4 ? 0 : 3))} ${n(edge + long)} ${n(sag(edge) + (pull > 0 ? -2 * pull : 7))}`;
      for (const el of this.tongue_.children) set(el, 'd', end);
    }

    paintRings() {
      const wave = this.waves.at(-1);
      const shown = !!wave && !this.bony;
      this.rings_.style.display = shown ? '' : 'none';
      if (!shown) return;
      [...this.rings_.children].forEach((el, i) => {
        const r = Math.max(0.1, wave.t * 62 - i * 5);
        set(el, 'd', `M${n(wave.x - r)} ${n(wave.y)}a${n(r)} ${n(r * 0.82)} 0 1 0 ${n(2 * r)} 0a${n(r)} ${n(r * 0.82)} 0 1 0 ${n(-2 * r)} 0`);
        set(el, 'opacity', n(clamp(1 - wave.t * 1.7, 0, 1) * (i ? 0.5 : 0.75)));
      });
    }

    paintBars() {
      const shown = this.bony && this.bars > 0.01;
      this.bars_.style.display = shown ? '' : 'none';
      if (shown) {
        set(this.bars_, 'opacity', n(this.bars));
        [...this.bars_.children].forEach((el, i) => {
          const hit = this.struck.findLast((one) => one.i === i);
          const side = i < 3 ? -1 : 1;
          const out = hit ? Math.exp(-hit.t * 6) : 0;
          set(el, 'transform', `translate(${n(side * out * (4 + Math.sin(hit ? hit.t * 90 : 0) * 1.6))} ${n(hit ? Math.sin(hit.t * 75) * 1.1 * out : 0)}) scale(${n(1 + out * 0.12)})`);
        });
      }
      const lump = this.bony && !this.leg_ && this.lumps.find((one) => one.u < 1);
      this.coin_.style.display = lump ? '' : 'none';
      if (lump) set(this.coin_, 'transform', `translate(0 ${n(this.sinks(lump.u))}) scale(${n(0.95 * swell(lump.u, 0.08))})`);
    }

    // ---- becoming a skeleton: a balloon let go

    // What was left is gone: a gulp of air, tighter and tighter, and its skin slips off and is away.
    wane() {
      const fills = {
        d: 0.85,
        raw: true,
        on: () => {
          Object.assign(this, { swelling: true, filling: true, reviving: true, face: 'wow', lookAt: [0, 3] });
        },
        f: (u) => {
          this.pump = mix(this.shaped < 0 ? this.shaped : 0, 0.95, smooth(Math.min(1, u * 1.1)));
          this.face = u > 0.45 ? 'squint' : 'wow';
          this.pose.sq = 0.1 * smooth(u) + Math.sin(u * 60) * 0.012 * u;
          this.pose.shake = Math.sin(u * 95) * 1.5 * u * u;
          this.pose.flush = 0.45 * u * u;
          this.pose.ears = 16 * u;
          this.pose.legs = [[-3 * u, 0, 12 * u], [3 * u, 0, -12 * u], [-3 * u, 0, 8 * u], [3 * u, 0, -8 * u]];
          this.W.v += Math.sin(u * 70) * 60 * u;
        },
      };
      const watches = {
        d: 600,
        raw: true,
        on: () => {
          this.pops();
          this.face = 'wow';
        },
        f: () => {
          this.stares();
          if (!this.skin) this.act.act.d = this.act.t - 1e-6;
        },
      };
      // It stands there, and only then does it think of looking at itself.
      const itself = this.act_(0.75, 'open', (u) => {
        this.pose.nod = 3 * swell(u, 0.3);
        this.pose.roll = 7 * swell(u, 0.3);
        this.lookAt = [-1.5, 4];
      });
      return [this.wait(0.2, 'worry', [0, 3]), fills, watches, this.wait(0.5, 'worry'), itself, ...this.chatter()];
    }

    stares() {
      const { skin } = this;
      if (!skin) return;
      const [dx, dy] = [skin.x - skin.home[0] - this.x, skin.y - skin.home[1] + 25];
      const far = Math.hypot(dx, dy) || 1;
      const near = Math.min(1, far / 45);
      this.lookAt = [(dx / far) * 3.8 * near, (dy / far) * 4 * near];
      this.head = clamp(dx / 70, -0.8, 0.8);
      this.pose.nod = clamp(dy / 60, -2.6, 0);
      // Each time it comes close, it ducks.
      this.pose.sq = -0.13 * clamp(1 - far / 70, 0, 1) * Math.min(1, skin.t * 2);
    }

    // The knot has slipped.
    pops() {
      const { app } = window.budget;
      const outer = app.getBoundingClientRect();
      const own = this.box.parentNode.host?.getBoundingClientRect() || this.box.getBoundingClientRect();
      const home = [own.left - outer.left, own.top - outer.top];
      const svg = document.createElementNS(NS, 'svg');
      svg.setAttribute('class', 'petskin');
      svg.setAttribute('aria-hidden', 'true');
      const air = group(svg);
      const body = group(svg);
      const copy = this.svg.cloneNode(true);
      copy.querySelectorAll('[data-p=shadow], [data-p=aura], [data-p=fx], [data-p=orbit], [data-p=sweat], [data-p=z], [data-p=butterfly], [data-p=paws]').forEach((el) => el.remove());
      // It is having the time of its life.
      copy.querySelectorAll('[data-f]').forEach((el) => (el.style.display = el.dataset.f === 'squint' ? '' : 'none'));
      copy.querySelectorAll('[data-m]').forEach((el) => (el.style.display = el.dataset.m === 'open' ? '' : 'none'));
      copy.querySelectorAll('[clip-path*=lvl]').forEach((el) => el.removeAttribute('clip-path'));
      copy.querySelectorAll('[style*=pointer-events]').forEach((el) => (el.style.pointerEvents = 'none'));
      // The copy stands about the middle of the figure, wherever that was drawn.
      const inner = group(body);
      inner.setAttribute('transform', 'translate(0 21)');
      while (copy.firstChild) inner.append(copy.firstChild);
      // The open neck of it, where the air comes out.
      group(body, `<path d="M-3 17C-2 21-5 24-6.500 27Q0 30 6.500 27C5 24 2 21 3 17Z" fill="#e2668f"/>${oval(0, 27.2, 5.6, 1.9, '#a93860')}${oval(0, 27.4, 3.8, 1.100, '#5f1631')}`);
      app.append(svg);
      const [x, y] = [home[0] + this.x, home[1] - this.h - 21];
      // Round the coloured part, in from the edges, and round again closer.
      const hero = app.querySelector('.hero').getBoundingClientRect();
      const [wide, high] = [outer.width, hero.bottom - Math.max(outer.top, hero.top)];
      const flip = x > wide / 2;
      const way = [[0.62, 0.52], [0.88, 0.36], [0.9, 0.15], [0.66, 0.1], [0.36, 0.2], [0.12, 0.33], [0.13, 0.52], [0.36, 0.55], [0.66, 0.42], [0.72, 0.27], [0.55, 0.2], [0.44, 0.31], [0.55, 0.4], [0.62, 0.34]];
      const points = [[x, y + 20], [x, y], ...way.map(([a, b]) => [(flip ? 1 - a : a) * wide, b * high])];
      points.push(points.at(-1));
      this.skin = { svg, body, air, puffs: [], t: 0, x, y, points, home, next: 0, turn: 0 };
      Object.assign(this, { swelling: false, filling: false, reviving: false, pump: 0, flesh: 0, sent: 0 });
      this.wear('bare');
      // What was round is gone with it: the bones were thin all along.
      Object.assign(this.B, { x: -1, v: 0 });
      this.S.x = 0.2;
      this.S.v = -6;
      this.EV.v -= 420;
      this.knocks?.(60);
      this.puff(3, -4);
      this.skinFlies(0);
    }

    skinFlies(dt) {
      const { skin } = this;
      const LONG = 2.5;
      skin.t += dt * (skin.hurry ? 3 : 1);
      const u = skin.t / LONG;
      if (u >= 1) {
        // The last of its air.
        this.skin = null;
        skin.body.remove();
        const pop = group(skin.svg, BITS.pop);
        pop.setAttribute('transform', `translate(${n(skin.x)} ${n(skin.y)}) scale(1.300)`);
        setTimeout(() => skin.svg.remove(), 170);
        return;
      }
      // In spurts, as the air comes.
      const along = clamp(u + 0.022 * Math.sin(u * TAU * 5), 0, 0.9999) * (skin.points.length - 3);
      const i = Math.floor(along);
      const q = along - i;
      const [a, b, c, d] = skin.points.slice(i, i + 4);
      const at = [0, 1].map((k) => 0.5 * (2 * b[k] + (c[k] - a[k]) * q + (2 * a[k] - 5 * b[k] + 4 * c[k] - d[k]) * q * q + (3 * b[k] - a[k] - 3 * c[k] + d[k]) * q * q * q));
      const wob = Math.sin(skin.t * 34) * 5 * (1 - u);
      const [vx, vy] = [at[0] - skin.x, at[1] - skin.y];
      if (dt && Math.hypot(vx, vy) > 0.3) {
        const to = (Math.atan2(vy, vx) * 180) / Math.PI + 90;
        const by = ((((to - skin.turn + 180) % 360) + 360) % 360) - 180;
        skin.turn += by * Math.min(1, dt * 16);
      }
      Object.assign(skin, { x: at[0], y: at[1] });
      const size = mix(1.06, 0.14, u ** 0.85) * (skin.hurry ? Math.max(0.2, 1 - (u - 0.3) * 0.6) : 1);
      const flaps = Math.sin(skin.t * 58) * 0.11;
      set(skin.body, 'transform', `translate(${n(at[0])} ${n(at[1])}) rotate(${n(skin.turn + wob)}) scale(${n(size * (1 + flaps) * (1 - 0.22 * u))} ${n(size * (1 - flaps) * (1 + 0.12 * u))})`);
      const back = ((skin.turn + 90) * Math.PI) / 180;
      while (skin.next < skin.t) {
        skin.next += 0.045;
        const el = group(skin.air, oval(0, 0, 4, 3.6, '#fff', 'opacity=".55"'));
        skin.puffs.push({ el, x: at[0] + Math.cos(back) * 27 * size, y: at[1] + Math.sin(back) * 27 * size, vx: Math.cos(back) * 60, vy: Math.sin(back) * 60, t: 0, size });
      }
      for (const puff of skin.puffs) {
        puff.t += dt;
        puff.x += puff.vx * dt;
        puff.y += puff.vy * dt;
        const v = Math.min(1, puff.t / 0.38);
        set(puff.el, 'transform', `translate(${n(puff.x)} ${n(puff.y)}) scale(${n((0.5 + 1.1 * v) * (0.35 + puff.size))})`);
        set(puff.el, 'opacity', n(1 - v));
        if (v >= 1) puff.el.remove();
      }
      skin.puffs = skin.puffs.filter((puff) => puff.t < 0.38);
    }

    // ---- new money: the coins blow it up again

    // feed(i, landed) sends the i-th coin on its way, and calls landed as it drops into the slot. The first one falls
    // straight through it; from then on it holds on to them.
    revive(count, feed) {
      let settled = 0;
      let over = false;
      const alive = () => !over && this.filling;
      const down = () => {
        if (!alive()) return;
        settled++;
        this.sent = settled / count;
        this.S.v += 3.4;
        this.EV.v -= 170;
        const y = -4 - this.sent * 34;
        for (const side of [-1, 1]) this.bit(BITS.sparkle, { x: side * 18, y, vx: side * 36, vy: -24, life: 0.5, vr: 160, s0: 1.2, s1: 0.2 });
      };
      const swallows = () => {
        if (!alive()) return;
        this.S.x = -0.12;
        this.EV.v += 150;
        this.face = 'chew';
        this.swallow(down, 1 + this.flesh * 0.4);
      };
      const through = () => {
        if (!alive()) return;
        this.S.x = -0.1;
        this.swallow(() => {
          if (!alive()) return;
          this.face = 'wow';
          this.lookAt = [2, 4];
          this.knocks?.(35);
          this.coin(3, -5, 34, -70, { bounce: 0.55, rest: -4, home: 0.72, life: 4, done: swallows });
        });
      };
      const starts = this.do(() => Object.assign(this, { filling: true, reviving: true, sent: 0, rush: false }));
      const throws = Array.from({ length: count - 1 }, (_, i) => [
        this.do(() => {
          this.face = 'star';
          this.lookAt = [-1, -4];
          feed(i + 1, swallows);
        }),
        this.wait(0.3),
      ]).flat();
      const fills = {
        d: 6,
        raw: true,
        f: () => {
          const { flesh } = this;
          this.pose.shake = Math.sin(this.t * 62) * 0.7 * flesh;
          this.pose.ears = -12 * flesh;
          if (flesh >= 1) this.act.act.d = this.act.t - 1e-6;
        },
      };
      const whole = this.do(() => {
        over = true;
        Object.assign(this, { flesh: 1, filling: false, reviving: false });
        this.rest();
        this.face = 'happy';
        this.S.x = 0.24;
        this.S.v = 0;
        this.burst(BITS.sparkle, 9, 120, { y: -24, life: 0.7, s0: 1.6 });
        this.bit('<circle r="5" fill="none" stroke="#fff" stroke-width=".35"/>', { y: -22, life: 0.5, s0: 2, s1: 13 });
      });
      return [
        starts,
        this.wait(0.15, 'wow', [-1, -4]),
        this.do(() => feed(0, through)),
        this.wait(1.35),
        ...throws,
        fills,
        whole,
        this.do(() => this.confetti()),
        ...this.leap(0, 42, 0, 1),
        this.do(() => {
          this.face = 'love';
          this.heart(-15);
          this.heart(15);
        }),
        this.wait(0.7),
        this.plain(),
      ];
    }

    // ---- from one size to the next

    // The next one from here, thinner or fatter, or nothing where there is none.
    next_(way) {
      const { build } = this;
      return way < 0 ? STAGES.findLast((at) => at < build - 0.05) : STAGES.find((at) => at > build + 0.05);
    }

    thins() {
      const to = this.next_(-1);
      if (to === undefined) return [];
      return to < -0.9 ? this.countsRibs(to) : this.tightens(to);
    }

    fattens() {
      const to = this.next_(1);
      if (to === undefined) return [];
      return to < -0.3 ? this.plumps(to) : this.bursts(to);
    }

    // The acts of a change from one size to another, after which it goes by the figures again.
    resizes(from, to) {
      this.asked = from;
      const acts = to < from ? (to < -0.9 ? this.countsRibs(to) : this.tightens(to)) : to < -0.3 ? this.plumps(to) : this.bursts(to);
      const ends = this.do(() => Object.assign(this, { resizing: false, asked: undefined }));
      ends.resizes = true;
      return [...acts, ends];
    }

    // What it has become is seen only where the act shows it; cut short, it is that at once.
    from_(to) {
      const from = this.build;
      this.goal_ = to;
      this.asked = from;
      return (u) => {
        this.asked = mix(from, to, u);
        if (u >= 1) this.goal_ = undefined;
      };
    }

    // The belt goes in, two holes.
    tightens(to) {
      let set;
      const { belt } = this;
      const puts = this.act_(0.26, 'worry', () => {}, () => {
        set = this.from_(to);
        Object.assign(belt, { to: 1, y: this.shaped > 0.3 ? -12.5 : -13.5 });
        this.lookAt = [0, 4];
      });
      const pulls = (d, from, much) => ({
        ...this.act_(d, 'squint', (u) => {
          const a = Math.sin(Math.PI * Math.min(1, u * 1.1) * 0.5);
          belt.pull = u >= 1 ? 0.15 : a * much;
          this.pose.legs = [[-3 * a, 0, 8 * a], [9 * a + Math.sin(u * 60) * 0.8, -6 * a, -58 * a], [-3 * a, 0], [2 * a, 0]];
          this.pose.roll = 9 * a * much;
          this.pose.shake = Math.sin(u * 80) * 1.1 * a * much;
          this.pose.flush = 0.5 * a * much;
          this.pose.sq = 0.08 * a * much;
          set(mix(from, from + 0.5, smooth(u)));
        }),
        raw: true,
      });
      const clicks = this.do(() => {
        belt.pull = 0;
        this.S.v += 2;
        this.sparkle(0, -5);
      });
      const off = this.do(() => (belt.to = 0));
      return [puts, pulls(0.45, 0, 0.75), this.wait(0.1, 'wow'), pulls(0.6, 0.5, 1.15), clicks, this.wait(0.55, null, [0, 4]), off, this.wait(0.25), this.plain()];
    }

    // Nothing left to pull in: it counts its ribs, and comes to three.
    countsRibs(to) {
      let set;
      let told = 0;
      const f = (u) => {
        set(smooth(Math.min(1, u * 1.5)));
        const a = swell(u, 0.12);
        const at = Math.min(2, Math.floor(u * 3));
        const tap = Math.abs(Math.sin(u * 3 * Math.PI));
        this.pose.legs = [[0, 0], [(7 - tap * 2.5) * a, (-10 + at * 3) * a, (-88 + tap * 20) * a], [0, 0], [0, 0]];
        this.pose.roll = -8 * a;
        this.pose.nod = 1.6 * a;
        this.lookAt = [3.4 * a, (1 + at) * a];
        for (; told < 3 && u > (told + 0.45) / 3; told++) {
          this.bit(said(told + 1), { x: 27, y: -20 + told * 3, vx: 9, vy: -26, life: 0.85, pop: true, s0: 0.7, s1: 1.15 });
          this.S.v -= 1.1;
        }
      };
      const counting = { ...this.act_(1.6, 'open', f, () => {
        set = this.from_(to);
        told = 0;
      }), raw: true };
      return [counting, this.wait(0.35, 'wow', [0, 0]), ...this.sigh()];
    }

    // The first of it that sticks to its ribs.
    plumps(to) {
      let set;
      const f = (u) => {
        set(smooth(Math.min(1, u * 1.4)));
        this.pose.sq = 0.12 * swell(u, 0.3);
        this.pose.nod = -2 * swell(u, 0.3);
      };
      return [{ ...this.act_(0.8, 'happy', f, () => {
        set = this.from_(to);
        this.swallow();
      }), raw: true }, ...this.wiggle(0.6), this.plain()];
    }

    // The belt is not what it was: tighter, tighter, and the button is off. It goes up, and it comes down.
    bursts(to) {
      let set;
      const { belt } = this;
      const holds = this.act_(0.24, 'bliss', () => {}, () => {
        set = this.from_(to);
        Object.assign(belt, { to: 1, y: this.shaped > 0.3 ? -12 : -13.5, pull: 0.12 });
      });
      const strains = { ...this.act_(0.75, 'squint', (u) => {
        set(0.75 * smooth(u));
        belt.pull = 0.12 + 0.95 * u;
        this.pose.shake = Math.sin(u * 85) * 1.3 * u;
        this.pose.sq = 0.09 * u;
        this.pose.flush = 0.45 * u;
        this.pose.ears = 14 * u;
      }), raw: true };
      const off = this.do(() => {
        set(1);
        Object.assign(belt, { on: 0, to: 0, pull: 0 });
        belt.pinch.v = -3;
        this.face = 'wow';
        this.lookAt = [0, -4];
        const y = -4 - this.stilts;
        this.bit(BITS.pop, { y, life: 0.2, s0: 1.4, s1: 2.6 });
        for (const side of [-1, 1]) this.bit(STRAP, { x: side * 15, y, vx: side * 95, vy: -120, g: 900, life: 0.7, vr: side * 520, hold: false });
        // Up past its nose, and down on its head.
        const [vy, g] = [-430, 1000];
        const top = -40 + this.crest;
        const time = (-vy + Math.sqrt(vy * vy + 2 * g * (top - y))) / g;
        this.bit(BUTTON, { x: 0, y, vx: 2, vy, g, life: time, flip: 15, hold: true, s0: 1.25, s1: 1.25, done: () => this.act && this.bonk?.() });
        this.S.x = -0.2;
        this.R.v += 120;
        this.ripple(0, -5, 3.4);
        // As hard as it has grown: the ground gives under it, and the balance hops.
        const fell = 24 + 30 * Math.max(0, to);
        if (this.fat) this.trod?.(this.fat * (2.5 + Math.min(4.5, fell * 0.05)), 480);
        this.quake?.(fell);
      });
      this.bonk = () => {
        this.bonk = null;
        this.S.x = -0.15;
        this.face = 'squint';
        this.EV.v += 160;
        this.burst(BITS.star, 4, 70, { y: -46, life: 0.4, s0: 0.7 });
        this.bit(BUTTON, { x: 4, y: -44, vx: 46, vy: -120, g: 900, life: 0.6, flip: 11, s0: 1.2, s1: 1.2 });
      };
      return [holds, strains, off, this.wait(1), this.do(() => (this.bonk = null)), this.wait(0.35, 'squint', [0, 0]), this.wait(0.6, 'bliss'), this.plain()];
    }

    // Cut short with its belt on, that drops to the ground.
    unbelt() {
      this.belt.on = 0;
      if (this.bony) return;
      for (const side of [-1, 1]) this.bit(STRAP, { x: side * 9, y: -5, vx: side * 30, vy: -20, g: 700, life: 0.45, vr: side * 90 });
      this.bonk = null;
    }

    // ---- under a hand

    // Pushed in where it is touched, at once: a wave goes over a fat one, a rib sounds, a starving one leans to the finger.
    poke(dx = 0, y = -20) {
      super.poke(dx, y);
      if (this.bony) {
        if (this.ribAt(dx, y) !== null) this.strikes(this.ribAt(dx, y));
      } else if (this.fat > 0.3) {
        this.ripple(dx, y);
        this.Q.v += clamp(-dx, -14, 14) * 7 * this.fat;
      } else if (this.thin > 0.4) this.leaning.v += clamp(dx, -10, 10) * 7;
    }

    // What a tap of it brings at this size, or nothing where that is as it has always been. part: what was touched; streak:
    // how many taps in quick succession; flick: the way it was flicked, if it was.
    answersTo(part, at, streak, flick) {
      if (this.bony) {
        if (flick) return this.skullSpins(flick, 3.5);
        if (part === 'ear' || part === 'slot') return this.skullSpins(at[0] < 0 ? 1 : -1, 2.5);
        if (at && this.ribAt(...at) !== null) return this.listens(streak);
        return null;
      }
      if (streak > 5) return null;
      if (this.thin > 0.4 && this.t < this.thanks) return this.hugs(at);
      if (this.fat > 0.4 && part === 'side') {
        this.pokes = (this.pokes || 0) + 1;
        // Every third time, a trick of its own as ever.
        return this.pokes % 3 || streak > 1 ? this.laughs(streak) : null;
      }
      return null;
    }

    // All of it laughs.
    laughs(streak = 1) {
      const d = 0.75 + Math.min(3, streak) * 0.12;
      return [this.act_(d, 'giggle', (u) => {
        const a = swell(u, 0.25);
        this.pose.sq = Math.sin(u * d * 36) * 0.045 * a;
        this.pose.roll = Math.sin(u * d * 11) * 4 * a;
        this.pose.nod = -1.5 * a;
        this.pose.legs = [[(5 + Math.sin(u * 30)) * a, -5 * a, 26 * a], [(-5 - Math.sin(u * 30)) * a, -5 * a, -26 * a], [0, 0], [0, 0]];
      }), this.wait(0.3, 'happy'), this.plain()];
    }

    // ---- fat: thrown, and on its back

    thrown(vx, vy, how) {
      if (this.bony || this.fat + this.thin < 0.3) return super.thrown(vx, vy, how);
      return this.fat ? this.drops(vx, vy, how) : this.drifts(vx, vy, how);
    }

    // The same start as any throw, with a way of its own from there.
    flies(vx, vy, how, step) {
      const [act] = super.thrown(vx, vy, how);
      delete act.drifts;
      let before = 0;
      const { on } = act;
      act.raw = true;
      act.on = () => {
        on();
        before = 0;
      };
      act.f = () => {
        if (this.act?.act !== act) return;
        const { t } = this.act;
        let dt = clamp(t - before, 0, 0.05);
        before = t;
        for (let done = null; dt > 0; dt -= 0.012) {
          done = step(Math.min(dt, 0.012));
          if (!done) continue;
          act.d = t - 1e-6;
          this.rest();
          this.next(...done);
          return;
        }
      };
      return [act];
    }

    // It does not go far, and comes down like a ball: under the same gravity as all else, but it takes a while to be done.
    drops(vx, vy, { walls, floor, hit, then }) {
      const { fat } = this;
      const threw = Math.hypot(vx, vy) > 420;
      vx *= 1 - 0.66 * fat;
      vy *= vy > 0 ? 1 - 0.55 * fat : 1;
      // However hard the hand, that much piggy goes no further.
      vx = clamp(vx, -mix(1400, 150, fat), mix(1400, 150, fat));
      vy = Math.min(vy, mix(1800, 390, fat));
      let turn = clamp(vx * 0.9, -420, 420) || 0;
      let [hits, to] = [0, null];
      const gives = 0.4 + 0.29 * fat;
      return this.flies(vx, vy, { walls, floor, hit, then }, (dt) => {
        const { pose } = this;
        const was = this.h;
        vy -= GRAVITY * dt;
        this.x += vx * dt;
        this.h += vy * dt;
        if (this.x < walls[0] || this.x > walls[1]) {
          const side = this.x < walls[0] ? -1 : 1;
          this.x = clamp(this.x, ...walls);
          if (Math.abs(vx) > 60) {
            this.S.x = 0.16;
            this.ripple(side * 28, -20);
            this.bit(BITS.ring, { x: side * 26, y: -21, life: 0.3, s0: 0.6, s1: 2.8 });
          }
          vx *= -0.45;
          turn *= -0.5;
        }
        // Dropped, it rights itself; thrown, it goes on to its back, and that is that.
        if (to === null) {
          pose.spin += turn * dt;
          if (vy < 0 && !threw) to = Math.round(pose.spin / 360) * 360;
        } else pose.spin += (to - pose.spin) * Math.min(1, dt * 9);
        const kick = Math.sin(this.t * 13) * 2;
        pose.sq = clamp(Math.abs(vy) / 7000, 0, 0.1);
        pose.legs = [[-3, -1 + kick, 20], [3, -1 - kick, -20], [-3, -1 - kick, 14], [3, -1 + kick, -14]];
        const ground = vy < 0 ? floor(this.x, this.h, was) : null;
        if (ground === null) return null;
        this.h = this.under = ground;
        const fell = (vy * vy) / (2 * GRAVITY);
        hit?.(fell);
        this.quake?.(fell);
        this.land(Math.min(40, fell));
        this.S.x = -clamp(0.12 + fell * 0.0028, 0.12, 0.34);
        this.ripple(0, to === 180 ? -38 : -2, clamp(fell / 22, 0.8, 3.6));
        this.face = 'squint';
        if (threw && to === null) to = vx < 0 ? -180 : 180;
        hits++;
        if (fell > 3.5 && hits < 7) {
          vy *= -gives;
          vx *= 0.62;
          this.face = hits > 1 ? 'giggle' : 'wow';
          return null;
        }
        const goes = this.do(() => this.next(...then(0)));
        if (Math.abs(to || 0) !== 180) return [this.wait(0.4, 'happy'), this.plain(), goes];
        return [...this.onItsBack(to), goes];
      });
    }

    // On its back with its legs in the air. It rocks, and gives up, and looks at whoever is there. A hand helps it: it takes
    // it up as it does any time. Left alone for long, it gets round after all.
    onItsBack(over) {
      const ROUND = 3.1; // seconds of trying and of waiting
      const d = ROUND * (this.onBalance?.() ? 1 : 4) - 0.9;
      const ground = this.under;
      let steam = 0;
      const lies = {
        d,
        raw: true,
        on: () => (this.h = ground + 2.6),
        f: (u) => {
          const t = u * d;
          const q = (t % ROUND) / ROUND;
          const tries = swell(part(q, 0, 0.55), 0.16);
          const waits = part(q, 0.6, 0.66) * (1 - part(q, 0.95, 1));
          const quick = Math.sin(t * 25);
          this.pose.spin = over + Math.sin(t * 7.4) * 15 * tries * (0.6 + 0.4 * part(q, 0, 0.5));
          this.pose.ears = 58;
          this.pose.legs = [[0, 0, quick * 24 * tries], [0, 0, -quick * 24 * tries], [0, 0, -quick * 20 * tries], [0, 0, quick * 20 * tries]].map((leg, i) => [
            leg[0], -Math.abs(leg[2]) * 0.09 + 1.5 * waits, leg[2] + (i % 2 ? -1 : 1) * 16 * waits + (i === 1 ? Math.sin(t * 19) * 9 * waits : 0),
          ]);
          this.pose.flush = 0.4 * tries;
          this.face = waits > 0.5 ? 'plead' : 'squint';
          this.lookAt = waits > 0.5 ? [0, 0] : [0, 3];
          this.Q.v += Math.cos(t * 7.4) * 5 * tries;
          if (t > steam * ROUND + ROUND * 0.6) {
            steam++;
            for (const side of [-1, 1]) this.bit(BITS.steam, { x: side * 9, y: -6, vx: side * 30, vy: -14, life: 0.6, s0: 0.3, s1: 1.2 });
          }
        },
      };
      const rolls = { ...this.act_(0.62, 'squint', (u) => {
        // A swing back first, for the push.
        this.pose.spin = mix(over, 0, smooth(u)) + Math.sign(over) * 16 * Math.sin(Math.PI * Math.min(1, u * 2.2));
        this.pose.ears = 58 * (1 - u);
        this.h = ground + (u >= 1 ? 0 : 2.6 * (1 - u) + 7 * Math.sin(Math.PI * u));
        if (u >= 1) this.land(12);
      }), raw: true };
      return [lies, rolls, ...(this.pant?.(0.6) || []), this.wait(0.3, 'happy'), this.plain()];
    }

    // Taken up from its back, it is turned the right way up in the hand, and not all at once.
    dangle(hand, taken) {
      const acts = super.dangle(hand, taken);
      const { on, f } = acts[0];
      let [from, since] = [0, 0];
      acts[0].on = () => {
        const { spin } = this.pose;
        on();
        from = Math.cos((spin * Math.PI) / 180) < 0 ? ((((spin + 180) % 360) + 360) % 360) - 180 || 180 : 0;
        since = this.t;
        this.pose.spin = from;
      };
      acts[0].f = (u) => {
        f(u);
        if (from) this.pose.spin = from * (1 - smooth(Math.min(1, (this.t - since) / 0.42)));
      };
      return acts;
    }

    // ---- starving: thrown, fed and stroked

    // A feather: the air has more to say than its weight. From side to side, and set down without a sound.
    drifts(vx, vy, { walls, floor, hit, then }) {
      const { thin } = this;
      let phase = vx < 0 ? Math.PI : 0;
      let to = null;
      // The air stops it before it is out of sight.
      vy = Math.min(vy, mix(2200, 560, thin));
      return this.flies(vx, vy, { walls, floor, hit, then }, (dt) => {
        const { pose } = this;
        const was = this.h;
        vx -= vx * (1.2 + 1.6 * thin) * dt;
        vy -= GRAVITY * 0.8 * dt;
        // As fast as it ever falls.
        const most = 380 - 235 * thin;
        if (vy < -most) vy += (-most - vy) * Math.min(1, dt * 9);
        const falls = smooth(part(-vy, 0, most * 0.8));
        phase += dt * 3.7 * (0.3 + 0.7 * falls);
        const swing = Math.cos(phase);
        this.x = clamp(this.x + (vx + swing * 118 * falls * thin) * dt, ...walls);
        // Slowest where it turns.
        this.h += vy * dt * (1 - falls * (0.5 - 0.62 * swing * swing) * thin);
        to ??= Math.round(pose.spin / 360) * 360;
        const lean = to + swing * 30 * falls * thin;
        pose.spin += (lean - pose.spin) * Math.min(1, dt * 7);
        const limp = Math.sin(phase + 0.8) * 16 * falls;
        pose.legs = [[-1, 1.500, limp + 8], [1, 1.500, limp - 8], [-1, 1, limp * 0.8 + 6], [1, 1, limp * 0.8 - 6]];
        pose.ears = -20 * falls;
        this.face = falls > 0.6 ? 'plead' : 'wow';
        this.lookAt = [swing * 3, 2];
        const ground = vy < 0 ? floor(this.x, this.h, was) : null;
        if (ground === null) return null;
        this.h = this.under = ground;
        hit?.(2);
        this.S.x = -0.09;
        this.dust(-1);
        this.dust(1);
        const wobbles = this.act_(0.55, 'worry', (u) => {
          this.pose.roll = Math.sin(u * 15) * 8 * (1 - u);
          this.pose.legs = [[-2 * (1 - u), 0, 9 * (1 - u)], [2 * (1 - u), 0, -9 * (1 - u)], [0, 0], [0, 0]];
        });
        return [this.act_(0.14, 'worry', (u) => (this.pose.spin = (lean - to) * (1 - smooth(u)))), wobbles, this.plain(), this.do(() => this.next(...then(0)))];
      });
    }

    // To something to eat: starving, it finds a run it did not know it had.
    rushes(x) {
      if (this.bony || this.thin < 0.4) return this.go(x);
      const { hurry } = this;
      this.hurry = true;
      const way = this.go(x);
      this.hurry = hurry;
      return [this.do(() => (this.hurry = true)), ...way.slice(0, 1), this.do(() => (this.hurry = hurry))];
    }

    // Starving, it does not chew: down it goes, whole.
    munch(what = 'acorn') {
      if (this.bony || this.thin < 0.4) return super.munch(what);
      let crumbs = 0;
      const dives = this.act_(0.42, 'yawn', (u) => {
        Object.assign(this.pose, { prop: u < 0.72 ? what : '', open: 1.15 - 0.35 * u, drop: -7 * (1 - smooth(Math.min(1, u * 1.8))) });
        this.pose.nod = 4 * swell(u, 0.3);
        this.pose.sq = -0.17 * swell(u, 0.3);
        this.pose.shake = Math.sin(u * 70) * 1.8 * swell(u, 0.2);
        for (; crumbs < 7 && u > crumbs * 0.12; crumbs++) this.bit(BITS.crumb, { x: (crumbs % 2 ? 1 : -1) * 5, y: -9, vx: (crumbs % 2 ? 1 : -1) * (40 + crumbs * 12), vy: -90 - crumbs * 8, g: 460, life: 0.6 });
      }, () => (crumbs = 0));
      const gone = this.do(() => {
        this.face = 'wow';
        this.S.x = 0.13;
        this.swallow(() => (this.meal = Math.min(1.2, this.meal + 0.24)), 1.45);
      });
      const licks = this.act_(0.5, 'blep', (u) => (this.pose.roll = 6 * swell(u)));
      // Where did that come from? It holds out its arms to it.
      const asks = this.act_(1.3, 'plead', (u) => {
        const a = swell(u, 0.18);
        const [dx = 0] = this.touch || [];
        const side = clamp(dx / 40, -1, 1);
        this.leans = side * 7 * a;
        this.pose.sq = 0.07 * a;
        this.pose.legs = [[-1.5 * a, -13 * a, (150 + Math.sin(u * 26) * 10) * a], [1.5 * a, -13 * a, (-150 + Math.sin(u * 26) * 10) * a], [0, 0], [0, 0]];
        this.lookAt = [side * 3, -4];
      }, () => (this.thanks = this.t + 9));
      return [dives, gone, this.wait(0.5, 'wow', [0, 2]), licks, asks, this.plain()];
    }

    // Both arms about the finger that fed it, and its cheek against it.
    hugs(at) {
      const [x = 8, y = -20] = at || [];
      const fx = clamp(x, -13, 13);
      const fy = clamp(y, -30, -14);
      let hearts = 0;
      const holds = this.act_(1.9, 'bliss', (u) => {
        const a = swell(u, 0.11);
        const tight = 1 + Math.sin(u * 22) * 0.12;
        const base = 6.8;
        this.pose.legs = [
          [(fx - 11 * tight + base) * a, (fy + 4) * a, 48 * a],
          [(fx + 11 * tight - base) * a, (fy + 4) * a, -48 * a],
          [-1 * a, 0], [1 * a, 0],
        ];
        this.leans = Math.sign(fx || 1) * (5 + Math.sin(u * 9) * 3) * a;
        this.pose.sq = (0.04 + Math.sin(u * 22) * 0.02) * a;
        this.pose.ears = 18 * a;
        for (; hearts < 3 && u > 0.18 + hearts * 0.22; hearts++) this.heart([-13, 12, 0][hearts], -42);
      }, () => {
        hearts = 0;
        this.thanks = this.t + 4;
      });
      return [{ ...holds, raw: true }, this.do(() => (this.leans = 0)), this.wait(0.5, 'happy', [Math.sign(fx) * 2, -3]), this.plain()];
    }

    // Stroked, a starving one leans against the hand with all it has, which is not much.
    love() {
      if (this.bony || this.thin < 0.4) return super.love();
      let heart = false;
      const f = (u) => {
        const [x = 10] = this.touch || [];
        const side = clamp(x / 9, -1, 1);
        this.leans = u > 0.86 ? 0 : side * 15;
        this.pose.sq = 0.05 * swell(u, 0.2);
        this.pose.nod = -1.8 * swell(u, 0.2);
        this.pose.ears = 24 * swell(u, 0.2);
        // On the tips of the hooves on the far side.
        const up = Math.max(0, side) * swell(u, 0.2);
        const down = Math.max(0, -side) * swell(u, 0.2);
        this.pose.legs = [[0, -3 * up, -10 * up], [0, -3 * down, 10 * down], [0, -2 * up], [0, -2 * down]];
        if (!heart && u > 0.45) {
          heart = true;
          this.heart(side * 12);
        }
      };
      return [{ ...this.act_(1.7, 'bliss', f, () => (heart = false)), raw: true }, this.wait(0.3, 'happy', [0, 0]), this.do(() => (this.face = null))];
    }

    // ---- a skeleton: its ribs, its skull and its legs

    // Which rib is under a point, or null.
    ribAt(x, y) {
      if (!this.bony || Math.abs(x) < 8 || Math.abs(x) > 23) return null;
      const down = y + this.stilts;
      if (down < -24 || down > -6) return null;
      return (x < 0 ? 0 : 3) + clamp(Math.round((down + 16.500) / 3.7), 0, 2);
    }

    // Struck, it swings out in its own colour, and the note goes up.
    strikes(i) {
      this.barsUntil = this.t + 1.5;
      this.bars = Math.max(this.bars, 0.6);
      this.struck.push({ i, t: 0 });
      const side = i < 3 ? -1 : 1;
      const art = (i % 2 ? BITS.note : BITS.notes).replaceAll('#ffe08a', TONES[i]).replaceAll('#fff', TONES[i]);
      this.bit(art, { x: side * 24, y: -20 + (i % 3) * 3, vx: side * (16 + (i % 3) * 9), vy: -52 + (i % 3) * 8, life: 1, s0: 0.6, s1: 1.35, r: side * -8, vr: side * 26, pop: true });
      this.leaning.v += side * -34;
      this.EV.v -= 90;
      this.wake();
    }

    // A finger drawn along them plays them one after the other.
    strums(x, y) {
      const i = this.ribAt(x, y);
      if (i !== null && i !== this.strummed) this.strikes(i);
      this.strummed = i;
    }

    // It has always wanted to be played. The longer the tune, the more it is taken by it.
    listens(streak = 1) {
      const much = Math.min(1, 0.4 + streak * 0.12);
      return [this.act_(1, streak > 3 ? 'star' : 'happy', (u) => {
        const a = swell(u, 0.2) * much;
        this.pose.nod = Math.abs(Math.sin(u * 13)) * -2.2 * a;
        this.pose.legs = [[0, Math.min(0, Math.sin(u * 13)) * 4 * a], [0, Math.min(0, -Math.sin(u * 13)) * 4 * a], [0, 0], [0, 0]];
      }), this.wait(0.35, 'bliss'), this.plain()];
    }

    // Its skull goes round like a top while the legs stand and wait, and stops the wrong way round.
    skullSpins(dir, turns) {
      const whole = Math.floor(turns) + 0.5;
      const d = 0.65 + whole * 0.28;
      const stays = () => (this.stays = this.t + 0.3);
      const spins = { ...this.act_(d, 'dizzy', (u) => {
        stays();
        const goes = 1 - (1 - u) ** 2.2;
        this.pose.yaw = dir * TAU * whole * goes;
        this.up = u >= 1 ? 0 : 7 * swell(u, 0.12) + Math.sin(u * 30) * 0.6;
        this.pose.roll = Math.sin(u * 17) * 7 * u * (1 - u) * 3;
        this.pose.ears = -26 * (1 - u);
      }, () => {
        this.bit(BITS.pop, { x: dir * -16, y: -34, life: 0.22, s0: 1.1, s1: 2.4 });
        this.clicks?.([0, -8]);
      }), raw: true };
      const wrong = { d: 0.62, raw: true, on: () => {
        this.up = 0;
        this.S.x = -0.1;
      }, f: (u) => {
        stays();
        this.pose.yaw = dir * Math.PI;
        // One hoof taps: well?
        this.pose.legs = [[0, 0], [0, u > 0.25 ? -3.5 * Math.abs(Math.sin(u * 19)) : 0], [0, 0], [0, 0]];
      } };
      const rights = { ...this.act_(0.24, 'squint', (u) => {
        stays();
        this.pose.yaw = dir * mix(Math.PI, TAU, smooth(u));
        this.up = u >= 1 ? 0 : 3 * Math.sin(Math.PI * u);
      }), raw: true };
      const back = this.do(() => {
        this.clicks?.([0, -8]);
        this.knocks?.(40);
      });
      const reels = this.act_(0.9, 'dizzy', (u) => {
        const a = 1 - u;
        this.pose.stars = swell(u, 0.2);
        this.pose.roll = Math.sin(u * 11) * 7 * a;
      });
      return [spins, wrong, rights, back, reels, this.wait(0.3, 'happy'), this.plain()];
    }

    paintLegs(plump) {
      if (!this.ready_ || !(this.t < this.stays)) return super.paintLegs(plump);
      const { yaw } = this.pose;
      this.pose.yaw = 0;
      super.paintLegs(plump);
      this.pose.yaw = yaw;
    }

    // A leg comes off in the hand. grasp gives where that is: across, and above the ground.
    pluck(name, grasp) {
      if (!this.bony || !this.range) return false;
      const piece = this.pieces[name];
      const [x, y, r] = this.belongs(name);
      this.now(this.wait(0.2, 'wow'), this.hopsAfter(name), this.do(() => {
        this.clicks([0, -4]);
        this.knocks(40);
      }), this.wait(0.45, 'bliss', [0, 0]), ...this.shakeOff());
      const at = this.x + x;
      this.leg_ = { name, grasp, x: at, h: this.h - y, r, vx: 0, vh: 0, vr: 0, t: 0, late: 0 };
      Object.assign(piece, { off: true, v: null, at: [x, y, r] });
      this.bit(BITS.pop, { x, y: y - 3, life: 0.2, s0: 0.8, s1: 1.7 });
      this.S.x = -0.08;
      this.paint();
      return true;
    }

    // Let go of, it falls and bounces along the bar.
    unhand(vx, vh) {
      if (this.leg_) Object.assign(this.leg_, { grasp: null, vx: clamp(vx, -420, 420), vh: clamp(vh, -500, 480), vr: clamp(vx, -400, 400) * 2 + 120 });
    }

    legFlies(dt) {
      const leg = this.leg_;
      const piece = this.pieces[leg.name];
      if (!piece.off || piece.v) return void (this.leg_ = null);
      leg.t += dt;
      if (leg.grasp) {
        const [x, h] = leg.grasp();
        // Held by its hoof, it trails behind the finger.
        const k = Math.min(1, dt * 26);
        const [ox, oh] = [leg.x, leg.h];
        leg.x += (x - leg.x) * k;
        leg.h += (Math.max(2, h + 3) - leg.h) * k;
        [leg.vx, leg.vh] = [(leg.x - ox) / Math.max(dt, 0.001), (leg.h - oh) / Math.max(dt, 0.001)];
        leg.r += (clamp(leg.vx * 0.12, -65, 65) + Math.sin(leg.t * 9) * 9 - leg.r) * Math.min(1, dt * 10);
      } else {
        const [near, far] = this.range;
        leg.vh -= GRAVITY * 0.7 * dt;
        leg.x += leg.vx * dt;
        leg.h += leg.vh * dt;
        leg.r += leg.vr * dt;
        if (leg.x < near - 10 || leg.x > far + 10) {
          leg.x = clamp(leg.x, near - 10, far + 10);
          leg.vx *= -0.6;
        }
        if (leg.h < 2.5) {
          leg.h = 2.5;
          leg.vh = leg.vh < -70 ? -leg.vh * 0.5 : 0;
          leg.vx *= 0.7;
          leg.vr *= 0.55;
          // It comes to rest lying down.
          if (!leg.vh) {
            const flat = Math.round((leg.r - 90) / 180) * 180 + 90;
            leg.vx = leg.vr = 0;
            leg.r += (flat - leg.r) * Math.min(1, dt * 12);
          }
        }
      }
      // Drawn from the ground it stands on, however high it hops.
      piece.at = [leg.x - this.x, this.h - leg.h, leg.r];
    }

    // On three legs, hop by hop, wherever its leg is taken; and what it can reach, it takes back.
    hopsAfter(name) {
      const side = name === 'fl' ? -1 : 1;
      let hop = null;
      let rest = 0.05;
      let act;
      let before = 0;
      const ends = () => {
        this.h = 0;
        this.leg_ = null;
        this.under = 0;
        const piece = this.pieces[name];
        piece.v = [0, 0, 0, 0];
        act.d = this.act.t - 1e-6;
        this.rest();
        this.S.x = -0.1;
      };
      const f = () => {
        const { t } = this.act;
        const dt = clamp(t - before, 0, 0.05);
        before = t;
        const leg = this.leg_;
        if (!leg) return ends();
        const [near, far] = this.range;
        const lies = !leg.grasp && leg.h < 4;
        const off = clamp(leg.x, near, far) - this.x;
        const [dx, dy] = [leg.x - this.x, leg.h - this.h - 20];
        const away = Math.hypot(dx, dy) || 1;
        this.lookAt = [(dx / away) * 3.6, (-dy / away) * 4];
        this.face = lies ? 'star' : leg.grasp && t > 2.5 ? 'plead' : 'wow';
        // One leg short, it lists to that side.
        this.pose.roll = side * 8 + (hop ? hop.dx * 0.12 : 0);
        if (hop) {
          hop.t += dt;
          const u = Math.min(1, hop.t / hop.d);
          this.x = clamp(hop.x + hop.dx * smooth(u) * 0.35 + hop.dx * u * 0.65, near, far);
          this.h = 4 * hop.high * u * (1 - u);
          const a = Math.sin(Math.PI * u);
          this.pose.legs = [[-2 * a, -2 * a, 14 * a], [2 * a, -2 * a, -14 * a], [-3 * a, -2 * a, 12 * a], [3 * a, -2 * a, -12 * a]];
          if (hop.high > 20) {
            // Both of what it has left up there.
            const reach = this.pose.legs[side < 0 ? 1 : 0];
            Object.assign(reach, [0, -15 * a, (side < 0 ? -150 : 150) * a]);
          }
          const caught = Math.abs(dx) < 20 && Math.abs(leg.h - this.h - 22) < 24;
          if (leg.grasp && t > 1.3 && caught && u > 0.3) {
            leg.late += dt;
            if (leg.late > 0.03) return ends();
          }
          if (u < 1) return;
          this.h = 0;
          hop = null;
          rest = 0.07;
          this.S.x = -0.13;
          this.S.v = 0;
          this.knocks(24);
          this.dust(side);
          return;
        }
        rest -= dt;
        if (lies && Math.abs(off) < 15 && !leg.vh) return ends();
        if (rest > 0) return;
        const high = leg.grasp && Math.abs(off) < 26 && leg.h > 34 ? clamp(leg.h - 16, 14, 62) : 10;
        const goes = clamp(off, -30, 30);
        this.head = Math.sign(goes) * Math.min(1, Math.abs(goes) / 12);
        hop = { t: 0, x: this.x, dx: goes, high, d: 2 * Math.sqrt((2 * high) / GRAVITY) };
        this.S.x = 0.1;
      };
      act = { d: 600, raw: true, on: () => (before = 0), f };
      return act;
    }
  };
}
