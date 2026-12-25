// The piggy under a hand, and how it is built and dressed: real touches where the browser decides what they
// become, and its clock stepped by hand for what follows.

const HELPERS = `
  window.pig_ = () => {
    const { pet, at } = budget.piggy;
    const own = document.querySelector('.pet')?.getBoundingClientRect();
    return { at, x: own && own.left + pet.x, y: own && own.top - pet.h, h: pet.h, busy: pet.busy, mood: pet.mood, face: pet.face,
      loose: document.querySelector('.pet')?.dataset.at === 'loose', n: document.querySelectorAll('.pet').length };
  };
  // Time passes at once, until it has nothing more to do, or for so many seconds. each() is what the app does meanwhile.
  window.pass_ = (seconds = 40) => {
    const { pet } = budget.piggy;
    pet.fidget = 1e9;
    for (let i = 0; i < seconds * 60; i++) {
      pet.each(1 / 60);
      pet.tick(1 / 60);
      if (seconds === 40 && !pet.busy && document.querySelector('.pet')?.dataset.at !== 'loose') return true;
    }
    return seconds !== 40;
  };
  // Which of its plays are begun from now on.
  window.told_ = [];
  window.listen_ = () => {
    const { pet } = budget.piggy;
    for (const name of ['boop', 'sneeze', 'shakeOff', 'peekaboo', 'chaseTail', 'tap', 'spill', 'moth', 'giggle', 'huff', 'faint', 'doff',
      'change', 'charge', 'release', 'bump', 'munch', 'burp', 'oink', 'rain', 'clamber', 'loseHat', 'findHat', 'dazed']) {
      const real = pet[name].bind(pet);
      pet[name] = (...given) => (told_.push(name), real(...given));
    }
  };
  // A tap by where it is on the piggy: across from its middle, and up from its feet.
  window.tap_ = (across, up) => {
    const el = document.querySelector('.pet');
    const { x, y } = pig_();
    const at = { bubbles: true, isPrimary: true, pointerId: 7, button: 0, detail: 1, clientX: x + across, clientY: y - up };
    el.dispatchEvent(new PointerEvent('pointerdown', at));
    el.dispatchEvent(new PointerEvent('pointerup', at));
    el.dispatchEvent(new MouseEvent('click', at));
  };
`;

const BAR_END = `Math.max(...[...document.querySelectorAll('.foot .bar i')].filter((i) => i.offsetWidth > 0).map((i) => i.getBoundingClientRect().right)) - 11`;

