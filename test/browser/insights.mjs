// The Insights page, opened from the chart button of the week page: its range switch, bars, lists and sheets.
// run.mjs calls this with what it shares between its checks.
export async function insightsChecks({ everyLook, open, finished, fits, expect, tap, pressKey, pause, quoted, phone }) {
  const sheetOpen = (page, what) => page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.sx')`, what);
  const sheetShut = async (page) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  };
  const sheetTitle = (page) => page.run(`document.querySelector('#sheet .panel h2')?.textContent || ''`);
  const rect = (page, selector) =>
    page.run(`(() => {
      const r = document.querySelector(${quoted(selector)}).getBoundingClientRect();
      return { left: r.left, top: r.top, width: r.width, height: r.height, bottom: r.bottom };
    })()`);
  const near = (a, b, what, slack = 1) => expect(Math.abs(a - b) <= slack, `${what}: ${Math.round(a * 10) / 10} against ${Math.round(b * 10) / 10}`);

  // intoInsights taps the chart button and waits until the page has its figures and has landed.
  async function intoInsights(page) {
    await page.until(`!!document.querySelector('.chart button.me')?.offsetParent`, 'the chart button');
    await page.settled();
    await page.run(`document.querySelector('.chart button.me').click()`);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent && !document.querySelector('.insights.stepping, .ins.stepping')`, 'the insights page');
    await page.settled();
    await pause(700);
  }

  // The sheet that opened is a list of purchases that has rows, none naming a person and none opening the details.
  async function purchasesSheet(page, what) {
    await sheetOpen(page, what);
    await page.until(`!!document.querySelector('#sheet .sx-buy')`, `the purchases of ${what}`);
    await pause(400);
    const text = await page.run(`[...document.querySelectorAll('#sheet .sx-buy')].map((r) => r.textContent).join('\\n')`);
    expect(!/Alex|Sam/.test(text), `a purchase in ${what} names a person: ${text}`);
    const title = await sheetTitle(page);
    await page.run(`document.querySelector('#sheet .sx-buy').click()`);
    await pause(500);
    expect(
      (await sheetTitle(page)) === title && !(await page.run(`!!document.querySelector('#sheet .panel:not(.sx)')`)),
      `tapping a purchase in ${what} opened the details`,
    );
    await sheetShut(page);
  }

  await everyLook('insights opens from the chart button and goes back', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    expect(await page.run(`!!document.querySelector('.cap .acct.chart + .acct button.me')`), 'no avatar on the week page');
    const [chart, avatar] = await page.run(`(() => {
      const box = (e) => e && { left: e.getBoundingClientRect().left, top: e.getBoundingClientRect().top, right: e.getBoundingClientRect().right };
      return [box(document.querySelector('.cap .chart button.me')), box(document.querySelector('.cap .acct:not(.chart) button.me'))];
    })()`);
    expect(chart && avatar, 'the chart button and the avatar are not both on the week page');
    expect(chart.right <= avatar.left + 1 && Math.abs(chart.top - avatar.top) < 10, 'the chart button is not beside the avatar');
    await intoInsights(page);
    expect(await page.run(`!!top_().querySelector('.ins-hero') && !!top_().querySelector('.ins-panel')`), 'the page has no hero and panel');
    await fits(page);
    await page.run(`top_().querySelector('.ins-back').click()`);
    await page.until(`!document.querySelector('.insights') && !!document.querySelector('.chart button.me')`, 'the week page again');
    await finished(page);
  });

  await everyLook('insights hero keeps its height and figure between the week and the month', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await page.until(`!!document.querySelector('.big')?.offsetParent`, 'the balance');
    const balance = await rect(page, '.big');
    await intoInsights(page);
    const [heroWeek, bigWeek, panelWeek] = [await rect(page, '.ins-hero'), await rect(page, '.ip-big'), await rect(page, '.ins-panel')];
    near(bigWeek.left, balance.left, 'the figure is not where the balance is, from the left', 2);
    near(bigWeek.top + bigWeek.height, balance.top + balance.height, 'the figure is not where the balance is, at its foot', 12);
    const lift = 28;
    if (size === phone) near(heroWeek.bottom - panelWeek.top, lift, 'the panel overlaps the hero by', 1);
    await tap(page, 'button', 'This month');
    await page.until(`!!top_().querySelector('.ip-range button[aria-pressed=true]')?.textContent.includes('month') && !!top_().querySelector('.ip-lines dt')?.textContent.includes('Spent so far')`, 'the month');
    await page.settled();
    const [heroMonth, bigMonth, panelMonth] = [await rect(page, '.ins-hero'), await rect(page, '.ip-big'), await rect(page, '.ins-panel')];
    near(heroMonth.height, heroWeek.height, 'the hero height changed with the range', 0.5);
    near(bigMonth.left, bigWeek.left, 'the figure moved sideways with the range', 0.5);
    near(bigMonth.top, bigWeek.top, 'the figure moved up or down with the range', 0.5);
    near(panelMonth.top, panelWeek.top, 'the panel moved with the range', 0.5);
    await finished(page);
  });

  await everyLook('insights bars and lists open purchases sheets', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoInsights(page);
    await page.until(`top_().querySelectorAll('.ip-bar.open').length > 0`, 'the day bars');
    const days = await page.run(`top_().querySelectorAll('.ip-bar.open').length`);
    expect(days >= 1, 'the week has no day bar to tap');
    // The last bar that opens is the day the week stands on or the latest one.
    await page.run(`[...top_().querySelectorAll('.ip-bar.open')].at(-1).click()`);
    await sheetOpen(page, 'the day sheet');
    await pause(300);
    expect(await sheetTitle(page), 'the day sheet has no title');
    await sheetShut(page);

    // A day with nothing spent says so; the state has a few within its last 56 days.
    const quiet = await page.run(`(async () => {
      for (let ago = 1; ago <= 56; ago++) {
        const d = new Date();
        d.setDate(d.getDate() - ago);
        const date = [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n, i) => String(n).padStart(i ? 2 : 4, '0')).join('-');
        const day = await kit.api('GET', '/api/insights/day?date=' + date);
        if (!day.purchases?.length) return date;
      }
      return null;
    })()`);
    expect(quiet, 'no day of the last 56 has nothing spent');
    await page.run(`budget.insightsSheets.purchases({ day: ${quoted(quiet)} })`);
    await sheetOpen(page, 'a day with nothing spent');
    expect(await page.run(`document.querySelector('#sheet .panel').textContent.includes('Nothing spent')`), 'a day with nothing spent does not say so');
    await sheetShut(page);

    for (const [button, list, opens] of [
      ['All categories', 'categories', '.sx-row'],
      ['All places', 'places', '.sx-row'],
    ]) {
      await tap(page, 'button.ip-all', button);
      await sheetOpen(page, `the ${list}`);
      await page.until(`document.querySelectorAll('#sheet ${opens}').length > 0`, `rows in ${list}`);
      await pause(400);
      await page.run(`document.querySelector('#sheet ${opens}').click()`);
      await purchasesSheet(page, `a row of ${list}`);
    }

    // The rows on the page itself open the same sheet.
    for (const [list, name] of [['categories', 0], ['places', 1]]) {
      const rows = `top_().querySelectorAll('.ip-two > div')[${name}].querySelectorAll('button.ip-row')`;
      await page.until(`${rows}.length > 0`, `the ${list} on the page`);
      await page.run(`${rows}[0].click()`);
      await purchasesSheet(page, `the first of the ${list} on the page`);
    }
    await fits(page);
    await finished(page);
  });

  await everyLook('insights recap opens from the rings and the lines and closes', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoInsights(page);
    for (const part of ['.ip-rings', '.ip-lines']) {
      expect(await page.run(`top_().querySelector('${part}').classList.contains('open')`), `${part} is not open`);
      await page.run(`top_().querySelector('${part}').click()`);
      await page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.recap')`, `the recap from ${part}`);
      expect(await page.run(`document.querySelector('#sheet .recap .sx-rings')?.children.length > 0`), 'the recap has no rings');
      await sheetShut(page);
    }
    expect(await page.run(`top_().querySelector('.ip-rings').classList.contains('open')`), 'the rings do not open the recap');
    await finished(page);
  });

  await everyLook('insights page has no style attributes, no sideways overflow and no empty tail', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoInsights(page);
    for (const range of ['This week', 'This month']) {
      await tap(page, 'button', range);
      await page.settled();
      await pause(500);
      // The page sets custom properties through the style object, which the content policy allows; any other inline style it would block.
      const styled = await page.run(`[...top_().querySelectorAll('[style]'), ...document.querySelectorAll('#sheet [style]')]
        .filter((e) => [...e.style].some((name) => !name.startsWith('--')))
        .map((e) => e.tagName + '.' + e.className)`);
      expect(styled.length === 0, `${range}: elements with an inline style: ${styled.slice(0, 5).join(', ')}`);
      await fits(page);
      const tail = await page.run(`(() => {
        const panel = top_().querySelector('.ins-panel');
        const last = [...panel.querySelectorAll('.ip-all')].at(-1);
        const room = parseFloat(getComputedStyle(panel).paddingBottom);
        return panel.getBoundingClientRect().bottom - last.getBoundingClientRect().bottom - room;
      })()`);
      expect(tail < 60, `${range}: the panel runs ${Math.round(tail)} pixels past its last content`);
    }
    await finished(page);
  });

  await everyLook('insights is left with Escape', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoInsights(page);
    await pressKey(page, 'Escape');
    await page.until(`!document.querySelector('.insights') && !!document.querySelector('.chart button.me')`, 'the week page after Escape');
    await finished(page);
  });
}
