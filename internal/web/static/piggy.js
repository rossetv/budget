'use strict';
// The piggy: its drawing, and one clock that moves every part of it and everything it throws about.
// The ground is y 0; h is how high its feet are above it; x is where it stands in what it stands in.
{
  const { drawing, calm } = kit;

  const GRAVITY = 1750;
  const INK = '#3b1a2b';
  const TAU = Math.PI * 2;
  // Below any height it can be seen from, behind the edge it comes up from.
  const HIDDEN = -52;
  const PEEK = -15;
  // Seconds between drawings while it only breathes and blinks.
  const AMBIENT = 1 / 13;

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

  // ---- the drawing

  const line = (d, width = 2, colour = INK) =>
    `<path d="${d}" fill="none" stroke="${colour}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round"/>`;
  const oval = (cx, cy, rx, ry, fill, more = '') =>
    `<ellipse cx="${cx}" cy="${cy}" rx="${rx}" ry="${ry}" fill="${fill}" ${more}/>`;

  const HEART = 'M0 3.600C-5.500-.4-4-4.600-1.600-4.200-.6-4 0-3 0-3S.6-4 1.600-4.200C4-4.600 5.500-.4 0 3.600Z';
  const STAR = 'M0-4.500Q.7-.7 4.500 0 .7.7 0 4.500-.7.7-4.500 0-.7-.7 0-4.500Z';
  const COIN = [
    '<g data-c="coin">',
    oval(0, 0, 5, 5, '#e9a92c'),
    oval(0, 0, 4.2, 4.2, '#ffd563'),
    oval(0, 0, 2.5, 2.5, 'none', 'stroke="#e9a92c" stroke-width="1"'),
    line('M-2.800-1.800Q-1.500-3.500.5-3.500', 1, '#fff6d6'),
    '</g>',
  ].join('');

  const BODY = 'M-22-20C-22.500-33-13-41 0-41S22.500-33 22-20C21.600-8.500 13-4 0-4S-21.600-8.500-22-20Z';
  const HOOF = 'V-2.500Q5 0 2.400 0H-2.400Q-5 0-5-2.500Z';

  const leg = (name, skin, hoof) =>
    `<g data-p="${name}">
      <path d="M-5-5.500Q-5-10.500 0-10.500T5-5.500${HOOF}" fill="${skin}"/>
      <path d="M-5-3.300Q0-4.300 5-3.300${HOOF}" fill="${hoof}"/>
    </g>`;

  // Every face it can make, one group each; paint shows the one it wears.
  const eye = (side) => {
    const left = side < 0;
    return `<g data-p="eye" data-s="${side}">
      <g data-f="open"><g data-p="lid">
        ${oval(0, 0, 3.1, 3.9, INK)}${oval(1, -1.5, 1.25, 1.4, '#fff')}${oval(-1, 1.5, 0.7, 0.7, '#fff', 'opacity=".75"')}
      </g></g>
      <g data-f="happy">${line('M-3.200 1.300Q0-3.300 3.200 1.300', 2.2)}</g>
      <g data-f="shut">${line('M-3.200-.2Q0 2.700 3.200-.2')}</g>
      <g data-f="squint">${line(left ? 'M-2.600-2.400 2 0-2.600 2.400' : 'M2.600-2.400-2 0 2.600 2.400', 2.1)}</g>
      <g data-f="wow">
        ${oval(0, 0, 3.7, 4.6, INK)}${oval(1.2, -1.8, 1.5, 1.7, '#fff')}${oval(-1.2, 1.9, 0.9, 0.9, '#fff', 'opacity=".8"')}
      </g>
      <g data-f="star">${oval(0, 0, 3.9, 4.6, INK)}<path d="${STAR}" fill="#ffe08a" transform="scale(.72)"/></g>
      <g data-f="sleepy">
        ${oval(0, 0.6, 3.1, 3.2, INK)}${oval(1, 0.3, 1.1, 1, '#fff')}<path d="M-4-4h8v4H-4z" fill="#fdb4ca"/>
        ${line('M-3.400 0H3.400', 1.5)}
      </g>
      <g data-f="plead">
        ${oval(0, 0, 3.7, 4.4, INK)}${oval(1.1, -1.7, 1.6, 1.8, '#fff')}${oval(-1.2, 1.5, 1.1, 1.1, '#fff', 'opacity=".9"')}
        ${oval(1, 2.3, 0.6, 0.6, '#fff', 'opacity=".8"')}${line(left ? 'M-3-5.600 1.800-7.100' : 'M3-5.600-1.800-7.100', 1.5)}
      </g>
      <g data-f="worry">
        ${oval(0, 0.3, 3, 3.7, INK)}${oval(0.9, -1.1, 1.25, 1.4, '#fff')}${oval(-0.9, 1.7, 0.9, 0.7, '#fff', 'opacity=".8"')}
        ${line(left ? 'M-2.700-5.400 2.300-7.200' : 'M2.700-5.400-2.300-7.200', 1.6)}
      </g>
    </g>`;
  };

  const ear = (side, fill) =>
    `<g data-p="ear" data-s="${side}"><g transform="scale(${side} 1)">
      <path d="M-7 3.500C-6-2-3-9 3.500-11.500 6-12.400 8.300-11.400 8.600-8.500 9.200-3 8 2 5.500 6Z" fill="${fill}"/>
      <path d="M-2.500 1.500C-1.500-2.500 1-6.500 4.700-8 6-8.500 6.500-7.800 6.500-6.500 6.500-3 5.800 0 4.300 2.800Z" fill="#f0769b" opacity=".65"/>
    </g></g>`;

  const mouth = () =>
    `<g data-p="mouth">
      <g data-m="calm">${line('M-3.200-.6Q0 2.300 3.200-.6', 1.7)}</g>
      <g data-m="open"><path d="M-3.800-1H3.800Q3.800 5 0 5T-3.800-1Z" fill="#8c2a48"/>${oval(0, 3.2, 2.1, 1.5, '#ff8fa9')}</g>
      <g data-m="yawn">${oval(0, 1.4, 3, 3.5, '#8c2a48')}${oval(0, 3.2, 1.9, 1.4, '#ff8fa9')}</g>
      <g data-m="sad">${line('M-2.800 1.400Q0-1.200 2.800 1.400', 1.7)}</g>
      <g data-m="o">${oval(0, 0.8, 1.7, 2, '#8c2a48')}</g>
    </g>`;

  const snout = (fill) =>
    `<g data-p="snout">
      ${oval(0, 0.9, 8.8, 6.1, '#e8799b', 'opacity=".45"')}${oval(0, 0, 8.7, 5.9, fill)}
      ${oval(-2.5, -3.2, 4, 1.3, '#fff', 'opacity=".45"')}
      <g data-p="nose">${oval(-2.9, 0.4, 1.35, 2, '#c04a72')}${oval(2.9, 0.4, 1.35, 2, '#c04a72')}</g>
      <g data-p="bubble"><circle r="5" fill="#cfe6ff" opacity=".7"/>${line('M-2.600-1.800Q-1.800-3.400 0-3.600', 1.1, '#fff')}</g>
    </g>`;

  const nightcap = (fill) =>
    `<g data-p="cap">
      <path d="M-14.500 1C-13-10-6-17 3-17 12-17 20-12 24-2 25 1 22 3 20 1 17-3.500 14-5 13.500-3.500L14.500 1Z" fill="${fill}"/>
      <path d="M-8-11Q-4-6-4.500 1M2-17Q6.500-8 5 1M13-14.500Q12.500-9 14.500-5" fill="none" stroke="#fff" stroke-width="2" opacity=".85"/>
      <path d="M-14.500 1.500Q0-3 14.500 1.500" fill="none" stroke="#fff" stroke-width="5.500" stroke-linecap="round"/>
      <g data-p="pom">${oval(0, 0, 4.2, 4.2, '#fff')}${oval(1, 1.2, 2.6, 2.6, '#ffeec2')}</g>
    </g>`;

  // The front paws over the edge, while it hangs from it.
  const paw = (x) =>
    `<g transform="translate(${x} 4)">
      <path d="M-4.800-8.500Q-4.800-10.500-2.500-10.500H2.500Q4.800-10.500 4.800-8.500V-2.500Q4.800 0 2.300 0H-2.300Q-4.800 0-4.800-2.500Z" fill="#fb9dba"/>
      <path d="M-4.800-3.600h9.600v1.100Q4.800 0 2.300 0H-2.300Q-4.800 0-4.800-2.500Z" fill="#cf5a80"/>
    </g>`;

  let drawn = 0;
  function figure() {
    const id = `pg${++drawn}`;
    const url = (name) => `url(#${id}${name})`;
    const shade = (name, top, bottom) =>
      `<linearGradient id="${id}${name}" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" stop-color="${top}"/><stop offset="1" stop-color="${bottom}"/>
      </linearGradient>`;
    return drawing(`<svg class="piggy" viewBox="-32 -56 64 62" width="64" height="62" aria-hidden="true">
      <defs>
        ${shade('b', '#ffbdd0', '#f88fb0')}${shade('e', '#ffc3d4', '#f58cac')}
        ${shade('s', '#ff9dba', '#ee7097')}${shade('h', '#ffe08a', '#ffc64d')}
        <radialGradient id="${id}g" cx=".27" cy=".3" r=".5">
          <stop offset="0" stop-color="#fff" stop-opacity=".5"/><stop offset=".6" stop-color="#fff" stop-opacity="0"/>
        </radialGradient>
        <clipPath id="${id}c"><rect x="-70" y="-120" width="140" height="120"/></clipPath>
      </defs>
      <g data-p="shadow">${oval(0, 0.6, 19, 2.3, '#080c1e')}</g>
      <g data-p="behind" data-clip="${url('c')}"><g data-p="root">
        <g data-p="tailbox"><g data-p="tail">
          ${line('M-2 1C3 3.500 9.500 2 9.500-3.200 9.500-7.600 3.600-7.600 3.600-3.400 3.600.4 9.500 1.200 13-2.200', 2.3, '#ee7097')}
        </g></g>
        ${leg('hl', '#e8799b', '#b9486d')}${leg('hr', '#e8799b', '#b9486d')}
        <g data-p="squash">
          <path d="${BODY}" fill="${url('b')}"/>
          <path d="${BODY}" fill="${url('g')}"/>
          <path d="M-20.500-13C-17-6.500-9-4 0-4S17-6.500 20.500-13C15-9 8-7.600 0-7.600S-15-9-20.500-13Z" fill="#e8799b" opacity=".32"/>
          <g data-p="slot">
            ${line('M-6.800-37.200Q0-39.600 6.800-37.200', 4.4, '#ffd6e2')}${line('M-5.800-37.100Q0-39.300 5.800-37.100', 2.5, '#8c2a48')}
          </g>
          ${ear(-1, url('e'))}${ear(1, url('e'))}
          <g data-p="cheeks">
            ${oval(-15, 0, 3.7, 2.5, '#ff6f98', 'opacity=".5"')}${oval(15, 0, 3.7, 2.5, '#ff6f98', 'opacity=".5"')}
          </g>
          ${eye(-1)}${eye(1)}
          ${mouth()}
          ${snout(url('s'))}
          ${nightcap(url('h'))}
        </g>
        ${leg('fl', '#fb9dba', '#cf5a80')}${leg('fr', '#fb9dba', '#cf5a80')}
      </g></g>
      <g data-p="paws">${paw(-13)}${paw(13)}</g>
      <g data-p="sweat"><path d="M0-4Q4 1 0 3.500-4 1 0-4z" fill="#a9dbff"/></g>
      <text data-p="z" fill="currentColor">z</text><text data-p="z" fill="currentColor">z</text><text data-p="z" fill="currentColor">z</text>
      <g data-p="fx"></g>
    </svg>`)();
  }

  // What it does of its own accord, and how often each, against the others.
  const FIDGETS = { look: 4, flick: 4, sniff: 3, wiggle: 3, hop: 2, sneeze: 1 };
  // When each heart of love() goes up, in seconds, and how far to the side.
  const HEARTS = [[0, -11], [0.16, 12], [0.34, 1]];
  const CONFETTI = ['#ffd166', '#8fdcae', '#a9bcff', '#ffffff', '#ff8fb1', '#7fd3ff'];

  // Acts are { d seconds, on() as it begins, f(0..1) as it goes }, played one after the other.
  class Piggy {
    // The box is a plain element whose top left corner is put on the ground; it is moved sideways from there.
    constructor(box) {
      this.box = box;
      const svg = figure();
      box.setAttribute('aria-hidden', 'true');
      box.replaceChildren(svg);
      // Only the pig's own shape takes the pointer, never the square around it.
      Object.assign(box.style, { position: 'absolute', left: '0', top: '0', pointerEvents: 'none' });
      box.style.webkitTapHighlightColor = 'transparent';
      Object.assign(svg.style, { display: 'block', overflow: 'visible', font: "700 10px 'Space Grotesk', sans-serif" });

      this.parts = {};
      for (const el of svg.querySelectorAll('[data-p]')) (this.parts[el.dataset.p] ||= []).push(el);
      this.faces = [...svg.querySelectorAll('[data-f]')];
      this.lips = [...svg.querySelectorAll('[data-m]')];
      for (const el of [...this.parts.root, ...this.parts.paws]) Object.assign(el.style, { pointerEvents: 'auto', cursor: 'pointer' });

      const at = (x = 0) => ({ x, v: 0 });
      Object.assign(this, {
        // where it is and how it is
        x: 0, h: 0, up: 0, vx: 0, vh: 0, t: 0, head: 0, full: 0.6, mood: 'fine', face: null, clip: false, perch: false, night: false,
        // set while something lies over it
        covered: false,
        // squash, turn of the head, plumpness, ears' lean and lift, tail, nose, nightcap's bobble, lying down
        S: at(), T: at(), F: at(0.6), E: at(), EV: at(), W: at(), N: at(), P: at(), H: at(),
        L: { x: 0, y: 0 },
        lookAt: [0, 0],
        queue: [], act: null, blink: 1.5, fidget: 3, flick: 0, earOnly: 0, bits: [],
        // the clock and the drawing
        running: false, frame: 0, timer: 0, last: null, each: null, since: 0, stance: '', moved: true, worn: '', place: '', cut: '',
      });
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
        this.last = null;
        this.frame = requestAnimationFrame(this.step);
      } else {
        cancelAnimationFrame(this.frame);
        clearTimeout(this.timer);
        this.frame = this.timer = 0;
      }
    }

    // Straight back to every frame, for something that has just been set going.
    wake() {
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
      }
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
      const rest = this.unseen || (calm() && !this.moved) ? 0.25 : Math.max(0, Math.min(AMBIENT, this.blink, due));
      this.timer = setTimeout(() => {
        this.timer = 0;
        this.frame = requestAnimationFrame(this.step);
      }, rest * 1000);
    }

    // ---- playing acts

    rest() {
      this.pose = { sq: 0, roll: 0, spin: 0, nod: 0, sway: 0, shake: 0, wave: 0, legs: [[0, 0], [0, 0], [0, 0], [0, 0]] };
      this.head = 0;
    }

    now(...acts) {
      this.wake();
      const { spin } = this.pose;
      this.queue = [...this.ground(), ...acts];
      this.act = null;
      this.rest();
      // In the air it stays turned as it is, for the fall to turn it upright.
      if (this.h >= 0.01 && !this.perch) this.pose.spin = spin;
      this.up = 0;
      return this;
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

    get idles() {
      return !this.busy && this.mood === 'fine' && !this.perch;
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
          if (dx) this.head = Math.sign(dx);
        },
        f: (u) => {
          this.S.x = -clamp(0.13 + high * 0.005, 0, 0.27) * smooth(u);
          this.S.v = 0;
          if (from) this.h = from - 4 * smooth(u);
        },
      };
      const flight = {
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
          this.pose.spin = turns * 360 * smooth(clamp((u - 0.06) / 0.88, 0, 1));
          this.pose.legs = [[-3 * tuck, -2.5 * tuck], [3 * tuck, -2.5 * tuck], [-4 * tuck, -1.5 * tuck], [4 * tuck, -1.5 * tuck]];
        },
      };
      const landing = {
        d: 0.05,
        on: () => {
          this.h = 0;
          this.x = x0 + dx;
          const { head } = this;
          this.rest();
          this.head = head;
          this.land(high);
        },
      };
      return [crouch, flight, landing];
    }

    // A trot: opposite feet move together, and a planted foot stays where it is on the ground.
    go(to) {
      const distance = to - this.x;
      const far = Math.abs(distance);
      const dir = Math.sign(distance);
      if (far < 0.5) return [];
      const d = clamp(far / 165, 0.24, 1.7);
      const steps = clamp(Math.round(far / clamp(8 + far / 22, 6, 21)), 1, 15);
      const stride = far / steps;
      const ramp = Math.min(0.14, d * 0.3);
      const run = far > 120;
      let x0;
      let step = -1;

      // How far along the way it is, 0 to 1: speeding up, steady, slowing down.
      const along = (t) => {
        const speed = 1 / (d - ramp);
        if (t < ramp) return (speed * t * t) / (2 * ramp);
        if (t > d - ramp) return 1 - (speed * (d - t) ** 2) / (2 * ramp);
        return speed * (t - ramp / 2);
      };
      const trot = (u) => {
        const gone = along(u * d);
        this.x = x0 + distance * gone;

        const paces = Math.min(gone * steps, steps - 1e-6);
        const i = Math.floor(paces);
        const q = paces - i;
        const reach = Math.min(1, paces, steps - paces) * 0.5 + 0.5;
        const other = i % 2;
        const lift = run ? 5 : 3.5;
        const swing = [dir * stride * (q - 0.5) * reach, -lift * Math.sin(Math.PI * q)];
        const plant = [dir * stride * (0.5 - q) * reach, 0];
        this.pose.legs = other ? [plant, swing, swing, plant] : [swing, plant, plant, swing];

        const bounce = Math.sin(Math.PI * q);
        this.up = (run ? 3.2 : 1.8) * bounce;
        this.pose.roll = (other ? -1 : 1) * (run ? 2 : 3.2) * bounce + dir * (run ? 4 : 1.5);
        this.pose.sq = 0.035 * bounce - 0.03 * (1 - bounce);
        if (i !== step) {
          step = i;
          if (run && i) this.dust(-dir);
        }
        if (u >= 1) {
          this.x = to;
          this.up = 0;
          this.rest();
        }
      };
      const on = () => {
        x0 = this.x;
        this.head = dir;
      };
      return [{ d, on, f: trot }];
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

    bit(art, options) {
      if (this.bits.length > 40 || calm()) return;
      this.wake();
      const el = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      el.innerHTML = art;
      this.parts.fx[0].append(el);
      this.bits.push({
        el, age: 0, vx: 0, vy: 0, g: 0, life: 1, r: 0, vr: 0, s0: 1, s1: 1,
        ...options,
        x: (options.x || 0) + this.x,
        y: (options.y || 0) - Math.max(0, this.h),
      });
    }

    puff(count, y = -1) {
      for (let i = 0; i < count; i++) {
        for (const side of [-1, 1]) {
          this.bit(oval(0, 0, 2.2, 2.2, '#fff', 'opacity=".55"'), {
            x: side * 15, y, vx: side * (26 + i * 17), vy: -14 - i * 11, g: 20, life: 0.36 + i * 0.05, s0: 0.5, s1: 1.5,
          });
        }
      }
    }

    dust(dir) {
      this.bit(oval(0, 0, 2, 2, '#fff', 'opacity=".5"'), { x: dir * 13, y: -1, vx: dir * 26, vy: -20, g: 30, life: 0.34, s0: 0.6, s1: 1.5 });
    }

    heart(x) {
      const art = `<path d="${HEART}" fill="#ff5d8d"/>${line('M-2.200-1.800Q-1.900-2.900-1-2.800', 0.9, '#fff')}`;
      this.bit(art, { x, y: -40, vx: x * 0.7, vy: -34, life: 1.05, sway: 5, s0: 0.4, s1: 1.25 });
    }

    sparkle(x, y) {
      this.bit(`<path d="${STAR}" fill="#ffe08a"/>`, { x, y, vx: x * 2, vy: -22, life: 0.5, vr: 160, s0: 1, s1: 0.1 });
    }

    // back: it falls to the height it left from, rather than fading on the way.
    coin(x, y, vx, vy, options = {}) {
      const life = options.back ? (2 * -vy) / 1000 : 0.9;
      this.bit(COIN, { x, y, vx, vy, g: 1000, life, flip: 14, hold: true, ...options });
    }

    confetti() {
      for (let i = 0; i < 20; i++) {
        const spread = (i / 19) * 2 - 1;
        this.bit(`<rect x="-2.200" y="-1.500" width="4.400" height="3" rx=".8" fill="${CONFETTI[i % 6]}"/>`, {
          y: -36,
          vx: spread * 135 + ((i * 37) % 17) - 8,
          vy: -175 - ((i * 53) % 95),
          g: 330, life: 1.15, r: i * 40, vr: 300 + i * 22, flip: 9 + (i % 5),
        });
      }
    }

    fly(dt) {
      for (const b of this.bits) {
        b.age += dt;
        const u = b.age / b.life;
        if (u >= 1) {
          b.el.remove();
          b.gone = true;
          continue;
        }
        b.vy += b.g * dt;
        b.x += b.vx * dt;
        b.y += b.vy * dt;
        b.r += b.vr * dt;
        const size = b.s0 + (b.s1 - b.s0) * easeOut(u);
        const turned = b.flip ? Math.cos(b.age * b.flip) : 1;
        const x = b.x - this.x + (b.sway ? Math.sin(b.age * 5) * b.sway * 0.6 : 0);
        // Never quite edge on, or it would blink out.
        const wide = size * (Math.abs(turned) < 0.12 ? 0.12 : turned);
        set(b.el, 'transform', `translate(${num(x)} ${num(b.y)}) rotate(${num(b.r)}) scale(${num(wide)} ${num(size)})`);
        set(b.el, 'opacity', num(b.hold ? 1 : Math.min(1, (1 - u) * 2.5)));
      }
      this.bits = this.bits.filter((b) => !b.gone);
    }

    // ---- a step of time

    // Moves everything on by dt seconds, and draws it: at every step while something moves, less often while not.
    tick(dt) {
      if (this.unseen) {
        this.moved = false;
        return;
      }
      if (calm()) return this.hold();
      dt = clamp(dt, 0.001, 0.034);
      this.t += dt;
      this.play(dt);
      if (!this.busy) {
        this.head = 0;
        if (this.idles) this.idle(dt);
      }
      const restless = this.settle(dt);
      this.blink -= dt;
      if (this.blink < -0.13) this.blink = Math.random() < 0.22 ? 0.12 : 1.8 + Math.random() * 3.2;
      this.flick = Math.max(0, this.flick - dt * 2.7);
      this.fly(dt);

      const stance = [this.x, this.h, this.up, this.face, this.mood, this.perch, this.clip, this.night].join();
      const moving =
        restless || stance !== this.stance || this.busy || this.bits.length > 0 || this.blink < 0 || this.flick > 0 ||
        this.face === 'happy';
      this.stance = stance;
      this.since += dt;
      // One more drawing once it stops, so that what is left on screen is where it came to rest.
      if (moving || this.moved || this.since >= AMBIENT) this.paint();
      this.moved = moving;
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
      return this.mood === 'sleep' || this.mood === 'flat';
    }

    // Where each soft part is heading: [spring, target, stiffness, damping, how far off still shows].
    springs() {
      const asleep = this.mood === 'sleep';
      const low = this.low;
      const breath = Math.sin(this.t * (asleep ? 1.9 : 2.7)) * (asleep ? 0.035 : 0.014);
      const base = (low ? -0.17 : 0) + breath;
      const droop = low ? -24 : this.mood === 'worry' ? -16 : 0;
      return [
        [this.S, base + this.pose.sq, 400, 17, 0.008],
        [this.T, clamp(this.head, -1, 1), 210, 25, 0.03],
        [this.F, this.full, 90, 11, 0.02],
        [this.E, clamp(-this.vx * 0.1, -26, 26), 210, 11, 0.5],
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
      Object.assign(this, { up: 0, vx: 0, vh: 0, blink: 1.5, flick: 0 });
      this.moved = false;
      for (const b of this.bits) b.el.remove();
      this.bits = [];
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
        wiggle: () => this.wiggle(),
        sneeze: () => this.sneeze(),
        hop: () => this.leap(0, 5),
      };
      const names = Object.entries(FIDGETS)
        .filter(([name]) => name !== this.did)
        .flatMap(([name, weight]) => Array(weight).fill(name));
      this.did = names[Math.floor(Math.random() * names.length)];
      this.then(...all[this.did]());
    }

    // ---- drawing it as it is now

    paint() {
      this.since = 0;
      const turn = this.T.x;
      const squash = clamp(this.S.x, -0.5, 0.35);
      const sy = 1 + squash;
      const plump = 0.94 + 0.14 * clamp(this.F.x, 0, 1.2);
      const sx = plump / Math.sqrt(sy);

      this.paintFace();
      const place = `translate(${num(this.x - 32)}px,-56px)`;
      if (place !== this.place) this.box.style.transform = this.place = place;
      this.paintBody(sx, sy);
      this.paintLegs(plump);
      this.paintHead(turn);
      this.paintTail(turn, plump);
      this.paintCap(turn);
      this.paintAround(sx);
    }

    paintFace() {
      const face = this.face || { fine: 'open', worry: 'worry', flat: 'plead', sleep: 'shut' }[this.mood];
      const worn = `${face} ${this.mood} ${this.perch}`;
      if (worn === this.worn) return;
      this.worn = worn;
      const eyes = face === 'yawn' ? 'shut' : face;
      for (const el of this.faces) show(el, el.dataset.f === eyes);
      const lips = { yawn: 'yawn', happy: 'open', star: 'open', wow: 'o', worry: 'sad', squint: 'sad' }[face] || 'calm';
      for (const el of this.lips) show(el, el.dataset.m === lips);
      show(this.parts.paws[0], this.perch);
    }

    paintBody(sx, sy) {
      const { root, squash, behind } = this.parts;
      const { pose } = this;
      const lying = this.H.x;
      set(root[0], 'transform', `translate(${num(pose.sway + pose.shake)} ${num(-this.h)}) rotate(${num(pose.spin)} 0 -21)`);
      set(squash[0], 'transform', `translate(0 ${num(-this.up + lying * 4)}) rotate(${num(pose.roll)}) scale(${num(sx)} ${num(sy)})`);
      const cut = this.clip ? behind[0].dataset.clip : '';
      if (cut === this.cut) return;
      this.cut = cut;
      if (cut) behind[0].setAttribute('clip-path', cut);
      else behind[0].removeAttribute('clip-path');
    }

    // As it turns, the far legs close up and the near ones open: it is round, and has a back.
    paintLegs(plump) {
      const turn = this.T.x;
      const lying = this.H.x;
      const spread = plump * (1 + lying * 0.35);
      const far = Math.abs(turn);
      const legs = [
        ['fl', -9 * spread + turn * 3],
        ['fr', 9 * spread + turn * 3],
        ['hl', -13.5 * spread * (1 + (turn > 0 ? far * 0.25 : -far * 0.35))],
        ['hr', 13.5 * spread * (1 + (turn < 0 ? far * 0.25 : -far * 0.35))],
      ];
      legs.forEach(([name, x], i) => {
        const [dx, dy] = this.pose.legs[i];
        const wave = name === 'fr' ? this.pose.wave : 0;
        const back = i > 1 ? 0.8 : 0;
        const tip = wave * (-146 + Math.sin(this.t * 21) * 20) + lying * (i % 2 ? -14 : 14);
        set(
          this.parts[name][0],
          'transform',
          `translate(${num(x + dx + wave * 13)} ${num(dy - back - wave * 21 + lying * 0.5)}) rotate(${num(tip)}) scale(1 ${num(1 - lying * 0.25)})`,
        );
      });
    }

    // Eyes, cheeks, snout, mouth, slot and ears, each shifted by its own depth as the head turns.
    paintHead(turn) {
      const { eye, lid, cheeks, snout, nose, mouth, slot, ear } = this.parts;
      const look = this.L;
      const far = Math.abs(turn);
      const nod = this.pose.nod + look.y * 0.35;
      const wide = 1 - far * 0.07;
      const front = turn * 6 + look.x * 0.5;
      for (const el of eye) {
        const side = +el.dataset.s;
        const narrow = 1.22 * (1 - clamp(side * turn, -0.2, 1) * 0.12);
        set(el, 'transform', `translate(${num(side * 10.6 * wide + front * 0.85)} ${num(-23.2 + nod * 0.8)}) scale(${num(narrow)} 1.22)`);
      }
      const open = this.blink < 0 ? Math.abs(this.blink + 0.065) / 0.065 : 1;
      const flat = 1 + (1 - clamp(open, 0, 1)) * 0.12;
      for (const el of lid) {
        set(el, 'transform', `translate(${num(look.x * 0.42)} ${num(look.y * 0.42)}) scale(${num(flat)} ${num(clamp(open, 0.08, 1))})`);
      }
      set(cheeks[0], 'transform', `translate(${num(front * 0.7)} ${num(-15.5 + nod * 0.7)})`);
      const nose0 = this.N.x;
      set(snout[0], 'transform', `translate(${num(front * 1.35)} ${num(-17 + nod * 1.2)}) scale(${num(1 + nose0)} ${num(1 + nose0 * 1.3)})`);
      set(nose[0], 'transform', `translate(${num(turn * 0.9 + look.x * 0.12)} 0)`);
      set(mouth[0], 'transform', `translate(${num(front * 1.05)} ${num(-9.6 + nod)})`);
      set(slot[0], 'transform', `translate(${num(turn * 1.5)} 0) rotate(${num(turn * 2.5)} 0 -20)`);
      ear.forEach((el, i) => {
        const side = +el.dataset.s;
        const flick = this.flick && i === this.earOnly ? Math.sin(this.flick * 26) * 16 * this.flick : 0;
        const x = side * 13 * (1 - far * 0.06) + turn * 2.2;
        const angle = this.E.x + side * (8 - this.EV.x * 1.1) + flick;
        set(el, 'transform', `translate(${num(x)} -34.500) rotate(${num(angle)}) scale(1 ${num(1 + clamp(this.EV.x, -40, 40) * 0.004)})`);
      });
    }

    paintTail(turn, plump) {
      const { tailbox, tail } = this.parts;
      const lying = this.H.x;
      // It shows on the side turned away from.
      const side = turn > 0.15 ? -1 : 1;
      const happy = this.face === 'happy';
      const wag = Math.sin(this.t * (happy || this.busy ? 17 : 3)) * (happy ? 17 : 7);
      const x = (19.5 + Math.abs(turn) * 1.5) * plump * side;
      set(tailbox[0], 'transform', `translate(${num(x)} ${num(-17 - this.up + lying * 5)}) scale(${side} 1)`);
      set(tail[0], 'transform', `rotate(${num(-14 + wag - this.W.x * side - lying * -28)})`);
    }

    paintCap(turn) {
      const { cap, pom } = this.parts;
      show(cap[0], this.night);
      if (!this.night) return;
      set(cap[0], 'transform', `translate(${num(turn * 1.5)} -36.500) rotate(${num(3 + this.E.x * 0.2)})`);
      const swing = this.P.x * 0.05 + Math.sin(this.t * 1.9) * 0.05;
      set(pom[0], 'transform', `translate(${num(23 + Math.sin(swing) * 6)} ${num(1 + Math.cos(swing) * 2)})`);
    }

    // The shadow under it, a drop of sweat, and sleep's bubble and z's.
    paintAround(sx) {
      const { shadow, sweat, bubble, z } = this.parts;
      const high = clamp(this.h, 0, 44);
      show(shadow[0], !this.clip);
      set(shadow[0], 'transform', `scale(${num(sx * (1 - high * 0.012))} 1)`);
      set(shadow[0], 'opacity', num(0.26 * (1 - high * 0.017)));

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
  Piggy.COIN = COIN;
  window.Piggy = Piggy;
}
