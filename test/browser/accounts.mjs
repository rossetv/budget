// The Accounts page, one account and who sees it.
export default async function accounts({
  withState, everyLook, check, open, finished, expect, tap, snap, fits, asJson, failRequests, toastText,
  quoted, backWord, inProfile, fromMenu, ask, printsMissing, zeroMoney, sheetOpen, phone, browser, type, pressKey,
}) {
  const groups = (page) =>
    page.run(`[...top_().querySelectorAll('.acc-list .day h3')].map((h) => h.textContent)`);
  const rows = (page) =>
    page.run(`[...top_().querySelectorAll('.acc-list button.sw-line')].map((r) => r.innerText.replace(/\\s+/g, ' ').trim())`);
  const text = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const list = (page) => page.until(`!!top_().querySelector('.acc-list button.sw-line')`, 'the accounts');
  const cardsLine = `top_().querySelector('[data-go="cards/"]')`;
  const picked = (page) => page.run(`top_().querySelector('.coin :checked').value`);
  async function openProfile(page) {
    await inProfile(page);
    await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.coin')`, 'the profile');
    await page.settled();
  }
  async function openAccounts(page) {
    await fromMenu(page, 'Accounts', 'Accounts');
    await list(page);
    await page.settled();
  }
  const row = (name) => `[...top_().querySelectorAll('button.sw-line')].find((r) => r.querySelector('.t b').textContent === ${quoted(name)})`;
  // Who else sees a row, as it is said to one who cannot see its faces or its lock.
  const seen = (page, name) => page.run(`${row(name)}.querySelector('.dk-sees')?.getAttribute('aria-label') ?? ''`);
  async function openAccount(page, name) {
    await page.run(`${row(name)}.click()`);
    await page.until(`heading_() === ${quoted(name)} && !!top_().querySelector('.deck-fig p')`, name);
    await page.settled();
  }
  async function openSees(page) {
    // Focused first, as a key or a mouse leaves it, so that the way back has somewhere to return to.
    await page.until(`!!top_().querySelector('[data-go="sees/"]')`, 'the row');
    await page.run(`(() => { const row = top_().querySelector('[data-go="sees/"]'); row.focus(); row.click(); })()`);
    await page.until(`heading_() === 'Who sees this account'`, 'Who sees');
    await page.settled();
  }
  const box = (name) => `[...top_().querySelectorAll('label.way')].find((l) => l.textContent.includes(${quoted(name)})).querySelector('input')`;
  // What a person's line says under their name.
  const says = (name) => `${box(name)}.closest('label').querySelector('.hint').textContent`;
  async function openWhose(page) {
    await tap(page, 'button.row', 'Whose account it is');
    await page.until(`heading_() === 'Whose account it is'`, 'the people');
    await page.settled();
  }
  // Saves of what the address names wait in held_ until let go.
  const holdSaves = (page, part) =>
    page.run(`(() => { const send = window.fetch; window.held_ = [];
      window.fetch = (url, options) => options?.method === 'PUT' && String(url).endsWith(${quoted(part)}) ? new Promise((go) => held_.push(go)).then(() => send(url, options)) : send(url, options); })()`);
  const ticked = (page, name) => page.run(`${box(name)}.checked`);
  const tick = (page, name) => page.run(`${box(name)}.click()`);
  const counting = (page) => page.run(`top_().querySelector('input.switch').checked`);
  const flip = (page) => page.run(`top_().querySelector('input.switch').click()`);
  const idOf = async (page, name) => (await asJson(page, '/api/accounts')).accounts.find((a) => a.name === name).id;
  const server = async (page, id) => (await asJson(page, `/api/accounts/${encodeURIComponent(id)}`));
  const question = (page) => page.run(`document.getElementById('sheet-title')?.textContent || ''`);
  const answer = (page, word) => page.run(`byText_('#sheet button', ${quoted(word)}, document).click()`);
  const back = (page) => page.run(`top_().querySelector('button.backto').click()`);

  await everyLook('accounts show everything a person may see, by what it is, with who else sees it', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openAccounts(page);
    const heads = await groups(page);
    expect(heads.join('|') === 'Everyday|Savings|Investments|Owed', `the groups read ${heads.join('|')}`);
    const all = await rows(page);
    expect(all.some((r) => /^Main account.*Budget, .*€342\.80$/.test(r)), `the Main account reads ${all[0]}`);
    expect(!all.some((r) => /^Budget .*Budget, /.test(r)), 'a private account is tagged as counting');
    expect(await seen(page, 'Main account') === 'Sam and Jamie see it', `the Main account is seen: ${await seen(page, 'Main account')}`);
    expect(await seen(page, 'Budget') === 'Only you see it', `the private account is seen: ${await seen(page, 'Budget')}`);
    const shown = await text(page);
    for (const words of ['Net worth', 'Add something you own', 'Owed not known']) {
      expect(shown.includes(words), `the page lacks “${words}”: ${shown.slice(0, 500)}`);
    }
    expect(!/Only you see this total|Not in the total|At your banks|Kept by hand/.test(shown), 'the card explains its total');
    expect(!printsMissing.test(shown), 'the page prints a missing value');
    await fits(page);
    await snap(page, 'accounts-usual');

    await openAccount(page, 'Budget');
    const account = await text(page);
    for (const words of ['Balance', 'Example Bank, pocket', 'Doesn’t count in the shared budget.', 'Who sees this account', 'Only you', 'Saturday 6 February', 'Whose account it is', 'Between your accounts', 'Rent, in your plan']) {
      expect(account.includes(words), `the account lacks “${words}”: ${account.slice(0, 500)}`);
    }
    expect(await backWord(page) === 'Accounts', `back reads ${await backWord(page)}`);
    await fits(page);
    await snap(page, 'accounts-bank-row');
    await openSees(page);
    expect(await backWord(page) === 'Budget', `back reads ${await backWord(page)}`);
    for (const name of ['Sam', 'Jamie']) expect(await page.run(says(name)) === 'Can’t tell it exists', `${name} reads ${await page.run(says(name))}`);
    expect(await page.run(`top_().querySelector('input.switch').disabled`), 'a private account can be made to count');
    await fits(page);
    await snap(page, 'sees-private');
    await back(page);
    await page.until(`heading_() === 'Budget'`, 'the account');
    await back(page);
    await page.until(`heading_() === 'Accounts'`, 'Accounts');
    await openAccount(page, 'Main account');
    await openSees(page);
    expect(await ticked(page, 'Sam') && await counting(page), 'the counting account is not shown as shared and counting');
    await snap(page, 'sees-shared');
    await finished(page);
  });

  await everyLook('accounts give a member only what is shared with them or theirs', 'several-accounts', 'sam', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openAccounts(page);
    const shown = await text(page);
    for (const private_ of ['Current account', 'Savings Sample', 'Example Bond Fund']) {
      expect(!shown.includes(private_), `Sam sees “${private_}”: ${shown}`);
    }
    expect(await seen(page, 'Dollar savings') === 'Alex shares it', `what Alex shares says ${await seen(page, 'Dollar savings')}`);
    await fits(page);
    await snap(page, 'member-accounts');
    await openAccount(page, 'Main account');
    // In the middle, unless the way back leaves no room for that beside the icon and the name.
    expect(await page.run(`(() => {
      const [lead, title, way] = ['.lead', '.lead h1', 'button.backto'].map((one) => top_().querySelector(one).getBoundingClientRect());
      const room = (lead.width - title.width) / 2 > way.right - lead.left + 10;
      return title.left >= way.right && title.right <= lead.right && (!room || Math.abs(title.left + title.right - lead.left - lead.right) < 4);
    })()`), 'the title is off the middle');
    const main = await text(page);
    expect(main.includes('Alex’s account') && main.includes('Everyone sees it') && !main.includes('Who sees this account') && !main.includes('Whose account'), `Sam's page of Alex's account reads ${main.slice(0, 300)}`);
    await finished(page);
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts a tick shares an account and unticking takes it away again', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const id = await idOf(page, 'Budget');
      await openAccount(page, 'Budget');
      await openSees(page);
      await tick(page, 'Sam');
      await page.until(`${says('Sam')} === 'Sees everything in it'`, 'Sam ticked');
      expect((await server(page, id)).viewers.length === 1, 'the server has no viewer');
      await back(page);
      await page.until(`heading_() === 'Budget' && top_().innerText.includes('You and Sam')`, 'the account says who sees it');
      await page.until(`document.activeElement?.dataset.go === 'sees/'`, 'the focus back on Who sees');
      await openSees(page);
      await tick(page, 'Sam');
      await page.until(`${says('Sam')} === 'Can’t tell it exists'`, 'Sam unticked');
      expect(!(await server(page, id)).viewers.length, 'the viewer stayed');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a refused tick goes back and says why', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      await failRequests(page, 'PUT', '/viewers');
      await tick(page, 'Sam');
      await page.until(`document.getElementById('toast').textContent.startsWith('Not saved.')`, 'the reason');
      expect(!(await ticked(page, 'Sam')), 'the tick stayed');
      expect(!(await toastText(page)).includes('null'), 'the reason prints a missing value');
      await finished(page, ['500']);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts taking one out of the shared budget is asked about first', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const id = await idOf(page, 'Main account');
      await openAccount(page, 'Main account');
      await openSees(page);
      await flip(page);
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect(await question(page) === 'Take it out of the shared budget?', await question(page));
      await answer(page, 'Keep it counting');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect(await counting(page) && (await server(page, id)).counts, 'saying no took it out');
      await tick(page, 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect(await ticked(page, 'Sam'), 'the tick moved before the question was answered');
      // The last one that counts stays.
      await answer(page, 'Take it out');
      await page.until(`document.querySelector('#sheet .wrong').textContent.includes('only account that counts')`, 'why it stays');
      expect((await server(page, id)).counts, 'the last counting account was taken out');
      await answer(page, 'Keep it counting');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      const other = await idOf(page, 'Budget');
      const everyone = (await server(page, other)).people.filter((one) => !one.admin).map((one) => one.id);
      const [status] = await ask(page, 'PUT', `/api/accounts/${encodeURIComponent(other)}/viewers`, { people: everyone, was: [], counted: false, counts: true, agreed: true });
      expect(status < 300, `counting the second account answered ${status}`);
      await tick(page, 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await answer(page, 'Take it out');
      await page.until(`!${box('Sam')}.checked && !top_().querySelector('input.switch').checked`, 'taken out');
      const after = await server(page, id);
      expect(!after.counts && after.viewers.join() === String(everyone[1]), `the server says ${JSON.stringify(after)}`);
      // Back in once everyone is ticked again.
      await tick(page, 'Sam');
      await page.until(`!top_().querySelector('input.switch').disabled`, 'the switch free');
      await flip(page);
      await page.until(`top_().querySelector('input.switch').checked`, 'counting');
      expect((await server(page, id)).counts, 'the server does not count it');
      await finished(page, ['409']);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts giving one to someone else asks first and leaves the list', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const asked = () => page.run(`document.querySelector('#sheet .ask').textContent`);
      const one = 'Its notes and receipts go too, and only Sam can give it back.';
      await openAccount(page, 'Main account');
      await tap(page, 'button.row', 'Whose account it is');
      await page.until(`heading_() === 'Whose account it is'`, 'the people');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect((await asked()) === one, await asked());
      await answer(page, 'Keep it mine');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      await back(page);
      await page.until(`heading_() === 'Main account'`, 'the account');
      await back(page);
      await list(page);
      await page.settled();
      await openAccount(page, 'Current account');
      await tap(page, 'button.row', 'Whose account it is');
      await page.until(`heading_() === 'Whose account it is'`, 'the people');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect(await question(page) === 'Give Current account to Sam?', await question(page));
      expect(await sheetOpen(page), 'no question');
      expect((await asked()) === one, await asked());
      await answer(page, 'Give it to Sam');
      await page.until(`heading_() === 'Accounts' && !top_().innerText.includes('Current account')`, 'the list without it');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts the card ages its figure, flags an old rate and counts past three names', async () => {
      const page = await open(dev.address, phone);
      // The home page's figures set the clock the age is counted on, so they are in before it is moved.
      await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the home page');
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (!String(url).endsWith('/api/accounts')) return answer;
          const data = await answer.json();
          data.accounts[0].rate_day = '2027-01-04';
          data.left_out = ['One', 'Two', 'Three', 'Four'].map((name) => ({ id: name, name, why: 'gone' }));
          return new Response(JSON.stringify(data), { status: answer.status, headers: answer.headers });
        };
        // Five hours go by before the page is opened.
        window.hours = 5;
        const now = Date.now;
        Date.now = () => now() + window.hours * 3600 * 1000;
      })()`);
      await openAccounts(page);
      const shown = await text(page);
      for (const words of ['Updated 5 hours ago', 'No longer given by the bank: One, Two and 2 more.', 'Old rate']) {
        expect(shown.includes(words), `the page lacks “${words}”: ${shown.slice(0, 500)}`);
      }
      // Three more go by with it left open: the words move on and nothing else is drawn again.
      await page.run(`(() => {
        window.kept = top_().querySelector('.acc-list button.sw-line');
        window.kept.focus();
        window.hours = 8;
      })()`);
      await page.until(`top_().innerText.includes('Updated 8 hours ago')`, 'the age to move on');
      expect(await page.run(`document.activeElement === window.kept`), 'the row lost its focus');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts say that the page did not load and try again', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`(() => {
        const send = window.fetch;
        let failed = false;
        window.fetch = (url, options) =>
          !failed && String(url).endsWith('/api/accounts') ? ((failed = true), Promise.reject(new TypeError('gone'))) : send(url, options);
      })()`);
      await fromMenu(page, 'Accounts', 'Accounts');
      await tap(page, '.none button', 'Try again');
      await list(page);
      await finished(page);
    }),
  );

  // ---- the currency picked on one's own profile, and the cards from the foot of Accounts

  await everyLook('accounts are in the menu, and follow the currency picked on the profile', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openAccounts(page);
    expect(await backWord(page) === 'Budget', `Accounts leads back to ${await backWord(page)}`);
    await back(page);
    await page.until(`!document.querySelector('#app > .screen.over')`, 'home');
    for (const [code, sign] of [['KZT', '₸'], ['USD', '$'], ['EUR', '€']]) {
      await openProfile(page);
      await tap(page, 'label.coin', code);
      await page.settled();
      expect((await asJson(page, '/api/accounts')).currency.code === code, `${code} was not saved`);
      await fits(page);
      await back(page);
      await openAccounts(page);
      const card = await page.run(`top_().querySelector('.deck-card').innerText`);
      expect(card.includes(sign) && (code === 'EUR' || !card.includes('€')), `in ${code} the card reads ${card}`);
      await fits(page);
      const credit = (await rows(page)).find((r) => r.startsWith('Credit card'));
      // No amount beside it: a zero would read as nothing owed.
      expect(credit.includes('Owed not known') && !/[₸$€]/.test(credit), `in ${code} the credit card reads ${credit}`);
      if (code === 'KZT') await snap(page, 'accounts-tenge');
      const figures = () => page.run(`[...top_().querySelectorAll('.deck-fig :is(.fig, .what)')].map((e) => e.textContent).join(' ')`);
      await openAccount(page, 'Credit card');
      expect((await figures()) === '', `in ${code} the card's page reads ${await figures()}`);
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      // The person's own currency large, the bank's under it only where it is another.
      const euros = (await asJson(page, '/api/accounts')).accounts.find((a) => a.currency === 'EUR' && a.kind === 'current');
      await openAccount(page, euros.name);
      const amounts = await figures();
      expect(code === 'EUR' ? /^€[\d,.]+$/.test(amounts) : amounts.startsWith(sign) && / €[\d,.]+$/.test(amounts), `in ${code} the account's card reads ${amounts}`);
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      await back(page);
      await page.until(`!document.querySelector('#app > .screen.over')`, 'home');
    }
    await finished(page);
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts and home end in the last of a few quick picks', async () => {
      const page = await open(dev.address, phone);
      await openProfile(page);
      await page.run(`['KZT', 'GBP', 'USD'].forEach((code) => top_().querySelector('input[value=' + code + ']').click())`);
      await page.until(`/^(US)?\\$/.test(document.querySelector('.big').getAttribute('aria-label'))`, 'the balance in dollars');
      await page.settled();
      expect(await picked(page) === 'USD', 'another currency is ticked');
      await finished(page);
    });

    await check('accounts keep the currency there was when a pick is not saved', async () => {
      const page = await open(dev.address, phone);
      await openProfile(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = (url, options) =>
          options?.method === 'PATCH' ? Promise.reject(new TypeError('gone')) : send(url, options);
      })()`);
      const was = await picked(page);
      await tap(page, 'label.coin', 'KZT');
      await page.until(`top_().querySelector('.coin :checked').value === ${quoted(was)}`, 'the pick to be put back');
      await finished(page);
    });

    await check('accounts keep a name being typed when the currency changes, and save it', async () => {
      const page = await open(dev.address, phone);
      await openProfile(page);
      await page.run(`top_().querySelector('[aria-label="Change your name"]').click()`);
      await type(page, 'input.titleedit', 'Alexandra');
      await tap(page, 'label.coin', 'GBP');
      await page.until(`top_().innerText.includes('Alexandra') && top_().querySelector('.coin :checked').value === 'GBP'`, 'both');
      await page.settled();
      expect((await asJson(page, '/api/profile')).person.name === 'Alexandra', 'the name typed is gone');
      await finished(page);
    });

    await check('accounts end in the line of one’s cards, which follows what is ticked', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const line = () => page.run(`${cardsLine}.innerText.replace(/\\s+/g, ' ')`);
      await page.until(`/Ending|No cards/.test(${cardsLine}.innerText)`, 'the line of cards');
      const before = await line();
      await page.run(`${cardsLine}.click()`);
      await page.until(`heading_() === 'Your cards' && !!top_().querySelector('label.way input:not(:checked)')`, 'the cards');
      expect((await backWord(page)) === 'Accounts', `the cards lead back to ${await backWord(page)}`);
      await page.run(`top_().querySelector('label.way input:not(:checked)').click()`);
      await page.until(`!!document.querySelector('#sheet:not([hidden]) h2')`, 'the question');
      await tap(page, '#sheet button', 'Move it', 'document');
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      await page.until(`${cardsLine}.innerText.replace(/\\s+/g, ' ') !== ${quoted(before)}`, 'the line to change');
      await finished(page);
    });
  });

  await withState('several-accounts', 'sam', (dev) =>
    check('accounts of a member end in the line of their cards', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.until(`/Ending 2222/.test(${cardsLine}.innerText)`, 'the line of cards');
      await finished(page);
    }),
  );

  // ---- what crosses screens, between two people

  // What the server answers a person, asked from here so that the browser's own sign-in is left alone.
  async function as(dev, who, path, method = 'GET', body) {
    const answer = await fetch(dev.site + path, {
      method,
      headers: { Cookie: `dev-as=${who}@example.com`, 'Content-Type': 'application/json' },
      body: body && JSON.stringify(body),
    });
    return [answer.status, await answer.text()];
  }
  const readAs = async (dev, who, path) => JSON.parse((await as(dev, who, path))[1]);
  const did = async (dev, who, path, method, body) => {
    const [status, said] = await as(dev, who, path, method, body);
    expect(status < 300, `${method} ${path} answered ${status}: ${said}`);
  };
  const account = async (dev, name) => {
    const { id } = (await readAs(dev, 'alex', '/api/accounts')).accounts.find((a) => a.name === name);
    const one = await readAs(dev, 'alex', `/api/accounts/${encodeURIComponent(id)}`);
    const person = (who) => one.people.find((p) => p.name === who).id;
    return { path: `/api/accounts/${encodeURIComponent(id)}`, sam: person('Sam'), jamie: person('Jamie'), alex: person('Alex') };
  };
  // The cookie outlives the page and every program on this address, so it is taken away whatever happens.
  const cookie = (dev) => ({ name: 'dev-as', url: dev.site });
  const openSam = (dev) =>
    open(dev.address, phone, false, (p) => p.send('Network.setCookie', { ...cookie(dev), value: 'sam@example.com' }));
  async function signOut(dev) {
    const page = await browser.newPage({ ...phone });
    await page.send('Network.deleteCookies', cookie(dev));
    await page.close();
  }
  async function searched(page, words) {
    await page.run(`document.querySelector('button.lookup').click()`);
    await page.until(`heading_() === 'Search'`, 'Search');
    await type(page, '#search-q', words);
    await page.until(`top_().querySelector('.srch-line span').textContent.includes('transaction')`, 'what was found');
    await page.settled();
    return page.run(`[...top_().querySelectorAll('.srch-list button.buy')].map((row) => row.textContent)`);
  }

  await withState('several-accounts', '', async (dev) => {
    await check('accounts what is shared with someone is gone for them the moment it is unshared', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam], was: [], counted: false, counts: false });
      const entry = (await readAs(dev, 'sam', `${budget.path}/entries`)).entries[0].id;
      try {
        const finding = await openSam(dev);
        await finding.settled();
        const found = await searched(finding, 'Example Lettings');
        expect(found.length && found.every((row) => row.includes('Budget')), `Sam finds ${quoted(found)}`);
        await finished(finding);

        const page = await openSam(dev);
        await openAccounts(page);
        await openAccount(page, 'Budget');
        expect((await text(page)).includes('Alex’s account'), `Sam reads ${await text(page)}`);

        await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [], was: [budget.sam], counted: false, counts: false });
        const made = '/api/accounts/made-up';
        for (const [path, unknown, method, body] of [
          [budget.path, made],
          [`${budget.path}/entries`, `${made}/entries`],
          [`/api/purchases/${encodeURIComponent(entry)}/note`, '/api/purchases/made-up/note', 'PUT', { note: 'Mine' }],
        ]) {
          const [got, wanted] = [await as(dev, 'sam', path, method, body), await as(dev, 'sam', unknown, method, body)];
          expect(got[0] >= 400 && quoted(got) === quoted(wanted), `${path} answered ${quoted(got)}, not ${quoted(wanted)}`);
        }
        // Coming back to a page left open counts as opening it.
        await page.run(`document.dispatchEvent(new Event('visibilitychange'))`);
        await page.until(`top_().innerText.includes('no longer here')`, 'the open page to say that it is gone');
        const left = await text(page);
        expect(!left.includes('Budget'), `the page still names it: ${left}`);
        await finished(page, ['404']);

        const after = await openSam(dev);
        await after.settled();
        expect(!(await searched(after, 'Example Lettings')).length, 'search still finds it');
        await finished(after);
      } finally {
        await signOut(dev);
      }
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts one handed over to a member can be shared back by them', async () => {
      const current = await account(dev, 'Current account');
      await did(dev, 'alex', `${current.path}/owner`, 'PUT', { person: current.sam });
      expect((await as(dev, 'alex', current.path))[0] === 404, 'the admin still sees it');
      try {
        const theirs = await openSam(dev);
        await openAccounts(theirs);
        await openAccount(theirs, 'Current account');
        await openSees(theirs);
        await tick(theirs, 'Alex');
        await theirs.until(`${says('Alex')} === 'Sees everything in it'`, 'Alex ticked');
        await finished(theirs);
      } finally {
        await signOut(dev);
      }
      const page = await open(dev.address, phone);
      await openAccounts(page);
      expect(await seen(page, 'Current account') === 'Sam shares it', `it says ${await seen(page, 'Current account')}`);
      await openAccount(page, 'Current account');
      const shown = await text(page);
      expect(shown.includes('Sam’s account') && !shown.includes('Whose account') && !shown.includes('decides who sees'), `Alex reads ${shown}`);
      await finished(page);
    });
  });

  // Coming back to the app reads what is open again through this.
  const comeBack = (page) => page.run('budget.reread().then(() => {})');
  const focus = (page) => page.run('document.activeElement?.dataset.go');
  // Counts the answered looks at whether the open purchase is still there, and can cut the line for them.
  const watchLooks = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.looks = 0;
      window.fetch = async (url, options) => {
        if (!(String(url).startsWith('/api/purchases/') && options?.method === 'GET')) return send(url, options);
        try {
          if (window.offline) throw new TypeError('offline');
          return await send(url, options);
        } finally {
          window.looks++;
        }
      };
    })()`);

  await withState('several-accounts', '', async (dev) => {
    await check('accounts details left open close once their account is unshared, and stay until then', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam], was: [], counted: false, counts: false });
      try {
        const page = await openSam(dev);
        await openAccounts(page);
        await openAccount(page, 'Budget');
        await watchLooks(page);
        const entry = await page.run(`(() => { window.opened = top_().querySelector('button.buy'); opened.focus(); opened.click(); return opened.dataset.go; })()`);
        await page.until(`!!document.querySelector('#sheet .notefield')`, 'the details');
        await page.run(`document.querySelector('#sheet .notefield').value = 'Half typed'`);
        const typed = () => page.run(`document.querySelector('#sheet .notefield')?.value`);
        await comeBack(page);
        await page.until(`window.looks === 1 && !opened.isConnected`, 'a look, and the row drawn again');
        expect(await sheetOpen(page) && (await typed()) === 'Half typed', 'details still shared were closed or redrawn');
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the details closed');
        expect(await focus(page) === entry, `the focus is on ${await focus(page)}, not ${entry}`);

        await page.run(`top_().querySelector('button.buy').click()`);
        await page.until(`!!document.querySelector('#sheet .notefield')`, 'the details');
        await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [], was: [budget.sam], counted: false, counts: false });
        await page.run('window.offline = true');
        await comeBack(page);
        await page.until(`window.looks === 2`, 'a look that fails');
        expect(await sheetOpen(page) && !!(await typed()), 'details closed on a read that failed');
        await page.run('window.offline = false');
        await comeBack(page);
        await page.until(`document.getElementById('sheet').hidden`, 'the details gone');
        await page.until(`top_().innerText.includes('no longer here')`, 'the page gone');
        await finished(page, ['403', '404']);
      } finally {
        await signOut(dev);
      }
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts a change to a transaction no longer shared says so and takes it away', async () => {
      const dollars = await account(dev, 'Dollar savings');
      try {
        const page = await openSam(dev);
        await openAccounts(page);
        await openAccount(page, 'Dollar savings');
        await page.run(`top_().querySelector('button.buy').click()`);
        await page.until(`!!document.querySelector('#sheet .catbtn')`, 'the details');
        await page.run(`document.querySelector('#sheet .catbtn').click()`);
        await page.until(`!!document.querySelector('#sheet .catpick input')`, 'the categories');
        await did(dev, 'alex', `${dollars.path}/viewers`, 'PUT', { people: [], was: [dollars.sam], counted: false, counts: false });
        await page.run(`document.querySelector('#sheet .catpick input[name=cat]:not(:checked)').click()`);
        await page.until(`document.getElementById('toast').textContent.includes('isn’t shared with you any more')`, 'the reason');
        await page.until(`document.getElementById('sheet').hidden && top_().innerText.includes('no longer here')`, 'the transaction and its page gone');
        await back(page);
        await page.until(`heading_() === 'Accounts' && !top_().innerText.includes('Dollar savings')`, 'the list without it');
        await finished(page, ['403', '404']);
      } finally {
        await signOut(dev);
      }
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts the pages of an owner show what is true on coming back', async () => {
      const current = await account(dev, 'Current account');
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Current account');
      await openSees(page);
      await page.run(`${box('Sam')}.focus()`);
      await did(dev, 'alex', `${current.path}/viewers`, 'PUT', { people: [current.sam], was: [], counted: false, counts: false });
      await comeBack(page);
      await page.until(`${box('Sam')}.checked`, 'Sam ticked');
      expect(await page.run(`document.activeElement === ${box('Sam')}`), 'the focus left the tick');
      await back(page);
      await page.until(`heading_() === 'Current account'`, 'the account');
      await tap(page, 'button.row', 'Whose account it is');
      await page.until(`heading_() === 'Whose account it is'`, 'the people');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await did(dev, 'alex', `${current.path}/owner`, 'PUT', { person: current.sam });
      await comeBack(page);
      await page.until(`document.getElementById('sheet').hidden && top_().innerText.includes('no longer here')`, 'the page gone');
      const left = await page.run(`top_().innerText`);
      expect(!left.includes('Current account') && !left.includes('Sam'), `the page still reads ${left}`);
      await finished(page, ['404']);
    });
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts with nobody else in the household, no row says who sees it', async () => {
      const current = await account(dev, 'Current account');
      for (const id of [current.sam, current.jamie]) await did(dev, 'alex', `/api/people/${id}`, 'DELETE');
      const page = await open(dev.address, phone);
      await openAccounts(page);
      expect(await page.run(`!top_().querySelector('.acc-list .dk-sees')`), 'a row says who sees it');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts giving one to a person since removed reads the people again', async () => {
      const current = await account(dev, 'Current account');
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Current account');
      await tap(page, 'button.row', 'Whose account it is');
      await page.until(`heading_() === 'Whose account it is'`, 'the people');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await did(dev, 'alex', `/api/people/${current.sam}`, 'DELETE');
      await answer(page, 'Give it to Sam');
      await page.until(`document.getElementById('toast').textContent.startsWith('Not saved.')`, 'the reason');
      await page.until(
        `document.getElementById('sheet').hidden && !top_().innerText.includes('Sam') && top_().innerText.includes('Jamie')`,
        'the people there are now',
      );
      await finished(page, ['404']);
    }),
  );

  // Every read fails while cut_ is on, though saves still go through; failed_ holds the ones that did. While
  // hang_ is on the home page is never answered.
  const cutReads = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.cut_ = true;
      window.failed_ = [];
      window.fetch = (url, options) => {
        if (window.hang_ && String(url).startsWith('/api/period')) return new Promise(() => {});
        if (!cut_ || (options?.method || 'GET') !== 'GET') return send(url, options);
        failed_.push(String(url));
        return Promise.reject(new TypeError('gone'));
      };
    })()`);
  // Waits for the server to say of an account what is wanted, and gives what it said.
  const holds = async (dev, page, path, want, what) => {
    for (let n = 0; n < 50; n++) {
      const one = await readAs(dev, 'alex', path);
      if (want(one)) return one;
      await page.run('new Promise((done) => setTimeout(done, 100))');
    }
    throw new Error(`${what}: the server holds ${quoted(await readAs(dev, 'alex', path))}`);
  };

  await withState('several-accounts', '', async (dev) => {
    await check('accounts who sees opened again shows what was saved, though nothing could be read since', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam], was: [], counted: false, counts: false });
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      await cutReads(page);
      const again = async () => {
        await back(page);
        await page.until(`heading_() === 'Budget'`, 'the account');
        await openSees(page);
      };
      await tick(page, 'Sam');
      await page.until(`${says('Sam')} === 'Can’t tell it exists'`, 'Sam unticked');
      await back(page);
      await page.until(`heading_() === 'Budget' && top_().querySelector('[data-go="sees/"] .hint').textContent === 'Only you'`, 'the account says only you');
      await openSees(page);
      expect(!(await ticked(page, 'Sam')), 'Sam shows ticked again');
      await tick(page, 'Jamie');
      await holds(dev, page, budget.path, (one) => one.viewers.length === 1 && one.viewers[0] !== budget.sam, 'ticking Jamie alone');
      await page.until(`${says('Jamie')} === 'Sees everything in it'`, 'Jamie ticked');
      await tick(page, 'Sam');
      await page.until(`!top_().querySelector('input.switch').disabled`, 'the switch free');
      await flip(page);
      // The budget follows a transfer from it, so this is asked about.
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Count it in the shared budget?'`, 'the question');
      await answer(page, 'Count it');
      await holds(dev, page, budget.path, (one) => one.counts, 'making it count');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      await again();
      expect(await counting(page), 'the switch shows off for an account that counts');
      await finished(page, ['409']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts an account that does not load keeps the balance the list had shown', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await cutReads(page);
      await page.run(`${row('Budget')}.click()`);
      await page.until(`heading_() === 'Budget' && top_().innerText.includes('Try again')`, 'the account that did not load');
      const card = await page.run(`top_().querySelector('.deck-in').innerText.replace(/\\s+/g, ' ')`);
      expect(/Balance.*€\d/.test(card), `the card reads ${card}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts a tick on a page that is out of date shares with nobody taken off since', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam], was: [], counted: false, counts: false });
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      await cutReads(page);
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [], was: [budget.sam], counted: false, counts: false });
      await comeBack(page);
      await page.until(`failed_.filter((url) => url === ${quoted(budget.path)}).length === 2`, 'the reads that fail');
      await page.run('cut_ = false; hang_ = true');
      await page.run(`${box('Jamie')}.focus()`);
      await tick(page, 'Jamie');
      await page.until(`!${box('Sam')}.checked`, 'Sam to be shown as taken off');
      const { viewers } = await readAs(dev, 'alex', budget.path);
      expect(!viewers.length && !(await ticked(page, 'Jamie')), `the server holds ${quoted(viewers)}`);
      expect((await toastText(page)).includes('had changed since'), await toastText(page));
      expect(await page.run(`document.activeElement === ${box('Jamie')}`), 'the focus left the tick');
      await back(page);
      await page.until(`heading_() === 'Budget' && top_().querySelector('[data-go="sees/"] .hint').textContent === 'Only you'`, 'the account to say only you');
      await openSees(page);
      await tick(page, 'Jamie');
      const after = await holds(dev, page, budget.path, (one) => one.viewers.length, 'ticking Jamie again');
      expect(quoted(after.viewers) === quoted([budget.jamie]), `the server holds ${quoted(after.viewers)}`);
      await finished(page, ['409']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts a tick after somebody ticked has left the household shows who is there now', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam], was: [], counted: false, counts: false });
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      await did(dev, 'alex', `/api/people/${budget.sam}`, 'DELETE');
      await page.run(`${box('Jamie')}.focus()`);
      await tick(page, 'Jamie');
      await page.until(`![...top_().querySelectorAll('label.way')].some((row) => row.textContent.includes('Sam'))`, 'Sam gone from the page');
      expect(await page.run(`document.activeElement === ${box('Jamie')}`), 'the focus left the tick');
      await tick(page, 'Jamie');
      const { viewers } = await holds(dev, page, budget.path, (one) => one.viewers.length, 'ticking Jamie');
      expect(quoted(viewers) === quoted([budget.jamie]), `the server holds ${quoted(viewers)}`);
      await finished(page, ['404']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('accounts quick ticks each start from what the one before them saved', async () => {
      const budget = await account(dev, 'Budget');
      await did(dev, 'alex', `${budget.path}/viewers`, 'PUT', { people: [budget.sam, budget.jamie], was: [], counted: false, counts: false });
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      // Reads of the account wait in held_ until let go, and so does a save while saves_ is on.
      await page.run(`(() => {
        const send = window.fetch;
        window.held_ = [];
        window.read_ = 0;
        window.saves_ = false;
        window.fetch = async (url, options) => {
          const saving = options?.method === 'PUT';
          if (saving ? saves_ : String(url) === ${quoted(budget.path)}) await new Promise((go) => held_.push(go));
          const answer = await send(url, options);
          if (saving) return answer;
          const whole = new Response(await answer.text(), answer);
          if (String(url) === ${quoted(budget.path)}) read_++;
          return whole;
        };
      })()`);
      await tick(page, 'Jamie');
      await page.until('held_.length === 2', 'the reads after the first save');
      await page.run('saves_ = true');
      await tick(page, 'Sam');
      await page.until('held_.length === 3', 'the second save');
      await page.run('held_.splice(0, 2).forEach((go) => go())');
      await page.until('read_ === 2', 'the reads to land');
      await page.settled();
      await page.run('saves_ = false; held_.shift()()');
      await holds(dev, page, budget.path, (one) => !one.viewers.length, 'taking both off');
      await tick(page, 'Jamie');
      const { viewers } = await holds(dev, page, budget.path, (one) => one.viewers.length, 'ticking Jamie');
      expect(quoted(viewers) === quoted([budget.jamie]), `the server holds ${quoted(viewers)}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts older transactions that cannot be read say why and can be asked for again', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      // The account is given an older page to ask for, which cannot be read the first time.
      await page.run(`(() => {
        const send = window.fetch;
        window.older = [];
        window.fetch = async (url, options) => {
          if (String(url).includes('?before=')) {
            older.push(String(url));
            if (older.length === 1) throw new TypeError('offline');
            return send(url, options);
          }
          const answer = await send(url, options);
          if (!String(url).endsWith('/entries')) return answer;
          return new Response(JSON.stringify({ ...(await answer.json()), more: true }), answer);
        };
      })()`);
      await openAccount(page, 'Budget');
      const button = `top_().querySelector('[data-go="older/"]')`;
      await page.run(`${button}.click()`);
      await page.until(`document.getElementById('toast').textContent.includes('can’t be reached')`, 'why');
      await page.until(`!${button}.disabled`, 'the button on again');
      await page.run(`${button}.click()`);
      await page.until(`older.length === 2 && !${button}`, 'the older ones');
      expect(await page.run('older[0] === older[1]'), `asked for ${await page.run('older.join()')}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts with every bank disconnected, what is kept by hand in several currencies still opens', async () => {
      const banks = await open(dev.address, phone);
      for (const bank of (await asJson(banks, '/api/settings')).banks) {
        const [status, said] = await ask(banks, 'DELETE', `/api/banks/${bank.id}`);
        expect(status === 204, `disconnecting answered ${status}: ${said}`);
      }
      await finished(banks);
      const page = await open(dev.address, phone);
      // Home holds only the way to connect a bank here, so the page is opened as the menu would.
      await page.until(`!!window.budget?.push`, 'the page');
      await page.run(`budget.push('accounts')`);
      await list(page);
      await page.settled();
      const answer = await asJson(page, '/api/accounts');
      expect(!answer.currency.code && !answer.accounts.length, `the household still adds up in ${quoted(answer.currency)}`);
      const shown = await text(page);
      expect(shown.includes('there is no total') && !zeroMoney.test(shown) && !/\bIn \.|What you have/.test(shown), `the page reads ${shown}`);
      expect(!printsMissing.test(shown), `the page reads ${shown}`);
      await fits(page);
      await snap(page, 'accounts-no-banks');
      for (const thing of answer.assets) {
        await page.run(`top_().querySelector('[data-go="asset/${thing.id}"]').click()`);
        await page.until(`heading_() === ${quoted(thing.name)} && !!top_().querySelector('.deck-fig')`, thing.name);
        await page.settled();
        const inside = await text(page);
        expect(!printsMissing.test(inside) && !/\bIn \./.test(inside), `${thing.name} reads ${inside}`);
        await back(page);
        await page.until(`heading_() === 'Accounts'`, 'Accounts');
      }
      await finished(page);
    }),
  );

  await withState('several-accounts', '', async (dev) => {
    await check('accounts giving one away closes only its own pages, whatever was opened meanwhile', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Current account');
      await openWhose(page);
      await holdSaves(page, '/owner');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await answer(page, 'Give it to Sam');
      await page.until(`byText_('#sheet button', 'Giving it to Sam…', document)?.disabled && byText_('#sheet button', 'Keep it mine', document).disabled`, 'the question busy');
      expect((await text(page)).includes('Giving it…'), 'the row does not say it is on its way');
      await page.run(`budget.shut()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the question shut');
      await back(page);
      await page.until(`heading_() === 'Current account'`, 'the account');
      await back(page);
      await list(page);
      await page.settled();
      await openAccount(page, 'Budget');
      await openSees(page);
      await page.run(`held_.shift()()`);
      await page.until(`document.getElementById('toast').textContent === 'Given to Sam'`, 'that it is said');
      await page.settled();
      expect(await page.run(`heading_()`) === 'Who sees this account', `another page was closed: ${await page.run('heading_()')}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts a given account’s page leaves without offering it again', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Current account');
      await openWhose(page);
      await page.run(`window.left_ = top_()`);
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await answer(page, 'Give it to Sam');
      await page.until(`document.getElementById('toast').textContent === 'Given to Sam'`, 'that it is said');
      const sam = await page.run(`[...left_.querySelectorAll('button.row')].find((r) => r.textContent.includes('Sam')).textContent`);
      expect(!sam.includes('Give it away'), `the row leaving reads ${sam}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a give that fails is said in the question, or names the account once that is shut', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Current account');
      await openWhose(page);
      await failRequests(page, 'PUT', '/owner');
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      await answer(page, 'Give it to Sam');
      await page.until(`document.querySelector('#sheet .wrong')?.textContent && !document.querySelector('#sheet .wrong').hidden`, 'why, in the question');
      expect(await page.run(`!byText_('#sheet button', 'Keep it mine', document).disabled`), 'the question cannot be shut');
      await holdSaves(page, '/owner');
      await answer(page, 'Give it to Sam');
      await page.run(`budget.shut()`);
      await page.run(`held_.shift()()`);
      await page.until(`document.getElementById('toast').textContent.startsWith('Current account was not given to Sam.')`, 'the account named');
      // Shut, and the page of people opened again, while the answer is on its way.
      await tap(page, 'button.row', 'Sam');
      await page.until(`!document.getElementById('sheet').hidden`, 'the question again');
      await answer(page, 'Give it to Sam');
      await page.run(`budget.shut()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the question shut');
      await back(page);
      await page.until(`heading_() === 'Current account'`, 'the account');
      await openWhose(page);
      expect((await text(page)).includes('Giving it…'), 'the new page does not say it is on its way');
      await page.run(`held_.shift()()`);
      await page.until(`!top_().innerText.includes('Giving it…') && [...top_().querySelectorAll('button.row')].every((r) => !r.disabled)`, 'the rows free again');
      await finished(page, ['500']);
    }),
  );

  await withState('several-accounts', '', async (dev) => {
    await check('accounts a member gives one back to the admin, and is told so', async () => {
      const current = await account(dev, 'Current account');
      await did(dev, 'alex', `${current.path}/owner`, 'PUT', { person: current.sam });
      try {
        const page = await openSam(dev);
        await openAccounts(page);
        await openAccount(page, 'Current account');
        await openWhose(page);
        const offered = await page.run(`[...top_().querySelectorAll('button.row')].map((r) => r.innerText.replace(/\\s+/g, ' ').trim())`);
        expect(offered.length === 1 && offered[0].includes('Alex') && offered[0].includes('Give it back'), `Sam is offered ${quoted(offered)}`);
        await tap(page, 'button.row', 'Alex');
        await page.until(`!document.getElementById('sheet').hidden`, 'the question');
        expect(await question(page) === 'Give Current account back to Alex?', await question(page));
        const body = await page.run(`document.querySelector('#sheet .ask').textContent`);
        expect(body === 'Its notes and receipts go too, and only Alex can give it back.', body);
        await answer(page, 'Give it back to Alex');
        await page.until(`document.getElementById('toast').textContent === 'Given back to Alex'`, 'that it is said');
        await page.until(`heading_() === 'Accounts' && !top_().innerText.includes('Current account')`, 'the list without it');
        expect((await as(dev, 'alex', current.path))[0] === 200, 'the admin does not have it');
        await finished(page);
      } finally {
        await signOut(dev);
      }
    });
  });

  await withState('several-stale', '', async (dev) => {
    await check('accounts a bank to reconnect is said once, with whom to ask', async () => {
      const boxes = (page) => page.run(`[...top_().querySelectorAll('.acc-bank')].map((b) => b.innerText.replace(/\\s+/g, ' ').trim())`);
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const said = await boxes(page);
      expect(said.length === 1 && said[0] === 'Sample Bank needs reconnecting Reconnect', `the boxes read ${quoted(said)}`);
      const shown = await rows(page);
      expect(shown.some((r) => /As of \d/.test(r)) && !shown.some((r) => r.includes('access has ended')), `the rows read ${quoted(shown)}`);
      await openAccount(page, 'Current account');
      expect((await boxes(page)).length === 1, 'the account’s page has no box');
      await finished(page);
      try {
        const theirs = await openSam(dev);
        await openAccounts(theirs);
        const asked = await boxes(theirs);
        expect(asked.length === 1 && asked[0] === 'Sample Bank needs reconnecting Ask Alex', `Sam reads ${quoted(asked)}`);
        await finished(theirs);
      } finally {
        await signOut(dev);
      }
    });
  });

  // Another connection to the same bank, whose access has ended.
  const endedToo = (page, bank) =>
    page.run(`budget.view.page.access = [...(budget.view.page.access || []), { connection: 'second', bank: ${quoted(bank)}, ended: true }]`);

  await withState('several-accounts', '', (dev) =>
    check('accounts a working account says nothing of another connection that ended at its bank', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const { bank } = (await asJson(page, '/api/accounts')).accounts.find((a) => a.name === 'Current account');
      await endedToo(page, bank);
      await openAccount(page, 'Current account');
      expect(!(await text(page)).includes('needs reconnecting'), `the account reads ${await text(page)}`);
      await finished(page);
    }),
  );

  await withState('several-stale', '', async (dev) => {
    await check('accounts with two connections to one bank ended, Reconnect opens Settings', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const { bank } = (await asJson(page, '/api/accounts')).accounts.find((a) => a.name === 'Current account');
      await endedToo(page, bank);
      await openAccount(page, 'Current account');
      await tap(page, '.acc-bank button', 'Reconnect');
      await page.until(`heading_() === 'Settings'`, 'Settings');
      await finished(page);
    });

    await check('accounts a bank named with quotes keeps the focus on Reconnect through a redraw', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ const real = fetch; window.fetch = async (...a) => {
        const answer = await real(...a);
        if (!String(a[0]).startsWith('/api/') || answer.status !== 200) return answer;
        return new Response((await answer.text()).replace(/"bank":"([^"]*)"/g, '"bank":"$1 \\\\"two\\\\""'), answer);
      }; }`);
      await page.run('budget.reread().then(() => {})');
      await openAccount(page, 'Current account');
      await page.until(`!!top_().querySelector('.acc-bank button')`, 'the box');
      await page.run(`window.was_ = top_().querySelector('.acc-bank button'); was_.focus()`);
      await page.run('budget.reread().then(() => {})');
      await page.until(`!was_.isConnected`, 'the page drawn again');
      await page.settled();
      expect(await page.run(`document.activeElement?.textContent === 'Reconnect'`), 'the focus was lost');
      await finished(page);
    });
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts a payment made in one’s own currency shows what was paid, on its row and its sheet', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ const real = fetch; window.fetch = async (url, options) => {
        const answer = await real(url, options);
        // The account's page and its statement, shown as to a person who counts in tenge.
        if (!String(url).startsWith('/api/accounts/')) return answer;
        const data = await answer.json();
        const row = { signed: -700, amount: 700, kind: 'purchase', currency: undefined };
        if (data.entries) data.entries = [
          { ...data.entries[0], ...row, worth: 3239, original: { currency: 'KZT', amount: '5000', approximate: true } },
          { ...data.entries[1], ...row, worth: 9000, original: undefined },
          // Paid in a third currency, which neither the account's amount nor its worth says.
          { ...data.entries[1], ...row, id: 'third', worth: 31164889, original: { currency: 'USD', amount: '12' } },
        ];
        else data.worth_in = { code: 'KZT', decimals: 0 };
        return new Response(JSON.stringify(data), answer);
      }; }`);
      await openAccount(page, 'Budget');
      await page.until(`!!top_().querySelector('.sum em')`, 'the rows');
      for (const [at, large, never] of [[0, '₸3,239', '5,000'], [1, '₸9,000', ''], [2, '₸31,164,889', '']]) {
        // The account counts in another currency than the person, so money out is a minus, as in Savings.
        const [big, small] = await page.run(`(() => { const sum = top_().querySelectorAll('.sum')[${at}]; return [sum.querySelector('em').textContent, sum.querySelector('small')?.textContent]; })()`);
        expect(big === `−${large}` && small === '−€7.00', `row ${at} reads ${big} over ${small}`);
        await page.run(`top_().querySelectorAll('button.buy')[${at}].click()`);
        await page.until(`!!document.querySelector('#sheet .paid')`, 'the sheet');
        await page.settled();
        const [paid, under] = await page.run(`[document.querySelector('#sheet .paid').textContent, document.querySelector('#sheet p.orig:not(.kindline)')?.textContent]`);
        expect(paid === large && under === '€7.00', `the sheet of row ${at} reads ${paid} over ${under}`);
        const also = await page.run(`[...document.querySelectorAll('#sheet p.orig:not(.kindline)')].slice(1).map((line) => line.textContent).join()`);
        expect(at === 2 ? also.includes('$12') : also === '', `the sheet of row ${at} also reads ${also}`);
        await page.run('budget.shut()');
        await page.until(`document.getElementById('sheet').hidden`, 'the sheet gone');
      }
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts an amount nobody knows gets no minus', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ const real = fetch; window.fetch = async (url, options) => {
        const answer = await real(url, options);
        if (!String(url).startsWith('/api/accounts/')) return answer;
        const data = await answer.json();
        // No rate to tenge, and a third currency the bank names with no amount.
        if (data.entries) data.entries = [{ ...data.entries[0], signed: -700, amount: 700, kind: 'purchase', currency: undefined, worth: undefined, original: { currency: 'USD' } }];
        else data.worth_in = { code: 'KZT', decimals: 0 };
        return new Response(JSON.stringify(data), answer);
      }; }`);
      await openAccount(page, 'Budget');
      await page.until(`!!top_().querySelector('.sum small')`, 'the row');
      const [big, small] = await page.run(`[...top_().querySelector('.sum').children].map((one) => one.textContent)`);
      expect(big === '−€7.00' && small === 'in USD', `the row reads ${big} over ${small}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts renaming a move named by its account starts from the bank’s words', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ window.sent_ = []; const real = fetch; window.fetch = async (url, options) => {
        if (options?.method === 'PATCH') { sent_.push(JSON.parse(options.body)); return new Response(null, { status: 204 }); }
        const answer = await real(url, options);
        if (!String(url).includes('/entries')) return answer;
        const data = await answer.json();
        data.entries = [{ ...data.entries[0], kind: 'move', private: false, merchant: 'To EUR', name: 'To Rainy day', moveName: 'To Rainy day' }];
        return new Response(JSON.stringify(data), answer);
      }; }`);
      await openAccount(page, 'Budget');
      await page.until(`!!top_().querySelector('button.buy')`, 'the row');
      await page.run(`top_().querySelector('button.buy').click()`);
      await page.until(`!!document.querySelector('#sheet .titlebtn')`, 'the sheet');
      await page.settled();
      const title = () => page.run(`document.getElementById('sheet-title').textContent`);
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      const filled = await page.run(`document.querySelector('#sheet .titleedit').value`);
      expect(filled === 'To EUR', `the field starts from ${filled}`);
      await page.run(`document.querySelector('#sheet .titleedit').blur()`);
      expect((await title()) === 'To Rainy day', `left as it was, the sheet is titled ${await title()}`);
      await page.run(`document.querySelector('#sheet .titlebtn').click(); { const f = document.querySelector('#sheet .titleedit'); f.value = 'Holiday'; f.blur(); }`);
      await page.until(`sent_.length > 0`, 'the save');
      const sent = await page.run('sent_');
      expect(sent.length === 1 && sent[0].name === 'Holiday' && sent[0].was === '' && sent[0].merchant === 'To EUR', JSON.stringify(sent));
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a shop name cleared on a move gives its account’s name back at once', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ const real = fetch; window.fetch = async (url, options) => {
        if (options?.method === 'PATCH') return new Response(null, { status: 204 });
        // The row as it reads once the household has named it, and as the server gives it with no name.
        if (String(url).startsWith('/api/purchases/')) return Response.json({ purchases: [{ ...window.row_, name: 'To Rainy day', moveName: 'To Rainy day' }] });
        const answer = await real(url, options);
        if (!String(url).includes('/entries')) return answer;
        const data = await answer.json();
        window.row_ = { ...data.entries[0], kind: 'move', private: false, merchant: 'To EUR', name: 'Holiday' };
        data.entries = [window.row_];
        return new Response(JSON.stringify(data), answer);
      }; }`);
      await openAccount(page, 'Budget');
      await page.until(`!!top_().querySelector('button.buy')`, 'the row');
      await page.run(`top_().querySelector('button.buy').click()`);
      await page.until(`!!document.querySelector('#sheet .titlebtn')`, 'the sheet');
      await page.settled();
      await page.run(`document.querySelector('#sheet .titlebtn').click(); { const f = document.querySelector('#sheet .titleedit'); f.value = ''; f.blur(); }`);
      await page.until(`document.getElementById('sheet-title').textContent === 'To Rainy day'`, 'the account’s name');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a move with no words of the bank’s offers no rename', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await page.run(`{ const real = fetch; window.fetch = async (url, options) => {
        const answer = await real(url, options);
        if (!String(url).includes('/entries')) return answer;
        const data = await answer.json();
        data.entries = [{ ...data.entries[0], kind: 'move', private: false, merchant: '', name: 'To Rainy day', moveName: 'To Rainy day' }];
        return new Response(JSON.stringify(data), answer);
      }; }`);
      await openAccount(page, 'Budget');
      await page.until(`!!top_().querySelector('button.buy')`, 'the row');
      await page.run(`top_().querySelector('button.buy').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'To Rainy day'`, 'the sheet');
      expect(!(await page.run(`!!document.querySelector('#sheet .titlebtn')`)), 'the account’s name is offered for renaming');
      await finished(page);
    }),
  );

  await withState('disconnected-unread-admin', '', (dev) =>
    check('accounts one never read at a bank that ended leads to renewing it, not to waiting', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const unread = (await asJson(page, '/api/accounts')).accounts.find((a) => a.why === 'not-read' && a.trouble === 'ended');
      expect(unread, 'the state has no account never read at a bank that ended');
      const shown = await page.run(`${row(unread.name)}.textContent`);
      expect(shown.includes('Access ended') && !shown.includes('Not read yet'), `the row reads ${shown}`);
      await openAccount(page, unread.name);
      const inside = await text(page);
      expect(inside.includes('needs reconnecting') && inside.includes('Reconnect') && !inside.includes('Not read yet'), `the account reads ${inside}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts no figure on a blue card breaks, however long', async () => {
      // Every worth the server gives is made long: eight digits without cents, then ten with them.
      const long = (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `window.big = { amount: 31164889, decimals: 0 }; { const real = fetch; window.fetch = async (...a) => {
            const answer = await real(...a);
            if (!/^\\/api\\/accounts(\\/[^/]+)?$/.test(String(a[0])) || a[1]?.method !== 'GET' && a[1]?.method) return answer;
            const data = await answer.json();
            const { amount, decimals } = window.big;
            const set = (one) => { if (one.worth != null) one.worth = amount; if (one.worth_in) one.worth_in = { ...one.worth_in, decimals }; };
            // The list names its currency as a whole; one account names only the bank's code.
            if (typeof data.currency === 'object') { data.currency = { ...data.currency, decimals }; data.net = data.have = data.owed = amount; }
            [data, ...(data.accounts || []), ...(data.assets || [])].forEach(set);
            return new Response(JSON.stringify(data), { status: answer.status, headers: answer.headers });
          }; }`,
        });
      // What breaks is a figure on more lines than one, or one wider than its card.
      const broken = (page) =>
        page.run(`[...top_().querySelectorAll('.deck-card .fig')].flatMap((el) => {
          const range = document.createRange();
          range.selectNodeContents(el);
          const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
          return lines > 1 || el.scrollWidth > el.clientWidth ? [el.textContent + ' on ' + lines + ' lines, ' + el.scrollWidth + ' in ' + el.clientWidth] : [];
        })`);
      for (const [width, height] of [[360, 640], [390, 844], [1280, 800], [1512, 785]]) {
        const page = await open(dev.address, { width, height }, false, long);
        await openAccounts(page);
        const asset = (await asJson(page, '/api/accounts')).assets[0];
        for (const big of [{ amount: 31164889, decimals: 0 }, { amount: 999999999999, decimals: 2 }]) {
          await page.run(`window.big = ${JSON.stringify(big)}; budget.reread().then(() => {})`);
          await page.settled();
          const seen = [['the list', await broken(page)]];
          await openAccount(page, 'Budget');
          seen.push(['an account', await broken(page)]);
          await back(page);
          await page.until(`heading_() === 'Accounts'`, 'Accounts');
          await page.run(`budget.push('asset', ${quoted(asset.id)})`);
          await page.until(`heading_() === ${quoted(asset.name)}`, 'the holding');
          await page.settled();
          seen.push(['a holding', await broken(page)]);
          await back(page);
          await page.until(`heading_() === 'Accounts'`, 'Accounts');
          await page.settled();
          const wrong = seen.filter(([, list]) => list.length);
          expect(!wrong.length, `at ${width}x${height} with ${big.decimals} decimals: ${JSON.stringify(wrong)}`);
        }
        await finished(page);
      }
    }),
  );

  await withState('usual', '', (dev) =>
    check('accounts money that left an account outside the budget is not called ignored', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Holidays');
      await page.run(`[...top_().querySelectorAll('button.buy')].find((r) => r.textContent.includes('Exchanged to')).click()`);
      await page.until(`!!document.querySelector('#sheet .kindline')`, 'the details');
      const [line, struck] = await page.run(`[document.querySelector('#sheet .kindline').textContent, !!document.querySelector('#sheet .paid.off')]`);
      expect(!/ignored/i.test(line) && !struck, `the sheet says ${line}${struck ? ', struck through' : ''}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a tick on its way does not say what is no longer so', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Budget');
      await openSees(page);
      await holdSaves(page, '/viewers');
      await tick(page, 'Sam');
      await page.until(`${says('Sam')} === 'Saving…'`, 'that it is saving');
      expect(await page.run(says('Jamie')) === 'Can’t tell it exists', 'another row changed');
      await page.run(`held_.shift()()`);
      await page.until(`${says('Sam')} === 'Sees everything in it'`, 'the answer');
      await finished(page);
    }),
  );

  // ---- a name and an icon of the owner's own

  const tile = `top_().querySelector('.lead h1 .acc-pic')`;
  const nameButton = `top_().querySelector('.lead h1 .titlebtn')`;
  const field = `top_().querySelector('.lead h1 .titleedit')`;
  const pickers = `top_().querySelector('.lead .accicons')`;
  const picture = (name) => `${pickers}.querySelector('input[value="${name}"]')`;
  const drawn = (page, find, icon) => page.run(`${find}.querySelector('svg').outerHTML === kit.accIcon(${quoted(icon)}).outerHTML`);
  const gridOpen = (page) => page.until(`!${pickers}.hidden && !${pickers}.classList.contains('folding')`, 'the pictures');
  const gridShut = (page) => page.until(`${pickers}.hidden && ${tile}.getAttribute('aria-expanded') === 'false'`, 'the pictures folded away');
  const headed = (page, name) => page.until(`heading_() === ${quoted(name)}`, `the title ${name}`);
  const card = (page) => page.run(`top_().querySelector('.deck-head').innerText`);
  // Opens the name's field, types in it and says how the typing ends.
  async function rename(page, typed, end = 'Enter') {
    await page.run(`${nameButton}.click()`);
    await page.run(`${field}.value = ${quoted(typed)}`);
    if (end === 'leave') await page.run(`${field}.blur()`);
    else await pressKey(page, end);
  }

  await withState('several-accounts', '', (dev) =>
    check('accounts the owner renames an account where its name stands, and the list follows', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const id = await idOf(page, 'Budget');
      await openAccount(page, 'Budget');
      expect((await page.run(`${nameButton}.getAttribute('aria-label')`)) === 'Rename Budget', 'the name has no spoken label');
      expect(!(await card(page)).includes('The bank calls it'), 'an unnamed account says what the bank calls it');
      await page.run(`${nameButton}.click()`);
      expect(await page.run(`${field}.value === 'Budget' && ${field}.selectionEnd === 6 && ${field}.selectionStart === 0`), 'the name is not selected');
      await pressKey(page, 'Escape');
      expect(await page.run(`!${field} && heading_() === 'Budget'`), 'Escape did not only leave the field');

      await rename(page, 'Holiday pot');
      await page.until(`top_().querySelector('.deck-head').innerText.includes('The bank calls it Budget')`, 'the bank’s name');
      await headed(page, 'Holiday pot');
      expect((await server(page, id)).name === 'Holiday pot', 'the server has not the name');
      await page.until(`document.activeElement === ${nameButton}`, 'the focus back on the name');

      await rename(page, 'Rainy day', 'leave');
      await headed(page, 'Rainy day');
      await page.until(`fetch('/api/accounts/${encodeURIComponent(id)}').then((r) => r.json()).then((a) => a.name === 'Rainy day')`, 'saved on leaving');

      // A read that answers while the name is half typed leaves the field as it is, and saves nothing.
      await page.run(`${nameButton}.click()`);
      await page.run(`${field}.value = 'Half ty'`);
      await page.run(`budget.reread()`);
      await page.settled();
      expect(await page.run(`${field}?.value === 'Half ty' && document.activeElement === ${field}`), 'a redraw closed the field');
      expect((await server(page, id)).name === 'Rainy day', 'a redraw saved half a name');
      await pressKey(page, 'Escape');

      await page.run('window.sent_ = window.fetch');
      await failRequests(page, 'PATCH', encodeURIComponent(id));
      await rename(page, 'Not kept');
      await page.until(`document.getElementById('toast').textContent.startsWith('Not saved.')`, 'why it was not saved');
      expect(await page.run(`${field}?.value === 'Not kept'`), 'the typed name did not stay');
      await pressKey(page, 'Escape');
      await headed(page, 'Rainy day');
      await page.run('window.fetch = window.sent_');

      await back(page);
      await page.until(`heading_() === 'Accounts' && !!${row('Rainy day')}`, 'the new name in the list');
      await openAccount(page, 'Rainy day');
      await rename(page, '');
      await headed(page, 'Budget');
      await page.until(`!top_().querySelector('.deck-head').innerText.includes('The bank calls it')`, 'the bank’s name gone from the card');
      expect((await server(page, id)).name === 'Budget', 'clearing did not give the bank’s name back');
      await finished(page, ['500']);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts the owner picks an icon from the pictures under the title', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const id = await idOf(page, 'Budget');
      await openAccount(page, 'Budget');
      const icon = async () => (await server(page, id)).icon;
      expect((await page.run(`${tile}.getAttribute('aria-label')`)) === 'Change the icon of Budget', 'the icon has no spoken label');
      await page.run(`${tile}.click()`);
      await gridOpen(page);
      expect(await page.run(`${tile}.getAttribute('aria-expanded')`) === 'true', 'the tile does not say it is open');
      expect(await page.run(`${pickers}.querySelectorAll('input').length`) === 21, 'not 21 pictures');
      expect(await page.run(`document.activeElement === ${picture('card')} && ${picture('card')}.checked`), 'the current one is not marked and in focus');
      await page.run(`${tile}.click()`);
      await gridShut(page);

      // An arrow key only passes over a picture: the tile shows it, and nothing is saved until Enter.
      await page.run(`${tile}.click()`);
      await gridOpen(page);
      await pressKey(page, 'ArrowDown');
      expect(await drawn(page, tile, 'bank'), 'the tile does not show the picture passed over');
      await pressKey(page, 'Escape');
      await gridShut(page);
      expect(await page.run(`heading_() === 'Budget' && document.activeElement === ${tile}`), 'Escape did more than fold the pictures');
      expect(await drawn(page, tile, 'card') && (await icon()) === 'card', 'a picture passed over was kept');
      await page.run(`${tile}.click()`);
      await gridOpen(page);
      await pressKey(page, 'ArrowDown');
      await pressKey(page, 'Enter');
      await gridShut(page);
      expect((await icon()) === 'bank', `the server has ${await icon()}`);

      await page.run(`${tile}.click()`);
      await gridOpen(page);
      await page.run(`${picture('piggy')}.click()`);
      await gridShut(page);
      expect(await drawn(page, tile, 'piggy') && (await icon()) === 'piggy', 'the pick was not saved');

      await failRequests(page, 'PATCH', encodeURIComponent(id));
      await page.run(`${tile}.click()`);
      await gridOpen(page);
      await page.run(`${picture('car')}.click()`);
      await page.until(`document.getElementById('toast').textContent.startsWith('Not saved.')`, 'why it was not saved');
      expect(await drawn(page, tile, 'piggy') && await page.run(`${picture('piggy')}.checked`), 'the old icon did not stay');

      await back(page);
      await page.until(`heading_() === 'Accounts' && !!${row('Budget')}`, 'Accounts');
      await openAccount(page, 'Budget');
      expect(await drawn(page, tile, 'piggy'), 'the page opened again has not the icon');
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      // What could not be read says so.
      await page.run(`(() => { const send = window.fetch; window.fetch = async (url, options) => {
        const answer = await send(url, options);
        if (!String(url).endsWith('/api/accounts')) return answer;
        const found = await answer.json();
        found.accounts.forEach((a) => Object.assign(a, { trouble: 'entries', read: '2027-01-04T10:00:00Z' }));
        return new Response(JSON.stringify(found), { headers: { 'Content-Type': 'application/json' } });
      }; })()`);
      await page.run(`budget.reread()`);
      await page.until(`top_().innerText.includes('Transactions to')`, 'what could not be read');
      await finished(page, ['500']);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a row wears the icon its owner chose, for whoever sees it', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const name = 'Dollar savings';
      expect(await drawn(page, row(name), 'card'), 'the row has not the usual icon');
      await openAccount(page, name);
      await page.run(`${tile}.click()`);
      await gridOpen(page);
      await page.run(`${picture('piggy')}.click()`);
      await gridShut(page);
      await back(page);
      await page.until(`heading_() === 'Accounts' && ${row(name)}.querySelector('svg').outerHTML === kit.accIcon('piggy').outerHTML`, 'the row to wear the new icon');
      try {
        const other = await openSam(dev);
        await openAccounts(other);
        expect(await drawn(other, row(name), 'piggy'), 'somebody who sees it has not the owner’s icon');
        await finished(other);
      } finally {
        await signOut(dev);
      }
      await finished(page);
    }),
  );

  await everyLook('accounts the title stays put while the pictures are open', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await openAccounts(page);
    await openAccount(page, 'Budget');
    // The page slides in, and is measured where it ends up.
    await page.until(`/\\(0px/.test(top_().style.transform) && !top_().getAnimations({ subtree: true }).some((a) => a.playState === 'running' && a.effect.getTiming().iterations === 1)`, 'the page to come to rest');
    const where = () => page.run(`[${tile}, ${nameButton}].map((e) => { const r = e.getBoundingClientRect(); return [r.x, r.y, r.width].map(Math.round).join(); }).join(' ')`);
    const before = await where();
    expect(await page.run(`(() => { const a = ${tile}.getBoundingClientRect(), b = ${nameButton}.getBoundingClientRect(); return b.left - a.right >= 0 && b.left - a.right < 16; })()`), 'the icon is not beside the name');
    await snap(page, 'account-titled');
    await page.run(`${tile}.click()`);
    await gridOpen(page);
    await page.settled();
    expect((await where()) === before, `the title moved from ${before} to ${await where()}`);
    const tops = await page.run(`[...${pickers}.querySelectorAll('label.ico')].map((l) => Math.round(l.getBoundingClientRect().top))`);
    expect(new Set(tops).size === 3 && tops.filter((top) => top === tops[0]).length === 7, `the pictures are not seven to a row: ${tops}`);
    await fits(page);
    await snap(page, 'account-icons');
    await page.run(`${picture('gift')}.click()`);
    await gridShut(page);
    await page.run(`${nameButton}.click()`);
    await fits(page);
    await snap(page, 'account-renaming');
    await pressKey(page, 'Escape');
    await finished(page);
  });

  await withState('several-accounts', '', (dev) =>
    check('accounts a click on the icon while the name is typed saves it and opens the pictures', async () => {
      // Wide enough for the title to be centred, so that it shifts when the field closes.
      const page = await open(dev.address, { width: 1100, height: 830 });
      await openAccounts(page);
      const id = await idOf(page, 'Budget');
      await openAccount(page, 'Budget');
      // A button held a little longer than a save takes, with the save starting before the press or after it.
      async function clickIcon(underway) {
        const [x, y] = await page.run(`(() => { const r = ${tile}.getBoundingClientRect(); return [r.x + 6, r.y + r.height / 2]; })()`);
        await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
        if (underway) await page.run('window.held_.shift()()');
        await page.run('new Promise((done) => setTimeout(done, 300))');
        await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
      }
      const saved = (name) =>
        page.until(`fetch('/api/accounts/${encodeURIComponent(id)}').then((r) => r.json()).then((a) => a.name === ${quoted(name)})`, `${name} to be saved`);
      await page.run(`${nameButton}.click()`);
      await page.run(`${field}.value = 'Pot'`);
      await clickIcon(false);
      await gridOpen(page);
      await headed(page, 'Pot');
      await saved('Pot');
      await page.run(`${tile}.click()`);
      await gridShut(page);

      await page.run(`(() => { const send = window.fetch; window.held_ = [];
        window.fetch = (url, options) => options?.method === 'PATCH' ? new Promise((go) => window.held_.push(go)).then(() => send(url, options)) : send(url, options); })()`);
      await rename(page, 'Rainy day savings');
      await page.until('window.held_.length === 1', 'the save to be on its way');
      await clickIcon(true);
      await gridOpen(page);
      await saved('Rainy day savings');

      // A row below the title, which a save draws again.
      await page.run(`${tile}.click()`);
      await gridShut(page);
      await rename(page, 'Holiday pot');
      await page.until('window.held_.length === 1', 'the next save to be on its way');
      const [x, y] = await page.run(`(() => { const row = top_().querySelector('[data-go="sees/"]'); row.scrollIntoView({ block: 'center' });
        const r = row.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
      await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
      await page.run('window.held_.shift()()');
      await page.run('new Promise((done) => setTimeout(done, 300))');
      await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
      await page.until(`heading_() === 'Who sees this account'`, 'the press on the row to land');
      await finished(page);
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts who does not own one sees its icon and name, and no controls', async () => {
      const { path } = await account(dev, 'Dollar savings');
      await did(dev, 'alex', path, 'PATCH', { name: 'Trip money', icon: 'plane' });
      try {
        const page = await openSam(dev);
        await openAccounts(page);
        await openAccount(page, 'Trip money');
        expect(await drawn(page, tile, 'plane'), 'the owner’s icon is not shown');
        expect(await page.run(`!top_().querySelector('.lead h1 button, .lead h1 input, .accicons input')`), 'there are controls in the title');
        expect((await card(page)).includes('The bank calls it'), 'the bank’s name is not shown');
        await finished(page);
      } finally {
        await signOut(dev);
      }
    }),
  );

  await withState('several-accounts', '', (dev) =>
    check('accounts a long name wraps whole beside its icon on a narrow phone, and the way back stays whole', async () => {
      const { path } = await account(dev, 'Budget');
      const long = 'Household savings for holidays';
      await did(dev, 'alex', path, 'PATCH', { name: long });
      const page = await open(dev.address, { ...phone, width: 320 });
      await openAccounts(page);
      await openAccount(page, long);
      const seen = await page.run(`(() => {
        const way = top_().querySelector('button.backto'), name = ${nameButton}, mark = ${tile}.getBoundingClientRect(), said = name.getBoundingClientRect();
        return {
          way: way.scrollWidth <= way.clientWidth && way.getBoundingClientRect().right <= mark.left,
          whole: name.scrollWidth <= name.clientWidth && name.scrollHeight <= name.clientHeight,
          wraps: said.height > parseFloat(getComputedStyle(name).lineHeight) * 1.5,
          beside: mark.right <= said.left && mark.top < said.bottom && said.top < mark.bottom,
          inside: said.right <= innerWidth,
        };
      })()`);
      expect(Object.values(seen).every(Boolean), `the title is ${JSON.stringify(seen)}`);
      await fits(page);
      await snap(page, 'account-long-name');
      await finished(page);
    }),
  );

  // What the server answers is changed on its way to the page: change is the body of a function of it.
  const answered = (page, path, change) =>
    page.run(`{ const real = fetch; window.fetch = async (url, options) => {
      const answer = await real(url, options);
      if (!${path}.test(String(url))) return answer;
      const data = await answer.json();
      ${change}
      return new Response(JSON.stringify(data), answer);
    }; }`);
  const euros = (cents) => `${cents < 0 ? '−' : ''}€${(Math.abs(cents) / 100).toLocaleString('en-IE', { minimumFractionDigits: 2 })}`;

  await withState('swipe', '', (dev) =>
    check('accounts the page gives the net worth, what is had and what is owed, and what is owed as a minus', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      const data = await asJson(page, '/api/accounts');
      expect(data.owed > 0, 'the state owes nothing');
      const card = await page.run(`top_().querySelector('.deck-in').innerText.replace(/\\s+/g, ' ')`);
      for (const words of [`Net worth`, euros(data.net), `What you have ${euros(data.have)}`, `What you owe −${euros(data.owed)}`]) {
        expect(card.includes(words), `the card lacks “${words}”: ${card}`);
      }
      const owing = await page.run(`[...top_().querySelectorAll('.acc-list > section')].find((s) => s.querySelector('.day h3')?.textContent === 'Owed').innerText.replace(/\\s+/g, ' ')`);
      expect(owing.startsWith(`Owed −${euros(data.owed)}`) && /Car loan .*−€6,200\.00/.test(owing) && /Credit card .*−€412\.40/.test(owing), `what is owed reads ${owing}`);
      await openAccount(page, 'Car loan');
      const loan = await text(page);
      expect(loan.includes('−€6,200.00') && loan.includes('What is owed on it comes off your net worth.'), `the loan reads ${loan.slice(0, 300)}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts a card with nothing owed says so, one not known says that, and an overdraft is a minus among the everyday', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await answered(page, /\/api\/accounts(\/[^/]+)?$/, `
        for (const a of data.accounts || [data]) {
          // What the bank gives of the card is what can still be spent on it.
          if (a.name === 'Credit card') { delete a.owes; delete a.converted; a.why = 'card'; a.balance = 150000; }
          // In the person's favour, at a bank that gives what is owed as a plus.
          if (a.name === 'Car loan') { a.owes = 0; a.balance = -2500; }
          if (a.name === 'Current account') { a.worth = a.balance = -5000; }
        }
        // Cash in the list's own currency.
        for (const a of data.assets || []) if (a.kind === 'cash') a.currency = 'EUR';`);
      await openAccounts(page);
      const all = await rows(page);
      const line = (name) => all.find((r) => r.startsWith(name));
      expect(line('Cash, US dollars').includes('Kept by hand'), `the cash reads ${line('Cash, US dollars')}`);
      expect(line('Car loan').endsWith('Nothing owed'), `the loan reads ${line('Car loan')}`);
      expect(line('Credit card').includes('Owed not known') && !line('Credit card').includes('−'), `the card reads ${line('Credit card')}`);
      const everyday = await page.run(`top_().querySelector('.acc-list > section').innerText.replace(/\\s+/g, ' ')`);
      expect(everyday.startsWith('Everyday') && /Current account .*−€50\.00/.test(everyday), `the everyday reads ${everyday}`);
      await openAccount(page, 'Car loan');
      const loan = await text(page);
      expect(loan.includes('Nothing is owed on it.') && loan.includes('€25.00') && !loan.includes('−€25.00'), `the loan reads ${loan.slice(0, 300)}`);
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      await openAccount(page, 'Credit card');
      const card = await text(page);
      expect(card.includes('What is owed on it isn’t known') && !card.includes('comes off your net worth'), `the card reads ${card.slice(0, 300)}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts what is owed and in no total is never shown as money had', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await answered(page, /\/api\/accounts(\/[^/]+)?$/, `
        for (const a of data.accounts || [data]) {
          // Francs with no rate to add them up by, from a bank that gives what is owed as a plus.
          if (a.name !== 'Car loan' && a.name !== 'Credit card') continue;
          delete a.owes;
          delete a.converted;
          Object.assign(a, { why: 'no-rate', currency: 'CHF', balance: 620000 });
        }`);
      await openAccounts(page);
      const all = await rows(page);
      const line = (name) => all.find((r) => r.startsWith(name));
      expect(/−CHF\s6,200\.00$/.test(line('Car loan')), `the loan reads ${line('Car loan')}`);
      // Which way a card's balance runs is not told here, so it says that it may be owed.
      expect(line('Credit card').includes('Owed not known'), `the card reads ${line('Credit card')}`);
      await openAccount(page, 'Car loan');
      const figure = await page.run(`top_().querySelector('.deck-fig .fig').textContent`);
      expect(/^−CHF\s6,200\.00$/.test(figure), `the loan’s page reads ${figure}`);
      await back(page);
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      await openAccount(page, 'Credit card');
      expect((await text(page)).includes('What is owed on it isn’t known.'), `the card reads ${(await text(page)).slice(0, 300)}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts a card with what is owed not known shows no zero on its own page', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await answered(page, /\/api\/accounts(\/[^/]+)?$/, `
        for (const a of data.accounts || [data]) {
          if (a.name !== 'Credit card') continue;
          delete a.owes;
          delete a.converted;
          Object.assign(a, { why: 'card', balance: 0 });
        }`);
      await openAccounts(page);
      await openAccount(page, 'Credit card');
      const card = await page.run(`top_().querySelector('.deck-fig').textContent`);
      expect(card.includes('isn’t known') && !card.includes('0.00'), `the card reads ${card}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts a month’s bar keeps the focus when the page reads again', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openAccounts(page);
      await openAccount(page, 'Rainy day');
      await page.run(`{ const bar = top_().querySelector('.am-bars button'); window.was = bar; bar.focus(); budget.stack.at(-1).again(); }`);
      await page.until(`!window.was.isConnected`, 'the page drawn again');
      expect(await page.run(`document.activeElement.dataset.go === window.was.dataset.go`), 'the focus is lost');
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts an account’s page says how long ago its balance was read', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openAccounts(page);
      await openAccount(page, 'Rainy day');
      const head = await page.run(`top_().querySelector('.deck-head').textContent`);
      expect(/Updated .*(ago|just now|on )/.test(head), `the card is headed ${head}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts a card with what is owed not known is named under the figure', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await answered(page, /\/api\/accounts$/, `data.left_out = [{ id: 'x', name: 'Credit card', why: 'card' }];`);
      await openAccounts(page);
      const card = await page.run(`top_().querySelector('.deck-in').textContent`);
      expect(card.includes('Without Credit card.'), `the card reads ${card}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts what a row says under its name is all there on a narrow phone, the day of an old figure with it', async () => {
      // The rows on show that say less than they hold, and how many were looked at.
      const cut = (page, rows) =>
        page.run(`(() => {
          const said = [...${rows}.querySelectorAll('.dk-words')];
          return { seen: said.length, cut: said.filter((el) => el.scrollWidth > el.clientWidth || el.scrollHeight > el.clientHeight).map((el) => el.textContent) };
        })()`);
      const whole = async (page, rows, where) => {
        const found = await cut(page, rows);
        expect(found.seen > 1 && !found.cut.length, `${where} cuts ${quoted(found)}`);
      };
      for (const width of [320, 390]) {
        const page = await open(dev.address, { ...phone, width });
        await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup') && !!document.querySelector('.sw-list button')`, 'the home');
        await page.settled();
        for (const view of ['worth', 'savings', 'investments']) {
          await page.run(`budget.deck.to('${view}')`);
          await page.until(`budget.deck.id === '${view}' && !budget.deck.moving`, `the ${view} view`);
          await whole(page, `document.querySelector('.sw-panel.here ul').closest('.sw-panel')`, `${view} at ${width}`);
        }
        await openAccounts(page);
        await whole(page, `top_()`, `Accounts at ${width}`);
        await finished(page);
      }
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts an investment with a typed price says the day it was set on its row', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup') && !!document.querySelector('.sw-list button')`, 'the home');
      await page.settled();
      const said = (name) =>
        page.run(`[...document.querySelector('.sw-panel.here ul').closest('.sw-panel').querySelectorAll('button.sw-line')].find((r) => r.querySelector('.t b').textContent === ${quoted(name)}).querySelector('.dk-words').textContent`);
      await page.run(`budget.deck.to('investments')`);
      await page.until(`budget.deck.id === 'investments' && !budget.deck.moving`, 'the investments view');
      const typed = await said('Samplecoin');
      expect(typed === '0.085 units at €61,200.00, set on 15 Jan', `the typed one says ${quoted(typed)}`);
      const looked = await said('Maple Bond Fund');
      expect(looked === '42 units', `a looked up one says ${quoted(looked)}`);
      await finished(page);
    }),
  );

  const bars = (page) => page.run(`[...top_().querySelectorAll('.am-bars button')].map((b) => b.getAttribute('aria-label'))`);

  await withState('swipe', '', (dev) =>
    check('accounts an account’s page draws the months the server counted, and pressing one says its two sums', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      // What the server counted over every row, which the first page of rows need not hold.
      await answered(page, /\/entries$/, `data.months = [{ month: '2026-12', in: 100, out: 0 }, { month: '2027-01', in: 123456, out: 700 }, { month: '2027-02', in: 0, out: 0 }];`);
      await openAccount(page, 'Rainy day');
      expect((await bars(page)).join('|') === 'December: in €1.00, out €0.00|January: in €1,234.56, out €7.00|February: in €0.00, out €0.00', `the bars read ${await bars(page)}`);
      await page.run(`top_().querySelectorAll('.am-bars button')[1].click()`);
      const said = await page.run(`top_().querySelector('.am-said').innerText.replace(/\\s+/g, ' ')`);
      expect(said.includes('January') && said.includes('€1,234.56') && said.includes('€7.00'), `pressed, it reads ${said}`);
      await finished(page);
    }),
  );

  await withState('swipe', '', (dev) =>
    check('accounts an account with no months from the server draws none, and one month draws its pair and its two sums', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await answered(page, /\/entries$/, `if (window.one) data.months = [{ month: '2027-02', in: 100, out: 700 }]; else delete data.months;`);
      for (const one of [false, true]) {
        await page.run(`window.one = ${one}`);
        await openAccount(page, 'Rainy day');
        expect(await page.run(`!!top_().querySelector('.list button.buy')`), 'the rows are not there');
        if (one) {
          expect((await bars(page)).join('|') === 'February: in €1.00, out €7.00', `the bars of one month read ${await bars(page)}`);
          const said = await page.run(`top_().querySelector('.am-said').innerText.replace(/\\s+/g, ' ')`);
          expect(said.includes('February') && said.includes('€1.00') && said.includes('€7.00'), `beside the one pair it reads ${said}`);
        } else expect(await page.run(`!top_().querySelector('.am')`), 'bars are drawn from no months');
        await back(page);
        await page.until(`heading_() === 'Accounts'`, 'Accounts');
        await page.settled();
      }
      await finished(page);
    }),
  );

  await withState('swipe', 'sam', (dev) =>
    check('accounts a member who sees back a month is shown the bars of the month on show', async () => {
      const page = await open(dev.address, phone);
      await openAccounts(page);
      await openAccount(page, 'Main account');
      const got = await bars(page);
      expect(got.length === 1 && got[0].startsWith('February:'), `the bars read ${quoted(got)}`);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', async (dev) => {
    await check('accounts make each date format once, and write times in the zone chosen last', async () => {
      const page = await open(dev.address, phone);
      const got = await page.run(`(() => {
        const Real = Intl.DateTimeFormat;
        let made = 0;
        Intl.DateTimeFormat = function (...args) {
          made++;
          return new Real(...args);
        };
        for (let i = 1; i <= 50; i++) kit.day('2027-02-10', { day: 'numeric', era: 'short' });
        const days = made;
        const at = '2027-02-10T23:30:00Z';
        const read = (zone) => (kit.setZone(zone), [kit.clock(at), kit.localDay(at)].join(' '));
        const zones = [read('Asia/Almaty'), read('Europe/Dublin'), read('Asia/Almaty')];
        Intl.DateTimeFormat = Real;
        return { days, zones };
      })()`);
      expect(got.days === 1, `${got.days} formats were made for 50 dates of one kind`);
      expect(got.zones.join() === '04:30 2027-02-11,23:30 2027-02-10,04:30 2027-02-11', `the times read ${got.zones}`);
      await finished(page);
    });
  });
}
