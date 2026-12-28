// Regular payments: what is free once they are taken off, the groups, and the tick that leaves one out.
// run.mjs calls this with what it shares between its checks.
export default async function regular({ withState, check, open, finished, fits, expect, ask, asJson, fromMenu, snap, quoted, phone, computer, printsMissing, zeroMoney }) {
  const DAY = '2027-05-04';
  const small = { width: 360, height: 640 };

  const rowsReady = (page) => page.until(`!!top_().querySelector('.reg')`, 'the payments');
  const intoRegular = async (page) => {
    await fromMenu(page, 'Regular payments', 'Regular payments');
    await rowsReady(page);
    await page.settled();
  };
  // The figure, the lines under it, and the groups with their rows.
  const card = (page) =>
    page.run(`({
      title: top_().querySelector('.deck-head b').textContent,
      big: top_().querySelector('.regular-fig .fig').textContent,
      note: top_().querySelector('.regular-fig p')?.textContent || '',
      lines: [...top_().querySelectorAll('.reg-legend > div')].map((d) => d.querySelector('span').textContent + ' ' + d.querySelector('b').textContent),
    })`);
  const cents = (text) => Math.round(Number(text.replace(/[^\d.]/g, '')) * 100) * (/^[−-]/.test(text) ? -1 : 1);
  const amountOf = (line) => cents(line.match(/[−-]?€[\d,]+\.\d\d/)[0]);
  const ticked = (page) => page.run(`top_().querySelectorAll('.reg-tick[aria-checked=true]').length`);
  const idle = `!top_().querySelector('.reg-tick[aria-busy=true]')`;
  const rowOf = (page, name) =>
    page.run(`(() => {
      const row = [...top_().querySelectorAll('.reg')].find((r) => r.querySelector('.reg-name').textContent === ${quoted(name)});
      return row && { group: row.closest('section').querySelector('h2').textContent, out: row.classList.contains('out'), text: row.innerText.replace(/\\s+/g, ' ').trim() };
    })()`);
  // The figures of a case put in place of Home's own, and of what the payments page says is left of the budget.
  const changing = (address, change, left, extra, size = phone) =>
    open(address, size, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const ask = window.fetch;
          window.fetch = async (...args) => {
            const answer = await ask(...args);
            const address = String(args[0]?.url || args[0]);
            if (address.endsWith('/api/regular') && ${left !== undefined}) {
              const sum = await answer.json();
              return new Response(JSON.stringify({ ...sum, left: ${left}, free: ${left} + ${extra} - sum.comingSum }), answer);
            }
            if (!address.includes('/api/period?ago=0')) return answer;
            const body = await answer.json();
            const period = body.period;
            ${change};
            return new Response(JSON.stringify(body), answer);
          };
        })()`,
      }));
  const figures = (left, extra, over = 0) =>
    `period.spent = ${over ? `period.budget + ${over}` : 'period.spent'}; Object.assign(period.now, { budgetLeft: ${left}, extra: ${extra}, balance: ${left + extra} })`;

  for (const size of [small, phone, computer]) {
    await withState('regular', '', (dev) => check(`regular payments opens from Home's row, sorts what stopped apart and sums its card at ${size.width}`, async () => {
      const page = await open(dev.address, size);
      await page.until(`!!document.querySelector('.split .coming button')`, 'the row');
      await page.run(`document.querySelector('.split .coming button').click()`);
      await page.until(`heading_() === 'Regular payments'`, 'Regular payments');
      await rowsReady(page);
      await page.settled();
      const heads = await page.run(`[...top_().querySelectorAll('.reg-head h2')].map((h) => h.textContent).join('|')`);
      expect(heads === 'Still to come this week|Later|Not seen lately', `the groups read ${heads}`);
      const stopped = await rowOf(page, 'Pocket Reads');
      expect(stopped.group === 'Not seen lately' && /Last in [A-Z][a-z]+/.test(stopped.text), `the stopped payment reads ${quoted(stopped)}`);
      expect(!(await page.run(`!!top_().querySelector('[aria-label="Count Pocket Reads"]')`)), 'a stopped payment, which is in no sum, has a tick');
      // With no tick, the text starts where the group's heading does.
      const indented = await page.run(`(() => {
        const row = [...top_().querySelectorAll('.reg')].find((r) => r.querySelector('.reg-name').textContent === 'Pocket Reads');
        return Math.round(row.querySelector('.reg-text').getBoundingClientRect().left - row.closest('section').querySelector('h2').getBoundingClientRect().left);
      })()`);
      expect(indented === 0, `the stopped payment's text is ${indented}px in from its heading`);
      expect(!printsMissing.test(await page.run(`top_().innerText`)), 'a missing value is printed');
      const shown = await card(page);
      const sum = shown.lines.reduce((total, line) => total + amountOf(line), 0);
      expect(shown.title === 'Free to spend' && sum === cents(shown.big), `the card does not add up: ${quoted(shown)}`);
      expect(shown.lines.some((line) => line.startsWith('Still to come by ')), `the sum says ${quoted(shown.lines)}`);
      const tiny = await page.run(`[...top_().querySelectorAll('button')].filter((e) => e.offsetParent && e.getBoundingClientRect().height < 44).map((e) => e.className)`);
      expect(!tiny.length, `targets under 44px: ${tiny}`);
      await fits(page);
      await snap(page, 'regular-groups');
      await finished(page);
    }), DAY);
  }

  await withState('regular', '', async (dev) => {
    await check('regular payments leaves a payment out by its tick, brings it back, and the figure follows', async () => {
      const page = await open(dev.address, phone);
      await intoRegular(page);
      const name = 'Harbour Gym';
      const tick = `[...top_().querySelectorAll('.reg')].find((r) => r.querySelector('.reg-name').textContent === ${quoted(name)}).querySelector('.reg-tick')`;
      const before = await card(page);
      const count = await ticked(page);
      // The rest of the row does nothing.
      await page.run(`${tick}.parentElement.querySelector('.reg-text').click()`);
      expect((await ticked(page)) === count, 'a tap on the name changed it');
      await page.run(`${tick}.click()`);
      await page.until(`${tick}.getAttribute('aria-checked') === 'false' && ${idle} && top_().querySelector('.regular-fig .fig').textContent !== ${quoted(before.big)}`, 'the figure to follow');
      const row = await rowOf(page, name);
      expect(row.out && /Not counted/.test(row.text), `the row reads ${quoted(row)}`);
      expect(cents((await card(page)).big) > cents(before.big), 'leaving one out did not free its amount');
      await page.run(`${tick}.click()`);
      await page.until(`${tick}.getAttribute('aria-checked') === 'true' && ${idle} && top_().querySelector('.regular-fig .fig').textContent === ${quoted(before.big)}`, 'the figure as it was');
      await finished(page);
    });

    await check('regular payments puts the tick back and says so when saving it fails', async () => {
      const page = await open(dev.address, phone);
      await intoRegular(page);
      const count = await ticked(page);
      await page.run(`(() => { const f = window.fetch; window.fetch = (u, o) => (o && o.method === 'PUT' ? Promise.resolve(new Response('{}', { status: 500 })) : f(u, o)); })()`);
      await page.run(`top_().querySelector('.reg-tick[aria-checked=true]').click()`);
      await page.until(`!!document.getElementById('toast').textContent && ${idle}`, 'the message');
      expect((await ticked(page)) === count && !(await page.run(`!!top_().querySelector('.reg.out .reg-tick[aria-checked=true]')`)), 'the tick stayed changed');
      await finished(page, ['500']);
    });

    await check('regular payments takes quick ticks one after another, and every one holds', async () => {
      const page = await open(dev.address, phone);
      await intoRegular(page);
      const count = await ticked(page);
      await page.run(`[...top_().querySelectorAll('.reg-tick[aria-checked=true]')].slice(0, 3).forEach((b) => b.click())`);
      await page.until(`top_().querySelectorAll('.reg-tick[aria-checked=true]').length === ${count - 3} && ${idle}`, 'three left out');
      await finished(page);
    });

  }, DAY);

  // Nothing here saves anything, so the state is as it was made: two payments still to come.
  await withState('regular', '', async (dev) => {
    await check('regular payments shows the server’s own free figure, whatever Extra the main page last read', async () => {
      const page = await changing(dev.address, 'period.now.extra += 85000; period.now.balance += 85000');
      await intoRegular(page);
      const { free } = await asJson(page, '/api/regular');
      const shown = await card(page);
      expect(cents(shown.big) === free, `the card reads ${quoted(shown)} where the server says ${free}`);
      const sum = shown.lines.reduce((total, line) => total + amountOf(line), 0);
      expect(sum === free, `the lines add up to ${sum}, not ${free}`);
      await finished(page);
    });

  }, DAY);

  await withState('regular', '', async (dev) => {
    await check('regular payments drops an older read that is answered after a newer one', async () => {
      const page = await open(dev.address, phone);
      await intoRegular(page);
      const count = await ticked(page);
      // The first read asked for from now on is answered last.
      await page.run(`(() => {
        const f = window.fetch;
        let first = true;
        const gate = new Promise((go) => (window.release_ = go));
        window.fetch = async (u, o) => {
          const late = String(u).endsWith('/api/regular') && (!o || o.method === 'GET') && first;
          if (late) first = false;
          const answer = await f(u, o);
          if (late) { await gate; window.answered_ = true; }
          return answer;
        };
      })()`);
      const tick = `top_().querySelector('.reg-tick[aria-checked=true]')`;
      await page.run(`${tick}.click()`);
      await page.until(`${idle}`, 'the first tick saved');
      await page.run(`${tick}.click()`);
      await page.until(`top_().querySelectorAll('.reg-tick[aria-checked=true]').length === ${count - 2} && ${idle}`, 'both left out');
      // The reads that are not held answer and draw.
      await page.run(`new Promise((done) => setTimeout(done, 1500))`);
      await page.run(`window.release_()`);
      await page.until(`window.answered_`, 'the late answer');
      await page.run(`new Promise((done) => setTimeout(done, 300))`);
      expect((await ticked(page)) === count - 2, `an older answer put ${await ticked(page)} ticks back of ${count - 2}`);
      await finished(page);
    });

  }, DAY);

  await withState('regular', '', async (dev) => {
    await check('regular payments reads again when the app is come back to', async () => {
      const page = await open(dev.address, phone);
      await intoRegular(page);
      const count = await ticked(page);
      const stream = await page.run(`top_().querySelector('.reg-tick[aria-checked=true]').dataset.stream`);
      const [status] = await ask(page, 'PUT', `/api/regular/${encodeURIComponent(stream)}/out`);
      expect(status === 200, `leaving it out answered ${status}`);
      await page.run(`new Promise((done) => setTimeout(done, 1100))`);
      await page.run(`dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))`);
      await page.until(`top_().querySelectorAll('.reg-tick[aria-checked=true]').length === ${count - 1}`, 'the change made elsewhere');
      await finished(page);
    });

  }, DAY);

  await withState('regular', '', async (dev) => {
    // What Home holds decides the card: Extra is there to spend once the budget is gone, and short is only
    // what neither covers.
    for (const [name, left, extra, title] of [
      ['never reads nothing left while Extra has money', 0, 100000, 'Free to spend'],
      ['reads short by what the budget and Extra do not cover', 100, 100, 'Short by'],
      ['reads short by an Extra below nothing', 0, -2500, 'Short by'],
    ]) {
      await check(`regular payments ${name}`, async () => {
        const page = await changing(dev.address, figures(left, extra, left ? 0 : 5200), left, extra);
        await intoRegular(page);
        const shown = await card(page);
        expect(shown.lines.some((line) => line.startsWith('Still to come')), `the card reads ${quoted(shown)}`);
        const owed = -amountOf(shown.lines.find((line) => line.startsWith('Still to come')));
        const free = Math.abs(left + extra - owed);
        expect(shown.title === title && cents(shown.big) === free, `the card reads ${quoted(shown)}`);
        await finished(page);
      });
    }
  }, DAY);

  await withState('regular', 'alex', async (dev) => {
    await check('regular payments counts a weekly payment each time it falls before the end of a month’s budget', async () => {
      const page = await open(dev.address, phone);
      const { today } = await asJson(page, '/api/period?ago=0');
      const [saved] = await ask(page, 'POST', '/api/budgets', { first: today, amount: 120000, every: 'month', day: Number(today.slice(8)) });
      expect(saved === 204, `a monthly budget answered ${saved}`);
      await intoRegular(page);
      const gym = await rowOf(page, 'Harbour Gym');
      expect(/€12\.00 ×5 Thu 6 May/.test(gym.text), `the weekly payment reads ${gym.text}`);
      const sum = await page.run(`top_().querySelector('.reg-head span').textContent`);
      expect(sum === '€97.99', `what is still to come reads ${sum}`);
      await finished(page);
    });
  }, DAY);

  await withState('several-no-plan', '', (dev) => check('regular payments with none to show leads to what the plan offers', async () => {
    const page = await open(dev.address, small, false, (p) =>
      p.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const real = window.fetch;
          window.fetch = async (...args) => {
            const answer = await real(...args);
            if (!String(args[0]?.url || args[0]).endsWith('/api/regular')) return answer;
            return new Response(JSON.stringify({ ...(await answer.json()), coming: [], later: [], stopped: [] }), answer);
          };
        })()`,
      }));
    await fromMenu(page, 'Regular payments', 'Regular payments');
    await page.until(`!!top_().querySelector('.acc-picked')`, 'the offer');
    await page.settled();
    const said = await page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
    expect(said.includes('9 repeating payments not in your plan') && !said.includes('No regular payments'), `it says ${quoted(said)}`);
    await fits(page);
    await snap(page, 'regular-offer');
    await page.run(`top_().querySelector('.acc-picked button').click()`);
    await page.until(`heading_() === 'Payments that repeat' && top_().querySelectorAll('.way input').length === 10`, 'the payments that repeat');
    await page.settled();
    const bar = await page.run(`(() => {
      const [back, title] = [top_().querySelector('.backto span'), top_().querySelector('.lead h1')];
      return { back: back.textContent, cut: back.scrollWidth > back.clientWidth, lines: Math.round(title.offsetHeight / parseFloat(getComputedStyle(title).lineHeight)) };
    })()`);
    expect(bar.back === 'Back' && !bar.cut && bar.lines === 1, `the bar reads ${quoted(bar)}`);
    await finished(page);
  }));

  await withState('several-no-plan', '', (dev) => check('regular payments with none to show leads to a payment that is like one in the plan', async () => {
    const page = await open(dev.address, small, false, (p) =>
      p.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const real = window.fetch;
          window.fetch = async (...args) => {
            const answer = await real(...args);
            const address = String(args[0]?.url || args[0]);
            if (address === '/api/plan/repeats') {
              const one = (await answer.json()).find((r) => !r.own);
              return new Response(JSON.stringify([{ ...one, like: 'Gym' }]), answer);
            }
            if (!address.endsWith('/api/regular')) return answer;
            return new Response(JSON.stringify({ ...(await answer.json()), coming: [], later: [], stopped: [] }), answer);
          };
        })()`,
      }));
    await fromMenu(page, 'Regular payments', 'Regular payments');
    await page.until(`!!top_().querySelector('.row, .none')`, 'the page');
    await page.settled();
    const said = await page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
    expect(said.includes('1 payment like one in your plan') && !said.includes('No regular payments'), `it says ${quoted(said)}`);
    await fits(page);
    await snap(page, 'regular-like-row');
    await page.run(`top_().querySelector('.row.add').click()`);
    await page.until(`heading_() === 'Payments that repeat'`, 'the payments that repeat');
    await finished(page);
  }));

  await withState('several-no-plan', '', (dev) => check('regular payments with none to show and nothing to offer says only that', async () => {
    const page = await open(dev.address, small, false, (p) =>
      p.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const real = window.fetch;
          window.fetch = async (...args) => {
            const answer = await real(...args);
            const address = String(args[0]?.url || args[0]);
            if (address === '/api/plan/repeats') return new Response('[]', answer);
            if (!address.endsWith('/api/regular')) return answer;
            return new Response(JSON.stringify({ ...(await answer.json()), coming: [], later: [], stopped: [] }), answer);
          };
        })()`,
      }));
    await fromMenu(page, 'Regular payments', 'Regular payments');
    await page.until(`!!top_().querySelector('.none')`, 'the page');
    const said = await page.run(`top_().querySelector('.none').innerText.trim()`);
    expect(said === 'No regular payments yet', `it says ${quoted(said)}`);
    await finished(page);
  }));

  // With no budget all the money is outside one, and the figure is still there.
  await withState('no-budget', 'sam', (dev) => check('regular payments with no budget gives the balance less what is to come', async () => {
    const page = await open(dev.address, small);
    await fromMenu(page, 'Regular payments', 'Regular payments');
    await page.until(`!!top_().querySelector('.regular-fig .fig') && !top_().querySelector('.bones')`, 'the card');
    await page.settled();
    const { period } = await asJson(page, '/api/period?ago=0');
    const shown = await card(page);
    const free = period.now.balance - (period.stillToCome?.amount || 0) - (period.now.saved || 0);
    expect(shown.title === 'Free to spend' && cents(shown.big) === free, `the card reads ${quoted(shown)} of ${free}`);
    expect(!printsMissing.test(await page.run(`top_().innerText`)), 'a missing value is printed');
    await fits(page);
    await finished(page);
  }));

  await withState('regular-member', 'sam', (dev) => check('regular payments shows a member no amount of 0.00', async () => {
    const page = await open(dev.address, small);
    await intoRegular(page);
    const rows = await page.run(`[...top_().querySelectorAll('.reg')].map((r) => r.innerText).join(' ')`);
    expect(!zeroMoney.test(rows), `a hidden amount shows as 0.00: ${rows}`);
    await fits(page);
    await finished(page);
  }), DAY);
}
