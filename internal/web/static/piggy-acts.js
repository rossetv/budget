'use strict';
// The rest of the coach: a yellow card, counting on its hooves, a list it ticks, muscles, a trophy, and a red card taken
// back. Loaded after piggy-size.js and before piggy-ease.js. All of it is part of its pose; and whatever a hand cuts
// short it lets go of, so that nothing it holds is gone from one drawing to the next.
{
  const { BITS, line, oval, shape } = PiggyArt;
  const { clamp, smooth, set, show: showEl } = Piggy;
  const { HATS, OUTFITS } = PiggyClothes;
  const TAU = Math.PI * 2;

  const part = (u, a, b) => clamp((u - a) / (b - a), 0, 1);
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));
  const overshoot = (u) => 1 + 2.7 * (u - 1) ** 3 + 1.7 * (u - 1) ** 2;
  const mix = (a, b, u) => a + (b - a) * u;
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));

  // ---- its things

  // More to touch than there is to see: a finger is wider than a whistle.
  const touch = (x, y, w, h) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="4" fill="transparent"/>`;

  const WHISTLE = `${line('M1.500-1.500H7.500', 3.4, '#a86f12')}${line('M1.500-1.500H7.500', 2.2, '#ffd166')}${oval(0, 0, 3.7, 3.7, '#a86f12')}${oval(0, 0, 3, 3, '#ffd166')}${oval(0.3, 0.2, 1.2, 1.2, '#7a4c08')}${line('M-1.900-1Q-1.200-2.200 0-2.300', 0.8, '#fff6d6')}`;
  OUTFITS.coach.neck = `${touch(-9, -5, 18, 13)}${line('M-10-4.500Q-5 .5 0 1Q5 .5 10-4.500', 1.5, '#2440b8')}<g data-c="hangs" transform="translate(0 2.500) scale(.720)">${WHISTLE}</g>`;

  // share: how full the back shows it, where the figures give none.
  const CARDS = { yellow: { fill: '#ffd23f', ink: '#5c3a06', bar: '#ffb800', share: 0.9 }, red: { fill: '#f0283f', ink: '#fff', bar: '#f0283f', share: 1.32 } };
  // The tube ends a third above the line.
  const FULLEST = 1.33;
  const paper = '<rect x="-7.500" y="-10.500" width="15" height="21" rx="2.200" fill="#fff"/>';
  // Front: what it is about. Back: its case, how full that is against the line it was to stay under. And one more side.
  const cardFront = `${paper}<rect data-c="fill" x="-6.500" y="-9.500" width="13" height="19" rx="1.500"/><g data-c="mark" transform="translate(-5 -5) scale(.5)" fill="none" stroke-width="2.200" stroke-linecap="round" stroke-linejoin="round"></g>`;
  const cardBack = `${paper}<rect x="-6.500" y="-9.500" width="13" height="19" rx="1.500" fill="#e9edf6"/><rect x="-3.200" y="-8" width="6.400" height="16" rx="1.600" fill="#c8cfde"/>
    <rect data-c="level" x="-3.200" y="8" width="6.400" height="0" rx="1.200"/>${line('M-5.200-4H5.200', 1.3, '#14161c')}`;
  const cardHeart = `${paper}<rect x="-6.500" y="-9.500" width="13" height="19" rx="1.500" fill="#ffe1ea"/><g transform="scale(1.250)">${BITS.heart}</g>`;

  // The card in two, along the tear.
  const RIP = '-10.500 1.500-7.200-1.300-4 1.700-1-1.200 2.200 1.500 5.400-1.100 8 1 10.500';
  const half = (side, id) => {
    const x = side * 9;
    return `<g clip-path="url(#${id}rip${side})">${cardFront}</g><clipPath id="${id}rip${side}"><path d="M${x}-12H1V${RIP}V12H${x}Z"/></clipPath>`;
  };

  const TICK = 'M-9.500 6.500-6.200 10 0 2';
  const row = (y, done) => `<rect x="-9.500" y="${y - 2.2}" width="4.400" height="4.400" rx="1" fill="none" stroke="#8b93a5" stroke-width="1"/>${line(`M-2.500 ${y}H9`, 1.8, '#c8cfde')}${done ? line(`M-9 ${y}-7.500 ${y + 1.6}-4.500 ${y - 2.4}`, 1.7, '#1e9e5a') : ''}`;
  const list = `${touch(-18, -20, 36, 40)}<rect x="-14" y="-15" width="28" height="31" rx="3" fill="#8a5a34"/><rect x="-11.500" y="-11.500" width="23" height="25" rx="1.200" fill="#fffdf6"/>
    <rect x="-5" y="-17.500" width="10" height="5" rx="1.600" fill="#c9d0de"/>${oval(0, -15, 1.1, 1.1, '#6b7385')}${row(-6.500, true)}${row(0, true)}${row(7, false)}
    <path data-c="tick" d="${TICK}" pathLength="1" fill="none" stroke="#1e9e5a" stroke-width="3.400" stroke-linecap="round" stroke-linejoin="round" stroke-dasharray="1 2"/>`;
  const pen = `${line('M1-1.500 7.500-11', 3.6, '#b97a12')}${line('M1.200-1.800 7.300-10.700', 2.4, '#ffc83d')}${line('M7.300-10.700 8.300-12.200', 3, '#ff8fa9')}${shape('M0 0 .1-3 2.700-1.200Z', '#ffe9c9')}${oval(0.4, -0.7, 0.6, 0.6, '#2a0f20')}`;

  // The hoof that holds it, over the list where the leg itself would be behind it.
  const HOLDS = `${line('M11.500-7.500 16.500-5', 9.6, '#c9446f')}${line('M11.500-7.500 16.500-5', 8.2, '#ffb3c8')}<path d="M12.500-12.200 8.400-13Q4-12.500 4.300-8.500 4.800-4.300 9.300-2.800Z" fill="#b03d64"/>${line('M14-9 16.500-7.800', 1, '#fff', 'opacity=".55"')}`;

  const token = `<circle r="7.200" fill="#1a2f9e" opacity=".35" cy=".8"/><circle r="6.800" fill="#fff"/><g data-c="mark" transform="translate(-5 -5) scale(.5)" fill="none" stroke="#1d3fd1" stroke-width="2.200" stroke-linecap="round" stroke-linejoin="round"></g>`;

  const cup = `${touch(-19, -24, 38, 32)}${line('M-9-17C-18-18-17-6-6.500-5M9-17C18-18 17-6 6.500-5', 3.6, '#b97a12')}${line('M-9-17C-18-18-17-6-6.500-5M9-17C18-18 17-6 6.500-5', 2, '#ffd166')}
    <path d="M-1.900-4H1.900L3.200 1.500H-3.200Z" fill="#d8921c"/><path d="M-10.500-20.500H10.500C10.500-8.500 6-2.500 0-2.500S-10.500-8.500-10.500-20.500Z" fill="#ffd166" stroke="#b97a12" stroke-width="1.100"/>
    <path d="M10-20.500C10-9 5.500-3 0-3 4-6 6-12 5.800-20.500Z" fill="#e9a92c" opacity=".7"/>${line('M-7.500-17.500Q-7-11-4-7.500', 1.6, '#fffbe8')}${oval(0, -20.5, 10.5, 1.9, '#b97a12')}${oval(0, -20.3, 9.2, 1.2, '#7a4c08')}
    <g transform="translate(.3 -12) scale(.95)">${shape('M0-4.600 1.350-1.700 4.500-1.350 2.150.75 2.800 3.900 0 2.300-2.800 3.900-2.150.75-4.500-1.350-1.350-1.700Z', '#fff6d6')}</g>
    <rect x="-7" y="1" width="14" height="5" rx="1.500" fill="#6e3f22"/><rect x="-3.500" y="2.300" width="7" height="2.200" rx=".6" fill="#ffd166"/>`;

  // An arm it has only for this: from the shoulder out and up, for its right side; the left is turned over.
  const bone = (d) => line(d, 5.6, '#6b2f45') + line(d, 3.8, '#fff6e2');
  const knob = (x, y) => oval(x, y, 3.2, 3.2, '#fff6e2', 'stroke="#6b2f45" stroke-width="1"');
  // What it flexes once it is bones: no muscle on them.
  const bared = `${bone('M-3 1 16.5 2')}${bone('M16.5 2 15.5-12')}${knob(-3, 1)}${knob(16.5, 2)}
    <path transform="translate(15.3 -16.8) rotate(180)" d="M-2.2-4.6C-6.6-4.6-6.6 0-3 0-1.3 0-.6-.6 0-1.3.6-.6 1.3 0 3 0 6.6 0 6.6-4.6 2.2-4.6Z" fill="#fff6e2" stroke="#6b2f45" stroke-width="1"/>`;
  const fleshed = `<ellipse data-c="lump" cx="8.500" cy="-3" fill="#c9446f"/>${line('M-3 1 17 2 15.500-10', 8.4, '#c9446f')}<ellipse data-c="lump2" cx="8.500" cy="-3" fill="#ffc4d4"/>${line('M-3 1 17 2 15.500-10', 7, '#ffb3c8')}
    <ellipse data-c="lump3" cx="7.600" cy="-4" fill="#fff" opacity=".5"/>${line('M19.300-1 18.200-8', 1.1, '#fff', 'opacity=".6"')}<path d="M10.900-12.500 19.700-13.300 19.200-17Q18.700-20 15.800-20H13.800Q11-19.700 10.900-16.500Z" fill="#b03d64"/>${line('M15.100-19.300 15.300-16', 0.8, '#6e1f3c', 'opacity=".6"')}`;
  const arm = `${touch(0, -24, 26, 30)}<g data-c="flesh">${fleshed}</g><g data-c="bared">${bared}</g>`;

  // ---- faces of its own: the left eye, the right one and the mouth

  const FACES = {
    doubt: ['cool', 'open', 'smirk'],
    talk: ['open', 'open', 'open'],
    listen: ['open', 'open', 'calm'],
    insist: ['wow', 'wow', 'open'],
    insists: ['wow', 'wow', 'calm'],
    proud: ['smug', 'smug', 'grin'],
    beam: ['happy', 'happy', 'grin'],
    oops: ['wow', 'wow', 'wobble'],
  };

  // What its bones have no drawing for, and what they make instead.
  const BARE = { grin: 'open' };

  // What never changes faster than so much a second, however it is cut.
  const SOFT = { blow: 14, doff: 9, flexL: 9, flexR: 9, pumpL: 14, pumpR: 14, big: 9, flip: 12, pen: 9 };

  const Before = Piggy;
  window.Piggy = class ActsPiggy extends Before {
    constructor(box) {
      super(box);
      const root = this.parts.root[0];
      const add = (art, hit, before = null) => {
        const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        g.innerHTML = art;
        g.style.display = 'none';
        if (hit) g.dataset.hit = hit;
        root.insertBefore(g, before);
        return g;
      };
      const card = `${touch(-13, -16, 26, 32)}<g data-c="front">${cardFront}</g><g data-c="back">${cardBack}</g><g data-c="heart">${cardHeart}</g>`;
      this.has = {
        arms: [-1, 1].map(() => add(arm, 'prop', this.parts.squash[0])),
        card: add(card, 'prop'),
        halves: [-1, 1].map((side) => add(half(side, this.svg.dataset.id))),
        list: add(list, 'prop'),
        pen: add(pen + HOLDS),
        tokens: [0, 1, 2, 3].map(() => add(token, 'prop')),
        cup: add(cup, 'prop'),
      };
      this.parts.hat[0].dataset.hit = 'cap';
      this.parts.neck[0].dataset.hit = 'whistle';
      this.kit_.whistle.dataset.hit = 'whistle';
      Object.assign(this, { soft: {}, softAt: 0, coaching: null, C: { x: 0, v: 0 }, where: {}, colour: 'yellow', filled: CARDS.yellow.share });
      this.paint();
    }

    // ---- drawing them

    springs() {
      const all = super.springs();
      if (this.C) all.push([this.C, 0, 260, 9, 0.3]);
      return all;
    }

    paint() {
      if (!this.has) return super.paint();
      const { pose, soft } = this;
      const step = kit.calm() ? 1e9 : Math.max(0, this.t - this.softAt);
      this.softAt = this.t;
      const own = {};
      for (const [name, most] of Object.entries(SOFT)) {
        own[name] = pose[name];
        const was = soft[name] || 0;
        soft[name] = was + clamp((pose[name] || 0) - was, -most * step, most * step);
        pose[name] = soft[name];
      }
      super.paint();
      Object.assign(pose, own);
      this.rehomes();
    }

    // Its things are drawn once, on whichever figure is on show: the pink one, or its bones.
    rehomes() {
      const parts = this.flesh > 0 ? this.parts : this.bones.own.parts;
      const [root, squash] = [parts.root[0], parts.squash[0]];
      const { arms, halves, tokens, ...rest } = this.has;
      if (rest.card.parentNode === root) return;
      for (const el of arms) root.insertBefore(el, squash);
      root.append(...Object.values(this.kit_), ...[rest.card, ...halves, rest.list, rest.pen, ...tokens, rest.cup]);
    }

    paintFace() {
      let face = FACES[this.face];
      if (!face) return super.paintFace();
      if (this.bony) face = face.map((part) => BARE[part] || part);
      const worn = `coach ${this.face}`;
      if (worn === this.worn) return;
      this.worn = worn;
      for (const el of this.faces) el.style.display = el.dataset.f === (el.parentNode.dataset.s < 0 ? face[0] : face[1]) ? '' : 'none';
      for (const el of this.lips) el.style.display = el.dataset.m === face[2] ? '' : 'none';
      this.parts.paws[0].style.display = 'none';
    }

    // A foreleg becomes an arm once it is far enough up.
    paintLegs(plump) {
      const { pose, has } = this;
      if (!has) return super.paintLegs(plump);
      const { legs } = pose;
      const flex = [pose.flexL || 0, pose.flexR || 0];
      if (flex[0] || flex[1]) {
        pose.legs = legs.map((leg, i) => {
          const u = i < 2 ? Math.min(1, flex[i] / 0.3) : 0;
          const side = i ? 1 : -1;
          return u ? [mix(leg[0], side * 9, u), mix(leg[1], -9, u), mix(leg[2] || 0, -side * 70, u)] : leg;
        });
      }
      super.paintLegs(plump);
      pose.legs = legs;
      ['fl', 'fr'].forEach((name, i) => {
        const writes = pose.pen >= 0.3 && i === (this.hand > 0 ? 0 : 1);
        const display = flex[i] >= 0.3 || writes ? 'none' : '';
        const el = this.parts[name][0];
        if (el.style.display !== display) el.style.display = display;
      });
    }

    paintClothes(turn) {
      super.paintClothes(turn);
      const { pose, parts, hand } = this;
      if (this.outfit !== 'coach' || !this.has) return;
      // Only the whistle leaves its cord.
      const hangs = parts.neck[0].querySelector('[data-c=hangs]');
      if (hangs) showEl(hangs, !pose.blow);
      if (pose.doff) {
        const u = pose.doff;
        set(parts.hat[0], 'transform', `translate(${n(-hand * 15 * u)} ${n(-14 * u)}) ${this.brow(turn)} rotate(${n(-hand * 24 * u)})`);
      }
    }

    paintProps(turn) {
      super.paintProps(turn);
      const { has, pose, hand } = this;
      if (!has) return;
      const more = Math.max(0, this.wide - 22);
      const put = (name, el, much, at) => {
        const display = much ? '' : 'none';
        if (el.style.display !== display) el.style.display = display;
        this.where[name] = null;
        if (!much) return;
        const [x, y, r, sx, sy = sx] = at();
        this.where[name] = [x, y, r, sx, sy];
        set(el, 'transform', `translate(${n(x)} ${n(y)}) rotate(${n(r)}) scale(${n(sx)} ${n(sy)})`);
      };
      // From its chest to its mouth.
      if (pose.blow) {
        const u = clamp(pose.blow, 0, 1);
        const shakes = Math.sin(this.t * 90) * 4 * u;
        set(this.kit_.whistle, 'transform', `translate(${n(mix(0, turn * 6 - 1, u))} ${n(mix(-3.1, -8, u) - this.up - this.stilts + pose.nod)}) rotate(${n(8 * u + shakes)}) scale(${n(mix(0.72, 1.25, u))})`);
      }

      const { show = 0, big = 0, mid = 0, flip = 0 } = pose;
      put('card', has.card, show, () => {
        const low = this.colour === 'yellow' ? 11 : 0;
        const turned = Math.cos(flip * Math.PI);
        const side = turned >= 0 ? (flip > 1 && flip < 3.5 ? 'heart' : 'front') : 'back';
        for (const el of has.card.querySelectorAll('[data-c=front],[data-c=back],[data-c=heart]')) showEl(el, el.dataset.c === side);
        const k = (1.12 + 0.62 * big) * Math.min(1.1, 0.2 + 0.8 * show);
        const x = mix(hand * mix(13, 28.5 + more + 8 * big, show), 0, mid);
        const y = mix(mix(-9, -36 + low * (1 - big), show), -9 - show * 6, mid);
        return [x, y - this.up, hand * (7 + (pose.wag || 0)) * (1 - mid) + this.C.x, k * Math.max(0.08, Math.abs(turned)), k];
      });
      if (show) {
        const { bar } = CARDS[this.colour];
        const tall = Math.max(0, 12 * this.filled * (pose.level ?? 1));
        const el = has.card.querySelector('[data-c=level]');
        set(el, 'height', n(tall));
        set(el, 'y', n(8 - tall));
        set(el, 'fill', bar);
      }
      has.halves.forEach((el, i) => put(`half${i}`, el, pose.rip, () => {
        const side = i ? 1 : -1;
        return [side * 9 * pose.rip, -15 + 2 * pose.rip - this.up, side * 24 * pose.rip, 1.12];
      }));

      const board = [hand * mix(12, 27 + more, pose.list || 0), mix(-9, -20, pose.list || 0) - this.up];
      put('list', has.list, pose.list, () => [...board, hand * 5 + this.C.x, 1.06 * Math.min(1.1, 0.2 + 0.8 * pose.list)]);
      if (pose.list) {
        const tick = has.list.querySelector('[data-c=tick]');
        showEl(tick, !!pose.tick);
        set(tick, 'stroke-dashoffset', n(1 - (pose.tick || 0)));
      }
      put('pen', has.pen, pose.pen, () => {
        const [x, y] = this.nib;
        return [board[0] + x * 1.06, board[1] + y * 1.06, 0, -hand * pose.pen, pose.pen];
      });

      has.tokens.forEach((el, i) => {
        const much = pose.tokens?.[i] || 0;
        put(`token${i}`, el, much, () => {
          const a = (i - ((pose.of || 4) - 1) / 2) * 0.36;
          return [Math.sin(a) * 46 * hand, 1 - Math.cos(a) * 62 - (pose.hops?.[i] || 0) + this.crest, 0, much];
        });
      });

      put('cup', has.cup, pose.cup, () => {
        const up = pose.high || 0;
        return [pose.cupX || 0, mix(-6, -56 + this.crest, up) - this.up + pose.nod * 0.5, (pose.tilts || 0) + this.C.x * 0.5, Math.max(0.02, pose.cup)];
      });

      [pose.flexL, pose.flexR].forEach((flex = 0, i) => {
        const side = i ? 1 : -1;
        const u = part(flex, 0.3, 1);
        const pump = (i ? pose.pumpR : pose.pumpL) || 0;
        for (const el of has.arms[i].querySelectorAll('[data-c=flesh],[data-c=bared]')) showEl(el, (el.dataset.c === 'bared') === this.bony);
        put(`arm${i}`, has.arms[i], flex >= 0.3, () => [side * (this.wide - 5) + pose.sway + pose.roll * 0.35, -18 - this.up - this.stilts, side * 74 * (1 - u) + pose.roll, side * mix(0.72, 1.08, u), mix(0.72, 1.08, u)]);
        if (flex < 0.3) return;
        for (const [name, fat, k] of [['lump', 0.8, 1], ['lump2', 0, 1], ['lump3', 0, 0.3]]) {
          const el = has.arms[i].querySelector(`[data-c=${name}]`);
          set(el, 'rx', n((4.4 + pump * 1.2) * k + fat));
          set(el, 'ry', n((3 + pump * 6.2) * k + fat));
          if (k < 1) set(el, 'cy', n(-2.5 - pump * 4));
        }
      });
    }

    // ---- let go of

    // Whatever it holds falls from where it was, and its cap flies off.
    letGo(capToo) {
      this.coaching = null;
      const { has, where, pose } = this;
      if (!has || kit.calm()) return;
      const falls = (name, art, vx = 0, vy = -70) => {
        const at = where[name];
        if (!at) return;
        where[name] = null;
        const [x, y, r, sx, sy] = at;
        this.bit(art, { x, y: y, r, vx, vy, vr: vx * 5, g: 760, life: 0.62, s0: Math.max(Math.abs(sx), sy), s1: Math.max(Math.abs(sx), sy), done: undefined });
      };
      const shown = [...has.card.querySelectorAll('[data-c=front],[data-c=back],[data-c=heart]')].find((el) => el.style.display !== 'none');
      falls('card', [...(shown?.childNodes || [])], this.hand * 26);
      has.halves.forEach((el, i) => falls(`half${i}`, [el.firstChild], i ? 40 : -40));
      falls('list', [...has.list.childNodes], this.hand * 22, -50);
      falls('pen', pen, -this.hand * 30, -90);
      has.tokens.forEach((el, i) => falls(`token${i}`, [...el.childNodes], (i - 1.5) * 22, -60));
      falls('cup', cup, this.hand * 34, -60);
      for (const name of ['show', 'rip', 'list', 'pen', 'tokens', 'cup']) pose[name] = 0;
      if (!capToo || this.dressed == null || this.outfit !== 'coach') return;
      this.bit(HATS.coach, { y: -36.5 + this.crest - this.hatH, vx: -this.hand * 34, vy: -190, vr: -this.hand * 260, g: 620, life: 0.75 });
      this.bit(WHISTLE, { y: -3, vx: this.hand * 26, vy: -80, vr: 300, g: 620, life: 0.5, s0: 0.72, s1: 0.72 });
    }

    now(...acts) {
      const { keeping, dressed } = this;
      if (keeping) this.dressed = null;
      else this.letGo(true);
      super.now(...acts);
      if (keeping) this.dressed = dressed;
      return this;
    }

    // Picked up, it keeps its cap on, and changes once it is home again.
    seize(...acts) {
      this.letGo(false);
      this.dressed = null;
      return super.seize(...acts);
    }

    // ---- how an act is put together

    // keep: its pose while it holds up what it is about. show gets it there, hold is the point of it, away ends it.
    // A touch on one of its things plays an answer over keep, and then it goes on from there.
    script(of) {
      const c = { asked: 0, blown: 0, ready: false, ...of };
      const begins = this.do(() => {
        this.coaching = c;
        this.C.x = this.C.v = 0;
      });
      return [begins, ...this.capOn(), ...this.goesOn(c)];
    }

    goesOn(c) {
      const ends = this.do(() => (this.coaching = null));
      const point = c.ready ? this.kept([this.wait(0.55, c.side === 2 ? 'beam' : c.face, [0, 0])], c) : [...c.show(), this.do(() => (c.ready = true)), ...c.hold(), this.do(() => this.said?.())];
      return [...point, ...c.away(), ends, ...this.capOff()];
    }

    kept(acts, c = this.coaching) {
      const keep = c?.ready && c.keep;
      if (!keep) return acts;
      return acts.map((act) => ({
        ...act,
        f: (u) => {
          act.f?.(u);
          keep(u);
        },
      }));
    }

    answers(...acts) {
      const c = this.coaching;
      this.keeping = true;
      try {
        this.now(...this.kept(acts, c), ...this.goesOn(c));
      } finally {
        this.keeping = false;
      }
      this.coaching = c;
    }

    // Touched on one of its things. False: nothing of the coach's, so it is for others to answer.
    touched(what) {
      const c = this.coaching;
      if (!c || !['cap', 'whistle', 'prop'].includes(what)) return false;
      if (what === 'prop' && !c.ready) return false;
      if (what === 'cap') this.answers(...this.doffs());
      else if (what === 'whistle') this.answers(...this.blows(++c.blown));
      else this.answers(...c.argue(++c.asked));
      return true;
    }

    // How much further out its hooves reach for being fat.
    get spread() {
      return Math.max(0, this.wide - 22) * 0.6;
    }

    stands() {
      this.pose.legs = [[0, 0], [0, 0], [0, 0], [0, 0]];
    }
    // One foreleg, up by so much: side -1 or 1.
    hoof(side, much, dx, dy, tilt) {
      this.pose.legs[side > 0 ? 1 : 0] = [side * (dx + this.spread) * much, dy * much, -side * tilt * much];
    }

    // ---- its cap and whistle

    doffs() {
      const f = (u) => {
        const [up, bow] = [smooth(part(u, 0, 0.24)) * (1 - smooth(part(u, 0.72, 0.94))), swell(part(u, 0.2, 0.74), 0.3)];
        const { hand } = this;
        this.pose.doff = up;
        this.pose.nod = 4.5 * bow;
        this.pose.sq = -0.1 * bow;
        this.pose.roll = hand * 6 * bow;
        this.hoof(-hand, Math.max(up, swell(u, 0.16)), 13, mix(-28, -34, up), 158);
      };
      return [this.act_(1.15, 'beam', f), this.do(() => (this.S.x = -0.09))];
    }

    // Again and again, it blows harder, until it has no breath left.
    blows(times) {
      const hard = Math.min(3, times);
      const d = 0.6 + hard * 0.16;
      let blown = 0;
      const f = (u) => {
        const a = swell(part(u, 0.1, 1), 0.12);
        this.pose.blow = Math.max(0.01, a);
        this.pose.nod = -2.5 * smooth(part(u, 0, 0.14)) * (1 - part(u, 0.88, 1));
        this.pose.sq = (0.05 + 0.03 * hard) * a;
        this.pose.shake = Math.sin(u * d * 125) * (0.35 + 0.35 * hard) * a;
        this.pose.flush = (0.25 + 0.22 * hard) * a;
        this.pose.legs = [[-1.5 * hard * a, 0], [1.5 * hard * a, 0], [0, 0], [0, 0]];
        for (; blown < 2 + hard && u > 0.16 + (blown * 0.66) / (2 + hard); blown++) {
          for (const side of [-1, 1]) {
            this.bit(line(`M${side * 3}-5Q${side * 6} 0 ${side * 3} 5M${side * 7.5}-8Q${side * 12} 0 ${side * 7.5} 8`, 1.8, '#fff'), { x: side * 25, y: -13, vx: side * (26 + hard * 9), life: 0.42, s0: 0.5 + hard * 0.1, s1: 1 + hard * 0.16 });
          }
          if (hard > 2) this.tip(90);
        }
      };
      const act = this.act_(d, 'squint', f, () => (blown = 0));
      return times < 3 ? [act] : [act, this.do(() => (this.coaching.blown = 0)), ...this.winded()];
    }

    winded() {
      let puffs = 0;
      const f = (u) => {
        const a = swell(u, 0.2);
        this.pose.sq = Math.sin(u * 22) * 0.06 * a - 0.05 * a;
        this.pose.nod = 2.2 * a;
        this.pose.flush = 0.5 * (1 - u);
        for (; puffs < 3 && u > 0.08 + puffs * 0.29; puffs++) this.bit(BITS.steam, { x: 4, y: -13, vx: 22, vy: -8, life: 0.6, s0: 0.3, s1: 1 });
      };
      return [this.act_(0.95, 'yawn', f, () => (puffs = 0))];
    }

    // ---- cards

    dressCard(colour, icon, share = CARDS[colour].share) {
      this.colour = colour;
      this.filled = clamp(share, 0, FULLEST);
      const { fill, ink } = CARDS[colour];
      const { card, halves } = this.has;
      for (const el of [card, ...halves]) {
        el.querySelector('[data-c=fill]').setAttribute('fill', fill);
        const mark = el.querySelector('[data-c=mark]');
        mark.setAttribute('stroke', ink);
        mark.innerHTML = kit.catIcon(icon).innerHTML;
      }
    }

    // It turns the card over, and on its back is the case: how full that is against its line. Asked again it insists;
    // and the third time it has one more side.
    argues(times) {
      const { hand } = this;
      const turn = (times - 1) % 3;
      if (turn === 2) {
        const f = (u) => {
          this.pose.flip = 2 * smooth(part(u, 0, 0.26));
          this.pose.big = 1 - smooth(part(u, 0.86, 1));
          this.pose.roll = -hand * 8 * swell(u, 0.2);
        };
        const heart = this.do(() => {
          this.face = 'beam';
          this.heart(hand * 26);
        });
        const act = this.act_(1.5, 'beam', f, () => {
          this.coaching.side = 2;
          this.C.v = hand * 160;
        });
        return [act, heart];
      }
      const eager = turn === 1;
      let taps = 0;
      let from = 0;
      const f = (u) => {
        const out = 1 - smooth(part(u, 0.9, 1));
        this.pose.flip = from ? 2 + smooth(part(u, 0, 0.14)) + (1 - out) : smooth(part(u, 0, 0.14)) * out;
        this.pose.big = smooth(part(u, 0, 0.16)) * out;
        this.pose.level = eager ? 1 : smooth(part(u, 0.18, 0.4));
        const [a, beat] = [swell(u, 0.1), Math.sin(u * TAU * (eager ? 8 : 5))];
        // Leaning over to it, with a hoof to say it with.
        this.pose.roll = hand * (6 + (eager ? 3 : 1.5) * beat) * a;
        this.pose.nod = beat * (eager ? 2 : 1.2) * a;
        this.hoof(-hand, a, 11, -14 - 5 * beat, 104 + 26 * beat);
        this.face = beat > 0 ? (eager ? 'insist' : 'talk') : eager ? 'insists' : 'listen';
        this.lookAt = part(u, 0.12, 0.5) < 1 && u > 0.12 ? [hand * 3.5, -1.5] : [0, 0];
        for (; taps < (eager ? 5 : 3) && u > 0.3 + taps * (eager ? 0.11 : 0.17); taps++) {
          this.C.v += hand * (eager ? 150 : 85);
          this.bit(BITS.pop, { x: hand * 10, y: -22, life: 0.3, s0: 0.5, s1: 1.1 });
          if (eager) this.S.v += 1.2;
        }
      };
      return [this.act_(eager ? 1.5 : 1.75, 'talk', f, () => {
        taps = 0;
        from = this.coaching.side || 0;
        this.coaching.side = 0;
      })];
    }

    cardAct(colour, icon, { show, hold, say, face, share }) {
      const { hand } = this;
      const pose = () => {
        this.pose.show = 1;
        const { side } = this.coaching || {};
        if (side === 2) this.pose.flip ??= 2;
        this.hoof(hand, 1, ...(colour === 'red' ? [13, -21, 146] : [14, -13, 124]));
      };
      return this.script({
        face,
        keep: pose,
        argue: (times) => this.argues(times),
        show: () => {
          const rises = this.act_(colour === 'red' ? 0.24 : 0.34, face, (u) => {
            const a = Math.max(0.01, overshoot(u));
            this.stands();
            this.pose.show = a;
            this.hoof(hand, a, ...(colour === 'red' ? [13, -21, 146] : [14, -13, 124]));
            this.pose.roll = hand * -5 * smooth(u);
          }, () => {
            this.dressCard(colour, icon, share);
            say?.();
          });
          return [...show(), rises];
        },
        hold: () => hold(pose),
        away: () => [this.act_(0.2, face, (u) => {
          this.stands();
          this.pose.flip = this.coaching?.side || 0;
          this.pose.show = Math.max(0.01, 1 - smooth(u));
          this.hoof(hand, 1 - smooth(u), ...(colour === 'red' ? [13, -21, 146] : [14, -13, 124]));
        })],
      });
    }

    // Near its limit: no whistle, a card held low, and a hoof that says easy now.
    nears(icon, share) {
      const { hand } = this;
      return this.cardAct('yellow', icon, {
        share,
        face: 'doubt',
        show: () => [],
        hold: (pose) => [this.act_(1.15, 'doubt', (u) => {
          const a = swell(u, 0.14);
          const beat = Math.sin(part(u, 0.1, 0.86) * TAU * 2.5);
          this.stands();
          pose();
          this.pose.wag = Math.sin(u * TAU * 1.5) * 5 * a;
          this.pose.roll = hand * -5;
          this.pose.sq = (0.02 - 0.05 * beat) * a;
          this.hoof(-hand, a, 14, -13 + 5 * beat, 96 + 14 * beat);
          this.lookAt = u < 0.3 ? [hand * 3.5, -0.5] : [0, 0];
        })],
      });
    }

    // Over it: as it was, whistle and red card.
    fouls(icon, say, share) {
      const { hand } = this;
      return this.cardAct('red', icon, {
        share,
        face: 'cool',
        say,
        show: () => [this.whistle()],
        hold: (pose) => [this.act_(1.7, 'cool', (u) => {
          this.stands();
          pose();
          this.pose.wag = Math.sin(TAU * 3 * part(u, 0.08, 0.5)) * (1 - part(u, 0.08, 0.5)) * 9;
          this.pose.roll = hand * -5;
          this.pose.sq = 0.05;
          this.lookAt = u > 0.55 ? [0, 3.5] : [0, 0];
        })],
      });
    }

    // The money came back: so does the card, in two.
    takesBack(icon) {
      const { hand } = this;
      const both = (much, apart = 0) => {
        for (const side of [-1, 1]) this.hoof(side, much, 1 + apart * 9, -9, 60 + apart * 30);
      };
      const holds = (u) => {
        this.stands();
        both(1);
        this.pose.show = this.pose.mid = 1;
        return u;
      };
      let torn = false;
      const takes = this.act_(0.42, 'open', (u) => {
        this.stands();
        this.pose.show = Math.max(0.01, smooth(u));
        this.pose.mid = 1;
        both(smooth(u));
        this.lookAt = [0, 4];
      }, () => this.dressCard('red', icon));
      const tugs = this.act_(0.42, 'squint', (u) => {
        holds(u);
        this.pose.shake = Math.sin(u * 60) * 1.1 * u;
        this.pose.sq = -0.12 * u;
        this.pose.flush = 0.4 * u;
        both(1, 0.15 * u);
      });
      const rips = this.act_(0.5, 'beam', (u) => {
        this.stands();
        this.pose.rip = Math.max(0.02, overshoot(Math.min(1, u * 2)));
        both(1, this.pose.rip);
        this.pose.sq = 0.1 * (1 - u);
        if (torn) return;
        torn = true;
        this.S.x = 0.16;
        this.burst(BITS.paper('#ff8a98'), 7, 80, { y: -15, g: 260, life: 0.6 });
        this.EV.v -= 200;
      }, () => (torn = false));
      const throws = this.do(() => {
        const { coaching } = this;
        this.letGo(false);
        this.coaching = coaching;
      });
      const bliss = this.act_(0.7, 'wink', (u) => {
        this.stands();
        const a = swell(u, 0.22);
        this.hoof(-hand, a, 13, -21, 140 + Math.sin(u * 26) * 14);
        this.pose.roll = hand * 5 * a;
      }, () => this.heart(hand * 13));
      // What it is pleased about is the point of it, and can be answered with a bow.
      return this.script({ face: 'beam', argue: () => this.doffs(), show: () => [takes, tugs, rips, throws], hold: () => [bliss], away: () => [] });
    }

    // ---- counting

    // One hoof for each time, for as long as it has hooves. At the fourth there is none left to stand on.
    counts(times, icon) {
      const { hand } = this;
      const all = Math.min(4, times);
      const lifted = (which, u, wobble = 0) => {
        if (which === 0) this.hoof(hand, u, 17, -25, 128);
        if (which === 1) this.hoof(-hand, u, 17, -25, 128);
        if (which > 1) {
          const side = which === 2 ? hand : -hand;
          this.pose.legs[side > 0 ? 3 : 2] = [side * (15 + this.spread) * u, (-6 + wobble) * u, -side * 100 * u];
        }
      };
      const tokens = (count, u = 1) => Array.from({ length: 4 }, (_, i) => (i < count ? 1 : i === count && u > 0 ? Math.max(0.01, overshoot(u)) : 0));
      const seat = (u) => {
        this.up = -4.5 * u;
        this.pose.sq = -0.06 * u;
      };
      const keep = () => {
        for (let i = 0; i < all; i++) if (i !== 1 || !this.pose.doff) lifted(i, 1);
        this.pose.tokens = tokens(all);
        this.pose.of = all;
        if (all === 4) seat(1);
      };
      const one = (i) => {
        const falls = i === 3;
        return this.act_(falls ? 0.3 : 0.27, falls ? 'oops' : 'listen', (u) => {
          this.stands();
          for (let k = 0; k < i; k++) lifted(k, 1);
          lifted(i, smooth(Math.min(1, u * 1.7)));
          Object.assign(this.pose, { tokens: tokens(i, Math.min(1, u * 1.5)), of: all });
          this.pose.nod = -2 * Math.sin(Math.PI * u);
          this.lookAt = [hand * (i % 2 ? -2.5 : 2.5), -4];
          if (i === 2) this.pose.roll = -hand * (7 + Math.sin(u * 18) * 4) * smooth(u);
          if (falls) {
            this.up = 4.5 * Math.sin(Math.PI * Math.min(1, u * 1.25)) - 4.5 * part(u, 0.55, 0.85);
            this.pose.roll = -hand * 7 * (1 - u);
          }
        }, () => (this.S.v = 1.6));
      };
      const lands = this.do(() => {
        this.S.x = -0.27;
        this.EV.v += 240;
        this.puff(2);
      });
      const hold = () => {
        const f = (u) => {
          this.stands();
          keep();
          // It looks at one hoof and at the other, and then at you.
          this.lookAt = u < 0.28 ? [hand * 3.5, 0] : u < 0.55 ? [-hand * 3.5, 0] : [0, 0];
          this.face = u < 0.55 ? 'wow' : 'doubt';
          if (all === 4) {
            for (const i of [2, 3]) this.pose.legs[i][2] += Math.sin(u * 24 + i) * 9 * (1 - part(u, 0.5, 0.7));
          } else this.pose.roll = Math.sin(u * 16) * 4 * (1 - u);
        };
        return [this.act_(0.85, 'wow', f)];
      };
      return this.script({
        face: 'doubt',
        keep,
        argue: (asked) => {
          // It goes over them again, quicker each time.
          const d = Math.max(0.6, 1.5 - asked * 0.25);
          let done = 0;
          return [this.act_(d, 'talk', (u) => {
            this.pose.hops = Array.from({ length: 4 }, (_, i) => 7 * Math.sin(Math.PI * part(u, i * 0.2, i * 0.2 + 0.26)));
            this.face = Math.sin(u * TAU * 4) > 0 ? 'talk' : 'listen';
            this.pose.nod = Math.sin(u * TAU * 4) * 1.5;
            this.lookAt = [mix(-3.5, 3.5, u) * hand, -4];
            for (; done < all && u > done * 0.2; done++) this.S.v += 0.9;
          }, () => (done = 0))];
        },
        show: () => [
          this.do(() => {
            for (const el of this.has.tokens) el.querySelector('[data-c=mark]').innerHTML = kit.catIcon(icon).innerHTML;
          }),
          ...Array.from({ length: all }, (_, i) => one(i)), ...(all === 4 ? [lands] : []),
        ],
        hold,
        away: () => [this.act_(0.26, 'listen', (u) => {
          this.stands();
          const left = 1 - smooth(u);
          for (let i = 0; i < all; i++) lifted(i, left);
          this.pose.tokens = tokens(all).map((v) => (v ? Math.max(0.01, left) : 0));
          this.pose.of = all;
          this.up = all === 4 ? -4.5 * left + 4 * Math.sin(Math.PI * u) : 0;
        }), this.do(() => (this.up = 0))],
      });
    }

    // ---- a bill that was due

    ticks() {
      const { hand } = this;
      const NIB = [[-9.5, 6.5], [-6.2, 10], [0, 2]];
      const keep = () => {
        Object.assign(this.pose, { list: 1, tick: 1 });
        this.hoof(hand, 1, 13, -10, 96);
      };
      // Its other hoof, wherever the pen is.
      const writes = (much, [x, y]) => {
        this.nib = [x, y];
        this.pose.pen = Math.max(0.01, much);
        this.hoof(-hand, much, -6, -12, 40);
      };
      return this.script({
        face: 'bliss',
        keep,
        argue: () => {
          let done = 0;
          return [this.act_(1.15, 'listen', (u) => {
            const at = Math.min(2, Math.floor(u * 3.2));
            writes(swell(u, 0.12), [-5 + Math.sin(u * 40) * 0.8, [-6.5, 0, 7][at]]);
            this.lookAt = [hand * 3.5, -1 + at * 1.5];
            this.pose.nod = 2.4 * Math.abs(Math.sin(u * TAU * 1.6));
            for (; done < 3 && u > done * 0.31; done++) this.C.v += hand * 60;
          }, () => (done = 0)), this.wait(0.3, 'beam', [0, 0])];
        },
        show: () => [
          this.act_(0.26, 'listen', (u) => {
            const a = Math.max(0.01, overshoot(u));
            this.stands();
            this.pose.list = a;
            this.hoof(hand, a, 13, -10, 96);
            this.lookAt = [hand * 3.5, 1];
          }),
          this.act_(0.5, 'listen', (u) => {
            this.stands();
            keep();
            const t = part(u, 0.4, 0.95);
            this.pose.tick = t;
            const [a, b, c] = NIB;
            const at = t < 0.33 ? [mix(a[0], b[0], t / 0.33), mix(a[1], b[1], t / 0.33)] : [mix(b[0], c[0], (t - 0.33) / 0.67), mix(b[1], c[1], (t - 0.33) / 0.67)];
            writes(smooth(part(u, 0, 0.35)), at);
            this.lookAt = [hand * 3.5, 1.5];
            this.pose.roll = hand * 3 * smooth(u);
          }),
          this.do(() => {
            this.C.v = hand * 80;
            this.S.v = 1.4;
          }),
        ],
        hold: () => [this.act_(0.75, 'bliss', (u) => {
          this.stands();
          keep();
          if (u < 0.3) writes(1 - smooth(u / 0.3), [0, 2 - u * 20]);
          this.lookAt = [0, 0];
          this.pose.nod = 3.2 * Math.sin(Math.PI * part(u, 0.15, 0.7));
          this.pose.roll = hand * 3 * (1 - u);
        })],
        away: () => [this.act_(0.2, 'bliss', (u) => {
          this.stands();
          Object.assign(this.pose, { list: Math.max(0.01, 1 - smooth(u)), tick: 1 });
          this.hoof(hand, 1 - smooth(u), 13, -10, 96);
        })],
      });
    }

    // ---- nothing spent

    // A squeeze for each day, three at the most, and then it has to kiss one.
    flexes(days) {
      const { hand } = this;
      const squeezes = Math.min(3, days);
      const both = (l, r = l) => Object.assign(this.pose, { flexL: l, flexR: r });
      const keep = () => {
        both(1);
        // The one it lifts its cap with is a leg again.
        if (this.pose.doff) this.pose[hand > 0 ? 'flexL' : 'flexR'] = 0;
        for (const name of ['pumpL', 'pumpR']) this.pose[name] = Math.max(0.35, this.pose[name] || 0);
      };
      const squeeze = (i) => {
        const last = i === squeezes - 1;
        const side = i % 2 ? -hand : hand;
        let shone = false;
        return this.act_(last ? 0.56 : 0.34, last ? 'squint' : 'proud', (u) => {
          this.stands();
          keep();
          const a = swell(u, last ? 0.2 : 0.35);
          if (last || side < 0) this.pose.pumpL = 0.35 + 0.75 * a;
          if (last || side > 0) this.pose.pumpR = 0.35 + 0.75 * a;
          this.pose.roll = last ? 0 : side * 7 * a;
          this.pose.sq = (last ? 0.09 : 0.03) * a;
          this.pose.shake = last ? Math.sin(u * 80) * 0.7 * a : 0;
          this.pose.flush = last ? 0.35 * a : 0;
          this.lookAt = last ? [0, 0] : [side * 3.5, -1.5];
          if (shone || u < 0.3) return;
          shone = true;
          for (const s of last ? [-1, 1] : [side]) this.bit(BITS.sparkle, { x: s * (this.wide + 4), y: -31, vy: -14, life: 0.55, vr: 140, s0: 1.7, s1: 0.2 });
        }, () => (shone = false));
      };
      return this.script({
        face: 'proud',
        keep,
        // Touched there, it shows how hard they are; each time a little harder.
        argue: (asked) => {
          const much = Math.min(1.6, 0.9 + asked * 0.25);
          return [this.act_(0.8, 'squint', (u) => {
            const a = swell(u, 0.16);
            this.pose.pumpL = this.pose.pumpR = 0.35 + (much + Math.sin(u * TAU * 3) * 0.16) * a;
            this.pose.sq = 0.1 * a;
            this.pose.flush = 0.4 * much * a;
            this.pose.shake = Math.sin(u * 95) * 0.6 * much * a;
          }, () => {
            for (const s of [-1, 1]) this.bit(BITS.sparkle, { x: s * (this.wide + 6), y: -32, vy: -18, life: 0.6, vr: 160, s0: 1.9, s1: 0.2 });
          })];
        },
        show: () => [
          this.act_(0.3, 'proud', (u) => {
            this.stands();
            const a = Math.max(0.01, smooth(u));
            both(a);
            this.pose.pumpL = this.pose.pumpR = 0.35 * a;
            this.pose.sq = -0.09 * Math.sin(Math.PI * u);
          }),
        ],
        hold: () => {
          let kissed = false;
          const kisses = this.act_(0.62, 'bliss', (u) => {
            this.stands();
            keep();
            const a = swell(u, 0.28);
            this.pose[hand > 0 ? 'pumpR' : 'pumpL'] = 0.35 + 0.6 * a;
            this.pose.roll = hand * 9 * a;
            this.head = hand * a;
            this.pose.nod = -1.5 * a;
            if (kissed || u < 0.45) return;
            kissed = true;
            this.heart(hand * 24, -34);
          }, () => (kissed = false));
          return [...Array.from({ length: squeezes }, (_, i) => squeeze(i)), kisses];
        },
        away: () => [this.act_(0.24, 'happy', (u) => {
          this.stands();
          const left = Math.max(0.01, 1 - smooth(u));
          both(left);
          this.pose.pumpL = this.pose.pumpR = 0.35 * left;
        })],
      });
    }

    // ---- the week is won

    // Held out beside it, no higher than its ears and still on the screen at an end of the bar. up: how far out it is.
    besides(up, much = 1) {
      const { hand } = this;
      Object.assign(this.pose, { high: 0.32 * up, cupX: hand * (21 + Math.max(0, this.wide - 22)) * up });
      this.hoof(hand, much, mix(5, 14, up), mix(-9, -13, up), mix(60, 112, up));
      if (!this.pose.doff) this.hoof(-hand, much, mix(5, 13, up), mix(-9, -25, up), mix(60, 146, up));
    }

    // Up in two goes, as a lifter would: to its chest, and over its head. low: beside it instead.
    lifts(say, low = false) {
      const { hand } = this;
      const grips = (up, much = 1) => {
        if (low) return this.besides(up, much);
        for (const side of [-1, 1]) if (side === hand || !this.pose.doff) this.hoof(side, much, mix(5, 2.5 - this.spread, up), mix(-9, -51 + this.crest, up), mix(60, 170, up));
      };
      const cupAt = (up, much = 1) => {
        Object.assign(this.pose, { cup: Math.max(0.01, much), high: up, cupX: 0 });
        grips(up, Math.min(1, much));
      };
      const pops = this.act_(0.26, 'wow', (u) => {
        this.stands();
        cupAt(0, overshoot(u));
        this.lookAt = [0, 4];
      }, () => {
        this.puff(1);
        this.S.v = -2;
      });
      const strains = this.act_(0.5, 'squint', (u) => {
        this.stands();
        const tries = Math.abs(Math.sin(u * Math.PI * 2));
        cupAt(0.1 * tries);
        this.pose.sq = -0.15 * smooth(part(u, 0, 0.5)) - 0.03 * tries;
        this.pose.shake = Math.sin(u * 60) * 0.9 * u;
        this.pose.flush = 0.6 * u;
      });
      const heaves = this.act_(0.26, 'squint', (u) => {
        this.stands();
        cupAt(overshoot(u));
        this.pose.sq = 0.12 * u;
        this.up = 5 * Math.sin(Math.PI * u);
        this.pose.flush = 0.6 * (1 - u);
      });
      const wins = this.do(() => {
        this.up = 0;
        this.S.x = -0.16;
        this.puff(2);
        say?.();
        this.burst(BITS.gleam, 6, low ? 44 : 74, { x: this.pose.cupX, y: low ? -32 : -66 + this.crest, life: 0.55 });
        ['#ffd166', '#8fdcae', '#a9bcff', '#ffffff', '#ff8fb1', '#7fd3ff', '#ffd166', '#8fdcae'].forEach((colour, i) => {
          this.bit(i % 2 ? BITS.paper(colour) : BITS.curl(colour), { y: -46, vx: (i - 3.5) * 27, vy: (-95 - ((i * 37) % 40)) * (low ? 0.4 : 1), g: 210, life: 1.3, r: i * 40, vr: 260, flip: 8 });
        });
      });
      return this.script({
        face: 'beam',
        keep: () => {
          // What the answer does with it, or else over its head.
          if (this.pose.cup) return;
          cupAt(1);
        },
        // Down to its cheek, a kiss, and a rub until it shines.
        argue: () => {
          let done = 0;
          return [this.act_(1.5, 'bliss', (u) => {
            const down = swell(u, 0.2);
            cupAt(1 - down);
            this.pose.cupX += hand * 15 * down;
            for (const i of [0, 1]) this.pose.legs[i][0] += hand * 13 * down + (i === (hand > 0 ? 0 : 1) ? Math.sin(u * 44) * 3 * down : 0);
            this.pose.tilts = hand * (10 + Math.sin(u * 44) * 2.5) * down;
            this.head = hand * 0.7 * down;
            this.pose.roll = hand * 7 * down;
            for (; done < 3 && u > 0.3 + done * 0.17; done++) (done === 1 ? this.heart(hand * 4) : this.sparkle(hand * (20 + done * 4), -28));
          }, () => (done = 0))];
        },
        show: () => [pops, strains, heaves, wins],
        hold: () => [this.act_(1.5, 'beam', (u) => {
          this.stands();
          cupAt(1);
          const a = swell(u, 0.12);
          const beat = Math.sin(u * TAU * 2);
          this.pose.roll = 6 * beat * a;
          this.pose.tilts = 7 * beat * a;
          this.pose.cupX += (low ? 2 : 5) * beat * a;
          this.pose.legs = this.pose.legs.map(([x, y, r = 0], i) => (i < 2 ? [x + 4 * beat * a, y, r] : [0, (i === 2) === beat > 0 ? -2.5 * Math.abs(beat) * a : 0]));
        })],
        away: () => [this.act_(0.3, 'happy', (u) => {
          this.stands();
          const down = smooth(u);
          Object.assign(this.pose, { cup: Math.max(0.01, 1 - part(u, 0.45, 1)), high: 1 - down });
          grips(1 - down, 1 - part(u, 0.7, 1));
        }), this.do(() => this.puff(1, -16))],
      });
    }

    // ---- standing still, for less motion: each at its clearest

    stillOf(kind, low = false) {
      const { hand } = this;
      const up = {
        near: () => {
          this.pose.show = 1;
          this.hoof(hand, 1, 14, -13, 124);
          this.hoof(-hand, 1, 14, -13, 96);
        },
        over: () => {
          this.pose.show = 1;
          this.hoof(hand, 1, 13, -21, 146);
        },
        again: () => {
          this.pose.tokens = [1, 1, 1, 1];
          for (const side of [-1, 1]) {
            this.hoof(side, 1, 17, -25, 128);
            this.pose.legs[side > 0 ? 3 : 2] = [side * 15, -6, -side * 100];
          }
          this.up = -4.5;
        },
        bill: () => {
          Object.assign(this.pose, { list: 1, tick: 1 });
          this.hoof(hand, 1, 13, -10, 96);
        },
        none: () => Object.assign(this.pose, { flexL: 1, flexR: 1, pumpL: 1, pumpR: 1 }),
        won: () => {
          Object.assign(this.pose, { cup: 1, high: 1 });
          if (low) return this.besides(1);
          for (const side of [-1, 1]) this.hoof(side, 1, 2.5 - this.spread, -51 + this.crest, 170);
        },
        back: () => {
          this.pose.rip = 1;
          for (const side of [-1, 1]) this.hoof(side, 1, 10, -9, 90);
        },
      }[kind];
      return () => {
        this.stands();
        up();
      };
    }
  };
}
