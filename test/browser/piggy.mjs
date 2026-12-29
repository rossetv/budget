// The piggy on its own: its drawing and its moves, stepped by hand in a page of the app.
//
// Every act is cut short at several moments, at each size of the piggy. Its own acts are listed below; those of a part
// stand in that part's module, which exports them:
//   export const acts = { shiver: (p, under) => (under('snow'), p.shiver()) };
// Each gives the acts to play, from p, a piggy that stands at 0; under(weather) puts that weather in the page first. An
// act that not every size has gives []. They run in the page, as text, so they know nothing of the module they stand in.
// To add or remove one, change that list and nothing here. A new part's module is added to PARTS.
import * as bones from './piggy-bones.mjs';
import * as change from './piggy-change.mjs';
import * as coach from './piggy-acts.mjs';
import * as piles from './piggy-piles.mjs';
import * as size from './piggy-size.mjs';
import * as weather from './piggy-weather.mjs';

const PARTS = [bones, size, change, coach, piles, weather];

const OWN = {
  go: (p) => p.go(150), leap: (p) => p.leap(30, 16), flip: (p) => p.flip(), rise: (p) => p.rise(true),
  'rise at once': (p) => p.rise(false), hang: (p) => p.hang(), duck: (p) => p.duck(), lean: (p) => p.lean(300, 1, 200),
  cheer: (p) => p.cheer(), wiggle: (p) => p.wiggle(), sniff: (p) => p.sniff(1), sneeze: (p) => p.sneeze(),
  yawn: (p) => p.yawn(), rattle: (p) => p.rattle(), dance: (p) => p.dance(), wave: (p) => p.wave(),
  love: (p) => p.love(), hiccup: (p) => p.hiccup(),
  trot: (p) => p.go(90), walk: (p) => p.go(60, 46), 'big leap': (p) => p.leap(40, 90, 0, 1),
  clamber: (p) => ((p.h = -110), p.clamber(30, -110)), charge: (p) => [{ ...p.charge()[0], d: 1 }], release: (p) => ((p.charged = 1), p.release(84)),
  bump: (p) => p.bump(50, () => 0), thrown: (p) => ((p.h = 200), p.thrown(900, 500, { walls: [-150, 150], floor: (x, h, was) => (h <= 0 && was >= 0 ? 0 : null), then: () => [] })),
  'thrown hard': (p) => (p.wear('cowboy'), (p.h = 90), p.thrown(-2400, 900, { walls: [-150, 150], floor: (x, h) => (h <= 0 ? 0 : null), then: (hard) => p.dazed(hard) })),
  pursue: (p) => { let left = 200; return p.pursue(() => (left-- > 0 ? [left > 90 ? 120 : -80, left % 60] : null), [-150, 150], { reach: 60 }); },
  change: (p) => p.change('pirate'), doff: (p) => (p.wear('witch'), p.doff()), football: (p) => ((p.range = [-60, 200]), p.football()),
  stroll: (p) => ((p.range = [-60, 200]), p.stroll()), rumble: (p) => p.rumble(), jiggle: (p) => p.jiggle(),
  ...Object.fromEntries(
    ['blep', 'wink', 'stretch', 'pirouette', 'twirl', 'peekaboo', 'juggle', 'gum', 'butterfly', 'sing', 'cool', 'sit', 'scratch',
      'boop', 'chaseTail', 'tap', 'huff', 'dazed', 'shakeOff', 'faint', 'oink', 'rain', 'munch', 'burp', 'flip', 'giggle'].map((name) => [name, `(p) => p.${name}(1)`]),
  ),
};

const ACTS = [{ acts: OWN }, ...PARTS]
  .flatMap(({ acts = {} }) => Object.entries(acts))
  .map(([name, act]) => `[${JSON.stringify(name)}, ${act}]`)
  .join(',\n');

