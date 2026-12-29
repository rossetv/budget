// The page of one holding of shares, and the sheets that enter what was bought and sold.
import { loseAnswer } from './lost.mjs';

export default async function holding(helpers) {
  const { withState, everyLook, check, open, finished, phone, computer, fits, expect, tap, pressKey, typeDay, pickDay, settleSheet, snap, quoted, ask, asJson, dismissal, dismissals, startsAtOnce, printsMissing, zeroMoney, touchDrag, pause } = helpers;

  // A fixed day, so that what is a month or a year back is the same on every run.
  const TODAY = '2027-05-04';
  const FUND = 'Example World ETF';
  const BOND = 'Example Bond Fund';
  const UNIT = 100_000_000;
  const SHEET = `document.querySelector('#sheet:not([hidden]) .panel')`;

  const run = (state, name, work, as = '') => withState(state, as, (dev) => check(`holding ${name}`, () => work(dev)), TODAY);

  const shift = (date, days) => new Date(Date.parse(`${date}T00:00:00Z`) + days * 864e5).toISOString().slice(0, 10);

  const text = (page) => page.run('top_().innerText');
  const shows = (page, words) => page.until(`top_().innerText.includes(${quoted(words)})`, words);
  const dayWords = (page, date) => page.run(`kit.day(${quoted(date)}, { day: 'numeric', month: 'short', year: 'numeric' })`);
  const priceWords = (page, micros) => page.run(`budget.assetWords.priceOf(${micros}, 'EUR')`);
  const moneyWords = (page, cents) => page.run(`budget.assetWords.amountOf(${cents}, 'EUR')`);

  const idOf = async (page, name) => (await asJson(page, '/api/accounts')).assets.find((a) => a.name === name).id;
  const holdingOf = (page, id) => asJson(page, `/api/assets/${id}`);

  async function app(dev, size = phone, dark = false) {
    const page = await open(dev.address, size, dark);
    await page.until(`!!document.querySelector('button.me') && !!budget.view.page`, 'the app');
    return page;
  }
  // The holding's page, over Accounts as a person gets to it.
  async function go(page, id) {
    await page.run(`budget.push('accounts'); budget.push('asset', ${quoted(id)})`);
  }
  const drawn = (page) => page.until(`!!top_().querySelector('.sh-range [aria-pressed=true]')`, 'the chart');

  // ---- what the chart draws, measured

  // The line's pieces and the marks on it, in the plot's own pixels, once nothing is bending any more.
  async function chartOf(page) {
    await page.settled();
    await pause(700);
    return page.run(`(() => {
      const plot = top_().querySelector('.sh-plot');
      const d = plot.querySelector('path.line').getAttribute('d');
      return {
        pieces: d.split('M').filter(Boolean).map((piece) => piece.replace('h.01', '').split('L').map((at) => at.split(' ').map(Number))),
        marks: [...plot.querySelectorAll('circle.bought, circle.sold')].map((dot) => [dot.cx.baseVal.value, dot.cy.baseVal.value]),
        paid: plot.querySelector('path.paid').getAttribute('d') || '',
      };
    })()`);
  }

  // Each mark's centre is on the line. One in a break or past the end stands at the height the line stopped at.
  function marksOnLine({ pieces, marks }) {
    const points = pieces.flat();
    for (const [x, y] of marks) {
      let at;
      for (const piece of pieces) {
        const i = piece.findIndex(([px], i) => i && piece[i - 1][0] <= x && px >= x);
        if (i < 0) continue;
        const [[ax, ay], [bx, by]] = [piece[i - 1], piece[i]];
        at = ay + ((by - ay) * (x - ax)) / (bx - ax || 1);
      }
      at ??= points.findLast(([px]) => px <= x + 0.1)?.[1];
      expect(Math.abs(y - at) <= 1, `a mark at ${x} stands at ${y}, the line at ${at}`);
    }
  }

  // Each figure of the grid stands at the height of its own rule, and to the right of all the line.
  async function figuresStand(page, days) {
    const got = await page.run(`(() => {
      const grid = [...top_().querySelectorAll('.sh-plot .grid > *')];
      const end = Math.max(...top_().querySelector('.sh-plot path.line').getAttribute('d').match(/[ML][\\d.]+/g).map((at) => Number(at.slice(1))));
      const rows = [];
      for (let i = 0; i < grid.length; i += 2) {
        const [rule, text] = [grid[i].getBBox(), grid[i + 1].getBBox()];
        rows.push({ off: Math.abs(rule.y - (text.y + text.height / 2)), left: text.x - end, figure: Number(grid[i + 1].textContent.replace(/[^\\d.]/g, '')), y: rule.y });
      }
      return rows;
    })()`);
    expect(got.length > 2, `${got.length} figures for ${days} days`);
    for (const row of got) expect(row.off <= 4 && row.left > 0, `a figure stands ${row.off} off its rule, ${row.left} past the line`);
    // Read back off the figures, the grid is a scale: equal steps in money are equal steps in height.
    const per = got.slice(1).map((row, i) => (got[i].y - row.y) / (row.figure - got[i].figure));
    expect(per.every((one) => Math.abs(one - per[0]) / per[0] < 0.05), `the heights per euro are ${per}`);
  }

  const range = async (page, words) => {
    await tap(page, 'button', words);
    await drawn(page);
  };
  const DAYS = (from, to) => (Date.parse(to) - Date.parse(from)) / 864e5;
  // The states of the swiping home stand on their own day.
  const charts = (name, work, as = '') => withState('swipe-charts', as, (dev) => check(`holding chart ${name}`, () => work(dev)));
  const chartPage = async (dev, name, size = phone) => (await on(dev, name, size)).page;
  const said = (page) => page.run(`top_().querySelector('.sh-said').innerText.replace(/\\s+/g, ' ')`);
  async function on(dev, name = FUND, size, dark) {
    const page = await app(dev, size, dark);
    const id = await idOf(page, name);
    await go(page, id);
    await page.until(`!!top_().querySelector('[data-go="holding-several/"]')`, `the page of ${name}`);
    return { page, id };
  }

  // ---- the sheet

  const press = (page, words) => tap(page, 'button', words, SHEET);
  const onPage = (page, go_) => page.run(`top_().querySelector('[data-go=${quoted(go_)}]').click()`);
  const sheetSays = (page, words) => page.until(`${SHEET}?.innerText.includes(${quoted(words)})`, words);
  // The box that sums up what is typed, once it has its answer.
  const summed = (page, words) =>
    page.until(`!!${SHEET}?.querySelector('.mv-sum:not(.mv-stale)')?.innerText.includes(${quoted(words)})`, `the preview to say ${words}`);
  const field = (selector) => `${SHEET}.querySelector(${quoted(selector)})`;
  const value = (page, selector) => page.run(`${field(selector)}.value`);
  const put = (page, selector, typed) =>
    page.run(`(() => {
      const input = ${field(selector)};
      input.value = ${quoted(String(typed))};
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
  const DAY = 'button[name=day]';
  const dayIn = (row) => `button[aria-label^="Day, row ${row},"]`;
  const paste = (page, selector, rows) =>
    page.run(`(() => {
      const data = new DataTransfer();
      data.setData('text/plain', ${quoted(rows)});
      ${field(selector)}.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
    })()`);
  const gone = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  async function close(page) {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await gone(page);
  }
  // What stands under one field of the sheet, or in one row of several.
  const under = (page, selector) => page.run(`${field(selector)}.closest('.field, .mv-row').querySelector('.wrong:not([hidden])')?.textContent || ''`);
  const rowValues = (page, label) => page.run(`[...${SHEET}.querySelectorAll('.mv-row [aria-label^="${label}, row"]')].map((i) => i.value)`);

  // ---- every size and theme, the page and each sheet

  await everyLook('holding the page and its sheets', 'shares-history', '', async (dev, size, dark) => {
    const { page } = await on(dev, FUND, size, dark);
    await drawn(page);
    const look = async (name) => {
      // A preview still being asked for is not yet what the sheet will show.
      await page.until(`!${SHEET}?.querySelector('.mv-sum.mv-stale')`, 'the preview to answer');
      await page.settled();
      await fits(page);
      await snap(page, name);
    };
    await look('holding-page');
    for (const [go_, words, name] of [
      ['holding-buy/', 'What you bought', 'holding-buy'],
      ['holding-sell/', 'What you sold', 'holding-sell'],
      ['holding-count/', 'Units you had on a day', 'holding-count'],
    ]) {
      await onPage(page, go_);
      await sheetSays(page, words);
      await put(page, 'input[name=units]', '3');
      await look(name);
      await close(page);
    }
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    await paste(page, '.mv-row:not(.mv-top) input', '03/04/2026\t1.5\t100\nsome day\t2\t101');
    await sheetSays(page, 'This day can’t be read.');
    await look('holding-several');
    await close(page);
    await page.run(`top_().querySelector('.sh-list [data-go^="holding-move/"]').click()`);
    await sheetSays(page, 'Remove it');
    await look('holding-move');
    await close(page);
    await finished(page);
  });

  await everyLook('holding a viewer’s page', 'shares-history', 'sam', async (dev, size, dark) => {
    const page = await app(dev, size, dark);
    await go(page, await idOf(page, FUND));
    await drawn(page);
    await page.settled();
    await fits(page);
    await snap(page, 'holding-viewer');
    await finished(page);
  });

  // ---- what the page says

  await run('shares-history', 'the page opens with a year of prices and keeps what was chosen after a change is saved', async (dev) => {
    const { page, id } = await on(dev);
    await drawn(page);
    const year = (await holdingOf(page, id)).years.find((one) => one.key === 'last-12');
    const pct = `${year.change < 0 ? '−' : '+'}${(Math.abs(year.change) / 100).toFixed(1)}%`;
    const said = () => page.run(`top_().querySelector('.sh-said').innerText`);
    const pressed = () => page.run(`top_().querySelector('.sh-range [aria-pressed=true]').textContent`);
    expect((await pressed()) === '1Y', `${await pressed()} is pressed`);
    expect((await said()).includes(`${pct} in a year`), `the chart says ${await said()}, the list ${pct}`);
    const listed = await page.run(`byText_('.tr-top li', 'Last 12 months', top_()).innerText`);
    expect(listed.includes(pct), listed);

    await tap(page, 'label', 'Worth');
    await shows(page, 'what you paid');
    const counted = await page.run(`top_().querySelector('.sh-said small').textContent`);
    const { dated } = (await holdingOf(page, id)).own;
    expect(counted === `${dated / UNIT} units with a date`, `the worth is labelled ${counted}`);
    await tap(page, 'button', '6M');
    await tap(page, 'label', 'By month');
    await shows(page, 'May 2027 so far');
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await press(page, 'Add it');
    await gone(page);
    await shows(page, 'Bought 4 May 2027');
    await drawn(page);
    const kept = await page.run(`[...top_().querySelectorAll('input[type=radio]:checked')].map((i) => i.value)`);
    expect(kept.join() === 'worth,month' && (await pressed()) === '6M', `after saving: ${kept}, ${await pressed()}`);
    expect((await said()).includes('what you paid'), await said());
    await tap(page, 'label', 'Price');
    await shows(page, 'in six months');
    await finished(page);
  });

  const saysBeside = (words) => `${SHEET}?.querySelector('.mv-refused:not([hidden])')?.textContent === '${words}'`;
  const addOff = `${SHEET}.querySelector('button.main').disabled`;
  async function lostPurchase(dev, kept) {
    const { page, id } = await on(dev);
    const count = async () => (await holdingOf(page, id)).own.moves.length;
    const before = await count();
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await loseAnswer(page, `/api/assets/${id}/moves`, kept);
    await press(page, 'Add it');
    await page.until(saysBeside('Not confirmed'), 'what became of it');
    await put(page, 'input[name=units]', '1');
    expect((await page.run(saysBeside('Not confirmed'))) && (await page.run(addOff)), 'it can be added again before the holding is read');
    await page.run('letRead_()');
    return { page, added: async () => (await count()) - before };
  }

  await run('shares-history', 'a purchase whose answer is lost closes where it was kept', async (dev) => {
    const { page, added } = await lostPurchase(dev, true);
    await gone(page);
    expect((await added()) === 1, `${await added()} moves were added`);
    await finished(page);
  });

  await run('shares-history', 'a purchase whose answer is lost is offered again where it was not kept', async (dev) => {
    const { page, added } = await lostPurchase(dev, false);
    await page.until(saysBeside('Not saved'), 'that it was not saved');
    expect(!(await page.run(addOff)), 'Add stays off');
    await press(page, 'Add it');
    await gone(page);
    expect((await added()) === 1, `${await added()} moves were added`);
    await finished(page);
  });

  await run('shares-history', 'a purchase whose sheet is shut while it is not confirmed, and not kept, is still said', async (dev) => {
    const { page, id } = await on(dev);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await loseAnswer(page, `/api/assets/${id}/moves`, false);
    await press(page, 'Add it');
    await page.until(saysBeside('Not confirmed'), 'what became of it');
    await close(page);
    await page.run('letRead_()');
    await page.until(`document.getElementById('toast').textContent === ${quoted(`${FUND} was not added.`)}`, 'that it was not added');
    await finished(page);
  });

  // Reads of the holding wait for answer_(), as over a slow line, while writes and the box's questions pass.
  const holdReads = (page, id) =>
    page.run(`{
      const real = window.fetch;
      const held = new Promise((done) => (window.answer_ = done));
      window.fetch = async (address, options) => {
        if (address === '/api/assets/${id}' && (options?.method ?? 'GET') === 'GET') await held;
        return real(address, options);
      };
    }`);

  await run('shares-history', 'a second equal purchase, lost while the page still reads after the first, is not taken for it', async (dev) => {
    const { page, id } = await on(dev);
    const before = (await holdingOf(page, id)).own.moves.length;
    await holdReads(page, id);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await press(page, 'Add it');
    await gone(page);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    // Sent before the box has answered, so that only the first save's own answer can tell of it.
    await loseAnswer(page, `/api/assets/${id}/moves`, false);
    await press(page, 'Add it');
    await page.until(saysBeside('Not confirmed'), 'what became of it');
    await page.run('letRead_(); answer_()');
    await page.until(saysBeside('Not saved'), 'that it was not saved');
    expect((await holdingOf(page, id)).own.moves.length === before + 1, 'not the first alone');
    await finished(page);
  });

  await run('shares-history', 'an equal purchase the page has not read is not taken for the one just lost', async (dev) => {
    const { page, id } = await on(dev);
    // Made elsewhere: the page stands as it was, and only the box's answer counts it.
    const move = { kind: 'buy', day: TODAY, units: UNIT, price: 100_000_000, fee: 0 };
    const [status] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [move], skip_known: false, dry: false });
    expect(status === 200, `the purchase answered ${status}`);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await summed(page, 'You paid');
    await loseAnswer(page, `/api/assets/${id}/moves`, false);
    await press(page, 'Add it');
    await page.until(saysBeside('Not confirmed'), 'what became of it');
    await page.run('letRead_()');
    await page.until(saysBeside('Not saved'), 'that it was not saved');
    await finished(page);
  });

  await run('shares-history', 'a lost purchase is not said to be added for an equal one made after Start again', async (dev) => {
    const { page, id } = await on(dev);
    const before = (await holdingOf(page, id)).own.moves.length;
    // The first save is lost before it arrives, and the reads that would say so wait.
    await holdReads(page, id);
    await page.run(`{
      const real = window.fetch;
      let lost = false;
      window.fetch = async (address, options) => {
        if (!lost && options?.method === 'POST' && !String(options.body).includes('"dry":true')) {
          lost = true;
          throw new TypeError('lost');
        }
        return real(address, options);
      };
      window.told_ = [];
      const toast = document.getElementById('toast');
      new MutationObserver(() => told_.push(toast.textContent)).observe(toast, { childList: true });
    }`);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '1');
    await press(page, 'Add it');
    await page.until(saysBeside('Not confirmed'), 'what became of it');
    await close(page);
    await onPage(page, 'holding-buy/');
    await press(page, 'Start again');
    await put(page, 'input[name=units]', '1');
    await press(page, 'Add it');
    await gone(page);
    await page.run('answer_()');
    await page.until(`told_.includes('Added') && told_.includes(${quoted(`${FUND} was not added.`)})`, 'one added and one not');
    expect((await holdingOf(page, id)).own.moves.length === before + 1, 'not the second alone');
    await finished(page);
  });

  await run('shares-history', 'the owner’s row on Accounts shows how the holding has grown', async (dev) => {
    const page = await app(dev);
    const { growth, id } = (await asJson(page, '/api/accounts')).assets.find((a) => a.name === FUND);
    const want = `${growth < 0 ? '−' : '+'}${(Math.abs(growth) / 100).toFixed(1)}%`;
    await page.run(`budget.push('accounts')`);
    await page.until(`!!top_().querySelector('[data-go="asset/${id}"]')`, 'the row');
    const row = await page.run(`top_().querySelector('[data-go="asset/${id}"]').innerText`);
    expect(row.includes(want), `the row says ${row}, and the holding grew ${want}`);
    await finished(page);
  });

  await run('shares-history', 'a long name is cut short on a narrow phone, and the way back stays whole', async (dev) => {
    const page = await app(dev, { ...phone, width: 320 });
    const { id, kind, currency, symbol, exchange } = (await asJson(page, '/api/accounts')).assets.find((a) => a.name === FUND);
    const long = 'Example World ETF, accumulating shares';
    const [status, said] = await ask(page, 'PUT', `/api/assets/${id}`, { kind, currency, symbol, exchange, name: long });
    expect(status === 204, `renaming was answered ${status} ${said}`);
    await page.run(`budget.reread()`);
    await go(page, id);
    await page.until(`heading_() === ${quoted(long)}`, 'the holding’s page');
    await page.settled();
    const seen = await page.run(`(() => {
      const way = top_().querySelector('button.backto'), title = top_().querySelector('h1');
      return {
        way: way.scrollWidth <= way.clientWidth && way.getBoundingClientRect().right <= title.getBoundingClientRect().left,
        inside: title.getBoundingClientRect().right <= innerWidth,
        cut: title.scrollWidth <= title.clientWidth || (getComputedStyle(title).overflowX === 'hidden' && getComputedStyle(title).textOverflow === 'ellipsis'),
      };
    })()`);
    expect(Object.values(seen).every(Boolean), `the title is ${JSON.stringify(seen)}`);
    await fits(page);
    await finished(page);
  });

  await run('shares-history', 'the chart is read by keyboard, says the day and the price, and stays put', async (dev) => {
    const { page, id } = await on(dev, FUND, { width: 360, height: 640 });
    await drawn(page);
    const { closes } = await holdingOf(page, id);
    const chart = `top_().querySelector('.sh-chart')`;
    await page.run(`${chart}.focus()`);
    const reads = async (key, [date, price]) => {
      await pressKey(page, key);
      const want = [await priceWords(page, price), await dayWords(page, date)];
      const said = await page.run(`top_().querySelector('.sh-said').innerText`);
      expect(want.every((part) => said.includes(part)), `${key} reads ${said}, not ${want.join(' on ')}`);
    };
    await reads('End', closes.at(-1));
    await reads('ArrowLeft', closes.at(-2));
    await reads('ArrowRight', closes.at(-1));
    const left = await page.run(`${chart}.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', altKey: true, bubbles: true, cancelable: true }))`);
    expect(left, 'Alt and an arrow, the browser’s way back, is taken by the chart');
    await pressKey(page, 'Home');
    const first = await page.run(`top_().querySelector('.sh-axis span').textContent`);
    const said = await page.run(`top_().querySelector('.sh-said').innerText`);
    expect(said.includes(first), `Home reads ${said}, and the line begins on ${first}`);
    const live = await page.run(`top_().querySelector('.sh-said').getAttribute('aria-live')`);
    expect(live === 'polite', 'what is read is not announced');
    await tap(page, 'label', 'Worth');
    for (const range of await page.run(`[...top_().querySelectorAll('.sh-range button')].map((b) => b.innerText)`)) {
      await tap(page, 'button', range);
      const moved = await page.run(`(() => {
        const box = ${chart};
        box.dispatchEvent(new PointerEvent('pointerleave'));
        const rest = box.getBoundingClientRect().top;
        const { left, width } = box.getBoundingClientRect();
        box.dispatchEvent(new PointerEvent('pointermove', { clientX: left + width / 2 }));
        return box.getBoundingClientRect().top - rest;
      })()`);
      expect(moved === 0, `on ${range} the chart moves ${moved} pixels under the finger`);
    }
    await finished(page);
  });

  await run(
    'shares-history',
    'a viewer sees the price and its growth and nothing of the purchases, on the page or in its answer',
    async (dev) => {
      const page = await app(dev);
      const id = await idOf(page, FUND);
      await page.run(`budget.push('accounts')`);
      await page.until(`!!top_().querySelector('[data-go="asset/${id}"]')`, 'the row');
      const row = await page.run(`top_().querySelector('[data-go="asset/${id}"]').innerText`);
      expect(!/[+−]\d+\.\d%/.test(row), `the row shows growth: ${row}`);
      await page.run(`budget.push('asset', ${quoted(id)})`);
      await drawn(page);
      await shows(page, 'Last 12 months');
      const said = await text(page);
      expect(!/\b(bought|sold|paid|made|purchases?|sales?|count)\b|no date/i.test(said), said);
      const marked = await page.run(`top_().querySelectorAll('.sh-dot, .sh-key span, input[value=worth], [data-go^="holding-"]:not([data-go^="holding-range"], [data-go^="holding-growth"])').length`);
      expect(marked === 0, `${marked} marks or controls that come from the purchases`);
      const [, answer] = await ask(page, 'GET', `/api/assets/${id}`);
      const got = JSON.parse(answer);
      expect(got.own === null && got.closes.length > 1, 'the answer holds the owner’s part, or no prices');
      expect(![...got.years, ...got.months].some((one) => 'money' in one), 'the answer holds money');

      // Taken off while the page is open.
      const alex = async (path, method = 'GET', body) => {
        const reply = await fetch(dev.site + path, {
          method,
          headers: { Cookie: 'dev-as=alex@example.com', 'Content-Type': 'application/json' },
          body: body && JSON.stringify(body),
        });
        expect(reply.ok, `${method} ${path} answered ${reply.status}`);
        return reply.status === 204 ? null : reply.json();
      };
      const [fund] = (await alex('/api/accounts')).assets.filter((a) => a.id === id);
      await alex(`/api/assets/${id}/viewers`, 'PUT', { people: [], was: fund.viewers });
      await page.run('budget.reread().then(() => {})');
      await shows(page, 'This is no longer here');
      await snap(page, 'holding-unshared');
      const left = await text(page);
      expect(!left.includes(FUND) && !left.includes('€') && !left.includes('Last 12 months'), left);
      await finished(page, ['404']);
    },
    'sam',
  );

  // ---- one purchase or sale

  await run('shares-history', 'a fee typed whole or with one decimal is saved as typed', async (dev) => {
    const { page, id } = await on(dev);
    for (const [typed, cents] of [['10', 1000], ['1.5', 150]]) {
      await onPage(page, 'holding-buy/');
      await put(page, 'input[name=units]', '1');
      await put(page, 'input[name=price]', '100');
      await put(page, 'input[name=fee]', typed);
      await summed(page, `You paid ${await moneyWords(page, 10000 + cents)}`);
      const known = (await holdingOf(page, id)).own.moves.map((move) => move.id);
      await press(page, 'Add it');
      await gone(page);
      const added = (await holdingOf(page, id)).own.moves.find((move) => !known.includes(move.id));
      expect(added.fee === cents, `a fee typed as ${typed} is kept as ${added.fee}`);
    }
    await finished(page);
  });

  await run('shares-history', 'a move with a fee opens to be changed with its fee, and saves it', async (dev) => {
    const { page, id } = await on(dev);
    const move = { kind: 'buy', day: TODAY, units: UNIT, price: 100_000_000, fee: 1000 };
    const [status, said] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [move], skip_known: false, dry: false });
    expect(status === 200, `${status} ${said}`);
    const added = JSON.parse(said).added[0];
    await page.run(`budget.leave(); budget.leave()`);
    await page.until(`!top_().querySelector('.sh-chart')`, 'the page to close');
    await go(page, id);
    await page.until(`!!top_().querySelector('[data-go="holding-move/${added}"]')`, 'the move');
    await onPage(page, `holding-move/${added}`);
    await press(page, 'Change it');
    await sheetSays(page, 'Fee, in euros');
    expect((await value(page, 'input[name=fee]')) === '10.00', `the fee opens as ${await value(page, 'input[name=fee]')}`);
    await press(page, 'Save');
    await gone(page);
    const kept = (await holdingOf(page, id)).own.moves.find((one) => one.id === added);
    expect(kept.fee === 1000, `the fee is kept as ${kept.fee}`);
    await finished(page);
  });

  await run('shares-history', 'a purchase fills in the known close, keeps a typed price, says about the total and updates the page', async (dev) => {
    const { page, id } = await on(dev);
    const before = await holdingOf(page, id);
    const closeOn = (date) => before.closes.findLast(([at]) => at <= date);
    expect(before.own.undated >= UNIT, 'there is no unit without a date to take');
    await onPage(page, 'holding-buy/');
    const filled = async (date) => {
      await pickDay(page, DAY, date);
      const [at, price] = closeOn(date);
      await sheetSays(page, `It closed at ${await priceWords(page, price)} on ${await dayWords(page, at)}.`);
      expect(Number(await value(page, 'input[name=price]')) === price / 1e6, `${date}: the price is ${await value(page, 'input[name=price]')}`);
    };
    // Today's purchase is valued at the latest close, which is a day old at the least and still the worth now.
    await put(page, 'input[name=units]', '1');
    await summed(page, ' now, ');
    // A Sunday, so the day named is not the day chosen.
    await filled('2026-10-18');
    await filled('2027-04-28');
    await put(page, 'input[name=price]', '100');
    await pickDay(page, DAY, '2026-10-18');
    expect((await value(page, 'input[name=price]')) === '100', 'the typed price was written over');
    await put(page, 'input[name=price]', '');
    expect((await value(page, 'input[name=price]')) === '', 'a price cannot be cleared');
    await filled('2027-04-28');
    await put(page, 'input[name=price]', '100');
    await pickDay(page, DAY, '2026-10-18');
    await put(page, 'input[name=units]', '1');
    await put(page, 'input[name=fee]', '1.50');
    await summed(page, `You paid ${await moneyWords(page, 10150)}`);
    await summed(page, 'already in your count, so your total stays');
    await pickDay(page, DAY, TODAY);
    await summed(page, 'Your total goes from');

    // The calendar takes no day still to come, and a day that got past it is refused by the form.
    await page.run(`${field(DAY)}.focus()`);
    await typeDay(page, await dayWords(page, shift(TODAY, 1)));
    await page.until(`!!document.querySelector('.cal .wrong')?.textContent`, 'the calendar to refuse tomorrow');
    await page.run(`document.querySelector('.cal-shut').click()`);
    await page.until(`!document.querySelector('.cal')`, 'the calendar to go');
    expect((await value(page, DAY)) === TODAY, 'a day still to come was taken');
    await page.run(`${field(DAY)}.set(${quoted(shift(TODAY, 1))})`);
    await press(page, 'Add it');
    await sheetSays(page, 'Choose a day, today or earlier.');
    expect((await under(page, DAY)) === 'Choose a day, today or earlier.', 'the refusal is not under the day');
    expect((await holdingOf(page, id)).own.moves.length === before.own.moves.length, 'a day still to come was saved');

    await page.run(`window.same_ = top_().querySelector('.sh-page')`);
    await pickDay(page, DAY, TODAY);
    await press(page, 'Add it');
    await gone(page);
    await shows(page, `1 unit at ${await priceWords(page, 100_000_000)}`);
    const after = await holdingOf(page, id);
    const [added] = after.own.moves;
    expect(added.day === TODAY && added.units === UNIT && added.price === 100_000_000 && added.fee === 150, JSON.stringify(added));
    await shows(page, await moneyWords(page, after.own.paid));
    expect(await page.run(`window.same_ === top_().querySelector('.sh-page')`), 'the page was built anew');

    // Entered after the latest close, and the chart of worth takes it all the same.
    await tap(page, 'label', 'Worth');
    await shows(page, 'what you paid');
    const [figure, undated, grown, worth, over] = await page.run(`[
      top_().querySelector('.deck-fig').firstElementChild.textContent,
      top_().querySelector('.deck-foot .sh-nodate').parentElement.querySelector('b').textContent,
      byText_('.deck-foot span', 'Grown since', top_()).parentElement.querySelector('b').textContent,
      top_().querySelector('.sh-said b').textContent,
      top_().querySelector('.sh-said span b').textContent,
    ]`);
    const cents = (words) => Number(words.replace(/\D/g, ''));
    expect(cents(worth) === cents(figure) - cents(undated), `the chart says ${worth}, the card ${figure} with ${undated} of it undated`);
    expect(grown.startsWith(over), `the chart says ${over} over what was paid, the card ${grown}`);
    await finished(page);
  });

  await run('shares-history', 'a sale says what it made, and one of more than were held is refused with how many there were', async (dev) => {
    const { page, id } = await on(dev);
    const before = await holdingOf(page, id);
    await onPage(page, 'holding-sell/');
    await put(page, 'input[name=units]', '1');
    await summed(page, ', and made ');
    await press(page, 'Add it');
    await gone(page);
    await shows(page, 'Sold 4 May 2027');
    const after = await holdingOf(page, id);
    expect(after.own.moves[0].kind === 'sell' && after.asset.units === before.asset.units - UNIT, JSON.stringify(after.own.moves[0]));

    await onPage(page, 'holding-sell/');
    await put(page, 'input[name=units]', '100000');
    const held = (after.asset.units / UNIT).toLocaleString('en-IE', { maximumFractionDigits: 8 });
    const refusal = `You had ${held} units on 4 May 2027, so a sale of 100,000 units can’t be entered.`;
    await summed(page, 'That is more than you had');
    await summed(page, refusal);
    await press(page, 'Add it');
    // The field is marked, and the sentence is said once, by the box.
    await page.until(`${field('input[name=units]')}.getAttribute('aria-invalid') === 'true'`, 'the refusal of the sale');
    await sheetSays(page, refusal);
    const times = await page.run(`${SHEET}.querySelector('.sheet-body').innerText.split(${quoted(refusal)}).length - 1`);
    expect(times === 1, `the sentence stands ${times} times`);
    expect((await holdingOf(page, id)).own.moves.length === after.own.moves.length, 'the sale was saved');
    await finished(page, ['409']);
  });

  await run('shares-history', 'a purchase is changed and removed, and neither may leave a sale short', async (dev) => {
    const { page, id } = await on(dev, BOND);
    // 6.75 units bought, none typed: without the 2.25 there are not 5 to sell.
    const sale = { kind: 'sell', day: TODAY, units: 5 * UNIT, price: 100_000_000, fee: 0 };
    const [status, said] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [sale], skip_known: false, dry: false });
    expect(status === 200, said);
    await page.run('budget.reread().then(() => {})');
    await shows(page, 'Sold 4 May 2027');
    const moves = async () => (await holdingOf(page, id)).own.moves;
    const bought = (await moves()).find((move) => move.units === 2.25 * UNIT);
    const openIt = async () => {
      await onPage(page, `holding-move/${bought.id}`);
      await sheetSays(page, 'You paid');
    };

    await openIt();
    await press(page, 'Remove it');
    await sheetSays(page, 'That would leave your sale of 5 units on 4 May 2027 short: there would be only 4.5 units for it.');
    await snap(page, 'holding-remove-refused');
    await press(page, 'Change it');
    await put(page, 'input[name=units]', '0.1');
    await summed(page, 'A sale would be left short');
    await press(page, 'Save');
    // The field is marked, and the sentence is said once, by the box.
    await page.until(`${field('input[name=units]')}.getAttribute('aria-invalid') === 'true'`, 'the refusal of the change');
    await sheetSays(page, 'That would leave your sale of 5 units');
    // Counted in what the sheet holds now: what it held before may still be fading out over it.
    const times = await page.run(`${SHEET}.querySelector('.sheet-body:not(.mv-gone)').innerText.split('That would leave your sale of 5 units').length - 1`);
    expect(times === 1, `the sentence stands ${times} times`);
    expect((await moves()).find((move) => move.id === bought.id).units === bought.units, 'the refused change was saved');

    await put(page, 'input[name=units]', '3');
    await press(page, 'Save');
    await gone(page);
    await shows(page, '3 units at');
    expect((await moves()).find((move) => move.id === bought.id)?.units === 3 * UNIT, 'the change was not saved');

    const sold = (await moves()).find((move) => move.kind === 'sell');
    await onPage(page, `holding-move/${sold.id}`);
    await press(page, 'Remove it');
    await sheetSays(page, 'Remove this sale?');
    await tap(page, 'button', 'Keep it', 'document');
    await gone(page);
    expect((await moves()).some((move) => move.id === sold.id), 'it was removed without a yes');
    await onPage(page, `holding-move/${sold.id}`);
    await press(page, 'Remove it');
    await sheetSays(page, 'Remove this sale?');
    await press(page, 'Remove it');
    await gone(page);
    await page.until(`!top_().innerText.includes('Sold 4 May 2027')`, 'the sale to leave the list');
    expect(!(await moves()).some((move) => move.id === sold.id), 'it is still kept');
    await finished(page, ['409']);
  });

  await run('shares-history', 'a year’s heading adds up its purchases to the cent', async (dev) => {
    const { page, id } = await on(dev);
    // Half a unit at 1.15 is 57.5 cents, which a float puts just under.
    const small = { kind: 'buy', day: '2019-03-04', units: UNIT / 2, price: 1_150_000, fee: 0 };
    const [status, said] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [small], skip_known: false, dry: false });
    expect(status === 200, said);
    await page.run('budget.reread().then(() => {})');
    await shows(page, 'Show all 38');
    await onPage(page, 'holding-all/');
    await shows(page, '1 purchase, €0.58');
    await finished(page);
  });

  await run('shares-history', 'a preview that cannot be worked out says why', async (dev) => {
    const { page, id } = await on(dev);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '90000000');
    await put(page, 'input[name=price]', '9000000000');
    await summed(page, 'Too large');
    await summed(page, 'Those figures are too large to add up.');

    await page.run(`window.real_ = window.fetch; window.fetch = () => Promise.reject(new TypeError('gone'))`);
    await put(page, 'input[name=price]', '100');
    await summed(page, 'The site can’t be reached.');

    await page.run('window.fetch = window.real_');
    const [status] = await ask(page, 'DELETE', `/api/assets/${id}`);
    expect(status === 204, `removing answered ${status}`);
    await put(page, 'input[name=units]', '2');
    await summed(page, 'That is no longer here.');
    await finished(page, ['400', '404']);
  });

  await run('shares-history', 'each sheet starts to move away at once when dismissed', async (dev) => {
    const { page } = await on(dev);
    for (const go_ of ['holding-buy/', 'holding-sell/', 'holding-several/', 'holding-count/']) {
      for (const [how, dismiss] of [...Object.entries(dismissals), ['pulled down', `budget.drop(200, 0, false)`]]) {
        await onPage(page, go_);
        await page.until(`!!${SHEET}?.querySelector('.mv-form')`, go_);
        await settleSheet(page);
        if (how === 'pulled down') await page.run('budget.drag(200)');
        startsAtOnce(await dismissal(page, dismiss), `${go_}, ${how}`);
        await gone(page);
      }
    }
    await finished(page);
  });

  // ---- several at once

  await run('shares-history', 'several rows run a month apart, and 31 January is followed by the end of February', async (dev) => {
    const { page } = await on(dev);
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    await pickDay(page, dayIn(1), '2027-01-31');
    await press(page, 'Another one');
    await press(page, 'Another one');
    const days = await rowValues(page, 'Day');
    expect(days.join() === '2027-01-31,2027-02-28,2027-03-28', `the rows are dated ${days}`);
    const prices = await rowValues(page, 'Price of one');
    expect(prices.every((price) => Number(price) > 0), `the prices are ${prices}`);
    await put(page, '[aria-label="How many, row 1"]', '2');
    await summed(page, '1 purchase,');
    // The box goes stale at once where it is about to ask again.
    const asking = await page.run(`(() => {
      ${field('[aria-label="Price of one, row 1"]')}.dispatchEvent(new Event('change', { bubbles: true }));
      return ${SHEET}.querySelector('.mv-sum').classList.contains('mv-stale');
    })()`);
    expect(!asking, 'leaving a field as it was asks for the preview again');
    const described = () => page.run(`${SHEET}.querySelector('#' + ${field('[aria-label="Price of one, row 1"]')}.getAttribute('aria-describedby')).textContent`);
    expect((await described()).startsWith('Price of '), `a filled price is described as ${await described()}`);
    await put(page, '[aria-label="Price of one, row 1"]', '100');
    expect((await described()) === '', `a typed price is still described as ${await described()}`);
    // Bought before the sales, which leave half a unit of the first row and all of the second.
    for (const [row, day, units] of [[1, '2024-01-02', 9], [2, '2024-01-03', 1]]) {
      await pickDay(page, dayIn(row), day);
      await put(page, `[aria-label="How many, row ${row}"]`, units);
      await put(page, `[aria-label="Price of one, row ${row}"]`, '100');
    }
    await summed(page, `1.5 units of them are still yours. You paid ${await moneyWords(page, 15000)} for those.`);
    await finished(page);
  });

  for (const width of [360, 381, 389, 390]) {
    await run('shares-history', `the longest day is whole in a row at ${width} wide`, async (dev) => {
      const { page } = await on(dev, FUND, { width, height: 844 });
      await onPage(page, 'holding-several/');
      await sheetSays(page, 'Several you bought');
      await pickDay(page, dayIn(1), '2026-09-28');
      const [said, needs, has] = await page.run(`(() => {
        const shown = ${field('.mv-row .date .shown')};
        return [shown.textContent, shown.scrollWidth, shown.clientWidth];
      })()`);
      expect(said.includes('28') && said.includes('2026') && needs <= has, `${said} needs ${needs}px and has ${has}px`);
      await fits(page);
      await finished(page);
    });
  }

  await run('shares-history', 'in another currency the page and its sheets show money in it, and the price stays in euros', async (dev) => {
    const page = await app(dev);
    const me = await page.run('budget.view.page.me');
    const [status, said] = await ask(page, 'PATCH', `/api/people/${me}`, { currency: 'KZT' });
    expect(status === 204, `${status} ${said}`);
    const id = await idOf(page, FUND);
    await go(page, id);
    await drawn(page);
    const { theirs, own } = await holdingOf(page, id);
    const tenge = (cents) => page.run(`kit.cash(${cents}, ${JSON.stringify(theirs.currency)})`);
    const foot = () => page.run(`top_().querySelector('.deck-foot').innerText`);
    const paid = await foot();
    expect(paid.includes(await tenge(theirs.own.paid)) && paid.includes(await moneyWords(page, own.paid)), paid);
    expect((await page.run(`top_().querySelector('.sh-said').innerText`)).includes('€'), 'the price of one is not in euros');
    // Nothing but what was paid, and the price of one, has euros beside it.
    const listed = await page.run(`[...top_().querySelectorAll('.tr-top, .reg-head, .sh-list .reg-end')].map((e) => e.innerText).join()`);
    expect(listed.includes('₸') && !listed.includes('€') && listed.includes('~+\u2060₸'), listed);
    expect((await page.run(`top_().querySelector('.sh-cols').innerText.replace(/\\s+/g, ' ')`)) === 'Yours Price', 'the columns of growth');
    await tap(page, 'label', 'Worth');
    await shows(page, 'what you paid');
    expect((await page.run(`top_().querySelector('.sh-said').innerText`)).includes(await tenge(theirs.own.line.at(-1)[1])), 'the worth is not in tenge');

    await page.run(`top_().querySelector('.sh-list [data-go^="holding-move/"]').click()`);
    await sheetSays(page, 'Remove it');
    const fact = await page.run(`${field('.mv-facts dd')}.innerText`);
    expect(fact.includes('₸') && fact.includes('€'), fact);
    await close(page);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '2');
    await summed(page, 'You paid ₸');
    await sheetSays(page, '€');
    await close(page);
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    await put(page, '.mv-row:not(.mv-top) [aria-label="How many, row 1"]', '2');
    await summed(page, '1 purchase, ₸');
    await summed(page, 'Worth ₸');
    await finished(page);
  });

  await run('shares-history', 'a button pastes rows, and on the narrowest phone each box is named', async (dev) => {
    const { page } = await on(dev, FUND, { ...phone, width: 360 });
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    const [header, labels] = await page.run(`[getComputedStyle(${field('.mv-row.mv-top')}).display, [...${SHEET}.querySelectorAll('.mv-box > span')].filter((s) => s.offsetParent).map((s) => s.textContent)]`);
    expect(header === 'none' && labels.join() === 'Day,How many,Price', `header ${header}, labels ${labels}`);
    await page.run(`navigator.clipboard.readText = async () => '2026-03-02\\t1.5\\t100\\n2026-04-02\\t2\\t101'`);
    await press(page, 'Paste rows');
    await summed(page, '2 purchases');
    expect((await rowValues(page, 'How many')).join() === '1.5,2', `the rows hold ${await rowValues(page, 'How many')}`);
    await finished(page);
  });

  await run('shares-history', 'pasted rows leave out and name what is there, and one bad row saves none', async (dev) => {
    const { page, id } = await on(dev);
    const before = (await holdingOf(page, id)).own.moves;
    const there = before.find((move) => move.kind === 'buy');
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    const rows = [
      [there.day, there.units / UNIT, there.price / 1e6],
      ['2027-04-01', 1.25, 101.5],
      ['2027-03-01', 2],
      ['some day', 2, 102],
    ];
    await paste(page, '.mv-row:not(.mv-top) input', `Day\tHow many\tPrice\n${rows.map((row) => row.join('\t')).join('\n')}`);
    await sheetSays(page, 'This day can’t be read.');
    const days = await rowValues(page, 'Day');
    expect(days.join() === `${there.day},2027-04-01,2027-03-01,some day`, `the pasted days show as ${days}`);
    const [, close_] = (await holdingOf(page, id)).closes.findLast(([at]) => at <= '2027-03-01');
    const filled = Number((await rowValues(page, 'Price of one'))[2]);
    expect(filled === close_ / 1e6, `a row with no price has ${filled}, and the close was ${close_ / 1e6}`);
    await page.until(`[...${SHEET}.querySelectorAll('.mv-known')].map((note) => note.hidden).join() === 'false,true,true,true'`, 'the row already there to be marked');
    await summed(page, '1 row is not complete yet.');
    await snap(page, 'holding-several-marked');
    await press(page, 'Add them');
    expect((await under(page, '[aria-label="Day, row 4"]')) === 'This day can’t be read.', 'the bad row is not marked');
    expect((await holdingOf(page, id)).own.moves.length === before.length, 'some rows were saved beside a bad one');

    // Typed anew, a day that can be read becomes one of the calendar, and the keys go on from it.
    await page.run(`${field('[aria-label="Day, row 4"]')}.select()`);
    await page.send('Input.insertText', { text: '2027-04-14' });
    await pressKey(page, 'Tab');
    await page.until(`!!${field(dayIn(4))}`, 'the calendar’s field in row 4');
    const next = await page.run(`document.activeElement.getAttribute('aria-label')`);
    expect(next === 'How many, row 4', `Tab led to ${next}`);
    await pickDay(page, dayIn(4), '2027-04-15');
    expect((await rowValues(page, 'Day'))[3] === '2027-04-15', 'the day picked was not taken');
    expect((await under(page, dayIn(4))) === '', 'a day put right is still marked');
    await summed(page, '3 purchases,');
    await press(page, 'Add them');
    await sheetSays(page, 'Already here, so not added again:');
    const named = await page.run(`${SHEET}.querySelector('.mv-there').innerText`);
    expect(named.includes(await dayWords(page, there.day)), named);
    await sheetSays(page, '3 purchases added');
    await snap(page, 'holding-several-added');
    await press(page, 'Done');
    await gone(page);
    expect((await holdingOf(page, id)).own.moves.length === before.length + 3, 'not just the three new ones were added');
    await finished(page);
  });

  await run('shares-history', 'decimal commas are read and written where the locale writes them', async (dev) => {
    const page = await open(dev.address, phone, false, (made) =>
      made.send('Page.addScriptToEvaluateOnNewDocument', { source: `Object.defineProperty(navigator, 'language', { get: () => 'de-DE' })` }),
    );
    await page.until(`!!document.querySelector('button.me') && !!budget.view.page`, 'the app');
    const id = await idOf(page, FUND);
    await go(page, id);
    await page.until(`!!top_().querySelector('[data-go="holding-buy/"]')`, 'the page');
    const before = (await holdingOf(page, id)).own.moves.length;
    await onPage(page, 'holding-buy/');
    const price = await value(page, 'input[name=price]');
    expect(/^\d+,\d{2,}$/.test(price), `the price is filled in as ${price}`);
    await put(page, 'input[name=units]', '1,5');
    await put(page, 'input[name=price]', '100,50');
    await press(page, 'Add it');
    await gone(page);
    await onPage(page, 'holding-several/');
    await paste(page, '.mv-row:not(.mv-top) input', '03.04.2026;2,25;99,10\n15.04.2026;1;98');
    await sheetSays(page, 'Days were read as day/month/year, so 03.04.2026 is 3 April 2026. Check them.');
    await press(page, 'Add them');
    await gone(page);
    const { moves } = (await holdingOf(page, id)).own;
    expect(moves.length === before + 3, `${moves.length - before} were added`);
    for (const [day, units, of] of [[TODAY, 1.5, 100.5], ['2026-04-03', 2.25, 99.1], ['2026-04-15', 1, 98]]) {
      expect(moves.some((move) => move.day === day && move.units === units * UNIT && move.price === of * 1e6), `${day} ${units} at ${of} is not kept`);
    }
    await finished(page);
  });

  await run('shares-history', 'the button that adds several stays on a small screen and covers nothing', async (dev) => {
    const { page } = await on(dev, FUND, { width: 360, height: 640 });
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    const rows = Array.from({ length: 12 }, (_, i) => `2026-${String(i + 1).padStart(2, '0')}-02\t1\t100`);
    await paste(page, '.mv-row:not(.mv-top) input', rows.join('\n'));
    await summed(page, '12 purchases,');
    await page.settled();
    const reached = await page.run(`(() => {
      const button = byText_('button', 'Add them', ${SHEET});
      const at = button.getBoundingClientRect();
      return button.contains(document.elementFromPoint(at.x + at.width / 2, at.y + at.height / 2)) && at.bottom <= innerHeight;
    })()`);
    expect(reached, 'the button is off the screen, or under something');
    const clear = await page.run(`(() => {
      const body = ${SHEET}.querySelector('.sheet-body');
      body.scrollTop = body.scrollHeight;
      return ${SHEET}.querySelector('.mv-foot').getBoundingClientRect().top - ${SHEET}.querySelector('.mv-sum').getBoundingClientRect().bottom;
    })()`);
    expect(clear >= 0, `scrolled to the end, the button covers ${-clear} pixels of the summary`);
    await finished(page);
  });

  // ---- what is typed

  await run('shares-history', 'what was typed outlives a save that fails and a sheet that is closed', async (dev) => {
    const { page, id } = await on(dev);
    const before = (await holdingOf(page, id)).own.moves.length;
    await page.run(`{ const real = fetch; window.fetch = (url, options) =>
      options?.method === 'POST' && JSON.parse(options.body).dry === false ? Promise.reject(new TypeError('gone')) : real(url, options); }`);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '3');
    await put(page, 'input[name=price]', '99');
    await press(page, 'Add it');
    await sheetSays(page, 'Not saved');
    expect((await value(page, 'input[name=units]')) === '3' && (await value(page, 'input[name=price]')) === '99', 'the failed save lost what was typed');
    await close(page);
    await onPage(page, 'holding-buy/');
    await sheetSays(page, 'This is what you had typed.');
    expect((await value(page, 'input[name=units]')) === '3' && (await value(page, 'input[name=price]')) === '99', 'closing lost what was typed');
    await press(page, 'Start again');
    await page.until(`!${SHEET}?.innerText.includes('This is what you had typed.') && ${field('input[name=units]')}.value === ''`, 'an empty form');
    await close(page);

    await onPage(page, 'holding-several/');
    await sheetSays(page, 'Several you bought');
    await put(page, '[aria-label="How many, row 1"]', '2');
    await press(page, 'Another one');
    await press(page, 'Add them');
    await close(page);
    await onPage(page, 'holding-several/');
    await sheetSays(page, 'This is what you had typed.');
    const units = await rowValues(page, 'How many');
    expect(units.join() === '2,', `the rows hold ${units}`);
    expect((await holdingOf(page, id)).own.moves.length === before, 'something was saved');
    await finished(page);
  });

  // ---- units that were there already

  await run('shares-first-time', 'units already there are shown, dating some leaves the total, and the count is corrected', async (dev) => {
    const { page, id } = await on(dev);
    await shows(page, '42 units with no date');
    const first = await text(page);
    expect(!/You paid|Grown since/.test(first) && !(await page.run(`!!top_().querySelector('input[value=worth]')?.offsetParent`)), first);
    await fits(page);
    await snap(page, 'holding-first-time');
    await onPage(page, 'holding-undated/');
    await sheetSays(page, 'When you bought them');
    await sheetSays(page, '42 units with no date');
    await sheetSays(page, 'Choose the day first.');
    const [day, units] = [await value(page, DAY), await value(page, 'input[name=units]')];
    expect(day === '' && units === '42', `the form opens with the day ${day} and ${units} units`);
    await pickDay(page, DAY, '2026-10-20');
    await put(page, 'input[name=units]', '10');
    await summed(page, 'It is already in your count, so your total stays 42 units.');
    await press(page, 'Add it');
    await gone(page);
    await shows(page, '32 units with no date');
    expect((await holdingOf(page, id)).asset.units === 42 * UNIT, 'the total moved');

    await onPage(page, 'holding-count/');
    await put(page, 'input[name=units]', '45');
    await summed(page, 'Your total goes from 42 units to 45 units.');
    await summed(page, '10 units with a date still held, 35 units with none.');
    await press(page, 'Save');
    await gone(page);
    await shows(page, '35 units with no date');
    const { asset, own } = await holdingOf(page, id);
    expect(asset.units === 45 * UNIT && own.count.units === 45 * UNIT, JSON.stringify(own.count));
    await finished(page);
  });

  await run('shares-first-time', 'the count is offered to be dropped only when purchases cover it on its day', async (dev) => {
    const { page, id } = await on(dev);
    const enter = async (kind, date) => {
      const move = { kind, day: date, units: 42 * UNIT, price: 100_000_000, fee: 0 };
      const [status, said] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [move], skip_known: false, dry: false });
      expect(status === 200, said);
      await page.run('budget.reread().then(() => {})');
    };
    const offer = () => page.run(`top_().querySelector('[data-go="holding-count/"] .flag').textContent`);
    // No unit is left without a date, yet without the count the sale would have nothing to take from.
    await enter('sell', TODAY);
    await shows(page, 'Sold 4 May 2027');
    expect((await offer()) === 'Correct it', `after a later sale the count offers: ${await offer()}`);
    await enter('buy', shift(TODAY, -400));
    await shows(page, `Bought ${await dayWords(page, shift(TODAY, -400))}`);
    expect((await offer()) === 'Drop it', `covered by a purchase, the count offers: ${await offer()}`);
    await finished(page);
  });

  await run('shares-coming', 'history on its way is said so, and a purchase can still be added', async (dev) => {
    const { page, id } = await on(dev);
    await shows(page, 'Its price history comes by itself, usually within a few days.');
    expect(!(await page.run(`!!top_().querySelector('.sh-chart')?.offsetParent`)), 'a chart with no history');
    await snap(page, 'holding-coming');
    const before = (await holdingOf(page, id)).own.moves.length;
    await onPage(page, 'holding-buy/');
    await pickDay(page, DAY, '2026-01-10');
    await sheetSays(page, 'No price is known for that day. Older prices are not here yet.');
    expect((await value(page, 'input[name=price]')) === '', 'a later price is filled in for an earlier day');
    await pickDay(page, DAY, TODAY);
    await sheetSays(page, 'The latest price known is');
    await put(page, 'input[name=units]', '1');
    await press(page, 'Add it');
    await gone(page);
    await shows(page, 'Bought 4 May 2027');
    expect((await holdingOf(page, id)).own.moves.length === before + 1, 'it was not kept');
    await finished(page);
  });

  // ---- states that take something going wrong

  // Answers every read of the path with what change makes of the server's answer, from now on.
  const answering = (page, pattern, change) =>
    page.run(`{ const real = window.fetch; window.fetch = async (url, options) => {
      const answer = await real(url, options);
      if ((options?.method || 'GET') !== 'GET' || !${pattern}.test(String(url))) return answer;
      return new Response(JSON.stringify((${change})(await answer.json())), answer);
    }; }`);
  const HOLDING = String.raw`/^\/api\/assets\/[^/]+$/`;

  await run('shares-history', 'a price far under the rest keeps each figure at its own height and clear of the line', async (dev) => {
    const page = await app(dev, { width: 360, height: 640 });
    const id = await idOf(page, FUND);
    await answering(page, HOLDING, `(a) => {
      const low = Math.min(...a.closes.map(([, price]) => price)) / 2;
      return { ...a, closes: a.closes.map(([day, price], i) => [day, i === a.closes.length - 1 ? low : price]) };
    }`);
    await go(page, id);
    await drawn(page);
    await tap(page, 'button', 'All');
    await page.settled();
    await figuresStand(page, (await holdingOf(page, id)).closes.length);
    await finished(page);
  });

  await run('shares-history', 'the words beside the worth take two lines in a row of one height, and the chart stays put', async (dev) => {
    const page = await app(dev);
    const id = await idOf(page, FUND);
    // Tens of thousands over what was paid, too long for one line.
    await answering(page, HOLDING, `(a) => ({ ...a, own: { ...a.own, line: a.own.line.map(([day, worth, paid]) => [day, worth + 3000000, paid]) } })`);
    for (const width of [390, 360]) {
      await page.send('Emulation.setDeviceMetricsOverride', { width, height: 800, deviceScaleFactor: 1, mobile: true });
      await go(page, id);
      await drawn(page);
      const onPrice = await page.run(`top_().querySelector('.sh-said').offsetHeight`);
      await tap(page, 'label', 'Worth');
      await page.settled();
      const got = await page.run(`(() => {
        const box = top_().querySelector('.sh-chart');
        const said = top_().querySelector('.sh-said');
        const words = said.querySelector('span');
        const measure = () => [box.getBoundingClientRect().top, said.offsetHeight];
        const lines = Math.round(words.offsetHeight / parseFloat(getComputedStyle(words).lineHeight));
        const rest = measure();
        const { left, width } = box.getBoundingClientRect();
        box.dispatchEvent(new PointerEvent('pointermove', { clientX: left + width / 2 }));
        return { lines, rest, pointed: measure() };
      })()`);
      expect(got.lines === 2, `at ${width} the words take ${got.lines} lines`);
      expect(got.rest[0] === got.pointed[0], `at ${width} the chart moves ${got.pointed[0] - got.rest[0]} pixels under the finger`);
      // The figure, what it counts, and two lines of words.
      expect(got.rest[1] <= 77 && got.pointed[1] === got.rest[1], `at ${width} the row is ${got.rest[1]} and then ${got.pointed[1]} pixels tall`);
      expect(onPrice === got.rest[1], `at ${width} the row is ${onPrice} pixels tall on Price and ${got.rest[1]} on Worth`);
      await page.run(`budget.leave(); budget.leave()`);
      await page.until(`!top_().querySelector('.sh-chart')`, 'the page to close');
    }
    await finished(page);
  });

  await run('shares-history', 'a finger dragged along the chart from its end reads it, and beside the chart goes back', async (dev) => {
    const { page } = await on(dev);
    await drawn(page);
    await page.settled();
    const box = await page.run(`(() => {
      const r = top_().querySelector('.sh-chart').getBoundingClientRect();
      return { left: r.left, top: r.top, middle: r.top + r.height / 2 };
    })()`);
    await touchDrag(page, box.left + 6, box.middle, 260, 0);
    await pause(1500);
    expect(await page.run(`!!top_().querySelector('.sh-chart')`), 'the drag along the chart left the page');
    // Beside the chart the screen's edge still takes it, and so does the start of a row below.
    for (const [x, y] of [[2, box.middle], [box.left + 6, box.top - 20]]) {
      await touchDrag(page, x, y, 260, 0);
      await page.until(`!top_().querySelector('.sh-chart')`, `a drag from ${x},${y} to go back`);
      await page.run(`budget.push('asset', ${quoted(await idOf(page, FUND))})`);
      await drawn(page);
      await page.settled();
    }
    await finished(page);
  });

  await run('shares-history', 'a page that fails to load says so and loads on trying again', async (dev) => {
    const page = await app(dev);
    const id = await idOf(page, FUND);
    await page.run(`{ const real = window.fetch; window.down = true; window.fetch = (url, options) =>
      window.down && ${HOLDING}.test(String(url))
        ? Promise.resolve(new Response('{"code":"internal","field":""}', { status: 500 }))
        : real(url, options); }`);
    await go(page, id);
    await shows(page, 'This didn’t load');
    await shows(page, 'Worth');
    await snap(page, 'holding-load-failed');
    // What was bought and sold is unknown here, and goes with the holding all the same.
    await tap(page, 'button', 'Remove it');
    await page.until(`!!byText_('button', 'Keep it', document)`, 'the question');
    const asked = await page.run('document.body.innerText');
    expect(asked.includes('Its purchases and sales go too.'), 'the question leaves out that purchases and sales go');
    await page.run(`byText_('button', 'Keep it', document).click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the question to close');
    await page.run('window.down = false');
    await tap(page, 'button', 'Try again');
    await drawn(page);
    expect(!(await text(page)).includes('This didn’t load'), 'the failure stays beside the page');
    await finished(page);
  });

  await run('shares-history', 'a holding removed elsewhere keeps what is typed and then says it is gone', async (dev) => {
    // At a computer's size, where the card stands in a column of its own.
    const { page, id } = await on(dev, FUND, computer);
    await onPage(page, 'holding-buy/');
    await put(page, 'input[name=units]', '3');
    await summed(page, 'You paid');
    const [status] = await ask(page, 'DELETE', `/api/assets/${id}`);
    expect(status === 204, `removing answered ${status}`);
    await press(page, 'Add it');
    await sheetSays(page, 'That is no longer here');
    expect((await value(page, 'input[name=units]')) === '3', 'what was typed is gone');
    await close(page);
    await page.run('budget.reread().then(() => {})');
    await shows(page, 'This is no longer here');
    expect(!(await page.run(`!!top_().querySelector('.deck-card').offsetParent`)), 'an empty card stays over it');
    await snap(page, 'holding-gone');
    const room = await page.run(`(() => {
      const screen = top_().getBoundingClientRect();
      const body = top_().querySelector('.deck-body').getBoundingClientRect();
      return { left: body.left - screen.left, share: body.width / screen.width };
    })()`);
    expect(room.left < 100 && room.share > 0.75, `an empty column is left: ${JSON.stringify(room)}`);
    const left = await text(page);
    expect(!left.includes('Bought') && !left.includes('€'), left);
    await finished(page, ['404']);
  });

  await run('shares-history', 'a holding with every unit sold says so and keeps its moves', async (dev) => {
    const { page, id } = await on(dev, BOND);
    const all = { kind: 'sell', day: TODAY, units: (await holdingOf(page, id)).asset.units, price: 100_000_000, fee: 0 };
    const [status, said] = await ask(page, 'POST', `/api/assets/${id}/moves`, { moves: [all], skip_known: false, dry: false });
    expect(status === 200, said);
    await page.run('budget.reread().then(() => {})');
    await shows(page, 'You hold none of it now.');
    await page.settled();
    await snap(page, 'holding-all-sold');
    await fits(page);
    const now = await text(page);
    expect(now.includes('All sold since') && now.includes('made on sales') && !/You paid|with no date/.test(now), now);
    expect(!printsMissing.test(now), now);
    await finished(page);
  });

  await run('shares-history', 'a jump in the price and an old price are both said, with their day', async (dev) => {
    const page = await app(dev);
    const id = await idOf(page, FUND);
    await answering(page, HOLDING, `(a) => ({ ...a, jumps: ['2027-03-05'] })`);
    await answering(page, String.raw`/^\/api\/accounts$/`, `(a) => ({ ...a, assets: a.assets.map((one) => (one.id === ${quoted(id)} ? { ...one, old: true, price_day: '2027-03-12' } : one)) })`);
    await go(page, id);
    await drawn(page);
    await shows(page, 'The price moved by more than 40% on 5 Mar, which may be a split.');
    await shows(page, 'That price is old');
    const card = await page.run(`top_().querySelector('.deck-fig p:not(.what)').innerText`);
    expect(card.includes('12 Mar') && card.includes('That price is old'), card);
    await page.settled();
    await snap(page, 'holding-jump-old');
    await fits(page);
    await finished(page);
  });

  await run('shares-history', 'a fund with no whole year of prices shows its months, with nothing to switch', async (dev) => {
    const page = await app(dev);
    const id = await idOf(page, FUND);
    await answering(page, HOLDING, `(a) => ({ ...a, years: [] })`);
    await go(page, id);
    await drawn(page);
    await shows(page, 'May 2027 so far');
    expect(!(await page.run(`!!top_().querySelector('input[value=year]')?.offsetParent`)), 'there is a switch to an empty list');
    await finished(page);
  });

  await run('shares-history', 'figures too large to add up show as no figure, never as zero or null', async (dev) => {
    const page = await app(dev);
    const id = await idOf(page, FUND);
    await answering(
      page,
      HOLDING,
      `(a) => ({
        ...a,
        asset: { ...a.asset, worth: null, why: 'too-large', problem: 'too-large' },
        years: a.years.map(({ money, ...one }) => one),
        own: {
          ...a.own, paid: null, worth: null, grown: null, growth: null, undated_worth: null, made: null, line: [],
          moves: a.own.moves.map((m) => ({ ...m, paid: null, worth: null, grown: null, growth: null, yearly: null, made: null, made_on: 0 })),
        },
      })`,
    );
    await answering(page, String.raw`/^\/api\/accounts$/`, `(a) => ({ ...a, assets: a.assets.map((one) => (one.id === ${quoted(id)} ? { ...one, worth: null, why: 'too-large' } : one)) })`);
    await go(page, id);
    await drawn(page);
    await shows(page, 'It’s too large to add to the total.');
    await page.settled();
    await snap(page, 'holding-too-large');
    await fits(page);
    const now = await text(page);
    expect(now.includes('No figure') && !/You paid|Grown since|made on sales/.test(now), now);
    // It still says what it comes to by itself: the units at their price.
    const figure = await page.run(`top_().querySelector('.deck-fig .fig').innerText`);
    expect(figure === '€9,556.06', `the figure reads ${figure}`);
    expect(!printsMissing.test(now) && !zeroMoney.test(now), now);
    await page.run(`top_().querySelector('.sh-list [data-go^="holding-move/"]').click()`);
    await sheetSays(page, 'Not known');
    const sheet = await page.run(`${SHEET}.innerText`);
    expect(!printsMissing.test(sheet) && !zeroMoney.test(sheet), sheet);
    await snap(page, 'holding-too-large-move');
    await finished(page);
  });

  // ---- the chart with what is hard to draw

  await charts('marks stand on the line at their own day, and the points are evenly spaced', async (dev) => {
    for (const name of ['Cedar Split Fund', 'Juniper Index', 'Alder Trust', 'Hazel Fund']) {
      const page = await chartPage(dev, name);
      for (const words of ['1M', '6M', '1Y', '3Y', 'All']) {
        await range(page, words);
        const chart = await chartOf(page);
        marksOnLine(chart);
        if (words === '1M') continue;
        // The last step is the part of a week or a month there is so far.
        const steps = chart.pieces.flatMap((piece) => piece.slice(1, -1).map(([x], i) => x - piece[i][0])).sort((a, b) => a - b);
        const usual = steps[steps.length >> 1];
        // Beside a break both closes stay, which are a day or two apart.
        const uneven = steps.filter((step) => step > usual * 1.25 || step < usual * 0.75);
        expect(uneven.length <= 2 * (chart.pieces.length - 1), `${name} at ${words} steps by ${steps.map(Math.round)}`);
      }
      await finished(page);
    }
  });

  await charts('the line stops at a split and at a stretch with no prices', async (dev) => {
    for (const [name, days] of [['Cedar Split Fund', 7], ['Juniper Index', 7]]) {
      const page = await chartPage(dev, name);
      for (const words of ['1Y', 'All']) {
        await range(page, words);
        const { pieces } = await chartOf(page);
        expect(pieces.length === 2, `${name} at ${words} is in ${pieces.length} pieces`);
        // Nothing is drawn over what is between them: no stroke longer than the usual step, nor one as tall as a split.
        const wide = pieces[0].at(-1)[0] - pieces[0].at(-2)[0];
        const tall = await page.run(`top_().querySelector('.sh-plot').clientHeight`);
        const bad = pieces.flatMap((piece) => piece.slice(1).filter(([x, y], i) => x - piece[i][0] > wide * 2.5 || Math.abs(y - piece[i][1]) > tall * 0.4));
        expect(!bad.length && pieces[1][0][0] > pieces[0].at(-1)[0], `${name} at ${words} crosses its break`);
      }
      await finished(page);
    }
  });

  await charts('a split is named under the chart, and no percentage or gain is worked out across it', async (dev) => {
    const page = await chartPage(dev, 'Cedar Split Fund');
    await shows(page, 'The price moved by more than 40% on 14 Oct 2026, which may be a split.');
    for (const mode of ['Price', 'Worth']) {
      await tap(page, 'label', mode);
      await drawn(page);
      const words = await said(page);
      expect(words.includes('Moved over 40% on 14 Oct 2026') && !/%|paid/.test(words.replace('over 40%', '')), words);
    }
    const foot = await page.run(`top_().querySelector('.deck-foot').innerText`);
    expect(foot.includes('You paid') && !/Grown|%/.test(foot), foot);
    for (const name of ['Last 12 months', '2026']) {
      const row = await page.run(`byText_('.tr-top li', ${quoted(name)}, top_()).innerText`);
      expect(row.includes('No figure') && !/[%€]/.test(row), `the row of ${name} reads ${row}`);
    }
    // Before the split the gain still holds.
    await pressKey(page, 'Tab');
    await page.run(`top_().querySelector('.sh-chart').focus()`);
    await pressKey(page, 'Home');
    expect(/[+−]⁠?€/.test(await said(page)), `the first day reads ${await said(page)}`);
    await pressKey(page, 'End');
    expect(!/[+−]⁠?€/.test(await said(page)), `the last day reads ${await said(page)}`);
    await finished(page);
  });

  await charts('what is typed beyond a split shows no gain and says why a sale has none', async (dev) => {
    const page = await chartPage(dev, 'Cedar Split Fund');
    await onPage(page, 'holding-buy/');
    await pickDay(page, DAY, '2026-05-04');
    await put(page, 'input[name=units]', '1');
    await summed(page, 'Worth €130.00');
    const bought = await page.run(`${SHEET}.querySelector('.mv-sum').innerText`);
    expect(!/[+−]⁠?€|%|null/.test(bought), bought);
    await close(page);
    await onPage(page, 'holding-sell/');
    await put(page, 'input[name=units]', '1');
    await summed(page, 'the price changed scale since those units were bought');
    await close(page);
    await onPage(page, 'holding-several/');
    await paste(page, '.mv-row:not(.mv-top) input', '04/05/2026\t1\t1200');
    await summed(page, 'Worth €130.00');
    const several = await page.run(`${SHEET}.querySelector('.mv-sum').innerText`);
    expect(!several.includes('€0') && !/[+−]⁠?€/.test(several), several);
    await finished(page);
  });

  await charts('a purchase after the last close stands at its own day, and the piggy leaves it in sight', async (dev) => {
    const page = await chartPage(dev, 'Alder Trust');
    for (const words of ['1M', '1Y']) {
      await range(page, words);
      const { pieces, marks } = await chartOf(page);
      const [x, y] = pieces.at(-1).at(-1);
      const late = marks.reduce((far, mark) => (mark[0] > far[0] ? mark : far));
      expect(late[0] > x && Math.abs(late[1] - y) <= 1, `the mark stands at ${late}, the line ends at ${[x, y]}`);
      const level = await page.run(`top_().querySelector('.sh-plot path.level')?.getAttribute('d') || ''`);
      const ends = level.match(/^M([\d.]+) ([\d.]+)H([\d.]+)$/)?.slice(1).map(Number);
      expect(ends && [x, y, late[0]].every((n, i) => Math.abs(ends[i] - n) < 0.2), `from ${[x, y]} to the mark at ${late[0]} is drawn '${level}'`);
      const axis = await page.run(`[...top_().querySelectorAll('.sh-axis span')].map((s) => s.textContent)`);
      expect(/10 Feb|Feb 2027/.test(axis[1]), `the axis ends at ${axis[1]}`);
    }
    await range(page, '1M');
    const { marks } = await chartOf(page);
    // The piggy rests at what the chart gives it as the end of its line, and is some 60 pixels wide.
    const rests = await page.run('budget.stack.at(-1).chart.end');
    const late = Math.max(...marks.map(([x]) => x));
    expect(late - rests >= 30, `the piggy rests at ${rests}, over the purchase at ${late}`);
    await finished(page);
  });

  await charts('two purchases after the last close are both joined to the line', async (dev) => {
    const page = await app(dev);
    // The closes end a few days short, and a second purchase is made between there and the newest.
    await answering(page, HOLDING, `(a) => {
      const closes = a.closes.slice(0, -5);
      const day = new Date(Date.parse(closes.at(-1)[0]) + 864e5).toISOString().slice(0, 10);
      const [newest, ...older] = a.own.moves;
      return { ...a, closes, own: { ...a.own, moves: [newest, { ...newest, id: 'between', day }, ...older] } };
    }`);
    await go(page, await idOf(page, 'Alder Trust'));
    await drawn(page);
    const { marks } = await chartOf(page);
    const to = await page.run(`Number(top_().querySelector('.sh-plot path.level').getAttribute('d').split('H')[1])`);
    const last = Math.max(...marks.map(([x]) => x));
    expect(Math.abs(to - last) < 0.2, `the level stroke ends at ${to}, the last mark is at ${last}`);
    await finished(page);
  });

  await charts('the piggy rests clear of every figure of the grid and of the prices at the end of the line', async (dev) => {
    const hidden = [];
    for (const size of [phone, { width: 320, height: phone.height }]) {
      const page = await app(dev, size);
      // Standing still, it is at once where it belongs.
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const shares = (await asJson(page, '/api/accounts')).assets.filter((asset) => asset.kind === 'shares');
      for (const { id, name } of shares) {
        await go(page, id);
        await page.until(`!!top_().querySelector('[data-go="holding-several/"]') && heading_() === ${quoted(name)}`, name);
        const offered = await page.run(`[...top_().querySelectorAll('.sh-range button')].filter((b) => b.offsetParent).map((b) => b.innerText)`);
        for (const words of offered) {
          await range(page, words);
          const at = `top_().querySelector('.sh-plot .pet')`;
          await page.until(`!!${at} && Math.abs(budget.piggy.pet.x - budget.stack.at(-1).chart.end) < 1`, `the piggy on ${name}`);
          await pause(150);
          const got = await page.run(`(() => {
            const plot = top_().querySelector('.sh-plot');
            const pig = ${at}.shadowRoot.querySelector('[data-p=root]').getBoundingClientRect();
            const under = (x, y, slack) => x > pig.left + slack && x < pig.right - slack && y > pig.top + slack && y < pig.bottom - slack;
            const figures = [...plot.querySelectorAll('.grid text')].filter((text) => {
              const box = text.getBoundingClientRect();
              return box.left < pig.right - 2 && box.right > pig.left + 2 && box.top < pig.bottom - 2 && box.bottom > pig.top + 2;
            }).map((text) => text.textContent);
            const line = plot.querySelector('path.line');
            const to = line.getScreenCTM();
            const length = line.getTotalLength();
            // Its feet stand on the line and hide a little of it.
            const prices = Array.from({ length: 801 }, (_, i) => line.getPointAtLength((length * i) / 800).matrixTransform(to))
              .filter((point) => under(point.x, point.y + 8, 4)).length;
            const marks = [...plot.querySelectorAll('circle.bought, circle.sold')].filter((dot) => {
              const box = dot.getBoundingClientRect();
              return box.left < pig.right - 2 && box.right > pig.left + 2 && box.top < pig.bottom - 2 && box.bottom > pig.top + 2;
            }).length;
            return { figures, prices, marks };
          })()`);
          if (got.figures.length || got.prices || got.marks) hidden.push(`${name} ${words} at ${size.width}: ${got.figures}, ${got.prices} places of the line and ${got.marks} marks`);
        }
        await page.run(`budget.pop(); budget.pop()`);
        await page.until(`!budget.stack.length`, 'home');
      }
      await finished(page);
    }
    expect(!hidden.length, `under the piggy:\n${hidden.join('\n')}`);
  });

  await charts('a year on the chart is the year of the list, and begins where it does', async (dev) => {
    const page = await app(dev);
    // A figure the closes on the page would not give, so that it can only be the server's.
    await answering(page, HOLDING, `(a) => ({ ...a, years: a.years.map((one) => (one.key === 'last-12' ? { ...one, change: 1230 } : one)) })`);
    // Bought from before the year began, so that the line of worth can begin there too.
    const id = await idOf(page, 'Harbour World ETF');
    await go(page, id);
    await drawn(page);
    const year = (await holdingOf(page, id)).years.find((one) => one.key === 'last-12');
    const listed = await page.run(`byText_('.tr-top li', 'Last 12 months', top_()).innerText`);
    expect((await said(page)).includes('+12.3% in a year') && listed.includes('+12.3%'), `${await said(page)} beside ${listed}`);
    await page.run(`top_().querySelector('.sh-chart').focus()`);
    for (const mode of ['Price', 'Worth']) {
      await tap(page, 'label', mode);
      await drawn(page);
      await page.run(`top_().querySelector('.sh-chart').focus()`);
      await pressKey(page, 'Home');
      expect((await said(page)).includes(await dayWords(page, year.from)), `${mode} begins: ${await said(page)}, not at ${year.from}`);
    }
    await finished(page);
  });

  await charts('what was paid stays level and steps on the day of a trade', async (dev) => {
    const page = await chartPage(dev, 'Hazel Fund');
    const id = await idOf(page, 'Hazel Fund');
    await tap(page, 'label', 'Worth');
    await range(page, 'All');
    const { paid } = await chartOf(page);
    expect(/^M[\d.]+ [\d.]+(H[\d.]+V[\d.]+)*H[\d.]+$/.test(paid), `what was paid is drawn as ${paid}`);
    const { steps, line } = (await holdingOf(page, id)).own;
    const at = [...paid.matchAll(/H([\d.]+)V/g)].map(([, x]) => Number(x));
    const [from, to] = [line[0][0], line.at(-1)[0]];
    const [left, right] = await page.run(`(() => {
      const xs = top_().querySelector('.sh-plot path.line').getAttribute('d').match(/[ML][\\d.]+/g).map((a) => Number(a.slice(1)));
      return [xs[0], xs.at(-1)];
    })()`);
    const due = steps.filter(([day]) => day > from).map(([day]) => left + (DAYS(from, day) / DAYS(from, to)) * (right - left));
    expect(at.length === due.length && at.every((x, i) => Math.abs(x - due[i]) < 1.5), `it steps at ${at}, the trades are at ${due.map(Math.round)}`);
    await finished(page);
  });

  await charts('each figure stands at its price and clear of the line, and a price typed too high moves nothing', async (dev) => {
    const page = await chartPage(dev, 'Hazel Fund');
    const id = await idOf(page, 'Hazel Fund');
    const { closes } = await holdingOf(page, id);
    await range(page, 'All');
    await figuresStand(page, closes.length);
    const { pieces } = await chartOf(page);
    const ys = pieces.flat().map(([, y]) => y);
    const tall = await page.run(`top_().querySelector('.sh-plot').clientHeight`);
    expect(Math.max(...ys) - Math.min(...ys) > tall / 2, `the line is flattened into ${Math.max(...ys) - Math.min(...ys)} pixels`);
    await finished(page);
  });

  await charts('a finger reads the value and the day, and at a mark what was bought', async (dev) => {
    const page = await chartPage(dev, 'Juniper Index');
    const chart = await chartOf(page);
    const [x, y] = chart.marks.reduce((far, mark) => (mark[0] > far[0] ? mark : far));
    await page.run(`(() => {
      const box = top_().querySelector('.sh-chart');
      const { left, top } = top_().querySelector('.sh-plot').getBoundingClientRect();
      box.dispatchEvent(new PointerEvent('pointermove', { pointerType: 'mouse', clientX: left + ${x}, clientY: top + ${y} }));
    })()`);
    const words = await said(page);
    expect(/Bought 6 units/.test(words) && words.includes('5 Jan 2027') && words.includes('€'), words);
    await finished(page);
  });

  await charts('a purchase with no close of its own day is read with the day of the close it shows', async (dev) => {
    const page = await app(dev);
    // No close from a week before the latest purchase up to its day.
    await answering(page, HOLDING, `(a) => ({ ...a, closes: a.closes.filter(([day]) => day <= '2026-12-29' || day > '2027-01-05') })`);
    const id = await idOf(page, 'Juniper Index');
    await go(page, id);
    await drawn(page);
    const [day, price] = (await holdingOf(page, id)).closes.findLast(([day]) => day <= '2026-12-29');
    const chart = await chartOf(page);
    const [x, y] = chart.marks.reduce((far, mark) => (mark[0] > far[0] ? mark : far));
    await page.run(`(() => {
      const box = top_().querySelector('.sh-chart');
      const { left, top } = top_().querySelector('.sh-plot').getBoundingClientRect();
      box.dispatchEvent(new PointerEvent('pointermove', { pointerType: 'mouse', clientX: left + ${x}, clientY: top + ${y} }));
    })()`);
    const words = await said(page);
    const want = [await priceWords(page, price), await dayWords(page, day)];
    expect(/Bought 6 units/.test(words) && want.every((part) => words.includes(part)), `it reads ${words}, not ${want.join(' on ')}`);
    await finished(page);
  });

  await charts('one price is too few to draw, and a price typed by hand has its day and a field', async (dev) => {
    const page = await chartPage(dev, 'Rowan Newco');
    await shows(page, 'Not enough prices to draw yet');
    expect(!(await page.run(`!!top_().querySelector('.sh-chart').offsetParent`)), 'an empty chart is drawn');
    await finished(page);
    const typed = await chartPage(dev, 'Samplecoin');
    await shows(typed, '€61,200.00, set on 15 January');
    const state = await typed.run(`[!!top_().querySelector('.sh-chart')?.offsetParent, !!top_().querySelector('input[name=price]')?.offsetParent]`);
    expect(!state[0] && state[1], `chart ${state[0]}, a field to change it ${state[1]}`);
    await finished(typed);
  });

  await charts(
    'someone it is shared with sees the break and nothing bought',
    async (dev) => {
      const page = await app(dev);
      await go(page, await idOf(page, 'Cedar Split Fund'));
      await drawn(page);
      await shows(page, 'The price moved by more than 40% on 14 Oct 2026');
      const chart = await chartOf(page);
      expect(chart.pieces.length === 2 && !chart.marks.length && !chart.paid, `${chart.pieces.length} pieces, ${chart.marks.length} marks, ${chart.paid}`);
      expect(!/\b(bought|sold|paid)\b/i.test(await text(page)), await text(page));
      await finished(page);
    },
    'sam',
  );

  await charts('a range that begins where there are no prices says since when the line does', async (dev) => {
    const page = await app(dev);
    await answering(page, HOLDING, `(a) => ({ ...a, closes: a.closes.filter(([day]) => day < '2026-10-15' || day > '2027-01-20') })`);
    await go(page, await idOf(page, 'Harbour World ETF'));
    await drawn(page);
    for (const words of ['1M', '6M']) {
      await range(page, words);
      const read = await said(page);
      if (words === '1M') expect(read.includes('since 14 Oct 2026') && !read.includes('in a month'), read);
      // Six months back there are prices, so the range is named.
      else expect(read.includes('in six months'), read);
    }
    await finished(page);
  });

  await charts('the spoken summary of worth names the highest and lowest worth, not what was paid', async (dev) => {
    const page = await chartPage(dev, 'Hazel Fund');
    const { line } = (await holdingOf(page, await idOf(page, 'Hazel Fund'))).own;
    await tap(page, 'label', 'Worth');
    await range(page, 'All');
    const spoken = await page.run(`top_().querySelector('p.sr').textContent`);
    const [, high, low] = spoken.match(/Highest (\S+), lowest (\S+\.\d\d)\./);
    const worths = line.map(([, worth]) => worth);
    expect(high === (await moneyWords(page, Math.max(...worths))) && low === (await moneyWords(page, Math.min(...worths))), spoken);
    await finished(page);
  });

  await charts('an investment that goes while its chart is being read leaves no error', async (dev) => {
    const { page, id } = await on(dev, 'Juniper Index');
    await drawn(page);
    await page.run(`top_().querySelector('.sh-chart').focus()`);
    await pressKey(page, 'End');
    const [status] = await ask(page, 'DELETE', `/api/assets/${id}`);
    expect(status === 204, `removing answered ${status}`);
    await page.run('budget.reread().then(() => {})');
    await shows(page, 'This is no longer here');
    await page.run(`(() => {
      const box = top_().querySelector('.sh-chart');
      box?.dispatchEvent(new PointerEvent('pointerleave'));
      box?.blur();
    })()`);
    await finished(page, ['404']);
  });
}
