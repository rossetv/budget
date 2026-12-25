// The piggy on its own: its drawing and its moves, stepped by hand in a page of the app.
import { readFileSync } from 'node:fs';

// What it is made to do in each traced play: statements run before the step of that number, p being the piggy.
export const PLAYS = {
  walk: [90, { 0: 'p.now(...p.go(40))' }],
  run: [150, { 0: 'p.now(...p.go(300))' }],
  leap: [80, { 0: 'p.now(...p.leap(30, 16))' }],
  cheer: [120, { 0: 'p.now(...p.cheer(2, 15))' }],
  flip: [90, { 0: 'p.now(...p.flip())' }],
  rise: [150, { 0: 'p.now(...p.rise(true))' }],
  'rise at once': [90, { 0: 'p.now(...p.rise(false))' }],
  'hang and duck': [90, { 0: 'p.now(...p.hang())', 45: 'p.now(...p.duck())' }],
  lean: [180, { 0: 'p.now(...p.lean(300, 1, 200))' }],
  wiggle: [60, { 0: 'p.now(...p.wiggle())' }],
  sniff: [70, { 0: 'p.now(...p.sniff(1))' }],
  sneeze: [150, { 0: 'p.now(...p.sneeze())' }],
  yawn: [90, { 0: 'p.now(...p.yawn())' }],
  rattle: [80, { 0: 'p.now(...p.rattle())' }],
  dance: [120, { 0: 'p.now(...p.dance())' }],
  wave: [75, { 0: 'p.now(...p.wave())' }],
  love: [90, { 0: 'p.now(...p.love())' }],
  hiccup: [60, { 0: 'p.now(...p.hiccup())', 20: 'p.gulp(); p.confetti()' }],
  'cut off in the air': [120, { 0: 'p.now(...p.leap(30, 40))', 20: 'p.now(...p.go(60))' }],
  'cut off running': [150, { 0: 'p.now(...p.go(300))', 30: 'p.now(...p.go(-40))' }],
  'cut off behind the edge': [90, { 0: 'p.now(...p.rise(true))', 1: 'p.now(...p.go(40))' }],
  'cut off climbing up': [120, { 0: 'p.now(...p.rise(true))', 10: 'p.now(...p.go(40))' }],
  asleep: [200, { 0: "p.mood = 'sleep'; p.night = true" }],
  spent: [90, { 0: "p.mood = 'flat'; p.full = 0" }],
  worried: [90, { 0: "p.mood = 'worry'; p.full = 0.1; p.lookAt = [2, -1]" }],
  'left to itself': [2400, {}],
};

const EVERY = 3;

// Plays one of them on the Piggy the page has, with chance made the same each time, and gives for every third
// step where it is and a hash of how each of its parts is turned. redraw asks for a drawing before reading,
// for a piggy that does not draw at every step.
export const play = (name, redraw) => `(() => {
  let seed = 7;
  Math.random = () => (seed = (seed * 48271) % 2147483647) / 2147483647;
  const box = document.body.appendChild(document.createElement('div'));
  const p = new Piggy(box);
  const script = { ${Object.entries(PLAYS[name][1]).map(([at, code]) => `${at}: () => { ${code}; }`).join(', ')} };
  const samples = [];
  for (let step = 0; step < ${PLAYS[name][0]}; step++) {
    script[step]?.();
    p.tick(1 / 60);
    if (step % ${EVERY}) continue;
    ${redraw ? 'p.paint();' : ''}
    const turned = [box.style.transform, ...[...box.querySelectorAll('[data-p]:not([data-p=fx])')].map((e) => e.getAttribute('transform')).filter((v) => v !== null)].join(';');
    let hash = 0;
    for (const c of turned) hash = (Math.imul(hash, 31) + c.charCodeAt(0)) >>> 0;
    samples.push([+p.x.toFixed(2), +p.h.toFixed(2), +p.up.toFixed(2), hash]);
  }
  box.remove();
  return samples;
})()`;

// Cuts each act short at several moments and sends it to 40, and says what went wrong.
const STUCK = `(() => {
  const acts = {
    go: (p) => p.go(150), leap: (p) => p.leap(30, 16), flip: (p) => p.flip(), rise: (p) => p.rise(true),
    'rise at once': (p) => p.rise(false), hang: (p) => p.hang(), duck: (p) => p.duck(), lean: (p) => p.lean(300, 1, 200),
    cheer: (p) => p.cheer(), wiggle: (p) => p.wiggle(), sniff: (p) => p.sniff(1), sneeze: (p) => p.sneeze(),
    yawn: (p) => p.yawn(), rattle: (p) => p.rattle(), dance: (p) => p.dance(), wave: (p) => p.wave(),
    love: (p) => p.love(), hiccup: (p) => p.hiccup(),
  };
  const wrong = [];
  const box = document.body.appendChild(document.createElement('div'));
  for (const [name, act] of Object.entries(acts)) {
    for (const cut of [null, 1, 6, 12, 20, 35, 55]) {
      const p = new Piggy(box);
      // Nothing of its own accord, so that what is seen is the act.
      p.fidget = 1e9;
      p.now(...act(p));
      let last = 0, held = 0, steps = 0, sent = false;
      for (; p.busy && steps < 900; steps++) {
        if (steps === cut) {
          p.now(...p.go(40));
          sent = true;
        }
        p.tick(1 / 60);
        held = p.h > 0.5 && Math.abs(p.h - last) < 0.001 ? held + 1 : 0;
        last = p.h;
        if (held === 4) wrong.push(name + ' cut at ' + cut + ': hangs in the air at ' + p.h.toFixed(1));
      }
      const where = name + ' cut at ' + cut + ': ';
      if (p.busy) wrong.push(where + 'never ends');
      if (p.perch) continue;
      if (sent && Math.abs(p.x - 40) > 0.01) wrong.push(where + 'ends at x ' + p.x.toFixed(1) + ', not 40');
      // Uncut, duck is meant to stay behind the edge.
      if (p.h !== 0 && !(name === 'duck' && !sent)) wrong.push(where + 'ends at h ' + p.h.toFixed(1));
    }
  }
  box.remove();
  return wrong;
})()`;

