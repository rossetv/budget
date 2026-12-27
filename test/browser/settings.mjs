// Budgets, when tracking starts and the banks, as Settings has them.
export default async function settings({
  withState, check, open, finished, phone, expect, tap, type, inSettings, ask, asJson, periods, snap, fits, quoted,
  failRequests, toastText, reload,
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
      expect(/The notes, receipts and categories on their purchases are deleted too, yours/.test(said), said);
      expect(/The budget stops until another account counts\./.test(said), said);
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
}
