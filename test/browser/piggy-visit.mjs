// What the piggy does on a visit, and in what order. The figures are changed on the way in, what was played is read
// from the acts that are called for, and the piggy's clock is stepped by hand.

const PAGE = `
  window.play_ = () => {
    const { pet } = budget.piggy;
    pet.each(1);
    pet.each(0.3);
    for (let i = 0; i < 900 && pet.busy; i++) pet.tick(0.034);
  };
  // Lets all that is due play out, until nothing more is noted for a while, and gives the names noted since the
  // last time.
  window.played_ = async () => {
    for (let quiet = 0, i = 0; i < 30 && quiet < 3; i++) {
      play_();
      const before = noted_.length;
      await new Promise((done) => setTimeout(done, 340));
      play_();
      quiet = noted_.length === before && !budget.piggy.pet.busy ? quiet + 1 : 0;
    }
    return noted_.splice(0);
  };
  // The figures as they are on show, changed.
  window.next_ = (change) => {
    const next = JSON.parse(JSON.stringify(budget.view.page));
    change(next, next.period, next.coach);
    return next;
  };
  window.answer_ = (change) => budget.apply(next_(change), false);
  let made_ = 0;
  window.spend_ = (period, extra) => {
    const model = period.days.flatMap((d) => d.purchases)[0];
    const id = 'new' + ++made_ + Math.floor(performance.now());
    const row = { ...model, id, name: 'Shop ' + id, merchant: 'Shop ' + id, amount: 100 + made_, excluded: false, as: 'spending', pending: false, topUp: false, ...extra };
    period.days[0].purchases.unshift(row);
    if (row.as !== 'income') period.spent += row.amount;
    return row;
  };
  window.eating_ = () => budget.view.page.categories.find((c) => c.icon === 'fork').id;
  // An eating out limit, used so far.
  window.limit_ = (coach, state, step = state === 'over' ? 1 : 0) => {
    coach.lines = [{ category: eating_(), set: true, first: coach.week, state, share: 1, step, spent: true }];
  };
  window.used_ = (period) => (period.now.budgetLeft = 0);
  window.marked_ = (coach, row, kind) => coach.marks.push({ id: row.id, kind });
  window.kept_ = () => JSON.parse(localStorage.getItem('piggy-visit'));
  const clock_ = Date.now;
  window.later_ = (minutes) => (Date.now = () => clock_() + minutes * 60000);
`;

// The answer about this period is the one kept for the check, if there is one. A new tab starts with nothing kept,
// and what a check wants forgotten goes before the app reads it, when the page that wrote it is gone.
const OVERRIDE = `{
  if (!sessionStorage.seen_) for (const name of ['over_', 'weather']) localStorage.removeItem(name);
  if (!sessionStorage.seen_ || localStorage.forget_) localStorage.removeItem('piggy-visit');
  localStorage.removeItem('forget_');
  // Every act that is called for, by what it is for.
  window.noted_ = [];
  const notes_ = (on, names) => {
    for (const [method, name] of Object.entries(names)) {
      const own = on[method];
      on[method] = (...args) => (noted_.push(name), own.apply(on, args));
    }
  };
  addEventListener('DOMContentLoaded', () => {
    if (!window.budget?.piggy) return;
    notes_(budget.piggy.pet, {
      wane: 'usedUp', revive: 'newLife', lifts: 'trophy', reckon: 'huge', fouls: 'over', takesBack: 'torn', nears: 'near',
      counts: 'fourth', flexes: 'quiet', ticks: 'bill', approve: 'nod', resizes: 'resize',
    });
    notes_(budget.piggy.pile, { sweeps: 'sweep', comes: 'comes', lies: 'lies', goes: 'goes' });
    notes_(budget.sky, { plays: 'weather' });
  });
  sessionStorage.seen_ = 1;
  const ask_ = window.fetch;
  window.fetch = (url, options) =>
    String(url) === '/api/period?ago=0' && localStorage.over_
      ? Promise.resolve(new Response(localStorage.over_, { headers: { 'content-type': 'application/json' } }))
      : ask_(url, options);
}`;

