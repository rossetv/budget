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
      await finished(page);
    });
  });
}
