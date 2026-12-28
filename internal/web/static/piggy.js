'use strict';
// The piggy: one clock that moves every part of it and everything it throws about. How it looks is in piggy-art.js
// and its longer plays are in piggy-plays.js.
// The ground is y 0; h is how high its feet are above it; x is where it stands in what it stands in.
{
  const { calm } = kit;
  const { figure, hull, BITS } = PiggyArt;

  const GRAVITY = 1750;
  const TAU = Math.PI * 2;
  // Below any height it can be seen from, behind the edge it comes up from.
  const HIDDEN = -52;
  const PEEK = -15;
  // Where its slot is, for coins that go back into it.
  const SLOT = -39;
  // Whether an outfit has a hat of its own; the nightcap is drawn with the piggy.
  const HATS_ = (wears) => wears.hat && wears.hat !== 'nightcap';

  // How far round it turns to walk, in radians: enough to show its side, and still one eye.
  const SIDE = 1.02;
  // Its gaits. For the near hind, near fore, far hind and far fore leg, when in the cycle each comes down; the share
  // of the cycle it then stays down; the way made in a cycle; and how high the hooves are lifted.
  const GAITS = {
    walk: { at: [0, 0.25, 0.5, 0.75], down: 0.64, way: 21, lift: 3 },
    trot: { at: [0, 0.5, 0.5, 1], down: 0.5, way: 34, lift: 4.6 },
    run: { at: [0, 0.44, 0.12, 0.56], down: 0.36, way: 56, lift: 6.5 },
  };
  // Seconds between drawings while it only breathes and blinks.
  const AMBIENT = 1 / 13;
  // Seconds asleep before it stops drawing its breath, and between its steps from then on, which keep the page
  // looked at: each drawing costs the browser a layout, all night on a page left open.
  const DEEP = 60;
  const LOOK = 1;
  // How fast it breathes, in radians a second, asleep and awake.
  const BREATH = { sleep: 1.9, awake: 2.7 };

  const clamp = (value, low, high) => Math.max(low, Math.min(high, value));
  const smooth = (u) => u * u * (3 - 2 * u);
  const easeOut = (u) => 1 - (1 - u) ** 3;
  const num = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const spring = (s, to, stiffness, damping, dt) => {
    s.v += (-stiffness * (s.x - to) - damping * s.v) * dt;
    s.x += s.v * dt;
  };

  // Writing what is already there still costs the browser a redraw.
  function set(el, name, value) {
    if (el.getAttribute(name) !== value) el.setAttribute(name, value);
  }
  function show(el, shown) {
    const display = shown ? '' : 'none';
    if (el.style.display !== display) el.style.display = display;
  }

  // What it does of its own accord, and how often each, against the others.
  const FIDGETS = { look: 5, flick: 5, sniff: 3, wiggle: 3, hop: 2, blep: 3, wink: 2, stretch: 2, sneeze: 1 };
  // What it does as well when it is starved, and when it is fat.
  const HUNGRY = { rumble: 9, sit: 4 };
  const STUFFED = { jiggle: 7, sit: 3 };
  // And what it does only where there is room above it and beside it.
  const SHOWS = { stroll: 6, sit: 3, scratch: 3, butterfly: 2, gum: 2, football: 2, juggle: 1, sing: 1, pirouette: 1, cool: 1 };
  // The eyes, left and right, and the mouth of each face.
  const FACES = {
    open: ['open', 'open', 'calm'],
    happy: ['happy', 'happy', 'open'],
    bliss: ['happy', 'happy', 'calm'],
    giggle: ['squint', 'squint', 'open'],
    shut: ['shut', 'shut', 'calm'],
    squint: ['squint', 'squint', 'sad'],
    wow: ['wow', 'wow', 'o'],
    star: ['star', 'star', 'open'],
    love: ['love', 'love', 'open'],
    sleepy: ['sleepy', 'sleepy', 'calm'],
    plead: ['plead', 'plead', 'calm'],
    worry: ['worry', 'worry', 'sad'],
    yawn: ['shut', 'shut', 'yawn'],
    dizzy: ['dizzy', 'dizzy', 'wobble'],
    cross: ['cross', 'cross', 'sad'],
    cool: ['cool', 'cool', 'smirk'],
    wink: ['open', 'happy', 'smirk'],
    blep: ['open', 'open', 'blep'],
    chew: ['happy', 'happy', 'chew'],
    blow: ['open', 'open', 'o'],
  };
  // When each heart of love() goes up, in seconds, and how far to the side.
  const HEARTS = [[0, -11], [0.16, 12], [0.34, 1]];
  const CONFETTI = ['#ffd166', '#8fdcae', '#a9bcff', '#ffffff', '#ff8fb1', '#7fd3ff'];
  // The most that may fly about at once.
  const MOST = 72;

  // Acts are { d seconds, on() as it begins, f(0..1) as it goes }, played one after the other.
  class Piggy {
    // The box is a plain element whose top left corner is put on the ground; it is moved sideways from there.
    constructor(box) {
      this.box = box;
      const svg = figure();
      box.setAttribute('aria-hidden', 'true');
      this.svg = svg;
      box.replaceChildren(svg);
      // Only the pig's own shape takes the pointer, never the square around it.
      Object.assign(box.style, { position: 'absolute', left: '0', top: '0', pointerEvents: 'none' });
      box.style.webkitTapHighlightColor = 'transparent';
      Object.assign(svg.style, { display: 'block', overflow: 'visible', font: "700 10px 'Space Grotesk', sans-serif" });

      this.parts = {};
      for (const el of svg.querySelectorAll('[data-p]')) (this.parts[el.dataset.p] ||= []).push(el);
      this.faces = [...svg.querySelectorAll('[data-f]')];
      this.lips = [...svg.querySelectorAll('[data-m]')];
      for (const el of [...this.parts.root, ...this.parts.paws]) el.style.pointerEvents = 'auto';

      const at = (x = 0) => ({ x, v: 0 });
      Object.assign(this, {
        // where it is and how it is
        x: 0, h: 0, up: 0, vx: 0, vh: 0, t: 0, head: 0, going: 0, full: 0.6, mood: 'fine', face: null, clip: false, perch: false, night: false,
        // whether it has the room for its bigger plays, and how far it may walk about for them
        roomy: false, range: null,
        // how it is built, -1 starved to 1 at its fattest, and what it has just had to eat on top of that
        build: 0, meal: 0,
        // what it wears, and how high its hat is off its head, which a very hard knock takes from it
        outfit: '', wears: {}, hatH: 0, hatV: 0, lost: false, over: false,
        // how high what is under it is, for its shadow: null while there is nothing near
        under: 0,
        // set while something lies over it
        covered: false,
        // set while what it does is only for its own amusement
        idling: false,
        // squash, turn of the head, plumpness, ears' lean and lift, tail, nose, nightcap's bobble, lying down
        S: at(), T: at(), V: at(), F: at(0.6), B: at(), E: at(), EV: at(), W: at(), N: at(), P: at(), H: at(),
        L: { x: 0, y: 0 },
        lookAt: [0, 0],
        queue: [], act: null, blink: 1.5, fidget: 3, flick: 0, earOnly: 0, bits: [],
        // the clock and the drawing
        running: false, frame: 0, timer: 0, last: null, each: null, since: 0, stance: '', moved: true, worn: '', shaped: null, place: '', cut: '',
        // how long it has slept undisturbed, and whether it lies still for it
        slept: 0, still: false,
      });
      this.wear('bare');
      this.rest();
      this.paint();
      document.addEventListener('visibilitychange', () => this.clock());
    }

    // ---- the clock

    // Runs it until stop(), but never while the page is hidden. each(dt) is called before every step.
    start(each) {
      this.running = true;
      this.each = each;
      this.clock();
    }

    stop() {
      this.running = false;
      this.clock();
    }

    clock() {
      if (this.running && !document.hidden) {
        if (this.frame || this.timer) return;
        this.stir();
        this.last = null;
        this.frame = requestAnimationFrame(this.step);
      } else {
        cancelAnimationFrame(this.frame);
        clearTimeout(this.timer);
        this.frame = this.timer = 0;
      }
    }

    // It breathes again, and it is a while before it stops.
    stir() {
      this.slept = 0;
      this.still = false;
    }

    // Straight back to every frame, for something that has just been set going.
    wake() {
      this.stir();
      if (!this.timer) return;
      clearTimeout(this.timer);
      this.timer = 0;
      // The time it rested is dropped, so that what was set going starts at its beginning.
      this.last = null;
      this.moved = true;
      this.frame = requestAnimationFrame(this.step);
    }

    step = (now) => {
      this.frame = 0;
      // The first frame after a pause has no time behind it.
      const dt = this.last === null ? 0 : (now - this.last) / 1000;
      this.last = now;
      if (dt > 0) {
        this.each?.(dt);
        // A tick takes at most 0.034 seconds, so the longer wait after a rest is caught up in several.
        for (let left = Math.min(dt, 0.1); left > 0.001 && this.running; left -= 0.034) this.tick(Math.min(left, 0.034));
      } else if (calm()) this.tick(0);
      this.schedule();
    };

    // The next frame while anything moves. At rest it sleeps until the next drawing, blink or fidget is due, since
    // asking for every frame costs much even when nothing is drawn.
    schedule() {
      if (this.frame || !this.running || document.hidden) return;
      if (this.moved && !calm()) {
        this.frame = requestAnimationFrame(this.step);
        return;
      }
      // A fidget that is not being counted down would otherwise stay due, and every frame be asked for.
      const due = this.idles && !calm() ? this.fidget : AMBIENT;
      // With motion turned down it only has to be drawn soon after it was woken.
      let rest = this.still ? LOOK : Math.max(0, Math.min(AMBIENT, this.blink, due));
      if (this.unseen || (calm() && !this.moved)) rest = 0.25;
      this.timer = setTimeout(() => {
        this.timer = 0;
        this.frame = requestAnimationFrame(this.step);
      }, rest * 1000);
    }

    // ---- playing acts

    rest() {
      this.pose = {
        sq: 0, roll: 0, spin: 0, nod: 0, sway: 0, shake: 0, wave: 0, legs: [[0, 0], [0, 0], [0, 0], [0, 0]],
        // turned about its height, in radians; swung from a point it is held by; legs drawn in; ears folded over
        yaw: 0, hang: 0, grip: [0, -21], tuck: 0, ears: 0,
        // eyes turned to its snout; red in the face; a glow about it; stars round its head, each from 0 to 1
        cross: 0, flush: 0, glow: 0, stars: 0,
        // what it holds or wears, how far open or how high above its place, and what is at its snout
        prop: '', open: 1, drop: 0, glint: -1, gum: 0, visitor: null,
      };
      this.head = this.going = 0;
    }

    now(...acts) {
      this.wake();
      const { spin } = this.pose;
      this.idling = false;
      this.queue = [...this.ground(), ...acts];
      this.act = null;
      this.under = 0;
      this.rest();
      // In the air it stays turned as it is, for the fall to turn it upright.
      if (this.h >= 0.01 && !this.perch) this.pose.spin = spin;
      this.up = 0;
      return this;
    }

    // As now(), but from where it is, in the air too: for a hand, which keeps it up or throws it.
    seize(...acts) {
      this.wake();
      this.idling = false;
      this.queue = acts;
      this.act = null;
      this.up = 0;
      Object.assign(this, { clip: false, perch: false });
      return this;
    }

    // What it stands in now begins somewhere else: it and all it threw about are seen where they were.
    shift(dx, dy) {
      this.x += dx;
      this.h += dy;
      if (this.under !== null) this.under += dy;
      for (const b of this.bits) {
        b.x += dx;
        b.y -= dy;
      }
      this.paint();
    }

    then(...acts) {
      this.wake();
      this.queue.push(...acts);
      return this;
    }

    next(...acts) {
      this.wake();
      this.queue.unshift(...acts);
    }

    get busy() {
      return !!this.act || this.queue.length > 0;
    }

    // Nothing of it can be seen, and nothing it was sent to do is under way.
    get unseen() {
      return this.covered && !this.busy && this.bits.length === 0;
    }

    get starved() {
      return this.shaped < -0.5;
    }

    get idles() {
      return !this.busy && (this.mood === 'fine' || (this.starved && this.mood !== 'sleep')) && !this.perch;
    }

    // How high its feet are while it looks over the edge.
    get peek() {
      return PEEK;
    }

    do(on) {
      return { d: 0.001, on };
    }

    wait(d, face, look) {
      return {
        d,
        on: () => {
          if (face !== undefined) this.face = face;
          if (look) this.lookAt = look;
        },
      };
    }

    // Whatever it was doing, it first falls to the ground, or climbs out if it was still behind the edge.
    ground() {
      const h = this.h;
      const speed = this.vh || 0;
      if (this.perch || Math.abs(h) < 0.01) return [];
      if (h < 0) {
        if (this.clip && h > -45) return this.leap(0, 5, h);
        return [this.do(() => Object.assign(this, { h: 0, clip: false }))];
      }
      const d = (speed + Math.sqrt(speed * speed + 2 * GRAVITY * h)) / GRAVITY;
      const { spin } = this.pose;
      const upright = Math.round(spin / 360) * 360;
      const fall = (u) => {
        const t = u * d;
        this.pose.spin = u >= 1 ? 0 : spin + (upright - spin) * u;
        this.h = u >= 1 ? 0 : Math.max(0, h + speed * t - (GRAVITY * t * t) / 2);
        if (u >= 1) this.land(8);
      };
      return [{ d, f: fall }];
    }

    land(high) {
      this.S.x = -clamp(0.07 + high * 0.008, 0.08, 0.27);
      this.S.v = 0;
      if (high > 7) this.puff(high > 16 ? 3 : 2);
      if (high > 5) this.tip(Math.min(170, 45 + high * 3));
      if (high > 24) this.bit(BITS.wave, { y: 0, life: 0.42, s0: 0.7, s1: 2.3 });
    }

    // ---- ways of getting about

    // Crouch, a true throw under one gravity, and a landing that gives. turns: how many times it goes over.
    leap(dx, high, from = 0, turns = 0) {
      const rising = Math.sqrt((2 * (high - from)) / GRAVITY);
      const air = rising + Math.sqrt((2 * high) / GRAVITY);
      let x0;

      const crouch = {
        d: clamp(0.06 + high * 0.0028, 0.07, 0.16),
        on: () => {
          x0 = this.x;
          // Far enough, it faces where it jumps.
          if (Math.abs(dx) > 14) this.going = Math.sign(dx);
          else if (dx) this.head = Math.sign(dx);
        },
        f: (u) => {
          this.S.x = -clamp(0.13 + high * 0.005, 0, 0.27) * smooth(u);
          this.S.v = 0;
          // Behind an edge it ducks; on a ledge its feet stay where they are.
          if (from) this.h = from - (this.clip ? 4 * smooth(u) : 0);
        },
      };
      const flight = {
        flies: true,
        d: air,
        on: () => {
          this.S.x = 0.1;
          this.S.v = 0.6;
        },
        f: (u) => {
          const t = u * air;
          const tuck = Math.sin(Math.PI * u);
          this.h = u >= 1 ? 0 : from + Math.sqrt(2 * GRAVITY * (high - from)) * t - (GRAVITY * t * t) / 2;
          this.x = x0 + dx * u;
          if (this.h >= 0 || u > 0.6) this.clip = false;
          this.pose.roll = Math.sign(dx) * (u - 0.5) * Math.min(18, Math.abs(dx) * 0.4);
          // Within one turn, so that however often it goes round it is upright at 0.
          this.pose.spin = (turns * 360 * smooth(clamp((u - 0.06) / 0.88, 0, 1))) % 360;
          this.pose.legs = [[-3 * tuck, -2.5 * tuck], [3 * tuck, -2.5 * tuck], [-4 * tuck, -1.5 * tuck], [4 * tuck, -1.5 * tuck]];
        },
      };
      const landing = {
        d: 0.05,
        on: () => {
          this.h = 0;
          this.x = x0 + dx;
          const { head, going } = this;
          this.rest();
          Object.assign(this, { head, going });
          this.land(high);
        },
      };
      return [crouch, flight, landing];
    }

    // Its feet and the rock of its body, by the way it has made. A hoof that is down stays where it is on the ground
    // until it is lifted, rolled over its toe and swung forward. much: 0 standing to 1 in full stride. measures:
    // those of the gait, where it walks by its own.
    stride(made, gait, dir, much, measures = GAITS[gait]) {
      const { at, down, way, lift } = measures;
      const cycle = made / way;
      const reach = way * down;
      const legs = at.map((from) => {
        const q = (((cycle - from) % 1) + 1) % 1;
        if (q < down) {
          const x = reach * (0.5 - q / down) * much;
          return [dir * x, 0, -dir * x * 3.1];
        }
        const s = (q - down) / (1 - down);
        const x = reach * (smooth(s) - 0.5) * much;
        const up = Math.sin(Math.PI * s) * much;
        return [dir * x, -lift * up, -dir * x * 3.1 + dir * 20 * up * (1 - s)];
      });
      const [nearHind, nearFore, farHind, farFore] = legs;
      this.pose.legs = dir > 0 ? [nearHind, nearFore, farHind, farFore] : [nearFore, nearHind, farFore, farHind];

      const beat = cycle * TAU;
      if (gait === 'run') {
        // Thrown up by its hind legs, gathered in the air, caught by the fore.
        const air = 0.5 + 0.5 * Math.cos(beat + 0.2);
        this.up = 4.6 * air * much;
        this.pose.roll = dir * (3 - 6.5 * Math.sin(beat)) * much;
        this.pose.sq = (0.05 * Math.cos(beat) - 0.02) * much;
      } else {
        const trots = gait === 'trot';
        const bob = Math.abs(Math.sin(beat));
        this.up = (trots ? 2.5 : 0.7) * bob * much;
        this.pose.roll = dir * (trots ? 2.2 : 0.8 + 1.4 * Math.sin(beat * 2)) * much;
        this.pose.sq = (trots ? 0.03 * bob - 0.022 : 0) * much;
        // Walking, its whole weight goes from side to side.
        this.pose.sway = trots ? 0 : Math.sin(beat) * 0.8 * much;
        // Fat, it waddles.
        this.pose.roll += Math.sin(beat) * 4.5 * Math.max(0, this.shaped) * much;
      }
      this.pose.nod = Math.sin(beat * 2 + 0.6) * (gait === 'walk' ? 0.8 : 0.5) * much;
      this.going = dir;
      return cycle;
    }

    // On foot to where it is sent: a few steps at a walk, further at a trot, and a long way at a run. pace: pixels a
    // second, where it is in no hurry.
    go(to, pace = 0) {
      const distance = to - this.x;
      const far = Math.abs(distance);
      const dir = Math.sign(distance);
      if (far < 0.5) return [];
      const d = pace ? far / pace + 0.2 : clamp(far / 178 + 0.2, 0.3, 1.8);
      const ramp = Math.min(0.2, d * 0.3);
      const speed = far / (d - ramp);
      const gait = speed < 85 ? 'walk' : speed < 172 || far < 90 ? 'trot' : 'run';
      const { way } = GAITS[gait];
      let x0;
      let steps;

      // How far along the way it is, 0 to 1: speeding up, steady, slowing down.
      const along = (t) => {
        const rate = 1 / (d - ramp);
        if (t < ramp) return (rate * t * t) / (2 * ramp);
        if (t > d - ramp) return 1 - (rate * (d - t) ** 2) / (2 * ramp);
        return rate * (t - ramp / 2);
      };
      const f = (u) => {
        const gone = along(u * d) * far;
        this.x = x0 + dir * gone;
        const much = clamp(Math.min(gone, far - gone) / Math.min(9, far / 3), 0, 1);
        const step = Math.floor(this.stride(gone, gait, dir, much));
        if (step !== steps) {
          steps = step;
          if (gait === 'run') this.dust(-dir);
        }
        // Pulling up, it leans back on its heels.
        const stops = gait === 'run' ? smooth(clamp((u * d - (d - ramp * 1.5)) / ramp, 0, 1)) : 0;
        this.pose.roll -= dir * 8 * stops * (1 - smooth(clamp((u - 0.93) / 0.07, 0, 1)));
        if (stops > 0.3 && this.bits.length < 30 && Math.random() < 0.3) this.dust(dir);
        if (u >= 1) {
          this.x = to;
          this.up = 0;
          this.rest();
        }
      };
      const on = () => {
        x0 = this.x;
        steps = 0;
        this.going = dir;
      };
      // Pushed off from, the ground gives a little dust.
      return [{ d, on: gait === 'run' ? () => (on(), this.puff(1)) : on, f }];
    }

    // An act that takes its height from where it is to another, shaped by ease.
    climb(to, d, ease, then) {
      let from;
      return {
        d,
        on: () => {
          from = this.h;
          then?.();
        },
        f: (u) => {
          this.h = from + (to - from) * ease(u);
        },
      };
    }

    // Up from behind what it stands on: ears, eyes, a look both ways, then out.
    rise(peek = true) {
      const hide = this.do(() => {
        Object.assign(this, { clip: true, h: HIDDEN, face: null });
        this.lookAt = [0, 0];
      });
      if (!peek) return [hide, this.climb(-22, 0.12, easeOut), ...this.leap(0, 7, -22)];
      return [
        hide,
        this.climb(PEEK, 0.3, easeOut),
        this.wait(0.26, null, [-3.5, 0]),
        this.wait(0.3, null, [3.5, 0]),
        this.wait(0.12, null, [0, -1]),
        ...this.leap(0, 10, PEEK),
        this.wait(0.1, null, [0, 0]),
      ];
    }

    // Up to the edge, to stay there with its paws over it.
    hang() {
      const up = this.climb(PEEK + 2, 0.34, easeOut);
      const climb = up.f;
      up.f = (u) => {
        climb(u);
        if (u > 0.55) this.perch = true;
      };
      return [this.do(() => Object.assign(this, { clip: true, h: HIDDEN })), up];
    }

    duck() {
      const letGo = () => Object.assign(this, { clip: true, perch: false });
      return [this.climb(-54, 0.13, (u) => u * u, letGo)];
    }

    // Round the edge of the screen: snout first, a look, a wave, and in it hops.
    lean(edge, side, to) {
      const at = (u) => edge + side * (27 - 23 * u);
      return [
        this.do(() => {
          Object.assign(this, { x: at(0), h: 0, clip: false, head: -side });
          this.pose.roll = -side * 17;
        }),
        { d: 0.34, f: (u) => (this.x = at(easeOut(u))) },
        this.wait(0.32, null, [-side * 3.5, 0]),
        this.wait(0.28, null, [-side * 2, -3]),
        { d: 0.12, f: (u) => (this.pose.roll = -side * 17 * (1 - u)) },
        ...this.leap(to - at(1), 16),
      ];
    }

    // ---- the little plays

    cheer(times = 2, high = 15) {
      return Array.from({ length: times }, (_, i) => this.leap(0, i % 2 ? high * 0.6 : high)).flat();
    }

    flip() {
      return this.leap(0, 40, 0, 1);
    }

    wiggle(d = 0.7) {
      const f = (u) => {
        const a = Math.sin(u * TAU * 3.5) * Math.sin(Math.PI * u);
        this.pose.roll = a * 6;
        this.pose.sway = a * 2.5;
        this.pose.legs = [[0, a > 0.4 ? -2 : 0], [0, a < -0.4 ? -2 : 0], [0, 0], [0, 0]];
        if (u >= 1) this.rest();
      };
      return [{ d, f }];
    }

    sniff(dir = 0) {
      const on = () => {
        this.lookAt = [dir * 2.5, 3];
        this.head = dir * 0.6;
      };
      const f = (u) => {
        this.pose.nod = 3.5 * Math.sin(Math.PI * Math.min(1, u * 1.2));
        this.N.x = 0.1 * Math.sin(u * TAU * 6);
        this.N.v = 0;
        if (u >= 1) {
          this.rest();
          this.lookAt = [0, 0];
        }
      };
      return [{ d: 0.9, on, f }];
    }

    sneeze() {
      const windUp = {
        d: 0.62,
        on: () => (this.face = 'squint'),
        f: (u) => {
          this.S.x = 0.1 * smooth(u);
          this.S.v = 0;
          this.pose.nod = -3.5 * smooth(u) + (u > 0.6 ? Math.sin(u * 90) * 0.5 : 0);
        },
      };
      // Out comes a coin, up and back into its slot.
      const burst = {
        d: 0.12,
        on: () => {
          this.pose.nod = 4;
          this.S.x = -0.2;
          this.S.v = 0;
          this.N.v = 12;
          this.E.v += 260;
          this.puff(3, -12);
          this.coin(0, -39, 0, -250, { back: true });
        },
      };
      const watch = {
        d: 0.36,
        on: () => {
          this.face = 'wow';
          this.pose.nod = 0;
          this.lookAt = [0, -4];
        },
      };
      const caught = this.do(() => {
        this.gulp();
        this.lookAt = [0, 0];
      });
      return [windUp, burst, watch, caught, this.wait(0.5, 'happy'), this.do(() => (this.face = null))];
    }

    yawn() {
      const f = (u) => {
        const a = Math.sin(Math.PI * u);
        this.pose.sq = 0.09 * a;
        this.pose.nod = -2.5 * a;
        if (u >= 1) this.rest();
      };
      return [{ d: 1.25, on: () => (this.face = 'yawn'), f }];
    }

    // It listens to what is left inside.
    rattle() {
      const shake = {
        d: 0.6,
        on: () => (this.face = 'squint'),
        f: (u) => {
          this.pose.shake = Math.sin(u * TAU * 6) * 3 * Math.sin(Math.PI * u);
          this.pose.roll = this.pose.shake * 1.8;
          if (u >= 1) this.rest();
        },
      };
      return [shake, this.wait(0.35, 'wow', [0, -3]), this.wait(0.05, null, [0, 0])];
    }

    dance() {
      const beat = (i) => {
        const side = i % 2 ? 1 : -1;
        return {
          d: 0.25,
          on: () => {
            this.face = 'happy';
            if (i === 2) this.heart(-14);
            if (i === 4) this.heart(14);
          },
          f: (u) => {
            const a = Math.sin(Math.PI * u);
            this.pose.roll = side * 9 * a;
            this.pose.sway = side * 3 * a;
            this.up = 3.5 * a;
            this.pose.legs = side > 0 ? [[0, -4 * a], [0, 0], [0, -3 * a], [0, 0]] : [[0, 0], [0, -4 * a], [0, 0], [0, -3 * a]];
            if (u >= 1) {
              this.up = 0;
              this.rest();
            }
          },
        };
      };
      return [...Array.from({ length: 6 }, (_, i) => beat(i)), this.do(() => (this.face = null))];
    }

    wave() {
      const f = (u) => {
        const a = clamp(Math.min(u, 1 - u) * 7, 0, 1);
        this.pose.wave = a;
        this.pose.roll = -5 * a;
        if (u >= 1) this.rest();
      };
      return [{ d: 0.95, on: () => (this.face = 'happy'), f }, this.do(() => (this.face = null))];
    }

    love() {
      const d = 1.1;
      let thrown = 0;
      const on = () => {
        this.face = 'happy';
        thrown = 0;
      };
      const f = (u) => {
        for (; thrown < HEARTS.length && u * d >= HEARTS[thrown][0]; thrown++) this.heart(HEARTS[thrown][1]);
        this.pose.sway = Math.sin(u * TAU * 1.5) * 2;
        this.pose.roll = Math.sin(u * TAU * 1.5) * 5 * (1 - u);
        this.pose.sq = -0.05 * Math.sin(Math.PI * u);
        if (u >= 1) this.rest();
      };
      return [{ d, on, f }, this.do(() => (this.face = null))];
    }

    // A coin in or out of its slot: the whole of it feels it.
    gulp() {
      this.wake();
      this.S.x = -0.17;
      this.S.v = 0;
      this.E.v += 130;
      this.EV.v += 180;
      // The slot is under its hat.
      this.tip(150);
      this.sparkle(-9, -40);
      this.sparkle(9, -42);
    }

    hiccup() {
      const squeeze = {
        d: 0.11,
        f: (u) => {
          this.S.x = -0.17 * smooth(u);
          this.S.v = 0;
        },
      };
      const pop = this.do(() => {
        this.S.x = 0.15;
        this.S.v = 0;
        this.EV.v -= 220;
        this.face = 'wow';
        this.up = 0;
      });
      return [squeeze, pop];
    }

    // ---- what flies about it, all under the same gravity

    // hold: solid to its end; pop: it swells as it appears; bounce: how much of its speed the ground gives back;
    // home: after so many seconds it turns back to the slot; path: where it is at an age, instead of thrown;
    // done: called where it ends.
    bit(art, options) {
      if (this.bits.length >= MOST || calm()) return;
      this.wake();
      const el = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      // A drawing already in the page is copied as nodes: as text its styles would be written anew, and refused.
      if (typeof art === 'string') el.innerHTML = art;
      else el.append(...art.map((node) => node.cloneNode(true)));
      this.parts.fx[0].append(el);
      const bit = {
        el, age: 0, vx: 0, vy: 0, g: 0, life: 1, r: 0, vr: 0, s0: 1, s1: 1,
        ...options,
        x: (options.x || 0) + this.x,
        y: (options.y || 0) - (options.ground ? 0 : this.clip || this.perch ? Math.max(0, this.h) : this.h),
      };
      this.bits.push(bit);
      return bit;
    }

    puff(count, y = -1) {
      for (let i = 0; i < count; i++) {
        for (const side of [-1, 1]) {
          this.bit(BITS.puff, {
            x: side * 15, y, vx: side * (30 + i * 19), vy: -12 - i * 10, g: 14, life: 0.4 + i * 0.07, s0: 0.45, s1: 1.7 - i * 0.2,
          });
        }
      }
    }

    dust(dir) {
      this.bit(BITS.dust, { x: dir * 13, y: -1, vx: dir * 26, vy: -20, g: 30, life: 0.36, s0: 0.5, s1: 1.6 });
    }

    heart(x, y = -40) {
      this.bit(BITS.heart, { x, y, vx: x * 0.7, vy: -34, life: 1.1, sway: 5, s0: 0.3, s1: 1.3, pop: true, r: x * 0.8 });
    }

    sparkle(x, y) {
      this.bit(BITS.sparkle, { x, y, vx: x * 2, vy: -22, life: 0.5, vr: 160, s0: 1.1, s1: 0.1 });
    }

    // back: it falls to the height it left from, rather than fading on the way.
    coin(x, y, vx, vy, options = {}) {
      const life = options.back ? (2 * -vy) / 1000 : 0.9;
      return this.bit(BITS.COIN, { x, y, vx, vy, g: 1000, life, flip: 14, hold: true, ...options });
    }

    confetti() {
      const papers = [BITS.paper, BITS.paper, BITS.dot, BITS.curl];
      for (let i = 0; i < 26; i++) {
        const spread = (i / 25) * 2 - 1;
        this.bit(papers[i % 4](CONFETTI[i % 6]), {
          y: -36,
          vx: spread * 135 + ((i * 37) % 17) - 8,
          vy: -175 - ((i * 53) % 95),
          g: 330, life: 1.15 + (i % 3) * 0.12, r: i * 40, vr: 300 + i * 22, flip: 9 + (i % 5),
        });
      }
    }

    // A ring of small things thrown outwards, all at once.
    burst(art, count, speed, { x = 0, y = -21, from = 0, ...more } = {}) {
      for (let i = 0; i < count; i++) {
        const a = from + (i / count) * TAU;
        const [cos, sin] = [Math.cos(a), Math.sin(a)];
        this.bit(art, { x: x + cos * 6, y: y + sin * 6, vx: cos * speed, vy: sin * speed, life: 0.5, s0: 1, s1: 0.2, vr: 140, ...more });
      }
    }

    fly(dt) {
      for (const b of this.bits) {
        b.age += dt;
        const u = b.age / b.life;
        if (u >= 1) {
          this.end(b);
          continue;
        }
        if (b.path) [b.x, b.y] = b.path(b.age);
        else if (b.home && b.age > b.home) this.homeward(b, dt);
        else {
          b.vy += b.g * dt;
          b.x += b.vx * dt;
          b.y += b.vy * dt;
          if (b.bounce && b.y > (b.rest || 0) && b.vy > 0) {
            b.y = b.rest || 0;
            const still = b.vy < 60;
            b.vy = still ? 0 : -b.vy * b.bounce;
            b.vx *= still ? 0 : 0.72;
            b.vr *= still ? 0 : -0.5;
            if (still) b.g = 0;
          }
        }
        if (b.gone) continue;
        if (b.turn) b.r = b.turn(b.age);
        else b.r += b.vr * dt;
        let size = b.s0 + (b.s1 - b.s0) * easeOut(u);
        if (b.pop) size *= 1 + 0.45 * Math.sin(Math.min(1, b.age / 0.22) * Math.PI);
        const turned = b.flip && !(b.bounce && b.g === 0) ? Math.cos(b.age * b.flip) : 1;
        const x = b.x - this.x + (b.sway ? Math.sin(b.age * 5) * b.sway * 0.6 : 0);
        // Never quite edge on, or it would blink out.
        const wide = size * (Math.abs(turned) < 0.12 ? 0.12 : turned);
        set(b.el, 'transform', `translate(${num(x)} ${num(b.y)}) rotate(${num(b.r)}) scale(${num(wide)} ${num(size)})`);
        set(b.el, 'opacity', num(b.hold ? 1 : Math.min(1, (1 - u) * 2.5)));
      }
      this.bits = this.bits.filter((b) => !b.gone);
    }

    // Drawn back into the slot, faster and faster.
    homeward(b, dt) {
      const dx = this.x - b.x;
      const dy = SLOT - this.h - b.y;
      const far = Math.hypot(dx, dy) || 1;
      b.pull = (b.pull || 60) + 1500 * dt;
      const step = b.pull * dt;
      if (step >= far - 3) return this.end(b);
      // Up and over rather than through its face.
      const lift = clamp(Math.abs(dx) / 40, 0, 1) * 0.6;
      b.x += (dx / far) * step;
      b.y += (dy / far - lift) * step;
    }

    end(b) {
      b.el.remove();
      b.gone = true;
      b.done?.();
    }

    clear() {
      for (const b of this.bits.splice(0)) b.el.remove();
    }

    // ---- a step of time

    // Moves everything on by dt seconds, and draws it: at every step while something moves, less often while not.
    tick(dt) {
      if (this.unseen) {
        this.moved = false;
        return;
      }
      if (calm()) return this.hold();
      if (this.still) return;
      dt = clamp(dt, 0.001, 0.034);
      this.t += dt;
      this.play(dt);
      if (!this.busy) {
        this.head = this.going = 0;
        if (this.idles) this.idle(dt);
      }
      const restless = this.settle(dt);
      if (this.hatH > 0) this.tumble(dt);
      // What it ate shows for a while.
      if (this.meal > 0) this.meal = Math.max(0, this.meal - dt / 60);
      this.blink -= dt;
      if (this.blink < -0.13) this.blink = Math.random() < 0.22 ? 0.12 : 1.8 + Math.random() * 3.2;
      this.flick = Math.max(0, this.flick - dt * 2.7);
      this.fly(dt);

      const stance = [this.x, this.h, this.up, this.face, this.mood, this.perch, this.clip, this.night].join();
      const moving =
        restless || stance !== this.stance || this.busy || this.bits.length > 0 || this.blink < 0 || this.flick > 0 ||
        this.face === 'happy' || this.hatH > 0;
      const asleep = this.mood === 'sleep' && stance === this.stance && !this.busy && !this.bits.length && !(this.hatH > 0);
      this.slept = asleep ? this.slept + dt : 0;
      // Long asleep, it ends the breath it is on and lies as it is drawn then.
      const drawn = Math.sin((this.t - dt) * BREATH.sleep);
      this.still = this.slept > DEEP && drawn < 0 && Math.sin(this.t * BREATH.sleep) >= 0;
      this.stance = stance;
      this.since += dt;
      // One more drawing once it stops, so that what is left on screen is where it came to rest.
      if (moving || this.moved || this.since >= AMBIENT || this.still) this.paint();
      this.moved = moving && !this.still;
    }

    play(dt) {
      const x = this.x;
      const h = this.h + this.up;
      let left = dt;
      for (let guard = 0; guard < 14 && this.busy; guard++) {
        try {
          if (!this.act) {
            const act = this.queue.shift();
            this.act = { act, t: 0 };
            act.on?.();
            if (!this.act) continue;
          }
          const current = this.act;
          current.t += left;
          current.act.f?.(clamp(current.t / current.act.d, 0, 1));
          if (current.t < current.act.d) break;
          left = current.t - current.act.d;
          if (this.act === current) this.act = null;
        } catch (error) {
          console.error(error);
          this.drop();
        }
      }
      this.vx = (this.x - x) / dt;
      this.vh = (this.h + this.up - h) / dt;
    }

    // After an act has failed: what was to come is dropped, and it stands on the ground again.
    drop() {
      this.act = null;
      this.queue = [];
      this.rest();
      Object.assign(this, { up: 0, face: null, lookAt: [0, 0] });
      if (!this.perch) Object.assign(this, { h: 0, vh: 0, clip: false });
    }

    get low() {
      // Starved, it stays on its feet, for as long as they hold it.
      return this.mood === 'sleep' || (this.mood === 'flat' && !this.starved);
    }

    // Where each soft part is heading: [spring, target, stiffness, damping, how far off still shows].
    springs() {
      const asleep = this.mood === 'sleep';
      const low = this.low;
      const fat = Math.max(0, this.shaped);
      const breath = Math.sin(this.t * BREATH[asleep ? 'sleep' : 'awake']) * (asleep ? 0.035 : 0.014);
      const base = (low ? -0.17 : 0) + breath;
      const droop = low ? -24 : this.mood === 'worry' ? -16 : Math.min(0, this.shaped) * 11;
      return [
        // A fat one wobbles for longer.
        [this.S, base + this.pose.sq, 400 - fat * 110, 17 - fat * 7, 0.008],
        [this.T, clamp(this.head, -1, 1), 210, 25, 0.03],
        [this.V, clamp(this.going, -1, 1), 170, 21, 0.03],
        [this.F, this.full, 90, 11, 0.02],
        [this.B, clamp(this.build + this.meal, -1, 1), 60, 9, 0.01],
        [this.E, clamp(-this.vx * 0.075, -20, 20), 210, 11, 0.5],
        [this.EV, clamp(-this.vh * 0.11, -32, 40) + droop, 230, 12, 0.5],
        [this.W, clamp(-this.vx * 0.14, -34, 34), 150, 8, 0.5],
        [this.N, 0, 520, 15, 0.008],
        [this.P, clamp(-this.vx * 0.1 + this.vh * 0.02, -30, 30), 120, 7, 0.5],
        [this.H, low ? 1 : 0, 130, 19, 0.02],
      ];
    }

    // In four small steps, so that the stiff springs stay steady. True while any of it visibly moves.
    settle(dt) {
      const springs = this.springs();
      const small = dt / 4;
      for (let i = 0; i < 4; i++) {
        for (const [s, to, stiffness, damping] of springs) spring(s, to, stiffness, damping, small);
        const k = Math.min(1, small * 14);
        this.L.x += (this.lookAt[0] - this.L.x) * k;
        this.L.y += (this.lookAt[1] - this.L.y) * k;
      }
      const looking = Math.abs(this.lookAt[0] - this.L.x) + Math.abs(this.lookAt[1] - this.L.y) > 0.1;
      return looking || springs.some(([s, to, , , shows]) => Math.abs(s.x - to) > shows || Math.abs(s.v) > shows * 10);
    }

    // With motion turned down: standing where it is, with the face of its mood, and nothing moving.
    hold() {
      if (this.busy) {
        // What was under way ends at once, so that what it was to do is still done and whoever waits hears of it.
        // Bounded, for acts that keep adding more: the rest follows at the next step.
        for (let i = 0; i < 100 && this.busy; i++) this.play(Infinity);
        this.face = null;
        // Over an edge, its eyes are left where its last act put them.
        if (!this.perch) this.lookAt = [0, 0];
      }
      this.rest();
      if (!this.perch) Object.assign(this, { h: 0, clip: false });
      Object.assign(this, { up: 0, vx: 0, vh: 0, blink: 1.5, flick: 0, under: 0, hatH: 0, hatV: 0 });
      this.moved = false;
      this.clear();
      for (const [s, to] of this.springs()) Object.assign(s, { x: to, v: 0 });
      // Breathing is left out of the shape it holds.
      this.S.x = this.low ? -0.17 : 0;
      [this.L.x, this.L.y] = this.lookAt;
      this.paint();
    }

    // Now and then it does something of its own, never the same thing twice in a row.
    idle(dt) {
      this.fidget -= dt;
      if (this.fidget > 0) return;
      this.fidget = 3.5 + Math.random() * 4.5;
      const flick = {
        d: 0.3,
        on: () => {
          this.earOnly = Math.random() < 0.5 ? 0 : 1;
          this.flick = 1;
        },
      };
      const all = {
        look: () => [this.wait(0.8, null, [-3.5, -0.5]), this.wait(0.7, null, [3.5, -0.5]), this.wait(0.1, null, [0, 0])],
        flick: () => [flick],
        sniff: () => this.sniff(Math.random() < 0.5 ? -1 : 1),
        hop: () => this.leap(0, 5),
      };
      const { starved } = this;
      const more = starved ? HUNGRY : this.shaped > 0.5 ? STUFFED : {};
      // With nothing left, it is in no mood for more than that.
      const usual = this.mood === 'fine' ? { ...FIDGETS, ...(this.roomy && SHOWS) } : { look: 3, flick: 2, sniff: 3 };
      const names = Object.entries({ ...usual, ...more })
        // It has no coins to play with.
        .filter(([name]) => !(starved && ['juggle', 'football', 'cool'].includes(name)))
        .filter(([name]) => name !== this.did)
        .flatMap(([name, weight]) => Array(weight).fill(name));
      this.did = names[Math.floor(Math.random() * names.length)];
      this.then(...(all[this.did]?.() || this[this.did]()));
      this.idling = true;
    }

    // ---- drawing it as it is now

    paint() {
      this.since = 0;
      const turn = this.T.x;
      const squash = clamp(this.S.x, -0.5, 0.35);
      const sy = 1 + squash;
      const plump = 0.95 + 0.11 * clamp(this.F.x, 0, 1.2);
      this.paintBuild();
      // From the side it is longer.
      const sx = (plump / Math.sqrt(sy)) * (1 + 0.12 * Math.abs(clamp(this.V.x, -1, 1)));

      this.paintFace();
      const place = `translate(${num(this.x - 32)}px,-56px)`;
      if (place !== this.place) this.box.style.transform = this.place = place;
      this.paintBody(sx, sy);
      this.paintLegs(plump);
      this.paintHead(turn);
      this.paintTail(turn, plump);
      this.keepHat();
      this.paintProps(turn);
      this.paintClothes(turn);
      this.paintAround(sx);
    }

    // Its outline, and what goes with a thin one and a fat one. Redrawn only as it grows or shrinks.
    paintBuild() {
      const b = Math.round(clamp(this.B.x, -1.1, 1.1) * 50) / 50;
      if (b === this.shaped) return;
      this.shaped = b;
      const { hull: outline, under, gloss, ribs, chins } = this.parts;
      const thin = Math.max(0, -b);
      const fat = Math.max(0, b);
      const { d, wide, top } = hull(b);
      for (const el of outline) el.setAttribute('d', d);
      // How far the top of its head is from where it usually is; how much wider it is, all over and on its round side;
      // and how high its longer legs carry it.
      Object.assign(this, { crest: top + 41, wide, girth: 1 + fat * 0.27 - thin * 0.12, stilts: thin * 3.6 });
      set(under[0], 'transform', `scale(${num(wide / 22)} 1) translate(0 ${num(fat * 2.5)})`);
      set(gloss[0], 'transform', `translate(0 ${num(this.crest)}) scale(${num(1 + (wide / 22 - 1) * 0.9)} 1)`);
      show(ribs[0], thin > 0.3);
      if (thin > 0.3) set(ribs[0], 'opacity', num(clamp((thin - 0.3) / 0.45, 0, 1)));
      show(chins[0], fat > 0.35);
      if (fat > 0.35) set(chins[0], 'opacity', num(clamp((fat - 0.35) / 0.4, 0, 1)));
    }

    // Dresses it at once: the name of an outfit in PiggyClothes.
    wear(name) {
      if (name === this.outfit) return;
      this.outfit = name;
      const { HATS, SPECS, CAPES, OUTFITS } = PiggyClothes;
      const wears = (this.wears = OUTFITS[name] || {});
      const { hat, specs, cape, neck, sleeve, cuff, wrap, tile, rim } = this.parts;
      Object.assign(this, { hatH: 0, hatV: 0, lost: false });
      hat[0].innerHTML = HATS[wears.hat] || '';
      specs[0].innerHTML = SPECS[wears.specs] || '';
      cape[0].innerHTML = CAPES[wears.cape] || '';
      neck[0].innerHTML = wears.neck || wears.wrap?.tail || '';
      for (const el of sleeve) show(el, !!wears.sleeves);
      if (wears.sleeves) for (const el of cuff) el.setAttribute('fill', wears.sleeves);
      show(wrap[0], !!wears.wrap);
      const cloth = wears.wrap?.cloth;
      const { id } = this.svg.dataset;
      tile[0].innerHTML = cloth ? `<pattern id="${id}t" patternUnits="userSpaceOnUse" width="${cloth.w}" height="${cloth.h}">${cloth.art}</pattern>` : '';
      if (wears.wrap) {
        rim[0].setAttribute('stroke', wears.wrap.rim);
        rim[0].setAttribute('stroke-width', wears.wrap.wide);
      }
      this.wake();
    }

    // Its clothes, cut to its body: a hole for the face, that goes round with it.
    paintClothes(turn) {
      const { cape, wrap, cloth, rim, tile, neck, specs, hat } = this.parts;
      const { wears, pose } = this;
      const yaw = Math.atan2(Math.sin(this.turned), Math.cos(this.turned));
      const front = turn * 6 + this.L.x * 0.5;
      if (wears.cape) {
        // It hangs behind, and streams out as it goes.
        const goes = clamp(this.V.x, -1, 1);
        const beats = this.up > 0.5 || Math.abs(goes) > 0.3 ? 1 - 0.3 * Math.abs(Math.sin(this.t * 34)) : 1;
        // Wings sit on its back, and stand up over it from the side.
        if (wears.cape === 'wings') set(cape[0], 'transform', `translate(${num(-goes * 9)} ${num(this.crest - Math.abs(goes) * 10)}) scale(${num((this.girth * (1 - Math.abs(goes) * 0.62)) * beats)} 1)`);
        else set(cape[0], 'transform', `translate(${num(-goes * (wears.cape === 'pack' ? 15 : 24) * this.girth)} 0) scale(${num(this.girth * (1 - Math.abs(goes) * 0.38))} 1) skewX(${num(clamp(this.E.x * 0.35, -14, 14) - (wears.cape === 'pack' ? 0 : goes * 27))})`);
      }
      if (wears.wrap) {
        const hood = wears.wrap.cut === 'hood';
        const [spread, high, tall] = hood ? [0.8, -20.4, 15.2] : [1, -27, 20.6];
        const r = this.wide;
        // Its left and right edge as it turns; past the side of the body, an edge is out of sight.
        const edge = (a) => (Math.abs(a) < TAU / 4 ? r * Math.sin(a) : Math.sign(a) * (r + (Math.abs(a) - TAU / 4) * 15));
        const [from, to] = [edge(yaw - spread), edge(yaw + spread)];
        const gone = Math.abs(yaw) > spread + TAU / 4;
        const [cx, rx] = [(from + to) / 2 + front * 0.9, (to - from) / 2];
        const cy = high + pose.nod * 0.5 + this.crest * 0.4;
        const hole = gone ? '' : `M${num(cx - rx)} ${num(cy)}a${num(rx)} ${tall} 0 1 0 ${num(2 * rx)} 0a${num(rx)} ${tall} 0 1 0 ${num(-2 * rx)} 0Z`;
        for (const el of rim) set(el, 'd', hole);
        if (wears.wrap.cloth) for (const el of cloth) set(el, 'd', `M${num(-r - 1)} ${num(this.crest - 42)}H${num(r + 1)}V0H${num(-r - 1)}Z${hole}`);
        for (const el of cloth) show(el, !!wears.wrap.cloth);
        if (wears.wrap.cloth) set(tile[0].firstChild, 'patternTransform', `translate(${num(yaw * r * 0.9 + front * 0.5)} -44)`);
      }
      const [dx, seen] = this.round(0, 15);
      show(neck[0], !!neck[0].firstChild && seen > 0.1);
      if (seen > 0.1 && neck[0].firstChild) {
        const y = -5.6 - this.up - this.stilts + pose.nod * 0.4 - this.S.x * 5;
        set(neck[0], 'transform', `translate(${num(pose.sway + front * 0.8 + dx)} ${num(y)}) rotate(${num(this.W.x * 0.35 + pose.roll)}) scale(${num(Math.max(0.55, seen))} 1)`);
      }
      // One for a single eye is gone with it.
      const single = ['patch', 'monocle'].includes(wears.specs);
      const shown = !!wears.specs && pose.prop !== 'shades' && seen > 0.1 && !(single && yaw > 0.5);
      show(specs[0], shown);
      if (shown) {
        const [ex] = this.round(0, 19);
        const wide = 1.22 * (1 - Math.abs(turn) * 0.06) * Math.max(0.5, seen);
        set(specs[0], 'transform', `translate(${num(front * 0.85 + ex)} ${num(-23.2 + this.face_ + pose.nod * 0.8)}) scale(${num(wide)} 1.22)`);
      }
      const capped = !!HATS_(wears) && !this.lost && !this.over && !this.night;
      show(hat[0], capped);
      if (capped) set(hat[0], 'transform', this.brow(turn));
    }

    // The top of its head, where a hat sits: a loose one hops, and comes down again.
    brow(turn) {
      const goes = clamp(this.V.x, -1, 1);
      const about = Math.max(0.8, Math.abs(Math.cos(this.turned)));
      const tip = this.E.x * 0.15 + goes * 7 + Math.min(34, this.hatH * 0.9) * (this.head < 0 ? -1 : 1);
      return `translate(${num(turn * 1.5 + goes * 5)} ${num(-36.5 + this.crest - this.hatH)}) rotate(${num(tip)}) scale(${num(about)} 1)`;
    }

    // On its back on the ground it has no hat on; back on its feet, it drops onto its head again.
    keepHat() {
      const over = Math.cos((this.pose.spin * Math.PI) / 180) < -0.2 && Math.abs(this.h - (this.under ?? -1e3)) < 14;
      if (this.over && !over) Object.assign(this, { hatH: 46, hatV: 0 });
      this.over = over;
    }

    // The hat in the air above it, until it sits again.
    tumble(dt) {
      this.hatV -= 900 * dt;
      this.hatH += this.hatV * dt;
      if (this.hatH > 0) return;
      const hard = -this.hatV;
      this.hatH = 0;
      this.hatV = 0;
      if (hard > 60) this.S.x -= Math.min(0.1, hard / 2600);
      if (hard > 130) this.tip(hard * 0.3);
    }

    // Knocks its hat up by that speed.
    tip(speed) {
      // Not one that is up there already: a shower of coins would keep it there.
      if (this.lost || this.hatH > 6 || !(this.wears.hat || this.night)) return false;
      this.hatV = Math.max(this.hatV, speed);
      this.hatH = Math.max(this.hatH, 0.01);
      this.wake();
      return true;
    }

    paintFace() {
      const face = this.face || { fine: this.starved ? 'plead' : 'open', worry: 'worry', flat: 'plead', sleep: 'shut' }[this.mood];
      const worn = `${face} ${this.mood} ${this.perch}`;
      if (worn === this.worn) return;
      this.worn = worn;
      const [left, right, lips] = FACES[face];
      this.faces.forEach((el) => show(el, el.dataset.f === (el.parentNode.dataset.s < 0 ? left : right)));
      for (const el of this.lips) show(el, el.dataset.m === lips);
      show(this.parts.paws[0], this.perch);
    }

    paintBody(sx, sy) {
      const { root, squash, behind, flush } = this.parts;
      const { pose } = this;
      const lying = this.H.x;
      const swing = pose.hang ? ` rotate(${num(pose.hang)} ${num(pose.grip[0])} ${num(pose.grip[1])})` : '';
      set(root[0], 'transform', `translate(${num(pose.sway + pose.shake)} ${num(-this.h)})${swing} rotate(${num(pose.spin)} 0 -21)`);
      set(squash[0], 'transform', `translate(0 ${num(-this.up - this.stilts + lying * 4)}) rotate(${num(pose.roll)}) scale(${num(sx)} ${num(sy)})`);
      show(flush[0], pose.flush > 0);
      if (pose.flush > 0) set(flush[0], 'opacity', num(pose.flush * 0.45));
      const cut = this.clip ? behind[0].dataset.clip : '';
      if (cut === this.cut) return;
      this.cut = cut;
      if (cut) behind[0].setAttribute('clip-path', cut);
      else behind[0].removeAttribute('clip-path');
    }

    // How far it is turned about its height: in a play, and for the way it goes.
    get turned() {
      const { x } = this.V;
      return this.pose.yaw + (Math.abs(x) < 0.01 ? 0 : x * SIDE);
    }

    // Something on its round side, a radians from the front and r from the middle, as it turns by yaw: how far that
    // moves it, and how wide it is still seen. Below nothing, it has gone round the back.
    round(a, r) {
      const yaw = this.turned;
      if (!yaw) return [0, 1];
      r *= this.girth;
      return [r * (Math.sin(a + yaw) - Math.sin(a)), Math.cos(a + yaw) / Math.cos(a)];
    }

    // From the front a leg at each corner; from the side the near pair before the body and the far pair behind it. As
    // the head turns, the far legs close up and the near ones open.
    paintLegs(plump) {
      const turn = this.T.x;
      const lying = this.H.x;
      const { yaw, tuck } = this.pose;
      const spread = plump * (1 + lying * 0.35) * (yaw ? 0.6 + 0.4 * Math.abs(Math.cos(yaw)) : 1) * (1 - tuck * 0.25);
      const far = Math.abs(turn);
      const side = clamp(Math.abs(this.V.x), 0, 1);
      const right = this.V.x > 0;
      // Thin, they are long sticks close together; fat, stumps far apart.
      const thin = Math.max(0, -this.shaped);
      const fat = Math.max(0, this.shaped);
      const [fore, hind] = [9 - thin * 2.2 + fat * 3.6, 13.5 - thin * 4.8 + fat * 6];
      const long = 1 - thin * 0.12 + fat * 0.34;
      const [broad, tall] = [1 - thin * 0.34 + fat * 0.14, 1 + thin * 0.42 - fat * 0.1];
      const legs = [
        ['fl', -fore * spread + turn * 3, (right ? -12 : -10.5) * long],
        ['fr', fore * spread + turn * 3, (right ? 10.5 : 12) * long],
        ['hl', -hind * spread * (1 + (turn > 0 ? far * 0.25 : -far * 0.35)), (right ? -7.5 : -6) * long],
        ['hr', hind * spread * (1 + (turn < 0 ? far * 0.25 : -far * 0.35)), (right ? 6 : 7.5) * long],
      ];
      legs.forEach(([name, front, along], i) => {
        const x = front + (along - front) * side;
        const [dx, dy, tilt = 0] = this.pose.legs[i];
        const wave = name === 'fr' ? this.pose.wave : 0;
        const back = i > 1 ? 0.8 + side * 0.6 : 0;
        const tip = wave * (-146 + Math.sin(this.t * 21) * 20) + lying * (i % 2 ? -14 : 14) + tilt;
        const y = dy - back - wave * 21 + lying * 0.5 - tuck * 6;
        set(
          this.parts[name][0],
          'transform',
          `translate(${num(x + dx + wave * 13)} ${num(y)}) rotate(${num(tip)}) scale(${num(broad)} ${num((1 - lying * 0.25 - tuck * 0.35) * tall)})`,
        );
      });
    }

    // Eyes, cheeks, snout, mouth, slot and ears, each shifted by its own depth as the head turns.
    paintHead(turn) {
      const { eye, lid, light, cheek, snout, nose, mouth, slot, ear } = this.parts;
      const { pose } = this;
      const look = this.L;
      const far = Math.abs(turn);
      const nod = pose.nod + look.y * 0.35;
      const wide = 1 - far * 0.07;
      const front = turn * 6 + look.x * 0.5;
      const thin = Math.max(0, -this.shaped);
      const fat = Math.max(0, this.shaped);
      const raised = (this.face_ = -fat * 1.6 - thin * 0.8);
      const apart = 1 + fat * 0.12 - thin * 0.06;
      for (const el of eye) {
        const side = +el.dataset.s;
        const [dx, seen] = this.round(side * 0.56, 20);
        show(el, seen > 0.06);
        if (seen <= 0.06) continue;
        const narrow = 1.22 * (1 - thin * 0.09) * (1 - clamp(side * turn, -0.2, 1) * 0.12) * Math.min(1, seen);
        set(el, 'transform', `translate(${num(side * 10.6 * wide * apart + front * 0.85 + dx)} ${num(-23.2 + raised + nod * 0.8)}) scale(${num(narrow)} 1.22)`);
      }
      const open = this.blink < 0 ? Math.abs(this.blink + 0.065) / 0.065 : 1;
      const flat = 1 + (1 - clamp(open, 0, 1)) * 0.12;
      lid.forEach((el, i) => {
        const inward = pose.cross * (i ? -1.6 : 1.6);
        const [x, y] = [look.x * 0.42 + inward, look.y * 0.42 + pose.cross];
        set(el, 'transform', `translate(${num(x)} ${num(y)}) scale(${num(flat)} ${num(clamp(open, 0.08, 1))})`);
        // The lights are the room's, not the eye's, so they lag behind it.
        set(light[i], 'transform', `translate(${num(-x * 0.22)} ${num(-y * 0.22)})`);
      });
      for (const el of cheek) {
        const side = +el.dataset.s;
        const [dx, seen] = this.round(side * 0.8, 21);
        show(el, seen > 0.06);
        if (seen > 0.06) set(el, 'transform', `translate(${num(side * (15 + fat * 3.5 - thin * 3.5) + front * 0.7 + dx)} ${num(-15.5 + raised + nod * 0.7)}) scale(${num(Math.min(1, seen) * (1 + fat * 0.35 - thin * 0.45))} ${num(1 + fat * 0.3 - thin * 0.4)})`);
      }
      // The body draws in below the snout, and more so on a thin one: the mouth stays on the face.
      const hungry = thin;
      const nose0 = this.N.x;
      const [dx, seen] = this.round(0, 24);
      for (const part of [snout[0], mouth[0]]) show(part, seen > 0.05);
      if (seen > 0.05) {
        const thin = Math.max(0.62, seen);
        set(snout[0], 'transform', `translate(${num(front * 1.35 + dx)} ${num(-17 + raised + nod * 1.2)}) scale(${num((1 + nose0) * thin)} ${num(1 + nose0 * 1.3)})`);
        set(nose[0], 'transform', `translate(${num(turn * 0.9 + look.x * 0.12)} 0)`);
        const bite = this.face === 'chew' ? 0.55 + 0.5 * Math.abs(Math.sin(this.t * 15)) : 1;
        set(mouth[0], 'transform', `translate(${num(front * 1.05 + dx * (0.68 - hungry * 0.14))} ${num(-9.6 + raised + nod - far * hungry * 1.6)}) scale(${num(Math.max(0.2, seen))} ${num(bite)})`);
      }
      const about = Math.cos(this.turned);
      set(slot[0], 'transform', `translate(${num(turn * 1.5)} ${num(this.crest)}) rotate(${num(turn * 2.5)} 0 -20) scale(${num(Math.max(0.35, Math.abs(about)))} 1)`);
      ear.forEach((el, i) => {
        const side = +el.dataset.s;
        const flick = this.flick && i === this.earOnly ? Math.sin(this.flick * 26) * 16 * this.flick : 0;
        const x = side * (13 + fat * 2 - thin * 1.5) * (1 - far * 0.06) * about + turn * 2.2 + this.V.x * 4.5;
        const angle = this.E.x + side * (8 - this.EV.x * 1.1 + pose.ears) + flick;
        const shut = Math.sign(about || 1) * Math.max(0.6, Math.abs(about));
        set(el, 'transform', `translate(${num(x)} ${num(-34.5 + this.crest * 0.8)}) rotate(${num(angle)}) scale(${num(shut)} ${num(1 + clamp(this.EV.x, -40, 40) * 0.004)})`);
      });
    }

    paintTail(turn, plump) {
      const { tailbox, tail, back, curl } = this.parts;
      const { yaw } = this.pose;
      const lying = this.H.x;
      // It shows on the side turned away from.
      const side = turn + this.V.x > 0.15 ? -1 : 1;
      const happy = this.face === 'happy' || this.face === 'love';
      const wag = Math.sin(this.t * (happy || this.busy ? 17 : 3)) * (happy ? 17 : 7);
      // Turned right round it is in the middle of its back.
      const about = yaw ? Math.cos(yaw) : 1;
      show(tailbox[0], about > 0.15);
      show(back[0], about < -0.1);
      if (about < -0.1) {
        set(back[0], 'transform', `translate(${num(-20 * Math.sin(yaw))} -17) scale(${num(-about)} 1)`);
        set(curl[0], 'transform', `rotate(${num(wag * 1.3)})`);
      }
      if (about <= 0.15) return;
      const x = (19.5 * this.girth + Math.abs(turn) * 1.5) * plump * side * (0.55 + 0.45 * about);
      set(tailbox[0], 'transform', `translate(${num(x)} ${num(-17 - this.up - this.stilts + lying * 5)}) scale(${side} 1)`);
      set(tail[0], 'transform', `rotate(${num(this.tailAt(-14 + wag - this.W.x * side - lying * -28))})`);
    }

    // The angle its tail is at, of the one it wags to.
    tailAt(angle) {
      return angle;
    }

    // What it wears and holds.
    paintProps(turn) {
      const { cap, pom, shades, glint, held, gum, butterfly, wing } = this.parts;
      const { pose } = this;
      const front = turn * 6 + this.L.x * 0.5;
      const capped = !this.over && (this.night || (this.wears.hat === 'nightcap' && !this.lost));
      show(cap[0], capped);
      if (capped) {
        set(cap[0], 'transform', this.brow(turn));
        const swing = this.P.x * 0.05 + Math.sin(this.t * 1.9) * 0.05;
        set(pom[0], 'transform', `translate(${num(23 + Math.sin(swing) * 6)} ${num(1 + Math.cos(swing) * 2)})`);
      }

      show(shades[0], pose.prop === 'shades');
      if (pose.prop === 'shades') {
        set(shades[0], 'transform', `translate(${num(front * 0.85)} ${num(-23.4 + pose.nod * 0.8 - pose.drop)}) rotate(${num(pose.drop * 0.5)}) scale(1.220)`);
        show(glint[0], pose.glint >= 0);
        if (pose.glint >= 0) {
          const bright = Math.sin(Math.PI * pose.glint);
          set(glint[0], 'transform', `translate(${num(-14 + pose.glint * 28)} -3) rotate(${num(pose.glint * 120)}) scale(${num(bright)})`);
        }
      }

      for (const el of held) {
        show(el, pose.prop === el.dataset.h);
        if (pose.prop === el.dataset.h) set(el, 'transform', `translate(${num(front)} ${num(-9 - pose.drop)}) scale(${num(pose.open * 1.1)})`);
      }

      show(gum[0], pose.gum > 0);
      if (pose.gum > 0) {
        const wobble = Math.sin(this.t * 19) * 0.03;
        set(gum[0], 'transform', `translate(${num(front)} ${num(-10 - pose.gum * 1.6)}) scale(${num(pose.gum * (1 + wobble))} ${num(pose.gum * (1 - wobble))})`);
      }

      const { visitor } = pose;
      show(butterfly[0], !!visitor);
      if (visitor) {
        const [x, y, tilt, beat] = visitor;
        set(butterfly[0], 'transform', `translate(${num(x)} ${num(y)}) rotate(${num(tilt)}) scale(.95)`);
        // Wings that never quite shut, or they would blink out.
        const spread = 0.18 + 0.82 * Math.abs(Math.sin(this.t * beat));
        for (const el of wing) set(el, 'transform', `scale(${num(spread)} 1)`);
      }
    }

    // The shadow under it, a glow about it, stars round its head, a drop of sweat, and sleep's bubble and z's.
    paintAround(sx) {
      const { shadow, aura, orbit, sweat, bubble, z } = this.parts;
      const { pose } = this;
      const under = this.under ?? 0;
      const high = clamp(this.h - under, 0, 70);
      const shaded = !this.clip && this.under !== null && this.h - under < 70;
      show(shadow[0], shaded);
      if (shaded) {
        set(shadow[0], 'transform', `translate(${num(pose.sway)} ${num(-under)}) scale(${num(((sx * this.wide) / 22) * (1 - high * 0.0085))} 1)`);
        set(shadow[0], 'opacity', num(0.42 * (1 - high / 70)));
      }

      show(aura[0], pose.glow > 0);
      if (pose.glow > 0) {
        const beat = 1 + Math.sin(this.t * 24) * 0.04;
        set(aura[0], 'transform', `translate(0 ${num(-this.h - 21)}) scale(${num((0.6 + pose.glow * 0.5) * beat)}) translate(0 21)`);
        set(aura[0], 'opacity', num(pose.glow * 0.75));
      }

      orbit.forEach((el, i) => {
        show(el, pose.stars > 0);
        if (!(pose.stars > 0)) return;
        const a = this.t * 5.2 + (i / orbit.length) * TAU;
        const near = (Math.sin(a) + 1) / 2;
        const [x, y] = [Math.cos(a) * 19 * pose.stars, -47 - this.h + Math.sin(a) * 4.6];
        set(el, 'transform', `translate(${num(x)} ${num(y)}) rotate(${num(this.t * 160 + i * 40)}) scale(${num((0.5 + near * 0.4) * pose.stars)})`);
        set(el, 'opacity', num((0.45 + near * 0.55) * pose.stars));
      });

      const worried = this.mood === 'worry' && !this.busy;
      show(sweat[0], worried);
      if (worried) {
        const fallen = (this.t % 2.3) / 2.3;
        set(sweat[0], 'transform', `translate(24 ${num(-34 + fallen * fallen * 20)})`);
        set(sweat[0], 'opacity', num(fallen < 0.15 ? fallen / 0.15 : 1 - fallen));
      }

      const asleep = this.mood === 'sleep';
      show(bubble[0], asleep);
      if (asleep) {
        const breath = (Math.sin(this.t * 1.9) + 1) / 2;
        set(bubble[0], 'transform', `translate(${num(6 + breath * 2.5)} ${num(2.5 - breath)}) scale(${num(0.35 + breath * 1.05)})`);
      }
      z.forEach((el, i) => {
        show(el, asleep);
        if (!asleep) return;
        const q = (this.t / 3.6 + i / 3) % 1;
        set(el, 'font-size', num(6 + q * 6));
        set(el, 'transform', `translate(${num(20 + q * 9 + Math.sin(q * 9) * 1.5)} ${num(-32 - q * 18)})`);
        set(el, 'opacity', num(Math.sin(Math.PI * q)));
      });
    }
  }

  // The coin alone, for one that flies across the page to or from it.
  Piggy.COIN = BITS.COIN;
  Object.assign(Piggy, { GRAVITY, GAITS, SLOT, clamp, smooth, easeOut, set, show });
  window.Piggy = Piggy;
}
