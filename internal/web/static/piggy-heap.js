'use strict';
// The heap itself, as things that weigh something. A thing that is moved flies,
// bounces on the bar, comes to lie on it or on another, and is then drawn no more until it is moved again.
{
  const { calm, move, POP } = kit;
  const { THINGS, HEAPS, WORN } = PiggyPiles;
  const NS = 'http://www.w3.org/2000/svg';
  const G = 1750;
  const clamp = (value, low, high) => Math.max(low, Math.min(high, value));
  // Where they lie, from the piggy: across, how high, how tilted, and whether before it.
  const PLACES = [
    [[-38, 0, -5], [38, 0, 5], [59, 0, -3]],
    [[-59, 0, 4], [-48, 14, -9], [48, 14, 8], [80, 0, 6], [31, 14, -8]],
    [[-80, 0, -6], [-69, 14, 7], [69, 14, -5], [-57, 27, 5], [-37, 26, -11], [40, 27, 10], [58, 28, -7], [-29, -1, 12, 1], [-10, -2, -5, 1], [11, -2, 6, 1], [30, -1, -10, 1]],
  ];
  // Before its hooves only where it does not need them there.
  const FRONT = ['eating', 'beauty', 'shopping', 'coffee', 'pets'];
  const ROUND = ['ball', 'yarn'];
  // No heap is higher than this: the words above the bar begin at 62.
  const HIGHEST = 54;

  const layer = (name) => {
    const el = document.createElementNS(NS, 'svg');
    el.setAttribute('class', `petheap ${name}`);
    el.setAttribute('aria-hidden', 'true');
    return el;
  };
  // Its 0 0 stands at x, y of what it is in. It is as large as all that is in it: Safari finds nothing under a finger
  // that lies outside the svg.
  function spread(el, x, y, left, top, width, height) {
    el.setAttribute('viewBox', [left, top, width, height].join(' '));
    Object.assign(el.style, { left: `${x + left}px`, top: `${y + top}px`, width: `${width}px`, height: `${height}px` });
  }
  const sizes = {};

  const Heap = {
    things: [],
    layers: { behind: layer('behind'), before: layer('before'), loose: layer('loose') },
    width: 342,
    what: '',
    much: 0,
    frame: 0,
    last: 0,

    // ---- its three layers in the page: behind the piggy, before it, and over everything for what is in the air

    mount() {
      const foot = document.querySelector('.foot');
      const bar = foot?.querySelector('.bar');
      if (!bar) return;
      this.width = bar.clientWidth;
      for (const [name, el] of Object.entries(this.layers)) {
        const into = name === 'loose' ? budget.app : foot;
        if (el.parentNode !== into) into.append(el);
      }
      for (const el of [this.layers.behind, this.layers.before]) spread(el, 0, bar.offsetTop, -24, -110, this.width + 48, 140);
      const [own, outer] = [bar.getBoundingClientRect(), budget.app.getBoundingClientRect()];
      const [x, y] = [own.left - outer.left, own.top - outer.top];
      spread(this.layers.loose, x, y, -x, -y, outer.width, outer.height);
      this.wall = [outer.left - own.left, outer.right - own.left, own.top - outer.top, outer.bottom - own.top];
    },

    // A point of the screen, from the left end of the bar and up from its top.
    at(clientX, clientY) {
      const own = document.querySelector('.foot .bar').getBoundingClientRect();
      return [clientX - own.left, own.top - clientY];
    },
    // Where the middle of the piggy is, wherever it stands or flies.
    where(pet) {
      const own = budget.piggy.hands.holder.getBoundingClientRect();
      return this.at(own.left + pet.x, own.top - pet.h - pet.up - 21);
    },
    // Where it stands on the bar.
    get home() {
      return budget.piggy?.x ?? this.width / 2;
    },

    add(name, into = 'behind') {
      const node = (tag) => document.createElementNS(NS, tag);
      const el = node('g');
      const drawn = node('g');
      drawn.innerHTML = THINGS[name];
      el.append(drawn);
      el.setAttribute('class', 'thing');
      this.layers[into].append(el);
      // In a foot that is not shown, a drawing measures nothing: that is not kept.
      if (!sizes[name]?.[2]) {
        const { x, y, width, height } = drawn.getBBox();
        sizes[name] = [x + width / 2, y + height / 2, width, height];
      }
      const [mx, my, w, h] = sizes[name];
      // The art stands on y 0; a thing turns about its middle. A little more than itself can be taken hold of.
      const [art, hop, grip] = [node('g'), node('g'), node('circle')];
      art.setAttribute('transform', `translate(${-mx} ${-my})`);
      grip.setAttribute('r', Math.max(13, Math.max(w, h) / 2));
      grip.setAttribute('fill', 'transparent');
      hop.append(drawn);
      art.append(hop);
      el.append(art, grip);
      const thing = { name, el, art, w, h, x: 0, y: 0, a: 0, vx: 0, vy: 0, va: 0, size: 1, awake: false, tries: 0 };
      thing.art.style.transformOrigin = '0 0';
      el.thing = thing;
      this.things.push(thing);
      return thing;
    },
    draw(thing) {
      const { el, x, y, a, size } = thing;
      el.setAttribute('transform', `translate(${x.toFixed(2)} ${(-y).toFixed(2)}) rotate(${a.toFixed(1)})${size === 1 ? '' : ` scale(${size.toFixed(3)})`}`);
    },
    into(thing, name) {
      if (thing.el.parentNode !== this.layers[name]) this.layers[name].append(thing.el);
    },

    // ---- made and cleared

    // Heaps a category's things about where the piggy stands. Of the same kind and higher, only what is new is added.
    make(what, much, still) {
      this.mount();
      const more = what === this.what && much > this.much && this.things.length;
      if (!more) {
        this.clear();
        this.spot = this.mid(much);
      }
      const { spot: home, width } = this;
      const names = HEAPS[what];
      const from = more ? PLACES.slice(0, this.much).flat().length : 0;
      let i = 0;
      // Too near an end of the bar, that side is laid closer.
      const near = [Math.min(1, (home - 12) / 80), Math.min(1, (width - 12 - home) / 80)];
      const put = PLACES.slice(0, much).flat().map(([left, up, tilt, front = 0]) => ({ left: left * Math.max(0.6, near[left < 0 ? 0 : 1]), up, tilt, front, name: names[i % names.length], i: i++ })).slice(from).filter(({ front }) => !front || FRONT.includes(what));
      // The higher they lie the further back.
      put.sort((a, b) => b.up - a.up);
      const born = put.map(({ left, up, tilt, front, name }) => {
        const thing = this.add(name, front ? 'before' : 'behind');
        const lean = (tilt * Math.PI) / 180;
        // What lies before its hooves is kept low, for its face to be seen.
        if (front) thing.size = 0.8;
        Object.assign(thing, { x: home + left + (Math.sin(lean) * thing.h * thing.size) / 2, y: up + (Math.cos(lean) * thing.h * thing.size) / 2, a: tilt, front });
        this.draw(thing);
        return thing;
      });
      // Those there already stay in front of what comes behind them.
      if (more) for (const thing of this.things.filter((one) => !one.front && one.y < 20 && !born.includes(one))) this.layers.behind.append(thing.el);
      if (!calm() && !still) {
        [...born].sort((a, b) => a.y - b.y).forEach((thing, k) => {
          const { art, x } = thing;
          // From no higher than leaves the words above the bar clear.
          const high = clamp(56 - thing.y - this.half(thing), 3, 24);
          const from = (x < home ? -1 : 1) * 14;
          move(art, [
            { transform: `translate(0,${-high}px) scale(0)` },
            { transform: `translate(${from / 4}px,${-high * 0.7}px) scale(1.05) rotate(${from}deg)`, offset: 0.35, easing: 'cubic-bezier(.5,0,1,.6)' },
            { transform: 'translate(0,0) scale(1.14,.8)', offset: 0.68 },
            { transform: 'translate(0,-3px) scale(.95,1.06)', offset: 0.84 },
            { transform: 'none' },
          ], { duration: 460, delay: 40 + k * 52, easing: 'ease-out', fill: 'backwards' });
        });
      }
      Object.assign(this, { what, much });
      budget.sky?.rests();
    },
    // Where the middle of a heap so high lies: by the piggy, but never so near an end that it would be cut off.
    mid(much) {
      this.mount();
      const margin = [45, 55, 65][much - 1];
      return clamp(this.home, margin, this.width - margin);
    },
    clear() {
      for (const el of this.drop()) el.remove();
    },
    // The same, going out of sight first. A heap made meanwhile is left alone.
    fade() {
      for (const el of this.drop()) move(el, [{ opacity: 1 }, { opacity: 0 }], { duration: 160, fill: 'forwards' }).onfinish = () => el.remove();
    },
    // Takes every thing out of the heap, and gives their drawings. One in a hand knows that it is gone.
    drop() {
      cancelAnimationFrame(this.frame);
      Object.assign(this, { frame: 0, what: '', much: 0 });
      return this.things.splice(0).map((thing) => {
        thing.gone = true;
        thing.awake = false;
        return thing.el;
      });
    },

    // ---- its weight

    // Half as high as it stands, by how it is turned.
    half({ name, a, w, h, size }) {
      if (ROUND.includes(name)) return (h / 2) * size;
      const turned = (a * Math.PI) / 180;
      return ((Math.abs(Math.cos(turned)) * h + Math.abs(Math.sin(turned)) * w) / 2) * size;
    },
    reach({ name, a, w, h, size }) {
      if (ROUND.includes(name)) return (h / 2) * size;
      const turned = (a * Math.PI) / 180;
      return ((Math.abs(Math.cos(turned)) * w + Math.abs(Math.sin(turned)) * h) / 2) * size;
    },
    // What is under it: the bar, or the top of another that lies still.
    floor(thing) {
      const half = this.half(thing);
      const under = thing.y - half;
      let best = 0;
      for (const other of this.things) {
        if (other === thing || other.awake || other.held || other.front) continue;
        if (Math.abs(other.x - thing.x) > (this.reach(other) + this.reach(thing)) * 0.52) continue;
        const top = other.y + this.half(other) - 2.5;
        if (top <= under + 7 && top > best) best = top;
      }
      return best;
    },
    stir(thing, vx = 0, vy = 0, va = 0) {
      if (thing.gone || thing.held) return;
      if (!thing.awake) {
        thing.awake = true;
        thing.tries = 0;
        thing.lean = Math.random() * 14 - 7;
        this.into(thing, 'loose');
        this.unprop(thing);
      }
      if (thing.front) (thing.front = 0), (thing.size = 1);
      Object.assign(thing, { vx: thing.vx + vx, vy: Math.min(560, Math.max(thing.vy, 0) + vy), va: thing.va + va });
      this.run();
    },
    // What lay on it falls.
    unprop(gone) {
      for (const thing of this.things) {
        if (thing.awake || thing.held || thing.front || thing.y < gone.y || thing === gone) continue;
        const bottom = thing.y - this.half(thing);
        if (bottom < 4 || Math.abs(thing.x - gone.x) > this.reach(thing) + this.reach(gone)) continue;
        if (this.floor(thing) < bottom - 5) this.stir(thing, 0, 0, (thing.x - gone.x) * -4);
      }
    },
    run() {
      if (this.frame) return;
      this.mount();
      this.last = 0;
      const step = (now) => {
        this.frame = 0;
        const dt = this.last ? Math.min(0.05, (now - this.last) / 1000) : 0.016;
        this.last = now;
        for (let left = dt; left > 0; left -= 0.012) for (const thing of [...this.things]) if (thing.awake) this.step(thing, Math.min(left, 0.012));
        for (const thing of this.things) if (thing.awake) this.draw(thing);
        if (this.things.some((thing) => thing.awake)) this.frame = requestAnimationFrame(step);
      };
      this.frame = requestAnimationFrame(step);
    },
    step(thing, dt) {
      thing.vy -= G * dt;
      thing.x += thing.vx * dt;
      thing.y += thing.vy * dt;
      thing.a += thing.va * dt;
      const [left, right, top, bottom] = this.wall || [-24, 366, 262, 582];
      if (thing.flung) {
        if (thing.x < left - 30 || thing.x > right + 30 || thing.y > top + 40 || thing.y < -bottom - 30) this.lose(thing);
        return;
      }
      const reach = this.reach(thing);
      const [near, far] = [Math.max(left + 2, 0) + reach * 0.7, Math.min(right - 2, this.width) - reach * 0.7];
      if (thing.x < near || thing.x > far) {
        thing.x = clamp(thing.x, near, far);
        thing.vx *= -0.5;
        thing.va *= -0.6;
      }
      if (thing.vy > 0) return;
      const half = this.half(thing);
      const floor = this.floor(thing);
      // Let go below the bar, it is on its way up to it, and there is no floor before that.
      if (thing.y - half > floor) return;
      const fell = -thing.vy;
      thing.y = floor + half;
      const rolls = ROUND.includes(thing.name);
      if (fell > 110) {
        thing.vy = fell * (rolls ? 0.58 : 0.34);
        thing.vx *= rolls ? 0.86 : 0.66;
        thing.va = thing.va * 0.45 + thing.vx * (rolls ? 3 : 0.9);
        return;
      }
      thing.vy = 0;
      // Not before the piggy's place, nor so high that it is in the words: on it goes.
      const off = thing.x - this.home;
      if (thing.tries < 8 && (Math.abs(off) < 27 || floor + half * 2 > HIGHEST)) {
        thing.tries++;
        const way = Math.sign(off) || 1;
        const room = way > 0 ? this.width - thing.x : thing.x;
        Object.assign(thing, { vx: (room < 26 ? -way : way) * (80 + thing.tries * 12), vy: 130, va: way * 160 });
        return;
      }
      // Nor into another that lies there: they make room for each other.
      const beside = thing.tries < 5 && this.things.find((other) => other !== thing && !other.awake && !other.held && !other.front && Math.abs(other.y - this.half(other) - floor) < 6 && Math.abs(other.x - thing.x) < (this.reach(other) + this.reach(thing)) * 0.6);
      if (beside && Math.abs(thing.vx) < 60) {
        thing.tries++;
        const way = Math.sign(thing.x - beside.x) || 1;
        const room = way > 0 ? this.width - thing.x : thing.x;
        Object.assign(thing, { vx: (room < 30 ? -way * 1.5 : way) * 70, vy: 190 + thing.tries * 14, va: way * 120 });
        return;
      }
      // Slower and slower, and down on its nearest side.
      const slows = (rolls ? 130 : 900) * dt;
      thing.vx = Math.abs(thing.vx) <= slows ? 0 : thing.vx - Math.sign(thing.vx) * slows;
      if (rolls) thing.va = (thing.vx / (thing.h / 2)) * 57.3;
      else {
        const side = Math.round(thing.a / 90) * 90 + thing.lean;
        thing.a += (side - thing.a) * Math.min(1, dt * 16);
        thing.va = 0;
        if (Math.abs(side - thing.a) > 0.6) return;
        thing.a = side;
      }
      if (thing.vx) return;
      Object.assign(thing, { awake: false, va: 0, y: floor + this.half(thing) });
      this.into(thing, 'behind');
      this.draw(thing);
      budget.sky?.rests();
    },
    lose(thing) {
      thing.gone = true;
      thing.awake = false;
      thing.el.remove();
      const at = this.things.indexOf(thing);
      if (at < 0) return;
      this.things.splice(at, 1);
      this.onlost?.(thing);
    },

    // ---- what is done to it

    // Something heavy has come down at x: the nearer the higher they fly, and away from it.
    blast(x, force, push = 0) {
      const near = this.things.map((thing) => [thing, thing.x - x]).filter(([thing, dx]) => !thing.held && !thing.flung && Math.abs(dx) < 120);
      near.forEach(([thing, dx], i) => {
        const much = 1 - 0.62 * (Math.abs(dx) / 120);
        const wild = 0.78 + ((i * 37) % 10) / 22;
        const way = Math.sign(dx || (i % 2 ? 1 : -1));
        this.stir(thing, way * force * 0.24 * much * wild + push, force * much * wild, way * (240 + ((i * 97) % 380)) * (force / 400));
      });
    },
    // The piggy flies through them.
    struck([x, y], [x0, y0, t0], pet) {
      const dt = Math.max(0.008, pet.t - t0);
      const [vx, vy] = [(x - x0) / dt, (y - y0) / dt];
      if (Math.hypot(vx, vy) < 160) return;
      for (const thing of [...this.things]) {
        if (thing.awake || thing.held || thing.flung) continue;
        const [dx, dy] = [thing.x - x, thing.y - y];
        if (Math.hypot(dx, dy) > 27 + thing.w * 0.3) continue;
        this.stir(thing, clamp(vx * 0.55, -520, 520) + Math.sign(dx || 1) * 50, clamp(Math.abs(vy) * 0.3 + Math.abs(vx) * 0.25 + 90, 120, 480), clamp(vx, -900, 900));
      }
    },
    // One like it, thrown in from there: one that lies there, or with null for that a new one.
    toss(name, x, y, vx, vy, own = this.things.find((thing) => thing.name === name && !thing.awake && !thing.held)) {
      const thing = own || this.add(name, 'loose');
      if (own) this.stir(own);
      Object.assign(thing, { x, y: y + thing.h / 2, vx: 0, vy: 0, va: 0, front: 0, size: 1 });
      thing.awake = false;
      this.stir(thing, vx, vy, vx * 3);
      return thing;
    },
    take(thing) {
      thing.held = true;
      this.unprop(thing);
      this.lose(thing);
    },
    // What it comes out of the heap wearing, if anything flew.
    prize() {
      const worn = this.things.filter((thing) => thing.awake && WORN[thing.name]?.hat);
      const [thing] = worn;
      if (!thing) return null;
      this.lose(thing);
      return thing.name;
    },
    // As it passes, they hop where they lie.
    brush(x, high = 6) {
      if (calm()) return;
      const now = performance.now();
      for (const thing of this.things) {
        if (thing.awake || thing.held || Math.abs(thing.x - x) > 13 || now - (thing.hopped || 0) < 420) continue;
        thing.hopped = now;
        const way = thing.x % 2 > 1 ? 1 : -1;
        move(thing.art, [{ transform: 'none', easing: 'ease-out' }, { transform: `translate(0,${-high}px) rotate(${way * 9}deg)`, offset: 0.42, easing: 'ease-in' }, { transform: 'scale(1.08,.9)', offset: 0.8 }, { transform: 'none' }], { duration: 300 });
      }
    },
    // The ground shakes under all of them: they jump, the nearer the higher, and lie where they lay.
    scatter(hard) {
      if (calm()) return;
      const x = budget.piggy.pet.x;
      this.things.forEach((thing, i) => {
        if (thing.awake || thing.held) return;
        const near = 1 - Math.min(0.75, Math.abs(thing.x - x) / 100);
        const high = hard * near * (24 + ((i * 37) % 17));
        const d = 2 * Math.sqrt((2 * high) / 900);
        const [away, turn, whole] = [Math.sign(thing.x - x || 1) * hard * (6 + ((i * 13) % 9)), (i % 2 ? 1 : -1) * hard * (20 + ((i * 29) % 50)), d * 1.5];
        const steps = Array.from({ length: 17 }, (_, k) => {
          const t = (k / 16) * whole;
          const v = t < d ? t / d : (t - d) / (whole - d);
          const up = high * 4 * v * (1 - v) * (t < d ? 1 : 0.2);
          const out = Math.sin(Math.PI * Math.min(1, t / whole));
          return { transform: `translate(${(away * out).toFixed(1)}px, ${(-up).toFixed(1)}px) rotate(${(turn * out).toFixed(1)}deg)` };
        });
        move(thing.art, steps, { duration: whole * 1000 });
      });
    },

    // ---- swept: what the broom has reached rides before it in a tumbling heap, and off the end it goes

    push(front) {
      const now = performance.now();
      const taken = this.things.filter((thing) => thing.slot !== undefined);
      for (const thing of this.things) {
        if (thing.slot !== undefined || thing.x > front + 6) continue;
        thing.slot = taken.length;
        taken.push(thing);
        cancelAnimationFrame(this.frame);
        this.frame = 0;
        thing.awake = thing.held = false;
        if (thing.front) (thing.front = 0), (thing.size = 1);
        this.into(thing, 'before');
      }
      taken.forEach((thing) => {
        const row = Math.floor(thing.slot / 4);
        const [x, y] = [front + 4 + (thing.slot % 4) * 13 - row * 3, this.half(thing) + row * 11 + Math.abs(Math.sin(now / 90 + thing.slot * 1.7)) * 7];
        thing.x += (x - thing.x) * 0.45;
        thing.y += (y - thing.y) * 0.35;
        thing.a += 5 + (thing.slot % 3) * 3;
        this.draw(thing);
      });
    },
    off() {
      this.things.forEach((thing, i) => {
        thing.flung = true;
        thing.awake = true;
        thing.slot = undefined;
        Object.assign(thing, { vx: 260 + ((i * 61) % 190), vy: 190 + ((i * 83) % 210), va: 300 + ((i * 71) % 400) });
      });
      this.what = '';
      this.much = 0;
      this.run();
    },
    shine() {
      const bar = document.querySelector('.foot .bar');
      bar.classList.remove('shine');
      bar.offsetWidth;
      bar.classList.add('shine');
    },
  };
  PiggyPiles.Heap = Heap;
}
