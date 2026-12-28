'use strict';
// What a category went on, heaped about the piggy once it is over its limit, and what the piggy does with it. The heap is
// two still drawings, one behind the piggy and one before it: only the piggy moves.
{
  const { BITS, line, oval, shape } = PiggyArt;
  const { clamp, smooth, easeOut, set } = Piggy;
  const { OUTFITS } = PiggyClothes;
  const TAU = Math.PI * 2;
  const n = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));
  const overshoot = (u) => 1 + 2.7 * (u - 1) ** 3 + 1.7 * (u - 1) ** 2;
  const part = (u, a, b) => clamp((u - a) / (b - a), 0, 1);
  const mix = (a, b, u) => a + (b - a) * u;
  const { THINGS, KISS, CRATE, BIG, CORN, FOOD, DRINKS, WORN } = PiggyPiles;
  const heap = () => PiggyPiles.Heap;
  const LAZY = 30; // degrees it leans back on its cushion
  const TOP = 17; // how high it sits on a shut case
  const CLOTHS = ['#ff8fb8', '#ffd166', '#4f73ff', '#fff', '#8a5bd6'];

  const Before = Piggy;
  window.Piggy = class PilesPiggy extends Before {
    constructor(element) {
      super(element);
      const root = this.svg.querySelector('[data-p=root]');
      const add = (into, art, held, first) => {
        const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        g.innerHTML = art;
        g.style.display = 'none';
        if (held) g.dataset.h = held;
        first ? into.insertBefore(g, root) : into.append(g);
        return g;
      };
      // Held as an acorn is, about its own middle.
      this.meals = ['burger', 'pizza', 'chips', 'takeaway', 'popcorn', 'biscuit', 'beans'].map((name) => add(root, `<g transform="translate(0 7)">${THINGS[name]}</g>`, name));
      this.parts.held.push(...this.meals);
      this.own_ = {
        lipstick: add(root, THINGS.lipstick), perfume: add(root, THINGS.perfume), mirror: add(root, THINGS.mirror), crate: add(root, CRATE),
        kiss: add(this.parts.mouth[0], KISS),
        // Over it, and not turned over with it.
        sack: add(this.svg.querySelector('[data-p=paws]').parentNode, `<g transform="scale(2.700 1.900)">${THINGS.bagpink}</g>`),
      };
      const around = (art, behind) => add(root.parentNode, art, '', behind);
      this.big = {
        beanbag: around(BIG.beanbag, true),
        case: around(`<g>${BIG.clothes}</g>${BIG.case}<g>${BIG.dangles}</g><g>${BIG.lid}</g><g>${BIG.latch}</g>`, true),
        seat: around(BIG.seat, true),
        car: around(BIG.car),
        broom: around(BIG.broom),
        map: around(BIG.map),
        strands: around(BIG.strands),
        item: around(''),
        shine: around(BIG.shine),
      };
      // How much of each is there: it comes and goes quickly, and never at once.
      this.there = Object.fromEntries(Object.keys(this.big).map((name) => [name, 0]));
      // And where it was last, while it goes.
      this.spots = {};
      this.item_ = '';
      this.seen_ = 0;
      Object.assign(this, { heap: '', kissed: false, loll: 0, side: 1, mine: null, buzzing: 0 });
      this.paint();
    }

    // Drawn once as well, and on whichever figure is on show, before it and behind it as they were made.
    rehomes() {
      super.rehomes();
      if (!this.there) return;
      const root = (this.flesh > 0 ? this.parts : this.bones.own.parts).root[0];
      const { kiss, sack, ...tools } = this.own_;
      if (sack.parentNode.contains(root)) return;
      const { beanbag, case: trunk, seat, ...before } = this.big;
      const around = root.parentNode;
      root.append(...this.meals, ...Object.values(tools));
      root.before(beanbag, trunk, seat);
      around.append(...Object.values(before));
      around.parentNode.append(sack);
    }

    // The smaller things it uses, about it and on it.
    paintTools(turn) {
      if (!this.own_) return;
      const { pose, own_: own, hand } = this;
      const place = (el, shown, at) => {
        el.style.display = shown ? '' : 'none';
        if (shown) set(el, 'transform', at());
      };
      const front = turn * 6 + this.L.x * 0.5;
      place(own.lipstick, pose.paints !== undefined, () => `translate(${n(front + hand * (15 - pose.paints * 8))} ${n(-1 - this.up)}) rotate(${n(hand * -52)}) scale(.82)`);
      place(own.perfume, pose.sprays, () => `translate(${n(hand * 27)} ${n(6 - pose.sprays * 20)}) rotate(${n(hand * -8)}) scale(${n(hand * -0.95)} .95)`);
      place(own.mirror, pose.mirror, () => `translate(${n(hand * 29)} ${n(10 - pose.mirror * 18)}) rotate(${n(hand * -10)}) scale(1.05)`);
      place(own.crate, pose.crate, () => `translate(${n(pose.sway)} ${n(-this.up - (pose.lifted || 0))}) rotate(${n(pose.roll * 0.7)})`);
      place(own.sack, pose.sack, () => `translate(${n(Math.sin(this.t * 44) * 1.2 * pose.sack)} 1) scale(${n(pose.sack)})`);
      own.kiss.style.display = this.kissed && !['open', 'yawn', 'chew', 'o'].some((lips) => this.lips.some((el) => el.dataset.m === lips && el.style.display !== 'none')) ? '' : 'none';
    }

    // A meal among the takeaway: a grab, bites, and crumbs.
    feast(what, bites = 4) {
      let bitten = 0;
      const grabs = this.act_(0.32, 'star', (u) => {
        Object.assign(this.pose, { prop: what, open: 0.95, drop: 4 - 14 * (1 - overshoot(u)) });
        this.pose.nod = 3 * (1 - u);
        this.pose.legs = [[4 * u, -7 * u, 24 * u], [-4 * u, -7 * u, -24 * u], [0, 0], [0, 0]];
      });
      const eats = this.act_(bites * 0.34, 'chew', (u) => {
        const at = u * bites;
        Object.assign(this.pose, { prop: u < 0.97 ? what : '', open: 0.95 - (0.72 * Math.floor(at)) / bites, drop: 4 });
        this.pose.nod = Math.sin(at * TAU) * 1.500;
        this.pose.sq = Math.sin(at * TAU) * 0.03;
        this.pose.legs = [[4, -7, 24], [-4, -7, -24], [0, 0], [0, 0]];
        for (; bitten < bites && at > bitten + 0.15; bitten++) {
          for (const side of [-1, 1]) this.bit(BITS.crumb, { x: side * 5, y: -13, vx: side * (24 + bitten * 7), vy: -55, g: 420, life: 0.55 });
        }
      }, () => (bitten = 0));
      const full = this.do(() => {
        this.meal = Math.min(0.7, this.meal + 0.22);
        this.swallow();
        this.S.v = 2;
      });
      return [grabs, eats, full];
    }

    // A run-up, a dive head first into the heap, and out again with its mouth full.
    dives() {
      const side = -this.hand;
      const x = this.x;
      const eyes = this.act_(0.6, 'star', (u) => {
        const a = smooth(Math.min(1, u * 3));
        this.pose.sq = -0.13 * a;
        // It wriggles before it goes, as a cat does.
        this.pose.roll = Math.sin(u * 30) * 4 * a;
        this.lookAt = [-side * 3.5, 3];
      });
      // Up to where it comes down: whatever a heavy or a thin one does after is not done head down.
      const jump = this.leap(-side * 66, 46);
      const at = jump.findIndex((act) => act.flies);
      const [flight, landing] = jump.slice(at, at + 2);
      const { f } = flight;
      flight.f = (u) => {
        f(u);
        this.pose.spin = -side * 180 * smooth(clamp((u - 0.25) / 0.7, 0, 1));
        this.pose.roll = 0;
      };
      const { on } = landing;
      landing.on = () => {
        on();
        // Head down, it is seen from the front, by its hooves.
        this.head = this.going = 0;
        this.pose.spin = 180;
        this.pose.ears = 62;
        PiggyPiles.Heap.scatter(1);
        this.face = 'chew';
      };
      landing.d = 0.001;
      let crumbs = 0;
      const inside = { ...this.act_(1.5, 'chew', (u) => {
        const wild = Math.sin(Math.PI * Math.min(1, u * 1.3)) * 0.8 + 0.2;
        const sinks = 1 - (1 - Math.min(1, u * 5)) ** 3;
        this.up = 2 - 2 * sinks;
        this.pose.spin = 180 + Math.sin(u * 40) * 6 * wild;
        this.pose.ears = 62;
        this.pose.legs = [0, 1, 2, 3].map((i) => [Math.sin(u * 38 + i * 1.7) * 3 * wild, Math.sin(u * 31 + i * 2) * 2 * wild, Math.sin(u * 38 + i * 1.7) * 24 * wild]);
        for (; crumbs < 5 && u > 0.1 + crumbs * 0.17; crumbs++) {
          for (const way of [-1, 1]) this.bit(BITS.crumb, { x: way * 9, y: -20, vx: way * (30 + crumbs * 9), vy: -120, g: 520, life: 0.7 });
          if (crumbs % 2) PiggyPiles.Heap.scatter(0.3);
        }
        if (u >= 1) this.up = 0;
      }, () => (crumbs = 0)), raw: true };
      const out = { ...this.act_(0.5, 'wow', (u) => {
        this.pose.spin = 180 * (1 - smooth(u));
        this.pose.ears = 62 * (1 - u);
        this.up = 30 * Math.sin(Math.PI * u) * Math.cos((this.pose.spin * Math.PI) / 180);
        if (u < 1) return;
        this.up = 0;
        this.land(14);
        this.thuds(14);
      }, () => PiggyPiles.Heap.scatter(0.6)), raw: true };
      const full = this.act_(0.9, 'chew', (u) => {
        this.pose.sq = Math.sin(u * TAU * 3) * 0.05;
        this.pose.nod = Math.sin(u * TAU * 3) * 1.4;
      });
      const gulps = this.do(() => {
        this.swallow();
        this.meal = Math.min(0.7, this.meal + 0.4);
      });
      return [...this.go(x + side * 66), eyes, ...jump.slice(0, at + 2), inside, out, full, gulps, this.wait(0.6, 'bliss'), ...this.burp(), this.plain()];
    }

    // Its lips painted, with great care, and shown.
    paintsLips() {
      const f = (u) => {
        const a = swell(u, 0.16);
        const goes = Math.sin(u * TAU * 2.5);
        this.pose.paints = a;
        this.raise(a, 4 + goes * 2, -9, 60);
        this.pose.nod = -2 * a;
        this.pose.roll = goes * 3 * a;
        if (u > 0.55) this.kissed = true;
      };
      const kiss = this.act_(0.7, 'wink', (u) => {
        this.pose.sq = 0.07 * swell(u, 0.3);
        this.pose.roll = -7 * swell(u, 0.25);
      }, () => this.heart(-13));
      return [this.act_(1.5, 'sleepy', f), kiss, this.plain()];
    }

    // One spray too many.
    scents() {
      let sprayed = 0;
      const f = (u) => {
        const a = swell(u, 0.14);
        this.pose.sprays = Math.max(0.01, a);
        this.raise(a, 12, -10, 80);
        for (; sprayed < 3 && u > 0.25 + sprayed * 0.18; sprayed++) {
          for (let i = 0; i < 4; i++) this.bit(oval(0, 0, 2.4, 2.4, i % 2 ? '#e4d6ff' : '#ffd0e2', 'opacity=".75"'), { x: this.hand * 19, y: -19, vx: -this.hand * (40 + i * 14), vy: -14 + i * 9, life: 0.7, s0: 0.4, s1: 1.5 });
          this.S.v -= 0.7;
        }
      };
      return [this.act_(1.3, 'bliss', f, () => (sprayed = 0)), ...this.sneeze(), this.plain()];
    }

    admires() {
      const f = (u) => {
        const a = swell(u, 0.15);
        this.pose.mirror = Math.max(0.01, a);
        this.raise(a, 14, -9, 88);
        this.pose.roll = this.hand * (4 + Math.sin(u * TAU * 1.500) * 5) * a;
        this.lookAt = [this.hand * 3.500 * a, 0];
      };
      return [this.act_(1.7, 'bliss', f), this.do(() => this.sparkle(-14, -36)), this.wait(0.3, 'happy'), this.plain()];
    }

    // Into a mask, with a slice of cucumber for each eye, and not to be disturbed.
    spa() {
      return [...this.change(this.donned('spa')).slice(0, 2), this.act_(1.4, 'bliss', (u) => {
        this.pose.sq = 0.06 * Math.sin(u * Math.PI) - 0.05 * u;
        this.pose.nod = -2 * swell(u, 0.3);
      }), this.plain()];
    }

    // What is in there? Nothing now, but it fits.
    tries() {
      const peers = this.act_(0.9, 'wow', (u) => {
        const a = swell(u, 0.25);
        this.pose.roll = this.hand * 10 * a;
        this.pose.nod = 4 * a;
        this.lookAt = [this.hand * 3.500, 3];
      });
      const wears = this.do(() => {
        this.wear(this.donned('bag'));
        Object.assign(this, { hatH: 26, hatV: 0, face: 'wow' });
      });
      return [peers, wears, this.wait(0.7), this.wait(0.7, 'happy'), ...this.wiggle(0.6), this.plain()];
    }

    // A box is a car, for as long as nobody says otherwise.
    drives() {
      const into = this.act_(0.35, 'star', (u) => {
        this.pose.crate = 1;
        this.pose.lifted = 26 * (1 - overshoot(u));
      });
      const f = (u) => {
        const a = swell(u, 0.1);
        this.pose.crate = 1;
        this.pose.sway = Math.sin(u * TAU * 2) * 7 * a;
        this.pose.roll = Math.cos(u * TAU * 2) * 5 * a;
        this.up = Math.abs(Math.sin(u * TAU * 6)) * 2.2 * a;
        this.lookAt = [Math.cos(u * TAU * 2) * 3.500 * a, 0];
        if (u >= 1) this.up = 0;
      };
      const out = this.act_(0.3, 'happy', (u) => {
        this.pose.crate = 1;
        this.pose.lifted = 0;
        this.pose.sq = -0.1 * u;
      });
      return [into, this.act_(2.2, 'happy', f), out, this.do(() => this.puff(2)), this.plain()];
    }

    // Head first into a bag, and no way back: only its legs are still to be seen.
    stuck() {
      const dives = this.act_(0.5, 'star', (u) => {
        this.pose.spin = 180 * smooth(u);
        this.up = 26 * Math.sin(Math.PI * u);
        this.pose.sack = smooth(Math.min(1, u * 2));
        if (u >= 1) (this.up = 0), this.thuds(26);
      });
      const kicks = this.act_(2.2, 'dizzy', (u) => {
        const wild = u > 0.35 && u < 0.8 ? 1 : 0.35;
        this.pose.spin = 180 + Math.sin(u * 44) * 5 * wild;
        this.pose.sack = 1;
        this.up = 0;
        this.pose.ears = 62;
        if (u >= 1) this.up = 0;
        this.pose.legs = [0, 1, 2, 3].map((i) => [Math.sin(u * 48 + i * 1.7) * 3 * wild, Math.sin(u * 40 + i * 2) * 2 * wild, Math.sin(u * 48 + i * 1.7) * 22 * wild]);
      });
      const pops = this.act_(0.45, 'wow', (u) => {
        this.pose.spin = 180 * (1 - smooth(u));
        this.up = 24 * Math.sin(Math.PI * u);
        if (u >= 1) (this.up = 0), this.thuds(24);
      }, () => this.burst(BITS.pop, 1, 0, { y: -24, life: 0.3, s0: 1, s1: 2.2, vr: 0 }));
      const hat = this.do(() => {
        this.wear(this.donned('bag'));
        this.S.x = -0.2;
        this.puff(2);
        PiggyPiles.Heap.scatter(0.5);
      });
      return [dives, kicks, pops, hat, this.wait(0.8, 'dizzy'), this.wait(0.6, 'happy'), this.plain()];
    }

    // ---- how it is drawn with them

    settle(dt) {
      if (!this.there) return super.settle(dt);
      // Bones do not lie back on a cushion.
      const lolls = this.pose.loll ?? (this.heap === 'entertainment' && !this.bony && !this.busy && this.mood === 'fine' && !this.perch && this.h === 0 && this.roomy ? 1 : 0);
      const before = this.loll;
      this.loll += (lolls - this.loll) * (1 - Math.exp(-dt * 10));
      if (Math.abs(lolls - this.loll) < 0.004) this.loll = lolls;
      let moves = this.loll !== before;
      const wanted = { ...this.pose, beanbag: this.loll > 0.02 || null, seat: this.pose.car };
      for (const name of Object.keys(this.there)) {
        const was = this.there[name];
        this.there[name] = clamp(was + (wanted[name] ? dt / 0.13 : -dt / 0.13), 0, 1);
        moves ||= this.there[name] !== was;
      }
      return super.settle(dt) || moves;
    }

    hold() {
      super.hold();
      if (!this.there) return;
      this.loll = this.heap === 'entertainment' && this.roomy && !this.bony ? 1 : 0;
      for (const name of Object.keys(this.there)) this.there[name] = name === 'beanbag' ? this.loll : 0;
      this.paint();
    }

    paint() {
      if (!this.there) return super.paint();
      const { pose, loll, side, up } = this;
      if (loll > 0.005) {
        // Leant back, its hind legs out before it and crossed.
        const legs = pose.legs.map((leg) => [...leg, 0].slice(0, 3));
        const by = side > 0 ? [[5, -8, 30], [-3, -7, -10], [19, -9, -58], [5, -3, -72]] : [[3, -7, 10], [-5, -8, -30], [-5, -3, 72], [-19, -9, 58]];
        this.pose = { ...pose, spin: pose.spin - side * LAZY * loll, legs: legs.map((leg, i) => leg.map((value, k) => value + by[i][k] * loll)) };
        this.up = up + 3 * loll;
      }
      super.paint();
      Object.assign(this, { pose, up });
    }

    paintProps(turn) {
      super.paintProps(turn);
      this.paintTools(turn);
      if (!this.there) return;
      const { pose, big, there, girth = 1 } = this;
      const show = (name, at, draw) => {
        const el = big[name];
        const much = there[name];
        el.style.display = much > 0 ? '' : 'none';
        if (!much) return;
        if (at) this.spots[name] = at();
        set(el, 'transform', `${this.spots[name] || ''} scale(${n(easeOut(much))})`);
        draw?.(el);
      };
      show('beanbag', () => `translate(${n(this.side * -11)} 0) scale(${n(this.side * girth * 1.12)} ${n(1.2 - 0.3 * this.S.x)})`);
      const { car } = pose;
      const drives = car && (() => `translate(0 ${n(car.hop || 0)}) rotate(${n(car.tilt || 0)}) scale(${n(car.dir)} 1)`);
      show('seat', drives);
      show('car', drives, (el) => car && el.querySelectorAll('[data-w]').forEach((wheel, i) => set(wheel, 'transform', `translate(${i ? 22 : -22} ${n(-6.8 - (car.hop || 0))}) rotate(${n(car.made * 8.4)})`)));
      show('case', pose.case && (() => ''), (el) => {
        if (!pose.case) return;
        const { gap, tilt = 0, flip = 0 } = pose.case;
        const [stuff, hangs, top, latches] = [...el.children].filter((child) => child.tagName === 'g');
        set(stuff, 'transform', `translate(0 -13.500) scale(1 ${n(Math.max(0.05, gap / 12))})`);
        set(hangs, 'transform', `translate(0 -14) scale(1 ${n(clamp(gap / 5, 0, 1))})`);
        set(top, 'transform', `translate(0 ${n(-14 - gap)}) rotate(${n(tilt)} -30 0)`);
        latches.style.display = flip ? '' : 'none';
        set(latches, 'transform', `translate(0 ${n(-13.5 * (1 - flip))}) scale(1 ${n(flip)})`);
      });
      show('broom', pose.broom && (() => `translate(${n(pose.broom.dir * 21)} ${n(-(pose.broom.up || 0))}) scale(${pose.broom.dir} 1) rotate(${n(pose.broom.tilt || 0)} -3 -26)`));
      show('map', pose.map && (() => `translate(${n(pose.sway + turn * 5)} ${n(-14 - this.up - this.h - pose.map.up)}) rotate(${n(pose.map.tilt || 0)})`));
      show('strands', pose.strands && (() => `translate(${n(pose.sway)} ${n(-this.up - this.h)}) rotate(${n(pose.spin + pose.roll)} 0 -21)`), (el) => pose.strands && [...el.children].forEach((one, i) => (one.style.display = pose.strands > i ? '' : 'none')));
      if (pose.item && pose.item[0] !== this.item_) big.item.innerHTML = { corn: CORN }[(this.item_ = pose.item[0])] || THINGS[this.item_];
      show('item', pose.item && (() => {
        const [, x, y, tilt = 0, size = 1] = pose.item;
        return `translate(${n(x)} ${n(y - this.up - this.h)}) rotate(${n(tilt)}) scale(${n(size)})`;
      }));
      show('shine', pose.shine && (() => `translate(${n(pose.shine[0])} ${n(pose.shine[1])}) scale(${n(pose.shine[2])})`));
    }

    // Where a point of it is while it leans back.
    leant(x, y) {
      const a = (-this.side * LAZY * this.loll * Math.PI) / 180;
      return [x * Math.cos(a) - (y + 21) * Math.sin(a), x * Math.sin(a) + (y + 21) * Math.cos(a) - 21 - 3 * this.loll];
    }

    // One more piece on top of what it has on.
    // atOnce: in a scene it is on it there and then; at rest it changes into it when it may.
    puts(piece, atOnce = true) {
      this.mine = { ...this.mine, ...piece };
      const name = `mine ${this.mine.hat || ''} ${this.mine.specs || ''}`;
      OUTFITS[name] = this.mine;
      budget.piggy.hands.wears(name);
      // Bones wear nothing: it is on them again once they are a pig.
      if (this.bony || !atOnce) return;
      this.wear(this.donned(name));
      if (piece.hat) Object.assign(this, { hatH: 14, hatV: 0 });
    }

    // An outfit of the pile as it is worn in a scene: over what it has on for the weather, as it will stay, and else
    // over whatever it has on.
    donned(name) {
      const stays = budget.piggy.hands.dressed(name);
      if (this.bony || stays.endsWith(name)) return stays;
      const { hat, specs } = OUTFITS[name];
      OUTFITS[`over ${name}`] = { ...this.wears, ...(hat && { hat }), ...(specs && { specs }) };
      return `over ${name}`;
    }

    // Its hooves painted, or not.
    varnish(on) {
      for (const name of ['fl', 'fr', 'hl', 'hr']) for (const el of this.parts[name] || []) el.children[1].style.fill = on ? (name[0] === 'f' ? '#ff2f7e' : '#d11a61') : '';
    }

    undress() {
      this.varnish(false);
      this.kissed = false;
      this.buzzing = 0;
      this.mine = null;
      this.wear(PiggyClothes.outfitFor(new Date(), 'bar'));
      budget.piggy.hands.wears(null);
    }

    // ---- coffee: it cannot stop

    trembles(much, u = 0.5, d = 1) {
      const t = this.t;
      const a = much * swell(u, Math.min(0.3, 0.12 / d));
      Object.assign(this.pose, {
        shake: Math.sin(t * 88) * 1.5 * a,
        roll: Math.sin(t * 57) * 1.7 * a,
        ears: Math.sin(t * 71) * 10 * a,
        sq: Math.sin(t * 64) * 0.022 * a,
        legs: [0, 1, 2, 3].map((i) => [Math.sin(t * 90 + i * 2) * a, -Math.abs(Math.sin(t * 45 + i * 1.6)) * 2.2 * a, Math.sin(t * 90 + i * 2) * 7 * a]),
      });
    }

    // The air about it shakes too.
    buzz(i) {
      for (const way of [-1, 1]) this.bit(line('M0-7 3-3.500 0 0 3 3.500 0 7', 1.7, '#ffe08a'), { x: way * (28 + (i % 2) * 5), y: -24, vx: way * 14, life: 0.3, s0: way * 0.9, s1: way * 1.1 });
    }

    jitters(d, much = 1, face = 'wow') {
      let sent = 0;
      const f = (u) => {
        this.trembles(much, u, d);
        this.lookAt = [Math.sign(Math.sin(u * d * 9)) * 3.2, Math.sign(Math.sin(u * d * 6.1)) * 1.5];
        for (; sent < d * 4 && u * d > sent / 4 + 0.08; sent++) this.buzz(sent);
      };
      return this.act_(d, face, f, () => (sent = 0));
    }

    // It buzzes along the bar like a telephone on a table.
    creeps(dx, d, much = 1) {
      let x0;
      let sent = 0;
      return { ...this.act_(d, 'wow', (u) => {
        this.trembles(much, 0.5);
        for (; u * d > sent / 4; sent++) this.buzz(sent);
        this.x = x0 + dx * u;
        this.lookAt = [Math.sign(dx) * 2, 3.5];
      }, () => ((x0 = this.x), (sent = 0))), raw: true };
    }

    // A cup to its snout, tipped up to the last drop, and over its shoulder with it.
    sips(what = 'tocup', d = 1.15) {
      const { hand } = this;
      const drinks = this.act_(d, 'bliss', (u) => {
        const lifts = overshoot(part(u, 0, 0.28));
        const tips = smooth(part(u, 0.25, 0.75));
        this.pose.item = [what, hand * mix(27, 11.5, lifts), mix(0, -9 - tips * 3, lifts), -hand * (12 + 62 * tips) * lifts, 0.98];
        this.raise(lifts, 9, -8 - tips * 2, 74);
        this.pose.nod = -3.2 * tips;
        this.pose.sq = 0.05 * tips + (u > 0.4 ? Math.sin(u * 42) * 0.015 : 0);
        if (u > 0.3) this.face = 'shut';
      });
      const away = this.do(() => {
        this.swallow();
        this.face = 'star';
        this.S.v = 2.4;
        this.bit(`<g transform="translate(0 7)">${THINGS[what]}</g>`, { x: hand * 14, y: -17, vx: hand * 105, vy: -260, g: 900, vr: hand * 560, life: 0.85, hold: true, s1: 0.75 });
        budget.piggy.pet.buzzing = Math.min(3, this.buzzing + 1);
      });
      return [drinks, away, this.wait(0.22, 'star', [hand * 2, -4])];
    }

    zooms() {
      const [near, far] = this.range || [21, 320];
      const from = budget.piggy.x ?? this.x;
      const hurries = this.do(() => (this.hurry = true));
      const dash = (to) => this.do(() => this.next(...this.go(to, 330).map((act) => {
        const { f } = act;
        return { ...act, raw: true, f: (u) => {
          f?.(u);
          if (u < 1) heap().brush(this.x, 7);
        } };
      }), this.jitters(0.18, 1)));
      return [hurries, dash(far), dash(near), dash(far), dash(from), this.do(() => (this.hurry = false))];
    }

    // ---- entertainment: it is not getting up

    // An act for which it stays where it lies.
    lounges(d, face, f, on) {
      const act = this.act_(d, face, (u) => {
        this.pose.loll = 1;
        f?.(u);
      }, on);
      const { f: whole } = act;
      act.f = (u) => {
        whole(u);
        if (u >= 1) this.pose.loll = 1;
      };
      return act;
    }

    lies() {
      return this.lounges(0.5, 'bliss', (u) => (this.pose.nod = -1.5 * swell(u, 0.4)), () => {
        this.side = this.hand;
        this.S.x = -0.16;
        this.puff(2, -3);
      });
    }

    // Thrown up corn by corn, and caught.
    corns(count = 4) {
      let thrown = 0;
      let caught = 0;
      const beat = 0.42;
      const d = count * beat + 0.55;
      return this.lounges(d, 'open', (u) => {
        const t = u * d;
        const { side } = this;
        const [bx, by] = this.leant(side * 14, -3);
        const near = (t % beat) / beat;
        this.pose.item = ['popcorn', bx + side * 5, by + 3, -side * 6, 1.12];
        this.pose.legs[side > 0 ? 1 : 0] = [side * (3 + Math.sin(near * Math.PI) * 2), -5 - 6 * Math.max(0, Math.sin(near * TAU)), -side * (50 + 40 * Math.max(0, Math.sin(near * TAU)))];
        for (; thrown < count && t > thrown * beat + 0.1; thrown++) {
          const from = [bx + side * 5, by - 13];
          const to = this.leant(0, -11);
          const x0 = this.x;
          this.bit(CORN, { path: (age) => {
            const v = age / 0.46;
            return [x0 + mix(from[0], to[0], v), mix(from[1], to[1], v) - 26 * 4 * v * (1 - v)];
          }, life: 0.46, vr: 400, hold: true, s0: 1.05, s1: 0.95 });
        }
        this.lookAt = [side * 1.5, -3.5 + 3 * near];
        for (; caught < count && t > caught * beat + 0.55; caught++) {
          this.face = 'chew';
          this.S.v += 0.8;
        }
      }, () => (thrown = caught = 0));
    }

    // Played with its whole body, as one does.
    games(d = 2) {
      return this.lounges(d, 'squint', (u) => {
        const a = swell(u, 0.08);
        const { side } = this;
        const steers = Math.sin(u * d * 5.2);
        const [x, y] = this.leant(steers * 2, -1);
        this.pose.roll = steers * 7 * a;
        this.pose.item = ['controller', x, y + 4, -side * 18 + steers * 20, 1.3];
        const mash = Math.sin(u * d * 46) * 1.3;
        this.pose.legs = [[4, -6 + mash, 22], [-4, -6 - mash, -22], [0, 0], [0, 0]];
        this.lookAt = [side * 3, -1.5];
        this.face = u > 0.82 ? 'star' : u > 0.35 && u < 0.5 ? 'wow' : 'cross';
      });
    }

    // ---- travel: one thing more will go in

    // It jumps up and down on the lid until that shuts. bursts: and then it does not stay shut.
    packs(bounces = 3, bursts = false) {
      const gaps = Array.from({ length: bounces + 1 }, (_, i) => 11 * (1 - i / (bounces + 1)) + 1.5);
      const top = (gap) => TOP + gap;
      const acts = [];
      const { hand } = this;
      const comes = { ...this.act_(0.42, 'star', (u) => {
        this.pose.case = { gap: gaps[0] };
        this.h = u < 0.3 ? 0 : mix(0, top(gaps[0]), part(u, 0.3, 1)) + 24 * Math.sin(Math.PI * part(u, 0.3, 1));
        this.pose.sq = u < 0.3 ? -0.2 * smooth(u / 0.3) : 0.06;
      }), raw: true };
      acts.push(comes);
      const lands = (gap) => {
        this.S.x = -0.22;
        this.S.v = 0;
        this.E.v += 120;
        this.thuds(13);
        for (const way of [-1, 1]) this.bit(BITS.paper(CLOTHS[Math.floor(Math.random() * 5)]), { x: way * 27, y: -14 - gap, vx: way * 55, vy: -90, g: 420, life: 0.6, vr: way * 300, flip: 8, s0: 1.3, s1: 1.2 });
      };
      const sits = (u) => (this.pose.legs = [[2, -1, 6], [-2, -1, -6], [-5, -1.500, -26], [5, -1.500, 26]]);
      for (let i = 0; i < bounces; i++) {
        acts.push({ ...this.act_(0.4, i % 2 ? 'cross' : 'squint', (u) => {
          const [from, to] = [gaps[i], gaps[i + 1]];
          // It gives under it, and springs back but not all the way.
          const gap = u < 0.2 ? mix(from, to - 1.5, smooth(u / 0.2)) : mix(to - 1.5, to, smooth(part(u, 0.2, 0.5)));
          this.pose.case = { gap, tilt: Math.sin(u * 9) * 1.500 * (1 - u) * (i % 2 ? 1 : -1) };
          this.h = top(gap) + (i < bounces - 1 ? 13 : 5) * Math.sin(Math.PI * part(u, 0.25, 1));
          sits();
        }, () => lands(gaps[i])), raw: true });
      }
      const grinds = { ...this.act_(0.75, 'squint', (u) => {
        const gap = gaps.at(-1) * (1 - smooth(part(u, 0.25, 0.9)));
        this.pose.case = { gap, tilt: Math.sin(u * 50) * 0.7 * (1 - u) };
        this.h = top(gap);
        sits();
        this.pose.roll = Math.sin(u * 34) * 6 * (1 - u);
        this.pose.flush = 0.8 * swell(u, 0.25);
        this.pose.sq = -0.1 * swell(u, 0.2);
      }, () => lands(gaps.at(-1))), raw: true };
      const clicks = { ...this.act_(0.7, 'bliss', (u) => {
        this.pose.case = { gap: 0, flip: overshoot(part(u, 0, 0.18)) };
        this.h = TOP + 3 * Math.sin(Math.PI * part(u, 0, 0.3));
        sits();
        this.pose.nod = -1.500 * swell(u, 0.2);
      }, () => {
        this.S.v = 2.6;
        for (const way of [-1, 1]) this.bit(BITS.sparkle, { x: way * 18, y: -18, vx: way * 20, vy: -26, life: 0.55, vr: 200, s0: 1.5, s1: 0.2 });
      }), raw: true };
      acts.push(grinds, clicks);
      if (!bursts) {
        acts.push({ ...this.act_(0.42, 'happy', (u) => {
          this.pose.case = u < 0.55 ? { gap: 0, flip: 1 } : undefined;
          this.h = mix(TOP, 0, u) + 15 * Math.sin(Math.PI * u);
          if (u >= 1) (this.h = 0), this.land(12), this.thuds(12);
        }), raw: true });
        return [...acts, this.wait(0.7, 'happy'), this.plain()];
      }
      // A creak. It looks down. Then all of it comes out at once.
      acts.push({ ...this.act_(0.55, 'wow', (u) => {
        this.pose.case = { gap: 1.5 * Math.abs(Math.sin(u * 28)) * u, flip: 1 };
        this.h = TOP + 1.500 * Math.abs(Math.sin(u * 28)) * u;
        sits();
        this.pose.shake = Math.sin(u * 80) * u;
      }, () => (this.lookAt = [0, 4])), raw: true });
      const flung = { ...this.act_(0.72, 'wow', (u) => {
        this.pose.case = u < 0.9 ? { gap: 12, tilt: -58 * easeOut(Math.min(1, u * 4)) } : undefined;
        this.h = mix(TOP, 0, u) + 38 * 4 * u * (1 - u);
        this.pose.spin = hand * 360 * smooth(part(u, 0.05, 0.9));
        if (u >= 1) (this.h = 0), (this.pose.spin = 0), this.land(22), this.thuds(22);
      }, () => {
        this.lookAt = [0, 0];
        heap().scatter(0.8);
        for (let i = 0; i < 11; i++) {
          const art = i % 3 ? `<rect x="-5" y="-4" width="10" height="8" rx="2" fill="${CLOTHS[i % 5]}"/>` : '<path d="M-3-5H3V1L6 4Q7 7 4 7H1L-3 3Z" fill="#fff"/><path d="M-3-3H3" stroke="#ef3f4f" stroke-width="1.500"/>';
          this.bit(art, { x: (i - 5) * 4, y: -20, vx: (i - 5) * 30, vy: -150 - ((i * 47) % 100), g: 520, life: 1, vr: (i - 5) * 90, hold: false, flip: i % 2 ? 6 : 0 });
        }
      }), raw: true };
      const wears = this.do(() => {
        this.puts({ hat: 'pants' });
        this.hatH = 30;
      });
      return [...acts, flung, wears, this.wait(0.6, 'open', [0, -4]), this.wait(0.5, 'cross', [0, 0]), this.wait(0.7, 'happy'), this.plain()];
    }

    // Where is this? The other way up it is no clearer.
    reads() {
      const { hand } = this;
      const looks = this.act_(2.1, 'open', (u) => {
        const a = swell(u, 0.1);
        this.pose.map = { up: 0, tilt: 180 * hand * smooth(part(u, 0.42, 0.58)) + Math.sin(u * 16) * 2 };
        this.pose.legs = [[-7 * a, -9 * a, 40 * a], [7 * a, -9 * a, -40 * a], [0, 0], [0, 0]];
        this.pose.roll = hand * 11 * smooth(part(u, 0.3, 0.45)) * (1 - smooth(part(u, 0.8, 1)));
        this.lookAt = [Math.sin(u * 15) * 3, 3.5];
        this.face = u < 0.42 ? 'open' : u < 0.8 ? 'wow' : 'worry';
      });
      return [looks, this.wait(0.35, 'open', [-3.5, 0]), this.wait(0.35, 'open', [3.5, 0]), this.wait(0.5, 'blep', [0, 0]), this.plain()];
    }

    // A picture of whoever is looking.
    snaps() {
      const { hand } = this;
      let flashed;
      return [this.act_(1.3, 'wink', (u) => {
        const a = overshoot(part(u, 0, 0.2)) * (1 - smooth(part(u, 0.85, 1)));
        this.pose.item = ['camera', hand * mix(26, 9, a), mix(0, -17, a), 0, 1.15];
        this.raise(a, 6, -11, 70);
        this.pose.sq = -0.05 * a;
        if (u > 0.5 && u < 0.68) this.pose.shine = [hand * 9, -26, 3.4 * Math.sin(Math.PI * part(u, 0.5, 0.68))];
        if (!flashed && u > 0.55) (flashed = true), (this.S.v = 1.6);
      }, () => (flashed = false)), this.wait(0.6, 'happy'), this.plain()];
    }

    // ---- transport: it needs no telling

    // Along the bar to each of these places in turn, in a car of its own.
    motors(stops, { speed = 200, crash = false } = {}) {
      const acts = [];
      let dir = Math.sign(stops[0] - this.x) || 1;
      let from = this.x;
      let made = 0;
      const SEAT = 8;
      const wheelLegs = (d) => (this.pose.legs = d > 0 ? [[2, -3, 0], [5, -8, -62], [0, 0], [0, 0]] : [[-5, -8, 62], [-2, -3, 0], [0, 0], [0, 0]]);
      acts.push({ ...this.act_(0.42, 'star', (u) => {
        this.pose.car = { dir, made: 0 };
        this.h = SEAT * smooth(part(u, 0.3, 1)) + 20 * Math.sin(Math.PI * part(u, 0.15, 1));
        this.head = dir * 0.7 * u;
      }), raw: true });
      // The engine catches: a shudder, and a cloud.
      const starts = dir;
      acts.push({ ...this.act_(0.36, 'happy', (u) => {
        this.pose.car = { dir: starts, made: 0, hop: -Math.abs(Math.sin(u * 38)) * 1.300 };
        this.h = SEAT + Math.abs(Math.sin(u * 38)) * 1.3;
        this.head = starts * 0.7;
        wheelLegs(starts);
      }, () => (this.thuds(12), this.fumes(starts, 3))), raw: true });
      stops.forEach((to, i) => {
        const way = Math.sign(to - from) || dir;
        if (way !== dir) {
          const was = dir;
          acts.push({ ...this.act_(0.26, 'wow', (u) => {
            const turned = Math.cos(Math.PI * smooth(u));
            this.pose.car = { dir: was * (Math.abs(turned) < 0.15 ? 0.15 * Math.sign(turned || 1) : turned), made, tilt: -was * 5 * swell(u, 0.4) };
            this.h = SEAT;
            this.head = was * 0.7 * turned;
            this.pose.roll = was * 9 * swell(u, 0.4);
          }, () => this.dust(was)), raw: true });
          dir = way;
        }
        const [x0, goes] = [from, dir];
        const far = Math.abs(to - x0);
        const last = crash && i === stops.length - 1;
        const d = far / speed + 0.25;
        let puffed = 0;
        const base = made;
        acts.push({ ...this.act_(d, 'happy', (u) => {
          const v = last ? u * u * (1.6 - 0.6 * u) : smooth(u);
          const gone = far * v;
          this.x = x0 + goes * gone;
          const bumps = Math.abs(Math.sin(gone / 9)) * 1.5 * swell(u, 0.15);
          const leans = last ? -4 * Math.min(1, u * 4) : -5 * Math.cos(Math.PI * u);
          this.pose.car = { dir: goes, made: base + gone, hop: -bumps, tilt: goes * leans * 0.35 };
          this.h = SEAT + bumps * 1.3;
          this.head = goes * 0.7;
          this.pose.roll = goes * leans;
          this.pose.ears = 16 * swell(u, 0.3);
          wheelLegs(goes);
          heap().brush(this.x + goes * 30, 9);
          for (; puffed < far / 26 && gone > puffed * 26; puffed++) this.fumes(goes, 1);
        }, () => (this.face = last ? 'star' : 'happy')), raw: true });
        made += far;
        from = to;
      });
      const end = dir;
      if (crash) {
        acts.push({ ...this.act_(0.62, 'wow', (u) => {
          this.pose.car = u < 0.85 ? { dir: end, made, tilt: end * 9 * Math.sin(Math.PI * Math.min(1, u * 1.6)) } : undefined;
          this.h = mix(SEAT, 0, u) + 34 * 4 * u * (1 - u);
          this.pose.spin = end * 360 * smooth(part(u, 0.08, 0.92));
          if (u >= 1) (this.h = 0), (this.pose.spin = 0), this.land(20), this.thuds(20);
        }, () => {
          heap().blast(this.x + end * 26, 330, end * 40);
          this.burst(BITS.star, 5, 90, { x: end * 34, y: -12, life: 0.5 });
          const wheel = `${oval(0, 0, 6.800, 6.800, '#22243a')}${oval(0, 0, 3.400, 3.400, '#dfe5f2')}${line('M0-3V3M-3 0H3', 1, '#8d97b8')}`;
          this.bit(wheel, { x: end * 20, y: -7, vx: -end * 95, vy: -210, g: 900, bounce: 0.55, rest: -7, vr: -end * 700, life: 1.7, hold: false });
        }), raw: true }, this.wait(0.3, 'wow', [end * 2, 3]), ...this.dazed(0.5));
      } else {
        acts.push({ ...this.act_(0.4, 'happy', (u) => {
          this.pose.car = u < 0.45 ? { dir: end, made } : undefined;
          this.h = mix(SEAT, 0, u) + 16 * Math.sin(Math.PI * u);
          this.head = end * 0.7 * (1 - u);
          if (u >= 1) (this.h = 0), this.land(10), this.thuds(10);
        }), raw: true });
      }
      return [...acts, this.wait(0.5, 'happy'), this.plain()];
    }

    fumes(dir, count) {
      for (let i = 0; i < count; i++) this.bit(BITS.puff, { x: -dir * (41 + i * 4), y: -5 - i * 2, vx: -dir * (26 + i * 12), vy: -16 - i * 6, life: 0.55 + i * 0.06, s0: 0.7, s1: 1.9 });
    }

    // Held up to its slot, and drawn in with a snap.
    stamps() {
      const { hand } = this;
      return [this.act_(0.75, 'open', (u) => {
        const a = smooth(part(u, 0, 0.35));
        const goes = smooth(part(u, 0.45, 0.95));
        this.pose.item = u < 0.92 ? ['ticket', hand * mix(26, 0, a), mix(0, -44, a) + 12 * goes, hand * 90 * a, 1 - 0.5 * goes] : undefined;
        this.raise(1 - goes, 13, -21, 146);
        this.lookAt = [hand * 1.5, -4];
      }), this.do(() => this.gulp()), this.wait(0.6, 'happy', [0, 0]), this.plain()];
    }

    // Red, amber, and it is gone.
    waits() {
      const { hand } = this;
      const [near, far] = this.range || [21, 320];
      const from = this.x;
      return [this.act_(1, 'cross', (u) => {
        this.pose.item = ['signal', hand * 32, 0, 0, 1.1];
        this.lookAt = [hand * 3.5, -1];
        this.pose.sq = -0.12 * smooth(u) + (u > 0.6 ? Math.sin(u * 70) * 0.02 : 0);
        this.pose.legs = [[0, u > 0.4 ? -2 * Math.abs(Math.sin(u * 30)) : 0], [0, 0], [0, 0], [0, 0]];
      }), ...this.go(hand > 0 ? near : far), this.wait(0.15), this.do(() => this.next(...this.go(from))), this.wait(0.4, 'happy'), this.plain()];
    }

    // ---- pets: somebody has to play

    // Off its snout, and off it again, and at the end it stays there. given: it is out of the heap already.
    heads(times = 4, given = false) {
      const what = 'ball';
      const beat = 0.44;
      let struck = 0;
      const plays = this.act_(times * beat, 'happy', (u) => {
        const at = u * times;
        const v = at % 1;
        const i = Math.min(times - 1, Math.floor(at));
        const high = i === times - 1 ? 16 : 26 - (i % 2) * 5;
        const drift = Math.sin(at * Math.PI) * 5 * (i % 2 ? -1 : 1) * (i === times - 1 ? 0 : 1);
        this.pose.item = [what, drift, -39 - high * 4 * v * (1 - v), at * 200, 1];
        this.lookAt = [drift * 0.4, -4];
        this.pose.nod = -2.5 * (1 - Math.sin(Math.PI * v));
        this.up = 3.5 * Math.max(0, Math.cos(v * TAU)) * swell(u, 0.08);
        this.pose.sway = drift * 0.35;
        for (; struck < times && at >= struck; struck++) {
          this.S.x = 0.09;
          this.EV.v += 90;
          this.head = 0;
        }
        if (u >= 1) this.up = 0;
      }, () => {
        struck = 0;
        if (given) this.out = [what, heap().what];
      });
      const holds = this.act_(1, 'open', (u) => {
        const tilts = Math.sin(u * 11) * 5 * (1 - u);
        this.pose.roll = tilts;
        this.pose.item = [what, tilts * 0.9, -39, tilts * 6, 1];
        this.lookAt = [0, -4];
        this.pose.nod = -2;
      });
      const drops = this.do(() => {
        this.S.x = -0.1;
        this.out = null;
        heap().toss(what, this.x, 46, this.hand * 95, 60, given ? null : undefined);
      });
      return [plays, holds, drops, this.wait(0.6, 'happy', [this.hand * 3, 2]), this.plain()];
    }

    // After something that is flying, and back with it in its mouth. thing: one that lies or flies about the bar.
    fetches(thing) {
      const home = budget.piggy.x ?? this.x;
      const watches = {
        d: 2.6,
        on: () => (this.face = 'star'),
        f: (u) => {
          const dx = thing.x - this.x;
          this.lookAt = [clamp(dx / 18, -3.8, 3.8), clamp(-(thing.y - 20) / 14, -4, 3)];
          this.pose.sq = -0.12 + Math.sin(this.t * 24) * 0.02;
          this.pose.roll = Math.sin(this.t * 24) * 2.500;
          this.head = Math.sign(dx) * 0.8;
          if ((!thing.awake || u >= 1) && this.act.t > 0.25) {
            this.act.t = this.act.act.d;
            this.rest();
          }
        },
      };
      const [near, far] = this.range || [21, 320];
      const gets = this.do(() => {
        if (thing.gone || thing.held) return this.next(this.wait(0.6, 'plead'), this.plain());
        const dir = Math.sign(thing.x - this.x) || 1;
        const to = clamp(thing.x - dir * 15, near, far);
        const grabs = this.act_(0.26, 'star', (u) => {
          this.pose.nod = 6 * Math.sin(Math.PI * u);
          this.pose.sq = -0.13 * Math.sin(Math.PI * u);
          this.lookAt = [dir * 3, 4];
          this.head = dir * 0.7;
        });
        const has = this.do(() => {
          if (thing.gone || thing.held) return;
          heap().take(thing);
          this.out = [thing.name, heap().what];
          this.next(...this.carries(home, thing.name), this.do(() => {
            this.S.x = -0.12;
            this.out = null;
            const put = heap().toss(thing.name, this.x + this.hand * 16, 16, this.hand * 70, 70, null);
            this.lookAt = [this.hand * 3, 3];
            put.shy = true;
          }), this.wait(0.35, 'happy'), ...this.wiggle(0.6), this.do(() => this.heart(0)), this.plain());
        });
        this.next(...this.go(to), grabs, has);
      });
      return [watches, gets];
    }

    // Cut short with something of the heap out of it, it lets that fall, unless its pile has gone meanwhile.
    lets() {
      super.lets();
      const [what, of] = this.out || [];
      this.out = null;
      if (what && heap().what === of) heap().toss(what, this.x + this.hand * 16, 16, this.hand * 70, 70, null);
    }

    carries(to, what) {
      return this.go(to).map((act) => {
        const { f } = act;
        return { ...act, f: (u) => {
          f?.(u);
          const dir = this.going || Math.sign(to - this.x);
          if (u < 1) this.pose.item = [what, dir * 22, -7.5, dir * -8, 0.95];
        } };
      });
    }

    // Kicked off, and run after.
    kicksOff(what) {
      const { hand } = this;
      let thing;
      const kick = this.act_(0.34, 'star', (u) => {
        const a = Math.sin(Math.PI * u);
        this.pose.legs = [[0, 0], [0, 0], [0, 0], [0, 0]];
        this.pose.legs[hand > 0 ? 1 : 0] = [hand * 9 * a, -4 * a, -hand * 44 * a];
        this.pose.roll = -hand * 7 * a;
        if (thing || u < 0.4) return;
        thing = heap().toss(what, this.x + hand * 24, 6, -hand * 0 + hand * 205, 250);
      }, () => (thing = null));
      return [this.wait(0.25, 'open', [hand * 3, 3]), kick, this.do(() => this.next(...this.fetches(thing)))];
    }

    // It meant to roll it, not to be rolled.
    tangles() {
      const winds = this.act_(1.15, 'happy', (u) => {
        this.pose.yaw = smooth(u) * TAU * 3 * this.hand;
        this.pose.strands = 6.5 * u;
        this.pose.item = ['yarn', Math.sin(u * TAU * 3) * 24, 0, u * 900, 1 - 0.6 * u];
        this.up = 2.500 * Math.abs(Math.sin(u * TAU * 3));
        if (u > 0.6) this.face = 'wow';
        if (u >= 1) this.up = 0;
      });
      const falls = this.act_(0.3, 'wow', (u) => {
        this.pose.strands = 6.5;
        this.pose.spin = this.hand * 90 * u * u;
        this.up = -2 * u;
        if (u >= 1) (this.up = 0), (this.S.x = -0.2), this.thuds(6);
      });
      const stuck = this.act_(1.3, 'squint', (u) => {
        const wild = u > 0.3 ? 1 : 0.2;
        this.pose.strands = 6.5;
        this.pose.spin = this.hand * (90 + Math.sin(u * 40) * 7 * wild);
        this.up = -2;
        this.pose.sq = Math.sin(u * 33) * 0.05 * wild;
        this.pose.tuck = 0.8;
        if (u >= 1) this.up = 0;
      });
      const free = { ...this.act_(0.42, 'wow', (u) => {
        this.pose.spin = this.hand * 90 * (1 - smooth(u));
        this.h = 26 * Math.sin(Math.PI * u);
        if (u >= 1) (this.h = 0), this.land(14), this.thuds(14);
      }, () => {
        for (let i = 0; i < 12; i++) this.bit(line('M-6 2Q-3-5 0 0T6-2', 1.900, i % 2 ? '#c9a5ff' : '#8a5bd6'), { x: (i - 6) * 2, y: -20, vx: (i - 5.500) * 24, vy: -190 - ((i * 41) % 90), g: 520, life: 0.9, vr: (i - 6) * 70 });
      }), raw: true };
      return [winds, falls, stuck, free, ...this.shakeOff(), this.wait(0.5, 'blep'), this.plain()];
    }

    // ---- a thing put to it

    gets(what) {
      this.hand ||= 1;
      if (what in FOOD) return [...this.feast(what, FOOD[what]), this.wait(0.6, 'bliss'), ...(what === 'beans' ? [this.jitters(1.4, 1.2)] : []), this.plain()];
      if (what in DRINKS) return [...this.sips(what), ...(DRINKS[what] ? [this.jitters(0.8 + 0.5 * DRINKS[what] + 0.4 * this.buzzing, Math.min(1.5, 0.7 + this.buzzing * 0.25))] : this.burp()), this.wait(0.3, 'open', [0, 0]), this.plain()];
      if (what in WORN) {
        return [this.do(() => {
          this.puts(WORN[what]);
          this.S.x = -0.12;
          this.sparkle(-14, -40);
          this.sparkle(14, -42);
        }), this.wait(0.3, 'wow', [0, -3]), this.wait(0.05, 'happy', [0, 0]), ...this.wiggle(0.6), this.plain()];
      }
      const at = () => budget.piggy.x ?? this.x;
      const [near, far] = this.range || [21, 320];
      return {
        lipstick: () => this.paintsLips(),
        jar: () => this.spa(),
        perfume: () => this.scents(),
        mirror: () => this.admires(),
        polish: () => [this.do(() => {
          this.varnish(true);
          this.sparkle(-10, -6);
          this.sparkle(10, -6);
        }), this.wait(0.3, 'wow', [0, 4]), ...this.tap(), this.plain()],
        parcel: () => this.drives(),
        controller: () => [this.lies(), this.games(1.8), this.plain()],
        tele: () => [this.lies(), this.corns(3), this.plain()],
        clapper: () => this.dance(),
        trunk: () => this.packs(2),
        trolley: () => this.packs(2),
        map: () => this.reads(),
        camera: () => this.snaps(),
        passport: () => [...this.snaps()],
        ticket: () => this.stamps(),
        car: () => this.motors([this.x > (near + far) / 2 ? near + 18 : far - 18, at()]),
        bus: () => this.motors([this.x > (near + far) / 2 ? near + 18 : far - 18, at()], { speed: 120 }),
        signal: () => this.waits(),
        ball: () => this.heads(3, true),
        yarn: () => this.tangles(),
        mouse: () => [this.wait(0.12, 'wow'), ...this.leap(0, 34), this.wait(0.4, 'worry', [this.hand * 3, 3]), this.wait(0.5, 'blep', [0, 0]), this.plain()],
      }[what]();
    }

    // ---- as a heap comes, by how high it is

    revel(what, much) {
      this.kissed = false;
      const { hand } = this;
      const [near, far] = this.range || [21, 320];
      const home = budget.piggy.x ?? this.x;
      const ways = {
        coffee: [
          () => [...this.sips(), this.jitters(1.5, 0.8), this.wait(0.7, 'open', [0, 0]), this.jitters(0.45, 1), this.wait(0.3, 'worry')],
          () => [...this.sips(), ...this.sips('mug', 0.95), this.creeps(hand * -34, 0.9), this.creeps(hand * 34, 0.8, 1.2), this.wait(0.6, 'open', [0, 0]), this.jitters(0.5, 1.3), this.wait(0.3, 'worry')],
          () => [...this.sips('tocup', 0.9), ...this.sips('mug', 0.75), ...this.sips('mugs', 0.7), this.jitters(0.6, 1.5, 'star'), ...this.zooms(), this.jitters(0.7, 1.5, 'dizzy'), ...this.hiccup(), this.wait(0.5, 'dizzy')],
        ],
        entertainment: [
          () => [this.lies(), this.corns(4)],
          () => [this.lies(), this.games(2.3), this.lounges(0.8, 'star', (u) => (this.pose.sq = 0.06 * Math.sin(u * TAU * 2)), () => this.confetti()), this.corns(2)],
          () => [this.do(() => this.puts({ specs: 'threed' })), this.wait(0.35, 'happy'), this.lies(), this.corns(4), this.lounges(0.7, 'wow', (u) => (this.pose.shake = Math.sin(u * 60) * (1 - u))), this.lounges(0.8, 'giggle', (u) => (this.pose.sq = Math.sin(u * TAU * 5) * 0.05)), this.corns(3)],
        ],
        travel: [() => this.packs(1), () => [...this.packs(3), ...this.reads()], () => this.packs(3, true)],
        transport: [
          () => this.motors([home > (near + far) / 2 ? near + 16 : far - 16, home]),
          () => [this.do(() => this.puts({ hat: 'cone' })), this.wait(0.35, 'happy', [0, -3]), ...this.motors([far - 16, near + 16, home], { speed: 235 })],
          () => this.motors([far - 16, near + 16, home - 4], { speed: 285, crash: true }),
        ],
        pets: [() => this.heads(4), () => this.kicksOff('ball'), () => [...this.tangles(), ...this.heads(3)]],
        eating: [() => this.feast('burger'), () => this.feast('pizza'), () => this.dives()],
        beauty: [() => this.paintsLips(), () => this.scents(), () => this.spa()],
        shopping: [() => this.tries(), () => this.drives(), () => this.stuck()],
      }[what];
      // Eating goes on, one meal after another, and a gloss comes before the scent. Of the rest each heap has its own.
      if (what === 'eating' && much < 3) return ways.slice(0, much).flatMap((acts) => acts());
      if (what === 'eating' || what === 'shopping') return ways[much - 1]();
      if (what === 'beauty') return [...(much === 2 ? ways[0]() : []), ...ways[much - 1]()];
      return [...ways[much - 1](), this.plain()];
    }

    // Now and then, for its own amusement: as today, and with what lies about.
    idle(dt) {
      const look = () => [this.wait(0.8, null, [-3.5, 1]), this.wait(0.7, null, [3.5, 1]), this.plain()];
      const ways = {
        eating: [() => this.feast('chips', 2), look, () => this.sniff(this.hand)],
        beauty: this.wears.hat === 'towel' ? [() => this.sigh()] : [() => this.admires(), look],
        shopping: [look, () => this.sniff(-this.hand), () => this.wiggle(0.6)],
        coffee: [() => [this.jitters(0.5, 1), this.wait(0.5, 'open', [0, 0]), this.plain()], () => [this.jitters(0.35, 0.8), this.wait(0.25), this.jitters(0.35, 0.8), this.plain()]],
        entertainment: [() => [this.corns(2)], () => [this.lounges(1.2, 'yawn', (u) => (this.pose.sq = 0.08 * swell(u, 0.4)))], () => [this.lounges(1.6, 'open', () => (this.lookAt = [this.side * 3, -1]))]],
        travel: [() => this.sniff(this.hand), () => this.reads()],
        transport: [() => this.sniff(this.hand), () => this.wiggle(0.6)],
        pets: [() => this.sniff(-this.hand), () => this.wiggle(0.6), () => this.heads(2)],
      }[this.heap];
      if (!ways || this.bony) return super.idle(dt);
      this.fidget -= dt;
      if (this.fidget > 0) return;
      this.fidget = 5 + Math.random() * 5;
      this.then(...ways[Math.floor(Math.random() * ways.length)]());
      this.idling = true;
    }

    // ---- thrown among them

    thrown(vx, vy, how) {
      const [act] = super.thrown(vx, vy, {
        ...how,
        hit: (fell) => {
          how.hit?.(fell);
          const [x, y] = heap().where(this);
          if (fell > 10 && Math.abs(y) < 30) heap().blast(x, clamp(170 + fell * 2.3, 190, 540), 0);
        },
        then: (hard) => [this.do(() => {
          const what = heap().prize();
          if (what && !this.wears.hat) this.puts(WORN[what]);
        }), ...how.then(hard)],
      });
      const { f } = act;
      let was = null;
      act.f = (u) => {
        f(u);
        const at = heap().where(this);
        if (was) heap().struck(at, was, this);
        was = [...at, this.t];
      };
      return [act];
    }

    // ---- the new week

    // From one end of the bar to the other, and all of it with it. fills: as it sets off.
    sweeps(fills) {
      const [near] = this.range || [21];
      const width = heap().width;
      const end = width - 21;
      let made;
      let x0;
      let trod = 0;
      const takes = this.act_(0.32, 'star', (u) => {
        this.pose.broom = { dir: 1, up: 24 * (1 - overshoot(u)), tilt: -30 * (1 - u) };
        this.raise(1, 10, -9, 60);
        this.head = 0.8 * u;
      }, () => (this.hand = 1));
      const pushes = { ...this.act_(1.15, 'cross', (u) => {
        const v = u < 0.2 ? 0.5 * u * u / 0.2 / 0.9 : (u - 0.1) / 0.9;
        this.x = mix(x0, end, v);
        made = this.x - x0;
        const beat = Math.floor(this.stride(made, 'run', 1, swell(u, 0.08)));
        if (beat !== trod) (trod = beat), this.treads(true);
        this.pose.legs[1] = [10, -9, -60];
        this.pose.broom = { dir: 1, tilt: Math.sin(made / 11) * 7 };
        this.pose.roll = 9 * swell(u, 0.12);
        heap().push(this.x + 34);
        if (this.bits.length < 40 && Math.random() < 0.4) this.bit(BITS.puff, { x: 30, y: -3, vx: 40, vy: -40, g: 60, life: 0.45, s0: 0.6, s1: 1.9 });
        if (u < 1) return;
        this.up = 0;
        heap().off();
        this.S.x = -0.15;
      }, () => {
        x0 = this.x;
        trod = 0;
        fills?.();
      }), raw: true };
      const over = this.act_(0.5, 'wow', (u) => {
        this.pose.broom = { dir: 1, tilt: 8 * Math.sin(u * 12) * (1 - u) };
        this.raise(1, 10, -9, 60);
        this.lookAt = [3.5, 3];
        this.head = 0.7;
      });
      // The broom twirled, and set down with a stamp.
      const twirls = this.act_(0.6, 'happy', (u) => {
        this.pose.broom = { dir: 1, up: 16 * Math.sin(Math.PI * u), tilt: 360 * smooth(u) };
        this.raise(1, 11, -14 - 5 * Math.sin(Math.PI * u), 110);
        this.lookAt = [2, -3];
      }, () => heap().shine());
      const pleased = this.do(() => {
        this.thuds(6);
        this.S.x = -0.12;
        this.burst(BITS.sparkle, 5, 60, { y: -32, life: 0.55 });
      });
      return [
        this.do(() => (this.hurry = true)),
        ...(this.x > near + 2 ? [this.do(() => this.next(...this.go(near)))] : []),
        this.do(() => (this.hurry = false)),
        takes, pushes, over, twirls, pleased, this.wait(0.7, 'bliss', [0, 0]), this.plain(),
      ];
    }
  };
}
