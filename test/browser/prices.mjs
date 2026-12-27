// The key for share prices, and what Settings and setup say before something is shared, lost or removed.
export default async function prices(helpers) {
  const { withState, everyLook, check, open, finished, phone, fits, expect, tap, type, snap, quoted, inSettings, asJson, ask } = helpers;

  const text = (page) => page.run(`top_().innerText`);
  const until = (page, what, pattern) => page.until(`${pattern}.test(top_().innerText)`, what);
  const counting = async (page) =>
    (await asJson(page, '/api/settings')).banks
      .flatMap((bank) => bank.accounts)
      .filter((account) => account.counts)
      .map((account) => account.name)
      .sort()
      .join(', ');

  async function keyPage(page) {
    await inSettings(page);
    await tap(page, 'button.row', 'Alpha Vantage');
    await page.until(`heading_() === 'Share prices' && !!top_().querySelector('#price-key')`, 'the page of the key');
  }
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

  await everyLook('prices a working key, the row in Settings and the bank page', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await inSettings(page);
    await until(page, 'the row for share prices', '/Share prices\\s+Alpha Vantage\\s+Working/i');
    await keyPage(page);
    await until(page, 'the state of the key', '/Working\\s+Prices were last looked up on \\w+day \\d+ February/');
    expect(!/lookups|of 25/.test(await text(page)), 'the page says how many lookups were used');
    const field = await page.run(`(({ value, type, autocomplete }) => [value, type, autocomplete])(top_().querySelector('#price-key'))`);
    expect(field.join() === ',password,new-password', `the key’s field is ${field}`);
    expect(await page.run(`top_().querySelector('button.btn.main').disabled`), 'an empty field can be saved');
    await fits(page);
    await snap(page, 'price-key-working');
    await tap(page, 'button.backto', 'Settings');
    await page.until(`heading_() === 'Settings'`, 'Settings again');
    await tap(page, 'button.row', 'Example Bank');
    await until(page, 'what ticking means', '/shared budget, and everyone in the household sees them/');
    await fits(page);
    await snap(page, 'bank-page');
    await finished(page);
  });

  await withState('several-no-key', '', async (dev) => {
    await check('prices a refused key is not saved, and one that works is, and is gone from the page', async () => {
      const page = await open(dev.address, phone);
      await keyPage(page);
      await until(page, 'what no key means', '/Your key[\\s\\S]*everybody types their prices by hand/');
      expect(!/Working|Remove the key/.test(await text(page)), 'a key shows where there is none');
      await snap(page, 'price-key-none');
      await type(page, '#price-key', 'another');
      await tap(page, 'button.btn.main', 'Save and try it');
      await until(page, 'the refusal', '/refused that key, so it wasn’t saved/');
      expect((await asJson(page, '/api/price-key')).state === 'none', 'a refused key was kept');
      await snap(page, 'price-key-refused');
      await type(page, '#price-key', 'example');
      await tap(page, 'button.btn.main', 'Save and try it');
      await until(page, 'the key at work', '/Working[\\s\\S]*Change the key[\\s\\S]*never shown again/');
      expect((await page.run(`top_().querySelector('#price-key').value`)) === '', 'the saved key stays on the page');
      await tap(page, 'button.backto', 'Settings');
      await until(page, 'the row following', '/Alpha Vantage\\s+Working/');
      await tap(page, 'button.row', 'Alpha Vantage');

      await tap(page, 'button.quiet', 'Remove the key');
      await tap(page, 'button.btn.danger', 'Remove the key', 'document');
      await until(page, 'no key again', '/Your key/');
      expect((await asJson(page, '/api/price-key')).state === 'none', 'the key is still there');
      await finished(page, ['409 (Conflict)']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('prices each state of a kept key has its own words', async () => {
      const said = new Set();
      for (const state of ['refused', 'untried', 'used-up']) {
        const page = await open(dev.address, phone, false, stub('/api/price-key', `(a) => ({ ...a, state: '${state}' })`));
        await keyPage(page);
        await page.until(`!top_().querySelector('.pk-state').hidden`, state);
        said.add(await page.run(`top_().querySelector('.pk-state').innerText`));
        await snap(page, `price-key-${state}`);
        await finished(page);
      }
      expect(said.size === 3 && ![...said].some((words) => /Working/.test(words)), `the states read ${[...said].join(' | ')}`);
    });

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

  await withState('several-accounts', '', async (dev) => {
    await check('prices removing a person takes what was theirs alone and gives their accounts back', async () => {
      const sam = async (path, method = 'GET', body) => {
        const answer = await fetch(dev.site + path, {
          method,
          headers: { Cookie: 'dev-as=sam@example.com', 'Content-Type': 'application/json' },
          body: body && JSON.stringify(body),
        });
        const said = await answer.text();
        expect(answer.ok, `${method} ${path} answered ${answer.status}: ${said}`);
        return said && JSON.parse(said);
      };
      const page = await open(dev.address, phone);
      const before = await asJson(page, '/api/accounts');
      const dollars = before.accounts.find((a) => a.name === 'Dollar savings').id;
      const { people } = await asJson(page, `/api/accounts/${encodeURIComponent(dollars)}`);
      const alexID = people.find((one) => one.name === 'Alex').id;
      const own = (await sam('/api/accounts')).accounts.find((a) => a.name === 'Pocket money').id;
      const entries = `/api/accounts/${encodeURIComponent(own)}/entries`;
      const noted = (await sam(entries)).entries[0].id;
      await sam(`/api/purchases/${encodeURIComponent(noted)}/note`, 'PUT', { note: 'Only for me' });
      const thing = await sam('/api/assets', 'POST', { kind: 'cash', name: 'Coin jar', currency: 'EUR', amount: 1500 });
      await sam(`/api/assets/${encodeURIComponent(thing.id)}/viewers`, 'PUT', { people: [alexID], was: [] });
      await sam('/api/plan/viewers', 'PUT', { people: [alexID], was: [] });
      expect((await asJson(page, '/api/accounts')).assets.some((a) => a.name === 'Coin jar'), 'the thing is not shared');

      await inSettings(page);
      await tap(page, 'button[data-go^="person/"]', 'Sam');
      await tap(page, 'button.quiet', 'Remove Sam');
      await page.until(`/back to you, without (its|their) notes, receipts and categories/.test(document.querySelector('#sheet:not([hidden]) .losses')?.innerText)`, 'what is told');
      await tap(page, 'button', 'Remove Sam', 'document');
      await page.until(`heading_() === 'Settings' && !byText_('button[data-go^="person/"]', 'Sam', top_())`, 'Sam to be gone');

      const after = await asJson(page, '/api/accounts');
      expect(!after.assets.some((a) => a.name === 'Coin jar'), 'the thing they kept by hand is left');
      const back = after.accounts.find((a) => a.id === own);
      expect(back?.mine && !back.counts && !back.viewers?.length, `their account came back as ${quoted(back)}`);
      const left = (await asJson(page, entries)).entries.find((e) => e.id === noted);
      expect(left && !left.note, `its transaction holds ${quoted(left)}`);
      expect(!after.accounts.find((a) => a.id === dollars).viewers?.length, 'they are still ticked on an account');
      await finished(page, ['404']);
    });
  });
}
