// Limits, Category rules and the alerts in Your profile: what is saved, what is kept when a save fails, and what
// the three pages say.
import { canExpire, expire, toldThenSignsIn } from './expired.mjs';

export default async function limits({
  withState, everyLook, check, open, finished, reload, phone, computer, fits, expect, tap, pause, quoted, type, snap,
  fromMenu, inProfile, ask, asJson, printsMissing, zeroMoney,
}) {
  const small = (page) =>
    page.run(`[...top_().querySelectorAll('button, input, select')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);
  const narrow = { width: 360, height: 640 };

  // ---- limits

  const limitRows = async (page) => (await asJson(page, '/api/limits')).rows;
  const limitFor = async (page, name) => (await limitRows(page)).find((r) => r.name === name);
  async function onLimits(page) {
    await fromMenu(page, 'Limits', 'Limits');
    await page.until(`top_().querySelectorAll('.lim-row').length > 3`, 'the categories');
    await page.settled();
    return page;
  }
  const limitsPage = async (dev, size = narrow, dark = false) => onLimits(await open(dev.address, size, dark));
  const rowText = (page, name) => page.run(`byText_('.lim-row', ${quoted(name)}, top_()).innerText.replace(/\\s+/g, ' ')`);
  async function openRow(page, name) {
    await tap(page, '.lim-row', name);
    await page.until(`!!top_().querySelector('.lim.open input') && top_().querySelectorAll('.lim-fold.folding').length === 0`, `${name} to open`);
  }
  const field = '.lim.open input[name=amount]';
  const value = (page) => page.run(`top_().querySelector(${quoted(field)}).value`);
  const press = (page, selector) => page.run(`top_().querySelector(${quoted(selector)}).click()`);
  const saveButton = '.lim.open button[type=submit]';
  const openText = (page) => page.run(`top_().querySelector('.lim.open').innerText`);
  const shut = (page) => page.until(`!top_().querySelector('.lim.open')`, 'the row to close');
  const toastText = (page) => page.run(`document.getElementById('toast').textContent`);
  // Every request that would change something is counted, so that "nothing was saved" is not read off the server alone.
  const counting = (page) =>
    page.run(`(() => {
      window.writes_ = [];
      const real = window.fetch;
      window.fetch = (url, init) => {
        if (init?.method && init.method !== 'GET' && !String(url).includes('preview')) window.writes_.push(init.method + ' ' + url);
        return real(url, init);
      };
    })()`);
  const writes = (page) => page.run('window.writes_.join()');

  await everyLook('limits show each category with its state, and a limit is saved only when Save is pressed', 'limits', '', async (dev, size, dark) => {
    const page = await limitsPage(dev, size, dark);
    const text = await page.run(`top_().innerText`);
    for (const word of ['Groceries', 'Eating out', 'Transport', 'Set a limit', 'even pace today', 'For the household', 'No limit', 'spent this month']) {
      expect(text.includes(word), `Limits lacks “${word}”: ${text.slice(0, 200)}`);
    }
    const flag = (name) => page.run(`byText_('.lim-row', ${quoted(name)}, top_()).querySelector('.flag')?.textContent || ''`);
    expect((await flag('Eating out')) === '82% used', `Eating out is flagged “${await flag('Eating out')}”`);
    expect((await flag('Transport')) === '', 'Transport is flagged besides being over');
    expect((await rowText(page, 'Transport')).includes('€12 over'), `Transport reads “${await rowText(page, 'Transport')}”`);
    expect((await flag('Groceries')) === '', 'Groceries is flagged');
    const unset = await page.run(`[...top_().querySelectorAll('.lim-row:has(.add) .lim-line:first-child .left')].map((e) => e.textContent)`);
    expect(unset.length > 0 && unset.every((said) => /^€[\d,.]+$/.test(said)), `the categories with no limit read ${JSON.stringify(unset)}`);
    expect(await page.run(`top_().querySelectorAll('.lim-row .meter b[style*="--at"]').length`) === 3, 'a limit lacks its even-pace marker');
    const set = await page.run(`[...top_().querySelectorAll('.lim-row')].filter((r) => r.querySelector('.meter')).map((r) => r.innerText).join()`);
    expect(!zeroMoney.test(set) && !printsMissing.test(text), 'a figure shows as 0.00, or a missing value is printed');
    // the caution bar is the app's amber for the scheme: a deep one on paper, a light one on dark
    const amber = await page.run(`getComputedStyle(byText_('.lim-row', 'Eating out', top_()).querySelector('.meter.caution i')).backgroundColor`);
    expect(amber === (dark ? 'rgb(255, 209, 102)' : 'rgb(138, 90, 0)'), `the caution bar is ${amber}`);
    await fits(page);
    expect(!(await small(page)).length, `targets under 44px: ${await small(page)}`);
    await snap(page, 'limits');

    await counting(page);
    await openRow(page, 'Eating out');
    expect(await page.run(`top_().querySelector(${quoted(saveButton)}).disabled`), 'an unchanged limit can be saved');
    await press(page, '.lim.open .lim-amount > button:last-child');
    expect((await value(page)) === '130', `+ put ${await value(page)} in the field`);
    await openRow(page, 'Groceries');
    await type(page, field, '310');
    await press(page, '.lim.open .cancel');
    await shut(page);
    await pause(900);
    expect((await writes(page)) === '', `saved with no press of Save: ${await writes(page)}`);
    await openRow(page, 'Groceries');
    expect((await value(page)) === '300', `what was typed and cancelled is still ${await value(page)}`);
    await openRow(page, 'Eating out');
    expect((await value(page)) === '130', `the amount typed and not saved is ${await value(page)}`);
    await fits(page);
    expect(!(await small(page)).length, `targets under 44px with a row open: ${await small(page)}`);
    await press(page, saveButton);
    await shut(page);
    expect((await limitFor(page, 'Eating out')).limit === 13000, 'the limit was not saved');
    expect((await rowText(page, 'Eating out')).includes('€130'), `Eating out reads “${await rowText(page, 'Eating out')}”`);
    await finished(page);
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits typed in the person’s currency are saved and shown as typed, with the account’s beside', async () => {
      const page = await open(dev.address, narrow);
      const id = (await asJson(page, '/api/limits')).rows.length && 1;
      expect((await ask(page, 'PATCH', `/api/people/${id}`, { currency: 'KZT' }))[0] === 204, 'the currency was not chosen');
      await reload(page);
      await onLimits(page);
      await openRow(page, 'Groceries');
      await type(page, field, '200000');
      await press(page, saveButton);
      await shut(page);
      const row = await rowText(page, 'Groceries');
      expect(row.includes('of ₸200,000') && row.includes('€'), `Groceries reads “${row}”`);
      const stored = await limitFor(page, 'Groceries');
      expect(stored.own.limit < 41000 && stored.own.limit > 39000, `the account keeps ${stored.own.limit}`);
      await openRow(page, 'Groceries');
      expect((await value(page)) === '200,000', `the field reads ${await value(page)}`);
      await press(page, '.lim.open .segment button[value=week]');
      await press(page, saveButton);
      await shut(page);
      expect((await limitFor(page, 'Groceries')).own.limit === stored.own.limit, 'an amount left as shown was changed in saving');

      // In pounds, worth more than the account's euros, some limits come back a cent off from the amount shown.
      await ask(page, 'PATCH', `/api/people/${id}`, { currency: 'GBP' });
      const { rate } = await asJson(page, '/api/limits');
      const euros = Array.from({ length: 100 }, (_, i) => 31000 + i).find((c) => Math.round(Math.round(c * rate.rate) / rate.rate) !== c);
      expect(rate.rate < 1 && euros, `no limit in euros is lost at ${rate.rate}`);
      await ask(page, 'PATCH', `/api/people/${id}`, { currency: 'EUR' });
      const groceries = (await limitFor(page, 'Groceries')).category;
      expect((await ask(page, 'PUT', `/api/limits/${groceries}`, { amount: euros, every: 'month' }))[0] === 200, 'the limit in euros was not saved');
      await ask(page, 'PATCH', `/api/people/${id}`, { currency: 'GBP' });
      await reload(page);
      await onLimits(page);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .segment button[value=week]');
      await press(page, saveButton);
      await shut(page);
      const kept = (await limitFor(page, 'Groceries')).own.limit;
      expect(kept === euros, `a limit of ${euros} cents left as shown was saved as ${kept}`);
      await ask(page, 'PATCH', `/api/people/${id}`, { currency: 'EUR' });
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep their figures and what was typed when a save fails, and say why in the row only', async () => {
      const page = await limitsPage(dev);
      const id = (await limitFor(page, 'Transport')).category;
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = (url, init) =>
          init?.method === 'PUT' && String(url).endsWith('/api/limits/${id}')
            ? Promise.resolve(new Response('{"code":"bad-request","field":"amount"}', { status: 400 }))
            : real(url, init);
      })()`);
      const card = await page.run(`top_().querySelector('.lim-card').innerText`);
      const row = await rowText(page, 'Transport');
      await openRow(page, 'Transport');
      await type(page, field, '55');
      await press(page, saveButton);
      await page.until(`!top_().querySelector('.lim-edit .wrong').hidden`, 'the refusal on Transport');
      expect(/^Not saved\. /.test(await page.run(`top_().querySelector('.lim-edit .wrong').textContent`)), 'the refusal does not say it was not saved');
      expect((await value(page)) === '55', `the field reads ${await value(page)} after the failure`);
      expect((await openText(page)).includes('Try again'), 'no way to try again');
      expect((await page.run(`top_().querySelector('.lim-card').innerText`)) === card, 'the card’s figures changed');
      expect((await rowText(page, 'Transport')) === row, 'the row’s figures changed');
      await openRow(page, 'Groceries');
      expect(await page.run(`top_().querySelector('.lim-edit .wrong').hidden`), 'Groceries shows Transport’s refusal');
      await openRow(page, 'Transport');
      expect((await value(page)) === '55', 'the typed amount was lost by looking at another row');
      expect((await limitFor(page, 'Transport')).limit === 4000, 'the refused amount was saved');
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits put back the same limit when its removal is undone', async () => {
      const page = await limitsPage(dev);
      const was = await limitFor(page, 'Transport');
      await openRow(page, 'Transport');
      await press(page, '.lim.open .catdel');
      await page.until(`!!document.querySelector('#toast.on button')`, 'the way to undo');
      expect(!(await limitFor(page, 'Transport')), 'the limit was not removed');
      expect((await rowText(page, 'Transport')).includes('Set a limit'), 'the row does not offer a limit again');
      expect(await page.run(`document.activeElement === byText_('.lim-row', 'Transport', top_())`), 'the focus did not go to the category’s row');
      await page.run(`document.querySelector('#toast button').click()`);
      await page.until(`byText_('.lim-row', 'Transport', top_()).innerText.includes('of €40')`, 'the limit back');
      const back = await limitFor(page, 'Transport');
      expect(back.limit === was.limit && back.every === was.every, `put back as ${back.limit} ${back.every}, was ${was.limit} ${was.every}`);
      await finished(page);
    });
  });

  // the second day of a month has no forecast, the third has
  for (const [day, early] of [['2027-05-02', true], ['2027-05-03', false]]) {
    await withState('limits', 'alex', async (dev) => {
      await check(`limits give no forecast on the ${early ? 'second' : 'third'} day of a month`, async () => {
        const page = await limitsPage(dev);
        expect(!!(await limitFor(page, 'Eating out')).early === early, `Eating out on ${day} is ${early ? 'not ' : ''}early`);
        await openRow(page, 'Eating out');
        const said = await openText(page);
        expect(said.includes('Too early to tell where this lands.') === early, `Eating out on ${day} reads “${said}”`);
        expect(early ? !/At this pace|On course/.test(said) : /At this pace|On course/.test(said), `Eating out on ${day} reads “${said}”`);
        await finished(page);
      });
    }, day);
  }

  // a week's second day has a forecast; counted from where tracking began, its first has none
  await withState('limits', 'alex', async (dev) => {
    await check('limits give a week no forecast on the day tracking began, and one the day after', async () => {
      const page = await open(dev.address, narrow);
      const { today } = await asJson(page, '/api/period?ago=0');
      for (const [back, early] of [[0, true], [1, false]]) {
        const from = new Date(Date.parse(`${today}T00:00:00Z`) - back * 86400000).toISOString().slice(0, 10);
        expect((await ask(page, 'PUT', '/api/tracking', { from }))[0] === 204, 'the tracking start was not saved');
        expect(!!(await limitFor(page, 'Transport')).early === early, `Transport with tracking from ${from} is ${early ? 'not ' : ''}early`);
      }
      await ask(page, 'PUT', '/api/tracking', { from: today });
      await reload(page);
      await onLimits(page);
      await openRow(page, 'Transport');
      expect((await openText(page)).includes('Too early to tell where this lands.'), `Transport reads “${await openText(page)}”`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits changed in two categories are both kept, and a limit is each week or each month', async () => {
      const page = await limitsPage(dev);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await openRow(page, 'Eating out');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await shut(page);
      await openRow(page, 'Groceries');
      expect((await value(page)) === '310', `Groceries’ unsaved amount is ${await value(page)}`);
      await press(page, saveButton);
      await shut(page);
      expect((await limitFor(page, 'Groceries')).limit === 31000 && (await limitFor(page, 'Eating out')).limit === 13000, 'both limits were not saved');
      for (const [every, words] of [['week', 'this week'], ['month', 'this month']]) {
        await openRow(page, 'Eating out');
        await press(page, `.lim.open .segment button[value=${every}]`);
        await press(page, saveButton);
        await shut(page);
        expect((await limitFor(page, 'Eating out')).every === every, `not a ${every}ly limit`);
        expect((await rowText(page, 'Eating out')).includes(words), `the row does not say ${words}`);
      }
      await fits(page);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits stop lowering at one step, and a week that tracking began in says where it counts from', async () => {
      const page = await limitsPage(dev);
      const lower = '.lim.open .lim-amount > button:first-child';
      const off = () => page.run(`top_().querySelector(${quoted(lower)}).disabled`);
      await openRow(page, 'Transport');
      expect(!(await off()), 'a limit of 40 cannot be lowered');
      for (let step = 0; step < 3; step++) await press(page, lower);
      expect((await value(page)) === '10' && (await off()), `the field reads ${await value(page)} at the bottom`);
      await press(page, saveButton);
      await shut(page);
      expect((await limitFor(page, 'Transport')).limit === 1000, 'the limit of 10 was not saved');
      await openRow(page, 'Transport');
      expect(await off(), 'the lower button is on for a limit of 10');

      // tracking began a day into the week: its figure counts from that day, and says so
      const { period, today } = await asJson(page, '/api/period?ago=0');
      expect(period.first < today, `the week began on ${period.first}, today is ${today}`);
      const from = new Date(Date.parse(`${period.first}T00:00:00Z`) + 86400000).toISOString().slice(0, 10);
      expect((await ask(page, 'PUT', '/api/tracking', { from }))[0] === 204, 'the tracking start was not saved');
      await reload(page);
      await onLimits(page);
      const said = await rowText(page, 'Transport');
      const day = new Date(`${from}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
      expect(said.includes(` since ${day}`), `Transport reads “${said}”, not since ${day}`);
      // the forecast counts from that day, so the row's pace is the API's figure, put in words
      await openRow(page, 'Transport');
      const row = await limitFor(page, 'Transport');
      const pace = await openText(page);
      const gap = Math.round(Math.abs(row.forecast - row.limit) / 100);
      const wanted = row.over ? `about €${gap.toLocaleString('en-GB')} over` : `about €${gap.toLocaleString('en-GB')} to spare`;
      expect(Math.abs(row.forecast - row.limit) < 50 || pace.includes(`At this pace, ${wanted} by `), `Transport reads “${pace}” for a forecast of ${row.forecast} against ${row.limit}`);
      await fits(page);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits read a forecast within half a unit as on course, and a larger gap as a figure', async () => {
      for (const [extra, words] of [[40, /On course to land right on the limit by \S/], [-40, /On course to land right on the limit by \S/], [150, /At this pace, about €[\d,]+ over by /]]) {
        const page = await open(dev.address, narrow, false, (page) =>
          page.send('Page.addScriptToEvaluateOnNewDocument', {
            source: `(() => {
              const ask = window.fetch;
              window.fetch = async (...args) => {
                const answer = await ask(...args);
                if (!String(args[0]?.url || args[0]).endsWith('/api/limits')) return answer;
                const found = await answer.json();
                for (const row of found.rows) if (row.limit) { row.forecast = row.limit + ${extra}; row.over = ${extra} > 0; }
                return new Response(JSON.stringify(found), { status: 200, headers: { 'Content-Type': 'application/json' } });
              };
            })()`,
          }),
        );
        await onLimits(page);
        await openRow(page, 'Groceries');
        const said = await openText(page);
        expect(words.test(said), `a forecast ${extra} from the limit reads “${said}”`);
        await fits(page);
        await finished(page);
      }
    });
  });

  await withState('limits', 'sam', async (dev) => {
    await check('limits shown to a member have no 0.00 for a limit, and fit a 360 wide phone', async () => {
      for (const dark of [false, true]) {
        const page = await limitsPage(dev, narrow, dark);
        // a category nobody spent in reads €0, which is its figure; a limit and what is left never do
        const set = await page.run(`[top_().querySelector('.lim-card'), ...[...top_().querySelectorAll('.lim-row')].filter((r) => !r.querySelector('.add'))].map((e) => e.innerText).join(' ')`);
        expect(!zeroMoney.test(set), `a limit’s figure shows as 0.00: ${set}`);
        expect(!/0\.00/.test(await page.run(`top_().innerText`)), 'an amount shows as 0.00');
        await fits(page);
        await finished(page);
      }
    });
  });

  // ---- category rules

  const hit = `top_().querySelectorAll('.rl > .rl-hits .rl-hit')`;
  const sum = (page, within = '.rl-host') => page.run(`top_().querySelector('${within} .rl-sum').textContent`);
  const rules = async (page) => (await asJson(page, '/api/rules')).rules;
  const names = (page) => page.run(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join()`);
  async function onRules(page, count = 3) {
    await fromMenu(page, 'Category rules', 'Category rules');
    await page.until(`top_().querySelectorAll('.rl-rule').length === ${count}`, 'the rules');
    await page.settled();
    return page;
  }
  // chooses an option of a list by what it says, as picking it would
  const choose = (page, selector, label) =>
    page.run(`(() => {
      const list = top_().querySelector(${quoted(selector)});
      list.value = [...list.options].find((o) => o.textContent === ${quoted(label)}).value;
      list.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
  async function fill(page, contains, category, band = '', amount = '', within = '.rl-host') {
    await type(page, `${within} input[type=text]`, contains);
    if (category) await choose(page, `${within} select`, category);
    if (band) {
      await choose(page, `${within} .rl-band select`, band);
      await type(page, `${within} .rl-band input`, amount);
    }
  }
  // every matching purchase the page lists, once "show" is pressed where there is more than it first shows
  async function hasRows(page, pattern) {
    await page.until(`(() => {
      top_().querySelector('.rl > .rl-hits .rl-all')?.click();
      return [...${hit}].some((r) => ${pattern}.test(r.innerText));
    })()`, `a row like ${pattern}`);
  }
  const save = (page, within = '.rl-host') => page.run(`top_().querySelector('${within} button[type=submit]').click()`);
  const preview = (page, d) => ask(page, 'POST', '/api/rules/preview', d).then(([, text]) => JSON.parse(text));

  await everyLook('limits rules are listed, a draft shows its matches, and a rule is saved, changed, moved and deleted', 'rules', '', async (dev, size, dark) => {
    const page = await onRules(await open(dev.address, size, dark));
    const text = await page.run(`top_().innerText`);
    for (const word of ['New rule', 'Name contains', 'Category', 'Amount', 'Past purchases too', 'Save rule', 'Rules, first match wins', '“cafe”', 'under €10', '€40 or more', 'Eating out', 'Transport']) {
      expect(text.includes(word), `Category rules lacks “${word}”: ${text.slice(0, 300)}`);
    }
    expect((await names(page)) === '“cafe”,“fuel”,“deli”', `the rules read in the order ${await names(page)}`);
    expect(await page.run(`top_().querySelector('.rl-rule [data-go$="/-1"]').disabled`), 'the first rule can move up');
    expect(await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/1"]').disabled`), 'the last rule can move down');
    await fits(page);
    expect(!(await small(page)).length, `targets under 44px: ${await small(page)}`);
    await snap(page, 'rules');

    // the matches show before a category is chosen, and no category is chosen for the person
    expect(await page.run(`top_().querySelector('.rl-host select').value === ''`), 'a category is chosen on arrival');
    await counting(page);
    await fill(page, 'afe');
    await page.until(`/past purchases match\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the matches');
    await save(page);
    await page.until(`!!top_().querySelector('.rl-host [data-field=category] .wrong')`, 'a word on the category');
    await pause(500);
    expect((await writes(page)) === '' && (await rules(page)).length === 3, `saved with no category: ${await writes(page)}`);

    // the preview follows what is typed: one purchase changes, a hand pick is kept
    await choose(page, '.rl-host select', 'Eating out');
    await page.until(`/^\\d+ of \\d+ past purchases will change\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
    await hasRows(page, /Entertainment → Eating out/);
    await hasRows(page, /Groceries, picked by hand/);
    await hasRows(page, /Eating out, earlier rule/);
    expect(!printsMissing.test(await page.run(`top_().querySelector('.rl > .rl-hits').innerText`)), 'the preview prints a missing value');
    await fits(page);
    await snap(page, 'rules-preview');
    await choose(page, '.rl-host .rl-band select', 'Under');
    await type(page, '.rl-host .rl-band input', '10');
    const under = await preview(page, { contains: 'afe', band: 'under', amount: 1000, category: 2, past: true });
    await page.until(`top_().querySelector('.rl-host .rl-sum').textContent === '${under.change} of ${under.matches} past purchases will change.'`, 'the preview of the band');
    await choose(page, '.rl-host .rl-band select', 'Any');
    // once a merchant's category has been picked, its other purchases are already in it
    const deli = (await asJson(page, '/api/search?q=Harbour%20Deli')).rows[0];
    expect((await ask(page, 'PUT', `/api/purchases/${deli.id}/category`, { categoryId: 1 }))[0] === 200, 'the pick was not saved');
    await fill(page, 'harbour deli', 'Groceries');
    await hasRows(page, /· Groceries$/m);
    await hasRows(page, /Groceries, picked by hand/);
    await choose(page, '.rl-host select', 'Transport');
    await hasRows(page, /Groceries → Transport/);
    // with past purchases off, the same rows stay as they are
    await page.run(`top_().querySelector('.rl-host .switch').click()`);
    await page.until(`/^\\d+ past purchases? match(?:es)?, left as (?:they are|it is)\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the rows of a rule for later purchases only');
    expect(!(await page.run(`top_().querySelector('.rl > .rl-hits').innerText`)).includes('→'), 'a row of a rule that leaves past purchases alone shows a change');
    await page.run(`top_().querySelector('.rl-host .switch').click()`);

    // a broad draft counts all and lists the newest 50
    await fill(page, 'a', 'Transport');
    const all = await preview(page, { contains: 'a', band: 'any', category: 3, past: true });
    expect(all.matches > 50 && all.changes.length + all.stays.length === 50, `the server counts ${all.matches}, lists ${all.changes.length + all.stays.length}`);
    await page.until(`top_().querySelector('.rl-host .rl-sum').textContent === '${all.change} of ${all.matches} past purchases will change.'`, 'the broad preview');
    await page.run(`top_().querySelector('.rl > .rl-hits .rl-all')?.click()`);
    expect((await page.run(`${hit}.length`)) === 50, 'fifty rows are not listed');
    await page.until(`/and ${all.matches - 50} more/.test(top_().innerText)`, `“and ${all.matches - 50} more”`);
    await fits(page);

    // saving: the rule joins the list, past purchases take it, and the form is empty again
    await fill(page, 'pier', 'Transport');
    await page.until(`/Entertainment → Transport/.test(top_().querySelector('.rl > .rl-hits').innerText)`, 'the preview');
    await save(page);
    await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the new rule in the list');
    expect(await page.run(`top_().querySelector('.rl-host input[type=text]').value === '' && top_().querySelector('.rl-host select').value === ''`), 'the form keeps what was saved');
    expect(/Rule saved\./.test(await toastText(page)), 'no word that it was saved');
    const saved = await rules(page);
    expect(saved.length === 4 && saved[3].contains === 'pier' && saved[3].category === 3 && saved[3].past, `the rules are ${JSON.stringify(saved)}`);

    // a rule is changed where it stands
    await page.run(`top_().querySelectorAll('.rl-open')[1].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open input') && !top_().querySelector('.rl-fold.folding')`, 'the rule to open');
    await fill(page, 'fuel', '', 'From', '45', '.rl-rule.open');
    await save(page, '.rl-rule.open');
    await page.until(`!top_().querySelector('.rl-rule.open') && /€45 or more/.test(top_().querySelector('.rl-rules').innerText)`, 'the change');
    const changed = await rules(page);
    expect(changed[1].contains === 'fuel' && changed[1].id === saved[1].id && changed[1].amount === 4500, `the rules are ${JSON.stringify(changed)}`);

    // a doubled rule is refused in words, and not saved
    await fill(page, 'cafe', 'Groceries');
    await page.until(`/already takes these/.test(top_().querySelector('.rl-host [data-field=contains] .wrong')?.textContent || '')`, 'the refusal');
    await save(page);
    await pause(500);
    expect((await rules(page)).length === 4, 'a doubled rule was saved');
    await fill(page, '', '');

    // moving it up puts it third
    await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/-1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the rule moved up');
    expect((await rules(page)).map((r) => r.contains).join() === 'cafe,fuel,pier,deli', 'the server kept the old order');
    await page.run(`top_().querySelector('.rl-rule:nth-child(3) [data-go$="/1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“deli”,“pier”'`, 'the rule moved down');
    await snap(page, 'rules-saved');
    // deleting asks first
    await page.run(`top_().querySelectorAll('.rl-open')[3].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open .catdel')`, 'the rule to open');
    await page.run(`top_().querySelector('.rl-rule.open .catdel').click()`);
    await tap(page, 'button', 'Keep it', 'document');
    await page.settled();
    expect((await rules(page)).length === 4, 'a rule went without being confirmed');
    await page.run(`top_().querySelector('.rl-rule.open .catdel').click()`);
    await snap(page, 'rules-delete');
    await tap(page, 'button', 'Delete rule', 'document');
    await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rule gone');
    expect((await rules(page)).length === 3, 'the server kept the deleted rule');
    await fits(page);
    await finished(page, ['status of 400']);
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules need a name and an amount, and the form says what is missing at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await onRules(await open(dev.address, narrow, dark));
        await save(page);
        await page.until(`!!top_().querySelector('.rl-host [data-field=contains] .wrong')`, 'a word on the name');
        await fill(page, 'zzz', 'Groceries');
        await choose(page, '.rl-host .rl-band select', 'Under');
        await save(page);
        await page.until(`!!top_().querySelector('.rl-host [data-field=amount] .wrong')`, 'a word on the amount');
        await snap(page, 'rules-missing');
        await fits(page);
        expect(!(await small(page)).length, `targets under 44px: ${await small(page)}`);
        expect((await rules(page)).length === 3, 'a rule was saved without its amount');
        await finished(page);
      }
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules have the word on a missing amount in view inside the card on a computer', async () => {
      const page = await onRules(await open(dev.address, { width: 1280, height: 720 }));
      await fill(page, 'zzz', 'Groceries');
      await choose(page, '.rl-host .rl-band select', 'Under');
      await page.run(`top_().querySelector('.deck-in').scrollTop = 1e6`);
      await save(page);
      await page.until(`!!top_().querySelector('.rl-host [data-field=amount] .wrong')`, 'a word on the amount');
      await page.settled();
      const seen = await page.run(`(() => {
        const note = top_().querySelector('.rl-host [data-field=amount] .wrong').getBoundingClientRect();
        const card = top_().querySelector('.deck-in').getBoundingClientRect();
        const foot = top_().querySelector('.rl-foot').getBoundingClientRect();
        return note.height > 0 && note.top >= card.top && note.bottom <= card.bottom && note.bottom <= foot.top + 1;
      })()`);
      expect(seen, 'the word on the amount is out of view');
      await finished(page);
    });
  });

  // the server keeps the change, but its answer is lost on the way: the list is read again, not left as it was
  await withState('rules', 'alex', async (dev) => {
    await check('limits rules saved or moved whose answer failed show the list as the server has it', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          const lost = (init?.method === 'POST' && String(url).endsWith('/api/rules')) || (init?.method === 'PUT' && String(url).endsWith('/api/rules/order'));
          return lost ? new Response('{}', { status: 500 }) : answer;
        };
      })()`);
      await fill(page, 'pier', 'Transport');
      await save(page);
      await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the rule the server kept');
      expect((await page.run(`top_().querySelector('.rl-host input[type=text]').value`)) === 'pier', 'what was typed went with the failure');
      await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/-1"]').click()`);
      await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the order the server kept');
      await fits(page);
      // the draft now matches the rule the server kept, so its preview is refused
      await finished(page, ['500', 'status of 400']);
    });
  });

  await withState('rules', 'sam', async (dev) => {
    await check('limits rules are seen by a member, with no amount of 0.00, and one is written, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await onRules(await open(dev.address, narrow, dark));
        await fill(page, 'afe', 'Eating out');
        await page.until(`/past purchases? you can see will change\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
        await page.settled();
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a figure shows as 0.00');
        await page.run(`top_().querySelector('.rl-host .switch').click()`);
        await page.until(`/past purchases? you can see match(?:es)?, left as (?:they are|it is)\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview of a rule for later purchases only');
        await page.run(`top_().querySelector('.rl-host .switch').click()`);
        await fits(page);
        await snap(page, 'rules-member');
        await fill(page, 'sam only', 'Groceries');
        await save(page);
        await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'a member’s rule');
        // so that the second look starts with the three rules
        await ask(page, 'DELETE', `/api/rules/${(await rules(page)).at(-1).id}`);
        await finished(page);
      }
    });
  });

  // on a computer the blue card keeps its height, with the line under the form and Save in reach
  await withState('rules', 'alex', async (dev) => {
    await check('limits rules keep the preview line and Save in reach of a mouse on a computer, with every amount band', async () => {
      for (const size of [{ width: 1280, height: 800 }, { width: 1280, height: 720 }]) {
        const page = await onRules(await open(dev.address, size, true));
        const reach = (selector) => page.run(`(() => {
          const e = top_().querySelector(${quoted(selector)});
          const r = e.getBoundingClientRect();
          const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
          return !!at && e.contains(at) && r.top >= 0 && r.bottom <= innerHeight;
        })()`);
        for (const [band, amount] of [['', ''], ['Under', '10'], ['From', '40']]) {
          await fill(page, 'afe', 'Eating out', band, amount);
          await page.until(`/match|change/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
          await page.settled();
          expect(await reach('.rl-host button[type=submit]'), `Save cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          expect(await reach('.rl-host .rl-sum'), `the preview line cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          await snap(page, `rules-reach-${size.height}`);
          if (band) await choose(page, '.rl-host .rl-band select', 'Any');
        }
        await fits(page);
        await finished(page);
      }
    });
  });

  // Another currency is chosen for the person while the page still shows amounts in the old one.
  const currency = async (page, code) => expect((await ask(page, 'PATCH', '/api/people/1', { currency: code }))[0] === 204, 'the currency was not chosen');

  await withState('limits', 'alex', async (dev) => {
    await check('limits and rules keep what was typed when the figures changed under them, and say so', async () => {
      // The account's own currency is always taken as it stands, so the page starts in another.
      const page = await open(dev.address, narrow);
      await currency(page, 'KZT');
      await reload(page);
      await onLimits(page);
      await openRow(page, 'Transport');
      await type(page, field, '55');
      await currency(page, 'EUR');
      await press(page, saveButton);
      await page.until(`/had changed/.test(top_().querySelector('.lim.open .wrong')?.textContent || '')`, 'the word that it had changed');
      expect((await value(page)) === '55', `the field reads ${await value(page)}`);

      await page.run(`top_().querySelector('button.backto').click()`);
      await tap(page, 'button', 'Discard', 'document');
      await currency(page, 'KZT');
      await reload(page);
      await onRules(page, 0);
      await fill(page, 'pier', 'Transport', 'Under', '10');
      await currency(page, 'EUR');
      await save(page);
      await page.until(`/had changed/.test(document.getElementById('toast').textContent)`, 'the word that it had changed');
      await pause(900);
      const kept = await page.run(`[top_().querySelector('.rl-host input[type=text]').value, top_().querySelector('.rl-host select').selectedOptions[0].textContent].join()`);
      expect(kept === 'pier,Transport', `the form reads ${kept}`);
      expect((await rules(page)).length === 0, 'a rule in the wrong currency was saved');
      await finished(page, ['status of 409', 'status of 400']);
    });
  });

  // Holds each answer to a save until release() lets it through, as a slow connection would.
  const slow = (page) =>
    page.run(`(() => {
      const real = window.fetch;
      window.fetch = async (url, init) => {
        const answer = await real(url, init);
        if (['PUT', 'POST'].includes(init?.method) && !/preview|people/.test(String(url))) await new Promise((go) => (window.release_ = go));
        return answer;
      };
    })()`);
  const release = async (page) => {
    await page.until(`!!window.release_`, 'the answer to be held');
    await page.run(`window.release_()`);
  };
  const focusedIn = (page, selector) => page.run(`document.activeElement === top_().querySelector(${quoted(selector)})`);

  await withState('limits', 'alex', async (dev) => {
    await check('limits leave the focus in the next row when the answer to the last save arrives', async () => {
      const page = await limitsPage(dev);
      await slow(page);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await openRow(page, 'Eating out');
      await page.run(`top_().querySelector(${quoted(field)}).focus()`);
      await type(page, field, '55');
      await release(page);
      await page.until(`byText_('.lim-row', 'Groceries', top_()).innerText.includes('€310')`, 'the answer');
      await page.settled();
      expect((await value(page)) === '55', `the next row reads ${await value(page)}`);
      expect(await focusedIn(page, field), 'the focus was taken from the field being typed in');
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits do not let an older answer draw over a newer one', async () => {
      const page = await limitsPage(dev);
      await page.run(`(() => {
        const real = window.fetch;
        let held = false;
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          if (!held && init?.method === 'PUT') {
            held = true;
            await new Promise((go) => (window.release_ = go));
          }
          return answer;
        };
      })()`);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await openRow(page, 'Eating out');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await page.until(`byText_('.lim-row', 'Eating out', top_()).innerText.includes('€130')`, 'the second save');
      await release(page);
      await page.until(`document.getElementById('toast').textContent.startsWith('Groceries')`, 'the first save');
      await pause(600);
      expect((await rowText(page, 'Eating out')).includes('€130'), `the older answer was drawn: ${await rowText(page, 'Eating out')}`);
      expect((await rowText(page, 'Groceries')).includes('€310'), `Groceries reads ${await rowText(page, 'Groceries')}`);
      await finished(page);
    });
  });

  // Holds the answer to the first save until release() lets it through. With broken_ set, the list cannot be read.
  const holdFirst = (page) =>
    page.run(`(() => {
      const real = window.fetch;
      let held = false;
      window.fetch = async (url, init) => {
        if (window.broken_ && String(url) === '/api/limits') return new Response('{}', { status: 500 });
        const answer = await real(url, init);
        if (!held && init?.method === 'PUT') {
          held = true;
          await new Promise((go) => (window.release_ = go));
        }
        return answer;
      };
    })()`);

  await withState('limits', 'alex', async (dev) => {
    await check('limits say nothing of a failure when a limit is removed before its save is answered', async () => {
      const page = await limitsPage(dev);
      await holdFirst(page);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await tap(page, '.lim-row', 'Groceries');
      await page.until(`!top_().querySelector('.lim-fold')`, 'the row to fold');
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .catdel');
      await page.until(`document.getElementById('toast').textContent.includes('has no limit now')`, 'the removal');
      await release(page);
      await pause(600);
      expect(!/Not saved/.test(await toastText(page)), `the toast reads ${await toastText(page)}`);
      expect((await rowText(page, 'Groceries')).includes('Set a limit'), `Groceries reads ${await rowText(page, 'Groceries')}`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep what is on the page when an overtaken answer cannot be read again', async () => {
      const page = await limitsPage(dev);
      await holdFirst(page);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await openRow(page, 'Eating out');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await page.until(`byText_('.lim-row', 'Eating out', top_()).innerText.includes('€130')`, 'the second save');
      await page.run(`window.broken_ = true`);
      await release(page);
      await page.until(`document.getElementById('toast').textContent.startsWith('Groceries')`, 'the first save');
      await pause(600);
      expect((await rowText(page, 'Eating out')).includes('€130'), `the older answer was drawn: ${await rowText(page, 'Eating out')}`);
      await finished(page, ['status of 500']);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep the page where it is when an answer arrives as the next row opens', async () => {
      const page = await limitsPage(dev);
      await slow(page);
      await openRow(page, 'Groceries');
      await press(page, '.lim.open .lim-amount > button:last-child');
      await press(page, saveButton);
      await page.until(`!!window.release_`, 'the answer to be held');
      const top = `top_().querySelector('.lim-row').closest('.screen').scrollTop`;
      await page.run(`top_().querySelector('.lim-row').closest('.screen').scrollTop = 1e6`);
      // The next row is stopped half way through opening, so that the answer is sure to find it so.
      await page.run(`(() => {
        [...top_().querySelectorAll('.lim-row')].at(-1).click();
        for (const motion of document.getAnimations()) motion.pause();
      })()`);
      const was = await page.run(top);
      expect(was > 200, `the page is scrolled by ${was} only`);
      await release(page);
      await page.until(`byText_('.lim-row', 'Groceries', top_()).innerText.includes('€310')`, 'the answer');
      await pause(300);
      await page.run(`document.getAnimations().forEach((motion) => motion.effect.getComputedTiming().endTime !== Infinity && motion.finish())`);
      await page.settled();
      const now = await page.run(top);
      expect(now > was / 2, `the page went from ${was} to ${now}`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits ask before leaving an amount typed under a row since closed', async () => {
      const page = await limitsPage(dev);
      const asked = () => page.run(`!!byText_('button', 'Keep editing', document)`);
      await openRow(page, 'Groceries');
      await type(page, field, '777');
      await openRow(page, 'Eating out');
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.settled();
      expect(await asked(), 'the page closed, and the amount typed went with it');
      await tap(page, 'button', 'Keep editing', 'document');
      await openRow(page, 'Groceries');
      expect((await value(page)) === '777', `the field reads ${await value(page)}`);
      await press(page, '.lim.open .cancel');
      await shut(page);
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`heading_() !== 'Limits'`, 'the page to close with nothing to lose');
      await finished(page);
    });
  });

  const opened = async (page, n) => {
    await page.run(`top_().querySelectorAll('.rl-open')[${n}].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open input') && !top_().querySelector('.rl-fold.folding')`, 'the rule to open');
  };
  const openName = '.rl-rule.open input[type=text]';
  const openValue = (page) => page.run(`top_().querySelector(${quoted(openName)})?.value ?? 'closed'`);

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules leave the next rule open, with what is typed and the focus, when the last save is answered', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await slow(page);
      await opened(page, 0);
      await type(page, openName, 'coffee');
      await save(page, '.rl-rule.open');
      await opened(page, 1);
      await type(page, openName, 'petrol');
      await page.run(`top_().querySelector(${quoted(openName)}).focus()`);
      await release(page);
      await page.until(`top_().querySelector('.rl-rules').innerText.includes('coffee')`, 'the answer');
      await page.settled();
      expect((await openValue(page)) === 'petrol', `the next rule reads ${await openValue(page)}`);
      expect(await focusedIn(page, openName), 'the focus was taken from the field being typed in');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules leave the next rule open when the last save is refused as out of date', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await slow(page);
      // the second rule has an amount, which is what the currency is checked for
      await opened(page, 1);
      await type(page, openName, 'coffee');
      await currency(page, 'KZT');
      await save(page, '.rl-rule.open');
      await opened(page, 0);
      await type(page, openName, 'petrol');
      await release(page);
      await page.until(`/had changed/.test(document.getElementById('toast').textContent)`, 'the word that it had changed');
      await pause(900);
      expect((await openValue(page)) === 'petrol', `the next rule reads ${await openValue(page)}`);
      await currency(page, 'EUR');
      await finished(page, ['status of 409']);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits offer no Undo to the keyboard once its message has gone', async () => {
      const page = await limitsPage(dev);
      await openRow(page, 'Transport');
      await press(page, '.lim.open .catdel');
      await page.until(`!!document.querySelector('#toast.on button')`, 'the way to undo');
      // as its six seconds ending would
      await page.run(`document.getElementById('toast').classList.remove('on')`);
      // a status region that is hidden may not be read out when the next message comes
      await pause(400);
      expect((await page.run(`getComputedStyle(document.getElementById('toast')).visibility`)) === 'visible', 'the status region is hidden between messages');
      await page.until(`(() => {
        const button = document.querySelector('#toast button');
        button.blur();
        button.focus();
        return document.activeElement !== button;
      })()`, 'the faded Undo to be out of reach');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules fold the open row shut before the list moves, on saving and on deleting', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await page.run(`(() => {
        window.folds_ = 0;
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (frames, options) {
          if (this.classList.contains('rl-fold') && frames.at(-1).height === '0px') window.folds_++;
          return animate.call(this, frames, options);
        };
      })()`);
      await opened(page, 0);
      await type(page, openName, 'coffee');
      await save(page, '.rl-rule.open');
      await page.until(`top_().querySelector('.rl-rules').innerText.includes('coffee')`, 'the change');
      expect((await page.run('window.folds_')) === 1, 'the saved rule’s fields went at once');
      await page.settled();
      await opened(page, 0);
      await press(page, '.rl-rule.open .catdel');
      await tap(page, 'button', 'Delete rule', 'document');
      await page.until(`top_().querySelectorAll('.rl-rule').length === 2`, 'the rule gone');
      expect((await page.run('window.folds_')) === 2, 'the deleted rule’s fields went at once');
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits of up to nine digits in tenge fit their field on a 360 wide phone', async () => {
      const page = await open(dev.address, narrow);
      await currency(page, 'KZT');
      await reload(page);
      await onLimits(page);
      await openRow(page, 'Groceries');
      for (const amount of ['1,234,567', '123,456,789']) {
        await type(page, field, amount);
        const clear = await page.run(`(() => {
          const input = top_().querySelector(${quoted(field)});
          const box = input.getBoundingClientRect();
          const style = getComputedStyle(input);
          const ink = document.createElement('canvas').getContext('2d');
          ink.font = [style.fontWeight, style.fontSize, style.fontFamily].join(' ');
          const end = box.left + parseFloat(style.paddingLeft) + ink.measureText(input.value).width;
          const own = top_().querySelector('.lim.open .lim-own').getBoundingClientRect();
          return input.scrollWidth <= input.clientWidth && end <= box.right - parseFloat(style.paddingRight) && (own.top >= box.bottom - 1 || end <= own.left);
        })()`);
        expect(clear, `${amount} does not fit beside the figure in euros`);
      }
      await fits(page);
      await snap(page, 'limits-long');
      await currency(page, 'EUR');
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits clear what was typed under another row when an answer brings another currency', async () => {
      const page = await limitsPage(dev);
      const was = (await limitFor(page, 'Transport')).limit;
      await openRow(page, 'Transport');
      await type(page, field, '55');
      await openRow(page, 'Groceries');
      await currency(page, 'KZT');
      await press(page, '.lim.open .catdel');
      await page.until(`/has no limit now/.test(document.getElementById('toast').textContent)`, 'the answer');
      expect(/cleared/.test(await page.run(`document.getElementById('toast').textContent`)), 'no word that what was typed is gone');
      await openRow(page, 'Transport');
      expect((await value(page)) !== '55', 'digits typed in euros stand under the sign of tenge');
      await currency(page, 'EUR');
      expect((await limitFor(page, 'Transport')).limit === was, 'the limit changed');
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits with no rate show one figure in the field, and no account’s figure that says the opposite', async () => {
      const page = await open(dev.address, narrow, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (!String(args[0]?.url || args[0]).endsWith('/api/limits')) return answer;
              const found = await answer.json();
              found.rate = { from: found.currency, to: { code: 'KZT', decimals: 0 }, rate: 0, why: 'none', day: '' };
              const row = found.rows.find((r) => r.name === 'Groceries');
              row.own = { limit: row.limit, spent: row.spent, left: -1234, forecast: 0 };
              return new Response(JSON.stringify(found), { status: 200, headers: { 'Content-Type': 'application/json' } });
            };
          })()`,
        }),
      );
      await onLimits(page);
      expect(!(await rowText(page, 'Groceries')).includes('12.34'), `Groceries reads “${await rowText(page, 'Groceries')}”`);
      await openRow(page, 'Groceries');
      const own = await page.run(`top_().querySelector('.lim.open .lim-own').textContent`);
      expect(own === '', `the field has “${own}” beside its figure`);
      await finished(page);
    });
  });

  // Holds every answer to a save, to be let through one at a time, oldest first.
  const holdAll = (page) =>
    page.run(`(() => {
      const real = window.fetch;
      window.held_ = [];
      window.fetch = async (url, init) => {
        const answer = await real(url, init);
        if (init?.method === 'PUT' && String(url).includes('/api/limits/')) await new Promise((go) => window.held_.push(go));
        return answer;
      };
    })()`);
  const letOne = async (page) => {
    await page.until(`window.held_.length > 0`, 'an answer to be held');
    await page.run(`window.held_.shift()()`);
  };

  await withState('limits', 'alex', async (dev) => {
    await check('limits ask about no changes on leaving while a second save is still out', async () => {
      const page = await limitsPage(dev);
      await holdAll(page);
      for (const name of ['Groceries', 'Eating out']) {
        await openRow(page, name);
        await press(page, '.lim.open .lim-amount > button:last-child');
        await press(page, saveButton);
      }
      await page.until(`window.held_.length === 2`, 'both answers to be held');
      await letOne(page);
      await page.until(`byText_('.lim-row', 'Groceries', top_()).innerText.includes('€310')`, 'the first answer');
      await page.run(`top_().querySelector('button.backto').click()`);
      await pause(500);
      expect(!(await page.run(`!!byText_('button', 'Discard changes', document)`)), 'leaving asks to discard what is being saved');
      await letOne(page);
      await finished(page);
    });
  });

  const escape = (page, selector) =>
    page.run(`top_().querySelector(${quoted(selector)}).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))`);

  await withState('limits', 'alex', async (dev) => {
    await check('limits opened again during their save take no typing, and a second save stays so when the first is answered', async () => {
      const page = await limitsPage(dev);
      await holdAll(page);
      const state = () => page.run(`[top_().querySelector('.lim.open form').inert, top_().querySelector(${quoted(saveButton)}).textContent.trim()].join(' ')`);
      for (const name of ['Groceries', 'Eating out']) {
        await openRow(page, name);
        await press(page, '.lim.open .lim-amount > button:last-child');
        await press(page, saveButton);
      }
      await page.until(`window.held_.length === 2`, 'both answers to be held');
      await tap(page, '.lim-row', 'Eating out');
      await shut(page);
      await openRow(page, 'Eating out');
      expect((await state()) === 'true Saving…', `opened again it is ${await state()}`);
      await letOne(page);
      await page.until(`byText_('.lim-row', 'Groceries', top_()).innerText.includes('€310')`, 'the first answer');
      await pause(600);
      expect((await state()) === 'true Saving…', `after the first answer it is ${await state()}`);
      await letOne(page);
      await shut(page);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep what was typed when Escape is pressed during a save that then fails', async () => {
      const page = await limitsPage(dev);
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, init) => {
          if (init?.method !== 'PUT') return real(url, init);
          await new Promise((go) => (window.release_ = go));
          return new Response('{}', { status: 500 });
        };
      })()`);
      await openRow(page, 'Groceries');
      await type(page, field, '321');
      await press(page, saveButton);
      await page.until(`!!window.release_`, 'the answer to be held');
      await escape(page, '.lim.open .lim-row');
      await page.run(`window.release_()`);
      await page.until(`!!top_().querySelector('.lim.open .wrong:not([hidden])')`, 'the word that it was not saved');
      expect((await value(page)) === '321', `the field reads ${await value(page)}`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits leave one row open when a save is refused as out of date after another row was opened', async () => {
      const page = await open(dev.address, narrow);
      await currency(page, 'KZT');
      await reload(page);
      await onLimits(page);
      await holdAll(page);
      await openRow(page, 'Transport');
      await type(page, field, '55000');
      await currency(page, 'EUR');
      await press(page, saveButton);
      await openRow(page, 'Groceries');
      await letOne(page);
      await page.until(`/had changed/.test(document.getElementById('toast').textContent + top_().querySelector('.lim-list').innerText)`, 'the word that it had changed');
      await page.settled();
      const rows = await page.run(`[...top_().querySelectorAll('.lim.open .lim-line b')].map((b) => b.textContent).join()`);
      expect(rows === 'Groceries', `the rows open are ${rows}`);
      await openRow(page, 'Transport');
      expect((await value(page)) === '55,000' || (await value(page)) === '55000', `the refused amount is now ${await value(page)}`);
      await finished(page, ['status of 409']);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep a row that changes its place solid and above the others', async () => {
      const page = await limitsPage(dev);
      await openRow(page, 'Transport');
      await press(page, '.lim.open .catdel');
      await page.until(`byText_('.lim-row', 'Transport', top_()).innerText.includes('Set a limit')`, 'the limit gone');
      const [ground, order] = await page.run(`(() => {
        const style = getComputedStyle(byText_('.lim-row', 'Transport', top_()).closest('li'));
        return [style.backgroundColor, style.zIndex];
      })()`);
      expect(ground !== 'rgba(0, 0, 0, 0)' && order === '1', `the moved row has ground ${ground} and order ${order}`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits keep the focus on Save when a save does not get through', async () => {
      const page = await limitsPage(dev);
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = (url, init) =>
          init?.method === 'PUT' ? Promise.resolve(new Response('{}', { status: 500 })) : real(url, init);
      })()`);
      await openRow(page, 'Transport');
      await type(page, field, '55');
      await press(page, saveButton);
      await page.until(`!top_().querySelector('.lim-edit .wrong').hidden`, 'the failure');
      expect(await page.run(`document.activeElement === top_().querySelector(${quoted(saveButton)})`), 'the focus did not stay on the button that failed');
      await finished(page, ['status of 500']);
    });
  });

  // ---- alerts on this phone, in Your profile

  // A headless Chrome can neither be given a notification permission nor a subscription from a push service, so the
  // page is told it has them: what the page asks of the browser is answered here, and what it asks of the server is real.
  const SAMPLE_ENDPOINT = 'https://fcm.googleapis.com/fcm/send/dev-sample';
  const phoneWith = ({ permission = 'default', subscribed = false, push = true, standalone = false }) => `(() => {
    if (${standalone}) Object.defineProperty(navigator, 'standalone', { get: () => true, configurable: true });
    if (!${push}) { delete window.PushManager; return; }
    Object.defineProperty(Notification, 'permission', { get: () => ${quoted(permission)}, configurable: true });
    Notification.requestPermission = async () => ${quoted(permission === 'default' ? 'granted' : permission)};
    let held = null;
    const sample = {
      endpoint: ${quoted(SAMPLE_ENDPOINT)},
      options: {},
      toJSON: () => ({ endpoint: ${quoted(SAMPLE_ENDPOINT)}, keys: {
        p256dh: 'B'.repeat(87), auth: 'A'.repeat(22) } }),
      unsubscribe: async () => ((held = null), true),
    };
    if (${subscribed}) held = sample;
    PushManager.prototype.getSubscription = async () => held;
    PushManager.prototype.subscribe = async () => (held = sample);
  })()`;
  const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';
  // inAlerts opens Your profile on a page that has the phone given, and waits for the section to be settled.
  async function inAlerts(dev, size, dark, phoneLike, agent, script = '') {
    const page = await open(dev.address, size, dark, async (p) => {
      await p.send('Page.addScriptToEvaluateOnNewDocument', { source: phoneWith(phoneLike) + script });
      if (agent) await p.send('Emulation.setUserAgentOverride', { userAgent: agent });
    });
    await inProfile(page);
    await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.alerts') && top_().querySelector('.alerts').getAttribute('aria-busy') === 'false'`, 'the alerts section');
    await page.run(`top_().querySelector('.alerts').scrollIntoView()`);
    await page.settled();
    return page;
  }
  const sectionText = (page) => page.run(`top_().querySelector('.alerts').innerText`);
  const switches = (page) => page.run(`[...top_().querySelectorAll('.alerts .alerts-row input')].map((i) => i.checked)`);
  const kindsOnServer = (page) =>
    ask(page, 'POST', '/api/push/check', { endpoint: SAMPLE_ENDPOINT }).then(([, text]) => JSON.parse(text).kinds.join());
  const flip = (page, n) => page.run(`top_().querySelectorAll('.alerts .alerts-row input')[${n}].click()`);
  const idle = (page) => page.until(`top_().querySelector('.alerts').getAttribute('aria-busy') === 'false'`, 'the choice to be saved');
  async function sectionFits(page) {
    await fits(page);
    const tiny = await page.run(`[...top_().querySelector('.alerts').querySelectorAll('button, input')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);
    expect(!tiny.length, `targets under 44px in the alerts: ${tiny}`);
  }

  await withState('alerts', 'alex', async (dev) => {
    await check('limits alerts write their examples in a currency as soon as it is chosen', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      expect((await sectionText(page)).includes('€365'), `the examples are not in euros: ${await sectionText(page)}`);
      await press(page, 'input[name=currency][value=KZT]');
      await page.until(`/₸/.test(top_().querySelector('.alerts').innerText) && !top_().querySelector('.alerts').innerText.includes('€')`, 'the examples in tenge');
      await finished(page);
    });
  });

  await everyLook('limits alerts show the kinds, their previews, and a kind is switched on and off', 'alerts', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'granted', subscribed: true });
    const text = await sectionText(page);
    for (const word of ['Alerts on this', 'We’re on course to go over', 'The budget top-up is late', 'A regular payment changes', 'A category nears its limit', 'Each evening', 'Stop alerts on this', 'What they look like', 'On course to go over', 'The top-up is late', 'StreamBox went up', 'Eating out is at 80%', 'Apple’s, Google’s, Microsoft’s or Mozilla’s', 'The €365 usually arrives on Monday.', '€13.99 a month, was €11.99.']) {
      expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
    }
    expect(!printsMissing.test(text), 'the alerts print a missing value');
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)}`);
    expect(!/left this week/.test(text), 'the evening alert is previewed while it is off');
    expect((await page.run(`top_().querySelectorAll('.alerts-push').length`)) === 4, 'the previews are not one for each kind that is on');
    await sectionFits(page);
    await snap(page, 'alerts-on');
    // the evening summary on: the server keeps it and a preview appears
    await flip(page, 4);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 5 && /left this week/.test(top_().querySelector('.alerts').innerText)`, 'the evening preview');
    await idle(page);
    expect((await kindsOnServer(page)) === '1,2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await snap(page, 'alerts-evening');
    // a kind off goes from the previews too
    await flip(page, 0);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 4 && !/On course to go over\\n/.test(top_().querySelector('.alerts-push').innerText)`, 'the first preview to go');
    await idle(page);
    expect((await kindsOnServer(page)) === '2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await sectionFits(page);
    // stopping forgets the phone, and says so
    await tap(page, 'button', 'Stop alerts on this');
    await page.until(`!!byText_('button', 'Switch alerts on', top_())`, 'the section to offer switching on again');
    await page.until(`/^Alerts stopped on this/.test(document.getElementById('toast').textContent)`, 'the word that alerts stopped');
    expect((await kindsOnServer(page)) === '', 'the server still holds the phone');
    await finished(page);
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts, with their previews, fit a 360 wide phone in both colour schemes', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, narrow, dark, { permission: 'granted', subscribed: true });
        expect(await page.run(`top_().querySelectorAll('.alerts-push').length`) === 4, 'the previews are not shown');
        await sectionFits(page);
        await snap(page, 'alerts-on');
        await page.run(`top_().querySelector('.alerts-push').scrollIntoView({ block: 'start' })`);
        await snap(page, 'alerts-previews');
        await finished(page);
      }
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts show examples of a real size in the person’s currency', async () => {
      const setting = await open(dev.address, narrow);
      await currency(setting, 'KZT');
      await finished(setting);
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      const text = await sectionText(page);
      for (const [what, read] of [['the top-up', /The ₸([\d,]+) usually arrives/], ['the price', /₸([\d,]+) a month, was/]]) {
        const said = text.match(read)?.[1].replaceAll(',', '');
        // Tenge run to hundreds for each euro.
        expect(said && Number(said) > (what === 'the price' ? 1000 : 50000) && /^[1-9]\d?0*$/.test(said), `${what} reads ${said} in “${text.slice(0, 600)}”`);
      }
      const again = await open(dev.address, narrow);
      await currency(again, 'EUR');
      await finished(again);
      await finished(page);
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts that could not be checked draw no switches, and are checked again on asking', async () => {
      const lost = `;(() => {
        const real = window.fetch;
        window.fetch = (url, init) =>
          window.back_ || !String(url).endsWith('/api/push/check') ? real(url, init) : Promise.resolve(new Response('{}', { status: 500 }));
      })()`;
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true }, null, lost);
      expect((await sectionText(page)).includes('could not be checked'), `the alerts read “${await sectionText(page)}”`);
      const drawn = await page.run(`[...top_().querySelector('.alerts').querySelectorAll('input, button')].map((e) => e.textContent || e.type).join()`);
      expect(drawn === 'Try again', `the alerts offer ${drawn}`);
      await sectionFits(page);
      await snap(page, 'alerts-unchecked');
      await page.run(`window.back_ = true`);
      // focused first, as a press by the keyboard finds it
      await page.run(`(() => { const again = byText_('button', 'Try again', top_()); again.focus(); again.click(); })()`);
      await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'the switches back');
      expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)}`);
      expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
      expect(await page.run(`document.activeElement === top_().querySelector('.alerts .alerts-row input')`), 'the focus was lost with the button');
      await finished(page);
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts stopped at the foot of the page move nothing over what comes into view', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      const screen = `top_().querySelector('.alerts').closest('.screen')`;
      await page.run(`(() => {
        window.glides_ = 0;
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (frames, options) {
          if (this.closest('.alerts') && JSON.stringify(frames).includes('translateY(')) window.glides_++;
          return animate.call(this, frames, options);
        };
        ${screen}.scrollTop = 1e6;
      })()`);
      const was = await page.run(`${screen}.scrollTop`);
      await tap(page, 'button', 'Stop alerts on this');
      await page.until(`!!byText_('button', 'Switch alerts on', top_())`, 'alerts to be off');
      expect((await page.run(`${screen}.scrollTop`)) < was, 'the page did not get shorter than where it stood');
      expect((await page.run('window.glides_')) === 0, 'parts glide over what has just come into view');
      await idle(page);
      await finished(page);
    });
  });

  await everyLook('limits alerts are switched on from the browser with the evening summary off', 'usual', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'default' });
    expect(!(await page.run(`!!top_().querySelector('.alerts .alerts-guide')`)), 'a guide shows where alerts can be switched on');
    expect((await switches(page)).join() === 'false,false,false,false,false,false', `the switches read ${await switches(page)} before alerts are on`);
    await sectionFits(page);
    await snap(page, 'alerts-off');
    await tap(page, 'button', 'Switch alerts on');
    await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'alerts to be on');
    await idle(page);
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
    expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
    expect(!/left this week/.test(await sectionText(page)), 'the evening alert is previewed while it is off');
    await finished(page);
  });

  await withState('usual', '', async (dev) => {
    await check('limits alerts are switched on by one switch for that kind alone, and the last switch off says they stopped', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'default' });
      await flip(page, 4);
      await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'alerts to be on');
      await idle(page);
      expect((await kindsOnServer(page)) === '5', `the server holds ${await kindsOnServer(page)}`);
      await flip(page, 4);
      await page.until(`/^Alerts stopped on this/.test(document.getElementById('toast').textContent)`, 'the word that alerts stopped');
      expect((await kindsOnServer(page)) === '', 'the server still holds the phone');
      await finished(page);
    });
  });

  // The states with no switches: an iPhone not yet on the Home Screen, a browser with no push, and a refusal.
  const noSwitches = [
    ['iphone', 'limits alerts on an iPhone not on the Home Screen show the way to add it', {}, IPHONE, ['Add budget to your Home Screen first', 'Tap Share', 'Tap Add to Home Screen', 'Open budget from its icon and come back here']],
    ['nopush', 'limits alerts in a browser that cannot show them say so', { push: false }, null, ['This browser can’t show alerts']],
    ['denied', 'limits alerts the person refused say how to allow them', { permission: 'denied' }, null, ['Alerts are blocked', 'Allow notifications']],
  ];
  for (const [shot, what, phoneLike, agent, words] of noSwitches) {
    for (const size of [phone, narrow, computer]) {
      for (const dark of [false, true]) {
        const name = `${what} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
        if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
        await withState('usual', '', (dev) => check(name, async () => {
          const page = await inAlerts(dev, size, dark, phoneLike, agent);
          const text = await sectionText(page);
          for (const word of words) expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
          expect(!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'a button to switch alerts on shows');
          expect(await page.run(`!top_().querySelector('.alerts .alerts-row')`), 'switches that do nothing are drawn');
          await sectionFits(page);
          await snap(page, `alerts-${shot}`);
          await finished(page);
        }));
      }
    }
  }

  // An iPhone with the page on its Home Screen can take alerts: no guide, and the switches work.
  for (const size of [phone, narrow]) {
    for (const dark of [false, true]) {
      const name = `limits alerts on an iPhone opened from its Home Screen are switched on from the page at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('usual', '', (dev) => check(name, async () => {
        const page = await inAlerts(dev, size, dark, { permission: 'default', standalone: true }, IPHONE);
        const text = await sectionText(page);
        expect(!/Add to Home Screen|Add budget to your Home Screen/.test(text), `an iPhone on its Home Screen is told to add the page: ${text.slice(0, 200)}`);
        expect(text.includes('Alerts on this phone'), `an iPhone is not called a phone: ${text.slice(0, 200)}`);
        expect(await page.run(`!top_().querySelector('.alerts .alerts-rows').inert && !!byText_('button', 'Switch alerts on', top_())`), 'the way to switch alerts on is not offered');
        await sectionFits(page);
        await snap(page, 'alerts-iphone-home-screen');
        await tap(page, 'button', 'Switch alerts on');
        await page.until(`!!byText_('button', 'Stop alerts on this phone', top_())`, 'alerts to be on');
        await idle(page);
        expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
        expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
        await sectionFits(page);
        await finished(page);
      }));
    }
  }

  await withState('alerts', 'sam', async (dev) => {
    await check('limits alerts a person switched on for their phone are not a member’s, and show no amount of 0.00, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, narrow, dark, { permission: 'granted', subscribed: true });
        expect(!!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'the member is shown Alex’s switches');
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a figure shows as 0.00');
        await sectionFits(page);
        await snap(page, 'alerts-member');
        await finished(page);
      }
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits a limit removed after the sign-in ran out is told, not lost', async () => {
      const page = await limitsPage(dev);
      await openRow(page, 'Transport');
      await canExpire(page);
      await expire(page, 'writes');
      await press(page, '.lim.open .catdel');
      await toldThenSignsIn(page, { expect, pause, said: '.lim-edit .wrong' });
      await finished(page, ['403']);
    });
  });
}