const PIG = `const box = document.body.appendChild(document.createElement('div')); const p = new Piggy(box);`;

export default async function piggy(helpers) {
  const { withState, check, open, finished, phone, expect, pause, quoted } = helpers;

  // The app does not load it yet, so it is added to the page here.
  async function withPiggy(dev, before) {
    const page = await open(dev.address, phone, false, before);
    await page.run(`new Promise((done, failed) => {
      if (window.Piggy) return done();
      document.head.append(Object.assign(document.createElement('script'), { src: '/static/piggy.js', onload: () => done(), onerror: failed }));
    })`);
    return page;
  }

  await withState('usual', '', async (dev) => {
    await check('piggy every play moves as it was drawn to', async () => {
      const expected = JSON.parse(readFileSync(new URL('./piggy-trace.json', import.meta.url)));
      const page = await withPiggy(dev);
      for (const name of Object.keys(PLAYS)) {
        const got = await page.run(play(name, true));
        const at = got.findIndex((sample, i) => quoted(sample) !== quoted(expected[name][i]));
        expect(got.length === expected[name].length && at < 0, `${name} differs at step ${at * EVERY}: ${quoted(got[at])}, not ${quoted(expected[name][at])}`);
      }
      await finished(page);
    });

    await check('piggy no act leaves it in the air or short of where it was sent', async () => {
      const page = await withPiggy(dev);
      const wrong = await page.run(STUCK);
      expect(wrong.length === 0, wrong.join('\n'));
      await finished(page);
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

    await check('piggy never writes what is already there', async () => {
      const page = await withPiggy(dev);
      const same = await page.run(`(() => {
        ${PIG}
        const seen = new MutationObserver(() => {});
        seen.observe(box, { subtree: true, attributes: true, attributeOldValue: true });
        const same = new Set();
        for (let step = 0; step < 600; step++) {
          if (step === 100) p.now(...p.go(80), ...p.dance());
          if (step === 400) p.mood = 'sleep';
          p.tick(1 / 60);
          const first = new Map();
          for (const r of seen.takeRecords()) {
            const key = (r.target.dataset.p || r.target.dataset.f || r.target.dataset.m || r.target.tagName) + ' ' + r.attributeName;
            if (!first.has(r.target)) first.set(r.target, new Map());
            if (!first.get(r.target).has(r.attributeName)) first.get(r.target).set(r.attributeName, [key, r.oldValue]);
          }
          for (const [el, attributes] of first)
            for (const [name, [key, was]] of attributes) if (el.isConnected && el.getAttribute(name) === was) same.add(key);
        }
        return [...same];
      })()`);
      expect(same.length === 0, `written again unchanged: ${same.join(', ')}`);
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
        window.requestAnimationFrame = (f) => { window.frames_++; return next(f); };
        p.start();
      })()`);
      await page.until('!!pig_.timer', 'it to rest');
      const from = await page.run('frames_');
      await pause(500);
      const resting = (await page.run('frames_')) - from;
      // Half a second is 30 frames, and about 6 drawings.
      expect(resting <= 10, `${resting} frames asked for in half a second of standing still`);
      await page.until('!!pig_.timer', 'it to rest');
      const [asked, sleeping] = await page.run(`(() => {
        const before = frames_;
        pig_.now(...pig_.leap(0, 16));
        return [frames_ - before, !!pig_.timer];
      })()`);
      expect(asked === 1 && !sleeping, `sent to jump, it asked for ${asked} frames at once and slept on: ${sleeping}`);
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

    await check('piggy with less motion stands still with the face of its mood', async () => {
      const page = await withPiggy(dev, (p) =>
        p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      );
      const [moved, h, x, flying, face] = await page.run(`(() => {
        ${PIG}
        p.now(...p.leap(30, 30));
        p.mood = 'sleep';
        p.tick(1 / 60);
        const before = box.innerHTML + box.style.transform;
        p.then(...p.flip(), ...p.go(90));
        p.heart(0);
        p.confetti();
        for (let i = 0; i < 90; i++) p.tick(1 / 60);
        const face = [...box.querySelectorAll('[data-f]')].filter((e) => e.style.display !== 'none').map((e) => e.dataset.f);
        return [box.innerHTML + box.style.transform !== before, p.h, p.x, box.querySelector('[data-p=fx]').childElementCount, [...new Set(face)]];
      })()`);
      expect(!moved && h === 0 && x === 0, `it moved: h ${h}, x ${x}, drawn anew ${moved}`);
      expect(flying === 0, `${flying} things fly`);
      expect(quoted(face) === '["shut"]', `its eyes are ${quoted(face)}`);
      await finished(page);
    });
  });
}
