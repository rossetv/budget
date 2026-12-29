// A bank’s page, connecting and disconnecting, and what is asked before an account is shared.

// The row of an account on the page with switches, its switch, and what it says.
const row = (name) => `[...top_().querySelectorAll('.sw-acc')].find((r) => r.querySelector('b').textContent === ${JSON.stringify(name)})`;
const toggle = (name) => `${row(name)}.querySelector('input')`;
const says = (page, name) => page.run(`${row(name)}.textContent`);
// A lock or faces say who sees it, once that has been read.
const locked = (name) => `${row(name)}.textContent.includes('Only you see it')`;

export default async function banks(helpers) {
  await reconnecting(helpers);
  await banksInSettings(helpers);
  await sharingAndCounting(helpers);
  await switching(helpers);
  await whatIsShown(helpers);
}

// A bank that needs reconnecting.
async function reconnecting({
  withState, check, open, finished, phone, PAGE_HELPERS,
}) {
  // ---- coming back from the bank's page unapproved says so

  await withState('disconnected-unread-admin', '', async (dev) => {
    await check('refusing the approval of a bank that needs reconnecting is told', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('button', 'Reconnect')`, 'the Reconnect button');
      await page.run(`byText_('button', 'Reconnect').click()`);
      await page.until(`location.origin !== ${JSON.stringify(dev.site)}`, 'the bank’s approval page');
      await page.until(`!!document.querySelector('button[value=no]')`, 'the Not now button');
      await page.run(`document.querySelector('button[value=no]').click()`);
      await page.until(`location.origin === ${JSON.stringify(dev.site)}`, 'the way back');
      await page.run(PAGE_HELPERS);
      await page.until(`document.getElementById('toast')?.textContent.includes('Not approved')`, 'the notice');
      await finished(page);
    });
  });
}

// What Settings says of a bank, and coming back from one.
async function banksInSettings({
  withState, check, open, finished, phone, expect, tap, type, snap, quoted, inSettings, asJson, toastText,
}) {
  const sheetText = (page) => page.run(`document.querySelector('#sheet .ask')?.textContent || ''`);
  const screenText = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);

  await withState('several-accounts', '', async (dev) => {
    await check('settings a bank’s page heads its accounts, says which only you see, and how long access lasts', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'Example Bank');
      await page.until(`!!top_().querySelector('.sw-sees:not(:empty)')`, 'who sees what');
      expect((await screenText(page)).includes('In the budget'), 'the list has no heading');
      expect(await page.run(locked('Budget')), `a private account reads ${await says(page, 'Budget')}`);
      expect(!(await page.run(locked('Main account'))), 'an account in the budget is shown as private');
      expect(/Until \d+ \w+/.test(await screenText(page)), 'access has no end date');
      await snap(page, 'bank-page');
      await finished(page);
    });

    await check('settings a card whose debt is not known shows no amount on its bank’s page', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'Sample Bank');
      await page.until(`!!${row('Credit card')}?.querySelector('.val small')`, 'what the card holds');
      const card = await says(page, 'Credit card');
      expect(card.includes('Owed not known') && !/\d[.,]\d\d/.test(card), `the card reads ${card}`);
      // A nothing that is known to be nothing is still said.
      expect((await says(page, 'Dollar savings')).includes('$0.00'), await says(page, 'Dollar savings'));
      await finished(page);
    });
  });

  await withState('reconnect-admin', '', async (dev) => {
    await check('settings a bank whose access ran out early names no day still to come', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'Sample Savings');
      await page.until(`!!top_().querySelector('.sw-acc .val:not(:empty)')`, 'the balance');
      const text = await page.run(`top_().innerText`);
      expect(text.includes('Access has run out') && !text.includes('Since'), `the page reads ${text}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('settings a bank’s page says nothing of who sees an account until that is known, and asks', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      // The accounts are never read.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/api/accounts') && (options?.method || 'GET') === 'GET' ? Promise.reject(new TypeError('gone')) : send(url, options));
      })()`);
      await tap(page, 'button.row', 'Example Bank');
      await page.until(`!!${row('Budget')}`, 'the bank');
      expect(!/Only you/.test(await screenText(page)), `the page reads ${await screenText(page)}`);
      await page.run(`${toggle('Budget')}.click()`);
      await page.until(`!!byText_('h2', 'Share Budget with everyone?')`, 'the question');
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
      await tap(page, 'button[data-go="connect/"]', '');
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

// Sharing an account, and a page that others have changed since.
async function sharingAndCounting({
  withState, check, open, finished, phone, expect, tap, snap, quoted, inSettings, ask, asJson,
}) {
  const text = (page) => page.run(`top_().innerText`);
  const until = (page, what, pattern) => page.until(`${pattern}.test(top_().innerText)`, what);
  const counting = async (page) =>
    (await asJson(page, '/api/settings')).banks
      .flatMap((bank) => bank.accounts)
      .filter((account) => account.counts)
      .map((account) => account.name)
      .sort()
      .join(', ');

  async function bankPage(page, bank) {
    await inSettings(page);
    await tap(page, 'button.row', bank);
    await page.until(`heading_() === ${quoted(bank)}`, bank);
  }
  const flip = (page, name) => page.run(`${toggle(name)}.click()`);
  // stub answers one GET of the page with what change makes of the server's answer.
  const stub = (path, change) => (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const answer = await ask(...args);
          if (args[0] !== ${quoted(path)} || args[1]?.method !== 'GET') return answer;
          return new Response(JSON.stringify((${change})(await answer.json())), answer);
        };
      })()`,
    });

  await withState('several-accounts', '', async (dev) => {
    await check('prices the bank page asks before a private account is shared', async () => {
      const page = await open(dev.address, phone);
      await bankPage(page, 'Example Bank');
      const before = await counting(page);
      await page.until(`!!top_().querySelector('.sw-sees:not(:empty)')`, 'who sees what');
      await flip(page, 'Budget');
      await asked(page, 'Share Budget with everyone?');
      expect(!(await page.run(`${toggle('Budget')}.checked`)), 'the switch moved before the yes');
      await snap(page, 'bank-page-ask');
      await tap(page, 'button', 'Keep it private', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect((await counting(page)) === before, 'an account was shared without a yes');
      await flip(page, 'Budget');
      await asked(page, 'Share Budget with everyone?');
      await tap(page, 'button', 'Share it and put it in', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the save');
      expect((await counting(page)).startsWith('Budget'), `${await counting(page)} count`);
      await finished(page);
    });
  });

  // asked waits for the question, which is in a sheet and not on the page.
  function asked(page, question) {
    return page.until(`!!byText_('h2', ${quoted(question)})`, question);
  }

  await withState('several-accounts', '', async (dev) => {
    await check('prices a member’s account says whose it is, and removing or disconnecting says what goes', async () => {
      const page = await open(dev.address, phone);
      await bankPage(page, 'Sample Bank');
      await page.until(`!!${row('Pocket money')}`, 'the account');
      expect((await says(page, 'Pocket money')) === 'Pocket moneySam’s, not seen by everyone', `more or less than name and owner: ${await says(page, 'Pocket money')}`);
      expect(!(await page.run(`!!${row('Pocket money')}.querySelector('input')`)), 'a member’s private account has a switch');
      await snap(page, 'bank-page-member');
      await tap(page, 'button.quiet', 'Disconnect');
      await page.until(`/Pocket money[^.]*, which is Sam’s, goes too\./.test(document.querySelector('.ask')?.innerText)`, 'what goes with the bank');
      await tap(page, 'button', 'Keep it', 'document');

      await tap(page, 'button.backto', 'Settings');
      await page.until(`heading_() === 'Settings'`, 'Settings again');
      await tap(page, 'button[data-go^="person/"]', 'Sam');
      await tap(page, 'button.quiet', 'Remove Sam');
      await page.until(
        `/Their plan and what they keep by hand are deleted[\\s\\S]*comes back to you/.test(document.querySelector('#sheet:not([hidden]) .losses')?.innerText)`,
        'what goes with the person',
      );
      await finished(page);
    });
  });

  await withState('setup-accounts', '', async (dev) => {
    await check('prices setup makes no account count by itself', async () => {
      const oneAccount = `(a) => ({ ...a, settings: { ...a.settings, banks: a.settings.banks.map((b) => ({ ...b, accounts: b.accounts.slice(0, 1) })) } })`;
      const page = await open(dev.address, phone, false, stub('/api/setup', oneAccount));
      await page.until(`!!byText_('h1', 'Which accounts do you spend from?')`, 'the accounts');
      expect((await asJson(page, '/api/setup')).step === 'accounts', 'the only account was made to count');
      await finished(page);
    });

    await check('prices setup asks before it shares an account', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('h1', 'Which accounts do you spend from?')`, 'the accounts');
      await page.run(`top_().querySelector('input[type=checkbox]').click()`);
      const row = await page.run(`top_().querySelector('.way').textContent`);
      expect(/Shared/.test(row), `a ticked account does not say it is shared: ${row}`);
      await tap(page, 'button.btn.main', 'Continue');
      await until(page, 'the question', '/with everyone\\?/');
      await snap(page, 'setup-ask');
      await tap(page, '.sure button', 'Not yet');
      expect((await asJson(page, '/api/setup')).step === 'accounts', 'an account was shared without a yes');
      await tap(page, 'button.btn.main', 'Continue');
      await tap(page, '.sure button', 'Share');
      await page.until(`!byText_('h1', 'Which accounts do you spend from?')`, 'the next step');
      expect((await asJson(page, '/api/setup')).step !== 'accounts', 'nothing was saved');
      await finished(page);
    });
  });

  // ---- what crosses screens

  await withState('several-accounts', '', async (dev) => {
    await check('prices a bank page left open does not undo what was changed since', async () => {
      const page = await open(dev.address, phone);
      const { accounts } = await asJson(page, '/api/accounts');
      const [main, budget] = ['Main account', 'Budget'].map((name) => accounts.find((a) => a.name === name).id);
      await bankPage(page, 'Example Bank');
      await page.until(`!!top_().querySelector('.sw-sees:not(:empty)')`, 'who sees what');
      const other = await open(dev.address, phone);
      const [status, said] = await ask(other, 'PUT', '/api/accounts', { accounts: [main, budget], confirm: [budget], was: [main], agreed: true });
      expect(status < 300, `counting answered ${status}: ${said}`);
      await finished(other);

      // Settings answers after the figures, whose arrival lets go of what was asked of Settings before.
      await page.run(`(() => {
        const send = window.fetch;
        const wait = (ms) => new Promise((done) => setTimeout(done, ms));
        let figures;
        const drawn = new Promise((done) => (figures = done));
        let turn = 0;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (url === '/api/period?ago=0') figures();
          if (url === '/api/settings') {
            const mine = ++turn;
            await drawn;
            await wait(mine * 300);
          }
          return answer;
        };
      })()`);
      // The page still has Budget as one that does not count.
      await flip(page, 'Budget');
      await asked(page, 'Share Budget with everyone?');
      await tap(page, 'button', 'Share it and put it in', 'document');
      await page.until(`document.querySelector('#sheet .wrong')?.textContent.includes('This had changed since')`, 'the refusal');
      await tap(page, 'button', 'Keep it private', 'document');
      await page.until(`${toggle('Budget')}.checked && ${toggle('Main account')}.checked`, 'the page read again');
      for (const id of [main, budget]) {
        expect((await asJson(page, `/api/accounts/${encodeURIComponent(id)}`)).counts, 'the old page changed what counts');
      }
      await finished(page, ['409']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('prices the bank page behind the disconnect question shows what was just read', async () => {
      const page = await open(dev.address, phone);
      const { accounts } = await asJson(page, '/api/accounts');
      const path = `/api/accounts/${encodeURIComponent(accounts.find((a) => a.name === 'Budget').id)}`;
      const { people } = await asJson(page, path);
      const sam = people.find((one) => one.name === 'Sam').id;
      const asks = (bank) => page.until(
        `document.querySelector('.ask')?.innerText.includes(${quoted(`${bank} may not give older entries again.`)})`,
        'the question',
      );
      const keep = async (bank) => {
        await tap(page, 'button.quiet', 'Disconnect');
        await asks(bank);
        await tap(page, 'button', 'Keep it', 'document');
        await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
        await page.until(`document.activeElement?.textContent === 'Disconnect'`, 'the focus back');
      };

      await bankPage(page, 'Example Bank');
      const other = await open(dev.address, phone);
      const [status, said] = await ask(other, 'PUT', `${path}/owner`, { person: sam });
      expect(status < 300, `giving it away answered ${status}: ${said}`);
      await finished(other);
      await keep('Example Bank');
      await page.until(`[...top_().querySelectorAll('.sw-acc')].some((r) => r.textContent.startsWith('BudgetSam’s'))`, 'whose it is now');

      // Another’s that everyone sees can be ticked, which is known only once the accounts are read.
      const asSam = async (url, method = 'GET', body) => {
        const answer = await fetch(dev.site + url, {
          method,
          headers: { Cookie: 'dev-as=sam@example.com', 'Content-Type': 'application/json' },
          body: body && JSON.stringify(body),
        });
        const got = await answer.text();
        expect(answer.ok, `${method} ${url} answered ${answer.status}: ${got}`);
        return got && JSON.parse(got);
      };
      const pocket = (await asSam('/api/accounts')).accounts.find((a) => a.name === 'Pocket money').id;
      const everyone = people.map((one) => one.id).filter((id) => id !== sam);
      await asSam(`/api/accounts/${encodeURIComponent(pocket)}/viewers`, 'PUT', { people: everyone, was: [], counted: false, counts: false });
      // The budget’s page has its switch too.
      const budget = await open(dev.address, phone);
      await inSettings(budget);
      await tap(budget, 'button[data-go="budget/current"]', '');
      await budget.until(`!!top_().querySelector('input[aria-label="Pocket money in the budget"]:enabled')?.checkVisibility()`, 'its row on the budget’s page');
      await finished(budget);
      const theirs = await open(dev.address, phone);
      await bankPage(theirs, 'Sample Bank');
      await theirs.until(`!!${row('Pocket money')}.querySelector('input:enabled')`, 'the switch of another’s');
      // Everyone sees it, so only whose it is is said.
      const under = await theirs.run(`${row('Pocket money')}.querySelector('small').textContent`);
      expect(under === 'Sam’s', `under its name: ${under}`);
      await flip(theirs, 'Pocket money');
      await theirs.until(`document.getElementById('toast').textContent.includes('in the budget')`, 'the save');
      await tap(theirs, 'button.quiet', 'Disconnect');
      await theirs.until(`!!document.querySelector('.ask')`, 'the question');
      await tap(theirs, 'button', 'Keep it', 'document');
      await theirs.until(`${toggle('Pocket money')}.checked`, 'the switch still on');
      await finished(page);
      await finished(theirs);
    });
  });
}

// The switches: what is asked, what is refused, and that none overwrites another.
async function switching({ withState, check, open, finished, phone, expect, tap, snap, quoted, inSettings, asJson }) {
  const counting = async (page) =>
    (await asJson(page, '/api/settings')).banks
      .flatMap((bank) => bank.accounts)
      .filter((account) => account.counts)
      .map((account) => account.name)
      .sort()
      .join(', ');
  async function bankPage(page, bank) {
    await inSettings(page);
    await tap(page, 'button.row', bank);
    await page.until(`heading_() === ${quoted(bank)} && !!top_().querySelector('.sw-sees:not(:empty)')`, bank);
  }
  const heading = (text) => `!!byText_('h2', ${quoted(text)})`;
  // Sends every account to everyone, so that putting it in asks nothing.
  const shared = async (page, names) => {
    const { accounts } = await asJson(page, '/api/accounts');
    for (const name of names) {
      const { id } = accounts.find((a) => a.name === name);
      const { people, viewers } = await asJson(page, `/api/accounts/${encodeURIComponent(id)}`);
      const status = await page.run(`fetch('/api/accounts/${encodeURIComponent(id)}/viewers', {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: ${quoted(JSON.stringify({ people: people.slice(1).map((one) => one.id), was: viewers || [], counted: false, counts: false }))},
      }).then((r) => r.status)`);
      expect(status < 300, `sharing ${name} answered ${status}`);
    }
  };

  await withState('usual', '', async (dev) => {
    await check('the only account in the budget stays in it, and the app says why', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      await tap(page, 'button.row', banks[0].name);
      await page.until(`!!top_().querySelector('.sw-acc input:checked')`, 'the bank');
      const before = await counting(page);
      await page.run(`top_().querySelector('.sw-acc input:checked').click()`);
      await page.until(`document.getElementById('toast').textContent === 'The budget needs one account'`, 'the reason');
      expect(await page.run(`top_().querySelector('.sw-acc input').checked`), 'the switch went off');
      expect((await counting(page)) === before, 'it was taken out');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('taking an account out asks first, and says who will see it then', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Savings']);
      await bankPage(page, 'Sample Bank');
      await page.run(`${toggle('Savings')}.click()`);
      await page.until(`${toggle('Savings')}.checked && document.getElementById('toast').textContent.includes('in the budget')`, 'it in');
      await page.run(`${toggle('Savings')}.click()`);
      await page.until(heading('Take Savings out of the budget?'), 'the question');
      expect(await page.run(`document.querySelector('.ask').textContent.includes('Only you will see it then.')`), 'who sees it then is not said');
      await snap(page, 'bank-page-out');
      await tap(page, 'button', 'Keep it in', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect((await counting(page)).includes('Savings'), 'it went out without a yes');
      await page.run(`${toggle('Savings')}.click()`);
      await page.until(heading('Take Savings out of the budget?'), 'the question again');
      await tap(page, 'button', 'Take it out', 'document');
      await page.until(locked('Savings'), 'only its owner sees it');
      expect(!(await counting(page)).includes('Savings'), 'it stayed in');
      // It is private again, so it is asked about before it goes back.
      await page.run(`${toggle('Savings')}.click()`);
      await page.until(heading('Share Savings with everyone?'), 'the question before sharing');
      await finished(page);
    });
  });

  await withState('swipe', '', async (dev) => {
    await check('two switches pressed quickly are both saved', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Rainy day', 'Holiday pocket']);
      // The budget's page has the switches of every bank.
      await inSettings(page);
      await tap(page, 'button[data-go="budget/current"]', '');
      const box = (name) => `top_().querySelector('input[aria-label="${name} in the budget"]')`;
      await page.until(`!!${box('Rainy day')} && !!${box('Holiday pocket')}`, 'the switches');
      await page.run(`(() => {
        const send = window.fetch;
        let release;
        const held = new Promise((done) => (release = done));
        window.release = release;
        window.fetch = async (url, options) => {
          if (url === '/api/accounts' && options?.method === 'PUT') await held;
          return send(url, options);
        };
      })()`);
      await page.run(`${box('Rainy day')}.click(), ${box('Holiday pocket')}.click(), release()`);
      await page.until(
        `fetch('/api/accounts').then((r) => r.json()).then((l) => ['Rainy day', 'Holiday pocket'].every((n) => l.accounts.find((a) => a.name === n).counts))`,
        'both in the budget',
      );
      await page.until(`${box('Rainy day')}.checked && ${box('Holiday pocket')}.checked`, 'both switches on');
      await finished(page);
    });
  });

  await withState('swipe', '', async (dev) => {
    await check('a refused switch still says so after another pressed with it is saved', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Rainy day', 'Holiday pocket']);
      await inSettings(page);
      await tap(page, 'button[data-go="budget/current"]', '');
      const box = (name) => `top_().querySelector('input[aria-label="${name} in the budget"]')`;
      await page.until(`!!${box('Rainy day')} && !!${box('Holiday pocket')}`, 'the switches');
      await page.run(`(() => {
        const send = window.fetch;
        let puts = 0;
        window.fetch = async (url, options) => {
          if (url === '/api/refresh') window.followed = true;
          if (url === '/api/accounts' && options?.method === 'PUT' && !puts++)
            return new Response('{"error":"refused"}', { status: 500, headers: { 'Content-Type': 'application/json' } });
          return send(url, options);
        };
      })()`);
      await page.run(`${box('Rainy day')}.click(), ${box('Holiday pocket')}.click()`);
      // The read that follows comes after the second save has said what it says.
      await page.until(`window.followed`, 'the second saved');
      const said = await page.run(`document.getElementById('toast').textContent`);
      expect(said.startsWith('Not saved.'), `the refusal gave way to: ${said}`);
    });
  });

  // In swipe the budget follows the transfer from Current account into Main account.
  await withState('swipe', '', async (dev) => {
    await check('a switch that takes the followed transfer from the budget says so first, in one question', async () => {
      let page;
      const box = (name) => `top_().querySelector('input[aria-label="${name} in the budget"]')`;
      // Who sees an account is read once for a page, so a fresh one is opened after it changes.
      const openBudget = async () => {
        page = await open(dev.address, phone);
        await inSettings(page);
        // Until it has read who sees them, every account is asked about as if it were private.
        await page.run(`(() => {
          const ask = window.fetch;
          window.fetch = async (url, options) => {
            const answer = await ask(url, options);
            if (String(url) === '/api/accounts' && (options?.method || 'GET') === 'GET') answer.clone().text().then(() => setTimeout(() => (window.known_ = true)));
            return answer;
          };
        })()`);
        await tap(page, 'button[data-go="budget/current"]', '');
        await page.until(`!!${box('Current account')} && !!window.known_`, 'the switches, and who sees each account');
      };
      await openBudget();
      const before = await counting(page);
      const asks = async (name, title) => {
        await page.run(`${box(name)}.click()`);
        await page.until(heading(title), title);
        return page.run(`document.querySelector('.ask').textContent`);
      };
      const keep = async () => {
        await page.run(`document.querySelector('#sheet button.keep').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      };
      const private_ = await asks('Current account', 'Share Current account with everyone?');
      expect(private_.includes('budget follows a regular transfer') && private_.includes('set the budget again'), private_);
      await keep();
      const other = await asks('Holiday pocket', 'Share Holiday pocket with everyone?');
      expect(!other.includes('budget follows'), other);
      await keep();
      expect((await counting(page)) === before, 'something moved without a yes');
      // Shared already, it is still asked about.
      await shared(page, ['Current account', 'Rainy day']);
      await finished(page, ['409']);
      await openBudget();
      // Main account is where the transfer comes in.
      await page.run(`${box('Rainy day')}.click()`);
      await page.until(`document.getElementById('toast').textContent.includes('in the budget')`, 'another account in');
      const out = await asks('Main account', 'Take Main account out of the budget?');
      await snap(page, 'bank-page-loses-transfer');
      expect(out.includes('budget follows a regular transfer'), out);
      await keep();
      // The account just put in is still being read, which draws the switches again.
      await finished(page, ['409']);
      await openBudget();
      const into = await asks('Current account', 'Put Current account in the budget?');
      expect(into.includes('budget follows a regular transfer'), into);
      await keep();
      expect(!(await page.run(`${box('Current account')}.checked`)), 'saying no left the switch on');
      expect(!(await counting(page)).includes('Current account'), 'it went in without a yes');
      await asks('Current account', 'Put Current account in the budget?');
      await tap(page, 'button', 'Put it in', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the save');
      expect((await counting(page)).includes('Current account'), 'it did not go in');
      await finished(page, ['409']);
    });
  });

  await withState('swipe', '', async (dev) => {
    await check('the page of who sees an account asks before the budget loses its transfer', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Current account', 'Rainy day']);
      const { accounts } = await asJson(page, '/api/accounts');
      const box = `top_().querySelector('input.switch')`;
      const whoSees = async (name) => {
        const { id } = accounts.find((a) => a.name === name);
        await page.run(`budget.push('account', ${quoted(id)})`);
        await page.until(`!!top_().querySelector('[data-go="sees/"]')`, name);
        await page.run(`top_().querySelector('[data-go="sees/"]').click()`);
        await page.until(`heading_() === 'Who sees this account' && !!${box}`, 'who sees it');
        await page.settled();
      };
      const flip = () => page.run(`${box}.click()`);
      const asked = async (title) => {
        await page.until(heading(title), title);
        return page.run(`document.querySelector('.ask').textContent`);
      };
      const no = async (word) => {
        await tap(page, 'button', word, 'document');
        await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      };
      const LOST = 'budget follows a regular transfer';

      // One the transfer has nothing to do with goes in and is asked about as ever.
      await whoSees('Rainy day');
      await flip();
      await page.until(`fetch('/api/accounts').then((r) => r.json()).then((l) => l.accounts.find((a) => a.name === 'Rainy day').counts)`, 'it in');
      await page.until(`${box}.checked`, 'the switch on');
      expect(await page.run(`document.getElementById('sheet').hidden`), 'it was asked about for nothing');
      await flip();
      const plain = await asked('Take it out of the shared budget?');
      expect(!plain.includes(LOST), plain);
      await no('Keep it counting');

      const before = await counting(page);
      await whoSees('Main account');
      await flip();
      const out = await asked('Take it out of the shared budget?');
      expect(out.includes(LOST), out);
      await no('Keep it counting');
      expect(await page.run(`${box}.checked`), 'saying no left the switch off');
      // Unticking a person takes it out too.
      await page.run(`top_().querySelector('label.way input:enabled').click()`);
      const unticked = await asked('Take it out of the shared budget?');
      expect(unticked.includes(LOST) && unticked.includes('will stop seeing it'), unticked);
      await no('Keep it counting');
      await page.until(`top_().querySelector('label.way input:enabled').checked`, 'the tick back');

      await whoSees('Current account');
      await flip();
      const into = await asked('Count it in the shared budget?');
      expect(into.includes(LOST), into);
      await snap(page, 'sees-loses-transfer');
      await no('Leave it out');
      expect(!(await page.run(`${box}.checked`)), 'saying no left the switch on');
      expect((await counting(page)) === before, 'something moved without a yes');
      await flip();
      await asked('Count it in the shared budget?');
      await tap(page, 'button', 'Count it', 'document');
      await page.until(`document.getElementById('sheet').hidden && ${box}.checked`, 'the save');
      expect((await counting(page)).includes('Current account'), 'it did not go in');
      await finished(page, ['409']);
    });
  });

  await withState('swipe', '', async (dev) => {
    await check('disconnecting the bank the followed transfer comes into says the budget may need setting again', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Rainy day']);
      const status = await page.run(`fetch('/api/accounts').then((r) => r.json()).then(({ accounts }) => {
        const [main, rainy] = ['Main account', 'Rainy day'].map((name) => accounts.find((a) => a.name === name).id);
        return fetch('/api/accounts', { method: 'PUT', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ accounts: [main, rainy], confirm: [rainy], was: [main], agreed: true }) }).then((r) => r.status);
      })`);
      expect(status === 204, `putting one more in answered ${status}`);
      const LOST = 'budget follows a regular transfer';
      const asked = async (name) => {
        const each = await open(dev.address, phone);
        await bankPage(each, name);
        await tap(each, 'button.quiet', 'Disconnect');
        await each.until(heading(`Disconnect ${name}?`), name);
        return [each, await each.run(`document.querySelector('.ask').textContent`)];
      };
      const [, other] = await asked('Sample Bank');
      expect(!other.includes(LOST), other);
      const [main, said] = await asked('Example Bank');
      expect(said.includes(LOST) && said.includes('set the budget again'), said);
      await snap(main, 'disconnect-loses-transfer');
      await tap(main, 'button', 'Disconnect Example Bank', 'document');
      await main.until(`fetch('/api/settings').then((r) => r.json()).then((s) => !s.banks.some((b) => b.name === 'Example Bank'))`, 'the bank gone');
      await finished(main);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('a switch refused before its question, as things changed elsewhere, is read again', async () => {
      const page = await open(dev.address, phone);
      const send = async (method, path, body) => {
        const status = await page.run(`fetch(${quoted(path)}, { method: ${quoted(method)}, headers: { 'Content-Type': 'application/json' }, body: ${quoted(JSON.stringify(body))} }).then((r) => r.status)`);
        expect(status < 300, `${method} ${path} answered ${status}`);
      };
      const { accounts } = await asJson(page, '/api/accounts');
      const [main, savings] = ['Main account', 'Savings'].map((name) => accounts.find((a) => a.name === name).id);
      const { banks } = await asJson(page, '/api/settings');
      const sample = banks.find((bank) => bank.accounts.some((a) => a.id === savings)).id;
      await send('PUT', '/api/accounts', { accounts: [main, savings], confirm: [savings], was: [main], agreed: true });
      await page.run(`budget.reread()`);

      // On who sees it, the switch of an account that stopped counting elsewhere.
      await page.run(`budget.push('account', ${quoted(savings)})`);
      await page.until(`!!top_().querySelector('[data-go="sees/"]')`, 'the account');
      await page.run(`top_().querySelector('[data-go="sees/"]').click()`);
      const box = `top_().querySelector('input.switch')`;
      await page.until(`heading_() === 'Who sees this account' && ${box}.checked`, 'who sees it');
      await page.settled();
      await send('PUT', '/api/accounts', { accounts: [main], confirm: [], was: [main, savings], agreed: true });
      await page.run(`${box}.click()`);
      await page.until(`!${box}.checked`, 'the switch as it is now');
      expect(await page.run(`document.getElementById('sheet').hidden`), 'it was asked about all the same');
      await finished(page, ['409']);

      // On the bank's page, with another bank gone whose account counted.
      const bank = await open(dev.address, phone);
      await bank.run(`fetch('/api/accounts', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: ${quoted(JSON.stringify({ accounts: [main, savings], confirm: [savings], was: [main], agreed: true }))} }).then((r) => r.status)`);
      await bank.run(`budget.reread()`);
      await bankPage(bank, 'Example Bank');
      const gone = await bank.run(`fetch('/api/banks/${sample}', { method: 'DELETE' }).then((r) => r.status)`);
      expect(gone < 300, `disconnecting answered ${gone}`);
      await bank.run(`${toggle('Budget')}.click()`);
      await bank.until(`document.getElementById('toast').textContent.startsWith('Not saved.')`, 'the refusal');
      await bank.until(`(${toggle('Budget')}.click(), ${heading('Share Budget with everyone?')})`, 'the question on a later press');
      await finished(bank, ['409']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('an account just put in says it is not read yet, and its figure follows the read', async () => {
      const page = await open(dev.address, phone);
      await shared(page, ['Savings']);
      await bankPage(page, 'Sample Bank');
      // Until the read is let through, the server's answer says the account was not read.
      await page.run(`(() => {
        const send = window.fetch;
        let release;
        const held = new Promise((done) => (release = done));
        window.reading = true;
        window.release = () => ((window.reading = false), release());
        window.fetch = async (url, options) => {
          if (url === '/api/refresh') await held;
          const answer = await send(url, options);
          if (url !== '/api/accounts' || (options?.method || 'GET') !== 'GET' || !window.reading) return answer;
          const body = await answer.json();
          for (const one of body.accounts) if (one.name === 'Savings' && one.counts) Object.assign(one, { balance: null, why: 'not-read' });
          return new Response(JSON.stringify(body), answer);
        };
      })()`);
      await page.run(`${toggle('Savings')}.click()`);
      await page.until(`${row('Savings')}.textContent.includes('Not read yet')`, 'the account saying it is not read');
      await page.run(`release()`);
      await page.until(`/€\\d/.test(${row('Savings')}.textContent)`, 'its figure, without a reload');
      await finished(page);
    });
  });
}

// An account's kind, and a bank whose access has ended.
async function whatIsShown({ withState, check, open, finished, phone, expect, tap, snap, quoted, inSettings, asJson }) {
  await withState('swipe-edges', '', async (dev) => {
    await check('a bank whose access ended says since when, in red, and dates its balances', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const bank = (await asJson(page, '/api/settings')).banks.find((one) => !one.connected);
      await tap(page, `button[data-go="bank/${bank.id}"]`, '');
      await page.until(`!!top_().querySelector('.sw-acc .val small')`, 'the balances');
      const text = await page.run(`top_().innerText`);
      for (const said of ['Access has run out', 'Since 4 February', 'Reconnect']) expect(text.includes(said), `no ${said} in ${text}`);
      expect((await page.run(`top_().querySelector('.sw-acc .val').textContent`)).includes('As of 4 Feb'), 'the balance has no day');
      expect((await page.run(`top_().querySelector('.deck-card').dataset.tone`)) === 'fast', 'the card is not red');
      await snap(page, 'bank-page-ended');
      await finished(page);
    });

    await check('a pocket is called a pocket', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      const bank = banks.find((one) => one.accounts.some((account) => account.kind === 'pocket'));
      const pocket = bank.accounts.find((account) => account.kind === 'pocket');
      await tap(page, `button[data-go="bank/${bank.id}"]`, '');
      await page.until(`!!${row(pocket.name)}`, 'the bank');
      expect((await says(page, pocket.name)).includes('Pocket') && !(await says(page, pocket.name)).includes('Savings'), await says(page, pocket.name));
      expect(!(await page.run(`${row(pocket.name)}.querySelector('small').textContent.includes('account')`)), await says(page, pocket.name));
      await finished(page);
    });
  });
}