// In the page: the acts, a piggy of a size in a box, and a weather for it to be in.
const PLAYS = `
  const acts = [${ACTS}];
  const under = (weather) => budget.sky.kind === weather || budget.sky.set({ weather, night: '', level: 0.5 });
  const sized = (box, size, bony) => {
    const p = new Piggy(box);
    Object.defineProperty(p, 'broke', { writable: true, value: bony });
    p.build = p.B.x = size;
    p.paint();
    // Nothing of its own accord, so that what is seen is the act.
    p.fidget = 1e9;
    return p;
  };`;

// Cuts each act short at several moments and sends it to 40, and says what went wrong. bony: a skeleton.
const STUCK = `((size, bony) => {
  ${PLAYS}
  const wrong = [];
  const box = document.body.appendChild(document.createElement('div'));
  const names = ['squash', 'fl', 'fr', 'hl', 'hr', 'eye', 'snout', 'ear', 'tailbox'];
  // Where each part is, by two points of it, so that a turn counts too.
  const places = (p) => {
    // Behind the edge nothing of it is seen.
    if (p.h < -45) return [];
    const parts = p.bony ? p.bones.own.parts : p.parts;
    return names.flatMap((name) => parts[name].map((el) => {
      if (el.style.display === 'none') return null;
      const m = el.getCTM();
      return [m.e + p.x, m.f, m.e + p.x - 12 * m.c, m.f - 12 * m.d];
    }));
  };
  const step = (from, to) => Math.max(...to.map((at, i) => (at && from[i] ? Math.max(Math.hypot(at[0] - from[i][0], at[1] - from[i][1]), Math.hypot(at[2] - from[i][2], at[3] - from[i][3])) : 0)));
  const methods = new Set();
  for (let of = Piggy.prototype; of !== Object.prototype; of = Object.getPrototypeOf(of)) for (const name of Object.getOwnPropertyNames(of)) methods.add(name);
  methods.delete('constructor');
  const random = Math.random;
  for (const [name, act] of acts) {
    let most = 0;
    for (const cut of [null, 1, 6, 12, 20, 35, 55]) {
      // The same chances each time, so that it is the same act up to the cut.
      let seed = 7;
      Math.random = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
      const p = sized(box, size, bony);
      try {
        p.now(...act(p, under));
      } catch (error) {
        wrong.push(name + ': ' + error);
        break;
      }
      let last = 0, held = 0, steps = 0, sent = false;
      let at = cut === null ? places(p) : null;
      for (; p.busy && steps < 1500; steps++) {
        const spin = p.drawn?.spin || 0;
        if (steps === cut) {
          at = places(p);
          p.now(...p.go(40));
          sent = true;
        }
        p.tick(1 / 60);
        if (cut === null) {
          const now = places(p);
          most = Math.max(most, step(at, now));
          at = now;
        } else if (steps === cut) {
          const moved = step(at, places(p));
          if (moved > most + 0.5) wrong.push(name + ' cut at ' + cut + ': a part jumps ' + moved.toFixed(1) + ', where the act itself moves it ' + most.toFixed(1) + ' at most');
        }
        // Upside down, it turns the rest of the way as it falls, and is not upright at once.
        if (Math.abs(((p.drawn.spin - spin + 540) % 360) - 180) > 60) wrong.push(name + ' cut at ' + cut + ': turns over in one step');
        // A raw act may hold it up: in its car, on its case, or on its back.
        held = p.h > 0.5 && Math.abs(p.h - last) < 0.001 && !p.act?.act.raw ? held + 1 : 0;
        last = p.h;
        if (held === 4) wrong.push(name + ' cut at ' + cut + ': hangs in the air at ' + p.h.toFixed(1));
      }
      const where = name + ' cut at ' + cut + ': ';
      for (const field of Object.keys(p)) if (methods.delete(field)) wrong.push(where + 'its field ' + field + ' hides the method of that name');
      if (p.busy) wrong.push(where + 'never ends');
      if (p.perch) continue;
      // A walk of less than half a pixel is none.
      if (sent && Math.abs(p.x - 40) > 0.5) wrong.push(where + 'ends at x ' + p.x.toFixed(1) + ', not 40');
      // Uncut, duck is meant to stay behind the edge.
      if (p.h !== 0 && !(name === 'duck' && !sent)) wrong.push(where + 'ends at h ' + p.h.toFixed(1));
    }
  }
  Math.random = random;
  box.remove();
  return wrong;
})`;

