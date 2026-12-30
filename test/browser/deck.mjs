// The views of the home that a person swipes between.
export default async function deck(helpers) {
  await swiping(helpers);
  await figures(helpers);
  await reading(helpers);
  await theWayBack(helpers);
}

const names = `[...document.querySelectorAll('.sw-list button')].map((b) => b.textContent)`;
const list = `document.querySelector('.sw-panel.here').innerText`;
const said = `document.querySelector('.sw-say:not([hidden])').innerText.replace(/\\s+/g, ' ')`;
const row = (name) => `[...document.querySelectorAll('.sw-panel.here .sw-line')].find((r) => r.querySelector('b').textContent === ${JSON.stringify(name)})`;
// Changes what the page is given for the addresses that match.
const answers = (match, change) => `(() => {
  const ask = window.fetch;
  window.asked_ ||= [];
  window.fetch = async (url, options) => {
    const answer = await ask(url, options);
    if (!${match}.test(String(url)) || (options?.method || 'GET') !== 'GET') return answer;
    window.asked_.push(String(url));
    const changed = await (${change})(await answer.clone().json());
    return changed === undefined ? answer : new Response(JSON.stringify(changed), { headers: answer.headers, status: changed.error ? 500 : 200 });
  };
})()`;
const onNew = (source) => (page) => page.send('Page.addScriptToEvaluateOnNewDocument', { source });

// What every part uses.
function tools({ open, pause }) {
  const there = (page, id) => page.until(`budget.deck.id === '${id}' && !budget.deck.moving`, `the ${id} view at rest`);
  return {
    there,
    async home(address, size, before, dark) {
      const page = await open(address, size, dark, before);
      await page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the figures');
      await page.settled();
      return page;
    },
    async to(page, id) {
      await page.run(`budget.deck.to('${id}')`);
      await there(page, id);
    },
    async touch(page, type, ...points) {
      await page.send('Input.dispatchTouchEvent', { type, touchPoints: points.map(([x, y, id = 1]) => ({ x, y, id })) });
      await pause(30);
    },
  };
}

