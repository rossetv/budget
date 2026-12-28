// How the piggy shows where money goes. The server's answers are changed on the way in, and the piggy's clock is
// stepped by hand, so that nothing here waits for a scene to play out.

const HELPERS = `
  // The next answers about this period, and a bank that answers only when told to.
  const ask_ = window.fetch;
  const json_ = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } });
  window.fetch = (url, options) => {
    if (window.next_ && String(url) === '/api/period?ago=0') return Promise.resolve(json_(window.next_));
    if (String(url) === '/api/refresh') return new Promise((done) => (window.bank_ = (body, status) => done(json_(body, status))));
    return ask_(url, options);
  };
  // Every coin thrown: where it starts and ends, and which row's sum that is.
  window.coins_ = [];
  new MutationObserver((changes) => {
    const app = document.querySelector('#app').getBoundingClientRect();
    for (const coin of changes.flatMap((c) => [...c.addedNodes]).filter((n) => n.matches?.('.petcoin'))) {
      const frames = coin.getAnimations()[0].effect.getKeyframes();
      const [from, to] = [frames[0], frames.at(-1)].map((f) => f.transform.match(/-?[\\d.]+(?=px)/g).map((n) => Number(n) + 8.5));
      const rowAt = ([x, y]) =>
        [...budget.pager.querySelectorAll('.buy')].find((row) => {
          const b = row.getBoundingClientRect();
          return x > b.left - app.left && x < b.right - app.left && y > b.top - app.top && y < b.bottom - app.top;
        })?.querySelector('.what').textContent;
      window.coins_.push({ from, to, fromRow: rowAt(from), toRow: rowAt(to) });
    }
  }).observe(document.querySelector('#app'), { childList: true });
  // The rows that are drawn unseen.
  window.unseen_ = () =>
    [...budget.pager.querySelectorAll('li')]
      .filter((li) => li.getAnimations().some((a) => a.effect.getKeyframes().every((k) => k.opacity === '0')))
      .map((li) => li.querySelector('.what > *').textContent);
  window.frames_ = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  // Plays out whatever the piggy has to do, and tells what was seen of it on the way.
  window.play_ = (steps = 900) => {
    const { pet } = budget.piggy;
    const seen = { faces: [], turned: 0, high: 0, left: 999 };
    pet.each(1);
    pet.each(0.3);
    for (let i = 0; i < steps && pet.busy; i++) {
      pet.tick(0.034);
      seen.faces.push(pet.face);
      seen.turned = Math.max(seen.turned, pet.pose.spin);
      seen.high = Math.max(seen.high, pet.h);
      seen.left = Math.min(seen.left, pet.x);
    }
    return seen;
  };
  // The figures as they are, changed, and read again.
  window.answer_ = (change) => {
    const next = JSON.parse(JSON.stringify(window.next_ || budget.view.page));
    change(next, next.period);
    window.next_ = next;
    return budget.reread();
  };
  let made_ = 0;
  // A new row at the head of the list, like one that is there.
  window.spend_ = (period, extra) => {
    const model = period.days.flatMap((d) => d.purchases).find((p) => p.as === 'spending');
    const id = 'new' + ++made_;
    period.days[0].purchases.unshift({ ...model, id, name: 'Shop ' + id, amount: 100 + made_, excluded: false, ...extra });
  };
`;

// Its feet on the ground, at the end of what is left, with nothing more to do.
const AT_REST = `(() => {
  const { pet, at } = budget.piggy;
  const ends = [...document.querySelectorAll('.foot .bar i')].filter((i) => i.offsetWidth > 0).map((i) => i.getBoundingClientRect().right);
  const x = document.querySelector('.pet').getBoundingClientRect().left + pet.x;
  const bar = document.querySelector('.foot .bar').getBoundingClientRect();
  // Its own half-width keeps it on a full bar.
  return at === 'bar' && !pet.busy && pet.h === 0 && Math.abs(x - Math.min(Math.max(...ends) - 11, bar.left + bar.width - 21)) < 2;
})()`;

// The household stands in mid-week: on a week's first day, the day before is last week's.
const WEDNESDAY = '2027-05-05';

