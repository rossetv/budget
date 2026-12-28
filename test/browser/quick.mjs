// How soon the app answers a touch.
export default async function quick({ withState, check, open, finished, phone, expect, pause, quoted, openPurchaseSheet, titleOf, inSettings, tap }) {
  // Everything here happens in one turn of the page, so the sheet is still on its way out whatever the machine
  // is doing. hit is what a finger on the middle of an element would reach.
  const HIT = `
    window.hit_ = (el) => {
      const r = el.getBoundingClientRect();
      return document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    };
    window.row_ = (name) => byText_('.list button.buy', name);
    window.tapOnClose_ = (el) => {
      document.querySelector('#sheet button.shut').click();
      const hit = hit_(el);
      if (!el.contains(hit)) throw new Error('the tap lands on ' + (hit?.id || hit?.className || hit?.tagName));
      hit.click();
    };
  `;
  const FIRST = 'Quickdish.example';
  // Outlasts the sheet's own time limit for leaving.
  const PAST_CLOSE = 900;
  const gone = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to go');
  // Another row than the first opened, far enough from the top that a finger can reach it.
  const other = (page) =>
    page.run(`[...document.querySelectorAll('.list button.buy')].map((b) => b.querySelector('b').textContent)
      .find((name) => name !== ${quoted(FIRST)} && row_(name).getBoundingClientRect().bottom < innerHeight - 40)`);

  async function sheetUp(dev) {
    const page = await open(dev.address, phone);
    await page.settled();
    await page.run(HIT);
    await openPurchaseSheet(page, FIRST);
    return page;
  }

  await withState('details', '', async (dev) => {
    await check('quick a row tapped while a sheet is closing opens, and stays when that close ends', async () => {
      const page = await sheetUp(dev);
      const name = await other(page);
      await page.run(`tapOnClose_(row_(${quoted(name)}))`);
      await pause(PAST_CLOSE);
      expect(!(await page.run(`document.getElementById('sheet').hidden`)), 'the sheet of the row tapped is not there');
      expect((await titleOf(page)) === name, `the sheet shows ${await titleOf(page)}, not ${name}`);
      expect(await page.run(`!!row_(${quoted(FIRST)}).closest('[inert]')`), 'the page under the new sheet is not inert');

      // The row of the sheet itself, which is not on show until the sheet is back in it.
      await page.run(`tapOnClose_(row_(${quoted(name)}))`);
      await pause(PAST_CLOSE);
      expect(!(await page.run(`document.getElementById('sheet').hidden`)), 'the same row did not open again');
      await finished(page);
    });

    await check('quick the page under a closing sheet is used at once, and keeps what was opened there', async () => {
      const page = await sheetUp(dev);
      await page.run(`tapOnClose_(document.querySelector('button.me'))`);
      await gone(page);
      expect(await page.run(`!!document.activeElement.closest('.acct')`), 'the end of the close took the focus from the menu');
      expect(await page.run(`!!document.querySelector('.menu')?.getClientRects().length`), 'the menu did not stay open');
      await finished(page);
    });

    await check('quick the keys pressed while a sheet is closing act on the page', async () => {
      const page = await sheetUp(dev);
      const taken = await page.run(`(() => {
        tapOnClose_(document.querySelector('button.me'));
        const press = (key) => {
          const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
          document.activeElement.dispatchEvent(e);
          return e.defaultPrevented;
        };
        const tab = press('Tab');
        press('Escape');
        return { tab, menu: document.querySelector('button.me').getAttribute('aria-expanded') === 'true' };
      })()`);
      expect(!taken.tab, 'Tab was taken by the sheet on its way out');
      expect(!taken.menu, 'Escape did not close the menu opened on the page');
      await finished(page);
    });

    await check('quick the second press of a double one on Close reaches nothing under the sheet', async () => {
      const page = await sheetUp(dev);
      const name = await other(page);
      await page.run(`(() => {
        document.querySelector('#sheet button.shut').click();
        hit_(row_(${quoted(name)})).dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 2 }));
      })()`);
      await pause(PAST_CLOSE);
      expect(await page.run(`document.getElementById('sheet').hidden`), 'it opened a purchase');
      await finished(page);
    });

    await check('quick focus goes back to the row once its sheet has closed', async () => {
      const page = await sheetUp(dev);
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await gone(page);
      expect(await page.run(`document.activeElement === row_(${quoted(FIRST)})`), 'the row does not have the focus');
      await finished(page);
    });

    await check('quick a redraw that waited for the sheet leaves the row tapped during its close in place', async () => {
      const page = await sheetUp(dev);
      const name = await other(page);
      await page.run(`kit.api('PATCH', '/api/merchants', { merchant: ${quoted(FIRST)}, name: 'Supper' }).then(() => budget.reread())`);
      await page.settled();
      await page.run(`tapOnClose_(row_(${quoted(name)}))`);
      expect(await page.run(`!!document.querySelector('.buy.lifted')`), 'the list was drawn again under the sheet');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`!!row_('Supper')`, 'the new name once no sheet covers the list');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('quick a calendar opened on the page while a sheet is closing stays', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await inSettings(page);
      await page.run(`top_().querySelector('button.sw-grand').click()`);
      await tap(page, 'button.row', 'Purchases since');
      const FIELD = `top_().querySelector('button[name=from]')`;
      await page.until(`!!${FIELD}`, 'the field');
      await page.run(`(() => {
        budget.raise([kit.h('h2#sheet-title', 'Question')]);
        document.querySelector('#sheet button.shut').click();
        ${FIELD}.click();
      })()`);
      await gone(page);
      expect(await page.run(`!!document.querySelector('.cal-card')?.getClientRects().length`), 'the calendar went with the sheet');
      await finished(page);
    });
  });
}