async function swiping(helpers) {
  const { withState, check, finished, phone, computer, expect, fits, pause, touchDrag, pressKey } = helpers;
  const { home, there, to, touch } = tools(helpers);
  const swipe = (page, dx, y = 190) => touchDrag(page, dx < 0 ? 320 : 70, y, dx, 0);

  await withState('swipe', '', async (dev) => {
    await check('deck a finger swipes the blue through the net worth, the savings and the investments', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const found = await page.run(names);
      expect(found.join() === 'Budget,Net worth,Savings,Investments', `the names are ${found}`);
      for (const [id, figure, sentence] of [
        ['worth', '€65,605.41', '€72,217.81 less €6,612.40 owed'],
        ['savings', '€15,750.00', '22% of what you have'],
        ['investments', '€18,992.83', 'Up €1,876.74 on 3 of 4'],
      ]) {
        await swipe(page, -240);
        await there(page, id);
        await page.until(`${said} === ${JSON.stringify(sentence)}`, `${id} to say ${sentence}`);
        expect((await page.run(`budget.deck.figure.value`)) === figure, `${id} is ${await page.run(`budget.deck.figure.value`)}`);
        const current = await page.run(`[...document.querySelectorAll('.sw-list button[aria-current]')].map((b) => b.dataset.view).join()`);
        expect(current === id, `the name marked is ${current} on ${id}`);
        expect(await page.run(`[...document.querySelectorAll('.sw-panel')].every((p) => p.inert === (p.dataset.view !== '${id}'))`), 'a list that is away can be reached');
      }
      expect((await page.run(`document.querySelector('.sw-face:not([hidden]) .sw-age').textContent`)) === 'Prices of 9 February', 'the day of the prices');
      await swipe(page, 240);
      await there(page, 'savings');
      await finished(page);
    });

    await check('deck a swipe that comes down on the piggy as it walks in turns the view, and once it stands there takes it', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const body = `(() => { const { pet, hands } = budget.piggy, at = hands.holder.getBoundingClientRect(); return [at.left + pet.x, at.top - pet.h - 20]; })()`;
      const on = `(([x, y]) => x < 360 && !!document.elementFromPoint(x, y)?.closest('.pet'))(${body})`;
      await page.run(`budget.deck.to('worth')`);
      await page.until(`!budget.deck.moving && !budget.piggy.hands.place && ${on}`, 'the piggy on its way in');
      const [x, y] = await page.run(body);
      await touchDrag(page, x, y, -200, 0);
      await there(page, 'savings');
      await page.until(`budget.piggy.hands.place === 'bar' && ${on}`, 'the piggy in its place');
      const [x2, y2] = await page.run(body);
      await touchDrag(page, x2, y2, -120, -60);
      expect((await page.run(`budget.deck.id`)) === 'savings', 'picked up, it turned the view');
      expect(await page.run(`budget.piggy.hands.free`), 'the piggy was not picked up');
      await finished(page);
    });

    await check('deck as the app opens no fade brings back a title that the views hide', async () => {
      // The browser draws a fade on to the end it had as it began, whatever hides the title meanwhile.
      const page = await home(dev.address, phone, onNew(`(() => {
        const { animate } = Element.prototype;
        window.faded_ = [];
        Element.prototype.animate = function (frames, options) {
          if (this.closest('.cap') && [frames].flat().some((frame) => 'opacity' in frame)) window.faded_.push(this);
          return animate.call(this, frames, options);
        };
      })()`));
      await page.until('budget.deck.on', 'the views');
      const [came, hidden] = await page.run(`[faded_.some((el) => el.closest('.cap h1')), faded_.filter((el) => el.matches('h1, .sync')).map((el) => el.textContent)]`);
      expect(came && !hidden.length, came ? `it brings back ${hidden}` : 'the title does not fade in');
      await finished(page);
    });

    await check('deck the list turns the week and keeps the view, the blue moves the view and keeps the week', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await swipe(page, 240, 600);
      await page.until(`budget.view.ago === 1 && !budget.view.settle`, 'the week before');
      expect((await page.run(`budget.deck.id`)) === 'budget', 'the list moved the view');
      await page.run(`budget.home.scrollTop = 0`);
      await swipe(page, -240);
      await there(page, 'worth');
      expect((await page.run(`budget.view.ago`)) === 1, 'the blue turned the week');
      // What there is now can be asked for again, whichever week the budget is on.
      await page.run(`(() => { const ask = window.fetch; window.refreshed_ = 0; window.fetch = (url, options) => (String(url) === '/api/refresh' && refreshed_++, ask(url, options)); })()`);
      await touchDrag(page, 200, 190, 0, 260);
      await page.until(`refreshed_ === 1`, 'a pull to ask for the figures');
      await finished(page);
    });

    await check('deck the arrows turn the weeks, and only past the present one does the right one go on', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await pressKey(page, 'ArrowLeft');
      await page.until(`budget.view.ago === 1 && !budget.view.settle`, 'the week before');
      await pressKey(page, 'ArrowRight');
      await page.until(`budget.view.ago === 0 && !budget.view.settle`, 'this week');
      expect((await page.run(`budget.deck.id`)) === 'budget', 'the right arrow left the budget from an earlier week');
      await pressKey(page, 'ArrowRight');
      await there(page, 'worth');
      await pressKey(page, 'ArrowLeft');
      await there(page, 'budget');
      expect((await page.run(`budget.view.ago`)) === 0, 'the left arrow turned the week on the way back');
      await finished(page);
    });

    await check('deck a second finger leaves a swipe going, which ends on a view', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      await touch(page, 'touchStart', [200, 190], [100, 600, 2]);
      for (const x of [150, 100, 60]) await touch(page, 'touchMove', [x, 190], [100, 600, 2]);
      await touch(page, 'touchEnd');
      await there(page, 'worth');
      expect(await page.run(`budget.deck.where === 1 && !budget.view.held`), `it stands at ${await page.run(`budget.deck.where`)}`);
      await finished(page);
    });

    await check('deck everything but the budget going during a swipe leaves the home whole', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      await page.run(answers(`/^\\/api\\/accounts$/`, `(all) => ({ ...all, accounts: all.accounts.filter((a) => a.counts).slice(0, 1), assets: [], left_out: [] })`));
      await page.run(`budget.deck.load()`);
      for (const x of [150, 100]) await touch(page, 'touchMove', [x, 190]);
      await touch(page, 'touchEnd');
      await page.until(`!budget.deck.moving && !document.querySelector('.sw-names') && !budget.deck.away`, 'the home of the budget alone');
      expect(await page.run(`(() => {
        const big = document.querySelector('.cap .big');
        return budget.deck.where === 0 && big.getBoundingClientRect().left >= 0 && getComputedStyle(big).visibility === 'visible' && !big.style.translate && !document.querySelector('.week').matches('.sw-moving, .sw-strip, [data-view]');
      })()`), 'the budget is left part-way');
      await finished(page);
    });

    await check('deck a mouse pressed while a finger holds a swipe ends the swipe on a view', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      expect(await page.run(`budget.deck.moving`), 'the finger holds nothing');
      await page.run(`document.querySelector('.paper').dispatchEvent(new PointerEvent('pointerdown', { pointerId: 99, pointerType: 'mouse', isPrimary: true, bubbles: true, clientX: 200, clientY: 700 }))`);
      await page.until(`!budget.deck.moving`, 'the views to stand still');
      expect(await page.run(`Number.isInteger(budget.deck.where) && !budget.view.held`), `they stand at ${await page.run(`budget.deck.where`)}`);
      await touch(page, 'touchEnd');
      await finished(page);
    });

    await check('deck the home giving way to a message during a swipe leaves nothing moving', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      await page.run(`budget.apply({ ...budget.view.page, state: 'disconnected', period: undefined })`);
      await touch(page, 'touchEnd');
      await page.until(`!budget.deck.moving && !budget.deck.away && budget.deck.where === 0`, 'the views to be at rest on the budget');
      await finished(page);
    });

    await check('deck a phone turned during a swipe and back again has the whole bar in view', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const turn = (width, height) => page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: true });
      // How far the end of the bar is from the end of the last of the savings, which fill it on their view.
      const short = `(() => { const end = (el) => el.getBoundingClientRect().right; return Math.abs(end(document.querySelector('.sw-whole')) - end([...document.querySelectorAll('.sw-part.savings')].at(-1))); })()`;
      await to(page, 'worth');
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      await turn(700, 390);
      await page.until(`innerWidth === 700`, 'the phone on its side');
      for (const x of [150, 100]) await touch(page, 'touchMove', [x, 190]);
      await touch(page, 'touchEnd');
      await there(page, 'savings');
      await page.until(`${short} < 4`,'the whole bar on its side');
      await turn(phone.width, phone.height);
      await page.until(`innerWidth === ${phone.width} && ${short} < 4`, 'the whole bar upright');
      await finished(page);
    });

    await check('deck an age line that has faded out with the scroll takes no press', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const pressed = `(() => {
        const age = document.querySelector('.cap .sync');
        const { left, top, width, height } = age.getBoundingClientRect();
        return age.contains(document.elementFromPoint(left + width / 2, top + height / 2));
      })()`;
      expect(await page.run(pressed), 'it cannot be pressed while it shows');
      // Part of the way up: scrolled right up, it is put away altogether.
      for (let top = 20; (await page.run(`+document.querySelector('.cap').style.getPropertyValue('--p')`)) < 0.4; top += 20) {
        await page.run(`budget.home.scrollTop = ${top}`);
        await pause(50);
      }
      await page.until(`+getComputedStyle(document.querySelector('.cap .sync')).opacity === 0`, 'the age to fade out');
      expect(!(await page.run(pressed)), 'it is pressed unseen');
      await page.run(`budget.home.scrollTop = 0`);
      await page.until(pressed, 'it to be there to press again');
      await finished(page);
    });

    await check('deck back on an earlier week no age of the figures lies over its title', async () => {
      const page = await home(dev.address, phone, (p) => p.send('Page.addScriptToEvaluateOnNewDocument', { source: `(() => {
        const every = window.setInterval;
        window.ticks_ = [];
        window.setInterval = (run, ms, ...rest) => (ms === 5000 && ticks_.push(run), every(run, ms, ...rest));
      })()` }));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await pressKey(page, 'ArrowLeft');
      await page.until(`budget.view.ago === 1 && !budget.view.settle`, 'the week before');
      await to(page, 'worth');
      await page.run(`ticks_.forEach((run) => run())`);
      await page.run(`budget.deck.to('budget')`);
      expect(await page.run(`!document.querySelector('.cap .sync').checkVisibility({ visibilityProperty: true })`), 'the age is on show');
      await there(page, 'budget');
      await finished(page);
    });

    for (const size of [{ width: 320, height: 640 }, computer]) {
      await check(`deck every view fits at ${size.width} wide`, async () => {
        const page = await home(dev.address, size);
        await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
        for (const id of ['worth', 'savings', 'investments', 'budget']) {
          await to(page, id);
          await fits(page);
          if (size === computer && id !== 'budget') {
            const beside = await page.run(`document.querySelector('.sw-panel.here').getBoundingClientRect().left >= document.querySelector('.week .hero').getBoundingClientRect().right`);
            expect(beside, `the blue does not stand beside the list of ${id}`);
          }
        }
        await finished(page);
      });
    }

    await check('deck in a computer’s window a click on any view’s name goes there', async () => {
      const page = await home(dev.address, computer);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'investments');
      for (const id of ['budget', 'investments', 'worth', 'savings']) {
        const [x, y] = await page.run(`(() => { const r = document.querySelector('.sw-list button[data-view="${id}"]').getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
        for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 });
        await there(page, id);
      }
      await finished(page);
    });

    await check('deck with less motion a view is there at once', async () => {
      const page = await home(dev.address, phone, (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      expect(await page.run(`(budget.deck.to('savings'), !budget.deck.moving && budget.deck.where === 2)`), 'it moves there');
      await finished(page);
    });
  });

  await withState('one-account', '', async (dev) => {
    await check('deck with the budget’s account alone nothing is added, and the blue turns the week', async () => {
      const page = await home(dev.address, phone);
      await pause(300);
      expect(await page.run(`!document.querySelector('[class*="sw-"]')`), 'something of the views is on the page');
      await swipe(page, 240);
      await page.until(`budget.view.ago === 1`, 'the week before');
      await finished(page);
    });
  });
}

async function figures(helpers) {
  const { withState, check, finished, phone, expect, pause } = helpers;
  const { home, to } = tools(helpers);

  await withState('swipe', 'sam', async (dev) => {
    await check('deck a member has a total of their own and nothing names what they cannot see', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const found = await page.run(names);
      expect(found.join() === 'Budget,Net worth,Savings', `the names are ${found}`);
      let seen = '';
      for (const id of ['worth', 'savings']) {
        await to(page, id);
        if (id === 'worth') expect((await page.run(`budget.deck.figure.value`)) === '€25,592.80', 'the total');
        if (id === 'savings') await page.until(`${list}.includes('In and out')`, 'what went in and out');
        seen += await page.run(`document.getElementById('app').innerText`);
      }
      const theirs = ['Current account', 'Holiday pocket', 'Credit card', 'Car loan', 'Company pension', 'Harbour World'].filter((name) => seen.includes(name));
      expect(!theirs.length, `the page names ${theirs}`);
      await finished(page);
    });
  });

  await withState('swipe-edges', '', async (dev) => {
    await check('deck what cannot be counted is named, a card paid over owes nothing and an overdraft is a minus', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'worth');
      const text = (await page.run(list)).replaceAll('\u00a0', ' ');
      for (const words of ['No exchange rate', 'CHF 640.00', '−€35.00', 'As of 4 Feb', 'Sample Savings needs reconnecting']) {
        expect(text.includes(words), `the list does not say ${words}`);
      }
      const card = await page.run(`${row('Credit card')}.innerText`);
      expect(card.includes('Nothing owed') && !/[−-]\s*€/.test(card), `the card reads ${card}`);
      await to(page, 'savings');
      expect((await page.run(list)).includes('Sample Savings needs reconnecting'), 'the savings do not say which bank to reconnect');
      await finished(page);
    });

    for (const size of [phone, { width: 320, height: 640 }]) {
      await check(`deck what a total leaves out is said under it, once, clear of the piggy and the bar at ${size.width} wide`, async () => {
        const page = await home(dev.address, size);
        await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
        await to(page, 'worth');
        await page.until(`${said}.includes('Without Franc account')`, 'the account left out, under the figure');
        expect(!(await page.run(list)).includes('Without Franc account'), 'it is said twice');
        // The piggy walks to its place, which is where it is looked at.
        const pig = `JSON.stringify(document.querySelector('.pet').shadowRoot.querySelector('[data-p=root]').getBoundingClientRect())`;
        let was;
        for (let is = await page.run(pig); is !== was; is = await page.run(pig)) {
          was = is;
          await pause(700);
        }
        const [line, body, bar] = await page.run(`(() => {
          const words = document.createRange();
          words.selectNodeContents(document.querySelector('.sw-say:not([hidden]) .sw-out'));
          const box = (of) => of.getBoundingClientRect().toJSON();
          return [box(words), box(document.querySelector('.pet').shadowRoot.querySelector('[data-p=root]')), box(document.querySelector('.week .bar'))];
        })()`);
        expect(line.bottom <= bar.top, 'the line lies on the bar');
        expect(line.right <= body.left || line.bottom <= body.top, `the piggy at ${body.left},${body.top} covers the line, which ends at ${line.right},${line.bottom}`);
        await finished(page);
      });
    }

    await check('deck a card whose debt is not known does not read as one, and is named', async () => {
      const page = await home(dev.address, phone, onNew(answers(`/^\\/api\\/accounts$/`, `(all) => ({
        ...all,
        accounts: all.accounts.map((a) => (a.kind === 'card' ? { ...a, owes: undefined, why: 'card', balance: 460000 } : a)),
        left_out: [...all.left_out, { id: 'card', name: 'Credit card', why: 'card' }],
      })`)));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'worth');
      const card = await page.run(`${row('Credit card')}.innerText`);
      expect(card.includes('Owed not known') && !/[−-]\s*€/.test(card), `the card reads ${card}`);
      expect((await page.run(list)).includes('Without Franc account and Credit card.'), 'it is not named as left out');
      await page.until(`${said}.includes('Without 2 accounts')`, 'how many are left out, under the figure');
      await finished(page);
    });
  });

  await withState('swipe', '', async (dev) => {
    await check('deck a gain with no rate to the person’s currency is not added in', async () => {
      const page = await home(dev.address, phone, onNew(answers(`/^\\/api\\/assets\\//`, `(holding) => ({ ...holding, theirs: undefined })`)));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'investments');
      await page.until(`${said}.includes(' on 2 of 4')`, 'the gain of the two in euros');
      await finished(page);
    });

    await check('deck the savings and the investments name what their own figure leaves out', async () => {
      const page = await home(dev.address, phone, onNew(answers(`/^\\/api\\/accounts$/`, `(all) => ({
        ...all,
        left_out: [...all.accounts.filter((a) => a.kind === 'savings'), ...all.assets.filter((a) => a.kind === 'shares').slice(0, 2)].map((a) => ({ id: a.id, name: a.name, why: 'rate' })),
      })`)));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      for (const id of ['savings', 'investments']) {
        await to(page, id);
        const [line, rows] = await page.run(`[document.querySelector('.sw-panel.here .sw-left')?.textContent || '', [...document.querySelectorAll('.sw-panel.here .sw-line b')].map((b) => b.textContent)]`);
        expect(line.startsWith('Without ') && rows.some((name) => line.includes(name)), `the ${id} say “${line}”`);
      }
      await finished(page);
    });

    await check('deck what never moved money, or no known amount, is not among what went in and out', async () => {
      const page = await home(dev.address, phone, onNew(answers(`/\\/entries$/`, `(got) => ({
        ...got,
        entries: [
          { id: 'x', date: '2027-02-09', name: 'Refused payment', signed: -100, kind: 'declined' },
          { id: 'y', date: '2027-02-09', name: 'Paid in francs', signed: 0, kind: 'foreign' },
          ...got.entries,
        ],
      })`)));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'savings');
      await page.until(`${list}.includes('In and out')`, 'what went in and out');
      expect(!(await page.run(list)).includes('Refused payment'), 'a declined payment is listed');
      expect(!(await page.run(list)).includes('Paid in francs'), 'a payment of an unknown amount is listed');
      await finished(page);
    });

    await check('deck a price line has no gap in its numbers, and none that reads as a fall across a split', async () => {
      const page = await home(dev.address, phone);
      const lines = await page.run(`(() => {
        const of = { kind: 'shares', id: 'x', name: 'x', units: 100000000, price: 1000000, currency: 'EUR', worth: 100, mine: true };
        const draw = (closes, jumps) => budget.worth.line({ of, id: 'x', name: 'x', group: 'investments', worth: 100, step: 0 },
          { code: 'EUR', decimals: 2 }, { rich: true, closes, jumps }).querySelector('.sw-spark path')?.getAttribute('d') || '';
        const day = (n) => kit.addDays(budget.view.page.today, n);
        // Ten closes within one fortnight, and a year of them that splits ten for one half-way.
        const few = Array.from({ length: 10 }, (_, i) => [day(-10 + i), 100 + i]);
        const split = Array.from({ length: 50 }, (_, i) => [day(-343 + 7 * i), i < 25 ? 1000 + i : 100 + i]);
        return [draw(few, []), draw(split, [split[25][0]])];
      })()`);
      expect(!lines.join('').includes('NaN'), `the paths are ${lines}`);
      const start = +lines[1].slice(1).split(',')[0];
      expect(start > 20, `the line across a split begins at ${start}, before it`);
      await finished(page);
    });
  });
}