export default async function piggyMoney(helpers) {
  const { withState, check, open, finished, expect, quoted } = helpers;
  // Tall enough for five rows under the figures.
  const tall = { width: 390, height: 1100 };

  async function standing(dev, before, size = tall) {
    const page = await open(dev.address, size, false, before);
    await page.settled();
    await page.run(HELPERS);
    await page.run('play_()');
    return page;
  }

  // Read again, and the list come to rest, so that a coin's ends can be told apart.
  const answer = (page, change) =>
    page.run(`answer_((next, period) => { ${change} })
      .then(() => budget.pager.getAnimations({ subtree: true }).forEach((a) => a.finish()))`);
  const coins = (page) => page.run('coins_.splice(0)');
  const rests = (page) => page.until(`(play_(), ${AT_REST})`, 'the piggy at rest at the end of the bar');

  // Asks the bank, lets it trot to the far end, and answers with the figures changed.
  async function asked(page, change) {
    await page.until(`!budget.view.busy && !unseen_().length`, 'the last check over');
    await page.run(`document.querySelector('.sync').click()`);
    await page.run('play_(150)');
    await page.run(`(() => {
      const next = JSON.parse(JSON.stringify(budget.view.page));
      const period = next.period;
      ${change};
      bank_({ ...next, nextTry: '' });
    })()`);
    await page.until(`!budget.view.busy`, 'the answer taken');
  }

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-money a purchase gets a coin onto its row, seven get five, and a booked one none', async () => {
      const page = await standing(dev);
      expect((await coins(page)).length === 0, 'opening the app threw a coin');
      await answer(page, `spend_(period)`);
      await page.run('play_()');
      let thrown = await coins(page);
      expect(thrown.length === 1 && thrown[0].toRow?.includes('Shop new1'), `one purchase threw ${quoted(thrown)}`);
      await rests(page);
      // Booked under another id, it is the same purchase.
      await answer(page, `period.days[0].purchases[0].id = 'booked'`);
      await page.run('play_()');
      expect((await coins(page)).length === 0, 'a booked purchase got a coin again');
      await answer(page, `for (let i = 0; i < 7; i++) spend_(period)`);
      await page.run('play_()');
      thrown = await coins(page);
      const rows = new Set(thrown.map((c) => c.toRow));
      expect(thrown.length === 5 && rows.size === 5 && !rows.has(undefined), `seven purchases threw ${quoted(thrown)}`);
      await rests(page);
      await finished(page);
    });

    await check('piggy-money a pending purchase booked otherwise gets no second coin, and a real second one does', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period, { pending: true, name: 'Cafe', amount: 300 })`);
      await page.run('play_()');
      await coins(page);
      const book = async (id, change) => {
        await answer(page, `Object.assign(period.days[0].purchases[0], { id: '${id}', ${change} })`);
        await page.run('play_()');
        return coins(page);
      };
      for (const [id, change] of [
        ['amount', 'amount: 320'],
        ['day', 'date: kit.addDays(period.days[0].date, -1)'],
        ['name', `name: 'Cafe Ltd'`],
      ]) {
        const thrown = await book(id, change);
        expect(!thrown.length, `booked with another ${id}, it threw ${quoted(thrown)}`);
      }
      // Booked at another amount in the same answer as a second purchase there.
      await answer(page, `
        period.days[0].purchases[0].id = 'last';
        period.days[0].purchases[0].pending = false;
        period.days[0].purchases[0].amount = 340;
        spend_(period, { name: 'Cafe Ltd', amount: 500 });
      `);
      await page.run('play_()');
      let thrown = await coins(page);
      expect(thrown.length === 1, `a booking and a second purchase threw ${quoted(thrown)}`);
      await answer(page, `spend_(period, { as: 'income', topUp: true, pending: true, name: 'Allowance', amount: -9000 })`);
      await page.run('play_()');
      await coins(page);
      thrown = await book('topped', 'pending: false, date: kit.addDays(period.days[0].date, -1)');
      expect(!thrown.length, `a top-up booked on another day threw ${quoted(thrown)}`);
      await finished(page);
    });

    await check('piggy-money a purchase that finds it nowhere gets no coin later, and one before it is in gets its coin', async () => {
      const page = await standing(dev);
      const bar = (display) => page.run(`document.querySelector('.foot .bar').style.display = '${display}'`);
      await bar('none');
      await answer(page, `spend_(period)`);
      expect(!(await page.run('unseen_().length')), 'a row waits unseen for a piggy with no place');
      await bar('');
      await answer(page, `spend_(period)`);
      await page.run('play_()');
      const thrown = await coins(page);
      expect(thrown.length === 1 && thrown[0].toRow?.includes('Shop new2'), `back in its place, it threw ${quoted(thrown)}`);
      // It is on its way in again.
      await bar('none');
      await page.run('budget.piggy.moved(), budget.piggy.at');
      await bar('');
      expect(await page.run('budget.piggy.at === "bar" && budget.piggy.entering'), 'it was not on its way in');
      await answer(page, `spend_(period)`);
      await page.run('play_()');
      expect((await coins(page)).length === 1, 'a purchase that came while it was on its way in got no coin');
      await rests(page);
      // Neither what was waiting when its place went, nor what it had yet to tell when it was taken over, comes later.
      for (const [what, cut] of [
        ['its place gone as it came in', async () => {
          await bar('none');
          await page.run('budget.piggy.moved(), budget.piggy.at');
          await bar('');
          await page.run('budget.piggy.at');
          await answer(page, `spend_(period)`);
          await bar('none');
          await page.run('budget.piggy.moved(), budget.piggy.at');
          await bar('');
        }],
        ['taken over', async () => {
          await answer(page, `spend_(period)`);
          await answer(page, `spend_(period)`);
          await page.run('void budget.piggy.pet.now()');
        }],
      ]) {
        await rests(page);
        await cut();
        await coins(page);
        await answer(page, `spend_(period)`);
        await page.run('play_()');
        const late = await coins(page);
        expect(late.length === 1, `${what}, the next purchase threw ${quoted(late)}`);
      }
      // As the app opens, before the piggy first comes: its coin waits for it.
      const early = await open(dev.address, tall);
      await early.settled();
      await early.run(HELPERS);
      await early.run('void budget.piggy.pet.stop()');
      expect(await early.run('budget.piggy.x === undefined'), 'the piggy was there already');
      await answer(early, `spend_(period)`);
      await early.run('play_()');
      await early.run('play_()');
      const first = await coins(early);
      expect(first.length === 1, `before the piggy first came, a purchase threw ${quoted(first)}`);
      await finished(early);
      await finished(page);
    });

    await check('piggy-money a pending purchase left behind in the old week takes no coin from the new one', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period, { pending: true, name: 'Cafe', amount: 300 })`);
      await page.run('play_()');
      await coins(page);
      await rests(page);
      await answer(page, `
        const model = period.days.flatMap((d) => d.purchases).find((p) => p.name === 'Cafe');
        period.first = period.next;
        period.next = kit.addDays(period.first, 7);
        period.last = kit.addDays(period.first, 6);
        period.days = [{ date: period.first, total: 450,
          purchases: [{ ...model, id: 'again', date: period.first, amount: 450, pending: false }] }];
      `);
      await page.run('play_()');
      const thrown = await coins(page);
      expect(thrown.length === 1 && thrown[0].toRow?.includes('Cafe'), `the new week's purchase threw ${quoted(thrown)}`);
      await finished(page);
    });

    await check('piggy-money after asking the bank, each new row waits for its own coin, and not for ever', async () => {
      const page = await standing(dev);
      // Tells how long each new row may wait.
      const found = async (count) => {
        await rests(page);
        await asked(page, `for (let i = 0; i < ${count}; i++) spend_(period)`);
        const waits = await page.run(`budget.pager.getAnimations({ subtree: true })
          .filter((a) => a.effect.target.matches('li') && a.effect.getKeyframes().every((k) => k.opacity === '0'))
          .map((a) => a.effect.getComputedTiming().endTime)`);
        await page.run('play_()');
        return waits.sort((a, b) => a - b);
      };
      const five = await found(5);
      expect(five.length === 5, `of five new rows ${five.length} wait for their coins`);
      expect(five[4] <= 3500, `they may wait ${quoted(five)} ms`);
      const one = await found(1);
      expect(one.length === 1 && one[0] <= 3500, `one alone may wait ${quoted(one)} ms`);
      await finished(page);
    });

    await check('piggy-money a new row is unseen until its coin lands, and a redraw meanwhile does not show it', async () => {
      const page = await standing(dev);
      // Read and looked at in one go, before any of the piggy's clock has run.
      const look = (change) => page.run(`answer_((next, period) => { ${change} }).then(() => unseen_())`);
      let unseen = await look(`spend_(period); spend_(period)`);
      expect(unseen.length === 2, `drawn, the unseen rows were ${quoted(unseen)}`);
      const longest = await page.run(`Math.max(...budget.pager.getAnimations({ subtree: true })
        .filter((a) => a.effect.target.matches('li')).map((a) => a.effect.getComputedTiming().endTime))`);
      expect(longest <= 3500, `a row may stay unseen for ${longest} ms`);
      unseen = await look(`period.days[0].purchases.at(-1).name = 'Renamed'`);
      expect(unseen.length === 2, `drawn again, the unseen rows were ${quoted(unseen)}`);
      // The coins are thrown, and each lands in its turn.
      await page.run(`play_(), Promise.all(document.getAnimations()
        .filter((a) => a.effect.target.matches('.petcoin')).map((a) => (a.finish(), a.finished))).then(frames_)`);
      unseen = await page.run('unseen_()');
      expect(!unseen.length, `their coins landed, and these are unseen: ${quoted(unseen)}`);
      await finished(page);
    });

    await check('piggy-money a new row shows at once when its coin is not going to come', async () => {
      const page = await standing(dev);
      const cuts = {
        'a tap': `document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`,
        'a scroll': `budget.home.dispatchEvent(new Event('scroll'))`,
        'the piggy taken over': `budget.piggy.pet.now()`,
        'its place gone': `document.querySelector('.foot .bar').style.display = 'none'; budget.piggy.moved()`,
        'a page opened': `budget.push('goals')`,
      };
      for (const [what, cut] of Object.entries(cuts)) {
        await page.run(`document.querySelector('.foot .bar').style.display = ''`);
        await rests(page);
        const [before, after] = await page.run(`answer_((next, period) => spend_(period)).then(async () => {
          const before = unseen_().length;
          ${cut};
          await frames_();
          return [before, unseen_().length];
        })`);
        expect(before === 1 && after === 0, `${what}: ${before} unseen before it and ${after} after`);
      }
      await page.run('budget.pop()');
      await rests(page);
      const seven = await page.run(`answer_((next, period) => { for (let i = 0; i < 7; i++) spend_(period); }).then(() => unseen_())`);
      expect(seven.length === 5, `of seven new rows ${seven.length} wait unseen`);
      // Behind a check that has yet to be answered, a coin would be too long in coming.
      await rests(page);
      await page.until('!unseen_().length', 'the five seen');
      await page.run(`document.querySelector('.sync').click()`);
      await page.run('play_(150)');
      const late = await page.run(`answer_((next, period) => spend_(period)).then(() => unseen_())`);
      expect(!late.length, `waiting on the bank, it holds ${quoted(late)}`);
      await finished(page);
    });

    await check('piggy-money money back goes from its row into the slot, and a purchase meanwhile is not lost', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period, { as: 'refund', amount: -500, name: 'Returned' })`);
      // While that plays, another purchase.
      await answer(page, `spend_(period)`);
      expect(await page.run('budget.piggy.pet.busy'), 'the refund was not being played');
      const seen = await page.run('play_()');
      const thrown = await coins(page);
      expect(thrown.length === 2, `a refund and then a purchase threw ${quoted(thrown)}`);
      expect(thrown[0].fromRow?.includes('Returned') && !thrown[0].toRow, `the money back went ${quoted(thrown[0])}`);
      expect(thrown[1].toRow?.includes('Shop'), `the purchase went ${quoted(thrown[1])}`);
      expect(seen.faces.includes('happy'), 'it was not pleased');
      await rests(page);
      await finished(page);
    });

    await check('piggy-money the top-up feeds it five coins and turns it over, after a purchase that came with it', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period); spend_(period, { as: 'income', topUp: true, amount: -9000 })`);
      let seen = await page.run('play_()');
      let thrown = await coins(page);
      const balance = await page.run(`(() => {
        const b = document.querySelector('.cap .big').getBoundingClientRect();
        return [b.top, b.bottom];
      })()`);
      const fromBalance = (c) => c.from[1] > balance[0] && c.from[1] < balance[1];
      expect(thrown.length === 6 && thrown[0].toRow && thrown.slice(1).every(fromBalance), `they threw ${quoted(thrown)}`);
      expect(seen.faces.includes('star') && seen.turned > 180, `no stars or no somersault: it turned ${seen.turned}`);
      await rests(page);
      // One that starts a new period, where it is the only row.
      await answer(page, `
        const row = { ...period.days.flatMap((d) => d.purchases)[0], id: 'next', name: 'Allowance', as: 'income', topUp: true };
        period.first = period.next;
        period.next = kit.addDays(period.first, 7);
        period.last = kit.addDays(period.first, 6);
        period.spent = 0;
        period.days = [{ date: period.first, total: 0, purchases: [{ ...row, date: period.first }] }];
        period.now.budgetLeft = period.budget;
        period.now.balance = period.budget + period.now.extra;
      `);
      seen = await page.run('play_()');
      thrown = await coins(page);
      expect(thrown.length === 5 && seen.turned > 180, `a new period threw ${quoted(thrown)}`);
      await rests(page);
      await finished(page);
    });

    await check('piggy-money no coin for what arrives behind a sheet or a page, but one for what a touch held back', async () => {
      const page = await standing(dev);
      await page.run(`document.querySelector('.buy').click()`);
      await page.until(`(play_(), budget.piggy.at === 'sheet')`, 'the piggy on the sheet');
      await answer(page, `spend_(period)`);
      await page.run(`document.querySelector('#sheet .shut').click()`);
      await page.until(`document.querySelector('#sheet').hidden && budget.pager.textContent.includes('Shop new1')`, 'the new row');
      await rests(page);
      await page.run(`budget.push('goals')`);
      await answer(page, `spend_(period)`);
      await page.run('budget.pop()');
      await rests(page);
      const thrown = await coins(page);
      expect(thrown.length === 0, `out of sight, they threw ${quoted(thrown)}`);
      await page.run('budget.view.held = true');
      await answer(page, `spend_(period)`);
      await page.run('budget.view.held = false, budget.stillAgain(), play_()');
      expect((await coins(page)).length === 1, 'held back by a touch, it got no coin');
      await finished(page);
    });

    await check('piggy-money scrolled, no coin while the list hides it, and one from the small header', async () => {
      const page = await standing(dev, undefined, helpers.phone);
      for (const [scrolled, at, count] of [[200, 'bar', 0], [500, 'cap', 1]]) {
        await page.run(`budget.home.scrollTo(0, ${scrolled})`);
        await page.until(`(play_(), budget.piggy.at === ${quoted(at)} && !budget.piggy.pet.busy)`, `the piggy at the ${at}`);
        await answer(page, `spend_(period)`);
        await page.run('play_()');
        const thrown = await coins(page);
        expect(thrown.length === count, `scrolled ${scrolled}, they threw ${quoted(thrown)}`);
      }
      // A row below the foot of the screen: nothing to cough a coin onto.
      await page.run('budget.home.scrollTo(0, 0)');
      await rests(page);
      await answer(page, `spend_(period); period.days.at(-1).purchases.push(period.days[0].purchases.shift())`);
      const seen = await page.run('play_()');
      expect((await coins(page)).length === 0 && !seen.faces.includes('wow'), 'it hiccuped for a row out of sight');
      await finished(page);
      // On a computer the list lies beside the bar, not over it.
      const computer = await standing(dev, undefined, { width: 1280, height: 800 });
      await answer(computer, `spend_(period)`);
      await computer.run('play_()');
      expect((await coins(computer)).length === 1, 'on a computer a purchase got no coin');
      await finished(computer);
    });

    await check('piggy-money while the bank is asked it trots to the far end and back, cheering only for an answer', async () => {
      const page = await standing(dev);
      for (const [status, cheers] of [[200, true], [500, false]]) {
        await page.until(`!budget.view.busy`, 'the last check over');
        await page.run(`document.querySelector('.sync').click()`);
        const [left, busy] = await page.run('[play_(150).left, budget.piggy.pet.busy]');
        expect(left < 25 && busy, `it trotted only to ${left}, or stopped there`);
        await page.run(`bank_({ ...budget.view.page, nextTry: '' }, ${status})`);
        await page.until(`!budget.view.busy`, 'the answer taken');
        const back = await page.run('play_()');
        expect(back.high > 5 === cheers, `answered ${status}, it jumped ${back.high} high`);
        await rests(page);
      }
      await finished(page);
    });

    await check('piggy-money what the bank brings is played from the far end, and then it walks back', async () => {
      const page = await standing(dev);
      // For each, the end of the first coin that is at the piggy.
      for (const [what, change, end] of [
        ['a purchase', `spend_(period)`, 'from'],
        ['money back', `spend_(period, { as: 'refund', amount: -500 })`, 'to'],
        ['the top-up', `spend_(period, { as: 'income', topUp: true, amount: -9000 })`, 'to'],
      ]) {
        await rests(page);
        await coins(page);
        await asked(page, change);
        await page.run('play_()');
        const [first] = await coins(page);
        expect(first?.[end][0] < 120, `for ${what} the first coin met it at ${quoted(first?.[end])}`);
      }
      await rests(page);
      await finished(page);
    });

    await check('piggy-money after a pull on a phone, four new rows each wait for a coin that lands on them', async () => {
      const page = await standing(dev, undefined, helpers.phone);
      // The list is still pulled down when the answer is drawn and the first coins are thrown.
      await page.run(`document.querySelector('.sync').click()`);
      await page.run('play_(150)');
      await page.until('budget.pulled() > 50', 'the page pulled down');
      const unseen = await page.run(`(async () => {
        const next = JSON.parse(JSON.stringify(budget.view.page));
        for (let i = 0; i < 4; i++) spend_(next.period);
        bank_({ ...next, nextTry: '' });
        while (budget.view.busy) await new Promise((done) => setTimeout(done, 10));
        const unseen = unseen_().length;
        play_();
        return unseen;
      })()`);
      expect(unseen === 4, `of four new rows ${unseen} wait unseen`);
      const thrown = await coins(page);
      await page.until('budget.pulled() === 0', 'the page let go');
      const rows = await page.run(`(() => {
        const app = document.querySelector('#app').getBoundingClientRect();
        return [...budget.pager.querySelectorAll('.buy .sum')].slice(0, 4).map((sum) => {
          const b = sum.getBoundingClientRect();
          return b.top + b.height / 2 - app.top;
        });
      })()`);
      const off = rows.map((y) => Math.min(...thrown.map((c) => Math.abs(c.to[1] - y))));
      expect(thrown.length === 4 && off.every((d) => d < 5), `${thrown.length} coins land ${quoted(off)} off their rows`);
      await finished(page);
    });

    await check('piggy-money an answer that comes when the list hides it still ends its trot', async () => {
      const page = await standing(dev, undefined, helpers.phone);
      await page.run(`document.querySelector('.sync').click()`);
      await page.run('play_(150)');
      await page.run('budget.home.scrollTo(0, 200)');
      await page.run(`bank_({ ...budget.view.page, nextTry: '' })`);
      await page.until(`!budget.view.busy`, 'the answer taken');
      const busy = await page.run('play_(), budget.piggy.pet.busy');
      expect(!busy, 'it goes on sniffing for an answer it has had');
      await finished(page);
    });

    await check('piggy-money with motion reduced nothing flies and it goes nowhere', async () => {
      const page = await standing(dev, (p) =>
        p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      );
      await answer(page, `spend_(period); spend_(period, { as: 'income', topUp: true })`);
      await page.run(`document.querySelector('.sync').click()`);
      const seen = await page.run('play_()');
      expect((await coins(page)).length === 0, 'a coin flew');
      expect(!seen.faces.includes('star') && seen.turned === 0 && !(seen.left < 100), `it played all the same: ${seen.left}`);
      await finished(page);
    });
  }, WEDNESDAY);
}
