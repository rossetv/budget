// The sheets of the insights page, opened straight from their entry points: their bars, empty states and figures.
// run.mjs calls this with what it shares between its checks.
export default async function insightsSheets(shared) {
  const { everyLook, withState, check, open, finished, fits, expect, pause, quoted, fromMenu, snap, toastText, pressKey, phone } = shared;
  const sheetOpen = (page, what) => page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel')`, what);
  const sheetText = (page) => page.run(`document.querySelector('#sheet .panel').textContent`);
  // Close leads back a level at a time, so it is pressed until the sheet has gone.
  const sheetShut = async (page) => {
    await page.run(`(async () => {
      const sheet = document.getElementById('sheet');
      for (let level = 0; level < 4 && !sheet.hidden && sheet.querySelector('.panel:not([data-leaving])'); level++) {
        sheet.querySelector('.panel:not([data-leaving]) button.shut').click();
        await new Promise((done) => setTimeout(done, 100));
      }
    })()`);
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

  // In tenge the amounts are at their widest, which leaves the names the least room.
  for (const size of [{ width: 320, height: 640 }, { width: 360, height: 640 }, { width: 390, height: 844 }]) {
    await withState('tenge', 'sam', (dev) => check(`insights-sheets category list gives each share as a bare figure and breaks no word of a name at ${size.width}`, async () => {
      const page = await open(dev.address, size, false);
      await ready(page);
      await page.run(`budget.insightsSheets.categories('week')`);
      await sheetOpen(page, 'the categories');
      const [shares, broken] = await page.run(`(() => {
        const rows = [...document.querySelector('#sheet .panel:not([data-leaving])').querySelectorAll('.sx-row .sx-name')];
        const broken = [];
        for (const name of rows.map((r) => r.querySelector('b').firstChild)) {
          for (const word of name.data.matchAll(/\\S+/g)) {
            const range = document.createRange();
            range.setStart(name, word.index);
            range.setEnd(name, word.index + word[0].length);
            // A word cut off with dots has a rectangle for each part, on the one line.
            if (new Set([...range.getClientRects()].map((r) => r.top)).size > 1) broken.push(word[0]);
          }
        }
        return [rows.map((r) => r.querySelector('small').textContent), broken];
      })()`);
      expect(shares.length && shares.every((said) => /^(\d+%|refunded)$/.test(said)), `the shares read ${shares}`);
      expect(!broken.length, `broken across lines: ${broken}`);
      const [lines, over] = await page.run(`(() => {
        const head = document.querySelector('#sheet .panel:not([data-leaving]) .sx-cols');
        const label = head.querySelector('span');
        const range = document.createRange();
        range.selectNodeContents(label);
        const words = [...range.getClientRects()];
        const low = head.querySelector('small').getBoundingClientRect();
        return [words.length, words.some((w) => w.right > low.left && w.left < low.right && w.bottom > low.top && w.top < low.bottom)];
      })()`);
      expect(lines === 1 && !over, `the column is headed on ${lines} lines, over the line below: ${over}`);
      await sheetShut(page);
      await finished(page);
    }));
  }

  await everyLook('insights-sheets category list shows Nothing spent when nothing was', 'monday', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    await page.run(`budget.insightsSheets.categories('week')`);
    await sheetOpen(page, 'the categories');
    const text = await sheetText(page);
    expect(text.includes('Nothing spent') || /\d%/.test(text), `the categories say neither what was spent nor that nothing was: ${text}`);
    if (!/\d%/.test(text)) expect(!text.includes('Total'), 'an empty list still has its column labels');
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
  const inTrends = (name, work, expected = []) =>
    withState('insights', '', (dev) =>
      check(`insights-sheets ${name}`, async () => {
        const page = await intoTrends(dev);
        await work(page);
        await finished(page, ['404 (Not Found)', ...expected]);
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

  // Holds back each request that matches. The function it gives waits for that many of them, then lets the
  // ones named go on, or fails them.
  async function hold(page, urlPattern = '*/api/purchases/*') {
    const held = [];
    await page.send('Fetch.enable', { patterns: [{ urlPattern, requestStage: 'Request' }] });
    page.browser.listeners.add((m) => {
      if (m.sessionId === page.sessionId && m.method === 'Fetch.requestPaused') held.push(m.params.requestId);
    });
    const answer = async (asked, release, fail) => {
      await page.until(() => held.length >= asked, `${asked} requests for ${urlPattern}`);
      for (const i of release) {
        if (fail) await page.send('Fetch.failRequest', { requestId: held[i], errorReason: 'Failed' });
        else await page.send('Fetch.continueRequest', { requestId: held[i] });
        await pause(300);
      }
    };
    const release = (asked, ...which) => answer(asked, which, false);
    release.fail = (asked, ...which) => answer(asked, which, true);
    return release;
  }
  const sheetHidden = (page) => page.run(`document.getElementById('sheet').hidden`);
  const toasting = (page) => page.run(`!!document.querySelector('#toast.on')`);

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
    await press('.catlist label:has(:checked) .catpic');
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

  for (const [when, late] of [['before', 0], ['after', 1500]]) {
    await inTrends(`the focus goes to Try again when the reload fails ${when} the sheet closes`, async (page) => {
      const go = await firstRow(page, 'category');
      await openList(page, go);
      await tapPurchase(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = (url, options) =>
          /^\\/api\\/(insights\\?|trends)/.test(url)
            ? new Promise((done, fail) => setTimeout(() => fail(new TypeError('offline')), ${late}))
            : send(url, options);
      })()`);
      await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
      if (!late) await page.until(`!!top_().querySelector('.ip-failed:not([hidden])')`, 'the reload to fail');
      else await page.settled();
      await sheetShut(page);
      await page.until(`!!top_().querySelector('.ip-failed:not([hidden])')`, 'the reload to fail');
      expect((await focusedOn(page)) === 'trends-reload/', `the focus is on ${await focusedOn(page)}`);
    });
  }

  await inTrends('the latest tap on a purchase wins, and none opens once its list is closed', async (page) => {
    const go = await firstRow(page, 'category');
    await openList(page, go);
    const names = await page.run(`[...document.querySelectorAll('#sheet .sx-buy b')].map((b) => b.textContent)`);
    const second = names.findIndex((name) => name !== names[0]);
    const release = await hold(page);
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

  await inTrends('a list still on its way stays shut once its sheet is closed, by Close or Escape, or Home is gone back to', async (page) => {
    const release = await hold(page, '*/api/insights/purchases*');
    for (const [i, close] of [() => sheetShut(page), () => pressKey(page, 'Escape')].entries()) {
      await page.run(`top_().querySelector('button.ip-all').click()`);
      await sheetOpen(page, 'the categories');
      await page.run(`document.querySelector('#sheet .sx-row').click()`);
      await release(i + 1);
      await close();
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await release(i + 1, i);
      expect(await sheetHidden(page), `the list opened after sheet ${i} was closed`);
    }
    await page.run(`${rowOn(await firstRow(page, 'category'))}.click()`);
    await release(3);
    await page.run(`top_().querySelector('button.backto').click()`);
    await pause(900);
    await release(3, 2);
    expect(await sheetHidden(page), 'the list opened over Home');
  });

  await inTrends('a list tapped while another is on its way wins', async (page) => {
    const [first, second] = await page.run(`[...top_().querySelectorAll('[data-go^="trends-category/"]')].map((r) => r.dataset.go)`);
    const name = await page.run(`${rowOn(second)}.querySelector('.ip-name').textContent`);
    const release = await hold(page, '*/api/insights/purchases*');
    await page.run(`${rowOn(first)}.click(); ${rowOn(second)}.click()`);
    await release(2, 1, 0);
    await sheetOpen(page, 'a list');
    expect((await page.run(`document.getElementById('sheet-title').textContent`)) === name, `the list of the first tap opened, not ${name}`);
  });

  await withState('insights', '', (dev) =>
    check('insights-sheets a purchase that fails to load after its list is closed says nothing', async () => {
      const page = await intoTrends(dev);
      await openList(page, await firstRow(page, 'category'));
      const release = await hold(page);
      await page.run(`document.querySelector('#sheet .sx-buy').click()`);
      await release(1);
      await sheetShut(page);
      await release.fail(1, 0);
      expect(!(await toasting(page)), `it says ${await toastText(page)}`);
      await finished(page, ['ERR_FAILED']);
    }),
  );

  await inTrends('a close does not end early the close of a sheet opened just after another’s', async (page) => {
    // The first sheet's close leaves a timer behind, which runs out while the second is closing.
    const took = await page.run(`(async () => {
      const wait = (ms) => new Promise((done) => setTimeout(done, ms));
      const raise = (name) => budget.raise([kit.h('h2', { id: 'sheet-title' }, name)]);
      raise('One');
      await wait(700);
      budget.shut();
      raise('Two');
      await wait(600);
      const sheet = document.getElementById('sheet');
      const from = performance.now();
      budget.shut();
      while (!sheet.hidden) await wait(10);
      return performance.now() - from;
    })()`);
    expect(took > 250, `the second close ended after ${Math.round(took)} ms`);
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

  await inTrends('every ring and every week’s bar says which it is', async (page) => {
    const ringNames = () => page.run(`[...top_().querySelectorAll('.ip-ring')].map((r) => r.getAttribute('aria-label'))`);
    const named = (date, part) => page.run(`kit.day(${quoted(date)}, ${quoted(part)})`);
    const figures = (range) => page.run(`kit.api('GET', '/api/insights?range=${range}')`);

    const week = await figures('week');
    for (const [i, name] of (await ringNames()).entries()) {
      const weekday = await named(week.buckets[i].first, { weekday: 'long' });
      expect(name.startsWith(weekday), `the ring of ${weekday} is named ${name}`);
    }
    const button = await page.run(`top_().querySelector('.ip-rings').getAttribute('aria-label')`);
    expect(button === 'Weekly recap', `the rings’ button is named ${button}`);

    await page.run(`byText_('.segment button', 'Month', top_()).click()`);
    await page.until(`top_().querySelector('.ip-each h3').textContent === 'Each week'`, 'the month');
    const month = await figures('month');
    const rings = await ringNames();
    const bars = await page.run(`[...top_().querySelectorAll('.ip-bar')].map((b) => [b.getAttribute('role'), b.getAttribute('aria-label')])`);
    for (const [i, b] of month.buckets.entries()) {
      const last = await named(b.last, { day: 'numeric', month: 'short' });
      const [role, bar] = bars[i];
      expect(rings[i].includes(last), `the ring of the week to ${last} is named ${rings[i]}`);
      expect(role === 'img' && bar?.includes(last), `the bar of the week to ${last} is a ${role} named ${bar}`);
      if (b.spent && b.state !== 'future') {
        const amount = (b.spent.exact ? '' : '~') + (await page.run(`kit.wholeCash(${b.spent.amount}, ${quoted(month.currency)})`));
        expect(!b.spent.exact || bar.includes(amount), `the bar reads ${bar}, without ${amount}`);
      }
      if (b.state === 'over') expect(/over budget/i.test(bar), `the bar of a week over budget reads ${bar}`);
    }
  });

  await inTrends('the comparison is announced only after a bar is tapped', async (page) => {
    const live = () => page.run(`top_().querySelector('.tr-compare').getAttribute('aria-live')`);
    expect(!(await live()) || (await live()) === 'off', 'the comparison is live on opening');
    await page.run(`top_().querySelector('.tr-bar').click()`);
    expect((await live()) === 'polite', 'a tapped bar’s comparison is not announced');
    await page.run(`byText_('.segment button', 'Month', top_()).click()`);
    await page.settled();
    expect((await live()) !== 'polite', 'the comparison is live on a reload');
  });

  await inTrends('a failure to load is announced', async (page) => {
    await page.run(`(() => { window.fetch = () => Promise.reject(new TypeError('offline')); })()`);
    await page.run(`byText_('.segment button', 'Month', top_()).click()`);
    await page.until(`top_().textContent.split('This didn’t load').length > 2`, 'both parts to fail');
    const roles = await page.run(`['.ip-failed', '.tr-chart .none'].map((s) => top_().querySelector(s).getAttribute('role'))`);
    expect(roles.join() === 'alert,alert', `the failures are ${roles.join()}`);
  });

  await inTrends('the recap of a week over its budget says so, with no minus', async (page) => {
    await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => {
      d.recap.leftOver = { amount: -1234, exact: true };
      budget.insightsSheets.recap(d);
    })`);
    await sheetOpen(page, 'the recap');
    const totals = await page.run(`[...document.querySelectorAll('#sheet .sx-totals > div')].map((r) => r.textContent).join(' | ')`);
    expect(/Over budget[^|]*12\.34/.test(totals) && !/Left over|[-−]/.test(totals), `the recap reads ${totals}`);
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

  // ---- levels, titles and figures

  // What the page's requests that match are answered with, the real answer after change has had its way with it.
  const reshape = (page, pattern, change) =>
    page.run(`(() => {
      const send = window.fetch;
      window.fetch = async (url, options) => {
        const answer = await send(url, options);
        if (!${pattern}.test(url) || !answer.ok) return answer;
        const body = await answer.json();
        (${change})(body);
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
      };
    })()`);
  const panel = `document.querySelector('#sheet .panel:not([data-leaving])')`;
  const titleOf = (page) => page.run(`document.getElementById('sheet-title').textContent`);
  const backName = (page) => page.run(`${panel}.querySelector('.sx-back')?.getAttribute('aria-label') ?? ''`);
  const bodyTop = (page) => page.run(`${panel}.querySelector('.sheet-body').scrollTop`);
  const focusedKey = (page) => page.run(`document.activeElement.dataset.key || document.activeElement.tagName`);

  // Opens a row of the sheet that is up, having scrolled it into view, and gives the key and the scroll to come back to.
  async function openRow(page, selector, ready) {
    const left = await page.run(`(() => {
      const rows = ${panel}.querySelectorAll('${selector}');
      const row = rows[rows.length - 1];
      row.scrollIntoView({ block: 'end' });
      const left = { key: row.dataset.key, top: ${panel}.querySelector('.sheet-body').scrollTop };
      row.click();
      return left;
    })()`);
    await page.until(ready, `what ${selector} leads to`);
    return left;
  }
  async function cameBack(page, left, title) {
    await page.until(`document.getElementById('sheet-title')?.textContent === ${quoted(title)}`, `back to ${title}`);
    await page.settled();
    expect((await focusedKey(page)) === left.key, `the focus is on ${await focusedKey(page)}, not on ${left.key}`);
    const top = await bodyTop(page);
    expect(Math.abs(top - left.top) <= 2, `${title} stood at ${left.top} and stands at ${top}`);
  }

  for (const [list, title] of [['categories', 'Categories'], ['places', 'Places']]) {
    await inTrends(`a purchase in a list of ${list} leads back a level at a time, to where it was left`, async (page) => {
      await page.run(`top_().querySelector('[data-go="trends-${list}/"]').click()`);
      await sheetOpen(page, title);
      expect((await titleOf(page)) === title && (await backName(page)) === '', `the first level is ${await titleOf(page)}, with ${await backName(page)}`);
      const first = await openRow(page, '.sx-row', `!!${panel}.querySelector('.sx-buy')`);
      const name = await titleOf(page);
      expect((await backName(page)) === `Back to ${list}`, `the arrow says ${await backName(page)}`);
      const second = await openRow(page, '.sx-buy', PURCHASE);
      expect((await backName(page)) === `Back to ${name}`, `the arrow of the purchase says ${await backName(page)}`);
      await pressKey(page, 'Escape');
      await cameBack(page, second, name);
      await page.run(`${panel}.querySelector('.sx-back').click()`);
      await cameBack(page, first, title);
      await pressKey(page, 'Escape');
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
    });
  }

  await inTrends('a list opened from the page, by category or by day, closes at once, and a purchase leads back to it or closes the sheet', async (page) => {
    for (const go of [await firstRow(page, 'category'), await page.run(`[...top_().querySelectorAll('button.ip-bar')].find((b) => !/, 0\\.00$/.test(b.getAttribute('aria-label'))).dataset.go`)]) {
      await openList(page, go);
      expect((await backName(page)) === '', `${go} has a way back: ${await backName(page)}`);
      const name = await titleOf(page);
      const left = await openRow(page, '.sx-buy', PURCHASE);
      await pressKey(page, 'Escape');
      await cameBack(page, left, name);
      await openRow(page, '.sx-buy', PURCHASE);
      // Beside the arrow, the cross closes the whole sheet.
      await page.run(`${panel}.querySelector('button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, `${go} to close`);
    }
  });

  await inTrends('the list behind a purchase that was changed is read again', async (page) => {
    await openList(page, await firstRow(page, 'category'));
    const rows = () => page.run(`${panel}.querySelectorAll('.sx-buy').length`);
    const before = await rows();
    await tapPurchase(page);
    await page.run(`${panel}.querySelector('.catbtn').click()`);
    await page.run(`${panel}.querySelector('.catlist input:not(:checked)').click()`);
    await page.settled();
    await pressKey(page, 'Escape');
    await page.until(`${panel}.querySelectorAll('.sx-buy').length === ${before - 1}`, 'the list without the purchase');
  });

  await inTrends('a slow list marks the row that was tapped until it is up or has failed', async (page) => {
    const release = await hold(page, '*/api/insights/categories*');
    const busy = () => page.run(`top_().querySelector('[data-go="trends-categories/"]').getAttribute('aria-busy')`);
    for (const fail of [false, true]) {
      await page.run(`top_().querySelector('[data-go="trends-categories/"]').click()`);
      expect((await busy()) === null, 'the button is busy at once');
      await page.until(`top_().querySelector('[data-go="trends-categories/"]').getAttribute('aria-busy') === 'true'`, 'the busy look');
      if (fail) await release.fail(2, 1);
      else await release(1, 0);
      await page.until(`!top_().querySelector('[aria-busy="true"]')`, 'the busy look to go');
      if (!fail) await sheetShut(page);
    }
  }, ['ERR_FAILED']);

  await inTrends('the full lists are titled as their buttons, with the range’s total over its period', async (page) => {
    const total = await page.run(`top_().querySelector('.ip-where .ip-hd span').textContent`);
    for (const [list, title] of [['categories', 'Categories'], ['places', 'Places']]) {
      await page.run(`top_().querySelector('[data-go="trends-${list}/"]').click()`);
      await sheetOpen(page, title);
      const hero = await page.run(`[...${panel}.querySelectorAll('.sx-hero p')].map((p) => p.textContent)`);
      expect((await titleOf(page)) === title && hero[0] === total && hero[1] === 'This week', `the list reads ${await titleOf(page)}, ${hero.join(', ')}`);
      await sheetShut(page);
    }
  });

  await inTrends('changes say once what they are against, and new spending says so', async (page) => {
    const change = `(b) => {
      b.compared = { first: '2026-11-01', last: '2026-11-27' };
      delete b.categories[0].change;
      b.categories[0].new = true;
      delete b.categories[1].change;
      delete b.categories[1].new;
    }`;
    await reshape(page, '/insights(\\/categories)?\\?/', change);
    await page.run(`byText_('.segment button', 'Month', top_()).click()`);
    await page.until(`top_().querySelector('.ip-each h3').textContent === 'Each week' && !!top_().querySelector('.ip-row')`, 'the month');
    const seen = await page.run(`[top_().querySelector('.ip-vs').textContent, ...[...top_().querySelectorAll('.ip-cats .ip-sum')].slice(0, 2).map((s) => s.textContent.replace(/^\\S+ /, ''))]`);
    expect(seen[0] === 'vs 1–27 Nov' && seen[1] === 'new' && !/%|new/.test(seen[2]), `the page reads ${quoted(seen)}`);
    await page.run(`top_().querySelector('[data-go="trends-categories/"]').click()`);
    await sheetOpen(page, 'the categories');
    const text = await sheetText(page);
    expect(text.split('vs 1–27 Nov').length === 2, `the list does not say once what it is against: ${text}`);
    const marks = await page.run(`[...${panel}.querySelectorAll('.sx-row')].slice(0, 2).map((r) => r.querySelector('.sx-chg')?.textContent ?? '')`);
    expect(marks[0] === 'new' && marks[1] === '', `the rows say ${quoted(marks)}`);
  });

  await inTrends('what only refunds came to says refunded, with no share', async (page) => {
    await reshape(page, '/insights(\\/(categories|places))?\\?/', `(b) => {
      const last = (b.places || b.categories).at(-1);
      Object.assign(last, { amount: -500, share: null, visits: 0 });
    }`);
    for (const list of ['categories', 'places']) {
      await page.run(`top_().querySelector('[data-go="trends-${list}/"]').click()`);
      await sheetOpen(page, list);
      const [said, bars] = await page.run(`(() => { const row = [...${panel}.querySelectorAll('.sx-row')].at(-1); return [row.querySelector('.sx-name small').textContent, row.querySelectorAll('.sx-share').length]; })()`);
      expect(said === 'refunded' && bars === 0, `the refunded row of ${list} says ${said}, with ${bars} bars`);
      await sheetShut(page);
    }
  });

  await inTrends('with no weeks to draw there is no strip and no head for one', async (page) => {
    await reshape(page, '/insights\\/(categories|purchases)\\?/', `(b) => {
      b.weeks = [];
      for (const c of b.categories || []) c.trend = [];
    }`);
    await page.run(`top_().querySelector('[data-go="trends-categories/"]').click()`);
    await sheetOpen(page, 'the categories');
    expect(await page.run(`!${panel}.querySelector('.sx-spark') && !${panel}.textContent.includes('Each week')`), 'the categories keep their strips or their head');
    await openRow(page, '.sx-row', `!!${panel}.querySelector('.sx-buy')`);
    expect(await page.run(`!${panel}.querySelector('.sx-strip')`), 'the category keeps its strip');
  });

  await inTrends('a week with nothing spent has no bar, and refunds show their minus', async (page) => {
    await reshape(page, '/insights\\/purchases\\?/', `(b) => [0, 5300, -4500, 2, null].forEach((v, i) => { b.weeks[i].amount = v; })`);
    await openList(page, await firstRow(page, 'category'));
    await pause(1500);
    const [tall, said] = await page.run(`(() => {
      const cols = [...${panel}.querySelectorAll('.sx-strip .sx-col')].slice(0, 5);
      return [cols.map((c) => c.querySelector('span').getBoundingClientRect().height), cols.map((c) => c.querySelector('b').textContent)];
    })()`);
    expect(tall[0] <= 1 && tall[2] <= 1, `weeks with nothing or less have bars of ${tall[0]} and ${tall[2]} pixels`);
    expect(tall[3] >= 4 && tall[4] >= 3, `the smallest week has ${tall[3]} pixels and the unknown one ${tall[4]}`);
    expect(said[0] === '€0' && said[2] === '−€45', `the figures read ${said}`);
  });

  // The strip's last week is the current one; each amount is given by how far its week is from it.
  for (const [which, amounts] of [
    ['tallest', { 3: 987654321, 2: -123456789, 0: 100 }],
    ['current', { 3: 987654321, 1: -123456789, 0: 23456789 }],
  ]) {
    await inTrends(`a wide refund beside the ${which} week runs into no other figure`, async (page) => {
      await reshape(page, '/insights\\/purchases\\?/', `(b) => b.weeks.forEach((w, i) => { w.amount = (${JSON.stringify(amounts)})[b.weeks.length - 1 - i] ?? 100; })`);
      await openList(page, await firstRow(page, 'category'));
      await pause(1500);
      const [said, over] = await page.run(`(() => {
        const figures = [...${panel}.querySelectorAll('.sx-strip .sx-col b')].filter((b) => b.textContent).map((b) => b.getBoundingClientRect());
        return [figures.length, figures.slice(1).map((r, i) => Math.round(figures[i].right - r.left)).filter((px) => px > 0)];
      })()`);
      expect(said === 3 && !over.length, `${said} figures, running ${over} into one another`);
    });
  }

  await inTrends('a week that may not be all of it keeps its whole bar, and its days are not counted', async (page) => {
    await reshape(page, '/insights\\/purchases\\?/', `(b) => Object.assign(b.weeks[0], { first: '2026-11-23', last: '2026-11-29', part: true })`);
    await openList(page, await firstRow(page, 'category'));
    const [narrow, said] = await page.run(`(() => {
      const strip = ${panel}.querySelector('.sx-strip');
      return [!!strip.querySelector('.sx-col:first-child span.sx-part'), strip.getAttribute('aria-label').split(';')[0]];
    })()`);
    expect(!narrow && said.includes('may not be all of it') && !/\d+ days?/.test(said), `the week is ${narrow ? 'narrow' : 'whole'}, said as ${said}`);
  });

  await inTrends('a purchase tapped after another gets one way back', async (page) => {
    await openList(page, await firstRow(page, 'category'));
    const release = await hold(page);
    await page.run(`(() => { const rows = ${panel}.querySelectorAll('.sx-buy'); rows[0].click(); rows[1].click(); })()`);
    await release(2, 1, 0);
    await page.until(PURCHASE, 'the purchase');
    const ways = await page.run(`${panel}.querySelectorAll('.sx-back').length`);
    expect(ways === 1, `the purchase has ${ways} ways back`);
  });

  await inTrends('after a save the list behind is read before it is drawn', async (page) => {
    await openList(page, await firstRow(page, 'category'));
    const rows = () => page.run(`${panel}.querySelectorAll('.sx-buy').length`);
    const before = await rows();
    await tapPurchase(page);
    await page.run(`${panel}.querySelector('#exclude-switch').click()`);
    await page.settled();
    const release = await hold(page, '*/api/insights/purchases*');
    await pressKey(page, 'Escape');
    await pause(500);
    expect(await page.run(PURCHASE), 'the list was drawn before it was read');
    expect((await page.run(`${panel}.getAttribute('aria-busy')`)) === 'true', 'the sheet is not marked busy');
    await pressKey(page, 'Escape');
    await pause(500);
    expect(await page.run(PURCHASE), 'a second Escape closed the sheet while the list was being read');
    await release(1, 0);
    await page.until(`!${panel}.querySelector('#exclude-switch') && ${panel}.querySelectorAll('.sx-buy').length === ${before - 1}`, 'the list without the purchase');
  });

  await inTrends('a read that never answers lets the list up as it was, and Close works again', async (page) => {
    await openList(page, await firstRow(page, 'category'));
    await tapPurchase(page);
    await page.run(`${panel}.querySelector('#exclude-switch').click()`);
    await page.settled();
    await hold(page, '*/api/insights/purchases*');
    await pressKey(page, 'Escape');
    await page.until(`!${panel}.querySelector('#exclude-switch') && !!${panel}.querySelector('.sx-buy')`, 'the list as it was');
    await pressKey(page, 'Escape');
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  });

  await inTrends('a tap outside or a pull down closes the sheet from any level', async (page) => {
    for (const close of [`document.querySelector('#sheet .dim').click()`, `budget.drop(300, 0)`]) {
      await page.run(`top_().querySelector('[data-go="trends-categories/"]').click()`);
      await sheetOpen(page, 'the categories');
      await openRow(page, '.sx-row', `!!${panel}.querySelector('.sx-buy')`);
      await page.settled();
      await page.run(close);
      await page.until(`document.getElementById('sheet').hidden`, `the sheet to close by ${close}`);
    }
  });
}
