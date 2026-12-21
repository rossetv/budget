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
  const toastText = (page) => page.run(`document.getElementById('toast').textContent`);

  // reshape answers the page's requests for the insights figures with the real answer after change has had
  // its way with it: change(path, range, answer) gives the answer to send, or null to fail the request.
  async function reshape(page, change) {
    await page.send('Fetch.enable', { patterns: [{ urlPattern: '*/api/insights*', requestStage: 'Response' }] });
    page.browser.listeners.add(async (m) => {
      if (m.sessionId !== page.sessionId || m.method !== 'Fetch.requestPaused') return;
      const { requestId, request } = m.params;
      const url = new URL(request.url);
      const { body } = await page.send('Fetch.getResponseBody', { requestId });
      const answer = change(url.pathname, url.searchParams.get('range'), JSON.parse(Buffer.from(body, 'base64').toString()));
      if (answer === null) return page.send('Fetch.failRequest', { requestId, errorReason: 'Failed' });
      await page.send('Fetch.fulfillRequest', {
        requestId,
        responseCode: 200,
        responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
        body: Buffer.from(JSON.stringify(answer)).toString('base64'),
      });
    });
  }

  // A click with a real mouse, which lands on whatever is on top at that point.
  async function clickAt(page, x, y) {
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
    for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 });
  }

  // The animations of the Insights page, held still, so that a check can step through them without a clock.
  const holdAnimations = (page) =>
    page.run(`(window.held = document.getAnimations().filter((a) => a.effect?.target?.closest?.('.ins') && a.effect.getTiming().iterations !== Infinity)).forEach((a) => a.pause())`);
  const at = (page, ms) => page.run(`window.held.forEach((a) => (a.currentTime = ${ms}))`);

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
    const [back, me] = [await rect(page, '.ins-back'), await rect(page, '.ip-me .me')];
    near(back.left, chart.left, 'the back button is not where the chart button was, from the left');
    near(back.top, chart.top, 'the back button is not where the chart button was, from the top');
    near(me.left + me.width, avatar.right, 'the avatar is not where the week has it, from the right', 1.5);
    near(me.top, avatar.top, 'the avatar is not where the week has it, from the top', 1.5);
    await fits(page);
    await page.run(`top_().querySelector('.ins-back').click()`);
    await page.until(`!document.querySelector('.insights') && !!document.querySelector('.chart button.me')`, 'the week page again');
    await finished(page);
  });

  await everyLook('insights hero keeps its height and figure between the week and the month', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await page.until(`!!document.querySelector('.big')?.offsetParent`, 'the balance');
    await pause(1500);
    const balance = await rect(page, '.big');
    await intoInsights(page);
    const [heroWeek, bigWeek, panelWeek] = [await rect(page, '.ins-hero'), await rect(page, '.ip-big'), await rect(page, '.ins-panel')];
    near(bigWeek.left, balance.left, 'the figure is not where the balance is, from the left');
    near(bigWeek.top, balance.top, 'the figure is not where the balance is, from the top');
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
    // An exact amount is written as the week writes it, with its cents.
    const [spent, said] = await page.run(`kit.api('GET', '/api/insights?range=month').then((d) => [kit.wholeCash(d.hero.spent.amount, d.currency), top_().querySelector('.ip-lines dd').textContent])`);
    expect(spent === said, `the month's spending shows as ${said} where the week would show ${spent}`);
    await finished(page);
  });

  await everyLook('insights bars and lists open purchases sheets', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoInsights(page);
    await page.until(`top_().querySelectorAll('.ip-bar.open').length > 0`, 'the day bars');
    const [barSpent, barSaid] = await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => [
      kit.wholeCash(d.buckets.filter((b) => b.state === 'current')[0].spent.amount, d.currency),
      top_().querySelector('.ip-bar.ip-current').getAttribute('aria-label'),
    ])`);
    expect(barSaid.endsWith(barSpent), `the day bar is named ${barSaid}, and the week writes its amount as ${barSpent}`);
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

  await everyLook('insights draws an over-budget ring and keeps every bar in its box', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    // The month's first weeks: one over its share of the budget, one still going and far above the line, one done.
    await reshape(page, (path, range, answer) => {
      if (path !== '/api/insights' || range !== 'month') return answer;
      const line = answer.line.amount;
      const [over, going, done] = answer.buckets;
      Object.assign(over, { state: 'over', spent: { amount: 11900, exact: true }, budget: { amount: 10429, exact: false } });
      Object.assign(going, { state: 'current', spent: { amount: line * 4, exact: true } });
      Object.assign(done, { state: 'done', spent: { amount: line * 2.5, exact: true } });
      return answer;
    });
    await intoInsights(page);
    await tap(page, 'button', 'This month');
    await page.until(`!!top_().querySelector('.ip-lines dt')?.textContent.includes('Spent so far')`, 'the month');
    await page.until(`top_().querySelector('.ip-cols').getAnimations({ subtree: true }).length === 0`, 'the bars to rise');
    const first = await page.run(`(() => {
      const ring = top_().querySelector('.ip-ring');
      const [r, c] = [ring.getBoundingClientRect(), ring.querySelector('circle').getBoundingClientRect()];
      const stroke = getComputedStyle(ring.querySelector('circle')).stroke;
      return { box: r.width, drawn: c.width, off: Math.abs(c.left + c.width / 2 - (r.left + r.width / 2)), stroke, label: ring.getAttribute('aria-label') };
    })()`);
    expect(first.box <= 37 && first.drawn >= 25 && first.off < 2, `the over-budget ring takes ${first.box} pixels, draws ${first.drawn} of them, ${first.off} off its middle`);
    expect(first.stroke && first.stroke !== 'none', 'the over-budget ring has no outline');
    expect(first.label === 'Over budget, spent €119', `the over-budget ring says ${first.label}`);
    const loose = await page.run(`(() => {
      const box = top_().querySelector('.ip-bars').getBoundingClientRect();
      return [...top_().querySelectorAll('.ip-bar')]
        .map((bar, i) => [i, bar.getBoundingClientRect()])
        .filter(([, r]) => r.top < box.top - 0.5 || r.bottom > box.bottom + 0.5)
        .map(([i, r]) => i + ': ' + Math.round(box.top - r.top) + ' pixels above its top and ' + Math.round(r.bottom - box.bottom) + ' below its foot');
    })()`);
    expect(loose.length === 0, `bars out of their box: ${loose.join(', ')}`);
    expect(
      await page.run(`top_().querySelector('.ip-bar.ip-current .top').getBoundingClientRect().height > 0`),
      'the part of a bar above the budget line is not drawn for the day that stands',
    );
    await finished(page);
  });

  await everyLook('insights fits a long figure in tenge in its hero', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await reshape(page, (path, range, answer) => {
      answer.currency = { code: 'KZT', decimals: 2 };
      if (path === '/api/insights') answer.hero.leftOver = { amount: 14459123, exact: false };
      return answer;
    });
    await intoInsights(page);
    const [shown, big, hero] = [await page.run(`top_().querySelector('.ip-big').textContent`), await rect(page, '.ip-big'), await rect(page, '.ins-hero')];
    expect(shown === '~₸144,591', `the figure reads ${shown}`);
    const edge = hero.left + hero.width - (big.left - hero.left);
    expect(big.left + big.width <= edge + 0.5, `the figure runs to ${Math.round(big.left + big.width)} in a hero that gives it room up to ${Math.round(edge)}`);
    await finished(page);
  });

  await everyLook('insights is not undone by a second tap on its button, and gives focus back', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.until(`!!document.querySelector('.chart button.me')?.offsetParent`, 'the chart button');
    await page.settled();
    const [x, y] = await page.run(`(() => {
      const r = document.querySelector('.chart button.me').getBoundingClientRect();
      return [r.left + r.width / 2, r.top + r.height / 2];
    })()`);
    await clickAt(page, x, y);
    await pause(60);
    await clickAt(page, x, y);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent && !document.querySelector('.ins.stepping')`, 'the insights page');
    await pause(700);
    expect(await page.run(`!!document.querySelector('.insights')`), 'a second tap on the chart button closed Insights');
    await page.run(`top_().querySelector('.ins-back').click()`);
    await page.until(`!document.querySelector('.insights')`, 'the week page again');
    // A button a tap does not focus: it was no one's focus when the page opened.
    await page.run(`document.activeElement.blur(); document.querySelector('.chart button.me').click()`);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent && !document.querySelector('.ins.stepping')`, 'the insights page again');
    await pause(700);
    await page.run(`top_().querySelector('.ins-back').click()`);
    await page.until(`!document.querySelector('.insights')`, 'the week page after the back button');
    expect(await page.run(`!!document.activeElement.closest('.chart')`), 'focus did not come back to the chart button');
    await finished(page);
  });

  await everyLook('insights steps in and out with no edge under the hero', 'insights', '', async (dev, size, dark) => {
    if (size !== phone) return;
    const page = await open(dev.address, size, dark);
    // While the sheets move the blue goes on below the hero, so the hero shows no foot.
    const seam = () => page.run(`(() => {
      const hero = top_().querySelector('.ins-hero');
      return [getComputedStyle(hero).overflow, getComputedStyle(hero.querySelector('.sky')).bottom];
    })()`);
    await page.until(`!!document.querySelector('.chart button.me')?.offsetParent`, 'the chart button');
    await page.settled();
    await page.run(`document.querySelector('.chart button.me').click()`);
    await page.until(`!!document.querySelector('.ins.stepping .ins-hero')`, 'the step in');
    expect((await seam()).join(' ') === 'visible -900px', `stepping in: the hero is ${(await seam()).join(', ')}`);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent && !document.querySelector('.ins.stepping')`, 'the insights page');
    await pause(700);
    await page.run(`top_().querySelector('.ins-back').click()`);
    await page.until(`!!document.querySelector('.ins.stepping .ins-hero')`, 'the step out');
    expect((await seam()).join(' ') === 'visible -900px', `stepping out: the hero is ${(await seam()).join(', ')}`);
    await finished(page);
  });

  await everyLook('insights shows the words of one page at a time on a wide screen', 'insights', '', async (dev, size, dark) => {
    if (size === phone) return;
    const page = await open(dev.address, size, dark);
    await page.until(`!!document.querySelector('.chart button.me')?.offsetParent`, 'the chart button');
    await page.settled();
    // The cover over the week is seen as much as it is opaque, and the page's words as much as they and it are.
    const together = async (what) => {
      await holdAnimations(page);
      for (let ms = 0; ms <= 600; ms += 25) {
        await at(page, ms);
        const [cover, words] = await page.run(`(() => [Number(getComputedStyle(top_()).opacity), Number(getComputedStyle(top_().querySelector('.ip-title')).opacity)])()`);
        expect(Math.min(1 - cover, cover * words) < 0.1, `${what}, ${ms} ms in: the week shows through at ${Math.round((1 - cover) * 100)}% and the page's words at ${Math.round(cover * words * 100)}%`);
      }
    };
    await page.run(`document.querySelector('.chart button.me').click()`);
    await together('on the way in');
    await page.run(`window.held.forEach((a) => a.finish())`);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent`, 'the insights page');
    await page.run(`top_().querySelector('.ins-back').click()`);
    await together('on the way out');
    await finished(page);
  });

  await everyLook('insights draws an account with no currency yet as its empty page', 'new-admin', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await page.run(`budget.push('insights')`);
    await page.until(`!!document.querySelector('.insights .ip-big')?.textContent`, 'the insights page');
    await page.settled();
    await pause(500);
    expect(!/Could not load/.test(await toastText(page)), 'the page did not load its figures');
    expect(await page.run(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.ip-ring')`), 'the page drew no rings and bars');
    await finished(page);
  });

  await everyLook('insights keeps what it shows when a range does not load', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await reshape(page, (path, range, answer) => (range === 'month' ? null : answer));
    await intoInsights(page);
    await tap(page, 'button', 'This month');
    await page.until(`/Could not load/.test(document.getElementById('toast').textContent)`, 'the notice');
    const pressed = await page.run(`[...top_().querySelectorAll('.ip-range button')].map((b) => b.textContent + ':' + b.getAttribute('aria-pressed'))`);
    expect(pressed.join() === 'This week:true,This month:false', `the range switch reads ${pressed.join()}`);
    expect(await page.run(`top_().querySelector('.ip-sub').textContent`) === 'This week', 'the page stopped showing the week');
    await finished(page, ['ERR_FAILED']);

    // With nothing in yet, the page is still a page, and the same button tries again.
    const first = await open(dev.address, size, dark);
    await reshape(first, (path, range, answer) => (path === '/api/insights' ? null : answer));
    await first.run(`budget.push('insights')`);
    await first.until(`/Could not load/.test(document.getElementById('toast').textContent)`, 'the notice for the first load');
    expect(await first.run(`top_().querySelector('.ip-big').textContent`) !== '', 'the page has a blank hero');
    await finished(first, ['ERR_FAILED']);
  });

  // The page puts its parts where the week puts the same ones, at the sizes between the two looks too.
  await everyLook('insights keeps the places of the week page at other sizes', 'insights', '', async (dev, size, dark) => {
    if (dark) return;
    for (const other of size === phone ? [{ width: 360, height: 740 }, { width: 320, height: 640 }] : [{ width: 1280, height: 600 }, { width: 1280, height: 1000 }]) {
      const page = await open(dev.address, other, dark);
      const where = `at ${other.width}x${other.height}`;
      await page.until(`!!document.querySelector('.chart button.me')?.offsetParent`, 'the chart button');
      await page.settled();
      await pause(1500);
      const week = {
        chart: await rect(page, '.chart button.me'),
        avatar: await rect(page, '.cap .acct:not(.chart) button.me'),
        big: await rect(page, '.big'),
        paper: await rect(page, '.paper'),
      };
      await intoInsights(page);
      const [back, me, big, panel] = [await rect(page, '.ins-back'), await rect(page, '.ip-me .me'), await rect(page, '.ip-big'), await rect(page, '.ins-panel')];
      near(back.left, week.chart.left, `${where}: the back button is not where the chart button was, from the left`);
      near(back.top, week.chart.top, `${where}: the back button is not where the chart button was, from the top`);
      near(me.left + me.width, week.avatar.left + week.avatar.width, `${where}: the avatar is not where the week has it, from the right`, 1.5);
      near(me.top, week.avatar.top, `${where}: the avatar is not where the week has it, from the top`, 1.5);
      near(big.left, week.big.left, `${where}: the figure is not where the balance is, from the left`);
      near(big.top, week.big.top, `${where}: the figure is not where the balance is, from the top`);
      if (other.width < 600) near(panel.top, week.paper.top - 28, `${where}: the panel is not 28 above the week's`, 1.5);
      await finished(page);
    }
  });
}
