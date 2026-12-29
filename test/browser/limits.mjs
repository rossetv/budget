// Limits: what is saved, what is kept when a save fails, and what the page says.
import { canExpire, expire, toldThenSignsIn } from './expired.mjs';

export default async function limits({
  withState, everyLook, check, open, finished, reload, fits, expect, tap, type, snap, pause, quoted, fromMenu, ask, asJson, printsMissing, zeroMoney,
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
    // past its limit a bar shows the two parts instead of a marker
    const marked = await page.run(`[...top_().querySelectorAll('.lim-row')].filter((r) => r.querySelector('.meter b[style*="--at"]')).map((r) => r.querySelector('b').firstChild.textContent).sort().join()`);
    expect(marked === 'Eating out,Groceries', `the even-pace marker is on ${marked}`);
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

  // Transport has 52 spent against a weekly limit of 40.
  const limitTransport = async (page, amount) => {
    const { category } = await limitFor(page, 'Transport');
    expect((await ask(page, 'PUT', `/api/limits/${category}`, { amount, every: 'week' }))[0] === 200, 'the limit was not saved');
    await reload(page);
    await onLimits(page);
  };
  // How wide the limit's part and the part beyond it are drawn, on the row and on the card; 0 for one not there.
  const parts = (page) =>
    page.run(`(() => {
      const row = byText_('.lim-row', 'Transport', top_());
      const wide = (e) => e?.getBoundingClientRect().width || 0;
      const card = top_().closest('.screen') || document;
      return [row.querySelector('.meter .within'), row.querySelector('.meter .past'), ...card.querySelectorAll('.sw-limit.over i')].map(wide);
    })()`);
  const tag = (page) => page.run(`byText_('.lim-row', 'Transport', top_()).querySelector('.flag')?.textContent || ''`);

  await withState('limits', 'alex', async (dev) => {
    await check('limits passed several times show the limit’s part, what is beyond it, and how many times over', async () => {
      const page = await limitsPage(dev);
      await limitTransport(page, 1300);
      expect((await tag(page)) === '4× the limit', `a limit passed four times is tagged “${await tag(page)}”`);
      const [within, past, cardWithin, cardPast] = await parts(page);
      expect(within > 0 && past > within * 2, `the row’s parts are ${within} and ${past} wide`);
      expect(cardWithin > 0 && cardPast > cardWithin * 2, `the card’s parts are ${cardWithin} and ${cardPast} wide`);
      await limitTransport(page, 3600);
      expect((await tag(page)) === '', `52 of 36 is tagged “${await tag(page)}”`);
      await limitTransport(page, 3400);
      expect((await tag(page)) === '1.5× the limit', `52 of 34 is tagged “${await tag(page)}”`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits passed by very little still show a part beyond, apart from one just reached', async () => {
      const page = await limitsPage(dev);
      await limitTransport(page, 5150);
      const [within, past, , cardPast] = await parts(page);
      expect(within > past && past >= 8, `the row’s parts are ${within} and ${past} wide`);
      expect(cardPast >= 16, `the card’s part beyond is ${cardPast} wide`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits of nothing print no times over, and divide by nothing', async () => {
      const page = await open(dev.address, narrow, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (!String(args[0]?.url || args[0]).endsWith('/api/limits')) return answer;
              const found = await answer.json();
              const row = found.rows.find((r) => r.name === 'Transport');
              row.left = -row.spent;
              row.limit = 0;
              return new Response(JSON.stringify(found), { status: 200, headers: { 'Content-Type': 'application/json' } });
            };
          })()`,
        }),
      );
      await onLimits(page);
      const said = await page.run(`top_().innerText`);
      expect(!/Infinity|NaN/.test(said) && (await tag(page)) === '', `a limit of 0 reads “${await rowText(page, 'Transport')}”`);
      expect((await parts(page))[1] > 0, 'what is spent over a limit of 0 is not drawn');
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

  // ---- what of Category rules the check that goes through both pages needs

  const rules = async (page) => (await asJson(page, '/api/rules')).rules;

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

  const save = (page, within = '.rl-host') => page.run(`top_().querySelector('${within} button[type=submit]').click()`);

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
