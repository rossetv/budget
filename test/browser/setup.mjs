// First setup, step by step, at a phone's size.
export default async function setup({ withState, check, open, finished, reload, phone, expect, quoted, tap, type, pickDay, pressKey, failRequests, fits, backWord, inSettings }) {
  const heading = (page, text) => page.until(`heading_() === ${quoted(text)}`, text);
  const has = (page, expression, what) => page.until(expression, what);

  // Each check gets a program of its own, as most of them move setup on.
  const inState = (state, name, work) =>
    withState(state, '', (dev) => check(`setup ${name}`, () => work(dev)));

  await inState('setup-claim', 'a refused code is cleared, and a selected one is typed over', async (dev) => {
    const page = await open(dev.address, phone);
    const CODE = `top_().querySelector('input[name=code]')`;
    await type(page, 'input[name=code]', 'AAAAAAAA');
    await page.run(`top_().querySelector('button[type=submit]').click()`);
    await has(page, `!!top_().querySelector('.wrong').textContent`, 'the refusal');
    await has(page, `${CODE}.value === ''`, 'the refused code to be cleared');
    await page.run(`${CODE}.focus()`);
    await page.send('Input.insertText', { text: 'bbbb' });
    await page.run(`${CODE}.select(); ${CODE}.dispatchEvent(new Event('select', { bubbles: true }));
      ${CODE}.dispatchEvent(new KeyboardEvent('keyup', { bubbles: true, key: 'a' }))`);
    await page.send('Input.insertText', { text: 'cd' });
    const value = await page.run(`${CODE}.value`);
    expect(value === 'CD', `typing over the selection left ${value}`);
    await finished(page, ['/api/setup/claim']);
  });

  await inState('setup-claim', 'a tab left behind moves on once the site has its admin', async (dev) => {
    const page = await open(dev.address, phone);
    await page.run(`kit.api('POST', '/api/setup/claim', { code: ${quoted(dev.code())} })`);
    await type(page, 'input[name=code]', dev.code());
    await page.run(`top_().querySelector('button[type=submit]').click()`);
    await heading(page, 'You’re the admin');
    await finished(page, ['/api/setup/claim']);
  });

  await inState('setup-claim', 'a code accepted before a reading that fails leaves a way on', async (dev) => {
    const page = await open(dev.address, phone);
    await type(page, 'input[name=code]', dev.code());
    await page.run(`window.real_ = window.fetch`);
    await failRequests(page, 'GET', '/api/setup');
    await page.run(`top_().querySelector('button[type=submit]').click()`);
    await heading(page, 'This didn’t load');
    await page.run(`window.fetch = window.real_`);
    await tap(page, 'button', 'Try again');
    await heading(page, 'You’re the admin');
    await finished(page);
  });

  await inState('setup-people', 'leaving once a person is added does not ask about changes', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await type(page, 'input[name=email]', 'kim@example.com');
    // Holds the page where it is between the save and its closing.
    await page.run(`const real = window.fetch;
      const held = new Promise((done) => (window.release_ = done));
      window.fetch = async (url, options) => {
        if (String(url).endsWith('/api/setup')) await held;
        return real(url, options);
      }`);
    await page.run(`top_().querySelector('form .btn.main').click()`);
    await has(page, `document.getElementById('toast').textContent.includes('Kim added')`, 'the person added');
    await pressKey(page, 'Escape');
    await heading(page, 'Who else can see it?');
    await page.run(`window.release_()`);
    await has(page, `!!byText_('button.row', 'Kim')`, 'the person listed');
    await finished(page);
  });

  await inState('setup-people', 'a save whose second reading fails is not called unsaved', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await type(page, 'input[name=email]', 'kim@example.com');
    await page.run(`window.real_ = window.fetch`);
    await failRequests(page, 'GET', '/api/setup');
    await page.run(`top_().querySelector('form .btn.main').click()`);
    await heading(page, 'This didn’t load');
    expect(!(await page.run(`document.getElementById('toast').textContent.includes('Not saved')`)), 'it says Not saved');
    await page.run(`window.fetch = window.real_`);
    await tap(page, 'button', 'Try again');
    await has(page, `!!byText_('button.row', 'Kim')`, 'the person added');
    await finished(page);
  });

  await inState('setup-people', 'leaving a person page with typed text asks first', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await pressKey(page, 'Escape');
    await has(page, `!!byText_('b', 'Discard your changes?')`, 'the question');
    await tap(page, 'button', 'Keep editing');
    expect((await page.run(`top_().querySelector('input[name=name]').value`)) === 'Kim', 'the name is gone');
    await page.run(`top_().querySelector('button.backto').click()`);
    await tap(page, 'button', 'Discard changes');
    await heading(page, 'Who else can see it?');
    await tap(page, 'button.row', 'Add a person');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, 'Who else can see it?');
    await finished(page);
  });

  await inState('setup-accounts', 'ticks not yet saved survive a reload, and are forgotten once saved', async (dev) => {
    const page = await open(dev.address, phone);
    const first = `top_().querySelector('input[type=checkbox]')`;
    await page.run(`${first}.click()`);
    await reload(page);
    await has(page, `!!top_()?.querySelector('input[type=checkbox]')`, 'the accounts');
    expect(await page.run(`${first}.checked`), 'the tick is gone');
    await tap(page, 'button.row', 'Connect another bank');
    await heading(page, 'Connect another bank');
    const step = await page.run(`top_().querySelector('.dots').getAttribute('aria-label')`);
    expect(step === 'Step 3 of 6', `another bank is ${step}`);
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, 'Which accounts do you spend from?');
    await tap(page, 'button', 'Continue');
    await page.until(`!!byText_('button.danger', 'Share') || heading_() === 'Track from when?'`, 'the question or the next step');
    if (await page.run(`!!byText_('button.danger', 'Share')`)) await tap(page, 'button.danger', 'Share');
    await heading(page, 'Track from when?');
    const kept = await page.run(`Object.keys(sessionStorage).filter((key) => key.startsWith('setup'))`);
    expect(!kept.length, `still kept: ${kept}`);
    await finished(page);
  });

  await inState('setup-budget-outside', 'one transfer from outside is offered, ready to use', async (dev) => {
    const page = await open(dev.address, phone);
    await heading(page, 'Is this your budget?');
    expect(await page.run(`!!byText_('button', 'Set it myself')`), 'no way to set it by hand');
    await tap(page, 'button', 'Use this');
    await heading(page, 'Everything is ready');
    await finished(page);
  });

  await inState('setup-budget-several', 'no account is told by the end of the bank’s own id', async (dev) => {
    const page = await open(dev.address, phone);
    await has(page, `!!top_().querySelector('input[name=transfer]')`, 'the transfers');
    const text = await page.run(`top_().textContent`);
    expect(text.includes('From Holidays') && !/d377|From Holidays,/.test(text), text);
    await finished(page);
  });

  await inState('setup-budget-none', 'a huge amount is called too large', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button', 'Set it myself');
    for (const amount of ['99999999999999999', '99 999 999 999']) {
      await type(page, 'input[name=amount]', amount);
      await tap(page, 'button', 'Use this budget');
      await has(page, `top_().querySelector('.wrong')?.textContent === 'That amount is too large.'`, `too large: ${amount}`);
    }
    await finished(page);
  });

  await inState('setup-budget-found', 'the wait for a first reading shows its bars', async (dev) => {
    const page = await open(dev.address, phone, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `const real = window.fetch;
          window.fetch = async (url, options) => {
            const answer = await real(url, options);
            if (!String(url).endsWith('/api/setup')) return answer;
            const body = await answer.json();
            body.settings.budget.looked = false;
            return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
          };`,
      }),
    );
    await heading(page, 'Looking for your budget');
    const widths = await page.run(`[...top_().querySelectorAll('.linebone')].map((b) => b.getBoundingClientRect().width)`);
    expect(widths.length === 3 && widths.every((w) => w > 80), `the bars are ${widths} wide`);
    await finished(page);
  });

  // Whether the message is there and lies over none of the buttons of the screen on top.
  const clear = (buttons) => `(() => {
    const said = document.getElementById('toast');
    if (!said.classList.contains('on') || said.getAnimations().some((a) => a.playState === 'running')) return false;
    const t = said.getBoundingClientRect();
    return [...document.querySelectorAll(${quoted(buttons)})].every((b) => {
      const r = b.getBoundingClientRect();
      return t.bottom <= r.top || t.top >= r.bottom || t.right <= r.left || t.left >= r.right;
    });
  })()`;

  // Whether the button is wholly in the window, with nothing over its middle.
  const inSight = (button) => `(() => {
    const el = ${button};
    const r = el.getBoundingClientRect();
    return r.top >= 0 && r.bottom <= innerHeight && el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
  })()`;
  const short = { width: 360, height: 480 };
  const GO = `byText_('button.btn.main', 'Go to')`;

  await inState('setup-bank', 'the way to the bank stays in sight, under no message', async (dev) => {
    const page = await open(`${dev.address}?connect=cancelled`, short);
    await has(page, `!!top_().querySelector('input[name=bank]')`, 'the banks');
    await page.run(`top_().querySelector('input[name=bank]').click()`);
    await has(page, inSight(GO), 'the button in sight');
    await has(
      page,
      `document.getElementById('toast').getBoundingClientRect().bottom <= ${GO}.getBoundingClientRect().top`,
      'the message above the button',
    );
    await fits(page);
    await finished(page);
  });

  await withState('usual', '', (dev) =>
    check('setup the way to another bank stays in sight in Settings', async () => {
      const page = await open(new URL('/', dev.address).href, short);
      await page.settled();
      await page.run(`document.querySelector('button.me').click()`);
      await tap(page, '[role=menuitem]', 'Settings', 'document');
      await tap(page, 'button.row', 'Connect another bank');
      await has(page, `!!top_().querySelector('input[name=bank]')`, 'the banks');
      await page.run(`top_().querySelector('input[name=bank]').click()`);
      await has(page, inSight(GO), 'the button in sight');
      await has(
        page,
        `${GO}.closest('.foot').getBoundingClientRect().bottom >= innerHeight - 1`,
        'no rows under the button',
      );
      await fits(page);
      await finished(page);
    }),
  );

  const sizes = [phone, { width: 390, height: 780 }, { width: 430, height: 932 }, { width: 1280, height: 800 }];
  await withState('usual', '', async (dev) => {
    for (const size of sizes) {
      await check(`setup a message on the way to another bank covers no button at ${size.width}x${size.height}`, async () => {
        const page = await open(new URL('/', dev.address).href, size);
        await page.settled();
        await page.run(`document.querySelector('button.me').click()`);
        await tap(page, '[role=menuitem]', 'Settings', 'document');
        await tap(page, 'button.row', 'Connect another bank');
        await has(page, `!!top_().querySelector('input[name=bank]')`, 'the banks');
        const said = async (list) => {
          await page.run(`kit.toast('Not approved. Nothing has changed.')`);
          await has(page, clear('.over .foot .btn, .over .backto'), `the message clear of the button and the way back, ${list}`);
        };
        await said('with the long list');
        await type(page, 'input.search', 'no such bank');
        await said('with an empty list');
        await finished(page);
      });
    }
  });

  await inState('setup-accounts', 'another bank starts with none ticked', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Connect another bank');
    await has(page, `!!top_().querySelector('input[name=bank]')`, 'the banks');
    expect(!(await page.run(`!!top_().querySelector('input[name=bank]:checked')`)), 'a bank is ticked already');
    await finished(page);
  });

  await inState('setup-accounts', 'each ticked account says whether it is shared', async (dev) => {
    const page = await open(dev.address, phone);
    const said = `[...top_().querySelectorAll('.way .hint')].map((e) => e.textContent.match(/Shared|Private/)?.[0] || '')`;
    const first = `top_().querySelector('input[type=checkbox]')`;
    const is = async (word, when) => {
      const words = await page.run(said);
      expect(words[0] === word && words.slice(1).every((w) => !w), `${when}: ${quoted(words)}`);
    };
    await is('', 'unticked');
    await page.run(`${first}.click()`);
    await is('Shared', 'ticked');
    await tap(page, 'button.btn.main', 'Continue');
    await tap(page, '.sure button', 'Not yet');
    await is('Shared', 'after Not yet, as the tick still means');
    await page.run(`${first}.click()`);
    await is('', 'the tick taken away');
    await page.run(`${first}.click()`);
    await is('Shared', 'ticked again');
    await finished(page);
  });

  await inState('setup-accounts', 'a ticked account that cannot count yet is not called shared', async (dev) => {
    const page = await open(dev.address, phone, false, (page) => page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `const real = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await real(url, options);
          if (!String(url).endsWith('/api/setup')) return answer;
          const body = await answer.json();
          const account = body.settings.banks[0].accounts[0];
          body.settings.people.push({ ...body.settings.people[0], id: 100, name: 'Sam', admin: false });
          Object.assign(account, { owner: 100, counts: false });
          return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
        };`,
    }));
    await has(page, `!!top_().querySelector('input[type=checkbox]')`, 'the accounts');
    await page.run(`top_().querySelector('input[type=checkbox]').click()`);
    const hint = await page.run(`top_().querySelector('.way .hint').textContent`);
    expect(hint.includes('It can count once everyone sees it.') && !hint.includes('Shared'), hint);
    await finished(page);
  });

  await inState('setup-tracking', 'an account that has come to count is not called private for an earlier Not yet', async (dev) => {
    const page = await open(dev.address, phone, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        // With no oldest entry yet, the page that asks where to track from reads again until there is one.
        source: `const real = window.fetch;
          window.fetch = async (url, options) => {
            if (!String(url).endsWith('/api/setup')) return real(url, options);
            const late = !!window.held_;
            window.asked_ ||= late;
            await window.held_;
            const body = await (await real(url, options)).json();
            body.earliest = '';
            window.landed_ ||= late;
            return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
          };`,
      }),
    );
    const accounts = 'Which accounts do you spend from?';
    const said = `[...top_().querySelectorAll('.way .hint')].map((e) => e.textContent.match(/Shared|Private/)?.[0] || '')`;
    await heading(page, 'Track from when?');
    await page.run(`void (window.held_ = new Promise((done) => (window.release_ = done)))`);
    await has(page, `window.asked_`, 'the page to read again');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, accounts);
    await page.run(`top_().querySelectorAll('input[type=checkbox]')[1].click()`);
    await tap(page, 'button.btn.main', 'Continue');
    await tap(page, '.sure button', 'Not yet');
    expect((await page.run(said))[1] === 'Shared', `after Not yet: ${quoted(await page.run(said))}`);
    // Shared from another tab, which the late answer brings here.
    await page.run(`(() => {
      const [first, second] = [...top_().querySelectorAll('input[type=checkbox]')].map((box) => box.value);
      return kit.api('PUT', '/api/accounts', { accounts: [first, second], confirm: [second], was: [first] });
    })()`);
    await page.run(`window.release_()`);
    await has(page, `window.landed_`, 'the late answer');
    await tap(page, 'button.row', 'Connect another bank');
    await heading(page, 'Connect another bank');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, accounts);
    const words = await page.run(said);
    expect(words[1] === 'Shared', `an account that counts: ${quoted(words)}`);
    await finished(page);
  });

  await inState('setup-accounts', 'a bank with no accounts has no heading', async (dev) => {
    const page = await open(dev.address, phone, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `const real = window.fetch;
          window.fetch = async (url, options) => {
            const answer = await real(url, options);
            if (!String(url).endsWith('/api/setup')) return answer;
            const body = await answer.json();
            body.settings.banks.unshift({ ...body.settings.banks[0], accounts: [] });
            return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
          };`,
      }),
    );
    await has(page, `!!top_().querySelector('input[type=checkbox]')`, 'the accounts');
    const headings = await page.run(`top_().querySelectorAll('h2').length`);
    expect(headings === 1, `${headings} bank headings`);
    await finished(page);
  });

  await inState('setup-people', 'a person’s page names the way back, and removing lists only what they have', async (dev) => {
    const page = await open(dev.address, phone);
    const lead = `top_().querySelector('.lead')`;
    const added = async (name, card) => {
      await tap(page, 'button.row', 'Add a person');
      await type(page, 'input[name=name]', name);
      await type(page, 'input[name=email]', `${name.toLowerCase()}@example.com`);
      if (card) await type(page, 'input[name=last4]', card);
      await page.run(`top_().querySelector('form .btn.main').click()`);
      await has(page, `document.querySelectorAll('#app .screen').length === 1 && !!byText_('button.row', '${name}')`, `${name} listed`);
    };
    const question = async (name) => {
      await tap(page, 'button.row', name);
      await tap(page, 'button.quiet', `Remove ${name}`);
      await has(page, `!!top_().querySelector('.sure:not([hidden])')`, 'the question');
      const text = await page.run(`top_().querySelector('.sure:not([hidden])').textContent`);
      await tap(page, '.sure button', 'Keep');
      await page.run(`top_().querySelector('button.backto').click()`);
      await heading(page, 'Who else can see it?');
      return text;
    };
    await added('Kim');
    await tap(page, 'button.row', 'Add a person');
    expect((await backWord(page)) === 'People', `the way back says ${await backWord(page)}`);
    expect((await page.run(`${lead}.querySelector('h1')?.textContent`)) === 'Add a person', 'no title in the header');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, 'Who else can see it?');
    const bare = await question('Kim');
    expect(bare === 'Remove Kim?KeepRemove', bare);
    await added('Lee', '4321');
    const carded = await question('Lee');
    expect(carded === 'Remove Lee? Their card becomes yours.KeepRemove', carded);
    await finished(page);
  });

  await inState('setup-people', 'removing says what was added since the page was read', async (dev) => {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await type(page, 'input[name=email]', 'kim@example.com');
    await page.run(`top_().querySelector('form .btn.main').click()`);
    await has(page, `document.querySelectorAll('#app .screen').length === 1 && !!byText_('button.row', 'Kim')`, 'Kim listed');
    await tap(page, 'button.row', 'Kim');
    // Kim has since signed in and planned something.
    await page.run(`const real = window.fetch;
      window.fetch = async (url, options) => {
        const answer = await real(url, options);
        if (!String(url).endsWith('/api/setup')) return answer;
        const body = await answer.json();
        for (const person of body.settings.people) if (person.name === 'Kim') person.keeps = true;
        return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
      }`);
    await tap(page, 'button.quiet', 'Remove Kim');
    await has(page, `!!top_().querySelector('.sure:not([hidden])')`, 'the question');
    const text = await page.run(`top_().querySelector('.sure:not([hidden])').textContent`);
    expect(text === 'Remove Kim? Their plan and what they keep by hand are deleted.KeepRemove', text);
    await finished(page);
  });

  const SIGNED_OUT = `new Response('', { status: 403 })`;
  await inState('setup-claim', 'a code refused for the sign-in has a Sign in button under it', async (dev) => {
    const page = await open(dev.address, phone);
    await type(page, 'input[name=code]', 'AAAAAAAA');
    await page.run(`void (window.fetch = () => Promise.resolve(${SIGNED_OUT}))`);
    await page.run(`top_().querySelector('button[type=submit]').click()`);
    await has(page, `!!byText_('.wrong button', 'Sign in')`, 'the button');
    const text = await page.run(`top_().querySelector('.wrong').textContent`);
    expect(text === 'Your sign-in has run out. Sign in', text);
    await finished(page);
  });

  await inState('setup-people', 'a page that cannot load for the sign-in has a Sign in button', async (dev) => {
    const page = await open(dev.address, phone, false, (page) => page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `{ const send = window.fetch; window.fetch = async (url, options) =>
        String(url).endsWith('/api/setup') ? ${SIGNED_OUT} : send(url, options); }`,
    }));
    await has(page, `!!byText_('button', 'Sign in')`, 'the button');
    const text = await page.run(`top_().textContent`);
    expect(!text.includes('Reload the page') && !text.includes('Try again'), text);
    const loads = page.loads;
    await tap(page, 'button', 'Sign in');
    await has(page, () => page.loads > loads, 'the page to load again');
    await finished(page, ['403']);
  });

  // The question about removing Kim, who by then has what with(kim, admin) adds to what the server says.
  async function removing(dev, goals, accounts) {
    const page = await open(dev.address, phone);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await type(page, 'input[name=email]', 'kim@example.com');
    await page.run(`top_().querySelector('form .btn.main').click()`);
    await has(page, `document.querySelectorAll('#app .screen').length === 1 && !!byText_('button.row', 'Kim')`, 'Kim listed');
    await tap(page, 'button.row', 'Kim');
    await page.run(`{
      const real = window.fetch;
      let kim, admin;
      window.fetch = async (url, options) => {
        const answer = await real(url, options);
        const json = (body) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
        if (String(url).endsWith('/api/goals')) return json({ goals: ${goals} });
        if (!String(url).endsWith('/api/setup')) return answer;
        const body = await answer.json();
        kim = body.settings.people.find((person) => person.name === 'Kim').id;
        admin = body.settings.people.find((person) => person.admin).id;
        body.settings.banks = [{ name: 'Sample Bank', accounts: (${accounts}).map((counts) => ({ owner: kim, counts })) }];
        return json(body);
      };
    }`);
    await tap(page, 'button.quiet', 'Remove Kim');
    await has(page, `!!top_().querySelector('.sure:not([hidden])')`, 'the question');
    const text = await page.run(`top_().querySelector('.sure:not([hidden])').textContent`);
    await finished(page);
    return text;
  }

  await inState('setup-people', 'removing says that goals only theirs become yours', async (dev) => {
    const text = await removing(dev, '[{ owners: [kim] }, { owners: [admin, kim] }]', '[]');
    expect(text === 'Remove Kim? Goals that are only theirs become yours.KeepRemove', text);
  });

  await inState('setup-people', 'removing says nothing of goals shared with another', async (dev) => {
    const text = await removing(dev, '[{ owners: [admin, kim] }]', '[]');
    expect(text === 'Remove Kim? KeepRemove' || text === 'Remove Kim?KeepRemove', text);
  });

  await inState('setup-people', 'removing speaks of their accounts in one sentence', async (dev) => {
    const text = await removing(dev, '[]', '[true, true, false, false]');
    expect(text === 'Remove Kim? 4 accounts come back to you, 2 without their notes, receipts and categories.KeepRemove', text);
  });

  await inState('setup-tracking', 'another bank given up on leads back to the accounts and their ticks', async (dev) => {
    const page = await open(dev.address, phone);
    const first = `top_().querySelector('input[type=checkbox]')`;
    const accounts = 'Which accounts do you spend from?';
    const away = async () => {
      await tap(page, 'button.row', 'Connect another bank');
      await heading(page, 'Connect another bank');
      // As the bank sends back someone who chose not to approve.
      await page.run(`history.replaceState(null, '', '?connect=cancelled')`);
      await reload(page);
      await heading(page, accounts);
    };
    await heading(page, 'Track from when?');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, accounts);
    await away();
    const was = await page.run(`${first}.checked`);
    await page.run(`${first}.click()`);
    await away();
    expect((await page.run(`${first}.checked`)) !== was, 'the tick is gone');
    await finished(page);
  });

  await inState('setup-tracking', 'the way back from the budget leads to where to count from, as answered', async (dev) => {
    const page = await open(dev.address, phone);
    const picked = `top_().querySelector('[name=tracking]:checked').value`;
    await heading(page, 'Track from when?');
    expect((await page.run(picked)) === 'month', 'another start than this month is picked before any answer');
    // Not everything the bank gives, which is what shows picked where nothing was saved.
    await page.run(`top_().querySelector('[name=tracking][value=day]').click()`);
    await pickDay(page, 'button[name=from]', '2026-11-05');
    await page.run(`top_().querySelector('button[type=submit]').click()`);
    await has(page, `heading_() !== 'Track from when?'`, 'the budget');
    await page.run(`top_().querySelector('button.backto').click()`);
    await heading(page, 'Track from when?');
    expect((await page.run(picked)) === 'day', 'the answer saved is not the one picked');
    expect((await page.run(`top_().querySelector('[name=from]').value`)) === '2026-11-05', 'the day saved is not the one shown');
    await finished(page);
  });

  await inState('setup-budget-outside', 'a message covers neither of two buttons', async (dev) => {
    const page = await open(`${dev.address}?connect=cancelled`, short);
    await heading(page, 'Is this your budget?');
    await has(page, clear('#app .step .btn, #app .step .quiet'), 'the message clear of the buttons');
    await finished(page);
  });

  for (const size of [short, { width: 360, height: 640 }, phone, { width: 1280, height: 640 }]) {
    await inState('new-admin', `a message does not cover the way to the bank on Home at ${size.width}x${size.height}`, async (dev) => {
      const page = await open(new URL('/?connect=cancelled', dev.address).href, size);
      await has(page, clear('#home .first button'), 'the message clear of the buttons');
      await finished(page);
    });
  }

  await inState('new-admin', 'on a computer a message over a page above Home stands clear of the way back', async (dev) => {
    const page = await open(dev.address, { width: 1280, height: 640 });
    await inSettings(page);
    await has(page, `!!top_().querySelector('.backto')`, 'Settings');
    await page.run(`kit.toast('Not approved. Nothing has changed.')`);
    await has(page, clear('.over .backto, .over h1'), 'the message clear of the way back and the title');
    await finished(page);
  });

  await inState('setup-people', 'the question about leaving keeps each answer on one line', async (dev) => {
    const page = await open(dev.address, short);
    await tap(page, 'button.row', 'Add a person');
    await type(page, 'input[name=name]', 'Kim');
    await pressKey(page, 'Escape');
    await has(page, `!!byText_('button.danger', 'Discard changes')`, 'the question');
    const lines = await page.run(`(() => {
      const words = document.createRange();
      words.selectNodeContents(byText_('button.danger', 'Discard changes').querySelector('span'));
      return words.getClientRects().length;
    })()`);
    expect(lines === 1, `Discard changes takes ${lines} lines`);
    await finished(page);
  });

  // On a computer the button follows its step, lower with every person added.
  for (const [width, height] of [[1280, 800], [1440, 740], [1280, 720]]) {
    await inState('setup-people', `a message never lies over Continue at ${width}x${height}`, async (dev) => {
      const page = await open(dev.address, { width, height });
      for (const [i, name] of ['Kim', 'Lee', 'Max', 'Noa'].entries()) {
        await tap(page, 'button.row', 'Add a person');
        await type(page, 'input[name=name]', name);
        await type(page, 'input[name=email]', `${name.toLowerCase()}@example.com`);
        await page.run(`top_().querySelector('form .btn.main').click()`);
        const listed = `document.querySelectorAll('#app .screen').length === 1 && !!byText_('button.row', '${name}')`;
        await has(page, listed, `${name} listed`);
        if (i % 2) {
          // With enough people the button is below the fold, so it is measured where scrolling brings it.
          await page.run(`[top_(), ...top_().querySelectorAll('*')].forEach((e) => (e.scrollTop = e.scrollHeight))`);
          await has(page, clear('#app .step .btn.main'), `the message clear of the button with ${i + 1} added`);
        }
      }
      await finished(page);
    });
  }

  await inState('setup-bank', 'on a computer a message stands clear of the pinned button', async (dev) => {
    const page = await open(`${dev.address}?connect=cancelled`, { width: 1280, height: 720 });
    await has(page, `!!top_().querySelector('input[name=bank]')`, 'the banks');
    await has(page, clear('#app .step .btn'), 'the message clear of the button');
    await finished(page);
  });
}
