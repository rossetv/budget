// Budgets, when tracking starts and the banks, as Settings has them.
import { canExpire, expire, later, toldThenSignsIn } from './expired.mjs';

export default async function settings({
  withState, check, open, finished, phone, expect, tap, type, inSettings, ask, asJson, periods, snap, fits, quoted,
  failRequests, toastText, reload, pickDay, dayFrom, inProfile, pause,
}) {
  const question = (page) => page.run(`document.getElementById('sheet-title')?.textContent || ''`);
  const sheetText = (page) => page.run(`document.querySelector('#sheet .ask')?.textContent || ''`);
  const screenText = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const save = (page) => page.run(`top_().querySelector('button.save').click()`);

  // Set by hand from the beginning, so that every past week has the same amount.
  async function byHand(page) {
    const budget = { first: '', matched: false, pick: '', amount: 40000, every: 'week', day: 7 };
    const [status, text] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  }
  async function openBudgets(page) {
    await reload(page);
    await inSettings(page);
    await page.run(`top_().querySelector('button.row').click()`);
    await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
  }
  async function openCurrent(page) {
    await page.run(`top_().querySelector('button.row.current').click()`);
    await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
  }

  await withState('usual', '', async (dev) => {
    await check('settings changing today’s budget asks before it changes past weeks', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect((await question(page)) === 'Change earlier weeks too?', `it asks ${await question(page)}`);
      const answers = await page.run(`[...document.querySelectorAll('#sheet button.btn')].map((b) => b.textContent)`);
      expect(answers[0] === 'From this week' && /^All \d+ weeks too$/.test(answers[1]), `the answers are ${answers}`);
      await snap(page, 'budget-ask');
      await tap(page, 'button', 'From this week', 'document');
      await page.until(`heading_() === 'Budgets'`, 'the list again');
      const after = await periods(page);
      expect(after[0].budget === 30000, `this week has ${after[0].budget}`);
      expect(
        after.slice(1).every((week, i) => week.budget === before[i + 1].budget),
        'a past week changed without being chosen',
      );
      await finished(page, ['status of 404']);
    });
  });

  const weekday = (date) => (new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7 + 1;
  const thisPeriod = async (page) => (await asJson(page, '/api/period')).period;
  const stored = async (page) => (await asJson(page, '/api/settings')).budgets.entries;
  const saved = (page) => page.until(`heading_() === 'Budgets'`, 'the list again');
  const answers = async (page) => {
    await page.until(`!document.getElementById('sheet').hidden`, 'the question');
    return page.run(`[...document.querySelectorAll('#sheet button.btn')].map((b) => b.textContent)`);
  };

  await withState('usual', '', async (dev) => {
    await check('settings a budget from now on starts on the day picked, which its button names', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      // Two days after today's weekday, so that the day is still to come in this week or the next.
      const day = (weekday(await dayFrom(page, 0)) + 1) % 7 + 1;
      await type(page, 'select[name=day]', day);
      await save(page);
      const [yes] = await answers(page);
      expect(/^From \w{3},? \d+ \w+$/.test(yes), `the button reads ${yes}`);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const added = (await stored(page)).find((entry) => entry.first);
      expect(added?.day === day && weekday(added.first) === day, `stored ${quoted(added)}, not day ${day}`);
      expect((await periods(page)).at(-1).first === before.at(-1).first, 'the earliest week moved');
      await finished(page, ['status of 404']);
    });
  });

  // A day well inside a week, so that tracking can begin between its first day and today.
  await withState('usual', '', async (dev) => {
    await check('settings tracking begun inside the week leaves the week’s first day where it was', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { first } = await thisPeriod(page);
      const from = await page.run(`kit.addDays(${quoted(first)}, 1)`);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from });
      expect(status === 204, `tracking answered ${status} ${text}`);
      await openBudgets(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      // No earlier week can be seen, so nothing is asked.
      await saved(page);
      const entries = await stored(page);
      expect(entries.some((entry) => entry.first === first), `stored ${quoted(entries)}, not from ${first}`);
      expect(entries.some((entry) => !entry.first && entry.amount === 40000), 'the hidden weeks changed');
      await finished(page, ['status of 404']);
    });
  }, '2027-05-06');

  await withState('usual', '', async (dev) => {
    await check('settings moving the start and the amount together asks before past weeks change', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      const today = await dayFrom(page, 0);
      await pickDay(page, 'button[name=first]', today);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      const [yes] = await answers(page);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const after = await periods(page);
      const past = (all) => all.filter((week) => week.last < before[0].first).map((week) => `${week.first} ${week.budget}`);
      expect(past(after).join() === past(before).join(), `past weeks changed: ${past(after)}`);
      // A preview still on its way when the budget is added finds its day taken.
      await finished(page, ['status of 404', 'status of 409']);
    });
  });

  const put = async (page, first, amount, day = 1) => {
    const budget = { first, matched: false, pick: '', amount, every: 'week', day };
    const [status, text] = await ask(page, first ? 'POST' : 'PUT', first ? '/api/budgets' : '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  };

  // The day is a Wednesday.
  await withState('usual', '', async (dev) => {
    await check('settings a start moved by one week changes that week', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-10-05', 40000);
      await openBudgets(page);
      await openCurrent(page);
      await pickDay(page, 'button[name=first]', '2026-09-28');
      await save(page);
      await saved(page);
      const week = (await periods(page)).find((one) => one.first === '2026-09-28');
      expect(week?.budget === 40000, `the week of 28 September has ${week?.budget}`);
      expect((await stored(page)).length === 2, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // A new start that “From this week” could not keep is saved as written, with no question.
  async function movesStart(name, today, setUp, to) {
    await withState('usual', '', async (dev) => {
      await check(name, async () => {
        const page = await open(dev.address, phone);
        await setUp(page);
        await openBudgets(page);
        await openCurrent(page);
        const before = await stored(page);
        await pickDay(page, 'button[name=first]', to);
        await save(page);
        await saved(page);
        const after = await stored(page);
        expect(after.length === before.length && after.some((entry) => entry.first === to), `stored ${quoted(after)}`);
        await finished(page, ['status of 404']);
      });
    }, today);
  }
  await movesStart('settings a later start given to a budget from the beginning is kept', '2026-12-30', (page) => put(page, '', 40000), '2026-11-01');
  await movesStart(
    'settings an earlier start given to a monthly budget is kept',
    '2026-12-02',
    async (page) => {
      await put(page, '', 90000);
      const budget = { first: '2026-10-31', matched: false, pick: '', amount: 100000, every: 'month', day: 31 };
      const [status, text] = await ask(page, 'POST', '/api/budgets', budget);
      expect(status === 204, `saving the budget answered ${status} ${text}`);
    },
    '2026-09-30',
  );
  await movesStart(
    'settings a start moved to before the tracking start is kept',
    '2026-12-30',
    async (page) => {
      await put(page, '', 40000);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from: '2026-12-29' });
      expect(status === 204, `tracking answered ${status} ${text}`);
    },
    '2026-12-01',
  );

  await withState('usual', '', async (dev) => {
    await check('settings a budget from now on does not begin after the one planned next', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 40000);
      await put(page, '2026-10-26', 50000);
      await openBudgets(page);
      await openCurrent(page);
      const before = await stored(page);
      await page.run(`top_().querySelector('input[name=every][value=month]').click()`);
      await type(page, 'input[name=amount]', '1600');
      await save(page);
      await page.until(`!!top_().querySelector('.wrong') || !document.getElementById('sheet').hidden`, 'an answer');
      const said = await page.run(`top_().querySelector('.wrong')?.textContent || ''`);
      expect(/^The next budget begins first, on Mon,? 26 Oct\.$/.test(said), `it says ${quoted(said)}`);
      expect(quoted(await stored(page)) === quoted(before), 'something was saved');
      await finished(page);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings matching from now on begins on the day the transfer comes', async () => {
      const page = await open(dev.address, phone);
      const { budget } = await asJson(page, '/api/settings');
      const transfer = budget.transfers.find((one) => one.inUse || one.choice);
      // Weeks that begin three days off the transfer's.
      await put(page, '', 40000, (transfer.day + 2) % 7 + 1);
      await openBudgets(page);
      await openCurrent(page);
      await page.run(`top_().querySelector('#matched').click()`);
      await save(page);
      const [yes] = await answers(page);
      expect(/^From \w{3},? \d+ \w+$/.test(yes), `the button reads ${yes}`);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const matched = (await periods(page)).filter((one) => one.budget === transfer.amount);
      expect(matched.every((one) => weekday(one.first) === transfer.day), `weeks with the transfer’s amount: ${quoted(matched)}`);
      await finished(page, ['status of 404', 'status of 409']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings the whole budget changes when every week is chosen', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      await tap(page, 'button.keep', 'weeks too', 'document');
      await page.until(`heading_() === 'Budgets'`, 'the list again');
      const after = await periods(page);
      expect(after.every((week) => week.budget === 30000), `the weeks have ${after.map((week) => week.budget)}`);
      await finished(page, ['status of 404']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a budget’s page prints no missing value', async () => {
      // With one regular transfer there is no list of them to choose from.
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const send = window.fetch;
            window.fetch = async (...args) => {
              const answer = await send(...args);
              if (!String(args[0]).endsWith('/api/settings')) return answer;
              const body = await answer.json();
              body.budget.transfers = body.budget.transfers.filter((one) => one.own).slice(0, 1);
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await inSettings(page);
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      await page.run(`top_().querySelector('button.row.current').click()`);
      await page.until(`!!top_().querySelector('#matched')`, 'the budget');
      await page.run(`top_().querySelector('#matched').checked || top_().querySelector('#matched').click()`);
      await page.until(`!!top_().querySelector('.found')`, 'the transfer');
      const said = await screenText(page);
      expect(!/false|null|undefined/.test(said), `it reads: ${said}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings an amount that cannot be used says why beside its field', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
      const said = () => page.run(`top_().querySelector('.unfit:not([hidden])')?.textContent || ''`);
      expect((await said()) === '', `before anything is typed it says ${await said()}`);
      for (const [typed, words] of [
        ['-50', 'Type an amount above 0.'],
        ['0', 'Type an amount above 0.'],
        ['abc', 'Type a plain number, such as 300.'],
        ['1e5', 'Type a plain number, such as 300.'],
        ['99999999999999', 'That amount is too large.'],
        ['300', ''],
        ['', ''],
      ]) {
        await type(page, 'input[name=amount]', typed);
        expect((await said()) === words, `${quoted(typed)} says ${quoted(await said())}`);
      }
      await finished(page);
    });

    await check('settings a budget and a start that cannot be checked say so', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await failRequests(page, 'POST', '/preview');
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
      await type(page, 'input[name=amount]', '300');
      await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the budget’s words');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings budgets show in the person’s own currency, the bank’s small beside it', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      await openBudgets(page);
      const row = await page.run(`top_().querySelector('button.row.current b').innerText.replace(/\\s+/g, ' ')`);
      expect(/^₸[\d,]+ a week ?€400$/.test(row), `the row reads ${row}`);
      await openCurrent(page);
      const label = () => page.run(`top_().querySelector('.field label b small').textContent`);
      expect(/^₸[\d,]+$/.test(await label()), `beside the label: ${await label()}`);
      await type(page, 'input[name=amount]', '');
      expect((await label()) === '', `with nothing typed: ${await label()}`);
      await fits(page);
      await snap(page, 'budget-tenge');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings disconnecting says that notes, receipts and categories go', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button[data-go^="bank/"]', '');
      await page.until(`!!top_().querySelector('button.leave')`, 'the bank');
      await page.run(`top_().querySelector('button.leave').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      const said = await sheetText(page);
      expect(
        said ===
          'Its purchases are deleted, with their notes, receipts and categories, yours included. The budget stops until another account counts. Example Bank may not give older entries again.',
        said,
      );
      await finished(page);
    });

    await check('settings a bank search that misses says so and keeps the chosen bank', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'Connect another bank');
      await page.until(`!!top_().querySelector('.way input')`, 'the banks');
      const seen = () => page.run(`[...top_().querySelectorAll('.way')].filter((r) => !r.hidden).map((r) => r.querySelector('b').textContent)`);
      const miss = () => page.run(`!!byText_('p', 'No bank by that name', top_())`);
      expect((await page.run(`top_().querySelector('.search').closest('.field')?.querySelector('b').textContent`)) === 'Bank', 'the search has no label');
      await type(page, 'input.search', 'zzz');
      expect((await seen()).length === 0 && (await miss()), `a miss shows ${await seen()}`);
      await type(page, 'input.search', '');
      expect(!(await miss()), 'the miss stays');
      const [first] = await seen();
      await page.run(`top_().querySelector('.way input').click()`);
      await type(page, 'input.search', 'zzz');
      expect((await seen()).join() === first && (await miss()), `the chosen bank is not in sight: ${await seen()}`);
      await finished(page);
    });

    await check('settings returning from a bank says what is true', async () => {
      for (const [result, words] of [
        ['done', 'Connected'],
        ['no-account', 'The bank shared no account. Try again and include one.'],
      ]) {
        const page = await open(`${dev.site}/?connect=${result}`, phone);
        await page.until(`document.getElementById('toast').textContent !== ''`, 'the message');
        expect((await toastText(page)) === words, `${result} says ${await toastText(page)}`);
        await finished(page);
      }
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a new bank with nothing to tick is not asked to be ticked', async () => {
      // The bank connected last is given only an account in another currency.
      const page = await open(`${dev.site}/?connect=added`, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const send = window.fetch;
            window.fetch = async (...args) => {
              const answer = await send(...args);
              if (!String(args[0]).endsWith('/api/settings')) return answer;
              const body = await answer.json();
              body.banks.push({ ...body.banks[0], id: 99, accounts: [
                { id: 'x', name: 'Dollars', currency: 'USD', state: 'open', counts: false, kind: 'current' },
              ] });
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await page.until(`document.getElementById('toast').textContent !== ''`, 'the message');
      expect((await toastText(page)) === 'Connected. It has no account that can count.', await toastText(page));
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a choice about a person after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const who = (await asJson(page, '/api/settings')).people.find((one) => !one.admin);
      await page.run(`budget.push('person', ${who.id})`);
      await page.until(`!!top_().querySelector('input[name=lookBack]')`, 'the person');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('input[name=lookBack]:not(:checked)').click()`);
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });

    await check('settings a choice in the profile after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('input[value=KZT]')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await tap(page, 'label', 'KZT');
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });
  });

  // The rates of the last 60 days are saved, so a budget used since then has one.
  await withState('tenge', 'alex', async (dev) => {
    await check('settings an earlier budget shows in the person’s own currency, at the rate of its time', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      for (const [days, matched, amount] of [[-35, true, 0], [-21, false, 45000], [-7, false, 50000]]) {
        const next = { first: await dayFrom(page, days), matched, pick: '', amount, every: 'week', day: 1 };
        const [added, why] = await ask(page, 'POST', '/api/budgets', next);
        expect(added === 204, `adding a budget answered ${added} ${why}`);
      }
      await openBudgets(page);
      const rows = await page.run(`[...top_().querySelectorAll('button.row b')].map((b) => b.textContent)`);
      const [, byHandRow, matchedRow] = rows;
      expect(/^~₸[\d,]+ a week€450$/.test(byHandRow), `the row set by hand reads ${byHandRow}`);
      expect(/^~₸[\d,]+ \w.*€[\d,.]+$/.test(matchedRow), `the matched row reads ${matchedRow}`);
      const told = byHandRow.split(' ')[0];

      await page.run(`top_().querySelectorAll('button.row')[1].click()`);
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
      const label = await page.run(`top_().querySelector('.field label b small').textContent`);
      expect(label === told, `beside the label: ${label}, and in the list ${told}`);
      await fits(page);
      await snap(page, 'budget-earlier');

      await openBudgets(page);
      await page.run(`top_().querySelectorAll('button.row')[2].click()`);
      await page.until(`!!top_().querySelector('.found b')`, 'the matched budget');
      const found = await page.run(`top_().querySelector('.found b').textContent`);
      expect(found === matchedRow.replace(/ (a \w+|every .+?)(?=€)/, ''), `the sheet says ${found}, the list ${matchedRow}`);
      await finished(page);
    });

    await check('settings a name that could not be saved is still there on coming back', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.row.edit button')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('.row.edit button').click()`);
      await type(page, 'input.titleedit', 'Robin');
      await page.run(`top_().querySelector('input.titleedit').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`);
      await page.until(`!!top_().querySelector('input.titleedit[data-unsaved]')`, 'the name kept in its field');
      const loads = page.loads;
      // The message has been read and has faded.
      await page.run(`document.getElementById('toast').classList.remove('on')`);
      await later(page);
      await expire(page, 'all');
      await page.run('void budget.reread()');
      await pause(1000);
      // Over a name in its field the browser asks before it loads the page, where one that asks nothing just does.
      const asked = await page.send('Page.handleJavaScriptDialog', { accept: false }).then(() => true, () => false);
      expect(!asked && page.loads === loads, 'coming back loaded the page over the typed name');
      expect((await page.run(`top_().querySelector('input.titleedit')?.value`)) === 'Robin', 'the typed name is gone');
      await finished(page, ['403']);
    });
  });
}
