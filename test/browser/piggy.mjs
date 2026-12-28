// The piggy on its own: its drawing and its moves, stepped by hand in a page of the app.

// Cuts each act short at several moments and sends it to 40, and says what went wrong.
const STUCK = `(() => {
  const acts = {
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
    stroll: (p) => ((p.range = [-60, 200]), p.stroll()), rumble: (p) => ((p.build = -1), p.rumble()), jiggle: (p) => ((p.build = 1), p.jiggle()),
    ...Object.fromEntries(
      ['blep', 'wink', 'stretch', 'pirouette', 'twirl', 'peekaboo', 'juggle', 'gum', 'butterfly', 'sing', 'cool', 'sit', 'scratch',
        'boop', 'chaseTail', 'tap', 'huff', 'dazed', 'shakeOff', 'faint', 'oink', 'rain', 'munch', 'burp', 'flip', 'giggle'].map((name) => [name, (p) => p[name](1)]),
    ),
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
        const spin = p.pose.spin;
        if (steps === cut) {
          p.now(...p.go(40));
          sent = true;
        }
        p.tick(1 / 60);
        // Upside down, it turns the rest of the way as it falls, and is not upright at once.
        if (Math.abs(((p.pose.spin - spin + 540) % 360) - 180) > 60) wrong.push(name + ' cut at ' + cut + ': turns over in one step');
        held = p.h > 0.5 && Math.abs(p.h - last) < 0.001 ? held + 1 : 0;
        last = p.h;
        if (held === 4) wrong.push(name + ' cut at ' + cut + ': hangs in the air at ' + p.h.toFixed(1));
      }
      const where = name + ' cut at ' + cut + ': ';
      if (p.busy) wrong.push(where + 'never ends');
      if (p.perch) continue;
      // A walk of less than half a pixel is none, and how long an act takes varies from one time to the next.
      if (sent && Math.abs(p.x - 40) > 0.5) wrong.push(where + 'ends at x ' + p.x.toFixed(1) + ', not 40');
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

  const withPiggy = (dev, before) => open(dev.address, phone, false, before);

  await withState('usual', '', async (dev) => {
    await check('piggy no act leaves it in the air or short of where it was sent', async () => {
      const page = await withPiggy(dev);
      const wrong = await page.run(STUCK);
      expect(wrong.length === 0, wrong.join('\n'));
      await finished(page);
    });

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

    await check('piggy never writes what is already there', async () => {
      const page = await withPiggy(dev);
      const same = await page.run(`(() => {
        ${PIG}
        const seen = new MutationObserver(() => {});
        seen.observe(box, { subtree: true, attributes: true, attributeOldValue: true });
        const same = new Set();
        for (let step = 0; step < 600; step++) {
          if (step === 100) p.now(...p.go(80), ...p.dance());
          if (step === 250) p.wear('pirate');
          if (step === 300) p.build = -1;
          if (step === 400) p.mood = 'sleep';
          if (step === 500) p.wear('pyjamas');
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