export default async function piggyVisit(helpers) {
  const { withState, check, open, reload, finished, expect, quoted } = helpers;
  const tall = { width: 390, height: 1100 };

  async function ready(page) {
    await page.settled();
    await page.run(PAGE);
  }

  // Opens the app as on a device that has not seen it, with a coach that has nothing to say, and plays out the
  // opening.
  async function standing(dev, { size = tall, before } = {}) {
    const page = await open(dev.address, size, false, async (p) => {
      await p.send('Page.addScriptToEvaluateOnNewDocument', { source: OVERRIDE });
      await before?.(p);
    });
    await ready(page);
    await page.run(`(() => {
      const next = next_((page, period) => {
        page.coach = { week: period.first, lines: [], marks: [], quiet: 0, since: '', before: null };
        page.today = period.first;
        period.budget = 100000;
        period.spent = 0;
        period.every = 'week';
        period.now.budgetLeft = 70000;
        period.now.extra = 0;
        delete period.now.expected;
      });
      localStorage.forget_ = 1;
      localStorage.over_ = JSON.stringify(next);
    })()`);
    await again(page);
    await page.run('played_()');
    return page;
  }

  // Closed and opened again, with what the device has kept.
  async function again(page, change = '() => {}') {
    await page.run(`localStorage.over_ = JSON.stringify(next_(${change}))`);
    await reload(page);
    await ready(page);
  }

  const answer = (page, change) => page.run(`answer_((page, period, coach) => { ${change} })`);
  const played = (page) => page.run('played_()');
  const flesh = (page) => page.run('budget.piggy.pet.flesh');
  const same = (got, want, what) => expect(quoted(got) === quoted(want), `${what}: played ${quoted(got)}, not ${quoted(want)}`);

  // Runs the clock until a scene has been made and none of it has begun, and leaves it there.
  const made = (page) => page.until(`budget.piggy.pet.busy && !budget.piggy.pet.idling`, 'the scene');
  // As made, then on until what says begun does.
  const begun = (page, says) =>
    page.until(`(() => {
      const { pet } = budget.piggy;
      if (!pet.busy || pet.idling) return false;
      for (let i = 0; i < 900 && !(${says}); i++) pet.tick(0.034);
      return ${says};
    })()`, 'the scene begun');
  const hide = (page) => page.run(`Object.defineProperty(document, 'hidden', { configurable: true, get: () => true })`);
  const unhide = (page) => page.run('delete document.hidden');
  const huge = `spend_(period, { amount: 60000 })`;

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-visit the first opening, and a record of another version, play nothing old', async () => {
      const page = await standing(dev);
      same(await played(page), [], 'after the first opening');
      await page.run(`localStorage.setItem('piggy-visit', JSON.stringify({ ...kept_(), version: 99 }))`);
      await again(page, `(page, period, coach) => { used_(period); spend_(period); limit_(coach, 'over', 1); coach.quiet = 3; }`);
      same(await played(page), ['lies'], 'an unknown version');
      expect((await flesh(page)) === 0, 'the skeleton was not there at once');
      await finished(page);
    });

    await check('piggy-visit of two that are due one plays, the other is not heard of again, and nor is the one', async () => {
      const page = await standing(dev);
      await answer(page, `const row = spend_(period, { amount: 60000, categoryId: eating_() }); limit_(coach, 'over', 1);`);
      same(await played(page), ['huge', 'comes'], 'huge and over at once');
      await answer(page, '');
      same(await played(page), [], 'the same answer again');
      await again(page);
      same(await played(page), ['lies'], 'a second opening');
      await finished(page);
    });

    await check('piggy-visit a pending purchase booked under another id is not new, and a second equal one is', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period, { name: 'Cafe', amount: 300, pending: true })`);
      same(await played(page), ['nod'], 'a purchase');
      await again(page, `(page, period) => { Object.assign(period.days[0].purchases[0], { id: 'booked', pending: false }); }`);
      same(await played(page), [], 'booked between two openings');
      await answer(page, `spend_(period, { name: 'Cafe', amount: 300 })`);
      same(await played(page), ['nod'], 'a second equal one');
      await finished(page);
    });

    await check('piggy-visit a big one waits with the old look under a sheet, a hidden page and away from the bar', async () => {
      const page = await standing(dev, { size: helpers.phone });
      const covers = {
        'a sheet': [`document.querySelector('.buy').click()`, `document.querySelector('#sheet .shut').click()`],
        'a hidden page': [
          `Object.defineProperty(document, 'hidden', { configurable: true, get: () => true })`,
          `delete document.hidden`,
        ],
        'the small header': [`budget.home.scrollTo(0, 500)`, `budget.home.scrollTo(0, 0)`],
      };
      for (const [what, [cover, uncover]] of Object.entries(covers)) {
        await page.run(cover);
        await page.run('played_()');
        await answer(page, `used_(period)`);
        same(await played(page), [], `under ${what}`);
        expect((await flesh(page)) === 1, `under ${what} it was a skeleton before the scene`);
        await page.run(uncover);
        await page.until(`(async () => (await played_(), kept_().bones))()`, `the scene after ${what}`);
        await page.run('played_()');
        expect((await flesh(page)) === 0, `after ${what} it is not a skeleton`);
        // Back to a pig, for the next.
        await answer(page, `period.now.budgetLeft = 70000`);
        await page.until(`(async () => (await played_(), !kept_().bones))()`, 'new life');
        await page.run('later_(130)');
      }
      await finished(page);
    });

    await check('piggy-visit a waiting one that stops being true is dropped, and a more important one takes its place', async () => {
      const page = await standing(dev);
      await page.run(`Object.defineProperty(document, 'hidden', { configurable: true, get: () => true })`);
      await answer(page, `limit_(coach, 'caution'); spend_(period, { categoryId: eating_() })`);
      await answer(page, `spend_(period, { amount: 60000 })`);
      await page.run('delete document.hidden');
      same(await played(page), ['huge'], 'a huge one after a close one');
      await page.run(`later_(130), Object.defineProperty(document, 'hidden', { configurable: true, get: () => true })`);
      await answer(page, `used_(period)`);
      await answer(page, `period.now.budgetLeft = 70000`);
      await page.run('delete document.hidden');
      same(await played(page), [], 'used up and then not');
      expect((await flesh(page)) === 1 && !(await page.run('budget.piggy.pet.keeps')), 'the look was left held');
      await finished(page);
    });

    await check('piggy-visit closed while it waits, the next opening plays it, once', async () => {
      const page = await standing(dev);
      await page.run(`Object.defineProperty(document, 'hidden', { configurable: true, get: () => true })`);
      await answer(page, `spend_(period, { amount: 60000 })`);
      await again(page);
      same(await played(page), ['huge'], 'the next opening');
      await again(page);
      same(await played(page), [], 'the one after');
      await finished(page);
    });

    await check('piggy-visit cut halfway, the look is right and the rows show', async () => {
      const page = await standing(dev);
      await answer(page, `used_(period); spend_(period)`);
      // Up to the first act of the scene, which is when it is remembered as played.
      await page.until(
        `(() => {
          const { pet } = budget.piggy;
          pet.each(1);
          for (let i = 0; i < 900 && !kept_().bones; i++) pet.tick(0.034);
          return kept_().bones;
        })()`,
        'the scene begun',
      );
      await page.run(`{ const { line } = budget.piggy; const say = line.say; window.said_ = []; line.say = (words, ...args) => (said_.push(words), say(words, ...args)); }`);
      await page.run('void budget.piggy.pet.now()');
      await page.run('played_()');
      const said = await page.run('said_.join()');
      expect(/^Down to the bones until [^,]+\.$/.test(said), `cut short, it said ${quoted(said)}`);
      expect((await flesh(page)) === 0, 'cut short, it is not the skeleton');
      expect(await page.run(`!budget.piggy.pet.keeps && budget.piggy.pet.asked === undefined`), 'something is held still');
      expect(
        await page.run(`![...budget.pager.querySelectorAll('li')].some((li) => li.getAnimations().length)`),
        'a row is kept unseen',
      );
      await finished(page);
    });

    await check('piggy-visit two hours after a big one the next plays, sooner it does not', async () => {
      const page = await standing(dev);
      await answer(page, `spend_(period, { amount: 60000 })`);
      same(await played(page), ['huge'], 'the first');
      await page.run('later_(110)');
      await answer(page, `const row = spend_(period); marked_(coach, row, 'bill')`);
      same(await played(page), [], 'sooner');
      await answer(page, `spend_(period)`);
      same(await played(page), ['nod'], 'an ordinary purchase sooner');
      await page.run('later_(125)');
      await answer(page, `const row = spend_(period); marked_(coach, row, 'bill')`);
      same(await played(page), ['bill'], 'two hours on');
      await finished(page);
    });

    await check('piggy-visit money that is late is taken for neither used up nor new', async () => {
      const page = await standing(dev);
      const wait = `period.budget = null; period.now.budgetLeft = 0; period.now.expected = { amount: 100000, on: page.today, late: true }`;
      await answer(page, wait);
      same(await played(page), [], 'late money');
      expect((await flesh(page)) === 1, 'late money made a skeleton of it');
      await answer(page, `delete period.now.expected; period.budget = 100000; used_(period)`);
      same(await played(page), ['usedUp'], 'used up');
      await page.run('later_(130)');
      await again(page, `(page, period) => { ${wait} }`);
      same(await played(page), [], 'late after a skeleton');
      expect((await flesh(page)) === 0, 'the remembered skeleton did not stay one');
      await answer(page, `delete period.now.expected; period.budget = 100000; period.now.budgetLeft = 100000`);
      same(await played(page), ['newLife', 'resize'].slice(0, 1), 'the money come');
      expect((await flesh(page)) === 1, 'no new life');
      await finished(page);
    });

    await check('piggy-visit another currency forgets it all', async () => {
      const page = await standing(dev);
      await answer(page, `page.currency = { code: 'JPY', decimals: 0 }; used_(period); spend_(period, { amount: 60000 })`);
      same(await played(page), [], 'another currency');
      await finished(page);
    });

    await check('piggy-visit a red card is torn for a refund from the same shop, and for no other', async () => {
      const page = await standing(dev);
      const over = `const row = spend_(period, { categoryId: eating_(), merchant: 'Bistro' }); limit_(coach, 'over', 1);`;
      await answer(page, over);
      same(await played(page), ['over', 'comes'], 'over');
      await page.run('later_(130)');
      await answer(page, `spend_(period, { as: 'refund', amount: -row_(period), categoryId: eating_(), merchant: 'Cafe' }); limit_(coach, 'ok');`.replace('-row_(period)', '-101'));
      same(await played(page), ['goes'], 'a refund from another shop');
      await answer(page, over);
      same(await played(page), ['over', 'comes'], 'over again');
      await page.run('later_(260)');
      await answer(page, `spend_(period, { as: 'refund', amount: -101, categoryId: eating_(), merchant: 'Bistro' }); limit_(coach, 'ok');`);
      same(await played(page), ['torn', 'goes'], 'a refund from the shop');
      await finished(page);
    });

    await check('piggy-visit the new week has the trophy, then the broom, then the new life', async () => {
      const page = await standing(dev);
      await answer(page, `used_(period); limit_(coach, 'over', 1)`);
      same(await played(page), ['usedUp', 'lies'], 'used up, with a pile');
      await again(page, `(page, period, coach) => {
        period.first = period.next;
        page.today = period.first;
        period.next = kit.addDays(period.first, 7);
        period.days = [{ date: period.first, total: 0, purchases: [{ ...period.days[0].purchases[0], id: 'top', name: 'Allowance', as: 'income', topUp: true, amount: -100000 }] }];
        period.now.budgetLeft = 100000;
        coach.week = period.first;
        coach.lines = [];
        coach.before = { first: kit.addDays(period.first, -7), every: 'week', leftOver: 4100 };
      }`);
      same(await played(page), ['lies', 'trophy', 'sweep', 'newLife'], 'the new week');
      await again(page);
      same(await played(page), [], 'an opening later');
      await finished(page);
    });

    await check('piggy-visit a change of stage is played, and weather on the first visit of a day', async () => {
      const page = await standing(dev);
      await answer(page, `period.now.budgetLeft = 70100`);
      same(await played(page), [], 'the same stage');
      await answer(page, `period.now.budgetLeft = 100000; period.now.extra = 5000000`);
      same(await played(page), ['resize'], 'another stage');
      await page.run(`budget.sky = { has: true, plays: () => noted_.push('weather'), felt() {}, shed() {} }; budget.piggy.weathered()`);
      same(await played(page), ['weather'], 'weather');
      await page.run('budget.piggy.weathered()');
      same(await played(page), [], 'weather a second time');
      await finished(page);
    });

    await check('piggy-visit with less motion the look is right at once, with its line', async () => {
      const page = await standing(dev, {
        before: (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      });
      await answer(page, `used_(period)`);
      await page.until(`document.querySelector('.petline')?.textContent.startsWith('Down to the bones until ')`, 'the line');
      same(await played(page), [], 'with less motion');
      expect((await flesh(page)) === 0, 'it is not the skeleton');
      await again(page, `(page, period) => { used_(period) }`);
      expect(!(await page.run(`played_().then(() => !!document.querySelector('.petline'))`)), 'the line was said twice');
      await finished(page);
    });

    await check('piggy-visit a scene cut short is taken up again with no new answer', async () => {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      // Nothing that moves the bar, or the walk to its new end would pass for the scene.
      await answer(page, `coach.quiet = 3; coach.since = kit.addDays(period.first, -3)`);
      await made(page);
      expect(!(await page.run('noted_.length')), 'it had played already');
      await page.run('void budget.piggy.pet.now()');
      same(await played(page), ['quiet'], 'after the cut');
      await finished(page);
    });

    await check('piggy-visit an answer with nothing new leaves the held look to the scene', async () => {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, `used_(period)`);
      await begun(page, 'kept_().bones');
      await page.run(`budget.piggy.news({ purchases: [], refunds: [], topUp: false })`);
      expect(await page.run('budget.piggy.pet.keeps'), 'the look was let go halfway');
      await finished(page);
    });

    await check('piggy-visit what has not begun when Settings opens over it waits whole, and plays back home', async () => {
      const page = await standing(dev);
      const full = `period.now.budgetLeft = 100000; period.now.extra = 5000000`;
      for (const [what, change, want, look] of [
        ['a red card', `spend_(period, { categoryId: eating_() }); limit_(coach, 'over', 1)`, ['over', 'comes'], [1, 0]],
        ['another size', full, ['resize'], [1, 0]],
        ['bones', `period.now.extra = 0; used_(period)`, ['usedUp'], [1, 1]],
        ['new life', full, ['newLife'], [0, null]],
      ]) {
        await page.run('void budget.piggy.pet.stop()');
        await answer(page, change);
        await made(page);
        await page.run(`void budget.push('settings')`);
        await page.until('budget.stack.length === 1', 'Settings');
        same(await played(page), [], `${what} under Settings`);
        const got = await page.run('(({ pet }) => [pet.flesh, pet.build])(budget.piggy)');
        expect(got[0] === look[0] && (look[1] === null || Math.abs(got[1] - look[1]) < 0.3), `${what} under Settings: it looks like ${quoted(got)}`);
        expect(await page.run(`![...budget.pager.querySelectorAll('li')].some((li) => li.getAnimations().length)`), `${what}: a row is kept unseen`);
        await page.run('history.back()');
        await page.until('!budget.stack.length', 'home');
        same(await played(page), want, `${what} back home`);
        same(await played(page), [], `${what} once more`);
        await page.run('{ const now = Date.now(); Date.now = () => now + 130 * 60000; }');
      }
      await finished(page);
    });

    await check('piggy-visit while what waits cannot be seen, no timer runs for it', async () => {
      const page = await standing(dev);
      await page.run('budget.home.scrollTo(0, 500)');
      await played(page);
      await answer(page, huge);
      await played(page);
      const timers = await page.run(`(async () => {
        budget.piggy.pet.stop();
        await new Promise((done) => setTimeout(done, 400));
        const own = setTimeout;
        let timers = 0;
        window.setTimeout = (...args) => (timers++, own(...args));
        await new Promise((done) => own(done, 700));
        window.setTimeout = own;
        budget.piggy.pet.start(budget.piggy.pet.each);
        return timers;
      })()`);
      expect(!timers, `it looked again ${timers} times`);
      await page.run('budget.home.scrollTo(0, 0)');
      // By its own clock alone.
      await page.until(`noted_.includes('huge')`, 'what waited');
      await finished(page);
    });

    await check('piggy-visit a scene put away with its tab leaves no timer, and plays on when it is back', async () => {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, `used_(period); limit_(coach, 'over', 1)`);
      await begun(page, 'kept_().bones');
      await hide(page);
      const timers = await page.run(`(async () => {
        await new Promise((done) => setTimeout(done, 400));
        const own = setTimeout;
        let timers = 0;
        window.setTimeout = (...args) => (timers++, own(...args));
        await new Promise((done) => own(done, 700));
        window.setTimeout = own;
        return timers;
      })()`);
      expect(!timers, `it looked again ${timers} times`);
      await unhide(page);
      const got = await played(page);
      expect(got.includes('lies') && (await flesh(page)) === 0, `back in sight it played ${quoted(got)}`);
      await finished(page);
    });

    await check('piggy-visit a record of a pile with no such name is started afresh', async () => {
      const page = await standing(dev);
      await page.run(`localStorage.setItem('piggy-visit', JSON.stringify({ ...kept_(), pile: { what: 'nonesuch', step: 1, week: budget.view.page.coach.week } }))`);
      await again(page);
      await page.until(`kept_()?.pile?.what !== 'nonesuch'`, 'the broken record to go');
      // Something to look at before there is another record.
      await page.run('budget.piggy.weathered()');
      await played(page);
      await answer(page, `limit_(coach, 'over', 1)`);
      await played(page);
      expect((await page.run('budget.piggy.pile.what')) === 'eating', 'the pile of the new record is not there');
      await answer(page, huge);
      same(await played(page), ['huge'], 'after a broken record');
      await page.close();
    });
  });

  // A second program: all of these on one would be more than a shard's share.
  await withState('goals-usual', '', async (dev) => {
    await check('piggy-visit the morning after it is the weather of that day that plays, once, whichever answers first', async () => {
      const page = await standing(dev);
      // Each morning is a day on. The answer about the weather is let in by the check.
      await page.run(`(() => {
        const Real = Date;
        let on = 0;
        window.Date = class extends Real {
          constructor(...args) {
            super(...(args.length ? args : [Real.now() + on]));
          }
          static now() {
            return Real.now() + on;
          }
        };
        const ask = window.fetch;
        window.fetch = (url, options) => (String(url) === '/api/weather' ? new Promise((done) => (window.letIn_ = done)) : ask(url, options));
        window.said_ = (code, status = 200, why = '') => {
          const all = (v) => Array(24).fill(v);
          const hourly = { weather_code: all(3), rain: all(0), showers: all(0), snowfall: all(0), snow_depth: all(0), wind_speed_10m: all(8) };
          const current = { time: Real.UTC(2027, 4, 15, 12) / 1000, weather_code: code, is_day: 1, temperature_2m: 9, wind_speed_10m: 8, wind_gusts_10m: 12 };
          letIn_(new Response(JSON.stringify(status === 200 ? { current, hourly } : { code: why, message: '' }), { status }));
        };
        window.morning_ = () => {
          Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
          document.dispatchEvent(new Event('visibilitychange', { bubbles: true }));
          on += 24 * 3600e3;
          delete document.hidden;
          document.dispatchEvent(new Event('visibilitychange', { bubbles: true }));
        };
        const { plays } = budget.sky;
        window.skies_ = [];
        budget.sky.plays = (...args) => (skies_.push(budget.sky.kind), plays(...args));
        budget.whereabouts.keep({ latitude: 50, longitude: -35 });
        budget.whereabouts.look();
      })()`);
      const skies = async (want, what) => {
        await played(page);
        const got = await page.run('skies_.splice(0)');
        same(got, want, what);
      };
      const says = (...args) => page.run(`said_(${args.map(quoted).join()})`);
      await says(0);
      await skies(['sun'], 'the first day');

      await page.run('morning_()');
      await answer(page, '');
      await skies([], 'before the answer about the weather');
      await says(61);
      await skies(['rain'], 'another weather, after the figures');
      await answer(page, '');
      await skies([], 'later that day');

      await page.run('morning_()');
      await says(0);
      await answer(page, '');
      await skies(['sun'], 'another weather, before the figures');

      await page.run('morning_()');
      await answer(page, '');
      await skies([], 'before the same weather');
      await says(0);
      await skies(['sun'], 'the same weather');

      await page.run('morning_()');
      await answer(page, '');
      await says(0, 429, 'weather-often');
      await skies(['sun'], 'too many places, which leaves what is there');

      await page.run('morning_()');
      await answer(page, '');
      await says(0, 502, 'weather-source');
      await skies([], 'no weather to be had');

      // No answer for long, on a clock that runs faster: what stood there goes, and an answer that comes after all plays.
      await page.run('morning_()');
      await says(0);
      await skies(['sun'], 'the day after');
      await page.run(`{ const own = setTimeout; window.setTimeout = (work, ms, ...args) => own(work, ms > 5000 ? 50 : ms, ...args); morning_(); window.setTimeout = own; }`);
      await answer(page, '');
      await page.until('!budget.whereabouts.asking && !budget.sky.kind', 'it to wait no longer');
      await skies([], 'no answer');
      await says(61);
      await skies(['rain'], 'an answer at last');
      await finished(page, ['429', '502']);
    });

    for (const width of [390, 320]) {
      await check(`piggy-visit at ${width} wide a trophy at the left end covers none of the sentence above it`, async () => {
        for (const calm of [false, true]) {
          const page = await standing(dev, {
            size: { width, height: helpers.phone.height },
            before: (p) => calm && p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
          });
          for (const left of [0, 600]) {
            await answer(page, `period.now.budgetLeft = ${left}; period.now.extra = 0`);
            await played(page);
            await page.until('!budget.piggy.pet.stand', 'it to have done');
            await page.run(`later_(130 + ${left}); void budget.piggy.pet.stop(); budget.piggy.pet.start(budget.piggy.pet.each)`);
            await answer(page, `
              period.first = kit.addDays(period.first, 1);
              page.today = coach.week = period.first;
              coach.before = { first: kit.addDays(period.first, -7), every: 'week', leftOver: 4100 };`);
            const [shown, over] = await page.run(`(async () => {
              const { pet } = budget.piggy;
              const say = document.querySelector('.say');
              say.classList.remove('empty');
              const said = say.querySelector('span') || say;
              said.textContent = 'Nothing is left of this week, so go easy until Friday.';
              const range = document.createRange();
              range.selectNodeContents(said.firstChild);
              let [shown, over] = [0, 0];
              for (let i = 0; i < 400 && (!shown || pet.pose.cup); i++) {
                for (let n = 0; n < 6; n++) {
                  pet.tick(0.034);
                  const cup = pet.pose.cup > 0.5 && pet.has.cup.getBoundingClientRect();
                  if (!cup) continue;
                  shown++;
                  over = Math.max(over, ...[...range.getClientRects()].map((r) => (cup.left < r.right && cup.right > r.left ? r.bottom - Math.max(r.top, cup.top) : 0)));
                }
                await new Promise((done) => setTimeout(done, 20));
                if (${calm} && shown > 9) break;
              }
              return [shown, over];
            })()`);
            const what = `${left ? 'starving' : 'bones'}${calm ? ', with less motion' : ''}`;
            expect(shown > 5, `${what}: no trophy`);
            expect(over < 2, `${what}: it covers ${over} pixels of the words`);
          }
          await finished(page);
        }
      });
    }

    await check('piggy-visit a record with a part missing is started afresh', async () => {
      const page = await standing(dev);
      await page.run(`localStorage.setItem('piggy-visit', JSON.stringify({ ...kept_(), cards: undefined }))`);
      await again(page);
      await again(page);
      expect(await page.run('!!kept_()?.cards'), 'the broken record is still there');
      await answer(page, huge);
      same(await played(page), ['huge'], 'after a broken record');
      await page.close();
    });

    await check('piggy-visit another person, and five weeks, remove the record though there are no figures', async () => {
      const page = await standing(dev);
      for (const [what, run] of [
        ['another person', `budget.piggy.figures(null, { me: 99 })`],
        ['five weeks', `(later_(36 * 24 * 60), budget.piggy.figures(null, { me: budget.view.page.me }))`],
      ]) {
        await answer(page, '');
        expect(await page.run('!!kept_()'), 'nothing was kept');
        await page.run(run);
        expect(await page.run('!kept_()'), `${what}: the record is still there`);
      }
      await finished(page);
    });

    await check('piggy-visit a waiting purchase that is set to Ignore is not spoken of', async () => {
      const page = await standing(dev);
      await hide(page);
      await answer(page, huge);
      await answer(page, `period.days[0].purchases[0].excluded = true`);
      await unhide(page);
      same(await played(page), [], 'an ignored one');
      await finished(page);
    });

    await check('piggy-visit a card that waits outlives its purchase booked under another name and amount, and a huge one does not', async () => {
      const page = await standing(dev);
      await hide(page);
      const dinner = `spend_(period, { name: 'Dinner', amount: 300, categoryId: eating_(), pending: true }); limit_(coach, 'over', 1)`;
      await answer(page, dinner);
      const booked = `Object.assign(period.days[0].purchases[0], { id: 'booked', name: 'Dinner and tip', amount: 345, pending: false })`;
      await answer(page, booked);
      await unhide(page);
      same(await played(page), ['over', 'comes'], 'booked with a tip');
      await page.run('later_(130)');
      await hide(page);
      await answer(page, huge);
      await answer(page, `Object.assign(period.days[0].purchases[0], { id: 'other', name: 'Other', amount: 345 })`);
      await unhide(page);
      expect(!(await played(page)).includes('huge'), 'a huge purchase that is gone is spoken of');
      await finished(page);
    });

    await check('piggy-visit bones in the snow keep their hat and scarf on while new life waits', async () => {
      const page = await standing(dev);
      await answer(page, 'used_(period)');
      await played(page);
      await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.6 })`);
      await page.until(`(play_(), budget.piggy.pet.outfit === 'w-bones')`, 'the hat and scarf');
      await page.run('budget.home.scrollTo(0, 500)');
      await played(page);
      await answer(page, 'period.now.budgetLeft = 70000');
      const worn = await page.run(`(async () => {
        const { pet } = budget.piggy;
        const worn = [pet.outfit];
        const own = pet.wear;
        pet.wear = (name) => (own.call(pet, name), pet.outfit !== worn.at(-1) && worn.push(pet.outfit));
        for (let i = 0; i < 5; i++) {
          play_();
          await new Promise((done) => setTimeout(done, 340));
        }
        return worn;
      })()`);
      same(worn, ['w-bones'], 'while it waited');
      await finished(page);
    });

    await check('piggy-visit with the start of the period moved back, what is older is not new', async () => {
      const page = await standing(dev);
      await answer(page, `
        const date = kit.addDays(period.first, -3);
        period.first = kit.addDays(period.first, -7);
        const row = { ...period.days[0].purchases[0], id: 'older', date, amount: 60000 };
        period.days.push({ date, total: 60000, purchases: [row] });
        period.spent += 60000;
      `);
      // The longer period is another size, which is all there is to play.
      const got = await played(page);
      expect(!got.includes('huge') && !got.includes('nod'), `an old purchase: played ${quoted(got)}`);
      await finished(page);
    });

    await check('piggy-visit what newer figures make untrue is not played, and the newer one is', async () => {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, huge);
      await made(page);
      await answer(page, `
        period.days[0].purchases[0].excluded = true;
        spend_(period, { categoryId: eating_() });
        limit_(coach, 'over', 1);
      `);
      const got = await played(page);
      expect(got.includes('over') && !got.includes('huge'), `played ${quoted(got)}`);
      await finished(page);
    });

    await check('piggy-visit an answer without a coach forgets nothing that waits', async () => {
      const page = await standing(dev);
      await answer(page, `delete page.coach; const row = spend_(period)`);
      same(await played(page), [], 'a purchase without a coach');
      await answer(page, `page.coach = { week: period.first, lines: [], marks: [], quiet: 0, since: '', before: null }`);
      await hide(page);
      await answer(page, huge);
      await answer(page, `delete page.coach`);
      await answer(page, `page.coach = { week: period.first, lines: [], marks: [], quiet: 0, since: '', before: null }`);
      await unhide(page);
      same(await played(page), ['huge'], 'the coach back');
      await finished(page);
    });

    await check('piggy-visit no shop and no amount can be read in what the device keeps, and an older record that has them goes', async () => {
      const page = await standing(dev);
      await hide(page);
      await answer(page, `spend_(period, { name: 'Zebra Bistro', merchant: 'zebra-bistro', amount: 61237 })`);
      const waits = await page.run(`localStorage.getItem('piggy-visit')`);
      expect(JSON.parse(waits).owed?.kind === 'huge', 'nothing waits');
      await unhide(page);
      await played(page);
      await page.run('later_(130)');
      await answer(page, `spend_(period, { name: 'Yak Noodles', merchant: 'yak-noodles', amount: 4567, categoryId: eating_() }); limit_(coach, 'over')`);
      await played(page);
      const carded = await page.run(`localStorage.getItem('piggy-visit')`);
      expect(Object.keys(JSON.parse(carded).cards).length === 1, 'no card is kept');
      await again(page);
      const opened = await page.run(`localStorage.getItem('piggy-visit')`);
      // What was left before the huge one is an amount too.
      const told = await page.run(`budget.view.page.period.days.flatMap((d) => d.purchases).flatMap((p) => [p.name, p.merchant, p.amount]).concat('Zebra', 'Yak', 'zebra', 'yak')`);
      for (const text of [waits, carded, opened]) {
        const leaves = [];
        JSON.parse(text, (key, value) => (typeof value === 'object' || leaves.push(value), value));
        const read = told.filter((one) => one && (typeof one === 'number' ? leaves.includes(one) || leaves.includes(String(one)) : text.includes(one)));
        expect(!read.length, `it can be read there: ${quoted(read)}`);
      }
      await page.run(`localStorage.setItem('piggy-visit', JSON.stringify({ ...kept_(), version: 1, purchases: [{ id: 'x', name: 'Zebra Bistro', amount: 61237 }] }))`);
      await again(page, `(page, period) => { spend_(period, { amount: 60000 }) }`);
      const got = await played(page);
      expect(!got.includes('huge'), `after an older record: played ${quoted(got)}`);
      expect(!(await page.run(`localStorage.getItem('piggy-visit')`)).includes('Zebra'), 'the older record is still there');
      await finished(page);
    });

    // Runs its clock until what says so is true.
    const until = (page, says, what) =>
      page.until(`(() => {
        const { pet } = budget.piggy;
        for (let i = 0; i < 900 && !(${says}); i++) pet.tick(0.034);
        return ${says};
      })()`, what);

    await check('piggy-visit the trophy, the broom and the top-up follow each other, and a purchase in the sweep gets its coin', async () => {
      const page = await standing(dev);
      await answer(page, `limit_(coach, 'over', 1)`);
      await played(page);
      await page.run(`window.coins_ = 0; new MutationObserver((all) => all.forEach((c) => c.addedNodes.forEach((n) => (coins_ += !!n.matches?.('.petcoin'))))).observe(document.querySelector('#app'), { childList: true })`);
      const week = `
        period.first = period.next;
        page.today = period.first;
        period.next = kit.addDays(period.first, 7);
        period.days = [{ date: period.first, total: 0, purchases: [{ ...period.days[0].purchases[0], id: 'top' + period.first, name: 'Allowance', as: 'income', topUp: true, amount: -100000 }] }];
        coach.week = period.first;
        coach.lines = [];
        coach.before = { first: kit.addDays(period.first, -7), every: 'week', leftOver: 4100 };`;
      await answer(page, week);
      same(await played(page), ['trophy', 'sweep'], 'the new week');
      expect((await page.run('coins_')) === 5, `after the broom, the top-up threw ${await page.run('coins_')} coins`);
      expect(await page.run(`!budget.piggy.pile.what && !document.querySelector('.petheap .thing')`), 'something is left of the pile');
      // Again a week on, with nothing left over.
      await page.run('later_(130)');
      await answer(page, `limit_(coach, 'over', 1)`);
      await played(page);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, `${week} coach.before.leftOver = 0; period.days[0].purchases[0].id = 'top'`);
      await until(page, `noted_.includes('sweep')`, 'the sweep');
      await page.run('coins_ = 0');
      await answer(page, `spend_(period)`);
      const got = await played(page);
      expect((await page.run('coins_')) === 1 && !got.includes('trophy'), `in the sweep a purchase threw ${await page.run('coins_')} coins`);
      expect(await page.run(`!document.querySelector('.petheap .thing')`), 'a sweep cut short leaves something behind');
      await finished(page);
    });

    await check('piggy-visit news of the bank lets a big reaction end, and its money follows', async () => {
      // The line of each, and what tells of the money.
      const noting = `{
        const { pet, line } = budget.piggy;
        for (const [on, method, name] of [[line, 'say', 'line'], [pet, 'flip', 'top-up'], [pet, 'hiccup', 'coin']]) {
          const own = on[method];
          on[method] = (...args) => (noted_.push(name), own.apply(on, args));
        }
      }`;
      const topUp = `spend_(period, { as: 'income', topUp: true, amount: -100000 })`;
      const bought = `spend_(period, { categoryId: eating_() })`;
      const week = `
        period.first = kit.addDays(period.first, 1);
        page.today = coach.week = period.first;
        coach.before = { first: kit.addDays(period.first, -7), every: 'week', leftOver: 4100 };`;
      const card = `${bought}; limit_(coach, 'over', 1)`;
      const pulled = async (page, change) => {
        await page.run('budget.piggy.check(true)');
        await page.run('budget.piggy.check(false, true)');
        await answer(page, change);
      };
      for (const [what, due, name, comes, news, want] of [
        ['a red card and a purchase', card, 'over', answer, bought, ['over', 'line', 'coin', 'nod', 'comes']],
        ['the trophy and a late top-up', week, 'trophy', answer, topUp, ['trophy', 'line', 'top-up']],
        ['the trophy and a pull', week, 'trophy', pulled, topUp, ['trophy', 'line', 'top-up']],
      ]) {
        const page = await standing(dev);
        await page.run(noting);
        await page.run('void budget.piggy.pet.stop()');
        // As at an opening, where what is due has no money of its own.
        await page.run(`budget.apply(next_((page, period, coach) => { ${due} }), true)`);
        await until(page, `noted_.includes('${name}')`, `${what}: the reaction begun`);
        await page.run(`noted_.splice(0, noted_.indexOf('${name}'))`);
        await comes(page, news);
        same(await played(page), want, what);
        await again(page);
        expect(!(await played(page)).includes(name), `${what}: played again at the next opening`);
        await finished(page);
      }
    });

    await check('piggy-visit the snow on the figure stays through an answer that changes none, and goes as a digit turns', async () => {
      const page = await standing(dev);
      await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.6 })`);
      const lies = `!document.querySelector('.week.rolls')`;
      const after = (change) => page.run(`(answer_((page, period) => { ${change} }), new Promise((done) => setTimeout(() => done(${lies}))))`);
      const places = {
        'at home': [() => {}, () => {}],
        'with the piggy away': [() => page.run(`void budget.push('settings')`), () => page.run('budget.pop()')],
        'in the background': [() => hide(page), () => unhide(page)],
      };
      let left = 61111;
      for (const [where, [go, back]] of Object.entries(places)) {
        await page.until(lies, 'the snow to lie on the figure');
        await go();
        expect(await after(''), `${where} the snow goes though no figure changed`);
        left -= 1111;
        expect(!(await after(`period.now.balance = ${left}`)), `${where} the snow stays on a digit that turns`);
        await back();
      }
      await finished(page);
    });

    await check('piggy-visit a tap on its card is answered, and the pile comes all the same', async () => {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, `spend_(period, { categoryId: eating_() }); limit_(coach, 'over', 1); coach.lines[0].share = 1.11`);
      await until(page, 'budget.piggy.pet.coaching?.ready', 'the card up');
      expect((await page.run('budget.piggy.pet.filled')) === 1.11, 'the card shows another share than that of the limit');
      expect(await page.run(`budget.piggy.pet.touched('prop')`), 'its card feels nothing');
      same(await played(page), ['over', 'comes'], 'after the tap');
      await finished(page);
    });

    await check('piggy-visit new life cut short by a hand still ends whole, at the size of the figures', async () => {
      const page = await standing(dev);
      await answer(page, `used_(period)`);
      await played(page);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, `period.now.budgetLeft = 100000; period.now.extra = 5000000`);
      await until(page, `noted_.includes('newLife') && budget.piggy.pet.filling`, 'the coins on their way');
      await page.run('void budget.piggy.pet.now()');
      await played(page);
      await page.run('for (let i = 0; i < 40; i++) budget.piggy.pet.tick(0.034)');
      expect(
        await page.run(`(({ pet }) => pet.flesh === 1 && !pet.keeps && !pet.reviving && pet.asked === undefined && pet.build === 1)(budget.piggy)`),
        `it is not whole: ${await page.run(`(({ pet }) => [pet.flesh, pet.keeps, pet.reviving, pet.asked, pet.build, pet.rush, pet.sent, pet.busy].join())(budget.piggy)`)}`,
      );
      await finished(page);
    });

    await check('piggy-visit a huge purchase coughs up its coin with a hiccup of its own, and shows its row in time', async () => {
      const page = await standing(dev);
      await answer(page, `period.now.budgetLeft = 5000`);
      await played(page);
      await page.run(`void budget.piggy.pet.stop(); window.heaved_ = 0; { const { pet } = budget.piggy; const own = pet.heave; pet.heave = () => (heaved_++, own.call(pet)); }`);
      await answer(page, `spend_(period, { amount: 300 }); spend_(period, { amount: 60000 })`);
      const longest = await page.run(`Math.max(...budget.pager.getAnimations({ subtree: true }).filter((a) => a.effect.target.matches('li')).map((a) => a.effect.getComputedTiming().endTime))`);
      expect(longest <= 3500, `its row may stay unseen for ${longest} ms`);
      const got = await played(page);
      expect(got.includes('huge') && (await page.run('heaved_')) === 1, `played ${quoted(got)}, with ${await page.run('heaved_')} huge coins`);
      expect(!(await page.run('budget.piggy.pet.huge || budget.piggy.pet.hurry')), 'it goes on hurrying');
      await finished(page);
    });

    await check('piggy-visit with less motion it holds its card up still, then is itself again with the pile there', async () => {
      const page = await standing(dev, {
        before: (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      });
      await answer(page, `spend_(period, { categoryId: eating_() }); limit_(coach, 'over', 1)`);
      await page.until(`budget.piggy.pet.stand && budget.piggy.pet.pose.show === 1 && document.querySelector('.petline')?.textContent.endsWith('has eaten its limit.')`, 'the card and its line');
      expect(!(await page.run('budget.piggy.pile.what')), 'the pile lies over its line');
      await page.until(`!budget.piggy.pet.stand && budget.piggy.pile.what === 'eating'`, 'the pile after it');
      expect(await page.run(`!budget.piggy.pet.pose.show && budget.piggy.pet.outfit !== 'coach'`), 'it still holds the card');
      await finished(page);
    });

    await check('piggy-visit while money is late it keeps its size and its bones, with less motion too', async () => {
      const less = (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const page = await standing(dev, { before: less });
      await answer(page, `period.now.budgetLeft = 100000; period.now.extra = 5000000`);
      await played(page);
      const wait = `period.budget = null; period.now.budgetLeft = 0; period.now.extra = 0;
        period.now.expected = { amount: 100000, on: page.today, late: true }`;
      await again(page, `(page, period) => { ${wait} }`);
      await played(page);
      expect((await page.run('budget.piggy.pet.build')) === 1, 'it lost its size');
      await finished(page);
    });
  });

  await withState('swipe', 'alex', async (dev) => {
    const turn = async (page, id) => {
      await page.run(`budget.deck.to(${quoted(id)})`);
      await page.until('!budget.deck.moving', `the view of ${id}`);
    };
    const over = `spend_(period, { categoryId: eating_() }); limit_(coach, 'over', 1)`;

    await check('piggy-visit what is due while another view is on waits, and plays once back on the budget', async () => {
      const page = await standing(dev);
      await turn(page, 'worth');
      await answer(page, over);
      same(await played(page), [], 'on the other view');
      await turn(page, 'budget');
      const back = await played(page);
      expect(back.filter((name) => name === 'over').length === 1, `back on the budget it played ${quoted(back)}`);
      await finished(page);
    });

    const until = (page, says, what) =>
      page.until(`(() => {
        const { pet } = budget.piggy;
        for (let i = 0; i < 900 && !(${says}); i++) pet.tick(0.034);
        return ${says};
      })()`, what);
    const up = 'budget.piggy.pet.coaching?.ready';
    const quiet = `coach.quiet = 3; coach.since = kit.addDays(period.first, -3)`;
    const won = `period.first = kit.addDays(period.first, 1); page.today = coach.week = period.first;
      coach.before = { first: kit.addDays(period.first, -7), every: 'week', leftOver: 4100 };`;
    const views = [(page) => turn(page, 'worth'), (page) => turn(page, 'budget')];
    const pageOf = (name) => [
      async (page) => (await page.run(`void budget.push('${name}')`), page.until('budget.stack.length === 1', name)),
      async (page) => (await page.run('history.back()'), page.until('!budget.stack.length', 'the home')),
    ];
    // Until it is in the middle of what it says, with its clock stopped so that nothing runs on meanwhile.
    async function saying(change, says = up) {
      const page = await standing(dev);
      await page.run('void budget.piggy.pet.stop()');
      await answer(page, change);
      await until(page, says, 'what it says');
      await page.run('void noted_.splice(0)');
      return page;
    }

    for (const [what, change, says, [leave, back], want] of [
      ['a red card cut by a swipe', over, up, views, ['over', 'comes']],
      ['a red card cut by Accounts', over, up, pageOf('accounts'), ['over', 'comes']],
      ['a red card that Settings covers', over, up, pageOf('settings'), ['over', 'comes']],
      ['quiet days cut by a swipe', quiet, up, views, ['quiet']],
      ['a trophy cut by a swipe', won, up, views, ['trophy']],
      ['the line of a pile cut by a swipe', `limit_(coach, 'over', 1)`, `document.querySelector('.petline')`, views, ['comes']],
    ]) {
      await check(`piggy-visit ${what} comes again back on the budget, once`, async () => {
        const page = await saying(change, says);
        await leave(page);
        // A pile it spoke of is taken away meanwhile.
        same((await played(page)).filter((name) => name !== 'goes'), [], 'away');
        await back(page);
        same(await played(page), want, 'back');
        await leave(page);
        await played(page);
        await back(page);
        same(await played(page), [], 'back once more');
        await again(page);
        expect(!(await played(page)).includes(want[0]), 'it came again at the next opening');
        await finished(page);
      });
    }

    for (const [what, cut] of [
      ['a card that ran its time', (page) => until(page, '!budget.piggy.pet.coaching', 'the card down')],
      ['a card cut by a hand', (page) => page.run('void budget.piggy.pet.seize()')],
    ]) {
      await check(`piggy-visit ${what} does not come again, whatever view is turned to`, async () => {
        const page = await saying(over);
        await cut(page);
        await page.run('budget.piggy.pet.each(0.02)');
        await turn(page, 'worth');
        await played(page);
        await turn(page, 'budget');
        const got = await played(page);
        expect(!got.includes('over'), `back it played ${quoted(got)}`);
        await again(page);
        expect(!(await played(page)).includes('over'), 'it came again at the next opening');
        await finished(page);
      });
    }

    for (const [what, id] of [['another view', 'worth'], ['Accounts', 'accounts']]) {
      await check(`piggy-visit the line of a skeleton that ${what} cuts short is said back on the budget, once`, async () => {
        const page = await standing(dev);
        await answer(page, `used_(period)`);
        await page.run(`{ const { line } = budget.piggy; const say = line.say; window.said_ = []; line.say = (words, ...args) => (said_.push(words), say(words, ...args)); }`);
        await until(page, 'kept_().bones', 'the scene begun');
        const [leave, back] = id === 'worth' ? views : pageOf(id);
        await leave(page);
        await played(page);
        await back(page);
        await played(page);
        const said = await page.run('said_');
        expect(said.length === 1 && said[0].startsWith('Down to the bones until '), `it said ${quoted(said)}`);
        await finished(page);
      });
    }

    await check('piggy-visit a card that was cut is dropped if a refund makes it untrue, and brings no second one', async () => {
      const page = await saying(over);
      await turn(page, 'worth');
      await played(page);
      await answer(page, `spend_(period, { as: 'refund', amount: -101, categoryId: eating_() }); limit_(coach, 'ok')`);
      await turn(page, 'budget');
      same(await played(page), [], 'after the refund');
      await finished(page);

      const other = await saying(over);
      await answer(other, `const row = spend_(period); marked_(coach, row, 'bill')`);
      await answer(other, `used_(period)`);
      await turn(other, 'worth');
      await played(other);
      await turn(other, 'budget');
      const got = await played(other);
      expect(got.includes('usedUp') && !got.includes('over') && !got.includes('bill'), `with a skeleton due it played ${quoted(got)}`);
      await finished(other);
    });

    await check('piggy-visit with less motion a card that another view hid comes again', async () => {
      const page = await standing(dev, {
        before: (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      });
      await answer(page, over);
      await page.until('budget.piggy.pet.stand && budget.piggy.pet.pose.show === 1', 'the card');
      await turn(page, 'worth');
      await page.until('!budget.piggy.pet.stand && !kept_().cards[eating_()]', 'its time over');
      await turn(page, 'budget');
      await page.until(`budget.piggy.pet.stand && budget.piggy.pet.pose.show === 1`, 'the card again');
      await finished(page);
    });

    await check('piggy-visit with less motion the card it holds up does not go along to another view', async () => {
      const page = await standing(dev, {
        before: (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      });
      await answer(page, over);
      await page.until('budget.piggy.pet.stand && budget.piggy.pet.pose.show === 1', 'the card');
      await turn(page, 'worth');
      // With less motion the next drawing may be a moment away, and the clothes change at a drawing.
      const held = await page.run(`(({ pet }) => (pet.paint(), [pet.pose.show || 0, pet.outfit]))(budget.piggy)`);
      expect(!held[0] && held[1] !== 'coach', `it holds the card there: ${quoted(held)}`);
      await finished(page);
    });
  });
}