export default async function piggyTouch(helpers) {
  const { withState, check, open, phone, computer, finished, expect, pause, quoted, touchDrag } = helpers;

  // A page with the piggy standing in its place on an ordinary day, unless it is to be another.
  async function standing(dev, { size = phone, outfit = 'bare', before } = {}) {
    const page = await open(dev.address, size, false, before);
    await page.settled();
    await page.run(HELPERS);
    await page.run(`PiggyClothes.outfitFor = () => ${quoted(outfit)}, budget.piggy.pet.wear(${quoted(outfit)})`);
    // The page's own entrance comes first, and then its own.
    await page.run('budget.piggy.pet.each(1), budget.piggy.pet.each(0.3)');
    await page.until(`(pass_(), budget.piggy.at === 'bar' && !budget.piggy.entering && !budget.piggy.pet.busy)`, 'the piggy on the bar');
    await page.run('listen_()');
    return page;
  }
  const touch = (page, type, x, y) =>
    page.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y, id: 1 }] });
  // Taken by the middle and carried that far, and still in the hand.
  async function carry(page, dx, dy, steps = 8) {
    const { x, y } = await page.run('pig_()');
    await touch(page, 'touchStart', x, y - 20);
    for (let i = 1; i <= steps; i++) {
      await touch(page, 'touchMove', x + (dx * i) / steps, y - 20 + (dy * i) / steps);
      await pause(16);
    }
    return [x + dx, y - 20 + dy];
  }
  async function home(page, what) {
    const there = `budget.piggy.at === 'bar' && !budget.piggy.pet.busy && Math.abs(pig_().x - (${BAR_END})) < 2`;
    await page.until(`(pass_(), ${there})`, `the piggy home ${what}`);
    const now = await page.run('pig_()');
    expect(now.n === 1 && now.h === 0 && !now.loose, `${what} it is ${quoted(now)}`);
  }
  const figures = (page, change) =>
    page.run(`(() => { const next = JSON.parse(JSON.stringify(budget.view.page)); const n = next.period.now; ${change}; budget.apply(next); })()`);

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-touch picked up it hangs from the finger, falls onto what is under it, and climbs home on its own feet', async () => {
      const page = await standing(dev);
      const [x, y] = await carry(page, -150, 420);
      await page.run('pass_(0.6)');
      const held = await page.run('({ ...pig_(), ago: budget.view.ago, scrolled: budget.home.scrollTop, pulled: budget.pulled() })');
      // It hangs under the finger, by its scruff.
      expect(held.loose && Math.abs(held.x - x) < 6 && held.y > y + 30 && held.y < y + 60, `in the hand at ${x},${y} it is ${quoted(held)}`);
      expect(!held.ago && !held.scrolled && !held.pulled, `with it the page moved: ${quoted(held)}`);
      await pause(120);
      await touch(page, 'touchEnd');
      // How it gets back, step by step: how far up it goes in one go, and how far it goes sideways off the ground.
      const way = await page.run(`(() => {
        const { pet } = budget.piggy;
        pet.fidget = 1e9;
        const outer = document.querySelector('#app').getBoundingClientRect();
        let [rise, most, out, landed, stood] = [0, 0, 0, null, new Set()];
        let last = pig_().y;
        for (let i = 0; i < 2400 && (pet.busy || pig_().loose); i++) {
          pet.each(1 / 60);
          pet.tick(1 / 60);
          const now = pig_();
          rise = now.y < last - 0.01 ? rise + last - now.y : 0;
          most = Math.max(most, rise);
          last = now.y;
          if (now.x < outer.left + 15 || now.x > outer.right - 15) out++;
          if (Math.abs(now.h) < 0.01 && !pet.up) stood.add(Math.round(now.y));
          landed ??= Math.abs(now.h) < 0.01 ? now.y : null;
        }
        const rows = [...document.querySelectorAll('.buy, .paper, .foot .bar')].map((el) => Math.round(el.getBoundingClientRect().top));
        return { most, out, landed, stood: [...stood], rows };
      })()`);
      expect(way.rows.some((top) => Math.abs(top - way.landed) < 5), `it came down at ${way.landed}, on none of ${way.rows}`);
      expect(way.stood.length > 3, `on its way it stood only at ${way.stood}`);
      expect(way.most < 145, `it went up ${way.most} pixels in one go`);
      expect(!way.out, 'it left the app');
      expect((await page.run('told_')).includes('clamber'), 'it did not climb');
      await home(page, 'after it was put down');
      await finished(page);
    });

    await check('piggy-touch thrown hard it bounces off the wall, loses its hat, and has it on again at home', async () => {
      const page = await standing(dev, { outfit: 'winter' });
      const { x, y } = await page.run('pig_()');
      // Each touch says when it was, so that a slow machine throws it as hard as a quick one.
      const start = Date.now() / 1000;
      const flick = (type, i) =>
        page.send('Input.dispatchTouchEvent', {
          type, timestamp: start + i * 0.016,
          touchPoints: type === 'touchEnd' ? [] : [{ x: x - i * 62, y: y - 20 - i * 20, id: 1 }],
        });
      await flick('touchStart', 0);
      for (let i = 1; i <= 5; i++) await flick('touchMove', i);
      await flick('touchEnd', 6);
      const flight = await page.run(`(() => {
        const { pet } = budget.piggy;
        let [low, high, bare] = [1e9, -1e9, false];
        for (let i = 0; i < 150; i++) {
          pet.each(1 / 60);
          pet.tick(1 / 60);
          const { x } = pig_();
          [low, high] = [Math.min(low, x), Math.max(high, x)];
          bare ||= pet.lost;
        }
        return { low, high, bare };
      })()`);
      expect(flight.low >= 20 && flight.high <= phone.width - 20, `it flew from ${flight.low} to ${flight.high}`);
      expect(flight.bare, 'its hat stayed on');
      await home(page, 'after it was thrown');
      const hat = await page.run(`(pass_(2), [budget.piggy.pet.lost, budget.piggy.pet.hatH, budget.piggy.pet.outfit])`);
      expect(quoted(hat) === quoted([false, 0, 'winter']), `at home its hat is ${quoted(hat)}`);
      await finished(page);
    });

    await check('piggy-touch the page may go from under it, in the hand and out of it', async () => {
      const page = await standing(dev);
      for (const [go, back] of [[`budget.push('goals')`, 'budget.pop()'], [`document.querySelector('.buy').click()`, `document.querySelector('#sheet .shut').click()`]]) {
        for (const held of [true, false]) {
          await carry(page, -120, 260);
          if (!held) {
            await touch(page, 'touchEnd');
            await page.run('pass_(0.5)');
          }
          await page.run(go);
          await page.until(`(pass_(0.4), !pig_().loose)`, `it to let go as ${go}`);
          if (held) await touch(page, 'touchEnd');
          await page.run(back);
          await home(page, `after ${go}, ${held ? 'held' : 'let go'}`);
        }
      }
      await finished(page);
    });

    await check('piggy-touch each part of it answers a tap in its own way, and too many of them wear it out', async () => {
      const page = await standing(dev);
      for (const [part, across, up, play] of [
        ['snout', 0, 17, 'boop'], ['ear', 14, 38, 'shakeOff'], ['tail', 25, 17, 'chaseTail'], ['feet', 9, 4, 'tap'], ['slot', 0, 38, 'spill'],
      ]) {
        // Not one of a series.
        await pause(760);
        await page.run(`(told_.length = 0, tap_(${across}, ${up}), pass_(0.8))`);
        const told = await page.run('told_');
        expect(told[0] === play, `a tap on its ${part} makes it ${quoted(told)}, not ${play}`);
        await page.run('pass_()');
      }
      await pause(760);
      const told = await page.run(`(told_.length = 0, Array.from({ length: 11 }, () => tap_(12, 14)), told_)`);
      expect(told.join().startsWith('giggle,giggle,giggle,huff,faint'), `eleven taps in a row make it ${quoted(told)}`);
      await home(page, 'after it played dead');
      await finished(page);
    });

    await check('piggy-touch its hat is knocked up and comes down again, and the third time it dresses up', async () => {
      const page = await standing(dev, { outfit: 'winter' });
      for (const play of ['doff', 'doff', 'change']) {
        await pause(760);
        const [told, high] = await page.run(`(() => {
          told_.length = 0;
          tap_(0, 46);
          let high = 0;
          for (let i = 0; i < 60; i++) (budget.piggy.pet.tick(1 / 60), (high = Math.max(high, budget.piggy.pet.hatH)));
          return [told_, high];
        })()`);
        expect(told[0] === play, `it answers with ${quoted(told)}, not ${play}`);
        if (play === 'doff') expect(high > 25 && high < 60, `its hat goes ${high} pixels up`);
        await page.run('pass_()');
        expect((await page.run('budget.piggy.pet.hatH')) === 0, 'its hat is still in the air');
      }
      const costume = await page.run('budget.piggy.pet.outfit');
      expect(await page.run(`PiggyClothes.COSTUMES.includes(${quoted(costume)})`), `it is dressed up as ${costume}`);
      // The fun is over after a while.
      await page.run(`(() => { const real = performance.now.bind(performance); performance.now = () => real() + 100000; })()`);
      await page.until(`(pass_(1), budget.piggy.pet.outfit === 'winter')`, 'it to change back');
      await finished(page);
    });

    await check('piggy-touch held down it stores up a jump', async () => {
      const page = await standing(dev);
      const { x, y } = await page.run('pig_()');
      await touch(page, 'touchStart', x, y - 20);
      await page.until(`told_.includes('charge')`, 'it to brace itself');
      await page.run('pass_(2)');
      await touch(page, 'touchEnd');
      await page.until(`told_.includes('release')`, 'it to jump');
      const high = await page.run(`(() => { let high = 0; for (let i = 0; i < 60; i++) (budget.piggy.pet.tick(1 / 60), (high = Math.max(high, budget.piggy.pet.h))); return high; })()`);
      expect(high > 60 && high < 100, `it jumps ${high} pixels high`);
      await home(page, 'after its jump');
      await finished(page);
    });

    await check('piggy-touch it runs after a finger held on the blue, which moves nothing else, and a swipe is still a swipe', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      await touch(page, 'touchStart', 90, y - 50);
      await page.until('budget.piggy.led === true', 'it to be led');
      await page.run('pass_(3)');
      const there = await page.run('pig_()');
      expect(Math.abs(there.x - 90) < 30, `led to 90, it is at ${there.x}`);
      for (let i = 1; i <= 8; i++) {
        await touch(page, 'touchMove', 90 + i * 20, y - 50 + i * 6);
        await pause(16);
      }
      await page.run('pass_(2)');
      const led = await page.run('({ ...pig_(), ago: budget.view.ago, scrolled: budget.home.scrollTop, pulled: budget.pulled() })');
      expect(Math.abs(led.x - 250) < 30, `led on to 250, it is at ${led.x}`);
      expect(!led.ago && !led.scrolled && !led.pulled, `the page went with the finger: ${quoted(led)}`);
      await touch(page, 'touchEnd');
      await home(page, 'once the finger has gone');
      await touchDrag(page, 80, y - 70, 220, 0, 5);
      await page.until('budget.view.ago === 1', 'a swipe to turn the week');
      expect(!(await page.run('budget.piggy.led')), 'it is led by a swipe');
      await finished(page);
    });

    await check('piggy-touch it eats what a double tap drops, and knocks something out of the balance', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      const tapAt = async (x, at) => {
        await touch(page, 'touchStart', x, at);
        await touch(page, 'touchEnd');
      };
      await tapAt(200, y - 40);
      await tapAt(200, y - 40);
      await page.until(`(pass_(3), told_.includes('munch'))`, 'it to eat');
      await home(page, 'after its meal');
      const [bx, by] = await page.run(`(() => { told_.length = 0; const b = document.querySelector('.cap .big .num').getBoundingClientRect(); return [b.left + 50, b.top + b.height / 2]; })()`);
      await pause(400);
      await tapAt(bx, by);
      await page.until(`(pass_(3), told_.includes('bump') && told_.includes('munch'))`, 'it to knock at the balance and eat');
      expect(!(await page.run('document.querySelector("#sheet:not([hidden])") || budget.stack.length')), 'the tap opened something');
      await home(page, 'after the balance');
      await finished(page);
    });

    await check('piggy-touch it knows a word, but not while somebody types it into a field', async () => {
      const page = await standing(dev);
      const type = (word, into) =>
        page.run(`[...${quoted(word)}].forEach((key) => (${into}).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true })))`);
      await page.run(`document.querySelector('.week').append(document.createElement('input'))`);
      await type('oink', `document.querySelector('.week > input')`);
      expect(!(await page.run('told_')).length, 'typed into a field, it is heard');
      await type('oink', 'document.body');
      expect((await page.run('told_')).includes('oink'), 'it does not hear its word');
      await home(page, 'after its word');
      await finished(page);
    });

    await check('piggy-touch with motion turned down no hand moves it', async () => {
      const calm = (page) => page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const page = await open(dev.address, phone, false, calm);
      await page.settled();
      await page.run(HELPERS);
      await page.until(`budget.piggy.at === 'bar'`, 'the piggy on the bar');
      const before = await page.run('pig_()');
      await carry(page, -120, -60);
      await touch(page, 'touchEnd');
      await page.run('tap_(12, 14)');
      const after = await page.run('(pass_(1), pig_())');
      expect(after.x === before.x && after.y === before.y && !after.busy && !after.loose, `it went from ${quoted(before)} to ${quoted(after)}`);
      expect((await page.run('budget.view.ago')) === 0, 'the drag on it turned the week');
      await finished(page);
    });

    await check('piggy-touch thrown about a wide window it finds its way home too', async () => {
      const page = await standing(dev, { size: computer });
      const { x, y } = await page.run('pig_()');
      const mouse = (type, mx, my) => page.send('Input.dispatchMouseEvent', { type, x: mx, y: my, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1 });
      await mouse('mousePressed', x, y - 20);
      for (let i = 1; i <= 8; i++) await mouse('mouseMoved', x + i * 60, y - 20 - i * 30);
      await mouse('mouseReleased', x + 480, y - 260);
      expect(await page.run('pig_().loose'), 'the mouse did not take it');
      await home(page, 'in a wide window');
      await finished(page);
    });

    // ---- how it is built and dressed

    await check('piggy-touch it is starved when the money runs out and fat when there is plenty, by the budget and not by the amount', async () => {
      const page = await standing(dev);
      const build = async (change) => {
        await figures(page, change);
        await page.run('pass_(3)');
        return page.run(`(() => {
          const { pet } = budget.piggy;
          const shown = (part) => pet.parts[part][0].style.display !== 'none' && pet.parts[part][0].getAttribute('display') !== 'none';
          return { build: pet.build, wide: pet.wide, ribs: shown('ribs'), chins: shown('chins') };
        })()`);
      };
      const money = (left, extra, kind, times = 1) =>
        `next.period.budget = ${13500 * times}; n.budgetLeft = ${left * times}; n.extra = ${extra * times}; n.pace = { ...n.pace, kind: ${quoted(kind)}, runsOut: next.period.last, daysBefore: 1 }`;
      const usual = await build(money(13500, 0, 'left'));
      const gone = await build(money(0, 0, 'spent'));
      const rich = await build(money(13500, 13500 * 14, 'left'));
      expect(Math.abs(usual.build) < 0.01 && !usual.ribs && !usual.chins, `with its budget whole it is ${quoted(usual)}`);
      expect(gone.build === -1 && gone.ribs && gone.wide < 19, `with nothing left it is ${quoted(gone)}`);
      expect(rich.build === 1 && rich.chins && rich.wide > 30, `with 14 budgets to spare it is ${quoted(rich)}`);
      const more = await build(money(13500, 13500 * 2, 'left'));
      const same = await build(money(13500, 13500 * 2, 'left', 430));
      expect(more.build > 0.4 && more.build < 0.8 && more.build === same.build, `the same in another currency it is ${same.build}, not ${more.build}`);
      const saver = await build(money(900, 0, 'left'));
      expect(saver.build === 0, `with little left that will do, it is ${quoted(saver)}`);
      const none = await build('next.period.budget = null; n.budgetLeft = 0');
      expect(none.build === 0, `with no budget it is ${quoted(none)}`);
      await finished(page);
    });

    await check('piggy-touch it dresses for the hour, the day and the page', async () => {
      const page = await open(dev.address, phone);
      const wrong = await page.run(`(() => {
        const { outfitFor, isEaster, OUTFITS, COSTUMES, HATS, SPECS, CAPES } = PiggyClothes;
        const wrong = [];
        for (const [when, place, want] of [
          ['2027-06-16T23:00', 'bar', 'teddies'], ['2027-06-17T06:59', 'cap', 'pyjamas'], ['2027-12-25T23:30', 'bar', 'pyjamas'],
          ['2027-06-16T12:00', 'bar', 'bare'], ['2027-06-16T12:00', 'goals', 'builder'], ['2027-06-16T12:00', 'trends', 'sleuth'],
          ['2027-06-16T12:00', 'sheet', 'reader'], ['2027-06-14T09:00', 'bar', 'monday'], ['2027-06-14T13:00', 'bar', 'bare'],
          ['2027-01-09T12:00', 'bar', 'winter'], ['2027-04-10T12:00', 'bar', 'spring'], ['2027-07-10T12:00', 'bar', 'summer'],
          ['2027-10-09T12:00', 'bar', 'autumn'], ['2027-12-25T12:00', 'goals', 'christmas'], ['2027-12-31T12:00', 'bar', 'newyear'],
          ['2028-01-01T12:00', 'bar', 'newyear'], ['2027-02-14T12:00', 'bar', 'valentine'], ['2027-10-31T12:00', 'bar', 'halloween'],
          ['2027-03-28T12:00', 'bar', 'easter'], ['2027-03-29T12:00', 'bar', 'easter'], ['2027-03-30T12:00', 'bar', 'bare'],
        ]) {
          const got = outfitFor(new Date(when), place);
          if (got !== want) wrong.push(when + ' at ' + place + ': ' + got + ', not ' + want);
        }
        for (const day of ['2024-03-31', '2025-04-20', '2026-04-05', '2038-04-25']) if (!isEaster(new Date(day + 'T12:00'))) wrong.push(day + ' is no Easter');
        for (const name of COSTUMES) if (!OUTFITS[name]) wrong.push('no such costume: ' + name);
        const p = new Piggy(document.body.appendChild(document.createElement('div')));
        for (const [name, wears] of Object.entries(OUTFITS)) {
          for (const [kind, all] of [['hat', HATS], ['specs', SPECS], ['cape', CAPES]])
            if (wears[kind] && wears[kind] !== 'nightcap' && !all[wears[kind]]) wrong.push(name + ' has no ' + kind);
          p.wear(name);
          for (const turn of [0, 1, 2, 3, 4.5, 6]) {
            p.pose.yaw = turn;
            p.paint();
          }
          const drawn = p.svg.outerHTML;
          if (/undefined|NaN/.test(drawn)) wrong.push(name + ' is drawn with ' + /.{30}(undefined|NaN).{10}/.exec(drawn)?.[0]);
          for (const [, id] of drawn.matchAll(/url\\(#(\\w+)\\)/g)) if (!p.svg.querySelector('#' + id) && !id.endsWith('t')) wrong.push(name + ' has no ' + id);
        }
        return wrong;
      })()`);
      expect(!wrong.length, wrong.join('\n'));
      await finished(page);
    });

    await check('piggy-touch its ways of its own are never in the way of the page: no words, no new alerts, nothing to tab to', async () => {
      const page = await standing(dev, { outfit: 'christmas' });
      const found = await page.run(`(() => {
        const pet = document.querySelector('.pet');
        return { hidden: pet.getAttribute('aria-hidden'), text: pet.textContent, stops: pet.shadowRoot.querySelectorAll('a, button, input, [tabindex]').length };
      })()`);
      expect(quoted(found) === quoted({ hidden: 'true', text: '', stops: 0 }), quoted(found));
      await finished(page);
    });
  });
}
