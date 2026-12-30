// The purchase's sheet: what is typed there is never lost, and a change says what else it changes.
import { canExpire, expire, toldThenSignsIn } from './expired.mjs';

export default async function purchase({
  withState, check, open, finished, phone, expect, quoted, asJson, ask,
  openPurchaseSheet, setField, pressKey, pause, sheetOpen, computer,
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
  // Try again folds its line away as it starts, so what it stores is waited for at the server.
  const noteSaved = (page, words) =>
    page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === ${quoted(words)})))`,
      'the note to be saved',
    );

  // Waits for the server to hold the words, then says what it holds where it never does.
  async function comesToHold(stored, words, said) {
    const end = Date.now() + 10_000;
    let held = await stored();
    while (held !== words && Date.now() < end) {
      await pause(50);
      held = await stored();
    }
    expect(held === words, `${said}, it is stored as “${held}”`);
  }
  // Counts the writes the page has had no answer to yet.
  const countWrites = (page) =>
    page.run(`{
      const send = window.fetch;
      window.writing_ = 0;
      window.fetch = (url, options) => {
        const answer = send(url, options);
        if (options?.method === 'PUT' || options?.method === 'PATCH') {
          window.writing_++;
          answer.finally(() => window.writing_--).catch(() => {});
        }
        return answer;
      };
    }`);
  // Until the server holds the words and the page has had its answer, or lost it.
  async function typedIn(page, stored, words) {
    await comesToHold(stored, words, `“${words}” was typed`);
    await page.until('!window.writing_', `the answer to “${words}”`);
  }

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
    page.run(`stubs_.push(${JSON.stringify({ method, path, status, body: typeof body === 'string' ? body : JSON.stringify(body) })})`);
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
      await noteSaved(page, 'Milk for Sunday');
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
      // It asks who is signed in before it sends.
      await page.until(`sent_.filter(([m, u]) => m === 'PUT' && u.includes('/note')).length >= 2`, 'it to be sent again');
      await page.settled();
      await page.run(`dispatchEvent(new Event('online'))`);
      await pause(300);
      await page.settled();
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
      await page.until(`fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.categories.some((c) => c.name === 'Getting about'))`, 'the name to be saved');
      await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go');
      const { categories } = await asJson(page, '/api/period?ago=0');
      expect(categories.some((c) => c.name === 'Getting about'), 'the name was not stored');
      await finished(page);
    });

    await check('purchase a new category’s name is kept, and nothing said of it, when the sheet closes before Add', async () => {
      const page = await up(dev, 'Corner Grocer');
      await openList(page);
      await setField(page, '#sheet .catpick .search', 'Garden');
      await press(page, '#sheet .catadd');
      await setField(page, '#sheet input.catname', 'Gardening');
      await close(page);
      await pause(500);
      const toast = await page.run(`document.getElementById('toast').textContent`);
      expect(!toast, `it says ${toast}`);
      await openPurchaseSheet(page, 'Corner Grocer');
      await page.until(`document.querySelector('#sheet input.catname')?.value === 'Gardening'`, 'the kept name');
      expect(!(await text(page, '#sheet .catpick .unsaved')), `it says ${await text(page, '#sheet .catpick .unsaved')}`);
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
      await says(page, '#sheet .unsaved', 'Theirs: From the other phone');
      expect((await value(page, NOTE)) === 'Mine', 'the field lost what was typed');
      expect((await named(page, 'Corner Grocer')).note === 'From the other phone', 'the other note was overwritten');
      await press(page, '#sheet .unsaved button', 'Keep mine');
      await noteSaved(page, 'Mine');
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
      await says(page, '#sheet .catbox small', 'Now: Travel');
      expect((await named(page, 'City Trams')).category === 'Travel', 'the other pick was overwritten');
      await press(page, '#sheet .catpick label.way', 'Home');
      await says(page, '#sheet .catbox small', 'Home · Next time too');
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
      await says(page, '#sheet .unsaved', 'Not saved · TIDEWATER · €23.35');
      expect((await value(page, NOTE)) === 'Water for May', 'the field lost the text');
      // Closing the sheet brings the text up at once, to be copied.
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.querySelector('#sheet .panel:not([data-leaving]) textarea.keptcopy')?.value === 'Water for May'`, 'the sheet with the text');
      await finished(page);
    });

    await check('purchase the same after the sheet closed shows the text in a sheet of its own', async () => {
      const page = await up(dev, 'TIDEWATER');
      await answer(page, 'PUT', '/note$', 404, { code: 'not-found' });
      await setField(page, NOTE, 'Water for June');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await says(page, '#sheet .panel:not([data-leaving])', 'Not saved TIDEWATER · €23.35');
      expect((await value(page, '#sheet textarea.keptcopy')) === 'Water for June', 'the text is not there to copy');
      await finished(page);
    });

    await check('purchase the same after going back to the list it was opened from shows the text once that is closed', async () => {
      const page = await up(dev);
      const tidewater = await named(page, 'TIDEWATER');
      await answer(page, 'PUT', '/note$', 404, { code: 'not-found' });
      await page.run(`(() => {
        const list = (step) => budget.raise([kit.h('h2', { id: 'sheet-title' }, 'A list')], { step });
        list();
        budget.details(${JSON.stringify(tidewater)}, null, budget.view.page.currency, { step: 1, back: () => list(-1) });
      })()`);
      await setField(page, NOTE, 'Water for July');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await toasts(page, 'Your note is not saved');
      await says(page, '#sheet .panel:not([data-leaving])', 'A list');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await says(page, '#sheet .panel:not([data-leaving])', 'Not saved TIDEWATER · €23.35');
      expect((await value(page, '#sheet textarea.keptcopy')) === 'Water for July', 'the text is not there to copy');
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
      await says(page, '#sheet .bankname', 'Quickdish.example · all payments');
      await setField(page, '#sheet input.titleedit', '');
      await says(page, '#sheet .bankname', 'Bank’s name · all payments');
      await finished(page);
    });

    await check('purchase a rename of a transfer says money in carries the name too', async () => {
      const page = await up(dev, 'To EUR');
      await press(page, '#sheet .titlebtn');
      await says(page, '#sheet .bankname', 'To EUR · in and out');
      await finished(page);
    });

    await check('purchase a category pick says the shop’s later ones take it', async () => {
      const page = await up(dev, 'Corner Grocer');
      await openList(page);
      await press(page, '#sheet .catpick label.way', 'Travel');
      await says(page, '#sheet .catbox small', 'Travel · Next time too');
      await finished(page);
    });
  });

  // A fresh program for each, as each changes what the household shares.
  const alone = (name, work) => withState('details', '', (dev) => check(`purchase ${name}`, () => work(dev)));
  const nthRow = (page, name, n) =>
    page.run(`[...document.querySelectorAll('.list button.buy')].filter((b) => b.textContent.includes(${quoted(name)}))[${n}].click()`);
  const categoryCalled = async (page, name) => (await asJson(page, '/api/period?ago=0')).categories.find((c) => c.name === name);

  await alone('a shop’s name changed on another device is shown, and Use that one takes it', async (dev) => {
    const page = await up(dev, 'Pantry Lane');
    expect((await ask(page, 'PATCH', '/api/merchants', { merchant: 'Pantry Lane', name: 'Theirs' }))[0] === 204, 'the other write failed');
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'Mine');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .titlebox .unsaved', 'Now: Theirs');
    expect(!!(await named(page, 'Theirs')), 'the other name was overwritten');
    // The focus stays in the field, as it does for a press that does not move it.
    await press(page, '#sheet .unsaved button', 'Use that one');
    const shownName = await page.run(`document.querySelector('#sheet input.titleedit')?.value || document.getElementById('sheet-title').textContent`);
    expect(shownName === 'Theirs', `the heading holds ${shownName}`);
    await close(page);
    expect(!!(await named(page, 'Theirs')), 'closing wrote over it');
    await finished(page, ['409']);
  });

  await alone('a category renamed on another device is asked about at the first save', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const { id, icon } = await categoryCalled(page, 'Transport');
    await editCategory(page, 'Transport');
    expect((await ask(page, 'PATCH', `/api/categories/${id}`, { name: 'Their name', icon: 'paw' }))[0] === 204, 'the other write failed');
    await setField(page, '#sheet input.catrename', 'Mine');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .catrow .unsaved', 'Now: Their name');
    const theirs = await categoryCalled(page, 'Their name');
    expect(theirs?.icon === 'paw', `the other device’s category is now ${JSON.stringify(theirs)}`);
    await finished(page);
  });

  await alone('a picture chosen for a category renamed elsewhere keeps the new name', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const { id } = await categoryCalled(page, 'Transport');
    await editCategory(page, 'Transport');
    expect((await ask(page, 'PATCH', `/api/categories/${id}`, { name: 'Their name', icon: 'paw' }))[0] === 204, 'the other write failed');
    await page.run(`document.querySelector('#sheet .cateditor input[value=star]').click()`);
    await page.until(`!document.querySelector('#sheet .cateditor')`, 'the pictures to fold');
    expect((await categoryCalled(page, 'Their name'))?.icon === 'star', 'the picture went with the old name');
    await finished(page);
  });

  await alone('a kept shop name shows on the shop’s other purchase', async (dev) => {
    const page = await up(dev);
    await answer(page, 'PATCH', '/api/merchants', 500);
    await nthRow(page, 'Quickdish.example', 0);
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'Takeaway');
    await close(page);
    await toasts(page, 'The new name is not saved');
    await nthRow(page, 'Quickdish.example', 1);
    await page.until(`document.querySelector('#sheet input.titleedit')?.value === 'Takeaway'`, 'the kept name');
    await says(page, '#sheet .titlebox .unsaved', 'Not saved');
    await finished(page);
  });

  await alone('a kept category name shows wherever the category is listed', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await answer(page, 'PATCH', '/api/categories/', 500);
    await editCategory(page, 'Transport');
    await setField(page, '#sheet input.catrename', 'Getting about');
    await close(page);
    await openPurchaseSheet(page, 'City Trams');
    await pause(500);
    expect(await page.run(`document.querySelector('#sheet .catpick').hidden`), 'the list opened by itself on another purchase');
    await press(page, '#sheet .catbox .catbtn');
    await page.until(`document.querySelector('#sheet input.catrename')?.value === 'Getting about'`, 'the kept name');
    // Emptied and entered, it is given up.
    await setField(page, '#sheet input.catrename', '');
    await pressKey(page, 'Enter');
    await page.until(`!document.querySelector('#sheet .catrename')`, 'the form to fold');
    await page.run(`document.getElementById('toast').textContent = ''`);
    await close(page);
    await openPurchaseSheet(page, 'Corner Grocer');
    await pause(500);
    expect(await page.run(`document.querySelector('#sheet .catpick').hidden`), 'the dropped name opened the list');
    await close(page);
    await pause(800);
    const said = await page.run(`document.getElementById('toast').textContent`);
    expect(!said, `it says ${said}`);
    await finished(page);
  });

  await alone('the kept name of a category since deleted is forgotten', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await answer(page, 'PATCH', '/api/categories/', 500);
    const { id } = await categoryCalled(page, 'Travel');
    await editCategory(page, 'Travel');
    await setField(page, '#sheet input.catrename', 'Trips');
    await close(page);
    await toasts(page, 'The category’s name is not saved');
    await letThrough(page);
    expect((await ask(page, 'DELETE', `/api/categories/${id}`))[0] === 204, 'the delete failed');
    await page.run(`budget.reread()`);
    await page.until(`!budget.view.page.categories.some((c) => c.id === ${id})`, 'the page to hear of it');
    await page.run(`document.getElementById('toast').textContent = ''`);
    await openPurchaseSheet(page, 'Corner Grocer');
    await close(page);
    await pause(1000);
    const said = await page.run(`document.getElementById('toast').textContent`);
    expect(!said, `it still says ${said}`);
    await finished(page);
  });

  await alone('a new category typed on a pending purchase goes with it as it books', async (dev) => {
    const page = await up(dev, 'TIDEWATER');
    const pending = await named(page, 'TIDEWATER');
    const booked = { ...pending, id: 'booked', pending: false };
    await openList(page);
    await setField(page, '#sheet .catpick .search', 'Garden');
    await press(page, '#sheet .catadd');
    await setField(page, '#sheet input.catname', 'Gardening');
    await answer(page, 'GET', '/api/purchases/', 200, { purchases: [booked], currency: 'EUR' });
    await page.run(`budget.reread()`);
    await pause(1500);
    await close(page);
    await page.run(`budget.details(${JSON.stringify(booked)}, null, 'EUR')`);
    await page.until(`document.querySelector('#sheet input.catname')?.value === 'Gardening'`, 'the name under the booked entry');
    await finished(page);
  });

  await alone('a note kept after the sign-in ran out asks for a copy only where Try again cannot carry it', async (dev) => {
    const copy = 'Not saved. Your sign-in has run out. Copy what you typed, then reload.';
    // What is in the way of a press: nothing, a tab that stores nothing, or something else typed and unsaved.
    for (const [inTheWay, told] of [
      ['', 'Not saved. Your sign-in has run out.'],
      [`Storage.prototype.setItem = () => { throw new DOMException('full', 'QuotaExceededError'); }`, copy],
      [`document.getElementById('app').appendChild(document.createElement('form')).setAttribute('data-changed', '')`, copy],
    ]) {
      const page = await up(dev, 'Corner Grocer');
      await answer(page, 'PUT', '/note$', 403, '');
      await page.run(`void (${inTheWay || 0})`);
      await setField(page, NOTE, 'Milk');
      await pressKey(page, 'Enter');
      await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out.');
      const line = await text(page, '#sheet .edits > .unsaved p span');
      expect(line === told, `with ${inTheWay || 'nothing'} in the way it says “${line}”`);
      expect((await value(page, NOTE)) === 'Milk', 'the text is not there to copy');
      await finished(page);
    }
  });

  await alone('Try again on a note after the sign-in ran out leads to the sign-in, and the note is still there', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    // Signed out until the page is loaded again, which loses this.
    await page.run(`(() => {
      window.fetch = (url, options) => Promise.resolve(new Response('', { status: 403 }));
    })()`);
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out');
    const loads = page.loads;
    await press(page, '#sheet .edits > .unsaved button', 'Try again');
    await page.until(() => page.loads > loads, 'the page to load again, to sign in');
    await page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === 'Milk')))`,
      'the note to be saved after signing in',
    );
    await finished(page);
  });

  await alone('one press of Try again leads to the sign-in from a note still being typed in', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await page.run(`void (window.fetch = () => Promise.resolve(new Response('', { status: 403 })))`);
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out');
    await page.run(`document.querySelector(${quoted(NOTE)}).focus()`);
    await setField(page, NOTE, 'Milk and eggs');
    await page.run(`document.querySelector(${quoted(NOTE)}).focus()`);
    await pause(600);
    const loads = page.loads;
    // A press as a finger or a mouse makes it, which takes the field's focus with it.
    const [x, y] = await page.run(`(() => {
      const button = byText_('#sheet .edits > .unsaved button', 'Try again', document);
      button.scrollIntoView({ block: 'center' });
      const r = button.getBoundingClientRect();
      return [r.left + r.width / 2, r.top + r.height / 2];
    })()`);
    for (const [type, buttons] of [['mousePressed', 1], ['mouseReleased', 0]]) {
      await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons, clickCount: 1 });
      await pause(400);
    }
    await page.until(() => page.loads > loads, 'the page to load again, to sign in');
    await noteSaved(page, 'Milk and eggs');
    await finished(page);
  });

  await alone('Try again on a receipt beside an unsaved note leads to the sign-in, and both are kept', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await page.run(`void (window.fetch = () => Promise.resolve(new Response('', { status: 403 })))`);
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out');
    await page.run(`(() => {
      const files = new DataTransfer();
      files.items.add(new File(['%PDF-1.4\\n% milk\\n%%EOF\\n'], 'milk.pdf', { type: 'application/pdf' }));
      const input = document.querySelector('#sheet input[type=file]');
      input.files = files.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
    await says(page, '#sheet .receipts .unsaved', 'Not added');
    await pause(500);
    const loads = page.loads;
    await press(page, '#sheet .receipts .unsaved button', 'Try again');
    await page.until(() => page.loads > loads, 'the page to load again, to sign in');
    await noteSaved(page, 'Milk');
    await page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === 'Milk' && p.receipts?.length)))`,
      'the receipt to be added after signing in',
    );
    await finished(page);
  });

  await alone('a note carried over the sign-in is not lost where the page is slow to load', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    // Signed out until the page is loaded again, which loses this.
    await page.run(`void (window.fetch = () => Promise.resolve(new Response('', { status: 403 })))`);
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out');
    page.browser.listeners.add(({ sessionId, method, params }) => {
      if (sessionId !== page.sessionId || method !== 'Fetch.requestPaused') return;
      setTimeout(() => page.send('Fetch.continueRequest', { requestId: params.requestId }).catch(() => {}), 4000);
    });
    await page.send('Fetch.enable', { patterns: [{ resourceType: 'Document' }] });
    const loads = page.loads;
    await press(page, '#sheet .edits > .unsaved button', 'Try again');
    await page.until(() => page.loads > loads, 'the page to load again, to sign in');
    await page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === 'Milk')))`,
      'the note to be saved after signing in',
    );
    await finished(page);
  });

  await alone('a sign-in that keeps failing loads the page once a press, and the note waits', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await canExpire(page);
    await expire(page, 'all');
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Your sign-in has run out');
    const loads = page.loads;
    await press(page, '#sheet .edits > .unsaved button', 'Try again');
    await page.until(() => page.loads > loads, 'the page to load again, to sign in');
    await pause(2000);
    expect(page.loads === loads + 1, `the page loaded ${page.loads - loads} times`);
    // Signed in at last, the next load sends it.
    await page.run(`sessionStorage.removeItem('dead_')`);
    await page.send('Page.reload');
    await page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === 'Milk')))`,
      'the note to be saved once signed in',
    );
    await finished(page);
  });

  await alone('a category picked after the sign-in ran out is told, not lost', async (dev) => {
    const page = await up(dev, 'City Trams');
    await openList(page);
    await canExpire(page);
    await expire(page, 'writes');
    await press(page, '#sheet .catpick label.way', 'Home');
    await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
    await finished(page, ['403']);
  });

  await alone('a new category given up on is forgotten', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const gaveUp = async (how) => {
      await openList(page);
      await setField(page, '#sheet .catpick .search', 'Garden');
      await press(page, '#sheet .catadd');
      await page.until(`!!document.querySelector('#sheet input.catname')`, 'the form');
      await how();
      await page.run(`document.getElementById('toast').textContent = ''`);
      await close(page);
      await pause(800);
      const said = await page.run(`document.getElementById('toast').textContent`);
      expect(!said, `it says ${said}`);
      await openPurchaseSheet(page, 'Corner Grocer');
      await pause(500);
      expect(await page.run(`document.querySelector('#sheet .catpick').hidden`), 'the list is forced open');
    };
    await gaveUp(async () => {
      await setField(page, '#sheet .catpick .search', 'Trans');
      await pause(400);
      await press(page, '#sheet .catpick label.way', 'Transport');
      await pause(500);
    });
    await gaveUp(async () => {
      await setField(page, '#sheet .catpick .search', '');
      await pause(400);
    });
    await gaveUp(async () => {
      await press(page, '#sheet .catbox .catbtn');
      await pause(500);
    });
    await finished(page);
  });

  await alone('a rule that takes the shop leaves out what a pick says of later ones', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const { id } = await categoryCalled(page, 'Home');
    const rule = { contains: 'corner', band: 'any', category: id, past: false };
    expect((await ask(page, 'POST', '/api/rules', rule))[0] === 200, 'the rule was not made');
    await openList(page);
    await press(page, '#sheet .catpick label.way', 'Travel');
    await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
    await pause(800);
    expect((await text(page, '#sheet .catbox small')) === 'Travel', `it says ${await text(page, '#sheet .catbox small')}`);
    await finished(page);
  });

  await alone('a purchase shown in the currency it was paid in opens, exact or with no figure of its own', async (dev) => {
    const page = await up(dev);
    await page.run(`
      budget.view.page.rate = { from: budget.view.page.currency };
      for (const d of budget.view.page.period.days) for (const p of d.purchases) {
        if (p.name === 'Corner Grocer') Object.assign(p, { paid: 2235, original: { currency: budget.view.page.currency.code, amount: '22.35' } });
        if (p.name === 'City Trams') Object.assign(p, { kind: 'foreign', amount: 0, original: { currency: 'GBP', amount: '5.00' } });
      }
    `);
    for (const name of ['Corner Grocer', 'City Trams']) {
      await openPurchaseSheet(page, name);
      expect(!!(await value(page, NOTE)) || (await value(page, NOTE)) === '', `${name} did not open whole`);
      await close(page);
    }
    await finished(page);
  });

  await alone('a new category’s name stays while it is being added and the list is folded', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await openList(page);
    await setField(page, '#sheet .catpick .search', 'Garden');
    await press(page, '#sheet .catadd');
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) =>
        options?.method === 'POST' && String(url).endsWith('/api/categories')
          ? new Promise((answer) => (window.refuse_ = () => answer(new Response('{"code":"internal"}', { status: 500 }))))
          : send(url, options);
    })()`);
    await press(page, '#sheet .catsave');
    await press(page, '#sheet .catbox .catbtn');
    await pause(500);
    await page.run(`refuse_()`);
    await pause(500);
    await press(page, '#sheet .catbox .catbtn');
    await page.until(`document.querySelector('#sheet input.catname')?.value === 'Garden'`, 'the name');
    await finished(page);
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
      expect(!(await text(page, '#sheet .catbox small')).includes('Next time'), 'it speaks of the shop');
      // The made-up purchase is one the server does not have.
      await finished(page, ['404']);
    });
  });

  await alone('a sheet whose height changed closes onto its row', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await setField(page, NOTE, 'Milk\nBread\nEggs\nTea');
    await pressKey(page, 'Enter');
    await pause(800);
    const [top, bottom] = await page.run(`(() => {
      const row = document.querySelector('button.buy.lifted');
      document.querySelector('#sheet button.shut').click();
      // Each motion is held at its last frame.
      for (const motion of document.getAnimations()) {
        const end = motion.effect.getComputedTiming().endTime;
        if (Number.isFinite(end)) motion.pause(), (motion.currentTime = end);
      }
      const slab = document.querySelector('#sheet .slab').getBoundingClientRect();
      const at = row.getBoundingClientRect();
      return [slab.top - at.top, slab.bottom - at.bottom];
    })()`);
    expect(Math.abs(top) < 1 && Math.abs(bottom) < 1, `it ends ${top} px and ${bottom} px off its row`);
    await finished(page);
  });

  await alone('on a computer a step to a taller sheet draws nothing below its box', async (dev) => {
    const page = await open(dev.address, computer);
    await page.settled();
    const below = await page.run(`(async () => {
      const list = (lines) => [kit.h('h2', { id: 'sheet-title' }, 'A list'), ...Array.from({ length: lines }, () => kit.h('p', 'A line'))];
      budget.raise(list(2));
      await new Promise((done) => setTimeout(done, 800));
      budget.raise(list(14), { step: -1 });
      for (const motion of document.querySelector('#sheet .panel').getAnimations({ subtree: true })) motion.pause(), (motion.currentTime = 0);
      const body = document.querySelector('#sheet .sheet-body');
      const cut = Number(getComputedStyle(body).clipPath.match(/^inset\\(0px 0px ([\\d.]+)px/)?.[1] || 0);
      return body.getBoundingClientRect().bottom - cut - document.querySelector('#sheet .slab').getBoundingClientRect().bottom;
    })()`);
    expect(below < 1, `the list reaches ${below} px below the box`);
    await finished(page);
  });

  await alone('the categories of a purchase with none open at their top', async (dev) => {
    const page = await open(dev.address, { width: 360, height: 640 });
    await page.settled();
    await page.run(`for (const d of budget.view.page.period.days) for (const p of d.purchases) Object.assign(p, { category: '', categoryId: 0 })`);
    await openPurchaseSheet(page, 'Corner Grocer');
    await openList(page);
    const [at, more] = await page.run(`(() => {
      const list = document.querySelector('#sheet .catlist');
      return [list.scrollTop, list.scrollHeight - list.clientHeight];
    })()`);
    expect(more > 0, 'the list is too short to show anything');
    expect(at === 0, `the list opens ${at} px down`);
    await finished(page);
  });

  await alone('Enter in the search picks the exact or the only match, and adds only where none matches', async (dev) => {
    const first = await up(dev);
    expect((await ask(first, 'POST', '/api/categories', { name: 'Travel abroad', icon: 'tag' }))[0] < 300, 'the category was not made');
    await finished(first);
    const page = await up(dev, 'Corner Grocer');
    const enter = async (words) => {
      await setField(page, '#sheet .catpick .search', words);
      await pause(400);
      await pressKey(page, 'Enter');
      await pause(900);
    };
    const folded = () => page.run(`document.querySelector('#sheet .catpick').hidden`);
    const stored = async () => (await named(page, 'Corner Grocer')).category;
    const before = await stored();
    await openList(page);
    await enter('tra');
    expect(!(await folded()) && (await stored()) === before, 'one of several matches was picked');
    expect((await value(page, '#sheet input.catname')) === undefined, 'a new category is offered over matches');
    await enter('travel');
    await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold on the exact match');
    expect((await stored()) === 'Travel', `the exact match was not picked: ${await stored()}`);
    await openList(page);
    await enter('groc');
    await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold on the only match');
    expect((await stored()) === 'Groceries', `the only match was not picked: ${await stored()}`);
    await openList(page);
    await enter('Gardening');
    expect((await value(page, '#sheet input.catname')) === 'Gardening', 'no category is offered where none matches');
    await finished(page);
  });

  await alone('a switch that cannot be used is not shown, and the other says nothing under its name', async (dev) => {
    const page = await up(dev);
    await page.run(`for (const d of budget.view.page.period.days) for (const p of d.purchases) if (p.name === 'City Trams') p.locked = 'top-up'`);
    await openPurchaseSheet(page, 'City Trams');
    expect((await page.run(`!!document.querySelector('#sheet #exclude-switch')`)) === false, 'a switch that cannot be used is shown');
    await close(page);
    await openPurchaseSheet(page, 'Corner Grocer');
    expect((await text(page, '#sheet .excluderow')) === 'Ignore', `the row says ${await text(page, '#sheet .excluderow')}`);
    await finished(page);
  });

  await alone('a category deleted elsewhere leaves the list as it is picked, and says so', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const { id } = await categoryCalled(page, 'Travel');
    await openList(page);
    expect((await ask(page, 'DELETE', `/api/categories/${id}`))[0] < 300, 'the category was not deleted');
    await press(page, '#sheet .catpick label.way', 'Travel');
    await toasts(page, 'That category is gone');
    await page.until(`![...document.querySelectorAll('#sheet .catpick label.way')].some((l) => l.textContent.includes('Travel'))`, 'the list without it');
    await finished(page, ['400']);
  });

  const addGardening = async (page) => {
    await openList(page);
    await setField(page, '#sheet .catpick .search', 'Gardening');
    await press(page, '#sheet .catadd');
    await page.until(`!!document.querySelector('#sheet input.catname')`, 'the form');
  };
  const said = (page) => page.run(`document.getElementById('toast').textContent`);
  // Marks the answer to Add as it reaches the page, which has done with it once it asks for nothing more.
  const watchAdd = (page) =>
    page.run(`{
      const send = window.fetch;
      window.fetch = (url, options) => {
        const answer = send(url, options);
        if (options?.method === 'POST' && String(url).endsWith('/api/categories')) answer.finally(() => (window.added_ = true));
        return answer;
      };
    }`);
  const addAnswered = async (page) => {
    await page.until('window.added_', 'the answer to Add');
    await page.settled();
  };

  await alone('closing just after Add says nothing of the new category', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await addGardening(page);
    await watchAdd(page);
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) =>
        options?.method === 'POST' && String(url).endsWith('/api/categories')
          ? new Promise((answer) => (window.go_ = () => answer(send(url, options))))
          : send(url, options);
    })()`);
    await press(page, '#sheet .catsave');
    await close(page);
    await pause(300);
    expect(!(await said(page)), `while it is added it says ${await said(page)}`);
    await page.run(`go_()`);
    await addAnswered(page);
    expect(!!(await categoryCalled(page, 'Gardening')), 'the category was not added');
    expect(!(await said(page)), `once added it says ${await said(page)}`);
    await finished(page);
  });

  await alone('an added category is not called unsaved where the list cannot be read after it', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await addGardening(page);
    await answer(page, 'GET', '/api/period', 500);
    await watchAdd(page);
    await press(page, '#sheet .catsave');
    await addAnswered(page);
    expect(!(await said(page)).includes('Not saved'), `it says ${await said(page)}`);
    await letThrough(page);
    expect(!!(await categoryCalled(page, 'Gardening')), 'the category was not added');
    await finished(page);
  });

  await alone('an unsaved note is sent and shown only as the person who typed it', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await answer(page, 'PUT', '/note$', 500);
    await setField(page, NOTE, 'Mine alone');
    await pressKey(page, 'Enter');
    await says(page, '#sheet .edits > .unsaved', 'Not saved');
    await letThrough(page);
    // Someone else has signed in from another tab, and the page has not heard.
    await page.run(`(() => {
      const real = window.fetch;
      window.fetch = async (url, options) => {
        const answer = await real(url, options);
        if (!window.other_ || !String(url).startsWith('/api/period')) return answer;
        const read = await answer.json();
        return new Response(JSON.stringify({ ...read, me: read.people.find((one) => one.id !== read.me).id }));
      };
    })()`);
    const own = await page.run('budget.view.page.me');
    await page.run('window.other_ = true');
    await page.run(`dispatchEvent(new Event('online'))`);
    await page.settled();
    expect((await sent(page, 'PUT', '/note')) === 1, 'it was sent as whoever is in now');
    // Once the page has been read for them, the field is as the server has it.
    await close(page);
    await page.run('void budget.reread()');
    await page.until(`budget.view.page.me !== ${own}`, 'the page to be read again');
    await openPurchaseSheet(page, 'Corner Grocer');
    expect((await value(page, NOTE)) === '', `another person is shown “${await value(page, NOTE)}”`);
    await close(page);
    await page.run('window.other_ = false; void budget.reread()');
    await page.until(`budget.view.page.me === ${own}`, 'the page to be read again');
    await openPurchaseSheet(page, 'Corner Grocer');
    expect((await value(page, NOTE)) === 'Mine alone', 'the note is gone');
    await press(page, '#sheet .edits > .unsaved button', 'Try again');
    await noteSaved(page, 'Mine alone');
    await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go');
    expect((await named(page, 'Corner Grocer')).note === 'Mine alone', 'the note was not stored');
    // Read for a member, the page is refused what is the admin's.
    await finished(page, ['403']);
  });

  await alone('a note stored whose answer was lost is typed over without a question', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = async (url, options) => {
        const answer = await send(url, options);
        if (window.lose_ && options?.method === 'PUT' && String(url).endsWith('/note')) throw new TypeError('lost');
        return answer;
      };
    })()`);
    await countWrites(page);
    const type = async (words, lost) => {
      await page.run(`window.lose_ = ${lost}`);
      await setField(page, NOTE, words);
      await pressKey(page, 'Enter');
      await typedIn(page, async () => (await named(page, 'Corner Grocer')).note, words);
    };
    await type('Milk', true);
    await says(page, '#sheet .unsaved', 'Not saved');
    await type('Milk and eggs', false);
    await page.until(`!document.querySelector('#sheet .unsaved:not([hidden])')`, 'the line to go, with nothing asked');
    await noteSaved(page, 'Milk and eggs');
    // Typed back to what it was before the lost one, it is still sent.
    await type('Bread', true);
    await noteSaved(page, 'Bread');
    await says(page, '#sheet .unsaved', 'Not saved');
    await type('Milk and eggs', false);
    await noteSaved(page, 'Milk and eggs');
    await finished(page, ['409']);
  });

  // The fields that hold typed text, over a network that can lose an answer or be gone.
  async function written(dev) {
    const page = await up(dev, 'Corner Grocer');
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = async (url, options) => {
        const write = options?.method === 'PUT' || options?.method === 'PATCH';
        // The app's own requests name the time zone; the check's reads of the server go on.
        const unread = window.unread_ && !write && options?.headers?.['X-Time-Zone'];
        if (window.net_ === 'off' || unread) throw new TypeError('offline');
        const answer = await send(url, options);
        if (write && window.net_ === 'lost') throw new TypeError('lost');
        return answer;
      };
    })()`);
    await countWrites(page);
    const noteStored = async () => (await listed(page)).find((p) => p.note)?.note;
    const categories = async () => (await asJson(page, '/api/period?ago=0')).categories.map((c) => c.name);
    const fields = [
      { field: NOTE, open: async () => {}, was: 'Milk', lost: 'Bread', stored: noteStored },
      { field: '#sheet input.titleedit', open: () => page.run(`document.querySelector('#sheet .titlebtn')?.click()`), was: 'Corner Shop', lost: 'The Corner', stored: async () => (await listed(page)).find((p) => p.merchant === 'Corner Grocer' && p.name !== p.merchant)?.name },
      {
        field: '#sheet input.catrename',
        open: async () => {
          if (await page.run(`!!document.querySelector('#sheet input.catrename')?.checkVisibility()`)) return;
          if (await page.run(`document.querySelector('#sheet .catbox .catbtn').getAttribute('aria-expanded') !== 'true'`)) await openList(page);
          await page.run(`document.querySelector('#sheet button.catpic[aria-label="Edit Transport"], #sheet button.catpic[aria-label="Edit Getting about"]').click()`);
          await page.until(`!!document.querySelector('#sheet input.catrename')?.checkVisibility()`, 'the name field');
        },
        was: 'Transport',
        lost: 'Getting about',
        stored: async () => (await categories()).find((name) => name === 'Transport' || name === 'Getting about'),
      },
    ];
    const typing = ({ field, open, stored }) => async (words, net) => {
      await page.run(`window.net_ = '${net}'`);
      await open();
      await setField(page, field, words);
      await pressKey(page, 'Enter');
      // Offline, no server has an answer to give: the page has failed it by now.
      if (net !== 'off') await typedIn(page, stored, words);
    };
    return { page, fields, typing };
  }

  await alone('Escape after a lost answer puts the old text back on the server too', async (dev) => {
    const { page, fields, typing } = await written(dev);
    for (const { field, open, was, lost, stored } of fields) {
      const type = typing({ field, open, stored });
      await type(was, '');
      await type(lost, 'lost');
      await page.run(`window.net_ = ''; document.querySelector(${quoted(field)}).focus()`);
      await pressKey(page, 'Escape');
      await comesToHold(stored, was, `“${lost}” taken back with Escape`);
    }
    await finished(page, ['409']);
  });

  await alone('a note or a name taken back after a lost answer is still sent once the sheet was closed', async (dev) => {
    const { page, fields, typing } = await written(dev);
    for (const { field, open, was, lost, stored } of fields) {
      const type = typing({ field, open, stored });
      if (was !== 'Milk') await openPurchaseSheet(page, 'Corner');
      // A read from before the save waits for the sheet to close, and the one after the save never lands.
      await page.run(`budget.reread().then(() => { window.unread_ = true; })`);
      await type(was, '');
      await page.run(`window.unread_ = false`);
      await type(lost, 'lost');
      await type(was, 'off');
      await close(page);
      await page.run(`window.net_ = ''`);
      await openPurchaseSheet(page, 'Corner');
      await close(page);
      await comesToHold(stored, was, `taken back to “${was}”`);
    }
    await finished(page, ['409']);
  });

  // Another device's note on another purchase, so that a read from now on is drawn and not taken for what is on show.
  const elsewhere = async (page) => {
    const other = (await listed(page)).find((p) => p.merchant !== 'Corner Grocer' && !p.private && !p.note);
    expect((await ask(page, 'PUT', `/api/purchases/${encodeURIComponent(other.id)}/note`, { note: 'Theirs', was: '' }))[0] === 204, 'the other write failed');
  };
  const held = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      // The app's reads of the figures: how many it asked for, and how many of those are not in yet.
      window.reads_ = window.reading_ = 0;
      window.fetch = async (url, options) => {
        const app = options?.headers?.['X-Time-Zone'];
        const reads = app && String(url) === '/api/period?ago=0';
        if (reads) window.reads_++;
        // The app's read of the figures after a save, which never lands.
        if (app && window.unread_ && String(url).startsWith('/api/period')) {
          // One asked for without end would hang the page, and the check with it.
          if (window.reads_ > 20) await new Promise(() => {});
          throw new TypeError('offline');
        }
        // A request held before it reaches the server.
        if (app && window.stall_ && String(url).startsWith(window.stall_)) {
          window.stall_ = '';
          await new Promise((done, lose) => Object.assign(window, { send_: done, lose_: () => lose(new TypeError('offline')) }));
        }
        // One asked before the hold was set goes by.
        const holds = app && window.hold_ && String(url).startsWith(window.hold_);
        if (holds) window.hold_ = '';
        if (reads) window.reading_++;
        const answer = await send(url, options);
        if (reads) {
          const read = answer.json.bind(answer);
          answer.json = () => read().finally(() => setTimeout(() => window.reading_--));
        }
        // An answer the server has given, held on its way. landed_: the app has taken it in.
        if (holds) {
          const read = answer.json.bind(answer);
          answer.json = () => read().finally(() => setTimeout(() => (window.landed_ = true)));
          await new Promise((done) => (window.answer_ = done));
        }
        return answer;
      };
    })()`);
  const listHolds = (page, name) =>
    page.until(`[...document.querySelectorAll('.list button.buy')].some((b) => b.textContent.includes(${quoted(name)}))`, `the list to hold ${name}`);
  const reopened = async (page) => {
    await close(page);
    await openPurchaseSheet(page, 'Corner');
    return [await value(page, NOTE), await text(page, '#sheet-title'), (await text(page, '#sheet .catbox small')).split(' · ')[0]];
  };
  async function saves(page) {
    await setField(page, NOTE, 'Milk');
    await pressKey(page, 'Enter');
    await noteSaved(page, 'Milk');
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'Corner Shop');
    await pressKey(page, 'Enter');
    await comesToHold(async () => (await listed(page)).find((p) => p.merchant === 'Corner Grocer').name, 'Corner Shop', 'renamed');
    await openList(page);
    await press(page, '#sheet .catpick label.way', 'Travel');
    await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
  }

  await alone('a read taken before a save does not put the old note, name or category back', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await elsewhere(page);
    // It waits for the sheet to close.
    await page.run(`budget.reread().then(() => { window.unread_ = true; })`);
    await saves(page);
    const shown = await reopened(page);
    expect(quoted(shown) === quoted(['Milk', 'Corner Shop', 'Travel']), `reopened, it shows ${quoted(shown)}`);
    await finished(page);
  });

  await alone('saves whose reads all failed are read as the sheet closes', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await elsewhere(page);
    await page.run(`budget.reread().then(() => { window.unread_ = true; })`);
    await saves(page);
    await page.run(`window.unread_ = false`);
    await close(page);
    await listHolds(page, 'Corner Shop');
    await finished(page);
  });

  await alone('several saves in one sheet are not read again as it closes', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await saves(page);
    await page.until(`window.reads_ === 3 && !window.reading_`, 'each save to have been read');
    await close(page);
    await listHolds(page, 'Corner Shop');
    const reads = await page.run(`window.reads_`);
    expect(reads === 3, `three saves were read ${reads} times`);
    await finished(page);
  });

  await alone('a refresh with nothing saved is not followed by a read', async (dev) => {
    const page = await up(dev);
    await held(page);
    await page.run(`window.hold_ = '/api/refresh'; budget.pullTo(400); void budget.letGo()`);
    await page.until(`!!window.answer_`, 'the bank to have answered');
    await page.run(`window.answer_()`);
    await page.until(`!budget.view.busy && !budget.view.held && !budget.view.settle`, 'the refresh to be over');
    const reads = await page.run(`window.reads_`);
    expect(reads === 0, `it was read ${reads} times`);
    await finished(page);
  });

  await alone('a refresh answered before a save does not put the old note, name or category back', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await elsewhere(page);
    await page.run(`window.hold_ = '/api/refresh'; budget.pullTo(400); void budget.letGo()`);
    await page.until(`!!window.answer_`, 'the bank to have answered');
    await page.run(`window.unread_ = true`);
    await saves(page);
    await page.run(`window.unread_ = false; window.answer_()`);
    await page.until(`!budget.view.busy`, 'the refresh to be over');
    const shown = await reopened(page);
    expect(quoted(shown) === quoted(['Milk', 'Corner Shop', 'Travel']), `reopened, it shows ${quoted(shown)}`);
    await finished(page);
  });

  // What save() saves is read, and that read is in and waits behind the sheet.
  const waits = async (page, save) => {
    await page.run(`window.answer_ = window.landed_ = null; window.hold_ = '/api/period?ago=0'`);
    await save();
    await page.until(`!!window.answer_`, 'the save to have been read');
    await page.run(`window.answer_()`);
    await page.until(`!!window.landed_`, 'the read to be in');
  };
  const rename = async (page) => {
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'Corner Shop');
    await pressKey(page, 'Enter');
  };
  const rows = (page) => page.run(`[...document.querySelectorAll('.list button.buy')].map((b) => b.textContent).join(' | ')`);

  await alone('a bank’s answer that waited behind the sheet leaves the read of a later save to be drawn', async (dev) => {
    const page = await up(dev);
    await held(page);
    await page.run(`window.hold_ = '/api/refresh'; budget.pullTo(400); void budget.letGo()`);
    await page.until(`!!window.answer_`, 'the bank to have answered');
    await openPurchaseSheet(page, 'Corner Grocer');
    await page.run(`window.answer_()`);
    await page.until(`!budget.view.busy`, 'the refresh to be over');
    await waits(page, () => rename(page));
    // Whatever is read from here on is lost.
    await page.run(`window.unread_ = true`);
    await close(page);
    const listed = await rows(page);
    expect(listed.includes('Corner Shop'), `the list holds ${listed}`);
    await finished(page);
  });

  await alone('a bank’s answer that comes after the read of a later save is asked for again', async (dev) => {
    const page = await up(dev);
    await held(page);
    await page.run(`window.hold_ = '/api/refresh'; budget.pullTo(400); void budget.letGo()`);
    await page.until(`!!window.answer_`, 'the bank to have answered');
    await openPurchaseSheet(page, 'Corner Grocer');
    await rename(page);
    await page.until(`window.reads_ === 1 && !window.reading_`, 'the save to have been read');
    await close(page);
    await listHolds(page, 'Corner Shop');
    await page.run(`window.answer_()`);
    // What the bank brought is in that answer alone, or in a read from now on.
    await page.until(`window.reads_ === 2`, 'the figures to be read again');
    await finished(page);
  });

  // A name and Ignore are saved and their read waits behind the sheet, then something else happens to the page
  // before the sheet is closed.
  async function stillDrawn(dev, then) {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    const left = () => page.run(`[...document.querySelectorAll('.foot [role=img]')].map((e) => e.value).join()`);
    const before = await left();
    await rename(page);
    await says(page, '#sheet-title', 'Corner Shop');
    await waits(page, () => page.run(`document.querySelector('#exclude-switch').click()`));
    await then(page);
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    // The list is drawn as the purchase closes. A file that was not added then comes up in a sheet of its own.
    await page.until(`!document.querySelector('#sheet .edits')`, 'the purchase to close');
    const listed = await rows(page);
    expect(listed.includes('Corner Shop'), `the list holds ${listed}`);
    const after = await left();
    expect(after !== before, `what is left is still ${after}`);
    await finished(page);
  }

  await alone('a read that follows no save, and fails, leaves the read that waits to be drawn', (dev) =>
    // The page is come back to with no signal.
    stillDrawn(dev, (page) => page.run(`window.unread_ = true; dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))`)));

  const addReceipt = (page) =>
    page.run(`(() => {
      const files = new DataTransfer();
      files.items.add(new File(['%PDF-1.4\\n%%EOF\\n'], 'receipt.pdf', { type: 'application/pdf' }));
      const input = document.querySelector('#sheet input[type=file]');
      input.files = files.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);

  await alone('a receipt that is refused, and the read after it lost, leave the read that waits to be drawn', (dev) =>
    stillDrawn(dev, async (page) => {
      await answer(page, 'POST', '/receipts$', 404, { code: 'not-found' });
      await page.run(`window.unread_ = true`);
      await addReceipt(page);
      await toasts(page, 'is not added');
    }));

  await alone('a receipt still on its way as the sheet closes leaves the read that waits to be drawn', (dev) =>
    stillDrawn(dev, async (page) => {
      // It never gets there, and nothing is read from here on.
      await page.run(`window.unread_ = true; window.stall_ = '/api/purchases/'`);
      await addReceipt(page);
      await page.until(`!!window.send_`, 'the receipt to be on its way');
    }));

  await alone('a read asked while a save is on its way is not drawn over it, though another save then fails', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await elsewhere(page);
    await answer(page, 'PUT', '/excluded$', 500);
    await page.run(`window.hold_ = '/api/purchases/'; document.querySelector('#exclude-switch').click()`);
    await page.until(`!!window.answer_`, 'Ignore to be on its way');
    await page.run(`window.stall_ = '/api/merchants'`);
    await rename(page);
    await page.until(`!!window.send_`, 'the name to be on its way');
    // The server answers it before it has the name, and nothing is read once it has.
    await page.run(`budget.reread().then(() => { window.unread_ = true; window.send_(); })`);
    await says(page, '#sheet-title', 'Corner Shop');
    await page.run(`window.answer_()`);
    await toasts(page, 'Not saved');
    await close(page);
    await openPurchaseSheet(page, 'Corner');
    const title = await text(page, '#sheet-title');
    expect(title === 'Corner Shop', `reopened, it is called ${title}`);
    await finished(page);
  });

  await alone('a week before, read before a save and answered after it, does not put the old name back', async (dev) => {
    const page = await up(dev);
    await held(page);
    await page.run(`budget.turn(1)`);
    await page.until(`budget.view.ago === 1 && !budget.view.settle && !!budget.periodAt(1)`, 'the week before');
    // Its copy is read again once the figures are.
    await page.run(`window.hold_ = '/api/period?ago=1'; budget.reread()`);
    await page.until(`!!window.answer_`, 'the week before to have been answered');
    const bought = await page.run(`budget.periodAt(1).days.flatMap((d) => d.purchases).find((p) => p.merchant && p.name === p.merchant && !p.private && p.as !== 'income').name`);
    await openPurchaseSheet(page, bought);
    await page.run(`window.unread_ = true`);
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'Renamed');
    await pressKey(page, 'Enter');
    await says(page, '#sheet-title', 'Renamed');
    await page.run(`window.answer_()`);
    await page.until(`!!window.landed_`, 'the late answer');
    await close(page);
    await openPurchaseSheet(page, bought);
    const title = await text(page, '#sheet-title');
    expect(title === 'Renamed', `reopened, it is called ${title}`);
    await finished(page);
  });

  await alone('a week before, overtaken by a write that nothing is read after, is read again', async (dev) => {
    const page = await up(dev);
    await held(page);
    await page.run(`budget.turn(1)`);
    await page.until(`budget.view.ago === 1 && !budget.view.settle && !!budget.periodAt(1)`, 'the week before');
    await page.settled();
    const { merchant } = await page.run(`budget.periodAt(1).days.flatMap((d) => d.purchases).find((p) => p.merchant && p.name === p.merchant && !p.private && p.as !== 'income')`);
    expect((await ask(page, 'PATCH', '/api/merchants', { merchant, name: 'Renamed' }))[0] === 204, 'the other write failed');
    await page.run(`window.hold_ = '/api/period?ago=1'; budget.reread()`);
    await page.until(`!!window.answer_`, 'the week before to have been answered');
    // As the profile asks when it opens.
    await page.run(`kit.api('POST', '/api/push/check', { endpoint: 'https://push.example/1' })`);
    await page.run(`window.answer_()`);
    await page.until(
      `[...document.querySelectorAll('.list')].some((list) => list.ago === 1 && list.textContent.includes('Renamed'))`,
      'the week before to hold the new name',
    );
    await finished(page);
  });

  // The name's read is answered late, and passed over for the read of Ignore, which is on its way and then lost.
  async function loseTheLast(dev) {
    const page = await up(dev, 'Corner Grocer');
    await held(page);
    await page.run(`window.hold_ = '/api/period?ago=0'`);
    await rename(page);
    await page.until(`!!window.answer_`, 'the name to have been read');
    await page.run(`window.stall_ = '/api/period?ago=0'; document.querySelector('#exclude-switch').click()`);
    await page.until(`!!window.lose_`, 'the read of Ignore to be on its way');
    await close(page);
    await page.run(`window.answer_()`);
    await page.until(`!!window.landed_`, 'the late answer');
    return page;
  }

  await alone('a read passed over for a later one that is lost is asked for again', async (dev) => {
    const page = await loseTheLast(dev);
    await page.run(`window.lose_()`);
    await listHolds(page, 'Corner Shop');
    await finished(page);
  });

  await alone('a read passed over is asked for once more and no longer with no signal', async (dev) => {
    const page = await loseTheLast(dev);
    await page.run(`window.unread_ = true; window.lose_()`);
    await page.until(`window.reads_ >= 3`, 'the read to be asked for again');
    // By the next task a read asked for again and again would have been.
    const reads = await page.run(`new Promise((done) => setTimeout(() => done(window.reads_)))`);
    expect(reads === 3, `it was asked for ${reads - 2} times`);
    await finished(page);
  });

  await alone('a rule of an amount says what a pick means only for the purchases it takes', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    const { id } = await categoryCalled(page, 'Home');
    const rule = async (band) => (await ask(page, 'POST', '/api/rules', { contains: 'corner', band, amount: 100000, category: id, past: false }))[0];
    const pick = async (name) => {
      await openList(page);
      await press(page, '#sheet .catpick label.way', name);
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      await pause(800);
      return text(page, '#sheet .catbox small');
    };
    expect((await rule('over')) === 200, 'the rule was not made');
    const above = await pick('Travel');
    expect(above === 'Travel · Next time too', `under the rule’s amount it says ${above}`);
    expect((await rule('under')) === 200, 'the second rule was not made');
    const below = await pick('Transport');
    expect(below === 'Transport', `taken by the rule it says ${below}`);
    await finished(page);
  });

  await alone('a note or a name being typed is held from its first letter', async (dev) => {
    const page = await up(dev, 'Corner Grocer');
    // What the app looks for before it reloads itself to sign in again.
    const held = () => page.run(`!!document.querySelector('form[data-changed]')`);
    expect(!(await held()), 'held with nothing typed');
    await setField(page, NOTE, 'M');
    expect(await held(), 'a note being typed is not held');
    await pressKey(page, 'Escape');
    expect(!(await held()), 'a note taken back is still held');
    await press(page, '#sheet .titlebtn');
    await setField(page, '#sheet input.titleedit', 'The');
    expect(await held(), 'a shop name being typed is not held');
    await pressKey(page, 'Escape');
    expect(!(await held()), 'a name taken back is still held');
    await editCategory(page, 'Home');
    await setField(page, '#sheet input.catrename', 'Hom');
    expect(await held(), 'a category name being typed is not held');
    await finished(page);
  });
}
