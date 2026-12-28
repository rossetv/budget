'use strict';
// The piggy's longer plays, and how it answers a hand: poked, tickled, held, thrown and led about. Each gives acts,
// as in piggy.js. Whatever one puts on or turns is part of the pose, so that a play cut short leaves nothing behind.
{
  const { BITS } = PiggyArt;
  const { GRAVITY, SLOT, clamp, smooth, easeOut } = Piggy;
  const TAU = Math.PI * 2;

  const mix = (from, to, u) => from + (to - from) * u;
  // An act that is over by its own reckoning ends a hair before now, so that no rounding brings it round again.
  const TINY = 1e-6;
  // How far into its part from a to b a play is, 0 to 1.
  const part = (u, a, b) => clamp((u - a) / (b - a), 0, 1);
  // Up to 1 within the first bit, and down to 0 within the last.
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));
  // Past its end and back to it.
  const overshoot = (u) => 1 + 2.7 * (u - 1) ** 3 + 1.7 * (u - 1) ** 2;
  // Calls each work once, as the play passes its moment.
  const cues = (...all) => {
    let done = 0;
    return (u) => {
      for (; done < all.length && u >= all[done][0]; done++) all[done][1]();
    };
  };

  Object.assign(Piggy.prototype, {
    // An act of d seconds shaped by f, which stands straight again at its end.
    act_(d, face, f, on) {
      return {
        d,
        on: () => {
          if (face !== undefined) this.face = face;
          on?.();
        },
        f: (u) => {
          f(u);
          if (u >= 1) this.rest();
        },
      };
    },

    // Back to the face of its mood.
    plain() {
      return this.wait(0.05, null, [0, 0]);
    },

    // ---- of its own accord

    blep() {
      return [this.act_(1.5, 'blep', (u) => (this.pose.roll = 5 * swell(u))), this.plain()];
    },

    wink() {
      const f = (u) => {
        this.pose.roll = -7 * swell(u, 0.25);
        this.pose.nod = 1.2 * swell(u, 0.25);
      };
      return [this.act_(0.75, 'wink', f, () => this.bit(BITS.sparkle, { x: 17, y: -30, vx: 12, vy: -16, life: 0.55, vr: 200, s0: 1.2, s1: 0.2 })), this.plain()];
    },

    // Low in front and long, then up on its toes, trembling.
    stretch() {
      const f = (u) => {
        const low = swell(part(u, 0, 0.5), 0.3);
        const tall = swell(part(u, 0.45, 1), 0.3);
        this.pose.sq = -0.2 * low + 0.17 * tall;
        this.pose.nod = 3 * low - 3 * tall;
        this.pose.shake = tall > 0.9 ? Math.sin(u * 230) * 0.5 : 0;
        this.pose.ears = 22 * low - 10 * tall;
        this.pose.legs = [[-4 * low, 0], [4 * low, 0], [-2 * low, 0], [2 * low, 0]];
      };
      return [this.act_(1.7, 'shut', f), this.plain()];
    },

    // Round and round on its toes, and a bow to end it.
    pirouette(turns = 2) {
      const cue = cues(
        [0.2, () => this.burst(BITS.gleam, 5, 60, { y: -24, life: 0.6 })],
        [0.55, () => this.burst(BITS.sparkle, 6, 70, { y: -24, life: 0.6, from: 0.5 })],
      );
      const wind = this.act_(0.22, 'bliss', (u) => {
        this.pose.sq = -0.12 * smooth(u);
        this.pose.yaw = -0.45 * smooth(u);
      });
      const spin = this.act_(0.42 * turns + 0.35, 'bliss', (u) => {
        cue(u);
        this.pose.yaw = mix(-0.45, turns * TAU, smooth(u));
        this.pose.sq = 0.12 * swell(u, 0.3);
        this.up = 3 * swell(u, 0.2);
        this.pose.legs = [[4 * swell(u), 0], [-4 * swell(u), 0], [5 * swell(u), 0], [-5 * swell(u), 0]];
        if (u >= 1) this.up = 0;
      });
      const bow = this.act_(0.6, 'happy', (u) => {
        this.pose.nod = 4 * swell(u, 0.35);
        this.pose.sq = -0.08 * swell(u, 0.35);
      });
      return [wind, spin, bow, this.plain()];
    },

    // A jump that turns about its height.
    twirl(high = 30) {
      const acts = this.leap(0, high);
      const flight = acts.find((act) => act.flies);
      const { f } = flight;
      flight.f = (u) => {
        f(u);
        this.pose.yaw = u >= 1 ? 0 : TAU * smooth(u);
      };
      return [...acts, this.wait(0.35, 'happy'), this.plain()];
    },

    // Its hooves over its eyes, and there it is again.
    peekaboo() {
      const cover = (a, u) => {
        const shy = Math.sin(u * 60) * 0.4 * a;
        this.pose.legs = [[-2 * a + shy, -17 * a, 10 * a], [2 * a + shy, -17 * a, -10 * a], [0, 0], [0, 0]];
        this.pose.sq = -0.07 * a;
        this.pose.ears = 26 * a;
      };
      const shut = { d: 0.18, on: () => (this.face = 'shut'), f: (u) => cover(smooth(u), 0) };
      const hidden = { d: 0.75, f: (u) => cover(1, u) };
      const open = this.act_(0.2, 'happy', (u) => cover(1 - overshoot(u), 0), () => {
        this.S.x = 0.14;
        this.EV.v -= 240;
        this.burst(BITS.pop, 1, 0, { y: -46, life: 0.3, s0: 0.8, s1: 1.7, vr: 0 });
        this.sparkle(-17, -34);
        this.sparkle(17, -34);
      });
      return [shut, hidden, open, this.wait(0.6, 'happy'), this.plain()];
    },

    // Three coins from its slot, over its head, and back into it one after the other.
    juggle() {
      const [beat, high] = [0.27, 40];
      const flight = beat * 3;
      const throws = 7;
      const d = beat * (throws + 3);
      let x0;
      let next = 0;
      // From one hoof to the other and back, each coin a beat behind the one before.
      const way = (n) => (age) => {
        const p = age / flight;
        const i = Math.floor(p);
        const q = p - i;
        const side = (i + n) % 2 ? 1 : -1;
        return [x0 + side * (13 - 26 * q), -15 - 4 * high * q * (1 - q)];
      };
      const coin = (n) =>
        this.coin(0, SLOT, 0, 0, { path: way(n), life: flight * 2 + 0.02, done: () => this.busy && this.drop_(n) });
      const f = (u) => {
        const t = u * d;
        while (next < 3 && t >= next * beat) {
          coin(next++);
          this.S.v += 1.2;
        }
        const live = swell(u, 0.1);
        const p = (t / beat) % 2;
        const [left, right] = [Math.max(0, Math.sin(p * Math.PI)), Math.max(0, -Math.sin(p * Math.PI))];
        this.pose.legs = [[-3 * live, -(5 + left * 5) * live, 24 * live], [3 * live, -(5 + right * 5) * live, -24 * live], [0, 0], [0, 0]];
        this.pose.sway = Math.sin(p * Math.PI) * 1.6 * live;
        this.lookAt = [Math.sin(p * Math.PI) * 3 * live, -3.5 * live];
      };
      const on = () => {
        x0 = this.x;
        next = 0;
      };
      return [this.act_(d, 'open', f, on), this.wait(0.55, 'happy', [0, 0]), this.plain()];
    },

    // A juggled coin on its last way, up and into the slot.
    drop_(n) {
      const side = n % 2 ? 1 : -1;
      const [vy, g] = [-330, 1000];
      const time = (-vy + Math.sqrt(vy * vy + 2 * g * (SLOT + 15))) / g;
      this.coin(-side * 13, -15, (side * 13) / time, vy, { life: time, done: () => this.busy && this.gulp() });
    },

    // Blown up and up, until it bursts over its nose.
    chew() {
      const f = (u) => (this.pose.nod = Math.sin(u * TAU * 3) * 0.8);
      return [this.act_(0.8, 'chew', f)];
    },
    gum() {
      const blow = {
        d: 1.9,
        on: () => (this.face = 'blow'),
        f: (u) => {
          // In breaths.
          const puffs = (Math.floor(u * 3) + easeOut((u * 3) % 1)) / 3;
          this.pose.gum = u >= 1 ? 0 : 0.15 + 1.95 * puffs;
          this.pose.cross = Math.min(1, u * 2);
          this.pose.sq = 0.06 * Math.sin(((u * 3) % 1) * Math.PI);
          this.pose.nod = -2 * u;
        },
      };
      const burst = this.act_(0.5, 'wow', (u) => (this.pose.shake = Math.sin(u * 40) * 1.6 * (1 - u)), () => {
        this.pose.gum = 0;
        this.S.x = -0.16;
        this.EV.v -= 320;
        this.burst(BITS.dot('#ff8fb5'), 9, 120, { y: -14, g: 300, life: 0.55, s0: 1.2, s1: 0.4 });
        this.bit(BITS.ring, { y: -14, life: 0.3, s0: 0.8, s1: 3.2 });
      });
      return [...this.chew(), blow, burst, this.wait(0.8, 'blep'), this.plain()];
    },

    // One comes by, sits down on its nose, and tickles.
    butterfly() {
      const side = Math.random() < 0.5 ? -1 : 1;
      const nose = [0, -23];
      let away;
      const flight = (x, y, beat, tilt = 0) => {
        this.pose.visitor = [x, y - this.h, tilt, beat];
        this.lookAt = [clamp(x / 8, -3.5, 3.5), clamp((y + 23) / 7, -4, 2)];
      };
      const comes = {
        d: 2.3,
        on: () => (this.face = null),
        f: (u) => {
          const a = u * TAU * 1.25;
          const far = 1 - smooth(u);
          const x = side * far * (70 * (1 - u) + 24 * Math.cos(a));
          const y = nose[1] - 30 * far * (0.7 + 0.6 * Math.sin(a)) + Math.sin(u * 40) * 1.6 * far;
          flight(x, y, 15, side * Math.sin(a) * 18 * far);
        },
      };
      const sits = {
        d: 1.5,
        f: (u) => {
          flight(nose[0], nose[1] + 1.2 * Math.sin(u * 9), 3.4);
          this.lookAt = [0, 2];
          this.pose.cross = smooth(part(u, 0, 0.15));
          if (u > 0.55) this.N.v += Math.sin(u * 200) * 1.8;
        },
      };
      const winds = {
        d: 0.55,
        on: () => (this.face = 'squint'),
        f: (u) => {
          this.pose.nod = -3.5 * smooth(u);
          this.S.x = 0.1 * smooth(u);
          this.S.v = 0;
          flight(nose[0], nose[1] - 3.5 * smooth(u), 6);
        },
      };
      const sneezes = this.act_(
        0.9,
        'wow',
        (u) => {
          const x = away * easeOut(u) * 95;
          flight(x, nose[1] - 80 * u - Math.sin(u * 20) * 4, 24, away * 24);
          this.pose.nod = 4 * (1 - easeOut(Math.min(1, u * 4)));
        },
        () => {
          away = -side;
          this.S.x = -0.2;
          this.N.v = 12;
          this.E.v += 260;
          this.puff(3, -12);
        },
      );
      return [comes, sits, winds, sneezes, this.wait(0.7, 'bliss', [0, 0]), this.plain()];
    },

    sing() {
      const notes = cues(...[0.08, 0.24, 0.4, 0.56, 0.72, 0.88].map((at, i) => [
        at,
        () => this.bit(i % 2 ? BITS.note : BITS.notes, { x: i % 2 ? 15 : -15, y: -30, vx: i % 2 ? 11 : -11, vy: -30, life: 1.3, sway: 6, s0: 0.4, s1: 1.25, pop: true }),
      ]));
      const f = (u) => {
        notes(u);
        const beat = Math.sin(u * TAU * 3);
        this.pose.roll = 8 * beat * swell(u);
        this.pose.sway = 2.4 * beat * swell(u);
        this.pose.nod = -1.6 * Math.abs(beat);
        this.pose.sq = 0.05 * Math.abs(Math.cos(u * TAU * 3)) * swell(u);
        this.pose.legs = [[0, beat > 0.5 ? -2.5 : 0], [0, beat < -0.5 ? -2.5 : 0], [0, 0], [0, 0]];
      };
      return [this.act_(2.6, 'happy', f), this.plain()];
    },

    // Down come the shades.
    cool() {
      const wear = (drop) => Object.assign(this.pose, { prop: 'shades', drop });
      let landed = false;
      const down = {
        d: 0.5,
        on: () => {
          this.lookAt = [0, -4];
          landed = false;
        },
        f: (u) => {
          wear(46 * (1 - u * u));
          if (u < 1 || landed) return;
          landed = true;
          this.S.x = -0.11;
          this.EV.v += 120;
          this.lookAt = [0, 0];
          this.face = 'cool';
        },
      };
      const nods = {
        d: 2,
        f: (u) => {
          wear(0);
          this.pose.nod = 1.8 * Math.max(0, Math.sin(u * TAU * 4));
          this.pose.roll = -5 * swell(u, 0.1);
          this.pose.sq = -0.03 * Math.max(0, Math.sin(u * TAU * 4));
          this.pose.glint = u > 0.35 && u < 0.7 ? part(u, 0.35, 0.7) : -1;
        },
      };
      const off = this.act_(0.35, 'wink', (u) => {
        wear(50 * u * u);
        this.pose.glint = -1;
      });
      return [down, nods, off, this.wait(0.4, 'wink'), this.plain()];
    },

    // A little way along at its leisure, a sniff at the ground there, and back.
    stroll() {
      const [near, far] = this.range || [this.x, this.x];
      const from = this.x;
      const dir = from - near > far - from ? -1 : 1;
      const to = clamp(from + dir * (45 + Math.random() * 90), near, far);
      if (Math.abs(to - from) < 20) return this.sniff(dir);
      return [
        ...this.go(to, 46), ...this.sniff(dir), this.wait(0.5, null, [dir * 3, -2]), this.wait(0.1, null, [0, 0]),
        this.do(() => this.next(...this.go(from, 46 + Math.random() * 60))),
      ];
    },

    // Down on its haunches for a while, to look about.
    sit() {
      const f = (u) => {
        const a = swell(u, 0.1);
        this.pose.sq = -0.09 * a;
        this.pose.legs = [[1.5 * a, 0], [-1.5 * a, 0], [-6 * a, 0, -22 * a], [6 * a, 0, 22 * a]];
        this.pose.roll = Math.sin(u * 9) * 2 * a;
        this.lookAt = u > 0.95 ? [0, 0] : u < 0.35 ? [-3, -2.5] : u < 0.7 ? [3, -1.5] : [0, -1];
      };
      return [this.act_(3.4, 'open', f), this.plain()];
    },

    // Sitting, a hoof goes at the itch behind its ear.
    scratch() {
      const f = (u) => {
        const a = swell(u, 0.12);
        const quick = Math.sin(u * 105);
        this.pose.sq = -0.07 * a;
        this.pose.wave = a * (0.92 + quick * 0.09);
        this.pose.roll = (10 + quick * 1.8) * a;
        this.pose.sway = -2 * a;
        this.pose.legs = [[-1 * a, 0], [5 * a, -10 * a], [-5 * a, 0, -18 * a], [4 * a, 0, 16 * a]];
        if (a > 0.9) {
          this.earOnly = 1;
          this.flick = Math.max(this.flick, 0.5);
        }
      };
      return [this.act_(1.9, 'bliss', f), ...this.shakeOff()];
    },

    // A coin let roll along the ground, caught up with, and put back where it belongs.
    football() {
      const [near, far] = this.range || [this.x, this.x];
      const dir = this.x - near > far - this.x ? -1 : 1;
      const way = clamp(80 + Math.random() * 70, 0, (dir > 0 ? far - this.x : this.x - near) - 14);
      if (way < 45) return this.stroll();
      const from = this.x;
      const g = 1000;
      let coin;
      const kick = this.act_(0.34, 'star', (u) => {
        this.pose.legs = [[dir < 0 ? -8 * Math.sin(Math.PI * u) : 0, -3 * Math.sin(Math.PI * u), dir < 0 ? 40 * Math.sin(Math.PI * u) : 0], [dir > 0 ? 8 * Math.sin(Math.PI * u) : 0, -3 * Math.sin(Math.PI * u), dir > 0 ? -40 * Math.sin(Math.PI * u) : 0], [0, 0], [0, 0]];
        if (!coin && u > 0.4) {
          // It rolls, slower and slower, turning by the way it makes.
          const x0 = from + dir * 12;
          const life = way / 75;
          const at = (age) => way * (1 - (1 - clamp(age / life, 0, 1)) ** 2);
          coin = this.bit(BITS.COIN, { path: (age) => [x0 + dir * at(age), -5], life: 9, hold: true, r: 0, turn: (age) => (dir * at(age) * 360) / (TAU * 5) });
          this.dust(dir);
        }
      }, () => (coin = null));
      const out = this.do(() => {
        this.S.x = -0.12;
        this.coin(0, SLOT, dir * 24, -150, { life: 0.5, g });
      });
      const pounce = this.do(() => this.next(...this.go(from + dir * (way - 24)), this.wait(0.22, 'squint', [dir * 3, 3]), ...this.leap(dir * 34, 17), this.do(() => {
        if (coin && !coin.gone) Object.assign(coin, { path: null, home: 0.01, age: 0.02, turn: null, done: () => this.gulp() });
      }), this.wait(0.6, 'happy', [0, 0]), this.plain(), this.do(() => this.next(...this.go(from)))));
      return [out, this.wait(0.5, 'wow', [dir * 3, 3]), kick, this.wait(0.35, 'star', [dir * 3.5, 2]), pounce];
    },

    // ---- to a tap

    // It feels every touch at once, whatever it then does about it: pushed in, and away from the finger.
    poke(dx = 0, y = -20) {
      this.wake();
      this.S.v -= 3.2;
      this.E.v += clamp(-dx, -14, 14) * 16;
      this.EV.v += y < -30 ? 260 : 90;
      this.N.v += 2.5;
      this.W.v += dx * 8;
    },

    // On the nose.
    boop() {
      const f = (u) => {
        this.pose.nod = 1.4 * (1 - u);
        this.pose.cross = swell(u, 0.2);
        this.pose.sq = -0.05 * (1 - u);
      };
      const on = () => {
        this.N.x = -0.24;
        this.N.v = 0;
        this.S.x = -0.12;
        this.lookAt = [0, 2.5];
        this.bit(BITS.ring, { x: 1, y: -17, life: 0.34, s0: 1.2, s1: 3.4 });
      };
      return [this.act_(0.75, 'blow', f, on), this.act_(0.8, 'blep', (u) => (this.pose.roll = 6 * swell(u)), () => (this.lookAt = [0, 0])), this.plain()];
    },

    // Tickled, it cannot stand still; the longer it goes on, the less.
    giggle(much = 1) {
      const d = 0.7 + much * 0.25;
      const f = (u) => {
        const a = swell(u, 0.2) * Math.min(1.5, 0.7 + much * 0.25);
        const quick = Math.sin(u * d * 46);
        this.pose.shake = quick * 1.5 * a;
        this.pose.roll = Math.sin(u * d * 13) * 9 * a;
        this.pose.sq = quick * 0.035 * a;
        this.pose.ears = 14 * a + quick * 6 * a;
        const kick = Math.sin(u * d * 38) * 3 * a;
        this.pose.legs = [[0, Math.min(0, kick)], [0, Math.min(0, -kick)], [0, Math.min(0, -kick)], [0, Math.min(0, kick)]];
        this.pose.flush = 0.35 * a;
      };
      return [this.act_(d, 'giggle', f), this.wait(0.25, 'happy'), this.plain()];
    },

    // Round after its own tail, which gets away each time.
    chaseTail() {
      const once = (d) =>
        this.act_(d, 'open', (u) => {
          this.pose.yaw = TAU * smooth(u);
          this.up = 3 * Math.sin(Math.PI * u);
          this.pose.legs = [[0, -3 * Math.sin(u * 20)], [0, 3 * Math.min(0, Math.sin(u * 20))], [0, 0], [0, 0]];
          if (u >= 1) this.up = 0;
        });
      const sees = this.wait(0.35, 'wow', [4, 2]);
      return [sees, once(0.6), once(0.42), once(0.34), once(0.34), ...this.dazed(1)];
    },

    // Quick feet.
    tap() {
      let steps = 0;
      const f = (u) => {
        const p = u * 12;
        const i = Math.floor(p);
        const lift = -4.5 * Math.sin(Math.PI * (p - i));
        this.pose.legs = [[0, i % 2 ? lift : 0], [0, i % 2 ? 0 : lift], [0, i % 2 ? 0 : lift * 0.6], [0, i % 2 ? lift * 0.6 : 0]];
        this.up = 1.4 * Math.sin(Math.PI * (p - i));
        this.pose.sway = Math.sin(u * TAU * 1.5) * 3;
        if (i !== steps) {
          steps = i;
          this.dust(i % 2 ? -1 : 1);
          if (i % 4 === 2) this.bit(BITS.note, { x: i % 8 === 2 ? 16 : -16, y: -32, vy: -34, life: 1, sway: 5, s0: 0.4, s1: 1.1, pop: true });
        }
        if (u >= 1) this.up = 0;
      };
      return [this.act_(1.6, 'happy', f, () => (steps = 0)), this.plain()];
    },

    // Enough is enough: steam out of its ears, its back turned, a look round, and all is forgiven.
    huff() {
      let blown = 0;
      const boils = this.act_(
        0.95,
        'cross',
        (u) => {
          this.pose.flush = smooth(Math.min(1, u * 1.6));
          this.pose.shake = Math.sin(u * 95) * 1.3 * u;
          this.pose.sq = -0.08 + 0.12 * u;
          this.pose.ears = -8 * u;
          for (; blown < 5 && u > 0.35 + blown * 0.12; blown++) {
            for (const side of [-1, 1]) this.bit(BITS.steam, { x: side * 16, y: -43, vx: side * (20 + ((blown * 7) % 5) * 5), vy: -34 - blown * 3, life: 0.75, sway: 5, s0: 0.4, s1: 1.9 });
          }
        },
        () => (blown = 0),
      );
      const turn = (from, to, d, face) => ({
        d,
        on: () => (this.face = face),
        f: (u) => {
          this.pose.yaw = mix(from, to, smooth(u));
          this.pose.sq = -0.05 * Math.sin(Math.PI * u);
        },
      });
      const sulks = {
        d: 1.15,
        f: (u) => {
          this.pose.yaw = Math.PI;
          this.pose.legs = [[0, 0], [0, u > 0.25 && u < 0.7 ? -3 * Math.abs(Math.sin(u * 40)) : 0], [0, 0], [0, 0]];
        },
      };
      const peeks = turn(Math.PI, TAU - 0.95, 0.32, 'open');
      const thinks = { d: 0.55, f: () => (this.pose.yaw = TAU - 0.95) };
      const back = turn(TAU - 0.95, TAU, 0.24, 'bliss');
      return [boils, turn(0, Math.PI, 0.26, 'cross'), sulks, peeks, thinks, back, ...this.love()];
    },

    // Stars round its head until the world stands still, and a good shake.
    dazed(much = 1) {
      const d = 0.9 + much * 0.5;
      const f = (u) => {
        const a = smooth(Math.min(1, (1 - u) * 3));
        this.pose.stars = smooth(Math.min(1, u * 6)) * a;
        this.pose.roll = Math.sin(u * d * 7) * 8 * a;
        this.pose.sway = Math.sin(u * d * 7 + 1) * 3.4 * a;
        this.pose.nod = Math.cos(u * d * 7) * 1.4 * a;
      };
      return [this.act_(d, 'dizzy', f), ...this.shakeOff()];
    },

    // As a wet dog does.
    shakeOff() {
      const f = (u) => {
        const a = Math.sin(Math.PI * u);
        const quick = Math.sin(u * TAU * 7);
        this.pose.roll = quick * 9 * a;
        this.pose.shake = quick * 1.6 * a;
        this.pose.ears = 20 * a;
        this.E.x = -quick * 24 * a;
        this.E.v = 0;
      };
      return [this.act_(0.55, 'squint', f), this.wait(0.35, 'bliss', [0, 0]), this.plain()];
    },

    // It has had it: a hoof to its brow, over it goes, and lies there with its legs up. Then it peeks.
    faint() {
      const reels = {
        d: 0.8,
        on: () => (this.face = 'dizzy'),
        f: (u) => {
          this.pose.roll = Math.sin(u * 12) * 9 * u;
          this.pose.sway = Math.sin(u * 12) * 3 * u;
          this.pose.legs = [[0, 0], [-3 * u, -19 * smooth(Math.min(1, u * 2)), -28 * u], [0, 0], [0, 0]];
        },
      };
      const topples = {
        d: 0.42,
        on: () => {
          this.rest();
          this.face = 'shut';
        },
        f: (u) => {
          this.pose.spin = 180 * u * u;
          this.pose.ears = 62 * u;
          this.h = u >= 1 ? 0 : 7 * Math.sin(Math.PI * u);
          if (u >= 1) this.land(14);
        },
      };
      const stiff = (more) => {
        this.pose.spin = 180;
        this.pose.ears = 62;
        this.pose.legs = [[1, 0, more], [-1, 0, -more], [1, 0, more], [-1, 0, -more]];
      };
      // A last twitch.
      const lies = { d: 1.7, f: (u) => stiff(u > 0.3 && u < 0.42 ? Math.sin(u * 160) * 12 : 0) };
      const peeks = { d: 0.7, on: () => (this.face = 'wink'), f: () => stiff(0) };
      const shuts = { d: 0.5, on: () => (this.face = 'shut'), f: () => stiff(0) };
      return [reels, topples, lies, peeks, shuts, this.do(() => this.next(...this.upright(180, false))), ...this.giggle(2)];
    },

    // Up under something with its head, which hit() is told of, and down again.
    bump(high, hit) {
      // At every size it reaches what it is up to.
      const acts = this.leap(0, high, 0, 0, true);
      const flight = acts.find((act) => act.flies);
      const { f } = flight;
      const top = Math.sqrt((2 * high) / GRAVITY) / flight.d;
      let done = false;
      flight.f = (u) => {
        f(u);
        if (done || u < top) return;
        done = true;
        this.S.x = -0.2;
        this.EV.v += 260;
        this.face = 'squint';
        this.burst(BITS.star, 5, 80, { y: -44, life: 0.4, s0: 0.8 });
        hit();
      };
      return [...acts, this.wait(0.2, 'happy')];
    },

    // Up to a ledge too high for one jump: it catches the edge with its front hooves, scrabbles, and heaves itself
    // over. from: how far below the ledge it starts, as a height.
    clamber(dx, from) {
      const hangs = -17;
      const rising = Math.sqrt((2 * (hangs - from)) / Piggy.GRAVITY);
      const dir = Math.sign(dx) || 1;
      let x0;
      const crouch = {
        d: 0.15,
        on: () => {
          x0 = this.x;
          if (Math.abs(dx) > 14) this.going = dir * 0.55;
          this.lookAt = [dir, -4];
        },
        f: (u) => {
          this.S.x = -0.26 * smooth(u);
          this.S.v = 0;
        },
      };
      const jumps = {
        d: rising,
        on: () => {
          this.S.x = 0.12;
          this.S.v = 0.6;
          this.puff(2);
        },
        f: (u) => {
          const left = rising * (1 - u);
          this.h = hangs - (Piggy.GRAVITY * left * left) / 2;
          this.x = x0 + dx * u;
          const up = smooth(clamp((u - 0.35) / 0.65, 0, 1));
          this.pose.legs = [[-2, -13 * up, 24 * up], [2, -13 * up, -24 * up], [-2, 2, 14], [2, 2, -14]];
        },
      };
      const scrabbles = this.act_(0.4, 'squint', (u) => {
        const kick = Math.sin(u * 34);
        this.h = hangs - 2.5 * Math.sin(Math.PI * Math.min(1, u * 2)) + 3 * u;
        this.pose.roll = kick * 3.5;
        this.pose.legs = [[-2, -13, 24], [2, -13, -24], [-1, 1 + kick * 3.5, 12 + kick * 16], [1, 1 - kick * 3.5, -12 + kick * 16]];
        if (Math.random() < 0.12) this.bit(BITS.crumb, { x: (Math.random() - 0.5) * 26, y: -14, vy: 20, g: 700, life: 0.5 });
      }, () => {
        this.S.x = 0.13;
        this.under = null;
      });
      const heaves = {
        d: 0.24,
        f: (u) => {
          const s = smooth(u);
          this.h = u >= 1 ? 0 : mix(hangs + 3, 5 * Math.sin(Math.PI * s), s);
          this.pose.roll = dir * 13 * Math.sin(Math.PI * u);
          this.pose.legs = [[-2 * (1 - s), -13 * (1 - s), 24 * (1 - s)], [2 * (1 - s), -13 * (1 - s), -24 * (1 - s)], [0, -5 * Math.sin(Math.PI * s), 0], [0, -5 * Math.sin(Math.PI * s), 0]];
        },
      };
      const stands = this.do(() => {
        this.rest();
        this.h = this.under = 0;
        this.land(5);
        this.face = null;
      });
      return [crouch, jumps, scrabbles, heaves, stands];
    },

    // ---- hungry, fat, and dressed

    // A moth comes out of its slot, and goes.
    moth() {
      const side = Math.random() < 0.5 ? -1 : 1;
      const { x, h } = this;
      const path = (age) => [x + side * (age * 15 + Math.sin(age * 5) * 9), -39 - h - age * 30 + Math.sin(age * 9) * 4];
      this.bit(BITS.moth, { path, life: 2.4, r: 0, turn: (age) => Math.sin(age * 30) * 20, s0: 0.5, s1: 0.95 });
    },

    // Its belly rumbles: it looks down at it, and then up, to see whether anyone else heard.
    rumble() {
      const growl = this.act_(1.1, 'plead', (u) => {
        const a = swell(u, 0.2);
        this.pose.shake = Math.sin(u * 95) * 0.9 * a;
        this.pose.sq = Math.sin(u * 47) * 0.03 * a - 0.03 * a;
        this.lookAt = [0, 4];
      }, () => {
        for (const side of [-1, 1]) this.bit(BITS.wave, { x: side * 6, y: -9, life: 0.7, s0: 0.3, s1: 0.8 });
      });
      const empty = this.do(() => this.moth());
      return [growl, this.wait(0.3, 'plead', [0, -3]), empty, this.wait(1.5, 'plead', [2, -4]), this.wait(0.7, 'plead', [0, 0]), this.plain()];
    },

    // It bounces its belly, which goes on by itself.
    jiggle() {
      const bounce = this.act_(0.9, 'bliss', (u) => {
        const a = swell(u, 0.15);
        this.pose.sq = Math.sin(u * TAU * 3) * 0.11 * a;
        this.pose.roll = Math.sin(u * TAU * 1.5) * 5 * a;
      });
      const shines = this.do(() => {
        this.S.v = 2.4;
        this.burst(BITS.gleam, 4, 46, { y: -26, life: 0.6 });
      });
      return [bounce, shines, this.wait(0.8, 'happy'), this.plain()];
    },

    // Twice round behind a cloud, and it comes out dressed as something else.
    change(name) {
      let dressed;
      const whirl = this.act_(
        0.85,
        'bliss',
        (u) => {
          this.pose.yaw = smooth(u) * TAU * 2;
          this.pose.sq = 0.1 * swell(u, 0.2);
          this.up = 3 * swell(u, 0.2);
          if (u >= 1) this.up = 0;
          if (dressed || u < 0.5) return;
          dressed = true;
          this.wear(name);
          for (let i = 0; i < 7; i++) {
            const a = (i / 7) * TAU;
            this.bit(BITS.puff, { x: Math.cos(a) * 13, y: -20 + Math.sin(a) * 13, vx: Math.cos(a) * 42, vy: Math.sin(a) * 30, life: 0.55, s0: 1.2, s1: 2.6 });
          }
          this.burst(BITS.sparkle, 6, 80, { y: -26, life: 0.6 });
        },
        () => (dressed = false),
      );
      return [whirl, this.do(() => this.tip(140)), this.wait(0.7, 'happy'), this.plain()];
    },

    // Its hat is knocked up in the air, and it waits for it to come down.
    doff() {
      return [
        this.do(() => {
          this.S.x = -0.16;
          this.tip(265);
        }),
        this.wait(0.55, 'wow', [0, -4]), this.wait(0.45, 'squint', [0, 0]), this.wait(0.4, 'happy'), this.plain(),
      ];
    },

    // Out of its grasp altogether, spinning.
    loseHat(vx, vy) {
      const art = PiggyClothes.HATS[this.wears.hat];
      if (!art || this.lost || this.wears.hat === 'helmet') return;
      this.lost = true;
      this.bit(art, { x: 0, y: -40, vx: vx * 0.35, vy: -Math.max(160, vy * 0.6), g: 900, r: 0, vr: Math.sign(vx || 1) * 420, life: 1.5, hold: true });
    },
    findHat() {
      if (!this.lost) return;
      Object.assign(this, { lost: false, hatH: 74, hatV: 0 });
      this.sparkle(0, -70);
      this.wake();
    },

    // One acorn too many.
    burp() {
      const swells = this.act_(0.75, 'shut', (u) => {
        this.F.v += 0.35 * u;
        this.pose.sq = 0.09 * smooth(u);
        this.pose.nod = -2 * u;
      });
      const out = this.act_(0.42, 'wow', (u) => {
        this.pose.sq = -0.1 * Math.sin(Math.PI * u);
        this.pose.nod = -3 * Math.sin(Math.PI * u);
        this.pose.roll = Math.sin(u * 40) * 2 * (1 - u);
      }, () => {
        this.S.x = -0.16;
        this.N.v = 7;
        for (let i = 0; i < 4; i++) this.bit(BITS.steam, { x: (i - 1.5) * 3, y: -15, vx: (i - 1.5) * 16, vy: -34 - i * 6, life: 0.8, s0: 0.35, s1: 1.25 });
      });
      return [swells, out, this.wait(0.45, 'wow'), ...this.giggle(1)];
    },

    // Oink.
    oink() {
      const snort = (i) => this.act_(0.24, 'open', (u) => {
        this.pose.nod = -3.4 * Math.sin(Math.PI * u);
        this.pose.sq = 0.06 * Math.sin(Math.PI * u);
      }, () => {
        this.N.x = 0.2;
        this.N.v = 6;
        for (const side of [-1, 1]) this.bit(BITS.steam, { x: side * 5, y: -17, vx: side * 24, vy: 10 - i * 4, life: 0.42, s0: 0.25, s1: 0.85 });
      });
      return [snort(0), this.wait(0.07), snort(1), this.wait(0.5, 'happy'), this.plain()];
    },

    // Coins from above, a dance among them, and every one of them home again.
    rain() {
      let fell = 0;
      const falls = this.act_(1.1, 'star', (u) => {
        this.lookAt = [Math.sin(u * 12) * 3, -4];
        for (; fell < 16 && u * 16 >= fell; fell++) {
          const x = (((fell * 53) % 100) / 100 - 0.5) * 150;
          this.coin(x, -210 - ((fell * 37) % 60), 0, 60, { ground: true, bounce: 0.45, rest: -4, home: 1.9 + (fell % 8) * 0.12, life: 6, done: () => this.gulp() });
        }
      }, () => (fell = 0));
      return [this.wait(0.2, 'wow', [0, -4]), falls, this.do(() => (this.lookAt = [0, 0])), ...this.cool(), this.wait(0.6, 'star'), ...this.twirl(26)];
    },

    // Something to eat, once it is standing over it.
    munch(what = 'acorn') {
      let bites = 0;
      const lifts = {
        d: 0.22,
        on: () => {
          this.face = 'star';
          bites = 0;
        },
        f: (u) => Object.assign(this.pose, { prop: what, open: 1, drop: -6 * (1 - smooth(u)), nod: 3 * (1 - u) }),
      };
      const eats = this.act_(1.15, 'chew', (u) => {
        Object.assign(this.pose, { prop: u < 0.72 ? what : '', open: 1 - Math.floor(u * 4) * 0.28, drop: 0 });
        this.pose.nod = Math.sin(u * TAU * 5) * 1.1;
        this.pose.legs = u < 0.72 ? [[3, -6, 20], [-3, -6, -20], [0, 0], [0, 0]] : [[0, 0], [0, 0], [0, 0], [0, 0]];
        for (; bites < 5 && u > bites * 0.16; bites++) {
          for (const side of [-1, 1]) this.bit(BITS.crumb, { x: side * 4, y: -9, vx: side * (22 + bites * 7), vy: -50, g: 420, life: 0.55 });
        }
      });
      const full = this.do(() => {
        this.S.x = -0.12;
        this.heart(0);
        this.meal = Math.min(1.2, this.meal + 0.24);
      });
      return [lifts, eats, full, this.wait(0.8, 'bliss'), this.plain()];
    },

    // ---- in a hand

    // Pressed down for as long as it is held, shaking with what is stored up. charge: how much there is, 0 to 1.
    charge(seconds = 1.1) {
      this.charged = 0;
      let drawn = 0;
      return [
        {
          d: 600,
          on: () => {
            this.face = 'squint';
            this.charged = drawn = 0;
          },
          f: (u) => {
            const t = u * 600;
            const c = (this.charged = clamp(t / seconds, 0, 1));
            this.pose.sq = -0.06 - 0.22 * easeOut(c);
            this.pose.shake = Math.sin(t * 62) * 1.7 * c * c;
            this.pose.glow = c * c;
            this.pose.ears = 24 * c;
            this.pose.flush = 0.3 * c;
            // Light drawn in from round about.
            for (; drawn < t * 14; drawn++) {
              const a = drawn * 2.4;
              const [cos, sin] = [Math.cos(a), Math.sin(a)];
              this.bit(BITS.gleam, { x: cos * 38, y: -21 + sin * 32, vx: -cos * 72, vy: -sin * 60, life: 0.42, s0: 0.25, s1: 0.9, vr: 120 });
            }
            if (c === 1 && this.face !== 'star') {
              this.face = 'star';
              this.bit(BITS.ring, { y: -21, life: 0.35, s0: 2, s1: 6 });
            }
          },
        },
      ];
    },

    // Let go, it is all in one jump. room: how high it may go.
    release(room = 90) {
      const c = this.charged;
      const high = Math.min(room, 14 + c * 90);
      const jump = this.leap(0, high, 0, high < 30 ? 0 : c === 1 ? 2 : 1);
      const flight = jump.find((act) => act.flies);
      const { on } = flight;
      flight.on = () => {
        on();
        this.puff(1 + Math.round(c * 2), 0);
        this.bit(BITS.wave, { y: 0, ground: true, life: 0.45, s0: 0.8, s1: 1.4 + c * 2 });
      };
      const party = this.do(() => c === 1 && this.confetti());
      return [this.wait(0.01, 'happy'), ...jump, party, this.wait(0.5, 'happy'), this.plain()];
    },

    // Held up by where it was taken hold of, it swings under the finger. hand gives where that is now: x, and the
    // height above the ground.
    dangle(hand, taken) {
      const swing = { a: 0, v: 0 };
      let [x0, h0] = hand();
      let [vx, giddy, turned, side] = [0, 0, 0, 0];
      let before = this.t;
      let [gx, gy] = taken;
      const f = () => {
        const dt = clamp(this.t - before, 0.001, 0.05);
        before = this.t;
        // Wherever it was taken hold of, it soon hangs by its scruff, clear of the finger.
        const ease = Math.min(1, dt * 11);
        gx -= gx * ease;
        gy += (-45 - gy) * ease;
        const [x, h] = hand();
        const now = (x - x0) / dt;
        const pushed = clamp((now - vx) / dt, -9000, 9000);
        vx += (now - vx) * Math.min(1, dt * 22);
        // A weight on a string whose end is moved about.
        swing.v += (-150 * Math.sin((swing.a * Math.PI) / 180) * 57 * 0.62 - pushed * 0.1 - swing.v * 3.4) * dt;
        swing.a = clamp(swing.a + swing.v * dt, -88, 88);
        // Shaken from side to side it grows giddy; held still it gets over it.
        if (Math.abs(vx) > 420 && Math.sign(vx) !== side) {
          side = Math.sign(vx);
          giddy = Math.min(1.4, giddy + 0.24);
          turned++;
          if (turned % 3 === 0) this.coin(0, SLOT, side * 70, -170, { g: 800, home: 0.45, life: 3, done: () => this.gulp() });
        }
        giddy = Math.max(0, giddy - dt * 0.35);
        this.giddy = giddy;
        this.x = x - gx;
        this.h = h + gy;
        const speed = Math.hypot(vx, (h - h0) / dt);
        [x0, h0] = [x, h];
        this.face = giddy > 0.75 ? 'dizzy' : speed > 700 ? 'wow' : speed > 60 ? 'happy' : this.face === 'wow' ? 'open' : this.face;
        const kick = Math.sin(this.t * (9 + Math.min(12, speed / 60)));
        const kicks = 1.4 + Math.min(2.4, speed / 260);
        Object.assign(this.pose, {
          hang: swing.a, grip: [gx, gy], stars: giddy > 0.75 ? clamp((giddy - 0.75) * 4, 0, 1) : 0,
          sq: 0.05 + clamp(speed / 9000, 0, 0.13),
          legs: [[-1, 1.5 + kick * kicks, 9 + kick * 8], [1, 1.5 - kick * kicks, -9 + kick * 8], [-1, 1 - kick * kicks, 7 - kick * 8], [1, 1 + kick * kicks, -7 - kick * 8]],
        });
      };
      const on = () => {
        this.rest();
        this.under = null;
        this.face = 'wow';
        this.giddy = 0;
        this.EV.v -= 260;
        before = this.t;
        [x0, h0] = hand();
      };
      return [{ d: 600, on, f }];
    },

    // Thrown: off the walls, over and over, and onto whatever is under it. walls: how far left and right it may go;
    // floor(x, h, was): the height of what it comes down on there, if it does; hit(high) as it lands. When it has
    // come to rest, then(hard) gives what comes next, by how hard it was treated.
    thrown(vx, vy, { walls, floor, hit, then }) {
      const speed = Math.hypot(vx, vy);
      let turn = clamp(vx * 0.75, -1300, 1300) * (speed > 260 ? 1 : 0.3);
      let hard = Math.max(0, (speed - 700) / 1400) + (this.giddy || 0);
      let before;
      let down = 0;
      let act;
      let spin;

      const bump = (side, at) => {
        this.S.x = -0.2;
        this.S.v = 0;
        hard += 0.35;
        const y = -21;
        this.bit(BITS.ring, { x: side * 18, y, life: 0.3, s0: 0.6, s1: 2.8 });
        this.burst(BITS.star, 4, 70, { x: side * 16, y, life: 0.45, s0: 0.8, from: 0.4 });
        this.face = 'squint';
        this.x = at;
        if (speed > 1300) this.spill(1, -side);
      };

      const step = (dt) => {
        vy -= GRAVITY * dt;
        const was = this.h;
        this.x += vx * dt;
        this.h += vy * dt;
        spin += turn * dt;
        if (this.x < walls[0] || this.x > walls[1]) {
          const side = this.x < walls[0] ? -1 : 1;
          if (Math.abs(vx) > 120) bump(side, clamp(this.x, ...walls));
          this.x = clamp(this.x, ...walls);
          vx = -vx * 0.56;
          turn = -turn * 0.7;
        }
        const ground = vy < 0 ? floor(this.x, this.h, was) : null;
        if (ground === null) return false;
        this.h = this.under = ground;
        const fell = (vy * vy) / (2 * GRAVITY);
        hit?.(fell);
        this.land(Math.min(40, fell));
        if (fell > 18 && down < 3) {
          if (fell > 150 && !down) this.spill(3, Math.sign(vx) || 1);
          hard += Math.min(0.4, fell / 700);
          down++;
          vy = -vy * 0.4;
          vx *= 0.6;
          turn *= 0.55;
          return false;
        }
        return true;
      };

      const f = (u) => {
        const t = u * 600;
        let dt = clamp(t - before, 0, 0.05);
        before = t;
        for (let rested = false; dt > 0 && !rested; dt -= 0.012) {
          rested = step(Math.min(dt, 0.012));
          if (!rested) continue;
          // Ends here: the time it took is now the time it takes.
          act.d = t - TINY;
          const lies = ((spin % 360) + 360) % 360;
          this.rest();
          this.next(...this.upright(lies), this.do(() => this.next(...then(hard))));
          return;
        }
        const flat = Math.min(0.14, Math.hypot(vx, vy) / 9000);
        const kick = Math.sin(this.t * 16) * 2;
        Object.assign(this.pose, {
          spin, sq: flat, hang: 0,
          legs: [[-2, -1 + kick, 14], [2, -1 - kick, -14], [-2, -1 - kick, 10], [2, -1 + kick, -10]],
        });
        if (this.face === 'squint' && this.S.v > 0 && this.S.x > 0) this.face = hard > 1 ? 'dizzy' : 'wow';
      };
      const on = () => {
        before = 0;
        const { hang, grip } = this.pose;
        // From swinging about the finger to turning about its middle, without a jump.
        const a = (hang * Math.PI) / 180;
        const [dx, dy] = [-grip[0], -21 - grip[1]];
        this.x += grip[0] + dx * Math.cos(a) - dy * Math.sin(a);
        this.h -= grip[1] + dx * Math.sin(a) + dy * Math.cos(a) + 21;
        spin = this.pose.spin + hang;
        this.rest();
        this.pose.spin = spin;
        this.under = null;
        this.face = speed > 1500 ? 'squint' : 'wow';
        // The clap of a hard kick.
        if (speed > 1300) {
          this.loseHat(vx, vy);
          this.bit(BITS.pop, { x: -Math.sign(vx) * 16, y: -20, life: 0.3, s0: 1.4, s1: 3.2 });
          this.bit(BITS.ring, { x: -Math.sign(vx) * 14, y: -20, life: 0.32, s0: 1, s1: 4 });
        }
      };
      act = { d: 600, on, f };
      return [act];
    },

    // Back on its feet, from however it came to lie. On its back it needs a moment.
    upright(lies, struggles = true) {
      const by = lies > 180 ? lies - 360 : lies;
      if (Math.abs(by) < 100) {
        return [this.act_(0.12 + Math.abs(by) / 700, undefined, (u) => (this.pose.spin = by * (1 - overshoot(u))))];
      }
      const over = Math.sign(by) * 180;
      const kicks = {
        d: 1,
        on: () => {
          this.face = 'squint';
          this.lookAt = [0, 0];
        },
        f: (u) => {
          const settled = easeOut(Math.min(1, u * 5));
          this.pose.spin = mix(by, over, settled) + Math.sin(u * 21) * 13 * swell(u, 0.2);
          // Its ears lie flat under it.
          this.pose.ears = 62 * settled;
          const kick = Math.sin(u * 44) * 3;
          this.pose.legs = [[0, kick, kick * 5], [0, -kick, kick * 5], [0, -kick, -kick * 5], [0, kick, -kick * 5]];
        },
      };
      let from = 0; // it may lie on something above or below its own ground
      const rolls = this.act_(
        0.36,
        'squint',
        (u) => {
          this.pose.spin = over * (1 - smooth(u));
          this.pose.ears = 62 * (1 - u);
          this.h = u >= 1 ? from : from + 11 * Math.sin(Math.PI * u);
          if (u >= 1) this.land(6);
        },
        () => (from = this.h),
      );
      return struggles ? [kicks, rolls] : [rolls];
    },

    // Coins knocked out of it. Not one is lost: each hops off a little way and jumps back in.
    spill(count, dir = 0) {
      // There is nothing in it but a moth.
      if (this.starved) return this.moth();
      for (let i = 0; i < count; i++) {
        const side = dir || (i % 2 ? 1 : -1);
        this.coin(0, SLOT + 6, side * (50 + i * 38), -190 - i * 34, {
          bounce: this.under === null ? 0 : 0.5, rest: -4 - this.h, home: 0.75 + i * 0.13, life: 4, done: () => this.gulp(),
        });
      }
    },

    // Too weak to be glad with all of itself: starving, or nothing but bones.
    weary() {
      return !!this.bony || this.thin > 0.34;
    },

    // After something that keeps moving, on the ground between near and far. target gives where that is now: x and
    // height, or null once there is nothing left to go after. It jumps for what is above it, and got() is called as
    // it reaches it.
    pursue(target, [near, far], { reach = 100, got } = {}) {
      let [vx, vy, h, paces, pause, before, stood, asleep] = [0, 0, 0, 0, 0, 0, 0, 0];
      let gait = 'walk';
      let trod = 0;
      // Fat or starving, it is as slow after a thing as anywhere else, and a starving one has no smile for it. Bones
      // are as weak as the most starving, but walk as they do.
      let [fat, thin, weak] = [0, 0, 0];
      let slowed = 1;
      let act;
      const f = (u) => {
        const t = u * 600;
        const dt = clamp(t - before, 0, 0.05);
        before = t;
        if (dt <= 0) return;
        const goal = target();
        if (!goal && h === 0) {
          act.d = t - TINY;
          this.rest();
          return;
        }
        const [gx, gh] = goal || [this.x, 0];
        const to = clamp(gx, near, far);
        const off = to - this.x;
        // Quick to start, and it skids when it has to turn round.
        const wish = clamp(off * 9, -330, 330) * slowed;
        const grip = h > 0 ? 3 : 13;
        const was = vx;
        vx += (wish - vx) * Math.min(1, dt * grip);
        if (Math.sign(wish) !== Math.sign(was) && Math.abs(was) > 130 && h === 0) this.dust(Math.sign(was));
        if (Math.abs(off) < 1.2 && Math.abs(vx) < 25) vx = 0;
        this.x = clamp(this.x + vx * dt, near, far);

        // Under it, up it goes; what is out of reach, it still tries for.
        pause -= dt;
        const above = gh - 24;
        if (h === 0 && pause <= 0 && Math.abs(gx - this.x) < 26 && above > 12) {
          const high = clamp(above + 6, 14, reach) * (1 - 0.55 * weak);
          vy = Math.sqrt(2 * GRAVITY * high);
          this.S.x = 0.12;
          this.puff(1);
        }
        if (vy !== 0 || h > 0) {
          vy -= GRAVITY * dt;
          h += vy * dt;
          if (h <= 0) {
            const fell = (vy * vy) / (2 * GRAVITY);
            this.land(Math.min(20, fell));
            this.thuds?.(Math.min(20, fell));
            [h, vy] = [0, 0];
            pause = 0.24 + 0.6 * weak;
          }
        }
        this.h = h;
        if (Math.hypot(gx - this.x, gh - (h + 24)) < 24) stood += dt;
        else stood = 0;
        if (goal && stood > 0 && asleep <= 0) {
          got?.();
          asleep = 0.55;
        }
        asleep -= dt;

        const speed = Math.abs(vx);
        const dx = gx - this.x;
        const dy = -(gh - h - 24);
        const away = Math.hypot(dx, dy) || 1;
        this.lookAt = [(dx / away) * 3.5, (dy / away) * 4];
        this.face = this.weary() ? (this.bony ? 'worry' : null) : asleep > 0.1 ? 'love' : h > 0 ? 'star' : 'happy';

        if (h > 0) {
          this.pose.legs = [[-3, 1, 16], [3, 1, -16], [-3, -1.5, 8], [3, -1.5, -8]];
          this.pose.roll = clamp(vx * 0.05, -12, 12);
          this.up = 0;
          return;
        }
        if (speed < 12) {
          // Waiting under it, it bobs.
          this.rest();
          this.up = 0;
          this.pose.sq = Math.sin(t * 13) * 0.045 * (1 - 0.7 * weak);
          return;
        }
        const dir = Math.sign(vx);
        const pace = this.bony ? 1 : slowed;
        const usual = speed > 190 * pace ? 'run' : speed > 80 * pace ? 'trot' : 'walk';
        const [faster, size] = (fat + thin && this.gaitAt?.(usual, fat, thin)) || [usual];
        if (faster !== gait) {
          // Into the new gait where the old one was in its cycle.
          paces = (paces / Piggy.GAITS[gait].way) * Piggy.GAITS[faster].way;
          gait = faster;
        }
        const before_ = Math.floor(paces / (size?.measures.way || Piggy.GAITS[gait].way));
        paces += speed * dt;
        const cycle = this.stride(paces, gait, dir, clamp(speed / 60, 0, 1), size);
        const step = Math.floor(cycle);
        if (step !== before_ && usual === 'run') this.dust(-dir);
        const beat = Math.floor(cycle * (gait === 'run' ? 1 : 2));
        if (beat !== trod) {
          trod = beat;
          this.treads?.(usual === 'run');
        }
      };
      act = {
        d: 600,
        on: () => {
          [vx, vy, h, pause, before] = [0, 0, this.h, 0.1, 0];
          [fat, thin] = [this.fat || 0, this.thin || 0];
          weak = this.bony ? 1 : thin;
          // A starving one also takes longer over all it does, and bones do not.
          slowed = (1 - 0.52 * fat - 0.5 * weak) * (this.bony ? 0.72 : 1);
        },
        f,
      };
      return [act, this.do(() => Object.assign(this, { up: 0 }))];
    },
  });
}