async function reading(helpers) {
  const { withState, check, finished, phone, expect, pause, inSettings, tap, quoted } = helpers;
  const { home, to, there, touch } = tools(helpers);
  const besides = `asked_.filter((url) => /entries|assets\\//.test(url)).length`;
  const watched = onNew(answers(`/^\\/api\\/(accounts|assets\\/)/`, `() => undefined`));

  await withState('swipe', '', async (dev) => {
    await check('deck reads the lists’ own only once the budget is left, and again only for new accounts', async () => {
      const page = await home(dev.address, phone, watched);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      expect((await page.run(besides)) === 0, 'they are read with the home');
      await to(page, 'savings');
      await page.until(`${list}.includes('In and out')`, 'what went in and out');
      await page.settled();
      const read = await page.run(besides);
      await page.run(`budget.deck.load()`);
      await page.settled();
      expect((await page.run(besides)) === read, 'the same accounts had them read again');
      await finished(page);
    });

    await check('deck coming back from a page reads the accounts again, and the view and its place stay', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'worth');
      await page.run(`budget.home.scrollTop = 420`);
      const scrolled = await page.run(`budget.home.scrollTop`);
      await page.run(`${row('Company pension')}.click()`);
      await page.until(`heading_() === 'Company pension'`, 'the pension');
      await page.run(answers(`/^\\/api\\/accounts$/`, `(all) => ({ ...all, accounts: all.accounts.map((a) => (a.name === 'Rainy day' ? { ...a, name: 'Added elsewhere' } : a)) })`));
      await page.run(`history.back()`);
      await page.until(`${list}.includes('Added elsewhere')`, 'what was added elsewhere');
      await there(page, 'worth');
      expect((await page.run(`budget.home.scrollTop`)) === scrolled, 'the list has moved');
      await finished(page);
    });

    await check('deck a list that failed to read is drawn once read again', async () => {
      const page = await home(dev.address, phone, onNew(answers(`/entries$/`, `() => (window.failed_ ? undefined : { error: 'internal' })`)));
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'savings');
      await page.settled();
      expect(!(await page.run(list)).includes('In and out'), 'it was not refused');
      await page.run(`window.failed_ = true; budget.deck.load()`);
      await page.until(`${list}.includes('In and out')`, 'what went in and out');
      await finished(page, ['500']);
    });

    await check('deck accounts that answer during a swipe change the figure and the rows together', async () => {
      const page = await home(dev.address, phone, watched);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'worth');
      await page.settled();
      const read = await page.run(besides);
      await page.run(answers(`/^\\/api\\/accounts$/`, `(all) => ({ ...all, accounts: all.accounts.map((a) => (a.name === 'Rainy day' ? { ...a, balance: a.balance + 100000, worth: a.worth + 100000 } : a)) })`));
      await touch(page, 'touchStart', [320, 190]);
      for (const x of [290, 250, 200]) await touch(page, 'touchMove', [x, 190]);
      await page.run(`budget.deck.load()`);
      await page.settled();
      for (const x of [150, 100]) await touch(page, 'touchMove', [x, 190]);
      await touch(page, 'touchEnd');
      await there(page, 'savings');
      const figure = await page.run(`budget.deck.figure.value`);
      expect(figure === '€16,750.00', `the figure is ${figure}`);
      const rainy = await page.run(`${row('Rainy day')}.innerText`);
      expect(rainy.includes('15,250.00'), `the row reads ${rainy}`);
      await page.until(`${besides} > ${read}`, 'what the lists say besides, for the new accounts');
      await finished(page);
    });

    await check('deck an older reading of the accounts that answers last is let go', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'worth');
      await page.run(answers(`/^\\/api\\/accounts$/`, `async (all) => {
        if (window.held_) return undefined;
        await new Promise((go) => (window.held_ = go));
        return { ...all, accounts: all.accounts.map((a) => (a.counts ? { ...a, name: 'Stale name' } : a)) };
      }`));
      await page.run(`void (window.older_ = budget.deck.load())`);
      await page.until(`!!window.held_`, 'the older reading to be held');
      await page.run(`budget.deck.load()`);
      await page.run(`held_(), older_`);
      await pause(200);
      expect(!(await page.run(list)).includes('Stale name'), 'the older reading is drawn');
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('deck accounts switched into the budget leave the home and its views following', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      const balance = await page.run(`document.querySelector('.cap .big').value`);
      for (const [bank, account] of [['Example Bank', 'Budget'], ['Sample Bank', 'Savings']]) {
        const toggle = `[...top_().querySelectorAll('.sw-acc')].find((r) => r.querySelector('b').textContent === ${quoted(account)})?.querySelector('input')`;
        await inSettings(page);
        await tap(page, 'button.row', bank);
        await page.until(`heading_() === ${quoted(bank)} && !!${toggle} && !!top_().querySelector('.sw-sees:not(:empty)')`, bank);
        await page.run(`${toggle}.click()`);
        await tap(page, 'button', 'Share it and put it in', 'document');
        await page.until(`${toggle}.checked && document.getElementById('sheet').hidden`, `${account} in the budget`);
        await page.run(`budget.leave(); budget.leave()`);
        await page.until(`!budget.stack.length`, 'the home');
      }
      await page.until(`document.querySelector('.cap .big').value !== ${quoted(balance)}`, 'the balance with them in it');
      await to(page, 'worth');
      await page.until(`${row('Savings')}?.innerText.includes('Budget, ')`, 'Savings in the budget, among the everyday');
      expect(await page.run(`${row('Savings')}.classList.contains('everyday')`), 'it is still under Savings');
      // What is left there holds nothing, and the view of it is still to be had.
      await to(page, 'savings');
      expect((await page.run(`budget.deck.figure.value`)) === '€0.00', 'the savings that are left');
      await to(page, 'budget');
      await there(page, 'budget');
      await finished(page);
    });
  });
}

