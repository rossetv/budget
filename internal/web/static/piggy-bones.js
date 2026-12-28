'use strict';
// The piggy when the week's budget is used up: the same figure drawn in bone, moved by the same clock. A second drawing
// lies over the first; what is flesh and what is bone meet at a level that rises as money comes in.
{
  const { figure, BITS, line, oval, shape } = PiggyArt;
  const { smooth, clamp, set } = Piggy;
  const TAU = Math.PI * 2;

  const DARK = '#3d1630';
  const EDGE = '#6b2f45';
  const BONE = '#fff6e2';
  const LIT = '#ffdcd0';
  const PINK = '#ff7fa5';

  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));

  // ---- how it is drawn

  // A long bone with a knuckle at each end; the lower one is split, like the hoof it stands in for.
  const leg = (dim) => {
    const [fill, edge] = dim ? ['#e3cbb0', '#5b2740'] : [BONE, EDGE];
    const bone = (d, w) => line(d, w, edge) + line(d, w - 1.8, fill);
    return `${bone('M0-9V-3', 5.6)}
      <path d="M-2.200-4.600C-6.600-4.600-6.600 0-3 0-1.300 0-.6-.6 0-1.300.6-.6 1.300 0 3 0 6.600 0 6.600-4.600 2.200-4.600Z" fill="${fill}" stroke="${edge}" stroke-width="1"/>
      ${line('M0-9V-4', 3.8, fill)}${line('M-1-8V-5.500', 0.9, '#fff', 'opacity=".9"')}`;
  };

  // The curl of its tail, as a string of small bones.
  const beads = (d) => line(d, 4.6, EDGE, 'stroke-dasharray="0 3.300"') + line(d, 3.1, BONE, 'stroke-dasharray="0 3.300"');

  const ear = `<path d="M-7 3.500C-6-2-3-9 3.500-11.500 6-12.400 8.300-11.400 8.600-8.500 9.200-3 8 2 5.500 6Z" fill="${BONE}" stroke="${EDGE}" stroke-width="1"/>
    <path d="M-2.800 2C-1.800-2.500 1-6.800 4.700-8.200 6-8.700 6.700-8 6.700-6.500 6.700-3 6 .5 4.300 3.300Z" fill="${DARK}"/>`;

  // The lights in its eye sockets, for every face it can make.
  // The eye is the dark socket itself, with the lights and the warm glow the piggy's own eyes have.
  const glow = (x, y, r) =>
    `${oval(x * 0.5, y + 2.3, r * 1.25, r * 0.62, '#e27fa6', 'opacity=".75"')}${oval(x + r * 0.55, y - r * 0.6, r * 0.8, r * 0.88, '#fff')}${oval(x - r * 0.75, y + r * 0.55, r * 0.36, r * 0.36, '#fff', 'opacity=".85"')}`;
  const mark = (d, width = 1.7, colour = LIT) => line(d, width, colour);
  function lights(left) {
    const lean = (l, r) => (left ? l : r);
    return {
      open: `<g data-p="lid">${glow(0, 0.2, 1.75)}<g data-p="light"></g></g>`,
      happy: mark('M-2.700 1.300Q0-2.900 2.700 1.300', 1.9),
      shut: mark('M-2.700-.4Q0 1.900 2.700-.4', 1.7),
      squint: mark(lean('M-2.200-2 1.500 0-2.200 2', 'M2.200-2-1.500 0 2.200 2'), 1.7),
      wow: glow(0, 0, 2.7),
      star: shape('M0-4.500Q.7-.7 4.500 0 .7.7 0 4.500-.7.7-4.500 0-.7-.7 0-4.500Z', LIT, 'transform="scale(.9)"'),
      love: shape('M0 3.600C-5.500-.4-4-4.600-1.600-4.200-.6-4 0-3 0-3S.6-4 1.600-4.200C4-4.600 5.500-.4 0 3.600Z', PINK, 'transform="scale(.82)"'),
      dizzy: `<g transform="scale(.8)">${mark('M0 0A.95.95 0 0 1 1.900 0 1.900 1.900 0 0 1-1.900 0 2.850 2.850 0 0 1 3.800 0 3.800 3.800 0 0 1-3.800 0', 1.3)}</g>`,
      cross: glow(0, 1, 1.5) + mark(lean('M-3-2.500 2.700-.6', 'M3-2.500-2.700-.6'), 1.3, BONE),
      cool: glow(0.4, 0.8, 1.4) + mark('M-3-1.100H3', 1.300, BONE),
      sleepy: glow(0.4, 1.5, 1.1) + mark('M-2.800.2Q0 .8 2.800.2', 1.2, BONE),
      plead: glow(0, 0.7, 1.9) + mark(lean('M-2.600-1.800 2-3.500', 'M2.600-1.800-2-3.500'), 1.1, BONE),
      worry: glow(0, 0.8, 1.6) + mark(lean('M-2.800-1.700 2.400-3.300', 'M2.800-1.700-2.400-3.300'), 1.2, BONE),
    };
  }

  // Its teeth: a line, with the gaps between them.
  const grin = (d, gaps) => line(d, 1.5, DARK) + line(gaps, 1, DARK);
  const jaw = (d, rows) => shape(d, DARK, `stroke="${DARK}" stroke-width="1" stroke-linejoin="round"`) + rows;
  const row = (y, wide, tall = 1.7) => `<rect x="${-wide}" y="${y}" width="${wide * 2}" height="${tall}" rx=".5" fill="${BONE}"/>${line(`M${-wide / 2} ${y}v${tall}M0 ${y}v${tall}M${wide / 2} ${y}v${tall}`, 0.6, DARK)}`;
  const lips = {
    calm: grin('M-5-1.200Q0 2.200 5-1.200', 'M-3.300-1.500V1.100M-1.100-.8V1.900M1.100-.8V1.900M3.300-1.500V1.100'),
    smirk: grin('M-4.500.3Q1 2.500 5-1.600', 'M-2.800-.4V1.900M-.6-.2V2.300M1.600-.5V2M3.600-1.700V.8'),
    sad: grin('M-4.500 1.500Q0-1.300 4.500 1.500', 'M-2.900-.4V1.900M-1-1V1.200M1-1V1.200M2.900-.4V1.900'),
    wobble: grin('M-4.500.8Q-3-.9-1.500.6T1.500.6 4.500.4', 'M-3-1V1.300M0-.7V1.700M3-1V1.300'),
    blep: grin('M-4.500-1Q0 1.900 4.500-1', 'M-2.900-1.300V1M2.900-1.300V1') + shape('M-1.900.4H1.900V3A1.900 2 0 0 1-1.900 3Z', '#ff5f8a'),
    open: jaw('M-4.600-1.400H4.600Q4.600 4.300 0 4.300T-4.600-1.400Z', row(-1.3, 4) + row(2.200, 2.6, 1.4)),
    yawn: jaw('M-3.600-1.400H3.600Q4 4.600 0 4.600T-3.600-1.400Z', row(-1.3, 3) + row(3, 2, 1.2)),
    o: jaw('M-2.700-1.200H2.700Q3 3.600 0 3.600T-2.700-1.200Z', row(-1.200, 2.2, 1.4) + row(2, 1.6, 1.200)),
    chew: jaw('M-4-1.200H4Q4 3.400 0 3.400T-4-1.200Z', row(-1.1, 3.5) + row(1.1, 3)),
  };

  // Petals about each eye, the sweet kind of skull.
  const petals = Array.from({ length: 9 }, (_, i) => {
    const a = (i / 9) * TAU - TAU / 4;
    return oval((Math.cos(a) * 4.7).toFixed(2), (Math.sin(a) * 5.1).toFixed(2), 1.35, 1.35, PINK);
  }).join('');

  // Turns a drawing of the piggy into one of its bones: what moves in it is what moves in the other.
  function toBones(svg) {
    const { id } = svg.dataset;
    const $ = (sel) => svg.querySelector(sel);
    const all = (sel) => [...svg.querySelectorAll(sel)];
    $('defs').insertAdjacentHTML(
      'beforeend',
      `<radialGradient id="${id}bone" cx=".36" cy=".22" r=".95"><stop offset="0" stop-color="#fffdf5"/><stop offset=".5" stop-color="${BONE}"/><stop offset="1" stop-color="#e2bd9c"/></radialGradient>`,
    );
    const [body, tint, edge] = all('[data-p=squash] path[data-p=hull]');
    body.setAttribute('fill', `url(#${id}bone)`);
    tint.setAttribute('opacity', '0');
    for (const [name, value] of [['stroke', EDGE], ['stroke-width', '1.200'], ['opacity', '1']]) edge.setAttribute(name, value);
    $('[data-p=under]').innerHTML = `<path d="M-23-13C-17-6-9-4.600 0-4.600S17-6 23-13V0H-23Z" fill="#c98f7c" opacity=".35"/>`;
    // Gaps between its ribs, on both flanks.
    $('[data-p=ribs]').innerHTML = line('M-17.500-17Q-14.500-15.300-11.500-15.900M-16.700-13.300Q-13.500-11.500-10.600-12.200M-15-9.700Q-12.300-8.300-9.800-8.900M17.500-17Q14.500-15.300 11.500-15.900M16.700-13.300Q13.500-11.500 10.600-12.200M15-9.700Q12.300-8.300 9.800-8.900', 1.7, DARK);
    // Its slot, and the crack that began there.
    $('[data-p=slot]').innerHTML = `${line('M-6.800-37.200Q0-39.600 6.800-37.200', 5, EDGE)}${line('M-6.800-37.200Q0-39.600 6.800-37.200', 3.6, '#fff')}${line('M-5.900-37.200Q0-39.400 5.900-37.200', 2.3, DARK)}
      ${line('M3.500-35.600 5-33.300 3.300-31.700 5.200-29.600', 1.1, EDGE)}`;
    for (const el of all('[data-p=ear]')) el.firstElementChild.innerHTML = ear;
    for (const name of ['hl', 'hr', 'fl', 'fr']) {
      const el = $(`[data-p=${name}]`);
      const sleeve = el.querySelector('[data-p=sleeve]');
      el.innerHTML = leg(name[0] === 'h');
      el.append(sleeve);
      sleeve.style.display = 'none';
    }
    $('[data-p=tail]').innerHTML = beads('M-2 1C3 3.500 9.500 2 9.500-3.200 9.500-7.600 3.600-7.600 3.600-3.400 3.600.4 9.500 1.200 13-2.200');
    $('[data-p=curl]').innerHTML = beads('M0 0C4 1.500 6.500-1.500 5-5 3.500-8-1.500-7-1-3.300-.6-.6 3.500-.6 6.500-3.500');
    for (const el of all('[data-p=eye]')) {
      const faces = lights(+el.dataset.s < 0);
      el.innerHTML = petals + oval(0, 0, 4.3, 4.8, DARK) + Object.entries(faces).map(([name, art]) => `<g data-f="${name}">${art}</g>`).join('');
    }
    $('[data-p=mouth]').innerHTML = Object.entries(lips).map(([name, art]) => `<g data-m="${name}">${art}</g>`).join('');
    const snout = $('[data-p=snout]');
    const bubble = snout.querySelector('[data-p=bubble]');
    snout.innerHTML = `${oval(0, 0.9, 9, 6.2, '#b9776f', 'opacity=".45"')}${oval(0, 0, 8.5, 5.7, BONE, `stroke="${EDGE}" stroke-width="1"`)}${oval(-1.8, -3, 5, 1.500, '#fff')}
      <g data-p="nose">${shape('M-1.300-2.500C-4.800-1.500-5.600 2.500-3.300 2.900-1.500 3.100-.9.500-1.300-2.500ZM1.300-2.500C4.800-1.500 5.600 2.500 3.300 2.900 1.500 3.100.9.500 1.300-2.500Z', DARK)}</g>`;
    snout.append(bubble);
    // What is about it, and not of it, is drawn once, with the other.
    const off = document.createElementNS('http://www.w3.org/2000/svg', 'g');
    off.style.display = 'none';
    off.append(...['shadow', 'aura', 'butterfly', 'orbit', 'sweat', 'z', 'fx'].flatMap((name) => all(`[data-p=${name}]`)));
    svg.append(off);
    return svg;
  }

  // Everything of a drawing that can be cut off at the level, in one group with its own cut.
  function gather(svg) {
    const ns = 'http://www.w3.org/2000/svg';
    const cut = document.createElementNS(ns, 'clipPath');
    cut.id = `${svg.dataset.id}lvl`;
    const edge = cut.appendChild(document.createElementNS(ns, 'path'));
    svg.querySelector('defs').append(cut);
    const all = document.createElementNS(ns, 'g');
    const behind = svg.querySelector('[data-p=behind]');
    behind.before(all);
    all.append(behind, svg.querySelector('[data-p=paws]'));
    return { all, edge, url: `url(#${cut.id})` };
  }

  // ---- how it lives

  const Before = Piggy;
  class BonesPiggy extends Before {
    constructor(box) {
      super(box);
      const svg = toBones(figure());
      Object.assign(svg.style, { position: 'absolute', left: '0', top: '0', display: 'none', overflow: 'visible' });
      this.svg.style.position = 'relative';
      // After the pink drawing: whatever asks for the first one gets the one that is on show.
      box.append(svg);
      const parts = {};
      for (const el of svg.querySelectorAll('[data-p]')) (parts[el.dataset.p] ||= []).push(el);
      for (const el of [...parts.root, ...parts.paws]) el.style.pointerEvents = 'auto';
      this.bones = {
        svg,
        // What paint() goes by, for this drawing.
        own: { parts, faces: [...svg.querySelectorAll('[data-f]')], lips: [...svg.querySelectorAll('[data-m]')], shaped: null, worn: '', cut: '' },
        flesh: gather(this.svg),
        bone: gather(svg),
      };
      // flesh: how much of it is flesh, from the feet up; reviving: while that rises to where it is sent.
      Object.assign(this, { flesh: 1, sent: 0, reviving: false });
      this.paint();
    }

    // This week's budget and what is left of it, whatever Extra there is beside it.
    get plan() {
      const { view } = window.budget || {};
      const period = !view?.ago && view?.page?.period;
      return period?.now && period.budget > 0 ? period : null;
    }

    // Whether the budget is used up.
    get broke() {
      return !!this.plan && this.plan.now.budgetLeft <= 0;
    }

    // How thin or fat it is: the size asked for while it is held, else what it was last given.
    get build() {
      return this.asked ?? this.fed_;
    }

    set build(value) {
      this.fed_ = value;
    }

    get bony() {
      return this.flesh < 1;
    }

    // Bones wear nothing: it has lost its shirt as well.
    wear(name) {
      super.wear(this.bones && this.bony ? 'bare' : name);
    }

    // Whether a new week's money is due and not in: until it comes, what is held stays held.
    get moneyLate() {
      return !!window.budget?.view.page?.period?.now?.expected;
    }

    // Whether it stands on the bar with nothing to do, where a scene that waits for it would begin.
    get atLeisure() {
      const { piggy, view } = window.budget || {};
      const hands = piggy?.hands;
      return (
        piggy?.pet === this && hands.under === 'bar' && !view.ago && !document.hidden && !this.covered &&
        !hands.free && !('held' in hands.holder.dataset) && !piggy.carrying && !this.onBalance() && (!this.busy || this.idling)
      );
    }

    // Held for a scene that has not begun: left at leisure for so long, none is coming, and it lets go. By the time of
    // day, for at rest its own clock all but stands still.
    letsGo() {
      const now = performance.now();
      // No tick for a while means that nobody was looking.
      const unbroken = now - this.ticked < 1500;
      this.ticked = now;
      if (!unbroken || this.moneyLate || !this.atLeisure) this.since_ = now;
      else if (now - this.since_ >= 6000) this.keeps = this.reviving = false;
    }

    look_() {
      // Held as it is while a scene about it waits to begin, though not where nothing may move; for late money even there.
      if (this.reviving || (this.keeps && (this.moneyLate || !kit.calm()))) return;
      const flesh = this.broke ? 0 : 1;
      if (flesh === this.flesh) return;
      this.flesh = flesh;
      if (!flesh) super.wear('bare');
    }

    springs() {
      const all = super.springs();
      // It fills out only as far as it is flesh again.
      if (this.reviving) all[4][1] = -1 + (1 + Math.min(this.build, 0.2)) * this.flesh;
      return all;
    }

    tick(dt) {
      if (this.keeps) this.letsGo();
      else this.ticked = undefined;
      if (this.reviving && this.flesh < this.sent) this.flesh = Math.min(this.sent, this.flesh + dt * 0.62);
      super.tick(dt);
    }

    paint() {
      if (!this.bones) return super.paint();
      this.look_();
      const { flesh, bone, own, svg } = this.bones;
      const { flesh: much } = this;
      super.paint();
      const shown = much < 1;
      svg.style.display = shown ? '' : 'none';
      flesh.all.style.display = much > 0 ? '' : 'none';
      if (!shown) return flesh.all.removeAttribute('clip-path');
      // The other drawing, by the same clock.
      const kept = {};
      for (const name of Object.keys(own)) kept[name] = this[name];
      Object.assign(this, own);
      super.paint();
      for (const name of Object.keys(own)) own[name] = this[name];
      Object.assign(this, kept);
      if (much <= 0) return bone.all.removeAttribute('clip-path');
      const level = 3 - this.h - this.up - much * 60;
      const wave = Array.from({ length: 13 }, (_, i) => `${i * 10 - 60} ${(level + Math.sin(this.t * 13 + i * 1.7) * 1.5).toFixed(2)}`).join('L');
      set(flesh.edge, 'd', `M-60 90L${wave}L60 90Z`);
      set(bone.edge, 'd', `M-60-190L${wave}L60-190Z`);
      set(flesh.all, 'clip-path', flesh.url);
      set(bone.all, 'clip-path', bone.url);
    }

    // With nothing on it, it has ways of its own to pass the time.
    idle(dt) {
      if (!this.bony) return super.idle(dt);
      this.fidget -= dt;
      if (this.fidget > 0) return;
      this.fidget = 3 + Math.random() * 4;
      const ways = ['xylophone', 'chatter', 'draught', 'look', 'chatter', 'sniff', 'look'].filter((name) => name !== this.did);
      this.did = ways[Math.floor(Math.random() * ways.length)];
      const look = () => [this.wait(0.8, null, [-3.5, -0.5]), this.wait(0.7, null, [3.5, -0.5]), this.plain()];
      this.then(...(this.did === 'look' ? look() : this[this.did]()));
      this.idling = true;
    }

    // It plays a tune on its own ribs.
    xylophone() {
      const tune = [0, 1, 2, 1, 0, 2, 0];
      const beat = 0.21;
      let struck = 0;
      const d = tune.length * beat + 0.15;
      const plays = this.act_(d, 'happy', (u) => {
        const at = u * d;
        const n = Math.min(tune.length - 1, Math.floor(at / beat));
        const hit = Math.abs(Math.sin(Math.PI * clamp((at - n * beat) / beat, 0, 1)));
        const up = swell(u, 0.08);
        this.pose.legs = [[0, 0], [(9 + hit * 3.5) * up, (-9 - tune[n] * 3.4) * up, -112 * up + hit * 26], [0, 0], [0, 0]];
        this.pose.roll = (n % 2 ? 4 : -4) * hit * up;
        this.pose.sq = -0.035 * hit;
        for (; struck < tune.length && at >= struck * beat + 0.06; struck++) {
          this.bit(struck % 3 ? BITS.note : BITS.notes, { x: 21, y: -17 - tune[struck] * 4, vx: 20 + struck * 4, vy: -36 - tune[struck] * 9, life: 0.95, s0: 0.5, s1: 1.05, r: -8, vr: 22 });
        }
      }, () => (struck = 0));
      return [plays, this.wait(0.6, 'wink'), this.plain()];
    }

    // Its teeth chatter, and the rest of it joins in.
    chatter() {
      const f = (u) => {
        const a = swell(u, 0.2);
        this.pose.shake = Math.sin(u * 105) * 0.8 * a;
        this.pose.legs = [0, 1, 2, 3].map((i) => [Math.sin(u * 90 + i * 2) * 1.1 * a, 0]);
        this.pose.ears = Math.sin(u * 80) * 7 * a;
      };
      return [this.act_(0.95, 'chew', f), this.wait(0.45, 'wow', [0, 3]), this.plain()];
    }

    // A skull stands higher under the words than a back does: its moth goes off flatter, and however high the piggy
    // is, no higher than a little over its ears.
    moth() {
      if (!this.bony) return super.moth();
      const side = Math.random() < 0.5 ? -1 : 1;
      const { x, h } = this;
      const path = (age) => [
        x + side * (age * 18 + Math.sin(age * 5) * 9),
        Math.max(-42, -35 - h - 5 * Math.min(1, age / 1.5)) + Math.sin(age * 9) * 2,
      ];
      this.bit(BITS.moth, { path, life: 2.4, r: 0, turn: (age) => Math.sin(age * 30) * 20, s0: 0.5, s1: 0.95 });
    }

    // A moth lives where the coins did.
    draught() {
      return [this.wait(0.35, 'squint', [0, -4]), this.do(() => this.moth()), this.wait(1.5, 'open', [2, -4]), this.plain()];
    }
  }
  window.Piggy = BonesPiggy;
}