// From the first to the last, as index.html loads them.
const LAYERS = [
  'Piggy', 'BonesPiggy', 'CoachPiggy', 'SizePiggy', 'ApartPiggy', 'ChangePiggy', 'ActsPiggy', 'PilesPiggy', 'WeatherPiggy', 'EasePiggy',
];

const SIZES = [['starving', -1], ['usual', 0], ['fattest', 1], ['a skeleton', -1, true]];

// Drawings in five seconds of rest, asleep and awake alike, before it had bones, sizes, piles or weather.
const RESTING = 60;

// The app's own piggy with nothing to do, on a clock of 60 frames a second moved by hand: at each size, asleep and awake,
// how often it is drawn in the busiest five seconds of thirty, and what else goes on in the page meanwhile.
const REST = `((sizes) => {
  const { pet } = budget.piggy;
  let now = performance.now(), id = 1e6, drawn = 0, others = 0, painted = 0;
  const timers = new Map(), frames = new Map();
  pet.stop();
  performance.now = () => now;
  window.setTimeout = (f, ms = 0) => (timers.set(++id, [now + ms, f]), id);
  window.clearTimeout = (which) => timers.delete(which);
  window.requestAnimationFrame = (f) => (frames.set(++id, f), id);
  window.cancelAnimationFrame = (which) => frames.delete(which);
  for (const name of ['clearRect', 'drawImage', 'fill', 'fillRect', 'stroke']) {
    const own = CanvasRenderingContext2D.prototype[name];
    CanvasRenderingContext2D.prototype[name] = function (...given) { if (!weathers) painted++; return own.apply(this, given); };
  }
  const paint = pet.paint.bind(pet);
  pet.paint = () => { drawn++; paint(); };
  // The piggy itself is in a shadow tree, which this does not see into.
  const seen = new MutationObserver(() => {});
  seen.observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
  const passes = (seconds) => {
    for (let i = 0; i < seconds * 60; i++) {
      now += 1000 / 60;
      for (const [key, [at, f]] of [...timers]) if (at <= now) { timers.delete(key); f(); }
      for (const [key, f] of [...frames]) {
        frames.delete(key);
        weathers = f.name === 'tick';
        if (f !== pet.step && !weathers) others++;
        f(now);
        weathers = false;
      }
    }
  };
  // The weather goes on for as long as it is seen: what it asks for and paints is counted apart from the rest.
  let weathers = false;
  let size = 0, bony = false;
  Object.defineProperty(pet, 'build', { get: () => size, set() {} });
  Object.defineProperty(pet, 'broke', { get: () => bony });
  pet.start(pet.each);
  const pile = (what) => budget.piggy.pile.lies(what, 3);
  const weather = (weather) => { budget.sky.set({ weather, night: '', level: 0.6 }); budget.sky.plays(2); };
  const lays = {
    'nothing there': () => {},
    'takeaway in the snow': () => { pile('eating'); weather('snow'); },
    ...Object.fromEntries(['rain', 'sun', 'cloud', 'fog', 'thunder', 'leaves'].map((kind) => ['a beanbag, ' + kind, () => { pile('entertainment'); weather(kind); }])),
  };
  const found = [];
  for (const [there, lay] of Object.entries(lays)) {
    if (there !== 'nothing there' && !budget.sky) break;
    lay();
    passes(20);
    for (const [name, build, bones] of there.startsWith('a beanbag') ? sizes.slice(2, 3) : sizes) {
      [size, bony] = [build, !!bones];
      for (const mood of ['sleep', 'fine']) {
        const most = { drawn: 0, others: 0, painted: 0, written: 0 };
        for (let i = 0; i < 6; i++) {
          // A key pressed now and then, or it would doze off.
          dispatchEvent(new KeyboardEvent('keydown'));
          Object.assign(pet, { mood, fidget: 1e9, blink: 1e9 });
          passes(i ? 0.5 : 6);
          seen.takeRecords();
          drawn = others = painted = 0;
          passes(5);
          const now = { drawn, others, painted, written: seen.takeRecords().length };
          for (const key in most) most[key] = Math.max(most[key], now[key]);
        }
        found.push([name + (mood === 'sleep' ? ' asleep, ' : ' awake, ') + there, pet.mood === mood && !pet.busy, most]);
      }
    }
  }
  return found;
})`;

