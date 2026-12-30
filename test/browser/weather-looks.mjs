// Every kind of weather in the bar and the cards, and the words that must read over it.

const KINDS = ['snow', 'rain', 'sun', 'cloud', 'leaves', 'fog', 'thunder'];
const scene = (weather, night = '') => JSON.stringify({ weather, night, level: weather === 'rain' || weather === 'thunder' ? 0.6 : 0.9 });

// In the page: the lines of words that lie on a piece of sky, each with the colour of its letters, in window pixels.
const LINES = `(() => {
  // What takes no touch is found by a point too, or words that take none would pass for covered.
  const seen = new CSSStyleSheet();
  seen.replaceSync('* { pointer-events: auto !important } .wx { pointer-events: none !important }');
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, seen];
  const skies = [...budget.air.places].filter((place) => place.seen()).map((place) => place.sky.still.getBoundingClientRect());
  const walk = document.createTreeWalker(document.querySelector('#app'), NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  const lines = [];
  const slots = new Set();
  while (walk.nextNode()) {
    const el = walk.currentNode.parentElement;
    if (!walk.currentNode.data.trim() || el.closest('.sr, .was, [hidden], .wx') || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    // A figure's digits stand on reels, which hold every digit: only the slot counts.
    const reel = el.closest('s');
    if (reel && slots.has(reel)) continue;
    slots.add(reel);
    range.selectNodeContents(walk.currentNode);
    const style = getComputedStyle(el);
    // Words in a drawing are filled, not coloured.
    const colour = (el.closest('svg') ? style.fill : style.color).match(/[\\d.]+/g).map(Number);
    let fade = 1;
    for (let one = el; one; one = one.parentElement) fade *= +getComputedStyle(one).opacity;
    for (const r of reel ? [reel.getBoundingClientRect()] : range.getClientRects()) {
      const [x, y] = [r.left + r.width / 2, r.top + r.height / 2];
      const on = skies.some((s) => x > s.left && x < s.right && y > s.top && y < s.bottom);
      const hit = on && document.elementFromPoint(x, y);
      // A reel is pointed at as a whole: the digit walked here is not the one in sight.
      const whole = reel || el;
      if (!hit || r.width < 2 || r.height < 6 || !(whole.contains(hit) || hit.contains(whole))) continue;
      lines.push({ text: walk.currentNode.data.trim().slice(0, 24), x: r.left, y: r.top, w: r.width, h: r.height, colour: colour.slice(0, 3), alpha: (colour[3] ?? 1) * fade });
    }
  }
  document.adoptedStyleSheets = document.adoptedStyleSheets.filter((sheet) => sheet !== seen);
  return lines;
})()`;

// In the page: the contrast of each line against what is behind it, the worst 1% of it left out.
const CONTRAST = `async (shot, lines) => {
  const bytes = Uint8Array.from(atob(shot), (c) => c.charCodeAt(0));
  const picture = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
  const canvas = new OffscreenCanvas(picture.width, picture.height);
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  ctx.drawImage(picture, 0, 0);
  const lin = Array.from({ length: 256 }, (_, c) => (c <= 10 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4));
  const light = (r, g, b) => 0.2126 * lin[r] + 0.7152 * lin[g] + 0.0722 * lin[b];
  return lines.map(({ x, y, w, h, colour: [r, g, b], alpha }) => {
    // A line is taller than its letters.
    const inset = h * (h > 40 ? 0.2 : 0.12);
    const { data } = ctx.getImageData(x, y + inset, Math.max(1, w), Math.max(1, h - 2 * inset));
    const all = [];
    for (let i = 0; i < data.length; i += 4) {
      const ink = [r, g, b].map((v, k) => Math.round(v * alpha + data[i + k] * (1 - alpha)));
      const [a, z] = [light(...ink), light(data[i], data[i + 1], data[i + 2])];
      all.push((Math.max(a, z) + 0.05) / (Math.min(a, z) + 0.05));
    }
    all.sort((a, b) => a - b);
    return all[Math.floor(all.length * 0.01)];
  });
}`;

