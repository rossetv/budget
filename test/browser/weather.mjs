// The weather on the home screen.

const KINDS = ['snow', 'rain', 'sun', 'cloud', 'leaves', 'fog', 'thunder'];
// Seconds that each plays as the page opens.
const PLAYS = { snow: 9, rain: 7, sun: 6, cloud: 8, leaves: 8, fog: 9, thunder: 12 };
const scene = (weather, more = {}) => JSON.stringify({ weather, night: '', level: 0.6, ...more });

// In the page: each line of words, with the brightest of what lies behind it, as the contrast of white against it.
const CONTRAST = `async (shot) => {
  const bytes = Uint8Array.from(atob(shot), (c) => c.charCodeAt(0));
  const picture = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
  const canvas = new OffscreenCanvas(picture.width, picture.height);
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  ctx.drawImage(picture, 0, 0);
  const light = (c) => (c <= 10.31 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4);
  // The letters themselves, line by line, and not the room around them; a line is taller than its letters.
  return [...document.querySelectorAll('.cap h1, .sync, .big .num, .say')].map((el) => {
    const all = [];
    // Of its text alone: the range of a whole element has its box in it too, and all that is about the words.
    const range = document.createRange();
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    const lines = [];
    while (walk.nextNode()) {
      if (walk.currentNode.parentElement.closest('.sr, .was, [hidden]')) continue;
      range.selectNodeContents(walk.currentNode);
      lines.push(...range.getClientRects());
    }
    // A figure's digits stand on reels, which hold every digit: only the slot counts.
    const rects = el.matches('.num') ? [...el.querySelectorAll('s')].map((s) => s.getBoundingClientRect()) : lines;
    const data = rects.filter((r) => r.width >= 2 && r.height >= 6).flatMap((r) => {
      const inset = r.height * (r.height > 40 ? 0.2 : 0.12);
      return [...ctx.getImageData(r.left, r.top + inset, r.width, r.height - 2 * inset).data];
    });
    if (!data.length) return null;
    for (let i = 0; i < data.length; i += 4) all.push(0.2126 * light(data[i]) + 0.7152 * light(data[i + 1]) + 0.0722 * light(data[i + 2]));
    all.sort((a, b) => a - b);
    return 1.05 / (all[Math.floor(all.length * 0.99)] + 0.05);
  });
}`;

// In the page: how many dots of what lies on the bar are over words of the view that is on.
const COVERED = `(() => {
  const ground = document.querySelector('.wx-ground');
  const at = ground.getBoundingClientRect();
  const k = ground.width / at.width;
  const ctx = ground.getContext('2d');
  const says = document.querySelectorAll('.week:not(.sw-gone) .say, .sw-say:not([hidden])');
  return [...says].flatMap((el) => budget.skyArt.words(el, '*')).reduce((n, { left, top, width, height }) => {
    const bottom = top + height;
    const from = Math.max(top, at.top);
    if (bottom - from < 1 || width < 2) return n;
    const { data } = ctx.getImageData((left - at.left) * k, (from - at.top) * k, width * k, (bottom - from) * k);
    return n + data.reduce((sum, a, i) => sum + (i % 4 === 3 && a > 100), 0);
  }, 0);
})()`;

