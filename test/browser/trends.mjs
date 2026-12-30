// Trends: the bars over time, the average they are compared with, and the focus across redraws.
export default async function trends({
  withState, everyLook, check, open, finished, reload, phone, computer, fits, expect, tap, snap, pause, quoted, fromMenu, ask, asJson, printsMissing, zeroMoney, small,
}) {
  // ---- trends

  // every bar is wide enough to tap, and its label stays under it.
  async function barsFit(page) {
    const shape = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.getBoundingClientRect().width, b.querySelector('.tr-lab').scrollWidth - b.querySelector('.tr-lab').clientWidth])`);
    expect(shape.every(([width]) => width >= 30), `a bar is under 30px wide: ${shape.map(([w]) => Math.round(w))}`);
    // a bar drawn over its budget is as wide as the rest, and its column is no wider than its neighbours'
    const fills = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.getBoundingClientRect().width, b.querySelector('.tr-fill').getBoundingClientRect().width])`);
    const widest = Math.max(...fills.map(([bar]) => bar));
    expect(fills.every(([bar, fill]) => fill <= bar + 0.5 && widest - bar <= 1), `the bars and their fills are ${fills.map(([b, f]) => `${Math.round(b)}/${Math.round(f)}`)}`);
    expect(shape.every(([, spill]) => spill <= 0), 'a bar’s label spills over its neighbour');
  }
  // the bar still running is named as the page calls it, or “So far” where that does not fit, within its own room
  async function namedSoFar(page, called) {
    await pause(100);
    const [said, spoken, spill] = await page.run(`(() => {
      const bar = [...top_().querySelectorAll('.tr-bar')].at(-1);
      const label = bar.querySelector('.tr-lab');
      return [label.textContent, bar.getAttribute('aria-label'), Math.max(label.scrollWidth - label.clientWidth, label.scrollHeight - label.clientHeight)];
    })()`);
    expect((said === called || said === 'So far') && spill <= 0, `the running bar is labelled “${said}”, spilling ${spill}`);
    expect(/so far/.test(spoken), `a screen reader hears ${spoken}`);
  }
  // every bar that has a budget carries its own dashed tick across it, at the height of that budget against the bar's own figure
  async function ticksAlign(page, by) {
    const { bars } = await asJson(page, `/api/trends?by=${by}`);
    await pause(600);
    const found = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => {
      const tick = b.querySelector('.tr-tick');
      const [box, fill] = [b, b.querySelector('.tr-fill')].map((e) => e.getBoundingClientRect());
      if (!tick) return null;
      const line = tick.getBoundingClientRect();
      return { across: line.left >= box.left - 4 && line.right <= box.right + 4, up: fill.bottom - line.bottom, fill: fill.height };
    })`);
    expect(found.length === bars.length, `${found.length} bars drawn for ${bars.length}`);
    bars.forEach((bar, i) => {
      if (bar.line == null) return expect(found[i] === null, `a bar with no budget has a tick (${by} ${i})`);
      expect(found[i]?.across, `the tick of bar ${i} does not lie across it`);
      if (bar.total > 0 && found[i].fill >= 20) {
        const wanted = (found[i].fill * bar.line) / bar.total;
        expect(Math.abs(found[i].up - wanted) <= 3, `the tick of bar ${i} is ${found[i].up.toFixed(1)}px up, not ${wanted.toFixed(1)}`);
      }
    });
    expect(bars.some((bar) => bar.line != null), `no ${by} has a budget to draw`);
  }
  // the newest budget's figure sits above the chart, inside its width, and touches no bar, amount or ▲ mark
  async function keyClear(page) {
    await pause(600);
    const found = await page.run(`(() => {
      const chart = top_().querySelector('.tr-chart');
      const key = top_().querySelector('.tr-key')?.getBoundingClientRect();
      if (!key) return null;
      const box = (r) => ({ left: r.left, right: r.right, top: r.top, bottom: r.bottom });
      const others = [];
      for (const bar of chart.querySelectorAll('.tr-bar')) {
        const fill = bar.querySelector('.tr-fill');
        const f = fill.getBoundingClientRect();
        others.push(['bar', box(f)]);
        const amount = bar.querySelector('.tr-amt');
        if (amount.offsetParent) others.push(['amount', box(amount.getBoundingClientRect())]);
        if (fill.classList.contains('above')) others.push(['mark', { left: f.left, right: f.right, top: f.top - 35, bottom: f.top - 24 }]);
      }
      const c = chart.getBoundingClientRect();
      const chips = top_().querySelector('.chips').getBoundingClientRect();
      if (key.top < chips.bottom + 4) others.push(['row of chips', box(chips)]);
      const hit = others.find(([, o]) => key.left < o.right && o.left < key.right && key.top < o.bottom && o.top < key.bottom);
      return { inside: key.left >= c.left - 0.5 && key.right <= c.right + 0.5, hit: hit?.[0] || null, marks: others.filter(([what]) => what === 'mark').length };
    })()`);
    expect(found, 'the chart has no budget figure above it');
    expect(found.inside, 'the budget figure spills outside the chart');
    expect(!found.hit, `the budget figure lies over a ${found.hit}`);
    return found;
  }
  // the comparison of each bar tapped in turn, with nothing printed as a missing value
  async function everyBarCompares(page) {
    const count = await page.run(`top_().querySelectorAll('.tr-bar').length`);
    for (let i = 0; i < count; i++) {
      await page.run(`top_().querySelectorAll('.tr-bar')[${i}].click()`);
      const text = await page.run(`top_().innerText`);
      const missing = text.match(new RegExp(`.{0,40}${printsMissing.source}.{0,20}`, 's'));
      expect(!missing, `the comparison of bar ${i} prints a missing value: ${missing?.[0]}`);
    }
  }

  await everyLook('trends switch between weeks and months and pick a category, and a bar compares with the average', 'trends', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await fromMenu(page, 'Trends', 'Trends');
    await page.until(`top_().querySelectorAll('.tr-bar').length > 3`, 'the bars');
    await page.settled();
    const text = await page.run(`top_().innerText`);
    for (const word of ['Week', 'Month', 'Over time', 'All', 'Groceries', 'Budget €', 'Against the average week']) {
      expect(text.includes(word), `Trends lacks “${word}”: ${text.slice(0, 200)}`);
    }
    expect(!/Counted spending|striped|Tap a bar/.test(text), 'the chart is explained in sentences');
    const weeks = await page.run(`top_().querySelectorAll('.tr-bar').length`);
    await namedSoFar(page, 'This week');
    await barsFit(page);
    // an amount stands over each bar, and fits its width
    const amounts = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.querySelector('.tr-amt').textContent, !!b.querySelector('.tr-amt').offsetParent, b.querySelector('.tr-amt').scrollWidth - b.clientWidth])`);
    expect(amounts.every(([said, shown, spill]) => /^€[\d,]+$/.test(said) && shown && spill <= 0), `the amounts over the bars read ${JSON.stringify(amounts)}`);
    await ticksAlign(page, 'week');
    expect((await keyClear(page)).marks > 0, 'no bar is over its budget to check the figure against');
    await everyBarCompares(page);
    // the bar of the week so far is compared against the average of the others, and says so
    await page.run(`top_().querySelectorAll('.tr-bar')[${weeks - 1}].click()`);
    expect(await page.run(`top_().querySelector('.tr-cap')?.textContent`) === 'So far, against the average week', `the week so far is headed “${await page.run(`top_().querySelector('.tr-cap')?.textContent`)}”`);
    await fits(page);
    const tiny = await small(page);
    expect(!tiny.length, `targets under 44px: ${tiny}`);
    await snap(page, 'trends');
    const head = () => page.run(`top_().querySelector('.tr-head').textContent`);
    const first = await head();
    await page.run(`top_().querySelectorAll('.tr-bar')[1].click()`);
    expect((await head()) !== first && (await page.run(`top_().querySelectorAll('.tr-bar')[1].getAttribute('aria-pressed')`)) === 'true', 'a tapped bar is not compared');
    await tap(page, '.segment button', 'Month');
    await page.until(`top_().querySelectorAll('.tr-bar').length !== ${weeks} && /^[A-Z][a-z]{2}$/.test(top_().querySelector('.tr-lab').textContent)`, 'the months');
    await page.until(`/Budget €/.test(top_().innerText) && /Against the average month/.test(top_().innerText)`, 'the months against their budget');
    await namedSoFar(page, 'This month');
    await ticksAlign(page, 'month');
    await keyClear(page);
    await everyBarCompares(page);
    await page.run(`top_().querySelectorAll('.tr-bar')[top_().querySelectorAll('.tr-bar').length - 1].click()`);
    expect(await page.run(`top_().querySelector('.tr-cap')?.textContent`) === 'So far, against the average month', 'the month so far is not headed so');
    await tap(page, 'button.chip', 'Groceries');
    await page.until(`/Groceries/.test(top_().querySelector('.tr-head').textContent) && /^vs average /.test(top_().querySelector('.tr-vs')?.textContent)`, 'Groceries against its average');
    await everyBarCompares(page);
    await fits(page);
    await finished(page);
  });

  await withState('trends', 'alex', async (dev) => {
    await check('every category chip of trends can be reached on a computer, where they wrap, and the budget key has its dashed swatch', async () => {
      const page = await open(dev.address, computer);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length > 3 && top_().querySelectorAll('.chips .chip').length > 4`, 'the chips');
      await page.settled();
      const chips = await page.run(`(() => {
        const row = top_().querySelector('.chips');
        const box = row.getBoundingClientRect();
        const all = [...row.querySelectorAll('.chip')].map((c) => c.getBoundingClientRect());
        return { spill: row.scrollWidth - row.clientWidth, cut: all.filter((r) => r.right > box.right + 1 || r.right > innerWidth).length, count: all.length };
      })()`);
      expect(chips.spill <= 0 && chips.cut === 0, `the chips scroll sideways or are cut: ${JSON.stringify(chips)}`);
      const swatch = await page.run(`(() => { const s = getComputedStyle(top_().querySelector('.tr-key'), '::before'); return s.borderTopStyle + ' ' + s.width; })()`);
      expect(swatch === 'dashed 16px', `the budget key's swatch is “${swatch}”`);
      await snap(page, 'trends-chips');
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends bars stay readable on a 360 wide phone, by week and by month, in both colour schemes', async () => {
      for (const dark of [false, true]) {
        const page = await open(dev.address, { width: 360, height: 640 }, dark);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length > 6`, 'the weeks');
        await namedSoFar(page, 'This week');
        await barsFit(page);
        await fits(page);
        await ticksAlign(page, 'week');
        await keyClear(page);
        await tap(page, '.segment button', 'Month');
        await page.until(`[1, 2, 3, 4, 5, 6].includes(top_().querySelectorAll('.tr-bar').length)`, 'the months');
        await namedSoFar(page, 'This month');
        await barsFit(page);
        await fits(page);
        await ticksAlign(page, 'month');
        await keyClear(page);
        await finished(page);
      }
    });

  });

  await withState('trends', 'alex', async (dev) => {
    await check('every category chip of trends has spending behind it', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length > 3`, 'the bars');
      for (const by of ['week', 'month']) {
        const { categories } = await asJson(page, `/api/trends?by=${by}`);
        expect(categories.length > 1, `${by}: ${categories.length} categories to chip`);
        for (const one of categories) {
          const { bars } = await asJson(page, `/api/trends?by=${by}&category=${one.id}`);
          expect(bars.some((bar) => bar.total > 0), `${one.name} has a chip by ${by} and no spending`);
        }
      }
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('the months leave out a first month that tracking began in the middle of', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      const { today } = await asJson(page, '/api/period?ago=0');
      const began = new Date(Date.parse(`${today}T00:00:00Z`));
      began.setUTCMonth(began.getUTCMonth() - 3, 10);
      expect((await ask(page, 'PUT', '/api/tracking', { from: began.toISOString().slice(0, 10) }))[0] === 204, 'the tracking start was not saved');
      await reload(page);
      await fromMenu(page, 'Trends', 'Trends');
      await tap(page, '.segment button', 'Month');
      await page.until(`[1, 2, 3, 4, 5, 6].includes(top_().querySelectorAll('.tr-bar').length)`, 'the months');
      await page.settled();
      const seen = await page.run(`({
        spoken: [...top_().querySelectorAll('.tr-bar')].map((b) => b.getAttribute('aria-label').split(': ')[0]),
        axis: [...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent),
      })`);
      const month = (back) => {
        const day = new Date(Date.parse(`${today}T00:00:00Z`));
        day.setUTCMonth(day.getUTCMonth() - back, 1);
        // As the server writes it, which en-GB does not for September.
        return day.toLocaleDateString('en-US', { month: 'short', timeZone: 'UTC' });
      };
      const months = [2, 1, 0].map(month);
      // The running month's column says so in place of its name, which the bar still speaks.
      expect(
        seen.spoken.join() === months.join() && seen.axis.slice(0, -1).join() === months.slice(0, -1).join() && /^(This month|So far)$/.test(seen.axis.at(-1)),
        `the months read ${JSON.stringify(seen)}, not the three after the one tracking began in`,
      );
      await fits(page);
      await finished(page);
    });
  });

  // Lets a check change what the page is told: window.answer(path, answer) may alter it, or give false to fail it.
  const telling = (answer) => (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => {
        window.answer = ${answer};
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const path = String(args[0]?.url || args[0]);
          const real = await ask(...args);
          if (!/\\/api\\/(insights|trends)\\?/.test(path)) return real;
          const found = await real.json();
          if (window.answer(path, found) === false) throw new TypeError('Failed to fetch');
          return new Response(JSON.stringify(found), { status: real.status, headers: { 'Content-Type': 'application/json' } });
        };
      })()`,
    });

  // every amount over the bars: what it reads, its size, and whether it is seen, on the screen and clear of the next
  const amountsOver = (page) =>
    page.run(`(() => {
      const all = [...top_().querySelectorAll('.tr-amt')];
      const boxes = all.map((e) => e.getBoundingClientRect());
      return {
        said: all.map((e) => e.textContent),
        size: all.map((e) => getComputedStyle(e).fontSize),
        unseen: all.filter((e, i) => !e.offsetParent || !boxes[i].width || getComputedStyle(e).visibility !== 'visible' || boxes[i].left < 0 || boxes[i].right > innerWidth).length,
        overlapping: boxes.filter((a, i) => boxes.some((b, j) => j > i && a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom)).length,
      };
    })()`);

  await withState('trends', 'alex', async (dev) => {
    await check('trends shorten amounts that do not fit whole over eight bars, and never hide or overlap them', async () => {
      // every figure over 10,000, and one bar each that is millions and a large refund
      const larger = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        for (const bar of found.bars) {
          bar.total = bar.total * 100 + 1000000;
          bar.compare.total = bar.total;
          if (bar.line != null) bar.line = bar.line * 100 + 1000000;
        }
        // on a phone, one bar of over a million and one of a large refund too
        if (innerWidth > 1000) return;
        found.bars[0].total = found.bars[0].compare.total = 123456700;
        found.bars[1].total = found.bars[1].compare.total = -1234500;
      }`);
      for (const [size, short] of [[phone, true], [{ width: 320, height: 640 }, true], [computer, false]]) {
        const page = await open(dev.address, size, false, larger);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length === 8`, 'the weeks');
        await page.settled();
        const seen = await amountsOver(page);
        const what = `at ${size.width}: ${JSON.stringify(seen)}`;
        expect(!seen.unseen && !seen.overlapping, `an amount is hidden or overlaps ${what}`);
        if (short) {
          expect(seen.said.every((said) => said.length <= 5 && /^−?€?[\d.]+[km]?$/.test(said)) && seen.said[0] === '€1.2m' && seen.said[1] === '−€12k', `the amounts are not short ${what}`);
          expect(seen.size.every((px) => px === '11px'), `the short amounts are not 11px ${what}`);
        } else {
          expect(seen.said.every((said) => /^€\d\d,\d{3}$/.test(said)), `the amounts are not whole ${what}`);
        }
        await page.run(`top_().querySelectorAll('.tr-bar')[0].click()`);
        const picked = await page.run(`[top_().querySelector('.tr-head').textContent, top_().querySelector('.tr-bar').getAttribute('aria-label')]`);
        expect(picked.every((said) => said.includes(short ? '€1,234,567' : seen.said[0])), `the picked bar is not given whole: ${picked}`);
        // eight bars on a 320 wide phone are under 30px each, as they were
        if (size.width !== 320) await barsFit(page);
        await fits(page);
        await keyClear(page);
        await snap(page, 'trends-large');
        await finished(page);
      }
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep every bar on the base line beside a refund larger than the spending', async () => {
      const refunded = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        found.bars.forEach((bar, at) => Object.assign(bar, { total: [10000, 6000, -90000][at - 4] || 100, over: false, line: null }));
      }`);
      const page = await open(dev.address, phone, false, refunded);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length === 8`, 'the weeks');
      await page.settled();
      await pause(600);
      const off = await page.run(`(() => {
        const base = top_().querySelector('.tr-base').getBoundingClientRect().bottom;
        return [4, 5].map((i) => top_().querySelectorAll('.tr-fill')[i].getBoundingClientRect().bottom - base);
      })()`);
      expect(off.every((px) => Math.abs(px) <= 1), `the bars stand ${off} from the base line`);
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep the tenth of a short amount by leaving out a currency written as letters', async () => {
      const francs = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        found.currency = { code: 'CHF', decimals: 2 };
        for (const bar of found.bars) bar.total = bar.compare.total = 123456700;
      }`);
      const page = await open(dev.address, phone, false, francs);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length === 8`, 'the weeks');
      await page.settled();
      const said = await page.run(`top_().querySelector('.tr-amt').textContent`);
      expect(said === '1.2m', `the amount reads ${said}`);
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends hang a week of net refunds below the base line, with its minus', async () => {
      const refunded = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        for (const [at, total] of [[6, -4500], [5, -100]]) Object.assign(found.bars[at], { total, over: false, compare: { ...found.bars[at].compare, total } });
      }`);
      for (const dark of [false, true]) {
        const page = await open(dev.address, phone, dark, refunded);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length === 8`, 'the weeks');
        await page.settled();
        await pause(600);
        const seen = await page.run(`(() => {
          const bars = [...top_().querySelectorAll('.tr-bar')];
          const box = (i, part) => bars[i].querySelector(part).getBoundingClientRect();
          const base = box(4, '.tr-fill').bottom;
          const good = document.createElement('i');
          good.style.color = 'var(--good)';
          document.body.append(good);
          const green = getComputedStyle(good).color;
          good.remove();
          return [6, 5].map((i) => ({
            said: bars[i].querySelector('.tr-amt').textContent,
            spoken: bars[i].getAttribute('aria-label'),
            top: box(i, '.tr-fill').top - base,
            height: box(i, '.tr-fill').height,
            amount: base - box(i, '.tr-amt').bottom,
            label: box(i, '.tr-lab').top - box(i, '.tr-fill').bottom,
            green: getComputedStyle(bars[i].querySelector('.tr-fill')).backgroundColor === green,
          }));
        })()`);
        const [big, small] = seen;
        expect(big.said === '−€45' && big.spoken.includes('−€45') && small.said === '−€1', `the refunds read ${JSON.stringify(seen)}`);
        for (const one of seen) {
          expect(Math.abs(one.top) <= 0.5 && one.amount >= 0 && one.label >= -0.5 && one.green, `a refund does not hang from the base: ${JSON.stringify(seen)}`);
        }
        expect(big.height > small.height && small.height >= 4, `the refunds are ${big.height} and ${small.height} high`);
        await ticksAlign(page, 'week').catch((e) => {
          throw new Error(`beside a refund, ${e.message}`);
        });
        await fits(page);
        await snap(page, 'trends-refund');
        await finished(page);
      }
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends call a bar and its average a week only when the periods are weeks', async () => {
      const page = await open(dev.address, phone);
      for (const [every, day, label, lab, noun] of [
        ['month', 1, /^[A-Z][a-z]{2}$/, /^[A-Z][a-z]{2}$/, 'month'],
        ['month', 25, /^25 [A-Z][a-z]{2} to 24 [A-Z][a-z]{2}$/, /^25 [A-Z][a-z]{2}$/, 'month'],
        ['day', 0, /^\d{1,2} [A-Z][a-z]{2}$/, /^\d{1,2}( [A-Z][a-z]{2})?$/, 'period'],
      ]) {
        const budget = { first: '', matched: false, pick: '', amount: every === 'day' ? 4000 : 120000, every, day };
        const [status] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
        expect(status === 204, `saving a budget by the ${every} answered ${status}`);
        await reload(page);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length > 1 && !!top_().querySelector('.tr-cap')`, `the bars of a budget by the ${every}`);
        const seen = await page.run(`({
          spoken: [...top_().querySelectorAll('.tr-bar')].map((b) => b.getAttribute('aria-label').split(': ')[0]),
          axis: [...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent),
          head: top_().querySelector('.tr-head').textContent.split(' · ')[0],
          cap: top_().querySelector('.tr-cap').textContent,
          chart: top_().querySelector('.tr-chart').getAttribute('aria-label'),
        })`);
        const what = `by the ${every} from the ${day}: ${JSON.stringify(seen)}`;
        expect(seen.spoken.every((said) => label.test(said)) && label.test(seen.head), `the bars are misnamed ${what}`);
        // The last bar is the one still running, which is named for that.
        const running = (said, i) => (i === seen.axis.length - 1 ? /^(This month|So far)$/ : lab).test(said);
        expect(seen.axis.every(running), `the axis is mislabelled ${what}`);
        expect(seen.cap === `Against the average ${noun}` && seen.chart === `Spending by ${noun}`, `the comparison is misnamed ${what}`);
        await tap(page, 'button.chip', 'Groceries');
        await page.until(`/Groceries/.test(top_().querySelector('.tr-head').textContent) && /^vs average /.test(top_().querySelector('.tr-vs')?.textContent)`, `Groceries against the average ${noun}`);
      }
      await finished(page);

      // A month is named for itself only when the bar reaches its last day; the one still running does.
      const months = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        found.bars = [['2027-02-01', '2027-02-28', '1 Feb'], ['2027-03-01', '2027-03-28', '1 Mar'], ['2027-04-01', '2027-04-30', '1 Apr']]
          .map(([first, last, label], i) => ({ ...found.bars[0], first, last, label, soFar: i === 2 }));
      }`);
      const cut = await open(dev.address, phone, false, months);
      await fromMenu(cut, 'Trends', 'Trends');
      await cut.until(`top_().querySelectorAll('.tr-bar').length === 3 && !!top_().querySelector('.tr-head')`, 'the three months');
      const named = await cut.run(`({
        spoken: [...top_().querySelectorAll('.tr-bar')].map((b) => b.getAttribute('aria-label').split(': ')[0]),
        axis: [...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent),
        head: top_().querySelector('.tr-head').textContent.split(' · ')[0],
      })`);
      expect(named.spoken.join() === 'Feb,1 Mar to 28 Mar,Apr' && /^Feb,1 Mar,(This month|So far)$/.test(named.axis.join()) && named.head === '1 Mar to 28 Mar', `a month cut short reads ${JSON.stringify(named)}`);
      await finished(cut);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends name the place that has no merchant', async () => {
      const page = await open(dev.address, phone, false, telling(`(path, found) => { if (found.places) Object.assign(found.places[0], { name: '', initial: '?' }); }`));
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-two > div:last-child .ip-row')`, 'the places');
      const name = await page.run(`top_().querySelector('.ip-two > div:last-child .ip-name').textContent`);
      expect(name === 'Other', `the place reads “${name}”`);
      await finished(page);
    });
  });

  const holding = (page) =>
    page.run(`(() => { const e = document.activeElement; return e === document.body ? 'the body' : (e.dataset.go || e.className) + (e.offsetParent ? '' : ', hidden'); })()`);

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep the keyboard focus after Try again in either part', async () => {
      const down = telling(`(path) => !(window.down ??= { insights: true, trends: true })[path.includes('/insights') ? 'insights' : 'trends']`);
      const page = await open(dev.address, phone, false, down);
      await fromMenu(page, 'Trends', 'Trends');
      for (const [part, holder, path] of [['.ip-card', 'ip-card', 'insights'], ['.tr-chart', 'tr-chart', 'trends']]) {
        const retry = `top_().querySelector('${part} button.btn')`;
        await page.until(`!!${retry}`, `Try again in ${part}`);
        // once while it still fails, then once it answers
        await page.run(`(() => { const b = ${retry}; window.old = b; b.focus(); b.click(); })()`);
        await page.until(`!!${retry} && ${retry} !== window.old`, `${part} to fail again`);
        const still = await holding(page);
        expect(still !== 'the body', `after a second failure in ${part} the focus is on ${still}`);
        await page.run(`(() => { window.down.${path} = false; const b = ${retry}; b.focus(); b.click(); })()`);
        await page.until(`!${retry} && !!top_().querySelector('${part === '.ip-card' ? '.ip-bar' : '.tr-bar'}')`, `${part} on a try that works`);
        const after = await holding(page);
        expect(after.startsWith(holder), `after Try again in ${part} the focus is on ${after}`);
      }
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep the keyboard focus when a purchase edited from a sheet redraws the page', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-row') && !!top_().querySelector('.tr-bar')`, 'the figures');
      await page.settled();
      const [found] = (await asJson(page, '/api/insights?range=week')).places;
      const { days } = await asJson(page, `/api/insights/purchases?range=week&place=${encodeURIComponent(found.key)}`);
      const { id } = days[0].purchases[0];
      // What says each thing is the same one after a redraw.
      for (const [what, from, said] of [
        ['a category row', `top_().querySelector('.ip-row')`, `e.querySelector('.ip-name')?.textContent`],
        ['a place row', `top_().querySelector('.ip-two > div:last-child .ip-row')`, `e.querySelector('.ip-name')?.textContent`],
        ['a day bar', `[...top_().querySelectorAll('.ip-bar.open')].at(-1)`, `e.getAttribute?.('aria-label')?.split(',')[0]`],
        ['a bar over time', `[...top_().querySelectorAll('.tr-bar')].at(-2)`, `e.getAttribute?.('aria-label')?.split(':')[0]`],
      ]) {
        const name = () => page.run(`(() => { const e = document.activeElement; return e.tagName + ' ' + ${said}; })()`);
        await page.run(`(() => { const e = ${from}; window.old = e; e.focus(); })()`);
        const before = await name();
        // a row opens its own sheet; the purchase then takes that one's place
        if (what !== 'a bar over time') {
          await page.run(`window.old.click()`);
          await page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.sx')`, `the sheet of ${what}`);
        }
        await page.run(`budget.openPurchase(${quoted(id)})`);
        await page.until(`!!document.querySelector('#sheet #exclude-switch')`, 'the purchase');
        await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
        await page.until(`!window.old.isConnected`, `${what} to be drawn again`);
        await page.settled();
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
        const after = await name();
        expect(after === before && (await page.run(`document.activeElement.isConnected`)), `the focus was on ${before} of ${what} and is on ${after}`);
      }
      await page.run(`(() => { const chip = byText_('button.chip', 'Groceries'); window.old = chip; chip.focus(); chip.click(); })()`);
      await page.until(`!window.old.isConnected`, 'the chips to be drawn again');
      const chip = await page.run(`document.activeElement.textContent`);
      expect(chip === 'Groceries', `after a chip is pressed the focus is on “${chip.slice(0, 40)}”`);
      await finished(page);
    });
  });

  for (const [state, screen] of [['trends', 'Trends']]) {
    await withState(state, 'sam', async (dev) => {
      await check(`a member sees no amount of 0.00 on ${screen}, and it fits a 360 wide phone`, async () => {
        for (const dark of [false, true]) {
          const page = await open(dev.address, { width: 360, height: 640 }, dark);
          await fromMenu(page, screen, screen);
          await page.until(`!!top_().querySelector('.tr-bar')`, 'the screen');
          await page.settled();
          expect(!zeroMoney.test(await page.run(`top_().innerText`)), `${screen} shows 0.00`);
          await fits(page);
          await finished(page);
        }
      });
    });
  }
}
