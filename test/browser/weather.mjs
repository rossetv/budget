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

export default async function weather(helpers) {
  const { withState, check, open, finished, expect, pause, phone } = helpers;

  // A page with its figures in place, and no weather yet.
  async function home(dev, { size = phone, dark = false, calm = false } = {}) {
    const page = await open(dev.address, size, dark, calm && ((p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] })));
    await page.until(`!!budget.view.page && document.querySelector('.bar').clientWidth > 0 && !document.querySelector('.week.blank')`, 'the figures');
    // The figures roll in.
    await pause(1500);
    // Nothing of the piggy's own accord: its steps stir what lies on the bar. Nor does its visit play the weather, at
    // a time of its own choosing: to it the weather is still being asked for.
    await page.run(`budget.piggy.pet.fidget = 1e9, Object.defineProperty(budget.whereabouts, 'asking', { get: () => true })`);
    await page.until('!budget.piggy.entering && !budget.piggy.pet.act && !budget.piggy.pet.queue.length', 'the piggy to stand');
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
      await page.run('budget.sky.plays(), budget.air.run(1), budget.home.scrollTop = 9999');
      await page.until(`document.querySelector('.cap.tight')`, 'the small header');
      const [before, after] = await page.run(`(() => {
        const state = () => [budget.air.time, budget.air.falls.length].join();
        const before = state();
        budget.air.run(5);
        return [before, state()];
      })()`);
      expect(before === after, `unseen it went from ${before} to ${after}`);
      await page.run('budget.home.scrollTop = 0');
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
        sky.cut = (lines) => ((window.cut_ = lines), cut(lines));
        budget.home.scrollTop = 60;
      })()`);
      await page.until(`window.cut_ && (() => {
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

    await check('weather an earlier week has none', async () => {
      const page = await home(dev);
      await page.run(`budget.sky.set(${scene('snow')})`);
      const seen = `[...document.querySelectorAll('.wx')].filter((c) => getComputedStyle(c).visibility === 'visible').length`;
      expect((await page.run(seen)) === 5, 'not all of it shows this week');
      await page.run(`document.querySelector('.week').dataset.tone = 'past'`);
      expect((await page.run(seen)) === 0, 'it shows in an earlier week');
      await page.run('budget.piggy.blue()');
      expect(!(await state(page)).left, 'it plays in an earlier week');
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
        // much there is in it. Drawn at another place on its canvas, a flake comes out a shade other.
        window.both_ = () => {
          const [a, b] = [home_, band_].map(({ sky }) => sky.moving.getContext('2d').getImageData(0, band_.sky.y - sky.y, sky.W, 65).data);
          return { same: a.every((v, i) => Math.abs(v - b[i]) < 16), ink: a.reduce((n, v, i) => n + (i % 4 === 3 && v > 100), 0) };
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
      await unseen('under the small header', 'budget.home.scrollTop = 9999', 'budget.home.scrollTop = 0');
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

    await check('weather on another view the piggy leaves the snow on the budget’s bar as it lies', async () => {
      const page = await home(dev);
      await byHand(page, scene('snow', { level: 1 }));
      const lies = async () => {
        await page.run('budget.air.run(0.1)');
        return page.run(`document.querySelector('.wx-ground').toDataURL()`);
      };
      // The piggy walks to and fro along the bar, drawn at every step.
      const walk = () =>
        page.run(`(() => {
          const { pet } = budget.piggy;
          for (const x of [40, 300, 120]) {
            pet.now(...pet.go(x));
            for (let i = 0; i < 200 && pet.busy; i++) pet.tick(0.034);
          }
        })()`);
      const trodden = async () => {
        const before = await lies();
        await walk();
        return (await lies()) !== before;
      };
      await page.run(`budget.deck.to('worth')`);
      await page.until('!budget.deck.moving', 'the other view');
      expect(!(await trodden()), 'the snow is trodden from another view');
      await page.run(`budget.deck.to('budget')`);
      await page.until('!budget.deck.moving', 'the budget');
      expect(await trodden(), 'on the budget a walk leaves no tracks');
      await finished(page);
    });
  });
}
