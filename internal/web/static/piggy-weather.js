'use strict';
// The piggy in the weather: what it wears for it, and what it does in it. The weather itself is in weather.js, which
// tells it where the puddle, the leaves, the ball and the cloud are.
{
  const { line, oval, shape, BITS } = PiggyArt;
  const { clamp, smooth, set } = Piggy;
  const TAU = Math.PI * 2;
  const num = (value) => (Math.abs(value) < 0.005 ? '0' : value.toFixed(2));
  const swell = (u, edge = 0.15) => smooth(clamp(Math.min(u, 1 - u) / edge, 0, 1));

  // ---- clothes

  const { HATS, SPECS, OUTFITS } = PiggyClothes;
  const tile = (w, h, colour, art) => ({ w, h, art: `<rect width="${w}" height="${h}" fill="${colour}"/>${art}` });
  const jumper = (cloth, rim, wide) => ({ cloth, cut: 'neck', rim, wide });

  const WOOL = '#2fae9b';
  const wool = tile(10, 8, '#f7efdb',
    line('M0 2 2.500 5 5 2 7.500 5 10 2', 1.5, '#dccba0') + line('M0 6 2.500 9 5 6 7.500 9 10 6M0-2 2.500 1 5-2 7.500 1 10-2', 1.5, '#e9ddbd'));
  // A scarf's end, with its fringe.
  const ends = `<path d="M3.500-5.500 11-4.700 12 1.700 4.800 2.600Z" fill="${WOOL}"/>${line('M4.700-1.500 11.300-2.500', 1.7, '#f4fffb')}${line('M5.600 2.600 5.800 4M8.200 2.300 8.400 3.700M10.800 2 11 3.400', 1.1, WOOL)}`;
  // The whole scarf, for one with no body to wear a jumper on.
  const ring = `${line('M-13.500-6.500Q0 3.500 13.500-6.500', 6.4, WOOL)}${line('M-9-6.300-10.500-1.800M-3.200-4-4-.3M3.200-4 4-.3M9-6.300 10.500-1.800', 1.2, '#f4fffb', 'opacity=".75"')}<g transform="translate(-1 1)">${ends}</g>`;
  // One that the wind has hold of.
  const flying = `<path d="M4-7C11-15 18-6 25-12 29-15.500 33-11 38-14.500L39.500-7.500C34-4 30-8 26-5 19 0 13-7 8 .5Z" fill="#e59a3c"/>
    ${line('M15.500-10.800 15.200-4M27.500-13 28.500-6', 2, '#c2503f')}${line('M38-13.500 41-15M38.800-11 42-12M39.300-8.500 42.300-9', 1.1, '#e59a3c')}`;

  HATS.souwester = `
    <path d="M-25 9.500C-24-1-15-5.500 0-5.500S24-1 25 9.500C17 3.500 9 2.200 0 2.200S-17 3.500-25 9.500Z" fill="#d9960f"/>
    <path d="M-13-1C-14-11-8-15.500 0-15.500S14-11 13-1Q0-4.500-13-1Z" fill="#ffd93b"/>
    <path d="M-25 9.500C-24-1-15-5.500 0-5.500S24-1 25 9.500C17 1 9-.4 0-.4S-17 1-25 9.500Z" fill="#ffe262"/>
    ${line('M0-15.300V-5.500M-7-13.500Q-8.500-9-8-4.800M7-13.500Q8.500-9 8-4.800', 0.9, '#d99a12', 'opacity=".75"')}${line('M-10-7Q-9.500-11-6-13', 1.6, '#fff', 'opacity=".8"')}${line('M-20 2.500Q-14-3-5-3.600', 1.1, '#fff', 'opacity=".7"')}`;
  // Pulled well down, so that its bobble stays under the words above it.
  HATS.woolly = `<g transform="translate(0 2.500) scale(1 .8)">${HATS.bobble}</g>`;
  const pane = (x) => `<g transform="translate(${x} 0)"><path d="M-7.200-4.600Q0-6 7.200-4.600L7 .5Q6.500 5.500 0 5.500T-7 .5Z" fill="#17101f"/>${line('M-4.500-2.500-1.800 2.700M-1.500-3 .3.5', 1.5, '#9db4ff', 'opacity=".75"')}</g>`;
  SPECS.sun = `${line('M-19-3.500H19', 1.6, '#17101f')}${pane(-8.7)}${pane(8.7)}`;

  Object.assign(OUTFITS, {
    'w-snow': { hat: 'woolly', wrap: jumper(wool, WOOL, 6.2), sleeves: '#f7efdb', neck: ends, boots: '#7a4a36' },
    'w-bones': { hat: 'woolly', neck: ring },
    'w-rain': {
      hat: 'souwester', sleeves: '#ffd93b', boots: '#e8364f', neck: `${oval(0, 1.500, 1.300, 1.300, '#b97a08')}`,
      wrap: jumper(tile(60, 60, '#ffd93b', ''), '#e6a817', 3),
    },
    'w-sun': { hat: 'straw', specs: 'sun', wrap: OUTFITS.summer.wrap, sleeves: OUTFITS.summer.sleeves },
    // Fog is a case for the one it already is when it follows the money.
    'w-fog': OUTFITS.sleuth,
    'w-leaves': { hat: 'beret', wrap: { cut: 'neck', rim: '#e59a3c', wide: 6 }, neck: flying },
  });

  // It stays dressed for the weather wherever it goes. A feast's outfit goes first, then the night's, then the
  // weather, before what a page or the season would put on.
  const usual = PiggyClothes.outfitFor;
  PiggyClothes.outfitFor = (day, place) => {
    const kind = budget.air?.kind;
    if (!kind) return usual(day, place);
    // Bones cannot wear what a feast would have them in, so in snow theirs stays.
    if (budget.piggy.pet.bony) return kind === 'snow' ? 'w-bones' : 'bare';
    if (PiggyClothes.isLate(day)) return usual(day, place);
    const feast = PiggyClothes.feastOn(day);
    if (feast) return feast;
    const worn = `w-${budget.sky.outfit}`;
    if (!OUTFITS[worn]) return usual(day, place);
    if (place !== 'sheet') return worn;
    // On a sheet it reads, in its weather clothes.
    const reads = `${worn} reader`;
    OUTFITS[reads] ||= { ...OUTFITS[worn], specs: OUTFITS.reader.specs };
    return reads;
  };

  // Beech, oak and maple, here and in weather.js.
  const SHAPES = [
    'M0-7C4.500-4 4.500 2.500 0 6-4.500 2.500-4.500-4 0-7Z',
    'M0-7.500C2-7.500 2.300-5.500 1.800-4.600 4-5 4.600-2.600 3-1.700 5.200-1 4.600 1.700 2.600 1.700 3.600 3.500 1.500 5 0 5.500-1.500 5-3.600 3.500-2.600 1.700-4.600 1.700-5.200-1-3-1.700-4.600-2.600-4-5-1.800-4.600-2.300-5.500-2-7.500 0-7.500Z',
    'M0-8 1.700-4.600 4-5.700 3.600-2.700 7.200-2.900 4.900.2 6 1.700 1.700 2.600 0 5.500-1.700 2.600-6 1.700-4.900.2-7.200-2.900-3.600-2.700-4-5.700-1.700-4.600Z',
  ];
  const TONES = [['#ffc545', '#c98a1a'], ['#f08a3a', '#b0531a'], ['#d8452f', '#8f2418'], ['#ffe08a', '#cf9f3a'], ['#b5703a', '#74431d']];
  const VEINS = 'M0-4.500V8.500M0 1 2.200-1.200M0 1-2.200-1.200M0-1.800 1.600-3.400M0-1.800-1.600-3.400';
  window.LEAF = { SHAPES, TONES, VEINS };
  const leafArt = (x, y, turn, size, kind, tone) =>
    `<g transform="translate(${x} ${y}) rotate(${turn}) scale(${size})">${shape(SHAPES[kind], TONES[tone][0])}${line(VEINS, 0.9, TONES[tone][1])}</g>`;

  // What has come down on it, by how much of it there is, 0 to 1: on its hat, its back and its snout.
  const LOADS = {
    snow: {
      head: (t, hat) => {
        const deep = 0.6 + t * 2.2;
        const white = (d) => shape(d, '#fff', 'stroke="#c3d2f4" stroke-width=".5"');
        if (hat.woolly) {
          const side = (s) => `<g transform="scale(${s} 1)">${white(`M-14.500-1.500Q-14.500-7-6.500-9.200L-5.800-${9.6 + deep * 0.7}Q-15.500-${8 + deep}-15.800-2.500Q-15.300-.6-14.500-1.500Z`)}</g>`;
          return side(1) + side(-1) + white(`M-4.700-10.500Q-5-${13.6 + deep} 0-${13.6 + deep}T4.700-10.500Q2.500-12.300 0-11.900T-4.700-10.500Z`);
        }
        const { x, y, w } = hat;
        return white(`M${x - w} ${y + 3}Q${x - w * 0.8} ${y - deep} ${x} ${y - deep}T${x + w} ${y + 3}Q${x} ${y + 0.6} ${x - w} ${y + 3}Z`);
      },
      back: (t) => [-1, 1].map((s) => `<g transform="scale(${s} 1)">${shape(`M-21.800-23Q-23.200-33-12.500-38.500L-12.500-${38.8 + t * 1.500}Q-${24 + t * 3.500}-${34 + t * 2}-${22.6 + t * 1.8}-23Q-22.400-21.500-21.800-23Z`, '#fff', 'stroke="#c3d2f4" stroke-width=".5"')}</g>`).join(''),
      nose: (t) => shape(`M-7.200-2.600Q-7-${5.2 + t * 2} 0-${5.4 + t * 2.4}T7.200-2.600Q4-4.700 0-4.500T-7.200-2.600Z`, '#fff', 'stroke="#c3d2f4" stroke-width=".5"'),
    },
    leaves: {
      head: (t, { x, y }) => leafArt(x - 4, y + 1.500, 72, 0.8, 2, 0) + (t > 0.45 ? leafArt(x + 6, y + 2, 118, 0.75, 1, 2) : '') + (t > 0.8 ? leafArt(x + 1, y - 0.5, 95, 0.7, 0, 3) : ''),
      back: (t) => (t > 0.3 ? leafArt(-20, -31, 40, 0.8, 1, 1) : '') + (t > 0.65 ? leafArt(21, -29, -48, 0.8, 2, 3) : ''),
      nose: (t) => (t > 0.5 ? leafArt(1, -5.300, 82, 0.62, 0, 2) : ''),
    },
  };

  const FLAKE = ['', 'rotate(60)', 'rotate(120)'].map((turn) => `<g transform="${turn}">${line('M0-5V5M-1.700-4 0-2.500 1.700-4M-1.700 4 0 2.500 1.700 4', 1.05, '#fff')}</g>`).join('');
  const SNOW = `${oval(0, 0, 1.8, 1.7, '#fff')}`;
  const WET = shape('M0-3Q2.600.6 0 2.400-2.600.6 0-3z', '#d8ecff');

  // ---- what it does

  const Before = Piggy;
  class WeatherPiggy extends Before {
    constructor(box) {
      super(box);
      // The places on it where things come to lie, in both its drawings: the flesh and the bones.
      this.laid = [this.parts, this.bones.own.parts].map((parts) => {
        const add = (put) => {
          const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
          put(g);
          return g;
        };
        return { parts, back: add((g) => parts.ear[0].before(g)), head: add((g) => parts.hat[0].after(g)), nose: add((g) => parts.snout[0].append(g)) };
      });
      Object.assign(this, { load: 0, laden: '', gust: 1 });
    }

    // What lies on it goes with it.
    paintLoad() {
      if (!this.laid) return;
      const kind = LOADS[budget.air?.kind];
      const much = kind ? Math.ceil(this.load * 8) / 8 : 0;
      const now = `${budget.air?.kind} ${much} ${this.outfit}`;
      for (const { parts, back, head, nose } of this.laid) {
        if (now !== this.laden) {
          const hat = { woolly: this.wears.hat === 'woolly', x: 0, y: -5, w: 9 };
          if (much && !hat.woolly && parts.hat[0].firstChild && parts.hat[0].style.display !== 'none') {
            const b = parts.hat[0].getBBox();
            Object.assign(hat, { x: b.x + b.width / 2, y: b.y + 1, w: Math.min(9, b.width * 0.3) });
          }
          back.innerHTML = much ? kind.back(much) : '';
          head.innerHTML = much ? kind.head(much, hat) : '';
          nose.innerHTML = much ? kind.nose(much) : '';
        }
        if (!much) continue;
        set(head, 'transform', this.brow(this.T.x));
        set(back, 'transform', `translate(0 ${num(this.crest)}) scale(${num(this.wide / 22)} 1)`);
        // From the side there is no telling where its back is under all that.
        const side = Math.abs(this.V.x) > 0.35;
        for (const el of [back, nose]) el.style.display = side ? 'none' : '';
      }
      this.laden = now;
    }

    // Off it all comes, and onto what it stands on.
    shed() {
      if (!(this.load > 0.12)) return;
      const much = this.load;
      this.load = 0;
      budget.sky?.shed(this.x, much);
    }

    shakeOff() {
      return [this.do(() => this.shed()), ...super.shakeOff()];
    }

    poke(dx, y) {
      super.poke(dx, y);
      this.shed();
    }

    // In deep snow it wades.
    go(to, pace = 0) {
      const deep = budget.sky?.deep || 0;
      return super.go(to, deep > 9 && Math.abs(to - this.x) > 30 ? Math.min(pace || 999, 150 - deep * 3.4) : pace);
    }

    // The scarf flies the way the wind goes.
    blown(way) {
      this.gust = way;
      this.flutters();
    }
    flutters() {
      if (this.wears.neck === flying) this.parts.neck[0].innerHTML = `<g transform="scale(${this.gust || 1} 1)">${flying}</g>`;
    }

    // Boots are its own hooves in another colour; and bones are dressed too, in a hat and a scarf.
    wear(name) {
      if (name === 'w-bones' && this.bony) {
        if (this.outfit === name) return;
        const { own } = this.bones;
        for (const part of [this.parts, own.parts]) {
          part.hat[0].innerHTML = HATS.woolly;
          part.neck[0].innerHTML = ring;
        }
        Object.assign(this, { outfit: name, wears: OUTFITS[name], hatH: 0, hatV: 0, lost: false });
        return this.wake();
      }
      const was = this.outfit;
      if (this.bones && was === 'w-bones') for (const part of ['hat', 'neck']) this.bones.own.parts[part][0].innerHTML = '';
      super.wear(name);
      this.flutters();
      const { boots } = this.wears;
      for (const leg of ['fl', 'fr', 'hl', 'hr']) {
        const [skin, hoof] = this.parts[leg][0].children;
        for (const el of [skin, hoof]) {
          el.dataset.was ||= el.getAttribute('fill');
          set(el, 'fill', boots || el.dataset.was);
        }
      }
    }

    paint() {
      super.paint();
      this.paintLoad();
      budget.sky?.felt(this);
    }

    // What the wind has hold of: its ears and its scarf.
    springs() {
      const all = super.springs();
      const wind = (this.wind || 0) * (this.gust || 1);
      all[5][1] = clamp(all[5][1] + wind * 17, -24, 24);
      all[7][1] += wind * 30;
      return all;
    }

    // Of its own accord, more often than not it is about the weather.
    idle(dt) {
      const ways = this.roomy && this.fidget - dt <= 0 && Math.random() < 0.65 && this.inWeather();
      if (!ways) return super.idle(dt);
      this.fidget = 5 + Math.random() * 5;
      this.then(...ways);
      this.idling = true;
    }

    inWeather() {
      const { kind: weather, night } = budget.sky || {};
      if (!weather) return null;
      // Now and then it has had enough of what lies on it.
      if (this.load > 0.55 && Math.random() < 0.6) return [this.wait(0.6, 'open', [0, -4]), ...this.shakeOff()];
      if (weather === 'snow') return this.bony ? this.chatter() : Math.random() < 0.5 ? this.shiver() : this.catchFlake();
      if (this.bony || this.starved) return null;
      if (budget.sky.windy) return this.holdHat(1.4);
      if (weather === 'rain' || weather === 'thunder') return this.drip();
      if (weather === 'fog') return this.peer(true);
      if (weather === 'sun' && night) return [this.wait(1.6, 'open', [2.5, -4]), this.plain()];
      if (weather === 'sun') return this.bask(2.8);
      if (weather === 'leaves') return this.holdHat(1.4);
      return [this.wait(1.4, 'open', [2.5, -3]), this.plain()];
    }

    breath(side = 1) {
      this.bit(BITS.steam, { x: side * 7, y: -15, vx: side * 17, vy: -9, life: 1.1, s0: 0.3, s1: 1.7 });
    }

    // Knees together, ears down, teeth going, and its breath to be seen.
    shiver(d = 1.5) {
      let out = 0;
      const f = (u) => {
        const a = swell(u, 0.14);
        const quick = Math.sin(u * d * 88);
        Object.assign(this.pose, {
          shake: quick * 0.85 * a, sq: -0.075 * a + quick * 0.006, ears: 24 * a, nod: 1.2 * a,
          legs: [[2.600 * a, 0, -5 * a], [-2.600 * a, 0, 5 * a], [2.600 * a, 0], [-2.600 * a, 0]],
        });
        for (; out < 2 && u > 0.2 + out * 0.42; out++) this.breath(out % 2 ? -1 : 1);
      };
      return [this.act_(d, this.starved ? 'worry' : 'chew', f, () => (out = 0)), this.plain()];
    }

    // One flake comes down in no hurry, and is met with its tongue.
    catchFlake() {
      const side = this.x > 170 ? -1 : 1;
      const d = 2.5;
      let x0;
      const way = (age) => {
        const u = clamp(age / d, 0, 1);
        const left = 1 - smooth(u);
        return [x0 + side * (62 * left * (1 - u * 0.4) + Math.sin(u * 11) * 9 * left), -54 + 44 * u * u];
      };
      const waits = this.act_(d, null, (u) => {
        const [x, y] = way(u * d);
        this.lookAt = [clamp((x - this.x) / 9, -3.5, 3.5), clamp((y + 24) / 8, -4, 1.5)];
        this.pose.cross = smooth(clamp((u - 0.8) / 0.15, 0, 1));
        this.pose.roll = side * 5 * swell(u, 0.3);
        this.pose.nod = -2.600 * smooth(clamp(u * 1.6, 0, 1));
        this.face = u > 0.62 ? 'blep' : u > 0.12 ? 'wow' : 'open';
      }, () => {
        x0 = this.x;
        this.bit(FLAKE, { path: way, life: d, hold: true, vr: 60, turn: (age) => age * 70, s0: 1.15, s1: 1.15 });
      });
      const cold = this.do(() => {
        this.S.x = -0.1;
        this.sparkle(-6, -10);
        this.sparkle(6, -10);
      });
      return [waits, cold, this.wait(0.45, 'blep', [0, 2]), ...this.shiver(0.7), this.wait(0.7, 'happy'), this.plain()];
    }

    // Covered by what was swept over it, it shakes that off.
    powdered(art = SNOW) {
      const throws = this.do(() => {
        for (let i = 0; i < 16; i++) {
          const a = -Math.PI * (0.08 + (0.84 * i) / 15);
          this.bit(art, { x: Math.cos(a) * 17, y: -24 + Math.sin(a) * 15, vx: Math.cos(a) * (50 + (i % 4) * 20), vy: Math.sin(a) * 45 - 10, g: 420, life: 0.6, s0: 1, s1: 0.5 });
        }
      });
      return [this.wait(0.35, 'squint'), throws, ...this.shakeOff(), this.wait(0.5, 'giggle'), this.plain()];
    }

    // Down with both feet into the puddle, and because it was so good, again.
    splash(at, times = 2) {
      const go = this.do(() => {
        const dir = Math.sign(at - this.x) || 1;
        const from = Math.abs(at - this.x) > 46 ? at - dir * 40 : this.x;
        const again = Array.from({ length: times }, (_, i) => [this.wait(0.12, 'happy'), ...this.leap(0, i % 2 ? 10 : 17)]).flat();
        this.next(...this.go(from), this.wait(0.22, 'star', [dir * 3, 3]), ...this.leap(at - from, 22), ...again, this.wait(0.3, 'happy', [0, 0]), ...this.wiggle(0.6), this.plain());
      });
      return [go];
    }

    // A drop from the brim of its hat, on its nose.
    drip() {
      const falls = this.act_(0.5, null, (u) => {
        this.lookAt = [0, 4 * u];
        this.pose.cross = u;
      }, () => this.bit(WET, { x: 1, y: -36, vy: 0, g: 170, life: 0.46, hold: true }));
      const hit = this.do(() => {
        this.N.x = -0.2;
        this.S.x = -0.06;
        for (const side of [-1, 1]) this.bit(WET, { x: side * 3, y: -18, vx: side * 34, vy: -46, g: 420, life: 0.4, s0: 0.6, s1: 0.4 });
      });
      return [falls, hit, this.wait(0.3, 'squint'), this.wait(0.6, 'blep', [0, 0]), this.plain()];
    }

    // Sat back on its haunches, with its face to the sun.
    bask(d = 3.6) {
      let shone = 0;
      const { kind: weather, night } = budget.sky || {};
      const side = weather === 'sun' ? 1 : 0;
      const f = (u) => {
        const a = swell(u, 0.12);
        const slow = Math.sin(u * d * 2.1);
        Object.assign(this.pose, {
          sq: (-0.085 + 0.02 * slow) * a, roll: side * (9 + slow * 1.6) * a, nod: -3.4 * a, sway: slow * 0.8 * a,
          legs: [[-3 * a, -1.5 * a, 16 * a], [3 * a, -1.5 * a, -16 * a], [-6 * a, 0, -24 * a], [6 * a, 0, 24 * a]],
        });
        this.head = side * 0.45 * a;
        for (; shone < 2 && u > 0.25 + shone * 0.4; shone++) this.bit(BITS.gleam, { x: shone ? 14 : -4, y: -27, life: 0.6, vr: 170, s0: 1.6, s1: 0.1, pop: true });
      };
      return [this.act_(d, 'bliss', f, () => (shone = 0)), this.wait(0.3, 'happy'), this.plain()];
    }

    // To the ball, and off with it.
    kickBall() {
      return [this.do(() => {
        const ball = budget.sky.ball();
        if (!ball || Math.abs(ball - this.x) > 400) return;
        const dir = ball > this.x ? 1 : -1;
        const swing = this.act_(0.32, 'star', (u) => {
          const a = Math.sin(Math.PI * u);
          this.pose.legs = [[dir < 0 ? -8 * a : 0, -3 * a, dir < 0 ? 40 * a : 0], [dir > 0 ? 8 * a : 0, -3 * a, dir > 0 ? -40 * a : 0], [0, 0], [0, 0]];
          this.pose.roll = -dir * 5 * a;
        });
        this.next(...this.go(ball - dir * 27), swing, this.do(() => budget.sky.kick(dir)), this.wait(0.9, 'happy', [dir * 3, 1]), this.plain());
      })];
    }

    // Its eyes go with a cloud, the whole way across.
    watchCloud(d = 7.2) {
      let loved = 0;
      const f = (u) => {
        const cloud = budget.sky.cloud();
        if (!cloud) return;
        const dx = cloud[0] - this.x;
        this.lookAt = [clamp(dx / 16, -3.5, 3.5), dx > 130 || dx < -130 ? -1.5 : -3.6];
        this.head = clamp(dx / 90, -0.8, 0.8);
        this.pose.nod = -2 * swell(u, 0.1);
        this.pose.roll = clamp(dx / 14, -6, 6) * swell(u, 0.1);
        const near = Math.abs(dx) < 60;
        this.face = near ? 'star' : u < 0.7 ? 'wow' : 'happy';
        for (; loved < 2 && near && dx > -20 + loved * 30; loved++) this.heart(loved ? 12 : -12, -30);
      };
      return [this.act_(d, 'open', f, () => (loved = 0)), ...this.wave(), this.plain()];
    }

    // A cloud of its own: it looks up, and it does not think much of it.
    showered(d = 1.8) {
      const f = (u) => {
        this.pose.ears = 30 * swell(u, 0.1);
        this.pose.sq = -0.2 * swell(u, 0.1);
        this.pose.shake = Math.sin(u * 90) * 0.5;
      };
      return [this.wait(0.35, 'wow', [0, -4]), this.act_(d, 'cross', f, () => (this.lookAt = [0, -3])), ...this.powdered(WET)];
    }

    // A hoof to its brow: is anybody there? What it cannot see through, it blows away.
    peer(short) {
      const looks = this.act_(short ? 1.6 : 2.6, 'squint', (u) => {
        const a = swell(u, 0.14);
        const about = Math.sin(u * TAU * (short ? 1 : 1.5));
        Object.assign(this.pose, { legs: [[0, 0], [-1 * a, -30 * a, -148 * a], [0, 0], [0, 0]], nod: 2 * a, roll: about * 4 * a, sq: -0.04 * a });
        this.head = about * 0.7 * a;
        this.lookAt = [about * 3.5, 0];
      });
      if (short) return [looks, this.do(() => (this.head = 0)), this.plain()];
      let blown = 0;
      const breath = this.act_(0.55, 'shut', (u) => {
        this.pose.sq = 0.14 * smooth(u);
        this.pose.nod = -2.5 * smooth(u);
      });
      const blows = this.act_(1.1, 'wow', (u) => {
        const a = 1 - smooth(clamp((u - 0.75) / 0.25, 0, 1));
        this.pose.sq = (0.14 - 0.26 * smooth(clamp(u * 2.5, 0, 1))) * a;
        this.head = Math.sin(u * TAU) * 0.9 * a;
        this.lookAt = [Math.sin(u * TAU) * 3, 0];
        for (; blown < 9 && u > blown * 0.1; blown++) {
          const side = Math.sin((blown / 9) * TAU);
          budget.sky.part(side * 48, 20, 24 + blown * 4);
          this.bit(BITS.steam, { x: side * 9, y: -15, vx: side * 70, vy: -12, life: 0.6, s0: 0.4, s1: 1.7 });
        }
      }, () => (blown = 0));
      return [looks, breath, blows, this.do(() => (this.head = 0)), this.wait(0.6, 'happy', [0, 0]), ...this.wave(), this.plain()];
    }

    // Down behind the bar at the first light of it, and up again only as far as its eyes.
    shelter(short) {
      const up = (d, face) => [...this.hang(), this.wait(d, face, [2.5, -3.5])];
      const gone = (d) => [...this.duck(), this.wait(d)];
      const out = [this.wait(0.3, 'open', [-3, -1]), this.do(() => (this.perch = false)), ...this.leap(0, 10, this.peek), ...this.shiver(0.7), this.wait(0.5, 'happy', [0, 0]), this.plain()];
      const hides = (acts) => acts.map((act) => Object.assign(act, { hides: true }));
      if (short) return hides([this.wait(0.22, 'wow', [2.5, -3.5]), ...gone(1), ...up(1.1, 'worry'), ...out]);
      const first = this.do(() => budget.sky.flicker());
      return hides([this.wait(0.7, 'open', [2.5, -3.5]), first, this.wait(0.22, 'wow'), ...gone(1.15), ...up(1.9, 'worry'), first, this.wait(0.2, 'wow'), ...gone(1.15), ...up(1.2, 'worry'), ...out]);
    }

    // Sent elsewhere while it hides, by a hand or by money, it first comes out whole.
    ground() {
      if (!(this.act?.act.hides || this.queue[0]?.hides)) return super.ground();
      this.perch = false;
      return this.h < 0 ? this.leap(0, 5, this.h) : super.ground();
    }

    // Up at the stars, for as long as it takes one to fall.
    gaze() {
      let wished = false;
      const f = (u) => {
        const a = swell(u, 0.1);
        this.pose.nod = -2.6 * a;
        this.pose.roll = 6 * a;
        this.head = 0.4 * a;
        this.lookAt = [3, -4];
        if (u < 0.42) return;
        this.face = 'star';
        if (wished) return;
        wished = true;
        budget.sky.star();
      };
      return [this.act_(3.8, 'open', f, () => (wished = false)), this.do(() => {
        this.head = 0;
        this.heart(12, -34);
      }), this.wait(1, 'bliss', [0, 0]), this.plain()];
    }

    // One hoof on its hat, leaning into the wind, which gets a little of the way with it all the same.
    holdHat(d = 2.8) {
      let x0;
      let tugs = 0;
      const way = this.gust;
      const f = (u) => {
        const a = swell(u, 0.12);
        const gust = 0.75 + 0.25 * Math.sin(u * d * 9);
        this.wind = Math.max(0.25, a * gust * 1.1);
        Object.assign(this.pose, {
          roll: -8.5 * a * gust * way, sq: -0.05 * a, nod: 1.5 * a, sway: Math.sin(u * d * 26) * 0.6 * a,
          legs: [[-2 * a, 0, 8 * a], [-0.5 * a, -41 * a, -160 * a], [-3 * a, 0, 6 * a], [3 * a, 0, 10 * a]],
        });
        this.x = x0 + way * 9 * a * smooth(clamp(u * 1.4, 0, 1)) + Math.sin(u * d * 5) * 1.2 * a;
        for (; tugs < 3 && u > 0.15 + tugs * 0.27; tugs++) this.tip(75);
        if (u >= 1) this.x = x0;
      };
      return [this.act_(d, 'squint', f, () => ([x0, tugs] = [this.x, 0])), this.do(() => (this.wind = 0.25)), this.wait(0.45, 'wow', [3.5 * this.gust, -1]), this.plain()];
    }

    // Head first into the leaves.
    dive(at) {
      const go = this.do(() => {
        const dir = Math.sign(at - this.x) || 1;
        const from = Math.abs(at - this.x) > 60 ? at - dir * 56 : this.x;
        const hides = this.act_(0.8, 'bliss', (u) => {
          this.pose.sq = -0.2 * swell(u, 0.2);
          this.pose.shake = Math.sin(u * 50) * 1.3 * swell(u, 0.2);
          this.pose.ears = 20 * swell(u, 0.2);
        });
        this.next(...this.go(from), this.wait(0.25, 'star', [dir * 3, 2]), ...this.leap(at - from, 22), hides, this.wait(0.12, 'happy'), ...this.leap(0, 15), this.wait(0.7, 'happy', [0, 0]), this.plain());
      });
      return [go];
    }
  }
  window.Piggy = WeatherPiggy;
}
