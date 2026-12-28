// Budgets, when tracking starts and the banks, as Settings has them.
import { canExpire, expire, later, toldThenSignsIn } from './expired.mjs';

export default async function settings({
  withState, check, open, finished, phone, expect, tap, type, inSettings, ask, asJson, periods, snap, fits, quoted,
  failRequests, toastText, reload, pickDay, dayFrom, inProfile, pause, pressKey,
}) {
  const question = (page) => page.run(`document.getElementById('sheet-title')?.textContent || ''`);
  const sheetText = (page) => page.run(`document.querySelector('#sheet .ask')?.textContent || ''`);
  const screenText = (page) => page.run(`top_().innerText.replace(/\\s+/g, ' ')`);
  const save = (page) => page.run(`top_().querySelector('button.save').click()`);
  // A press before the note is up only brings it, so a person reads it first.
  const noted = (page) => page.until(`!!top_().querySelector('.note:not([hidden])')`, 'what the change would do');

  // Set by hand from the beginning, so that every past week has the same amount.
  async function byHand(page) {
    const budget = { first: '', matched: false, pick: '', amount: 40000, every: 'week', day: 7 };
    const [status, text] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  }
  async function openBudgets(page) {
    await reload(page);
    await inSettings(page);
    await page.run(`top_().querySelector('button.row').click()`);
    await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
  }
  async function openCurrent(page) {
    await page.run(`top_().querySelector('button.row.current').click()`);
    await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
  }

  await withState('usual', '', async (dev) => {
    await check('settings changing today’s budget asks before it changes past weeks', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      expect((await question(page)) === 'Change earlier weeks too?', `it asks ${await question(page)}`);
      const answers = await page.run(`[...document.querySelectorAll('#sheet button.btn')].map((b) => b.textContent)`);
      expect(answers[0] === 'From this week' && /^All \d+ weeks too$/.test(answers[1]), `the answers are ${answers}`);
      await snap(page, 'budget-ask');
      await tap(page, 'button', 'From this week', 'document');
      await page.until(`heading_() === 'Budgets'`, 'the list again');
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
  const saved = (page) => page.until(`heading_() === 'Budgets'`, 'the list again');
  const answers = async (page) => {
    await page.until(`!document.getElementById('sheet').hidden`, 'the question');
    return page.run(`[...document.querySelectorAll('#sheet button.btn')].map((b) => b.textContent)`);
  };

  await withState('usual', '', async (dev) => {
    await check('settings a budget from now on starts on the day picked, which its button names', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      // Two days after today's weekday, so that the day is still to come in this week or the next.
      const day = (weekday(await dayFrom(page, 0)) + 1) % 7 + 1;
      await type(page, 'select[name=day]', day);
      await save(page);
      const [yes] = await answers(page);
      expect(/^From \w{3},? \d+ \w+$/.test(yes), `the button reads ${yes}`);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const added = (await stored(page)).find((entry) => entry.first);
      expect(added?.day === day && weekday(added.first) === day, `stored ${quoted(added)}, not day ${day}`);
      expect((await periods(page)).at(-1).first === before.at(-1).first, 'the earliest week moved');
      await finished(page, ['status of 404']);
    });
  });

  // A day well inside a week, so that tracking can begin between its first day and today.
  await withState('usual', '', async (dev) => {
    await check('settings tracking says nothing of hiding until another day is picked', async () => {
      const page = await open(dev.address, phone);
      const from = await dayFrom(page, -3);
      const [status, text] = await ask(page, 'PUT', '/api/tracking', { from });
      expect(status === 204, `tracking answered ${status} ${text}`);
      await reload(page);
      await inSettings(page);
      await page.until(`!!byText_('button.row', 'Older weeks are hidden', top_())`, 'what the row says');
      await tap(page, 'button.row', 'Tracking from');
      await page.until(`heading_() === 'Tracking from'`, 'the tracking screen');
      await pause(500);
      expect(await page.run(`top_().querySelector('.note').hidden`), 'it speaks of the day that is saved');
      await pickDay(page, 'button[name=from]', await dayFrom(page, -1));
      await noted(page);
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
      await openBudgets(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      // Pressed at once, it shows what it would change before anything is saved.
      await save(page);
      await noted(page);
      expect((await stored(page)).length === 1, 'saved before the note was up');
      await save(page);
      // No earlier week can be seen, so nothing is asked.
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
      await openBudgets(page);
      await openCurrent(page);
      const before = await periods(page);
      const today = await dayFrom(page, 0);
      await pickDay(page, 'button[name=first]', today);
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

  const put = async (page, first, amount, day = 1) => {
    const budget = { first, matched: false, pick: '', amount, every: 'week', day };
    const [status, text] = await ask(page, first ? 'POST' : 'PUT', first ? '/api/budgets' : '/api/budgets/beginning', budget);
    expect(status === 204, `saving the budget answered ${status} ${text}`);
  };

  // The day is a Wednesday.
  await withState('usual', '', async (dev) => {
    await check('settings a start moved by one week changes that week', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-10-05', 40000);
      await openBudgets(page);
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
        await openBudgets(page);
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
        await openBudgets(page);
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
      await openBudgets(page);
      await page.run(`top_().querySelector('button.row.current').click()`);
      await page.until(`!!top_().querySelector('#matched')`, 'the matched budget');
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
      await openBudgets(page);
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
      await openBudgets(page);
      const before = await stored(page);
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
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
      await saved(page);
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
        await openBudgets(page);
        const before = await stored(page);
        await tap(page, 'button', 'Add a budget');
        await page.until(`heading_() === 'New budget'`, 'the new budget');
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
        await saved(page);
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
      await openBudgets(page);
      await tap(page, 'button.row', '€500 a week');
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the later budget');
      await page.run(`(() => {
        const amount = top_().querySelector('input[name=amount]');
        amount.value = '600';
        amount.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('button.save').click();
      })()`);
      await saved(page);
      expect((await stored(page)).some((entry) => entry.amount === 60000), `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings leaving is possible while a budget saves, and the question goes when it has', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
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
      await saved(page);
      await page.until(`document.getElementById('sheet').hidden`, 'the question gone');
      await finished(page, ['status of 404']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings the question about leaving goes before a failed save says so', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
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

  await withState('usual', '', async (dev) => {
    await check('settings a message stands clear of Add a person, and comes at the foot on a person’s page', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      // Where the message stands once it has come, against the button and the window.
      const stands = async () => {
        await page.run(`kit.toast('Not saved.')`);
        await pause(800);
        return page.run(`(() => {
          const toast = document.getElementById('toast').getBoundingClientRect();
          const add = top_().querySelector('.row.add')?.getBoundingClientRect();
          return { top: toast.top, bottom: toast.bottom, half: innerHeight / 2, covers: !!add && add.top < toast.bottom && add.bottom > toast.top };
        })()`);
      };
      await page.until(`!!top_().querySelector('.row.add')`, 'Settings');
      const settings = await stands();
      expect(!settings.covers && settings.bottom < settings.half, `on Settings it stands at ${quoted(settings)}`);
      await page.run(`top_().querySelector('button[data-go^="person/"]').click()`);
      await page.until(`heading_() !== 'Settings'`, 'a person');
      await page.settled();
      const person = await stands();
      expect(person.top > person.half, `on a person’s page it stands at ${quoted(person)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a bank’s page heads its accounts and says which only you see', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      await tap(page, 'button.row', banks[0].name);
      await page.until(`heading_() === ${quoted(banks[0].name)} && !!top_().querySelector('input[name=account]:checked')`, 'the bank');
      expect((await screenText(page)).includes('Shared by everyone'), 'the list has no heading');
      const hint = (on) => page.run(`top_().querySelector('input[name=account]${on ? ':checked' : ''}').closest('label').querySelector('.hint').textContent`);
      expect(!(await hint(true)).includes('Only you'), `a ticked account says ${await hint(true)}`);
      await page.run(`window.first_ = top_().querySelector('input[name=account]:checked'), first_.click()`);
      const said = () => page.run(`first_.closest('label').querySelector('.hint').textContent`);
      await page.until(`/Only you/.test(first_.closest('label').querySelector('.hint').textContent)`, 'an unticked account saying so');
      await page.run(`first_.click()`);
      expect(!(await said()).includes('Only you'), `ticked again it says ${await said()}`);
      expect(/Until \d+ \w+/.test(await screenText(page)), 'access has no end date');
      await snap(page, 'bank-page');
      await finished(page);
    });
  });

  // Wednesday 14 October. A budget with none before it, and another after it.
  async function movedFirst(name, next, row, to, after) {
    await withState('usual', '', async (dev) => {
      await check(name, async () => {
        const page = await open(dev.address, phone);
        await put(page, '', 40000);
        await put(page, next, 50000);
        await openBudgets(page);
        await tap(page, 'button.row', row);
        await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
        await pickDay(page, 'button[name=first]', to);
        await save(page);
        await after(page);
        await finished(page, ['status of 404']);
      });
    }, '2026-10-14');
  }
  const keepsPast = async (page) => {
    const week = async () => (await periods(page)).find((one) => one.first === '2026-09-21')?.budget;
    expect((await answers(page))[0] === 'Keep it for earlier weeks', `the answers are ${await answers(page)}`);
    await tap(page, 'button.main', 'Keep it for earlier weeks', 'document');
    await saved(page);
    expect((await week()) === 40000, `the week of 21 September has ${await week()}`);
    expect((await stored(page)).length === 2, `stored ${quoted(await stored(page))}`);
  };
  await movedFirst('settings a later start on the first budget asks while one is still to come', '2026-11-02', '€400 a week', '2026-09-28', keepsPast);
  await movedFirst('settings a later start on the first budget asks when it has ended', '2026-10-05', '€400 a week', '2026-09-28', keepsPast);
  // Moved past the next budget's start, the first one leaves every week before that start with none.
  const past = async (page) => (await periods(page)).find((one) => one.first === '2026-09-21')?.budget;
  for (const [next, day] of [['2026-11-02', '2 Nov'], ['2026-10-05', '5 Oct']]) {
    await movedFirst(`settings a start moved past a next budget of ${day} clears nothing without a yes`, next, '€400 a week', '2026-11-09', async (page) => {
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
      await saved(page);
      expect((await past(page)) === null, `the week of 21 September has ${await past(page)}`);
    });
  }

  await withState('usual', '', async (dev) => {
    await check('settings a later start on a budget with one before it asks nothing', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-07', 40000);
      await put(page, '2026-10-26', 50000);
      await openBudgets(page);
      await tap(page, 'button.row', '€400 a week');
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
      await pickDay(page, 'button[name=first]', '2026-09-14');
      await noted(page);
      await save(page);
      await saved(page);
      expect((await stored(page)).length === 3, `stored ${quoted(await stored(page))}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  // The usual budget is matched to a transfer. Its new start is a day before, on or after one, or today.
  const openMatched = async (page) => {
    await openBudgets(page);
    await page.run(`top_().querySelector('button.row.current').click()`);
    await page.until(`!!top_().querySelector('#matched')`, 'the matched budget');
  };
  const usualTransfer = async (page) => (await asJson(page, '/api/settings')).budget.transfers.find((one) => one.inUse || one.choice);
  await withState('usual', '', async (dev) => {
    await check('settings pressing a matched amount opens the fields set by hand, and only Save ends the matching', async () => {
      const page = await open(dev.address, phone);
      await openMatched(page);
      const { amount } = await usualTransfer(page);
      const label = await page.run(`top_().querySelector('.found button').getAttribute('aria-label')`);
      expect(/hand/.test(label) && label.includes(await page.run(`kit.wholeCash(${amount}, { code: 'EUR', decimals: 2 })`)), `the button is called ${label}`);
      await page.run(`top_().querySelector('.found button').click()`);
      expect((await page.run(`top_().querySelector('input[name=amount]').value`)) === String(amount / 100), 'the field does not hold the amount');
      expect(await page.run(`!top_().querySelector('#matched').checked && !!top_().querySelector('button.save')`), 'there is no form to save');
      expect((await asJson(page, '/api/settings')).budget.matched, 'the matching was ended before Save');
      await page.run(`top_().querySelector('.backto').click()`);
      await page.until(`(document.getElementById('sheet-title')?.textContent || '') === 'Discard your changes?'`, 'the question');
      await tap(page, 'button.btn', 'Discard changes', 'document');
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      expect((await asJson(page, '/api/settings')).budget.matched, 'leaving ended the matching');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings pressing a matched amount fills the fields with what the pressed transfer says', async () => {
      const page = await open(dev.address, phone);
      await openMatched(page);
      const transfers = (await asJson(page, '/api/settings')).budget.transfers;
      const monthly = transfers.find((one) => one.every === 'month');
      const fields = () => page.run(`[top_().querySelector('input[name=amount]').value, top_().querySelector('input[name=every]:checked').value, top_().querySelector('select[name=day]').value].join(' ')`);
      const press = () => page.run(`top_().querySelector('.found button').click()`);
      await page.run(`top_().querySelector('input[name=pick][value="' + ${quoted(monthly.id)} + '"]').click()`);
      await press();
      const wanted = `${(monthly.amount / 100).toLocaleString('en-IE')} month ${monthly.day}`;
      expect((await fields()) === wanted, `after picking it the fields are ${await fields()}, not ${wanted}`);
      // Typed over, then matched again and pressed once more: the amount pressed wins.
      await page.run(`(() => {
        const input = top_().querySelector('input[name=amount]');
        input.value = '125';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('#matched').click();
      })()`);
      await press();
      expect((await fields()) === wanted, `pressed again the fields are ${await fields()}`);
      await finished(page);
    });
  });

  // A budget set by hand, its weeks three days off the transfer's, is switched to matching from a later day.
  const toMatched = async (page, day) => {
    await put(page, '', 40000, (day + 2) % 7 + 1);
    await openBudgets(page);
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

  await withState('usual', '', async (dev) => {
    await check('settings a bank’s page says nothing of who sees an account until that is known', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const { banks } = await asJson(page, '/api/settings');
      // The accounts are never read.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/api/accounts') && (options?.method || 'GET') === 'GET' ? Promise.reject(new TypeError('gone')) : send(url, options));
      })()`);
      await tap(page, 'button.row', banks[0].name);
      await page.until(`!!top_().querySelector('input[name=account]:checked')`, 'the bank');
      await page.run(`top_().querySelector('input[name=account]:checked').click()`);
      expect(!/Only you/.test(await screenText(page)), `the page reads ${await screenText(page)}`);
      await finished(page);
    });
  });

  // Every answer about a change takes a second and a half, and the press comes while the note's is on its way.
  await withState('usual', '', async (dev) => {
    await check('settings Save pressed while the note is on its way shows it, and a second press saves', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 30000);
      await put(page, '2026-09-28', 40000);
      await openBudgets(page);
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
      await openBudgets(page);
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
      await openBudgets(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await pickDay(page, 'button[name=first]', '2026-10-04');
      await noted(page);
      const said = await page.run(`top_().querySelector('.note').textContent`);
      expect(!/Changes/.test(said) && /runs until/.test(said), `it says ${quoted(said)}`);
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
      await openMatched(page);
      await pickDay(page, 'button[name=first]', to);
      await noted(page);
      const said = await page.run(`top_().querySelector('.note').textContent`);
      expect(!/short period/.test(said) && /runs until/.test(said), `it says ${quoted(said)}`);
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
      await openBudgets(page);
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
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      await page.run(`(() => {
        let asked = 0;
        const send = window.fetch;
        window.fetch = (url, options) => (String(url).endsWith('/preview') && !asked++ ? new Promise(() => {}) : send(url, options));
        const later = window.setTimeout;
        window.setTimeout = (run, ms, ...rest) => later(run, ms === 8000 ? 1500 : ms, ...rest);
        const amount = top_().querySelector('input[name=amount]');
        amount.value = '300';
        amount.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('button.save').click();
      })()`);
      expect((await answers(page))[0] === 'From this week', `the answers are ${await answers(page)}`);
      const said = await page.run(`top_().querySelector('.note').textContent`);
      expect(/^Changes/.test(said), `it says ${quoted(said)}`);
      await finished(page, ['status of 404']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings a budget from now on does not begin after the one planned next', async () => {
      const page = await open(dev.address, phone);
      await put(page, '', 40000);
      await put(page, '2026-10-26', 50000);
      await openBudgets(page);
      await openCurrent(page);
      const before = await stored(page);
      await page.run(`top_().querySelector('input[name=every][value=month]').click()`);
      await type(page, 'input[name=amount]', '1600');
      await save(page);
      await page.until(`!!top_().querySelector('.wrong') || !document.getElementById('sheet').hidden`, 'an answer');
      const said = await page.run(`top_().querySelector('.wrong')?.textContent || ''`);
      expect(/^The next budget begins first, on Mon,? 26 Oct\.$/.test(said), `it says ${quoted(said)}`);
      expect(quoted(await stored(page)) === quoted(before), 'something was saved');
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
      await openBudgets(page);
      await openCurrent(page);
      await page.run(`top_().querySelector('#matched').click()`);
      await save(page);
      const [yes] = await answers(page);
      expect(/^From \w{3},? \d+ \w+$/.test(yes), `the button reads ${yes}`);
      await tap(page, 'button.main', yes, 'document');
      await saved(page);
      const matched = (await periods(page)).filter((one) => one.budget === transfer.amount);
      expect(matched.every((one) => weekday(one.first) === transfer.day), `weeks with the transfer’s amount: ${quoted(matched)}`);
      await finished(page, ['status of 404', 'status of 409']);
    });
  }, '2026-10-14');

  await withState('usual', '', async (dev) => {
    await check('settings the whole budget changes when every week is chosen', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      await openBudgets(page);
      await openCurrent(page);
      await type(page, 'input[name=amount]', '300');
      await save(page);
      await tap(page, 'button.keep', 'weeks too', 'document');
      await page.until(`heading_() === 'Budgets'`, 'the list again');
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
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      await page.run(`top_().querySelector('button.row.current').click()`);
      await page.until(`!!top_().querySelector('#matched')`, 'the budget');
      await page.run(`top_().querySelector('#matched').checked || top_().querySelector('#matched').click()`);
      await page.until(`!!top_().querySelector('.found')`, 'the transfer');
      const said = await screenText(page);
      expect(!/false|null|undefined/.test(said), `it reads: ${said}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings an amount that cannot be used says why beside its field', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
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

    await check('settings a budget and a start that cannot be checked say so', async () => {
      const page = await open(dev.address, phone);
      await openBudgets(page);
      await failRequests(page, 'POST', '/preview');
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget');
      await type(page, 'input[name=amount]', '300');
      await page.until(`/Couldn’t check what this changes/.test(top_().innerText)`, 'the budget’s words');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings budgets show in the person’s own currency, the bank’s small beside it', async () => {
      const page = await open(dev.address, phone);
      await byHand(page);
      const { people } = await asJson(page, '/api/settings');
      const [status] = await ask(page, 'PATCH', `/api/people/${people[0].id}`, { currency: 'KZT' });
      expect(status === 204, `choosing tenge answered ${status}`);
      await openBudgets(page);
      const row = await page.run(`top_().querySelector('button.row.current b').innerText.replace(/\\s+/g, ' ')`);
      expect(/^₸[\d,]+ a week ?€400$/.test(row), `the row reads ${row}`);
      await openCurrent(page);
      const label = () => page.run(`top_().querySelector('.field label b small').textContent`);
      expect(/^₸[\d,]+$/.test(await label()), `beside the label: ${await label()}`);
      await type(page, 'input[name=amount]', '');
      expect((await label()) === '', `with nothing typed: ${await label()}`);
      await fits(page);
      await snap(page, 'budget-tenge');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings disconnecting says that notes, receipts and categories go', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button[data-go^="bank/"]', '');
      await page.until(`!!top_().querySelector('button.leave')`, 'the bank');
      await page.run(`top_().querySelector('button.leave').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the question');
      const said = await sheetText(page);
      expect(
        said ===
          'Its purchases are deleted, with their notes, receipts and categories, yours included. The budget stops until another account counts. Example Bank may not give older entries again.',
        said,
      );
      await finished(page);
    });

    await check('settings a bank search that misses says so and keeps the chosen bank', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await tap(page, 'button.row', 'Connect another bank');
      await page.until(`!!top_().querySelector('.way input')`, 'the banks');
      const seen = () => page.run(`[...top_().querySelectorAll('.way')].filter((r) => !r.hidden).map((r) => r.querySelector('b').textContent)`);
      const miss = () => page.run(`!!byText_('p', 'No bank by that name', top_())`);
      expect((await page.run(`top_().querySelector('.search').closest('.field')?.querySelector('b').textContent`)) === 'Bank', 'the search has no label');
      await type(page, 'input.search', 'zzz');
      expect((await seen()).length === 0 && (await miss()), `a miss shows ${await seen()}`);
      await type(page, 'input.search', '');
      expect(!(await miss()), 'the miss stays');
      const [first] = await seen();
      await page.run(`top_().querySelector('.way input').click()`);
      await type(page, 'input.search', 'zzz');
      expect((await seen()).join() === first && (await miss()), `the chosen bank is not in sight: ${await seen()}`);
      await finished(page);
    });

    await check('settings returning from a bank says what is true', async () => {
      for (const [result, words] of [
        ['done', 'Connected'],
        ['no-account', 'The bank shared no account. Try again and include one.'],
      ]) {
        const page = await open(`${dev.site}/?connect=${result}`, phone);
        await page.until(`document.getElementById('toast').textContent !== ''`, 'the message');
        expect((await toastText(page)) === words, `${result} says ${await toastText(page)}`);
        await finished(page);
      }
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a new bank with nothing to tick is not asked to be ticked', async () => {
      // The bank connected last is given only an account in another currency.
      const page = await open(`${dev.site}/?connect=added`, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const send = window.fetch;
            window.fetch = async (...args) => {
              const answer = await send(...args);
              if (!String(args[0]).endsWith('/api/settings')) return answer;
              const body = await answer.json();
              body.banks.push({ ...body.banks[0], id: 99, accounts: [
                { id: 'x', name: 'Dollars', currency: 'USD', state: 'open', counts: false, kind: 'current' },
              ] });
              return new Response(JSON.stringify(body), answer);
            };
          })()`,
        }),
      );
      await page.until(`document.getElementById('toast').textContent !== ''`, 'the message');
      expect((await toastText(page)) === 'Connected. It has no account that can count.', await toastText(page));
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a choice about a person after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const who = (await asJson(page, '/api/settings')).people.find((one) => !one.admin);
      await page.run(`budget.push('person', ${who.id})`);
      await page.until(`!!top_().querySelector('input[name=lookBack]')`, 'the person');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('input[name=lookBack]:not(:checked)').click()`);
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });

    await check('settings a choice in the profile after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('input[value=KZT]')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await tap(page, 'label', 'KZT');
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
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
      await openBudgets(page);
      const rows = await page.run(`[...top_().querySelectorAll('button.row b')].map((b) => b.textContent)`);
      const [, byHandRow, matchedRow] = rows;
      expect(/^~₸[\d,]+ a week€450$/.test(byHandRow), `the row set by hand reads ${byHandRow}`);
      expect(/^~₸[\d,]+ \w.*€[\d,.]+$/.test(matchedRow), `the matched row reads ${matchedRow}`);
      const told = byHandRow.split(' ')[0];

      await page.run(`top_().querySelectorAll('button.row')[1].click()`);
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
      const label = await page.run(`top_().querySelector('.field label b small').textContent`);
      expect(label === told, `beside the label: ${label}, and in the list ${told}`);
      await fits(page);
      await snap(page, 'budget-earlier');

      await openBudgets(page);
      await page.run(`top_().querySelectorAll('button.row')[2].click()`);
      await page.until(`!!top_().querySelector('.found b')`, 'the matched budget');
      const found = await page.run(`top_().querySelector('.found b').textContent`);
      expect(found === matchedRow.replace(/ (a \w+|every .+?)(?=€)/, ''), `the sheet says ${found}, the list ${matchedRow}`);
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
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      await page.run(`byText_('button.row b', '€450 a week', top_()).closest('button').click()`);
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the budget');
      const label = () => page.run(`top_().querySelector('.field label b small').textContent`);
      expect((await label()) === '', `beside the label: ${await label()}`);
      await type(page, 'input[name=amount]', '460');
      expect((await label()) === '', `beside the label, typed: ${await label()}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a name that could not be saved is still there on coming back', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.row.edit button')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('.row.edit button').click()`);
      await type(page, 'input.titleedit', 'Robin');
      await page.run(`top_().querySelector('input.titleedit').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`);
      await page.until(`!!top_().querySelector('input.titleedit[data-unsaved]')`, 'the name kept in its field');
      const loads = page.loads;
      // The message has been read and has faded.
      await page.run(`document.getElementById('toast').classList.remove('on')`);
      await later(page);
      await expire(page, 'all');
      await page.run('void budget.reread()');
      await pause(1000);
      // Over a name in its field the browser asks before it loads the page, where one that asks nothing just does.
      const asked = await page.send('Page.handleJavaScriptDialog', { accept: false }).then(() => true, () => false);
      expect(!asked && page.loads === loads, 'coming back loaded the page over the typed name');
      expect((await page.run(`top_().querySelector('input.titleedit')?.value`)) === 'Robin', 'the typed name is gone');
      await finished(page, ['403']);
    });
  });
}
