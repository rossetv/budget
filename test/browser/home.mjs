export default async function home(helpers) {
  const { withState, everyLook, check, open, phone, computer, finished, fits, expect, tap, type, snap, quoted, settleSheet, ask, asJson } = helpers;

  await withState('usual', '', async (dev) => {
    await check('home loads with no console error', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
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
  const inMenu = `[...document.querySelector('.menu:not([hidden])').children].map((e) => e.tagName === 'HR' ? '-' : e.textContent)`;

  await everyLook('home the menu starts with Plan, apart from the rest, and leaves Accounts to the profile', 'several-accounts', 'sam', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openMenu(page);
    const lines = await page.run(inMenu);
    const wanted = ['Plan', '-', 'Trends', 'Regular payments', 'Limits', 'Category rules', '-', 'Your profile'];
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
      const focused = () => page.run(`document.activeElement.textContent`);
      const walked = [await focused()];
      for (const key of ['ArrowDown', 'ArrowDown', 'ArrowUp', 'ArrowUp', 'ArrowUp']) {
        await press(key);
        walked.push(await focused());
      }
      const wanted = ['Plan', 'Trends', 'Regular payments', 'Trends', 'Plan', 'Your profile'];
      expect(quoted(walked) === quoted(wanted), `the focus went ${quoted(walked)}`);
      await finished(page);
    });
  });

  // ---- the menu while no account counts towards the budget

  const HEADINGS = { Plan: 'Plan', 'Your profile': 'Your profile', Settings: 'Settings' };
  for (const [state, heading, lines] of [
    ['new-admin', 'to start', ['Plan', '-', 'Your profile', 'Settings']],
    ['new-member', 'Nearly ready', ['Plan', '-', 'Your profile']],
  ]) {
    await withState(state, '', async (dev) => {
      for (const size of [phone, computer]) {
        await check(`home with no budget keeps the menu of what works without one, ${state} at ${size.width} wide`, async () => {
          const page = await open(dev.address, size);
          const said = `document.querySelector('.first h2')?.textContent || ''`;
          await page.until(`(${said}).includes(${quoted(heading)})`, 'the screen');
          for (const item of lines.filter((line) => line !== '-')) {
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
      onlyThis: sheet.textContent.includes('only this transaction'),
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
    await page.until(`document.querySelector('#sheet .catbtn small').textContent === 'Groceries'`, 'the new category');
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
      expect(whole.includes('since') && whole.includes('/  2 transactions since'), `with nothing older it says ${whole}`);
      const older = await said(true);
      expect(!older.includes('since'), `with older private ones it says ${older}`);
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
}
