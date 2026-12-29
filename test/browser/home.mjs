import { canExpire, expire } from './expired.mjs';

export default async function home(helpers) {
  const { withState, everyLook, check, open, phone, computer, finished, fits, expect, tap, type, snap, quoted, settleSheet, ask, asJson, holdKey, openNewestPurchaseSheet, sheetOpen, inSettings, pickDay, dayFrom, pause } = helpers;

  await withState('usual', '', async (dev) => {
    await check('home loads with no console error', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('home pulled to refresh while told the sign-in ran out goes to sign in, once', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`void kit.api('PATCH', '/api/people/1', {}).catch((failure) => kit.toast(kit.words(failure)))`);
      await page.until(`!!document.querySelector('#toast.on')?.textContent.includes('sign-in has run out')`, 'the message');
      await expire(page, 'all');
      const loads = page.loads;
      // What a pull does.
      await page.run(`document.querySelector('button.sync').click()`);
      await page.until(() => page.loads > loads, 'the page to load again');
      await pause(1500);
      expect(page.loads === loads + 1, `the page loaded ${page.loads - loads} times`);
      await finished(page, ['403']);
    });

    await check('home does not load over and over where only the bank refresh is refused', async () => {
      // Every page loaded finds its figures due, asks the bank for them and is refused.
      const page = await open(dev.address, phone, false, (page) => page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `{ const send = window.fetch; window.fetch = async (url, options) => {
          if (url === '/api/refresh') return new Response('', { status: 403 });
          const answer = await send(url, options);
          if (!String(url).startsWith('/api/period')) return answer;
          const body = await answer.json();
          return new Response(JSON.stringify({ ...body, due: true, nextTry: undefined }), answer);
        }; }`,
      }));
      await pause(3000);
      expect(page.loads <= 2, `the page loaded ${page.loads} times`);
      await finished(page, ['403']);
    });
  });

  await withState('usual', '', async (dev) => {
    const toast = `document.querySelector('#toast.on')`;
    const says = (page, text) => page.until(`!!${toast}?.textContent.includes(${quoted(text)})`, `the message “${text}”`);
    const signIn = (page) => page.run(`[...${toast}.querySelectorAll('button')].find((b) => b.textContent === 'Sign in').click()`);
    const told = (page) => page.run(`kit.toast(kit.words(new kit.Failure('signed-out')))`);
    const loadsOnce = async (page, loads) => {
      await page.until(() => page.loads > loads, 'the page to load again');
      await pause(700);
      expect(page.loads === loads + 1, `the page loaded ${page.loads - loads} times`);
    };

    await check('home the message that the sign-in ran out has a button that signs in', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await told(page);
      await says(page, 'Your sign-in has run out.');
      const text = await page.run(`${toast}.textContent`);
      expect(text === 'Your sign-in has run out.Sign in', `it says “${text}”`);
      const loads = page.loads;
      await signIn(page);
      await loadsOnce(page, loads);
      await finished(page);
    });

    await check('home Sign in says what would be lost before it loads the page', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`void document.getElementById('app').appendChild(document.createElement('form')).setAttribute('data-changed', '')`);
      await told(page);
      const loads = page.loads;
      await signIn(page);
      await says(page, 'will lose what is not saved');
      await pause(500);
      expect(page.loads === loads, 'the page was loaded over what was typed');
      await signIn(page);
      await loadsOnce(page, loads);
      await finished(page);
    });

    await check('home Sign in after a pull takes an unsaved note along', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Corner Grocer');
      // Signed out until the page is loaded again, which loses this.
      await page.run(`void (window.fetch = () => Promise.resolve(new Response('', { status: 403 })))`);
      await page.run(`document.querySelector('#sheet textarea.notefield').focus()`);
      await page.send('Input.insertText', { text: 'Milk' });
      await page.run(`document.activeElement.blur()`);
      await page.until(`!!document.querySelector('#sheet .edits > .unsaved')?.textContent.includes('run out')`, 'the note refused');
      await page.run(`budget.shut({ whole: true })`);
      await page.until(`!document.querySelector('#sheet .panel')`, 'the sheet shut');
      await page.run(`document.querySelector('button.sync').click()`);
      await says(page, 'Not saved yet. Your sign-in has run out.');
      const loads = page.loads;
      await signIn(page);
      await loadsOnce(page, loads);
      await page.until(
        `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === 'Milk')))`,
        'the note to be saved after signing in',
      );
      await finished(page);
    });

    // A real press, which counts as the person's own and moves the focus as theirs would.
    const press = async (page) => {
      await page.until(`!!${toast}?.querySelector('button')`, 'the button');
      await pause(600);
      const at = await page.run(`(() => { const r = ${toast}.querySelector('button').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
      for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, ...at, button: 'left', clickCount: 1 });
    };
    const saved = (page, note) => page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((read) => read.period.days.some((d) => d.purchases.some((p) => p.note === ${quoted(note)})))`,
      'the note to be saved after signing in',
    );
    // A purchase's sheet, signed out until the page is loaded again, with a note being typed.
    // answer is what a request then gets.
    const typing = async (answer = `Promise.resolve(new Response('', { status: 403 }))`, note = 'Milk') => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Corner Grocer');
      await page.run(`void (window.fetch = () => ${answer})`);
      await told(page);
      await page.run(`document.querySelector('#sheet textarea.notefield').select()`);
      await page.send('Input.insertText', { text: note });
      return page;
    };

    for (const [how, answer, note] of [
      ['still being typed', undefined, 'Bread'],
      ['left and not answered yet', `new Promise((done) => setTimeout(done, 1500, new Response('', { status: 403 })))`, 'Eggs'],
    ]) {
      await check(`home one press on Sign in takes a note ${how}`, async () => {
        const page = await typing(answer, note);
        if (answer) await page.run(`document.activeElement.blur()`);
        const loads = page.loads;
        await press(page);
        await loadsOnce(page, loads);
        await saved(page, note);
        await finished(page);
      });
    }

    await check('home Sign in warns where a note’s save is never answered', async () => {
      const page = await typing(`new Promise(() => {})`);
      const loads = page.loads;
      await press(page);
      await says(page, 'will lose what is not saved');
      expect(page.loads === loads, 'the page was loaded over the note');
      await finished(page);
    });

    await check('home Sign in pressed again after its warning asks nothing more', async () => {
      const page = await typing();
      let asked = false;
      page.browser.listeners.add(({ sessionId, method }) => {
        if (sessionId !== page.sessionId || method !== 'Page.javascriptDialogOpening') return;
        asked = true;
        page.send('Page.handleJavaScriptDialog', { accept: true }).catch(() => {});
      });
      // Something else typed, which no press can carry.
      await page.run(`void document.getElementById('app').appendChild(document.createElement('form')).setAttribute('data-changed', '')`);
      const loads = page.loads;
      await press(page);
      await says(page, 'will lose what is not saved');
      await press(page);
      await loadsOnce(page, loads);
      expect(!asked, 'the browser asked whether to leave');
      await finished(page);
    });

    await check('home a name still being typed is not loaded over, and Sign in says it would be lost', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`{
        const holder = document.body.appendChild(document.createElement('div'));
        holder.style.cssText = 'position: fixed; top: 0; z-index: 99';
        kit.editInPlace({ holder, value: 'Alex', own: 'Alex', label: 'Name', save: () => Promise.reject(new kit.Failure('signed-out')), back: () => null });
      }`);
      await page.send('Input.insertText', { text: 'Kim' });
      await page.run(`void (window.fetch = () => Promise.resolve(new Response('', { status: 403 })))`);
      const loads = page.loads;
      await page.run(`void budget.reread()`);
      await pause(700);
      expect(page.loads === loads, 'a read loaded the page over the name');
      await told(page);
      await pause(600);
      // A real press, which would take the focus from the field where the button let it.
      const at = await page.run(`(() => { const r = ${toast}.querySelector('button').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
      for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, ...at, button: 'left', clickCount: 1 });
      await says(page, 'will lose what is not saved');
      expect(page.loads === loads, 'the page was loaded over the name');
      expect((await page.run(`document.activeElement.value`)) === 'Kim', 'the name is not in its field');
      await finished(page);
    });

    await check('home figures that cannot load for the sign-in have a Sign in button', async () => {
      const page = await open(dev.address, phone, false, (page) => page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `{ const send = window.fetch; window.fetch = async (url, options) =>
          String(url).startsWith('/api/period') ? new Response('', { status: 403 }) : send(url, options); }`,
      }));
      await page.until(`document.querySelector('#app .btn.white')?.textContent === 'Sign in'`, 'the button');
      const text = await page.run(`document.getElementById('app').textContent`);
      expect(!text.includes('Reload the page'), 'it says to reload the page');
      const loads = page.loads;
      await page.run(`document.querySelector('#app .btn.white').click()`);
      await loadsOnce(page, loads);
      await finished(page, ['403']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('home a key held down on a purchase presses once, whatever that opens or closes', async () => {
      const page = await open(dev.address, computer);
      await page.settled();
      await openNewestPurchaseSheet(page, 'City Trams');
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await page.until(`!!document.querySelector('#sheet .catpick .search')?.offsetParent`, 'the categories');
      await page.run(`document.querySelector('#sheet .catpick .search').focus()`);
      await page.send('Input.insertText', { text: 'Held' });
      await page.until(`!!document.querySelector('#sheet .catadd')`, 'the way to add it');
      await holdKey(page, 'Enter', 900);
      await page.settled();
      expect(await page.run(`!!document.querySelector('#sheet .catsave')`), 'the form for a new category is gone');
      const { categories } = await asJson(page, '/api/period?ago=0');
      expect(!categories.some((c) => c.name === 'Held'), 'a category was added that nobody confirmed');
      await page.run(`document.querySelector('#sheet .shut').focus()`);
      await holdKey(page, 'Enter', 1500);
      expect(!(await sheetOpen(page)), 'the purchase closed is open again');
      await openNewestPurchaseSheet(page, 'City Trams');
      const pulls = await page.run(`(document.querySelector('#sheet .shut').click(), [budget.canPull(), document.getElementById('sheet').hidden])`);
      expect(quoted(pulls) === quoted([true, false]), `as the sheet closes, [a pull is taken, the sheet is gone] is ${quoted(pulls)}`);
      await finished(page);
    });
  });

  // ---- the menu

  const openMenu = async (page) => {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    // A click with no pointer behind it is the keyboard's, which puts the focus on the first line.
    await page.run(`document.querySelector('button.me').click()`);
    await page.until(`!!byText_('[role=menuitem]', 'Plan')`, 'the menu');
  };
  // The person's own line carries their initial and name, so it is known by what it says under them.
  const NAMED = `((e) => (e.matches('.mn-you') ? e.querySelector('small') : e).textContent)`;
  const inMenu = `[...document.querySelectorAll('.menu:not([hidden]) [role=menuitem]')].map(${NAMED})`;

  await everyLook('home the menu runs from oneself to the pages looked at most, then the rest', 'several-accounts', 'sam', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openMenu(page);
    const lines = await page.run(inMenu);
    const wanted = ['Your profile', 'Plan', 'Goals', 'Limits', 'Trends', 'Accounts', 'Regular payments', 'Category rules'];
    expect(quoted(lines) === quoted(wanted), `the menu holds ${quoted(lines)}`);
    await snap(page, 'menu');
    await fits(page);
    await finished(page);
  });

  await withState('several-accounts', 'sam', async (dev) => {
    await check('home the menu is walked by the arrow keys past its lines', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openMenu(page);
      const press = (key) =>
        page.run(`document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: ${quoted(key)}, bubbles: true }))`);
      const focused = () => page.run(`(${NAMED})(document.activeElement)`);
      const walked = [await focused()];
      for (const key of ['ArrowDown', 'ArrowDown', 'ArrowUp', 'ArrowUp', 'ArrowUp']) {
        await press(key);
        walked.push(await focused());
      }
      const wanted = ['Your profile', 'Plan', 'Goals', 'Plan', 'Your profile', 'Category rules'];
      expect(quoted(walked) === quoted(wanted), `the focus went ${quoted(walked)}`);
      await finished(page);
    });
  });

  // ---- the menu while no account counts towards the budget

  const HEADINGS = { Accounts: 'Accounts', Plan: 'Plan', Goals: 'Goals', 'Your profile': 'Your profile', Settings: 'Settings' };
  for (const [state, heading, lines] of [
    ['new-admin', 'to start', ['Your profile', 'Plan', 'Goals', 'Accounts', 'Settings']],
    ['new-member', 'Nearly ready', ['Your profile', 'Plan', 'Goals', 'Accounts']],
  ]) {
    await withState(state, '', async (dev) => {
      for (const size of [phone, computer]) {
        await check(`home with no budget keeps the menu of what works without one, ${state} at ${size.width} wide`, async () => {
          const page = await open(dev.address, size);
          const said = `document.querySelector('.first h2')?.textContent || ''`;
          await page.until(`(${said}).includes(${quoted(heading)})`, 'the screen');
          // A page of its own stands in for Goals: only the way there and back is checked here.
          await page.run(`budget.register('goals', () => budget.screen({ title: 'Goals', card: [], body: [] }))`);
          for (const item of lines) {
            await page.run(`document.querySelector('.first button.me').click()`);
            const shown = await page.run(inMenu);
            expect(quoted(shown) === quoted(lines), `the menu holds ${quoted(shown)}`);
            if (item === lines[0]) await snap(page, `no-budget-${state}`);
            await tap(page, '[role=menuitem]', item, 'document');
            await page.until(`heading_() === ${quoted(HEADINGS[item])}`, item);
            await page.settled();
            const text = await page.run('top_().innerText');
            expect(!text.includes('This didn’t'), `${item} reads ${text}`);
            await fits(page);
            await page.run(`top_().querySelector('button.backto').click()`);
            await page.until(`!document.querySelector('#app > .screen.over')`, 'the way back');
            expect((await page.run(said)).includes(heading), `back from ${item} it says ${await page.run(said)}`);
          }
          await finished(page);
        });
      }
    });
  }

  await withState('several-accounts', '', async (dev) => {
    await check('home gives the whole menu once an account starts to count', async () => {
      // The budget's figures are kept back until the check lets them through, as before any account counted.
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (window.counting_ || !String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
              const body = await answer.json();
              delete body.period;
              body.state = 'none';
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await page.until(`!!document.querySelector('.first button.me')`, 'the menu of a home with no budget');
      await page.run(`window.counting_ = true; document.dispatchEvent(new Event('visibilitychange'))`);
      await page.until(`!!document.querySelector('.cap button.me') && !document.querySelector('#home.new')`, 'the budget');
      await page.run(`document.querySelector('.cap button.me').click()`);
      const shown = await page.run(inMenu);
      expect(shown.includes('Trends') && shown.includes('Category rules'), `the menu holds ${quoted(shown)}`);
      await finished(page);
    });
  });

  // ---- what goals change on the main page

  // Changes what the server says of a period, from when the page's window.changed_ is set, or from the start.
  const changing = (address, change, { from = 'window.changed_', ago = 0 } = {}) =>
    open(address, phone, false, (page) =>
      page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const ask = window.fetch;
          window.fetch = async (...args) => {
            const answer = await ask(...args);
            if (!(${from}) || !String(args[0]?.url || args[0]).includes('/api/period?ago=${ago}')) return answer;
            const body = await answer.json();
            const period = body.period;
            ${change};
            return new Response(JSON.stringify(body), answer);
          };
        })()`,
      }),
    );
  const split = `[...document.querySelectorAll('.split > div')].map((row) =>
    row.querySelector('dt').textContent + ' ' + [...row.querySelectorAll('.n, .of')].map((e) => e.value ?? e.textContent).join(' ').trim())`;
  const dots = `(() => {
    const [picture, item] = ['.cap button.me', '.cap .menu .goals'].map((s) => document.querySelector(s));
    const dot = (e) => getComputedStyle(e, '::after').content !== 'none';
    return [dot(picture), picture.getAttribute('aria-label'), dot(item), item.getAttribute('aria-label')];
  })()`;

  await withState('goals-main-next', '', async (dev) => {
    await check('home goals mark the picture and the menu and give next week’s budget, only while the answer says so', async () => {
      const page = await changing(dev.address, 'delete period.now.goalsWaiting; delete period.now.nextBudget');
      await page.settled();
      const marked = await page.run(dots);
      const wanted = [true, 'Your menu, goals waiting', true, 'Goals, waiting'];
      expect(quoted(marked) === quoted(wanted), `with something waiting the marks are ${quoted(marked)}`);
      const rows = await page.run(split);
      const three = ['This week’s budget €122.60 of €135', 'Extra, on top of the budget €112.40', 'In goals €465.00', 'Next week’s budget €102.85'];
      expect(quoted(rows) === quoted(three), `the figures read ${quoted(rows)}`);
      await page.run(`window.changed_ = true; document.dispatchEvent(new Event('visibilitychange'))`);
      await page.until(`!document.querySelector('.acct.waiting') && document.querySelectorAll('.split > div').length === 3`, 'the marks and the line to go');
      const gone = await page.run(dots);
      expect(quoted(gone) === quoted([false, 'Your menu', false, null]), `with nothing waiting the marks are ${quoted(gone)}`);
      await finished(page);
    });
  });

  await withState('goals-overspent', '', async (dev) => {
    await check('home goals never show saved money as there to spend once the balance is below it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const rows = await page.run(split);
      const wanted = ['This week’s budget €27.00 over €135', 'Extra −€25.00', 'In goals €465.00'];
      expect(quoted(rows) === quoted(wanted), `the figures read ${quoted(rows)}`);
      const sentence = `document.querySelector('.say').textContent.trim()`;
      const now = await page.run(sentence);
      expect(now.startsWith('€27.00 over this week’s budget. The new week starts'), `the week is told as ${now}`);
      await finished(page);

      const before = await changing(dev.address, 'period.saving = 1500; period.leftOver = 0', { from: true, ago: 1 });
      await before.settled();
      await before.run(`document.querySelector('.week .step button').click()`);
      await before.until(`document.querySelector('.week').dataset.tone === 'past' && !document.querySelector('.week.wait')`, 'last week');
      await before.until(`(${sentence}).endsWith('was spent')`, 'what is said of last week');
      const then = await before.run(sentence);
      expect(then === 'Everything but what was saved was spent', `last week is told as ${then}`);
      await finished(before);
    });
  });

  const share = (part) => `parseFloat(document.querySelectorAll('.week .bar i')[${part}].style.getPropertyValue('--v'))`;
  await withState('goals-main-next', '', async (dev) => {
    await check('home goals that take the whole budget leave what is spent of it over', async () => {
      // 50 spent of nothing, out of an extra of 100 and those 50.
      const none = 'period.budget = 0; period.saving = 13500; period.spent = 5000';
      const page = await changing(dev.address, `${none}; period.now.budgetLeft = 0; period.now.extra = 10000`, { from: true });
      await page.settled();
      const extra = await page.run(share(1));
      expect(Math.round(extra) === 67, `extra fills ${extra}% of the bar`);
      await finished(page);

      const before = await changing(dev.address, `${none}; period.leftOver = -5000`, { from: true, ago: 1 });
      await before.settled();
      await before.run(`document.querySelector('.week .step button').click()`);
      await before.until(`document.querySelector('.week').dataset.tone === 'past' && !document.querySelector('.week.wait')`, 'last week');
      const shares = [await before.run(share(0)), await before.run(share(1))];
      expect(quoted(shares) === quoted([0, 100]), `what was left and what went over fill ${shares}% of the bar`);
      await before.run(`document.querySelector('#home').scrollTop = 999`);
      await before.until(`!document.querySelector('.cap h1').getAnimations().length && document.querySelector('.cap.tight h1').getBoundingClientRect().bottom < 35`, 'the title clear of the amount');
      await finished(before);
    });

    await check('home a budget removed after goals saved from it leaves no bar to share out, and names what is outside goals', async () => {
      const removed = 'period.budget = null; period.saving = 13500; period.spent = 5000';
      const page = await changing(dev.address, `${removed}; period.now.budgetLeft = 0; period.now.extra = 10000`, { from: true });
      await page.settled();
      const extra = await page.run(share(1));
      expect(extra === 0 && (await page.run(`!!document.querySelector('.week .bar.ground')`)), `extra fills ${extra}% of the bar`);
      const rows = await page.run(split);
      expect(rows[0] === 'Outside goals €100.00', `the rows are ${quoted(rows)}`);
      await finished(page);
    });
  });

  // ---- search, and the details of what it finds

  const rows = `[...top_().querySelectorAll('.srch-list button.buy')]`;
  const search = async (page, words) => {
    if ((await page.run('heading_()')) !== 'Search') {
      await page.until(`!!document.querySelector('button.lookup')`, 'the page');
      await page.run(`document.querySelector('button.lookup').click()`);
      await page.until(`heading_() === 'Search'`, 'Search');
    }
    await type(page, '#search-q', words);
    await page.until(
      `${rows}.length > 0 && ${rows}.every((row) => row.querySelector('b').textContent === ${quoted(words)})`,
      `what was found for ${words}`,
    );
    return page.run(`${rows}.map((row) => row.textContent)`);
  };
  const openFound = async (page, words) => {
    await search(page, words);
    await page.run(`${rows}[0].click()`);
    await page.until(`!document.getElementById('sheet').hidden`, 'the details');
    await settleSheet(page);
  };
  const shut = async (page) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
  };
  const offered = `(() => {
    const sheet = document.getElementById('sheet');
    return {
      rename: !!sheet.querySelector('[aria-label="Rename merchant"]'),
      leaveOut: !!sheet.querySelector('#exclude-switch'),
      onlyThis: sheet.textContent.includes('Only this one'),
      note: !!sheet.querySelector('textarea'),
      receipt: sheet.textContent.includes('Add a receipt'),
      line: sheet.querySelector('.kindline').textContent,
    };
  })()`;

  await everyLook('home search finds what the shared budget does not count, and names every account', 'several-accounts', 'sam', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    for (const [words, account] of [['Foxglove Travel', 'Dollar savings'], ['Green Basket', 'Main account']]) {
      const found = await search(page, words);
      expect(found.every((row) => row.includes(account)), `${words} is shown as ${quoted(found)}, without ${account}`);
    }
    await type(page, '#search-q', '');
    await page.until(`new Set(${rows}.map((row) => row.querySelector('b').textContent)).size > 3`, 'everything');
    await snap(page, 'search');
    await fits(page);
    await finished(page);
  });

  await everyLook('home the details of a private transaction offer only what changes it alone', 'several-accounts', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openFound(page, 'Birch Pharmacy');
    const own = await page.run(offered);
    const wanted = { rename: false, leaveOut: false, onlyThis: true, note: true, receipt: true, line: 'From Current account' };
    expect(quoted(own) === quoted(wanted), `a private transaction offers ${quoted(own)}`);
    await snap(page, 'private-details');
    await tap(page, 'button.catbtn', 'Category', `document.getElementById('sheet')`);
    await snap(page, 'private-category');
    await tap(page, 'label.way', 'Groceries', `document.getElementById('sheet')`);
    await page.until(`document.querySelector('#sheet .catbtn small').textContent.startsWith('Groceries')`, 'the new category');
    await page.until(`${rows}[0].textContent.includes('Groceries')`, 'the row to say it');
    await shut(page);

    await openFound(page, 'City Trams');
    const shared = await page.run(offered);
    expect(shared.rename && shared.leaveOut && !shared.onlyThis, `a counted transaction offers ${quoted(shared)}`);
    await fits(page);
    await finished(page);
  });

  await withState('several-accounts', '', async (dev) => {
    // rewrite opens a page on which what one of the server's answers holds is changed first.
    const rewrite = (path, change) =>
      open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (!String(args[0]?.url || args[0]).includes(${quoted(path)})) return answer;
              const body = await answer.json();
              ${change};
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );

    await check('home search shows an amount that has no rate in its own currency', async () => {
      const page = await rewrite('/api/search', `for (const row of body.rows) row.currency = { code: 'GBP', decimals: 2 }`);
      await page.settled();
      const [row] = await search(page, 'Birch Pharmacy');
      expect(row.includes('£18.60'), `the row reads ${row}`);
      await finished(page);
    });

    await check('home search does not say since when once it finds older transactions of other accounts', async () => {
      // The rows on the page are all recent; only the server knows what the total reaches back to.
      const said = async (older) => {
        const page = await rewrite('/api/', `if (body.people) body.trackFrom = '2026-01-01'; if (body.rows) body.older = ${older}`);
        await page.settled();
        await search(page, 'Green Basket');
        const lines = await page.run(`top_().querySelector('.deck-head small').textContent + ' / ' + top_().querySelector('.srch-line span').textContent`);
        await finished(page);
        return lines;
      };
      const whole = await said(false);
      expect(whole.includes('since') && whole.includes('/  spent · 2 transactions since'), `with nothing older it says ${whole}`);
      const older = await said(true);
      expect(!older.includes('since'), `with older private ones it says ${older}`);
    });
  });

  // ---- what a refresh takes away

  await withState('usual', '', async (dev) => {
    // A home page whose answers say what window.said_ makes of them, read again by hand.
    const listing = async (motion) => {
      const page = await changing(
        dev.address,
        `Object.assign(body, { access: [], unusable: [], missing: [] }); window.said_?.(body)`,
        { from: 'true' },
      );
      if (motion) await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: motion }] });
      await page.settled();
      return page;
    };
    const say = (page, change) => page.run(`window.said_ = (body) => { ${change} }; budget.reread()`);
    const bought = `document.querySelectorAll('.list .buy[data-k]').length`;
    const ghosts = `document.querySelectorAll('.list .ghost').length`;
    const warned = `[...document.querySelectorAll('.notice .warn b')].map((b) => b.textContent)`;
    const ending = (days) => `body.access = [{ bank: 'Example Bank', connection: 1, daysLeft: ${days}, ended: false }];`;
    const lost = (name) => `body.unusable = [${quoted(name)}];`;
    // Takes purchases from the newest end, and a day with them once it has none left, as the server would.
    const drop = (n) => `for (let left = ${n}; left; left--) {
      const [day] = body.period.days;
      day.purchases.shift();
      if (!day.purchases.length) body.period.days.shift();
    }`;

    await check('home motion a purchase that went leaves no ghost once the list settles', async () => {
      const page = await listing();
      const before = await page.run(bought);
      // The later in the day it is, the more purchases today has.
      const today = await page.run(`budget.view.page.period.days[0].purchases.length`);
      // Within the list, which the part above it may move.
      const place = (at) => page.run(`(() => {
        const box = (of) => document.querySelector(of).getBoundingClientRect();
        const [row, list] = [box('${at}'), box('.list')];
        return [Math.round(row.x - list.x), Math.round(row.y - list.y)];
      })()`);
      await page.until(`!document.querySelector('.list').getAnimations({ subtree: true }).length`, 'the list to arrive');
      const stood = await place('.list .buy');
      await say(page, drop(today));
      const fades = await place('.list .ghost .buy');
      const left = await page.run(`(() => {
        const all = [...document.querySelectorAll('.list .ghost')];
        return all.map((g) => [g.inert, g.ariaHidden, g.querySelectorAll('[data-k]').length, !!g.querySelector('.day')]);
      })()`);
      expect(quoted(fades) === quoted(stood), `it stood at ${quoted(stood)} and fades at ${quoted(fades)}`);
      // They were all of their day, so its heading goes too.
      const wanted = [[true, 'true', 0, true], ...Array(today).fill([true, 'true', 0, false])];
      expect(quoted(left.sort()) === quoted(wanted.sort()), `what is left of them is ${quoted(left)}`);
      await say(page, drop(today + 1));
      const fading = await page.run(ghosts);
      expect(fading && fading <= today + 2, `${fading} ghosts, with those of the list before`);
      await page.until(`!${ghosts}`, 'the ghosts to go');
      expect((await page.run(bought)) === before - today - 1, `of ${before} purchases ${await page.run(bought)} are listed`);
      await finished(page);
    });

    await check('home motion a notice folds away without a jump, and the one that stays keeps focus', async () => {
      const page = await listing();
      await say(page, ending(3) + lost('Savings'));
      await page.until(`!document.querySelector('.notice .folding')`, 'both notices');
      await page.run(`window.kept_ = [...document.querySelectorAll('.notice button')].at(-1); kept_.focus()`);
      const tops = await page.run(`new Promise((done) => {
        const at = () => document.querySelector('.listtop').getBoundingClientRect().top;
        const seen = [at()];
        const look = () => {
          seen.push(at());
          if (document.querySelectorAll('.notice > *').length > 1) requestAnimationFrame(look);
          else done(seen);
        };
        window.said_ = (body) => { ${lost('Savings')} };
        budget.reread().then(look);
      })`);
      const whole = tops[0] - tops.at(-1);
      const step = Math.max(...tops.slice(1).map((top, i) => Math.abs(top - tops[i])));
      expect(whole > 40 && step < whole * 0.75, `the list went up ${whole}, ${step} of it in one frame`);
      await say(page, lost('Holiday'));
      const stays = await page.run(`[document.activeElement === kept_, kept_.isConnected]`);
      expect(quoted(stays) === quoted([true, true]), `focused and there: ${quoted(stays)}`);
      const said = await page.run(warned);
      expect(said.length === 1 && said[0].startsWith('Holiday'), `the notices read ${quoted(said)}`);
      await say(page, ending(1) + lost('Holiday'));
      await page.until(`!document.querySelector('.notice .folding')`, 'the notice that came');
      const back = await page.run(warned);
      expect(back.length === 2 && back[0].includes('tomorrow'), `the notices read ${quoted(back)}`);
      await finished(page);
    });

    await check('home motion reduced, what goes is gone at once', async () => {
      const page = await listing('reduce');
      await say(page, ending(3));
      await say(page, drop(1));
      const left = await page.run(
        `new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done([${ghosts}, document.querySelector('.notice').children.length]))))`,
      );
      expect(quoted(left) === quoted([0, 0]), `still there, ghosts and notices: ${quoted(left)}`);
      await finished(page);
    });
  });

  // ---- the names people give their accounts and cards

  await withState('several-accounts', '', async (dev) => {
    await check('home a row and its details show the names and the icon given to the account and the card', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const bought = (await asJson(page, '/api/search?q=Green%20Basket')).rows.find((row) => row.way.kind === 'card');
      const account = (await asJson(page, '/api/accounts')).accounts.find((one) => one.name === bought.account);
      // A comma and markup, to be shown as typed.
      const [named, card] = ['Bills, <b>rent</b>', 'Weekly food and household shop'];
      for (const [path, body] of [
        [`/api/accounts/${account.id}`, { name: named, icon: 'house' }],
        [`/api/cards/${bought.way.last4}`, { name: card }],
      ]) {
        const [status, answer] = await ask(page, 'PATCH', path, body);
        expect(status === 204, `${path} answered ${status} ${answer}`);
      }
      await search(page, 'Green Basket');
      const shown = await page.run(`(() => {
        const from = ${rows}[0].querySelector('small.from');
        return { name: from.textContent, icon: from.querySelector('svg').outerHTML === kit.accIcon('house').outerHTML };
      })()`);
      expect(shown.name === named && shown.icon, `the row names it ${quoted(shown)}`);
      await page.run(`${rows}[0].click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      await settleSheet(page);
      const paid = await page.run(`document.querySelector('#sheet .who').textContent`);
      expect(paid.includes(card) && paid.endsWith(bought.way.last4), `it was paid with ${quoted(paid)}`);
      await snap(page, 'named-details');
      await fits(page);
      await finished(page);
    });
  });

  await withState('setup-people', '', async (dev) => {
    await check('home setup lists a named card of a person by its name and digits', async () => {
      // Nobody has a card this early in setup, so the answer is given a person with one.
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (!String(args[0]?.url || args[0]).includes('/api/setup')) return answer;
              const body = await answer.json();
              body.settings.people.push({ id: 99, name: 'Robin', email: 'robin@example.com', lookBack: 'all' });
              body.settings.ways = [{ kind: 'card', last4: '1111', name: 'Food card', person: 99 }];
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await page.until(`document.body.innerText.includes('1111')`, 'the card');
      const listed = await page.run(`document.body.innerText`);
      expect(listed.includes('card Food card 1111'), `the people read ${quoted(listed)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('home on a phone on its side nothing lies under the notch or the home indicator', async () => {
      const page = await open(dev.address, { width: 844, height: 390 });
      await page.send('Emulation.setSafeAreaInsetsOverride', { insets: { left: 59, right: 59, bottom: 21 } });
      await page.settled();
      const clear = async (where, selectors) => {
        const out = await page.run(`${quoted(selectors)}.flatMap((selector) => {
          const found = [...document.querySelectorAll(selector)].filter((el) => el.getClientRects().length);
          if (!found.length) return [selector + ' is not there'];
          return found
            .map((el) => el.getBoundingClientRect())
            .filter((r) => r.left < 59 || r.right > innerWidth - 59)
            .map((r) => selector + ' ' + Math.round(r.left) + '-' + Math.round(r.right));
        })`);
        expect(!out.length, `${where}: ${out.slice(0, 6).join(', ')}`);
      };
      await clear('home', ['.cap h1', '.cap .me', '.sync', '.lookup', '.buy .av', '.buy em', '.day h3']);
      const pill = await page.run(`getComputedStyle(document.querySelector('.now')).bottom`);
      expect(pill === '43px', `the pill stands ${pill} from the bottom`);
      await page.run(`document.querySelector('button.me').click()`);
      await page.settled();
      await clear('the menu', ['.menu']);
      await page.run(`byText_('[role=menuitem]', 'Settings').click()`);
      await page.until(`!!top_().querySelector('button.row')`, 'the rows of Settings');
      await page.settled();
      await clear('Settings', ['.screen.over .backto', '.screen.over button.row > :first-child', '.screen.over button.row > :last-child']);
      await page.run(`budget.leave()`);
      await page.until(`!document.querySelector('.screen.over')`, 'home again');
      await page.run(`document.querySelector('.buy').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the sheet');
      await page.settled();
      await clear('the sheet', ['#sheet-title', '#sheet .shut', '#sheet .paid']);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('home a save under way keeps its button, turning, and takes no second press', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'every');
      await tap(page, 'button.row', 'Purchases since');
      await page.until(`heading_() === 'Purchases'`, 'the page of the first day');
      await pickDay(page, 'button[name=from]', await dayFrom(page, -3));
      await page.run(`(() => {
        window.sent_ = 0;
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (options?.method !== 'PUT') return send(url, options);
          sent_++;
          await new Promise((go) => (window.answer_ = go));
          return send(url, options);
        };
        top_().querySelector('.save').click();
      })()`);
      await pause(600);
      const look = () =>
        page.run(`(() => {
          const save = top_().querySelector('.save');
          return {
            opacity: getComputedStyle(save).opacity,
            label: getComputedStyle(save.querySelector('span')).opacity,
            turning: getComputedStyle(save, '::after').animationName,
            disabled: save.disabled,
          };
        })()`);
      const running = await look();
      expect(
        running.opacity === '1' && running.label === '0' && running.turning === 'spin' && running.disabled,
        `while saving the button is ${JSON.stringify(running)}`,
      );
      await page.run(`top_().querySelector('.save').click(); top_().querySelector('form').requestSubmit()`);
      expect((await page.run('sent_')) === 1, 'the save was sent twice');
      await page.run('answer_()');
      await page.until(`!top_().querySelector('.save') || top_().querySelector('.save.done')`, 'the save to be answered');
      await finished(page);
    });
  });

  // ---- what may still be spent

  // The week of the made-up household with the figures set by hand, so that each case reads exactly.
  const week = ({ budget = 20000, spent = 33767, left = 0, extra = 18733, saved = 0, pace = null, coming = 0 } = {}) =>
    `Object.assign(period, { budget: ${budget}, spent: ${spent}, leftOver: null, stillToCome: ${coming ? `{ amount: ${coming}, by: period.last, count: 1 }` : 'undefined'} });
     period.now = { balance: ${left + extra + saved}, booked: false, budgetLeft: ${left}, extra: ${extra}, pace: ${JSON.stringify(pace)}, saved: ${saved || 'undefined'} }`;
  const said = `document.querySelector('.say').textContent.trim()`;
  const toneOf = `document.querySelector('.week').dataset.tone`;
  const usePace = { kind: 'use-extra', runsOut: '', daysBefore: 0, amount: 13533 };

  await withState('usual', '', async (dev) => {
    const at = async (figures) => {
      const page = await changing(dev.address, week(figures), { from: 'true' });
      await page.settled();
      return page;
    };

    await check('home a week that is over says by how much, that Extra pays, and what it will come to', async () => {
      const page = await at({ pace: usePace });
      const line = await page.run(said);
      expect(/^€137\.67 over this week’s budget, paid from Extra\. At this pace, about €273 over by \S+/.test(line), `the sentence is ${line}`);
      const rows = await page.run(split);
      expect(quoted(rows) === quoted(['This week’s budget €137.67 over €200', 'Extra, on top of the budget €187.33']), `the rows are ${quoted(rows)}`);
      expect(await page.run(`!!document.querySelector('.split > .drained')`), 'the spent budget keeps a filled mark');
      await fits(page);
      await finished(page);
    });

    await check('home names one last day of the period in the pace and in what is still to come', async () => {
      for (const pace of [usePace, { ...usePace, kind: 'left' }]) {
        const extra = pace.kind === 'use-extra' ? {} : { spent: 5000, left: 15000 };
        for (const lastIsToday of [false, true]) {
          const page = await changing(dev.address, `${lastIsToday ? 'period.last = body.today;' : ''} ${week({ pace, coming: 340, ...extra })}`, { from: 'true' });
          await page.settled();
          const line = await page.run(said);
          const coming = (await page.run(split)).find((row) => row.startsWith('Still to come'));
          const day = coming.match(/^Still to come (?:by )?(\S+)/)[1];
          const wanted = pace.kind === 'left'
            ? new RegExp(`will be left (on )?${day}$`)
            : new RegExp(`over ${lastIsToday ? '' : 'by '}${day}$`);
          expect(wanted.test(line) && (!lastIsToday || day === 'today'), `the sentence is ${line}, the row ${coming}`);
          await finished(page);
        }
      }
    });

    await check('home a week that is over with no Extra says nothing of it, and lists what goals hold', async () => {
      const page = await at({ extra: 0, saved: 5000, pace: { kind: 'spent', runsOut: '', daysBefore: 0, amount: 0 } });
      const line = await page.run(said);
      expect(line.startsWith('€137.67 over this week’s budget.') && !line.includes('Extra'), `the sentence is ${line}`);
      const rows = await page.run(split);
      expect(quoted(rows) === quoted(['This week’s budget €137.67 over €200', 'In goals €50.00']), `the rows are ${quoted(rows)}`);
      await page.run(`document.querySelector('.split .saved button').click()`);
      await page.until(`heading_() === 'Goals'`, 'Goals');
      await finished(page);
    });

    await check('home what Extra and the budget do not cover is short, in the warning colour, and its row opens Regular payments', async () => {
      const page = await at({ spent: 19900, left: 100, extra: 100, coming: 340 });
      expect((await page.run(said)) === 'Short by €1.40', `the sentence is ${await page.run(said)}`);
      // What is to come is cut from the budget left and then from Extra, so nothing is drawn as free.
      const widths = await page.run(`[...document.querySelectorAll('.week .bar > i')].map((i) => Math.round(parseFloat(i.style.getPropertyValue('--v')) * 10) / 10)`);
      expect(quoted(widths) === quoted([0, 0, 1]), `free, Extra and what is to come fill ${widths}%`);
      expect((await page.run(toneOf)) === 'fast', 'the page is not orange');
      const rows = await page.run(split);
      expect(/^Still to come by \S+.* €3\.40$/.test(rows.at(-1)), `the rows are ${quoted(rows)}`);
      await page.run(`document.querySelector('.split .coming button').click()`);
      await page.until(`heading_() === 'Regular payments'`, 'Regular payments');
      await finished(page);
    });

    await check('home a bank that gives only the booked balance says so, and what is pending is a row of its own', async () => {
      const page = await changing(dev.address, `${week({ spent: 5000, left: 15000, extra: 2000 })}; period.now.booked = true; period.now.pending = 1840; period.now.balance += 1840`, { from: 'true' });
      await page.settled();
      expect((await page.run(`document.querySelector('.cap h1').textContent`)) === 'Booked balance', 'the figure does not say it is booked');
      const rows = await page.run(split);
      const wanted = ['This week’s budget €150.00 of €200', 'Extra, on top of the budget €20.00', 'Pending €18.40'];
      expect(quoted(rows) === quoted(wanted), `the rows are ${quoted(rows)}`);
      await finished(page);
    });

    await check('home says nothing of a budget used up, or one that has not come, that its row already says', async () => {
      const page = await at({ spent: 20000, left: 0, extra: 100, pace: { kind: 'budget-gone', runsOut: '', daysBefore: 0, amount: 0 } });
      expect((await page.run(said)) === '', `the sentence is ${await page.run(said)}`);
      await finished(page);
    });

    await check('home the shape of the page is as tall as what comes, so the list does not jump', async () => {
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            const held = new Promise((go) => (window.release_ = go));
            window.fetch = async (...args) => {
              if (String(args[0]?.url || args[0]).includes('/api/period?ago=0')) await held;
              return ask(...args);
            };
          })()`,
        }));
      await page.until(`!document.querySelector('.week.blank')`, 'the shape of the page');
      const top = `Math.round(document.querySelector('.paper').getBoundingClientRect().top)`;
      const waiting = await page.run(top);
      // Every frame from the answer on, as a list that leaps and glides back rests where it was.
      const frames = await page.run(`new Promise((done) => {
        const seen = [];
        const look = () => {
          seen.push(${top});
          if (seen.length < 90) requestAnimationFrame(look);
          else done(seen);
        };
        window.release_();
        requestAnimationFrame(look);
      })`);
      await page.settled();
      const loaded = await page.run(top);
      expect(Math.abs(loaded - waiting) <= 8, `the list stood at ${waiting} and stands at ${loaded}`);
      const strayed = frames.filter((at) => at < Math.min(waiting, loaded) - 8 || at > Math.max(waiting, loaded) + 8);
      expect(!strayed.length, `on its way from ${waiting} to ${loaded} the list was at ${strayed.slice(0, 5)}`);
      await finished(page);
    });

    await check('home with no budget says so, shows no Extra, and takes the admin to set one', async () => {
      const page = await at({ budget: null, spent: 4200, extra: 56313 });
      expect((await page.run(said)) === 'No budget yet', `the sentence is ${await page.run(said)}`);
      const rows = await page.run(split);
      expect(quoted(rows) === quoted(['Spent this week €42.00']), `the rows are ${quoted(rows)}`);
      await page.run(`document.querySelector('.setit').click()`);
      await page.until(`heading_() === 'Budget'`, 'the budget');
      await finished(page);
    });

    await check('home the figures stand at their values from the first frame, never at nothing', async () => {
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            window.seen_ = [];
            new MutationObserver((records) => {
              for (const { target, oldValue } of records) {
                if (target.matches('.week .big, .split .n')) window.seen_.push(oldValue, target.getAttribute('aria-label'));
              }
            }).observe(document, { subtree: true, attributeFilter: ['aria-label'], attributeOldValue: true });
          })()`,
        }));
      await page.settled();
      const seen = await page.run(`window.seen_.filter((value) => value !== null)`);
      expect(seen.length && seen.every((value) => /[1-9]/.test(value)), `the figures read ${quoted(seen)}`);
      await finished(page);
    });

    await check('home a week that did not load says so, shows no amount, and loads on Try again', async () => {
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.down_ = true;
            window.fetch = async (...args) =>
              window.down_ && String(args[0]?.url || args[0]).includes('/api/period?ago=1') ? new Response('{}', { status: 500 }) : ask(...args);
          })()`,
        }));
      await page.settled();
      await page.run(`document.querySelector('.week .step button').click()`);
      await page.until(`!!document.querySelector('.week.broke .none h3')`, 'the failure');
      const [heading, amount] = await page.run(`[document.querySelector('.week.broke .none h3').textContent, getComputedStyle(document.querySelector('.big')).visibility]`);
      expect(heading === 'That week didn’t load' && amount === 'hidden', `it says ${heading}, the amount is ${amount}`);
      await page.run(`window.down_ = false; byText_('.none button', 'Try again').click()`);
      await page.until(`!document.querySelector('.week.broke, .week.wait') && !!document.querySelector('.list')`, 'the week');
      await finished(page, ['500']);
    });
  }, '2027-05-04');

  // Connected, with no account ticked yet, is not the same as no bank.
  for (const [state, heading, body, button] of [
    ['new-admin', 'Choose the accounts you spend from', 'Example Bank is connected.', 'Choose accounts'],
    ['new-member', 'Nearly ready', 'Alex still has to choose the accounts you spend from.', ''],
  ]) {
    await withState(state, '', async (dev) => {
      await check(`home a bank with nothing ticked asks for the choice of accounts, ${state}`, async () => {
        const page = await changing(dev.address, `body.unticked = true; body.banks = ${state === 'new-admin' ? "['Example Bank']" : '[]'}`, { from: 'true' });
        await page.until(`document.querySelector('.first h2')?.textContent === ${quoted(heading)}`, heading);
        const text = await page.run(`document.querySelector('.first').innerText`);
        expect(text.includes(body) && !text.includes('Connect '), `it reads ${text}`);
        expect((await page.run(`[...document.querySelectorAll('.first .btn')].map((b) => b.textContent).join()`)) === button, 'the buttons differ');
        await finished(page);
      });
    });
  }

  // Six hours old on waking, then read again: the line it gives way to is shorter than the one that fades.
  await withState('usual', '', async (dev) => {
    for (const [size, by] of [[phone, 'a finger'], [computer, 'a mouse']]) {
      await check(`home old figures give way on one line, and ask of ${by} only what it can do`, async () => {
        const page = await open(dev.address, size);
        await page.settled();
        await page.run(`(() => { const now = Date.now.bind(Date); window.ahead_ = 6 * 3600e3; Date.now = () => now() + window.ahead_; })()`);
        await page.until(`/^6 hours old/.test(document.querySelector('.sync > span').textContent)`, 'the age');
        const [said, drawn] = await page.run(`[document.querySelector('.sync > span').textContent, !!document.querySelector('.sync > span svg')]`);
        expect(by === 'a finger' ? /pull down to refresh/.test(said) && !drawn : !/pull/i.test(said) && drawn, `it says ${said}, picture ${drawn}`);
        const faded = await page.run(`new Promise((done) => {
          const age = document.querySelector('.sync');
          new MutationObserver((_, seen) => {
            const was = age.querySelector(':scope > .was');
            if (!was) return;
            seen.disconnect();
            done([was.scrollHeight, was.textContent]);
          }).observe(age, { childList: true });
          window.ahead_ = 0;
          budget.reread();
        })`);
        expect(faded[0] <= 24, `“${faded[1]}” fades ${faded[0]} px tall`);
        await finished(page);
      });
    }
  });

  await withState('new-admin', '', async (dev) => {
    await check('home does not call a bank connected whose access has ended', async () => {
      const page = await changing(dev.address, `body.unticked = true; body.banks = ['Sample Savings', 'Example Bank'];
        body.access = [{ bank: 'Sample Savings', connection: 2, ended: true, daysLeft: 0 }]`, { from: 'true' });
      await page.until(`document.querySelector('.first h2')?.textContent === 'Choose the accounts you spend from'`, 'the choice');
      const text = await page.run(`document.querySelector('.first').innerText`);
      expect(text.includes('Example Bank is connected.'), `it reads ${text}`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('home says which accounts are missing by its button, with no sentence about it', async () => {
      const page = await changing(dev.address, `Object.assign(body, { access: [], unusable: [], missing: ['Side money'] })`, { from: 'true' });
      await page.until(`!!document.querySelector('.notice .warn button')`, 'the line');
      const [said, button] = await page.run(`[document.querySelector('.notice .warn div').textContent, document.querySelector('.notice .warn button').textContent]`);
      expect(said === 'Side money isn’t in these figures yet' && button === 'Open Banks', `it says ${said}, ${button}`);
      await finished(page);
    });
  });

  // Back from an earlier week: the long title fades out as "Balance" arrives, and the age line returns.
  await withState('usual', '', async (dev) => {
    for (const [size, motion] of [[phone, 'no-preference'], [computer, 'no-preference'], [phone, 'reduce']]) {
      await check(`home back from a week, the title fades whole and the age line waits for it, at ${size.width}, motion ${motion}`, async () => {
        const page = await open(dev.address, size);
        await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: motion }] });
        await page.settled();
        await page.run(`document.querySelector('.week .step button').click()`);
        await page.until(`document.querySelector('.sync').hidden`, 'the week before');
        await page.settled();
        const [spill, opacity] = await page.run(`new Promise((done) => {
          const cap = document.querySelector('.cap');
          const age = cap.querySelector('.sync');
          const seen = [0];
          new MutationObserver((_, all) => {
            const was = cap.querySelector('h1 > .was');
            if (was) seen[0] = was.scrollWidth - was.clientWidth;
            if (!age.hidden && seen.length === 1) seen.push(Number(getComputedStyle(age).opacity));
            if (seen.length === 2 && cap.querySelector('h1 > span').textContent === 'Balance') (all.disconnect(), done(seen));
          }).observe(cap, { childList: true, subtree: true, attributes: true });
          document.querySelector('.week .step button:last-of-type').click();
        })`);
        expect(spill <= 0, `the old title is cut by ${spill} px`);
        expect(motion === 'reduce' ? opacity > 0.5 : opacity < 0.1, `the age line shows at opacity ${opacity}`);
        await finished(page);
      });
    }
  });
}
