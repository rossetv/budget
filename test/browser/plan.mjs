export default async function plan(helpers) {
  const { withState, everyLook, check, open, phone, finished, fits, expect, tap, type, snap, quoted, ask, asJson, browser, toastText } = helpers;

  const openPlan = async (page) => {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await page.run(`budget.push('plan')`);
    await page.until(`!!top_().querySelector('.acc-list section, .plan-say')`, 'the plan');
  };
  const text = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const says = async (page, ...wanted) => {
    const found = await text(page);
    for (const one of wanted) expect(found.includes(one), `${quoted(one)} is not in ${quoted(found)}`);
  };
  const added = async (page, lines) => {
    const [status, answer] = await ask(page, 'POST', '/api/plan/lines', lines);
    expect(status === 200, `the lines were refused: ${answer}`);
  };
  const byHand = (name, monthday) => ({
    name, amount: 3000, currency: 'EUR', every: 'month', monthday, section: 'Health', by_hand: true,
  });
  const lamp = { name: 'Hall lamp', amount: 8900, currency: 'EUR', every: 'once', start: '2027-01-01', by_hand: true };
  // Changes what the server answers for the plan before the page sees it.
  const answering = (change) => async (page) => {
    await page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => {
        const real = window.fetch;
        window.fetch = async (...args) => {
          const answer = await real(...args);
          if (String(args[0]) !== '/api/plan') return answer;
          const body = await answer.json();
          (${change})(body);
          return new Response(JSON.stringify(body), answer);
        };
      })()`,
    });
  };

  const back = async (page, heading) => {
    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === ${quoted(heading)}`, heading);
  };

  await everyLook('plan shows the month in the person’s sections and groups', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openPlan(page);
    const heads = await page.run(`[...top_().querySelectorAll('.reg-head h2')].map((e) => e.textContent)`);
    expect(quoted(heads) === quoted(['Money in', 'Home', 'Getting around', 'Every day', 'Free time']), `the headings are ${quoted(heads)}`);
    await says(
      page,
      'Left over in February',
      'Only you see it',
      'To arrive',
      'Due Thu 25',
      'Arrived 4 Feb',
      'Paid 1 Feb',
      'Late, due Mon 8',
      '1 of 4 paid',
      '€980',
      'a month',
      'Set aside',
      'Apr, by hand',
      'Every Friday',
      '4 × €260',
      'Add to your plan',
    );
    await snap(page, 'plan-usual');
    await fits(page);
    await page.run(`top_().scrollTop = top_().scrollHeight`);
    await snap(page, 'plan-usual-end');
    await finished(page);
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan ticks off a line by hand and keeps the focus on it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [byHand('Gym', 20), byHand('Dentist', 2)]);
      await openPlan(page);
      // What is ticked off by hand still says when it is due.
      await says(page, 'Due Sat 20');
      // A day that was past when the line was made is not late: nobody could have ticked it.
      expect(!(await text(page)).includes('Late, due Tue 2'), 'a time from before the line was made is late');
      await page.until(`!!top_().querySelector('[aria-label="Tick off Dentist"]')`, 'it can still be ticked');
      await page.run(`top_().querySelector('[aria-label="Tick off Gym"]').focus()`);
      await page.run(`document.activeElement.click()`);
      await page.until(`!top_().querySelector('[aria-label="Tick off Gym"]')`, 'the tick to be taken');
      await says(page, 'Paid by hand');
      const focused = await page.run(`document.activeElement.textContent`);
      expect(focused.includes('Gym'), `the focus is on ${quoted(focused)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan ticks off no day still to come of a line due every week', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [{ name: 'Cleaner', amount: 4000, currency: 'EUR', every: 'week', weekday: 1, by_hand: true }]);
      await openPlan(page);
      for (const [date, then] of [['1 Feb', '1 of 4 paid'], ['8 Feb', '2 of 4 paid']]) {
        await page.until(`!!top_().querySelector('[aria-label="Tick off Cleaner, ${date}"]')`, `the box for ${date}`);
        await page.run(`top_().querySelector('[aria-label="Tick off Cleaner, ${date}"]').click()`);
        await page.until(`top_().innerText.includes('${then}')`, `the tick of ${date}`);
      }
      expect(!(await page.run(`!!top_().querySelector('[aria-label^="Tick off Cleaner"]')`)), 'a day still to come can be ticked');
      const paid = (await asJson(page, '/api/plan')).lines.find((l) => l.name === 'Cleaner').times.filter((t) => t.state === 'paid');
      expect(quoted(paid.map((t) => t.due)) === quoted(['2027-02-01', '2027-02-08']), `paid are ${quoted(paid)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan ticks off this month’s time before its day once last month’s is, and none after it', async () => {
      const page = await open(dev.address, phone, false, answering((body) => {
        const gym = body.lines.find((l) => l.name === 'Gym');
        if (!gym || (gym.done_before || []).length) return;
        gym.late_before = [{ due: '2027-01-28', state: 'late', by: null, day: null, amount: null }];
      }));
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [byHand('Gym', 28)]);
      await openPlan(page);
      await page.until(`!!top_().querySelector('[aria-label="Tick off Gym, 28 Jan"]')`, 'the box for 28 Jan');
      await page.run(`top_().querySelector('[aria-label="Tick off Gym, 28 Jan"]').click()`);
      await page.until(`!top_().querySelector('[aria-label="Tick off Gym, 28 Jan"]')`, 'the tick of 28 Jan');
      await page.until(`!!top_().querySelector('[aria-label="Tick off Gym, 28 Feb"]')`, 'the box for 28 Feb');
      await page.run(`top_().querySelector('[aria-label="Tick off Gym, 28 Feb"]').click()`);
      await page.until(`!top_().querySelector('[aria-label^="Tick off Gym"]')`, 'nothing more to tick');
      const { times, done_before } = (await asJson(page, '/api/plan')).lines.find((l) => l.name === 'Gym');
      expect(quoted([...done_before, ...times].map((t) => [t.due, t.state])) === quoted([['2027-01-28', 'paid'], ['2027-02-28', 'paid']]), 'the two are not what is paid');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan says what part of a bill is paid, and names the day of a question on a weekly line', async () => {
      const page = await open(dev.address, phone, false, answering((body) => {
        const part = { amount: 50000, amount_now: 50000, payments: [{ id: 'x', day: '2027-02-02' }] };
        const [rent, water] = ['Rent', 'Water'].map((name) => body.lines.find((l) => l.name === name));
        Object.assign(rent, { status: 'due', times: [{ due: '2027-02-25', state: 'due', part }] });
        Object.assign(water, { status: 'late', times: [{ due: '2027-02-08', state: 'late', part: { ...part, amount: 1200, amount_now: 1200 } }] });
        const phone = body.lines.find((l) => l.name === 'Phone');
        const maybe = { id: 'y', day: '2027-02-05', name: 'Corner Shop', amount: 2100, amount_now: 2100 };
        Object.assign(phone, { status: 'late', times: [{ due: '2027-02-08', state: 'late', maybe }] });
        const weekly = body.lines.find((l) => l.times.length > 1);
        Object.assign(weekly.times[0], { state: 'due', maybe: { ...maybe, id: 'z', day: '2027-02-04' } });
      }));
      await openPlan(page);
      const flagged = (name) =>
        page.run(`(() => {
          const row = [...top_().querySelectorAll('.reg, .plan-sub')].find((e) => e.querySelector('.reg-name, .plan-name, .plan-open')?.textContent === ${quoted(name)});
          return [...row.querySelectorAll('.flag')].map((f) => f.textContent + (f.classList.contains('problem') ? '!' : '')).join();
        })()`);
      expect((await flagged('Rent')) === '€500 of €980', `Rent reads ${await flagged('Rent')}`);
      expect((await flagged('Water')) === '€12 of €24!', `Water reads ${await flagged('Water')}`);
      // A payment far from the amount is asked about, and the line is still late.
      expect((await flagged('Phone')) === 'Late, due Mon 8!', `Phone reads ${await flagged('Phone')}`);
      await says(page, 'Paid to Corner Shop, €21?', 'Paid to Corner Shop on 4 Feb, €21?');
      await fits(page);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan asks whether a payment paid a line, and keeps the answer', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      const line = { name: 'Broadband', amount: 100, currency: 'EUR', varies: true, every: 'once', start: '2027-01-01' };
      await added(page, [line]);
      const mine = async () => (await asJson(page, '/api/plan')).lines.find((l) => l.name === line.name);
      const { id } = await mine();
      // The first account with a payment nothing else has: the line is then about that much, and shares no word with it.
      let found;
      for (const { id: account } of (await asJson(page, '/api/accounts')).accounts) {
        const [status, answer] = await ask(page, 'PUT', `/api/plan/lines/${id}`, { ...line, account });
        expect(status === 204, `the line was refused: ${answer}`);
        const [, payments] = await ask(page, 'GET', `/api/plan/lines/${id}/payments?due=2027-01-31`);
        const free = JSON.parse(payments).find((p) => !p.ticks_off);
        if (!free) continue;
        await ask(page, 'PUT', `/api/plan/lines/${id}`, { ...line, account, amount: Math.round(free.amount * 1.1) });
        found = (await mine()).late_before?.[0].maybe;
        if (found) break;
      }
      expect(found, 'no account has a payment to ask about');
      await openPlan(page);
      await says(page, `Paid to ${found.name}, `);
      const row = `top_().querySelector('[data-key="yes/${id}"]').closest('.reg')`;
      const said = await page.run(`${row}.innerText`);
      expect(!said.includes('Not paid'), `the row reads ${quoted(said)}`);
      await fits(page);
      await page.run(`${row}.scrollIntoView({ block: 'center' })`);
      await snap(page, 'plan-asks');
      await page.run(`top_().querySelector('[data-go="plan-line/${id}"]').click()`);
      await page.until(`!!top_().querySelector('.plan-line-time .plan-ask .btn')`, 'the line asks too');
      await page.settled();
      await snap(page, 'plan-line-asks');
      await back(page, 'Plan');
      const press = (which) => page.run(`top_().querySelector('[data-key="${which}/${id}"]').click()`);
      await page.run(`top_().querySelector('[data-key="no/${id}"]').focus()`);
      // The question folds away, so that the rows under it move up and do not jump.
      await page.run(`(() => {
        const ask = top_().querySelector('[data-key="no/${id}"]').closest('.plan-ask');
        new MutationObserver(() => ask.classList.contains('folding') && (window.folded_ = true)).observe(ask, { attributes: true });
      })()`);
      await press('no');
      await page.until(`!top_().querySelector('[data-key="yes/${id}"]')`, 'the no to be kept');
      expect(await page.run('window.folded_ === true'), 'the question went at once');
      const focused = await page.run(`document.activeElement.textContent`);
      expect(focused === line.name, `after No the focus is on ${quoted(focused)}`);
      await says(page, 'Not paid, January');
      const [not] = (await mine()).late_before;
      expect(not.state === 'late' && !not.maybe, `the time is ${JSON.stringify(not)}`);
      // Taken back, it is asked again.
      await ask(page, 'PUT', `/api/plan/lines/${id}/tick`, { due: not.due, paid: null });
      await page.run(`budget.reread()`);
      await page.until(`!!top_().querySelector('[data-key="yes/${id}"]')`, 'the question again');
      await press('yes');
      await page.until(`!top_().querySelector('[data-key="yes/${id}"]')`, 'the answer to be kept');
      await ask(page, 'PUT', `/api/plan/lines/${id}/tick`, { due: not.due, paid: null });
      await page.run(`budget.reread()`);
      await page.until(`!!top_().querySelector('[data-key="yes/${id}"]')`, 'the question once more');
      await page.run(`top_().querySelector('[data-go="plan-line/${id}"]').click()`);
      await page.until(`!!top_().querySelector('.plan-line-time .plan-ask .btn')`, 'the line asks');
      await page.settled();
      await page.run(`(() => {
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (...args) {
          if (/translateY/.test(args[0][0]?.transform)) (window.glided_ ||= []).push(this.className || this.tagName);
          return animate.apply(this, args);
        };
      })()`);
      await page.run(`top_().querySelector('.plan-line-time .plan-ask .btn').click()`);
      await page.until(`!top_().querySelector('.plan-line-time .plan-ask')`, 'the line’s answer to be kept');
      const glided = await page.run('window.glided_ || []');
      expect(glided.length > 0, `the page jumped: ${quoted(glided)}`);
      await back(page, 'Plan');
      const time = (await mine()).ticked_before;
      expect(time.state === 'paid' && time.by === 'hand' && time.day === found.day, `the time is ${JSON.stringify(time)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan is shared by ticking a person, who can look and not change it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [lamp]);
      await openPlan(page);
      await tap(page, 'button.row', 'Who sees your plan');
      await page.until(`heading_() === 'Who sees your plan'`, 'who sees the plan');
      await page.until(`!!byText_('.hint', 'They see every line, amount and date, never a hidden account’s name', top_())`, 'what a viewer sees, said before any tick');
      await page.run(`byText_('label.way', 'Sam', top_()).querySelector('input').click()`);
      await page.until(`!!byText_('.hint', 'Sam can look at your plan', top_())`, 'the tick to be saved');
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`heading_() === 'Plan' && top_().innerText.includes('You and Sam see your plan')`, 'the plan, shared');

      await finished(page);

      // The cookie outlives the page and every program on this address, so it is taken away whatever happens.
      const cookie = { name: 'dev-as', url: dev.site };
      let theirs;
      try {
        theirs = await open(dev.address, phone, false, (p) => p.send('Network.setCookie', { ...cookie, value: 'sam@example.com' }));
        await theirs.until(`!!document.querySelector('button.me')`, 'Sam’s page');
        await theirs.run(`budget.push('plan')`);
        await tap(theirs, 'button.row', 'Alex’s plan');
        await theirs.until(`heading_() === 'Alex’s plan' && !!top_().querySelector('.reg')`, 'Alex’s plan');
        // What was never paid must not pass for done with, and only its owner can tick it.
        await says(theirs, 'From Alex · view only', 'Rent', 'Money in', 'Hall lamp', 'Not paid, January');
        const controls = await theirs.run(`[...top_().querySelectorAll('button')].map((b) => b.textContent)`);
        expect(controls.length === 1 && controls[0] === 'Plan', `the shared plan offers ${quoted(controls)}`);
        const found = await text(theirs);
        expect(!/account hasn|see its account/i.test(found), `the shared plan speaks of an account: ${found}`);
        await snap(theirs, 'plan-shared');
        await finished(theirs);
      } finally {
        await browser.newPage({ ...phone }).then(async (p) => {
          await p.send('Network.deleteCookies', cookie);
          await p.close();
        });
      }
    });
  });

  await everyLook('plan empty starts from what repeats', 'several-no-plan', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openPlan(page);
    await says(page, 'No plan yet', '9 repeating payments', 'Start from nothing', 'Money in', 'Money out', 'Every Friday');
    expect((await page.run(`top_().querySelectorAll('.way input').length`)) === 10, 'the payments that repeat are not listed');
    await snap(page, 'plan-empty');
    await fits(page);
    // The last one is like no other, so no line that is added covers it.
    await page.run(`[...top_().querySelectorAll('.way input')].at(-1).click()`);
    await tap(page, 'button', 'Add 8');
    await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
    const { lines } = await asJson(page, '/api/plan');
    expect(lines.length === 8 && lines.every((l) => l.account), `the plan holds ${quoted(lines.map((l) => l.name))}`);
    await says(page, '1 repeating payment not in your plan');
    await tap(page, 'button', 'Look');
    // The move between own accounts is still offered beside it, unticked.
    await page.until(`top_().querySelectorAll('.way input').length === 2`, 'the ones that are left');
    await says(page, 'Payments that repeat', 'between your accounts', 'Add 1');
    await snap(page, 'plan-found');
    await fits(page);
    await finished(page);
  });

  await withState('several-stale', '', async (dev) => {
    await check('plan says why it cannot tell', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await says(page, 'Can’t tell', 'Its account hasn’t been read since 4 Feb');
      await snap(page, 'plan-stale');
      await fits(page);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan names what is left out of the sums and an account that cannot be seen', async () => {
      const page = await open(dev.address, { width: 360, height: 780 }, false, answering((body) => {
        const pocket = body.lines.find((l) => l.name === 'Main account');
        Object.assign(pocket, { status: 'late' });
        pocket.times[1].state = 'late';
        body.left_out = ['Boat club'];
        body.left = -12345;
        body.rate_day = '2027-02-01';
        body.lines.find((l) => l.name === 'Water').rate_day = '2027-02-01';
        const rent = body.lines.find((l) => l.name === 'Rent');
        Object.assign(rent, { account: null, account_gone: true, status: 'due', times: [{ due: '2027-02-25', state: 'due' }] });
        rent.name = 'A very long name for a line of a plan that goes on and on without end';
        rent.amount = 123456789012;
      }));
      await openPlan(page);
      await says(page, 'Short in February', 'Not counted, with no exchange rate: Boat club', 'You can’t see its account, so tick it by hand');
      expect(await page.run(`!!top_().querySelector('[aria-label^="Tick off A very long name"]')`), 'it cannot be ticked');
      const old = await page.run(`[...top_().querySelectorAll('.flag')].filter((f) => f.textContent === 'Old rate').length`);
      expect(old === 2, `"Old rate" stands ${old} times, not on the card and the one line`);
      // Which is late is said in words, not by the colour alone.
      await says(page, '1 of 4 paid, 1 late');
      await snap(page, 'plan-old-rate');
      await fits(page);
      await finished(page);
    });

    await check('plan draws what is short as a part of its bar, and covers what was paid first', async () => {
      // Sums, and the share of the bar each part takes: paid, still to pay, and left over or short.
      const cases = [
        ['Short', { in: 331000, out: 381000, paid: 137030, to_pay: 243970, left: -50000 }, [137030, 193970, 50000], 381000],
        ['Short', { in: 331000, out: 381000, paid: 350000, to_pay: 31000, left: -50000 }, [331000, 0, 50000], 381000],
        ['Short', { in: 1000000, out: 1000100, paid: 500000, to_pay: 500100, left: -100 }, [500000, 500000, 100], 1000100],
        ['Left over', { in: 400000, out: 381000, paid: 137030, to_pay: 243970, left: 19000 }, [137030, 243970, 19000], 400000],
      ];
      for (const [word, sums, parts, whole] of cases) {
        const page = await open(dev.address, phone, false, answering(`(body) => Object.assign(body, ${JSON.stringify(sums)})`));
        await openPlan(page);
        const drawn = await page.run(`[...top_().querySelectorAll('.plan-bar i')].map((e) => parseFloat(e.style.width))`);
        const wanted = parts.map((n) => (n / whole) * 100);
        expect(drawn.length === 3 && wanted.every((n, i) => Math.abs(drawn[i] - n) < 0.01), `the bar is ${quoted(drawn)}, not ${quoted(wanted)}`);
        const seen = await page.run(`top_().querySelectorAll('.plan-bar i')[2].getBoundingClientRect().width`);
        expect(word !== 'Short' || seen >= 4, `the short part is ${seen}px wide`);
        const keys = await page.run(`[...top_().querySelectorAll('.plan-legend div')].map((e) => [...e.querySelectorAll('span, b')].map((c) => c.textContent))`);
        const money = (n) => `€${(n / 100).toLocaleString('en-GB', { minimumFractionDigits: n % 100 ? 2 : 0 })}`;
        const legend = [['Paid', money(sums.paid)], ['Still to pay or set aside', money(sums.to_pay)], [word, money(Math.abs(sums.left))]];
        expect(quoted(keys) === quoted(legend), `the legend is ${quoted(keys)}, not ${quoted(legend)}`);
        await finished(page);
      }
    });

    await check('plan that did not load can be tried again', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = (...args) => {
          if (String(args[0]) !== '/api/plan') return real(...args);
          window.fetch = real;
          return Promise.reject(new TypeError('offline'));
        };
        budget.push('plan');
      })()`);
      await tap(page, 'button', 'Try again');
      await page.until(`!!top_().querySelector('.acc-list section')`, 'the plan');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan from what repeats is sorted into sections and what is left over follows', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await tap(page, 'button', 'Add 9');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      const read = () => asJson(page, '/api/plan');
      const change = async (name, fields) => {
        const { id } = (await read()).lines.find((l) => l.name === name);
        await page.run(`top_().querySelector('[data-go="plan-line/${id}"]').click()`);
        await page.until(`!!top_().querySelector('form [name="amount"]')`, `the page of ${name}`);
        for (const [field, value] of fields) await type(page, `form [name="${field}"]`, value);
        await page.run(`top_().querySelector('button.btn.main').click()`);
        await page.until(`heading_() === 'Plan' && !top_().querySelector('#pl-form')`, 'the plan again');
      };
      const heads = () => page.run(`[...top_().querySelectorAll('.reg-head h2')].map((e) => e.textContent)`);
      // The figure on the card, without the currency and the separators.
      const shown = () => page.run(`+top_().querySelector('.deck-fig .fig').textContent.replace(/[^0-9]/g, '')`);
      const before = await read();

      await change('Water', [['under', 'section'], ['fresh', 'Home'], ['amount', '39']]);
      await change('Choir', [['under', 'section'], ['fresh', 'Fun']]);
      await page.until(`[...top_().querySelectorAll('.reg-head h2')].some((e) => e.textContent === 'Fun')`, 'the new sections');
      const found = await heads();
      expect(found.includes('Home') && found.includes('Fun'), `the headings are ${quoted(found)}`);
      const after = await read();
      expect(before.left - after.left === 1500, `what is left went from ${before.left} to ${after.left}`);
      expect((await shown()) === Math.round(Math.abs(after.left) / 100), `the card reads ${await shown()} for ${after.left}`);
      await finished(page);
    });
  });

  // What the server answers Alex, whom it takes one with no cookie to be, asked from outside the page.
  const alexOf = (dev) => async (path, method = 'GET', body) => {
    const answer = await fetch(dev.site + path, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
    expect(answer.ok, `${method} ${path} answered ${answer.status}`);
    return answer.status === 204 ? null : answer.json();
  };
  // Every read fails while cut_ is on, though saves still go through; failed_ holds the ones that did.
  const cutReads = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.cut_ = true;
      window.failed_ = [];
      window.fetch = (url, options) => {
        if (!cut_ || (options?.method || 'GET') !== 'GET') return send(url, options);
        failed_.push(String(url));
        return Promise.reject(new TypeError('gone'));
      };
    })()`);
  const comeBack = (page) => page.run(`document.dispatchEvent(new Event('visibilitychange'))`);

  await withState('several-accounts', '', async (dev) => {
    await check('plan that stops being shared while it is open leaves nothing of it behind', async () => {
      const alex = alexOf(dev);
      const sam = (await alex('/api/period?ago=0')).people.find((one) => one.name === 'Sam').id;
      await alex('/api/plan/viewers', 'PUT', { people: [sam], was: [] });
      const names = (await alex('/api/plan')).lines.map((line) => line.name);

      const cookie = { name: 'dev-as', url: dev.site };
      try {
        const page = await open(dev.address, phone, false, (p) => p.send('Network.setCookie', { ...cookie, value: 'sam@example.com' }));
        await page.until(`!!document.querySelector('button.me')`, 'Sam’s page');
        await page.run(`budget.push('plan')`);
        await tap(page, 'button.row', 'Alex’s plan');
        await page.until(`heading_() === 'Alex’s plan' && !!top_().querySelector('.reg')`, 'Alex’s plan');
        await alex('/api/plan/viewers', 'PUT', { people: [], was: [sam] });
        await comeBack(page);
        await page.until(`top_().innerText.includes('This plan isn’t shared with you.')`, 'the plan to say it is not shared');
        const found = await text(page);
        const left = [...names, '€'].filter((one) => found.includes(one));
        expect(!left.length, `the page still shows ${quoted(left)}`);
        await finished(page, ['404']);
      } finally {
        const p = await browser.newPage({ ...phone });
        await p.send('Network.deleteCookies', cookie);
        await p.close();
      }
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan stays as it is, and says nothing, when coming back finds no network', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await page.settled();
      const before = await text(page);
      await page.run(`window.fetch = (address) => {
        if (String(address) === '/api/plan') window.asked_ = true;
        return Promise.reject(new TypeError('offline'));
      }`);
      await comeBack(page);
      await page.until(`window.asked_`, 'the plan to be asked for');
      expect((await toastText(page)) === '', `it says ${quoted(await toastText(page))}`);
      expect((await text(page)) === before, 'the screen changed');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan read again on coming back keeps the focus and the scroll', async () => {
      const page = await open(dev.address, { ...phone, height: 420 });
      await openPlan(page);
      await page.settled();
      const scrolled = await page.run(`(() => {
        const button = byText_('button', 'Start from nothing', top_());
        button.focus({ preventScroll: true });
        window.old_ = button;
        top_().scrollTop = 60;
        return top_().scrollTop;
      })()`);
      expect(scrolled > 0, 'the page does not scroll');
      await comeBack(page);
      await page.until(`!window.old_.isConnected`, 'the plan to be drawn again');
      const [focused, at] = await page.run(`[document.activeElement.textContent, top_().scrollTop]`);
      expect(focused === 'Start from nothing' && at === scrolled, `the focus is on ${quoted(focused)}, scrolled to ${at}`);
      await finished(page);
    });
  });

  // Holds one request back until release_() is called, and never answers the one for the home page, so that
  // nothing is read again after a save.
  const holding = (page, method, path) =>
    page.run(`(() => {
      const real = window.fetch;
      const gate = new Promise((done) => (window.release_ = done));
      window.fetch = async (address, options) => {
        if (String(address).startsWith('/api/period')) return new Promise(() => {});
        if (options.method !== ${quoted(method)} || String(address) !== ${quoted(path)}) return real(address, options);
        await gate;
        const answer = await real(address, options);
        window.answered_ = true;
        return answer;
      };
    })()`);

  await withState('several-accounts', '', async (dev) => {
    await check('plan does not share again with a person just taken off, before it is read again', async () => {
      const page = await open(dev.address, phone);
      const id = async (name) => (await asJson(page, '/api/period?ago=0')).people.find((one) => one.name === name).id;
      const [sam, jamie] = [await id('Sam'), await id('Jamie')];
      await ask(page, 'PUT', '/api/plan/viewers', { people: [sam], was: [] });
      await openPlan(page);
      await holding(page, 'PUT', '/api/plan/viewers');
      const box = (name) => `byText_('label.way', ${quoted(name)}, top_()).querySelector('input')`;
      await tap(page, 'button.row', 'Who sees your plan');
      await page.until(`heading_() === 'Who sees your plan'`, 'who sees the plan');
      await page.run(`${box('Sam')}.click()`);
      await back(page, 'Plan');
      await tap(page, 'button.row', 'Who sees your plan');
      await page.run('release_()');
      await page.until(`window.answered_ && heading_() === 'Who sees your plan'`, 'who sees the plan, again');
      expect(!(await page.run(`${box('Sam')}.checked`)), 'Sam is shown ticked again');
      await page.run(`${box('Jamie')}.click()`);
      await page.until(`!!byText_('.hint', 'Jamie can look', top_())`, 'the tick to be saved');
      const { viewers } = await asJson(page, '/api/plan');
      expect(quoted(viewers) === quoted([jamie]), `the server holds ${quoted(viewers)}`);
      await back(page, 'Plan');
      await says(page, 'You and Jamie see your plan');
      await finished(page);
    });
  });

  // A plan being started from what repeats, with the request that adds the lines still unanswered.
  const adding = async (dev) => {
    const page = await open(dev.address, phone);
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await added(page, [byHand('Gym', 20)]);
    await openPlan(page);
    await holding(page, 'POST', '/api/plan/lines');
    await tap(page, 'button', 'Look');
    await page.until(`top_().querySelectorAll('.way input').length === 10`, 'the payments that repeat');
    await tap(page, 'button', 'Add 9');
    return page;
  };

  await withState('several-no-plan', '', async (dev) => {
    await check('plan keeps the button off while the lines are added, whatever is ticked', async () => {
      const page = await adding(dev);
      await page.run(`top_().querySelector('.way input').click()`);
      expect(await page.run(`top_().querySelector('button.btn.main').disabled`), 'the button can be pressed again');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan adds the lines once though a read that left before the press answers during it', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await page.settled();
      await page.run(`(() => {
        const real = window.fetch;
        const read = new Promise((done) => (window.answerReads_ = done));
        const post = new Promise((done) => (window.release_ = done));
        window.posts_ = 0;
        window.fetch = async (address, options) => {
          if (options?.method === 'POST') {
            posts_++;
            await post;
            return real(address, options);
          }
          const answer = await real(address, options);
          if (String(address).startsWith('/api/plan')) {
            window.asked_ = true;
            await read;
            window.answered_ = true;
          }
          return answer;
        };
      })()`);
      await comeBack(page);
      await page.until(`window.asked_`, 'the plan to be read again');
      await tap(page, 'button', 'Add 9');
      await page.run('answerReads_()');
      await page.until(`window.answered_`, 'the read to be answered');
      await page.settled();
      await page.run(`top_().querySelector('.way input').click()`);
      // The card's button, and the one under the list.
      const buttons = `[...top_().querySelectorAll('[data-key^="add/"]')]`;
      const off = await page.run(`${buttons}.map((b) => b.disabled)`);
      expect(off.length === 2 && off.every(Boolean), `the buttons are off: ${quoted(off)}`);
      await page.run(`${buttons}.forEach((b) => b.click())`);
      expect((await page.run('posts_')) === 1, `the lines were sent ${await page.run('posts_')} times`);
      await page.run('release_()');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan closes no page but its own when the lines are added after going back', async () => {
      const page = await adding(dev);
      await back(page, 'Plan');
      await tap(page, 'button', 'Look');
      await page.run('release_()');
      await page.until(`window.answered_`, 'the lines to be added');
      await page.settled();
      const heading = await page.run('heading_()');
      expect(heading === 'Payments that repeat', `the page on top is ${quoted(heading)}`);
      // Of the ten, the move between own accounts was not ticked.
      await page.until(`top_().querySelectorAll('.way input').length === 1`, 'the page to hold what was not added');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan is read again before the page that added to it closes', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [byHand('Gym', 20)]);
      await openPlan(page);
      await tap(page, 'button', 'Look');
      await page.until(`top_().querySelectorAll('.way input').length === 10`, 'the payments that repeat');
      // Holds back the reading of the plan that follows the adding.
      await page.run(`(() => {
        const real = window.fetch;
        const gate = new Promise((done) => (window.release_ = done));
        window.fetch = async (address, options) => {
          if ((options?.method || 'GET') === 'GET' && String(address) === '/api/plan') {
            window.asked_ = true;
            await gate;
          }
          return real(address, options);
        };
      })()`);
      await tap(page, 'button', 'Add 9');
      await page.until(`window.asked_`, 'the plan to be read again');
      // Long enough for a page that does not wait to have gone.
      await new Promise((done) => setTimeout(done, 900));
      const heading = await page.run('heading_()');
      expect(heading === 'Payments that repeat', `the page on top is ${quoted(heading)}, over a plan not yet read`);
      await page.run('release_()');
      await page.until(`heading_() === 'Plan' && !top_().querySelector('.way input')`, 'the plan');
      await finished(page);
    });
  });

  // Loses the answer to the lines sent, whose server has kept them unless unsent_ is set; with cut_ no plan can be read.
  const losing = (page) =>
    page.run(`(() => {
      const real = window.fetch;
      window.fetch = async (address, options) => {
        const adds = options?.method === 'POST' && String(address) === '/api/plan/lines';
        if ((adds && window.unsent_) || (!adds && window.cut_ && String(address).startsWith('/api/plan'))) throw new TypeError('gone');
        const answer = await real(address, options);
        if (adds) throw new TypeError('gone');
        return answer;
      };
    })()`);
  const canAdd = `[...top_().querySelectorAll('[data-key^="add/"]')].some((b) => !b.disabled && b.getClientRects().length)`;

  await withState('several-no-plan', '', async (dev) => {
    await check('plan adds nothing twice when the answer to the adding was lost', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await losing(page);
      await page.run('window.cut_ = true');
      await tap(page, 'button', 'Add 9');
      await page.until(`top_().innerText.includes('This didn’t load')`, 'the page to say it could not be read again');
      expect(!(await page.run(canAdd)), 'the lines can be added again, unread');
      await page.run('window.cut_ = false');
      await tap(page, 'button', 'Try again');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      expect((await asJson(page, '/api/plan')).lines.length === 9, 'the lines were not added once');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan reads again what repeats when the adding failed, and keeps what was unticked', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [byHand('Gym', 20)]);
      await openPlan(page);
      await tap(page, 'button', 'Look');
      const rows = (n) => page.until(`top_().querySelectorAll('.way input').length === ${n} && !top_().querySelector('.bones')`, `${n} payments that repeat`);
      await rows(10);
      await losing(page);
      await page.run(`window.unsent_ = true; top_().querySelector('.way input').click()`);
      await page.run(`window.old_ = top_().querySelector('.way')`);
      await tap(page, 'button', 'Add 8');
      await page.until(`!window.old_.isConnected`, 'the payments to be read again');
      await rows(10);
      await page.run('window.unsent_ = false');
      await tap(page, 'button', 'Add 8');
      await rows(2);
      await back(page, 'Plan');
      expect((await asJson(page, '/api/plan')).lines.length === 9, 'the lines were not added once');
      await page.until(`top_().querySelectorAll('.acc-list section .reg').length > 1`, 'the plan under it to have them');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan does not tick a payment, once unticked, that turns out to be a move between own accounts', async () => {
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const real = window.fetch;
            window.fetch = async (...args) => {
              const answer = await real(...args);
              if (!window.name_ || String(args[0]) !== '/api/plan/repeats') return answer;
              const body = await answer.json();
              body.find((r) => r.name === name_).own = true;
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await openPlan(page);
      await page.run(`(() => {
        const box = top_().querySelector('.way input');
        box.click();
        window.old_ = box;
        window.name_ = box.closest('.way').querySelector('b').textContent;
      })()`);
      await comeBack(page);
      await page.until(`!window.old_.isConnected`, 'the plan to be drawn again');
      expect(!(await page.run(`byText_('label.way', name_, top_()).querySelector('input').checked`)), 'the move is ticked');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan offers a payment like one of its lines unticked, says so and does not count it', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      const like = (await asJson(page, '/api/plan/repeats')).find((r) => !r.own && !r.incoming && r.every === 'month');
      await added(page, [{ name: 'Cloud space', amount: like.amount, currency: like.currency, every: like.every, monthday: like.monthday, by_hand: true }]);
      await openPlan(page);
      await says(page, '8 repeating payments not in your plan');
      await tap(page, 'button', 'Look');
      await page.until(`top_().querySelectorAll('.way input').length === 10`, 'the payments that repeat');
      await says(page, 'like Cloud space in your plan', 'Add 8');
      const box = `[...top_().querySelectorAll('.way')].find((w) => w.textContent.includes('like Cloud space')).querySelector('input')`;
      expect(!(await page.run(`${box}.checked`)), 'it is ticked');
      await snap(page, 'plan-found-like');
      await fits(page);
      // Ticked all the same, it is added like any other.
      await page.run(`${box}.click()`);
      await says(page, 'Add 9');
      await tap(page, 'button', 'Add 9');
      await page.until(`heading_() === 'Plan' && !top_().textContent.includes('not in your plan')`, 'the plan, with nothing left to offer');
      expect((await asJson(page, '/api/plan')).lines.length === 10, 'they were not all added');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan ticks the one tapped of two repeating payments that read alike', async () => {
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const real = window.fetch;
            window.fetch = async (...args) => {
              const answer = await real(...args);
              if (String(args[0]) !== '/api/plan/repeats') return answer;
              const one = (await answer.json()).find((r) => !r.own && !r.incoming);
              return new Response(JSON.stringify([one, { ...one }]), answer);
            };
          })()`,
        }),
      );
      await openPlan(page);
      const boxes = () => page.run(`[...top_().querySelectorAll('.way input')].map((i) => i.checked)`);
      await page.run(`top_().querySelectorAll('.way input')[1].click()`);
      await says(page, 'Add 1');
      // Drawn again, the list keeps the tap on the same one.
      await page.run(`window.old_ = top_().querySelector('.way')`);
      await comeBack(page);
      await page.until(`!window.old_.isConnected`, 'the plan to be drawn again');
      expect(quoted(await boxes()) === quoted([true, false]), `ticked are ${quoted(await boxes())}`);
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan shows a move by its title and keeps its name for the line', async () => {
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const real = window.fetch;
            window.fetch = async (...args) => {
              const answer = await real(...args);
              if (String(args[0]) !== '/api/plan/repeats') return answer;
              const body = await answer.json();
              Object.assign(body.find((r) => r.own) ?? {}, { name: 'Sample words', title: 'To Holidays' });
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await openPlan(page);
      await says(page, 'To Holidays', 'between your accounts');
      expect(!(await text(page)).includes('Sample words'), 'the bank’s words are shown');
      await page.run(`byText_('label.way', 'To Holidays', top_()).querySelector('input').click()`);
      await tap(page, 'button', 'Add all 10');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      const names = (await asJson(page, '/api/plan')).lines.map((l) => l.name);
      expect(names.includes('Sample words') && !names.includes('To Holidays'), `the plan holds ${quoted(names)}`);
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan leads by a plain row to payments that are only like its lines', async () => {
      // Two that look like lines, and a move between own accounts.
      const page = await open(dev.address, { width: 360, height: 640 }, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const real = window.fetch;
            window.fetch = async (...args) => {
              const answer = await real(...args);
              if (String(args[0]) !== '/api/plan/repeats') return answer;
              const body = await answer.json();
              const like = body.filter((r) => !r.own).slice(0, 2).map((r) => ({ ...r, like: 'Gym' }));
              return new Response(JSON.stringify([...like, ...body.filter((r) => r.own)]), answer);
            };
          })()`,
        }),
      );
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [byHand('Gym', 20)]);
      await openPlan(page);
      await says(page, '2 payments like ones in your plan Add to your plan');
      expect(!(await page.run(`!!top_().querySelector('.acc-picked')`)), 'they are offered as missing from the plan');
      await snap(page, 'plan-like-row');
      await fits(page);
      await tap(page, 'button', '2 payments like ones');
      await page.until(`heading_() === 'Payments that repeat' && top_().querySelectorAll('.way input').length === 3`, 'the payments that repeat');
      const offered = await page.run(`[...top_().querySelectorAll('[data-key^="add/"]')].map((b) => b.textContent.trim()).join()`);
      expect(/^Add(,Add)*$/.test(offered), `with nothing ticked the buttons read ${offered}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan shows every amount in the person’s currency, with the line’s own beside it', async () => {
      // A line paid over its plan, by an amount the server gives in the person's currency.
      const page = await open(dev.address, phone, false, answering((body) => {
        const phoneLine = body.lines.find((l) => l.name === 'Phone');
        const paid = { due: phoneLine.times[0].due, state: 'paid', by: 'bank', day: '2027-02-08', amount: phoneLine.amount };
        phoneLine.times = [{ ...paid, amount_now: phoneLine.amount_now, over_now: 12345 }];
      }));
      const { me } = await asJson(page, '/api/period?ago=0');
      const [status] = await ask(page, 'PATCH', `/api/people/${me}`, { currency: 'KZT' });
      expect(status < 300, `choosing a currency answered ${status}`);
      await openPlan(page);
      await says(page, '₸493,038', '€980', '₸90,558 a year', 'Paid, ₸12,345 over');
      await fits(page);
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan adds what repeats though its figure is at an old rate', async () => {
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const real = window.fetch;
            window.fetch = async (address, options) => {
              const answer = await real(address, options);
              if (String(address) !== '/api/plan/repeats') return answer;
              return new Response(JSON.stringify((await answer.json()).map((r) => ({ ...r, rate_day: '2027-02-01' }))), answer);
            };
          })()`,
        }),
      );
      await openPlan(page);
      await says(page, 'rate of 1 Feb');
      await tap(page, 'button', 'Add 9');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      await finished(page);
    });
  });

  await withState('several-no-plan', '', async (dev) => {
    await check('plan offers a move between own accounts unticked and leaves it out of the counts', async () => {
      const page = await open(dev.address, phone);
      await openPlan(page);
      await says(page, '9 repeating payments', 'between your accounts', 'Add 9');
      const unticked = () =>
        page.run(`[...top_().querySelectorAll('.way input')].filter((i) => !i.checked).map((i) => i.closest('.way').querySelector('b').textContent)`);
      expect(quoted(await unticked()) === quoted(['To Main account']), `unticked are ${quoted(await unticked())}`);
      // It can still be ticked and added with the rest.
      const move = () => page.run(`byText_('label.way', 'To Main account', top_()).querySelector('input').click()`);
      await move();
      await says(page, 'Add all 10');
      await move();
      await snap(page, 'plan-own-move');
      await tap(page, 'button', 'Add 9');
      await page.until(`!top_().querySelector('.plan-say') && !!top_().querySelector('.acc-list section .reg')`, 'the plan');
      expect((await asJson(page, '/api/plan')).lines.length === 9, 'the move was added too');
      expect(!(await page.run(`top_().textContent.includes('not in your plan')`)), 'the move is counted as missing from the plan');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan shows what is late from last month before this month’s', async () => {
      const page = await open(dev.address, phone, false, answering((body) => {
        const rent = body.lines.find((l) => l.name === 'Rent');
        Object.assign(rent, { late_before: [{ due: '2027-01-31', state: 'late', by: null, day: null, amount: null }] });
      }));
      await openPlan(page);
      await says(page, 'Late, due 31 Jan');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan says a day that passed without being late was due, not is', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      // Made after its day, which nobody could have ticked.
      await added(page, [byHand('Dentist', 2)]);
      await openPlan(page);
      await says(page, 'Was due 2 Feb');
      expect(!(await text(page)).includes('Due Tue 2'), 'a day that passed is still said as to come');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan keeps a one-off that was not paid until it is ticked, and the ticked one to be taken back', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await added(page, [lamp]);
      await openPlan(page);
      await says(page, 'Not this month', 'Hall lamp', 'Not paid, January');
      await page.run(`top_().querySelector('[aria-label="Tick off Hall lamp"]').focus()`);
      await page.run(`document.activeElement.click()`);
      await page.until(`!top_().querySelector('[aria-label="Tick off Hall lamp"]')`, 'the tick to be taken');
      await says(page, 'Not this month', 'Hall lamp', 'Paid, January');
      const [focused, ticked] = await page.run(`[document.activeElement.textContent, !!document.activeElement.querySelector('.plan-tick.on')]`);
      expect(focused.includes('Hall lamp') && ticked, `the focus is on ${quoted(focused)}, ticked: ${ticked}`);
      await page.run(`document.activeElement.click()`);
      await tap(page, '.plan-line-time button', 'Untick');
      await page.until(`!byText_('.plan-line-time button', 'Untick')`, 'it to be taken back');
      await back(page, 'Plan');
      await page.until(`top_().innerText.includes('Not paid, January')`, 'it to stand unpaid again');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan multiplies no amount under a sum that another payment made', async () => {
      const page = await open(dev.address, phone, false, answering((body) => {
        body.lines.find((l) => l.name === 'Main account').times[0].amount = 34000;
      }));
      await openPlan(page);
      const shown = await page.run(`byText_('.reg', 'Main account', top_()).querySelector('.plan-sum').innerText`);
      expect(!shown.includes('×'), `the line reads ${quoted(shown)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan reads again who sees it on coming back, and keeps the focus', async () => {
      const page = await open(dev.address, phone);
      const id = async (name) => (await asJson(page, '/api/period?ago=0')).people.find((one) => one.name === name).id;
      const [sam, jamie] = [await id('Sam'), await id('Jamie')];
      await openPlan(page);
      await tap(page, 'button.row', 'Who sees your plan');
      await page.until(`heading_() === 'Who sees your plan'`, 'who sees the plan');
      const box = (name) => `byText_('label.way', ${quoted(name)}, top_()).querySelector('input')`;
      await page.run(`${box('Jamie')}.focus()`);
      // As a change made on another device would.
      await ask(page, 'PUT', '/api/plan/viewers', { people: [sam], was: [] });
      await comeBack(page);
      await page.until(`${box('Sam')}.checked`, 'Sam to be ticked');
      expect(await page.run(`document.activeElement === ${box('Jamie')}`), 'the focus moved');
      await page.run(`${box('Jamie')}.click()`);
      await page.until(`!!byText_('.hint', 'Sam and Jamie can look', top_())`, 'the tick to be saved');
      const { viewers } = await asJson(page, '/api/plan');
      expect(quoted(viewers.toSorted()) === quoted([sam, jamie].toSorted()), `the server holds ${quoted(viewers)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan a tick on a page that is out of date shares with nobody taken off since', async () => {
      const alex = alexOf(dev);
      const { people } = await alex('/api/period?ago=0');
      const [sam, jamie] = ['Sam', 'Jamie'].map((name) => people.find((one) => one.name === name).id);
      await alex('/api/plan/viewers', 'PUT', { people: [sam], was: [] });
      const page = await open(dev.address, phone);
      await openPlan(page);
      await tap(page, 'button.row', 'Who sees your plan');
      await page.until(`heading_() === 'Who sees your plan'`, 'who sees the plan');
      const box = (name) => `byText_('label.way', ${quoted(name)}, top_()).querySelector('input')`;
      await cutReads(page);
      await alex('/api/plan/viewers', 'PUT', { people: [], was: [sam] });
      await comeBack(page);
      await page.until(`failed_.filter((url) => url === '/api/plan').length === 2`, 'the reads that fail');
      await page.run(`cut_ = false; ${box('Jamie')}.focus(); ${box('Jamie')}.click()`);
      await page.until(`!${box('Sam')}.checked`, 'Sam to be shown as taken off');
      const { viewers } = await alex('/api/plan');
      expect(!viewers.length && !(await page.run(`${box('Jamie')}.checked`)), `the server holds ${quoted(viewers)}`);
      expect((await toastText(page)).includes('had changed since'), await toastText(page));
      expect(await page.run(`document.activeElement === ${box('Jamie')}`), 'the focus moved');
      await back(page, 'Plan');
      await page.until(`top_().innerText.includes('Only you see it')`, 'the plan to say only you');
      await tap(page, 'button.row', 'Who sees your plan');
      await page.until(`heading_() === 'Who sees your plan'`, 'who sees the plan, again');
      await page.run(`${box('Jamie')}.click()`);
      await page.until(`!!byText_('.hint', 'Jamie can look', top_())`, 'the tick to be saved');
      const after = (await alex('/api/plan')).viewers;
      expect(quoted(after) === quoted([jamie]), `the server holds ${quoted(after)}`);
      await finished(page, ['409']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('plan with no currency to add up in shows its lines and no sum', async () => {
      // What the server answers once no bank is connected and the lines are in several currencies.
      const page = await open(dev.address, phone, false, answering((body) => {
        Object.assign(body, { currency: { code: '', decimals: 0 }, left: 0, in: 0, out: 0, paid: 0, to_pay: 0, to_arrive: 0 });
        body.left_out = body.lines.map((line) => line.name);
        for (const line of body.lines) line.counts_now = null;
      }));
      await openPlan(page);
      await says(page, 'Your lines are in more than one currency, so they aren’t added up.', 'Rent', '€980');
      const sums = await page.run(`[...top_().querySelectorAll('.deck-card .fig, .reg-head span, .acc-legend')].map((e) => e.textContent)`);
      expect(!sums.length, `it adds up ${quoted(sums)}`);
      await fits(page);
      await finished(page);
    });
  });
}
