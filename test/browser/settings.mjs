// The first page of Settings, and the categories.

export default async function settings(helpers) {
  await firstPage(helpers);
  await categories(helpers);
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
