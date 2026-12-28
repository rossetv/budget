'use strict';
// How the piggy moves and how it feels, by its size: fat it is slow, heavy and pleased with itself; starving it is
// weak, wobbly and glum. Every measure follows its size smoothly, and at its usual size all of them are nothing.
{
  const { BITS, line, oval, shape } = PiggyArt;
  const { GAITS, clamp, smooth, set } = Piggy;
  const TAU = Math.PI * 2;
  const INK = '#3b1a2b';
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));

  // ---- two more looks for its eyes

  const glow = (y, rx, ry) => oval(0, y, rx, ry, '#c4668c', 'opacity=".6"');
  // Half shut under a heavy lid, with a shadow below: nothing is worth looking at.
  const glum = (side) => {
    const tilt = (a, b) => (side < 0 ? `M-3.900 ${a}L3.700 ${b}` : `M3.900 ${a}L-3.700 ${b}`);
    return `<path d="M-3.300 .3L3.300 .3C3.300 3 2 4.100 0 4.100S-3.300 3-3.300 .3Z" fill="#2a0f20"/>${glow(2.7, 2, 1)}${oval(side < 0 ? 0.9 : 0.5, 1.6, 0.85, 0.75, '#fff')}
      ${line(tilt(0.9, -0.5), 1.8, INK)}${line(tilt(-3.4, -5.7), 1.5, INK)}${line('M-2.600 5.500Q0 6.500 2.600 5.500', 0.9, '#b8446c', 'opacity=".75"')}`;
  };
  // Pushed up from below by its own cheeks: all is well.
  const smug = (side) =>
    `<path d="M-3.500 1.700C-3.900-5.300 3.900-5.300 3.500 1.700Q0-.900-3.500 1.700Z" fill="#2a0f20"/>${oval(0.9, -1.9, 1.15, 1.2, '#fff')}${oval(-1.3, -0.5, 0.5, 0.5, '#fff', 'opacity=".8"')}
      ${line('M-3.600 1.900Q0-.900 3.600 1.900', 1.3, INK)}${line(side < 0 ? 'M-3-2.600Q-3.900-3.200-4.500-3' : 'M3-2.600Q3.900-3.200 4.500-3', 0.9, INK)}`;
  const GRIN = `${line('M-4.600-1.300Q0 3.600 4.600-1.300', 1.8, INK)}${line('M-5.400-1.900Q-4.700-1.800-4.300-1M5.400-1.900Q4.700-1.800 4.300-1', 1.1, INK)}`;

  // The numbers of its outline, as piggy-art.js draws it: half its width, where that is, and so on round to its feet.
  function hullOf(build) {
    const [, , uw, uy, tw, top, , , , , w, y, lw, ly, bw, low] = PiggyArt.hull(build).d.match(/-?[\d.]+/g).map(Number);
    return [w, y, 0, -uw, uy, -tw, top, lw, ly, bw, low];
  }

  const Before = Piggy;
  window.Piggy = class SizePiggy extends Before {
    constructor(box) {
      super(box);
      const put = (into, name, value, art) => {
        const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        g.dataset[name] = value;
        g.innerHTML = art;
        g.style.display = 'none';
        into.append(g);
        return g;
      };
      for (const el of this.parts.eye) {
        const side = +el.dataset.s;
        this.faces.push(put(el, 'f', 'glum', glum(side)), put(el, 'f', 'smug', smug(side)));
      }
      this.lips.push(put(this.parts.mouth[0], 'm', 'grin', GRIN));
      // Its belly, across and down: late for everything the rest of it does.
      Object.assign(this, { Q: { x: 0, v: 0 }, R: { x: 0, v: 0 }, was_: null, slid: '' });
      this.worn = '';
      this.paint();
    }

    // How fat and how thin it is, each from 0 to 1. Bones weigh nothing, and move as they do.
    get fat() {
      return this.bony ? 0 : clamp(this.shaped || 0, 0, 1);
    }
    get thin() {
      return this.bony ? 0 : clamp(-(this.shaped || 0), 0, 1);
    }

    // ---- getting about

    // On foot, at the pace its size allows. Its measures are taken as it sets off, so that a hoof on the ground stays
    // where it is even if it grows on the way. hurry: it has news, and is as quick as it can be.
    go(to, pace = 0) {
      const { fat, thin, hurry } = this;
      const far = Math.abs(to - this.x);
      if (far < 0.5 || fat + thin < 0.05) return super.go(to, pace);
      const quick = pace || far / clamp(far / 178, 0.1, 1.6);
      const usual = quick < 85 ? 'walk' : quick < 172 || far < 90 ? 'trot' : 'run';
      const runs = usual === 'run';
      // Fat, it never leaves the ground: its run is a trot of very many, very short steps.
      const gait = runs && fat > 0.35 ? 'trot' : usual;
      const { at, down, way, lift } = GAITS[gait];
      const speed = clamp(quick, 0, 210) * (hurry ? 1 - 0.2 * fat - 0.15 * thin : 1 - 0.52 * fat - 0.5 * thin);
      const size = { fat, thin, much: { at, down: Math.min(0.72, down + 0.13 * fat + 0.12 * thin), way: way * (1 - 0.4 * fat - 0.22 * thin), lift: lift * (1 - 0.45 * fat - 0.6 * thin) } };
      const dir = Math.sign(to - this.x);
      // Heavy, it is slow to start and slower to stop.
      let [starts, stops] = [0.25 + 0.3 * fat, 0.25 + 0.45 * fat];
      const d = far / speed + (starts + stops) / 2;
      [starts, stops] = [Math.min(starts, d * 0.3), Math.min(stops, d * 0.4)];
      const rate = 1 / (d - (starts + stops) / 2);
      const along = (t) => (t < starts ? (rate * t * t) / (2 * starts) : t > d - stops ? 1 - (rate * (d - t) ** 2) / (2 * stops) : rate * (t - starts / 2));
      let x0;
      let trod;
      const walks = {
        d,
        raw: true,
        on: () => {
          x0 = this.x;
          trod = 0;
          this.going = dir;
        },
        f: (u) => {
          const gone = along(u * d) * far;
          this.x = x0 + dir * gone;
          this.size = size;
          const cycle = this.stride(gone, gait, dir, clamp(Math.min(gone, far - gone) / Math.min(9, far / 3), 0, 1));
          this.size = null;
          // Each step lands with all its weight.
          const step = Math.floor(cycle * (gait === 'run' ? 1 : 2));
          if (step !== trod) {
            trod = step;
            this.S.v -= 0.9 * fat;
            this.EV.v -= 60 * fat;
            this.R.v += 26 * fat;
            if (fat > 0.25) this.trod?.(fat * (runs ? 1.3 : 1.6), runs ? 170 : 210);
            if (runs && step % 2) this.dust(-dir);
          }
          if (u >= 1) {
            this.x = to;
            this.up = 0;
            this.rest();
          }
        },
      };
      const after = runs && far > 120 ? (fat > 0.45 ? this.pant(fat * (hurry ? 0.5 : 1)) : thin > 0.5 ? this.spent(thin) : []) : [];
      return [...(fat > 0.6 && !pace && !hurry && far > 60 ? [this.heaveUp(fat)] : []), walks, ...after];
    }

    stride(made, gait, dir, much) {
      if (!this.size) return super.stride(made, gait, dir, much);
      const { fat, thin, much: own } = this.size;
      const kept = GAITS[gait];
      GAITS[gait] = own;
      let cycle;
      try {
        cycle = super.stride(made, gait, dir, much);
      } finally {
        GAITS[gait] = kept;
      }
      const beat = cycle * TAU;
      const { pose } = this;
      this.up *= (1 - 0.92 * fat) * (1 - 0.5 * thin);
      // Fat, its weight is over the standing hoof before the other one lifts. The legs stay out of it.
      pose.sway *= 1 - 0.5 * fat;
      pose.roll = pose.roll * (1 - 0.5 * fat) + Math.sin(beat + 0.7) * (gait === 'walk' ? 6 : 4) * fat * much;
      pose.sq += (Math.cos(beat * 2) * 0.035 * fat - 0.02 * fat) * much;
      // Thin, it hangs its head and is never quite straight; and every few steps a knee gives, and is caught.
      const gives = Math.max(0, Math.sin(made / 17)) ** 8;
      pose.roll += (Math.sin(beat * 0.5 + 1) * 4 + Math.sin(beat * 1.31) * 2.5 + gives * 9 * dir) * thin * much;
      pose.nod += (2.4 + Math.sin(beat) * 1.2 + gives * 2.5) * thin * much;
      pose.sq -= (0.03 + 0.17 * gives) * thin * much;
      // One hoof is hardly worth lifting.
      const lazy = pose.legs[dir > 0 ? 2 : 3];
      lazy[1] *= 1 - 0.85 * thin;
      return cycle;
    }

    // It takes a moment to get that much piggy going.
    heaveUp(fat) {
      return { ...this.act_(0.34 * fat, null, (u) => {
        this.pose.sq = -0.12 * Math.sin(Math.PI * u);
        this.pose.roll = Math.sin(u * TAU * 1.5) * 3.5;
      }), raw: true };
    }

    // Out of breath.
    pant(fat = this.fat) {
      let puffs = 0;
      const d = 1 + 1.3 * fat;
      const f = (u) => {
        const a = swell(u, 0.15) * fat;
        this.pose.sq = Math.sin(u * d * 17) * 0.085 * a - 0.03 * a;
        this.pose.nod = (1.6 + Math.sin(u * d * 17) * 1.4) * a;
        this.pose.flush = 0.6 * a;
        for (; puffs < d * 2.7 && u * d > puffs * 0.37 + 0.15; puffs++) {
          this.bit(BITS.steam, { x: 5, y: -13, vx: 26, vy: -9, life: 0.6, s0: 0.3, s1: 1.1 });
          if (puffs % 2) this.bit(BITS.drop, { x: -17, y: -40, vx: -22, vy: -34, g: 260, life: 0.65, s0: 0.9, s1: 0.8 });
        }
      };
      return [this.act_(d, 'yawn', f, () => (puffs = 0)), this.plain()];
    }

    // That was all it had.
    spent(thin = this.thin) {
      const f = (u) => {
        const a = swell(u, 0.2) * thin;
        this.pose.roll = Math.sin(u * 15) * 6 * a * (1 - u);
        this.pose.sq = -0.11 * a;
        this.pose.nod = 3 * a;
        this.pose.legs = [[-3 * a, 0, 8 * a], [3 * a, 0, -8 * a], [-2 * a, 0], [2 * a, 0]];
      };
      return [this.act_(0.5 + thin, thin > 0.8 ? 'dizzy' : 'squint', f), this.plain()];
    }

    // Off the ground: hardly, with much ado before it when it is fat, and none too steadily after it when it is thin.
    // sure: it has something to reach, so it jumps as high as asked, and at the first try.
    leap(dx, high, from = 0, turns = 0, sure = false) {
      const { fat, thin } = this;
      if (from || sure || fat + thin < 0.05) return super.leap(dx, high, from, turns);
      const low = high * (1 - 0.66 * fat - 0.55 * thin);
      // Not high enough to go over in, it stays the right way up.
      const [crouch, flight, landing] = super.leap(dx, Math.max(2.5, low), 0, low > 24 ? turns : 0);
      const acts = [];
      // Now and then the first try comes to nothing.
      if (fat > 0.6 && high >= 12 && !this.hurry && Math.random() < 0.35) acts.push(...this.fails(fat));
      if (fat > 0.25) {
        const winds = this.act_(0.24 + 0.5 * fat, 'squint', (u) => {
          this.pose.sq = -0.23 * fat * smooth(Math.min(1, u * 1.6)) + Math.sin(u * 34) * 0.02 * fat;
          this.pose.roll = Math.sin(u * 13) * 3 * fat * (1 - u);
        });
        acts.push({ ...winds, raw: true });
      }
      const lands = landing.on;
      landing.on = () => {
        lands();
        if (fat > 0.25) {
          this.S.x = -0.16 - 0.17 * fat;
          this.EV.v -= 260 * fat;
          this.face = fat > 0.6 ? 'wow' : null;
          // The ground gives under it, and springs back.
          this.trod?.(fat * (2.5 + Math.min(3, low * 0.25)), 480);
          this.puff(1 + Math.round(fat * 2));
          if (fat > 0.5) this.bit(BITS.wave, { y: 0, life: 0.55, s0: 0.9, s1: 1.4 + fat * 1.8 });
        }
      };
      for (const act of [crouch, flight, landing]) act.raw = true;
      acts.push(crouch, flight, landing);
      if (fat > 0.25) acts.push(this.wait(0.45 * fat), this.do(() => this.face === 'wow' && (this.face = null)));
      if (thin > 0.4) {
        acts.push(this.act_(0.55 * thin, 'squint', (u) => {
          const a = (1 - u) * thin;
          this.pose.roll = Math.sin(u * 17) * 8 * a;
          this.pose.legs = [[-3 * a, 0, 9 * a], [3 * a, 0, -9 * a], [0, 0], [0, 0]];
          this.pose.sq = -0.08 * a;
        }), this.plain());
      }
      return acts;
    }

    // All that crouching, and its hooves have not left the ground. It looks to see why.
    fails(fat) {
      const tries = this.act_(0.75, 'squint', (u) => {
        const [down, up] = [smooth(clamp(u / 0.55, 0, 1)), swell(clamp((u - 0.55) / 0.45, 0, 1), 0.4)];
        this.pose.sq = (u < 0.55 ? -0.24 * down : -0.24 * (1 - smooth((u - 0.55) / 0.2 > 1 ? 1 : (u - 0.55) / 0.2)) + 0.16 * up) * fat;
        this.pose.nod = -2.5 * up;
      });
      return [{ ...tries, raw: true }, this.wait(0.3, 'open', [0, 4]), this.wait(0.35, 'worry', [0, 0]), this.wait(0.05, null)];
    }

    // Heavy, a throw does not take it far. Light as a feather it is slow to come down, and rocks as it does: the one
    // thing here that does not fall as all else does.
    thrown(vx, vy, how) {
      const { fat, thin } = this;
      if (fat + thin < 0.05) return super.thrown(vx, vy, how);
      const [act] = super.thrown(vx * (1 - 0.5 * fat - 0.2 * thin), vy * (1 - 0.35 * fat), how);
      if (!thin) return [act];
      const { f } = act;
      act.drifts = true;
      act.f = (u) => {
        f(u);
        if (this.act?.act !== act || this.act.t >= act.d) return;
        this.pose.sway = Math.sin(this.t * 3.4) * 9 * thin;
        this.pose.roll = Math.cos(this.t * 3.4) * 13 * thin;
      };
      return [act];
    }

    land(high) {
      super.land(high);
      const { fat } = this;
      if (!fat) return;
      this.S.x -= Math.min(0.12, high * 0.006) * fat;
      this.R.v += Math.min(150, 30 + high * 4) * fat;
      if (fat > 0.45 && high > 12) this.bit(BITS.wave, { y: 0, life: 0.55, s0: 0.9, s1: 1.4 + fat * 1.8 });
    }

    // What it swallows is seen to go down, and its belly takes it in.
    gulp() {
      super.gulp();
      this.swallow();
    }

    // Everything else it does takes it longer or less long, by its size and by the day; but what is in the air falls as
    // anything does.
    play(dt) {
      const act = this.act?.act;
      const slow = act?.drifts ? 1 - 0.5 * this.thin : this.filling || act?.raw || this.h > 0.3 ? 1 : (1 - (this.hurry ? 0 : 0.2 * this.fat + 0.28 * this.thin)) * (this.tempo || 1);
      super.play(dt * slow);
    }

    springs() {
      const all = super.springs();
      const { fat, thin } = this;
      if (this.Q) all.push([this.Q, 0, 170, 6.5, 0.12], [this.R, 0, 240, 7.5, 0.12]);
      if (!fat && !thin) return all;
      const [S, , , , , , EV] = all;
      // It breathes for two, and its belly goes on by itself for a while.
      S[1] += Math.sin(this.t * 1.7) * 0.02 * fat - 0.035 * thin;
      S[2] -= 90 * fat;
      S[3] -= 3.6 * fat;
      // The deeper breath is a breath still, and drawn as seldom.
      S[4] += 0.004 * fat;
      EV[1] -= 13 * thin;
      return all;
    }

    settle(dt) {
      const { fat } = this;
      const { pose, was_: was } = this;
      if (this.Q) {
        const at = [this.x + pose.sway + pose.roll * 0.5, this.h + this.up];
        const speed = was ? at.map((value, i) => clamp((value - was.at[i]) / dt, -400, 400)) : [0, 0];
        if (was && fat > 0.1) {
          this.Q.v -= clamp(speed[0] - was.speed[0], -160, 160) * 0.4 * fat;
          this.R.v += clamp(speed[1] - was.speed[1], -220, 220) * 0.28 * fat;
        }
        this.was_ = { at, speed };
      }
      const moves = super.settle(dt);
      if (this.Q) [this.Q.x, this.R.x] = [clamp(this.Q.x, -6, 6), clamp(this.R.x, -5, 5)];
      return moves;
    }

    // The lower half of its outline goes where its belly is.
    paintBuild() {
      super.paintBuild();
      if (!this.Q || this.bony) return;
      const { fat } = this;
      const still = fat < 0.1 || Math.abs(this.Q.x) + Math.abs(this.R.x) < 0.15;
      const at = still ? `${this.shaped}` : `${this.shaped} ${this.Q.x.toFixed(1)} ${this.R.x.toFixed(1)}`;
      if (at === this.slid) return;
      this.slid = at;
      const [, w, y, , uw, uy, tw, top, lw, ly, bw, low] = [0, ...hullOf(this.shaped)];
      const [x, down] = still ? [0, 0] : [this.Q.x, this.R.x];
      const [wide, bottom] = [lw + down * 0.7, ly + down * 0.5];
      const d = `M${n(-w + x * 0.3)} ${n(y + down * 0.4)}C${n(-uw)} ${uy} ${n(-tw)} ${top} 0 ${top}S${n(uw)} ${uy} ${n(w + x * 0.3)} ${n(y + down * 0.4)}C${n(wide + x)} ${n(bottom)} ${n(bw + x)} ${low} ${n(x * 0.6)} ${low}S${n(-wide + x)} ${n(bottom)} ${n(-w + x * 0.3)} ${n(y + down * 0.4)}Z`;
      for (const outline of this.parts.hull) set(outline, 'd', d);
      // At rest, as piggy.js writes it, so that the two never take turns.
      const slid = x || down ? `translate(${n(x * 0.8)} ${n(down * 0.4)}) ` : '';
      set(this.parts.under[0], 'transform', `${slid}scale(${n(w / 22)} 1) translate(0 ${n(fat * 2.5)})`);
      set(this.parts.chins[0], 'transform', `translate(${n(x * 0.7)} ${n(down * 0.5)})`);
    }

    // ---- how it feels

    paintFace() {
      const band = this.thin > 0.68 ? 'glum' : this.thin > 0.34 ? 'lean' : this.fat > 0.4 ? 'smug' : '';
      if (this.face || !band || this.bony || this.mood === 'sleep' || !this.faces.some((el) => el.dataset.f === 'glum')) return super.paintFace();
      const worn = `size ${band} ${this.perch}`;
      if (worn === this.worn) return;
      this.worn = worn;
      const [eyes, lips] = { glum: ['glum', 'sad'], lean: ['open', 'sad'], smug: ['smug', 'grin'] }[band];
      for (const el of this.faces) el.style.display = el.dataset.f === eyes ? '' : 'none';
      for (const el of this.lips) el.style.display = el.dataset.m === lips ? '' : 'none';
      this.parts.paws[0].style.display = this.perch ? '' : 'none';
    }

    // Its head hangs, or is held high.
    paintHead(turn) {
      const { nod } = this.pose;
      this.pose.nod = nod + 2.2 * this.thin - 1 * this.fat;
      super.paintHead(turn);
      this.pose.nod = nod;
    }

    // And its tail with it.
    tailAt(angle) {
      return this.thin > 0.3 && !this.bony ? 54 * this.thin + Math.sin(this.t * 2) * 3 : super.tailAt(angle);
    }

    idle(dt) {
      const { fat, thin } = this;
      const much = Math.max(fat, thin);
      if (this.bony || much < 0.3) return super.idle(dt);
      if (this.fidget - dt > 0) return super.idle(dt);
      // The further from its usual size, the more of its time goes on what comes with it.
      if (Math.random() > much) return super.idle(dt);
      this.fidget = 3.5 + Math.random() * 4.5;
      const ways = (thin ? ['sigh', 'rumble', 'tremble', 'sigh', 'kick'] : ['pat', 'jiggle', 'burp', 'preen', 'sit']).filter((name) => name !== this.did);
      this.did = ways[Math.floor(Math.random() * ways.length)];
      this.then(...this[this.did]());
      this.idling = true;
    }

    sigh() {
      let out = false;
      const f = (u) => {
        const [up, down] = [swell(clamp(u / 0.4, 0, 1), 0.45), swell(clamp((u - 0.36) / 0.64, 0, 1), 0.3)];
        this.pose.sq = 0.08 * up - 0.13 * down;
        this.pose.nod = -2 * up + 3 * down;
        this.pose.ears = 20 * down;
        this.lookAt = u > 0.36 && u < 0.92 ? [-2, 4] : [0, 0];
        if (out || u < 0.4) return;
        out = true;
        this.bit(BITS.steam, { x: -5, y: -12, vx: -18, vy: 6, life: 0.9, s0: 0.3, s1: 1.3 });
      };
      return [this.act_(1.6, null, f, () => (out = false)), this.plain()];
    }

    tremble() {
      const f = (u) => {
        const a = swell(u, 0.2);
        this.pose.shake = Math.sin(u * 130) * 0.55 * a;
        this.pose.sq = -0.07 * a;
        this.pose.ears = 12 * a;
      };
      return [this.act_(0.9, 'worry', f), this.plain()];
    }

    // It kicks at nothing, and misses.
    kick() {
      const f = (u) => {
        const a = swell(u, 0.25);
        this.pose.legs = [[-5 * Math.sin(u * TAU) * a, -2.5 * a, 30 * Math.sin(u * TAU) * a], [0, 0], [0, 0], [0, 0]];
        this.pose.roll = 4 * a;
        this.lookAt = [-3 * a, 4 * a];
      };
      return [this.act_(0.9, null, f, () => this.dust(-1)), this.wait(0.5), this.plain()];
    }

    // Both hooves to its belly, and it answers.
    pat() {
      let pats = 0;
      const f = (u) => {
        const a = swell(u, 0.12);
        const beat = Math.sin(u * TAU * 3);
        this.pose.legs = [[(3 + beat * 2) * a, -7 * a, 34 * a], [(-3 + beat * 2) * a, -7 * a, -34 * a], [0, 0], [0, 0]];
        this.pose.nod = 1.5 * a;
        for (; pats < 6 && u > 0.12 + pats * 0.13; pats++) this.S.v += pats % 2 ? 1.1 : -1.1;
      };
      return [this.act_(1.7, 'bliss', f, () => (pats = 0)), this.wait(0.5, 'happy'), this.plain()];
    }

    // It has rarely looked better.
    preen() {
      const f = (u) => {
        const a = swell(u, 0.2);
        this.pose.roll = Math.sin(u * TAU) * 6 * a;
        this.pose.nod = -2 * a;
        this.pose.sq = 0.05 * a;
      };
      return [this.act_(1.6, 'bliss', f, () => this.sparkle(16, -34)), this.do(() => this.heart(12)), this.wait(0.6), this.plain()];
    }

    // ---- played with

    // Asked to play when it is starving, it thinks about it first, and then gives what it has.
    tickled() {
      const { thin, fat } = this;
      if (thin > 0.45) {
        const tries = this.act_(0.9, 'plead', (u) => {
          const a = swell(u, 0.3);
          this.pose.legs = [[0, 0], [6 * a, -8 * a, (-70 + Math.sin(u * 20) * 12) * a], [0, 0], [0, 0]];
          this.pose.roll = -4 * a;
        });
        return [this.wait(0.55 + thin * 0.7), this.wait(0.5, null, [3, -1]), tries, ...this.sigh()];
      }
      if (fat > 0.45) {
        return [this.do(() => (this.S.v = -5)), ...this.giggle(1 + fat), this.do(() => (this.S.v = 2)), this.wait(0.8, 'happy'), this.plain()];
      }
      return this.giggle(1);
    }

    // The same party for all; what each makes of it is another matter.
    party() {
      const { thin, fat } = this;
      if (thin > 0.45) {
        const one = this.do(() => this.bit(BITS.curl('#ffd166'), { y: -36, vx: 24, vy: -90, g: 170, life: 1.5, vr: 200, flip: 7 }));
        const two = this.do(() => this.bit(BITS.paper('#a9bcff'), { y: -36, vx: -20, vy: -70, g: 170, life: 1.4, vr: -160, flip: 6 }));
        return [this.wait(0.4 + thin * 0.4, null, [0, -3]), one, this.wait(0.35), two, ...this.leap(0, 11), this.wait(0.6, 'happy'), ...this.sigh()];
      }
      const star = this.do(() => (this.face = 'star'));
      return [star, this.do(() => this.confetti()), ...this.flip(), this.do(() => (this.face = 'happy')), ...this.cheer(fat > 0.6 ? 1 : 2, 13), ...this.wiggle(), ...(fat > 0.6 ? this.pant(0.6) : []), this.plain()];
    }
  };
}
