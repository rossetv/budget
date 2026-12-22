// The sheets of the insights page, opened straight from their entry points: their bars, empty states and figures.
// run.mjs calls this with what it shares between its checks.
export default async function insightsSheets(shared) {
  const { everyLook, withState, check, open, finished, fits, expect, pause, quoted, fromMenu, snap, toastText, phone } = shared;
  const sheetOpen = (page, what) => page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel')`, what);
  const sheetText = (page) => page.run(`document.querySelector('#sheet .panel').textContent`);
  const sheetShut = async (page) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  };
  const ready = async (page) => {
    await page.settled();
    await page.until(`!!window.budget?.insightsSheets && !!kit.api`, 'the sheets');
  };

  // The strip of a category: the week that holds today is blue and tall enough to see, a week not reached is a short
  // bar, and there is one bar for each week of the data.
  for (const range of ['week', 'month']) {
    await everyLook(`insights-sheets category sheet strip marks the current ${range} and shows every week`, 'insights', '', async (dev, size, dark) => {
      const page = await open(dev.address, size, dark);
      await ready(page);
      const id = await page.run(`kit.api('GET', '/api/insights/categories?range=${range}').then((d) => d.categories[0].id)`);
      const weeks = await page.run(`kit.api('GET', '/api/insights/purchases?range=${range}&category=' + ${quoted(String(id))}).then((d) => d.weeks.length)`);
      await page.run(`budget.insightsSheets.purchases({ range: '${range}', category: ${quoted(String(id))} })`);
      await sheetOpen(page, 'the purchases of a category');
      await pause(1200);
      const strip = await page.run(`(() => {
        const bars = [...document.querySelectorAll('#sheet .sx-strip span')];
        const box = (e) => e.getBoundingClientRect();
        return {
          count: bars.filter((b) => box(b).width > 0 && box(b).height > 0).length,
          now: bars.filter((b) => b.classList.contains('sx-now') && box(b).width > 2 && box(b).height > 2).length,
          gaps: bars.filter((b) => b.classList.contains('sx-gap')).map((b) => box(b).height),
        };
      })()`);
      expect(strip.count === weeks, `${strip.count} bars show for ${weeks} weeks`);
      expect(strip.now === 1, `${strip.now} blue bars show for the current ${range}`);
      expect(strip.gaps.every((hgt) => hgt < 12), `a week with no figure is ${Math.max(...strip.gaps)} pixels tall`);
      await finished(page);
    });
  }

  await everyLook('insights-sheets category list shows Nothing spent when nothing was', 'monday', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    await page.run(`budget.insightsSheets.categories('week')`);
    await sheetOpen(page, 'the categories');
    const text = await sheetText(page);
    expect(text.includes('Nothing spent') || text.includes('% of spending'), `the categories say neither what was spent nor that nothing was: ${text}`);
    if (!text.includes('% of spending')) expect(!text.includes('Total'), 'an empty list still has its column labels');
    await sheetShut(page);
    await finished(page);
  });

  await everyLook('insights-sheets recap has no streak line without a budget', 'no-budget', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => budget.insightsSheets.recap(d))`);
    await sheetOpen(page, 'the recap');
    const text = await sheetText(page);
    expect(!/\b0 weeks|weeks? in a row/.test(text), `the recap talks of a streak without a budget: ${text}`);
    await sheetShut(page);
    await finished(page);
  });

  await everyLook('insights-sheets show translated amounts in whole units', 'tenge', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    const tildes = [];
    const cents = /~\s*[^\d\s]*\s*\d[\d,]*\.\d/;
    for (const call of [`categories('week')`, `places('month')`, `purchases({ range: 'week', category: 0 })`]) {
      await page.run(`budget.insightsSheets.${call}`);
      await sheetOpen(page, call);
      await pause(500);
      const text = await sheetText(page);
      tildes.push(...(text.match(/~/g) || []));
      expect(!cents.test(text), `${call} shows cents on a translated amount: ${text}`);
      await sheetShut(page);
    }
    expect(tildes.length > 0, 'no sheet shows a translated amount');
    await finished(page);
  });

  // ---- the purchases in the lists

  async function intoTrends(dev, size = phone, dark = false) {
    const page = await open(dev.address, size, dark);
    await fromMenu(page, 'Trends', 'Trends');
    await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('button.ip-row')`, 'the figures');
    await ready(page);
    return page;
  }
  // Each of these changes what is stored, or holds requests back, so each has a program of its own.
  const inTrends = (name, work) =>
    withState('insights', '', (dev) =>
      check(`insights-sheets ${name}`, async () => {
        const page = await intoTrends(dev);
        await work(page);
        await finished(page, ['404 (Not Found)']);
      }),
    );

  const rowOn = (go) => `top_().querySelector('[data-go="${go}"]')`;
  const firstRow = (page, kind) => page.run(`top_().querySelector('[data-go^="trends-${kind}/"]').dataset.go`);
  async function openList(page, go) {
    await page.run(`(() => { const row = ${rowOn(go)}; row.focus(); row.click(); })()`);
    await page.until(`!!document.querySelector('#sheet .sx-buy')`, `the list of ${go}`);
  }
  const PURCHASE = `!!document.querySelector('#sheet #exclude-switch')`;
  const tapPurchase = async (page, i = 0) => {
    await page.run(`document.querySelectorAll('#sheet .sx-buy')[${i}].click()`);
    await page.until(PURCHASE, 'the purchase');
  };
  const focusedOn = (page) => page.run(`document.activeElement.dataset.go || document.activeElement.tagName`);
  // The ids of the purchases behind a row of the page, in the order the list has them.
  const idsBehind = (page, go) => {
    const [kind, key] = go.slice('trends-'.length).split('/');
    const query = kind === 'day' ? `day?date=${key}` : `purchases?range=week&${kind}=${key}`;
    return page.run(`kit.api('GET', '/api/insights/${query}').then((d) => (d.days || [d]).flatMap((g) => g.purchases.map((p) => p.id)))`);
  };

  // Holds back each request for one purchase; release(i) lets the i-th one asked for go on.
  async function holdPurchases(page) {
    const held = [];
    await page.send('Fetch.enable', { patterns: [{ urlPattern: '*/api/purchases/*', requestStage: 'Request' }] });
    page.browser.listeners.add((m) => {
      if (m.sessionId === page.sessionId && m.method === 'Fetch.requestPaused') held.push(m.params.requestId);
    });
    return async (asked, ...release) => {
      await page.until(() => held.length >= asked, `${asked} requests for a purchase`);
      for (const i of release) {
        await page.send('Fetch.continueRequest', { requestId: held[i] });
        await pause(300);
      }
    };
  }

  await everyLook('insights-sheets a purchase in a category, a place and a day list opens its sheet', 'insights', '', async (dev, size, dark) => {
    const page = await intoTrends(dev, size, dark);
    const day = await page.run(`[...top_().querySelectorAll('button.ip-bar')].find((b) => !/, 0\\.00$/.test(b.getAttribute('aria-label'))).dataset.go`);
    for (const go of [await firstRow(page, 'category'), await firstRow(page, 'place'), day]) {
      await openList(page, go);
      const rows = await page.run(`[...document.querySelectorAll('#sheet .sx-buy')].map((r) => [r.tagName, r.getBoundingClientRect().height])`);
      expect(rows.every(([tag, height]) => tag === 'BUTTON' && height >= 44), `the purchases of ${go} are ${quoted(rows)}`);
      await fits(page);
      await snap(page, `list-${go.split(/[-/]/)[1]}`);
      const name = await page.run(`document.querySelector('#sheet .sx-buy b').textContent`);
      await tapPurchase(page);
      expect((await page.run(`document.getElementById('sheet-title').textContent`)) === name, `another purchase than ${name} opened from ${go}`);
      await snap(page, `purchase-${go.split(/[-/]/)[1]}`);
      await sheetShut(page);
      expect((await focusedOn(page)) === go, `after ${go} the focus is on ${await focusedOn(page)}`);
    }
    await finished(page);
  });

  await inTrends('a category changed from a list shows in Trends, and the focus is back on its row', async (page) => {
    const go = await firstRow(page, 'category');
    const figure = () => page.run(`${rowOn(go)}?.querySelector('.ip-amt').textContent`);
    const before = await figure();
    await openList(page, go);
    await tapPurchase(page);
    await page.run(`document.querySelector('#sheet .catbtn').click()`);
    await page.run(`document.querySelector('#sheet .catlist input:not(:checked)').click()`);
    await page.until(`${rowOn(go)}?.querySelector('.ip-amt').textContent !== ${quoted(before)}`, 'the category to shrink');
    await page.settled();
    await sheetShut(page);
    expect((await focusedOn(page)) === go, `the focus is on ${await focusedOn(page)}`);
  });

  await inTrends('a category added, renamed and deleted in a list’s purchase shows in Trends, filtered to it or not', async (page) => {
    const go = await firstRow(page, 'category');
    const id = go.split('/')[1];
    const chip = (of) => `top_().querySelector('[data-go="trends-chip/${of}"]')`;
    const chips = () => page.run(`[...top_().querySelectorAll('.chips .chip')].map((c) => c.textContent)`);
    const pickerOfFirst = async () => {
      await openList(page, go);
      await tapPurchase(page);
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await page.until(`!!document.querySelector('#sheet .catlist label:has(:checked)')`, 'the categories');
    };
    const press = (selector) => page.run(`document.querySelector('#sheet ${selector}').click()`);

    await page.run(`${chip(id)}.click()`);
    await page.until(`${chip(id)}.getAttribute('aria-pressed') === 'true' && !top_().querySelector('.tr-chart[aria-busy]')`, 'the chart of one category');
    // As when the category has nothing spent in the chart's weeks, so that no answer names it.
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = async (url, options) => {
        const answer = await send(url, options);
        if (!String(url).startsWith('/api/trends') || !answer.ok) return answer;
        const body = await answer.json();
        body.categories = body.categories.filter((c) => c.id !== ${id});
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
      };
    })()`);

    await pickerOfFirst();
    await press('.catlist label:has(:checked) .catword');
    await page.run(`(() => {
      const field = document.querySelector('#sheet .catrename');
      field.value = 'Renamed';
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    })()`);
    await page.until(`${rowOn(go)}?.textContent.includes('Renamed') && ${chip(id)}?.textContent === 'Renamed'`, 'the new name on the row and the chip');
    await sheetShut(page);
    expect((await focusedOn(page)) === go, `after the rename the focus is on ${await focusedOn(page)}`);

    await pickerOfFirst();
    await press('.catlist label:has(:checked) .catpic');
    await press('.catdel');
    await page.until(`document.querySelector('#sheet .catsure')?.hidden === false`, 'the question');
    await press('.catgone');
    await page.until(`!${rowOn(go)} && ${chip(0)}.getAttribute('aria-pressed') === 'true'`, 'the row to go and the chart to show all spending');
    await page.settled();
    await sheetShut(page);
    expect(await page.run(`!!document.activeElement.closest('.ip-where') && document.activeElement.tagName === 'BUTTON'`), `after the delete the focus is on ${await focusedOn(page)}`);

    const next = await firstRow(page, 'category');
    await openList(page, next);
    await tapPurchase(page);
    await press('.catbtn');
    await page.run(`(() => {
      const search = document.querySelector('#sheet .catpick .search');
      search.value = 'Added';
      search.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
    await press('.catadd');
    await press('.catsave');
    await page.until(`[...top_().querySelectorAll('.chips .chip')].some((c) => c.textContent === 'Added')`, 'the new category on the page');
    await page.settled();
    await sheetShut(page);
    expect(await page.run(`document.activeElement.tagName === 'BUTTON' && !!document.activeElement.offsetParent`), `after the add the focus is on ${await focusedOn(page)}, with chips ${quoted(await chips())}`);
  });

  await inTrends('the focus goes to a button near a row that an edit removed', async (page) => {
    const go = await page.run(`[...top_().querySelectorAll('[data-go^="trends-category/"]')].at(-1).dataset.go`);
    await openList(page, go);
    const [, ...others] = await idsBehind(page, go);
    for (const id of others) await page.run(`kit.api('PUT', '/api/purchases/${encodeURIComponent(id)}/excluded', { excluded: true })`);
    await tapPurchase(page);
    await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
    await page.until(`!${rowOn(go)}`, 'the category to leave the page');
    await sheetShut(page);
    expect(await page.run(`!!document.activeElement.closest('.ip-where') && document.activeElement.tagName === 'BUTTON'`), `the focus is on ${await focusedOn(page)}`);
  });

  await inTrends('the focus leaves a row that a failed reload has hidden for a button that shows', async (page) => {
    const go = await firstRow(page, 'category');
    await openList(page, go);
    await tapPurchase(page);
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) => (String(url).startsWith('/api/insights?') ? Promise.reject(new TypeError('offline')) : send(url, options));
    })()`);
    await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
    await page.until(`!!top_().querySelector('.ip-failed:not([hidden])')`, 'the reload to fail');
    await sheetShut(page);
    expect(await page.run(`document.activeElement.tagName === 'BUTTON' && !!document.activeElement.offsetParent`), `the focus is on ${await focusedOn(page)}`);
  });

  await inTrends('the latest tap on a purchase wins, and none opens once its list is closed', async (page) => {
    const go = await firstRow(page, 'category');
    await openList(page, go);
    const names = await page.run(`[...document.querySelectorAll('#sheet .sx-buy b')].map((b) => b.textContent)`);
    const second = names.findIndex((name) => name !== names[0]);
    const release = await holdPurchases(page);
    await page.run(`(() => { const rows = document.querySelectorAll('#sheet .sx-buy'); rows[0].click(); rows[${second}].click(); })()`);
    await release(2, 0, 1);
    await page.until(PURCHASE, 'the purchase');
    expect((await page.run(`document.getElementById('sheet-title').textContent`)) === names[second], 'the first tap won');

    await sheetShut(page);
    await openList(page, go);
    await page.run(`document.querySelector('#sheet .sx-buy').click()`);
    await sheetShut(page);
    await release(3, 2);
    expect(await page.run(`document.getElementById('sheet').hidden`), 'a purchase opened after its list was closed');
  });

  await inTrends('a note still being written is saved when another sheet takes its place', async (page) => {
    const go = await firstRow(page, 'category');
    const [first, second] = await idsBehind(page, go);
    await openList(page, go);
    await tapPurchase(page);
    await page.run(`document.querySelector('#sheet .notefield').value = 'for the weekend'`);
    await page.run(`budget.openPurchase(${quoted(second)})`);
    await page.until(`document.querySelector('#sheet .notefield')?.value === ''`, 'the other purchase');
    await page.settled();
    const note = await page.run(`kit.api('GET', '/api/purchases/${encodeURIComponent(first)}').then((d) => d.purchases[0].note)`);
    expect(note === 'for the weekend', `the note reads ${quoted(note)}`);
  });

  await inTrends('a purchase that has gone says so and closes the list that still shows it', async (page) => {
    const go = await firstRow(page, 'category');
    const [first] = await idsBehind(page, go);
    await openList(page, go);
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) =>
        String(url).endsWith(${quoted(`/api/purchases/${encodeURIComponent(first)}`)})
          ? Promise.resolve(new Response('{"code":"not-found"}', { status: 404, headers: { 'Content-Type': 'application/json' } }))
          : send(url, options);
    })()`);
    await page.run(`document.querySelector('#sheet .sx-buy').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the list to close');
    expect((await toastText(page)).startsWith('Not opened. It was removed'), `it says ${await toastText(page)}`);
  });

  await inTrends('the recap is written in its own currency', async (page) => {
    await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => {
      d.recap.currency = { ...d.currency, code: 'USD' };
      budget.insightsSheets.recap(d);
    })`);
    await sheetOpen(page, 'the recap');
    const text = await sheetText(page);
    expect(text.includes('$'), `the recap reads ${text}`);
  });
}
