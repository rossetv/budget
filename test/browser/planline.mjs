// One line of the Plan: adding it, changing it, and saying what was paid. The made-up household's today is
// 10 February 2027.
import { loseAnswer } from './lost.mjs';

export default async function planline(helpers) {
  const { withState, everyLook, check, open, finished, phone, fits, expect, tap, type, pickDay, snap, quoted, asJson, ask, toastText } =
    helpers;

  const save = `top_().querySelector('button.btn.main')`;
  const control = (name) => `form [name="${name}"]`;
  const value = (page, name) => page.run(`top_().querySelector(${quoted(control(name))}).value`);
  const labels = (page) => page.run(`[...top_().querySelectorAll('form .field b')].map((b) => b.textContent)`);

  // openLine shows the page of the line with the name, or of a new one without a name.
  async function openLine(dev, name, size = phone, dark = false) {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const id = name ? (await asJson(page, '/api/plan')).lines.find((l) => l.name === name).id : null;
    await page.run(`budget.push('plan-line', ${quoted(id)})`);
    await page.until(`!!top_().querySelector('form')`, `the page of ${name || 'a new line'}`);
    return page;
  }
  const lineNamed = async (page, name) => (await asJson(page, '/api/plan')).lines.find((l) => l.name === name);
  const gone = (page) => page.until(`!top_() || !top_().querySelector('#pl-form')`, 'the page to close');

  await withState('several-accounts', 'jamie', async (dev) => {
    await check('planline the first line of money out needs no section', async () => {
      const page = await openLine(dev);
      const under = () => page.run(`top_().querySelector('[name="under"]').selectedOptions[0].textContent`);
      expect((await under()) === 'Money out', `it goes under ${quoted(await under())}`);
      await type(page, control('name'), 'Gym');
      await type(page, control('amount'), '25');
      expect(!(await page.run(`${save}.disabled`)), 'it cannot be added without a section');
      // A new section that was asked for still wants its name.
      await type(page, control('under'), 'section');
      const said = () => page.run(`[...top_().querySelectorAll('form .wrong')].map((e) => e.textContent).join()`);
      expect((await said()) === 'Name the section.' && (await page.run(`${save}.disabled`)), `it says ${quoted(await said())}`);
      await type(page, control('fresh'), 'Free time');
      expect(!(await said()) && !(await page.run(`${save}.disabled`)), `it still says ${quoted(await said())}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('planline a new line is kept as typed, under an existing section however it is spelt', async () => {
      const page = await openLine(dev);
      expect(await page.run(`${save}.disabled`), 'an empty line can be added');
      await type(page, control('name'), 'Gym');
      // Left with a wrong amount or with no name for the new section, the field says why the button is off.
      const said = () => page.run(`[...top_().querySelectorAll('form .wrong')].map((e) => e.textContent)`);
      await type(page, control('amount'), '-20');
      await page.run(`top_().querySelector(${quoted(control('amount'))}).focus(); top_().querySelector(${quoted(control('name'))}).focus()`);
      expect((await said()).includes('Enter an amount more than zero.'), `it says ${quoted(await said())}`);
      await type(page, control('amount'), '25.50');
      expect((await said()).length === 0, `it still says ${quoted(await said())}`);
      await type(page, control('under'), 'section');
      expect((await said()).includes('Name the section.') && (await page.run(`${save}.disabled`)), `it says ${quoted(await said())}`);
      await type(page, control('fresh'), 'free time');
      await page.run(`${save}.click()`);
      await gone(page);
      const line = await lineNamed(page, 'Gym');
      expect(line?.amount === 2550 && line.section === 'Free time' && line.every === 'month', `kept ${quoted(line)}`);
      expect(!!line.account && !line.by_hand, `not looked for in an account: ${quoted(line)}`);
      await finished(page);
    });

    await check('planline every 2 weeks waits for a starting day, and every year for a month', async () => {
      const page = await openLine(dev);
      await type(page, control('name'), 'Window cleaner');
      await type(page, control('amount'), '12');
      await type(page, control('every'), '2weeks');
      expect(await page.run(`${save}.disabled`), 'it can be added with no starting day');
      await pickDay(page, control('on'), '2027-02-12');
      expect(!(await page.run(`${save}.disabled`)), 'a starting day is not enough');
      await type(page, control('every'), 'year');
      await type(page, control('on'), '2028-01-01');
      await tap(page, 'form .seg label', 'Money in');
      const shown = await labels(page);
      expect(shown.includes('Comes into') && !shown.includes('Goes under'), `money in shows ${quoted(shown)}`);
      await page.run(`${save}.click()`);
      await gone(page);
      const line = await lineNamed(page, 'Window cleaner');
      expect(line?.every === 'year' && line.start === '2028-01-01' && line.incoming && !line.section, `kept ${quoted(line)}`);
      await finished(page);
    });

    await check('planline a refusal is shown as it is written and loses nothing typed', async () => {
      const page = await openLine(dev);
      await type(page, control('name'), 'Far off');
      await type(page, control('amount'), '5');
      await type(page, control('every'), '4weeks');
      await pickDay(page, control('on'), '2060-01-01');
      await page.run(`${save}.click()`);
      await page.until(`document.getElementById('toast').textContent.includes('A start is within 10 years of today.')`, 'the sentence');
      expect((await value(page, 'name')) === 'Far off' && (await value(page, 'on')) === '2060-01-01', 'what was typed is gone');
      expect(!(await page.run(`${save}.disabled`)), 'it cannot be tried again');
      await finished(page, ['409']);
    });

    await check('planline changing the amount keeps a line ticked by hand on its account', async () => {
      const page = await openLine(dev, 'Parking permit');
      const before = await lineNamed(page, 'Parking permit');
      await type(page, control('amount'), '65');
      await page.run(`${save}.click()`);
      await gone(page);
      const after = await lineNamed(page, 'Parking permit');
      expect(after.amount === 6500 && after.by_hand && after.start === before.start, `kept ${quoted(after)}`);
      expect(quoted(after.account) === quoted(before.account), `the account went from ${quoted(before.account)} to ${quoted(after.account)}`);
      await finished(page);
    });

    await check('planline a time is said paid and taken back, or given one of the bank’s payments', async () => {
      const page = await openLine(dev, 'Phone');
      const said = async (name) => (await lineNamed(page, name)).times[0];
      await type(page, control('name'), 'Phone, not saved yet');
      await tap(page, '.plan-line-time button', 'Tick off');
      await page.until(`!!byText_('.plan-line-time button', 'Untick')`, 'the way to take it back');
      let time = await said('Phone');
      expect(time.state === 'paid' && time.by === 'hand', `paid by hand is ${quoted(time)}`);
      expect((await value(page, 'name')) === 'Phone, not saved yet', 'saying it lost what was typed');
      await tap(page, '.plan-line-time button', 'Untick');
      await page.until(`!byText_('.plan-line-time button', 'Untick')`, 'it to be taken back');
      time = await said('Phone');
      expect(time.by === null && time.state !== 'paid', `taken back is ${quoted(time)}`);
      await finished(page);

      const other = await openLine(dev, 'Heating');
      await tap(other, '.plan-line-time button', 'Untick');
      await other.until(`!!byText_('.plan-line-time button', 'Take back')`, 'the bank’s tick to be taken off');
      await tap(other, '.plan-line-time button', 'Pick payment');
      await other.until(`!!byText_('.plan-line-picks button', '74.30')`, 'the payments');
      await other.run(`top_().scrollTop = top_().scrollHeight`);
      await snap(other, 'plan-line-picks');
      await tap(other, '.plan-line-picks button', '74.30');
      await other.until(`!!byText_('.plan-line-time button', 'Untick')`, 'the pick to be kept');
      const picked = (await lineNamed(other, 'Heating')).times[0];
      expect(picked.by === 'hand' && picked.amount === 7430, `picked is ${quoted(picked)}`);
      await finished(other);
    });

    await check('planline two payments of one day and amount are told apart', async () => {
      const page = await openLine(dev, 'Rent');
      await page.run(`(() => {
        const real = window.fetch;
        window.sent_ = [];
        window.fetch = async (...args) => {
          if (args[1]?.method === 'PUT') {
            sent_.push(JSON.parse(args[1].body));
            return new Response(null, { status: 204 });
          }
          const answer = await real(...args);
          if (!String(args[0]).includes('/payments?')) return answer;
          const list = await answer.json();
          const rent = list.find((x) => x.amount === 98000);
          return new Response(JSON.stringify([rent, { ...rent, id: 'twin' }]), answer);
        };
      })()`);
      await tap(page, '.plan-line-time button', 'Pick payment');
      await page.until(`top_().querySelectorAll('.plan-line-picks button').length === 2`, 'both payments');
      const now = await page.run(`[...top_().querySelectorAll('.plan-line-picks button')].map((b) => !!b.querySelector('[aria-label="This one now"]'))`);
      expect(quoted(now) === quoted([true, false]), `in use are ${quoted(now)}`);
      await page.run(`top_().querySelector('[data-k="pay twin"]').click()`);
      await page.until(`sent_.length === 1`, 'the other to be picked');
      expect((await page.run(`sent_[0].payment`)) === 'twin', 'another payment was picked');
      // The server cannot tell which of the two it kept, so the tick stays where the finger was.
      await page.until(`!top_().querySelector('.plan-line-picks')`, 'the payments to close');
      await tap(page, '.plan-line-time button', 'Pick payment');
      await page.until(`top_().querySelectorAll('.plan-line-picks button').length === 2`, 'both payments again');
      const then = await page.run(`[...top_().querySelectorAll('.plan-line-picks button')].map((b) => !!b.querySelector('[aria-label="This one now"]'))`);
      expect(quoted(then) === quoted([false, true]), `after the tap, in use are ${quoted(then)}`);
      // Unticked, the time is paid by whatever the server finds next, and the tap is forgotten.
      await tap(page, '.plan-line-time button', 'Untick');
      await page.until(`sent_.length === 2 && !top_().querySelector('.plan-line-picks')`, 'the time to be unticked');
      await tap(page, '.plan-line-time button', 'Pick payment');
      await page.until(`top_().querySelectorAll('.plan-line-picks button').length === 2`, 'both payments once more');
      const found = await page.run(`[...top_().querySelectorAll('.plan-line-picks button')].map((b) => !!b.querySelector('[aria-label="This one now"]'))`);
      expect(quoted(found) === quoted([true, false]), `after unticking, in use are ${quoted(found)}`);
      await finished(page);
    });

    await check('planline a time of last month that is still late is listed with its tick', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const { id } = await lineNamed(page, 'Phone');
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (...args) => {
          const answer = await real(...args);
          if (String(args[0]) !== '/api/plan') return answer;
          const body = await answer.json();
          body.lines.find((l) => l.id === ${quoted(id)}).late_before = [{ due: '2027-01-31', state: 'late', by: null, day: null, amount: null }];
          return new Response(JSON.stringify(body), answer);
        };
      })()`);
      await page.run(`budget.push('plan-line', ${quoted(id)})`);
      await page.until(`!!top_().querySelector('.plan-line-time')`, 'the times');
      const shown = await page.run(`[...top_().querySelectorAll('h2.sec, .plan-line-time .row')].map((e) => e.innerText.replace(/\\s+/g, ' '))`);
      expect(shown[0] === 'Last month' && /31 Jan.*Late.*Tick off/.test(shown[1]) && shown[2] === 'This month', `the times are ${quoted(shown)}`);
      await finished(page);
    });

    await check('planline an account that can’t be seen is kept, and money in turned out saves the section shown', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const before = await lineNamed(page, 'Salary');
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (...args) => {
          const answer = await real(...args);
          if (String(args[0]) !== '/api/plan') return answer;
          const body = await answer.json();
          Object.assign(body.lines.find((l) => l.id === ${quoted(before.id)}), { account: null, account_gone: true });
          return new Response(JSON.stringify(body), answer);
        };
      })()`);
      await page.run(`budget.push('plan-line', ${quoted(before.id)})`);
      await page.until(`!!top_().querySelector('form')`, 'the page of the line');
      expect((await value(page, 'account')) === 'gone', 'the account it has is not the one selected');
      await tap(page, 'form .seg label', 'Money out');
      const under = await page.run(`top_().querySelector('[name="under"]').selectedOptions[0].textContent`);
      await page.run(`${save}.click()`);
      await page.until(`!top_().querySelector('#pl-form')`, 'the page to close');
      // This page's answers are changed above, so the line is read on another.
      const fresh = await open(dev.address, phone);
      await fresh.settled();
      const after = await lineNamed(fresh, 'Salary');
      expect(quoted(after.account) === quoted(before.account) && !after.by_hand, `the account went: ${quoted(after)}`);
      expect(!after.incoming && after.section === under.split(',')[0], `"${under}" was shown and ${quoted(after.section)} saved`);
      await finished(page);
    });

    await check('planline two accounts of one name and no number are told apart by their banks', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (...args) => {
          const answer = await real(...args);
          if (String(args[0]) !== '/api/accounts') return answer;
          const body = await answer.json();
          body.accounts.slice(0, 2).forEach((account, i) =>
            Object.assign(account, { name: 'Savings', ending: '', bank: ['Example Bank', 'Sample Bank'][i] }),
          );
          return new Response(JSON.stringify(body), answer);
        };
      })()`);
      await page.run(`budget.push('plan-line', null)`);
      await page.until(`!!top_().querySelector('select[name=account]')`, 'the page of a new line');
      const offered = await page.run(`[...top_().querySelector('select[name=account]').options].map((o) => o.textContent)`);
      expect(
        offered.includes('Savings (Example Bank)') && offered.includes('Savings (Sample Bank)'),
        `offered ${quoted(offered)}`,
      );
      await finished(page);
    });

    await check('planline the capitals of a section only the line uses are taken as typed', async () => {
      // The tram pass is the one line under its section.
      const page = await openLine(dev, 'Tram pass');
      await type(page, control('under'), 'section');
      await type(page, control('fresh'), 'GETTING AROUND');
      await page.run(`${save}.click()`);
      await gone(page);
      expect((await lineNamed(page, 'Tram pass')).section === 'GETTING AROUND', 'the capitals were not kept');
      await finished(page);
    });

    await check('planline the tick stays on the one tapped of two alike taken from another line', async () => {
      const page = await openLine(dev, 'Rent');
      await page.run(`(() => {
        const real = window.fetch;
        window.sent_ = [];
        window.fetch = async (...args) => {
          if (args[1]?.method === 'PUT') {
            sent_.push(JSON.parse(args[1].body));
            return new Response(null, { status: 204 });
          }
          const answer = await real(...args);
          if (!String(args[0]).includes('/payments?')) return answer;
          const rent = (await answer.json()).find((x) => x.amount === 98000);
          const both = [rent, { ...rent, id: 'twin' }];
          return new Response(JSON.stringify(sent_.length ? both : both.map((x) => ({ ...x, ticks_off: 'Heating' }))), answer);
        };
      })()`);
      const picks = () => page.until(`top_().querySelectorAll('.plan-line-picks button.row').length === 2`, 'both payments');
      await tap(page, '.plan-line-time button', 'Pick payment');
      await page.until(`!!top_().querySelector('.plan-line-picks button.row')`, 'the payments');
      await page.run(`top_().querySelector('.plan-line-others')?.click()`);
      await picks();
      await page.run(`top_().querySelector('[data-k="pay twin"]').click()`);
      await tap(page, '#sheet button', 'Use it for Rent', 'document');
      await page.until(`sent_.length === 1 && !document.querySelector('#sheet[open]') && !top_().querySelector('.plan-line-picks')`, 'the pick to be kept');
      await page.settled();
      await tap(page, '.plan-line-time button', 'Pick payment');
      await picks();
      const now = await page.run(`[...top_().querySelectorAll('.plan-line-picks button.row')].map((b) => !!b.querySelector('[aria-label="This one now"]'))`);
      expect(quoted(now) === quoted([false, true]), `in use are ${quoted(now)}`);
      await finished(page);
    });

    await check('planline another line’s payment is taken only after asking', async () => {
      const page = await openLine(dev, 'Rent');
      const heating = async () => (await lineNamed(page, 'Heating')).times[0].state;
      await tap(page, '.plan-line-time button', 'Pick payment');
      await page.until(`!!top_().querySelector('.plan-line-picks button')`, 'the payments');
      await page.run(`byText_('.plan-line-picks button', 'others', top_())?.click()`);
      await tap(page, '.plan-line-picks button', 'ticks off Heating');
      await tap(page, '#sheet button', 'Leave it with Heating', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the question to go');
      expect((await heating()) === 'paid', 'it was taken without a yes');
      await tap(page, '.plan-line-picks button', 'ticks off Heating');
      await tap(page, '#sheet button', 'Use it for Rent', 'document');
      await page.until(`!!byText_('.plan-line-time .hint', 'as you said')`, 'the pick to be kept');
      expect((await heating()) !== 'paid', 'Heating is still paid');
      await finished(page);
    });

    await check('planline ticking a line off by hand keeps the currency of its amount', async () => {
      const own = await open(dev.address, phone);
      const { me } = await asJson(own, '/api/period?ago=0');
      const [status] = await ask(own, 'PATCH', `/api/people/${me}`, { currency: 'KZT' });
      expect(status < 300, `choosing a currency answered ${status}`);
      await finished(own);

      const page = await openLine(dev, 'Rent');
      await type(page, control('account'), '');
      await page.run(`${save}.click()`);
      await gone(page);
      const rent = await lineNamed(page, 'Rent');
      expect(rent.by_hand && rent.currency === 'EUR' && rent.amount === 98000, `kept ${quoted(rent)}`);
      await finished(page);

      // With nothing typed there is no figure to carry over, so it is in the currency the label then names.
      const fresh = await openLine(dev);
      await type(fresh, control('name'), 'Lessons');
      await type(fresh, control('account'), '');
      await type(fresh, control('amount'), '5000');
      await fresh.run(`${save}.click()`);
      await gone(fresh);
      const lessons = await lineNamed(fresh, 'Lessons');
      expect(lessons.currency === 'KZT', `kept ${quoted(lessons)}`);
      await finished(fresh);
    });

    await check('planline an emptied amount is in one’s own currency again', async () => {
      const own = await open(dev.address, phone);
      const { me } = await asJson(own, '/api/period?ago=0');
      const [status] = await ask(own, 'PATCH', `/api/people/${me}`, { currency: 'KZT' });
      expect(status < 300, `choosing a currency answered ${status}`);
      await finished(own);
      const page = await openLine(dev);
      await type(page, control('name'), 'Dance lessons');
      await type(page, control('amount'), '25000');
      await type(page, control('account'), '');
      const named = async (currency) => (await labels(page)).some((l) => currency.test(l));
      expect(await named(/euro/i), `the figure typed for euros reads ${quoted(await labels(page))}`);
      await type(page, control('amount'), '');
      expect(await named(/tenge/i), `emptied it reads ${quoted(await labels(page))}`);
      await type(page, control('amount'), '25000');
      await page.run(`${save}.click()`);
      await gone(page);
      const line = await lineNamed(page, 'Dance lessons');
      expect(line.currency === 'KZT' && line.amount === 2500000, `kept ${quoted(line)}`);
      await finished(page);
    });

    await check('planline a time of last month ticked by hand is listed with its untick', async () => {
      const list = await open(dev.address, phone);
      await list.settled();
      const lessons = { name: 'Music lessons', amount: 3000, currency: 'EUR', every: 'month', monthday: 31, section: 'Home', by_hand: true };
      const [status, answer] = await ask(list, 'POST', '/api/plan/lines', [lessons]);
      expect(status === 200, answer);
      const { id } = await lineNamed(list, lessons.name);
      const [ticked] = await ask(list, 'PUT', `/api/plan/lines/${id}/tick`, { due: '2027-01-31', paid: true });
      expect(ticked === 204, `the tick answered ${ticked}`);
      await finished(list);
      const page = await openLine(dev, lessons.name);
      const shown = () => page.run(`[...top_().querySelectorAll('h2.sec, .plan-line-time .row')].map((e) => e.innerText.replace(/\\s+/g, ' '))`);
      const before = await shown();
      expect(before[0] === 'Last month' && /31 Jan.*as you said.*Untick/.test(before[1]), `the times are ${quoted(before)}`);
      await snap(page, 'plan-line-last-month');
      await tap(page, '.plan-line-time button', 'Untick');
      await page.until(`top_().querySelector('.plan-line-time .row').innerText.includes('Tick off')`, 'the tick to be taken back');
      await finished(page);
    });

    await check('planline a comma before two digits is read as decimals', async () => {
      const page = await openLine(dev);
      await type(page, control('name'), 'Newspaper');
      await type(page, control('amount'), '12,50');
      await page.run(`${save}.click()`);
      await gone(page);
      expect((await lineNamed(page, 'Newspaper'))?.amount === 1250, 'the amount is not 12.50');
      await finished(page);
    });

    await check('planline an amount of three decimals is saved unchanged by a browser with a decimal comma', async () => {
      const german = (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', { source: `Object.defineProperty(navigator, 'language', { get: () => 'de-DE' })` });
      const page = await open(dev.address, phone, false, german);
      await page.settled();
      const line = { name: 'Club dues', amount: 12500, currency: 'BHD', every: 'month', monthday: 5, section: 'Home' };
      const [status, body] = await ask(page, 'POST', '/api/plan/lines', [line]);
      expect(status === 200, body);
      await page.run(`budget.push('plan-line', ${quoted(JSON.parse(body).ids[0])})`);
      await page.until(`!!top_().querySelector('form')`, 'the page of the line');
      await page.run(`${save}.click()`);
      await gone(page);
      const kept = await lineNamed(page, 'Club dues');
      expect(kept.amount === 12500, `the amount became ${kept.amount}`);
      await finished(page);
    });

    await check('planline a payment in focus keeps it when the page is read again', async () => {
      const page = await openLine(dev, 'Heating');
      await tap(page, '.plan-line-time button', 'Pick payment');
      await tap(page, '.plan-line-picks button', 'others');
      await page.until(`top_().querySelectorAll('.plan-line-picks button.row').length > 1`, 'the payments');
      await page.run(`window.had_ = top_().querySelectorAll('.plan-line-picks button')[1]; had_.focus(); budget.reread()`);
      await page.until(`!had_.isConnected`, 'the list to be drawn again');
      expect(
        await page.run(`document.activeElement.closest('.plan-line-picks') !== null && document.activeElement.textContent === had_.textContent`),
        'the focus left the payment',
      );
      await finished(page);
    });

    await check('planline a line is taken out only after asking', async () => {
      const page = await openLine(dev, 'Film club');
      await tap(page, 'button.acc-remove', 'Take it out of the plan');
      await tap(page, '#sheet button', 'Keep it', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the question to go');
      expect(!!(await lineNamed(page, 'Film club')), 'it went without a yes');
      await tap(page, 'button.acc-remove', 'Take it out of the plan');
      await tap(page, '#sheet button', 'Take it out', 'document');
      await gone(page);
      expect(!(await lineNamed(page, 'Film club')), 'it is still there');
      expect(!(await toastText(page)).includes('no longer here'), 'the page read a line that is gone');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('planline an amount typed for another currency stays in it when None is picked', async () => {
      const first = await open(dev.address, phone);
      await first.settled();
      const dollars = (await asJson(first, '/api/accounts')).accounts.find((a) => a.currency === 'USD').id;
      const loose = { name: 'Allotment', amount: 3000, currency: 'EUR', every: 'month', monthday: 20, section: 'Home', by_hand: true };
      const [status, answer] = await ask(first, 'POST', '/api/plan/lines', [loose]);
      expect(status === 200, answer);
      await finished(first);

      // A new line, one through an account, and one ticked by hand with no account.
      for (const [name, was] of [[null, ''], ['Rent', '980'], ['Allotment', '30']]) {
        const page = await openLine(dev, name);
        if (!name) await type(page, control('name'), 'Lessons');
        if (!name) await type(page, control('amount'), '25');
        const home = await value(page, 'account');
        await type(page, control('account'), dollars);
        expect((await value(page, 'amount')) === '', `${name}: ${quoted(await value(page, 'amount'))} was carried into dollars`);
        // Going back brings back the figure that stood there.
        await type(page, control('account'), home);
        expect((await value(page, 'amount')) === (was || '25'), `${name}: back again it reads ${quoted(await value(page, 'amount'))}`);
        await type(page, control('account'), dollars);
        await type(page, control('amount'), '40');
        await type(page, control('account'), '');
        const shown = await labels(page);
        expect((await value(page, 'amount')) === '40' && shown.some((l) => /dollar/i.test(l)), `${name}: it reads ${quoted(await value(page, 'amount'))} under ${quoted(shown)}`);
        await page.run(`${save}.click()`);
        await gone(page);
        const line = await lineNamed(page, name || 'Lessons');
        expect(line.amount === 4000 && line.currency === 'USD' && line.by_hand, `kept ${quoted(line)}`);
        await finished(page);
      }
    });
  });

  await withState('new-admin', '', async (dev) => {
    await check('planline with no currency yet a line says what is missing, and is kept once there is one', async () => {
      const page = await openLine(dev);
      await type(page, control('name'), 'Gym');
      await type(page, control('amount'), '25');
      const said = () => page.run(`top_().querySelector('form').textContent.includes('Your profile')`);
      expect((await page.run(`${save}.disabled`)) && (await said()), 'nothing says why it cannot be added');
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'EUR' });
      expect(status < 300, `choosing a currency answered ${status}`);
      await finished(page);

      const again = await openLine(dev);
      await type(again, control('name'), 'Gym');
      await type(again, control('amount'), '25');
      await again.run(`${save}.click()`);
      await gone(again);
      expect((await lineNamed(again, 'Gym'))?.currency === 'EUR', 'it was not kept');
      await finished(again);
    });
  });

  await everyLook('planline the pages of a new and an old line fit', 'several-accounts', '', async (dev, size, dark) => {
    for (const [name, picture] of [[null, 'plan-line-new'], ['Heating', 'plan-line-edit']]) {
      const page = await openLine(dev, name, size, dark);
      await page.settled();
      await fits(page);
      await snap(page, picture);
      if (name) {
        await page.run(`top_().scrollTop = top_().scrollHeight`);
        await snap(page, 'plan-line-edit-end');
      }
      await finished(page);
    }
  });

  await withState('several-accounts', '', async (dev) => {
    const says = (words) => `top_().querySelector('#pl-form > .wrong')?.textContent === '${words}'`;
    async function lost(name, kept) {
      const page = await openLine(dev);
      await type(page, control('name'), name);
      await type(page, control('amount'), '25');
      await loseAnswer(page, '/api/plan/lines', kept);
      await page.run(`${save}.click()`);
      await page.until(says('Not confirmed'), 'what became of it');
      await type(page, control('amount'), '26');
      expect((await page.run(says('Not confirmed'))) && (await page.run(`${save}.disabled`)), 'it can be added again before the plan is read');
      await page.run('letRead_()');
      return page;
    }
    const named = async (page, name) => (await asJson(page, '/api/plan')).lines.filter((l) => l.name === name);

    await check('planline a line whose answer is lost closes where it was kept', async () => {
      const page = await lost('Gym', true);
      await gone(page);
      expect((await named(page, 'Gym')).length === 1, 'not kept once');
      await finished(page);
    });

    await check('planline a line whose answer is lost is offered again where it was not kept', async () => {
      const page = await lost('Swimming', false);
      await page.until(says('Not saved'), 'that it was not saved');
      expect(!(await page.run(`${save}.disabled`)), 'Add stays off');
      expect((await value(page, 'name')) === 'Swimming' && (await value(page, 'amount')) === '26', 'what was typed is gone');
      await page.run(`${save}.click()`);
      await gone(page);
      expect((await named(page, 'Swimming')).length === 1, 'not kept once');
      await finished(page);
    });

    await check('planline a line left while it is not confirmed, and not kept, is still said', async () => {
      const page = await openLine(dev);
      await type(page, control('name'), 'Rowing');
      await type(page, control('amount'), '25');
      await loseAnswer(page, '/api/plan/lines', false);
      await page.run(`${save}.click()`);
      await page.until(says('Not confirmed'), 'what became of it');
      await page.run('budget.leave()');
      await page.until(`!!byText_('#sheet button', 'Discard changes')`, 'the question');
      await page.run(`byText_('#sheet button', 'Discard changes').click()`);
      await page.until(`heading_() !== 'Add to your plan'`, 'the page to close');
      await page.run('letRead_()');
      await page.until(`document.getElementById('toast').textContent === 'Rowing was not added.'`, 'that it was not added');
      await finished(page);
    });

    await check('planline a tick and an answer to a payment are greyed only while a slow save is out', async () => {
      const page = await openLine(dev, 'Phone');
      // The time asks whether a payment was it, and every save waits until it is let go.
      await page.run(`{
        const real = window.fetch;
        window.fetch = async (address, options) => {
          if (options?.method === 'PUT') {
            await new Promise((done) => (window.letGo_ = done));
            return new Response(null, { status: 204 });
          }
          const answer = await real(address, options);
          if (address !== '/api/plan') return answer;
          const plan = await answer.json();
          const line = plan.lines.find((l) => l.name === 'Phone');
          line.times[0].maybe = { id: 'y', day: line.times[0].due, name: 'Corner Shop', amount: 2100, amount_now: 2100 };
          return new Response(JSON.stringify(plan));
        };
        budget.stack.at(-1).again();
      }`);
      await page.until(`!!byText_('.plan-answers button', 'Yes')`, 'the question');
      for (const [selector, word] of [['.plan-answers button', 'Yes'], ['.plan-line-time .row button', 'Tick off']]) {
        const button = `byText_('${selector}', '${word}')`;
        expect(!(await page.run(`${button}.click(), ${button}.disabled`)), `${word} is greyed at once`);
        await page.until(`${button}.disabled`, `${word} to be greyed`);
        // The page read again meanwhile draws new buttons, and the save is still out.
        await page.run(`window.pressed_ = ${button}, budget.stack.at(-1).again()`);
        await page.until(`!pressed_.isConnected`, 'the times drawn again');
        expect(await page.run(`${button}.disabled`), `${word} drawn again is not grey`);
        // Once saved the page reads its times again, and draws new buttons in the place of these.
        await page.run(`window.pressed_ = ${button}, letGo_()`);
        await page.until(`!pressed_.disabled && !pressed_.isConnected && !${button}.disabled`, `${word} back once saved`);
      }
      await finished(page);
    });
  });
}
