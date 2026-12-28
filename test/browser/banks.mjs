// A bank’s page, connecting and disconnecting, and what is asked before an account is shared.

export default async function banks(helpers) {
  await reconnecting(helpers);
  await banksInSettings(helpers);
  await sharingAndCounting(helpers);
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

  await withState('usual', '', async (dev) => {
    await check('settings a bank’s page heads its accounts and says which only you see', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      await tap(page, 'button.row', banks[0].name);
      await page.until(`heading_() === ${quoted(banks[0].name)} && !!top_().querySelector('input[name=account]:checked')`, 'the bank');
      expect((await screenText(page)).includes('Shared by everyone'), 'the list has no heading');
      const hint = (on) => page.run(`top_().querySelector('input[name=account]${on ? ':checked' : ''}').closest('label').querySelector('.hint').textContent`);
      expect(!(await hint(true)).includes('Only you'), `a ticked account says ${await hint(true)}`);
      await page.run(`window.first_ = top_().querySelector('input[name=account]:checked'), first_.click()`);
      const said = () => page.run(`first_.closest('label').querySelector('.hint').textContent`);
      await page.until(`/Only you/.test(first_.closest('label').querySelector('.hint').textContent)`, 'an unticked account saying so');
      await page.run(`first_.click()`);
      expect(!(await said()).includes('Only you'), `ticked again it says ${await said()}`);
      expect(/Until \d+ \w+/.test(await screenText(page)), 'access has no end date');
      await snap(page, 'bank-page');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a bank’s page says nothing of who sees an account until that is known', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      // The accounts are never read.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/api/accounts') && (options?.method || 'GET') === 'GET' ? Promise.reject(new TypeError('gone')) : send(url, options));
      })()`);
      await tap(page, 'button.row', banks[0].name);
      await page.until(`!!top_().querySelector('input[name=account]:checked')`, 'the bank');
      await page.run(`top_().querySelector('input[name=account]:checked').click()`);
      expect(!/Only you/.test(await screenText(page)), `the page reads ${await screenText(page)}`);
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
  const tick = (page, name) => page.run(`byText_('label.way', ${quoted(name)}, top_()).click()`);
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
      await tick(page, 'Budget');
      await tap(page, 'button.save', 'Save', 'document');
      await asked(page, 'Share Budget with everyone?');
      await snap(page, 'bank-page-ask');
      await tap(page, 'button', 'Keep it private', 'document');
      expect((await counting(page)) === before, 'an account was shared without a yes');
      await tap(page, 'button.save', 'Save');
      await asked(page, 'Share Budget with everyone?');
      await tap(page, 'button.btn.danger', 'Share and save', 'document');
      await page.until(`heading_() === 'Settings'`, 'the save');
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
      await until(page, 'whose it is', '/Pocket money[^\\n]*\\s+Sam’s account\\. It can count once everyone sees it\\./');
      const ticks = () => page.run(`byText_('label.way', 'Pocket money', top_()).querySelector('input').disabled`);
      expect(await ticks(), 'a member’s private account can be ticked');
      expect(!/Sam’s account[\s\S]*(ending|€|\$)/.test(await text(page)), 'more than the name of a member’s account shows');
      await snap(page, 'bank-page-member');
      await tap(page, 'button.quiet', 'Disconnect Sample Bank');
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
      const other = await open(dev.address, phone);
      const [status, said] = await ask(other, 'PUT', '/api/accounts', { accounts: [main, budget], confirm: [budget], was: [main] });
      expect(status < 300, `counting answered ${status}: ${said}`);
      await finished(other);

      // The page still has Budget as one that does not count.
      await tick(page, 'Main account');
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
      await tap(page, 'button.save', 'Save', 'document');
      await page.until(`document.body.innerText.includes('This had changed since, so look at it again')`, 'the refusal');
      const box = (name) => `byText_('label.way', ${quoted(name)}, top_()).querySelector('input')`;
      await page.until(`${box('Budget')}.checked && ${box('Main account')}.checked`, 'the page read again');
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
      const box = (name) => `byText_('label.way', ${quoted(name)}, top_()).querySelector('input')`;
      const asks = (bank) => page.until(
        `document.querySelector('.ask')?.innerText.includes(${quoted(`${bank} may not give older entries again.`)})`,
        'the question',
      );
      const keep = async (bank) => {
        await tap(page, 'button.quiet', `Disconnect ${bank}`);
        await asks(bank);
        await tap(page, 'button', 'Keep it', 'document');
        await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
        await page.until(`document.activeElement?.textContent === ${quoted(`Disconnect ${bank}`)}`, 'the focus back');
      };

      await bankPage(page, 'Example Bank');
      await tick(page, 'Main account');
      const other = await open(dev.address, phone);
      const [status, said] = await ask(other, 'PUT', `${path}/owner`, { person: sam });
      expect(status < 300, `giving it away answered ${status}: ${said}`);
      await finished(other);
      await keep('Example Bank');
      await until(page, 'whose it is now', '/Sam’s account\\./');
      expect(!(await page.run(`${box('Main account')}.checked`)), 'what was unticked and not saved is lost');
      expect(!(await page.run(`top_().querySelector('button.save').disabled`)), 'the change cannot be saved');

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
      const theirs = await open(dev.address, phone);
      await bankPage(theirs, 'Sample Bank');
      await theirs.until(`!${box('Pocket money')}.disabled`, 'the box of another’s');
      await tick(theirs, 'Pocket money');
      await tap(theirs, 'button.quiet', 'Disconnect Sample Bank');
      await theirs.until(`!!document.querySelector('.ask')`, 'the question');
      await tap(theirs, 'button', 'Keep it', 'document');
      await theirs.until(`!${box('Pocket money')}.disabled && ${box('Pocket money')}.checked`, 'the tick still there');
      await finished(page);
      await finished(theirs);
    });
  });
}
