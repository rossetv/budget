// The whole app walked as a finger walks it: the four views, a page from each and back, the piggy at every stop.
export default async function whole({ withState, check, open, finished, expect, pause, phone }) {
  // The middle of what a person aims at: the words of a name or a button, not the whole of its box.
  const middle = (find) => `(() => {
    const at = document.createRange();
    at.selectNodeContents(${find});
    const box = at.getBoundingClientRect();
    return [box.x + box.width / 2, box.y + box.height / 2];
  })()`;
  // Where it is once it has stopped sliding in: a finger sent to where it was lands on something else.
  async function atRest(page, find) {
    await page.until(`!!(${find})`, find);
    for (let was = [], tries = 0; tries < 40; tries++) {
      await page.settled();
      const is = await page.run(middle(find));
      if (is.join() === was.join()) return is;
      was = is;
      await pause(120);
    }
    throw new Error(`${find} never came to rest`);
  }
  async function press(page, find) {
    const [x, y] = await atRest(page, find);
    await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y, id: 1 }] });
    await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  }
  const piggy = (page, where) =>
    page.until(`(() => {
      const body = document.querySelector('.pet')?.shadowRoot?.querySelector('[data-p=root]')?.getBoundingClientRect();
      return !!body && body.height > 20 && body.right > 0 && body.left < innerWidth && body.bottom > 0 && body.top < innerHeight;
    })()`, `the piggy ${where}`);
  const name = (id) => `document.querySelector('.sw-list button[data-view=${id}]')`;
  // What a finger would reach at some height of a box, and not at its middle only.
  const coveredAt = (page, find) =>
    page.run(`(() => {
      const it = ${find};
      const box = it.getBoundingClientRect();
      const words = document.createRange();
      words.selectNodeContents(it);
      const { x, width } = words.getBoundingClientRect();
      const other = [];
      for (let y = box.top + 1; y < box.bottom; y += 3) {
        if (!it.contains(document.elementFromPoint(x + width / 2, y))) other.push(Math.round(y));
      }
      return other.join();
    })()`);
  // Every name that stands wholly clear of the avatar, and on the budget the refresh below them.
  async function reachable(page, id) {
    const shown = await page.run(`(() => {
      const strip = document.querySelector('.sw-names').getBoundingClientRect();
      return [...document.querySelectorAll('.sw-list button')]
        .filter((b) => { const box = b.getBoundingClientRect(); return box.left >= 0 && box.right <= strip.right - 36; })
        .map((b) => b.dataset.view);
    })()`);
    expect(shown.includes(id), `the name of ${id} is out of reach on its own view`);
    for (const one of shown) {
      const covered = await coveredAt(page, name(one));
      expect(!covered, `the name of ${one} on ${id} is covered at ${covered}`);
    }
    if (id !== 'budget') return;
    const covered = await coveredAt(page, `document.querySelector('.sync')`);
    expect(!covered, `the refresh is covered at ${covered}`);
  }
  async function view(page, id) {
    await press(page, name(id));
    await page.until(`budget.deck.id === '${id}' && !budget.deck.moving`, `the ${id} view at rest`);
    await page.settled();
    await reachable(page, id);
    await piggy(page, `on ${id}`);
  }
  async function there(page, find, heading) {
    await press(page, find);
    await page.until(`heading_() !== ${JSON.stringify(heading)} && !!top_().querySelector('button.backto')`, 'a page');
    await page.settled();
    await piggy(page, 'on the page');
    await press(page, `top_().querySelector('button.backto')`);
    await page.until(`heading_() === ${JSON.stringify(heading)}`, 'the home again');
    await page.settled();
  }

  await withState('swipe', '', async (dev) => {
    await check('whole a finger presses through the views, opens a page from each and comes back, the piggy along', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup') && !!document.querySelector('.sw-list button')`, 'the figures');
      await page.settled();
      await piggy(page, 'on the budget');
      await reachable(page, 'budget');
      const home = await page.run('heading_()');
      await press(page, `document.querySelector('button.me')`);
      await there(page, `byText_('[role=menuitem]', 'Accounts', document)`, home);
      for (const id of ['worth', 'savings', 'investments']) {
        await view(page, id);
        await there(page, `document.querySelector('.sw-panel.here .sw-line')`, home);
        expect((await page.run('budget.deck.id')) === id, `the way back from a page of ${id} lands elsewhere`);
      }
      for (const id of ['savings', 'worth', 'budget']) await view(page, id);
      await finished(page);
    });
  });
}
