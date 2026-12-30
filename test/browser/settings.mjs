// The first page of Settings, and the categories.

export default async function settings(helpers) {
  await firstPage(helpers);
  await categories(helpers);
  await bar(helpers);
  await covering(helpers);
}

// In the page, on a picture taken with the bar's words away: the contrast of white against the brightest thing
// where each stood, how blue the bar is at both edges of the app, and how blue its lower middle is.
const SEEN = `async (shot, words) => {
  const bytes = Uint8Array.from(atob(shot), (c) => c.charCodeAt(0));
  const picture = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
  const ctx = new OffscreenCanvas(picture.width, picture.height).getContext('2d', { willReadFrequently: true });
  ctx.drawImage(picture, 0, 0);
  const light = (c) => (c <= 10.31 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4);
  const contrasts = words.map((r) => {
    const data = ctx.getImageData(r.left, r.top, r.width, r.height).data;
    let most = 0;
    for (let i = 0; i < data.length; i += 4)
      most = Math.max(most, 0.2126 * light(data[i]) + 0.7152 * light(data[i + 1]) + 0.0722 * light(data[i + 2]));
    return 1.05 / (most + 0.05);
  });
  const app = budget.app.getBoundingClientRect();
  const lead = top_().querySelector('.lead').getBoundingClientRect();
  const blue = (x, y) => { const [r, , b] = ctx.getImageData(x, y, 1, 1).data; return b - r; };
  return {
    contrasts,
    edges: [blue(app.left + 2, lead.top + 30), blue(app.right - 3, lead.top + 30)],
    paper: blue(app.left + app.width / 2, lead.bottom - 4),
  };
}`;

