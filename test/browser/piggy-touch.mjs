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
  // A finger that comes down now, that far from the middle of its feet, and what it does so many milliseconds later: in
  // its own time, whatever the machine takes for it.
  window.finger_ = () => {
    const { x, y } = pig_();
    const start = performance.now();
    return (type, across, up, ms = 0) => {
      const e = new PointerEvent(type, { bubbles: true, composed: true, isPrimary: true, pointerId: 7, button: 0, clientX: x + across, clientY: y - up });
      Object.defineProperty(e, 'timeStamp', { value: start + ms });
      document.querySelector('.pet').dispatchEvent(e);
    };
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
  // A finger that comes and goes at once, so many times, sent in one go and by its own time: with a busy machine between
  // the two, it would be a finger held there.
  const tapAt = (page, x, y, times = 1) => {
    const start = Date.now() / 1000;
    return Promise.all(Array.from({ length: times * 2 }, (_, i) =>
      page.send('Input.dispatchTouchEvent', { type: i % 2 ? 'touchEnd' : 'touchStart', timestamp: start + i * 0.04, touchPoints: i % 2 ? [] : [{ x, y, id: 1 }] })));
  };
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
  // New figures that change its size are played: until then it keeps the look it had.
  const changed = (page) =>
    page.until(`(pass_(1), (({ pet }) => !pet.keeps && pet.asked === undefined && !pet.busy)(budget.piggy))`, 'it to take its new size');

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-touch picked up it hangs from the finger, falls onto what is under it, and climbs home on its own feet', async () => {
      const page = await standing(dev);
      // Let go above the third row, the last that is there on any day.
      const [x, y] = await carry(page, -150, 340);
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
      // The first two bring a trick each, some of which are noted too.
      expect(told.join().includes('giggle,giggle,giggle,huff,faint'), `eleven taps in a row make it ${quoted(told)}`);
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

    await check('piggy-touch rubbed by a finger it is stroked, and stores up no jump', async () => {
      const page = await standing(dev);
      await page.run(`(() => { const { pet } = budget.piggy; const real = pet.love.bind(pet); pet.love = () => (told_.push('love'), real()); })()`);
      const { x, y } = await page.run('pig_()');
      const start = Date.now();
      await touch(page, 'touchStart', x, y - 20);
      for (let side = 1; Date.now() - start < 640; side = -side) {
        await touch(page, 'touchMove', x + 18 * side, y - 20);
        await pause(120);
      }
      await touch(page, 'touchEnd');
      const told = await page.run('told_');
      expect(told.includes('love') && !told.includes('charge') && !told.includes('release'), `rubbed, it is ${quoted(told)}`);
      await finished(page);
    });

    await check('piggy-touch stroked slowly, the jump it began to store up gives way to the stroke', async () => {
      const page = await standing(dev);
      await page.run(`(() => { const { pet } = budget.piggy; const real = pet.love.bind(pet); pet.love = () => (told_.push('love'), real()); })()`);
      const { x, y } = await page.run('pig_()');
      await touch(page, 'touchStart', x, y - 20);
      await page.until(`told_.includes('charge')`, 'it to store up a jump');
      for (let i = 1; i <= 14; i++) {
        await touch(page, 'touchMove', x + 12 * Math.sin(i), y - 20);
        await pause(30);
      }
      const told = await page.run('told_');
      await touch(page, 'touchEnd');
      expect(told.includes('love') && !(await page.run('told_')).includes('release'), `stroked slowly, it is ${quoted(told)}`);
      await finished(page);
    });

    await check('piggy-touch held by a hand that trembles it still stores up its jump, for as long as it is held', async () => {
      const page = await standing(dev);
      await page.run(`(() => {
        const { pet } = budget.piggy;
        const real = pet.love.bind(pet);
        pet.love = () => (told_.push('love'), real());
        window.hand_ = finger_();
        hand_('pointerdown', 0, 20);
      })()`);
      await page.until(`told_.includes('charge')`, 'it to store up a jump');
      const told = await page.run(`(() => {
        for (let i = 1; i <= 240; i++) hand_('pointermove', i % 2, 20, 300 + i * 16);
        hand_('pointerup', 0, 20, 4200);
        return told_;
      })()`);
      expect(told.includes('release') && !told.includes('love'), `held, it is ${quoted(told)}`);
      await finished(page);
    });

    await check('piggy-touch let go with its body across the bar it comes down on the bar, and below it, it falls', async () => {
      const page = await standing(dev);
      const lowest = async (dy) => {
        await carry(page, -90, dy);
        await page.run('pass_(0.6)');
        // Held still before it is let go, so that it is dropped and not thrown.
        await pause(120);
        await touch(page, 'touchEnd');
        const low = await page.run(`(() => {
          const bar = document.querySelector('.foot .bar').getBoundingClientRect().top;
          const held = pig_().y - bar;
          let low = -1e9;
          for (let i = 0; i < 60; i++) (budget.piggy.pet.each(1 / 60), budget.piggy.pet.tick(1 / 60), (low = Math.max(low, pig_().y - bar)));
          return { held, low, ends: pig_().y - bar };
        })()`);
        await page.until(`(pass_(), budget.piggy.at === 'bar' && !budget.piggy.pet.busy)`, 'it on the bar');
        return low;
      };
      const aside = await lowest(0);
      expect(aside.held > 10 && aside.low < aside.held + 1 && Math.abs(aside.ends) < 2, `let go at the height of the bar it is ${quoted(aside)}`);
      const below = await lowest(90);
      expect(below.low > below.held + 5, `let go below the bar it is ${quoted(below)}`);
      await finished(page);
    });

    await check('piggy-touch a tap on what it holds up is answered, and a touch anywhere else makes it drop it', async () => {
      const page = await standing(dev);
      await page.run(`budget.piggy.play((pet) => pet.nears('cup', 0.9))`);
      await page.until(`(pass_(0.2), budget.piggy.pet.coaching?.ready)`, 'it to hold up its card');
      const [px, py] = await page.run(`(() => {
        budget.piggy.pet.running = false;
        const root = document.querySelector('.pet').shadowRoot;
        // Well inside it, since a touch on an edge may be given to what is beside it.
        const found = [];
        for (const el of root.querySelectorAll('[data-hit=prop]')) {
          const own = el.getBoundingClientRect();
          for (let y = own.top; y < own.bottom; y += 2) for (let x = own.left; x < own.right; x += 2) {
            if (root.elementFromPoint(x, y)?.closest('[data-hit]')?.dataset.hit === 'prop') found.push([x, y]);
          }
        }
        return found[found.length >> 1];
      })()`);
      const tap = async (x, y) => {
        await touch(page, 'touchStart', x, y);
        await touch(page, 'touchEnd');
      };
      await tap(px, py);
      await page.until('budget.piggy.pet.coaching?.asked === 1', 'it to argue its case');
      const { x, y } = await page.run('pig_()');
      // Low on its side, where it holds nothing.
      await tap(x + 14, y - 8);
      await page.until('!budget.piggy.pet.coaching', 'it to let go of everything');
      await finished(page);
    });

    await check('piggy-touch very fat and dropped on the bar, it lies on the bar, which sinks under it', async () => {
      const page = await standing(dev);
      await figures(page, `next.period.budget = 13500; n.budgetLeft = 13500; n.extra = 13500 * 14; n.pace = { ...n.pace, kind: 'left' }`);
      await changed(page);
      await carry(page, -100, -110);
      // Held still before it is let go, so that it is dropped and not thrown.
      await pause(120);
      await page.run(`(() => {
        const { pet } = budget.piggy;
        const real = pet.trod;
        window.sunk_ = [];
        pet.trod = (deep, time) => (real(deep, time), sunk_.push(document.querySelector('.foot .bar').getAnimations().length));
      })()`);
      await touch(page, 'touchEnd');
      await page.until(`sunk_.length && pig_().loose && pig_().face === 'happy' && pig_().h === 0`, 'it to come to rest');
      const off = await page.run(`(async () => {
        const { pet } = budget.piggy;
        const bar = document.querySelector('.foot .bar');
        pet.running = false;
        await Promise.all(bar.getAnimations().map((a) => a.finished));
        for (let i = 0; i < 90 && pig_().face !== 'wow'; i++) pet.tick(1 / 60);
        pet.each(1 / 60);
        pet.tick(1 / 60);
        return { off: pig_().y - bar.getBoundingClientRect().top, loose: pig_().loose, moved: sunk_[0] };
      })()`);
      expect(off.loose && off.moved > 0 && Math.abs(off.off) < 0.5, `at rest it is ${quoted(off)}`);
      await finished(page);
    });

    await check('piggy-touch a leg pulled off a skeleton comes back', async () => {
      const page = await standing(dev);
      await figures(page, `next.period.budget = 13500; n.budgetLeft = 0; n.pace = { ...n.pace, kind: 'spent' }`);
      await changed(page);
      const { x, y } = await page.run('pig_()');
      await touch(page, 'touchStart', x - 9, y - 4);
      for (let i = 1; i <= 6; i++) await touch(page, 'touchMove', x - 9 - i * 12, y - 4 - i * 6);
      expect(await page.run('Object.values(budget.piggy.pet.pieces).some((piece) => piece.off)'), 'no leg came off in the hand');
      await page.run('pass_(0.5)');
      await touch(page, 'touchEnd');
      await page.until(`(pass_(1), !Object.values(budget.piggy.pet.pieces).some((piece) => piece.off))`, 'it to have its leg back');
      await finished(page);
    });

    await check('piggy-touch one tap on the blue is told as one, and two of them as none', async () => {
      const page = await standing(dev);
      await page.run('(window.blues_ = 0, budget.piggy.blue = () => blues_++)');
      const { y } = await page.run('pig_()');
      await tapAt(page, 200, y - 40);
      await page.until('blues_ === 1', 'the one tap to be told');
      await pause(400);
      await tapAt(page, 200, y - 40, 2);
      await pause(450);
      expect((await page.run('blues_')) === 1, `after two taps it was told ${await page.run('blues_')} times`);
      await finished(page);
    });

    await check('piggy-touch with motion turned down two taps still feed it, and nothing falls', async () => {
      const calm = (page) => page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const page = await open(dev.address, phone, false, calm);
      await page.settled();
      await page.run(HELPERS);
      await page.until(`budget.piggy.at === 'bar'`, 'the piggy on the bar');
      const before = await page.run('budget.piggy.pet.B.x');
      const { y } = await page.run('pig_()');
      await tapAt(page, 200, y - 40, 2);
      await page.until(`budget.piggy.pet.face === 'happy' && budget.piggy.pet.B.x > ${before} + 0.1`, 'it to look fed');
      const left = await page.run('({ food: budget.piggy.pet.bits.length, busy: budget.piggy.pet.busy })');
      expect(!left.food && !left.busy, `fed, it is ${quoted(left)}`);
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
      await touchDrag(page, 300, y - 70, -220, 0, 5);
      await page.until(`budget.deck.id === 'worth' && !budget.deck.moving`, 'a swipe to move to what they have');
      expect(!(await page.run('budget.piggy.led')), 'it is led by a swipe');
      await finished(page);
    });

    await check('piggy-touch it eats what a double tap drops, and knocks something out of the balance', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      await tapAt(page, 200, y - 40, 2);
      await page.until(`(pass_(3), told_.includes('munch'))`, 'it to eat');
      await home(page, 'after its meal');
      const [bx, by] = await page.run(`(() => { told_.length = 0; const b = document.querySelector('.cap .big .num').getBoundingClientRect(); return [b.left + 50, b.top + b.height / 2]; })()`);
      await page.until(`(pass_(), budget.piggy.hands.place === 'bar' && !budget.piggy.pet.busy && budget.piggy.pet.mood === 'fine')`, 'it at rest');
      await tapAt(page, bx, by);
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

    await check('piggy-touch let go at the very bottom of the screen it lands on the floor of the app', async () => {
      const page = await standing(dev);
      const { x, y } = await page.run('pig_()');
      await carry(page, 60 - x, phone.height - 2 - (y - 20));
      await page.run('pass_(0.5)');
      const floor = await page.run(`document.querySelector('#app').getBoundingClientRect().bottom - 4`);
      const held = await page.run('pig_()');
      expect(held.loose && held.y < floor + 3, `held at the bottom, its feet are at ${held.y}, and the floor at ${floor}`);
      await pause(120);
      await touch(page, 'touchEnd');
      await page.run('pass_(1.5)');
      const fell = await page.run('pig_()');
      expect(fell.y < floor + 3, `let go there, it is at ${fell.y}, and the floor at ${floor}`);
      await home(page, 'from the very bottom');
      await finished(page);
    });

    await check('piggy-touch a second finger does not leave it led for ever, nor the page stuck', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      await touch(page, 'touchStart', 90, y - 50);
      await page.until('budget.piggy.led === true', 'it to be led');
      const two = [{ x: 90, y: y - 50, id: 1 }, { x: 200, y: 600, id: 2 }];
      await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: two });
      await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      await page.until('!budget.piggy.led', 'it to be let go');
      await home(page, 'after two fingers');
      await finished(page);
    });

    await check('piggy-touch on its way home nothing keeps it from getting there', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      await carry(page, -150, 420);
      await pause(120);
      await touch(page, 'touchEnd');
      await page.run('pass_(1.6)');
      expect(await page.run('pig_().loose'), 'it is home already');
      const [bx, by] = await page.run(`(() => { const b = document.querySelector('.cap .big .num').getBoundingClientRect(); return [b.left + 50, b.top + b.height / 2]; })()`);
      for (const [at, high] of [[bx, by], [bx, by], [200, y - 12], [200, y - 12]]) {
        await touch(page, 'touchStart', at, high);
        await touch(page, 'touchEnd');
      }
      await page.run(`[...'oink'].forEach((key) => document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true })))`);
      await touch(page, 'touchStart', 90, y - 50);
      await pause(400);
      expect(!(await page.run('budget.piggy.led')), 'loose, it can be led');
      await touch(page, 'touchEnd');
      expect(!(await page.run(`told_.some((name) => ['munch', 'bump', 'oink'].includes(name))`)), `loose, it plays: ${await page.run('told_')}`);
      await home(page, 'whatever was tapped meanwhile');
      await finished(page);
    });

    await check('piggy-touch on its back far below the bar it gets up where it lies, and it lands but once', async () => {
      const page = await standing(dev);
      const wrong = await page.run(`(() => {
        const wrong = [];
        const box = document.body.appendChild(document.createElement('div'));
        for (let i = 0; i < 120; i++) {
          const p = new Piggy(box);
          p.fidget = p.blink = 1e9;
          let landed = 0;
          p.h = 40;
          p.x = 0;
          p.seize(...p.thrown(300 + i * 9, 200 + i * 3, { walls: [-150, 150], floor: (x, h, was) => (h <= -300 && was >= -300.5 ? -300 : null), then: () => (landed++, []) }));
          let highest = -1e9, down = false;
          // Steps as uneven as those of a real screen.
          for (let k = 0; k < 900 && p.busy; k++) {
            p.tick(0.0111 + ((k * 7919 + i * 104729) % 97) / 14000);
            if (Math.abs(p.pose.spin) > 100 && p.under === -300 && p.queue.length && !p.up) down = true;
            if (down) highest = Math.max(highest, p.h);
          }
          if (landed !== 1) wrong.push('throw ' + i + ' lands ' + landed + ' times');
          if (highest > -240) wrong.push('throw ' + i + ' gets up at ' + highest);
        }
        box.remove();
        return wrong;
      })()`);
      expect(!wrong.length, wrong.slice(0, 5).join('\n'));
      await finished(page);
    });

    await check('piggy-touch a hat lost on the way is on again when it is fetched, and food left behind is forgotten', async () => {
      const page = await standing(dev, { outfit: 'winter' });
      await carry(page, -120, 300);
      await touch(page, 'touchEnd');
      await page.run('budget.piggy.pet.loseHat(300, 300)');
      expect(await page.run('budget.piggy.pet.lost'), 'it has its hat on');
      await page.run(`budget.push('goals')`);
      await page.until(`(pass_(0.4), budget.piggy.at === 'goals')`, 'it on the goals');
      expect(!(await page.run('budget.piggy.pet.lost')), 'on the goals it is still without its hat');
      await page.run('budget.pop()');
      await home(page, 'from the goals');
      // Six acorns fall, and it is called away before it has eaten one.
      const { y } = await page.run('pig_()');
      await page.until(`!!document.elementFromPoint(200, ${y - 40})?.closest('.hero')`, 'home on top');
      for (let i = 0; i < 12; i++) {
        await touch(page, 'touchStart', 60 + (i >> 1) * 12, y - 40);
        await touch(page, 'touchEnd');
      }
      await page.run(`budget.push('goals')`);
      await page.until(`(pass_(0.4), budget.piggy.at === 'goals')`, 'it on the goals');
      await page.run('budget.pop()');
      await home(page, 'from the goals, unfed');
      // The page that has gone may still be sliding away over it.
      await page.until(`!!document.elementFromPoint(200, ${y - 40})?.closest('.hero')`, 'home on top');
      await page.run('told_.length = 0');
      await pause(400);
      await tapAt(page, 200, y - 40, 2);
      await page.until(`(pass_(3), told_.includes('munch'))`, 'it to eat');
      await home(page, 'after its meal');
      expect((await page.run(`told_.filter((name) => name === 'munch').length`)) === 1, `one acorn makes it ${quoted(await page.run('told_'))}`);
      await finished(page);
    });

    await check('piggy-touch however fast it is tapped over a sheet, it hangs there in the end', async () => {
      const page = await standing(dev);
      await page.run(`document.querySelector('.buy').click()`);
      await page.until(`(pass_(1), budget.piggy.at === 'sheet' && budget.piggy.pet.perch && !budget.piggy.pet.busy)`, 'it on the sheet');
      for (let i = 0; i < 9; i++) await page.run(`(document.querySelector('.pet').click(), pass_(0.13))`);
      await page.run('pass_(6)');
      const over = await page.run('[budget.piggy.pet.perch, budget.piggy.pet.clip, Math.abs(budget.piggy.pet.h - budget.piggy.pet.peek) < 3]');
      expect(quoted(over) === quoted([true, true, true]), `after nine taps, perched, clipped and at its height: ${quoted(over)}`);
      await finished(page);
    });

    await check('piggy-touch every hat can be knocked up, the nightcap too, and the wind of the page does it as well', async () => {
      const page = await standing(dev, { outfit: 'pyjamas' });
      const up = await page.run(`(() => { tap_(0, 46); let high = 0; for (let i = 0; i < 60; i++) (budget.piggy.pet.tick(1 / 60), (high = Math.max(high, budget.piggy.pet.hatH))); return high; })()`);
      expect(up > 25, `tapped, its nightcap goes ${up} pixels up`);
      await page.run('pass_()');
      const blown = await page.run(`(() => {
        const { pet } = budget.piggy;
        const at = performance.now();
        for (const [top, t] of [[0, 0], [60, 16], [120, 32]]) {
          Object.defineProperty(budget.home, 'scrollTop', { configurable: true, get: () => top, set() {} });
          const e = new Event('scroll');
          Object.defineProperty(e, 'timeStamp', { value: at + t });
          budget.home.dispatchEvent(e);
        }
        delete budget.home.scrollTop;
        let high = 0;
        for (let i = 0; i < 30; i++) (pet.tick(1 / 60), (high = Math.max(high, pet.hatH)));
        return high;
      })()`);
      expect(blown > 1 && blown < 12, `the page rushing by lifts it ${blown} pixels`);
      await finished(page);
    });

    // Touches that say when they were, so that a slow machine swipes as quickly as a quick one.
    const swipe = async (page, points, every = 0.03) => {
      const start = Date.now() / 1000;
      for (const [i, [x, y]] of [...points, null].map((point, i) => [i, point || [0, 0]])) {
        const type = i === 0 ? 'touchStart' : i === points.length ? 'touchEnd' : 'touchMove';
        await page.send('Input.dispatchTouchEvent', { type, timestamp: start + i * every, touchPoints: type === 'touchEnd' ? [] : [{ x, y, id: 1 }] });
      }
    };
    // Home wherever along the bar it came to stand.
    const onBar = (page, what) => page.until(`(pass_(), budget.piggy.at === 'bar' && !budget.piggy.pet.busy && !pig_().loose)`, `it on the bar ${what}`);
    // Its size by the figures, and the plays of these names noted.
    async function built(dev, left, extra, kind, names) {
      const page = await standing(dev);
      await figures(page, `next.period.budget = 13500; n.budgetLeft = ${left}; n.extra = ${extra}; n.pace = { ...n.pace, kind: ${quoted(kind)}, runsOut: next.period.last, daysBefore: 1 }`);
      await changed(page);
      await page.run('pass_(3)');
      await page.run(`${quoted(names)}.forEach((name) => { const real = budget.piggy.pet[name].bind(budget.piggy.pet); budget.piggy.pet[name] = (...given) => (told_.push(name), real(...given)); }), told_.length = 0`);
      return page;
    }

    await check('piggy-touch fed while starving, a tap is a hug, however far the meal has filled it out', async () => {
      const page = await standing(dev);
      const hugged = await page.run(`(() => {
        const { pet } = budget.piggy;
        pet.build = pet.B.x = -0.35;
        pet.thanks = pet.t + 4;
        let hugs = 0;
        const real = pet.hugs.bind(pet);
        pet.hugs = (at) => (hugs++, real(at));
        tap_(0, 17);
        return hugs;
      })()`);
      expect(hugged === 1, `a tap after its meal brings ${hugged} hugs`);
      await finished(page);
    });

    await check('piggy-touch the fattest, tapped on its back, gets up where it lies', async () => {
      const page = await built(dev, 13500, 13500 * 14, 'left', []);
      const { x, y } = await page.run('pig_()');
      await swipe(page, [0, 1, 2, 3, 4, 5].map((i) => [x - i * 40, y - 20 - i * 30]), 0.016);
      await page.until(`(pass_(0.2), Math.abs(budget.piggy.pet.h - budget.piggy.pet.under - 2.6) < 0.01)`, 'it on its back');
      await page.run('pass_(1)');
      const lay = await page.run('pig_()');
      await swipe(page, [[lay.x, lay.y - 20]]);
      const low = await page.run(`(() => {
        const { pet } = budget.piggy;
        let low = -1e9;
        for (let i = 0; i < 60; i++) (pet.each(1 / 60), pet.tick(1 / 60), (low = Math.max(low, pig_().y)));
        return low;
      })()`);
      expect(low < lay.y + 10, `lying at ${lay.y}, tapped it falls to ${low}`);
      await onBar(page, 'after it was helped up');
      await finished(page);
    });

    await check('piggy-touch rubbed to and fro over its whole body it is stroked where it stands, until it is carried off', async () => {
      for (const [left, extra, kind] of [[13500, 0, 'left'], [900, 27000, 'use-extra'], [0, 0, 'spent']]) {
        const page = await built(dev, left, extra, kind, ['love', 'strikes']);
        for (const [way, far, pass] of [['across', 30, 350], ['across', 45, 700], ['up and down', 30, 700], ['across', 44, 180]]) {
          await page.run('(pass_(), told_.length = 0)');
          const rubbed = await page.run(`(() => {
            const hand = finger_();
            const to = (ms) => ${far} * Math.sin((Math.PI * ms) / ${pass});
            const at = (ms) => (${quoted(way)} === 'across' ? [to(ms), 20] : [0, 20 + to(ms)]);
            hand('pointerdown', ...at(0));
            for (let ms = 16; ms < ${pass * 4}; ms += 16) hand('pointermove', ...at(ms), ms);
            const stands = !pig_().loose;
            // Away with it.
            for (let i = 1; i <= 8; i++) hand('pointermove', -i * 15, 20 + i * 10, ${pass * 4} + i * 40);
            const taken = pig_().loose;
            hand('pointerup', -120, 100, ${pass * 4} + 700);
            return { stands, taken, told: told_ };
          })()`);
          const { stands, taken, told } = rubbed;
          expect(stands && told.includes('love') && !told.includes('release'), `${kind}: rubbed ${far} ${way} it is ${quoted(rubbed)}`);
          if (kind === 'spent' && way === 'across') expect(told.includes('strikes'), `its ribs do not play: ${quoted(told)}`);
          expect(taken, `${kind}: rubbed ${far} ${way} and carried off, it stays`);
          await onBar(page, 'after it was carried off');
        }
        await finished(page);
      }
    });

    await check('piggy-touch led by a finger, a starving one and a skeleton are slower, jump lower and never smile, from the first step to the last', async () => {
      const led = {};
      for (const [left, extra, kind] of [[13500, 0, 'left'], [900, 27000, 'use-extra'], [0, 0, 'spent']]) {
        const page = await built(dev, left, extra, kind, ['heart']);
        await page.run(`(() => {
          const { pet } = budget.piggy;
          // No two of its plays are quite alike, but these are to be compared.
          pet.vary = () => {};
          pet.tempo = 1;
          const drawn = pet.bony ? pet.bones.own : pet;
          const shown = (els, key) => els.filter((el) => el.style.display !== 'none').map((el) => el.dataset[key]);
          window.led_ = { looks: new Set(), fastest: 0, highest: 0 };
          const tick = pet.tick.bind(pet);
          pet.tick = (dt) => {
            const { x, h } = pet;
            tick(dt);
            for (const look of [...shown(drawn.faces, 'f'), ...shown(drawn.lips, 'm')]) led_.looks.add(look);
            if (!h && !pet.h) led_.fastest = Math.max(led_.fastest, Math.abs(pet.x - x) / dt);
            led_.highest = Math.max(led_.highest, pet.h);
          };
          const { y } = pig_();
          window.point_ = (type, x) => document.querySelector('.hero').dispatchEvent(new PointerEvent(type, { bubbles: true, isPrimary: true, pointerId: 7, button: 0, clientX: x, clientY: y - 52 }));
          point_('pointerdown', 60);
        })()`);
        await page.until('budget.piggy.led === true', 'it to be led');
        // To one end and the other, some time under the finger at each, and let go.
        led[kind] = await page.run(`(pass_(6), point_('pointermove', 320), pass_(6), point_('pointerup', 320), pass_(),
          { ...led_, looks: [...led_.looks], hearts: told_.filter((name) => name === 'heart').length })`);
        await finished(page);
      }
      const { left: usual, 'use-extra': starving, spent: skeleton } = led;
      expect(['happy', 'star', 'love'].every((look) => usual.looks.includes(look)), `at its usual size it looks ${quoted(usual.looks)}`);
      for (const [name, one] of Object.entries({ starving, skeleton })) {
        const glad = one.looks.filter((look) => ['happy', 'star', 'love', 'open'].includes(look));
        expect(!glad.length, `the ${name} one looks ${quoted(one.looks)}`);
        expect(one.hearts > 1, `the ${name} one has the finger ${one.hearts} times`);
        expect(one.fastest < usual.fastest * 0.6 && one.highest > 4 && one.highest < usual.highest * 0.7, `the ${name} one moves as ${quoted(one)}, and the usual as ${quoted(usual)}`);
      }
      expect(skeleton.fastest < starving.fastest * 1.1 && skeleton.highest < starving.highest * 1.1, `the skeleton moves as ${quoted(skeleton)}, and the starving one as ${quoted(starving)}`);
    });

    await check('piggy-touch a quick swipe across the skull spins it, and a slow or a long one picks it up', async () => {
      const page = await built(dev, 0, 0, 'spent', ['skullSpins', 'strikes']);
      const across = async (far, every, up = 28) => {
        await page.run('(pass_(), told_.length = 0)');
        const { x, y } = await page.run('pig_()');
        await swipe(page, [0, 1, 2].map((i) => [x - 6 + (far * i) / 2, y - up]), every);
        return page.run(`[told_.filter((name) => name === 'skullSpins').length, pig_().loose]`);
      };
      for (const [far, up] of [[12], [18], [56], [18, 20], [56, 20]]) {
        const got = await across(far, 0.03, up);
        expect(quoted(got) === quoted([1, false]), `a swipe of ${far} spins it and leaves it loose: ${quoted(got)}`);
        expect(!(await page.run(`told_.includes('strikes')`)), `a swipe of ${far} across the skull plays its ribs too`);
      }
      await pause(760);
      const tapped = await page.run('(pass_(), told_.length = 0, tap_(12, 14), told_.filter((name) => name === \'skullSpins\').length)');
      expect(!tapped, `a tap after a swipe spins it ${tapped} times`);
      for (const [far, every, what] of [[40, 0.2, 'slow'], [90, 0.03, 'long']]) {
        const got = await across(far, every);
        expect(quoted(got) === quoted([0, true]), `a ${what} one spins it, and leaves it loose: ${quoted(got)}`);
        await onBar(page, `after a ${what} swipe`);
      }
      await finished(page);
    });

    await check('piggy-touch quick taps tickle it by its size, and a party comes round among its tricks', async () => {
      for (const [left, extra, kind, tickled, party] of [[900, 27000, 'use-extra', 1, 1], [13500, 189000, 'left', 1, 1], [0, 0, 'spent', 0, 0]]) {
        const page = await built(dev, left, extra, kind, ['tickled', 'party']);
        const told = await page.run('(tap_(9, 4), tap_(9, 4), tap_(9, 4), told_.splice(0))');
        expect(told.filter((name) => name === 'tickled').length === tickled, `${kind}: three quick taps make it ${quoted(told)}`);
        // Taps with no place on it, far enough apart that none is one of a series: each brings its next trick.
        const tricks = await page.run(`(() => {
          for (let i = 1; i <= 22; i++) {
            const e = new MouseEvent('click', { bubbles: true });
            Object.defineProperty(e, 'timeStamp', { value: performance.now() + i * 1000 });
            document.querySelector('.pet').dispatchEvent(e);
          }
          return told_;
        })()`);
        expect(tricks.filter((name) => name === 'party').length === party, `${kind}: in 22 tricks it throws ${quoted(tricks)}`);
        await finished(page);
      }
    });

    await check('piggy-touch a second quick tap keeps it where the third will find it', async () => {
      const page = await built(dev, 900, 27000, 'use-extra', ['tickled']);
      const got = await page.run(`(() => {
        let high = 0;
        const watch = () => {
          for (let i = 0; i < 18; i++) (budget.piggy.pet.each(1 / 60), budget.piggy.pet.tick(1 / 60), (high = Math.max(high, pig_().h)));
        };
        const x = pig_().x;
        tap_(14, 14), watch(), tap_(14, 14), watch();
        const off = { high, moved: Math.abs(pig_().x - x) };
        tap_(14, 14);
        return { ...off, tickled: told_.includes('tickled') };
      })()`);
      expect(got.high < 5 && got.moved < 5 && got.tickled, `starving, three taps: ${quoted(got)}`);
      await finished(page);
    });

    // ---- how it is built and dressed

    await check('piggy-touch it is bones when the money runs out and fat when there is plenty, by the budget and not by the amount', async () => {
      const page = await standing(dev);
      const build = async (change) => {
        await figures(page, change);
        await changed(page);
        await page.run('pass_(3)');
        return page.run(`(() => {
          const { pet } = budget.piggy;
          const shown = (part) => pet.parts[part][0].style.display !== 'none' && pet.parts[part][0].getAttribute('display') !== 'none';
          return { build: pet.build, wide: pet.wide, ribs: shown('ribs'), chins: shown('chins'), bones: pet.bony };
        })()`);
      };
      const money = (left, extra, kind, times = 1) =>
        `next.period.budget = ${13500 * times}; n.budgetLeft = ${left * times}; n.extra = ${extra * times}; n.pace = { ...n.pace, kind: ${quoted(kind)}, runsOut: next.period.last, daysBefore: 1 }`;
      const usual = await build(money(13500, 0, 'left'));
      const gone = await build(money(0, 0, 'spent'));
      const rich = await build(money(13500, 13500 * 14, 'left'));
      expect(Math.abs(usual.build) < 0.01 && !usual.ribs && !usual.chins, `with its budget whole it is ${quoted(usual)}`);
      expect(gone.bones && !usual.bones, `with nothing left it is ${quoted(gone)}`);
      expect(rich.build === 1 && rich.chins && rich.wide > 30, `with 14 budgets to spare it is ${quoted(rich)}`);
      const more = await build(money(13500, 13500 * 2, 'left'));
      const same = await build(money(13500, 13500 * 2, 'left', 430));
      expect(more.build > 0.4 && more.build < 0.8 && more.build === same.build, `the same in another currency it is ${same.build}, not ${more.build}`);
      const saver = await build(money(900, 0, 'left'));
      expect(saver.build === 0, `with little left that will do, it is ${quoted(saver)}`);
      const thin = await build(money(900, 13500 * 2, 'use-extra'));
      expect(thin.build < -0.3 && thin.ribs && !thin.bones, `with as little left, and Extra to use, it is ${quoted(thin)}`);
      const none = await build('next.period.budget = null; n.budgetLeft = 0');
      expect(none.build === 0, `with no budget it is ${quoted(none)}`);
      await finished(page);
    });

    await check('piggy-touch it dresses for the hour, the day and the page', async () => {
      const page = await open(dev.address, phone);
      const wrong = await page.run(`(() => {
        const { outfitFor, feastOn, isEaster, OUTFITS, COSTUMES, HATS, SPECS, CAPES } = PiggyClothes;
        const wrong = [];
        for (const [when, place, want] of [
          ['2027-06-16T23:00', 'bar', 'teddies'], ['2027-06-17T06:59', 'cap', 'pyjamas'], ['2027-12-25T23:30', 'bar', 'pyjamas'],
          ['2027-06-23T12:00', 'bar', 'bare'], ['2027-06-23T12:00', 'goals', 'builder'], ['2027-06-23T12:00', 'trends', 'sleuth'],
          ['2027-06-23T12:00', 'sheet', 'reader'], ['2027-12-25T23:30', 'sheet', 'reader'], ['2027-06-21T09:00', 'bar', 'monday'],
          ['2027-06-21T13:00', 'bar', 'bare'],
          ['2027-01-09T12:00', 'bar', 'winter'], ['2027-04-10T12:00', 'bar', 'spring'], ['2027-07-10T12:00', 'bar', 'summer'],
          ['2027-10-09T12:00', 'bar', 'autumn'], ['2027-12-25T12:00', 'goals', 'christmas'], ['2027-12-25T12:00', 'sheet', 'christmas'],
          ['2027-12-24T12:00', 'bar', 'reindeer'], ['2027-12-31T12:00', 'bar', 'newyear'], ['2028-01-01T12:00', 'bar', 'newyear'],
          ['2028-01-06T12:00', 'bar', 'grand'], ['2027-02-01T12:00', 'bar', 'brigid'], ['2027-02-14T12:00', 'bar', 'valentine'],
          ['2027-03-16T12:00', 'bar', 'aran'], ['2027-03-17T12:00', 'bar', 'clover'], ['2027-05-03T12:00', 'bar', 'bealtaine'],
          ['2027-06-16T12:00', 'trends', 'bloomsday'], ['2027-08-02T12:00', 'bar', 'lughnasa'], ['2027-10-31T12:00', 'bar', 'halloween'],
          ['2027-11-01T12:00', 'bar', 'halloween'], ['2027-11-02T12:00', 'bar', 'bare'], ['2027-03-26T12:00', 'bar', 'easter'],
          ['2027-03-27T12:00', 'bar', 'chick'], ['2027-03-28T12:00', 'bar', 'easter'], ['2027-03-30T12:00', 'bar', 'bare'],
        ]) {
          const got = outfitFor(new Date(when), place);
          if (got !== want) wrong.push(when + ' at ' + place + ': ' + got + ', not ' + want);
        }
        for (const day of ['2024-03-31', '2025-04-20', '2026-04-05', '2038-04-25']) if (!isEaster(new Date(day + 'T12:00'))) wrong.push(day + ' is no Easter');
        // Every feast lasts a week or longer, takes in the bank holiday that goes with it, and is dressed for on each of its days.
        const at = (y, m, d) => feastOn(new Date(y, m - 1, d, 12));
        const monday = (y, m, last) => {
          const days = Array.from({ length: 31 }, (_, i) => new Date(y, m - 1, i + 1)).filter((d) => d.getMonth() === m - 1 && d.getDay() === 1);
          return days.at(last ? -1 : 0).getDate();
        };
        const themes = {
          newyear: 'newyear', grand: 'newyear', brigid: 'brigid', valentine: 'valentine', clover: 'patrick', aran: 'patrick', easter: 'easter',
          chick: 'easter', bealtaine: 'bealtaine', bloomsday: 'bloomsday', lughnasa: 'lughnasa', halloween: 'halloween', witch: 'halloween',
          christmas: 'christmas', reindeer: 'christmas',
        };
        for (let year = 2024; year < 2064; year++) {
          const runs = [];
          for (let day = new Date(year, 1, 1, 12); day < new Date(year + 1, 1, 1, 12); day.setDate(day.getDate() + 1)) {
            const theme = themes[feastOn(day)];
            if (theme && !OUTFITS[feastOn(day)]) wrong.push('no such outfit: ' + feastOn(day));
            if (runs.at(-1)?.theme === theme) runs.at(-1).days++;
            else runs.push({ theme, days: 1 });
          }
          const feasts = runs.filter(({ theme }) => theme);
          if (new Set(feasts.map(({ theme }) => theme)).size !== 10 || feasts.length !== 10) wrong.push(year + ' has the feasts ' + feasts.map(({ theme }) => theme));
          for (const { theme, days } of feasts) if (days < 7) wrong.push(theme + ' of ' + year + ' lasts ' + days + ' days');
          for (const [m, last, want] of [[2, false, 'brigid'], [5, false, 'bealtaine'], [8, false, 'lughnasa'], [10, true, 'halloween']]) {
            if (themes[at(year, m, monday(year, m, last))] !== want) wrong.push('the bank holiday of ' + m + '/' + year + ' is no ' + want);
          }
        }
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

  await withState('one-account', '', async (dev) => {
    await check('piggy-touch with no other view, a swipe on the blue still turns the week', async () => {
      const page = await standing(dev);
      const { y } = await page.run('pig_()');
      await touchDrag(page, 80, y - 70, 220, 0, 5);
      await page.until('budget.view.ago === 1', 'a swipe to turn the week');
      expect(!(await page.run('budget.piggy.led')), 'it is led by a swipe');
      await finished(page);
    });
  });

  await withState('swipe', 'alex', async (dev) => {
    await check('piggy-touch on another view the bar is the view’s own: two taps on it drop nothing to eat', async () => {
      const page = await standing(dev);
      await page.run(`budget.deck.to('worth')`);
      await page.until(`!budget.deck.moving && (pass_(), budget.piggy.at === 'bar' && !budget.piggy.pet.busy)`, 'it on the other view');
      // Two taps at that height, told to the element itself, so that the view does nothing about them.
      const fed = (selector, up) =>
        page.run(`(() => {
          const el = document.querySelector('${selector}');
          const b = document.querySelector('.foot .bar').getBoundingClientRect();
          const at = { bubbles: true, isPrimary: true, pointerId: 9, button: 0, clientX: b.left + 30, clientY: b.top + ${up} };
          for (let i = 0; i < 2; i++) for (const type of ['pointerdown', 'pointerup']) el.dispatchEvent(new PointerEvent(type, at));
          return budget.piggy.pet.bits.length;
        })()`);
      expect((await fed('.foot .bar', 20)) === 0, 'something dropped onto the bar');
      expect((await fed('.hero', -60)) > 0, 'two taps on the open blue drop nothing');
      await finished(page);
    });

    await check('piggy-touch lifted as the views turn, or held as a page opens, it comes home', async () => {
      const page = await standing(dev);
      const stands = (at) => `(pass_(), budget.piggy.at === '${at}' && !budget.piggy.pet.busy && !pig_().loose && pig_().h === 0)`;
      await carry(page, -60, -200);
      await page.run(`budget.deck.to('worth')`);
      await touch(page, 'touchEnd');
      await page.until(`!budget.deck.moving && ${stands('bar')}`, 'it on the other view');
      await carry(page, -60, -200);
      await page.run(`kit.api('GET', '/api/accounts').then((all) => budget.push('account', all.accounts.find((a) => a.name === 'Rainy day').id))`);
      await page.until('budget.stack.length === 1', 'the account');
      await touch(page, 'touchEnd');
      await page.until(stands('months'), 'it on the account');
      expect((await page.run('pig_().n')) === 1, 'there is more than one piggy');
      await finished(page);
    });
  });
}
