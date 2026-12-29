// The key for share prices, and what Settings says of it.
export default async function prices({
  withState, everyLook, check, open, finished, phone, fits, expect, tap, type, snap, quoted, inSettings, asJson,
}) {
  const text = (page) => page.run(`top_().innerText`);
  const until = (page, what, pattern) => page.until(`${pattern}.test(top_().innerText)`, what);

  async function keyPage(page) {
    await inSettings(page);
    await tap(page, 'button.row', 'Alpha Vantage');
    await page.until(`heading_() === 'Share prices' && !!top_().querySelector('#price-key')`, 'the page of the key');
  }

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
    await until(page, 'the state of the key', '/Working\\s+Last prices \\w+day \\d+ February/');
    expect(!/lookups|of 25/.test(await text(page)), 'the page says how many lookups were used');
    const field = await page.run(`(({ value, type, autocomplete }) => [value, type, autocomplete])(top_().querySelector('#price-key'))`);
    expect(field.join() === ',password,new-password', `the key’s field is ${field}`);
    expect(await page.run(`top_().querySelector('button.btn.main').disabled`), 'an empty field can be saved');
    await fits(page);
    await snap(page, 'price-key-working');
    await tap(page, 'button.backto', 'Settings');
    await page.until(`heading_() === 'Settings'`, 'Settings again');
    await tap(page, 'button.row', 'Example Bank');
    await until(page, 'which accounts are in the budget', '/In the budget/');
    await fits(page);
    await snap(page, 'bank-page');
    await finished(page);
  });

  await withState('several-no-key', '', async (dev) => {
    await check('prices a refused key is not saved, and one that works is, and is gone from the page', async () => {
      const page = await open(dev.address, phone);
      await keyPage(page);
      await until(page, 'what no key means', '/No key yet\\s+Prices are typed by hand[\\s\\S]*Your key/');
      expect(!/Working|Remove the key/.test(await text(page)), 'a key shows where there is none');
      await snap(page, 'price-key-none');
      await type(page, '#price-key', 'another');
      await tap(page, 'button.btn.main', 'Save and try it');
      await until(page, 'the refusal', '/refused that key, so it wasn’t saved/');
      expect((await asJson(page, '/api/price-key')).state === 'none', 'a refused key was kept');
      await snap(page, 'price-key-refused');
      await type(page, '#price-key', 'example');
      await tap(page, 'button.btn.main', 'Save and try it');
      await until(page, 'the key at work', '/Working[\\s\\S]*Change the key/');
      expect((await page.run(`top_().querySelector('#price-key').value`)) === '', 'the saved key stays on the page');
      await tap(page, 'button.backto', 'Settings');
      await until(page, 'the row following', '/Alpha Vantage\\s+Working/');
      await tap(page, 'button.row', 'Alpha Vantage');

      await type(page, '#price-key', 'another');
      await tap(page, 'button.btn.main', 'Save and try it');
      await until(page, 'the refusal again', '/refused that key/');
      await tap(page, 'button.quiet', 'Remove the key');
      await tap(page, 'button.btn.danger', 'Remove the key', 'document');
      await until(page, 'no key again', '/Your key/');
      expect((await asJson(page, '/api/price-key')).state === 'none', 'the key is still there');
      expect((await page.run(`top_().querySelector('#price-key').value`)) === '', 'the refused key stays in the field');
      expect(!/refused/.test(await text(page)), 'the refusal stays under it');
      await tap(page, 'button.backto', 'Settings');
      await page.until(`heading_() === 'Settings' && document.getElementById('sheet').hidden`, 'Settings, with nothing asked');
      await finished(page, ['409 (Conflict)']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('prices each state of a kept key has its own words', async () => {
      const said = new Set();
      for (const state of ['refused', 'untried', 'used-up']) {
        const page = await open(dev.address, phone, false, stub('/api/price-key', `(a) => ({ ...a, state: '${state}' })`));
        await keyPage(page);
        await page.until(`!!top_().querySelector('.pk-state')`, state);
        said.add(await page.run(`top_().querySelector('.pk-state').innerText`));
        await snap(page, `price-key-${state}`);
        await finished(page);
      }
      expect(said.size === 3 && ![...said].some((words) => /Working/.test(words)), `the states read ${[...said].join(' | ')}`);
    });

  });
}
