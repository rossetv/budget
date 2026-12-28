'use strict';
// Loaded last of its layers. Whatever it is cut short in, the pose it was in goes over into the next and never jumps;
// and nothing it does is twice quite alike.
{
  const { smooth } = Piggy;
  const FADE = 0.14; // seconds, and what a wide swing takes on top of that
  const WIDE = 0.08;
  const TURNS = { spin: 360, yaw: Math.PI * 2 };
  const PARTS = ['sq', 'roll', 'spin', 'nod', 'sway', 'shake', 'wave', 'yaw', 'tuck', 'ears', 'cross', 'flush', 'glow', 'stars'];
  // What is done with more or less spirit. Its legs are left out: a hoof on the ground stays where it is.
  const SPIRIT = ['sq', 'roll', 'nod', 'sway', 'shake', 'ears'];
  const about = (whole, by) => whole + (Math.random() * 2 - 1) * by;

  const Before = Piggy;
  window.Piggy = class EasePiggy extends Before {
    constructor(box) {
      super(box);
      Object.assign(this, { drawn: null, left: null, over_: null, tempo: 1, spirit: 1, spirits: 1 });
    }

    vary() {
      this.tempo = about(1, 0.125);
      this.spirit = about(1, 0.125);
    }

    now(...acts) {
      this.vary();
      this.cut = true;
      return super.now(...acts);
    }

    // From this low there is no time to turn upright as it falls: it goes over into standing as it does from any pose.
    ground() {
      if (this.h > 0 && this.h < 9) this.pose.spin = 0;
      return super.ground();
    }

    seize(...acts) {
      this.cut = true;
      this.left ||= this.drawn;
      return super.seize(...acts);
    }

    then(...acts) {
      if (!this.busy) this.vary();
      return super.then(...acts);
    }

    drop() {
      this.cut = true;
      super.drop();
    }

    // Every way out of a pose comes by here.
    rest() {
      this.left ||= this.drawn;
      super.rest();
    }

    hold() {
      super.hold();
      Object.assign(this, { left: null, over_: null, drawn: null, cut: false });
      this.paint();
    }

    settle(dt) {
      const to = this.act?.act.raw || !this.busy ? 1 : this.spirit * (1 - 0.3 * (this.thin || 0));
      this.spirits += (to - this.spirits) * Math.min(1, dt * 9);
      return super.settle(dt) || !!this.over_;
    }

    paint() {
      if (this.spirits === undefined || (kit.calm() && !this.busy)) return super.paint();
      const { pose, up, S } = this;
      const now = { ...pose, legs: pose.legs.map(([x, y, r = 0]) => [x, y, r]), up, S: S.x };
      for (const name of SPIRIT) now[name] *= this.spirits;
      const { left } = this;
      if (left) {
        const by = { legs: now.legs.map((leg, i) => leg.map((value, k) => left.legs[i][k] - value)), up: left.up - up, S: this.cut ? left.S - S.x : 0 };
        for (const name of PARTS) {
          by[name] = left[name] - now[name];
          const turn = TURNS[name];
          if (turn) by[name] -= Math.round(by[name] / turn) * turn;
        }
        // Let go of, it has already gone from swinging to turning.
        if (left.hang) by.spin = by.up = 0;
        Object.assign(this, { left: null, cut: false, over_: { by, since: this.t, takes: FADE + WIDE * Math.min(1, Math.abs(by.yaw) + Math.abs(by.wave) + Math.max(...by.legs.map(([x, y]) => Math.abs(x) + Math.abs(y))) / 12) } });
      }
      if (this.over_) {
        const { by, since, takes } = this.over_;
        const u = (this.t - since) / takes;
        if (u >= 1) this.over_ = null;
        else {
          const much = 1 - smooth(u);
          for (const name of PARTS) now[name] += by[name] * much;
          now.legs.forEach((leg, i) => leg.forEach((_, k) => (leg[k] += by.legs[i][k] * much)));
          now.up += by.up * much;
          now.S += by.S * much;
        }
      }
      const own = S.x;
      Object.assign(this, { pose: now, up: now.up });
      S.x = now.S;
      super.paint();
      S.x = own;
      Object.assign(this, { pose, up, drawn: now });
    }
  };
}
