// Choosing the cards among many, and naming them.
export default async function cards({
  withState, everyLook, check, open, finished, reload, phone, fits, expect, tap, pressKey, type, setField, dayFrom, pickDay, snap, backWord, inSettings, fromMenu, ask, asJson, failRequests, sheetOpen, pressOn, PAGE_HELPERS,
}) {
  // ---- choosing among 25 cards

  await everyLook('the admin chooses cards among many, by search and by digits', 'settings-many', 'alex', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await inSettings(page);
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    expect((await backWord(page)) === 'Settings', `a person’s page leads back to ${await backWord(page)}`);
    await snap(page, 'person-cards');
    await tap(page, 'button.row', 'Cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards');
    await fits(page);

    const older = () => page.run(`+(top_().innerText.match(/(\\d+) older cards?, unused since/) || [])[1]`);
    const rows = () => page.run(`[...top_().querySelectorAll('.way')].filter((r) => r.offsetParent && r.querySelector('input[type=checkbox]')).map((r) => r.innerText.replace(/\\s+/g, ' ').trim())`);
    const tickedRows = () => page.run(`[...top_().querySelectorAll('input[type=checkbox]')].filter((i) => i.offsetParent && i.checked).length`);
    const olderBefore = await older();
    expect(olderBefore === 6, `the page counts ${olderBefore} older cards, not 6`);
    const all = await rows();
    expect(all.length >= 19, `only ${all.length} cards are listed of the 19 that were used lately or are Sam’s`);
    const ticks = await tickedRows();
    await snap(page, 'cards');

    // by the name of a shop: only the cards used at one of that name
    await type(page, 'input.search', 'tide');
    await page.until(`/cards? used at a shop like/.test(top_().innerText)`, 'the search to narrow the list');
    const found = await rows();
    expect(found.some((row) => /4113/.test(row)) && !found.some((row) => /4101/.test(row)), `searching tide found ${JSON.stringify(found)}`);
    await snap(page, 'cards-search');
    // by digits, and a tick made during a search is kept
    await type(page, 'input.search', '4107');
    await page.until(`/Lantern Books/.test(top_().innerText) && !/Mastercard 4113/.test(top_().innerText)`, 'the search by digits');
    expect((await rows()).length === 1, `searching 4107 found ${JSON.stringify(await rows())}`);
    await page.run(`top_().querySelector('input[type=checkbox]:not(:checked)').click()`);
    // nothing fits
    await type(page, 'input.search', 'zzzzq');
    await page.until(`/nothing|no card|No card/i.test(top_().innerText)`, 'the line that nothing fits');
    await snap(page, 'cards-none');
    await type(page, 'input.search', '');
    await page.until(`/Mastercard 4101/.test(top_().innerText)`, 'the whole list again');
    expect((await tickedRows()) === ticks + 1, 'the tick made during the search was not kept');

    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === 'Sam' && top_().innerText.includes('${ticks + 1} cards')`, 'the card counted on Sam’s page');
    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings');

    // a later tracking start leaves more cards out, and says so
    await page.run(`top_().querySelector('[data-go="budget/current"]').click()`);
    await tap(page, 'button.row', 'Purchases since');
    await page.until(`heading_() === 'Purchases'`, 'the tracking screen');
    await pickDay(page, 'button[name=from]', await dayFrom(page, 0));
    await page.until(`/Hides \\d+ older purchase/.test(top_().innerText)`, 'the note');
    await page.run(`top_().querySelector('button.save').click()`);
    await page.until(`heading_() !== 'Purchases'`, 'the page after the start');
    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings after the start');
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    await tap(page, 'button.row', 'Cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards again');
    const now = await older();
    expect(now > 6, `with tracking from today, ${now} older cards are not listed`);

    // the digits of an older card say that it was used before, and whose it is
    await type(page, 'input.digits', '4101');
    await page.until(`/Mastercard 4101/.test(top_().innerText)`, 'the older card in the list');
    const said = await page.run(`byText_('.way', '4101', top_()).innerText.replace(/\\s+/g, ' ')`);
    expect(/before tracking began/.test(said) && !/Not used yet/.test(said), `the older card reads: ${said}`);
    await finished(page);
  });

  // ---- naming a card

  const toCards = async (page) => {
    await page.settled();
    await inSettings(page);
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    await tap(page, 'button.row', 'Cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards');
    // The page slides in, and a real press has to land where it ends up.
    await page.until(`/\\(0px/.test(top_().style.transform) && !top_().getAnimations({ subtree: true }).some((a) => a.playState === 'running' && a.effect.getTiming().iterations === 1)`, 'the page to come to rest');
  };
  const cardRow = (digits) => `top_().querySelector('[data-way="card/${digits}"]')`;
  const ticked = (page, digits) => page.run(`${cardRow(digits)}.querySelector('input[type=checkbox]').checked`);
  const rowSays = (page, digits) => page.run(`${cardRow(digits)}.innerText.replace(/\\s+/g, ' ').trim()`);
  const nameField = (digits) => `${cardRow(digits)}?.querySelector('input.titleedit')`;
  const cardName = async (page, digits) =>
    (await asJson(page, '/api/settings')).ways.find((way) => way.kind === 'card' && way.last4 === digits).name || '';
  // Keys a character at a time, so that a Space reaches the row as a key and not only as text.
  const typeKeys = async (page, text) => {
    for (const key of text) {
      const code = key === ' ' ? { code: 'Space', windowsVirtualKeyCode: 32 } : {};
      await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key, text: key, ...code });
      await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key, ...code });
    }
  };
  const startRename = async (page, digits) => {
    await pressOn(page, `${cardRow(digits)}.querySelector('button.pencil')`);
    await page.until(`document.activeElement === ${nameField(digits)}`, `the field for card ${digits}`);
  };

  await everyLook('a card is renamed in its row without being ticked, and found by its new name', 'settings-many', 'alex', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await toCards(page);
    const [digits, other] = await page.run(
      `[...top_().querySelectorAll('[data-way^="card/"]')].slice(0, 2).map((row) => row.dataset.way.slice(5))`,
    );
    const plain = await page.run(
      `[...top_().querySelectorAll('label.way')].every((row) => !!row.querySelector('button.pencil') === row.dataset.way.startsWith('card/'))`,
    );
    expect(plain, 'the pencils are not on the cards alone');
    const was = await ticked(page, digits);
    const old = `Mastercard ${digits}`;

    await startRename(page, digits);
    expect((await ticked(page, digits)) === was, 'the pencil changed the tick');
    await typeKeys(page, 'Holiday pot');
    await pressOn(page, nameField(digits));
    expect((await ticked(page, digits)) === was, 'typing in the field changed the tick');
    await snap(page, 'card-editing');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(digits)} && ${cardRow(digits)}.innerText.includes('Holiday pot')`, 'the new name');
    expect((await cardName(page, digits)) === 'Holiday pot', 'the server did not get the name');
    expect((await ticked(page, digits)) === was, 'saving the name changed the tick');
    expect((await rowSays(page, digits)).startsWith(`Holiday pot ${old} `), `the renamed card reads: ${await rowSays(page, digits)}`);
    expect(
      await page.run(`document.activeElement === ${cardRow(digits)}.querySelector('button.pencil[aria-label="Rename Holiday pot"]')`),
      'focus is not back on the pencil',
    );
    await fits(page);
    await snap(page, 'card-renamed');

    // a tick not yet saved, made by a tap elsewhere in the row, survives a rename
    await pressOn(page, `${cardRow(other)}.querySelector('.t .hint')`);
    const draft = await ticked(page, other);
    await startRename(page, other);
    await typeKeys(page, 'Spare');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(other)} && ${cardRow(other)}.innerText.includes('Spare')`, 'the second name');
    expect((await ticked(page, other)) === draft, 'renaming lost a tick not yet saved');

    await startRename(page, digits);
    await typeKeys(page, 'Dropped');
    await pressKey(page, 'Escape');
    await page.until(`!${nameField(digits)}`, 'the field to close');
    expect((await page.run(`heading_()`)) === 'Sam’s cards', 'Escape left the page');
    expect((await cardName(page, digits)) === 'Holiday pot', 'Escape saved what was typed');

    for (const wanted of ['holiday', digits, `mastercard ${digits}`]) {
      await type(page, 'input.search', wanted);
      await page.until(`top_().querySelectorAll('[data-way^="card/"]').length === 1`, `the search for ${wanted}`);
      expect((await rowSays(page, digits)).includes('Holiday pot'), `searching ${wanted} lost the name`);
      expect(
        (await page.run(`${cardRow(digits)}.querySelector('mark.hit')?.textContent.toLowerCase()`)) === wanted,
        `searching ${wanted} marks nothing`,
      );
      expect(/1 card matching/.test(await page.run(`top_().innerText`)), `searching ${wanted} is headed as a shop`);
    }
    await type(page, 'input.search', '');

    await reload(page);
    await toCards(page);
    expect((await rowSays(page, digits)).startsWith(`Holiday pot ${old} `), 'the name was lost by a reload');

    await startRename(page, digits);
    await setField(page, 'input.titleedit', '');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(digits)} && !${cardRow(digits)}.innerText.includes('Holiday pot')`, 'the bank’s name again');
    expect((await cardName(page, digits)) === '', 'the empty name was not cleared');
    expect((await rowSays(page, digits)).startsWith(`${old} `), `the cleared card reads: ${await rowSays(page, digits)}`);

    await failRequests(page, 'PATCH', `/api/cards/${digits}`);
    await startRename(page, digits);
    await typeKeys(page, 'Not kept');
    await pressKey(page, 'Enter');
    await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the Not saved message');
    expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', 'the field lost what was typed');
    // A search draws the list again, and the field must come through it.
    await type(page, 'input.search', digits);
    expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', 'a search dropped what was typed');
    await finished(page);
  });

  // Holds back every save until the check lets it go, so that what happens meanwhile is no matter of timing.
  const holdSaves = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.held_ = [];
      window.fetch = (url, options) =>
        options?.method === 'PATCH' ? new Promise((go) => window.held_.push(go)).then(() => send(url, options)) : send(url, options);
    })()`);
  const saveHeld = (page) => page.until('window.held_.length === 1', 'the save to be on its way');
  const firstCards = (page) =>
    page.run(`[...top_().querySelectorAll('[data-way^="card/"]')].slice(0, 3).map((row) => row.dataset.way.slice(5))`);

  await withState('settings-many', 'alex', async (dev) => {
    await check('a card’s saved name leaves alone the one being typed on another, and a tap meanwhile lands', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const [first, second, third] = await firstCards(page);
      await holdSaves(page);
      await startRename(page, first);
      await typeKeys(page, 'First');
      await startRename(page, second);
      await saveHeld(page);
      await typeKeys(page, 'Half');
      await page.run('window.held_.shift()()');
      await page.until(`!${nameField(first)} && ${cardRow(first)}.innerText.includes('First')`, 'the first name');
      await page.settled();
      expect(
        await page.run(`${nameField(second)}?.value === 'Half' && document.activeElement === ${nameField(second)}`),
        'the name being typed lost its field or the focus',
      );
      expect((await cardName(page, second)) === '', 'half a name was saved');

      await pressKey(page, 'Enter');
      await saveHeld(page);
      const was = await ticked(page, third);
      // Near the row's top edge, where a row above that grows would take the finger's release.
      const [x, y] = await page.run(`(() => {
        const row = ${cardRow(third)};
        row.scrollIntoView({ block: 'center' });
        const box = row.querySelector('.tickbox').getBoundingClientRect();
        return [box.x + box.width / 2, row.getBoundingClientRect().y + 5];
      })()`);
      await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
      await page.run('window.held_.shift()()');
      // The finger is still down when the save has been answered.
      await page.run('new Promise((done) => setTimeout(done, 300))');
      await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
      await page.until(`!${nameField(second)} && ${cardRow(second)}.innerText.includes('Half')`, 'the second name');
      expect((await ticked(page, third)) !== was, 'the tap during the save did nothing');
      await finished(page);
    });

    await check('the cards page takes nothing while leaving waits for a name to be saved', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      // Cards no check before this one has named.
      const [first, second] = await page.run(
        `[...top_().querySelectorAll('[data-way^="card/"]')].slice(3, 5).map((row) => row.dataset.way.slice(5))`,
      );
      await holdSaves(page);
      await startRename(page, first);
      await typeKeys(page, 'Waited for');
      await pressOn(page, `top_().querySelector('.backto')`);
      await saveHeld(page);
      await pressOn(page, `${cardRow(second)}.querySelector('button.pencil')`);
      await typeKeys(page, 'Half ty');
      expect(await page.run(`!${nameField(second)} && top_().querySelector('.backto').disabled`), 'the page can still be used');
      await page.run('window.held_.shift()()');
      await page.until(`heading_() === 'Sam'`, 'Sam’s page');
      expect((await cardName(page, first)) === 'Waited for', 'the name was not saved');
      expect((await cardName(page, second)) === '', 'half a name was saved');
      await finished(page);
    });

    await check('a press on a card’s pencil or name field that ends elsewhere on the row ticks nothing', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const digits = await page.run(`[...top_().querySelectorAll('[data-way^="card/"]')].at(5).dataset.way.slice(5)`);
      const drag = async (from) => {
        const [x, y, toX, toY] = await page.run(`(() => {
          const row = ${cardRow(digits)};
          row.scrollIntoView({ block: 'center' });
          const a = row.querySelector('${from}').getBoundingClientRect(), b = row.querySelector('.t .hint').getBoundingClientRect();
          return [a.x + a.width / 2, a.y + a.height / 2, b.x + 4, b.y + b.height / 2];
        })()`);
        await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
        await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: toX, y: toY, button: 'left', buttons: 1 });
        await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: toX, y: toY, button: 'left', buttons: 0, clickCount: 1 });
      };
      const was = await ticked(page, digits);
      await drag('button.pencil');
      expect((await ticked(page, digits)) === was && !(await page.run(`!!${nameField(digits)}`)), 'the press from the pencil did something');
      // The keyboard still ticks after such a press.
      await page.run(`${cardRow(digits)}.querySelector('input[type=checkbox]').focus()`);
      await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: ' ', code: 'Space', windowsVirtualKeyCode: 32, text: ' ' });
      await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: ' ', code: 'Space', windowsVirtualKeyCode: 32 });
      expect((await ticked(page, digits)) !== was, 'the keyboard no longer ticks');
      await startRename(page, digits);
      await drag('input.titleedit');
      expect((await ticked(page, digits)) !== was, 'the press from the field changed the tick');
      await pressKey(page, 'Escape');
      await finished(page);
    });

    await check('a card’s name that cannot be saved keeps its page the first time, and can then be left behind', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const [, , digits] = await firstCards(page);
      await failRequests(page, 'PATCH', `/api/cards/${digits}`);
      await startRename(page, digits);
      await typeKeys(page, 'Not kept');
      const goBack = async () => {
        await page.run(`document.getElementById('toast').textContent = ''`);
        await pressOn(page, `top_().querySelector('.backto')`);
        await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'why it was not saved');
      };
      await goBack();
      await page.settled();
      expect((await page.run(`heading_()`)) === 'Sam’s cards' && !(await sheetOpen(page)), 'leaving did not simply stay on the page');
      expect(await page.run(`!top_().querySelector('.in[inert], .in[data-saving], .backto:disabled')`), 'the page stayed busy');
      for (const wanted of ['zzzz', '']) {
        await type(page, 'input.search', wanted);
        expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', `searching “${wanted}” dropped what was typed`);
      }
      await goBack();
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Discard your changes?'`, 'the question');
      expect(await page.run(`!document.getElementById('toast').classList.contains('on')`), 'the message lies over the question');
      await page.run(`byText_('#sheet button', 'Discard changes', document).click()`);
      await page.until(`heading_() === 'Sam'`, 'Sam’s page');
      expect((await cardName(page, digits)) === '', 'the name was saved after all');
      await finished(page, ['500']);
    });

    await check('a card is found by its name, however its apostrophe was typed', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const digits = (await firstCards(page)).at(-1);
      await startRename(page, digits);
      // A phone's keyboard curls an apostrophe in one field and may not in another.
      await setField(page, 'input.titleedit', 'Kim’s card');
      await pressKey(page, 'Enter');
      await page.until(`!${nameField(digits)}`, 'the field to close');
      for (const wanted of ["kim's", 'KIM’S']) {
        await type(page, 'input.search', wanted);
        expect((await firstCards(page)).join() === digits, `searching ${wanted} finds ${(await firstCards(page)).join() || 'nothing'}`);
        expect(await page.run(`!!${cardRow(digits)}.querySelector('mark.hit')`), `searching ${wanted} marks nothing`);
      }
      await finished(page);
    });

    await check('a card named as it is called without a name has none, and reads so at once', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      // One with a network, which no check before this one has named.
      const digits = await page.run(
        `[...top_().querySelectorAll('[data-way^="card/"]')].find((row) => row.innerText.startsWith('Mastercard ')).dataset.way.slice(5)`,
      );
      // Clear of the bar and the foot of the page.
      await page.run(`${cardRow(digits)}.scrollIntoView({ block: 'center' })`);
      await startRename(page, digits);
      await setField(page, 'input.titleedit', `Card ${digits}`);
      await pressKey(page, 'Enter');
      await page.until(`!${nameField(digits)}`, 'the field to close');
      expect((await cardName(page, digits)) === '', 'it was kept as a name');
      expect((await rowSays(page, digits)).startsWith(`Mastercard ${digits} `), `the card reads: ${await rowSays(page, digits)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a card’s name keeps its digits where a person’s cards are summed up, and a member cannot rename', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const sam = (await asJson(page, '/api/settings')).people.find((person) => !person.admin);
      const mine = (await asJson(page, '/api/settings')).ways.filter((way) => way.kind === 'card' && way.person === sam.id);
      expect(mine.length > 0 && mine.length < 3, `Sam has ${mine.length} cards`);
      const [{ last4 }] = mine;
      const [status] = await ask(page, 'PATCH', `/api/cards/${last4}`, { name: 'Pocket card' });
      expect(status === 204, `naming the card answered ${status}`);
      await inSettings(page);
      await tap(page, `[data-go="person/${sam.id}"]`, sam.name);
      await page.until(`!!byText_('button.row', 'Pocket card (${last4})', top_())`, 'the name on the person’s page');

      // Cookies are not kept apart by port, so the next program would open as the person left signed in here.
      await page.run(`document.cookie = 'dev-as=${sam.email}; path=/'`);
      try {
        await page.open(dev.address);
        await page.run(PAGE_HELPERS);
        await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'Sam’s balance');
        await fromMenu(page, 'Accounts', 'Accounts');
        await tap(page, 'button.reg', 'Your cards');
        await page.until(`heading_() === 'Your cards' && top_().innerText.includes('Pocket card')`, 'the name on Sam’s cards');
        expect(await page.run(`!top_().querySelector('button.pencil, input')`), 'a member can rename or tick a card');
      } finally {
        await page.run(`document.cookie = 'dev-as=; path=/; max-age=0'`);
      }
      await finished(page);
    });
  });
}
