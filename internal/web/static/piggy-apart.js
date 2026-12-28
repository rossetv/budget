'use strict';
// The skeleton under a hand: its bones hang loose while it is carried, and where it is thrown down hard it comes apart,
// lies in a heap with its skull on top, and puts itself together again, not without a mistake.
{
  const { BITS, line } = PiggyArt;
  const { clamp, smooth, set } = Piggy;
  const TAU = Math.PI * 2;
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const mix = (from, to, u) => from + (to - from) * u;
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));

  // From this fall, in pixels, or this throw, in pixels a second, it does not hold.
  const FALL = 80;
  const THROW = 450;
  // How high its skull is carried on the heap, and upside down.
  const LOW = -4;
  const TURNED = -9;
  const RIB = `${line('M-7 1.500Q0-5.500 7 1.500', 4.2, '#6b2f45')}${line('M-7 1.500Q0-5.500 7 1.500', 2.4, '#fff6e2')}`;
  const SPLINTER = `${line('M-2.200 0H2.200', 3, '#6b2f45')}${line('M-2.200 0H2.200', 1.6, '#fff6e2')}`;
  // Each bone that comes off: where it comes to lie from the middle of the heap, and turned how; how high it is flung;
  // and whether it lies before the skull.
  const LIES = {
    hl: [-25, -1.5, 82, 30, false], hr: [24, -1.5, -98, 24, false], tail: [35, -2, 24, 38, false], earl: [-15, -7, -150, 34, false],
    earr: [14, -7, 140, 42, false], ribl: [-34, -1, 12, 22, false], ribr: [5, -1, -10, 18, true], fl: [-13, 1, 104, 26, true], fr: [16, 1.5, -76, 32, true],
  };

  const Before = Piggy;
  window.Piggy = class ApartPiggy extends Before {
    constructor(box) {
      super(box);
      const { svg, own } = this.bones;
      const { parts } = own;
      const group = (into, art = '') => {
        const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        g.innerHTML = art;
        into.append(g);
        return g;
      };
      const [back, front] = [group(svg), group(svg)];
      parts.behind[0].parentNode.before(back);
      const from = { hl: parts.hl[0], hr: parts.hr[0], fl: parts.fl[0], fr: parts.fr[0], earl: parts.ear[0], earr: parts.ear[1], tail: parts.tailbox[0] };
      this.pieces = Object.fromEntries(Object.entries(LIES).map(([name, [x, y, r, high, before]]) => {
        const el = group(before ? front : back, from[name] ? '' : RIB);
        // Copied as nodes: as text their styles would be written anew, which the page's headers refuse.
        if (from[name]) el.append(...[...from[name].childNodes].map((node) => node.cloneNode(true)));
        el.querySelectorAll('[data-p=sleeve]').forEach((sleeve) => sleeve.remove());
        el.querySelectorAll('[data-p]').forEach((part) => part.removeAttribute('data-p'));
        el.style.display = 'none';
        return [name, { el, from: from[name], x, y, r, high, off: false, at: [0, 0, 0], v: null }];
      }));
      // How far each loose limb is from its place, and how fast: across, down and turned.
      this.loose = Object.fromEntries(['fl', 'fr', 'hl', 'hr', 'ears'].map((name) => [name, [0, 0, 0].map(() => ({ x: 0, v: 0 }))]));
    }

    get apart() {
      return !!this.pieces && Object.values(this.pieces).some((piece) => piece.off);
    }

    // Every bone is called home, from wherever it lies.
    whole() {
      if (!this.apart) return;
      for (const piece of Object.values(this.pieces)) if (piece.off) piece.v ||= [0, 0, 0, 0];
      this.wake();
    }

    settle(dt) {
      let moves = false;
      if (this.pieces) {
        // Those on their way home, on strong springs.
        for (const [name, piece] of Object.entries(this.pieces)) {
          if (!piece.off || !piece.v) continue;
          moves = true;
          const to = this.belongs(name);
          const by = piece.at.map((value, i) => value - to[i]);
          by[2] = ((((by[2] + 180) % 360) + 360) % 360) - 180;
          for (let k = 0; k < 4; k++) by.forEach((_, i) => {
            piece.v[i] += (-1500 * by[i] - 72 * piece.v[i]) * (dt / 4);
            by[i] += piece.v[i] * (dt / 4);
          });
          piece.at = by.map((value, i) => to[i] + value);
          // Its place moves about while it hangs in a hand: after a quarter of a second it is near enough.
          piece.v[3] += dt;
          if (piece.v[3] > 0.25 || (Math.hypot(by[0], by[1]) < 0.7 && Math.abs(by[2]) < 5)) this.fit(piece);
        }
        if (this.bony) moves = this.dangles(dt) || moves;
      }
      return super.settle(dt) || moves;
    }

    // Loose limbs, each on a weak spring: left behind by whatever the rest of it does, and knocking about after.
    dangles(dt) {
      const speed = [this.vx, this.vh, this.pose.hang];
      const jolt = this.sped ? speed.map((value, i) => clamp(value - this.sped[i], -500, 500)) : [0, 0, 0];
      this.sped = speed;
      const held = this.held_;
      let moves = false;
      Object.values(this.loose).forEach((limb, i) => {
        limb.forEach((s, k) => {
          if (held) s.v += k < 2 ? -jolt[k] * (k ? -0.3 : 0.3) * (0.8 + i * 0.12) : jolt[0] * (i % 2 ? 1.5 : 1.1) - jolt[2] * 6;
          const [stiff, damp] = held ? [150 + i * 25, 3.2] : [520, 13];
          for (let n = 0; n < 4; n++) {
            s.v += (-stiff * s.x - damp * s.v) * (dt / 4);
            s.x += s.v * (dt / 4);
          }
          const most = k < 2 ? 6 : 48;
          if (Math.abs(s.x) > most) [s.x, s.v] = [Math.sign(s.x) * most, s.v * -0.5];
          if (Math.abs(s.x) > 0.05 * (k < 2 ? 1 : 10) || Math.abs(s.v) > 3) moves = true;
          else if (!held) s.x = s.v = 0;
        });
      });
      return moves;
    }

    // Knocks them all loose for a moment.
    knocks(hard) {
      Object.values(this.loose).forEach((limb, i) => limb.forEach((s, k) => (s.v += (i % 2 ? 1 : -1) * hard * (k < 2 ? 1 : 7) * (k === 1 ? -0.7 : 1))));
    }

    paintLegs(plump) {
      if (!this.loose || !this.bony) return super.paintLegs(plump);
      const { pose } = this;
      const own = [pose.legs, pose.ears];
      pose.legs = ['fl', 'fr', 'hl', 'hr'].map((name, i) => pose.legs[i].map((value, k) => value + this.loose[name][k].x));
      super.paintLegs(plump);
      [pose.legs] = own;
    }

    paintHead(turn) {
      if (!this.loose || !this.bony) return super.paintHead(turn);
      const { pose } = this;
      const { ears } = pose;
      pose.ears += this.loose.ears[2].x * 0.45;
      super.paintHead(turn);
      pose.ears = ears;
    }

    fit(piece) {
      piece.off = false;
      piece.v = null;
      piece.el.style.display = 'none';
      if (piece.from) piece.from.style.visibility = '';
    }

    // Where a bone belongs, as its own part is drawn now: across, down and turned.
    belongs(name) {
      const { from } = this.pieces[name];
      if (!from) return [name === 'ribl' ? -12 : 12, -15, 0];
      const read = (from.getAttribute('transform') || '').match(/-?[\d.]+/g).map(Number);
      const ear = name.startsWith('ear');
      const [x, y, r] = [read[0], read[1], name === 'tail' ? 0 : read[2] || 0];
      return [x, y - (ear ? this.stilts + this.up : 0), r];
    }

    paint() {
      super.paint();
      if (!this.apart) return;
      for (const { el, from, off, at: [x, y, r], flip } of Object.values(this.pieces)) {
        if (!off) continue;
        if (from) from.style.visibility = 'hidden';
        el.style.display = '';
        set(el, 'transform', `translate(${n(x)} ${n(y - this.h)}) rotate(${n(r)})${flip ? ' scale(-1 1)' : ''}`);
      }
    }

    now(...acts) {
      this.held_ = false;
      this.whole();
      return super.now(...acts);
    }

    seize(...acts) {
      this.held_ = false;
      this.whole();
      return super.seize(...acts);
    }

    drop() {
      this.whole();
      super.drop();
    }

    hold() {
      super.hold();
      if (!this.apart) return;
      for (const piece of Object.values(this.pieces)) this.fit(piece);
      this.paint();
    }

    // There are no coins in it to lose: a splinter has to do.
    coin(x, y, vx, vy, options) {
      if (!this.bony || this.filling) return super.coin(x, y, vx, vy, options);
      return this.bit(SPLINTER, { x, y, vx, vy, g: 1000, life: 0.9, vr: 500, hold: true, ...options, flip: 0 });
    }

    // Carried, everything on it hangs by a thread and knocks against the rest.
    dangle(hand, taken) {
      const acts = super.dangle(hand, taken);
      if (!this.bony) return acts;
      const { on, f } = acts[0];
      acts[0].on = () => {
        on();
        this.held_ = true;
        this.sped = null;
      };
      acts[0].f = (u) => {
        f(u);
        // Its own kicking is gone; the bones hang by what is left to hold them.
        this.pose.legs = [[-1, 4, 0], [1, 4, 0], [-1, 3, 0], [1, 3, 0]];
        if (this.face === 'happy') this.face = 'chew';
      };
      return acts;
    }

    thrown(vx, vy, how) {
      if (!this.bony) return super.thrown(vx, vy, how);
      const speed = Math.hypot(vx, vy);
      this.held_ = true;
      let hit = null;
      const acts = super.thrown(vx, vy, {
        ...how,
        hit: (fell) => {
          how.hit?.(fell);
          if (fell > FALL || speed > THROW) hit ??= fell;
        },
        // It held: a rattle, and an ear that has to be caught.
        then: () => [...this.rattles(), this.do(() => this.next(...how.then(0)))],
      });
      const [act] = acts;
      const { f } = act;
      act.f = (u) => {
        f(u);
        if (hit === null || this.apart || this.act?.act !== act) return;
        // Here it ends, whatever way was still in it.
        act.d = this.act.t - 1e-6;
        this.queue = [];
        this.held_ = false;
        // The rest of that step has thrown it up again.
        this.h = this.under;
        const { spin } = this.pose;
        this.next(...this.breaks(spin, clamp(vx / 900, -1, 1), how.walls), this.do(() => this.next(...how.then(0.5))));
      };
      return acts;
    }

    rattles() {
      const ear = this.pieces.earr;
      const shakes = this.act_(0.5, 'chew', (u) => (this.pose.shake = Math.sin(u * 60) * 0.7 * (1 - u)), () => {
        this.held_ = false;
        this.knocks(70);
      });
      const pops = {
        d: 0.75,
        on: () => {
          this.face = 'wow';
          ear.home = this.belongs('earr');
          ear.off = true;
        },
        f: (u) => {
          const [x, y, r] = ear.home;
          ear.at = [x + Math.sin(u * Math.PI) * 5, y - 26 * Math.sin(Math.PI * u), r + 360 * smooth(u)];
          this.lookAt = [2, -4];
          if (u < 1) return;
          this.fit(ear);
          this.clicks(ear.home);
        },
      };
      return [shakes, pops, this.wait(0.4, 'happy', [0, 0]), this.plain()];
    }

    // A bone has gone home.
    clicks([x, y] = [0, -22]) {
      this.S.x = -0.09;
      this.S.v = 0;
      this.EV.v += 60;
      this.bit(BITS.pop, { x, y, life: 0.2, s0: 0.7, s1: 1.3 });
    }

    // Where it hits it goes to pieces. Its bones fly on the way it was going and come to rest in a heap, with its skull
    // on top. A silence; then back they go, one of them to the wrong place.
    breaks(spin, dir, [low, high]) {
      const { pieces } = this;
      const names = Object.keys(pieces);
      const upright = Math.round(spin / 360) * 360;
      // The heap keeps inside the app, however near its edge that is: its tail reaches further out than the rest.
      let slides = 0;
      const stops = {
        d: 0.06,
        raw: true,
        on: () => {
          this.face = 'squint';
          this.bit(BITS.pop, { y: -14, life: 0.16, s0: 2.4, s1: 3.4 });
        },
      };
      const hops = (v) => (v < 0.5 ? Math.sin((v / 0.5) * Math.PI) : v < 0.8 ? 0.34 * Math.sin(((v - 0.5) / 0.3) * Math.PI) : 0.1 * Math.sin(((v - 0.8) / 0.2) * Math.PI));
      const falls = {
        d: 0.95,
        raw: true,
        on: () => {
          this.face = 'dizzy';
          slides = clamp(this.x + dir * 40, low + 21, Math.max(low + 21, high - 29)) - this.x;
          for (const name of names) {
            const piece = pieces[name];
            // Picked up and thrown again before it was whole, it goes on from there.
            piece.start = piece.off ? piece.at : this.belongs(name);
            Object.assign(piece, { off: true, v: null, at: piece.start });
          }
          this.puff(3);
          this.burst(SPLINTER, 6, 105, { y: -16, life: 0.55, s1: 0.7, vr: 400, g: 300 });
          this.x0 = this.x;
        },
        f: (u) => {
          this.x = this.x0 + slides * (1 - (1 - u) ** 2);
          // Three hops each, the first one the highest; its skull is the last to come down.
          names.forEach((name, i) => {
            const { start: [x, y, r], x: tx, y: ty, r: tr, high: up } = pieces[name];
            const v = clamp(u * (1.34 - (i % 4) * 0.07), 0, 1);
            const wide = Math.sin(Math.PI * v) * (tx * 0.35 + dir * (8 + (i % 3) * 7));
            pieces[name].at = [mix(x, tx, smooth(v)) + wide, mix(y, ty, Math.min(1, v * 2)) - up * hops(v), mix(r, tr + (i % 2 ? 360 : -360), 1 - (1 - v) ** 2)];
          });
          this.up = 38 * hops(u) + LOW * Math.min(1, u * 2);
          this.pose.spin = mix(spin, upright - 13, smooth(Math.min(1, u * 1.15)));
          if (u >= 1) this.S.x = -0.12;
        },
      };
      const lies = (d, face, look) => ({
        d,
        raw: true,
        on: () => Object.assign(this, { face, lookAt: look }),
        f: () => {
          this.up = LOW;
          this.pose.spin = -13;
        },
      });
      // Its skull straightens itself first, or thinks it does.
      const wrong = (this.wrong_ = ['tail', 'fl', 'skull'].filter((name) => name !== this.wrong_)[Math.floor(Math.random() * (this.wrong_ ? 2 : 3))]);
      const over = wrong === 'skull' ? 180 : 0;
      const turns = (d, from, to, then) => ({
        d,
        raw: true,
        on: () => (this.face = 'squint'),
        f: (u) => {
          this.pose.spin = mix(from, to, smooth(u));
          // Up is down for as long as it is the wrong way round.
          this.up = mix(from === -13 ? LOW : TURNED, to === 180 ? TURNED : 0, u) + (from === -13 ? 5 : 15) * Math.sin(Math.PI * u) * Math.cos((this.pose.spin * Math.PI) / 180);
          if (u < 1) return;
          this.face = 'open';
          this.land(4);
          then?.();
        },
      });
      // Bones on their way back, one after the other. spot: where to, if not where they belong; stay: not held there yet.
      const back = (list, { spot, stay, d = 0.25, gap = 0.06 } = {}) => {
        const whole = d + gap * (list.length - 1);
        const goes = {};
        return {
          d: whole,
          raw: true,
          on: () => {
            for (const name of list) goes[name] = { from: pieces[name].at, to: spot || this.belongs(name) };
            this.lookAt = [clamp(pieces[list[0]].at[0] / 8, -3.5, 3.5), 3];
          },
          f: (u) => list.forEach((name, i) => {
            const go = goes[name];
            const v = clamp((u * whole - i * gap) / d, 0, 1);
            if (go.done || !v) return;
            const { from, to } = go;
            const turn = from[2] + ((((to[2] - from[2]) % 360) + 540) % 360) - 180;
            const w = smooth(v);
            pieces[name].at = [mix(from[0], to[0], w), mix(from[1], to[1], w) - 16 * Math.sin(Math.PI * v), mix(from[2], turn, w)];
            if (v < 1) return;
            go.done = true;
            if (!spot && !stay) this.fit(pieces[name]);
            this.clicks(to);
          }),
        };
      };
      const wags = (name, at) => ({
        ...this.act_(0.34, 'squint', (u) => {
          this.pose.shake = Math.sin(u * 50) * 1.8 * Math.sin(Math.PI * u);
          pieces[name].at = [at[0] + this.pose.shake * 1.6, at[1], at[2]];
        }),
        raw: true,
      });
      const pleased = [this.wait(0.28, 'happy', [0, 0])];
      // It is well content, until it notices.
      const notices = (look) => [this.wait(0.42, 'wow', look), this.wait(0.18, 'worry', look)];
      const LEGS = ['hl', 'hr', 'fl', 'fr'];
      const RIBS = ['ribl', 'ribr'];
      const EARS = ['earl', 'earr'];
      const TOP = [-3, -43, -90];
      const EAR = [-11, -35, -24];
      const ways = {
        tail: () => [back([...LEGS, ...RIBS]), back(['tail'], { spot: TOP }), ...pleased, ...notices([0, -4]), wags('tail', TOP), back(['tail', ...EARS])],
        fl: () => [back(['hl', 'hr', 'fr', ...RIBS]), back(['fl'], { spot: EAR }), ...pleased, ...notices([-3, -4]), wags('fl', EAR), back(['fl', 'tail', ...EARS])],
        skull: () => [back([...LEGS, ...RIBS], { stay: true }), ...pleased, ...notices([0, -4]), turns(0.42, 180, 360, () => LEGS.concat(RIBS).forEach((name) => this.fit(pieces[name]))), back(['tail', ...EARS])],
      };
      const shakes = this.act_(0.3, 'squint', (u) => (this.pose.shake = Math.sin(u * 50) * 1.2 * (1 - u)), () => this.knocks(45));
      return [
        stops,
        falls,
        lies(0.6, 'dizzy', [0, 0]),
        this.do(() => Object.assign(this, { face: 'open', blink: 0.12 })),
        lies(0.22, 'open', [0, 0]),
        lies(0.32, 'open', [-3.5, 2]),
        lies(0.32, 'open', [3.5, 2]),
        turns(0.24, -13, over),
        ...ways[wrong](),
        shakes,
        // As if nothing had happened.
        this.wait(0.35, 'bliss', [0, 0]),
        this.do(() => {
          this.rest();
          this.face = null;
        }),
      ];
    }
  };
}
