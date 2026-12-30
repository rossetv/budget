// The weather on a walk through every screen, so that none is forgotten, now or when one is added.

const SNOW = `{ weather: 'snow', night: '', level: 0.6 }`;

// These work on what the page under them holds, so they open by their row on an account.
const BY_ROW = ['sees', 'whose'];

export default async function weatherWalk({ withState, check, open, finished, expect, phone, computer }) {
  // Snow by a clock of the check's own. Neither the place's own weather nor the piggy's steps may take a hand.
  async function ready(dev, size = phone) {
    const page = await open(dev.address, size);
    await page.until(`!!budget.view.page && !document.querySelector('.week.blank')`, 'the figures');
    await page.settled();
    await page.run(`Object.defineProperty(budget.whereabouts, 'asking', { get: () => true }), budget.piggy.pet.fidget = 1e9`);
    await page.run(`budget.sky.set(${SNOW}), budget.air.hold(), budget.air.start(1e4)`);
    // Notes every time that what falls is emptied, however briefly.
    await page.run(`(() => {
      let { falls } = budget.air;
      window.bare_ = 0;
      Object.defineProperty(budget.air, 'falls', { get: () => falls, set: (next) => ((falls = next), next.length || window.bare_++) });
    })()`);
    return page;
  }
  const run = (page, seconds = 0.5) => page.run(`budget.air.run(${seconds})`);
  // Whether flakes are on a place's canvas, over a few moments, since in a low bar there are few.
  const flakes = (page, name) =>
    page.run(`(() => {
      const { sky } = [...budget.air.places].find((place) => place.name === '${name}');
      const c = sky.moving;
      if (!c.isConnected || !c.width) return false;
      for (let i = 0; i < 8; i++) {
        budget.air.run(0.3);
        if (c.getContext('2d').getImageData(0, 0, c.width, c.height).data.some((v, at) => at % 4 === 3 && v > 40)) return true;
      }
      return false;
    })()`);
  async function draws(page, name, when) {
    const drawn = await run(page);
    expect(drawn[name] > 0, `${when}, ${name} draws nothing: ${JSON.stringify(drawn)}`);
  }
  const still = async (page, when) => {
    const [bare, falls] = await page.run('[window.bare_, budget.air.falls.length]');
    expect(!bare && falls > 0, `${when} what falls went back to none ${bare} times, and ${falls} fall`);
  };

  const rested = (page) => page.until('budget.stack.at(-1).x === 0', 'the page to stand');
  async function toView(page, id) {
    await page.run(`budget.deck.to('${id}')`);
    await page.until(`budget.deck.id === '${id}' && !budget.deck.moving`, `the ${id} view`);
  }
  async function push(page, name, id) {
    await page.run(`budget.push(${JSON.stringify(name)}, ${JSON.stringify(id) ?? 'undefined'})`);
    await rested(page);
    await page.settled();
  }
  async function pop(page) {
    const left = await page.run('budget.stack.length - 1');
    await page.run('budget.pop()');
    await page.until(`document.querySelectorAll('#app > .screen.over').length === ${left}`, 'the page to have gone');
  }

  // Which of what there is each page that shows one thing is opened on.
  const ids = (page) =>
    page.run(`Promise.all([kit.api('GET', '/api/accounts'), budget.askHouse()]).then(([{ accounts, assets }, house]) => {
      const person = house.people.find((one) => one.id !== budget.view.page.me).id;
      return { account: accounts[0].id, asset: assets[0].id, bank: house.banks[0].id, budget: 'current', person, zone: person };
    })`);

  await withState('swipe', '', async (dev) => {
    await check('weather-walk every page has snow in it, and what falls goes on in and out', async () => {
      const page = await ready(dev);
      const id = await ids(page);
      expect(Object.values(id).every(Boolean), `nothing to open a page on: ${JSON.stringify(id)}`);
      const names = await page.run('Object.keys(budget.views)');
      expect(names.includes('account') && names.length > 20, `the app names ${names}`);
      // An account whose page has the rows the others open by.
      const rows = BY_ROW.map((name) => `[data-go="${name}/"]`).join();
      let owner;
      for (const one of await page.run(`kit.api('GET', '/api/accounts').then(({ accounts }) => accounts.map((a) => a.id))`)) {
        await push(page, 'account', one);
        if ((await page.run(`budget.stack.at(-1).el.querySelectorAll('${rows}').length`)) === BY_ROW.length) owner = one;
        await pop(page);
        if (owner) break;
      }
      expect(owner, `no account has a row for each of ${BY_ROW}`);

      const failed = [];
      for (const name of names) {
        try {
          const byRow = BY_ROW.includes(name);
          if (byRow) await push(page, 'account', owner);
          const under = byRow ? 'page-account' : 'home';
          if (byRow) await page.run(`budget.stack.at(-1).el.querySelector('[data-go="${name}/"]').click()`);
          else await page.run(`budget.push(${JSON.stringify(name)}, ${JSON.stringify(id[name]) ?? 'undefined'})`);
          // Held half way in.
          await page.run(`(() => {
            const p = budget.stack.at(-1);
            p.stop();
            budget.place(p, budget.app.clientWidth / 2);
          })()`);
          expect((await page.run('budget.stack.at(-1).name')) === name, 'another page opened');
          await draws(page, `page-${name}`, 'on the way in');
          await page.run('budget.place(budget.stack.at(-1), 0)');
          await page.settled();
          await draws(page, `page-${name}`, 'open');
          expect(await flakes(page, `page-${name}`), 'open, no flake shows in it');
          await still(page, 'on the way in');
          await pop(page);
          await draws(page, under, 'left');
          await still(page, 'on the way out');
          if (byRow) await pop(page);
        } catch (failure) {
          failed.push(`${name}: ${failure.message}`);
          await page.run('(() => { while (budget.stack.length) budget.pop(0, true); window.bare_ = 0; })()');
        }
      }
      expect(!failed.length, failed.join('\n'));
      await finished(page);
    });

    await check('weather-walk each view of the home and an earlier week have it, scrolled too', async () => {
      const page = await ready(dev);
      await page.until('budget.deck.on', 'the views');
      // Down to the small header, which has a sky of its own, and back up.
      const scrolled = async (when) => {
        await page.run('budget.home.scrollTop = 9999');
        await page.until(`!!document.querySelector('.cap.tight .capbg .wx-moving')`, `the small header of ${when}`);
        const down = await run(page);
        expect(down.cap > 0 && !down.home, `scrolled, ${when} drew ${JSON.stringify(down)}`);
        await page.run('budget.home.scrollTop = 0');
        await page.until(`!document.querySelector('.cap.tight')`, 'the header to go');
        const up = await run(page);
        expect(up.home > 0 && !up.cap, `scrolled back, ${when} drew ${JSON.stringify(up)}`);
      };
      for (const id of ['worth', 'savings', 'investments', 'budget']) {
        await toView(page, id);
        await draws(page, 'home', id);
        expect(await flakes(page, 'home'), `no flake shows on ${id}`);
        await scrolled(id);
        await still(page, `on ${id}`);
      }
      await page.run(`dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }))`);
      await page.until('budget.view.ago === 1 && !budget.view.settle', 'the week before');
      await draws(page, 'home', 'the week before');
      expect(await flakes(page, 'home'), 'no flake shows in the week before');
      await scrolled('the week before');
      await still(page, 'in the week before');
      await finished(page);
    });

    await check('weather-walk Net worth left open for an hour still snows, no deeper than the weather gives', async () => {
      const page = await ready(dev);
      await page.until('budget.deck.on', 'the views');
      await toView(page, 'worth');
      // A show starts a little short of its depth and grows to it.
      await page.run(`budget.air.rest(), budget.sky.set({ weather: '' }), budget.sky.set(${SNOW}, true)`);
      expect((await page.run('budget.air.level')) < 0.6, 'it starts as deep as it gets');
      // Nothing is put on a canvas for the hour, which takes long and changes nothing.
      const drawn = await page.run(`(() => {
        const paint = CanvasRenderingContext2D.prototype;
        const own = ['clearRect', 'drawImage', 'fill', 'fillRect', 'stroke', 'fillText'].map((name) => [name, paint[name]]);
        for (const [name] of own) paint[name] = () => {};
        const drawn = budget.air.run(3600);
        for (const [name, was] of own) paint[name] = was;
        return drawn;
      })()`);
      expect(drawn.home > 3600, `in an hour it drew ${drawn.home} times`);
      const level = await page.run('budget.air.level');
      expect(level === 0.6, `it lies ${level} deep, and the weather gives 0.6`);
      await draws(page, 'home', 'an hour on');
      expect(await flakes(page, 'home'), 'an hour on no flake shows');
      expect((await page.run('budget.air.falls.length')) > 0, 'nothing falls');
      await finished(page);
    });

    await check('weather-walk on a computer an account has the sky in its left panel and Settings in a bar across the page', async () => {
      const page = await ready(dev, computer);
      const id = await ids(page);
      expect(Object.values(id).every(Boolean), `nothing to open a page on: ${JSON.stringify(id)}`);
      const seen = (name, host) =>
        page.run(`(() => {
          const el = budget.stack.at(-1).el;
          const box = (one) => el.querySelector(one).getBoundingClientRect();
          const sky = box('${host} .wx-still');
          const foot = el.querySelector('.wx-foot');
          const snow = foot && foot.getContext('2d').getImageData(0, 0, foot.width, foot.height).data.some((v, at) => at % 4 === 3 && v > 100);
          const app = budget.app.getBoundingClientRect();
          return {
            left: sky.left - app.left, right: sky.right - app.left, wide: app.width,
            body: el.querySelector('.deck-body') ? box('.deck-body').left - app.left : 0,
            atFoot: !!foot && Math.abs(foot.getBoundingClientRect().bottom - sky.bottom) < 2, snow: !!snow,
            pale: [...budget.air.places].find((place) => place.name === '${name}').sky.pale,
          };
        })()`);
      await push(page, 'account', id.account);
      await draws(page, 'page-account', 'on an account');
      const account = await seen('page-account', '.deck-card');
      expect(account.right < account.wide / 2 && account.body >= account.right - 1, `the panel stands at ${JSON.stringify(account)}`);
      expect(account.atFoot && account.snow, `no snow along the panel's bottom: ${JSON.stringify(account)}`);
      await pop(page);
      await push(page, 'settings');
      await draws(page, 'page-settings', 'on Settings');
      expect(await flakes(page, 'page-settings'), 'no flake shows on Settings');
      const bar = await seen('page-settings', '.lead-sky');
      expect(bar.left < 1 && bar.right > bar.wide - 1 && !bar.pale, `the bar is ${JSON.stringify(bar)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('weather-walk a form is typed in and searched in the snow, and a touch on its bar sweeps none', async () => {
      const page = await ready(dev);
      await push(page, 'add-asset');
      await page.until(`!!budget.stack.at(-1).el.querySelector('input[name=symbol]')?.offsetHeight`, 'the field');
      const middle = (selector) =>
        page.run(`(() => {
          const r = [...budget.stack.at(-1).el.querySelectorAll('${selector}')].find((one) => one.offsetHeight).getBoundingClientRect();
          return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
        })()`);
      const touch = (type, at) => page.send('Input.dispatchTouchEvent', { type, touchPoints: at ? [at] : [] });
      const tap = async (selector) => {
        await touch('touchStart', await middle(selector));
        await touch('touchEnd');
      };
      await tap('input[name=symbol]');
      await page.send('Input.insertText', { text: 'EXB' });
      await tap('.field .btn.wide');
      await page.until(`budget.stack.at(-1).el.querySelector('.acc-results').textContent.includes('Example Bond Index Inc')`, 'what the search found');

      // Snow lies along the paper's edge, under the bar. A finger is drawn along it.
      const lies = () => page.run(`[budget.stack.at(-1).el.querySelector('.wx-edge').toDataURL(), budget.air.level, budget.stack.length].join()`);
      const y = await page.run(`(() => {
        const edge = budget.stack.at(-1).el.querySelector('.lead-lip').getBoundingClientRect();
        return edge.top - 4;
      })()`);
      const before = await lies();
      await touch('touchStart', { x: 100, y });
      for (let x = 130; x <= 340; x += 30) await touch('touchMove', { x, y });
      await touch('touchEnd');
      // Two frames on, or what the finger stirred would not have been drawn.
      await page.run('new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => (budget.air.run(0.1), done()))))');
      expect((await lies()) === before, 'the touch swept the snow, or took the page away');
      await finished(page);
    });
  });
}
