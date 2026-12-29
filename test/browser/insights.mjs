// The top of Trends: the card, the bars, where the money went and the sheets they open, and how they share
// the page with the chart over time. run.mjs calls this with what it shares between its checks.
export default async function insights({ everyLook, withState, check, open, finished, fits, expect, tap, pressKey, pause, quoted, fromMenu, phone, computer }) {
  const sheetOpen = (page, what) => page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.sx')`, what);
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
  const sheetTitle = (page) => page.run(`document.querySelector('#sheet .panel h2')?.textContent || ''`);
  const textOf = (page, selector) => page.run(`top_().querySelector(${quoted(selector)})?.textContent ?? ''`);
  const styled = (page) =>
    // The page sets custom properties through the style object, which the content policy allows; any other inline style it would block.
    page.run(`[...top_().querySelectorAll('[style]')]
      .filter((e) => [...e.style].some((name) => !name.startsWith('--')))
      .map((e) => e.tagName + '.' + e.className)`);

  // reshape answers the page's requests for its figures with the real answer after change has had its way
  // with it: change(path, range, answer) gives the answer to send, or null to fail the request.
  async function reshape(page, change) {
    await page.send('Fetch.enable', {
      patterns: ['*/api/insights*', '*/api/trends*'].map((urlPattern) => ({ urlPattern, requestStage: 'Response' })),
    });
    page.browser.listeners.add(async (m) => {
      if (m.sessionId !== page.sessionId || m.method !== 'Fetch.requestPaused') return;
      const { requestId, request } = m.params;
      const url = new URL(request.url);
      const { body } = await page.send('Fetch.getResponseBody', { requestId });
      const range = url.searchParams.get('range') ?? url.searchParams.get('by');
      const answer = change(url.pathname, range, JSON.parse(Buffer.from(body, 'base64').toString()));
      if (answer === null) return page.send('Fetch.failRequest', { requestId, errorReason: 'Failed' });
      await page.send('Fetch.fulfillRequest', {
        requestId,
        responseCode: 200,
        responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
        body: Buffer.from(JSON.stringify(answer)).toString('base64'),
      });
    });
  }

  // intoTrends opens Trends from the account menu and waits until both its parts are drawn and still.
  async function intoTrends(page) {
    await fromMenu(page, 'Trends', 'Trends');
    await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.tr-bar')`, 'the figures');
    await page.settled();
    await pause(700);
  }
  async function month(page) {
    await tap(page, '.segment button', 'Month');
    await page.until(`top_().querySelector('.ip-each h3').textContent === 'Each week' && /^[A-Z][a-z]{2}$/.test(top_().querySelector('.tr-lab').textContent)`, 'the month');
    await page.settled();
    await pause(500);
  }

  // The sheet that opened is a list of purchases that has rows, none naming a person.
  async function purchasesSheet(page, what) {
    await sheetOpen(page, what);
    await page.until(`!!document.querySelector('#sheet .sx-buy')`, `the purchases of ${what}`);
    const text = await page.run(`[...document.querySelectorAll('#sheet .sx-buy')].map((r) => r.textContent).join('\\n')`);
    expect(!/Alex|Sam/.test(text), `a purchase in ${what} names a person: ${text}`);
    await sheetShut(page);
  }

  await everyLook('insights are part of Trends, which opens from the account menu', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.until(`!!document.querySelector('.cap .acct button.me')`, 'the week page');
    await page.settled();
    expect(await page.run(`!document.querySelector('[aria-label="Insights"], .cap .chart')`), 'the home page has an Insights button');
    await intoTrends(page);
    const boxes = await page.run(`['.segment', '.deck-card', '.ip-each', '.ip-where', '.tr-over'].map((s) => {
      const r = top_().querySelector(s).getBoundingClientRect();
      return { left: r.left, right: r.right, top: r.top };
    })`);
    const [segment, card, ...rest] = boxes;
    const column = size === phone ? [segment, card, ...rest] : [segment, ...rest];
    expect(column.every((box, i) => i === 0 || box.top > column[i - 1].top), `the parts run from ${boxes.map((b) => Math.round(b.top))}`);
    if (size !== phone) expect(card.right < segment.left, 'the card does not stand on the left');
    const headings = await page.run(`[...top_().querySelectorAll('h3')].map((h) => h.textContent)`);
    expect(headings.join() === 'Each day,Where it went,Over time', `the sections are ${headings.join()}`);
    for (const look of ['the week', 'the month']) {
      if (look === 'the month') await month(page);
      const inline = await styled(page);
      expect(inline.length === 0, `${look}: elements with an inline style: ${inline.slice(0, 5).join(', ')}`);
      await fits(page);
    }
    await finished(page);

    if (size !== phone) return;
    const narrow = await open(dev.address, { width: 360, height: 640 }, dark);
    await intoTrends(narrow);
    await fits(narrow);
    const spill = await narrow.run(`(() => {
      const card = top_().querySelector('.deck-card').getBoundingClientRect();
      return Math.max(...[...top_().querySelectorAll('.ip-ring, .ip-big, .ip-lines dd')].map((e) => e.getBoundingClientRect().right - card.right));
    })()`);
    expect(spill <= 0, `the card's content runs ${spill} pixels past it at 360`);
    await finished(narrow);
  });

  await everyLook('insights and the chart over time follow the one switch', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    expect((await textOf(page, '.ip-card h2')) === 'Spent this week', 'the card does not start on the week');
    await month(page);
    const pressed = await page.run(`[...top_().querySelectorAll('.segment button')].map((b) => b.textContent + ':' + b.getAttribute('aria-pressed'))`);
    expect(pressed.join() === 'Week:false,Month:true', `the switch reads ${pressed.join()}`);
    // An exact amount is written as the week writes it, with its cents.
    const [name, spent] = await page.run(`kit.api('GET', '/api/insights?range=month').then((d) => [kit.day(d.period.first, { month: 'long' }), kit.wholeCash(d.hero.spent.amount, d.currency)])`);
    expect((await textOf(page, '.ip-card h2')) === `Spent in ${name}`, `the card says ${await textOf(page, '.ip-card h2')} for ${name}`);
    const said = await textOf(page, '.ip-big');
    expect(said === spent, `the month's spending shows as ${said} where the week would show ${spent}`);
    await tap(page, '.segment button', 'Week');
    await page.until(`top_().querySelector('.ip-each h3').textContent === 'Each day' && top_().querySelector('.ip-card h2').textContent === 'Spent this week'`, 'the week again');
    await finished(page);
  });

  await everyLook('insights bars and lists open purchases sheets', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    const [barSpent, barSaid] = await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => [
      kit.wholeCash(d.buckets.filter((b) => b.state === 'current')[0].spent.amount, d.currency),
      top_().querySelector('.ip-bar.ip-current').getAttribute('aria-label'),
    ])`);
    expect(barSaid.includes(`, ${barSpent}`), `the day bar is named ${barSaid}, and the week writes its amount as ${barSpent}`);
    // The last bar that opens is the day the week stands on or the latest one.
    await page.run(`[...top_().querySelectorAll('.ip-bar.open')].at(-1).click()`);
    await sheetOpen(page, 'the day sheet');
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

    for (const [button, list] of [
      ['All categories', 'categories'],
      ['All places', 'places'],
    ]) {
      await tap(page, 'button.ip-all', button);
      await sheetOpen(page, `the ${list}`);
      await page.until(`document.querySelectorAll('#sheet .sx-row').length > 0`, `rows in ${list}`);
      await page.run(`document.querySelector('#sheet .sx-row').click()`);
      await purchasesSheet(page, `a row of ${list}`);
    }

    // The rows on the page itself open the same sheet.
    for (const [list, name] of [['categories', 0], ['places', 1]]) {
      await page.run(`top_().querySelectorAll('.ip-two > div')[${name}].querySelector('button.ip-row').click()`);
      await purchasesSheet(page, `the first of the ${list} on the page`);
    }
    await finished(page);
  });

  await everyLook('insights recap opens from the rings and the lines, by a tap or the keyboard', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    for (const [part, how] of [['.ip-rings', 'click'], ['.ip-lines', 'key']]) {
      if (how === 'click') await page.run(`top_().querySelector('${part}').click()`);
      else {
        await page.run(`top_().querySelector('${part}').focus()`);
        await pressKey(page, 'Enter');
      }
      await page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.recap')`, `the recap from ${part}`);
      expect(await page.run(`document.querySelector('#sheet .recap .sx-rings')?.children.length > 0`), 'the recap has no rings');
      await sheetShut(page);
    }
    await finished(page);
  });

  await everyLook('insights measures a short week against its own budget, above the line when over and below when under', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    // The month opens on a week of three days that overspent its share, then has one a cent inside its own.
    await reshape(page, (path, range, answer) => {
      if (path !== '/api/insights' || range !== 'month') return answer;
      const line = answer.line.amount;
      const short = Math.round((line * 3) / 7);
      const [over, under] = answer.buckets;
      const exact = (amount) => ({ amount, exact: true });
      Object.assign(over, { state: 'over', spent: exact(short + 1000), budget: exact(short), over: exact(1000) });
      Object.assign(under, { state: 'under', spent: exact(line - 1), budget: exact(line), over: null });
      return answer;
    });
    await intoTrends(page);
    await month(page);
    await page.until(`top_().querySelector('.ip-cols').getAnimations({ subtree: true }).length === 0`, 'the bars to rise');
    const seen = await page.run(`(() => {
      const box = top_().querySelector('.ip-bars').getBoundingClientRect();
      const line = top_().querySelector('.ip-budget').getBoundingClientRect().top;
      const bars = [...top_().querySelectorAll('.ip-bar')];
      const topOf = (bar) => Math.min(...[...bar.children].filter((i) => i.getBoundingClientRect().height > 0).map((i) => i.getBoundingClientRect().top));
      const circle = top_().querySelector('.ip-ring circle');
      return {
        over: line - topOf(bars[0]),
        under: line - topOf(bars[1]),
        loose: bars.filter((b) => b.getBoundingClientRect().top < box.top - 0.5 || b.getBoundingClientRect().bottom > box.bottom + 0.5).length,
        rings: [...top_().querySelectorAll('.ip-ring')].slice(0, 2).map((r) => r.getAttribute('class')),
        stroke: getComputedStyle(circle).stroke,
        drawn: circle.getBoundingClientRect().width,
      };
    })()`);
    expect(seen.over > 2, `the bar over its budget stands ${seen.over} pixels above the line`);
    expect(seen.under < -1, `the bar under its budget stands ${seen.under} pixels above the line`);
    expect(seen.loose === 0, `${seen.loose} bars are out of their box`);
    expect(seen.rings.join() === 'ip-ring ip-over,ip-ring ip-under', `the rings are ${seen.rings.join()}`);
    expect(seen.stroke !== 'none' && seen.drawn >= 20, `the over-budget ring draws ${seen.drawn} pixels in ${seen.stroke}`);
    await finished(page);
  });

  await everyLook('insights a day to come with spending dated in it has its bar, which opens its purchases', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    let dated;
    await reshape(page, (path, range, answer) => {
      if (path !== '/api/insights' || range !== 'week') return answer;
      // Today's figures, on the last day of the week.
      const last = answer.buckets.at(-1);
      dated = last.first;
      Object.assign(last, { state: 'future', spent: { amount: 100000, exact: true }, over: { amount: 1000, exact: true } });
      return answer;
    });
    await intoTrends(page);
    const [tag, name, tall, others] = await page.run(`(() => {
      const bars = [...top_().querySelectorAll('.ip-bar')];
      const last = bars.at(-1);
      return [last.tagName, last.getAttribute('aria-label'), last.querySelector('.base').getBoundingClientRect().height,
        bars.filter((b) => b !== last && b.classList.contains('ip-future') && b.tagName === 'BUTTON').length];
    })()`);
    expect(tag === 'BUTTON' && tall > 50 && /1,000(\.00)?, over budget, 19 times the budget$/.test(name), `the bar of ${dated} is a ${tag}, ${tall} pixels, named ${name}`);
    expect(others === 0, `${others} bars of days with nothing dated in them open`);
    await finished(page);
  });

  // The card says what Home says of the budget, to the cent, in the bank's currency and in one of its own.
  for (const [state, as] of [['insights', ''], ['tenge', 'sam']]) {
    await withState(state, as, async (dev) => {
      for (const over of [false, true]) {
        await check(`insights card gives Home's figure of the budget in ${state}${over ? ' for a week that is over' : ''}`, async () => {
          const page = await open(dev.address, phone, false, (page) =>
            page.send('Page.addScriptToEvaluateOnNewDocument', {
              source: `(() => {
                const ask = window.fetch;
                window.fetch = async (...args) => {
                  const answer = await ask(...args);
                  if (!${over} || !String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
                  const body = await answer.json();
                  const { period } = body;
                  period.spent = period.budget + 13767;
                  Object.assign(period.now, { budgetLeft: 0, extra: 5000 });
                  return new Response(JSON.stringify(body), answer);
                };
              })()`,
            }));
          await page.settled();
          const home = await page.run(`document.querySelector('.split :is(.budget, .drained) .n').value`);
          await fromMenu(page, 'Trends', 'Trends');
          await page.until(`!!top_().querySelector('.ip-lines dd')`, 'the card');
          await page.settled();
          const [label, value] = [await textOf(page, '.ip-lines dt'), await textOf(page, '.ip-lines dd')];
          expect(label.startsWith(over ? 'Over budget' : 'Left of the budget'), `the line is ${label}`);
          expect(value.startsWith(home) && !value.includes('~'), `the card reads ${value} where Home reads ${home}`);
          expect(label.includes('Paid from Extra') === over, `the line is ${label}`);
          await fits(page);
          await finished(page);
        });
      }
    });
  }

  await withState('no-rate', '', async (dev) => {
    await check('insights says why its figures stay in the bank’s currency, as the main page does', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const home = await page.run(`document.querySelector('.week .norate').textContent`);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-lines dd')`, 'the card');
      const said = await page.run(`top_().querySelector('.norate').offsetParent && top_().querySelector('.norate').textContent`);
      expect(home && said === home, `Trends says ${said} where the main page says ${home}`);
      await finished(page);
    });
  });

  await everyLook('insights card says Over budget and by how much', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await reshape(page, (path, range, answer) => {
      if (path === '/api/insights') answer.hero.over = { amount: 1234, exact: true };
      return answer;
    });
    await intoTrends(page);
    // A week of the insights that is not the budget's own, so that what is over comes from the insights answer.
    await tap(page, '.segment button', 'Month');
    await page.until(`/Over budget/.test(top_().querySelector('.ip-lines').textContent)`, 'the line');
    const line = await textOf(page, '.ip-lines dd');
    expect(/12\.34/.test(line), `the line reads ${line}`);
    await finished(page);
  });

  await everyLook('insights and the chart over time each fail and try again without the other', 'insights', '', async (dev, size, dark) => {
    for (const [broken, part, working] of [
      ['/api/insights', '.ip-card', `top_().querySelectorAll('.tr-bar').length > 3`],
      ['/api/trends', '.tr-chart', `top_().querySelectorAll('.ip-bar').length > 3 && /\\d/.test(top_().querySelector('.ip-big').textContent)`],
    ]) {
      let down = true;
      const page = await open(dev.address, size, dark);
      await reshape(page, (path, range, answer) => (down && path === broken ? null : answer));
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelector('${part}').textContent.includes('This didn’t load')`, `the failure of ${broken}`);
      await page.until(working, `the other part, without ${broken}`);
      down = false;
      await tap(page, `${part} button`, 'Try again');
      await page.until(`!top_().textContent.includes('This didn’t load') && !!top_().querySelector('.tr-bar') && !!top_().querySelector('.ip-bar')?.offsetParent`, `${broken} on a second try`);
      await finished(page, ['ERR_FAILED']);
    }
  });

  // Holds back the page's requests that match, until release_() is run in the page.
  const holdFetch = (page, pattern) =>
    page.run(`(() => {
      const send = window.fetch;
      const held = [];
      window.release_ = () => {
        window.fetch = send;
        held.splice(0).forEach((go) => go());
      };
      window.fetch = (url, options) =>
        ${pattern}.test(url) ? new Promise((done) => held.push(() => done(send(url, options)))) : send(url, options);
    })()`);
  const BOTH = '/^\\/api\\/(insights|trends)/';
  const release = (page) => page.run('window.release_()');
  // Everything of the figures there is to read or tap, and what says that they are on their way.
  const onShow = (page) =>
    page.run(`({
      drawn: top_().querySelectorAll('.ip-ring, .ip-bar, .ip-row, .tr-bar').length,
      said: ['.ip-sub', '.ip-lines', '.ip-each .ip-hd span', '.ip-where .ip-hd span', '.tr-compare'].map((s) => top_().querySelector(s).textContent).join(''),
      card: top_().querySelector('.ip-card h2').textContent,
      each: top_().querySelector('.ip-each h3').textContent,
      chart: top_().querySelector('.tr-chart').textContent,
      recap: top_().querySelectorAll('.ip-card [role="button"]').length,
    })`);
  const loading = (seen, each) => {
    expect(seen.drawn === 0 && seen.said === '' && seen.recap === 0, `while loading it shows ${quoted(seen)}`);
    expect(seen.card === 'Loading…' && seen.chart === 'Loading…' && seen.each === each, `while loading it reads ${quoted(seen)}`);
  };
  const tops = (page) => page.run(`['.ip-each', '.ip-where', '.tr-over'].map((s) => Math.round(top_().querySelector(s).getBoundingClientRect().top))`);

  await withState('insights', '', async (dev) => {
    await check('insights draws no week again over the month still on its way', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.cap .acct button.me')`, 'the week page');
      await page.settled();
      // The card's own read of the period waits, and so does the month.
      await page.run(`{
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (String(url).includes('/api/insights?range=month')) return new Promise(() => {});
          if (!String(url).includes('/api/period?ago=0')) return send(url, options);
          const answer = await send(url, options);
          await new Promise((done) => (window.letGo_ = done));
          return answer;
        };
      }`);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!window.letGo_ && !!top_().querySelector('.ip-lines dd')`, 'the week');
      await tap(page, '.segment button', 'Month');
      await page.run(`letGo_()`);
      await pause(300);
      const card = await textOf(page, '.ip-card h2');
      expect(card === 'Loading…', `the card reads ${card}`);
      await finished(page);
    });
  });

  await everyLook('insights says it is loading at first, and nothing moves when the figures arrive', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.until(`!!document.querySelector('.cap .acct button.me')`, 'the week page');
    await page.settled();
    await holdFetch(page, BOTH);
    await fromMenu(page, 'Trends', 'Trends');
    await pause(900);
    loading(await onShow(page), 'Each day');
    const before = await tops(page);
    await release(page);
    await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.tr-bar')`, 'the figures');
    await page.settled();
    await pause(900);
    const after = await tops(page);
    expect(after.join() === before.join(), `the sections stood at ${before.join()} and stand at ${after.join()}`);
    await finished(page);
  });

  await everyLook('insights shows none of the week’s figures while the month loads, and keeps their room', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    const before = await tops(page);
    await holdFetch(page, BOTH);
    await tap(page, '.segment button', 'Month');
    await pause(300);
    loading(await onShow(page), 'Each week');
    const during = await tops(page);
    expect(during.join() === before.join(), `the sections stood at ${before.join()} and stand at ${during.join()}`);
    await release(page);
    await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.tr-bar')`, 'the month');
    await finished(page);
  });

  await everyLook('insights shows neither the week’s figures nor the failure while the month is tried again', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = () => {
        window.fetch = (url, options) => {
          window.fetch = send;
          return Promise.reject(new TypeError('offline'));
        };
        return Promise.reject(new TypeError('offline'));
      };
    })()`);
    await tap(page, '.segment button', 'Month');
    await page.until(`top_().textContent.split('This didn’t load').length > 2`, 'both parts to fail');
    await holdFetch(page, BOTH);
    await tap(page, '.ip-card button', 'Try again');
    await tap(page, '.tr-chart button', 'Try again');
    await pause(300);
    expect(!(await textOf(page, '.tr-chart')).includes('This didn’t load'), 'the failure still stands over the chart');
    loading(await onShow(page), 'Each week');
    await release(page);
    await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.tr-bar')`, 'the month');
    await finished(page);
  });

  await everyLook('insights fits a long figure in tenge in its card', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await reshape(page, (path, range, answer) => {
      if (path !== '/api/insights') return answer;
      answer.currency = { code: 'KZT', decimals: 2 };
      answer.hero.spent = { amount: 144591230000, exact: false };
      return answer;
    });
    await intoTrends(page);
    // The month's figure is the insights answer's own, where the week's is the main page's.
    await tap(page, '.segment button', 'Month');
    await page.until(`top_().querySelector('.ip-big').textContent.includes('₸')`, 'the month');
    const shown = await textOf(page, '.ip-big');
    expect(shown === '~₸1,445,912,300', `the figure reads ${shown}`);
    const spill = await page.run(`top_().querySelector('.ip-big').getBoundingClientRect().right - top_().querySelector('.ip-card').getBoundingClientRect().right`);
    expect(spill <= 0.5, `the figure runs ${spill} pixels past its room`);
    await finished(page);
  });

  await everyLook('insights shows spending with no budget line to a household with no budget amount', 'no-budget', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    expect((await textOf(page, '.ip-card h2')) === 'Spent this week', `the card is headed ${await textOf(page, '.ip-card h2')}`);
    expect(await page.run(`!top_().querySelector('.ip-rings').offsetParent`), 'there are rings with nothing to have kept to');
    expect(await page.run(`!top_().querySelector('.ip-budget').offsetParent`), 'a budget line is drawn with no budget');
    await finished(page);
  });

  await everyLook('insights and the chart over time show a purchase left out without being opened again', 'insights', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await intoTrends(page);
    const figures = () =>
      page.run(`[top_().querySelector('.ip-big').textContent, top_().querySelector('.ip-where .ip-hd span').textContent, [...top_().querySelectorAll('.tr-bar')].at(-1).getAttribute('aria-label')]`);
    const before = await figures();
    const id = await page.run(`(async () => {
      const [place] = (await kit.api('GET', '/api/insights?range=week')).places;
      const found = await kit.api('GET', '/api/insights/purchases?range=week&place=' + encodeURIComponent(place.key));
      return found.days[0].purchases[0].id;
    })()`);
    await page.run(`budget.openPurchase(${quoted(id)})`);
    await page.until(`!!document.querySelector('#sheet #exclude-switch')`, 'the purchase');
    await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
    await page.until(`top_().querySelector('.ip-where .ip-hd span').textContent !== ${quoted(before[1])}`, 'the total to change');
    await page.settled();
    const after = await figures();
    expect(after.every((said, i) => said !== before[i]), `the page read ${before.join(' | ')} and reads ${after.join(' | ')}`);
    await sheetShut(page);
    await finished(page);
  });

  // One look is enough for what does not turn on the size or the colours.
  const once = (name, state, work, day) => withState(state, '', (dev) => check(name, () => work(dev)), day);

  await once('insights an amount that rounds to nothing has no minus sign', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    const said = await page.run(`(() => {
      const euro = { code: 'EUR', decimals: 2 };
      const none = { code: '', decimals: 2 };
      return [kit.cash(-30, euro, true), kit.cash(-30, none, true), kit.cash(-0, euro), kit.wholeCash(-0, none), kit.cash(-150, euro, true)];
    })()`);
    expect(said.join(' ') === '€0 0 €0.00 0 −€1', said.join(' '));
    await finished(page);
  });

  await once('insights a bar past twice its budget is cut and says how many times over it is', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    await reshape(page, (path, range, answer) => {
      if (path !== '/api/insights' || range !== 'week') return answer;
      const exact = (amount) => ({ amount, exact: true });
      [3.2, 2, 12.4].forEach((n, i) =>
        Object.assign(answer.buckets[i], { state: 'over', budget: exact(5000), spent: exact(5000 * n), over: exact(5000 * (n - 1)) }));
      return answer;
    });
    await intoTrends(page);
    await page.until(`top_().querySelector('.ip-cols').getAnimations({ subtree: true }).length === 0`, 'the bars to rise');
    const seen = await page.run(`[...top_().querySelectorAll('.ip-bar')].slice(0, 3).map((bar) => {
      const tag = bar.querySelector('.ip-times');
      const top = bar.querySelector('.top');
      return {
        tag: tag?.textContent ?? '',
        above: tag ? top.getBoundingClientRect().top - tag.getBoundingClientRect().bottom : null,
        cut: getComputedStyle(top).maskImage !== 'none',
        said: bar.getAttribute('aria-label'),
      };
    })`);
    expect(seen.map((b) => b.tag).join() === '3.2×,,12×', `the bars are tagged ${quoted(seen.map((b) => b.tag))}`);
    expect(seen.map((b) => b.cut).join() === 'true,false,true', `the bars are cut ${seen.map((b) => b.cut)}`);
    expect(seen[0].above >= 0 && seen[2].above >= 0, `the tags stand ${seen[0].above} and ${seen[2].above} pixels above their bars`);
    expect(seen[0].said.endsWith(', over budget, 3.2 times the budget'), `the bar is named ${seen[0].said}`);
    await finished(page);
  });

  for (const spent of [0, 26000]) {
    await once(`insights the piggy stands on today’s bar and not in front of it with ${spent ? 'far too much' : 'nothing'} spent`, 'insights', async (dev) => {
      const page = await open(dev.address, phone);
      await reshape(page, (path, range, answer) => {
        if (path !== '/api/insights' || range !== 'week') return answer;
        const exact = (amount) => ({ amount, exact: true });
        const today = answer.buckets.find((b) => b.state === 'current');
        Object.assign(today, { spent: exact(spent), budget: exact(5200), over: spent ? exact(spent - 5200) : null });
        return answer;
      });
      await intoTrends(page);
      await page.until(`!!document.querySelector('.pet[data-at=trends]')`, 'the piggy');
      await page.settled();
      await pause(1500);
      // The drawing's lowest point, its shadow with it, against the top of what it stands on.
      const [low, top, tall] = await page.run(`(() => {
        const pet = document.querySelector('.pet[data-at=trends]');
        const drawn = [...pet.shadowRoot.querySelectorAll('path, ellipse, circle, rect')]
          .filter((e) => !e.closest('[data-p=fx], defs, pattern') && getComputedStyle(e).visibility !== 'hidden')
          .map((e) => e.getBoundingClientRect())
          .filter((r) => r.width && r.height);
        const bar = top_().querySelector('.ip-bar.ip-current');
        const first = [...bar.querySelectorAll('i')].find((i) => i.offsetHeight > 1);
        return [Math.max(...drawn.map((r) => r.bottom)), first.getBoundingClientRect().top, bar.querySelector('.base').offsetHeight];
      })()`);
      expect(low <= top + 0.5, `the piggy reaches ${low - top} pixels below the top of today's bar`);
      expect(tall >= 10, `today's bar is ${tall} pixels high under the piggy`);
      await finished(page);
    });
  }

  await once('insights the two lists stand one under the other at 320, and no name is broken in a word', 'insights', async (dev) => {
    for (const width of [320, 390]) {
      const page = await open(dev.address, { width, height: 844 });
      await reshape(page, (path, range, answer) => {
        if (path !== '/api/insights') return answer;
        answer.categories[0].name = 'Extraordinarilyunbreakableword';
        answer.categories[0].change = 338;
        answer.categories[1].name = 'Entertainment and going out';
        return answer;
      });
      await intoTrends(page);
      const seen = await page.run(`(() => {
        const [cats, places] = [...top_().querySelectorAll('.ip-two > div')].map((d) => d.getBoundingClientRect());
        const broken = [];
        for (const name of top_().querySelectorAll('.ip-cats .ip-name')) {
          for (const word of name.firstChild.data.matchAll(/\\S+/g)) {
            const range = document.createRange();
            range.setStart(name.firstChild, word.index);
            range.setEnd(name.firstChild, word.index + word[0].length);
            if (new Set([...range.getClientRects()].map((r) => r.top)).size > 1) broken.push(word[0]);
          }
        }
        const spill = Math.max(...[...top_().querySelectorAll('.ip-cats .ip-sum > *')].map((e) => e.getBoundingClientRect().right - cats.right));
        return { under: places.top >= cats.bottom, beside: places.left >= cats.right, broken, spill };
      })()`);
      expect(width === 320 ? seen.under : seen.beside, `at ${width} the places stand ${seen.under ? 'under' : 'beside'} the categories`);
      expect(!seen.broken.length, `at ${width} broken across lines: ${seen.broken}`);
      expect(seen.spill <= 0.5, `at ${width} a sum runs ${seen.spill} pixels out of its column`);
      await finished(page);
    }
  });

  await once('insights a week seen in part has a narrow bar that names its days', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    await month(page);
    await page.until(`top_().querySelector('.ip-cols').getAnimations({ subtree: true }).length === 0`, 'the bars to rise');
    const weeks = await page.run(`kit.api('GET', '/api/insights?range=month').then((d) => d.buckets)`);
    const seen = await page.run(`[...top_().querySelectorAll('.ip-bar')].map((b, i) => [
      b.querySelector('.base').getBoundingClientRect().width,
      top_().querySelectorAll('.ip-labels span')[i].textContent,
      b.getAttribute('aria-label'),
    ])`);
    const whole = Math.max(...seen.map(([width]) => width));
    let parts = 0;
    for (const [i, b] of weeks.entries()) {
      const days = (Date.parse(b.last) - Date.parse(b.first)) / 86400000 + 1;
      if (days >= 7) continue;
      parts++;
      const [width, label, spoken] = seen[i];
      const named = days === 1 ? `${Number(b.first.slice(8))}` : `${Number(b.first.slice(8))}–${Number(b.last.slice(8))}`;
      expect(width < whole * 0.6 && label === named && spoken.includes(`${days} day`), `the bar of ${days} days is ${width} wide of ${whole}, labelled ${label}, said as ${spoken}`);
    }
    expect(parts > 0, 'the month has no part week');
    await finished(page);
    // A month that divides into whole weeks has no part week.
  }, '2026-12-27');

  await once('insights the month’s rings and lines open no recap', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    await month(page);
    for (const part of ['.ip-rings', '.ip-lines']) {
      expect(await page.run(`!top_().querySelector('${part}').hasAttribute('role')`), `${part} is a button`);
      await page.run(`top_().querySelector('${part}').click()`);
    }
    await pause(400);
    expect(await page.run(`document.getElementById('sheet').hidden`), 'a recap opened from the month');
    await finished(page);
  });

  for (const [state, heading] of [['insights', 'Over time'], ['month', 'Over time · by budget month']]) {
    await once(`insights the switch says Week and the chart’s heading its rhythm in the state ${state}`, state, async (dev) => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await intoTrends(page);
      const [said, high] = await page.run(`[[...top_().querySelectorAll('.segment button')].map((b) => b.textContent).join(), top_().querySelector('.segment button').getBoundingClientRect().height]`);
      expect(said === 'Week,Month' && high < 50, `the switch reads ${said}, ${high} pixels high`);
      expect((await textOf(page, '.tr-over h3')) === heading, `the chart is headed ${await textOf(page, '.tr-over h3')}`);
      await finished(page);
    });
  }

  await once('insights with no budget does not repeat what was spent', 'no-budget', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    const [rings, rows, total] = await page.run(`[
      !!top_().querySelector('.ip-rings').offsetParent,
      [...top_().querySelectorAll('.ip-lines > div')].filter((r) => r.offsetParent).map((r) => r.firstElementChild.textContent).join(),
      !!top_().querySelector('.ip-where .ip-hd span').textContent,
    ]`);
    expect(!rings && !rows.includes('Spent so far') && total, `the card keeps ${rows}, rings ${rings}`);
    await finished(page);
  });

  await once('trends say how a bar compares in a row, and mark in the key what the arrow means', 'trends', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    await page.until(`top_().querySelectorAll('.tr-bar').length > 3`, 'the bars');
    const pick = (i) => page.run(`(() => {
      [...top_().querySelectorAll('.tr-bar')].at(${i}).click();
      const card = top_().querySelector('.tr-compare');
      return { said: card.querySelector('p')?.textContent || '', row: [...card.querySelectorAll('.tr-vs li > *')].map((e) => e.textContent).join(' | ') };
    })()`);
    const running = await pick(-1);
    expect(!running.said && /^Left \| €[\d,]+$/.test(running.row), `the week so far reads ${quoted(running)}`);
    const over = await page.run(`[...top_().querySelectorAll('.tr-bar')].findIndex((b) => /over budget/.test(b.getAttribute('aria-label')))`);
    const past = await pick(over);
    expect(!past.said && /^Over budget \| €[\d,]+$/.test(past.row), `a week over its budget reads ${quoted(past)}`);
    expect((await page.run(`top_().querySelector('.tr-key').textContent`)).includes('▲ over'), 'the key does not say what the arrow means');
    await tap(page, 'button.chip', 'Groceries');
    await page.until(`/average/.test(top_().querySelector('.tr-vs')?.textContent || '')`, 'Groceries against its average');
    const one = await pick(1);
    expect(!one.said && /^vs average €[\d,]+ \| ([+−]€[\d,]+|about the same)$/.test(one.row), `a week of one category reads ${quoted(one)}`);
    await finished(page);
  });

  await once('trends give a running month under a weekly budget no Left row', 'trends', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    await month(page);
    await page.until(`top_().querySelector('.tr-chart').getAttribute('aria-busy') !== 'true' && /^[A-Z][a-z]+/.test(top_().querySelector('.tr-lab')?.textContent || '')`, 'the months');
    const pick = (i) => page.run(`(() => {
      [...top_().querySelectorAll('.tr-bar')].at(${i}).click();
      return [top_().querySelector('.tr-head').textContent, ...[...top_().querySelectorAll('.tr-vs li > *')].map((e) => e.textContent)].join(' | ');
    })()`);
    const running = await pick(-1);
    expect(running.includes('so far') && !running.includes('| Left'), `the month so far reads ${running}`);
    await finished(page);
  });

  await once('trends say a week so far is over its budget by less than a unit', 'trends', async (dev) => {
    const page = await open(dev.address, phone);
    await reshape(page, (path, by, answer) => {
      if (path !== '/api/trends') return answer;
      const bar = answer.bars.at(-1);
      Object.assign(bar, { total: bar.compare.against + 40, over: true });
      Object.assign(bar.compare, { total: bar.total, diff: 40, same: true });
      return answer;
    });
    await intoTrends(page);
    await page.run(`[...top_().querySelectorAll('.tr-bar')].at(-1).click()`);
    const row = await page.run(`[...top_().querySelectorAll('.tr-vs li > *')].map((e) => e.textContent).join(' | ')`);
    expect(row === 'Over budget | €0.40', `the week so far reads ${quoted(row)}`);
    await finished(page);
  });

  await once('trends say nothing of a comparison there is none for', 'trends', async (dev) => {
    const page = await open(dev.address, phone, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const ask = window.fetch;
          window.fetch = async (...args) => {
            const answer = await ask(...args);
            if (!String(args[0]?.url || args[0]).includes('/api/trends')) return answer;
            const body = await answer.json();
            for (const bar of body.bars) bar.compare = { total: bar.total };
            return new Response(JSON.stringify(body), answer);
          };
        })()`,
      }));
    await intoTrends(page);
    await page.until(`!!top_().querySelector('.tr-head')`, 'the card');
    const text = await page.run(`top_().querySelector('.tr-compare').textContent`);
    expect(!/Nothing to compare|So far\./.test(text) && (await page.run(`!top_().querySelector('.tr-compare :is(p, ul)')`)), `it reads ${text}`);
    await finished(page);
  });

  await once('trends keep the piggy under the header while the page scrolls', 'trends', async (dev) => {
    const page = await open(dev.address, phone);
    await intoTrends(page);
    await page.until(`!!document.querySelector('.pet[data-at=trends]')`, 'the piggy');
    await page.settled();
    const top = await page.run(`(() => {
      const pet = document.querySelector('.pet[data-at=trends]');
      const lead = top_().querySelector('.lead');
      let scroller = pet.parentElement;
      while (scroller.scrollHeight <= scroller.clientHeight || getComputedStyle(scroller).overflowY === 'visible') scroller = scroller.parentElement;
      scroller.scrollTop += pet.getBoundingClientRect().top - lead.getBoundingClientRect().top - 30;
      const over = [...lead.parentElement.querySelectorAll('.pet')];
      return over.map((p) => [getComputedStyle(p).zIndex, getComputedStyle(lead).zIndex].map(Number));
    })()`);
    expect(top.length && top.every(([pet, lead]) => pet < lead), `the piggy and the header stack as ${quoted(top)}`);
    await finished(page);
  });

  // ---- Search

  const opened = async (dev) => {
    const page = await open(dev.address, phone);
    await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the week page');
    await page.settled();
    await page.run(`document.querySelector('.lookup').click()`);
    return page;
  };
  const found = `!!top_().querySelector('.srch-list li') && !top_().querySelector('.srch-line').hidden`;
  const focused = (page) => page.run(`document.activeElement.id || document.activeElement.tagName`);

  await once('search has the blue bar only where its card is hidden', 'search', async (dev) => {
    const page = await open(dev.address, phone);
    const has = `!!top_().querySelector('.srch.banded > .lead > .lead-sky')`;
    const resize = (size) =>
      page.send('Emulation.setDeviceMetricsOverride', { ...size, deviceScaleFactor: 1, mobile: false });
    await page.until(`!!budget.view.page`, 'the app');
    await page.run(`budget.push('search')`);
    expect(await page.run(has), 'no bar on a phone');
    await resize(computer);
    await page.until(`!(${has}) && !top_().querySelector('.lead-sky')`, 'no bar beside the card');
    await resize(phone);
    await page.until(has, 'the bar again on a phone');
    await finished(page);
  });

  await once('search is ready to type when it opens, and not when a purchase leads back', 'search', async (dev) => {
    const page = await opened(dev);
    expect((await focused(page)) === 'search-q', `the focus is on ${await focused(page)}`);
    await page.until(found, 'purchases');
    await page.settled();
    await page.run(`(() => { const row = top_().querySelector('.srch-list button.buy'); row.focus(); row.click(); })()`);
    await page.until(`!!document.querySelector('#sheet #exclude-switch')`, 'the purchase');
    await pressKey(page, 'Escape');
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
    expect((await focused(page)) !== 'search-q', 'the field took the focus back');
    await finished(page);
  });

  await once('search shows no old total when a search fails, and brings it back', 'search', async (dev) => {
    const page = await opened(dev);
    await page.until(found, 'purchases');
    const totals = () => page.run(`[top_().querySelector('.srch-line').hidden, top_().querySelector('.srch-fig').textContent, top_().querySelectorAll('.srch-share').length, top_().querySelector('.deck-fig .what').textContent.trim()]`);
    const before = await totals();
    await page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) => {
        if (!String(url).startsWith('/api/search')) return send(url, options);
        window.fetch = send;
        return Promise.reject(new TypeError('offline'));
      };
    })()`);
    await type(page, 'harbour');
    await page.until(`top_().textContent.includes('This didn’t load')`, 'the failure');
    const failed = await totals();
    expect(failed[0] && failed[1] !== before[1] && failed[2] === 0 && failed[3] === '', `it still shows ${quoted(failed)}`);
    await tap(page, '.srch-results button', 'Try again');
    await page.until(found, 'the totals again');
    await finished(page);
  });

  await once('search says its total is what was spent', 'search', async (dev) => {
    const page = await opened(dev);
    await page.until(found, 'purchases');
    const said = await page.run(`top_().querySelector('.srch-line').textContent`);
    expect(/ spent · \d+ transactions/.test(said), `the line reads ${said}`);
    const since = await page.run(`top_().querySelector('.deck-head small').textContent`);
    expect(since.startsWith('Every transaction'), `the card says ${since}`);
    await finished(page);
  });

  await once('search that finds nothing offers to clear the search, in no sentence', 'search', async (dev) => {
    const page = await opened(dev);
    await page.until(found, 'purchases');
    await page.run(`[...top_().querySelectorAll('.chips .chip')].at(-1).click()`);
    await page.run(`(() => { const field = top_().querySelector('#search-q'); field.value = 'zzzz'; field.dispatchEvent(new Event('input', { bubbles: true })); })()`);
    await page.until(`top_().querySelector('.none h3')?.offsetParent`, 'nothing found');
    const none = await page.run(`top_().querySelector('.none').textContent`);
    expect(none === 'Nothing matchesClear', `it reads ${none}`);
    await page.run(`top_().querySelector('.none .btn').click()`);
    await page.until(found, 'purchases again');
    const [typed, pressed] = await page.run(`[top_().querySelector('#search-q').value, top_().querySelectorAll('.chips [aria-pressed=true]').length]`);
    expect(!typed && !pressed, `after Clear the field holds ${quoted(typed)} and ${pressed} filters are on`);
    await finished(page);
  });

  await once('search puts the chosen filters first, keeps the focus on the one pressed and clears them all', 'search', async (dev) => {
    const page = await opened(dev);
    await page.until(found, 'purchases');
    const row = () => page.run(`[...top_().querySelectorAll('.chips .chip')].map((c) => c.textContent)`);
    const start = await row();
    expect(start[0].endsWith('or more') && !start.includes('Clear'), `the row starts ${quoted(start)}`);
    const last = start.at(-1);
    await page.run(`(() => { const chip = [...top_().querySelectorAll('.chips .chip')].at(-1); chip.focus(); chip.click(); })()`);
    const chosen = await row();
    expect(chosen[0] === 'Clear' && chosen[1] === last && chosen[2] === start[0], `after ${last} the row is ${quoted(chosen)}`);
    expect((await page.run(`document.activeElement.textContent`)) === last, 'the focus left the chip that was pressed');
    await tap(page, '.chips button', 'Clear');
    expect(quoted(await row()) === quoted(start), `after Clear the row is ${quoted(await row())}`);
    expect(await page.run(`!top_().querySelector('.chips [aria-pressed="true"]')`), 'a chip is still pressed');
    await finished(page);
  });

  await once('search rows add up to the total where part of it is nobody’s, in both currencies', 'tenge', async (dev) => {
    const set = await open(dev.address, phone);
    // An exchange of money has no payer, and can be counted by hand.
    await set.run(`(async () => {
      const { rows } = await kit.api('GET', '/api/search?q=exchanged+to+kzt');
      const exchange = rows.find((one) => one.kind === 'exchange' && one.as === 'spending' && !one.private);
      await kit.api('PUT', '/api/purchases/' + encodeURIComponent(exchange.id) + '/excluded', { excluded: false });
    })()`);
    // Every row's figure and the total above them, as numbers, from the card on a computer and the line on a phone.
    const figures = (page, wide) =>
      page.run(`(() => {
        const number = (text) => (text.includes('−') || text.includes('-') ? -1 : 1) * Number(text.replace(/[^0-9.]/g, ''));
        const rows = [...top_().querySelectorAll('${wide ? '.srch-share' : '.srch-each span'}')].map((row) => {
          const said = row.textContent.match(/^(.*?) ?([−-]?[€₸].*)$/) ?? ['', row.querySelector('span:not(.av, .srch-noface)')?.textContent, row.querySelector('b')?.textContent];
          return [(row.querySelector('span:not(.av, .srch-noface)')?.textContent ?? said[1]), number(row.querySelector('b')?.textContent ?? said[2])];
        });
        return { total: number(top_().querySelector('${wide ? '.srch-fig' : '.srch-line b'}').textContent), rows };
      })()`);
    const addUp = async (page, wide, what) => {
      const { total, rows } = await figures(page, wide);
      const sum = rows.reduce((all, [, n]) => all + Math.round(n * 100), 0);
      expect(sum === Math.round(total * 100), `${what}: ${quoted(rows)} against ${total}`);
      return rows.map(([name]) => name);
    };
    for (const currency of ['', 'KZT']) {
      await set.run(`(async () => {
        const { me } = await kit.api('GET', '/api/period?ago=0');
        await kit.api('PATCH', '/api/people/' + me, { currency: '${currency}' });
      })()`);
      for (const [size, wide] of [[phone, false], [{ width: 1280, height: 800 }, true]]) {
        const page = await open(dev.address, size);
        await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the week page');
        await page.settled();
        await page.run(`document.querySelector('.lookup').click()`);
        await page.until(found.replace(" && !top_().querySelector('.srch-line').hidden", wide ? '' : " && !top_().querySelector('.srch-line').hidden"), 'purchases');
        const names = await addUp(page, wide, `${currency} at ${size.width}`);
        expect(names.join() === 'Alex,Sam,Nobody’s', `the rows are ${names}`);
        if (wide) expect(await page.run(`!!top_().querySelector('.srch-share:last-child .srch-noface svg')`), 'no card stands where a face would');
        const before = await page.run(`top_().querySelector('.srch-line').textContent`);
        await type(page, 'exchanged to kzt');
        await page.until(`top_().querySelector('.srch-line').textContent !== ${quoted(before)}`, 'the filtered total');
        expect((await addUp(page, wide, `the exchange in ${currency}`)).join() === 'Nobody’s', 'the filter lost what is nobody’s');
        await type(page, '');
        await page.until(`top_().querySelector('.srch-line').textContent === ${quoted(before)}`, 'every purchase again');
                await tap(page, '.chips button', 'Alex');
        await page.until(`top_().querySelector('.srch-line').textContent !== ${quoted(before)}`, 'the total of one person');
        expect((await addUp(page, wide, `Alex in ${currency}`)).join() === 'Alex', 'a person’s chip leaves what is nobody’s');
        // A person whose refunds come to more than they spent still has a row.
        await page.run(`(() => {
          const send = window.fetch;
          window.fetch = async (url, options) => {
            const answer = await send(url, options);
            if (!String(url).startsWith('/api/search')) return answer;
            const found = await answer.json();
            found.persons.find((one) => one.total).total = -500;
            return new Response(JSON.stringify(found), answer);
          };
        })()`);
        await tap(page, '.chips button', 'Alex');
        await page.until(`top_().querySelector('.srch-line').textContent.includes('Nobody')`, 'the answer with less than nothing');
        expect((await addUp(page, wide, `a minus in ${currency}`)).includes('Alex'), 'a sum below nothing has no row');
        await finished(page);
      }
    }
  });

  await once('insights an amount below nothing has a minus sign and is not marked as about', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    await reshape(page, (path, range, answer) => {
      if (path === '/api/trends') return answer;
      for (const place of answer.places) place.amount = -401900;
      answer.exact = false;
      return answer;
    });
    await intoTrends(page);
    const text = await page.run(`top_().innerText`);
    expect(text.includes('−€4,019') && !/~\s*[-−]|-€/.test(text), `the places read ${text.match(/.{0,40}4,019.{0,40}/)?.[0]}`);
    await finished(page);
  });

  await once('insights a figure of 0 is not marked as about', 'insights', async (dev) => {
    const page = await open(dev.address, phone);
    // Every translated or pro-rated amount comes to nothing: one of them to less than half a unit.
    const nothing = (value) => {
      if (Array.isArray(value)) return value.map(nothing);
      if (!value || typeof value !== 'object') return value;
      const out = Object.fromEntries(Object.entries(value).map(([key, one]) => [key, nothing(one)]));
      if ('exact' in out) out.exact = false;
      for (const key of ['amount', 'total']) if (typeof out[key] === 'number') out[key] = 0;
      return out;
    };
    await reshape(page, (path, range, answer) => {
      if (path === '/api/trends') return answer;
      const out = nothing(answer);
      if (out.hero) out.hero.average = { amount: 40, exact: false };
      return out;
    });
    await intoTrends(page);
    const said = () =>
      page.run(`[top_().innerText, ...[...top_().querySelectorAll('[aria-label]')].map((e) => e.getAttribute('aria-label')), document.querySelector('#sheet:not([hidden]) .panel')?.innerText ?? ''].join(' ')`);
    const about = /~\s*[€$₸]?0(?![\d.,])/;
    for (const range of ['week', 'month']) {
      if (range === 'month') await month(page);
      const text = await said();
      expect(/[€$₸]0(?![\d.,])/.test(text) && !about.test(text), `the ${range} reads ${text.match(about)?.input.slice(0, 600)}`);
    }
    await tap(page, 'button.ip-all', 'All categories');
    await sheetOpen(page, 'the categories');
    const sheet = await said();
    expect(!about.test(sheet), `the sheet reads ${sheet.slice(-300)}`);
    await sheetShut(page);
    await finished(page);
  });

  // Jamie sees the current budget week only, so the month began before the first day Jamie may see.
  await withState('usual', 'jamie', async (dev) => {
    await check('insights say since when to someone who does not see the whole month, and leave the empty chart out', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-bar') && !!top_().querySelector('.tr-bar')`, 'the figures');
      await tap(page, '.segment button', 'Month');
      await page.until(`top_().querySelector('.ip-each h3').textContent === 'Each week'`, 'the month');
      await page.settled();
      const since = await page.run(`(async () => kit.day((await kit.api('GET', '/api/insights?range=month')).hero.since, { day: 'numeric', month: 'short' }))()`);
      expect((await textOf(page, '.ip-card h2')) === `Spent since ${since}`, `the card reads ${await textOf(page, '.ip-card h2')}`);
      expect(!/Average week/.test(await textOf(page, '.ip-lines')), `six days are averaged as a week: ${await textOf(page, '.ip-lines')}`);
      await page.until(`top_().querySelector('.tr-over').hidden`, 'no chart over time with no whole month');
      await tap(page, 'button.ip-all', 'All categories');
      await sheetOpen(page, 'the categories');
      const sub = await page.run(`document.querySelector('#sheet .sx-sub').textContent`);
      expect(sub === `Since ${since}`, `the sheet says ${sub}`);
      await sheetShut(page);
      await tap(page, '.segment button', 'Week');
      await page.until(`!top_().querySelector('.tr-over').hidden && !!top_().querySelector('.tr-bar')`, 'the week seen');
      await finished(page);
    });
  });

  // The line under the chart leads to the purchases behind it.
  await withState('trends', 'alex', async (dev) => {
    await check('insights the line of a category under the chart opens that bar’s purchases by day', async () => {
      const page = await open(dev.address, phone);
      await intoTrends(page);
      await month(page);
      await tap(page, '.chip', 'Groceries');
      await page.until(`/Groceries/.test(top_().querySelector('.tr-head').textContent)`, 'Groceries');
      for (const running of [false, true]) {
        const bar = running ? -1 : -2;
        await page.run(`[...top_().querySelectorAll('.tr-bar')].at(${bar}).click()`);
        const total = await page.run(`[...top_().querySelectorAll('.tr-bar')].at(${bar}).querySelector('.tr-amt').textContent`);
        await page.run(`top_().querySelector('button.tr-head').click()`);
        await sheetOpen(page, 'the purchases');
        const sheet = await page.run(`({
          title: document.querySelector('#sheet-title').textContent,
          big: document.querySelector('#sheet .sx-big').textContent,
          sub: document.querySelector('#sheet .sx-sub').textContent,
          days: document.querySelectorAll('#sheet .sx-day').length,
        })`);
        const whole = (text) => Math.round(Number(text.replace(/[^\d.]/g, '')));
        expect(sheet.title === 'Groceries' && /^[A-Z][a-z]{2,8}$/.test(sheet.sub) && sheet.days > 0 && whole(sheet.big) === whole(total), `the sheet ${quoted(sheet)} against ${total}`);
        await sheetShut(page);
      }
      await finished(page);
    });
  });

  function type(page, text) {
    return page.run(`(() => {
      const input = top_().querySelector('#search-q');
      input.value = ${quoted(text)};
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
  }
}
