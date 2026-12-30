// The tracking start and the budgets over time: what a change shows and asks before it is saved, and what past weeks keep.
export default async function budgets({
  withState, everyLook, check, open, finished, reload, phone, computer, fits, expect, tap, pressKey, type, dayFrom, pickDay, snap, pause, quoted, backWord, inSettings, ask, asJson, periods, failRequests, PAGE_HELPERS,
}) {
  const question = (page) => page.run(`document.getElementById('sheet-title')?.textContent || ''`);

  const screenText = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const save = (page) => page.run(`top_().querySelector('button.save').click()`);
  // A press before the note is up only brings it, so a person reads it first. A dimmed one is of other values.
  const noted = (page) => page.until(`!!top_().querySelector('.sw-savebar.on .note:not([hidden]):not(.old)')`, 'what the change would do');
  const note = (page) => page.run(`top_().querySelector('.note').textContent`);
  const barUp = (page) => page.run(`!!top_().querySelector('.sw-savebar.on')`);
  // From when the change holds: 'now', 'next' or 'all'.
  const whenever = (page, value) => page.run(`top_().querySelector('input[name=from][value=${value}]').click()`);
  const whens = (page) => page.run(`[...top_().querySelectorAll('input[name=from]')].map((i) => i.parentElement.textContent).join('|')`);
  // Today's budget keeps the weekday of its weeks, or the day of its months, on the blue.
  const cell = (page, value) => page.run(`top_().querySelector('.sw-cells button[value="${value}"]').click()`);
  const often = (page, every) => page.run(`top_().querySelector('input[name=every][value=${every}]').click()`);
  const startsOn = (page) => page.run(`top_().querySelector('.sw-starts').textContent`);
  const matched = (page) => page.run(`top_().querySelector('#matched').checked`);
  const followed = (page) => page.run(`top_().querySelector('button.sw-followed').click()`);

  // Set by hand from the beginning, so that every past week has the same amount.
  async function byHand(page) {
    const budget = { first: '', matched: false, pick: '', amount: 40000, every: 'week', day: 7 };
    const [status, text] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  }
  const put = async (page, first, amount, day = 1) => {
    const budget = { first, matched: false, pick: '', amount, every: 'week', day };
    const [status, text] = await ask(page, first ? 'POST' : 'PUT', first ? '/api/budgets' : '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  };

  // Settings' first line is the budget of today, and its page holds the others.
  async function openCurrent(page) {
    await reload(page);
    await inSettings(page);
    await current(page);
  }
  async function current(page) {
    await page.run(`top_().querySelector('button.sw-grand').click()`);
    await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
  }
  const rowOf = (key) => `top_().querySelector('[data-go="budget/${key}"]')`;
  async function openRow(page, key) {
    await page.until(`!!${rowOf(key)}`, `the row of ${key}`);
    await page.run(`${rowOf(key)}.click()`);
    await page.until(`!top_().querySelector('.sw-plus') && !!top_().querySelector('input[name=amount]')`, 'that budget');
  }
  async function newBudgetPage(page) {
    await page.run(`top_().querySelector('button.sw-plus').click()`);
    await page.until(`heading_() === 'New budget'`, 'the new budget');
  }

  await withState('usual', '', async (dev) => {
    await check('settings a change to today’s budget leaves past weeks unless Earlier too is chosen', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openCurrent(page);
      expect(!(await barUp(page)), 'the bar is up with nothing changed');
      const before = await periods(page);
      await type(page, 'input[name=amount]', '300');
      expect((await whens(page)) === 'This week|Next week|Earlier too', `it offers ${await whens(page)}`);
      expect(await page.run(`top_().querySelector('input[name=from]:checked').value`) === 'now', 'another time than this week is chosen');
      await noted(page);
      await snap(page, 'budget-changed');
      await save(page);
      await page.until(`heading_() === 'Settings'`, 'Settings again');
      expect(await page.run(`document.getElementById('sheet').hidden`), `it asked ${await question(page)}`);
      const after = await periods(page);
      expect(after[0].budget === 30000, `this week has ${after[0].budget}`);
      expect(
        after.slice(1).every((week, i) => week.budget === before[i + 1].budget),
        'a past week changed without being chosen',
      );
      await finished(page, ['status of 404']);
    });
  });

  const weekday = (date) => (new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7 + 1;
  const thisPeriod = async (page) => (await asJson(page, '/api/period')).period;
  const stored = async (page) => (await asJson(page, '/api/settings')).budgets.entries;
  // The page of today's budget goes back to Settings once saved, another one to today's, which alone can add one.
  const saved = (page, to = 'Settings') =>
    page.until(`heading_() === ${quoted(to)} && !top_().querySelector('[data-saving]')${to === 'Budget' ? " && !!top_().querySelector('.sw-plus')" : ''}`, `${to} again`);
  const answers = async (page) => {
    await page.until(`!document.getElementById('sheet').hidden`, 'the question');
    return page.run(`[...document.querySelectorAll('#sheet button.btn')].map((b) => b.textContent)`);
  };

  // Wednesday 14 October. “Next week” leaves this one with what it had.
  await withState('usual', '', async (dev) => {
    await check('settings an amount for next week leaves this week its own', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 26000);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '270');
      await whenever(page, 'next');
      await noted(page);
      expect(/^From Monday 19 October$/.test(await note(page)), `it says ${quoted(await note(page))}`);
      await save(page);
      await saved(page);
      expect((await periods(page))[0].budget === 26000, `this week has ${(await periods(page))[0].budget}`);
      const added = (await stored(page)).find((entry) => entry.first === '2026-10-19');
      expect(added?.amount === 27000, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // Wednesday 14 October. Near the new year the bar names the year too.
  await withState('usual', '', async (dev) => {
    await check('settings a budget from now on starts on the day picked, which the bar names', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openCurrent(page);
      const before = await periods(page);
      // Two days after today's weekday, so that the day is still to come in this week or the next.
      const day = (weekday(await dayFrom(page, 0)) + 1) % 7 + 1;
      await cell(page, day);
      await noted(page);
      expect(/^From \w+day,? \d+ \w+$/.test(await note(page)), `the bar reads ${quoted(await note(page))}`);
      await save(page);
      await saved(page);
      const added = (await stored(page)).find((entry) => entry.first);
      expect(added?.day === day && weekday(added.first) === day, `stored ${quoted(added)}, not day ${day}`);
      expect((await periods(page)).at(-1).first === before.at(-1).first, 'the earliest week moved');
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  const openTracking = async (page) => {
    await openCurrent(page);
    await tap(page, 'button.row', 'Purchases since');
    await page.until(`heading_() === 'Purchases'`, 'the tracking screen');
  };

  // A day well inside a week, so that tracking can begin between its first day and today.
  await withState('usual', '', async (dev) => {
    await check('settings tracking says nothing of hiding until another day is picked, and nothing of the day before it', async () => {
      const page = await open(dev.address, phone);
      const from = await dayFrom(page, -3);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from });
      expect(status === 204, `tracking answered ${status} ${text}`);
      await openTracking(page);
      await pause(500);
      expect(await page.run(`top_().querySelector('.note').hidden`), 'it speaks of the day that is saved');
      await pickDay(page, 'button[name=from]', await dayFrom(page, -1));
      await noted(page);
      // The next answer does not come, so what is said of this day must not stand for the next.
      await page.run(`void (window.fetch = () => new Promise(() => {}))`);
      await pickDay(page, 'button[name=from]', await dayFrom(page, -2));
      expect(await page.run(`top_().querySelector('.note').hidden`), `of the next day it says ${quoted(await note(page))}`);
      await finished(page, ['status of 404']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings tracking begun inside the week leaves the week’s first day where it was', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { first } = await thisPeriod(page);
      const from = await page.run(`kit.addDays(${quoted(first)}, 1)`);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from });
      expect(status === 204, `tracking answered ${status} ${text}`);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      // Pressed at once, it saves what the bar says, once the server has said from when.
      await save(page);
      await saved(page);
      const entries = await stored(page);
      expect(entries.some((entry) => entry.first === first), `stored ${quoted(entries)}, not from ${first}`);
      expect(entries.some((entry) => !entry.first && entry.amount === 40000), 'the hidden weeks changed');
      await finished(page, ['status of 404']);
    });
  }, '2027-05-06');

  await withState('usual', '', async (dev) => {
    await check('settings moving the start and the amount together asks before past weeks change', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openCurrent(page);
      const before = await periods(page);
      const today = await dayFrom(page, 0);
      await pickDay(page, 'button[name=first]', today);
      // A day moved by hand says from when, so the bar offers no other.
      expect(await page.run(`!top_().querySelector('.sw-savebar > .seg').checkVisibility()`), 'the bar still offers this week');
      await type(page, 'input[name=amount]', '300');
      await save(page);
      const [yes] = await answers(page);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const after = await periods(page);
      const past = (all) => all.filter((week) => week.last < before[0].first).map((week) => `${week.first} ${week.budget}`);
      expect(past(after).join() === past(before).join(), `past weeks changed: ${past(after)}`);
      // A preview still on its way when the budget is added finds its day taken.
      await finished(page, ['status of 404', 'status of 409']);
    });
  });

  // The day is a Wednesday, and the only budget began on the Monday. Saturday is nearer behind it than ahead.
  await withState('usual', '', async (dev) => {
    await check('settings this week never takes a budget’s start back over days before it', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-10-12', 40000);
      const [status, text] = await ask(page, 'DELETE', '/api/budgets/beginning');
      expect(status === 204, `removing answered ${status} ${text}`);
      await openCurrent(page);
      const before = await periods(page);
      await cell(page, 6);
      await noted(page);
      expect(/^From Saturday 17 October$/.test(await note(page)), `it says ${quoted(await note(page))}`);
      await save(page);
      await saved(page);
      expect((await stored(page)).every((entry) => entry.first >= '2026-10-12'), `stored ${quoted(await stored(page))}`);
      const past = (all) => quoted(all.filter((week) => week.last < '2026-10-12'));
      expect(past(await periods(page)) === past(before), `the earlier weeks were ${past(before)}, now ${past(await periods(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // Wednesday 10 February, and a transfer that comes on Fridays. Each row is the budgets there are, the page opened, what
  // is pressed on it, from when, the first day that must be stored, and whether today's budget is then the new one.
  await withState('swipe', '', async (dev) => {
    const hand = (first, every = 'week', day = 1) => ({ first, matched: false, pick: '', amount: 30000, every, day });
    const follow = (first) => ({ ...hand(first), matched: true, amount: 0 });
    const old = hand('');
    const [toHand, press] = [`#matched`, `button.sw-followed`];
    const on = (day) => `.sw-cells button[value="${day}"]`;
    const each = (every) => `input[name=every][value=${every}]`;
    const ROWS = {
      'today’s budget': [
        ['followed, taken over', [old, follow('2027-01-06')], 'current', [toHand], 'all', '2027-01-08', true],
        ['followed since today, pressed', [old, follow('2027-02-10')], 'current', [press], 'now', '2027-02-12'],
        ['followed, the only one', [follow('2027-02-03')], 'current', [toHand], 'all', '2027-02-05', true],
        ['the amount alone', [old, hand('2027-01-18')], 'current', [], 'all', '2027-01-18', true],
        ['another weekday', [old, hand('2027-02-01')], 'current', [on(5)], 'all', '2027-02-05', true],
        ['another weekday', [old, hand('2027-02-01')], 'current', [on(5)], 'now', '2027-02-12'],
        ['another weekday', [old, hand('2027-02-01')], 'current', [on(5)], 'next', '2027-02-19'],
        ['begun this week, another weekday', [old, hand('2027-02-08')], 'current', [on(5)], 'now', '2027-02-12'],
        ['weeks to months', [old, hand('2026-12-14')], 'current', [each('month'), on(12)], 'all', '2027-01-12', true],
        ['weeks to months, on a day still to come', [old, hand('2027-01-11')], 'current', [each('month'), on(20)], 'all', '2027-01-20', true],
        ['weeks to months, all on days still to come', [old, hand('2027-02-01')], 'current', [each('month'), on(20)], 'all', '2027-02-20'],
        ['weeks to days', [old, hand('2027-02-01')], 'current', [each('day')], 'next', '2027-02-15'],
        ['another day of the month', [old, hand('2026-12-01', 'month')], 'current', [on(15)], 'all', '2026-12-15', true],
        ['another day of the month', [old, hand('2026-12-01', 'month')], 'current', [on(15)], 'next', '2027-03-15'],
        ['the 31st to the 30th', [old, hand('2026-11-30', 'month', 31)], 'current', [on(30)], 'all', '2026-12-30', true],
      ],
      'any other budget': [
        ['new, followed and pressed', [old], 'new', [toHand, press], '', '2027-02-12'],
        ['new, by hand', [old], 'new', [each('month'), on(20)], '', '2027-02-20'],
        ['later, followed', [old, follow('2027-03-01')], '2027-03-01', [toHand], '', '2027-03-05'],
        ['later, to months and back', [old, hand('2027-03-01')], '2027-03-01', [each('month'), on(9), each('week'), on(3)], '', '2027-03-03'],
        ['earlier, followed', [old, follow('2027-01-06'), hand('2027-02-01')], '2027-01-06', [toHand], '', '2027-01-08'],
        ['earlier, with no room ahead', [old, hand('2027-01-04'), hand('2027-01-11')], '2027-01-04', [each('month'), on(20)], '', '2026-12-20'],
      ],
    };
    const plain = ({ first, matched, amount, every, day }) => ({ first, matched, amount, every, day });
    const replace = async (page, budgets) => {
      const must = async (...request) => {
        const [status, text] = await ask(page, ...request);
        expect(status === 204, `${request.slice(0, 2).join(' ')} answered ${status} ${text}`);
      };
      const [kept, ...others] = (await stored(page)).map((entry) => entry.first || 'beginning').reverse();
      for (const key of others) await must('DELETE', `/api/budgets/${key}`);
      await must('PUT', `/api/budgets/${kept}`, old);
      for (const one of budgets) if (one.first) await must('POST', '/api/budgets', one);
      if (!budgets.includes(old)) await must('DELETE', '/api/budgets/beginning');
    };
    for (const [whose, rows] of Object.entries(ROWS)) {
      await check(`settings the first day the page names is the one stored, for ${whose}`, async () => {
        const page = await open(dev.address, phone);
        const wrong = [];
        for (const [name, budgets, key, presses, when, first, isPresent] of rows) {
          await replace(page, budgets);
          const before = quoted((await stored(page)).map(plain).filter((one) => one.first < first));
          await openCurrent(page);
          if (key === 'new') await newBudgetPage(page);
          else if (key !== 'current') await openRow(page, key);
          for (const selector of presses) await page.run(`top_().querySelector(${quoted(selector)}).click()`);
          await type(page, 'input[name=amount]', '777');
          if (when) await whenever(page, when);
          await noted(page);
          const said = await page.run(`(() => {
            const day = top_().querySelector('.sw-cells [aria-pressed=true]');
            return {
              every: top_().querySelector('input[name=every]:checked').value,
              day: day ? +day.value : 0,
              since: top_().querySelector('button[name=first]').value,
              note: top_().querySelector('.note').textContent,
              from: 'From ' + kit.day(${quoted(first)}, { weekday: 'long', day: 'numeric', month: 'long', ...kit.yearOf(${quoted(first)}, '2027') }),
            };
          })()`);
          await save(page);
          await page.until(`!top_().querySelector('.sw-savebar.on') || !!top_().querySelector('.wrong') || !document.getElementById('sheet').hidden || heading_() !== ${quoted(key === 'new' ? 'New budget' : 'Budget')}`, `${name}: saved`);
          const after = await stored(page);
          const entry = after.find((one) => one.amount === 77700);
          const at = `${name}${when && `, ${when}`}`;
          if (entry?.first !== first) wrong.push(`${at}: stored from ${entry?.first}, not ${first}`);
          if (entry?.every !== said.every || entry?.day !== said.day) wrong.push(`${at}: says ${said.every} ${said.day}, stored ${entry?.every} ${entry?.day}`);
          // The bar names the day, or the field does where the budget keeps its first day.
          const names = when && !budgets.some((one) => one.first === first) ? said.note === said.from : said.since === entry?.first;
          if (!names) wrong.push(`${at}: names ${said.since}, ${quoted(said.note)}`);
          // No day before it goes from one budget to another.
          const kept = quoted(after.map(plain).filter((one) => one.first < first));
          if (when && kept !== before) wrong.push(`${at}: before it there was ${before}, now ${kept}`);
          if (isPresent && entry?.phase !== 'now') wrong.push(`${at}: today has another budget`);
        }
        expect(!wrong.length, wrong.join('\n'));
        await finished(page, ['status of 404', 'status of 409']);
      });
    }
  }, '2027-02-10');

  // Wednesday 14 October. A month begins later than the week the bar names, so a press must not save before that is read.
  await withState('usual', '', async (dev) => {
    await check('settings Save pressed before the bar names a later day shows the day, and a second press saves', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 40000);
      await openCurrent(page);
      const before = quoted(await stored(page));
      await often(page, 'month');
      await save(page);
      await noted(page);
      expect(/^From \w+day,? 1 November$/.test(await note(page)), `it says ${quoted(await note(page))}`);
      await pause(300);
      expect(quoted(await stored(page)) === before, `saved before the day was read: ${quoted(await stored(page))}`);
      await save(page);
      await saved(page);
      expect((await stored(page)).some((entry) => entry.first === '2026-11-01'), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings the bar’s words follow the rhythm', async () => {
      const page = await open(dev.address, phone);
      for (const [every, words] of [
        ['day', 'Today|Tomorrow|Earlier too'],
        ['month', 'This month|Next month|Earlier too'],
      ]) {
        const budget = { first: '', matched: false, pick: '', amount: 40000, every, day: every === 'month' ? 1 : 0 };
        const [status] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
        expect(status === 204, `saving the budget answered ${status}`);
        await openCurrent(page);
        await type(page, 'input[name=amount]', '300');
        expect((await whens(page)) === words, `a ${every} budget offers ${await whens(page)}`);
      }
      await finished(page, ['status of 404']);
    });
  });

  // Wednesday 14 October.
  await withState('usual', '', async (dev) => {
    await check('settings a start moved by one week changes that week', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-10-05', 40000);
      await openCurrent(page);
      await pickDay(page, 'button[name=first]', '2026-09-28');
      await noted(page);
      await save(page);
      await saved(page);
      const week = (await periods(page)).find((one) => one.first === '2026-09-28');
      expect(week?.budget === 40000, `the week of 28 September has ${week?.budget}`);
      expect((await stored(page)).length === 2, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // A new start that “From this week” could not keep is saved as written, with no question.
  async function movesStart(name, today, setUp, to) {
    await withState('usual', '', async (dev) => {
      await check(name, async () => {
        const page = await open(dev.address, phone);
        await setUp(page);
        await openCurrent(page);
        const before = await stored(page);
        await pickDay(page, 'button[name=first]', to);
        await noted(page);
        await save(page);
        await saved(page);
        const after = await stored(page);
        expect(after.length === before.length && after.some((entry) => entry.first === to), `stored ${quoted(after)}`);
        await finished(page, ['status of 404']);
      });
    }, today);
  }
  await movesStart(
    'settings an earlier start given to a monthly budget is kept',
    '2026-12-02',
    async (page) => {
      await put(page, '', 90000);
      const budget = { first: '2026-10-31', matched: false, pick: '', amount: 100000, every: 'month', day: 31 };
      const [status, text] = await ask(page, 'POST', '/api/budgets', budget);
      expect(status === 204, `saving the budget answered ${status} ${text}`);
    },
    '2026-09-30',
  );
  await movesStart(
    'settings a start moved to before the tracking start is kept',
    '2026-12-30',
    async (page) => {
      await put(page, '', 40000);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from: '2026-12-29' });
      expect(status === 204, `tracking answered ${status} ${text}`);
    },
    '2026-12-01',
  );

  // Wednesday 14 October. The only budget, from the beginning, is given a start in an earlier week.
  async function movedLater(name, after) {
    await withState('usual', '', async (dev) => {
      await check(name, async () => {
        const page = await open(dev.address, phone);
        await byHand(page);
        await openCurrent(page);
        const before = await stored(page);
        await pickDay(page, 'button[name=first]', '2026-10-04');
        await save(page);
        const offered = await answers(page);
        expect(offered.join('|') === 'Keep it for earlier weeks|No budget before 4 Oct', `the answers are ${offered}`);
        await after(page, before);
        await finished(page, ['status of 404']);
      });
    }, '2026-10-14');
  }
  const weekBefore = async (page) => (await periods(page)).find((week) => week.first === '2026-09-27');
  await movedLater('settings a later start on the only budget can keep it for the earlier weeks', async (page, before) => {
    await snap(page, 'budget-later-start');
    await tap(page, 'button.main', 'Keep it for earlier weeks', 'document');
    await saved(page);
    // The budget is the same on both sides of the day, so there is no second one to add.
    expect(quoted(await stored(page)) === quoted(before), `stored ${quoted(await stored(page))}`);
    expect((await weekBefore(page))?.budget === 40000, `the week of 27 September has ${quoted(await weekBefore(page))}`);
  });
  await movedLater('settings a later start on the only budget can leave the earlier weeks without one', async (page) => {
    await tap(page, 'button.keep', 'No budget before 4 Oct', 'document');
    await saved(page);
    const after = await stored(page);
    expect(after.length === 1 && after[0].first === '2026-10-04', `stored ${quoted(after)}`);
    expect((await weekBefore(page))?.budget === null, `the week of 27 September has ${quoted(await weekBefore(page))}`);
  });
  await movedLater('settings a later start on the only budget changes nothing when the question is left', async (page, before) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
    expect(quoted(await stored(page)) === quoted(before), `stored ${quoted(await stored(page))}`);
  });

  await withState('usual', '', async (dev) => {
    await check('settings keeping a matched budget for the earlier weeks leaves their amounts', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      expect(await matched(page), 'the budget is not matched');
      const from = await dayFrom(page, -21);
      const past = async () => (await periods(page)).filter((week) => week.last < from).map((week) => `${week.first} ${week.budget}`);
      const before = await past();
      expect(before.some((week) => !week.endsWith(' null')), `no earlier week has a budget: ${before}`);
      await pickDay(page, 'button[name=first]', from);
      await save(page);
      await tap(page, 'button.main', 'Keep it for earlier weeks', 'document');
      await saved(page);
      expect((await stored(page)).length === 1, `stored ${quoted(await stored(page))}`);
      const after = await past();
      expect(before.every((week) => after.includes(week)), `the earlier weeks were ${before}, now ${after}`);
      await finished(page, ['status of 404', 'status of 409']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a later start on a monthly budget names the earlier months', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 90000);
      const monthly = { first: '', matched: false, pick: '', amount: 90000, every: 'month', day: 1 };
      const [status, text] = await ask(page, 'PUT', '/api/budgets/beginning', monthly);
      expect(status === 204, `saving the budget answered ${status} ${text}`);
      await openCurrent(page);
      await pickDay(page, 'button[name=first]', '2026-09-01');
      await save(page);
      const [yes] = await answers(page);
      expect(yes === 'Keep it for earlier months', `the button reads ${yes}`);
      await finished(page);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings Add pressed before the note is up shows it, and a second press adds', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      const before = await stored(page);
      await newBudgetPage(page);
      // Typed and pressed in one go, before the server can have said anything.
      await page.run(`(() => {
        const amount = top_().querySelector('input[name=amount]');
        amount.value = '300';
        amount.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('button.save').click();
      })()`);
      await noted(page);
      expect(quoted(await stored(page)) === quoted(before), 'added before the note was up');
      await save(page);
      await saved(page, 'Budget');
      expect((await stored(page)).length === before.length + 1, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  });

  // A preview that fails, and one that is never answered, the wait cut short.
  for (const [name, preview] of [
    ['fails', `Promise.reject(new TypeError('gone'))`],
    ['is never answered', `new Promise(() => {})`],
  ]) {
    await withState('usual', '', async (dev) => {
      await check(`settings a budget can still be added when its preview ${name}`, async () => {
        const page = await open(dev.address, phone);
        await openCurrent(page);
        const before = await stored(page);
        await newBudgetPage(page);
        await page.run(`(() => {
          const send = window.fetch;
          window.fetch = (url, options) => (String(url).endsWith('/preview') ? ${preview} : send(url, options));
          const later = window.setTimeout;
          window.setTimeout = (run, ms, ...rest) => later(run, ms === 8000 ? 500 : ms, ...rest);
          const amount = top_().querySelector('input[name=amount]');
          amount.value = '300';
          amount.dispatchEvent(new Event('input', { bubbles: true }));
          top_().querySelector('button.save').click();
        })()`);
        await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the words that it cannot be checked');
        expect(quoted(await stored(page)) === quoted(before), 'added before anything was said');
        await save(page);
        await saved(page, 'Budget');
        expect((await stored(page)).length === before.length + 1, `stored ${quoted(await stored(page))}`);
        await finished(page, ['status of 404']);
      });
    });
  }

  await withState('usual', '', async (dev) => {
    await check('settings Save with nothing for the note to say saves at the first press', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 40000);
      await put(page, '2026-11-02', 50000);
      await openCurrent(page);
      await openRow(page, '2026-11-02');
      await page.run(`(() => {
        const amount = top_().querySelector('input[name=amount]');
        amount.value = '600';
        amount.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('button.save').click();
      })()`);
      await saved(page, 'Budget');
      expect((await stored(page)).some((entry) => entry.amount === 60000), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings leaving is possible while a budget saves, and the question goes when it has', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      await newBudgetPage(page);
      await type(page, 'input[name=amount]', '300');
      await noted(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (options?.method === 'POST' && String(url).endsWith('/api/budgets')) await new Promise((go) => (window.letGo_ = go));
          return send(url, options);
        };
      })()`);
      await save(page);
      await page.until(`!!window.letGo_`, 'the save on its way');
      // Long enough with no answer for leaving to ask.
      await page.run(`void (() => { const now = Date.now; Date.now = () => now() + 20000; })()`);
      expect(!(await page.run(`!!top_().querySelector('button.backto').closest('[inert]')`)), 'the way back is inert');
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`(document.getElementById('sheet-title')?.textContent || '') === 'Discard your changes?' && !document.getElementById('sheet').hidden`, 'the question');
      await page.run(`letGo_()`);
      await saved(page, 'Budget');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      await finished(page, ['status of 404']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings the question about leaving goes before a failed save says so', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      await newBudgetPage(page);
      await type(page, 'input[name=amount]', '300');
      await noted(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (!(options?.method === 'POST' && String(url).endsWith('/api/budgets'))) return send(url, options);
          await new Promise((go) => (window.letGo_ = go));
          return new Response('{"error":"refused"}', { status: 500, headers: { 'Content-Type': 'application/json' } });
        };
      })()`);
      await save(page);
      await page.until(`!!window.letGo_`, 'the save on its way');
      await page.run(`void (() => { const now = Date.now; Date.now = () => now() + 20000; })()`);
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`(document.getElementById('sheet-title')?.textContent || '') === 'Discard your changes?' && !document.getElementById('sheet').hidden`, 'the question');
      await page.run(`letGo_()`);
      await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the failure said');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect((await page.run(`heading_()`)) === 'New budget', 'the page was left');
      await finished(page, ['status of 404', 'status of 500']);
    });
  });

  // Wednesday 14 October. A budget with none before it, and another after it. key names the one that is moved,
  // and is empty where it is today's.
  async function movedFirst(name, next, key, to, after) {
    await withState('usual', '', async (dev) => {
      await check(name, async () => {
        const page = await open(dev.address, phone);
        await put(page, '', 40000);
        await put(page, next, 50000);
        await openCurrent(page);
        if (key) await openRow(page, key);
        await pickDay(page, 'button[name=first]', to);
        await save(page);
        await after(page, key ? 'Budget' : 'Settings');
        await finished(page, ['status of 404']);
      });
    }, '2026-10-14');
  }
  const keepsPast = async (page, to) => {
    const week = async () => (await periods(page)).find((one) => one.first === '2026-09-21')?.budget;
    expect((await answers(page))[0] === 'Keep it for earlier weeks', `the answers are ${await answers(page)}`);
    await tap(page, 'button.main', 'Keep it for earlier weeks', 'document');
    await saved(page, to);
    expect((await week()) === 40000, `the week of 21 September has ${await week()}`);
    expect((await stored(page)).length === 2, `stored ${quoted(await stored(page))}`);
  };
  await movedFirst('settings a later start on the first budget asks while one is still to come', '2026-11-02', '', '2026-09-28', keepsPast);
  await movedFirst('settings a later start on the first budget asks when it has ended', '2026-10-05', 'beginning', '2026-09-28', keepsPast);
  // Moved past the next budget's start, the first one leaves every week before that start with none.
  const past = async (page) => (await periods(page)).find((one) => one.first === '2026-09-21')?.budget;
  for (const [next, key, day] of [['2026-11-02', '', '2 Nov'], ['2026-10-05', 'beginning', '5 Oct']]) {
    await movedFirst(`settings a start moved past a next budget of ${day} clears nothing without a yes`, next, key, '2026-11-09', async (page, to) => {
      const before = quoted(await stored(page));
      expect((await question(page)) === 'What about earlier weeks?', `it asks ${await question(page)}`);
      const offered = await answers(page);
      expect(offered.join('|') === `No budget before ${day}|Keep editing`, `the answers are ${offered}`);
      for (const leave of [() => pressKey(page, 'Enter'), () => pressKey(page, 'Escape')]) {
        await leave();
      }
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      await pause(300);
      expect(quoted(await stored(page)) === before, `stored ${quoted(await stored(page))}`);
      await save(page);
      await tap(page, 'button.btn', 'Keep editing', 'document');
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      expect(quoted(await stored(page)) === before, `stored ${quoted(await stored(page))}`);
      await save(page);
      await tap(page, 'button.btn', `No budget before ${day}`, 'document');
      await saved(page, to);
      expect((await past(page)) === null, `the week of 21 September has ${await past(page)}`);
    });
  }

  await withState('usual', '', async (dev) => {
    await check('settings a later start on a budget with one before it asks nothing', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-07', 40000);
      await put(page, '2026-10-26', 50000);
      await openCurrent(page);
      await pickDay(page, 'button[name=first]', '2026-09-14');
      await noted(page);
      await save(page);
      await saved(page);
      expect((await stored(page)).length === 3, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // The usual budget is matched to a transfer. Its new start is a day before, on or after one, or today.
  const usualTransfer = async (page) => (await asJson(page, '/api/settings')).budget.transfers.find((one) => one.inUse || one.choice);
  await withState('usual', '', async (dev) => {
    await check('settings pressing a matched amount opens the fields set by hand, and only Save ends the matching', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      const { amount } = await usualTransfer(page);
      const label = await page.run(`top_().querySelector('button.sw-followed').getAttribute('aria-label')`);
      expect(/hand/.test(label) && label.includes(await page.run(`kit.wholeCash(${amount}, { code: 'EUR', decimals: 2 })`)), `the button is called ${label}`);
      await followed(page);
      expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === String(amount / 100), 'the field does not hold the amount');
      expect(!(await matched(page)) && (await barUp(page)), 'there is nothing to save');
      expect((await asJson(page, '/api/settings')).budget.matched, 'the matching was ended before Save');
      await page.run(`top_().querySelector('.backto').click()`);
      await page.until(`(document.getElementById('sheet-title')?.textContent || '') === 'Discard your changes?'`, 'the question');
      await tap(page, 'button.btn', 'Discard changes', 'document');
      await page.until(`heading_() === 'Settings'`, 'Settings again');
      expect((await asJson(page, '/api/settings')).budget.matched, 'leaving ended the matching');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings pressing a matched amount fills the fields with what the pressed transfer says', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      const transfers = (await asJson(page, '/api/settings')).budget.transfers;
      const monthly = transfers.find((one) => one.every === 'month');
      const fields = () => page.run(`[top_().querySelector('input[name=amount]').value, top_().querySelector('input[name=every]:checked').value, top_().querySelector('.sw-cells [aria-pressed=true]').value].join(' ')`);
      await page.run(`top_().querySelector('input[name=pick][value="' + ${quoted(monthly.id)} + '"]').click()`);
      await followed(page);
      const wanted = `${(monthly.amount / 100).toLocaleString('en-IE')} month ${monthly.day}`;
      expect((await fields()) === wanted, `after picking it the fields are ${await fields()}, not ${wanted}`);
      // Typed over, then matched again and pressed once more: the amount pressed wins.
      await page.run(`(() => {
        const input = top_().querySelector('input[name=amount]');
        input.value = '125';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('#matched').click();
      })()`);
      await followed(page);
      expect((await fields()) === wanted, `pressed again the fields are ${await fields()}`);
      await finished(page);
    });
  });

  // A budget set by hand, its weeks three days off the transfer's, is switched to matching from a later day.
  const toMatched = async (page, day) => {
    await put(page, '', 40000, (day + 2) % 7 + 1);
    await openCurrent(page);
    await page.run(`top_().querySelector('#matched').click()`);
  };
  for (const [when, off] of [['the day before the transfer', -8], ['the transfer’s day', -7], ['the day after the transfer', -6], ['today', null]]) {
    await withState('usual', '', async (dev) => {
      await check(`settings keeping a budget, matched from ${when}, names the day it starts and counts no transfer twice`, async () => {
        const page = await open(dev.address, phone);
        const { day } = await usualTransfer(page);
        const today = await dayFrom(page, 0);
        const last = (weekday(today) - day + 7) % 7;
        const to = off === null ? today : await dayFrom(page, off + 7 - last - 7);
        await toMatched(page, day);
        const before = await periods(page);
        await pickDay(page, 'button[name=first]', to);
        await save(page);
        const [yes] = await answers(page);
        await tap(page, 'button.main', yes, 'document');
        await saved(page);
        const added = (await stored(page)).find((entry) => entry.first);
        expect(added && weekday(added.first) === day && added.first >= to && added.first < (await page.run(`kit.addDays(${quoted(to)}, 7)`)), `moved to ${to}, stored ${quoted(added)}`);
        const starts = `Start on ${Number(added.first.slice(8))} `;
        expect(added.first === to ? yes === 'Keep it for earlier weeks' : yes.startsWith(starts) && yes.endsWith(', keep earlier weeks'), `the button reads ${yes}, the budget starts on ${added.first}`);
        const past = (weeks) => quoted(weeks.filter((week) => week.last < to).map((week) => `${week.first} ${week.budget}`));
        const now = await periods(page);
        expect(past(before).length > 2 && before.filter((week) => week.last < to).every((week) => now.some((one) => one.first === week.first && one.budget === week.budget)), `the weeks were ${past(before)}, now ${past(now)}`);
        await finished(page, ['status of 404', 'status of 409']);
      });
    }, '2026-10-14');
  }

  await withState('usual', '', async (dev) => {
    await check('settings keeping a budget to be matched says so when the next one begins before its transfer', async () => {
      const page = await open(dev.address, phone);
      const { day } = await usualTransfer(page);
      // The next budget begins on the transfer's day, and the start is moved to the day before it.
      const next = await dayFrom(page, ((day - weekday(await dayFrom(page, 0)) + 6) % 7) + 8);
      await put(page, next, 50000);
      await toMatched(page, day);
      const before = quoted(await stored(page));
      await pickDay(page, 'button[name=first]', await page.run(`kit.addDays(${quoted(next)}, -1)`));
      await save(page);
      const [yes] = await answers(page);
      await tap(page, 'button.main', yes, 'document');
      await page.until(`!!top_().querySelector('.wrong')`, 'the refusal');
      const said = await page.run(`top_().querySelector('.wrong').textContent`);
      expect(/^The next budget begins first, on /.test(said), `it says ${quoted(said)}`);
      expect(quoted(await stored(page)) === before, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404', 'status of 409']);
    });
  }, '2026-10-14');

  // Every answer about a change takes a second and a half, and the press comes while the note's is on its way.
  await withState('usual', '', async (dev) => {
    await check('settings Save pressed while the note is on its way shows it, and a second press saves', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-28', 40000);
      await openCurrent(page);
      const before = quoted(await stored(page));
      await page.run(`(() => {
        window.asked_ = window.answered_ = 0;
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (!String(url).endsWith('/preview')) return send(url, options);
          asked_++;
          await new Promise((go) => setTimeout(go, 1500));
          const answer = await send(url, options);
          answered_++;
          return answer;
        };
      })()`);
      // An earlier start rewrites a past week, with no question to say so.
      await pickDay(page, 'button[name=first]', '2026-09-21');
      await page.until(`asked_ === 1`, 'the note asked for');
      await save(page);
      await page.until(`answered_ === 2`, 'both answers');
      await noted(page);
      await pause(300);
      expect(quoted(await stored(page)) === before, `saved before the note was up: ${quoted(await stored(page))}`);
      await save(page);
      await saved(page);
      expect((await stored(page)).some((entry) => entry.first === '2026-09-21'), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings Save on today’s budget works again after an answer that never came', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-28', 40000);
      await openCurrent(page);
      // No answer about the change comes, and the wait for one is cut short.
      await page.run(`(() => {
        window.asked_ = 0;
        window.send_ = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/preview') ? (asked_++, new Promise(() => {})) : send_(url, options));
        const later = (window.later_ = window.setTimeout);
        window.setTimeout = (run, ms, ...rest) => later(run, ms === 8000 ? 500 : ms, ...rest);
      })()`);
      await pickDay(page, 'button[name=first]', '2026-09-21');
      await save(page);
      await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the words that it cannot be checked');
      // Past both waits, the next press asks again and, answered, saves.
      await pause(800);
      // The wait is whole again, or a busy machine's real answer would be past it.
      await page.run(`void ((window.fetch = send_), (window.setTimeout = later_))`);
      await save(page);
      await saved(page);
      expect((await stored(page)).some((entry) => entry.first === '2026-09-21'), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings the note above Save says nothing that only one of the two answers would do', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await pickDay(page, 'button[name=first]', '2026-10-04');
      await noted(page);
      const said = await note(page);
      expect(said === 'From Sunday 4 October', `it says ${quoted(said)}`);
      await finished(page);
    });
  }, '2026-10-14');

  // Kept, a matched budget starts on its transfer's day, so only the other answer would open with a short period.
  await withState('usual', '', async (dev) => {
    await check('settings the note above Save says nothing of a short period that only one answer would bring', async () => {
      const page = await open(dev.address, phone);
      const { day } = await usualTransfer(page);
      const today = await dayFrom(page, 0);
      // Three days after a transfer's day, two or three weeks back.
      const to = await dayFrom(page, -((weekday(today) - day + 7) % 7) - 18);
      await openCurrent(page);
      await pickDay(page, 'button[name=first]', to);
      await noted(page);
      const said = await note(page);
      expect(/^From \w+day,? \d+ \w+$/.test(said), `it says ${quoted(said)}`);
      await save(page);
      expect((await answers(page))[1].startsWith('No budget before'), `the answers are ${await answers(page)}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // The answer about a change takes longer than the page waits for it, every time.
  await withState('usual', '', async (dev) => {
    await check('settings Save on today’s budget uses an answer that came after the wait for it', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-28', 40000);
      await openCurrent(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          if (String(url).endsWith('/preview')) await new Promise((go) => later(go, 1500));
          return send(url, options);
        };
        const later = window.setTimeout;
        window.setTimeout = (run, ms, ...rest) => later(run, ms === 8000 ? 500 : ms, ...rest);
      })()`);
      await pickDay(page, 'button[name=first]', '2026-09-21');
      await save(page);
      await pause(2500);
      await save(page);
      await saved(page);
      expect((await stored(page)).some((entry) => entry.first === '2026-09-21'), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // The first answer asked for never comes, the next one does.
  await withState('usual', '', async (dev) => {
    await check('settings a note that is up is not replaced when Save’s own wait ends', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-28', 40000);
      await openCurrent(page);
      await page.run(`(() => {
        let asked = 0;
        const send = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/preview') && !asked++ ? new Promise(() => {}) : send(url, options));
        const later = window.setTimeout;
        window.setTimeout = (run, ms, ...rest) => later(run, ms === 8000 ? 1500 : ms, ...rest);
        const field = top_().querySelector('button[name=first]');
        field.set('2026-09-21');
        field.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('button.save').click();
      })()`);
      await noted(page);
      await pause(1800);
      const said = await note(page);
      expect(/^Changes/.test(said), `it says ${quoted(said)}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings a changed budget does not begin after the one planned next', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-10-05', 40000);
      await put(page, '2026-10-26', 50000);
      const before = await stored(page);
      for (const when of ['now', 'all']) {
        await openCurrent(page);
        await often(page, 'month');
        await type(page, 'input[name=amount]', '1600');
        await whenever(page, when);
        await noted(page);
        await save(page);
        await page.until(`!!top_().querySelector('.wrong') || heading_() === 'Settings'`, 'an answer');
        const said = await page.run(`top_().querySelector('.wrong')?.textContent || ''`);
        expect(/^The next budget begins first, on Mon,? 26 Oct\.$/.test(said), `for ${when} it says ${quoted(said)}`);
        expect(quoted(await stored(page)) === quoted(before), `for ${when} something was saved`);
      }
      await finished(page);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings matching from now on begins on the day the transfer comes', async () => {
      const page = await open(dev.address, phone);
      const { budget } = await asJson(page, '/api/settings');
      const transfer = budget.transfers.find((one) => one.inUse || one.choice);
      // Weeks that begin three days off the transfer's.
      await put(page, '', 40000, (transfer.day + 2) % 7 + 1);
      await openCurrent(page);
      await page.run(`top_().querySelector('#matched').click()`);
      await noted(page);
      expect(/^From \w+day,? \d+ \w+$/.test(await note(page)), `the bar reads ${quoted(await note(page))}`);
      await save(page);
      await saved(page);
      const matched = (await periods(page)).filter((one) => one.budget === transfer.amount);
      expect(matched.every((one) => weekday(one.first) === transfer.day), `weeks with the transfer’s amount: ${quoted(matched)}`);
      await finished(page, ['status of 404', 'status of 409']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings the whole budget changes when Earlier too is chosen', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await whenever(page, 'all');
      await noted(page);
      expect(/^Changes \d+ weeks/.test(await note(page)), `it says ${quoted(await note(page))}`);
      await save(page);
      await saved(page);
      const after = await periods(page);
      expect(after.every((week) => week.budget === 30000), `the weeks have ${after.map((week) => week.budget)}`);
      await finished(page, ['status of 404']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a budget’s page prints no missing value', async () => {
      // With one regular transfer there is no list of them to choose from.
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const send = window.fetch;
            window.fetch = async (...args) => {
              const answer = await send(...args);
              if (!String(args[0]).endsWith('/api/settings')) return answer;
              const body = await answer.json();
              body.budget.transfers = body.budget.transfers.filter((one) => one.own).slice(0, 1);
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await inSettings(page);
      await current(page);
      if (!(await matched(page))) await page.run(`top_().querySelector('#matched').click()`);
      await page.until(`!!top_().querySelector('.sw-fold.open .val')`, 'the transfer');
      const said = await screenText(page);
      expect(!/false|null|undefined/.test(said), `it reads: ${said}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings an amount that cannot be used says why beside its field', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      await newBudgetPage(page);
      const said = () => page.run(`top_().querySelector('.unfit:not([hidden])')?.textContent || ''`);
      expect((await said()) === '', `before anything is typed it says ${await said()}`);
      for (const [typed, words] of [
        ['-50', 'Type an amount above 0.'],
        ['0', 'Type an amount above 0.'],
        ['abc', 'Type a plain number, such as 300.'],
        ['1e5', 'Type a plain number, such as 300.'],
        ['99999999999999', 'That amount is too large.'],
        ['300', ''],
        ['', ''],
      ]) {
        await type(page, 'input[name=amount]', typed);
        expect((await said()) === words, `${quoted(typed)} says ${quoted(await said())}`);
      }
      await finished(page);
    });

    await check('settings Add comes up once a new budget has an amount, and not before', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      await newBudgetPage(page);
      expect(!(await barUp(page)), 'it offers to add an empty budget');
      await type(page, 'input[name=amount]', '300');
      expect(await barUp(page), 'no way to add it');
      expect((await page.run(`top_().querySelector('button.save').textContent`)).includes('Add'), 'the button does not add');
      await finished(page);
    });

    await check('settings a budget and a start that cannot be checked say so', async () => {
      const page = await open(dev.address, phone);
      await openCurrent(page);
      await failRequests(page, 'POST', '/preview');
      await newBudgetPage(page);
      await type(page, 'input[name=amount]', '300');
      await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the budget’s words');
      await openTracking(page);
      await failRequests(page, 'POST', '/preview');
      await pickDay(page, 'button[name=from]', await dayFrom(page, -2));
      await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the start’s words');
      await finished(page);
    });
  });

  const figure = (page) => page.run(`top_().querySelector('.sw-amountfield .bankfig').textContent`);

  await withState('usual', '', async (dev) => {
    await check('settings budgets show in the person’s own currency, the bank’s small beside it', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      await reload(page);
      await inSettings(page);
      const row = await page.run(`top_().querySelector('button.sw-grand .t').innerText.replace(/\\s+/g, ' ')`);
      expect(/^₸[\d,]+ every week .*€400$/.test(row), `the row reads ${row}`);
      await current(page);
      expect(/^₸[\d,]+$/.test(await figure(page)), `under the amount: ${await figure(page)}`);
      await type(page, 'input[name=amount]', '');
      expect((await figure(page)) === '', `with nothing typed: ${await figure(page)}`);
      await fits(page);
      await snap(page, 'budget-tenge');
      await finished(page);
    });
  });

  // The rates of the last 60 days are saved, so a budget used since then has one.
  await withState('tenge', 'alex', async (dev) => {
    await check('settings an earlier budget shows in the person’s own currency, at the rate of its time', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      for (const [days, matched, amount] of [[-35, true, 0], [-21, false, 45000], [-7, false, 50000]]) {
        const next = { first: await dayFrom(page, days), matched, pick: '', amount, every: 'week', day: 1 };
        const [added, why] = await ask(page, 'POST', '/api/budgets', next);
        expect(added === 204, `adding a budget answered ${added} ${why}`);
      }
      await openCurrent(page);
      const rows = await page.run(`[...top_().querySelectorAll('button.row.fact[data-go^="budget/"] b')].map((b) => b.textContent)`);
      const [byHandRow, matchedRow] = rows;
      expect(/^~₸[\d,]+ a week€450$/.test(byHandRow), `the row set by hand reads ${byHandRow}`);
      expect(/^~₸[\d,]+ \w.*€[\d,.]+$/.test(matchedRow), `the matched row reads ${matchedRow}`);
      const told = byHandRow.split(' ')[0];

      const keys = await page.run(`[...top_().querySelectorAll('button.row.fact[data-go^="budget/"]')].map((row) => row.dataset.go.slice(7))`);
      await openRow(page, keys[0]);
      expect((await figure(page)).startsWith(told), `under the amount: ${await figure(page)}, and in the list ${told}`);
      await fits(page);
      await snap(page, 'budget-earlier');

      await openCurrent(page);
      await openRow(page, keys[1]);
      const found = await page.run(`top_().querySelector('button.sw-followed').textContent`);
      expect(matchedRow.startsWith(`${found} `), `the page says ${found}, the list ${matchedRow}`);
      await finished(page);
    });
  });

  // A budget from before rates were saved has none, so today's must not stand in for it.
  await withState('usual', '', async (dev) => {
    await check('settings an earlier budget with no saved rate shows no converted figure once opened', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      for (const [days, amount] of [[-21, 45000], [-7, 50000]]) {
        const next = { first: await dayFrom(page, days), matched: false, pick: '', amount, every: 'week', day: 1 };
        const [added, why] = await ask(page, 'POST', '/api/budgets', next);
        expect(added === 204, `adding a budget answered ${added} ${why}`);
      }
      await reload(page);
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (!String(url).endsWith('/api/settings')) return answer;
          const settings = await answer.json();
          for (const entry of settings.budgets.entries) if (entry.phase === 'earlier') Object.assign(entry, { translated: null, rate: null });
          return new Response(JSON.stringify(settings), { status: answer.status, headers: answer.headers });
        };
      })()`);
      await page.run(`budget.forgetHouse()`);
      await inSettings(page);
      await current(page);
      await page.run(`byText_('button.row b', '€450 a week', top_()).closest('button').click()`);
      await page.until(`!top_().querySelector('.sw-plus') && !!top_().querySelector('input[name=amount]')`, 'the budget');
      expect((await figure(page)) === '', `under the amount: ${await figure(page)}`);
      await type(page, 'input[name=amount]', '460');
      expect((await figure(page)) === '', `under the amount, typed: ${await figure(page)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a budget from an account with a comma in its name shows the whole of it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const settings = await asJson(page, '/api/settings');
      const source = settings.budgets.current.source;
      const account = settings.banks.flatMap((bank) => bank.accounts).find((one) => one.name === source.split(', ')[0]);
      expect(account, `the budget is from ${source}, which is no account`);
      const [status] = await ask(page, 'PATCH', `/api/accounts/${account.id}`, { name: 'Bills, joint' });
      expect(status === 204, `naming the account answered ${status}`);
      await page.open(dev.address);
      await page.run(PAGE_HELPERS);
      await inSettings(page);
      await current(page);
      const rows = await page.run(`top_().innerText`);
      expect(rows.includes('From Bills, joint'), `the budget’s page reads ${rows}`);
      await finished(page);
    });
  });

  // ---- the blue, the bar and the piggy at their narrowest and with less motion

  await withState('usual', '', async (dev) => {
    await check('settings the three rhythms stand apart at 320 wide', async () => {
      const page = await open(dev.address, { width: 320, height: 700 });
      await openCurrent(page);
      const wide = await page.run(`[...top_().querySelectorAll('.deck-card .seg label')].map((l) => {
        const [word, room] = [l.querySelector('span').getBoundingClientRect(), l.getBoundingClientRect()];
        return word.left - room.left >= 2 && room.right - word.right >= 2;
      })`);
      expect(wide.length === 3 && wide.every(Boolean), `a word reaches the edge of its button: ${wide}`);
      await fits(page);
      await finished(page);
    });

    await check('settings the piggy hops by on saving, and stays away with less motion', async () => {
      for (const calm of [false, true]) {
        const page = await open(dev.address, computer);
        await page.send('Emulation.setEmulatedMedia', {
          features: [{ name: 'prefers-reduced-motion', value: calm ? 'reduce' : 'no-preference' }, { name: 'prefers-color-scheme', value: 'light' }],
        });
        await byHand(page);
        await openCurrent(page);
        await type(page, 'input[name=amount]', calm ? '310' : '320');
        await noted(page);
        expect(!(await page.run(`!!top_().querySelector('.sw-pig')`)), 'the piggy is there before saving');
        // The bar is there at once with less motion, not on its way up.
        if (calm) expect(await page.run(`getComputedStyle(top_().querySelector('.sw-savebar')).transitionDuration`) === '0s', 'the bar still slides');
        await page.run(`void (window.pig_ = false, new MutationObserver(() => (window.pig_ ||= !!document.querySelector('.sw-pig'))).observe(document.body, { childList: true, subtree: true }))`);
        await save(page);
        await saved(page);
        expect((await page.run(`window.pig_`)) === !calm, calm ? 'the piggy hopped with less motion' : 'no piggy hopped by');
        await finished(page, ['status of 404']);
      }
    });
  });

  // ---- the tracking start: older purchases go, and come back with the start

  await everyLook('the admin sets the tracking start, and moves it back', 'usual', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const before = await asJson(page, '/api/period?ago=0');
    await inSettings(page);
    await current(page);
    await tap(page, 'button.row', 'Purchases since');
    await page.until(`heading_() === 'Purchases'`, 'the tracking screen');
    const from = await dayFrom(page, -3);
    await pickDay(page, 'button[name=from]', from);
    await page.until(`/Hides \\d+ older purchases/.test(top_().innerText)`, 'the count of purchases to hide');
    const said = await note(page);
    expect(/none is deleted/.test(said), `the note says: ${said}`);
    await fits(page);
    await snap(page, 'tracking-from');
    await save(page);
    await page.until(`heading_() === 'Budget' && /\\d+ \\w+/.test(byText_('button.row', 'Purchases since', top_())?.querySelector('.val').textContent || '')`, 'the row that names the start');
    await snap(page, 'budget-tracking');

    for (const found of await periods(page)) {
      expect(found.trackFrom === from, `a period says tracking starts ${found.trackFrom}, not ${from}`);
    }
    const after = await asJson(page, '/api/period?ago=0');
    const dates = after.period.days.flatMap((day) => day.purchases.map((one) => one.date));
    expect(dates.length > 0 && dates.every((date) => date >= from), `a purchase before ${from} is still shown: ${dates}`);
    expect(dates.length < before.period.days.flatMap((day) => day.purchases).length, 'no purchase was hidden');
    expect(after.period.now.balance === before.period.now.balance, `hiding purchases took the balance from ${before.period.now.balance} to ${after.period.now.balance}`);
    const [status] = await ask(page, 'GET', `/api/period?ago=${(await periods(page)).length}`);
    expect(status === 404, `going back past the start answered ${status}`);

    await tap(page, 'button.row', 'Purchases since');
    await page.until(`heading_() === 'Purchases'`, 'the tracking screen again');
    await tap(page, 'button', 'Show everything');
    await save(page);
    await page.until(`heading_() === 'Budget' && byText_('button.row', 'Purchases since', top_())?.querySelector('.val').textContent === 'The beginning'`, 'tracking everything again');
    const back = await asJson(page, '/api/period?ago=0');
    // A worked-out original appears once the day's rates are in, which can be after the first look.
    const plain = (days) => JSON.stringify(days, (key, value) => (key === 'original' ? undefined : value));
    expect(plain(back.period.days) === plain(before.period.days), 'the purchases did not come back as they were');
    await fits(page);
    await finished(page, ['status of 404']);
  });

  // ---- budgets over time

  await everyLook('the admin adds, changes and removes budgets, and past weeks stay', 'usual', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const base = await periods(page);
    expect(base.length > 5, 'too little history to tell');
    const same = (found) => JSON.stringify(found) === JSON.stringify(base);
    // The weeks that ended before a day are as they were: those of base, by their first day.
    const before = (found, day) => {
      const ended = base.filter((one) => one.last < day);
      return ended.length > 4 && ended.every((one) => JSON.stringify(found.find((it) => it.first === one.first)) === JSON.stringify(one));
    };
    await inSettings(page);
    await current(page);

    // What says when a listed budget holds: "from …" for one to come, "until …" for one that has ended.
    const listed = (words) => page.run(`[...top_().querySelectorAll('[data-go^="budget/"] .val')].some((v) => v.textContent.startsWith(${quoted(words)}))`);
    async function newBudget(daysFromToday, amount) {
      await newBudgetPage(page);
      const first = await dayFrom(page, daysFromToday);
      await pickDay(page, 'button[name=first]', first);
      await type(page, 'input[name=amount]', amount);
      await often(page, 'week');
      await noted(page);
      return first;
    }
    const add = async () => {
      await save(page);
      await saved(page, 'Budget');
      await pause(500);
    };

    // a later one changes nothing that has been
    await snap(page, 'budgets');
    await newBudget(14, '500');
    await fits(page);
    await snap(page, 'budget-new');
    await add();
    expect((await backWord(page)) === 'Settings', `the budget leads back to ${await backWord(page)} after adding one`);
    expect(await listed('from '), 'no later budget in the list');
    expect(/€500 a week|€500 every/.test(await page.run(`top_().innerText`)), 'the later budget is not listed');
    expect(same(await periods(page)), 'a budget that begins later changed a period');
    await snap(page, 'budgets-later');

    // an earlier one covers the weeks since its day and no others
    const first = await newBudget(-21, '400');
    await add();
    expect(await listed('until '), 'no earlier budget in the list');
    const found = await periods(page);
    expect(found[0].budget === 40000, `this week has ${found[0].budget}, not 40000`);
    expect(before(found, first), 'a week before the new budget changed');
    await snap(page, 'budgets-earlier');

    // changing it changes its weeks: it is today's budget now, so it is the page itself
    expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === '400', 'another budget is open');
    await type(page, 'input[name=amount]', '420');
    // Today's budget, so the bar asks from when.
    await whenever(page, 'all');
    await page.until(`/Changes \\d+ weeks?/.test(top_().innerText)`, 'what the change would do');
    // another length changes the days periods begin on, and the count still says what the periods are
    await often(page, 'month');
    await page.until(`/A month|1st|Starts on the/.test(top_().innerText)`, 'the words about the new length');
    await cell(page, Number(first.slice(8)));
    await noted(page);
    expect(/Changes \d+ weeks?/.test(await note(page)), `a month budget counts ${await note(page)}`);
    await often(page, 'week');
    await noted(page);
    await snap(page, 'budget-change');
    await save(page);
    await saved(page);
    await current(page);
    expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === '420', 'the changed amount is not shown');
    const changed = await periods(page);
    expect(changed[0].budget === 42000 && before(changed, first), 'changing it changed more or less than its weeks');

    // removing it lets the one before carry on
    await tap(page, 'button', 'Remove this budget');
    await tap(page, 'button', 'Remove budget', 'document');
    await saved(page);
    await current(page);
    expect(!/€420/.test(await page.run(`top_().innerText`)), 'it is still listed');
    const removed = await periods(page);
    expect(before(removed, first), 'removing it changed a week it did not cover');
    expect(removed[0].budget === base[0].budget, `this week has ${removed[0].budget} after the removal, not ${base[0].budget}`);
    await fits(page);
    await finished(page, ['status of 404']);
  });

  // ---- a budget from the beginning names the day its periods start on

  await withState('usual', '', async (dev) => {
    await check('the day a budget starts on is not carried from a week to a month or back', async () => {
      const page = await open(dev.address, phone);
      for (const [every, savedAs, other, start] of [
        ['week', 'Starts on Sunday', 'month', 'Starts on the 1st'],
        ['month', 'Starts on the 7th', 'week', 'Starts on Monday'],
      ]) {
        const budget = { first: '', matched: false, pick: '', amount: 40000, every, day: 7 };
        const [status] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
        expect(status === 204, `saving the budget answered ${status}`);
        await page.open(`${dev.site}/`);
        await page.run(PAGE_HELPERS);
        await inSettings(page);
        await current(page);
        expect((await startsOn(page)) === savedAs, `a budget that starts on ${savedAs} shows ${await startsOn(page)}`);
        await often(page, other);
        expect((await startsOn(page)) === start, `from ${savedAs}, another length ${await startsOn(page)}, not ${start}`);
        await often(page, every);
        expect((await startsOn(page)) === savedAs, `back at the saved length ${await startsOn(page)}, not ${savedAs}`);
      }
      await finished(page);
    });
  });

  // ---- an installation from before the list of budgets keeps its finished days as single days

  await withState('updated', '', async (dev) => {
    const toDays = async (page) => {
      await inSettings(page);
      await current(page);
    };
    const open_ = async (page) => {
      await tap(page, 'button.row', 'No budget');
      await page.until(`!top_().querySelector('.sw-plus') && !!top_().querySelector('#matched')`, 'the screen of those days');
    };
    const saved_ = async (page) => {
      await save(page);
      await saved(page, 'Budget');
    };
    await check('days kept without a budget claim no amount, and turn into weeks once the transfer is saved', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const days = (await periods(page)).filter((one) => one.first === one.last);
      expect(days.length > 50 && days.every((one) => one.budget === null), `${days.length} single days, with budgets`);
      await toDays(page);
      const row = await page.run(`byText_('.row', 'No budget', top_()).innerText`);
      expect(/until/.test(row) && !/€|every day/.test(row), `the row for the days reads: ${row}`);
      await open_(page);
      expect(await matched(page), 'matching is not on for the days');
      expect(await barUp(page), 'the weekly transfer cannot be saved over the days');
      await page.until(`/Changes \\d+ (days|weeks)/.test(top_().innerText)`, 'what the change would do');
      await saved_(page);
      const after = await periods(page);
      // The week of the transfer is cut where the budget after it begins, so one day can be left.
      expect(after.filter((one) => one.first === one.last).length <= 1, 'single days are left');
    });
  });

  await withState('updated', '', async (dev) => {
    await check('the days kept without a budget, set by hand, start from weeks', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await inSettings(page);
      await current(page);
      await tap(page, 'button.row', 'No budget');
      await page.until(`!top_().querySelector('.sw-plus') && !!top_().querySelector('#matched')`, 'the screen of those days');
      await page.run(`top_().querySelector('#matched').click()`);
      expect(await page.run(`top_().querySelector('input[name=every]:checked').value`) === 'week', 'it does not start on weeks');
      await type(page, 'input[name=amount]', '400');
      await noted(page);
      await save(page);
      await saved(page, 'Budget');
      const after = await periods(page);
      expect(after.filter((one) => one.first === one.last).length <= 1, 'single days are left');
      expect(after.at(-1).budget === 40000, `the first week has ${after.at(-1).budget}, not 40000`);
    });
  });

  await withState('updated', '', async (dev) => {
    const toNew = async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await inSettings(page);
      await current(page);
      await newBudgetPage(page);
      return page;
    };
    await check('the first day of a budget that cannot start from the beginning does not say it can', async () => {
      const page = await toNew();
      expect(!/The beginning/.test(await page.run(`top_().querySelector('button[name=first] .shown').textContent`)), 'the empty first day offers the beginning');
      await pickDay(page, 'button[name=first]', '2026-10-05');
      await page.run(`top_().querySelector('button[name=first]').click()`);
      expect(!(await page.run(`!!document.querySelector('.cal-clear')`)), 'the first day can be cleared');
    });
    await check('the preview does not say a budget without an amount ends', async () => {
      const page = await toNew();
      await pickDay(page, 'button[name=first]', '2026-10-05');
      await type(page, 'input[name=amount]', '200');
      await often(page, 'week');
      await page.until(`/Changes \\d+/.test(top_().innerText)`, 'what the change would do');
      const said = await page.run(`top_().innerText`);
      expect(!/No budget ends on/.test(said), `the preview says: ${said}`);
    });
  });

  // Puts an account into the budget or takes it out, with a yes to what is asked about it.
  const count = async (page, name, counts) => {
    const { accounts } = await asJson(page, '/api/accounts');
    const { id, counts: counted } = accounts.find((a) => a.name === name);
    const at = `/api/accounts/${encodeURIComponent(id)}`;
    const { people, viewers } = await asJson(page, at);
    const all = people.slice(1).map((one) => one.id);
    const [status, text] = await ask(page, 'PUT', `${at}/viewers`, { people: all, was: counted ? all : viewers || [], counted, counts, agreed: true });
    expect(status < 300, `${name} answered ${status} ${text}`);
  };
  const home = (page) => page.run(`document.querySelector('.week').innerText.replace(/\\s+/g, ' ')`);
  // Settings and the budget's page as they stand once the transfer the budget follows is lost.
  const loseTransfer = async (page) => {
    await count(page, 'Current account', true);
    await count(page, 'Main account', false);
    await reload(page);
    await page.until(`/No budget yet/.test(document.querySelector('.week').innerText)`, 'the home without a budget');
    await inSettings(page);
    const line = await page.run(`top_().querySelector('button.sw-grand').innerText.replace(/\\s+/g, ' ')`);
    expect(/^No budget yet/.test(line) && !/\d/.test(line), `Settings says ${quoted(line)}`);
    await current(page);
    const card = await page.run(`top_().querySelector('.deck-card').innerText.replace(/\\s+/g, ' ')`);
    expect(/No budget yet/.test(card) && !/€\s?\d/.test(card), `the budget's page says ${quoted(card)}`);
    expect(!(await barUp(page)), 'Save is offered with nothing changed');
  };
  // Presses an account's switch on the page and says yes to what is asked.
  const flip = async (page, name, on) => {
    const { id } = (await asJson(page, '/api/accounts')).accounts.find((a) => a.name === name);
    const input = `top_().querySelector('input[name=account][value=' + CSS.escape(${quoted(id)}) + ']')`;
    await page.run(`${input}.click()`);
    // One that everyone sees goes in with no question.
    if (!on) {
      await page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet button.btn')`, `the question about ${name}`);
      await page.run(`document.querySelector('#sheet button.btn').click()`);
    }
    await page.until(`document.getElementById('sheet').hidden && ${input}.checked === ${on}`, `${name} ${on ? 'in' : 'out'}`);
  };
  const goBack = (page) => page.run(`top_().querySelector('button.backto').click()`);

  await withState('several-accounts', '', async (dev) => {
    await check('settings a budget whose transfer is lost and found again on its page is followed as before', async () => {
      const page = await open(dev.address, phone);
      const before = await stored(page);
      await loseTransfer(page);
      await snap(page, 'budget-lost');
      expect(!(await page.run(`top_().querySelector('.sw-first').checkVisibility()`)), 'a budget that is not there starts at the beginning');
      await flip(page, 'Main account', true);
      await page.until(`!/No budget yet/.test(top_().innerText) && /€\\s?260/.test(top_().querySelector('.sw-followed').innerText)`, 'the followed budget');
      expect(await matched(page), 'the transfer is not followed');
      expect(!(await barUp(page)), 'Save is offered with nothing changed');
      await flip(page, 'Current account', false);
      await goBack(page);
      await page.until(`heading_() === 'Settings' && document.getElementById('sheet').hidden`, 'Settings, with nothing asked');
      expect(quoted(await stored(page)) === quoted(before), `stored ${quoted(await stored(page))}`);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('settings a budget can be set by hand once its transfer is lost', async () => {
      const page = await open(dev.address, phone);
      await loseTransfer(page);
      await followed(page);
      await type(page, 'input[name=amount]', '310');
      // What is typed stays while an account goes in.
      await flip(page, 'Main account', true);
      await page.until(`document.querySelector('.week') && !/No budget yet/.test(document.querySelector('.week').innerText)`, 'the home with its budget');
      expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === '310', 'the typed amount is gone');
      // Save would replace the followed budget, so the page says it is back.
      await page.until(`/Following €\\s?260 every \\w+ again/.test(top_().querySelector('.deck-card').innerText)`, 'that the transfer is followed again');
      expect(!/No budget yet/.test(await screenText(page)), 'the page still says there is no budget');
      await goBack(page);
      await page.until(`(document.getElementById('sheet-title')?.textContent || '') === 'Discard your changes?'`, 'the question');
      await page.run(`byText_('#sheet button', 'Discard', document).click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings');
      await count(page, 'Main account', false);
      await openCurrent(page);
      await followed(page);
      await type(page, 'input[name=amount]', '310');
      await noted(page);
      await save(page);
      await saved(page);
      expect((await thisPeriod(page)).budget === 31000, `this week has ${(await thisPeriod(page)).budget}`);
      await reload(page);
      expect(!/No budget yet/.test(await home(page)), `the home says ${quoted(await home(page))}`);
    });
  });

  // Wednesday 10 February, and the transfer comes on Fridays.
  await withState('several-accounts', '', async (dev) => {
    await check('settings a followed budget begun this week reads as none once its transfer is lost', async () => {
      const page = await open(dev.address, phone);
      const [status, text] = await ask(page, 'POST', '/api/budgets', { first: '2027-02-05', matched: true, pick: '', amount: 0, every: 'week', day: 5 });
      expect(status === 204, `saving the budget answered ${status} ${text}`);
      await loseTransfer(page);
    });
  });
}
