// The browser's own Back, Forward and reload, the addresses of pages, and leaving a page with something unsaved.
export default async function back({
  withState, check, open, finished, reload, phone, expect, tap, type, quoted, pause, asJson, failRequests, sheetOpen, titleOf, toastText,
  openNewestPurchaseSheet,
}) {
  const pages = (page) => page.run(`budget.stack.map(({ name, id }) => name + (id == null ? '' : ':' + id)).join('/')`);
  // Where the app is, once the browser's history says the same.
  const shows = (page, path, sheet = 0) =>
    page.until(
      `budget.stack.map(({ name, id }) => name + (id == null ? '' : ':' + id)).join('/') === ${quoted(path)}
        && !!document.querySelector('#sheet .panel:not([data-leaving])') === !!${sheet}
        && history.state?.n === budget.stack.length + ${sheet}
        && decodeURIComponent(location.hash) === ${quoted(path && `#/${path}`)}`,
      `“${path}”${sheet ? ' with a sheet' : ''}`,
    ).catch(async (err) => {
      throw new Error(`${err.message}; it is on “${await pages(page)}” at ${await page.run('location.hash + " " + JSON.stringify(history.state)')}`);
    });
  const goBack = (page) => page.run('history.back()');
  const at = (dev, address) => new URL(dev.address).origin + '/' + address;
  const ready = (page) => page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the figures');
  const opened = async (dev, address = '') => {
    const page = await open(address ? at(dev, address) : dev.address, phone);
    await ready(page);
    return page;
  };
  const push = (page, ...path) => page.run(path.map(([name, id]) => `budget.push(${quoted(name)}, ${JSON.stringify(id)})`).join(';'));
  // Three levels down, on a budget being added.
  async function toNewBudget(page) {
    await page.run('budget.askHouse()');
    await push(page, ['settings'], ['budgets'], ['budget', 'new']);
    await shows(page, 'settings/budgets/budget:new');
  }
  const change = (page) => type(page, 'input[name=amount]', '500');
  const QUESTION = 'Discard your changes?';
  const asked = async (page) => {
    await page.until(`document.querySelector('#sheet .panel:not([data-leaving]) #sheet-title')?.textContent === ${quoted(QUESTION)}`, 'the question');
  };
  // Holds the next request of a method until held_() lets it go.
  const hold = (page, method, pathEnd) =>
    page.run(`(() => {
      const send = window.fetch;
      window.fetch = async (url, options) => {
        if (options?.method === ${quoted(method)} && String(url).endsWith(${quoted(pathEnd)})) await new Promise((go) => (window.held_ = go));
        return send(url, options);
      };
    })()`);
  const tapAlert = (page, address) =>
    page.run(`navigator.serviceWorker.dispatchEvent(new MessageEvent('message', { data: { open: location.origin + ${quoted(address)} } }))`);

  await withState('usual', '', async (dev) => {
    await check('back goes one page at a time, and forward comes in again', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      for (const path of ['settings/budgets', 'settings', '']) {
        await goBack(page);
        await shows(page, path);
      }
      await page.run('history.forward()');
      await shows(page, 'settings');
      await finished(page);
    });

    await check('back the app’s own ways back leave no dead entries', async () => {
      const page = await opened(dev);
      const before = await page.run('history.length');
      for (let i = 0; i < 3; i++) {
        await push(page, ['trends']);
        await shows(page, 'trends');
        await page.run('budget.leave()');
        await shows(page, '');
      }
      expect((await page.run('history.length')) === before + 1, 'opening and leaving a page piled up entries');
      await toNewBudget(page);
      await page.run('budget.pop(); budget.pop()');
      await shows(page, 'settings');
      await goBack(page);
      await shows(page, '');
      await finished(page);
    });

    await check('back closes a sheet and nothing else, and forward does not bring it again', async () => {
      const page = await opened(dev);
      await push(page, ['trends']);
      await page.run(`budget.ask({ heading: 'Sure?', body: '', yes: 'Yes', no: 'No', act: async () => {} })`);
      await shows(page, 'trends', 1);
      await goBack(page);
      await shows(page, 'trends');
      await page.run('history.forward()');
      await pause(300);
      await shows(page, 'trends');
      await goBack(page);
      await shows(page, '');
      await finished(page);
    });

    await check('back asks before changes are lost, stays for Keep editing and goes for Discard', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      await change(page);
      await goBack(page);
      await asked(page);
      await shows(page, 'settings/budgets/budget:new', 1);
      // Another Back answers as the sheet's close does.
      await goBack(page);
      await shows(page, 'settings/budgets/budget:new');
      await goBack(page);
      await asked(page);
      await tap(page, 'button', 'Keep editing', 'document');
      await shows(page, 'settings/budgets/budget:new');
      expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === '500', 'what was typed is gone');
      await goBack(page);
      await asked(page);
      await tap(page, 'button', 'Discard changes', 'document');
      await shows(page, 'settings/budgets');
      await goBack(page);
      await shows(page, 'settings');
      await finished(page);
    });

    await check('back a page loaded again is there again, over the pages it was opened from', async () => {
      const page = await opened(dev);
      await push(page, ['settings'], ['budgets']);
      await shows(page, 'settings/budgets');
      await reload(page);
      await shows(page, 'settings/budgets');
      expect((await page.run('heading_()')) === 'Budget', `it shows ${await page.run('heading_()')}`);
      await goBack(page);
      await shows(page, 'settings');
      await goBack(page);
      await shows(page, '');
      await finished(page);
    });

    await check('back the budget opened from Settings is still there when the page is loaded again', async () => {
      const page = await opened(dev);
      await push(page, ['settings'], ['budget', 'current']);
      await shows(page, 'settings/budget:current');
      await reload(page);
      await shows(page, 'settings/budget:current');
      await finished(page);
    });

    await check('back the address of what is not there opens Home', async () => {
      for (const address of ['#/settings/bank:99999', '#/nothing', '#/constructor', '#/whose', '#/plan/plan-line:gone', '#/%zz']) {
        const page = await opened(dev, address);
        await shows(page, '');
        expect(!(await toastText(page)), `${address} says ${await toastText(page)}`);
        await finished(page);
      }
    });

    await check('back an id in an address is escaped', async () => {
      const first = await opened(dev);
      const account = (await asJson(first, '/api/accounts')).accounts[0].id;
      await finished(first);
      // Who sees opens by its row, which is looked for by the id in the address.
      const under = `accounts/account:${account}`;
      for (const [address, ...paths] of [[`#/${under}/sees:%22`, under, 'accounts', ''], ['#/trends:%22', 'trends:"', '']]) {
        const page = await opened(dev, address);
        for (const [i, path] of paths.entries()) {
          if (i) await goBack(page);
          await shows(page, path);
        }
        await finished(page);
      }
    });

    await check('back a save that never answers stops holding the page after a while', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      await change(page);
      await hold(page, 'POST', '/api/budgets');
      await page.until(`!top_().querySelector('.save').disabled`, 'Add to be ready');
      await page.until(`!!top_().querySelector('.note:not([hidden])')`, 'what the change would do');
      await page.run(`top_().querySelector('form').requestSubmit(); top_().querySelector('.sure .btn')?.click()`);
      await page.until('!!window.held_', 'the save to be out');
      await goBack(page);
      await pause(300);
      await shows(page, 'settings/budgets/budget:new');
      await page.run('{ const now = Date.now; Date.now = () => now() + 15000; }');
      await goBack(page);
      await asked(page);
      await tap(page, 'button', 'Discard changes', 'document');
      await shows(page, 'settings/budgets');
      await finished(page);
    });

    await check('back an alert tapped during a save that fails is dropped', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      await change(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (options?.method !== 'POST' || !String(url).endsWith('/api/budgets')) return send(url, options);
          await new Promise((go) => (window.held_ = go));
          return new Response('{"error":"internal"}', { status: 500, headers: { 'Content-Type': 'application/json' } });
        };
      })()`);
      await page.until(`!top_().querySelector('.save').disabled`, 'Add to be ready');
      await page.until(`!!top_().querySelector('.note:not([hidden])')`, 'what the change would do');
      await page.run(`top_().querySelector('form').requestSubmit(); top_().querySelector('.sure .btn')?.click()`);
      await page.until('!!window.held_', 'the save to be out');
      await tapAlert(page, '/#/regular');
      await pause(300);
      await page.run('held_()');
      await page.until(`!top_().querySelector('.save').disabled`, 'the save to fail');
      await goBack(page);
      await asked(page);
      await tap(page, 'button', 'Discard changes', 'document');
      await pause(300);
      await shows(page, 'settings/budgets');
      await finished(page);
    });

    await check('back an alert tapped over an open calendar closes it and goes to its page', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      await page.run(`top_().querySelector('[aria-haspopup=dialog]').click()`);
      await page.until(`!!top_().querySelector('[aria-haspopup=dialog][aria-expanded=true]')`, 'the calendar');
      await tapAlert(page, '/#/regular');
      await shows(page, 'regular');
      await finished(page);
    });

    await check('back a Settings page opened with slow settings shows the shape of Home meanwhile', async () => {
      const page = await open(at(dev, '#/settings'), phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `{
            const send = window.fetch;
            const failed = new Promise((_, no) => (window.fail_ = () => no(new TypeError('no answer'))));
            window.fetch = async (url, options) => {
              if (String(url).endsWith('/api/settings')) await failed;
              return send(url, options);
            };
          }`,
        }),
      );
      await page.until(`!document.querySelector('.week.blank')`, 'something to look at');
      await page.run('fail_()');
      await page.until(`!!byText_('button', 'Try again')`, 'Try again');
      await finished(page);
    });

    await check('back closing the app over changes asks first', async () => {
      const page = await opened(dev);
      const isGuarded = () =>
        page.run(`!dispatchEvent(new Event('beforeunload', { cancelable: true }))`);
      expect(!(await isGuarded()), 'it asks with nothing changed');
      await toNewBudget(page);
      await change(page);
      expect(await isGuarded(), 'it does not ask');
      await finished(page);
    });

    await check('back a tapped alert opens its page, asking first about changes', async () => {
      const page = await opened(dev);
      await tapAlert(page, '/#/limits');
      await shows(page, 'limits');
      await tapAlert(page, '/#/');
      await shows(page, '');
      await toNewBudget(page);
      await change(page);
      await tapAlert(page, '/#/regular');
      await asked(page);
      await tap(page, 'button', 'Keep editing', 'document');
      await shows(page, 'settings/budgets/budget:new');
      await tapAlert(page, '/#/regular');
      await asked(page);
      await tap(page, 'button', 'Discard changes', 'document');
      await shows(page, 'regular');
      await goBack(page);
      await shows(page, '');
      await finished(page);
    });

    await check('back a question says itself what went wrong, and no longer once it is tried again', async () => {
      const page = await opened(dev);
      await page.run(`{ let tries = 0; budget.ask({ heading: 'Remove it?', body: '', yes: 'Remove', no: 'Keep it',
        act: () => tries++ ? new Promise(() => {}) : Promise.reject(new kit.Failure('internal')) }); }`);
      const said = () => page.run(`document.querySelector('#sheet [role=alert]:not([hidden])')?.textContent || ''`);
      await tap(page, 'button', 'Remove', 'document');
      await page.until(`!!document.querySelector('#sheet [role=alert]:not([hidden])')?.textContent`, 'what went wrong');
      expect(await page.run(`!document.getElementById('toast').classList.contains('on')`), 'a message lies over the question');
      await tap(page, 'button', 'Remove', 'document');
      expect((await said()) === '', `it still says ${await said()}`);
      await finished(page);
    });

    await check('back the page behind a sheet has its full size once the window is wide', async () => {
      const page = await opened(dev);
      await page.run(`budget.ask({ heading: 'Sure?', body: '', yes: 'Yes', no: 'No', act: async () => {} })`);
      await page.until(`!!document.querySelector('#home.sunk')`, 'the page to sink');
      await page.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
      await page.until(`!document.querySelector('.sunk') && getComputedStyle(budget.home).transform === 'none'`, 'the page in full');
      await page.run('budget.shut()');
      await page.until(`document.getElementById('sheet').hidden && getComputedStyle(budget.home).transform === 'none'`, 'the sheet to go');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('back a change is not offered for discarding while it is being saved', async () => {
      const page = await opened(dev);
      await toNewBudget(page);
      await change(page);
      await hold(page, 'POST', '/api/budgets');
      await page.until(`!top_().querySelector('.save').disabled`, 'Add to be ready');
      await page.until(`!!top_().querySelector('.note:not([hidden])')`, 'what the change would do');
      await page.run(`top_().querySelector('form').requestSubmit(); top_().querySelector('.sure .btn')?.click()`);
      await page.until('!!window.held_', 'the save to be out');
      await goBack(page);
      await pause(300);
      await shows(page, 'settings/budgets/budget:new');
      await page.run('held_()');
      await shows(page, 'settings/budgets');
      expect(!(await sheetOpen(page)), 'a question is up over what was saved');
      await finished(page);
    });

    await check('back a rule being saved is not offered for discarding, and a tapped alert follows it', async () => {
      const page = await opened(dev);
      await push(page, ['rules']);
      await page.until(`!!top_().querySelector('#rule-new-contains')`, 'the form');
      await type(page, '#rule-new-contains', 'no purchase has this');
      await type(page, '#rule-new-category', await page.run(`top_().querySelector('#rule-new-category option:not([value=""])').value`));
      await hold(page, 'POST', '/api/rules');
      await page.run(`top_().querySelector('form.rl-form').requestSubmit()`);
      await page.until('!!window.held_', 'the save to be out');
      await goBack(page);
      await pause(300);
      expect(!(await sheetOpen(page)), 'it asks during the save');
      await shows(page, 'rules');
      await tapAlert(page, '/#/regular');
      await pause(300);
      expect(!(await sheetOpen(page)), 'it asks during the save');
      await page.run('held_()');
      await shows(page, 'regular');
      await finished(page);
    });

    await check('back a limit being saved is not offered for discarding, and nothing is once it is saved', async () => {
      const page = await opened(dev);
      await push(page, ['limits']);
      await page.until(`!!top_().querySelector('.lim-row')`, 'the limits');
      const id = await page.run(`top_().querySelector('.lim-row').dataset.go.split('/')[1]`);
      await page.run(`top_().querySelector('.lim-row').click()`);
      await type(page, '.lim-edit input', '37');
      await hold(page, 'PUT', `/api/limits/${id}`);
      await page.run(`top_().querySelector('.lim-edit').requestSubmit()`);
      await page.until('!!window.held_', 'the save to be out');
      await goBack(page);
      await pause(300);
      expect(!(await sheetOpen(page)), 'it asks during the save');
      await shows(page, 'limits');
      await page.run('held_()');
      await page.until(`!top_().querySelector('.lim-edit')`, 'the limit to be saved');
      await goBack(page);
      await shows(page, '');
      await finished(page);
    });
  });

  await withState('several-no-key', '', async (dev) => {
    await check('back a key being tried is not offered for discarding', async () => {
      const page = await opened(dev);
      await push(page, ['settings'], ['share-prices']);
      await page.until(`!!top_().querySelector('#price-key')`, 'the form');
      await type(page, '#price-key', 'example');
      await hold(page, 'PUT', '/api/price-key');
      await page.run(`top_().querySelector('form.pk-form').requestSubmit()`);
      await page.until('!!window.held_', 'the key to be out');
      await goBack(page);
      await pause(300);
      expect(!(await sheetOpen(page)), 'it asks while the key is tried');
      await shows(page, 'settings/share-prices');
      await page.run('held_()');
      await page.until(`top_().querySelector('#price-key').value === ''`, 'the key to be saved');
      await goBack(page);
      await shows(page, 'settings');
      await finished(page);
    });
  });

  await withState('disconnected-unread-admin', '', async (dev) => {
    await check('back Reconnect works again when the page is not left after all', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('button', 'Reconnect')`, 'the Reconnect button');
      // As when the browser asks whether to leave and is told no: the question is raised, and the page stays.
      await page.run(`(() => {
        addEventListener('beforeunload', (e) => e.preventDefault());
        const send = window.fetch;
        window.fetch = async (url, options) =>
          String(url).endsWith('/api/connect')
            ? new Response(JSON.stringify({ url: '#stays' }), { headers: { 'Content-Type': 'application/json' } })
            : send(url, options);
        window.button_ = byText_('button', 'Reconnect');
        button_.click();
      })()`);
      await page.until(`location.hash === '#stays' || button_.disabled`, 'the way to the bank');
      await pause(300);
      await page.run(`dispatchEvent(new Event('beforeunload', { cancelable: true }))`);
      await page.until(`!button_.disabled`, 'the button to work again');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('back a page that works on the one under it is there again too', async () => {
      const page = await opened(dev);
      const { accounts } = await asJson(page, '/api/accounts');
      const mine = accounts.find((a) => a.mine);
      await push(page, ['accounts'], ['account', mine.id]);
      await tap(page, 'button.row', 'Who sees this account');
      const path = `accounts/account:${mine.id}/sees`;
      await shows(page, path);
      await reload(page);
      await shows(page, path);
      await goBack(page);
      await shows(page, `accounts/account:${mine.id}`);
      await finished(page);
    });

    await check('back a thing being added is not offered for discarding while it is saved', async () => {
      const page = await opened(dev);
      await push(page, ['accounts'], ['add-asset']);
      await tap(page, 'label', 'Other');
      await page.until(`!!top_().querySelector('input[name=name]') || top_().querySelectorAll('form input:not([type=radio])').length === 2`, 'the form');
      await page.run(`(() => {
        const [name, amount] = top_().querySelectorAll('form input:not([type=radio])');
        for (const [field, value] of [[name, 'Bike'], [amount, '100']]) {
          field.value = value;
          field.dispatchEvent(new Event('input', { bubbles: true }));
        }
      })()`);
      await hold(page, 'POST', '/api/assets');
      await tap(page, 'button', 'Add it');
      await page.until('!!window.held_', 'the save to be out');
      await goBack(page);
      await pause(300);
      expect(!(await sheetOpen(page)), `it asks “${(await sheetOpen(page)) && (await titleOf(page))}”`);
      await page.run('held_()');
      await shows(page, 'accounts');
      await finished(page);
    });
  });

  await withState('several-accounts', 'sam', async (dev) => {
    await check('back a member at the address of the admin’s pages, or of an account not theirs to see, gets Home', async () => {
      for (const address of ['#/settings', '#/settings/budgets', '#/settings/person:1', '#/cards:1', '#/accounts/account:0000beef']) {
        const page = await opened(dev, address);
        await shows(page, '');
        await finished(page, ['404', '403']);
      }
      const page = await opened(dev, '#/accounts/cards');
      await shows(page, 'accounts/cards');
      await finished(page);
    });

    await check('back a member’s own cards are still there when the page is loaded again', async () => {
      const page = await opened(dev);
      const { id } = (await asJson(page, '/api/profile')).person;
      await push(page, ['profile'], ['cards', id]);
      await shows(page, `profile/cards:${id}`);
      await reload(page);
      await shows(page, `profile/cards:${id}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('back closes the sheet of a purchase and saves its note', async () => {
      const page = await opened(dev);
      const name = await page.run(`document.querySelector('.list button.buy b').textContent`);
      await openNewestPurchaseSheet(page, name);
      await page.run(`(() => {
        const note = document.querySelector('#sheet .notefield');
        note.value = 'for the trip';
        note.dispatchEvent(new Event('input', { bubbles: true }));
      })()`);
      await goBack(page);
      await shows(page, '');
      await page.until(`fetch('/api/period?ago=0').then((r) => r.text()).then((t) => t.includes('for the trip'))`, 'the note to be saved');
      await finished(page);
    });
  });

  await withState('insights', '', async (dev) => {
    const title = `document.querySelector('#sheet .panel:not([data-leaving]) #sheet-title')?.textContent`;
    // Trends with all categories, one of them and a purchase in it, each opened from the one before. Gives their titles.
    async function toPurchase(page) {
      await push(page, ['trends']);
      const titles = [];
      for (const row of [`top_().querySelector('[data-go="trends-categories/"]')`, ...['.sx-row', '.sx-buy'].map((one) => `document.querySelector('#sheet .panel:not([data-leaving]) ${one}')`)]) {
        await page.until(`!!${row}`, 'the row to press');
        await page.settled();
        await page.run(`${row}.click()`);
        await page.until(`(${title} ?? null) !== ${quoted(titles.at(-1) ?? null)}`, 'the sheet it leads to');
        titles.push(await page.run(title));
      }
      await shows(page, 'trends', 1);
      return titles;
    }

    for (const how of ['pressed', 'swiped']) {
      await check(`back ${how} on a list opened from a list goes one level at a time, and stays in the app`, async () => {
        const page = await opened(dev);
        // As a browser says it whose own swipe has slid the page away.
        if (how === 'swiped') await page.run(`void Object.defineProperty(PopStateEvent.prototype, 'hasUAVisualTransition', { get: () => true })`);
        const titles = await toPurchase(page);
        for (const before of titles.slice(0, -1).reverse()) {
          await goBack(page);
          await page.until(`${title} === ${quoted(before)}`, `“${before}” again`);
          await shows(page, 'trends', 1);
        }
        await goBack(page);
        await shows(page, 'trends');
        await goBack(page);
        await shows(page, '');
        await finished(page);
      });
    }

    await check('back an alert tapped over a list opened from a list goes to its page', async () => {
      const page = await opened(dev);
      await toPurchase(page);
      await tapAlert(page, '/#/regular');
      await shows(page, 'regular');
      await finished(page);
    });
  });

  await withState('setup-bank', '', async (dev) => {
    await check('back goes one step back in setup, as its arrow does', async () => {
      const page = await open(dev.address, phone);
      for (const heading of ['Where is the account?', 'Who else can see it?', 'You’re the admin']) {
        await page.until(`heading_() === ${quoted(heading)} && !!history.state?.back === !!top_().querySelector('.backto')`, heading);
        if (heading !== 'You’re the admin') await goBack(page);
      }
      await finished(page);
    });
  });
}
