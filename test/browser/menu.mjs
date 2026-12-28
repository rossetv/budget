// The menu under the person's picture: what it holds for whom, and where each entry leads.
export default async function menu({ withState, check, open, finished, phone, fits, expect, quoted }) {
  const small = { width: 320, height: 568 };

  const unfold = async (page) => {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await page.run(`document.querySelector('button.me').click()`);
    await page.until(`!!document.querySelector('.menu:not([hidden]) [role=menuitem]')`, 'the menu');
  };
  const entries = (page) =>
    page.run(`[...document.querySelectorAll('.menu:not([hidden]) [role=menuitem]')]
      .map((e) => (e.matches('.mn-you') ? e.querySelector('small').textContent : e.textContent.trim()))`);
  const tiles = (page) => page.run(`[...document.querySelectorAll('.menu:not([hidden]) .mn-tile')].map((e) => e.textContent.trim())`);

  const ALWAYS = ['Your profile', 'Plan', 'Goals', 'Limits', 'Trends', 'Accounts', 'Regular payments', 'Category rules'];
  for (const [who, state, as, names] of [
    ['the admin', 'swipe', '', [...ALWAYS, 'Settings']],
    ['a member, who has no Settings', 'swipe', 'sam', ALWAYS],
    ['an admin with no shared budget, only what works without one', 'new-admin', '', ['Your profile', 'Plan', 'Goals', 'Accounts', 'Settings']],
  ]) {
    await withState(state, as, async (dev) => {
      await check(`menu holds, for ${who}`, async () => {
        const page = await open(dev.address, phone);
        await unfold(page);
        const found = await entries(page);
        expect(found.join('|') === names.join('|'), `it holds ${found.join(', ')}`);
        const big = await tiles(page);
        const wanted = names.filter((name) => ['Plan', 'Goals', 'Limits', 'Trends'].includes(name));
        expect(big.join() === wanted.join(), `the tiles are ${big}`);
        await finished(page);
      });
    });
  }

  await withState('swipe', '', async (dev) => {
    await check('menu leads from each entry to its page', async () => {
      for (const [entry, heading] of [
        ['.mn-you', 'Your profile'],
        ...['Plan', 'Goals', 'Limits', 'Trends', 'Accounts', 'Regular payments', 'Category rules', 'Settings'].map((name) => [name, name]),
      ]) {
        const page = await open(dev.address, phone);
        await unfold(page);
        await page.run(entry === '.mn-you'
          ? `document.querySelector('.menu:not([hidden]) .mn-you').click()`
          : `byText_('.menu [role=menuitem]', ${quoted(entry)}).click()`);
        await page.until(`[...document.querySelectorAll('h1')].some((h) => h.textContent.trim() === ${quoted(heading)})`, heading);
        await finished(page);
      }
    });

    await check('menu keeps every entry within reach on a short window 320 wide', async () => {
      const page = await open(dev.address, small);
      await unfold(page);
      await fits(page);
      const short = await page.run(`[...document.querySelectorAll('.menu:not([hidden]) [role=menuitem]')]
        .filter((e) => e.offsetHeight < 44).map((e) => e.textContent.trim())`);
      expect(!short.length, `targets under 44px: ${short}`);
      const reached = await page.run(`(() => {
        const last = [...document.querySelectorAll('.menu:not([hidden]) [role=menuitem]')].at(-1);
        last.scrollIntoView({ block: 'nearest' });
        const box = last.getBoundingClientRect();
        return box.top >= 0 && box.bottom <= innerHeight;
      })()`);
      expect(reached, 'the last entry cannot be scrolled into sight');
      await finished(page);
    });
  });
}