export default async function weatherLooks({ withState, check, open, finished, expect, pause, phone, computer }) {
  async function ready(dev, { size = phone, dark = false, calm = false } = {}) {
    const page = await open(dev.address, size, dark, calm && ((p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] })));
    await page.settled();
    // Neither the place's own weather nor the piggy's steps may take a hand.
    await page.run(`Object.defineProperty(budget.whereabouts, 'asking', { get: () => true }), budget.piggy.pet.fidget = 1e9`);
    return page;
  }
  const stands = (page) => page.until('!budget.stack.length || budget.stack.at(-1).x === 0', 'the page to stand');
  async function push(page, name, id) {
    await page.run(`budget.push('${name}'${id ? `, '${id}'` : ''})`);
    await stands(page);
    await page.settled();
  }
  const first = (go) => `[...document.querySelectorAll('[data-go^="${go}/"]')].find((e) => e.offsetHeight)`;
  async function row(page, view, go) {
    await page.run(`budget.deck.to('${view}')`);
    await page.until(`!!${first(go)}`, `a ${go} on ${view}`);
    await push(page, go, await page.run(`${first(go)}.dataset.go.split('/')[1]`));
  }
  async function view(page, name) {
    await page.run(`budget.deck.to('${name}')`);
    await page.until(`budget.deck.where === ${['budget', 'worth', 'savings', 'investments'].indexOf(name)} && !budget.deck.moving`, `the ${name} view`);
    await page.settled();
  }

  // The screens, each reached from a page just opened.
  const SCREENS = {
    budget: async () => {},
    header: async (page) => {
      await page.run(`document.querySelector('#home').scrollTop = 500`);
      await page.until(`document.querySelector('.cap').classList.contains('tight')`, 'the small header');
    },
    worth: (page) => view(page, 'worth'),
    savings: (page) => view(page, 'savings'),
    investments: (page) => view(page, 'investments'),
    account: (page) => row(page, 'worth', 'account'),
    scrolled: async (page) => {
      await row(page, 'worth', 'account');
      await page.run('budget.stack.at(-1).el.scrollTop = 500');
      await page.until(`budget.stack.at(-1).el.classList.contains('tight')`, 'the bar over the card');
    },
    holding: (page) => row(page, 'investments', 'asset'),
    profile: (page) => push(page, 'profile'),
    'profile scrolled': async (page) => {
      await push(page, 'profile');
      await page.run('budget.stack.at(-1).el.scrollTop = 500');
      await page.until(`budget.stack.at(-1).el.classList.contains('tight')`, 'the bar over the card');
    },
    person: async (page) => {
      await push(page, 'settings');
      await page.run(`[...budget.stack.at(-1).el.querySelectorAll('button')].find((one) => one.textContent.includes('Sam')).click()`);
      await page.until(`budget.stack.length === 2`, 'the page of a person');
      await stands(page);
      await page.settled();
    },
    trends: (page) => push(page, 'trends'),
    regular: (page) => push(page, 'regular'),
    settings: (page) => push(page, 'settings'),
    'add-asset': (page) => push(page, 'add-asset'),
  };

  async function measure(page, lines) {
    const { data } = await page.send('Page.captureScreenshot', { format: 'png', optimizeForSpeed: true });
    return page.run(`(${CONTRAST})(${JSON.stringify(data)}, ${JSON.stringify(lines)})`);
  }

  // Each line of words keeps 4.5 to 1, or all but 3% of what it has with no weather where that is less: by day and
  // night, in full motion and gentle, a light of a storm at its brightest.
  async function reads(page, where) {
    await page.run(`(() => {
      const hide = new CSSStyleSheet();
      hide.replaceSync('* { animation: none !important; transition: none !important; -webkit-text-fill-color: transparent !important; text-shadow: none !important } svg text { fill: transparent !important } .pet, .wx-caps { visibility: hidden !important }');
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, hide];
      budget.air.hold();
    })()`);
    await page.run(`budget.sky.set(${scene('snow')})`);
    const lines = await page.run(LINES);
    expect(lines.length > 0, `${where}: no words lie on the sky`);
    await page.run(`budget.sky.set({ weather: '' })`);
    const usual = await measure(page, lines);
    const poor = [];
    for (const kind of KINDS) {
      for (const night of ['', '1']) {
        await page.run(`budget.sky.set(${scene(kind, night)}); budget.air.start(1e4); budget.air.run(2.5)`);
        for (const pace of ['full', 'gentle']) {
          if (pace === 'gentle') await page.run('budget.air.left = 0; budget.air.run(3)');
          if (kind === 'thunder') await page.run('budget.air.flash = 0.45; budget.air.run(0.02)');
          (await measure(page, lines)).forEach((ratio, i) => {
            if (ratio < Math.min(4.5, usual[i] * 0.97)) poor.push(`${kind}${night && ' night'} ${pace}: "${lines[i].text}" ${ratio.toFixed(2)}, ${usual[i].toFixed(2)} with none`);
          });
        }
      }
    }
    expect(!poor.length, `${where}: ${poor.slice(0, 6).join('; ')}${poor.length > 6 ? ` and ${poor.length - 6} more` : ''}`);
  }

  await withState('swipe', 'alex', async (dev) => {
    for (const [name, go] of Object.entries(SCREENS)) {
      for (const dark of [false, true]) {
        await check(`weather-looks words read on ${name}, ${dark ? 'dark' : 'light'}`, async () => {
          const page = await ready(dev, { dark });
          await go(page);
          await reads(page, name);
          await finished(page);
        });
      }
    }
    for (const name of ['budget', 'account', 'settings', 'profile']) {
      await check(`weather-looks words read on ${name}, computer`, async () => {
        const page = await ready(dev, { size: computer });
        await SCREENS[name](page);
        await reads(page, name);
        await finished(page);
      });
    }

    // From the ninth person on the picture is dark, and the card's two colours change places.
    await check('weather-looks words read on a person of a dark colour, light', async () => {
      const page = await ready(dev);
      await SCREENS.person(page);
      await page.run(`(() => {
        const its = budget.stack.at(-1).el.querySelector('.sw-person') || budget.stack.at(-1).el.closest('.sw-person');
        its.className = its.className.replace(/\\bc\\d+\\b/, 'c13');
      })()`);
      await reads(page, 'a person of a dark colour');
      await finished(page);
    });

    // What moves, as a picture, of each place in sight.
    const moving = `[...budget.air.places].filter((place) => place.seen()).map((place) => place.sky.moving.toDataURL()).join()`;
    const inked = `[...budget.air.places].filter((place) => place.seen()).some((place) => [place.sky.still, place.sky.moving].some((c) => c.getContext('2d').getImageData(0, 0, c.width, c.height).data.some((v, i) => i % 4 === 3 && v > 20)))`;
    for (const name of ['account', 'settings', 'profile']) {
      for (const [size, at] of [[phone, 'phone'], [computer, 'computer']]) {
        await check(`weather-looks every kind moves on ${name}, ${at}, and stands still with less motion`, async () => {
          for (const calm of [false, true]) {
            const page = await ready(dev, { size, calm });
            await SCREENS[name](page);
            await page.run('budget.air.hold()');
            for (const kind of KINDS) {
              for (const night of ['', '1']) {
                const which = `${kind}${night && ' at night'}`;
                await page.run(`budget.sky.set(${scene(kind, night)}); budget.air.start(1e4); budget.air.run(1)`);
                expect(await page.run(inked), `${which} draws nothing`);
                const before = await page.run(moving);
                if (calm) {
                  await page.run('budget.air.run(1)');
                  await pause(30);
                  expect((await page.run(moving)) === before && !(await page.run('budget.air.moving')), `${which} moves with less motion`);
                  continue;
                }
                await page.run('budget.air.run(1)');
                expect((await page.run(moving)) !== before, `${which} does not move in full motion`);
                await page.run('budget.air.left = 0; budget.air.run(3)');
                const gentle = await page.run(moving);
                await page.run('budget.air.run(1.5)');
                expect((await page.run(moving)) !== gentle, `${which} does not move in gentle motion`);
              }
            }
            await finished(page);
          }
        });
      }
    }

    await check('weather-looks a storm lights every few seconds in full motion and seldom in gentle', async () => {
      const page = await ready(dev);
      // The times, by the weather's clock, at which a light begins.
      const lights = (seconds) => page.run(`(() => {
        const { air } = budget;
        const at = [];
        for (let t = 0, last = air.flash; t < ${seconds}; t += 0.1) {
          air.run(0.1);
          if (air.flash !== null && (last === null || air.flash < last)) at.push(Math.round(t * 10) / 10);
          last = air.flash;
        }
        return at;
      })()`);
      await page.run(`budget.air.hold(); budget.sky.set(${scene('thunder')}); budget.air.start(1e4)`);
      const full = await lights(30);
      expect(full[0] <= 1.7, `the first comes ${full[0]} s into the storm`);
      const gaps = full.slice(1).map((t, i) => t - full[i]);
      expect(gaps.length >= 3 && gaps.every((gap) => gap >= 3.9 && gap <= 6.2), `in full motion they come ${gaps.map((g) => g.toFixed(1))} apart`);
      await page.run('budget.air.left = 0.01');
      const gentle = await lights(90);
      const apart = gentle.slice(1).map((t, i) => t - gentle[i]);
      expect(apart.length >= 1 && apart.every((gap) => gap >= 19.5 && gap <= 36), `in gentle motion they come ${apart.map((g) => g.toFixed(1))} apart`);
      await finished(page);
    });

    await check('weather-looks a low bar alone has less fall than a card', async () => {
      const page = await ready(dev);
      // Drops in the air once it has rained for a while, each screen alone.
      const drops = async (name) => {
        await push(page, name, name === 'account' ? await page.run(`budget.data?.accounts?.[0]?.id || ''`) : '');
        await page.run(`budget.air.hold(); budget.sky.set({ weather: '' }); budget.sky.set(${scene('rain')}); budget.air.start(1e4); budget.air.run(4)`);
        const n = await page.run('budget.air.falls.length');
        await page.run('budget.pop()');
        await page.until('!budget.stack.length', 'the page to go');
        return n;
      };
      const bar = await drops('settings');
      const card = await drops('profile');
      expect(bar > card * 0.45 && bar < card * 0.75, `a bar has ${bar} drops to a card's ${card}`);
      await finished(page);
    });

    await check('weather-looks the moon keeps clear of words', async () => {
      const page = await ready(dev);
      // A sky of its own, cut to words where the first place for a moon is: it takes the second, and with those taken
      // too, none.
      const moon = (words) => page.run(`(() => {
        budget.air.set({ weather: 'sun', night: '1' });
        const sky = budget.skyIn({ name: 'try', sort: 'card' });
        sky.size({ x: 0, y: 0, W: 390, H: 300, barY: 272 });
        sky.cut(${JSON.stringify(words)});
        sky.paint();
        // Warm, where the blue has nothing of its own.
        const warm = (x, y) => {
          const [r, , b, a] = sky.still.getContext('2d').getImageData((x - 8) * 2, y * 2, 1, 1).data;
          return a > 100 && r > b + 20;
        };
        return [34, 92, 140].map((y) => warm(390 - 42, y));
      })()`);
      await page.send('Emulation.setDeviceMetricsOverride', { ...phone, deviceScaleFactor: 2, mobile: true });
      const word = (top) => ({ left: 330, top, width: 40, height: 14 });
      expect((await moon([])).join() === 'true,false,false', 'it does not take the first place with nothing there');
      expect((await moon([word(30)])).join() === 'false,true,false', 'it does not move on from words');
      expect((await moon([word(20), word(80), word(135)])).join() === 'false,false,false', 'it stands on words');
      await finished(page);
    });
  });

  await withState('new-admin', '', async (dev) => {
    for (const dark of [false, true]) {
      await check(`weather-looks words read with nothing to show, ${dark ? 'dark' : 'light'}`, async () => {
        const page = await ready(dev, { dark });
        await reads(page, 'first');
        await finished(page);
      });
    }
  });
}