const PIG = `const box = document.body.appendChild(document.createElement('div')); const p = new Piggy(box);`;

export default async function piggy(helpers) {
  const { withState, check, open, finished, phone, expect, pause, quoted } = helpers;

  const withPiggy = (dev, before) => open(dev.address, phone, false, before);

  await withState('usual', '', async (dev) => {
    for (const [name, size, bony] of SIZES) {
      await check(`piggy, ${name}: no act leaves it in the air or short of where it was sent`, async () => {
        const page = await withPiggy(dev);
        const wrong = await page.run(`${STUCK}(${size}, ${!!bony})`);
        expect(wrong.length === 0, wrong.join('\n'));
        await finished(page);
      });
    }

    await check('piggy walks, trots and runs on hooves that stay where they are put down, facing where it goes', async () => {
      const page = await withPiggy(dev);
      const slips = await page.run(`(() => {
        ${PIG}
        const slips = {};
        for (const [name, to, pace] of [['walk', 200, 46], ['trot', 280], ['run', 700], ['run', 0], ['walk', -200, 46]]) {
          p.fidget = 1e9;
          const dir = Math.sign(to - p.x);
          p.now(...p.go(to, pace));
          let before = null, down = 0;
          while (p.busy) {
            p.tick(1 / 120);
            const { act } = p;
            const steady = act && act.t > act.act.d * 0.35 && act.t < act.act.d * 0.65;
            const now = p.pose.legs.map(([x, y]) => [p.x + x + p.pose.sway, y]);
            if (steady && before) {
              now.forEach(([x, y], i) => {
                if (y !== 0 || before[i][1] !== 0) return;
                down++;
                slips[name] = Math.max(slips[name] || 0, Math.abs(x - before[i][0]));
              });
              if (Math.sign(p.turned) !== dir || Math.abs(p.turned) < 0.8) slips['turned the wrong way in a ' + name] = 9;
            }
            before = now;
          }
          if (!down) slips['no hoof down in a ' + name] = 9;
        }
        return slips;
      })()`);
      // In a step of a 120th of a second, at a walk it makes 0.4 pixels and at a run 3.
      for (const [what, slip] of Object.entries(slips)) expect(slip < 0.15, `${what}: a hoof on the ground slips ${slip}`);
      await finished(page);
    });

    await check('piggy drops an act that throws, lands, and goes on', async () => {
      const page = await withPiggy(dev);
      for (const half of ['on', 'f']) {
        const [h, up, busy, after, ran] = await page.run(`(() => {
          ${PIG}
          let after = false, ran = false;
          p.now(...p.leap(0, 30), p.do(() => (after = true)));
          for (let i = 0; i < 12; i++) p.tick(1 / 60);
          p.next({ d: 1, ${half}: () => { throw new Error('boom'); } });
          p.act = null;
          p.tick(1 / 60);
          const landed = [p.h, p.up, p.busy, after];
          p.now(p.do(() => (ran = true)));
          p.tick(1 / 60);
          return [...landed, ran];
        })()`);
        expect(h === 0 && up === 0, `thrown by ${half}, it is left ${h} off the ground`);
        expect(!busy && !after, `thrown by ${half}, what was queued stays: busy ${busy}, ran ${after}`);
        expect(ran, `thrown by ${half}, it does nothing more`);
      }
      await finished(page, ['boom']);
    });

    await check('piggy draws seldom while it only breathes, and at every step once anything moves', async () => {
      const page = await withPiggy(dev);
      const [still, moving, moves, blinking] = await page.run(`(() => {
        ${PIG}
        p.mood = 'sleep';
        let drawn = 0;
        const paint = p.paint.bind(p);
        p.paint = () => { drawn++; paint(); };
        p.blink = 1e9;
        const steps = (n) => { const from = drawn; for (let i = 0; i < n; i++) p.tick(1 / 60); return drawn - from; };
        steps(120);
        const still = steps(120);
        p.blink = 0.001;
        const blinking = steps(7);
        p.blink = 1e9;
        p.now(...p.leap(0, 16));
        return [still, steps(20), 20, blinking];
      })()`);
      // Two seconds of it, at 12 to 15 drawings a second.
      expect(still >= 24 && still <= 30, `${still} drawings in 120 steps of standing still`);
      expect(moving === moves, `${moving} drawings in ${moves} steps of a jump`);
      expect(blinking === 7, `${blinking} drawings in 7 steps of a blink`);
      await finished(page);
    });

    await check('piggy at rest is drawn no more often than it was with no part but its own, and nothing else is drawn', async () => {
      const page = await withPiggy(dev);
      await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.pet.busy && !budget.piggy.pet.bits.length`, 'it to stand there');
      const found = await page.run(`${REST}(${quoted(SIZES)})`);
      const wrong = found.filter(([, still, { drawn, others, painted, written }]) => !still || drawn > RESTING || others || painted || written);
      expect(wrong.length === 0, wrong.map((one) => quoted(one)).join('\n'));
      await finished(page);
    });

    await check('piggy never writes what is already there', async () => {
      const page = await withPiggy(dev);
      const same = await page.run(`(() => {
        ${PLAYS}
        const box = document.body.appendChild(document.createElement('div'));
        const same = new Set();
        const seen = new MutationObserver(() => {});
        const watches = (p, what) => {
          p.tick(1 / 60);
          const first = new Map();
          for (const r of seen.takeRecords()) {
            const key = r.target.tagName + ' ' + Object.values(r.target.dataset).join(' ') + ' ' + r.attributeName;
            if (!first.has(r.target)) first.set(r.target, new Map());
            if (!first.get(r.target).has(r.attributeName)) first.get(r.target).set(r.attributeName, [key, r.oldValue]);
          }
          for (const [el, attributes] of first)
            for (const [name, [key, was]] of attributes) if (el.isConnected && el.getAttribute(name) === was) same.add(what + ': ' + key);
        };
        for (const [size, bony] of [[0, false], [1, false], [-1, true]]) {
          const starts = () => {
            const p = sized(box, size, bony);
            seen.disconnect();
            seen.observe(box, { subtree: true, attributes: true, attributeOldValue: true });
            return p;
          };
          for (const [name, act] of acts) {
            const p = starts();
            p.now(...act(p, under));
            for (let step = 0; step < 240 && p.busy; step++) watches(p, name);
          }
          const p = starts();
          p.load = 0.6;
          for (let step = 0; step < 500; step++) {
            if (step === 100) p.wear('pirate');
            if (step === 200) p.build = -p.build;
            if (step === 300) p.mood = 'sleep';
            if (step === 400) p.wear('pyjamas');
            watches(p, 'at rest');
          }
        }
        box.remove();
        return [...same];
      })()`);
      expect(same.length === 0, `written again unchanged: ${same.join(', ')}`);
      await finished(page);
    });

    await check('piggy: each of its parts builds on the one before it, and hides nothing of it', async () => {
      const page = await withPiggy(dev);
      const [names, hidden] = await page.run(`(() => {
        const layers = [];
        for (let layer = Piggy; layer !== Function.prototype; layer = Object.getPrototypeOf(layer)) layers.unshift(layer);
        const from = new Map();
        const hidden = [];
        for (const { name, prototype } of layers) {
          for (const [method, own] of Object.entries(Object.getOwnPropertyDescriptors(prototype))) {
            if (method === 'constructor') continue;
            // Without its comments, and by the whole name: super.waits is no call of wait.
            const calls = [own.value, own.get, own.set].filter((one) => typeof one === 'function').every((one) => new RegExp('super\\\\.' + method + '\\\\b').test(one.toString().replace(/\\/\\*[^]*?\\*\\/|\\/\\/.*/g, '')));
            if (from.has(method) && !calls) hidden.push(name + '.' + method + ' over ' + from.get(method));
            from.set(method, name);
          }
        }
        return [layers.map(({ name }) => name), hidden];
      })()`);
      expect(quoted(names) === quoted(LAYERS), `its parts are ${names.join(', ')}`);
      expect(hidden.length === 0, `without calling it: ${hidden.join(', ')}`);
      await finished(page);
    });

    await check('piggy: every pile, and every weather, stands there without a style of its own being refused', async () => {
      const page = await withPiggy(dev);
      await page.until(`budget.piggy?.at === 'bar'`, 'it to stand there');
      const missing = await page.run(`(() => {
        const { pile, pet } = budget.piggy;
        const missing = [];
        for (const what of Object.keys(PiggyPiles.HEAPS)) for (const step of [1, 2, 3]) {
          pile.lies(what, step);
          pet.paint();
          if (!document.querySelector('.petheap .thing')) missing.push(what + ' ' + step);
        }
        for (const weather of ['snow', 'rain', 'sun', 'cloud', 'fog', 'thunder', 'leaves']) for (const night of ['', '1']) {
          budget.sky.set({ weather, night, level: 0.7, wet: weather === 'sun' ? { kind: 'snow', level: 0.5 } : null });
          pet.paint();
          if (budget.sky.kind !== weather) missing.push(weather);
        }
        return missing;
      })()`);
      expect(missing.length === 0, `not there: ${missing.join(', ')}`);
      // finished() fails for a style the page's headers refused, here as for every act above.
      await finished(page);
    });

    await check('piggy leaves the frames alone while it rests, and takes them back as soon as it is sent', async () => {
      const page = await withPiggy(dev);
      await page.run(`(() => {
        ${PIG}
        window.pig_ = p;
        p.fidget = p.blink = 1e9;
        window.frames_ = 0;
        const next = window.requestAnimationFrame.bind(window);
        // The app has a piggy of its own, whose frames are not counted.
        window.requestAnimationFrame = (f) => { if (f === p.step) window.frames_++; return next(f); };
        p.start();
      })()`);
      await page.until('!!pig_.timer', 'it to rest');
      const from = await page.run('frames_');
      await pause(500);
      const resting = (await page.run('frames_')) - from;
      // Half a second is 30 frames, and about 6 drawings.
      expect(resting <= 10, `${resting} frames asked for in half a second of standing still`);
      // Seen resting and sent in one call: between two, the rest may end and leave a frame booked already.
      await page.until(`(() => {
        if (!pig_.timer) return false;
        const before = frames_;
        pig_.now(...pig_.leap(0, 16));
        window.sent_ = [frames_ - before, !!pig_.timer];
        return true;
      })()`, 'it to rest, and to be sent');
      const [asked, sleeping] = await page.run('sent_');
      expect(asked === 1 && !sleeping, `sent to jump, it asked for ${asked} frames at once and slept on: ${sleeping}`);
      await page.run('pig_.stop()');
      await finished(page);
    });

    await check('piggy rests though a fidget is due that it is in no mood for', async () => {
      const page = await withPiggy(dev);
      await page.run(`(() => {
        ${PIG}
        window.pig_ = p;
        p.mood = 'sleep';
        p.blink = 1e9;
        p.fidget = 0.001;
        window.frames_ = 0;
        const step = p.step;
        p.step = (now) => { window.frames_++; step(now); };
        p.start();
      })()`);
      await page.until('!!pig_.timer', 'it to rest');
      const from = await page.run('frames_');
      await pause(500);
      const resting = (await page.run('frames_')) - from;
      expect(resting <= 10, `${resting} frames in half a second of sleep`);
      // With motion turned down nothing moves, so it looks in still less often.
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      await pause(300);
      const calmFrom = await page.run('frames_');
      await pause(900);
      const still = (await page.run('frames_')) - calmFrom;
      expect(still <= 5, `${still} frames in 0.9 s with motion turned down`);
      await page.run('pig_.stop()');
      await finished(page);
    });

    await check('piggy does nothing while the page is hidden or it is stopped', async () => {
      const page = await withPiggy(dev);
      await page.run(`(() => {
        ${PIG}
        window.pig_ = p;
        window.steps_ = 0;
        const tick = p.tick.bind(p);
        p.tick = (dt) => { window.steps_++; tick(dt); };
        window.hide_ = (hidden) => {
          Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
          document.dispatchEvent(new Event('visibilitychange'));
        };
        p.start();
      })()`);
      const steps = () => page.run('steps_');
      const goesOn = async (what) => {
        const from = await steps();
        await page.until(`steps_ > ${from} + 2`, what);
      };
      const rests = async (what) => {
        const from = await steps();
        await pause(150);
        expect((await steps()) === from, what);
      };
      await goesOn('it to start');
      await page.run('hide_(true)');
      await rests('it steps while the page is hidden');
      await page.run('hide_(false)');
      await goesOn('it to go on once the page shows');
      await page.run('pig_.stop()');
      await rests('it steps after stop()');
      await page.run('hide_(true); hide_(false)');
      await rests('showing the page starts a stopped piggy');
      await finished(page);
    });

    await check('piggy turned to less motion does at once all that it was still to do', async () => {
      const page = await withPiggy(dev);
      await page.run(`(() => {
        ${PIG}
        window.pig_ = p;
        const done = (window.done_ = []);
        const note = (name) => p.do(() => done.push(name));
        const begun = { d: 1, on: () => done.push('begun'), f: () => {} };
        const more = p.do(() => {
          done.push('more');
          p.next(note('added'));
        });
        p.now(begun, ...p.go(90), more, note('last'));
        p.tick(1 / 60);
      })()`);
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const [done, x, busy] = await page.run('pig_.tick(1 / 60), pig_.tick(1 / 60), [done_, pig_.x, pig_.busy]');
      expect(quoted(done) === '["begun","more","added","last"]', `it did ${quoted(done)}`);
      expect(x === 90 && !busy, `at x ${x}, busy ${busy}`);
      await finished(page);
    });

    await check('piggy with less motion stands still with the face of its mood', async () => {
      const page = await withPiggy(dev, (p) =>
        p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      );
      const [moved, h, x, flying, face] = await page.run(`(() => {
        ${PIG}
        p.now(...p.leap(30, 30));
        p.mood = 'sleep';
        p.then(...p.flip(), ...p.go(90));
        p.tick(1 / 60);
        const before = box.innerHTML + box.style.transform;
        p.heart(0);
        p.confetti();
        for (let i = 0; i < 90; i++) p.tick(1 / 60);
        const shown = [...box.querySelectorAll('svg')].find((svg) => svg.style.display !== 'none');
        const face = [...shown.querySelectorAll('[data-f]')].filter((e) => e.style.display !== 'none').map((e) => e.dataset.f);
        return [box.innerHTML + box.style.transform !== before, p.h, p.x, box.querySelector('[data-p=fx]').childElementCount, [...new Set(face)]];
      })()`);
      expect(!moved && h === 0 && x === 90, `it moved: h ${h}, x ${x}, drawn anew ${moved}`);
      expect(flying === 0, `${flying} things fly`);
      expect(quoted(face) === '["shut"]', `its eyes are ${quoted(face)}`);
      await finished(page);
    });
  });
}