async function bar({ withState, check, open, finished, phone, computer, expect, pause, quoted, clickAt, type }) {
  await withState('several-accounts', '', async (dev) => {
    await check('settings pages with no card have a blue bar across the page, with words that read', async () => {
      for (const size of [phone, computer])
        for (const dark of [false, true]) {
          const page = await open(dev.address, size, dark);
          await page.until(`!!budget.view.page`, 'the app');
          for (const [args, done] of [
            [`'settings'`, `!!top_().querySelector('button.row')`],
            [`'add-asset'`, `!!top_().querySelector('input[name=symbol]')`],
            [`'bank', 'nothing'`, `/no longer connected/.test(top_().textContent)`],
            [`'asset', 'nothing'`, `/no longer here/.test(top_().textContent)`],
          ]) {
            await page.run(`budget.push(${args})`);
            await page.until(`budget.stack.at(-1).x === 0 && ${done}`, `${args}`);
            const words = await page.run(`[...top_().querySelectorAll('.lead .backto span, .lead h1')].map((el) => {
              const range = document.createRange();
              range.selectNodeContents(el);
              const { left, top, width, height } = range.getBoundingClientRect();
              const colour = getComputedStyle(el).color;
              el.style.visibility = 'hidden';
              return { left, top, width, height, colour };
            })`);
            const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
            const seen = await page.run(`(${SEEN})(${quoted(data)}, ${quoted(words)})`);
            const where = `${args} at ${size.width}${dark ? ', dark' : ''}: ${quoted([words, seen])}`;
            expect(words.every((w) => w.colour === 'rgb(255, 255, 255)') && seen.contrasts.every((c) => c >= 4.5), where);
            expect(seen.edges.every((b) => b > 100) && seen.paper < 60, where);
            await page.run(`budget.pop(0, true)`);
          }
          await finished(page);
        }
    });

    await check('settings the blue bar grows with a title of several lines', async () => {
      const page = await open(dev.address, { width: 320, height: 700 });
      await page.until(`!!budget.view.page`, 'the app');
      await page.run(`budget.push('add-asset')`);
      await page.until(`budget.stack.at(-1).x === 0 && !!top_().querySelector('input[name=symbol]')`, 'the form');
      const at = await page.run(`(() => {
        top_().querySelector('.lead h1').textContent = 'Wilhelmina Worthington-Wemmerm’s cards';
        const box = (what) => top_().querySelector(what).getBoundingClientRect();
        return {
          title: box('.lead h1').bottom, lip: box('.lead-lip').top, bar: box('.lead').height, sky: box('.lead-sky').height,
          clear: parseFloat(getComputedStyle(top_().closest('.over')).scrollPaddingTop),
        };
      })()`);
      expect(at.title <= at.lip && at.sky === at.bar && at.clear >= at.bar, `the bar stands at ${quoted(at)}`);
      await finished(page);
    });

    await check('settings the bar leaves the field and Search of Add something you own to work', async () => {
      for (const size of [phone, computer]) {
        const page = await open(dev.address, size);
        await page.until(`!!budget.view.page`, 'the app');
        await page.run(`budget.push('add-asset')`);
        await page.until(`budget.stack.at(-1).x === 0 && !!top_().querySelector('input[name=symbol]')`, 'the form');
        // Once the form has come in from the side.
        await page.until(`!document.getAnimations().some((a) => a.playState === 'running' && a.effect.getComputedTiming().endTime !== Infinity)`, 'the form at rest');
        const centre = (find) => page.run(`(() => { const r = ${find}.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
        await clickAt(page, ...(await centre(`top_().querySelector('input[name=symbol]')`)));
        expect(await page.run(`document.activeElement.name === 'symbol'`), `the field takes no press at ${size.width}`);
        await type(page, 'input[name=symbol]', 'EXB');
        await clickAt(page, ...(await centre(`byText_('button', 'Search')`)));
        await page.until(`top_().textContent.includes('Example Bond Index Inc')`, 'what Search found');
        await finished(page);
      }
    });
  });
}

// What the weather is told of pages: whether something stands over one, and when one starts to go.
async function covering({ withState, check, open, finished, phone, computer, expect, pause, quoted }) {
  await withState('usual', '', async (dev) => {
    await check('settings a page is covered only by what stands still over it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const is = async (what, wanted, when) =>
        expect((await page.run(what)) === wanted, `${what} is not ${quoted(wanted)} ${when}`);
      const rest = () => page.until(`budget.stack.at(-1).x === 0`, 'the page at rest');
      const touch = (type, x) =>
        page.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y: 500, id: 1 }] });
      // A finger drags the page on top across by so far, and holds it there.
      const drag = async (dx) => {
        await touch('touchStart', 30);
        for (let i = 1; i <= 5; i++) await touch('touchMove', 30 + (dx * i) / 5);
        await pause(200);
        // Held still a moment, so that letting go throws nothing.
        await touch('touchMove', 31 + dx);
      };
      await page.run(`window.said = []; budget.pageMoves.on((what, p) => said.push(what + ' ' + p.name));
        window.home = document.querySelector('#home')`);

      await is(`(budget.push('settings'), budget.covered(home))`, false, 'as Settings slides in');
      await is(`said[0]`, 'opened settings', 'first of all');
      await rest();
      await is(`budget.covered(home)`, true, 'under Settings at rest');
      await drag(80);
      await is(`budget.covered(home)`, false, 'in a drag back');
      await touch('touchEnd');
      await rest();
      await is(`budget.covered(home)`, true, 'once the drag is given up');

      await page.run(`window.under = budget.stack.at(-1).el`);
      await is(`(budget.push('add-asset'), budget.covered(under))`, false, 'as a page slides in over it');
      await rest();
      await is(`budget.covered(under)`, true, 'under a page at rest');
      await page.run(`window.going = budget.stack.at(-1).el`);
      await drag(260);
      await is(`budget.covered(under)`, false, 'in a drag back');
      await is(`said.includes('left add-asset')`, false, 'while the drag lasts');
      await touch('touchEnd');
      await is(`said.includes('left add-asset')`, true, 'as the drag is let go of');
      await is(`budget.covered(going)`, false, 'on a page sliding out');
      await is(`budget.covered(under)`, false, 'on the page it slides off');

      await page.run(`window.photo = kit.h('.viewer'); budget.sheet.append(photo)`);
      await is(`budget.covered(going)`, true, 'with the receipt photo open');
      await page.run(`photo.inert = true`);
      await is(`budget.covered(going)`, false, 'once the photo is closing');
      await page.run(`photo.remove()`);
      await is(`(budget.leave(), budget.covered(home))`, false, 'as the last page slides out');
      await finished(page);
    });

    await check('settings a sheet that fills the window covers, and the weather goes on as it goes', async () => {
      for (const size of [phone, computer]) {
        const page = await open(dev.address, size);
        await page.until(`!!budget.view.page && document.querySelector('.bar').clientWidth > 0 && !!budget.insightsSheets`, 'the app');
        await page.run(`window.home = document.querySelector('#home');
          budget.sky.set({ weather: 'snow', night: '', level: 0.7 });
          budget.air.hold();
          // What is drawn behind a sheet: not its own sky, the panel.
          window.drawn = () => Object.entries(budget.air.run(1)).reduce((sum, [place, n]) => (place === 'panel' ? sum : sum + n), 0)`);
        const is = async (what, wanted, when) =>
          expect((await page.run(what)) === wanted, `${what} is not ${quoted(wanted)} ${when}, at ${size.width}`);
        await page.until('drawn() > 0', 'the weather');
        // The week's recap, and a sheet with the look of a reached goal.
        for (const [name, raise] of [
          ['the recap', `kit.api('GET', '/api/insights?range=week').then((d) => budget.insightsSheets.recap(d))`],
          ['a reached goal', `budget.raise([kit.h('h2', 'All saved'), kit.h('p', 'Holiday')], { cls: 'gl-done' })`],
        ]) {
          await is(`Promise.resolve(${raise}).then(() => budget.covered(home))`, false, `as ${name} comes in`);
          await page.until('budget.covered(home)', `${name} to cover the home`);
          await is('drawn()', 0, `behind ${name}`);
          await is('(budget.shut(), budget.covered(home))', false, `as ${name} goes`);
          await is('drawn() > 0', true, `once ${name} is on its way out`);
          await page.until(`document.getElementById('sheet').hidden`, `${name} to be gone`);
        }
        await finished(page);
      }
    });
  });
}

async function firstPage({
  withState, check, open, finished, phone, fits, expect, pause, quoted, asJson, inSettings, type,
}) {
  await withState('usual', '', async (dev) => {
    await check('settings a message stands clear of Add a person, at the foot, as on a person’s page', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      // Where the message stands once it has come, against the button and the window.
      const stands = async () => {
        await page.run(`kit.toast('Not saved.')`);
        await pause(800);
        return page.run(`(() => {
          const toast = document.getElementById('toast').getBoundingClientRect();
          const add = top_().querySelector('[aria-label="Add a person"]')?.getBoundingClientRect();
          return { top: toast.top, bottom: toast.bottom, half: innerHeight / 2, covers: !!add && add.top < toast.bottom && add.bottom > toast.top };
        })()`);
      };
      await page.until(`!!top_().querySelector('[aria-label="Add a person"]')`, 'Settings');
      const settings = await stands();
      expect(!settings.covers && settings.top > settings.half, `on Settings it stands at ${quoted(settings)}`);
      await page.run(`top_().querySelector('button[data-go^="person/"]').click()`);
      await page.until(`heading_() !== 'Settings'`, 'a person');
      await page.settled();
      const person = await stands();
      expect(person.top > person.half, `on a person’s page it stands at ${quoted(person)}`);
      await finished(page);
    });
  });

  // What the lists hold, as made-up answers, so that every count differs from the others.
  const counted = (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const answer = await ask(...args);
          const made = { '/api/limits': () => ({ rows: [1, 2] }), '/api/rules': () => ({ rules: [1, 2, 3] }),
            '/api/regular': () => ({ coming: [1], later: [1, 2, 3], stopped: [1] }) }[args[0]];
          // The pages behind the rows are given the server's own answers.
          return made && !window.counted_ ? new Response(JSON.stringify(made()), answer) : answer;
        };
      })()`,
    });
  const text = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const back = async (page) => {
    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings again');
  };

  await withState('usual', '', async (dev) => {
    await check('settings shows the budget, the people, the banks, the counts and the share prices, and opens each', async () => {
      const page = await open(dev.address, phone, false, counted);
      await inSettings(page);
      const settings = await asJson(page, '/api/settings');
      await page.until(`/Regular payments 5/.test(top_().innerText.replace(/\\s+/g, ' '))`, 'the counts');
      const shown = await text(page);
      for (const pattern of [
        /€[\d,.]+ every week On \w+days, into \S/,
        /People A Alex Everything S Sam 1 month J Jamie This week only/,
        /Banks Example Bank \d+ days left/,
        new RegExp(`Categories ${settings.categories.length} Limits 2 Category rules 3 Regular payments 5`),
        /Share prices Alpha Vantage No key/,
      ]) expect(pattern.test(shown), `Settings reads “${shown}”, not ${pattern}`);
      await fits(page);
      await page.run(`window.counted_ = true`);

      const opens = async (find, heading) => {
        await page.run(`${find}.click()`);
        await page.until(heading, `the page behind ${find}`);
        await fits(page);
        await back(page);
      };
      await opens(`top_().querySelector('button.sw-grand')`, `heading_() !== 'Settings'`);
      await opens(`top_().querySelector('button[data-go^="person/"]')`, `heading_() !== 'Settings'`);
      await opens(`top_().querySelector('[aria-label="Add a person"]')`, `heading_() !== 'Settings'`);
      await opens(`byText_('button.row', 'Example Bank')`, `heading_().includes('Example Bank')`);
      await opens(`top_().querySelector('[aria-label^="Connect"]')`, `heading_() !== 'Settings'`);
      for (const name of ['Categories', 'Limits', 'Category rules', 'Regular payments'])
        await opens(`byText_('button.row', ${quoted(name)})`, `heading_() === ${quoted(name)}`);
      await opens(`byText_('button.row', 'Alpha Vantage')`, `heading_() === 'Share prices'`);
      await finished(page);
    });
  });

  await withState('disconnected-admin', '', async (dev) => {
    await check('settings names a bank that needs reconnecting', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const shown = await text(page);
      expect(/Example Bank Needs reconnecting/.test(shown), `Settings reads “${shown}”`);
      await finished(page);
    });
  });

  await withState('new-admin', '', async (dev) => {
    await check('settings before any bank says none is connected and offers to connect one', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const shown = await text(page);
      expect(/Banks None connected/.test(shown), `Settings reads “${shown}”`);
      expect(await page.run(`!!top_().querySelector('[aria-label="Connect a bank"]')`), 'no way to connect one');
      await finished(page);
    });
  });
}

// Every category is added, renamed, given a picture and deleted on its page, as from a purchase's own list.
async function categories({ withState, check, open, finished, phone, fits, expect, asJson, inSettings, type, quoted, pressKey }) {
  await withState('rules', '', async (dev) => {
    await check('settings categories are added, renamed, given a picture and deleted with their rules named', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await page.run(`byText_('button.row', 'Categories').click()`);
      await page.until(`heading_() === 'Categories'`, 'Categories');
      const named = async (name) => (await asJson(page, '/api/settings')).categories.find((one) => one.name === name);
      const row = (name) => `byText_('.sw-cat > .row', ${quoted(name)})`;
      const has = (name) => page.until(`!!${row(name)}`, `${name} on the page`);
      const open_ = (name) => page.run(`${row(name)}.click()`);

      await page.run(`top_().querySelector('[aria-label="Add a category to Spending"]').click()`);
      await page.until(`!!top_().querySelector('.sw-cat.open .catname')`, 'the new category');
      await type(page, '.sw-cat.open .catname', 'Hobbies');
      await page.run(`top_().querySelector('.sw-cat.open .catsave').click()`);
      await has('Hobbies');
      expect((await named('Hobbies'))?.icon === 'tag', 'it was not added');
      await fits(page);

      await open_('Hobbies');
      await page.until(`top_().querySelector('.sw-cat.open .catname')?.value === 'Hobbies'`, 'it opened');
      await type(page, '.sw-cat.open .catname', 'Crafts');
      await page.run(`top_().querySelector('.sw-cat.open .catname').dispatchEvent(new Event('blur'))`);
      await page.until(`!!${row('Crafts')}`, 'the new name');
      expect(!!(await named('Crafts')), 'the new name was not saved');
      await page.run(`top_().querySelector('.sw-cat.open input[value="paw"]').click()`);
      // Opened again while it still folds, the row would have the old field in it too.
      await page.until(`!top_().querySelector('.sw-cat-fold')`, 'it to close once a picture is chosen');
      expect((await named('Crafts'))?.icon === 'paw', 'the picture was not saved');

      // Escape drops what was typed, and leaving the field after it saves nothing.
      await open_('Crafts');
      await page.until(`top_().querySelector('.sw-cat.open .catname')?.value === 'Crafts'`, 'it opened again');
      await page.run(`top_().querySelector('.sw-cat.open .catname').focus()`);
      await type(page, '.sw-cat.open .catname', 'Half typ');
      await pressKey(page, 'Escape');
      await page.run(`document.activeElement.blur()`);
      await page.until(`!top_().querySelector('.sw-cat.open')`, 'it to close');
      await page.settled();
      expect(!!(await named('Crafts')) && !(await named('Half typ')), 'the name half typed was saved');

      await open_('Eating out');
      await page.until(`!!top_().querySelector('.sw-cat.open .catdel')`, 'it opened');
      // Renamed and deleted without the row being folded.
      await type(page, '.sw-cat.open .catname', 'Dining');
      await page.run(`top_().querySelector('.sw-cat.open .catname').dispatchEvent(new Event('blur'))`);
      await page.until(`!!${row('Dining')}`, 'the new name');
      await page.run(`top_().querySelector('.sw-cat.open .catdel').click()`);
      await page.until(`!top_().querySelector('.sw-cat.open .catsure').hidden`, 'the question');
      const asked = await page.run(`top_().querySelector('.sw-cat.open .catsure').innerText`);
      expect(/Delete Dining\?/.test(asked) && /\d+ rules? (is|are) deleted too/.test(asked), `it asks “${asked}”`);
      await page.run(`top_().querySelector('.sw-cat.open .catgone').click()`);
      await page.until(`!${row('Dining')}`, 'it to go');
      expect(!(await named('Dining')), 'it was not deleted');
      await finished(page);
    });
  });
}