export default async function weather(helpers) {
  const { withState, check, open, finished, expect, pause, phone, computer } = helpers;

  // A page with its figures in place, and no weather. fresh: it has had none yet, and moves in full as the first comes.
  async function home(dev, { size = phone, dark = false, calm = false, fresh = false } = {}) {
    const page = await open(dev.address, size, dark, calm && ((p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] })));
    await page.until(`!!budget.view.page && document.querySelector('.bar').clientWidth > 0 && !document.querySelector('.week.blank')`, 'the figures');
    // The figures roll in.
    await pause(1500);
    // Nothing of the piggy's own accord: its steps stir what lies on the bar. Nor does its visit play the weather, at
    // a time of its own choosing: to it the weather is still being asked for.
    await page.run(`budget.piggy.pet.fidget = 1e9, Object.defineProperty(budget.whereabouts, 'asking', { get: () => true })`);
    await page.until('!budget.piggy.entering && !budget.piggy.pet.act && !budget.piggy.pet.queue.length', 'the piggy to stand');
    if (!fresh) await page.run(`(budget.sky.set(${scene('sun')}), budget.air.rest(), budget.sky.set(null))`);
    return page;
  }
  const state = (page) => page.run('budget.sky.state');
  const frames = (page) => page.run('budget.sky.stats.total');
  const calmed = (page) => page.until(`budget.sky.state.pace === 'gentle'`, 'the weather to be gentle');
  // Nothing drawn for longer than any change waits to be looked at.
  async function drawsNothing(page, when) {
    await page.until('!budget.sky.state.moving', 'the weather to stop');
    await pause(1600);
    const before = await frames(page);
    await pause(1400);
    expect((await frames(page)) === before, `the weather is drawn ${when}`);
  }
  // The phone is turned, and the page has heard of it.
  async function turn(page, width, height) {
    await page.run(`void (window.turned_ = new Promise((done) => addEventListener('resize', done, { once: true })))`);
    await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: true });
    await page.run('turned_.then(() => {})');
  }
  const WIDTHS = `['.hero .wx-still', '.hero'].map((at) => document.querySelector(at).clientWidth)`;
  // The weather by a clock of the check's own.
  const byHand = (page, weather) => page.run(`(budget.sky.set(${weather}), budget.air.hold())`);
  // The home's drawing of what moves, as a picture.
  const picture = `document.querySelector('.wx-moving').toDataURL()`;
  // How far above the top of the bar the highest thing drawn on it stands.
  const HEIGHT = `(() => {
    const c = document.querySelector('.wx-ground');
    const k = c.width / c.clientWidth;
    const { data } = c.getContext('2d').getImageData(0, 0, c.width, c.height);
    for (let i = 3; i < data.length; i += 4) if (data[i] > 100) return 54 - Math.floor(i / 4 / c.width) / k;
    return 0;
  })()`;
  const inked = (page) =>
    page.run(`(() => {
      const { data } = document.querySelector('.wx-ground').getContext('2d').getImageData(0, 0, document.querySelector('.wx-ground').width, document.querySelector('.wx-ground').height);
      let n = 0;
      for (let i = 3; i < data.length; i += 4) n += data[i] > 100;
      return n;
    })()`);
  async function drag(page, from, to) {
    const at = (x) => [{ x, y: from.y }];
    await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(from.x) });
    for (let i = 1; i <= 12; i++) await page.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(from.x + ((to - from.x) * i) / 12) });
    await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  }

  // A view of the deck at rest, with the piggy stood where it goes.
  async function toView(page, id) {
    await page.run(`budget.deck.to('${id}')`);
    await page.until(`budget.deck.id === '${id}' && !budget.deck.moving && !budget.piggy.pet.act && !budget.piggy.pet.queue.length`, `the ${id} view`);
  }

  await withState('pace', '', async (dev) => {
    await check('weather it plays at full as long as each was drawn, and is gentle until then', async () => {
      const page = await home(dev);
      for (const kind of KINDS) {
        // At once, since the piggy's own visit may play the weather between two calls.
        const [before, left] = await page.run(`(() => {
          budget.sky.set(${scene(kind)});
          const before = budget.sky.state.left;
          budget.sky.plays();
          return [before, budget.sky.state.left];
        })()`);
        expect(!before, `${kind} plays without being asked`);
        expect(left > PLAYS[kind] - 0.5 && left <= PLAYS[kind], `${kind} plays ${left} seconds`);
      }
      await finished(page);
    });

    await check('weather that comes as the app opens moves in full for a moment, and told again or back later it does not', async () => {
      const page = await home(dev, { fresh: true });
      const [came, again, other, back] = await page.run(`(() => {
        const left = (weather) => {
          budget.sky.set(weather);
          const { left } = budget.sky.state;
          budget.air.run(8);
          return left;
        };
        budget.air.hold();
        return [left(${scene('snow')}), left(${scene('snow', { level: 0.7 })}), left(${scene('rain')}), (left(null), left(${scene('snow')}))];
      })()`);
      expect(came > 2 && came < PLAYS.snow, `as it came it had ${came} seconds of full motion`);
      expect(!again && !other && !back, `later it had ${again}, ${other} and ${back}`);
      await finished(page);
    });

    await check('weather whose show is still to come has no other opening before it', async () => {
      const page = await home(dev, { fresh: true });
      await byHand(page, `${scene('snow')}, true`);
      expect((await state(page)).left === 0, 'it plays before its show');
      await finished(page);
    });

    await check('weather it goes on gently once it has played', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run('budget.sky.plays(0.2)');
      await calmed(page);
      const before = await frames(page);
      await page.until(`budget.sky.stats.total > ${before + 5}`, 'it to be drawn on');
      expect((await inked(page)) > 500, 'no snow is left on the bar');
      await finished(page);
    });

    await check('weather a show eases into gentle motion, and makes about half as much', async () => {
      const page = await home(dev);
      await byHand(page, scene('rain'));
      const { paces, made } = await page.run(`(() => {
        const { air } = budget;
        const made = () => {
          const seen = new Set(air.falls);
          let n = 0;
          // A second, in steps of a gentle frame.
          for (let i = 0; i < 30; i++) {
            air.run(1 / 30);
            for (const b of air.falls) if (!seen.has(b)) (seen.add(b), n++);
          }
          return n;
        };
        air.start(3);
        air.run(1);
        const full = made();
        air.run(1);
        const paces = [air.pace];
        air.run(2.4);
        paces.push(air.pace);
        air.run(0.2);
        paces.push(air.pace);
        return { paces, made: made() / full };
      })()`);
      expect(paces.join() === 'full,full,gentle', `at the end of a show it is ${paces}`);
      expect(made > 0.4 && made < 0.62, `gently it makes ${made.toFixed(2)} of what it does at full`);
      await finished(page);
    });

    await check('weather a gentle frame comes once for every two, and none is asked for in between', async () => {
      const page = await home(dev);
      const { drawn, asked, timers } = await page.run(`(() => {
        budget.piggy.pet.stop();
        budget.sky.set(${scene('snow')});
        budget.air.hold();
        let now = performance.now(), id = 1e6, asked = 0;
        const timers = new Map(), frames = new Map();
        performance.now = () => now;
        window.setTimeout = (f, ms = 0) => (timers.set(++id, [now + ms, f]), id);
        window.clearTimeout = (which) => timers.delete(which);
        window.requestAnimationFrame = (f) => (asked++, frames.set(++id, f), id);
        window.cancelAnimationFrame = (which) => frames.delete(which);
        const passes = (n) => {
          for (let i = 0; i < n; i++) {
            now += 1000 / 60;
            for (const [key, [at, f]] of [...timers]) if (at <= now) (timers.delete(key), f());
            for (const [key, f] of [...frames]) (frames.delete(key), f(now));
          }
        };
        const draws = () => budget.sky.stats.total;
        budget.air.hold(false);
        passes(4);
        const before = draws();
        asked = 0;
        passes(120);
        const found = { drawn: draws() - before, asked };
        // Full motion does not wait for the gentle frame.
        asked = 0;
        budget.air.start(2);
        return { ...found, timers: asked };
      })()`);
      expect(drawn >= 59 && drawn <= 61, `${drawn} drawings in two seconds`);
      expect(asked <= drawn + 1, `${asked} frames asked for, for ${drawn} drawings`);
      expect(timers === 1, `full motion waits for the timer: ${timers} frames asked for at once`);
      await finished(page);
    });

    await check('weather it still moves a minute on, and nothing piles up in an hour', async () => {
      const page = await home(dev);
      await byHand(page, `${scene('snow')}, true`);
      expect((await page.run('budget.air.level')) < 0.6, 'a show starts as deep as it gets');
      await page.run('budget.air.run(60)');
      const before = await page.run(picture);
      await page.run('budget.air.run(0.5)');
      expect((await page.run(picture)) !== before, 'a minute on the picture stands still');
      // An hour, with nothing put on a canvas, which takes long and changes nothing: what falls still lands as it is drawn.
      const hour = (more = '') => page.run(`(() => {
        const paint = CanvasRenderingContext2D.prototype;
        const own = ['clearRect', 'drawImage', 'fill', 'fillRect', 'stroke', 'fillText'].map((name) => [name, paint[name]]);
        for (const [name] of own) paint[name] = () => {};
        ${more};
        budget.air.run(3600);
        for (const [name, was] of own) paint[name] = was;
        // What lies on the bar is painted again.
        budget.sky.rests();
        budget.air.run(0.1);
      })()`);
      await hour('for (let n = 0; n < 6; n++) budget.sky.shed(120, 1)');
      expect((await page.run('budget.air.level')) === 0.6, `it is ${await page.run('budget.air.level')} deep`);
      const high = await page.run(HEIGHT);
      // 24 is how high it lies when it is as deep as anything gets.
      expect(high > 8 && high <= 0.6 * 24 + 2.5, `the snow stands ${high} high`);
      await page.run(`budget.sky.set(${scene('leaves')}, true)`);
      await hour();
      const lying = await page.run('budget.sky.state.lying');
      expect(lying > 90 && lying <= 107, `${lying} leaves lie on the bar`);
      await finished(page);
    });

    await check('weather told again keeps what falls and what lies', async () => {
      const page = await home(dev);
      await byHand(page, scene('snow'));
      const { kept, levels } = await page.run(`(() => {
        const { air } = budget;
        air.run(1);
        const flakes = [...air.falls];
        budget.sky.set(${scene('snow', { night: '1', level: 0.8 })});
        const kept = flakes.filter((b) => air.falls.includes(b)).length / flakes.length;
        const levels = [air.level];
        air.run(60);
        levels.push(air.level);
        return { kept, levels };
      })()`);
      expect(kept === 1, `it keeps ${kept} of the flakes`);
      expect(levels[0] === 0.6 && levels[1] > 0.6 && levels[1] <= 0.8, `it was ${levels[0]} deep, then ${levels[1]}`);
      await finished(page);
    });

    await check('weather leaves wait while the home is out of sight, and go on when it is back', async () => {
      const page = await home(dev);
      await byHand(page, scene('leaves'));
      await page.run(`budget.sky.plays(), budget.air.run(1), budget.sheet.append(Object.assign(document.createElement('div'), { className: 'viewer' }))`);
      const [before, after] = await page.run(`(() => {
        const state = () => [budget.air.time, budget.air.falls.length].join();
        const before = state();
        budget.air.run(5);
        return [before, state()];
      })()`);
      expect(before === after, `unseen it went from ${before} to ${after}`);
      await page.run(`budget.sheet.querySelector('.viewer').remove()`);
      await page.until('budget.sky.state.moving', 'it to go on');
      expect((await page.run('(budget.air.run(1), budget.air.time)')) > Number(after.split(',')[0]) + 0.9, 'it does not go on');
      await finished(page);
    });

    await check('weather set while there are no figures plays no show when they come', async () => {
      const page = await home(dev);
      await page.run(`document.querySelector('.week').classList.add('blank')`);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run(`document.querySelector('.week').classList.remove('blank')`);
      await page.until('budget.sky.state.moving', 'the weather to come');
      expect((await state(page)).left === 0, 'it plays its show');
      await finished(page);
    });

    await check('weather a gentle storm has its light now and then', async () => {
      const page = await home(dev);
      await byHand(page, scene('thunder'));
      const at = await page.run(`(() => {
        for (let t = 0.5; t <= 36; t += 0.5) {
          budget.air.run(0.5);
          if (budget.air.flash !== null) return t;
        }
      })()`);
      expect(at >= 19 && at <= 36, `the first light came after ${at} seconds`);
      await finished(page);
    });

    await check('weather the wind in the piggy’s ears sinks once full motion is over', async () => {
      const page = await home(dev);
      await byHand(page, scene('leaves'));
      await page.run('budget.sky.plays(1)');
      expect((await page.run('budget.piggy.pet.wind')) === 0.55, 'no wind as it plays');
      await page.run('budget.air.run(1.1)');
      expect((await page.run('budget.piggy.pet.wind')) === 0.25, 'the wind stays as high');
      await finished(page);
    });

    await check('weather scrolled a little it is cut to where the words have got to', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run(`(() => {
        const { sky } = [...budget.air.places].find(({ name }) => name === 'home');
        const { cut } = sky;
        window.cut_ = [];
        sky.cut = (lines) => (window.cut_.push(...lines), cut(lines));
        budget.home.scrollTop = 60;
      })()`);
      await page.until(`window.cut_.length && (() => {
        const hero = document.querySelector('.hero').getBoundingClientRect();
        const say = document.querySelector('.say').getBoundingClientRect();
        return window.cut_.some((line) => Math.abs(line.top - (say.top - hero.top)) < 8);
      })()`, 'the words to be clear where they stand');
      expect((await page.run('budget.home.scrollTop')) > 30, 'the page did not stay scrolled');
      await finished(page);
    });

    await check('weather cut anew, no drawing is left empty', async () => {
      const page = await home(dev);
      await byHand(page, scene('snow'));
      const empty = await page.run(`(() => {
        budget.sky.recut();
        return [...document.querySelectorAll('.wx-still, .wx-ground, .wx-edge, .wx-caps')]
          .filter((c) => !c.getContext('2d').getImageData(0, 0, c.width, c.height).data.some((a, i) => i % 4 === 3 && a)).map((c) => c.className);
      })()`);
      expect(!empty.length, `empty: ${empty}`);
      await finished(page);
    });

    await check('weather that stands whole lies on the piggy too', async () => {
      const page = await home(dev);
      for (const kind of ['snow', 'leaves']) {
        await page.run(`budget.sky.set(${scene(kind)})`);
        await page.until(`budget.piggy.pet.load > 0.5 && budget.piggy.pet.laden.startsWith('${kind} 0.')`, `${kind} on the piggy`);
      }
      // As it comes in at an opening it keeps what lies on it; walking off later, it does not.
      const load = (entering) =>
        page.run(`(() => {
          const { pet } = budget.piggy;
          budget.sky.set(${scene('snow')});
          Object.defineProperty(budget.piggy, 'entering', { configurable: true, get: () => ${entering} });
          pet.now(...pet.go(pet.x > 150 ? 60 : 240));
          for (let i = 0; i < 90; i++) (pet.each(1 / 60), pet.tick(1 / 60));
          return pet.load;
        })()`);
      expect((await load(true)) > 0.5, 'it shakes all off as it comes in');
      await page.run(`budget.sky.set(null)`);
      expect((await load(false)) === 0, 'it keeps it on as it walks');
      await finished(page);
    });

    await check('weather a leaf that comes down on the bar stays down', async () => {
      const page = await home(dev);
      await byHand(page, scene('leaves', { level: 0.05 }));
      const [before, laid, after] = await page.run(`(() => {
        // Few lie there, and there is room for many more.
        budget.air.scene.level = 0.9;
        budget.air.start(1e4);
        const lying = () => budget.sky.state.lying;
        const [was, before] = [lying(), ${HEIGHT}];
        for (let i = 0; i < 6000 && lying() === was; i++) budget.air.run(1 / 60);
        return [before, lying() - was, ${HEIGHT}];
      })()`);
      expect(laid > 0, 'no leaf came to lie');
      expect(after < before + 10, `the leaves were ${before} high, and are ${after} as one is laid`);
      await finished(page);
    });

    await check('weather leaves fly off the bar as the sky turns dry', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('leaves')})`);
      await calmed(page);
      const flying = await page.run(`(budget.sky.set(${scene('sun')}), budget.sky.state)`);
      expect(flying.bits > 20 && flying.moving, `${flying.bits} leaves are in the air`);
      await page.until('!budget.sky.state.bits', 'them to be gone');
      await finished(page);
    });

    await check('weather a tap on the blue plays it again, and a light is never close upon another', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('thunder')})`);
      await page.run('budget.piggy.blue()');
      const { left, flash } = await state(page);
      expect(left > 4 && left <= 4.5, `a tap plays ${left} seconds`);
      expect(flash !== null, 'a tap in a storm brings no light');
      const lights = await page.run(`new Promise((done) => {
        const lights = [];
        const ask = setInterval(() => {
          const before = budget.sky.state.flash;
          budget.piggy.blue();
          if (before === null && budget.sky.state.flash !== null) lights.push(performance.now());
          if (budget.sky.flicker()) lights.push(performance.now());
        }, 50);
        setTimeout(() => (clearInterval(ask), done(lights)), 7000);
      })`);
      expect(lights.length >= 1 && lights.every((at, i) => !i || at - lights[i - 1] >= 3150), `lights at ${lights.map(Math.round)}`);
      await finished(page);
    });

    await check('weather no weather leaves the screen as it was', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('leaves')})`);
      await page.run('budget.sky.set(null)');
      expect((await page.run(`document.querySelectorAll('.wx').length`)) === 0, 'a drawing is left');
      expect(!(await page.run('budget.sky.has || budget.sky.kind')), 'there is still weather');
      await page.run('budget.piggy.blue()');
      expect(!(await state(page)).moving, 'a tap on the blue plays something');
      await finished(page);
    });

    await check('weather it is cut anew to other words and another width, and not otherwise', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run(`(() => {
        const { sky } = [...budget.air.places].find(({ name }) => name === 'home');
        const { cut } = sky;
        window.cuts_ = [];
        sky.cut = (lines) => (cuts_.push({ W: sky.W, lines: lines.length }), cut(lines));
      })()`);
      await calmed(page);
      await page.run(`document.querySelector('.say').append(' and a few words more than there were before, on a line of their own')`);
      await page.until('cuts_.length', 'it to be cut to the new words');
      await page.send('Emulation.setDeviceMetricsOverride', { width: 320, height: 700, deviceScaleFactor: 1, mobile: true });
      await page.until(`document.querySelector('.wx-still').clientWidth === document.querySelector('.hero').clientWidth && cuts_.some(({ W }) => W === 320)`, 'it to take the new width');
      await finished(page);
    });

    await check('weather an earlier week has it too', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('rain')})`);
      await page.run(`dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }))`);
      await page.until('budget.view.ago === 1 && !budget.view.settle', 'the week before');
      await page.until(`budget.sky.state.places.find(({ name }) => name === 'home').seen`, 'the weather to be in sight');
      const before = await frames(page);
      await page.until(`budget.sky.stats.total > ${before + 5}`, 'it to be drawn');
      expect(await page.run(`getComputedStyle(document.querySelector('.wx-moving')).visibility === 'visible'`), 'it is hidden');
      await page.run('budget.piggy.blue()');
      expect((await state(page)).left > 4, 'a tap plays nothing there');
      await finished(page);
    });

    await check('weather snow is swept by a finger, and the page stays where it is', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await calmed(page);
      const bar = await page.run(`(({ left, top, width }) => ({ x: left + 8, y: top - 4, width }))(document.querySelector('.bar').getBoundingClientRect())`);
      const before = await inked(page);
      await drag(page, bar, bar.x + bar.width - 16);
      await calmed(page);
      expect((await inked(page)) < before * 0.7, 'the snow is not swept');
      expect(!(await page.run(`budget.view.ago || budget.home.scrollTop`)), 'the sweep turned the week or moved the page');
      await finished(page);
    });

    await check('weather that changes or goes while a finger holds the ball or the cloud is let go of', async () => {
      const page = await home(dev);
      const touch = (type, points) => page.send('Input.dispatchTouchEvent', { type, touchPoints: points });
      for (const next of [scene('fog'), 'null']) for (const kind of ['sun', 'cloud']) {
        await page.run(`budget.sky.set(${scene(kind)})`);
        await calmed(page);
        const at = await page.run(`(() => {
          const outer = document.querySelector('.hero').getBoundingClientRect();
          const bar = document.querySelector('.bar').getBoundingClientRect();
          const [x, y] = ${kind === 'sun'} ? [budget.sky.ball(), bar.top - outer.top - 11] : budget.sky.cloud();
          return { x: bar.left + x, y: outer.top + y };
        })()`);
        await touch('touchStart', [at]);
        await touch('touchMove', [{ x: at.x + 12, y: at.y }]);
        const held = await page.run(kind === 'sun' ? 'budget.sky.ball()' : 'budget.sky.cloud()[0]');
        await touch('touchMove', [{ x: at.x + 24, y: at.y }]);
        expect((await page.run(kind === 'sun' ? 'budget.sky.ball()' : 'budget.sky.cloud()[0]')) > held, `the finger does not hold it in ${kind}`);
        await page.run(`budget.sky.set(${next})`);
        await touch('touchMove', [{ x: at.x + 36, y: at.y }]);
        await touch('touchEnd', []);
      }
      await finished(page);
    });

    await check('weather a second finger on the blue, or a cancelled one, leaves nothing in the air', async () => {
      const page = await home(dev);
      const touch = (type, points) => page.send('Input.dispatchTouchEvent', { type, touchPoints: points });
      // Standing over the ball it would take the finger itself. And the app's own word on the weather, which may come
      // late, would put a new ball in the place of the held one.
      await page.run(`document.querySelector('.pet').style.visibility = 'hidden';
        window.set_ = budget.sky.set; budget.sky.set = budget.sky.plays = () => {};`);
      // Nor does the piggy kick the ball a second after it is let go of, which rightly draws it again.
      await page.run('budget.piggy.pet.kickBall = () => []');
      for (const end of ['second finger', 'cancel']) {
        await page.run(`set_(${scene('sun')})`);
        await calmed(page);
        const at = await page.run(`(() => {
          const bar = document.querySelector('.bar').getBoundingClientRect();
          return { x: bar.left + budget.sky.ball(), y: bar.top - 11 };
        })()`);
        const lifted = { x: at.x - 24, y: at.y - 40, id: 1 };
        const before = await page.run('budget.sky.ball()');
        await touch('touchStart', [{ ...at, id: 1 }]);
        await touch('touchMove', [lifted]);
        expect((await page.run('budget.sky.ball()')) < before, 'the finger does not hold the ball');
        await page.until(`(${HEIGHT}) > 26`, 'the ball to be lifted');
        if (end === 'cancel') await touch('touchCancel', []);
        else {
          await touch('touchStart', [lifted, { x: 30, y: at.y - 40, id: 2 }]);
          await touch('touchEnd', []);
        }
        await page.until(`(${HEIGHT}) <= 26`, `the ball to come down after a ${end}`);
      }
      await finished(page);
    });

    await check('weather with less motion it does its work in one step', async () => {
      const page = await home(dev, { calm: true });
      await page.run(`budget.sky.set(${scene('thunder')})`);
      await page.run('budget.sky.plays()');
      await page.run('budget.piggy.blue()');
      expect(!(await page.run('budget.sky.flicker()')), 'there is lightning');
      expect(!(await state(page)).moving, 'it moves');
      expect((await state(page)).pace === 'still', 'it says it moves');
      await page.run(`budget.sky.set(${scene('snow')})`);
      const bar = await page.run(`(({ left, top, width }) => ({ x: left + 8, y: top - 4, width }))(document.querySelector('.bar').getBoundingClientRect())`);
      const before = await inked(page);
      await drag(page, bar, bar.x + bar.width - 16);
      expect((await inked(page)) < before * 0.7, 'the snow is not swept');
      await drawsNothing(page, 'with less motion');
      await finished(page);
    });
  });

  for (const [state_, colour] of [['pace', 'blue'], ['fast', 'orange']]) {
    await withState(state_, '', async (dev) => {
      for (const dark of [false, true]) {
        await check(`weather words read as well as with none, ${colour} and ${dark ? 'dark' : 'light'}`, async () => {
          const page = await home(dev, { dark });
          // The words and the piggy out of sight, so that only what lies behind them is measured.
          await page.run(`(() => {
            const hide = new CSSStyleSheet();
            hide.replaceSync('* { animation: none !important; transition: none !important } .cap h1, .sync, .big, .say { color: transparent !important; text-shadow: none !important } .cap h1 *, .sync *, .big *, .say * { color: inherit !important; -webkit-text-fill-color: transparent } .pet, .wx-caps, .acct { visibility: hidden !important }');
            document.adoptedStyleSheets = [...document.adoptedStyleSheets, hide];
            // The same picture every time: nothing falls by itself.
            budget.air.hold();
          })()`);
          const measure = async () => {
            await pause(700);
            const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
            return page.run(`(${CONTRAST})(${JSON.stringify(data)})`);
          };
          const usual = await measure();
          for (const kind of KINDS) {
            for (const night of ['', '1']) {
              await page.run(`budget.sky.set(${scene(kind, { night, level: 0.95 })})`);
              const now = await measure();
              now.forEach((ratio, i) => {
                if (ratio === null) return;
                // Where there is contrast to spare a little may go, the glow of the sun; on the orange its sentence has least.
                const least = colour === 'orange' && kind === 'sun' && !night && i === now.length - 1 ? 4.85 : Math.min(usual[i] * 0.97, 6.5);
                expect(ratio >= least, `line ${i} in ${kind}${night ? ' at night' : ''} has ${ratio.toFixed(2)} where it had ${usual[i].toFixed(2)}`);
              });
            }
          }
          await finished(page);
        });
      }
    });
  }

  await withState('swipe', 'alex', async (dev) => {
    // A second piece of sky, in the bar of Settings, beside the home's; no words are cut out of either, so that what
    // falls can be compared. The clock goes by hand.
    async function twoSkies(page) {
      await page.run('budget.askHouse()');
      await page.run(`budget.sky.set(${scene('snow')}); budget.air.hold(); budget.air.start(1000)`);
      await page.run(`(() => {
        const { air, skyIn, skyArt } = budget;
        window.home_ = [...air.places].find(({ name }) => name === 'home');
        home_.sky.masks = [];
        window.add_ = (name, measures) => {
          const sky = skyIn({ name, sort: 'band' });
          sky.masks = [];
          sky.size(measures);
          const place = { name, sky, seen: () => [0, sky.H], step() {}, draw: (seen) => sky.draw(seen), alive: () => false };
          air.places.add(place);
          return place;
        };
        budget.push('settings');
        const lead = document.querySelector('.screen.over .lead');
        window.band_ = add_('band', { ...skyArt.at(lead), W: lead.clientWidth, H: 100, barY: 80 });
        lead.prepend(band_.sky.moving);
        // Of the part both show, with room for a flake that lies on the floor of the band: whether it is the same, and how
        // much there is in it. Drawn at another place on its canvas, a flake comes out a shade other, and the colour of a
        // pixel that is all but clear says nothing: each counts for as much as it covers.
        window.both_ = () => {
          const [a, b] = [home_, band_].map(({ sky }) => sky.moving.getContext('2d').getImageData(0, band_.sky.y - sky.y, sky.W, 65).data);
          return { same: a.every((v, i) => Math.abs(i % 4 === 3 ? v - b[i] : (v * a[i | 3] - b[i] * b[i | 3]) / 255) < 16), ink: a.reduce((n, v, i) => n + (i % 4 === 3 && v > 100), 0) };
        };
      })()`);
    }

    await check('weather two screens in sight show the same flakes, on the way in and in a drag back', async () => {
      const page = await home(dev);
      await twoSkies(page);
      const touch = (type, x) => page.send('Input.dispatchTouchEvent', { type, touchPoints: x === undefined ? [] : [{ x, y: 400 }] });
      const moment = async (when) => {
        const { drawn, same, ink } = await page.run(`(() => ({ drawn: budget.air.run(0.2), ...both_() }))()`);
        expect(drawn.home === 12 && drawn.band === 12, `${when} the home drew ${drawn.home} times and the bar ${drawn.band} times in 12 frames`);
        expect(ink > 20, `${when} next to nothing falls: ${ink}`);
        expect(same, `${when} the two show other flakes`);
      };
      for (let i = 0; i < 3; i++) await moment('on the way in');
      await page.until('budget.stack[0].x === 0', 'Settings to stand');
      // At rest it covers the home, which is drawn no more.
      const covered = await page.run('budget.air.run(0.2)');
      expect(covered.home === 0 && covered.band === 12, `covered, the home drew ${covered.home} times and the bar ${covered.band}`);
      const [told, stands] = await page.run(`[band_.sky.y, document.querySelector('.screen.over .lead').getBoundingClientRect().top - budget.app.getBoundingClientRect().top]`);
      expect(told === stands, `the bar stands at ${stands} and its sky takes it for ${told}`);
      await touch('touchStart', 5);
      for (const x of [60, 120, 195]) {
        await touch('touchMove', x);
        await moment('in the drag');
      }
      expect((await page.run('budget.stack[0].x')) > 100, 'the page is not dragged');
      await touch('touchEnd');
      for (let i = 0; i < 3; i++) await moment('let go of');
      await finished(page);
    });

    await check('weather a flake lands on the floor of each sky, and falls on in a deeper one', async () => {
      const page = await home(dev);
      await twoSkies(page);
      const { landed, floors, seen } = await page.run(`(() => {
        const { air } = budget;
        const deep = add_('deep', { x: 0, y: 0, W: 390, H: 800, barY: 780 });
        const flake = { ...air.falls[0], big: false, z: 1, k: 1, a: 1, vy: 400, sway: 0, x: 200, y: 20 };
        air.falls = [flake];
        const landed = [];
        for (const { name, sky } of [home_, band_, deep]) {
          const { lands } = sky;
          sky.lands = (b) => (b === flake && landed.push([name, b.y]), lands(b));
        }
        const inks = ({ sky }) => {
          const { a: k } = sky.moving.getContext('2d').getTransform();
          return sky.moving.getContext('2d').getImageData(Math.round((flake.x - sky.x) * k), Math.round((flake.y - sky.y) * k), 1, 1).data[3] > 100;
        };
        for (let i = 0; i < 120 && landed.length < 2; i++) air.run(1 / 60);
        air.run(0.05);
        return { landed, floors: { home: home_.sky.y + home_.sky.barY, band: band_.sky.y + 80 }, seen: [home_, deep].map(inks) };
      })()`);
      expect(landed.map(([name]) => name).join() === 'band,home', `it landed in ${JSON.stringify(landed)}`);
      // It falls 7 pixels a frame, and the snow on the bar is some 20 deep.
      for (const [name, y] of landed) expect(Math.abs(y - floors[name]) < 32, `in ${name} it landed at ${y}, and the floor is at ${floors[name]}`);
      expect(!seen[0] && seen[1], `once it lay on the home, it showed there: ${seen[0]}, and in the deeper sky: ${seen[1]}`);
      await finished(page);
    });

    await check('weather it lies deeper while the home is out of sight, and the home comes back to that', async () => {
      const page = await home(dev);
      await twoSkies(page);
      await page.run('budget.air.level = 0.3, budget.air.run(0.1)');
      const before = await inked(page);
      const { drawn, rose } = await page.run(`(() => {
        const { seen } = home_;
        home_.seen = () => null;
        const { level } = budget.air;
        const drawn = budget.air.run(20);
        home_.seen = seen;
        return { drawn, rose: budget.air.level - level };
      })()`);
      expect(drawn.home === 0 && drawn.band === 1200, `out of sight the home drew ${drawn.home} times, and the bar ${drawn.band} times`);
      expect(rose > 0.1, `the level rose by ${rose}`);
      await page.run('budget.air.run(0.1)');
      expect((await inked(page)) > before * 1.1, 'the snow on the bar is as low as it was');
      await finished(page);
    });

    await check('weather nothing is drawn while it cannot be seen', async () => {
      const page = await home(dev);
      await page.run('budget.askHouse()');
      await page.run(`budget.sky.set(${scene('snow')})`);
      const unseen = async (when, hide, show) => {
        await page.run(hide);
        await drawsNothing(page, when);
        await page.run(show);
        await page.until('budget.sky.state.moving', `it to go on, after ${when}`);
      };
      await unseen('with the app in the background',
        `Object.defineProperty(document, 'hidden', { configurable: true, get: () => true }); document.dispatchEvent(new Event('visibilitychange'))`,
        `delete document.hidden; document.dispatchEvent(new Event('visibilitychange'))`);
      await unseen('behind the receipt photo', `budget.sheet.append(Object.assign(document.createElement('div'), { className: 'viewer' }))`, `budget.sheet.querySelector('.viewer').inert = true`);
      // A page has a sky of its own, which goes on: only the home rests under it.
      const rests = async (when) => {
        await page.until(`!budget.sky.state.places.find(({ name }) => name === 'home').seen`, `the home to be unseen ${when}`);
        const before = await frames(page);
        await pause(500);
        expect((await frames(page)) === before, `the home is drawn ${when}`);
      };
      const goesOn = async (when) => page.until(`budget.sky.stats.total > ${await frames(page)}`, `the home to be drawn again ${when}`);
      // Dragged back part of the way and let go, the page uncovers it and covers it again.
      await page.run(`budget.push('settings')`);
      await rests('under a page');
      const touch = (type, x) => page.send('Input.dispatchTouchEvent', { type, touchPoints: x === undefined ? [] : [{ x, y: 400 }] });
      await touch('touchStart', 5);
      await touch('touchMove', 40);
      await touch('touchMove', 90);
      await goesOn('in a drag back');
      // Taken back to where it began before it is let go.
      await touch('touchMove', 40);
      await touch('touchMove', 6);
      await touch('touchEnd');
      await rests('once the page stands again');
      await page.run('history.back()');
      await goesOn('once the page is left');
      await finished(page);
    });

    // How much of the mask covers what is on show, at its least, near each end and in the middle: 255 is all of it,
    // so that nothing falls there.
    const cleared = (name, selector) => `(() => {
      const { sky } = [...budget.air.places].find((place) => place.name === '${name}');
      const outer = document.querySelector('${name === 'home' ? '.hero' : '.capbg'}').getBoundingClientRect();
      const boxes = [...document.querySelectorAll('${selector}')].map((el) => el.getBoundingClientRect())
        .filter((r) => r.width && r.right > outer.left + 8 && r.left < outer.right - 8);
      return boxes.map((r) => {
        const [from, to] = [Math.max(r.left, outer.left) - outer.left, Math.min(r.right, outer.right) - outer.left];
        const y = r.top + r.height / 2 - outer.top;
        return Math.min(...[0.06, 0.5, 0.94].map((u) => Math.max(0, ...sky.masks.map((m) => {
          const k = m.canvas.width / sky.W;
          const at = Math.round((from + (to - from) * u - m.x) * k);
          return at < 0 || at >= m.canvas.width ? 0 : m.canvas.getContext('2d').getImageData(at, Math.round(y * k), 1, 1).data[3];
        }))));
      });
    })()`;
    const WORDS_ON = '.sw-sum:not([hidden]), .cap .big';
    const shown = (boxes) => boxes.filter((a) => a !== undefined);

    await check('weather one sky stands behind the four views, and opens about the words of each as they slide', async () => {
      const page = await home(dev);
      await page.until(`budget.deck.on && !!document.querySelector('.sw-sum .num s')`, 'the views');
      await byHand(page, scene('snow'));
      const where = `(({ x, y }) => [x, y].join())(document.querySelector('.wx-moving').getBoundingClientRect())`;
      const stood = await page.run(where);
      let ground;
      for (const id of ['worth', 'savings', 'investments', 'budget']) {
        await toView(page, id);
        await page.until('!document.querySelector(".week.rolls")', 'the figures to have rolled');
        await page.run('budget.sky.recut()');
        expect((await state(page)).places.find(({ name }) => name === 'home').seen, `no sky on ${id}`);
        expect((await state(page)).kind === 'snow' && (await page.run('budget.sky.kind')) === 'snow', `the piggy is told of no weather on ${id}`);
        const found = shown(await page.run(cleared('home', id === 'budget' ? '.cap .big .num s:first-child' : '.sw-face:not([hidden]) .sw-sum')));
        expect(found.length && found.every((a) => a > 200), `on ${id} the figure is covered by ${found}`);
        expect((await page.run(where)) === stood, `on ${id} the sky stands elsewhere`);
      }
      await toView(page, 'worth');
      await page.until('!document.querySelector(".week.rolls")', 'the figures to have rolled');
      await page.run('budget.sky.recut()');
      const lies = `document.querySelector('.wx-ground').toDataURL()`;
      ground = await page.run(lies);
      // Held half way to the next one.
      await page.run('budget.deck.start(), budget.deck.drag(-document.querySelector(".hero").clientWidth / 2)');
      expect((await page.run(where)) === stood, 'the sky slides with the figures');
      expect((await page.run(lies)) === ground, 'the ground changes under a swipe');
      const both = shown(await page.run(cleared('home', '.sw-face:not([hidden]) .sw-sum')));
      expect(both.length === 2 && both.every((a) => a > 200), `half way the two figures are covered by ${both}`);
      const [figure, snow] = await page.run(`(() => {
        const moved = (el) => parseFloat(el.style.translate) || 0;
        return [[...document.querySelectorAll('.sw-face')].map(moved), [...document.querySelectorAll('.wx-caps:not(.wx-face)')].slice(1).map(moved)];
      })()`);
      expect(figure.length === 3 && figure.slice(0, 2).every((x, i) => Math.abs(x - snow[i]) < 1), `the figures are at ${figure}, their snow at ${snow}`);
      await page.run('budget.deck.drop(0)');
      await finished(page);
    });

    await check('weather on a computer a figure slides under the edges of the colour, and its snow goes with it', async () => {
      const page = await home(dev, { size: computer });
      await page.until(`budget.deck.on && !!document.querySelector('.sw-sum .num s')`, 'the views');
      await byHand(page, scene('snow'));
      const held = (part) => page.run(`(() => {
        const hero = document.querySelector('.hero').getBoundingClientRect();
        budget.deck.start();
        budget.deck.drag(-hero.width * ${part});
        // What of a figure is on show two pixels to the left of a place and two to the right of it.
        const about = (selector, x) => {
          const { top, height } = document.querySelector(selector).getBoundingClientRect();
          return [-2, 2].map((by) => document.elementsFromPoint(x + by, top + height / 2).some((el) => el.closest(selector)));
        };
        return { left: about('.cap .big', hero.left), right: about('.sw-sum', hero.right) };
      })()`);
      const { left, right } = await held(0.4);
      expect(left.join() === 'false,true' && right.join() === 'true,false', `at the edges the figures show ${left} and ${right}`);
      await page.run('budget.deck.drop(0)');
      await finished(page);
    });

    await check('weather snow on a figure fades with it as the views slide', async () => {
      for (const size of [phone, computer]) {
        const page = await home(dev, { size });
        await page.until(`budget.deck.on && !!document.querySelector('.sw-sum .num s')`, 'the views');
        await byHand(page, scene('snow'));
        for (const part of [0.3, 0.6, 0.8]) {
          const shown = await page.run(`(() => {
            budget.deck.start();
            budget.deck.drag(-document.querySelector('.hero').clientWidth * ${part});
            return ['.cap .big', '.wx-caps:not(.wx-face)', '.sw-face', '.wx-caps:not(.wx-face) ~ .wx-caps:not(.wx-face)'].map((at) => +getComputedStyle(document.querySelector(at)).opacity);
          })()`);
          const [figure, snow, coming, its] = shown;
          expect(figure < 1 && snow === figure && its === coming, `${part} of the way at ${size.width}, the figures show ${figure} and ${coming}, their snow ${snow} and ${its}`);
          await page.run('budget.deck.drop(0)');
          await page.until('!budget.deck.moving', 'the views to rest');
        }
        await finished(page);
      }
    });

    await check('weather it plays as another view opens, and a full show plays on any of them', async () => {
      const page = await home(dev);
      await page.until('budget.deck.on', 'the views');
      await byHand(page, scene('snow'));
      await page.run('budget.air.run(20)');
      expect((await state(page)).left === 0, 'it plays of itself');
      await toView(page, 'worth');
      expect((await state(page)).left > 3, 'a view opens and nothing plays');
      await page.run('budget.air.run(20), budget.sky.show()');
      const { left } = await state(page);
      expect(left === PLAYS.snow, `a full show plays ${left} seconds`);
      await finished(page);
    });

    await check('weather snow on the bar is as high as ever where there is room for it', async () => {
      const page = await home(dev);
      await page.until('budget.deck.on', 'the views');
      await byHand(page, scene('snow', { level: 1 }));
      const high = await page.run(HEIGHT);
      expect(high > 22 && high < 27, `it is ${high} high`);
      await finished(page);
    });

    await check('weather a finger that starts in the snow sweeps it on a view, and on the bar it swipes and opens', async () => {
      const page = await home(dev);
      await page.until('budget.deck.on', 'the views');
      await page.run(`budget.sky.set(${scene('snow')})`);
      await toView(page, 'worth');
      await calmed(page);
      const bar = await page.run(`(({ left, top, width }) => ({ x: left + 30, y: top - 4, top, width }))(document.querySelector('.bar').getBoundingClientRect())`);
      const before = await inked(page);
      await drag(page, bar, bar.x + bar.width - 60);
      await calmed(page);
      expect((await inked(page)) < before * 0.7, 'the snow is not swept');
      expect((await page.run('budget.deck.id')) === 'worth', 'the sweep turned the view');
      // On a part of the bar a press goes to what it names, as it does with no weather.
      const [x, y] = await page.run(`(({ left, top, width, height }) => [left + width / 2, top + height / 2])(
        [...document.querySelectorAll('.sw-tag.all')].find((tag) => tag.textContent.startsWith('Savings')).getBoundingClientRect())`);
      await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
      await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      await page.until(`budget.deck.id === 'savings' && !budget.deck.moving`, 'the press to go to the savings');
      await calmed(page);
      const tall = await page.run(`document.querySelector('.bar').getBoundingClientRect().top + 30`);
      await drag(page, { x: 320, y: tall }, 40);
      await page.until(`budget.deck.id === 'investments' && !budget.deck.moving`, 'a swipe that starts on the bar to turn the view');
      await finished(page);
    });

    await check('weather the piggy treads the snow on each view, and leaves it alone on a page', async () => {
      const page = await home(dev);
      await page.until('budget.deck.on', 'the views');
      await byHand(page, scene('snow', { level: 1 }));
      // Painted again also while a page covers it, or what was stirred would not show.
      const lies = () =>
        page.run(`(() => {
          const { covered } = budget;
          budget.covered = () => false;
          // Without a moment passing, in which snow falls and fills what was trodden.
          budget.sky.recut();
          budget.covered = covered;
          return document.querySelector('.wx-ground').toDataURL();
        })()`);
      // The piggy walks to and fro along the bar, drawn at every step.
      const walk = () =>
        page.run(`(() => {
          const { pet } = budget.piggy;
          for (const x of [40, 300, 120]) {
            pet.now(...pet.go(x));
            for (let i = 0; i < 200 && pet.busy; i++) pet.tick(0.034);
          }
        })()`);
      await toView(page, 'worth');
      const before = await lies();
      await walk();
      expect((await lies()) !== before, 'on a view a walk leaves no tracks');
      await page.run(`budget.push('settings')`);
      await page.until('budget.stack[0].x === 0', 'the page');
      const kept = await lies();
      await walk();
      await page.run('budget.sky.shed(150, 1)');
      expect((await lies()) === kept, 'from a page it stirs the snow on the bar');
      await finished(page);
    });

    await check('weather the small header has a sky of its own, and the big one rests under it', async () => {
      const page = await home(dev);
      await page.until('budget.deck.on', 'the views');
      await byHand(page, scene('snow'));
      const drawn = () => page.run('budget.air.run(0.5)');
      // At once: two frames on, the header that has come has its sky, or there is a blink.
      await page.run('budget.home.scrollTop = 9999, new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(done))))');
      expect(await page.run(`!!document.querySelector('.cap.tight .capbg .wx-moving')`), 'the header comes with no sky');
      const small = await drawn();
      expect(small.cap > 0 && small.home === 0, `scrolled, the header drew ${small.cap} times and the sky ${small.home}`);
      expect(await page.run(`document.querySelector('.capbg .wx-still').getContext('2d').getImageData(5, 5, 1, 1).data[3] > 0`), 'the header is bare');
      const found = shown(await page.run(cleared('cap', '.cap .big .num s:first-child')));
      expect(found.length && found.every((a) => a > 200), `the figure in the header is covered by ${found}`);
      await page.run('budget.home.scrollTop = 0');
      await page.until(`!document.querySelector('.cap.tight')`, 'the header to go');
      const back = await drawn();
      expect(back.cap === 0 && back.home > 0, `scrolled back, the header drew ${back.cap} times and the sky ${back.home}`);
      await finished(page);
    });

    await check('weather told again with something else lying has that on the bar', async () => {
      const page = await home(dev);
      for (const kind of ['snow', 'rain']) {
        await page.run(`budget.sky.set(null), budget.sky.set(${scene('cloud')})`);
        await page.run(`budget.sky.set(${scene('cloud', { wet: { kind, level: 0.6 } })})`);
        await page.until(`(${HEIGHT}) > 1`, `the ${kind} on the bar`);
      }
      await finished(page);
    });

    await check('weather told again under a dry sky, what fell since reaches the bar, and what was swept away stays away', async () => {
      const page = await home(dev);
      const cloudy = (kind, level, fell = 0, more) => scene('cloud', { wet: { kind, level, fell }, ...more });
      const high = (weather) => page.run(`(budget.sky.set(${weather}), budget.air.run(0.1), ${HEIGHT})`);
      for (const kind of ['snow', 'rain']) {
        await byHand(page, 'null');
        await byHand(page, cloudy(kind, 0.8));
        await page.run('budget.air.run(0.1)');
        const fresh = await page.run(HEIGHT);
        await page.run('budget.sky.set(null)');
        const before = await high(cloudy(kind, 0.1));
        const after = await high(cloudy(kind, 0.8, 1));
        expect(before < fresh / 2 && after > fresh * 0.8, `${kind} stood ${before} high, then ${after}, and laid afresh ${fresh}`);
      }
      // What the sun has taken does not come back with the cloud or the night, for as long as nothing falls.
      const wet = { kind: 'snow', level: 0.6, fell: 0 };
      for (const next of [cloudy('snow', 0.6), scene('sun', { wet, night: '1' }), scene('sun', { wet, thaw: 0.8 })]) {
        await byHand(page, 'null');
        await byHand(page, scene('sun', { wet, thaw: 0.25 }));
        const [left, then] = await page.run(`[${JSON.stringify(scene('sun', { wet, thaw: 0.25 }))}, ${JSON.stringify(next)}].map((weather) => (budget.sky.set(JSON.parse(weather)), budget.air.level))`);
        expect(left > 0.1 && left < 0.2 && then === left, `of ${left} there is ${then} under ${next}`);
      }
      // Opened under them, it lies there whole.
      await byHand(page, 'null');
      expect((await page.run(`(budget.sky.set(${cloudy('snow', 0.6)}), budget.air.level)`)) === 0.6, 'the app opens on less than lies there');
      await byHand(page, 'null');
      await high(cloudy('snow', 0.6));
      const whole = await inked(page);
      const bar = await page.run(`(({ left, right, top }) => ({ left, right, y: top - 5 }))(document.querySelector('.bar').getBoundingClientRect())`);
      await drag(page, { x: bar.left + 40, y: bar.y }, bar.right - 10);
      await page.run('budget.air.run(2)');
      const swept = await inked(page);
      expect(swept < whole * 0.7, `of ${whole} there is ${swept} after sweeping`);
      await high(cloudy('snow', 0.6, 0, { windy: true }));
      await page.run('budget.air.run(2)');
      expect((await inked(page)) < swept * 1.1, `told again, ${swept} became ${await inked(page)}`);
      await finished(page);
    });

    await check('weather what fell while nobody looked lies there whole, however little, and nothing comes back where none fell', async () => {
      const page = await home(dev);
      for (const [kind, names] of [['snow', ['snowfall']], ['rain', ['rain', 'showers']]]) {
        for (const name of names) {
          // How deep it lies after each answer. Each: its hour, the sky's code, and how much fell in which hours.
          const after = (answers) =>
            page.run(`(budget.sky.set(null), ${JSON.stringify(answers)}.map(([hour, code, falls]) => {
              const hours = (value) => Array.from({ length: 24 }, (_, i) => value(hour - 24 + i));
              const none = hours(() => 0);
              const hourly = { weather_code: hours(() => 3), rain: none, showers: none, snowfall: none, snow_depth: none, wind_speed_10m: none };
              hourly.${name} = hours((at) => falls[at] || 0);
              const current = { time: hour * 3600 + 900, weather_code: code, is_day: 1, temperature_2m: 5, wind_speed_10m: 0, wind_gusts_10m: 0 };
              budget.sky.set(budget.sceneOf({ current, hourly }, 50));
              return budget.air.level;
            }))`);
          const early = { 95: 6 };
          const [melted, kept, fallen] = await after([[100, 0, early], [101, 3, early], [105, 3, { 103: 4 }]]);
          expect(melted > 0 && melted < 0.1 && kept === melted, `${name}: of ${melted} there is ${kept}, with none fallen`);
          expect(fallen > 0.3, `${name}: with more ${kind} fallen there is ${fallen}`);
        }
      }
      await finished(page);
    });

    await check('weather the show of the sun begins with all that lay there, each time it plays, and one under a cloud brings none back', async () => {
      const page = await home(dev);
      const wet = { kind: 'snow', level: 0.6 };
      const sunny = scene('sun', { wet, thaw: 0.15 });
      await byHand(page, sunny);
      const level = (act) => page.run(`(${act}, budget.air.level)`);
      const melted = await level('0');
      expect(melted < 0.1, `the sun left ${melted}`);
      const again = await level('budget.sky.plays()');
      expect(again === 0.6, `played again it begins with ${again}`);
      await byHand(page, 'null');
      await byHand(page, sunny);
      const next = await level(`budget.sky.set(${scene('sun', { wet, thaw: 0.2 })}, true)`);
      expect(next === 0.6, `the show of a later answer begins with ${next}`);
      // While it waits to play: an answer of another run, of another kind lying, and with less or more of the same.
      const waiting = scene('sun', { wet: { kind: 'rain', level: 0.4, fell: 1 }, thaw: 0.15, run: 'a' });
      const answers = [[{ kind: 'rain', level: 0.6, fell: 1 }, 'b'], [{ kind: 'snow', level: 0.6, fell: 1 }, 'a'], [{ kind: 'rain', level: 0.3, fell: 1 }, 'a'], [{ kind: 'rain', level: 0.6, fell: 2 }, 'a']];
      for (const [wet, run] of answers) {
        await byHand(page, 'null');
        const { level, begun } = await page.run(`(() => {
          budget.sky.set(${waiting}, true);
          const { begun } = budget.air;
          budget.sky.set(${scene('sun', { wet, thaw: 0.15, run })}, true);
          return { level: budget.air.level, begun: budget.air.begun - begun };
        })()`);
        expect(level === wet.level && begun === 0, `of ${wet.level} of ${wet.kind} the waiting show begins with ${level}, and the weather began ${begun} times more`);
      }
      await byHand(page, 'null');
      await byHand(page, sunny);
      await page.run(`budget.sky.set(${scene('cloud', { wet })})`);
      const cloudy = await level('budget.sky.plays()');
      expect(cloudy === melted, `of ${melted} the show of a cloud makes ${cloudy}`);
      await finished(page);
    });

    await check('weather the sun melts nothing while its show waits to play, and does without one that never comes', async () => {
      const page = await home(dev);
      const waiting = `${scene('sun', { wet: { kind: 'snow', level: 0.6 }, thaw: 0.15 })}, true`;
      const after = (seconds, act = '0') => page.run(`(${act}, budget.air.run(${seconds}), budget.air.level)`);
      await byHand(page, waiting);
      // As another view opens meanwhile it moves in full, which is not the show.
      const kept = [await after(12), await after(8, 'budget.air.opens()')];
      expect(kept.every((level) => level === 0.6), `of 0.6 there is ${kept} as it waits`);
      const played = await after(12, 'budget.sky.plays()');
      expect(played < 0.1, `its show leaves ${played}`);

      await byHand(page, 'null');
      await byHand(page, waiting);
      const alone = await after(120);
      expect(alone < 0.1, `with no show there is still ${alone}`);
      const late = await after(0, 'budget.sky.plays()');
      expect(late === 0.6, `a show that comes after all begins with ${late}`);

      await byHand(page, 'null');
      await byHand(page, waiting);
      for (const value of ['reduce', '']) {
        await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value }] });
        await page.run(`new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())))`);
      }
      const back = await after(12, 'budget.air.hold()');
      expect(back < 0.1, `once less motion was asked for there is still ${back}`);
      await finished(page);
    });

    await check('weather the wind that drops under the same sky leaves the piggy’s ears', async () => {
      const page = await home(dev);
      await byHand(page, scene('sun', { windy: true }));
      expect((await page.run('budget.piggy.pet.wind')) === 0.25, 'no wind');
      await page.run(`budget.sky.set(${scene('sun')})`);
      expect((await page.run('budget.piggy.pet.wind')) === 0, 'the wind still blows');
      await finished(page);
    });

    await check('weather a bar that moves takes the hills with it', async () => {
      const page = await home(dev, { size: computer });
      await byHand(page, scene('snow'));
      // How far down the highest of the hills is at the right edge.
      const crest = () =>
        page.run(`(() => {
          const c = document.querySelector('.wx-still');
          const { data } = c.getContext('2d').getImageData(c.width - 6, 0, 1, c.height);
          for (let y = c.height / 2; y < c.height; y++) if (data[y * 4] > 60) return y / (c.width / c.clientWidth);
        })()`);
      const stands = () => page.run(`document.querySelector('.bar').getBoundingClientRect().top`);
      const [hill, bar] = [await crest(), await stands()];
      await page.run(`document.querySelector('.week .foot').style.paddingBottom = '60px', budget.sky.recut()`);
      const [by, moved] = [(await stands()) - bar, (await crest()) - hill];
      expect(by < -20 && Math.abs(moved - by) < 4, `the bar moved by ${by}, and the hills by ${moved}`);
      await finished(page);
    });

    await check('weather another width is taken while the page is scrolled', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await calmed(page);
      await page.run('budget.home.scrollTop = 60');
      await page.send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
      await page.until(`document.querySelector('.wx-still').clientWidth === 320`, 'the sky to take the width');
      expect((await page.run('budget.home.scrollTop')) > 30, 'the page did not stay scrolled');
      await finished(page);
    });

    await check('weather fog makes no new canvas at each drawing', async () => {
      const page = await home(dev);
      await byHand(page, scene('fog'));
      const made = await page.run(`(() => {
        budget.air.run(1);
        const make = document.createElement.bind(document);
        let n = 0;
        document.createElement = (tag, ...rest) => (tag === 'canvas' && n++, make(tag, ...rest));
        budget.air.run(1);
        return n;
      })()`);
      expect(made === 0, `${made} canvases in a second`);
      await finished(page);
    });

    await check('weather while its first show is still to come, a page leaves the home as that begins', async () => {
      const page = await home(dev);
      await page.run('budget.askHouse()');
      await byHand(page, `${scene('cloud')}, true`);
      const before = await page.run('budget.sky.cloud()[0]');
      await page.run(`budget.push('settings')`);
      await page.until('budget.stack[0].x === 0', 'the page');
      // Longer than it plays as it opens.
      await page.run('budget.air.run(8)');
      expect(await page.run(`budget.air.pace === 'gentle'`), 'the page still plays');
      const after = await page.run('budget.sky.cloud()[0]');
      expect(before < 0 && after === before, `the cloud went from ${before} to ${after}`);
      await finished(page);
    });

    await check('weather a turned phone has the sky at its new width before words that changed are waited for, and no snow on moving digits', async () => {
      const page = await home(dev);
      // So long that it is set smaller on a phone held upright.
      await page.run(`budget.roll(document.querySelector('.big'), '€1,234,567.89', true)`);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await calmed(page);
      await page.until(`!document.querySelector('.week').matches('.rolls')`, 'the figure to rest');
      // The digits roll again when the figure's size changes.
      await page.run(`document.querySelector('.big .num').classList.remove('still')`);
      for (const size of [[844, 390], [390, 844]]) {
        // Whether the snow is off the digits as they start to move and as the sky takes the width, and whether that is
        // sooner than words are waited for, by the page's own clock.
        await page.run(`void (window.seen_ = new Promise((done) => addEventListener('resize', () => {
          let late = false;
          let bare;
          const off = () => getComputedStyle(document.querySelector('.wx-caps')).opacity === '0';
          setTimeout(() => (late = true), 800);
          document.addEventListener('transitionrun', (e) => e.propertyName === 'width' && e.target.closest('.big') && (bare ??= off()));
          const look = () => {
            const [sky, hero] = ${WIDTHS};
            if (sky !== hero) return setTimeout(look, 10);
            done({ late, moving: bare !== undefined, bare: bare && off() });
          };
          setTimeout(look, 10);
        }, { once: true })))`);
        await turn(page, ...size);
        const { late, moving, bare } = await page.run('seen_');
        expect(!late, `turned to ${size[0]}, the sky keeps its old width`);
        expect(moving, `turned to ${size[0]}, the digits stand still, which shows nothing`);
        expect(bare, `turned to ${size[0]}, snow lies on digits that still move`);
        await page.until(`getComputedStyle(document.querySelector('.wx-caps')).opacity === '1'`, 'the snow to lie on the figure again');
      }
      await finished(page);
    });

    await check('weather scrolled down and back, a figure has its snow again only once its digits rest', async () => {
      const page = await home(dev);
      await page.run(`budget.roll(document.querySelector('.big'), '€1,234,567.89', true)`);
      await page.run(`budget.sky.set(${scene('snow')})`);
      const still = `!document.querySelector('.week').matches('.rolls') && !document.querySelector('.big').getAnimations({ subtree: true }).length`;
      await page.until(still, 'the figure to rest');
      await page.run('void (budget.home.scrollTop = 200)');
      await page.until(`+document.querySelector('.cap').style.getPropertyValue('--p') > 0.5 && ${still}`, 'the figure to rest in the smaller size');
      const bare = await page.run(`new Promise((done) => {
        document.addEventListener('transitionrun', (e) => e.propertyName === 'width' && e.target.closest('.big') && done(getComputedStyle(document.querySelector('.wx-caps')).opacity === '0'));
        budget.home.scrollTop = 0;
      })`);
      expect(bare, 'snow lies on digits that still move');
      await page.until(`getComputedStyle(document.querySelector('.wx-caps')).opacity === '1'`, 'the snow to lie on the figure again');
      await finished(page);
    });

    await check('weather a phone turned under a page has the sky at its new width as the page goes', async () => {
      const page = await home(dev);
      await page.run('budget.askHouse()');
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run(`budget.push('settings')`);
      await page.until('budget.stack[0].x === 0', 'the page');
      await turn(page, 844, 390);
      const [sky, hero] = await page.run(`(budget.pop(), ${WIDTHS})`);
      expect(hero !== 390 && sky === hero, `the sky is ${sky} wide on ${hero}`);
      await finished(page);
    });

    await check('weather a phone turned under a page has the sky at its new width while a finger drags the page back', async () => {
      const page = await home(dev);
      await page.run('budget.askHouse()');
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run(`budget.push('settings')`);
      const touch = (type, x) => page.send('Input.dispatchTouchEvent', { type, touchPoints: x === undefined ? [] : [{ x, y: 200 }] });
      const widths = [];
      for (const size of [[844, 390], [390, 844]]) {
        await page.until('budget.stack[0].x === 0', 'the page to stand');
        await turn(page, ...size);
        await touch('touchStart', 5);
        for (const x of [30, 60, 90]) await touch('touchMove', x);
        await page.until('budget.stack[0].x > 0', 'the page to be dragged');
        const [sky, hero] = await page.run(WIDTHS);
        expect(sky === hero, `turned to ${size[0]}, the sky is ${sky} wide on ${hero}`);
        widths.push(hero);
        // Let go of near where it stood, it stays.
        for (const x of [60, 30, 10]) await touch('touchMove', x);
        await touch('touchEnd');
      }
      expect(widths[0] !== widths[1], 'the home is as wide either way');
      await page.until('budget.stack[0]?.x === 0', 'the page to stay');
      await finished(page);
    });

    await check('weather with less motion the small header takes the night and its depth at once', async () => {
      const page = await home(dev, { calm: true });
      await page.run(`budget.sky.set(${scene('snow')})`);
      await page.run('budget.home.scrollTop = 9999');
      await page.until(`!!document.querySelector('.cap.tight .capbg .wx-still')`, 'the small header');
      const sky = `document.querySelector('.capbg .wx-still').toDataURL()`;
      const [day, night, anew] = await page.run(`(() => {
        const day = ${sky};
        budget.sky.set(${scene('snow', { night: 'clear', level: 0.8 })});
        const night = ${sky};
        budget.sky.recut();
        return [day, night, ${sky}];
      })()`);
      expect(night !== day, 'the header keeps the sky of the day');
      expect(night === anew, 'the header has another sky than it is cut to anew');
      await finished(page);
    });

    await check('weather cut to the words again it makes no new canvas as large as the sky', async () => {
      const page = await home(dev);
      for (const kind of KINDS) {
        await byHand(page, scene(kind));
        const [made, same] = await page.run(`(() => {
          const make = document.createElement.bind(document);
          const still = document.querySelector('.hero .wx-still');
          budget.sky.recut();
          const before = still.toDataURL();
          const all = [];
          document.createElement = (...args) => (all.push(make(...args)), all.at(-1));
          budget.sky.recut();
          document.createElement = make;
          return [all.filter((el) => el.matches('canvas') && el.width === still.width).length, still.toDataURL() === before];
        })()`);
        expect(made === 0, `${kind} makes ${made} canvases`);
        expect(same, `${kind} looks different, cut to the same words`);
      }
      await finished(page);
    });

    await check('weather figures that change, whoever changes them, are cut to again', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      await calmed(page);
      await page.until('!document.querySelector(".week.rolls")', 'the figures to have rolled');
      await page.run(`budget.roll(document.querySelector('.cap .big'), '€1,234.56')`);
      await page.until('document.querySelector(".week.rolls")', 'what lies on the figure to be put away');
      await page.until('!document.querySelector(".week.rolls")', 'it to be cut to the new figure');
      await finished(page);
    });
  });

  // While the budget is waited for its view has no sentence, and the bar is right under what the others say.
  await withState('swipe', '', async (dev) => {
    await check('weather nothing that lies on the bar covers words, on any view', async () => {
      const page = await home(dev);
      await page.until(`budget.deck.on && !!document.querySelector('.sw-owes')`, 'the views');
      for (const kind of ['snow', 'leaves', 'rain', 'sun']) {
        await byHand(page, scene(kind, { level: 1 }));
        await page.run('budget.sky.kick(-1), budget.air.run(8)');
        for (const id of ['worth', 'savings', 'investments', 'budget']) {
          await page.run(`budget.deck.to('${id}')`);
          await page.until(`budget.deck.id === '${id}' && !budget.deck.moving`, id);
          if (kind === 'snow' && id === 'worth') {
            const { x, y } = await page.run(`(({ left, top }) => ({ x: left + 8, y: top - 4 }))(document.querySelector('.bar').getBoundingClientRect())`);
            await drag(page, { x, y }, x + 90);
          }
          // What the piggy or a finger has thrown up flies past the words, and is over in a moment.
          let dots = 1;
          for (let i = 0; i < 10 && dots; i++) {
            await page.run('budget.air.run(1)');
            dots = await page.run(COVERED);
          }
          expect(dots === 0, `${kind} covers ${dots} dots of the words on ${id}`);
        }
      }
      await finished(page);
    });

    await check('weather the snow on the bar rises as the words over it leave more room', async () => {
      const page = await home(dev, { calm: true });
      await page.until(`budget.deck.on && !!document.querySelector('.sw-owes')`, 'the views');
      await page.run(`budget.sky.set(${scene('snow', { level: 1 })})`);
      const before = await page.run(HEIGHT);
      expect(before > 3 && before < 12, `under the words it is ${before} high`);
      await page.run(`(() => {
        const next = structuredClone(budget.view.page);
        delete next.period.now.expected;
        Object.assign(next.period, { budget: 26000 });
        budget.apply(next, false);
      })()`);
      await page.until(`${HEIGHT} > 22`, 'the snow to rise');
      await finished(page);
    });
  }, '2027-02-24');

  await withState('swipe-edges', '', async (dev) => {
    await check('weather a third line under the net worth stands over the bar and the snow on it, as deep as ever', async () => {
      const page = await home(dev);
      await page.until(`budget.deck.on && !!document.querySelector('.sw-out')`, 'the views');
      await byHand(page, scene('snow', { level: 1 }));
      const bar = () => page.run(`document.querySelector('.week .bar').getBoundingClientRect().top`);
      const stood = await bar();
      for (const id of ['worth', 'savings', 'budget']) {
        await toView(page, id);
        if (id === 'worth') {
          const line = await page.run(`document.querySelector('.sw-say:not([hidden]) .sw-out').getBoundingClientRect().bottom`);
          expect(line < (await bar()) - 20, `the line ends at ${line}, and the bar begins at ${await bar()}`);
        }
        // What the piggy throws up as it goes comes down again.
        await page.run('budget.air.run(3)');
        const [high, over] = [await page.run(HEIGHT), await page.run(COVERED)];
        expect(high > 20 && over === 0, `on ${id} the snow is ${high} high, over ${over} dots of the words`);
      }
      expect((await bar()) === stood, 'on the budget the bar stands elsewhere than before');
      await finished(page);
    });
  }, '2027-02-24');
}
