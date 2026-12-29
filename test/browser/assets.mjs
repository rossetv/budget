import { canExpire, expire, toldThenSignsIn } from './expired.mjs';
import { loseAnswer } from './lost.mjs';

export default async function assets({ withState, check, open, phone, finished, expect, asJson, ask, tap, type, fits, snap, everyLook, zeroMoney, toastText, pause }) {
  // The page of a name, over Accounts as a person gets to it.
  async function on(page, name, id) {
    await page.until(`!!document.querySelector('button.me') && !!budget.view.page`, 'the app');
    await page.run(`budget.push('accounts'); budget.push(${JSON.stringify(name)}, ${JSON.stringify(id)})`);
    // The form to add one is filled in once the server has said whether prices are looked up.
    if (name === 'add-asset') await page.until(`!!top_().querySelector('form input:not([name=asset-kind])')`, 'the form');
  }
  const shows = (page, text) => page.until(`top_().textContent.includes(${JSON.stringify(text)})`, text);
  const text = (page) => page.run('top_().textContent');
  const addOff = (page) => page.run(`top_().querySelector('button.main').disabled`);
  const owned = async (page) => (await asJson(page, '/api/accounts')).assets;
  const idOf = async (page, name) => (await owned(page)).find((a) => a.name === name).id;
  // Counts the searches the page sends.
  const counting = (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `window.searches = 0; { const real = fetch; window.fetch = (...a) => { if (String(a[0]).startsWith('/api/tickers?')) window.searches++; return real(...a); }; }`,
    });
  await withState('several-accounts', '', async (dev) => {
    await check('assets row says how many, at what price, who sees it, and never zero for no price', async () => {
      const page = await open(dev.address, phone);
      const fund = await idOf(page, 'Example Bond Fund');
      const cash = await idOf(page, 'Cash, tenge');
      await page.run(`budget.push('accounts')`);
      const row = async (id) => {
        const at = `top_().querySelector('[data-go="asset/${id}"]')`;
        await page.until(`!!${at}`, 'the row');
        return page.run(`[${at}.textContent, ...[...${at}.querySelectorAll('[aria-label]')].map((e) => e.ariaLabel)].join(' ')`);
      };
      const priced = await row(fund);
      expect(priced.includes('42 units at €138.20') && priced.includes('€5,804.40'), priced);
      const tenge = await row(cash);
      expect(tenge.includes('₸150,000') && tenge.includes('Sam sees it'), tenge);
      // The same fund with no price yet, and with an old one.
      await finished(page);
      const changed = async (change, words) => {
        const other = await open(dev.address, phone, false, (fresh) =>
          fresh.send('Page.addScriptToEvaluateOnNewDocument', {
            source: `{ const real = fetch; window.fetch = async (url, options) => {
              const answer = await real(url, options);
              if (String(url) !== '/api/accounts') return answer;
              const all = await answer.json();
              return new Response(JSON.stringify({ ...all, assets: all.assets.map((a) => (a.id === ${JSON.stringify(fund)} ? { ...a, ...${JSON.stringify(change)} } : a)) }), answer);
            }; }`,
          }),
        );
        await other.run(`budget.push('accounts')`);
        const at = `top_().querySelector('[data-go="asset/${fund}"]')`;
        await other.until(`${words}.test(${at}?.textContent)`, `a row saying ${words}`);
        const said = await other.run(`${at}.textContent`);
        await finished(other);
        return said;
      };
      const missing = await changed({ price: null, worth: null, why: 'no-price' }, /No price yet/);
      expect(!zeroMoney.test(missing), missing);
      // The mark of an old price, with its day or without.
      await changed({ old: true }, /Old price|Price of/);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    const bicycles = async (page, name) => (await owned(page)).filter((a) => a.name === name).length;
    const off = `top_().querySelector('button.main').disabled`;
    const says = (words) => `top_().querySelector('form > .wrong:not([hidden])')?.textContent === '${words}'`;
    async function lost(name, kept) {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      await tap(page, '.acc-seg label', 'Other');
      await type(page, 'input[name=name]', name);
      await type(page, 'input[name=amount]', '300');
      await loseAnswer(page, '/api/assets', kept);
      await tap(page, 'button', 'Add it');
      await page.until(says('Not confirmed'), 'what became of it');
      await type(page, 'input[name=amount]', '301');
      expect((await page.run(says('Not confirmed'))) && (await page.run(off)), 'it can be added again before the list is read');
      await page.run('letRead_()');
      return page;
    }

    await check('assets a share whose long name is cut after a space, and its answer lost, is found as kept', async () => {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      // The sixtieth character is the space, which the server trims off.
      const long = `${'Example '.repeat(7)}Fnd Accumulating`;
      await page.run(`{
        const real = window.fetch;
        window.fetch = async (address, options) => {
          const answer = await real(address, options);
          if (!String(address).startsWith('/api/tickers?')) return answer;
          return new Response(JSON.stringify((await answer.json()).map((one) => ({ ...one, name: ${JSON.stringify(long)} }))));
        };
      }`);
      await type(page, 'input[name=symbol]', 'EXB');
      await page.run(`top_().querySelector('input[name=symbol]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`);
      await shows(page, 'Amsterdam');
      await tap(page, 'button.row', 'Amsterdam');
      await shows(page, 'a unit at the close of');
      await type(page, 'input[name=units]', '2');
      await loseAnswer(page, '/api/assets', true);
      await tap(page, 'button', 'Add it');
      await page.until(says('Not confirmed'), 'what became of it');
      await page.run('letRead_()');
      await page.until(`heading_() === 'Accounts' || ${says('Not saved')}`, 'what was found');
      expect((await page.run('heading_()')) === 'Accounts', 'it is said not to be saved, though it was kept');
      await finished(page);
    });

    await check('assets an add whose answer is lost closes where it was kept', async () => {
      const page = await lost('Bicycle', true);
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      expect((await bicycles(page, 'Bicycle')) === 1, 'not kept once');
      await finished(page);
    });

    await check('assets an add whose answer is lost is offered again where it was not kept', async () => {
      const page = await lost('Scooter', false);
      await page.until(says('Not saved'), 'that it was not saved');
      expect(!(await page.run(off)), 'Add stays off');
      expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === '301', 'what was typed is gone');
      await tap(page, 'button', 'Add it');
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      expect((await bicycles(page, 'Scooter')) === 1, 'not kept once');
      await finished(page);
    });
  });

  const german = (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', { source: `Object.defineProperty(navigator, 'language', { get: () => 'de-DE' })` });

  await withState('several-accounts', '', async (dev) => {
    await check('assets a ticker is searched on Enter only, shows no price until picked, and is added', async () => {
      const page = await open(dev.address, phone, false, counting);
      await on(page, 'add-asset');
      await type(page, 'input[name=symbol]', 'EXB');
      expect((await page.run('searches')) === 0, 'typing searched');
      await page.run(`top_().querySelector('input[name=symbol]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`);
      await shows(page, 'Example Bond Index Inc');
      const listed = await page.run(`top_().querySelector('.acc-results').textContent`);
      expect(!/[€$]\s?\d/.test(listed), `the list shows a price: ${listed}`);
      await tap(page, 'button.row', 'Amsterdam');
      await shows(page, '€138.20 a unit at the close of 9 Feb');
      await type(page, 'input[name=units]', '3.25');
      await shows(page, 'Worth €449.15');
      await tap(page, 'button', 'Add it');
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      const added = (await owned(page)).find((a) => a.units === 325000000);
      expect(added?.symbol === 'EXBF.AMS' && added.currency === 'EUR', JSON.stringify(added));
      await finished(page);
    });

    await check('assets numbers are read as the person’s language writes them', async () => {
      const page = await open(dev.address, phone, false, german);
      await on(page, 'add-asset');
      // A price and a count take more decimals than an amount, so their comma is the language's decimal mark.
      await tap(page, 'button', 'Type its price yourself');
      await type(page, 'input[name=price]', '138,455');
      await type(page, 'input[name=units]', '2');
      await shows(page, 'Worth €276.91');
      await tap(page, 'label', 'Other');
      await type(page, 'input[name=name]', 'A bicycle');
      await type(page, 'input[name=amount]', '12.505');
      expect(await addOff(page), 'three decimals were taken for an amount of euros');
      await shows(page, 'Enter a number');
      await type(page, 'input[name=amount]', '1.234,50');
      await tap(page, 'button', 'Add it');
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      const added = (await owned(page)).find((a) => a.name === 'A bicycle');
      expect(added?.amount === 123450, JSON.stringify(added));
      await finished(page);
    });

    await check('assets a typed amount is never read a thousand times too large or too small', async () => {
      // What was typed, the decimals kept, and what it reads as in a language writing 1,250.50 and in one writing
      // 1.250,50.
      const cases = [
        ['12,50', 2, 1250, 1250],
        ['12.50', 2, 1250, 1250],
        ['1,250', 2, 125000, 125000],
        ['1,250.50', 2, 125050, 125050],
        ['1.250,50', 2, 125050, 125050],
        ['€1,250.50', 2, 125050, 125050],
        ['1 250', 2, 125000, 125000],
        ['1500 €', 2, 150000, 150000],
        ['12,50 EUR', 2, 1250, 1250],
        ['1.250', 2, null, null],
        ['12,50', 0, null, null],
        ['-5', 2, null, null],
        ['1500 € 3', 2, null, null],
        ['12k', 2, null, null],
        ['2 MIO', 2, null, null],
        ['Rs.500', 2, null, null],
        ['1.250', 3, 1250, 1250000],
        ['1,250', 3, 1250000, 1250],
        ['1,250', 6, 1250000000, 1250000],
        ['138,455', 6, 138455000000, 138455000],
        ['0.123456', 6, 123456, 123456],
        [',5', 8, 50000000, 50000000],
        ['1,250', 8, 125000000000, 125000000],
        ['1.250', 8, 125000000, 125000000000],
      ];
      const irish = (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', { source: `Object.defineProperty(navigator, 'language', { get: () => 'en-IE' })` });
      for (const [column, before] of [[2, irish], [3, german]]) {
        const page = await open(dev.address, phone, false, before);
        const read = await page.run(`${JSON.stringify(cases)}.map(([typed, decimals]) => kit.parseAmount(typed, decimals))`);
        const wrong = cases.flatMap((c, i) => (read[i] === c[column] ? [] : [`${c[0]} with ${c[1]} decimals read as ${read[i]}`]));
        expect(!wrong.length, `${column === 3 ? 'de-DE' : 'en-IE'}: ${wrong.join(', ')}`);
        // What the app writes into a field, of an amount kept in thousandths or hundredths, is read back as it was.
        const back = await page.run(`[[1234500, 3], [12500, 3], [123450, 2], [120000, 2], [1255, 3]].flatMap(([amount, decimals]) =>
          [{}, { least: 0, grouped: true }].map((how) => [amount, kit.writeNumber(amount / 10 ** decimals, decimals, how), decimals]))`);
        const lost = await page.run(`${JSON.stringify(back)}.filter(([amount, text, decimals]) => kit.parseAmount(text, decimals) !== amount)`);
        expect(!lost.length, JSON.stringify(lost));
        if (column === 2) expect(back[1][1] === '1,234.5', `the budget's field would show ${back[1][1]}`);
        await finished(page);
      }
    });

    await check('assets money of no known currency is written without failing', async () => {
      const page = await open(dev.address, phone);
      const said = await page.run(`[kit.currencyName('EUR'), kit.currencyName('QQQ'), kit.currencyName(''), kit.cash(125050, { code: '', decimals: 2 })]`);
      expect(said.join('|') === 'euros|QQQ||1,250.50', said.join('|'));
      await finished(page);
    });

    await check('assets cash is kept in the currency picked, and a refusal is said by its field', async () => {
      // Two more than the server has: one with no rate today, and one nobody has a name for.
      const more = (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `{ const real = fetch; window.fetch = async (...a) => {
            const answer = await real(...a);
            return a[0] === '/api/currencies' ? new Response(JSON.stringify([...(await answer.json()), 'CHF', 'QQQ'])) : answer;
          }; }`,
        });
      const page = await open(dev.address, phone, false, more);
      await on(page, 'add-asset');
      await tap(page, 'label', 'Cash');
      const offered = await page.run(`[...top_().querySelector('select[name=currency]').options].map((o) => o.value + ' ' + o.text)`);
      expect(offered[0] === 'EUR Euros' && offered.includes('QQQ QQQ'), offered.join(', '));
      await type(page, 'select[name=currency]', 'CHF');
      await type(page, 'input[name=amount]', '5000');
      await tap(page, 'button', 'Add it');
      await shows(page, 'no exchange rate for that currency');
      await type(page, 'select[name=currency]', 'GBP');
      await type(page, 'input[name=amount]', '12.5');
      await tap(page, 'button', 'Add it');
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      const added = (await owned(page)).find((a) => a.name === 'Cash, pounds');
      expect(added?.amount === 1250 && added.currency === 'GBP', JSON.stringify(added));
      await finished(page, ['status of 400']);
    });
  });

  // Corrects the typed count in the sheet that has just been asked for, and saves it.
  const countUnits = async (page, units) => {
    const field = `document.querySelector('#sheet:not([hidden]) .panel.mv input[name=units]')`;
    await page.until(`!!${field}`, 'the sheet of the count');
    await page.run(`{ const input = ${field}; input.value = ${JSON.stringify(units)}; input.dispatchEvent(new Event('input', { bubbles: true })); }`);
    await tap(page, 'button', 'Save', 'document');
    await page.until(`document.getElementById('sheet').hidden`, 'the count to be saved');
  };
  // Keeps the holding at a typed price of 140.50, which gives its page a figure to change.
  const pricedByHand = async (page, id) => {
    const [status, body] = await ask(page, 'PUT', `/api/assets/${id}`, { kind: 'shares', name: 'Example Bond Fund', currency: 'EUR', units: 4200000000, price: 140500000 });
    expect(status === 204, body);
  };

  // Every read fails while cut_ is on, though saves still go through; failed_ holds the ones that did.
  const cutReads = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.cut_ = true;
      window.failed_ = [];
      window.fetch = (url, options) => {
        if (!cut_ || (options?.method || 'GET') !== 'GET') return send(url, options);
        failed_.push(String(url));
        return Promise.reject(new TypeError('gone'));
      };
    })()`);
  await withState('several-accounts', '', async (dev) => {
    await check('assets a tick on a page that is out of date shares with nobody taken off since', async () => {
      // With no cookie the server takes this to be Alex.
      const alex = async (path, method = 'GET', body) => {
        const answer = await fetch(dev.site + path, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
        expect(answer.ok, `${method} ${path} answered ${answer.status}`);
        return answer.status === 204 ? null : answer.json();
      };
      const { people } = await alex('/api/period?ago=0');
      const [sam, jamie] = ['Sam', 'Jamie'].map((name) => people.find((one) => one.name === name).id);
      const { id } = (await alex('/api/accounts')).assets.find((a) => a.name === 'Example Bond Fund');
      const viewers = async () => (await alex('/api/accounts')).assets.find((a) => a.id === id).viewers;
      const box = (name) => `byText_('label.way', '${name}', top_()).querySelector('input')`;
      const comeBack = () => page.run('budget.reread().then(() => {})');
      const page = await open(dev.address, phone);
      await on(page, 'asset', id);
      await tap(page, 'button.row', 'Who sees it');
      await page.until(`heading_() === 'Who sees it'`, 'who sees it');
      await page.run(`${box('Jamie')}.focus()`);
      await alex(`/api/assets/${id}/viewers`, 'PUT', { people: [sam], was: [] });
      await comeBack();
      await page.until(`${box('Sam')}.checked`, 'Sam to be ticked on coming back');

      await cutReads(page);
      await alex(`/api/assets/${id}/viewers`, 'PUT', { people: [], was: [sam] });
      await comeBack();
      await page.until(`failed_.filter((url) => url === '/api/accounts').length === 3`, 'the reads that fail');
      await page.run(`cut_ = false; ${box('Jamie')}.click()`);
      await page.until(`!${box('Sam')}.checked`, 'Sam to be shown as taken off');
      const left = await viewers();
      expect(!left.length && !(await page.run(`${box('Jamie')}.checked`)), `the server holds ${left}`);
      expect((await toastText(page)).includes('had changed since'), await toastText(page));
      expect(await page.run(`document.activeElement === ${box('Jamie')}`), 'the focus moved');
      await page.run('budget.leave()');
      await page.until(`heading_() === 'Example Bond Fund' && byText_('button.row', 'Who sees it', top_()).textContent.includes('Only you')`, 'the thing to say only you');
      await tap(page, 'button.row', 'Who sees it');
      await page.until(`heading_() === 'Who sees it'`, 'who sees it, again');
      await page.run(`${box('Jamie')}.click()`);
      await page.until(`top_().textContent.includes('Sees what it’s worth')`, 'the tick to be saved');
      const after = await viewers();
      expect(after.join() === String(jamie), `the server holds ${after}`);

      await alex(`/api/assets/${id}`, 'DELETE');
      await page.run(`${box('Sam')}.click()`);
      await page.until(`top_().textContent.includes('That is no longer here')`, 'the page of ticks to say that it is gone');
      await page.run('budget.leave()');
      await page.until(`top_().textContent.includes('This is no longer here')`, 'the page of the thing to say that it is gone');
      expect(!(await text(page)).includes('138.20'), await text(page));
      await finished(page, ['409', '404']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('assets a holding is changed, shared and removed from its own page', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const id = await idOf(page, 'Example Bond Fund');
      await on(page, 'asset', id);
      await shows(page, '42 units at €138.20, Tuesday’s close');
      expect(!(await text(page)).includes('Type its price yourself'), 'a price that comes is offered to be typed');
      await tap(page, 'button.sh-count', 'Correct it');
      await countUnits(page, '10');
      await shows(page, '€1,382.00');
      expect((await owned(page)).find((a) => a.id === id).units === 1000000000, 'the change was not kept');
      await tap(page, 'button.row', 'Who sees it');
      await tap(page, 'label', 'Sam');
      await page.until(`fetch('/api/accounts').then((r) => r.json()).then((d) => d.assets.find((a) => a.id === '${id}').viewers.length === 1)`, 'Sam ticked');
      await page.run('budget.leave()');
      await shows(page, 'You and Sam');
      await tap(page, 'button', 'Remove it');
      await page.until(`!!byText_('button', 'Keep it', document)`, 'the question');
      expect((await page.run('document.body.innerText')).includes('Its purchases and sales go too.'), 'the question says nothing of the purchases');
      await page.run(`byText_('button', 'Remove it', document).click()`);
      await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
      expect(!(await owned(page)).some((a) => a.id === id), 'it is still there');
      await finished(page);
    });
  });

  await withState('several-stale', '', async (dev) => {
    await check('assets an old price is marked as old', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      await on(page, 'asset', await idOf(page, 'Example Bond Fund'));
      await shows(page, 'That price is old');
      await finished(page);
    });
  });

  await withState('several-no-key', '', async (dev) => {
    await check('assets a change on a page that is out of date keeps what was changed elsewhere, and one that fails stays marked', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const id = await idOf(page, 'Example Bond Fund');
      const fund = async () => (await owned(page)).find((a) => a.id === id);
      await pricedByHand(page, id);
      await on(page, 'asset', id);
      await shows(page, '42 units at €140.50');
      // Renamed and counted again on another device.
      const byHand = { kind: 'shares', name: 'Example Bond Fund, renamed', currency: 'EUR', units: 4200000000, price: 140500000 };
      let [status, body] = await ask(page, 'PUT', `/api/assets/${id}`, byHand);
      expect(status === 204, body);
      [status, body] = await ask(page, 'PUT', `/api/assets/${id}/count`, { units: 1100000000, day: '2027-02-01', dry: false });
      expect(status === 200, body);
      await type(page, 'input[name=price]', '150');
      await shows(page, '11 units at €150.00');
      const now = await fund();
      expect(now.units === 1100000000 && now.price === 150000000 && now.name === byHand.name, JSON.stringify(now));

      await page.run(`{ const real = fetch; window.fetch = (url, options) => (options?.method === 'PUT' ? Promise.reject(new TypeError('gone')) : real(url, options)); }`);
      await type(page, 'input[name=price]', '7');
      await page.until(`!!top_().querySelector('input[name=price].bad')`, 'the field to be marked');
      expect((await text(page)).includes('Not saved'), await text(page));
      await page.run('budget.reread().then(() => {})');
      expect((await page.run(`top_().querySelector('input[name=price]').value`)) === '7', 'a reread took the number back');
      await finished(page);
    });
  });

  await withState('several-no-key', '', async (dev) => {
    await check('assets a number that failed to save is saved on leaving its field again', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const id = await idOf(page, 'Example Bond Fund');
      const price = async () => (await owned(page)).find((a) => a.id === id).price;
      await pricedByHand(page, id);
      await on(page, 'asset', id);
      await shows(page, '42 units at €140.50');
      await page.run(`{ const real = fetch; window.puts = 0; window.fetch = (url, options) => {
        if (options?.method !== 'PUT') return real(url, options);
        window.puts++;
        return window.offline ? Promise.reject(new TypeError('gone')) : real(url, options);
      }; }`);
      const field = `top_().querySelector('input[name=price]')`;
      const marked = () => page.run(`${field}.classList.contains('bad') && !!${field}.closest('.field').querySelector('.wrong')`);
      // A browser fires no change for a field left as it was last committed, so none is sent unless asked for.
      const leave = (value, changes) =>
        page.run(`{ const input = ${field}; input.focus();
          if (${JSON.stringify(value)} !== null) { input.value = ${JSON.stringify(value)}; input.dispatchEvent(new Event('input', { bubbles: true })); }
          if (${!!changes}) input.dispatchEvent(new Event('change', { bubbles: true }));
          input.blur(); }`);
      const fail = async (value) => {
        await page.run('window.offline = true');
        await type(page, 'input[name=price]', value);
        await page.until(`!!top_().querySelector('input[name=price].bad')`, 'the field to be marked');
      };

      await fail('7');
      await page.run('window.offline = false');
      await leave('7');
      await shows(page, '42 units at €7.00');
      expect((await price()) === 7000000 && !(await marked()), 'the same number typed again was not saved');

      await fail('8');
      await page.run('window.puts = 0');
      await leave(null);
      await page.until('window.puts === 1', 'another try');
      await page.run('new Promise((done) => setTimeout(done, 50))');
      expect(await marked(), 'the mark went without a save');
      expect(await page.run(`document.activeElement !== ${field}`), 'the field that was left took the focus back');
      await page.run('window.offline = false');
      await leave(null);
      await shows(page, '42 units at €8.00');
      expect((await price()) === 8000000 && !(await marked()), 'leaving with nothing typed did not save');

      await fail('9');
      await page.run('window.offline = false; window.puts = 0');
      await leave('6', true);
      await shows(page, '42 units at €6.00');
      expect((await page.run('window.puts')) === 1, 'one leaving saved twice');
      await finished(page);
    });
  });

  await withState('several-stale', '', async (dev) => {
    await check('assets a holding whose price does not come is given a typed one', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const id = await idOf(page, 'Example Bond Fund');
      const fund = async () => (await owned(page)).find((a) => a.id === id);
      const { people } = await asJson(page, '/api/period?ago=0');
      const sam = people.find((one) => one.name === 'Sam').id;
      const [status, body] = await ask(page, 'PUT', `/api/assets/${id}/viewers`, { people: [sam], was: [] });
      expect(status === 204, body);
      await on(page, 'asset', id);
      await tap(page, 'button', 'Type its price yourself');
      await tap(page, '#sheet button', 'Price it by hand', 'document');
      await page.until(`!!top_().querySelector('input[name=price]')`, 'the price field');
      await type(page, 'input[name=price]', '150');
      await shows(page, '42 units at €150.00, set on');
      const now = await fund();
      expect(now.typed && !now.symbol && now.price === 150000000, JSON.stringify(now));
      expect(now.name === 'Example Bond Fund' && now.units === 4200000000 && now.viewers.join() === String(sam), JSON.stringify(now));
      expect(!(await text(page)).includes('Type its price yourself'), await text(page));
      await finished(page);
    });
  });

  await withState('several-accounts', 'sam', async (dev) => {
    await check('assets someone it is shared with cannot change or remove it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      await on(page, 'asset', await idOf(page, 'Cash, tenge'));
      await shows(page, 'Alex shares it with you');
      await shows(page, 'Set on ');
      expect(await page.run(`!top_().querySelector('input') && !top_().querySelector('.acc-remove')`), 'there is something to change');
      await finished(page);
    });
  });

  await withState('several-accounts', 'sam', async (dev) => {
    await check('assets a thing no longer shared leaves nothing of its name on the page', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      await on(page, 'asset', await idOf(page, 'Cash, tenge'));
      await shows(page, 'Alex shares it with you');
      const card = () => page.run(`!!top_().querySelector('.deck-card').offsetParent`);
      expect(await card(), 'there is no card over the thing');
      await page.run(`{ const real = fetch; window.fetch = async (...a) => {
        const answer = await real(...a);
        return a[0] === '/api/accounts' ? new Response(JSON.stringify({ ...(await answer.json()), assets: [] })) : answer;
      }; budget.reread(); }`);
      await shows(page, 'This is no longer here');
      const said = await text(page);
      expect(!said.includes('tenge') && said.includes('Kept by hand'), said);
      expect(!(await card()), 'an empty card stays over it');
      await snap(page, 'thing-gone');
      await finished(page);
    });
  });

  // Saves wait in held_; each is let go, or refused for a lost line.
  const holdSaves = (page, method) =>
    page.run(`(() => { const send = window.fetch; window.held_ = [];
      window.fetch = (url, options) => options?.method === '${method}' ? new Promise((go, no) => held_.push(() => no(new TypeError('gone')))).then(() => send(url, options)) : send(url, options); })()`);
  const said = (page, start) => page.until(`document.getElementById('toast').textContent.startsWith(${JSON.stringify(start)})`, start);

  await withState('several-accounts', '', async (dev) => {
    await check('assets a figure that fails to save after its page is left is said, with its name', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const cash = (await owned(page)).find((a) => a.kind === 'cash');
      await on(page, 'asset', cash.id);
      await shows(page, 'Who sees it');
      await holdSaves(page, 'PUT');
      await type(page, 'input[name=amount]', '999');
      await page.until('window.held_.length === 1', 'the save on its way');
      await page.run('budget.leave()');
      await page.until(`heading_() === 'Accounts'`, 'Accounts');
      await page.run('held_.shift()()');
      await said(page, `${cash.name} was not saved.`);
      await finished(page);
    });

    await check('assets an amount that is no number is said once its page is left', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const cash = (await owned(page)).find((a) => a.kind === 'cash');
      await on(page, 'asset', cash.id);
      await shows(page, 'Who sees it');
      await type(page, 'input[name=amount]', '12x');
      await page.run('budget.leave()');
      await said(page, '12x is not an amount');
      expect((await owned(page)).find((a) => a.id === cash.id).amount === cash.amount, 'the amount changed');
      await finished(page);
    });

    await check('assets something on its way to being added is left without a question, and a failure says so', async () => {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      await tap(page, 'label', 'Other');
      await type(page, 'input[name=name]', 'A bicycle');
      await type(page, 'input[name=amount]', '200');
      await holdSaves(page, 'POST');
      await tap(page, 'button', 'Add it');
      await page.until('window.held_.length === 1', 'the add on its way');
      await page.run('budget.leave()');
      await page.until(`heading_() === 'Accounts' && document.getElementById('sheet').hidden`, 'left with no question');
      await page.run('held_.shift()()');
      await said(page, 'A bicycle was not added.');
      await finished(page);
    });

    await check('assets something added and left as the sign-in runs out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      await tap(page, 'label', 'Other');
      await type(page, 'input[name=name]', 'A kayak');
      await type(page, 'input[name=amount]', '200');
      await canExpire(page);
      // Held, and then answered, where holdSaves would lose the line.
      await page.run(`(() => { const send = window.fetch; window.held_ = [];
        window.fetch = (url, options) => options?.method === 'POST' ? new Promise((go) => held_.push(go)).then(() => send(url, options)) : send(url, options); })()`);
      await tap(page, 'button', 'Add it');
      await page.until('window.held_.length === 1', 'the add on its way');
      await page.run('budget.leave()');
      await page.until(`heading_() === 'Accounts' && document.getElementById('sheet').hidden`, 'left');
      const loads = page.loads;
      // The reads are refused first: the add is still on its way.
      await expire(page, 'all');
      await page.run('budget.reread()');
      await pause(700);
      expect(page.loads === loads, 'a read loaded the page with the add on its way');
      await page.run('held_.shift()()');
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });

    await check('assets something added once the sign-in has run out keeps what was typed and says so', async () => {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      await tap(page, 'label', 'Other');
      await type(page, 'input[name=name]', 'A bicycle');
      await type(page, 'input[name=amount]', '200');
      await page.run(`{ const send = window.fetch; window.fetch = (url, options) => (options?.method === 'POST' ? Promise.resolve(new Response('', { status: 403 })) : send(url, options)); }`);
      await tap(page, 'button', 'Add it');
      await said(page, 'Not saved. Your sign-in has run out.');
      const typed = await page.run(`['name', 'amount'].map((name) => top_().querySelector('input[name=' + name + ']').value).join()`);
      expect(typed === 'A bicycle,200', `the form holds ${typed}`);
      await page.run('budget.leave()');
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Discard your changes?'`, 'the question before it is lost');
      await finished(page);
    });

    await check('assets a rename waits for the figure on its way, and both are kept', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const cash = (await owned(page)).find((a) => a.kind === 'cash');
      await on(page, 'asset', cash.id);
      await shows(page, 'Who sees it');
      await page.run(`(() => { const send = window.fetch; window.held_ = []; window.puts_ = 0;
        window.fetch = (url, options) => options?.method === 'PUT' && !puts_++ ? new Promise((go) => held_.push(go)).then(() => send(url, options)) : send(url, options); })()`);
      await type(page, 'input[name=amount]', '321');
      await page.until('window.held_.length === 1', 'the figure on its way');
      await page.run(`top_().querySelector('h1 .titlebtn').click()`);
      await page.run(`top_().querySelector('h1 .titleedit').value = 'Jar'`);
      await page.run(`top_().querySelector('h1 .titleedit').blur()`);
      await page.settled();
      expect((await page.run('window.puts_')) === 1, 'the name was sent past the figure on its way');
      await page.run('held_.shift()()');
      await page.until(`heading_() === 'Jar' && !top_().querySelector('h1 .titleedit')`, 'the new name');
      const kept = (await owned(page)).find((a) => a.id === cash.id);
      expect(kept.name === 'Jar' && kept.amount === 32100, JSON.stringify(kept));
      await finished(page);
    });

    await check('assets a number too large to keep is called too large', async () => {
      const page = await open(dev.address, phone);
      await on(page, 'add-asset');
      await tap(page, 'label', 'Other');
      await type(page, 'input[name=amount]', '99999999999999999');
      await shows(page, 'That is too large.');
      expect(!(await text(page)).includes('Enter a number'), await text(page));
      await finished(page);
    });

    await check('assets the owner renames a thing where its name stands, and an emptied name is kept', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const cash = (await owned(page)).find((a) => a.kind === 'cash');
      await on(page, 'asset', cash.id);
      await shows(page, 'Who sees it');
      const rename = async (typed) => {
        await page.run(`top_().querySelector('h1 .titlebtn').click()`);
        await page.run(`top_().querySelector('h1 .titleedit').value = ${JSON.stringify(typed)}`);
        await page.run(`top_().querySelector('h1 .titleedit').blur()`);
      };
      await rename('Jar on the shelf');
      await page.until(`fetch('/api/accounts').then((r) => r.json()).then((d) => d.assets.find((a) => a.id === '${cash.id}').name === 'Jar on the shelf')`, 'the new name');
      await page.until(`heading_() === 'Jar on the shelf'`, 'the title');
      await rename('');
      await page.until(`!top_().querySelector('h1 .titleedit') && heading_() === 'Jar on the shelf'`, 'the old name kept');
      const kept = (await owned(page)).find((a) => a.id === cash.id);
      expect(kept.name === 'Jar on the shelf' && kept.amount === cash.amount, JSON.stringify(kept));
      await finished(page);
    });
  });

  await withState('several-stale', '', async (dev) => {
    await check('assets a ticker is dropped only after a yes, with no purchases too', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!budget.view.page`, 'the app');
      const trust = (await owned(page)).find((a) => a.name === 'Sample Energy Trust');
      await on(page, 'asset', trust.id);
      await tap(page, 'button', 'Type its price yourself');
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Price Sample Energy Trust by hand?'`, 'the question');
      await page.run(`byText_('#sheet button', 'Keep the ticker', document).click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect(!(await page.run(`!!top_().querySelector('input[name=price]')`)), 'the price can be typed all the same');
      expect((await owned(page)).find((a) => a.id === trust.id).symbol === trust.symbol, 'the ticker went');
      await finished(page);
    });
  });

  for (const [as, says] of [['', 'With a price key in Settings'], ['sam', 'Alex can add a price key']]) {
    await withState('several-no-key', as, async (dev) => {
      await check(`assets without a key ${as || 'the admin'} types a price, is told what is missing, and no price is not zero`, async () => {
        const page = await open(dev.address, phone);
        await on(page, 'add-asset');
        await shows(page, says);
        await type(page, 'input[name=name]', 'Sample Trust');
        await type(page, 'input[name=price]', '12.5');
        await type(page, 'input[name=units]', '4');
        await tap(page, 'button', 'Add it');
        await page.until(`heading_() === 'Accounts'`, 'back on Accounts');
        const added = (await owned(page)).find((a) => a.name === 'Sample Trust');
        expect(added?.typed && added.price === 12500000 && added.worth === 5000, JSON.stringify(added));
        const [status, body] = await ask(page, 'POST', '/api/assets', { kind: 'shares', name: 'Unpriced', symbol: 'EXBI', currency: 'USD', units: 100000000 });
        expect(status === 200, body);
        await page.run(`budget.push('asset', ${body.trim()}.id)`);
        await shows(page, 'No price yet');
        const card = await page.run(`top_().querySelector('.deck-card').textContent`);
        expect(!zeroMoney.test(card), card);
        await finished(page);
      });
    });
  }

  for (const [state, name] of [['several-accounts', 'add-shares'], ['several-no-key', 'add-no-key'], ['several-accounts', 'asset-shares']]) {
    await everyLook(`assets ${name}`, state, '', async (dev, size, dark) => {
      const page = await open(dev.address, size, dark);
      await page.until(`!!budget.view.page`, 'the app');
      if (name === 'asset-shares') {
        await on(page, 'asset', await idOf(page, 'Example Bond Fund'));
        await shows(page, 'Who sees it');
      } else {
        await on(page, 'add-asset');
        if (name === 'add-shares') {
          await type(page, 'input[name=symbol]', 'EXB');
          await tap(page, 'button', 'Search');
          await shows(page, 'Example Bond Index Inc');
        }
      }
      await page.settled();
      await fits(page);
      await snap(page, name);
      await finished(page);
    });
  }
}