async function theWayBack(helpers) {
  const { withState, check, finished, phone, expect, backWord, fromMenu } = helpers;
  const { home, to, there } = tools(helpers);
  const gone = `!document.querySelector('#app > .screen.over')`;

  await withState('swipe', '', async (dev) => {
    await check('deck a page opened from a view names it, and back returns there at the same scroll', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'savings');
      await page.run(`${row('Rainy day')}.click()`);
      await page.until(`heading_() === 'Rainy day'`, 'the account');
      expect((await backWord(page)) === 'Savings', `it leads back to ${await backWord(page)}`);
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(gone, 'the home');
      await there(page, 'savings');

      await to(page, 'worth');
      await page.run(`budget.home.scrollTop = 420`);
      const scrolled = await page.run(`budget.home.scrollTop`);
      await page.run(`${row('Company pension')}.click()`);
      await page.until(`heading_() === 'Company pension'`, 'the pension');
      expect((await backWord(page)) === 'Net worth', `it leads back to ${await backWord(page)}`);
      await page.run(`history.back()`);
      await page.until(gone, 'the home');
      await there(page, 'worth');
      expect((await page.run(`budget.home.scrollTop`)) === scrolled, 'the list has moved');

      await to(page, 'budget');
      await fromMenu(page, 'Accounts', 'Accounts');
      expect((await backWord(page)) === 'Budget', `it leads back to ${await backWord(page)}`);
      await finished(page);
    });

    await check('deck a page over a view that goes leads back to the budget, and says so', async () => {
      const page = await home(dev.address, phone);
      await page.until(`!!document.querySelector('.sw-list button')`, 'the names');
      await to(page, 'savings');
      await fromMenu(page, 'Accounts', 'Accounts');
      await page.run(answers(`/^\\/api\\/accounts$/`, `(all) => ({ ...all, accounts: all.accounts.filter((a) => a.kind !== 'savings') })`));
      await page.run(`budget.deck.load()`);
      await page.until(`budget.deck.id === 'budget'`, 'the savings to go');
      expect((await backWord(page)) === 'Budget', `it leads back to ${await backWord(page)}`);
      await finished(page);
    });

    await check('deck a page opened by its address names the view once the views are read', async () => {
      const page = await home(`${dev.address}#/trends`, phone);
      await page.until(`top_().querySelector('button.backto')?.textContent.trim() === 'Budget'`, 'the way back to the budget');
      await finished(page);
    });
  });

  await withState('one-account', '', async (dev) => {
    await check('deck with no other view the way back says Home', async () => {
      const page = await home(dev.address, phone);
      await fromMenu(page, 'Accounts', 'Accounts');
      expect((await backWord(page)) === 'Home', `it leads back to ${await backWord(page)}`);
      await finished(page);
    });
  });
}
