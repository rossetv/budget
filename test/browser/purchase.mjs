// The purchase's sheet: what is typed there is never lost, and a change says what else it changes.
export default async function purchase({
  withState, check, open, finished, phone, expect, quoted, asJson, ask,
  openPurchaseSheet, setField, pressKey, pause, sheetOpen,
}) {
  const NOTE = '#sheet textarea.notefield';
  const value = (page, selector) => page.run(`document.querySelector(${quoted(selector)})?.value`);
  const text = (page, selector) =>
    page.run(`[...document.querySelectorAll(${quoted(selector)})].filter((e) => e.offsetParent).map((e) => e.innerText).join(' | ').replace(/\\s+/g, ' ')`);
  const says = (page, selector, words) =>
    page.until(
      `[...document.querySelectorAll(${quoted(selector)})].some((e) => e.offsetParent && e.innerText.replace(/\\s+/g, ' ').includes(${quoted(words)}))`,
      `"${words}" in ${selector}`,
    );
  const press = (page, selector, words = '') => page.run(`byText_(${quoted(selector)}, ${quoted(words)}, document).click()`);
  const close = async (page) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  };
  const toasts = (page, words) => page.until(`document.getElementById('toast').textContent.includes(${quoted(words)})`, `the message "${words}"`);
  const listed = async (page) => (await asJson(page, '/api/period?ago=0')).period.days.flatMap((d) => d.purchases);
  const named = async (page, name) => (await listed(page)).find((p) => p.name === name);

  // Answers chosen requests in the page's place until they are let through, and keeps what was sent.
  const STUB = `
    window.real_ = window.fetch;
    window.stubs_ = [];
    window.sent_ = [];
    window.fetch = (url, options = {}) => {
      const method = options.method || 'GET';
      if (method !== 'GET') sent_.push([method, String(url), String(options.body)]);
      const stub = stubs_.find((s) => s.method === method && new RegExp(s.path).test(url));
      if (!stub) return real_(url, options);
      return Promise.resolve(new Response(stub.body, { status: stub.status, headers: { 'Content-Type': 'application/json' } }));
    };
  `;
  const answer = (page, method, path, status, body = { code: 'internal' }) =>
    page.run(`stubs_.push(${JSON.stringify({ method, path, status, body: JSON.stringify(body) })})`);
  const letThrough = (page) => page.run(`stubs_.length = 0`);
  const sent = (page, method, part) => page.run(`sent_.filter(([m, u]) => m === ${quoted(method)} && u.includes(${quoted(part)})).length`);

  async function up(dev, name) {
    const page = await open(dev.address, phone);
    await page.settled();
    await page.run(STUB);
    if (name) await openPurchaseSheet(page, name);
    return page;
  }
  const openList = async (page) => {
    await press(page, '#sheet .catbox .catbtn');
    await page.until(`!!document.querySelector('#sheet .catpick label.way')?.offsetParent`, 'the categories');
    await pause(500);
  };
  const editCategory = async (page, name) => {
    await openList(page);
    await page.run(`document.querySelector('#sheet button.catpic[aria-label=${quoted(`Edit ${name}`)}]').click()`);
    await page.until(`!!document.querySelector('#sheet input.catrename')`, 'the name field');
  };

  await withState('details', '', async (dev) => {
    await check('purchase a note that fails on closing is kept, said so, and sent by Try again', async () => {
      const page = await up(dev, 'Corner Grocer');
      await answer(page, 'PUT', '/note$', 500);
      await setField(page, NOTE, 'Milk for Sunday');
      await close(page);
      await toasts(page, 'Your note is not saved');
      await openPurchaseSheet(page, 'City Trams');
      expect((await value(page, NOTE)) === '', 'the kept note shows on another purchase');
      await close(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      expect((await value(page, NOTE)) === 'Milk for Sunday', `the field holds ${await value(page, NOTE)}`);
      await says(page, '#sheet .unsaved', 'Not saved');
      await letThrough(page);
      await press(page, '#sheet .unsaved button', 'Try again');
      await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go');
      expect((await named(page, 'Corner Grocer')).note === 'Milk for Sunday', 'the note was not stored');
      await finished(page);
    });

    await check('purchase a kept note is sent again by itself, once, when the app is back online', async () => {
      const page = await up(dev, 'City Trams');
      await answer(page, 'PUT', '/note$', 500);
      await setField(page, NOTE, 'To the station');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .unsaved', 'Not saved');
      expect((await value(page, NOTE)) === 'To the station', 'the field lost the text');
      await page.run(`dispatchEvent(new Event('online'))`);
      await pause(300);
      await page.run(`dispatchEvent(new Event('online'))`);
      await pause(300);
      expect((await sent(page, 'PUT', '/note')) === 2, `it was sent ${await sent(page, 'PUT', '/note')} times`);
      await finished(page);
    });

    await check('purchase Escape in the note takes back a kept text and forgets it', async () => {
      const page = await up(dev, 'Pantry Lane');
      await answer(page, 'PUT', '/note$', 500);
      await setField(page, NOTE, 'A draft');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .unsaved', 'Not saved');
      await page.run(`document.querySelector(${quoted(NOTE)}).focus()`);
      await pressKey(page, 'Escape');
      expect((await value(page, NOTE)) === '', 'Escape did not restore the stored note');
      await close(page);
      await openPurchaseSheet(page, 'Pantry Lane');
      expect((await value(page, NOTE)) === '', 'the text came back');
      await finished(page);
    });

    await check('purchase a shop name that fails on closing is kept and shown on reopening', async () => {
      const page = await up(dev, 'Pantry Lane');
      await answer(page, 'PATCH', '/api/merchants', 500);
      await press(page, '#sheet .titlebtn');
      await setField(page, '#sheet input.titleedit', 'The Pantry');
      await close(page);
      await toasts(page, 'The new name is not saved');
      await openPurchaseSheet(page, 'Pantry Lane');
      expect((await value(page, '#sheet input.titleedit')) === 'The Pantry', 'the name is gone');
      await says(page, '#sheet .unsaved', 'Not saved');
      await letThrough(page);
      await press(page, '#sheet .unsaved button', 'Try again');
      await page.until(`document.getElementById('sheet-title').textContent === 'The Pantry'`, 'the new title');
      await finished(page);
    });

    await check('purchase a category name that fails on closing is kept and shown on reopening', async () => {
      const page = await up(dev, 'Corner Grocer');
      await answer(page, 'PATCH', '/api/categories/', 500);
      await editCategory(page, 'Transport');
      await setField(page, '#sheet input.catrename', 'Getting about');
      await close(page);
      await toasts(page, 'The category’s name is not saved');
      await openPurchaseSheet(page, 'Corner Grocer');
      await page.until(`document.querySelector('#sheet input.catrename')?.value === 'Getting about'`, 'the kept name');
      await says(page, '#sheet .unsaved', 'Not saved');
      await letThrough(page);
      await press(page, '#sheet .unsaved button', 'Try again');
      await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go');
      const { categories } = await asJson(page, '/api/period?ago=0');
      expect(categories.some((c) => c.name === 'Getting about'), 'the name was not stored');
      await finished(page);
    });

    await check('purchase a new category’s name survives the sheet closing before Add', async () => {
      const page = await up(dev, 'Corner Grocer');
      await openList(page);
      await setField(page, '#sheet .catpick .search', 'Garden');
      await press(page, '#sheet .catadd');
      await setField(page, '#sheet input.catname', 'Gardening');
      await close(page);
      await toasts(page, 'Your new category is not saved');
      await openPurchaseSheet(page, 'Corner Grocer');
      await page.until(`document.querySelector('#sheet input.catname')?.value === 'Gardening'`, 'the kept name');
      await says(page, '#sheet .unsaved', 'Not saved');
      await press(page, '#sheet .catcancel');
      await close(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      await pause(500);
      expect((await value(page, '#sheet input.catname')) === undefined, 'a cancelled name came back');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('purchase a note written on another device is shown, not overwritten', async () => {
      const page = await up(dev, 'Corner Grocer');
      const { id } = await named(page, 'Corner Grocer');
      const note = `/api/purchases/${encodeURIComponent(id)}/note`;
      expect((await ask(page, 'PUT', note, { note: 'From the other phone' }))[0] === 204, 'the other write failed');
      await setField(page, NOTE, 'Mine');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .unsaved', 'Changed on another device: From the other phone');
      expect((await value(page, NOTE)) === 'Mine', 'the field lost what was typed');
      expect((await named(page, 'Corner Grocer')).note === 'From the other phone', 'the other note was overwritten');
      await press(page, '#sheet .unsaved button', 'Keep mine');
      await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go');
      expect((await named(page, 'Corner Grocer')).note === 'Mine', 'mine was not stored');

      expect((await ask(page, 'PUT', note, { note: 'Theirs again' }))[0] === 204, 'the other write failed');
      await setField(page, NOTE, 'Mine again');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .unsaved', 'Theirs again');
      await press(page, '#sheet .unsaved button', 'Use that one');
      expect((await value(page, NOTE)) === 'Theirs again', 'the other text did not take the field');
      await close(page);
      expect((await named(page, 'Corner Grocer')).note === 'Theirs again', 'closing wrote over it');
      await finished(page, ['409']);
    });

    await check('purchase a category changed on another device is shown, and can be picked again', async () => {
      const page = await up(dev, 'City Trams');
      const { id } = await named(page, 'City Trams');
      const { categories } = await asJson(page, '/api/period?ago=0');
      const travel = categories.find((c) => c.name === 'Travel').id;
      await openList(page);
      await ask(page, 'PUT', `/api/purchases/${encodeURIComponent(id)}/category`, { categoryId: travel });
      await press(page, '#sheet .catpick label.way', 'Home');
      await says(page, '#sheet .catbox small', 'Already changed to Travel');
      expect((await named(page, 'City Trams')).category === 'Travel', 'the other pick was overwritten');
      await press(page, '#sheet .catpick label.way', 'Home');
      await says(page, '#sheet .catbox small', 'Home, also for City Trams from now on');
      await finished(page, ['409']);
    });
  });

  await withState('details', '', async (dev) => {
    await check('purchase a note typed into a purchase that books under another entry is kept to copy', async () => {
      const page = await up(dev, 'TIDEWATER');
      const gone = { code: 'not-found' };
      await answer(page, 'PUT', '/note$', 404, gone);
      await answer(page, 'GET', '/api/purchases/', 404, gone);
      await setField(page, NOTE, 'Water for May');
      await page.run(`budget.reread()`);
      await pause(1500);
      expect(await sheetOpen(page), 'the sheet closed over what was typed');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .unsaved', 'The bank has booked this under a new entry. Your note is kept here:');
      expect((await value(page, NOTE)) === 'Water for May', 'the field lost the text');
      await finished(page);
    });

    await check('purchase the same after the sheet closed shows the text in a sheet of its own', async () => {
      const page = await up(dev, 'TIDEWATER');
      await answer(page, 'PUT', '/note$', 404, { code: 'not-found' });
      await setField(page, NOTE, 'Water for June');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await says(page, '#sheet .panel:not([data-leaving])', 'The bank has booked this under a new entry. Your note is kept here:');
      expect((await value(page, '#sheet textarea.keptcopy')) === 'Water for June', 'the text is not there to copy');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('purchase a tap on a category’s name chooses it', async () => {
      const page = await up(dev, 'Corner Grocer');
      await openList(page);
      await press(page, '#sheet .catpick label.way b', 'Travel');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      expect((await named(page, 'Corner Grocer')).category === 'Travel', 'the name did not choose');
      await finished(page);
    });

    await check('purchase the picture edits the category’s name, and Enter saves it', async () => {
      const page = await up(dev, 'Corner Grocer');
      await editCategory(page, 'Home');
      await setField(page, '#sheet input.catrename', 'House');
      await pressKey(page, 'Enter');
      await page.until(`!!document.querySelector('#sheet button.catpic[aria-label="Edit House"]')`, 'the new name');
      await finished(page);
    });

    await check('purchase a reference that is only an id is not shown, and words are', async () => {
      const page = await up(dev, 'Corner Grocer');
      expect(!(await text(page, '#sheet p.id')).includes('-'), `the sheet shows ${await text(page, '#sheet p.id')}`);
      await close(page);
      for (const [reference, shown] of [['RentMarch2027', true], ['INV-2027-0042', true], ['8f3a91c07be24d55a1c9', false]]) {
        await page.run(`for (const d of budget.view.page.period.days) for (const p of d.purchases) p.reference = ${quoted(reference)}`);
        await openPurchaseSheet(page, 'City Trams');
        expect((await text(page, '#sheet p.id')).includes(reference) === shown, `${reference}: ${await text(page, '#sheet p.id')}`);
        await close(page);
      }
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('purchase a rename says every payment of the shop has the name', async () => {
      const page = await up(dev, 'Quickdish.example');
      await press(page, '#sheet .titlebtn');
      await setField(page, '#sheet input.titleedit', 'Takeaway');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .bankname', 'All Quickdish.example payments are now Takeaway');
      await finished(page);
    });

    await check('purchase a rename of a transfer says money in carries the name too', async () => {
      const page = await up(dev, 'To EUR');
      await press(page, '#sheet .titlebtn');
      await setField(page, '#sheet input.titleedit', 'Pocket money');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .bankname', 'Everything under “To EUR”, in and out, is now “Pocket money”');
      await finished(page);
    });

    await check('purchase a category pick says the shop’s later ones take it', async () => {
      const page = await up(dev, 'Corner Grocer');
      await openList(page);
      await press(page, '#sheet .catpick label.way', 'Travel');
      await says(page, '#sheet .catbox small', 'Travel, also for Corner Grocer from now on');
      await finished(page);
    });
  });

  await withState('several-accounts', 'alex', async (dev) => {
    await check('purchase a private purchase’s pick claims nothing about the shop', async () => {
      const page = await up(dev);
      await page.run(`
        budget.details({ id: 'x', date: budget.view.page.today, name: 'Corner Shop', merchant: 'Corner Shop', amount: 100, iban: '', way: { kind: 'card' }, private: true, account: 'Own', receipts: [] }, null, 'EUR')
      `);
      await answer(page, 'PUT', '/category$', 200, { id: 'x', categoryId: 1, category: 'Groceries' });
      await openList(page);
      await press(page, '#sheet .catpick label.way', 'Groceries');
      await says(page, '#sheet .catbox small', 'Groceries');
      expect(!(await text(page, '#sheet .catbox small')).includes('from now on'), 'it speaks of the shop');
      // The made-up purchase is one the server does not have.
      await finished(page, ['404']);
    });
  });
}
