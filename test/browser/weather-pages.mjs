// The sky on the pages over the home, and on "nothing to show".

const scene = (weather, level = 0.75) => `{ weather: '${weather}', night: '', level: ${level} }`;

// In the page: each place's sky notes where every drop it draws is, in the app's box.
const NOTE = `for (const { sky } of budget.air.places) {
  if (sky.log) continue;
  const ctx = sky.moving.getContext('2d');
  const own = ctx.moveTo;
  sky.log = [];
  ctx.moveTo = function (x, y) {
    sky.log.push([x + sky.x, y + sky.y]);
    own.call(this, x, y);
  };
}`;

export default async function weatherPages({ withState, check, open, finished, expect, pause, phone, computer }) {
  // The weather by a clock of the check's own, playing for as long as the check takes.
  const byHand = (page, weather) => page.run(`(budget.sky.set(${weather}), budget.air.hold(), budget.air.start(1e4))`);
  async function ready(dev, { size = phone, calm = false, hash = '' } = {}) {
    const page = await open(dev.address + hash, size, false, calm && ((p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] })));
    await page.settled();
    // Neither the place's own weather nor the piggy's steps may take a hand.
    await page.run(`Object.defineProperty(budget.whereabouts, 'asking', { get: () => true }), budget.piggy.pet.fidget = 1e9`);
    return page;
  }
  const places = (page) => page.run('budget.sky.state.places');
  // How often each place drew in some frames.
  const run = (page, seconds = 0.2) => page.run(`budget.air.run(${seconds})`);
  const rested = (page) => page.until('budget.stack.at(-1).x === 0', 'the page to stand');
  async function push(page, name, id) {
    await page.run(`budget.push('${name}', ${JSON.stringify(id) ?? ''})`);
    await rested(page);
    await page.settled();
  }
  async function account(page) {
    await page.run(`budget.deck.to('worth')`);
    await page.until(`!![...document.querySelectorAll('[data-go^="account/"]')].find((e) => e.offsetHeight)`, 'an account on Net worth');
    return page.run(`[...document.querySelectorAll('[data-go^="account/"]')].find((e) => e.offsetHeight).dataset.go.split('/')[1]`);
  }
  // Which drawings of the weather the page on top holds, and where its sky is.
  const sky = (page) =>
    page.run(`(() => {
      const el = budget.stack.at(-1).el;
      const still = el.querySelectorAll('.wx-still:not(.wx-bar)');
      const host = still[0]?.parentElement;
      return {
        skies: still.length,
        in: host?.matches('.deck-card') ? 'card' : host?.matches('.lead-sky') ? 'bar' : '',
        edge: !!el.querySelector('.wx-edge'),
        foot: !!el.querySelector('.wx-foot'),
        caps: !!el.querySelector('.wx-caps'),
      };
    })()`);
  const ink = (page, selector) =>
    page.run(`(() => {
      const c = document.querySelector('${selector}');
      if (!c) return 0;
      const { data } = c.getContext('2d').getImageData(0, 0, c.width, c.height);
      let n = 0;
      for (let i = 3; i < data.length; i += 4) n += data[i] > 100;
      return n;
    })()`);

  // The drops of two places in the part of the app that both show, high enough to be above what either ends on.
  const drops = (page, names) =>
    page.run(`(() => {
      const skies = ${JSON.stringify(names)}.map((name) => [...budget.air.places].find((place) => place.name === name).sky);
      for (const one of skies) one.log.length = 0;
      const drawn = budget.air.run(0.1);
      const inBoth = skies.map(({ log }) => log.filter(([x, y]) => x > 1 && x < 389 && y > 20 && y < 120).map(([x, y]) => x.toFixed(1) + ' ' + y.toFixed(1)).sort());
      return { drawn, count: inBoth[0].length, same: inBoth[0].join() === inBoth[1].join() };
    })()`);

  async function alike(page, names, when) {
    const { drawn, count, same } = await drops(page, names);
    expect(drawn[names[0]] > 0 && drawn[names[1]] === drawn[names[0]], `${when} they drew ${JSON.stringify(drawn)}`);
    expect(count > 5, `${when} next to nothing falls: ${count}`);
    expect(same, `${when} the two show other drops`);
  }

  // A page slid halfway, then dragged back by a finger and let go of either way: both places show the same drops
  // throughout.
  async function slides(page, under, name, id) {
    const half = async (when) => {
      await alike(page, [under, `page-${name}`], when);
    };
    await page.run(`(() => {
      budget.push('${name}', '${id}');
      const p = budget.stack.at(-1);
      p.stop();
      budget.place(p, 195);
      ${NOTE}
      budget.air.run(2);
    })()`);
    await half('on the way in');
    await page.run(`budget.place(budget.stack.at(-1), 0)`);
    const touch = (type, x) => page.send('Input.dispatchTouchEvent', { type, touchPoints: x === undefined ? [] : [{ x, y: 400 }] });
    for (const far of [120, 300]) {
      await touch('touchStart', 5);
      for (const x of [40, 80, far]) await touch('touchMove', x);
      await page.until('budget.stack.at(-1).x > 60', 'the page to follow the finger');
      await half('in a drag back');
      // Held still before it is let go of, or it is flung and goes, however short the way.
      await pause(150);
      await touch('touchMove', far + 1);
      await touch('touchEnd');
      // A page on its way back is held short of standing, where it covers what the check looks at.
      if (far < 200) await page.run('(() => { const p = budget.stack.at(-1); p.stop(); budget.place(p, 60); })()');
      await half('let go of');
      if (far < 200) await page.run('budget.place(budget.stack.at(-1), 0)');
      else await page.until(`budget.stack.length === ${under === 'home' ? 0 : 1}`, 'the page to go');
    }
  }

  await withState('swipe', '', async (dev) => {
    await check('weather-pages a page over the home shows the home the same drops, in and back', async () => {
      const page = await ready(dev);
      const id = await account(page);
      // Back where the home has its sky.
      await page.run(`budget.deck.to('budget')`);
      await page.until(`!document.querySelector('.week').classList.contains('sw-gone')`, 'the budget');
      await byHand(page, scene('rain', 1));
      await slides(page, 'home', 'account', id);
      await finished(page);
    });

    await check('weather-pages an account over Accounts shows the same drops, and at rest draws alone', async () => {
      const page = await ready(dev);
      const id = await account(page);
      await byHand(page, scene('rain', 1));
      await push(page, 'accounts');
      await slides(page, 'page-accounts', 'account', id);
      await push(page, 'account', id);
      const drawn = await run(page);
      expect(drawn['page-account'] > 0 && !drawn['page-accounts'] && !drawn.home, `at rest they drew ${JSON.stringify(drawn)}`);
      await finished(page);
    });

    // Opens a page halfway in and stops it as its answer takes the place of the bones and its card begins to grow. Then
    // the card is put at some moments of its way, and on the frame of each this is told of it, in pixels: its height,
    // how far the sky's end is from its own and the edge from the paper's, and which words the sky is not cut round.
    const growing = (page, name, id) =>
      page.run(`(async () => {
        const passing = () => p.el.getAnimations({ subtree: true }).filter((one) => one.effect.getComputedTiming().endTime !== Infinity);
        const card = () => [...p.el.querySelectorAll('.deck-card')].find((one) => one.offsetHeight);
        budget.push('${name}', '${id}');
        const p = budget.stack.at(-1);
        p.stop();
        budget.place(p, 195);
        await new Promise((done) => {
          const look = () => {
            if (!card()?.getAnimations().some((one) => 'height' in one.effect.getKeyframes()[0])) return;
            watch.disconnect();
            for (const one of passing()) one.pause();
            done();
          };
          const watch = new MutationObserver(look);
          watch.observe(p.el, { subtree: true, childList: true });
          look();
        });
        const told = [];
        for (const far of [0, 0.1, 0.3, 1]) {
          for (const one of passing()) one.currentTime = far * one.effect.getComputedTiming().endTime;
          await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
          const { sky } = [...budget.air.places].find((place) => place.name === 'page-${name}');
          const host = card();
          const box = host.getBoundingClientRect();
          const edge = host.querySelector('.wx-edge');
          const still = host.querySelector('.wx-still').getBoundingClientRect();
          const crossed = budget.skyArt.words(host, '*').filter((word) => !sky.lines.some((line) => Math.abs(line.top - (word.top - box.top)) < 2 && Math.abs(line.left - (word.left - box.left)) < 30));
          told.push({
            tall: Math.round(box.height),
            sky: Math.round(still.bottom - box.bottom),
            edge: edge ? Math.round(edge.getBoundingClientRect().top + 24 - p.el.querySelector('.deck-body').getBoundingClientRect().top) : 0,
            crossed: crossed.length,
          });
        }
        return told;
      })()`);
    await check('weather-pages the sky ends where the card does on every frame as a page fills while it slides in', async () => {
      const page = await ready(dev);
      const id = await account(page);
      await byHand(page, scene('snow'));
      // The first two with paper drawn up over the card, the third a card that ends in itself.
      for (const [name, its] of [['account', id], ['accounts', ''], ['plan', '']]) {
        const told = await growing(page, name, its);
        expect(told.at(-1).tall > told[0].tall + 25, `${name} did not grow, so nothing was tried: ${JSON.stringify(told)}`);
        expect(told.every(({ sky, edge, crossed }) => Math.abs(sky) < 2 && Math.abs(edge) < 2 && !crossed), `${name} on its way: ${JSON.stringify(told)}`);
        await page.run('budget.pop(0, true)');
      }
      await finished(page);
    });

    await check('weather-pages a card that has grown has flakes all the way down', async () => {
      const page = await ready(dev);
      await account(page);
      const id = await page.run(`[...document.querySelectorAll('[data-go^="asset/"]')].find((e) => e.offsetHeight).dataset.go.split('/')[1]`);
      await byHand(page, scene('snow'));
      const told = await growing(page, 'asset', id);
      await run(page, 0.1);
      const inked = await page.run(`(() => {
        const c = document.querySelector('.over .wx-moving');
        const k = c.width / c.clientWidth;
        const from = ${told[0].tall} * k;
        return c.getContext('2d').getImageData(0, from, c.width, c.height - 40 * k - from).data.filter((v, i) => i % 4 === 3 && v > 100).length;
      })()`);
      expect(inked > 20, `where the card has grown there are ${inked} pixels of flakes`);
      await finished(page);
    });

    // The lines of words in the card of the page on top, and which of them its sky is not cut round. Nothing until all
    // that glides there has come to its end.
    const CROSSED = `(() => {
      const p = budget.stack.at(-1);
      const place = [...budget.air.places].find((one) => one.name === 'page-' + p.name);
      const host = place?.sky.still.parentElement;
      if (!host || p.x || p.el.getAnimations({ subtree: true }).some((one) => one.effect.getComputedTiming().endTime !== Infinity)) return null;
      const box = host.getBoundingClientRect();
      const all = budget.skyArt.words(host, '*');
      const off = all.filter((word) => !place.sky.lines.some((line) => Math.abs(line.top - (word.top - box.top)) < 2 && line.left < word.left - box.left + 2 && line.left + line.width > word.right - box.left - 2));
      return { all: all.length, off: off.map((word) => Math.round(word.top - box.top)) };
    })()`;
    // Opens a page, whose answers come as it slides in or, held back, once it stands.
    async function opens(page, name, id, late) {
      const held = [];
      if (late) {
        page.browser.listeners.add((m) => m.sessionId === page.sessionId && m.method === 'Fetch.requestPaused' && held.push(m.params.requestId));
        await page.send('Fetch.enable', { patterns: [{ urlPattern: '*/api/*' }] });
      }
      await page.run(`budget.push('${name}', ${JSON.stringify(id) ?? ''})`);
      await rested(page);
      if (!late) return;
      await page.until(() => held.length, 'the page to ask for what it shows');
      for (const requestId of held) await page.send('Fetch.continueRequest', { requestId });
      await page.send('Fetch.disable');
    }
    for (const late of [false, true]) {
      await check(`weather-pages every line of a holding and of a bank is cleared where it comes to rest on a computer, ${late ? 'their answers late' : 'their answers at once'}`, async () => {
        const page = await ready(dev, { size: computer });
        const id = await page.run(`Promise.all([kit.api('GET', '/api/accounts'), budget.askHouse()]).then(([{ assets }, { banks }]) => ({ asset: assets[0].id, bank: banks[0].id }))`);
        await byHand(page, scene('snow'));
        for (const name of ['asset', 'bank']) {
          await opens(page, name, id[name], late);
          await page.settled();
          await page.until(`${CROSSED} !== null`, 'the page to come to rest');
          const { all, off } = await page.run(CROSSED);
          expect(all > 10 && !off.length, `of ${all} lines of ${name} ${off.length} are not cleared, at ${off}`);
          await page.run('budget.pop(0, true)');
        }
        await finished(page);
      });
    }

    for (const [name, size] of [['a phone', phone], ['a computer', computer]]) {
      await check(`weather-pages each page holds its sky where it belongs on ${name}`, async () => {
        const page = await ready(dev, { size });
        const id = await account(page);
        await byHand(page, scene('snow'));
        const small = size === phone;
        const wanted = [
          ['settings', { in: 'bar', edge: true, foot: false, caps: false }, false],
          ['profile', { in: 'card', edge: small, foot: !small }, true],
          ['trends', { in: 'card', edge: false, foot: true, caps: false }, false],
          ['account', { in: 'card', edge: small, foot: !small, caps: true }, false],
        ];
        for (const [of, has, pale] of wanted) {
          await push(page, of, of === 'account' ? id : '');
          const got = await sky(page);
          expect(got.skies === 1 && Object.entries(has).every(([key, value]) => got[key] === value), `${of} holds ${JSON.stringify(got)}`);
          expect((await run(page))[`page-${of}`] > 0, `${of} draws nothing`);
          const isPale = await page.run(`[...budget.air.places].find((place) => place.name === 'page-${of}').sky.pale`);
          expect(isPale === pale, `${of} is taken for ${isPale ? 'pale' : 'dark'}`);
          await page.run('budget.pop(0, true)');
          expect(!(await places(page)).some((place) => place.name === `page-${of}`), `${of} has gone and its place has not`);
        }
        await finished(page);
      });
    }

    // How many pixels of snow lie on a figure of the page on top.
    const snowOn = (which) => `(() => {
      const el = budget.stack.at(-1).el;
      const c = el.querySelector('.wx-caps');
      const fig = [...el.querySelectorAll('${which}')].find((one) => one.offsetHeight);
      if (!c || !fig) return -1;
      const [box, r] = [c.getBoundingClientRect(), fig.getBoundingClientRect()];
      const k = c.width / box.width;
      const { data } = c.getContext('2d').getImageData((r.left - box.left) * k, (r.top - box.top - 10) * k, r.width * k, (r.height + 10) * k);
      return data.filter((v, i) => i % 4 === 3 && v > 100).length;
    })()`;
    for (const [name, size] of [['a phone', phone], ['a computer', computer]]) {
      await check(`weather-pages snow lies on the large figure of a page in colour and not of Plan, Trends or Goals on ${name}`, async () => {
        const page = await ready(dev, { size });
        const bank = await page.run('budget.askHouse().then((house) => house.banks[0].id)');
        await byHand(page, scene('snow'));
        for (const [of, which, id] of [['budgets', '.sw-followed'], ['bank', '.sw-figure b', bank]]) {
          await push(page, of, id);
          await page.until(`${snowOn(which)} > 40`, `snow on the figure of ${of}`);
          await page.run('budget.pop(0, true)');
        }
        for (const [of, which] of [['plan', '.fig'], ['trends', '.ip-big'], ['goals', '.gl-big']]) {
          await push(page, of, '');
          await page.until(`!!budget.stack.at(-1).el.querySelector('${which}') && !!budget.stack.at(-1).el.querySelector('.deck-card .wx-still')`, `the card of ${of}`);
          // Time for what lies on a figure to be measured, once the page stands.
          await pause(600);
          expect((await page.run(snowOn(which))) === -1, `snow lies on the figure of ${of}`);
          expect((await ink(page, '.over .wx-edge, .over .wx-foot')) > 40, `no snow lies along the bottom of the card of ${of}`);
          await page.run('budget.pop(0, true)');
        }
        await finished(page);
      });
    }

    await check('weather-pages the snow on an amount goes along as it is typed', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await push(page, 'budgets');
      await page.run(`document.querySelector('.over .sw-followed').click()`);
      const type = async (amount) => {
        await page.run(`(() => {
          const field = document.querySelector('.over [name=amount]');
          field.value = '${amount}';
          field.dispatchEvent(new Event('input', { bubbles: true }));
        })()`);
        await page.until(`${snowOn('.sw-typed')} > 20`, `snow on ${amount}`);
        return page.run(snowOn('.sw-typed'));
      };
      const [short, long] = [await type('1'), await type('12345')];
      expect(long > short * 1.5, `on five digits lie ${long} pixels of snow and on one ${short}`);
      await type('260');
      await page.run(`document.querySelector('.over [name=amount]').select()`);
      const bare = await page.run(`new Promise((done) => {
        document.execCommand('delete');
        requestAnimationFrame(() => done(${snowOn('.sw-typed')}));
      })`);
      expect(bare === 0, `with nothing typed ${bare} pixels of snow stay`);
      await finished(page);
    });

    // The words' colour is the deep one of the two, whichever of a person's own colours that is.
    await check("weather-pages the sky of every person's page is drawn in a deep colour and a pale one", async () => {
      const page = await ready(dev);
      await push(page, 'profile');
      const wrong = await page.run(`Array.from({ length: 14 }, (_, n) => {
        const el = budget.stack.at(-1).el;
        const its = el.querySelector('.sw-person') || el.closest('.sw-person');
        its.className = its.className.replace(/\\bc\\d+\\b/, 'c' + n);
        budget.sky.set({ weather: '' });
        budget.sky.set(${scene('rain')});
        const { tint } = [...budget.air.places].find((place) => place.name === 'page-profile').sky;
        const sum = (colour) => colour.reduce((a, b) => a + b);
        return sum(tint.card) > sum(tint.deep) * 1.5 ? '' : 'c' + n + ' ' + tint.deep + ' on ' + tint.card;
      }).filter(Boolean)`);
      expect(!wrong.length, `${wrong.join('; ')}`);
      await finished(page);
    });

    await check('weather-pages the app opened on a page finds the snow as deep as the weather', async () => {
      const page = await ready(dev, { hash: '#/settings' });
      await page.until(`budget.stack.length === 1 && !!document.querySelector('.over .lead-sky')`, 'Settings');
      await byHand(page, scene('snow', 0.2));
      const thin = await ink(page, '.over .wx-edge');
      // Gone and come again, or it would only grow deeper by and by.
      await page.run(`budget.sky.set({ weather: '' })`);
      await byHand(page, scene('snow', 0.9));
      expect((await page.run('budget.air.level')) === 0.9, 'it does not lie as deep as the weather');
      expect((await ink(page, '.over .wx-edge')) > thin * 1.5, `deeper snow lies no deeper on the page: ${thin}`);
      await finished(page);
    });

    await check('weather-pages a page whose settings answer late takes its sky into its card', async () => {
      const held = [];
      const page = await open(dev.address, phone, false, async (p) => {
        p.browser.listeners.add((m) => m.sessionId === p.sessionId && m.method === 'Fetch.requestPaused' && held.push(m.params.requestId));
        await p.send('Fetch.enable', { patterns: [{ urlPattern: '*/api/settings' }] });
      });
      await page.until('!!budget.view.page', 'the figures of the home');
      await page.run(`Object.defineProperty(budget.whereabouts, 'asking', { get: () => true }), budget.piggy.pet.fidget = 1e9`);
      await byHand(page, scene('snow'));
      await page.run(`budget.push('profile')`);
      await page.until(() => held.length, 'the settings to be asked for');
      const early = await sky(page);
      for (const requestId of held) await page.send('Fetch.continueRequest', { requestId });
      await page.send('Fetch.disable');
      await page.until(`!!document.querySelector('.over .deck-card .wx-still')`, 'the sky in the card');
      const late = await sky(page);
      expect(early.skies === 1 && early.in === 'bar', `before the answer it held ${JSON.stringify(early)}`);
      expect(late.skies === 1 && late.in === 'card', `after it holds ${JSON.stringify(late)}`);
      expect((await places(page)).filter((place) => place.name === 'page-profile').length === 1, 'it has more than one place');
      await finished(page);
    });

    await check('weather-pages a page drawn again keeps its sky, and the piggy walking cuts nothing anew', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await push(page, 'trends');
      const got = await page.run(`new Promise((done) => {
        budget.pageWords.redraw(budget.stack.at(-1));
        requestAnimationFrame(() => done({
          skies: budget.stack.at(-1).el.querySelectorAll('.wx-still:not(.wx-bar)').length,
          places: budget.sky.state.places.filter((place) => place.name === 'page-trends').length,
        }));
      })`);
      expect(got.skies === 1 && got.places === 1, `drawn again it holds ${JSON.stringify(got)}`);
      await page.settled();
      await pause(600);
      await page.run(`(() => {
        const { sky } = [...budget.air.places].find((place) => place.name === 'page-trends');
        const { cut } = sky;
        window.cuts_ = 0;
        sky.cut = (lines) => (window.cuts_++, cut(lines));
        const pet = budget.stack.at(-1).el.querySelector('.pet') || budget.stack.at(-1).el.querySelector('.deck-body').appendChild(kit.h('div.pet'));
        pet.append(kit.h('i'));
      })()`);
      await pause(600);
      expect((await page.run('window.cuts_')) === 0, 'the piggy moving cut the sky anew');
      await page.run(`budget.stack.at(-1).el.querySelector('.deck-card .deck-in').append(kit.h('p', 'More words'))`);
      await page.until('window.cuts_ === 1', 'new words to be cut round');
      await finished(page);
    });

    await check('weather-pages a scrolled card keeps its weather in the bar over it, clear of the words', async () => {
      const page = await ready(dev);
      const id = await account(page);
      await byHand(page, scene('snow', 1));
      await push(page, 'account', id);
      const scroll = async (to, tight) => {
        await page.run(`budget.stack.at(-1).el.scrollTop = ${to}`);
        await page.until(`budget.stack.at(-1).el.classList.contains('tight') === ${tight}`, 'the page to have scrolled');
        return run(page);
      };
      const down = await scroll(1e4, true);
      expect(down['page-account-bar'] > 0 && !down['page-account'], `scrolled down they drew ${JSON.stringify(down)}`);
      // Over the title, and over all of the bar, at many moments.
      const [behind, all, told, stands] = await page.run(`(() => {
        const el = budget.stack.at(-1).el;
        const c = el.querySelector('.lead .wx-moving');
        const lead = c.parentElement;
        const [on, box] = [c.getBoundingClientRect(), lead.querySelector('h1').getBoundingClientRect()];
        const k = c.width / on.width;
        const inked = (x, y, w, h) => c.getContext('2d').getImageData(x * k, y * k, w * k, h * k).data.filter((v, i) => i % 4 === 3 && v > 60).length;
        let behind = 0;
        let all = 0;
        for (let i = 0; i < 40; i++) {
          budget.air.run(0.2);
          behind += inked(box.left - on.left + 4, box.top - on.top + 4, box.width - 8, box.height - 8);
          all += inked(0, 0, on.width, on.height);
        }
        const { sky } = [...budget.air.places].find((place) => place.name === 'page-account-bar');
        return [behind, all, sky.y, lead.getBoundingClientRect().top - budget.app.getBoundingClientRect().top];
      })()`);
      expect(all > 100 && !behind, `of ${all} pixels of flakes in the bar ${behind} are behind its title`);
      expect(told === stands, `the bar stands at ${stands} and its sky takes it for ${told}`);
      const up = await scroll(0, false);
      expect(up['page-account'] > 0 && !up['page-account-bar'], `scrolled back they drew ${JSON.stringify(up)}`);
      await finished(page);
    });

    // The bar over the page on top: whether the card's blue shows in it, whether its title is white and whether the way
    // back can be tapped.
    const BLUE = `(() => {
      const before = getComputedStyle(budget.stack.at(-1).el.querySelector('.lead'), '::before');
      return before.backgroundColor === 'rgb(29, 63, 209)' ? Number(before.opacity) : 0;
    })()`;
    const barOver = (page) =>
      page.run(`(() => {
        const lead = budget.stack.at(-1).el.querySelector('.lead');
        const back = lead.querySelector('.backto');
        const r = back.getBoundingClientRect();
        return {
          blue: ${BLUE},
          white: getComputedStyle(lead.querySelector('h1')).color === 'rgb(255, 255, 255)',
          back: !!document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)?.closest('.backto'),
        };
      })()`);
    // Opens a page long enough to scroll its card away, and gives how far the card is from the bar.
    async function longPage(page, name) {
      await push(page, name, '');
      return page.run(`(() => {
        const el = budget.stack.at(-1).el;
        el.querySelector('.deck-body').style.minHeight = '1500px';
        return el.querySelector('.deck-card').getBoundingClientRect().top - el.querySelector('.lead').getBoundingClientRect().bottom;
      })()`);
    }
    const scrollTo = (page, to) => page.run(`budget.stack.at(-1).el.scrollTop = ${to}`);
    const turns = async (page, blue, when) => {
      await page.until(`${BLUE} === ${blue ? 1 : 0}`, `the bar ${blue ? 'blue' : 'white'} ${when}`);
      const got = await barOver(page);
      expect(got.white === blue && got.back, `${when} the bar is ${JSON.stringify(got)}`);
    };

    for (const weather of ['snow', '']) {
      await check(`weather-pages the bar of Plan, Trends and Goals is white until their card gets under it, ${weather ? 'then blue with the weather' : 'and blue with the weather off'}`, async () => {
        const page = await ready(dev);
        if (weather) await byHand(page, scene(weather));
        for (const name of ['plan', 'trends', 'goals']) {
          const gap = await longPage(page, name);
          await turns(page, false, `at the top of ${name}`);
          // Short of the bar, however far that is, it stays as it is.
          if (gap > 20) {
            await scrollTo(page, gap - 10);
            await pause(300);
            await turns(page, false, `before the card of ${name} is there`);
          }
          await scrollTo(page, gap + 10);
          await turns(page, true, `with the card of ${name} under it`);
          await scrollTo(page, 1200);
          await turns(page, true, `far down ${name}`);
          const drawn = await run(page);
          if (weather) expect(drawn[`page-${name}-bar`] > 0 && (await ink(page, '.over .lead .wx-moving')) > 20, `far down ${name} they drew ${JSON.stringify(drawn)}`);
          else expect((await page.run(`budget.stack.at(-1).el.querySelectorAll('.wx').length`)) === 0, `with no weather ${name} holds its drawings`);
          await scrollTo(page, 0);
          await turns(page, false, `scrolled back up ${name}`);
          expect(!(await run(page))[`page-${name}-bar`], `the bar of ${name} draws with nothing under it`);
          await scrollTo(page, 1200);
          await turns(page, true, `down ${name} again`);
          await page.run(`budget.stack.at(-1).el.querySelector('.lead .backto').click()`);
          await page.until('budget.stack.length === 0', `the way back from ${name}`);
        }
        await finished(page);
      });
    }

    await check('weather-pages the bar of Plan, Trends and Goals is as wide as a phone on its side, its words in the column', async () => {
      const page = await ready(dev, { size: { width: 844, height: 390 } });
      await byHand(page, scene('snow'));
      for (const name of ['plan', 'trends', 'goals']) {
        await longPage(page, name);
        for (const [to, blue] of [[0, false], [1200, true]]) {
          await scrollTo(page, to);
          await turns(page, blue, `scrolled to ${to} on ${name}`);
          // The room its notch takes, which some report at one side only.
          for (const [left, right] of [[0, 0], [47, 47], [47, 0], [0, 47]]) {
            const got = await page.run(`(() => {
              for (const [side, room] of [['left', ${left}], ['right', ${right}]]) document.documentElement.style.setProperty('--safe-' + side, room + 'px');
              const el = budget.stack.at(-1).el;
              const lead = el.querySelector('.lead');
              const [bar, back, column] = [lead, lead.querySelector('.backto'), el.querySelector('.deck')].map((one) => one.getBoundingClientRect());
              return { from: bar.left, to: bar.right, back: Math.round(back.left - column.left), aside: el.scrollWidth - el.clientWidth };
            })()`);
            const wide = Math.abs(got.from) < 0.1 && Math.abs(got.to - 844) < 0.1;
            expect(wide && Math.abs(got.back) < 12 && got.aside <= 0, `scrolled to ${to}, with ${left} and ${right} at its sides, the bar of ${name} is ${JSON.stringify(got)}`);
          }
        }
        await page.run('budget.pop(0, true)');
      }
      await finished(page);
    });

    await check('weather-pages the bar stays white beside a card on a computer', async () => {
      const page = await ready(dev, { size: computer });
      await byHand(page, scene('snow'));
      await longPage(page, 'trends');
      await scrollTo(page, 400);
      await page.until(`budget.stack.at(-1).el.classList.contains('tight')`, 'the page to have scrolled');
      await pause(300);
      const got = await barOver(page);
      expect(!got.blue && !got.white && (await page.run(`!budget.stack.at(-1).el.querySelector('.lead .wx')`)), `the bar is ${JSON.stringify(got)}`);
      await finished(page);
    });

    await check('weather-pages with less motion the bar over a card holds a still picture', async () => {
      const page = await ready(dev, { calm: true });
      await page.run(`budget.sky.set(${scene('snow')})`);
      await longPage(page, 'plan');
      await scrollTo(page, 500);
      await turns(page, true, 'scrolled down plan');
      await page.until(`!!budget.stack.at(-1).el.querySelector('.lead .wx-moving')`, 'the sky in the bar');
      await page.until('!budget.sky.state.moving', 'the weather to stand');
      expect((await ink(page, '.over .lead .wx-moving')) > 20, 'no flakes hang in the bar');
      const before = await page.run('budget.air.frames');
      await pause(400);
      expect((await page.run('budget.air.frames')) === before, 'frames go on');
      await finished(page);
    });

    // A panel that fills the window, once it has come to rest and has its sky.
    const RECAP = `kit.api('GET', '/api/insights?range=week').then((d) => budget.insightsSheets.recap(d))`;
    async function panel(page, raise) {
      await page.run(raise);
      await page.until(`budget.covered(budget.home) && !!document.querySelector('#sheet .panel')`, 'the panel to fill the window');
    }

    await check('weather-pages the recap draws its own weather and nothing behind it, until it closes', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await panel(page, RECAP);
      await page.until(`!!document.querySelector('#sheet .slab .wx-foot')`, 'its sky');
      const drawn = await run(page);
      expect(drawn.panel > 0 && Object.entries(drawn).every(([name, times]) => name === 'panel' || !times), `behind it they drew ${JSON.stringify(drawn)}`);
      expect((await ink(page, '#sheet .wx-moving')) > 100 && (await ink(page, '#sheet .wx-foot')) > 100, 'no snow falls or lies on it');
      const closes = await page.run(`(() => {
        const r = document.querySelector('#sheet .shut').getBoundingClientRect();
        return !!document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2).closest('.shut');
      })()`);
      expect(closes, 'Close is covered');
      await page.run('budget.shut()');
      expect((await run(page)).home > 0, 'the home does not draw as it closes');
      await page.until(`!budget.sky.state.places.some((place) => place.name === 'panel')`, 'its place to go');
      await finished(page);
    });

    for (const [which, size] of [['tall', phone], ['short', { width: 320, height: 340 }]]) {
      await check(`weather-pages on a ${which} phone the recap has a whole sun beside Close, wherever it is scrolled to`, async () => {
        const page = await ready(dev, { size });
        await byHand(page, scene('sun'));
        await panel(page, RECAP);
        await page.until(`!!document.querySelector('#sheet .slab .wx-still')`, 'its sky');
        // Where the sun is drawn, how much of it on either side of its middle, and the room it has.
        const look = () =>
          page.run(`(() => {
            budget.air.run(0.1);
            const c = document.querySelector('#sheet .wx-moving');
            const on = c.getBoundingClientRect();
            const k = c.width / on.width;
            const { data } = c.getContext('2d').getImageData(0, 0, c.width, c.height);
            const inked = [];
            for (let i = 0; i < c.width * c.height; i++) if (data[i * 4 + 3] > 20) inked.push([(i % c.width) / k, Math.floor(i / c.width) / k]);
            const [xs, ys] = [0, 1].map((n) => inked.map((at) => at[n]));
            const ends = (all) => all.reduce(([a, b], v) => [Math.min(a, v), Math.max(b, v)], [Infinity, -Infinity]);
            const [[left, right], [top, foot]] = [ends(xs), ends(ys)];
            const before = xs.filter((x) => x < (left + right) / 2).length;
            const words = document.createRange();
            words.selectNodeContents(document.querySelector('#sheet .sheet-head p'));
            const shut = document.querySelector('#sheet .shut');
            return {
              left, right, top, foot, before, after: xs.length - before,
              words: words.getBoundingClientRect().right - on.left,
              // Its round is 5 smaller than the button.
              round: shut.offsetLeft + 5, level: shut.offsetTop + shut.offsetHeight / 2,
            };
          })()`);
        const holds = (at, when) => {
          expect(at.before > 500 && Math.abs(at.before - at.after) < at.before / 20, `${when} the sun is not whole: ${JSON.stringify(at)}`);
          expect(at.left > at.words && at.right < at.round && at.round - at.right < 20, `${when} the sun is not between the date and Close: ${JSON.stringify(at)}`);
          expect(at.top >= 0 && Math.abs((at.top + at.foot) / 2 - at.level) < 3, `${when} the sun is not level with Close: ${JSON.stringify(at)}`);
        };
        const first = await look();
        holds(first, 'at the top');
        if (which === 'short') {
          const scrolls = await page.run(`(() => {
            const { sky } = [...budget.air.places].find((place) => place.name === 'panel');
            window.cutBefore = sky.lines;
            const body = document.querySelector('#sheet .sheet-body');
            body.scrollTop = 999;
            return body.scrollTop > 0;
          })()`);
          expect(scrolls, 'the recap does not scroll');
          await page.until(`[...budget.air.places].find((place) => place.name === 'panel').sky.lines !== cutBefore`, 'its sky to be cut anew');
          const then = await look();
          holds(then, 'scrolled down');
          expect(Math.abs(then.left - first.left) < 3 && Math.abs(then.top - first.top) < 3, `the sun went from ${JSON.stringify(first)} to ${JSON.stringify(then)}`);
        }
        await finished(page);
      });
    }

    await check('weather-pages nothing lies along a recap that scrolls, and it has nothing with the weather off', async () => {
      const page = await ready(dev, { size: { width: 360, height: 340 } });
      await panel(page, RECAP);
      await pause(200);
      expect((await page.run(`document.querySelectorAll('#sheet .wx').length`)) === 0, 'drawings with no weather');
      await byHand(page, scene('snow'));
      await page.until(`!!document.querySelector('#sheet .slab .wx-still') && !document.querySelector('#sheet .wx-foot')`, 'its sky, with nothing along the foot');
      await finished(page);
    });

    await check('weather-pages a recap opens and closes in full motion long after its page opened, and a sheet does not', async () => {
      const page = await ready(dev);
      await page.run(`(budget.sky.set(${scene('snow')}), budget.air.hold())`);
      const calmed = async () => {
        await run(page, 20);
        expect((await page.run('budget.air.pace')) === 'gentle', 'the motion goes on in full');
      };
      await calmed();
      const pace = () => page.run('budget.air.pace');
      const sheet = async () => {
        await page.run(`budget.raise([kit.h('h2', { id: 'sheet-title' }, 'A list')])`);
        // As long as the sky of a panel takes to be there.
        await page.run('new Promise((done) => requestAnimationFrame(() => setTimeout(done, 50)))');
      };
      const recap = async () => {
        await panel(page, RECAP);
        await page.until(`!!document.querySelector('#sheet .slab .wx-still')`, 'its sky');
      };
      const shut = async () => {
        await page.run('budget.shut()');
        await page.until(`!document.querySelector('#sheet .panel')`, 'the sheet to go');
      };
      await sheet();
      expect((await pace()) === 'gentle', 'a sheet opens in full motion');
      await shut();
      expect((await pace()) === 'gentle', 'a sheet closes in full motion');
      await recap();
      expect((await pace()) === 'full', 'a recap opens in gentle motion');
      await calmed();
      await shut();
      expect((await pace()) === 'full', 'the page under a recap comes back in gentle motion');
      await recap();
      await calmed();
      await sheet();
      expect((await pace()) === 'gentle', 'a sheet that takes the place of a recap opens in full motion');
      await finished(page);
    });

    await check('weather-pages with less motion the recap holds a still picture', async () => {
      const page = await ready(dev, { calm: true });
      await page.run(`budget.sky.set(${scene('snow')})`);
      await panel(page, RECAP);
      await page.until(`!!document.querySelector('#sheet .wx-moving')`, 'its sky');
      await page.until('!budget.sky.state.moving', 'the weather to stand');
      expect((await ink(page, '#sheet .wx-moving')) > 100, 'no flakes hang in the picture');
      const before = await page.run('budget.air.frames');
      await pause(400);
      expect((await page.run('budget.air.frames')) === before, 'frames go on');
      await finished(page);
    });

    await check('weather-pages the sky of Category rules is cut to the half of the form that is folded only once it opens', async () => {
      const page = await ready(dev);
      await byHand(page, scene('rain'));
      await push(page, 'rules');
      // Each cut from here on, by whether it keeps the folded words clear. They are laid out as they will stand.
      const folded = await page.run(`(() => {
        const el = budget.stack.at(-1).el;
        const { sky } = [...budget.air.places].find((place) => place.name === 'page-rules');
        const label = [...el.querySelectorAll('.rl-more *')].find((one) => !one.children.length && one.textContent.trim() === 'Category');
        const clear = () => {
          const [at, card] = [label, sky.still.parentNode].map((one) => one.getBoundingClientRect());
          const [x, y] = [at.left - card.left + 4, at.top - card.top + at.height / 2];
          return sky.lines.some((r) => x > r.left && x < r.left + r.width && y > r.top && y < r.top + r.height);
        };
        window.cuts = [];
        window.clear_ = clear;
        const own = sky.cut;
        sky.cut = (lines) => (own(lines), cuts.push(clear()));
        return { hidden: getComputedStyle(label).visibility === 'hidden', clear: clear() };
      })()`);
      expect(folded.hidden && !folded.clear, `folded, it is ${JSON.stringify(folded)}`);
      await page.run(`(() => {
        const name = budget.stack.at(-1).el.querySelector('.rl-field > input');
        name.value = 'cafe';
        name.dispatchEvent(new Event('input', { bubbles: true }));
      })()`);
      await page.until(`cuts.length > 1 && !budget.stack.at(-1).el.querySelector('.rl-more').getAnimations().length`, 'the form to open');
      const cuts = await page.run('cuts');
      expect(cuts.every(Boolean) && (await page.run('clear_()')), `as it opened its words were clear: ${cuts}`);
      await finished(page);
    });

    await check('weather-pages a turned phone has the flakes all over a page at once, and nothing else moves them', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await run(page, 2);
      const where = () => page.run(`budget.air.falls.map(({ x, y }) => x + ' ' + y).join()`);
      const turn = async (width, height, angle = 0) => {
        const screenOrientation = { type: angle ? 'landscapePrimary' : 'portraitPrimary', angle };
        await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: true, screenOrientation });
        await page.until(`innerWidth === ${width} && innerHeight === ${height}`, 'the new size');
        // The page is told of it with the next frame.
        await page.run('new Promise((done) => requestAnimationFrame(() => setTimeout(done)))');
      };
      // As a phone's keyboard comes up.
      const before = await where();
      await turn(390, 500);
      expect((await where()) === before, 'they jump as the window gets lower');
      await turn(390, 844);
      await push(page, 'trends');
      expect(before && (await where()) === before, 'they jump as a page opens');
      await turn(844, 390, 90);
      const halves = await page.run(`[0, 422].map((from) => budget.air.falls.filter(({ x, y }) => x >= from && x < from + 422 && y >= 0 && y < 390).length)`);
      expect(halves[0] > 25 && halves[1] > halves[0] / 2 && halves[0] > halves[1] / 2, `there are ${halves} on its two halves`);
      const turned = await where();
      await page.run('budget.pop(0, true)');
      expect((await where()) === turned, 'they jump as the page goes');
      // A folding phone's inner screen is nearly square.
      await turn(673, 841);
      await turn(841, 673, 90);
      const strip = await page.run('budget.air.falls.filter(({ x }) => x > 720 && x < 801).length');
      expect(strip > 15, `there are ${strip} on what a nearly square screen gains as it is turned`);
      await finished(page);
    });

    await check('weather-pages a window made wider and narrower step by step leaves every flake where it is', async () => {
      const page = await ready(dev, { size: computer });
      await byHand(page, scene('snow'));
      await run(page, 2);
      const where = () => page.run(`budget.air.falls.map(({ x, y }) => x + ' ' + y).join()`);
      const before = await where();
      // The last two by a corner, wider as it gets lower.
      for (const [width, height] of [[1300, 800], [1330, 800], [1290, 800], [1400, 720], [1290, 800]]) {
        await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });
        await page.until(`innerWidth === ${width} && innerHeight === ${height}`, 'the new size');
        // The page is told of it with the next frame.
        await page.run('new Promise((done) => requestAnimationFrame(() => setTimeout(done)))');
        expect(before && (await where()) === before, `they jump as the window is made ${width} wide`);
      }
      await finished(page);
    });

    await check('weather-pages the weather that goes and comes while a page is open takes its sky along', async () => {
      const page = await ready(dev);
      await push(page, 'settings');
      expect((await sky(page)).skies === 0, 'a sky with no weather');
      await byHand(page, scene('snow'));
      expect((await sky(page)).skies === 1, 'no sky as the weather comes');
      await page.run(`budget.sky.set({ weather: '' })`);
      expect((await page.run(`budget.stack[0].el.querySelectorAll('.wx').length`)) === 0, 'drawings stay with no weather');
      await finished(page);
    });

    await check('weather-pages a little snow that the sun has melted stays gone as the weather is told again', async () => {
      const page = await ready(dev);
      const sunny = `{ weather: 'sun', night: '', wet: { kind: 'snow', level: 0.1 }, thaw: 0.15 }`;
      await page.run(`(budget.air.hold(), budget.sky.set(${sunny}, true), budget.air.start(1e4))`);
      expect((await page.run('budget.air.level')) === 0.1, 'no snow lies as the sun comes out');
      await run(page, 5);
      expect((await page.run('budget.air.level')) === 0, 'the sun does not melt it');
      await page.run(`budget.sky.set(${sunny})`);
      expect((await page.run('budget.air.level')) === 0, 'it lies there again');
      await finished(page);
    });

    await check('weather-pages nothing of it is in the way of a touch', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await push(page, 'add-asset');
      const hit = await page.run(`(() => {
        const el = budget.stack.at(-1).el;
        return ['button.backto', 'input:not([type=radio])'].map((which) => {
          const r = [...el.querySelectorAll(which)].find((one) => one.offsetHeight).getBoundingClientRect();
          const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
          return !!top.closest('.wx');
        }).concat([...el.querySelectorAll('.wx')].some((one) => getComputedStyle(one).pointerEvents !== 'none' || one.getAttribute('aria-hidden') !== 'true'));
      })()`);
      expect(!hit.some(Boolean), `the weather takes a touch or is read: ${hit}`);
      await finished(page);
    });

    await check('weather-pages the receipt photo stops a page that slides out too', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      await push(page, 'settings');
      const drawn = await page.run(`(() => {
        budget.sheet.append(kit.h('div.viewer'));
        budget.pop();
        const drawn = budget.air.run(0.1);
        budget.sheet.querySelector('.viewer').remove();
        return drawn;
      })()`);
      expect(!drawn['page-settings'], `under the photo it drew ${JSON.stringify(drawn)}`);
      await finished(page);
    });

    await check('weather-pages weather that changed under the receipt photo is there as it closes', async () => {
      const page = await ready(dev);
      const id = await account(page);
      await byHand(page, scene('rain'));
      await push(page, 'account', id);
      await page.run(`(budget.sheet.append(kit.h('div.viewer')), budget.sky.set(${scene('snow')}))`);
      expect((await ink(page, '.over .wx-edge')) === 0, 'it was drawn under the photo');
      await page.run(`budget.sheet.querySelector('.viewer').remove()`);
      expect((await ink(page, '.over .wx-edge')) > 100, 'the page is left with the old weather');
      await finished(page);
    });

    await check('weather-pages with less motion a page holds a still picture', async () => {
      const page = await ready(dev, { calm: true });
      await page.run(`budget.sky.set(${scene('snow')})`);
      await push(page, 'trends');
      expect((await ink(page, '.over .wx-moving')) > 100, 'no flakes hang in the picture');
      expect((await ink(page, '.over .wx-foot')) > 100, 'nothing lies along the foot');
      await page.until('!budget.sky.state.moving', 'the weather to stand');
      const before = await page.run('budget.air.frames');
      await pause(600);
      expect((await page.run('budget.air.frames')) === before, 'frames go on');
      await finished(page);
    });
  });

  await withState('goals-usual', '', async (dev) => {
    await check('weather-pages a reached goal draws its own weather and nothing behind it', async () => {
      const page = await ready(dev);
      await byHand(page, scene('rain'));
      await push(page, 'goals');
      await page.until(`!!document.querySelector('.gl-card[data-goal]')`, 'a goal');
      await page.run(`budget.goalSheets.celebrate(Number(document.querySelector('.gl-card[data-goal]').dataset.goal), 'done')`);
      // The page under it covers the home already, so it is the page that has to be covered.
      await page.until(`budget.covered(budget.stack.at(-1).el) && !!document.querySelector('#sheet .gl-done .slab .wx-still')`, 'its sky');
      const drawn = await run(page);
      expect(drawn.panel > 0 && Object.entries(drawn).every(([name, times]) => name === 'panel' || !times), `behind it they drew ${JSON.stringify(drawn)}`);
      await page.run('budget.shut()');
      expect((await run(page))['page-goals'] > 0, 'the page does not draw as it closes');
      await finished(page);
    });
  });

  await withState('new-admin', '', async (dev) => {
    await check('weather-pages nothing to show takes up the weather that changed under the receipt photo', async () => {
      const page = await ready(dev);
      await byHand(page, scene('rain'));
      await page.run(`(budget.sheet.append(kit.h('div.viewer')), budget.sky.set(${scene('snow')}))`);
      await page.run(`budget.sheet.querySelector('.viewer').remove()`);
      expect((await ink(page, '.first .wx-foot')) > 100, 'it is left with the old weather');
      await finished(page);
    });

    await check('weather-pages the screen with nothing to show has the whole sky, under its button and picture', async () => {
      const page = await ready(dev);
      await byHand(page, scene('snow'));
      expect((await run(page)).first > 0, 'it draws nothing');
      expect((await ink(page, '.first .wx-foot')) > 100 && (await ink(page, '.first .wx-caps')) > 20, 'no snow lies');
      const hit = await page.run(`['.first .btn', '.first .me'].map((which) => {
        const r = document.querySelector(which).getBoundingClientRect();
        return !!document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2).closest(which);
      })`);
      expect(hit.every(Boolean), `the button or the picture is covered: ${hit}`);
      await finished(page);
    });
  });
}
