// The goals page, the sheets opened from it and the way in. The made-up household's day is pinned to a Wednesday,
// so that figures and dates are the same on every run and saving starts on Monday 28 December 2026.
import pictures from './goals-pictures.mjs';

const DAY = '2026-12-23';

// Stands in front of fetch: notes what is written, and treats the requests a check names its own way. `lost` sends a
// request and loses its answer, `fail` never sends it, `expired` answers as a sign-in that has run out does, `hold` keeps
// it from being sent until it is released, `late` sends it and holds its answer so, and a function changes what the server
// answered.
const STUBS = `
  window.sent_ = [];
  window.held_ = [];
  window.stubs_ = [];
  window.out_ = 0;
  const fetch_ = window.fetch;
  window.fetch = (...of) => {
    out_++;
    return stubbed(...of).finally(() => out_--);
  };
  const stubbed = async (url, options = {}) => {
    const method = options.method || 'GET';
    const path = String(url);
    if (method !== 'GET') sent_.push([method, path, options.body ? JSON.parse(options.body) : null]);
    const at = stubs_.findIndex((s) => s.method === method && path.endsWith(s.end));
    if (at < 0) return fetch_(url, options);
    const { how, keep } = stubs_[at];
    if (!keep) stubs_.splice(at, 1);
    if (typeof how === 'function') {
      const answer = await fetch_(url, options);
      const body = await answer.json();
      how(body);
      return new Response(JSON.stringify(body), answer);
    }
    if (how === 'hold') return new Promise((go, stop) => held_.push({ go: () => go(fetch_(url, options)), stop: () => stop(new TypeError('network')) }));
    if (how === 'late') {
      const answer = await fetch_(url, options);
      return new Promise((go) => held_.push({ go: () => go(answer) }));
    }
    if (how === 'expired') return new Response('', { status: 403 });
    if (how === 'lost') await (await fetch_(url, options)).text();
    throw new TypeError('network');
  };
  window.drawn_ = -Infinity;
  new MutationObserver((all) => {
    if (all.some(({ target }) => target.matches('.gl-panel'))) drawn_ = performance.now();
  }).observe(document.getElementById('app'), { childList: true, subtree: true });
`;

export default async function goals(helpers) {
  const { withState, check, open, finished, reload, phone, computer, fits, expect, pause, quoted, ask, pressKey, holdKey, clickAt, focused, pickDay } = helpers;
  const { dismissal, dismissals, startsAtOnce } = helpers;

  const household = (state, checks) => withState(state, '', checks, DAY);

  // ---- the server, as another device would see and change it

  async function server(dev, path = '/api/goals') {
    const answer = await fetch(dev.site + path);
    expect(answer.ok, `${path} answered ${answer.status}`);
    return answer.json();
  }
  const named = async (dev, name) => (await server(dev)).goals.find((g) => g.name === name);
  const week = async (dev) => (await server(dev, '/api/period?ago=0'));
  async function elsewhere(page, method, path, body) {
    const [status, said] = await ask(page, method, path, body);
    expect(status < 300, `${method} ${path} answered ${status}: ${said}`);
  }
  // The weekly budget from next week on, as the admin would set it.
  const budgetOf = (page, amount) => elsewhere(page, 'POST', '/api/budgets', { first: '2026-12-28', amount, every: 'week', day: 1 });
  const addGoal = (page, name, price, saving = 0, target = '') =>
    elsewhere(page, 'POST', '/api/goals', { name, price, target, category: 0, note: '', owners: [1], saving, first: 0, token: crypto.randomUUID() });
  const putElsewhere = (page, goal, amount) =>
    elsewhere(page, 'POST', `/api/goals/${goal.id}/moves`, { kind: 'put-in', amount, token: crypto.randomUUID() });
  // The person turns to the budget's own currency while a sheet drawn in another is up.
  const toEuros = (page) => elsewhere(page, 'PATCH', '/api/people/1', { currency: '' });
  const toastSays = (words) => `document.getElementById('toast').textContent.startsWith(${quoted(words)})`;
  const notSavedToast = toastSays('Not saved');
  const hush = (page) => page.run(`document.getElementById('toast').textContent = ''`);
  // Every toast from now on, in said_, as a later one takes the place of the one before.
  const noteToasts = (page) =>
    page.run(`(() => {
      window.said_ = [];
      const box = document.getElementById('toast');
      new MutationObserver(() => box.textContent && said_.push(box.textContent)).observe(box, { childList: true });
    })()`);

  // ---- getting about

  // Nothing is on its way: no movement that ends is still running.
  const still = (page) =>
    page.until(
      `document.getAnimations().every((a) => a.playState !== 'running' || a.effect.getComputedTiming().endTime === Infinity)`,
      'the movement to end',
    );
  const home = (page) => page.until(`!!document.querySelector('.week:not(.blank, .wait) .lookup')`, 'the main page');
  async function drawn(page) {
    await page.until(`!!document.querySelector('.gl-panel:not([aria-busy]) > *') && /^(translate3d\\(0px|$)/.test(top_().style.transform)`, 'the goals page');
    await still(page);
  }
  // Where movement is not what a check is about, less of it is asked for, so that nothing is waited for. moving
  // keeps it, for the checks of what happens while things move.
  async function mainPage(dev, size = phone, { dark = false, moving = false } = {}) {
    const page = await open(dev.address, size, dark);
    page.touch = size.width < 600;
    if (!moving) await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
    await home(page);
    await page.run(STUBS);
    return page;
  }
  async function toGoals(page) {
    await page.run(`budget.push('goals')`);
    await drawn(page);
  }
  async function goalsPage(dev, size, how) {
    const page = await mainPage(dev, size, how);
    await toGoals(page);
    return page;
  }

  // ---- what a person does

  // The middle of the last shown match of a selector with the words in it, once a press there would reach it, so that
  // nothing lies over it.
  async function aim(page, selector, words = '') {
    await still(page);
    const at = `(() => {
      const found = byText_(${quoted(selector)}, ${quoted(words)});
      if (!found || found.disabled) return null;
      // A person sees where the list has come to stand before pressing on it.
      if (found.closest('.gl-panel') && performance.now() - window.drawn_ < 340) return null;
      const reached = () => {
        const r = found.getBoundingClientRect();
        const [x, y] = [r.left + r.width / 2, r.top + r.height / 2];
        return found.contains(document.elementFromPoint(x, y)) ? { x, y } : null;
      };
      // Only what a finger can scroll is scrolled, and only to reach what is out of reach.
      if (!reached()) {
        let box = found.parentElement;
        while (box && !(box.scrollHeight > box.clientHeight && /auto|scroll/.test(getComputedStyle(box).overflowY))) box = box.parentElement;
        if (box) {
          const [to, from] = [box.getBoundingClientRect(), found.getBoundingClientRect()];
          box.scrollTop += from.top + from.height / 2 - (to.top + to.height / 2);
        }
      }
      return reached();
    })()`;
    return page.until(at, `a press to reach ${selector} ${words}`);
  }
  async function tapAt(page, { x, y }) {
    await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
    await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  }
  async function press(page, selector, words) {
    const at = await aim(page, selector, words);
    if (!page.touch) return clickAt(page, at.x, at.y);
    // A second tap close on the first, in place and time, is a double tap, which the page passes over.
    const last = page.tapped;
    if (last && Math.hypot(at.x - last.x, at.y - last.y) < 60) await pause(Math.max(0, 600 - (Date.now() - last.time)));
    await tapAt(page, at);
    page.tapped = { ...at, time: Date.now() };
  }
  // Types over what a field holds, as a keyboard would.
  async function typeInto(page, selector, words) {
    // A part of a sheet that has nothing to say yet is there, and not shown.
    await page.until(`!!document.querySelector(${quoted(selector)})?.getClientRects().length`, selector);
    await page.run(`(() => { const field = document.querySelector(${quoted(selector)}); field.focus(); field.select?.(); })()`);
    await page.send('Input.insertText', { text: String(words) });
  }
  // A choice from the browser's own list, which no key press can drive.
  const choose = (page, selector, value) =>
    page.run(`(() => {
      const field = document.querySelector(${quoted(selector)});
      field.value = ${quoted(value)};
      field.dispatchEvent(new Event('input', { bubbles: true }));
      field.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);

  // ---- what a person sees

  const text = (page, selector) =>
    page.run(`(document.querySelector(${quoted(selector)})?.innerText || '').replace(/\\s+/g, ' ').trim()`);
  // As written, where the figures' parts are set apart only by their looks.
  const words = (page, selector) => page.run(`document.querySelector(${quoted(selector)}).textContent.trim()`);
  const value = (page, selector) => page.run(`document.querySelector(${quoted(selector)}).value`);
  const count = (page, selector) => page.run(`document.querySelectorAll(${quoted(selector)}).length`);
  const toast = (page) => page.run(`document.getElementById('toast').textContent`);
  // The figure at the top of the page has cents only where there are some, as every amount of a goal.
  const leading = (page, amount) => page.run(`kit.wholeCash(${amount}, budget.goals.data().currency)`);
  const day = (page, iso) => page.run(`budget.goals.date(${quoted(iso)})`);
  const shows = (page, selector, words) =>
    // Whatever the capitals: some labels are set in them by their looks.
    page.until(`(document.querySelector(${quoted(selector)})?.innerText || '').replace(/\\s+/g, ' ').toLowerCase().includes(${quoted(words.toLowerCase())})`, `${words} in ${selector}`);
  async function sheetWith(page, selector) {
    await page.until(`!!document.querySelector('#sheet:not([hidden]) ${selector}')`, `a sheet with ${selector}`);
    await still(page);
  }
  const sheetGone = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to go');
  // Closing a step from a goal leads back to the goal, so the sheet is closed until none is left.
  async function closeSheet(page) {
    const up = () => page.run(`!document.getElementById('sheet').hidden && !document.querySelector('#sheet .panel[data-leaving]')`);
    for (let presses = 0; presses < 2 && (await up()); presses++) {
      await press(page, '#sheet .shut');
      await still(page);
    }
    await sheetGone(page);
  }
  // A save from a step leads back to the goal, or closes everything; either way the goal is then left.
  async function saveEnded(page) {
    await page.until(`document.getElementById('sheet').hidden || !!document.querySelector('#sheet .panel:not([data-leaving]) .gl-detail')`, 'the goal or the page');
    await closeSheet(page);
  }
  // A goal that money just put in has reached its price gets a card of its own.
  async function later(page) {
    await sheetWith(page, '.gl-win');
    await press(page, '#sheet .gl-win button', 'Later');
    await sheetGone(page);
  }
  const title = (page) => text(page, '#sheet-title');
  // With the character it types, without which a key press does not press a button.
  async function enter(page) {
    for (const type of ['keyDown', 'keyUp']) {
      await page.send('Input.dispatchKeyEvent', { type, key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, ...(type === 'keyDown' && { text: '\r' }) });
    }
  }
  const atFocus = (page, selector, what) => page.until(`!!document.activeElement?.matches(${quoted(selector)})`, `focus on ${what}`);
  const focusedKey = (page) => page.run(`document.activeElement?.dataset.key || document.activeElement?.tagName`);

  // What the goal's sheet says it saves each period: the figure in the field, or that it is paused. A figure typed
  // there is in the field before it is saved, so its button has to be gone too: until then another press is refused.
  const saves = (page, words) =>
    page.until(
      words === 'Paused'
        ? `!!document.querySelector('#sheet .gl-dstatus')?.textContent.includes('Paused')`
        : `document.querySelector('#sheet input[name=saving]')?.value === ${quoted(words.replace(/[–€]/g, ''))} && !document.querySelector('#sheet .gl-dstatus')?.textContent.includes('Paused') && !document.querySelector('${KEEP}:not([hidden])')`,
      `${words} a week on the sheet`,
    );

  const card = (goal) => `.gl-card[data-goal="${goal.id}"] .gl-head`;
  async function openGoal(page, goal) {
    await press(page, card(goal));
    await sheetWith(page, '.gl-detail');
  }
  const action = (name) => `#sheet [data-k="${name}"]`;
  const EACH = '#sheet input[name=saving]';
  const KEEP = '#sheet .gl-keep';
  const SUBMIT = '#sheet form button[type=submit]';
  const TARGET = '#sheet button[name=target]';
  async function newGoal(page) {
    await press(page, '[data-key=new]');
    await sheetWith(page, 'form.gl-add');
  }
  const writes = (page) => page.run(`sent_.filter(([, path]) => !/\\/(plan|settle)$/.test(path))`);
  const stub = (page, method, end, how, keep = false) =>
    page.run(`stubs_.push({ method: ${quoted(method)}, end: ${quoted(end)}, how: ${typeof how === 'function' ? how : quoted(how)}, keep: ${keep} })`);

  // ---- the way in, and the main page

  await household('goals-usual', async (dev) => {
    await check('goals the menu leads there after Plan, with a dot while something waits, and back returns', async () => {
      const page = await mainPage(dev, phone, { moving: true });
      expect((await server(dev)).waiting, 'nothing waits in this state');
      const dot = (selector) => page.run(`getComputedStyle(document.querySelector('.acct.waiting ${selector}') || document.body, '::after').content !== 'none'`);
      await page.until(`!!document.querySelector('.acct.waiting')`, 'the dot on the picture');
      expect(await dot('.me'), 'the picture has no dot');
      const others = await page.run(`[...document.querySelectorAll('.week button, .week a')]
        .filter((e) => e.offsetParent && !e.closest('.acct, .split .saved') && /goal/i.test(e.getAttribute('aria-label') + e.textContent)).length`);
      expect(others === 0, 'the main page has a way to Goals outside the menu and the row of what goals hold');
      expect(!(await page.run(`!!byText_('.awaited.next', 'budget')`)), 'next week has a line though it is as this week');

      await press(page, '.acct .me');
      await page.until(`!!byText_('.acct .menu .goals', 'Goals')`, 'the menu');
      const items = await page.run(`[...byText_('.acct .menu', '').querySelectorAll('[role=menuitem]')].slice(0, 3).map((i) => i.textContent.trim()).join('|')`);
      expect(items === 'Accounts|Plan|Goals', `the menu begins ${items}`);
      expect(await page.run(`!!byText_('.acct .menu .goals', 'Goals').querySelector('svg')`), 'Goals has no icon');
      expect(await dot('.goals'), 'the item has no dot');
      await press(page, '.acct .menu .goals');
      await drawn(page);
      await press(page, '.backto');
      await page.until(`!document.querySelector('.gl-frame') && !!document.activeElement?.matches('.acct .me')`, 'the main page, with focus on the picture');
      await finished(page);
    });
  });

  // WebKit places the cursor when the button comes up, which would undo the selecting of the figure on focus.
  await household('goals-usual', async (dev) => {
    await check('goals the press that gives the weekly figure the focus leaves it selected, and the next one does not', async () => {
      const page = await goalsPage(dev, computer);
      await openGoal(page, await named(dev, 'Washing machine'));
      await page.run(`(() => {
        window.ups_ = [];
        document.addEventListener('mouseup', (e) => e.target.matches(${quoted(EACH)}) && ups_.push(e.defaultPrevented));
      })()`);
      await press(page, EACH);
      // A second press close on the first would be a double one.
      await pause(600);
      await press(page, EACH);
      const ups = await page.run(`ups_.join()`);
      expect(ups === 'true,false', `the button coming up was stopped: ${ups}`);
      await finished(page);
    });
  });

  await household('goals-main-next', async (dev) => {
    await check('goals the main page says next week’s budget while saving will lower it', async () => {
      const page = await mainPage(dev);
      const { nextBudget } = await server(dev);
      await shows(page, '.awaited.next', 'Next week’s budget');
      const after = await page.run(`document.querySelector('.awaited.next').textContent`);
      expect(nextBudget === 10285 && after.includes('€102.85'), `the line reads ${after} with ${nextBudget} next week`);
      await finished(page);
    });
  });

  await household('goals-empty', async (dev) => {
    await check('goals with none yet shows Extra and one way to add one, with no dot and no line for next week', async () => {
      const page = await mainPage(dev);
      expect(!(await count(page, '.acct.waiting')), 'a dot shows with nothing waiting');
      expect(!(await page.run(`!!byText_('.awaited.next', 'budget')`)), 'next week’s budget has a line with nothing to take from it');
      await toGoals(page);
      const { extra } = await server(dev);
      const money = await leading(page, extra);
      expect((await text(page, '.gl-frame .deck-head')) === 'Extra, on top of the budget' && (await words(page, '.gl-big')) === money, `the top reads ${await text(page, '.gl-frame .deck-card')}`);
      expect((await text(page, '.gl-panel')) === 'No goals yet New goal', `the page reads ${await text(page, '.gl-panel')}`);
      await newGoal(page);
      await closeSheet(page);
      // Extra holds one of the two, so only one is said to be covered: two rows never promise the same money.
      for (const name of ['Sofa', 'Bed']) await addGoal(page, name, Math.round(extra * 0.6));
      await page.run('budget.goals.load()');
      await page.until(`document.querySelectorAll('.gl-fix').length > 0`, 'the goals');
      const offered = await page.run(`[...document.querySelectorAll('.gl-fix')].map((b) => b.textContent)`);
      expect(offered.filter((one) => one.includes('from Extra')).length === 1, `the offers are ${offered}`);
      await finished(page);
    });
  });

  // ---- the page

  const groups = (page) =>
    page.run(`Object.fromEntries([...document.querySelectorAll('.gl-panel section:not(.gl-offer)')].map((s) => [
      s.querySelector('h2').textContent,
      Object.fromEntries([...s.querySelectorAll('.gl-card')].map((c) => [c.querySelector('b').textContent, {
        pills: [...c.querySelectorAll('.gl-pill')].map((p) => p.textContent.trim()).join(', '),
        lane: !!c.querySelector('.gl-lane'),
        when: c.querySelector('.gl-when')?.innerText.replace(/\\s+/g, ' ').trim() || '',
        date: c.querySelector('.gl-when em')?.textContent || '',
        fix: c.querySelector('.gl-fix')?.textContent || '',
      }])),
    ]))`);

  await household('goals-many', async (dev) => {
    await check('goals each goal stands under what is to be done about it, and each state reads apart from the others', async () => {
      const page = await goalsPage(dev);
      const all = await groups(page);
      const { 'All saved': done = {}, 'Being saved for': near = {}, Later: later = {}, 'Not saving': idle = {}, Bought: bought = {} } = all;
      expect(/^All saved,Being saved for,(Later,)?Not saving$/.test(Object.keys(all).join()), `the groups are ${Object.keys(all)}`);
      expect(Object.keys(done).join() === 'Camera lens' && done['Camera lens'].fix === 'Bought it?' && !bought['Camera lens'], `All saved holds ${quoted(done)}`);
      const every = [done, near, later, idle, bought].flatMap(Object.keys);
      expect(every.length === 12 && new Set(every).size === 12, `the cards are ${every}`);
      expect(Object.values(near).every((g) => g.lane) && [done, later, idle].flatMap(Object.values).every((g) => !g.lane), 'a lane stands where nobody saves, or is missing');
      expect(Object.values(idle).every((g) => !g.date), `a goal nobody saves for shows a date: ${quoted(idle)}`);
      expect(idle['Piano lessons']?.pills === 'Paused', `the paused goal is ${quoted(idle['Piano lessons'])}`);
      expect(Object.values(idle).some((g) => /^Save €[\d.]+ a week/.test(g.fix) && g.fix.includes('done ')), `nothing offers to save: ${quoted(idle)}`);
      expect(Object.values(near).some((g) => g.pills.includes('Extra covers it')), 'nothing is said to be covered by Extra');
      const page_ = await text(page, '.gl-panel');
      expect(!/\bReady\b|\bDone\b|Buy now|Runway|All by/.test(page_), `the page still reads ${page_}`);
      await openGoal(page, await named(dev, 'Garden shed'));
      await shows(page, '#sheet .gl-hist', 'Max');
      await finished(page);
    });
  });

  // The marks of each lane on show, by its goal: the middle of its rings and of its flag's pole, and half of each one's width.
  const marks = (page) =>
    page.run(`Object.fromEntries([...document.querySelectorAll('.gl-lane')].map((lane) => {
      const ring = (selector) => {
        const box = lane.querySelector(selector)?.getBoundingClientRect();
        return box && { at: box.left + box.width / 2, half: box.width / 2 };
      };
      const flag = lane.querySelector('.gl-flag')?.getBoundingClientRect();
      return [lane.closest('.gl-card')?.querySelector('b').textContent || '', {
        finish: ring('.gl-end'),
        flag: flag && { at: flag.left + 4.5, half: 0.9 },
      }];
    }))`);
  // A pixel and a half of the page shows between two marks.
  const apart = (one, other) => Math.abs(one.at - other.at) - one.half - other.half >= 1.5;

  await household('goals-many', async (dev) => {
    await check('goals a flag stands before the finish where the goal is late, and after it where it is not', async () => {
      const page = await mainPage(dev);
      await addGoal(page, 'Lamp', 3000, 3000, '2027-01-06');
      await addGoal(page, 'Rug', 3000, 3000, '2027-01-20');
      await toGoals(page);
      const { goals } = await server(dev);
      for (const width of [320, 390, 1280]) {
        await page.send('Emulation.setDeviceMetricsOverride', { width, height: 844, deviceScaleFactor: 1, mobile: width < 600 });
        const flagged = Object.entries(await marks(page)).filter(([, { flag }]) => flag);
        expect(['Lamp', 'Rug', 'Winter tyres', 'Hiking boots'].every((name) => flagged.some(([one]) => one === name)), `the flags are of ${flagged.map(([name]) => name)}`);
        for (const [name, { finish, flag }] of flagged) {
          const goal = goals.find((g) => g.name === name);
          const late = goal.target < goal.finish;
          expect(flag.at < finish.at === late && apart(flag, finish), `at ${width} the flag of ${name} is at ${flag.at} and its finish at ${finish.at}`);
        }
      }
      await finished(page);
    });
  });

  for (const [state, setUp] of [
    ['goals-empty', () => {}],
    // One done on the very day it is wanted by, and three that the leftover brings a little or no nearer.
    ['goals-many', async (page) => {
      await addGoal(page, 'Lamp', 3000, 3000, '2026-12-28');
      await addGoal(page, 'Rug', 18000, 2000, '2027-02-01');
      await addGoal(page, 'Tent', 80000, 2000, '2027-09-20');
      await addGoal(page, 'Kettle', 9800, 4900, '2026-12-30');
    }],
  ]) {
    await household(state, async (dev) => {
      await check(`goals no two marks of a lane touch, whichever goal the leftover goes to, in ${state.slice(6)}`, async () => {
        const page = await mainPage(dev);
        await setUp(page);
        await toGoals(page);
        const offered = await page.run(`[...document.querySelectorAll('.gl-to option')].map((one) => one.value)`);
        let sooner = 0;
        for (const goal of offered.length ? offered : [null]) {
          if (goal) await choose(page, '.gl-to select', goal);
          if (await count(page, '.gl-sooner')) sooner++;
          for (const width of [320, 390, 1280]) {
            await page.send('Emulation.setDeviceMetricsOverride', { width, height: 844, deviceScaleFactor: 1, mobile: width < 600 });
            for (const [name, lane] of Object.entries(await marks(page))) {
              const shown = Object.values(lane).filter(Boolean);
              expect(shown.every((one, i) => shown.slice(i + 1).every((other) => apart(one, other))), `at ${width} the lane of ${name || 'the drawing'} has ${quoted(lane)}`);
            }
          }
        }
        expect(!offered.length || sooner > 0, 'the leftover brings no goal nearer');
        await finished(page);
      });
    });
  }

  await household('goals-usual', async (dev) => {
    await check('goals the page is read with its name and day, headings that follow, and each card’s target', async () => {
      const page = await goalsPage(dev);
      const { nodes } = await page.send('Accessibility.getFullAXTree');
      const read = (role) => nodes.filter((n) => !n.ignored && n.role.value === role);
      const headings = read('heading').map((n) => `${n.properties.find((p) => p.name === 'level').value.value} ${n.name.value}`);
      expect(headings.join('|') === '1 Goals|2 Being saved for|2 Not saving', `the headings are ${headings.join('|')}`);
      const flags = await page.run(`[...document.querySelectorAll('.gl-card:has(.gl-wanted) b')].map((b) => b.textContent)`);
      expect(flags.includes('Washing machine'), `the cards with a wanted day are ${flags}`);
      for (const { name: { value: name } } of read('button').filter((n) => / \/ €/.test(n.name.value))) {
        const wanted = flags.some((flag) => name.startsWith(flag));
        expect(wanted === /\bWanted \d/.test(name), `a card is read ${name}`);
      }
      await finished(page);
    });

    await check('goals a ring is empty until something is saved', async () => {
      const page = await mainPage(dev);
      // As sharp as a phone: at one point to a pixel the round ends of an empty arc may not show.
      await page.send('Emulation.setDeviceMetricsOverride', { ...phone, deviceScaleFactor: 3, mobile: true });
      await addGoal(page, 'Kayak', 10000);
      await toGoals(page);
      // Whether the ring is blue at its top, where an arc begins.
      const drawn = async (goal) => {
        await still(page);
        const ring = `document.querySelector('.gl-card[data-goal="${goal.id}"] .gl-ring')`;
        await page.run(`${ring}.scrollIntoView({ block: 'center' })`);
        const at = await page.run(`(({ left, top, width }) => ({ x: left + width / 2 - 3, y: top - 1 }))(${ring}.getBoundingClientRect())`);
        const { data } = await page.send('Page.captureScreenshot', { format: 'png', clip: { ...at, width: 6, height: 5, scale: 1 } });
        return page.run(`(async () => {
          const picture = await createImageBitmap(new Blob([Uint8Array.from(atob('${data}'), (c) => c.charCodeAt(0))]));
          const canvas = new OffscreenCanvas(picture.width, picture.height).getContext('2d');
          canvas.drawImage(picture, 0, 0);
          const { data } = canvas.getImageData(0, 0, picture.width, picture.height);
          return data.some((red, i) => i % 4 === 0 && data[i + 2] - red > 100);
        })()`);
      };
      const kayak = await named(dev, 'Kayak');
      expect(await drawn(await named(dev, 'Washing machine')), 'a goal with money has no arc');
      expect(!(await drawn(kayak)), 'a goal with nothing saved has an arc');
      await putElsewhere(page, kayak, 5000);
      await page.run('budget.goals.load()');
      await shows(page, `.gl-card[data-goal="${kayak.id}"]`, '€50');
      expect(await drawn(kayak), 'the arc does not come with the money');
      await finished(page);
    });
  });

  await household('goals-twelve', async (dev) => {
    await check('goals further off than a year stand under Later with a date and no lane', async () => {
      const page = await goalsPage(dev);
      const far = (await server(dev)).goals.filter((g) => g.finish > '2027-12-23' && g.finish <= '2031-12-23');
      expect(far.length > 0, 'no goal of this state is further off than a year');
      const { Later: later = {} } = await groups(page);
      for (const g of far) {
        const shown = later[g.name];
        expect(shown && !shown.lane && shown.date === (await day(page, g.finish)), `${g.name} is ${quoted(shown)}`);
      }
      await finished(page);
    });
  });

  await household('goals-never', async (dev) => {
    await check('goals one too far off says how many years, and one press saves the amount that brings it back', async () => {
      const page = await goalsPage(dev);
      const { id, nearer } = await named(dev, 'Piano');
      const piano = (await groups(page)).Later?.Piano;
      expect(/^in (\d+|99) yr\+?$/.test(piano?.date), `the goal is ${quoted(piano)}`);
      const offered = await words(page, '.gl-fix b');
      await stub(page, 'PUT', `/${id}/saving`, 'fail');
      await page.run(`document.querySelector('.gl-fix').focus()`);
      await enter(page);
      await page.until(notSavedToast, 'it to fail');
      expect((await words(page, '.gl-fix b')) === `Retry · ${offered}`, `after a failure it reads ${await words(page, '.gl-fix b')}`);
      // The answer is lost on the way, and the server is asked what became of it.
      await stub(page, 'PUT', `/${id}/saving`, 'lost');
      await enter(page);
      await page.until(`document.getElementById('toast').textContent.includes('a week')`, 'the amount to be said');
      expect((await toast(page)).startsWith('Piano · '), `it says ${await toast(page)}`);
      await page.until(`!document.querySelector('.gl-fix') && document.activeElement?.dataset.key === 'goal${id}'`, 'the goal to be near enough, with focus on it');
      expect((await named(dev, 'Piano')).saving === nearer && (await writes(page)).length === 2, 'the amount offered was not saved once');
      await finished(page);
    });
  });

  await household('goals-short', async (dev) => {
    await check('goals with less money than is saved shows a negative Extra and lets nothing be put in', async () => {
      const page = await goalsPage(dev);
      const { extra } = await server(dev);
      expect(extra < 0, 'the state is not short of money');
      await shows(page, '.gl-lines .gl-neg', `Extra ${await page.run(`budget.goals.money(${extra})`)}`);
      await page.send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
      await fits(page);
      await openGoal(page, await named(dev, 'Washing machine'));
      expect(await page.run(`document.querySelector('${action('put')}').disabled`), 'money can be put in');
      expect(!(await page.run(`document.querySelector('${action('out')}').disabled`)), 'money cannot be taken out');
      await finished(page);
    });
  });

  await household('goals-nobudget', async (dev) => {
    await check('goals with no budget offers money from Extra and no amount each period', async () => {
      const page = await goalsPage(dev);
      expect((await text(page, '.gl-lines')) === 'From each week’s budget No budget Extra €550', `the top reads ${await text(page, '.gl-lines')}`);
      // Nobody saves for it, and Extra holds the rest: one press, and no date.
      expect((await text(page, '.gl-card .gl-when')) === '' && (await text(page, '.gl-fix')) === 'Put in the rest, €390 from Extra', `the card offers ${await text(page, '.gl-fix')}`);
      await openGoal(page, await named(dev, 'New bike'));
      expect(!(await count(page, '#sheet .gl-planner')), 'a saving is offered');
      expect((await text(page, '#sheet [data-section=Saving] .gl-only')) === 'No budget to save from', 'it is not said why nothing can be saved');
      await closeSheet(page);
      await newGoal(page);
      expect(!(await count(page, `${EACH}, #sheet .gl-presets`)), 'the new goal offers a saving');
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await pickDay(page, TARGET, '2026-12-24');
      expect((await text(page, TARGET)) === '24 Dec', `the date reads ${await text(page, TARGET)}`);
      await typeInto(page, '#sheet input[name=price]', '300');
      await shows(page, '#sheet .gl-fromextra', 'No budget to save from');
      await enter(page);
      await sheetGone(page);
      expect((await named(dev, 'Tent')).target === '2026-12-24', 'the day picked is not the goal’s');
      await finished(page);
    });
  });

  // ---- a new goal

  const planner = async (page) => ({
    each: await value(page, EACH),
    wanted: await text(page, '#sheet .gl-by .shown'),
    finish: await text(page, '#sheet .gl-fin b'),
    count: await text(page, '#sheet .gl-fin small'),
    share: await text(page, '#sheet .gl-each + small'),
    go: await text(page, SUBMIT),
  });
  async function suggested(page, price, extra) {
    const [status, said] = await ask(page, 'POST', '/api/goals/plan', { name: 'Paddle board', price, ...extra });
    expect(status === 200, `the plan answered ${status}`);
    return JSON.parse(said).options.find((o) => o.kind === '');
  }

  await household('goals-usual', async (dev) => {
    await check('goals a new goal plans itself from a name and a price, takes any amount or date, and saves from Monday', async () => {
      const page = await goalsPage(dev);
      const before = await week(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Paddle board');
      await typeInto(page, '#sheet input[name=price]', '520');
      await shows(page, SUBMIT, 'Add, and save €19 a week');
      const presets = await page.run(`[...document.querySelectorAll('#sheet .gl-presets button')].map((b) => b.innerText.replace(/\\s+/g, ' ')).join()`);
      expect(presets === 'Easy €9,Balanced €19,Fast €28', `the amounts to start from are ${presets}`);
      let plan = await planner(page);
      const balanced = await suggested(page, 52000, { amount: 1900 });
      expect(plan.each === '19' && plan.finish === (await day(page, balanced.finish)) && plan.count === '28 wk' && plan.share === '13% of budget', quoted(plan));

      await press(page, '#sheet .gl-presets button', 'Fast');
      await page.until(`document.querySelector('${EACH}').value === '28'`, 'the fast amount');
      expect((await planner(page)).count === '19 wk', `a faster amount shows ${quoted(await planner(page))}`);
      await typeInto(page, EACH, '20');
      expect((await planner(page)).count === '26 wk', `a typed amount shows ${quoted(await planner(page))}`);
      await page.run(`document.querySelector('#sheet .gl-range').focus()`);
      await pressKey(page, 'ArrowRight');
      expect((await value(page, EACH)) === '21', 'the slider’s key did not move the amount up');
      await pressKey(page, 'ArrowLeft');
      expect((await value(page, EACH)) === '20', 'the slider’s key did not move the amount back');

      // A Wednesday stands as picked, though the last saving comes the Monday before it.
      await pickDay(page, TARGET, '2027-03-24');
      const dated = await suggested(page, 52000, { target: '2027-03-24' });
      plan = await planner(page);
      // The page offers whole euros, rounded up. The day picked stands as wanted, and the finish is what comes of the amount.
      expect(plan.each === String(Math.ceil(dated.amount / 100)) && plan.wanted === '24 Mar' && plan.finish === (await day(page, dated.finish)), `by a date: ${quoted(plan)}, not ${quoted(dated)}`);
      // Too soon for the whole budget: the day stays, with the earliest there is under it. The first saving is on the 28th.
      const soonest = await suggested(page, 52000, { amount: 13500 });
      for (const [target, shown, late] of [['2026-12-28', '28 Dec', 3], ['2026-12-23', '23 Dec', 4]]) {
        await pickDay(page, TARGET, target);
        plan = await planner(page);
        expect(plan.each === '135' && plan.wanted === shown && plan.finish === (await day(page, soonest.finish)) && plan.count === `${late} wk late`, `too soon: ${quoted(plan)}`);
      }

      await typeInto(page, EACH, '999');
      expect((await value(page, EACH)) === '135' && (await planner(page)).share === 'Up to €135', quoted(await planner(page)));
      await typeInto(page, EACH, '20');
      const said = (await planner(page)).finish;
      expect((await planner(page)).wanted === '23 Dec' && (await planner(page)).count.endsWith('late'), `with another amount: ${quoted(await planner(page))}`);
      await press(page, SUBMIT);
      await saveEnded(page);
      expect((await toast(page)) === 'Paddle board · €20 a week from 28 Dec', `it says ${await toast(page)}`);
      const added = await named(dev, 'Paddle board');
      expect(added.saving === 2000 && added.saved === 0, `the server has ${quoted([added.saving, added.saved])}`);
      await shows(page, `.gl-card[data-goal="${added.id}"]`, said);
      const after = await week(dev);
      expect(quoted([after.period.budget, after.period.now.budgetLeft]) === quoted([before.period.budget, before.period.now.budgetLeft]), 'this week’s budget changed');
      await press(page, '.backto');
      await shows(page, '.awaited.next', '€115');
      await finished(page);
    });
  });

  // What a planner showed for a day picked is what the goal says once it is saved, in its card and its sheet.
  for (const [every, change] of [
    ['week', null],
    ['month', { first: '2026-12-28', amount: 60000, every: 'month', day: 1 }],
    ['day', { first: '2026-12-26', amount: 2000, every: 'day', day: 1 }],
  ]) {
    await household('goals-usual', async (dev) => {
      await check(`goals a day picked stays, late or not, on a budget for the ${every}`, async () => {
        const page = await goalsPage(dev);
        if (change) {
          await elsewhere(page, 'POST', '/api/budgets', change);
          await page.run('budget.goals.load()');
          await page.until(`budget.goals.data().every === ${quoted(every)}`, 'the new rhythm');
        }
        for (const [name, target] of [['Tent', '2027-09-15'], ['Kayak', '2026-12-24']]) {
          await newGoal(page);
          await typeInto(page, '#sheet input[name=name]', name);
          await typeInto(page, '#sheet input[name=price]', '900');
          await shows(page, SUBMIT, 'Add, and save');
          await pickDay(page, TARGET, target);
          const shown = await planner(page);
          expect(shown.wanted === (await day(page, target)), `${name} shows ${quoted(shown)}`);
          await press(page, SUBMIT);
          await saveEnded(page);
          const goal = await named(dev, name);
          expect(goal.target === target && shown.finish === (await day(page, goal.finish)), `${name}: ${quoted(shown)} was shown and ${goal.finish} came`);
          expect(shown.count.endsWith('late') === (goal.state === 'late'), `${name} is ${goal.state}: ${quoted(shown)}`);
          expect((await count(page, `.gl-card[data-goal="${goal.id}"] .gl-wanted.gl-behind`)) === (goal.state === 'late' ? 1 : 0), `${name} is not told apart on the list`);
          await openGoal(page, goal);
          const again = await planner(page);
          expect(again.finish === shown.finish && again.wanted === shown.wanted && again.count === shown.count, `${name} opens with ${quoted(again)}, not ${quoted(shown)}`);
          await closeSheet(page);
        }
        expect((await named(dev, 'Kayak')).state === 'late' && (await named(dev, 'Tent')).state !== 'late', 'the days did not come to one late and one not');
        await finished(page);
      });
    });
  }

  for (const size of [phone, computer]) {
    await household('goals-usual', async (dev) => {
      await check(`goals the calendar closes alone and keeps what was typed at ${size.width} wide`, async () => {
        const page = await goalsPage(dev, size);
        const cal = `document.querySelector('.cal')`;
        const opened = async () => {
          await press(page, TARGET);
          await page.until(`!!${cal}`, 'the calendar');
          await still(page);
        };
        const alone = async (how) => {
          await page.until(`!${cal}`, 'the calendar to go');
          const left = await page.run(`[document.getElementById('sheet').hidden, document.querySelector('#sheet input[name=name]')?.value, document.activeElement.name].join()`);
          expect(left === 'false,Paddle board,target', `after ${how} there is ${left}`);
        };
        await newGoal(page);
        await typeInto(page, '#sheet input[name=name]', 'Paddle board');
        await typeInto(page, '#sheet input[name=price]', '520');
        await shows(page, SUBMIT, 'Add, and save');
        const before = await planner(page);
        await opened();
        await pressKey(page, 'Escape');
        await alone('Escape');
        await opened();
        await clickAt(page, size.width / 2, 24);
        await alone('a press outside');
        expect(quoted(await planner(page)) === quoted(before), `the plan is now ${quoted(await planner(page))}`);

        // Back to this month, and a day of it that has passed.
        await opened();
        await page.until(`(${cal}.querySelector('.cal-turn').click(), ${cal}.querySelector('.cal-turn').ariaDisabled === 'true')`, 'the first month');
        await press(page, '.cal [aria-label="Tuesday 22 December 2026"]');
        expect((await page.run(`!!${cal}`)) && quoted(await planner(page)) === quoted(before), 'a day that has passed is taken');
        // As fast as a finger goes, each press turns a month.
        const { x, y } = await aim(page, '.cal-on');
        for (const clickCount of [1, 2, 3]) {
          for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount });
        }
        expect((await text(page, '.cal-title')) === 'March 2027', `three presses led to ${await text(page, '.cal-title')}`);
        await press(page, '.cal [aria-label="Wednesday 24 March 2027"]');
        await alone('a pick');
        expect((await planner(page)).wanted === '24 Mar', `the day picked shows as ${(await planner(page)).wanted}`);
        const each = (await planner(page)).each;
        await opened();
        await press(page, '.cal-clear');
        await alone('Clear');
        await press(page, SUBMIT);
        await saveEnded(page);
        const added = await named(dev, 'Paddle board');
        expect(added.target === '' && added.saving === each * 100, `the server has ${quoted([added.target, added.saving])}`);
        await finished(page);
      });
    });
  }

  // A finger along the points given, each a step of its drag.
  async function drag(page, [from, ...rest]) {
    const touch = (type, at) => page.send('Input.dispatchTouchEvent', { type, touchPoints: at ? [at] : [] });
    await touch('touchStart', from);
    for (const at of rest) {
      await pause(30);
      await touch('touchMove', at);
    }
    await touch('touchEnd');
  }
  const line = (from, to) => Array.from({ length: 9 }, (_, i) => ({ x: from.x + ((to.x - from.x) * i) / 8, y: from.y + ((to.y - from.y) * i) / 8 }));

  await household('goals-usual', async (dev) => {
    await check('goals a finger on the slider keeps the sheet open however far it drifts, and a pull on its head closes it', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Paddle board');
      await typeInto(page, '#sheet input[name=price]', '520');
      await shows(page, SUBMIT, 'Add, and save');
      await still(page);
      const { left, width, y } = await page.run(`(({ left, width, top, height }) => ({ left, width, y: top + height / 2 }))(document.querySelector('#sheet .gl-range').getBoundingClientRect())`);
      const at = (part, down = 0) => ({ x: left + width * part, y: y + down });
      for (const [how, from, to, moved] of [
        ['level', at(0.3), at(0.9), (v) => v > 700],
        ['drifting far down', at(0.9), at(0.7, 360), (v) => v < 800],
      ]) {
        await drag(page, line(from, to));
        await still(page);
        expect(!(await page.run(`document.getElementById('sheet').hidden`)), `a drag ${how} closed the sheet`);
        const reached = Number(await value(page, '#sheet .gl-range'));
        expect(moved(reached), `a drag ${how} left the slider at ${reached}`);
      }
      expect((await value(page, '#sheet input[name=name]')) === 'Paddle board', 'what was typed is gone');
      const head = await aim(page, '#sheet-title');
      await drag(page, line(head, { x: head.x, y: head.y + 500 }));
      await sheetGone(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a pull on the strip round a sheet’s handle closes it, and what is long in it still scrolls', async () => {
      const page = await goalsPage(dev, { width: 390, height: 600 });
      const goal = await named(dev, 'Washing machine');
      const box = (selector) => page.run(`(({ left, top, right, bottom }) => ({ left, top, right, bottom }))(document.querySelector('#sheet ${selector}').getBoundingClientRect())`);
      for (const [where, spot] of [
        ['above', (panel, grip) => ({ x: 195, y: (panel.top + grip.top) / 2 })],
        ['below', (panel, grip, head) => ({ x: 195, y: (grip.bottom + head.top) / 2 })],
        ['beside', (panel, grip) => ({ x: 80, y: (grip.top + grip.bottom) / 2 })],
      ]) {
        await page.run(`budget.goalSheets.open(${goal.id})`);
        await sheetWith(page, '.gl-detail');
        const body = await box('.sheet-body');
        const middle = { x: 195, y: (body.top + body.bottom) / 2 };
        await drag(page, line(middle, { x: 195, y: middle.y - 150 }));
        await page.until(`document.querySelector('#sheet .sheet-body').scrollTop > 50`, 'the sheet to scroll');
        const from = spot(await box('.panel'), await box('.grip'), await box('.sheet-head'));
        await drag(page, line(from, { x: from.x, y: from.y + 300 }));
        await page.until(`document.getElementById('sheet').hidden`, `a pull ${where} the handle to close the sheet`);
      }
      await finished(page);
    });
  });

  await household('goals-add-buynow', async (dev) => {
    await check('goals a thing Extra covers can be saved up for or bought at once', async () => {
      const page = await goalsPage(dev);
      const { extra } = await server(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Headphones');
      await typeInto(page, '#sheet input[name=price]', '95');
      await shows(page, SUBMIT, 'Add, and put in €95');
      expect(!(await page.run(`!!byText_('#sheet .gl-planner', '')`)), 'both ways show at once');
      await press(page, '#sheet .gl-ways label', 'Each week');
      await shows(page, SUBMIT, 'Add, and save');
      await press(page, '#sheet .gl-ways label', 'From Extra');
      await press(page, SUBMIT, 'Add, and put in €95');
      await sheetWith(page, '.gl-win');
      const now = await server(dev);
      const goal = now.goals.find((g) => g.name === 'Headphones');
      expect(goal.saved === 9500 && goal.saving === 0 && now.extra === extra - 9500, `the server has ${quoted([goal.saved, goal.saving, now.extra])}`);
      expect(!(await text(page, '#sheet .gl-win')).includes('Saved in'), 'money put in today is said to have been saved for a while');
      await later(page);
      await finished(page);
    });
  });

  await household('goals-full', async (dev) => {
    await check('goals with no room left a new goal takes money from Extra, and no more than the price', async () => {
      const page = await goalsPage(dev);
      expect((await server(dev)).room === 0, 'the state has room');
      await newGoal(page);
      expect(!(await count(page, `${EACH}, #sheet .gl-presets`)), 'a saving is offered with no room');
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=price]', '60');
      // The price is taken up after a short rest in typing, and nothing shows that it has been.
      await pause(300);
      await typeInto(page, '#sheet input[name=first]', '900');
      await page.until(`document.querySelector('#sheet input[name=first]').value === '60'`, 'no more than the price to be taken');
      await shows(page, '#sheet .gl-fromextra', 'Up to €60');
      await press(page, SUBMIT, 'Add, and put in €60');
      await saveEnded(page);
      const goal = await named(dev, 'Tent');
      expect(goal.saved === 6000 && goal.saving === 0, `the server has ${quoted([goal.saved, goal.saving])}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a late or failed guess of the category replaces neither a newer one nor the person’s own', async () => {
      const page = await goalsPage(dev);
      await stub(page, 'POST', '/api/goals/plan', 'hold', true);
      await newGoal(page);
      const tile = () => page.run(`document.querySelector('#sheet .gl-cat').getAttribute('aria-label')`);
      const asked = (n) => page.until(`held_.length === ${n}`, `guess ${n} to be asked for`);
      // Released, an answer is read only some turns later.
      const release = (i, how = 'go') => page.run(`(async () => { held_[${i}].${how}(); await new Promise((done) => setTimeout(done, 300)); })()`);
      await typeInto(page, '#sheet input[name=name]', 'Washing machine');
      await asked(1);
      await typeInto(page, '#sheet input[name=name]', 'Flight to Lisbon');
      await asked(2);
      await release(1);
      await page.until(`document.querySelector('#sheet .gl-cat').getAttribute('aria-label') === 'Category: Travel'`, 'the newer guess');
      await release(0);
      expect((await tile()) === 'Category: Travel', `an older guess took its place: ${await tile()}`);
      await typeInto(page, '#sheet input[name=name]', 'Flight home');
      await asked(3);
      await release(2, 'stop');
      expect((await tile()) === 'Category', `a failed guess shows ${await tile()}`);

      await typeInto(page, '#sheet input[name=name]', 'Bike');
      await asked(4);
      await press(page, '#sheet .gl-cat');
      await press(page, '#sheet .gl-cats label[title^=Health]');
      await release(3);
      expect((await tile()) === 'Category: Health & beauty', `the guess replaced the person’s own pick: ${await tile()}`);
      await finished(page);
    });
  });

  // ---- one goal

  await household('goals-usual', async (dev) => {
    await check('goals a goal’s sheet shows its figures, owners and history, and opening it starts no saving', async () => {
      const page = await goalsPage(dev, computer);
      const washing = await named(dev, 'Washing machine');
      await openGoal(page, washing);
      expect((await title(page)) === 'Washing machine', `the sheet is called ${await title(page)}`);
      await shows(page, '#sheet .gl-dhead', '€345 of €520');
      await shows(page, '#sheet .gl-fin', `Finish ${await day(page, washing.finish)} 3 wk late`);
      expect((await text(page, TARGET)) === (await day(page, washing.target)), `wanted by ${await text(page, TARGET)}`);
      await saves(page, '€10');
      expect((await count(page, '#sheet .gl-person[aria-pressed=true]')) === 3, 'the three owners are not marked');
      await page.until(`getComputedStyle(document.querySelector('#sheet .gl-hrow')).display === 'flex'`, 'the history to have its style');
      const rows = await page.run(`[...document.querySelectorAll('#sheet .gl-hrow')].map((r) => ['b', 'small', 'em'].map((part) => r.querySelector(part).textContent.trim()))`);
      const sams = rows.find(([what, when]) => what === 'Put in' && when.endsWith('· Sam'));
      expect(rows.length === washing.history.length && sams?.[2] === '+€80' && rows.some(([what]) => what === 'Each week'), `the history is ${quoted(rows)}`);
      await closeSheet(page);
      await page.until(`document.activeElement?.dataset.key === 'goal${washing.id}'`, 'focus back on the card');

      const trip = await named(dev, 'Summer trip');
      await openGoal(page, trip);
      await press(page, '#sheet .gl-presets button', 'Balanced');
      await shows(page, KEEP, 'a week from 28 Dec');
      expect((await text(page, '#sheet .gl-dsec:last-of-type')) === 'History –', 'a goal with no money has a history');
      await closeSheet(page);
      expect((await named(dev, 'Summer trip')).saving === 0 && (await writes(page)).length === 0, 'looking at a goal started its saving');
      await finished(page);
    });

    await check('goals a goal is opened, walked through and left with the keyboard alone', async () => {
      const page = await goalsPage(dev, computer);
      const desk = await named(dev, 'Standing desk');
      await page.run(`document.querySelector(${quoted(card(desk))}).focus()`);
      await enter(page);
      await sheetWith(page, '.gl-detail');
      for (let i = 0; i < 24; i++) {
        await pressKey(page, 'Tab');
        const at = await focused(page);
        expect(!at.body && at.inSheet, `Tab ${i + 1} left the sheet: ${quoted(at)}`);
      }
      await pressKey(page, 'Escape');
      await sheetGone(page);
      await page.until(`document.activeElement?.dataset.key === 'goal${desk.id}'`, 'focus back on the card');
      await finished(page);
    });

    await check('goals owners are chosen on the goal’s sheet, and one always stays', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      await press(page, '#sheet .gl-person', 'Jamie');
      await page.until(`document.getElementById('toast').textContent === 'At least one owner'`, 'the only owner to stay');
      expect((await writes(page)).length === 0, 'the only owner was taken away');
      await press(page, '#sheet .gl-person', 'Alex');
      await page.until(`byText_('#sheet .gl-person', 'Alex').getAttribute('aria-pressed') === 'true'`, 'Alex to be an owner');
      await press(page, '#sheet .gl-person', 'Jamie');
      await page.until(`byText_('#sheet .gl-person', 'Jamie').getAttribute('aria-pressed') === 'false'`, 'Jamie to be taken away');
      expect(quoted((await named(dev, 'Standing desk')).owners) === '[1]', 'the server has other owners');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals saving is paused, resumed, changed and stopped, each from Monday', async () => {
      const page = await goalsPage(dev);
      const of = async () => {
        const { saving, resume } = await named(dev, 'Washing machine');
        return quoted([saving, resume]);
      };
      await openGoal(page, await named(dev, 'Washing machine'));
      await press(page, action('pause'), 'Pause');
      await saves(page, 'Paused');
      expect((await of()) === '[0,1000]', `paused is ${await of()}`);
      await press(page, action('pause'), 'Resume');
      await saves(page, '€10');
      expect((await of()) === '[1000,0]', `resumed is ${await of()}`);
      expect(!(await page.run(`!!byText_('${KEEP}', '')`)), 'a button to save shows with nothing changed');
      await typeInto(page, EACH, '20');
      await press(page, KEEP, 'Save €20 a week from 28 Dec');
      await page.until(`document.getElementById('toast').textContent === 'Washing machine · €20 a week from 28 Dec'`, 'the change to be said');
      // It is said before the sheet takes another press.
      await saves(page, '€20');
      expect((await of()) === '[2000,0]', `changed is ${await of()}`);
      await typeInto(page, EACH, '0');
      await press(page, KEEP, 'Stop saving from 28 Dec');
      await saves(page, '–');
      expect((await of()) === '[0,0]', `stopped is ${await of()}`);
      await finished(page);
    });
  });

  const openEdit = async (page, goal) => {
    await openGoal(page, goal);
    await press(page, action('edit'));
    await sheetWith(page, 'form.gl-edit');
  };
  const field = (name) => `#sheet form.gl-edit input[name=${name}]`;

  await household('goals-usual', async (dev) => {
    await check('goals editing keeps the new name, price, date, note and category, and shows them as text', async () => {
      const page = await goalsPage(dev);
      const trip = await named(dev, 'Summer trip');
      await openEdit(page, trip);
      await typeInto(page, field('name'), '<b>Trip</b>');
      await typeInto(page, field('price'), '1000');
      await pickDay(page, TARGET, '2027-08-02');
      await typeInto(page, field('note'), '<i>by train</i>');
      await press(page, '#sheet .icongrid label[title^=Health]');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      expect((await title(page)) === '<b>Trip</b>' && (await text(page, '#sheet .bankname')) === '<i>by train</i>', `the sheet reads ${await text(page, '#sheet .sheet-head')}`);
      const now = await named(dev, '<b>Trip</b>');
      const health = (await server(dev)).categories.find((c) => c.name.startsWith('Health')).id;
      expect(now && now.price === 100000 && now.target === '2027-08-02' && now.note === '<i>by train</i>' && now.category === health, `the server has ${quoted(now)}`);
      await closeSheet(page);
      await shows(page, `.gl-card[data-goal="${trip.id}"]`, '<b>Trip</b>');
      await finished(page);
    });

    await check('goals a goal someone else changed meanwhile is not overwritten, and says what it is now', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await openEdit(page, desk);
      await typeInto(page, field('note'), 'mine');
      const was = { name: desk.name, price: desk.price, target: desk.target, category: desk.category, note: desk.note, owners: desk.owners };
      await elsewhere(page, 'PUT', `/api/goals/${desk.id}`, { ...was, name: 'Desk', price: 30000, note: 'theirs', was });
      await press(page, SUBMIT, 'Save');
      await page.until(`!!document.querySelector('#sheet .gl-failed')`, 'the conflict');
      await page.until(`!!byText_('#sheet .gl-changed', 'Now: theirs')`, 'Now: theirs');
      expect((await value(page, field('note'))) === 'mine' && (await value(page, field('name'))) === 'Desk', 'what was typed, or what was not, is wrong');
      await shows(page, '#sheet .gl-failed', 'changed');
      expect((await value(page, field('price'))) === '300' && !!(await page.run(`!!byText_('#sheet .gl-changed', 'Was: €240')`)), 'the price they changed is not marked');
      expect((await named(dev, 'Desk')).note === 'theirs', 'the other change was overwritten');
      await press(page, '#sheet .gl-failed button');
      await sheetWith(page, '.gl-detail');
      const now = await named(dev, 'Desk');
      expect(now.note === 'mine' && now.price === 30000, `the server has ${quoted([now.note, now.price])}`);
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a goal’s sheet and the full-price card start to leave at once, and focus goes back to the goal', async () => {
      const page = await goalsPage(dev, phone, { moving: true });
      const desk = await named(dev, 'Standing desk');
      const leaves = async (what, has, raise, ways) => {
        for (const [how, dismiss] of ways) {
          await page.run(`document.querySelector(${quoted(card(desk))}).focus()`);
          await page.run(raise);
          await sheetWith(page, has);
          if (how === 'pulled down') await page.run(`budget.drag(200)`);
          startsAtOnce(await dismissal(page, dismiss), `${what}, ${how}`);
          await sheetGone(page);
          await page.until(`document.activeElement?.dataset.key === 'goal${desk.id}'`, `focus back on the goal after ${how}`);
        }
      };
      const ways = [...Object.entries(dismissals), ['pulled down', `budget.drop(200, 0, false)`]];
      await leaves('a goal', '.gl-detail', `budget.goalSheets.open(${desk.id})`, ways);
      // The card fills the screen, so there is nothing outside it to tap.
      await leaves('the card', '.gl-win', `budget.goalSheets.celebrate(${desk.id}, 'done')`, ways.filter(([how]) => how !== 'a tap outside'));
      await finished(page);
    });
  });

  // ---- money

  async function openAmount(page, goal, which) {
    await openGoal(page, goal);
    await press(page, action(which));
    await sheetWith(page, 'form.gl-amtform');
  }
  const AMOUNT = '#sheet input[name=amount]';

  await household('goals-usual', async (dev) => {
    await check('goals money goes in from Extra and comes out again, and never more than there is', async () => {
      const page = await goalsPage(dev);
      const before = await server(dev);
      const desk = before.goals.find((g) => g.name === 'Standing desk');
      const { balance } = (await week(dev)).period.now;
      await openAmount(page, desk, 'put');
      expect((await count(page, '#sheet .gl-chip')) === 3, 'the shares of what can go in are not offered');
      await typeInto(page, AMOUNT, '50');
      await shows(page, '#sheet .gl-prevline', 'sooner');
      const promised = await text(page, '#sheet .gl-prevline b');
      await typeInto(page, AMOUNT, '200');
      const most = await page.run(`budget.goals.money(${before.extra})`);
      await shows(page, '#sheet .gl-upto', `Up to ${most}`);
      await shows(page, SUBMIT, `Put in ${most}`);
      expect(Math.round(Number(await value(page, AMOUNT)) * 100) === before.extra, `the field holds ${await value(page, AMOUNT)}, not all of Extra`);
      // Kept from the server, to see what the button sends.
      await stub(page, 'POST', '/moves', 'fail');
      await press(page, SUBMIT);
      await page.until(`!!document.querySelector('#sheet .gl-failed')`, 'Not saved');
      const [[, , sent]] = await writes(page);
      expect(sent.amount === before.extra, `the button sends ${sent.amount}, with ${before.extra} in Extra`);
      await typeInto(page, AMOUNT, '50');
      await shows(page, '#sheet .gl-prevline', 'sooner');
      await press(page, SUBMIT, 'Put in €50');
      await saveEnded(page);
      await page.until(`document.activeElement?.dataset.key === 'goal${desk.id}'`, 'focus back on the card');
      await shows(page, `.gl-card[data-goal="${desk.id}"]`, '€170 / €240');
      let now = await named(dev, 'Standing desk');
      expect(promised === (await day(page, now.finish)), `${promised} was shown and ${now.finish} came`);
      expect((await server(dev)).extra === before.extra - 5000, 'Extra did not fall by what went in');

      await openAmount(page, desk, 'out');
      await typeInto(page, AMOUNT, '20');
      await press(page, SUBMIT, 'Take out €20');
      await saveEnded(page);
      now = await named(dev, 'Standing desk');
      expect(now.saved === 15000 && (await server(dev)).extra === before.extra - 3000, `the server has ${now.saved}`);
      expect(now.history[0].kind === 'taken-out', 'the history does not say it was taken out');
      expect((await week(dev)).period.now.balance === balance, 'the balance changed');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals last week’s leftover goes into the goal chosen, in one press', async () => {
      const page = await goalsPage(dev);
      await shows(page, '.gl-offer', 'Last week left €48.70');
      expect((await text(page, '.gl-to span')) === 'Washing machine', 'the goal running late is not the one first offered');
      await addGoal(page, 'Lamp', 1000);
      await page.run('budget.goals.load()');
      await page.until(`[...document.querySelectorAll('.gl-offer option')].some((o) => o.textContent === 'Lamp')`, 'the new goal to be offered');
      await choose(page, '.gl-offer select', String((await named(dev, 'Lamp')).id));
      await shows(page, '.gl-offer b', '€10 from last week');
      expect(!(await text(page, '.gl-offer')).includes('left'), 'part of the leftover is called what the week left');
      const desk = await named(dev, 'Standing desk');
      await choose(page, '.gl-offer select', String(desk.id));
      await shows(page, '.gl-to span', 'Standing desk');
      const promised = await text(page, '.gl-sooner');
      expect((await text(page, '.gl-pour')) === 'Put in', `the button reads ${await text(page, '.gl-pour')}`);
      await press(page, '.gl-pour');
      await page.until(`!document.querySelector('.gl-offer')`, 'the offer to go');
      const now = await named(dev, 'Standing desk');
      expect(now.saved === desk.saved + 4870 && now.history[0].kind === 'leftover', `the server has ${now.saved}`);
      expect(promised === `${desk.periods - now.periods} wk sooner`, `${promised} was promised, ${desk.periods - now.periods} came`);
      expect((await server(dev)).leftover === null, 'the leftover is still offered');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals the leftover’s message counts what it did, though money moved elsewhere meanwhile', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await choose(page, '.gl-offer select', String(desk.id));
      await elsewhere(page, 'POST', `/api/goals/${desk.id}/moves`, { kind: 'take-out', amount: 10000, token: crypto.randomUUID() });
      const before = await named(dev, 'Standing desk');
      await press(page, '.gl-pour');
      await page.until(`!document.querySelector('.gl-offer')`, 'the offer to go');
      const sooner = before.periods - (await named(dev, 'Standing desk')).periods;
      expect((await toast(page)) === `${sooner} wk sooner · Standing desk`, `${sooner} weeks came, and it says ${await toast(page)}`);
      await finished(page);
    });
  });

  // A goal set to save 50 with a budget, lowered since, that gives it 45.
  async function squeezed(dev, price) {
    const page = await mainPage(dev);
    await addGoal(page, 'Tent', price, 5000);
    await budgetOf(page, 4500);
    await toGoals(page);
    return page;
  }

  await household('goals-empty', async (dev) => {
    await check('goals the leftover promises as many weeks sooner as the server then gives, on a budget lowered since', async () => {
      const page = await squeezed(dev, 9600);
      const before = await named(dev, 'Tent');
      const promised = await text(page, '.gl-sooner');
      await press(page, '.gl-pour');
      await page.until(`!document.querySelector('.gl-offer')`, 'the offer to go');
      const sooner = before.periods - (await named(dev, 'Tent')).periods;
      expect(promised === `${sooner} wk sooner`, `${promised} was promised, ${sooner} came`);
      await finished(page);
    });
  });

  await household('goals-empty', async (dev) => {
    await check('goals putting money in promises no sooner finish than the server gives, on a budget lowered since', async () => {
      const page = await squeezed(dev, 9000);
      const before = await named(dev, 'Tent');
      await openAmount(page, before, 'put');
      await typeInto(page, AMOUNT, '40');
      const promised = await text(page, '#sheet .gl-prevline');
      await press(page, SUBMIT, 'Put in €40');
      await saveEnded(page);
      const now = await named(dev, 'Tent');
      expect(now.finish === before.finish, 'the put-in of this check moves the finish');
      expect(promised === `Finish ${await day(page, now.finish)}`, `${promised} was shown and ${now.finish} came`);
      await finished(page);
    });
  });

  // ---- bought and removed

  const PURCHASES = '#sheet .gl-pick label';

  await household('goals-usual', async (dev) => {
    await check('goals a bought goal releases its money and takes its purchase out of the budget, picked then or later', async () => {
      const page = await goalsPage(dev, { width: 320, height: 640 });
      const spent = async () => (await week(dev)).period.spent;
      const [before, first] = [await server(dev), await spent()];
      const washing = before.goals.find((g) => g.name === 'Washing machine');
      await openGoal(page, washing);
      await press(page, action('bought'));
      await sheetWith(page, `.gl-pick input`);
      await shows(page, '#sheet .gl-flow', `Extra ${await page.run(`budget.goals.money(${before.extra})`)} → ${await page.run(`budget.goals.money(${before.extra + 34500})`)}`);
      await fits(page);
      await press(page, SUBMIT, 'Bought');
      await saveEnded(page);
      await page.until(`!!byText_('.gl-finished .gl-card', 'Washing machine')`, 'the goal under Bought');
      const after = await server(dev);
      expect(after.extra === before.extra + 34500 && after.saved === before.saved - 34500, 'the saved money was not released');
      expect((await spent()) === first, 'bought with no purchase changed what was spent');

      await openGoal(page, washing);
      await shows(page, '#sheet .gl-bought', 'Purchase Pick');
      expect((await text(page, `.gl-card[data-goal="${washing.id}"] .gl-fixrow`)) === 'Pick purchase', 'the bought goal does not ask for its purchase');
      await press(page, action('purchase'), 'Pick');
      await sheetWith(page, '.gl-pick input');
      const pick = await page.run(`document.querySelectorAll('#sheet .gl-pick input')[1].value`);
      await press(page, `${PURCHASES}:nth-of-type(2)`);
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-bought b');
      expect((await named(dev, 'Washing machine')).purchase === pick, 'the purchase picked is not the goal’s');
      const second = await spent();
      expect(second < first, 'the purchase still counts as spending');
      await closeSheet(page);

      const desk = before.goals.find((g) => g.name === 'Standing desk');
      await openGoal(page, desk);
      await press(page, action('bought'));
      await sheetWith(page, '.gl-pick input');
      expect(!(await count(page, `#sheet .gl-pick input[value="${pick}"]`)), 'one purchase is offered to two goals');
      await press(page, `${PURCHASES}:nth-of-type(2)`);
      await press(page, SUBMIT, 'Bought');
      await saveEnded(page);
      expect((await spent()) < second && (await named(dev, 'Standing desk')).state === 'bought', 'the second purchase still counts');
      // As the server answers a person who may not see the purchase.
      await stub(page, 'GET', '/api/goals', (body) => body.goals.forEach((g) => (g.purchaseHidden = g.state === 'bought')), true);
      await page.run('budget.goals.load()');
      await openGoal(page, washing);
      await shows(page, '#sheet .gl-bought', 'Purchase –');
      expect(!(await count(page, '#sheet .gl-bought button')), 'a purchase that is not seen can be replaced');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals removing asks first, and its money goes back to Extra', async () => {
      const page = await goalsPage(dev);
      const before = await server(dev);
      const washing = before.goals.find((g) => g.name === 'Washing machine');
      await openGoal(page, washing);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      expect((await title(page)) === 'Remove Washing machine?', `it asks ${await title(page)}`);
      await shows(page, '#sheet .sheet-body', '€345 goes back to Extra');
      await press(page, '#sheet button', 'Keep');
      await sheetWith(page, '.gl-detail');
      await closeSheet(page);
      expect((await writes(page)).length === 0 && !!(await named(dev, 'Washing machine')), 'it was removed all the same');
      await openGoal(page, washing);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await press(page, '#sheet .btn.danger');
      await sheetGone(page);
      await page.until(`!document.querySelector('.gl-card[data-goal="${washing.id}"]')`, 'the card to go');
      const after = await server(dev);
      expect(!after.goals.some((g) => g.id === washing.id) && after.extra === before.extra + 34500, 'the money did not come back');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    // Where the bank has dropped a pending purchase the goal names none, though the server still ties it to one.
    await check('goals No purchase pressed on a bought goal that shows none is sent, and Save alone sends nothing', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      await elsewhere(page, 'PUT', `/api/goals/${washing.id}/bought`, { purchase: null });
      await page.run('budget.goals.load()');
      await openGoal(page, washing);
      await page.run('sent_.length = 0');
      const sent = async () => (await writes(page)).filter(([, path]) => path.endsWith('/bought'));
      const save = async (pick) => {
        await press(page, action('purchase'), 'Pick');
        await sheetWith(page, '.gl-pick input');
        if (pick) await press(page, PURCHASES, 'Later');
        await press(page, SUBMIT, 'Save');
        await sheetWith(page, '.gl-bought b');
        await page.settled();
      };
      await save(false);
      expect((await sent()).length === 0, 'saving with nothing changed sent something');
      await save(true);
      const [one, ...more] = await sent();
      expect(one && !more.length && one[2].purchase === null, `it sent ${JSON.stringify(await sent())}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a step closed while its save is on its way leaves the goal with the new figures', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '20');
      await stub(page, 'POST', '/moves', 'hold');
      await press(page, SUBMIT);
      await page.until('held_.length === 1', 'the save to be out');
      await press(page, '#sheet .shut');
      await sheetWith(page, '.gl-detail');
      await page.run('held_.pop().go()');
      await shows(page, '#sheet .gl-dfig', `€${(desk.saved + 2000) / 100} of`);
      // The same goes for what someone else does, its removal included.
      await elsewhere(page, 'POST', `/api/goals/${desk.id}/moves`, { kind: 'take-out', amount: 2000, token: crypto.randomUUID() });
      await page.run('budget.goals.load()');
      await shows(page, '#sheet .gl-dfig', `€${desk.saved / 100} of`);
      await elsewhere(page, 'DELETE', `/api/goals/${desk.id}`);
      await page.run('budget.goals.load()');
      await sheetGone(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals the Bought sheet says what Extra becomes with the purchase picked', async () => {
      const page = await goalsPage(dev);
      const money = (amount) => page.run(`budget.goals.money(${amount})`);
      const washing = await named(dev, 'Washing machine');
      const list = (await server(dev, `/api/goals/${washing.id}/purchases`)).purchases;
      const { first } = (await week(dev)).period;
      const [now, older] = [list.find((p) => p.date >= first && p.amount > 100), list.find((p) => p.date < first)];
      expect(now && older, 'no purchase of this week and no older one to pick');
      const pick = (id) => page.run(`document.querySelector('#sheet .gl-pick input[value="${id}"]').click()`);
      // What the line says is what Extra is once it is saved.
      async function says(id, change, what) {
        const { extra } = await server(dev);
        await pick(id);
        const expected = `Extra ${await money(extra)}${change ? ` → ${await money(extra + change)}` : ''}`;
        expect((await text(page, '#sheet .gl-flow')) === expected, `${what}: it reads ${await text(page, '#sheet .gl-flow')}, not ${expected}`);
        return extra + change;
      }
      async function ask() {
        await openGoal(page, washing);
        await press(page, '#sheet [data-k="bought"], #sheet [data-k="purchase"]');
        await sheetWith(page, '.gl-pick input');
      }
      await ask();
      // Nothing is near the price, so the list has no groups to name under its heading.
      expect((await count(page, '#sheet .gl-pick h3')) === 0, 'a group is named where there is only one');
      await says(older.id, washing.saved, 'an older purchase');
      await says(now.id, washing.saved - now.amount, 'one that cost less than was saved');
      await closeSheet(page);

      await elsewhere(page, 'POST', `/api/goals/${washing.id}/moves`, { kind: 'take-out', amount: washing.saved - 100, token: crypto.randomUUID() });
      await page.run('budget.goals.load()');
      await ask();
      const then = await says(now.id, 100 - now.amount, 'one that cost more than was saved');
      await press(page, SUBMIT, 'Bought');
      await saveEnded(page);
      expect((await server(dev)).extra === then, `Extra is ${(await server(dev)).extra}, not ${then}`);
      await ask();
      const back = await says('', now.amount, 'the purchase given back to the week');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-bought b');
      await page.settled();
      expect((await server(dev)).extra === back, `Extra is ${(await server(dev)).extra}, not ${back}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals the sheet of a goal nobody saves for opens with no amount and no day', async () => {
      const page = await goalsPage(dev);
      await openGoal(page, await named(dev, 'Summer trip'));
      expect((await value(page, EACH)) === '', `the field reads ${await value(page, EACH)}`);
      expect((await text(page, '#sheet .gl-fin')) === 'Finish Not saving', `it reads ${await text(page, '#sheet .gl-fin')}`);
      expect((await count(page, `${KEEP}:not([hidden])`)) === 0, 'a saving nobody chose is offered to be kept');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals an offer on the list is named by its words, so that a tap during a redraw takes no other', async () => {
      const page = await goalsPage(dev);
      const label = await page.run(`[...document.querySelectorAll('.gl-fixrow .gl-fix')].map((b) => [b.getAttribute('aria-label'), b.textContent])`);
      expect(label.length && label.every(([name, words]) => name?.replace(/[, ]/g, '') === words.replace(/[, ]/g, '')), `the offers are named ${quoted(label)}`);
      await finished(page);
    });
  });

  // ---- saves that fail, and answers that are lost

  // Not saved is said once the server has answered so; without an answer it is Not confirmed.
  const marked = (page, words = 'Not saved') =>
    page.until(`!!document.querySelector('#sheet .gl-failed')?.textContent.includes(${quoted(words)})`, words);
  const DOUBT = 'Not confirmed';
  const RETRY = '#sheet .gl-failed button';
  // What was tried cannot be tried again as it was: Not saved stands with no Retry, and a stray Enter sends nothing.
  async function noRetry(page) {
    await page.until(`!!document.querySelector('#sheet .gl-failed') && !document.querySelector('${RETRY}')`, 'Retry to go');
    await atFocus(page, '#sheet .panel', 'the sheet');
    const before = (await writes(page)).length;
    await enter(page);
    await page.settled();
    expect((await writes(page)).length === before, 'a stray Enter saved something');
  }

  await household('goals-usual', async (dev) => {
    await check('goals a save that fails says Not saved, keeps what was typed and goes through on Retry', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=price]', '200');
      await shows(page, SUBMIT, 'Add, and save');
      await typeInto(page, '#sheet input[name=note]', 'for two');
      await stub(page, 'POST', '/api/goals', 'fail');
      await press(page, SUBMIT);
      await marked(page);
      expect((await value(page, '#sheet input[name=name]')) === 'Tent' && (await value(page, '#sheet input[name=note]')) === 'for two', 'what was typed is gone');
      expect(!(await count(page, '#sheet [aria-busy]')) && !(await page.run(`document.querySelector('${SUBMIT}').disabled`)), 'something is left loading');
      expect(!(await named(dev, 'Tent')), 'it was saved after all');
      await press(page, RETRY);
      await saveEnded(page);
      expect((await server(dev)).goals.filter((g) => g.name === 'Tent').length === 1, 'Retry did not add it once');

      const desk = await named(dev, 'Standing desk');
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '30');
      await stub(page, 'POST', '/moves', 'fail');
      await press(page, SUBMIT);
      await marked(page);
      expect((await value(page, AMOUNT)) === '30' && (await named(dev, 'Standing desk')).saved === desk.saved, 'the failed put-in changed something');
      await press(page, RETRY);
      await saveEnded(page);
      expect((await named(dev, 'Standing desk')).saved === desk.saved + 3000, 'Retry did not put it in once');
      await finished(page);
    });

    await check('goals a change that gets no answer at all ends in Not confirmed', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      // The page gives a save some seconds; they pass at once here.
      await page.run(`(() => { const wait = window.setTimeout; window.setTimeout = (run, ms, ...rest) => wait(run, ms >= 4000 && ms < 10000 ? 50 : ms, ...rest); })()`);
      await stub(page, 'PUT', '/saving', 'hold');
      await stub(page, 'POST', '/settle', 'hold');
      await press(page, action('pause'), 'Pause');
      await marked(page, DOUBT);
      expect(!(await count(page, '#sheet [aria-busy]')), 'the sheet is left loading');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a save that holds once its sheet is closed is said', async () => {
      const page = await goalsPage(dev);
      const [washing, desk] = [await named(dev, 'Washing machine'), await named(dev, 'Standing desk')];
      const unsaid = [];
      async function closed(what, method, end, open, pressed) {
        await open();
        await hush(page);
        await stub(page, method, end, 'hold');
        await press(page, ...pressed);
        await page.until('held_.length === 1', `${what} to be out`);
        await closeSheet(page);
        await page.run('held_.pop().go()');
        await page.settled();
        // One said before keeps the next back for a moment.
        const words = `document.getElementById('toast').textContent`;
        await page.until(`${words} || (window.since_ ??= Date.now()) < Date.now() - 2500`, `${what} to be said`);
        const said = await page.run(`(window.since_ = undefined, ${words})`);
        if (!said) unsaid.push(what);
        return said;
      }
      const amount = (goal, which) => async () => {
        await openAmount(page, goal, which);
        await typeInto(page, AMOUNT, '10');
      };
      const said = [
        await closed('money put in', 'POST', '/moves', amount(washing, 'put'), [SUBMIT]),
        await closed('money taken out', 'POST', '/moves', amount(washing, 'out'), [SUBMIT]),
        await closed(
          'a new goal',
          'POST',
          '/api/goals',
          async () => {
            await newGoal(page);
            await typeInto(page, '#sheet input[name=name]', 'Tent');
            await typeInto(page, '#sheet input[name=price]', '200');
            await shows(page, SUBMIT, 'Add, and save');
          },
          [SUBMIT],
        ),
        await closed('an edit', 'PUT', `/${desk.id}`, () => openEdit(page, desk), [SUBMIT, 'Save']),
        await closed('a pause', 'PUT', '/saving', () => openGoal(page, desk), [action('pause'), 'Pause']),
      ];
      expect(!unsaid.length, `nothing is said of ${unsaid.join(', ')}`);
      expect(
        said.map((words) => words.replace(/ · €.*/, '')).join('|') === 'Put in €10 · Washing machine|Take out €10 · Washing machine|Tent|Saved · Standing desk|Paused · Standing desk',
        `it says ${said.join('|')}`,
      );
      await finished(page);
    });
  });

  // Escape, while the sheet is still on the page on its way out.
  const ESCAPE = `document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`;

  await household('goals-usual', async (dev) => {
    await check('goals a save that fails while its sheet is closing says so', async () => {
      // With movement, or the sheet would be gone before the failure comes.
      const page = await goalsPage(dev, phone, { moving: true });
      const desk = await named(dev, 'Standing desk');
      async function failsOnTheWayOut(what, pressIt) {
        await hush(page);
        await pressIt();
        await page.until(`held_.length === 1`, `${what} to be out`);
        await page.run(`(() => { ${ESCAPE}; held_.pop().stop(); })()`);
        await page.until(notSavedToast, `${what} to be said to have failed`);
        await closeSheet(page);
      }
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '10');
      await stub(page, 'POST', '/moves', 'hold');
      await failsOnTheWayOut('putting in', () => press(page, '#sheet form button[type=submit]'));

      await openGoal(page, desk);
      await stub(page, 'PUT', '/saving', 'hold');
      await failsOnTheWayOut('pausing', () => press(page, action('pause'), 'Pause'));

      await openGoal(page, desk);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await stub(page, 'DELETE', `/${desk.id}`, 'hold');
      await failsOnTheWayOut('removing', () => press(page, '#sheet .btn.danger'));
      await finished(page);
    });

    await check('goals a sheet closed just after Save is not opened again', async () => {
      const page = await goalsPage(dev, phone, { moving: true });
      await openEdit(page, await named(dev, 'Standing desk'));
      // The moment the tick shows before the goal's sheet comes back is held, to close in it.
      await page.run(`(() => { const real = window.setTimeout; window.setTimeout = (run, ms, ...rest) => (ms === 420 ? (window.tick_ = run) : real(run, ms, ...rest)); })()`);
      await press(page, '#sheet form button[type=submit]', 'Save');
      await page.until(`!!window.tick_`, 'the save to hold');
      // The first leads back to the goal, the second closes it.
      await page.run(`(async () => { ${ESCAPE}; ${ESCAPE}; tick_(); })()`);
      await page.settled();
      await sheetGone(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a save whose answer was lost is counted once, and ends without a failure', async () => {
      const page = await goalsPage(dev);
      // Ends as a save that held does; a mark would mean it was taken for failed.
      async function held(what, ended) {
        await page.until(`!!document.querySelector('#sheet .gl-failed') || (${ended})`, `${what} to end`);
        expect(!(await count(page, '#sheet .gl-failed, .gl-failed')) && !(await toast(page)).includes('Not saved'), `${what} is said to have failed`);
        await still(page);
      }
      const HIDDEN = `document.getElementById('sheet').hidden`;
      // A step from a goal ends on the goal, which is then closed.
      const BACK = `!!document.querySelector('#sheet .panel:not([data-leaving]) .gl-detail')`;
      const lose = (method, end) => stub(page, method, end, 'lost');
      const goal = (name) => named(dev, name);
      const moves = async (name, kind) => (await goal(name)).history.filter((e) => e.kind === kind).length;
      // The field holds what was typed before anything is saved, so the page's own figure is asked too.
      const eachIs = (amount) => `document.querySelector('#sheet input[name=saving]')?.value === ${quoted(amount)} && budget.goals.data().goals.some((g) => g.saving === ${amount * 100}) && !document.querySelector('#sheet [aria-busy=true]') && !out_`;
      const paused = `!!document.querySelector('#sheet .gl-dstatus')?.textContent.includes('Paused')`;

      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=price]', '200');
      await shows(page, SUBMIT, 'Add, and save');
      await lose('POST', '/api/goals');
      await press(page, SUBMIT);
      await held('adding', HIDDEN);
      expect((await server(dev)).goals.filter((g) => g.name === 'Tent').length === 1, 'the goal was not added once');

      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      await typeInto(page, '#sheet input[name=price]', '30');
      await shows(page, SUBMIT, 'Add, and put in');
      const { extra } = await server(dev);
      await lose('POST', '/api/goals');
      await press(page, SUBMIT);
      await held('buying at once', HIDDEN);
      expect((await server(dev)).extra === extra - 3000, 'the money did not go in once');
      await later(page);

      const desk = await goal('Standing desk');
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '30');
      await lose('POST', '/moves');
      await press(page, SUBMIT);
      await held('putting in', BACK);
      await closeSheet(page);
      expect((await toast(page)) === 'Put in €30 · Standing desk', `it says ${await toast(page)}`);
      expect((await moves('Standing desk', 'put-in')) === 2, 'the put-in did not count once');
      await openAmount(page, desk, 'out');
      await typeInto(page, AMOUNT, '10');
      await lose('POST', '/moves');
      await press(page, SUBMIT);
      await held('taking out', BACK);
      await closeSheet(page);
      expect((await moves('Standing desk', 'taken-out')) === 1, 'the take-out did not count once');

      await openGoal(page, desk);
      await lose('PUT', '/saving');
      await press(page, action('pause'), 'Pause');
      await held('pausing', paused);
      await lose('PUT', '/saving');
      await press(page, action('pause'), 'Resume');
      await held('resuming', eachIs('5'));
      await typeInto(page, EACH, '7');
      await lose('PUT', '/saving');
      await press(page, KEEP);
      await held('changing the saving', eachIs('7'));
      await lose('PUT', `/${desk.id}`);
      await press(page, '#sheet .gl-person', 'Alex');
      await held('choosing an owner', `byText_('#sheet .gl-person', 'Alex')?.getAttribute('aria-pressed') === 'true'`);

      await press(page, action('edit'));
      await sheetWith(page, 'form.gl-edit');
      await typeInto(page, field('name'), 'Desk');
      await lose('PUT', `/${desk.id}`);
      await press(page, SUBMIT, 'Save');
      await held('editing', `document.querySelector('#sheet .gl-detail')`);
      expect((await title(page)) === 'Desk', `the sheet is called ${await title(page)}`);

      await press(page, action('bought'));
      await sheetWith(page, '.gl-pick input');
      await lose('PUT', '/bought');
      await press(page, SUBMIT, 'Bought');
      await held('marking it bought', BACK);
      await closeSheet(page);
      expect((await goal('Desk')).state === 'bought', 'it is not bought');

      await openGoal(page, await goal('Tent'));
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await lose('DELETE', `/${(await goal('Tent')).id}`);
      await press(page, '#sheet .btn.danger');
      await held('removing', HIDDEN);
      expect(!(await goal('Tent')), 'it is not removed');

      await lose('POST', '/moves');
      await press(page, '.gl-pour');
      await held('the leftover', `!document.querySelector('.gl-offer')`);
      expect((await toast(page)).startsWith('€48.70 · '), `it says ${await toast(page)}`);
      expect((await server(dev)).leftover === null, 'the leftover is still to put in');
      await finished(page);
    });
  });

  // ---- one save, whatever becomes of its requests and answers

  // The answer is lost, and so is every answer to what became of it, until answered.
  async function unanswered(page, end) {
    await stub(page, 'POST', end, 'lost');
    await stub(page, 'POST', '/settle', 'fail', true);
  }
  // Once nothing is on its way: a read that comes back later would ask what became of the save before the next press does.
  async function answered(page) {
    await page.settled();
    await page.run('stubs_.length = 0');
  }
  const toastIs = (page, words) => page.until(`document.getElementById('toast').textContent === ${quoted(words)}`, words);
  // The seconds the page gives an answer pass at once, for the one save that work sends.
  async function hurried(page, work) {
    await page.run(`window.wait_ = window.setTimeout; window.setTimeout = (run, ms, ...rest) => wait_(run, ms === 6000 ? 50 : ms, ...rest)`);
    await work();
    await page.run('window.setTimeout = wait_');
  }
  const isInert = (page) => page.run(`document.querySelector('#sheet form').matches('[inert][aria-busy]')`);

  await household('goals-usual', async (dev) => {
    await check('goals an amount meant next is put in beside the one whose answer was lost', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      const saved = async () => (await named(dev, 'Washing machine')).saved - washing.saved;
      const put = async (amount) => {
        await openAmount(page, washing, 'put');
        await typeInto(page, AMOUNT, amount);
      };
      await put('10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await put('25');
      await answered(page);
      await press(page, SUBMIT, 'Put in €25');
      await toastIs(page, 'Put in €10 · Washing machine');
      await marked(page);
      expect((await value(page, AMOUNT)) === '25' && (await saved()) === 1000, `the field holds ${await value(page, AMOUNT)}, and ${await saved()} went in`);
      await press(page, SUBMIT, 'Put in €25');
      await saveEnded(page);
      expect((await saved()) === 3500, `${await saved()} went in`);

      // Read again, the page finds out by itself; the same amount is then another.
      await put('10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await answered(page);
      await page.run('budget.goals.load()');
      await toastIs(page, 'Put in €10 · Washing machine');
      await saveEnded(page);
      await put('10');
      await press(page, SUBMIT);
      await saveEnded(page);
      expect((await saved()) === 5500, `${await saved()} went in`);

      // Another goal typed over one that was added all the same.
      await page.settled();
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=price]', '200');
      await shows(page, SUBMIT, 'Add, and save');
      await unanswered(page, '/api/goals');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      // The goal that was added all the same moves New goal as it is drawn.
      await page.settled();
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Kettle');
      await typeInto(page, '#sheet input[name=price]', '40');
      await shows(page, '#sheet .gl-add > .btn.main', '€');
      await answered(page);
      await press(page, '#sheet .gl-add > .btn.main');
      await page.until(toastSays('Tent · €'), 'the tent to be said');
      await marked(page);
      expect((await value(page, '#sheet input[name=name]')) === 'Kettle' && !(await named(dev, 'Kettle')), 'the kettle is gone, or added already');
      await press(page, '#sheet .gl-add > .btn.main');
      await saveEnded(page);
      const names = (await server(dev)).goals.map((g) => g.name);
      expect(names.filter((name) => name === 'Tent').length === 1 && names.filter((name) => name === 'Kettle').length === 1, `the server has ${quoted(names)}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a sheet closes once its save is known, though the page has drawn it again since', async () => {
      const page = await goalsPage(dev);
      const known = async (redrawn, ended = saveEnded) => {
        await press(page, SUBMIT);
        await marked(page, DOUBT);
        await page.until(redrawn, 'the sheet to be drawn again');
        await answered(page);
        await page.run('budget.goals.load()');
        await ended(page);
      };
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Kettle');
      await typeInto(page, '#sheet input[name=price]', '40');
      await shows(page, SUBMIT, 'Add, and put in');
      await unanswered(page, '/api/goals');
      await known(`!document.querySelector('${SUBMIT}').textContent.includes('Add, and put in')`, sheetGone);
      await later(page);
      const washing = await named(dev, 'Washing machine');
      await openAmount(page, washing, 'put');
      await press(page, '#sheet .gl-chip', 'All');
      const all = await value(page, AMOUNT);
      await unanswered(page, '/moves');
      await known(`document.querySelector('${AMOUNT}').value !== ${quoted(all)}`);
      const { extra, goals } = await server(dev);
      expect(extra === 0 && goals.filter((g) => g.name === 'Kettle').length === 1, `Extra has ${extra} left`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals an amount said not to be saved does not go in later, and the next one does', async () => {
      const page = await goalsPage(dev);
      const [washing, desk] = [await named(dev, 'Washing machine'), await named(dev, 'Standing desk')];
      const { extra } = await server(dev);
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '30');
      await stub(page, 'POST', '/moves', 'hold');
      await hurried(page, async () => {
        await press(page, SUBMIT);
        await marked(page);
      });
      await page.settled();
      await putElsewhere(page, desk, extra - 1000);
      await press(page, RETRY);
      await shows(page, '#sheet .gl-failed', 'more than there is');
      await elsewhere(page, 'POST', `/api/goals/${desk.id}/moves`, { kind: 'take-out', amount: extra - 1000, token: crypto.randomUUID() });
      // What was stuck gets there now.
      await page.run('held_.pop().go()');
      await page.settled();
      await closeSheet(page);
      await page.run('budget.goals.load()');
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '20');
      await press(page, SUBMIT, 'Put in €20');
      await saveEnded(page);
      expect((await named(dev, 'Washing machine')).saved === washing.saved + 2000, 'something else than the 20 went in');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals nothing can be typed while a save is out, and a buy that is refused saves nothing by Enter', async () => {
      const page = await goalsPage(dev, computer);
      const NOTE = '#sheet input[name=note]';
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Headphones');
      await typeInto(page, '#sheet input[name=price]', '95');
      await shows(page, SUBMIT, 'Add, and put in');
      await stub(page, 'POST', '/api/goals', 'hold');
      await putElsewhere(page, await named(dev, 'Standing desk'), (await server(dev)).extra - 5000);
      await enter(page);
      await page.until('held_.length === 1', 'the buy to be out');
      expect(await isInert(page), 'the sheet can be typed in');
      await typeInto(page, NOTE, 'black');
      expect((await value(page, NOTE)) === '', 'a note was typed while the save was out');
      await page.run('held_.pop().go()');
      await marked(page);
      await shows(page, '#sheet .gl-add > .btn.main', 'Add, and save');
      const before = (await writes(page)).length;
      for (const selector of [NOTE, '#sheet input[name=name]']) {
        await press(page, selector);
        await enter(page);
        await page.settled();
        expect((await writes(page)).length === before && !(await named(dev, 'Headphones')), `Enter in ${selector} saved it`);
      }
      // A screen reader or a voice presses the button and leaves the focus where it was.
      await page.run(`document.querySelector(${quoted(NOTE)}).focus(); document.querySelector('#sheet .gl-add > .btn.main').click()`);
      await saveEnded(page);
      expect((await named(dev, 'Headphones')).saving > 0, 'the button did not save it');

      // Closed and opened again, the sheet still takes nothing.
      const washing = await named(dev, 'Washing machine');
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '10');
      await stub(page, 'POST', '/moves', 'hold');
      await press(page, SUBMIT);
      await page.until('held_.length === 1', 'the amount to be out');
      await closeSheet(page);
      await openAmount(page, washing, 'put');
      expect(await isInert(page), 'the sheet opened again can be typed in');
      await typeInto(page, AMOUNT, '20');
      expect((await value(page, AMOUNT)) === '10', `it holds ${await value(page, AMOUNT)}`);
      await page.run('held_.pop().go()');
      await saveEnded(page);
      expect((await named(dev, 'Washing machine')).saved === washing.saved + 1000, 'the 10 did not go in once');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals Keep takes back a removal that still waits, and leaves what is opened since', async () => {
      const page = await goalsPage(dev);
      await openAmount(page, await named(dev, 'Washing machine'), 'put');
      await typeInto(page, AMOUNT, '10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await openGoal(page, await named(dev, 'Standing desk'));
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await answered(page);
      await stub(page, 'POST', '/settle', 'hold');
      await press(page, '#sheet .btn.danger');
      await page.until('held_.length === 1', 'the first to be asked about');
      expect(await page.run(`document.querySelector('#sheet .btn.danger').matches(':disabled[aria-busy]')`), 'the removal does not show as under way');
      await press(page, '#sheet button', 'Keep');
      await closeSheet(page);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await page.run('held_.pop().go()');
      await toastIs(page, 'Put in €10 · Washing machine');
      await page.settled();
      expect(!!(await named(dev, 'Standing desk')) && !(await writes(page)).some(([method]) => method === 'DELETE'), 'it was removed all the same');
      expect((await value(page, '#sheet input[name=name]')) === 'Tent', 'the sheet opened since is gone');
      await closeSheet(page);

      // One on its way already goes through, and closes nothing but its own question.
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await stub(page, 'DELETE', `/${desk.id}`, 'hold');
      await press(page, '#sheet .btn.danger');
      await page.until('held_.length === 1', 'the removal to be out');
      await press(page, '#sheet button', 'Keep');
      await closeSheet(page);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Kayak');
      await page.run('held_.pop().go()');
      await toastIs(page, 'Removed · Standing desk');
      await page.settled();
      expect((await value(page, '#sheet input[name=name]')) === 'Kayak', 'the sheet opened meanwhile is gone');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a removal in doubt says Not saved alone once that is known, and goes through on Retry', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await stub(page, 'DELETE', `/${desk.id}`, 'fail');
      await stub(page, 'POST', '/settle', 'fail', true);
      await press(page, '#sheet .btn.danger');
      await marked(page, DOUBT);
      await answered(page);
      await page.run('budget.goals.load()');
      await page.until(`[...document.querySelectorAll('#sheet .gl-failed')].some((mark) => mark.textContent.includes('Not saved'))`, 'Not saved');
      expect((await count(page, '#sheet .gl-failed')) === 1, `it says ${await text(page, '#sheet')}`);
      await press(page, RETRY);
      await saveEnded(page);
      expect(!(await named(dev, 'Standing desk')), 'it was not removed');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals an amount the page itself has cut is another, and is told of when it does not go', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      await putElsewhere(page, await named(dev, 'Standing desk'), (await server(dev)).extra - 1540);
      await page.run('budget.goals.load()');
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await shows(page, SUBMIT, 'Put in €5.40');
      await answered(page);
      await press(page, SUBMIT, 'Put in €5.40');
      await toastIs(page, 'Put in €10 · Washing machine');
      await marked(page);
      expect((await named(dev, 'Washing machine')).saved === washing.saved + 1000, 'something else than the 10 went in');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a save in doubt when the page is loaded again is said once it is known, and one never sent is not', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      const slots = () => page.run(`Object.keys(localStorage).filter((key) => key.startsWith('goal-tries')).map((key) => localStorage.getItem(key))`);
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '25');
      await answered(page);
      await stub(page, 'POST', '/settle', 'hold');
      await press(page, SUBMIT);
      await page.until('held_.length === 1', 'the first to be asked about');
      const [slot] = await slots();
      expect(JSON.parse(slot).map((one) => Object.keys(one).join()).join(' ') === 'token,kind token,kind', `the browser keeps ${slot}`);
      await reload(page);
      // Neither can still be on its way once some seconds have passed.
      await page.run(`(() => { const now = Date.now; Date.now = () => now() + 10000; budget.goals.load(); })()`);
      await toastIs(page, 'Put in €10 · Washing machine');
      await toastIs(page, 'Not saved · Put in');
      expect((await slots()).length === 0, 'they are kept though they are settled');
      expect((await named(dev, 'Washing machine')).saved === washing.saved + 1000, 'it did not go in once');

      await home(page);
      await page.run(STUBS);
      await toGoals(page);
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '15');
      await page.send('Network.emulateNetworkConditions', { offline: true, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
      await press(page, SUBMIT);
      await marked(page);
      expect((await writes(page)).length === 0 && (await slots()).length === 0, 'something was sent, or is kept as sent');
      await page.send('Network.emulateNetworkConditions', { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
      await press(page, RETRY);
      await saveEnded(page);
      expect((await named(dev, 'Washing machine')).saved === washing.saved + 2500, 'Retry did not put it in');
      await finished(page, ['ERR_INTERNET_DISCONNECTED']);
    });
  });

  await household('goals-usual', async (dev) => {
    // Neither press can still be on its way once some seconds have passed.
    const LATER = `(() => { const now = Date.now; Date.now = () => now() + 10000; budget.goals.load(); })()`;
    const lastSaved = async () => (await named(dev, 'Washing machine')).saved;

    await check('goals a press that waits when the page is loaded again is told of too, though its request fails as the page goes', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      await openAmount(page, washing, 'put');
      await typeInto(page, AMOUNT, '10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await openAmount(page, await named(dev, 'Standing desk'), 'put');
      await typeInto(page, AMOUNT, '25');
      await answered(page);
      await stub(page, 'POST', '/settle', 'hold');
      await press(page, SUBMIT, 'Put in €25');
      await page.until('held_.length === 1', 'the first to be asked about');
      // As a browser gives up what is on its way.
      await page.run(`addEventListener('pagehide', () => held_.pop().stop())`);
      await reload(page);
      await page.run(LATER);
      await toastIs(page, 'Put in €10 · Washing machine');
      await toastIs(page, 'Not saved · Put in');
      expect((await lastSaved()) === washing.saved + 1000, 'something else than the 10 went in');
      await finished(page);
    });

    await check('goals what is said just as the page is loaded again is said once more', async () => {
      const page = await goalsPage(dev);
      const before = await lastSaved();
      await openAmount(page, await named(dev, 'Washing machine'), 'put');
      await typeInto(page, AMOUNT, '10');
      await unanswered(page, '/moves');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await answered(page);
      const { loads } = page;
      await page.run(`(() => {
        new MutationObserver(() => location.reload()).observe(document.getElementById('toast'), { childList: true, characterData: true, subtree: true });
        budget.goals.settle();
      })()`);
      await page.until(() => page.loads > loads, 'the page to load again');
      await page.until(`!!window.budget?.goals`, 'the page');
      await page.run(LATER);
      await toastIs(page, 'Put in €10 · Washing machine');
      expect((await lastSaved()) === before + 1000, 'it did not go in once');
      await finished(page);
    });

    await check('goals a page that is left and stays after all, or comes back, still ends its save', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      const out = async (amount) => {
        await openAmount(page, washing, 'put');
        await typeInto(page, AMOUNT, amount);
        await stub(page, 'POST', '/moves', 'hold');
        await press(page, SUBMIT);
        await page.until('held_.length === 1', 'the amount to be out');
      };
      await out('10');
      const { loads } = page;
      await page.run(`onbeforeunload = (e) => { window.asked_ = true; e.preventDefault(); }; setTimeout(() => location.reload())`);
      for (let tries = 0, stayed = false; !stayed; tries++) {
        stayed = await page.send('Page.handleJavaScriptDialog', { accept: false }).then(() => true, () => false);
        expect(tries < 50, 'nobody was asked whether to stay');
        await pause(50);
      }
      expect((await page.run('window.asked_')) && page.loads === loads, 'the page went');
      await page.run('onbeforeunload = null; held_.pop().go()');
      await saveEnded(page);
      expect((await lastSaved()) === washing.saved + 1000, 'the 10 did not go in once');

      // Put aside with its save out, which the browser gives up, and shown again.
      await out('20');
      await page.run(`dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })); held_.pop().stop()`);
      await pause(50);
      await page.run(`dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))`);
      await marked(page);
      await press(page, RETRY);
      await saveEnded(page);
      expect((await lastSaved()) === washing.saved + 3000, 'the 20 did not go in once');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a new goal pressed before its plan is here is told of though the page is loaded again, and goes though its sheet is closed', async () => {
      const page = await goalsPage(dev);
      const early = async (name) => {
        await newGoal(page);
        await typeInto(page, '#sheet input[name=name]', name);
        await stub(page, 'POST', '/plan', 'hold', true);
        await typeInto(page, '#sheet input[name=price]', '200');
        await press(page, SUBMIT);
        await pause(50);
        expect(!(await writes(page)).length, 'it was sent before its plan was shown');
      };
      await early('Tent');
      await reload(page);
      await page.run('budget.goals.load()');
      await toastIs(page, 'Not saved · New goal');
      expect(!(await named(dev, 'Tent')), 'it was added all the same');

      await home(page);
      await page.run(STUBS);
      await toGoals(page);
      await early('Kettle');
      await closeSheet(page);
      await page.until(toastSays('Kettle'), 'the kettle to be said');
      expect(!!(await named(dev, 'Kettle')), 'it was not added');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a press while another save of its sheet is out is said not to be saved though the page is loaded again', async () => {
      const page = await goalsPage(dev, computer);
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      await stub(page, 'PUT', `/${desk.id}/saving`, 'hold');
      await press(page, '#sheet [data-k=pause]');
      await page.until('held_.length === 1', 'the pause to be out');
      await press(page, '#sheet .gl-person', 'Sam');
      await reload(page);
      await toastIs(page, 'Not saved · Edit');
      // By then nothing of the pause can still be on its way.
      await page.run(`(() => { const now = Date.now; Date.now = () => now() + 10000; budget.goals.load(); })()`);
      await toastIs(page, 'Not saved · Pause');
      await finished(page);
    });

    await check('goals a take out from a goal known to be gone is said not to be saved though the page is loaded again', async () => {
      const page = await goalsPage(dev, computer);
      await addGoal(page, 'Kettle', 10000);
      const kettle = await named(dev, 'Kettle');
      await putElsewhere(page, kettle, 500);
      await page.run('budget.goals.load()');
      await openAmount(page, kettle, 'out');
      await typeInto(page, AMOUNT, '3');
      await elsewhere(page, 'DELETE', `/api/goals/${kettle.id}`);
      await page.run('budget.goals.load()');
      await page.until(`!budget.goals.goal(${kettle.id})`, 'the kettle to be gone');
      await press(page, SUBMIT);
      await saveEnded(page);
      await toastIs(page, `Not saved. ${await page.run(`kit.words(new kit.Failure('not-found'))`)}`);
      await reload(page);
      await toastIs(page, 'Not saved · Take out');
      await finished(page);
    });

    await check('goals a save in doubt whose sheet was drawn again meanwhile is marked not saved once that is known', async () => {
      const page = await goalsPage(dev, computer);
      const trip = await named(dev, 'Summer trip');
      await openGoal(page, trip);
      await stub(page, 'PUT', `/${trip.id}`, 'fail');
      await stub(page, 'POST', '/settle', 'fail', true);
      await putElsewhere(page, trip, 777);
      await press(page, '#sheet .gl-person', 'Sam');
      await marked(page, DOUBT);
      await page.until(`document.querySelector('#sheet .gl-dfig').textContent.includes('7.77')`, 'what they put in to be drawn');
      await answered(page);
      await page.run('budget.goals.load()');
      await marked(page);
      await finished(page);
    });

    await check('goals the end of a save in doubt is said again when the page is loaded again just as it shows', async () => {
      const page = await goalsPage(dev);
      await openAmount(page, await named(dev, 'Standing desk'), 'put');
      await typeInto(page, AMOUNT, '10');
      await stub(page, 'POST', '/moves', 'hold');
      await stub(page, 'POST', '/settle', 'fail', true);
      await press(page, SUBMIT);
      await page.until('held_.length === 1', 'it to be out');
      await closeSheet(page);
      await page.run('held_.pop().stop()');
      await toastIs(page, 'Not confirmed · Put in');
      await page.run('stubs_.length = 0');
      const { loads } = page;
      await page.run(`(() => {
        const box = document.getElementById('toast');
        new MutationObserver(() => box.textContent.startsWith('Not saved') && location.reload()).observe(box, { childList: true });
        budget.goals.settle();
      })()`);
      await page.until(() => page.loads > loads, 'the page to load again');
      await toastIs(page, 'Not saved · Put in');
      await finished(page);
    });

    await check('goals a press tried again behind a save in doubt of another kind is told of by its own', async () => {
      const page = await goalsPage(dev, computer);
      const desk = await named(dev, 'Standing desk');
      await openGoal(page, desk);
      await stub(page, 'PUT', `/${desk.id}`, 'lost');
      await stub(page, 'POST', '/settle', 'fail', true);
      await press(page, '#sheet .gl-person', 'Sam');
      await marked(page, DOUBT);
      await press(page, '#sheet [data-k=pause]');
      await marked(page, DOUBT);
      await page.settled();
      await press(page, RETRY);
      await page.settled();
      await closeSheet(page);
      await noteToasts(page);
      await answered(page);
      await page.run('budget.goals.load()');
      await page.until(`said_.some((said) => said.startsWith('Not saved'))`, 'the pause to be said');
      const said = await page.run('said_');
      expect(said.includes('Not saved · Pause') && !said.includes('Not saved · Edit'), `it says ${quoted(said)}`);
      await finished(page);
    });

    await check('goals a saving typed while another save of the sheet is out is kept, and said not to be saved where it was pressed', async () => {
      const page = await goalsPage(dev, computer);
      const desk = await named(dev, 'Standing desk');
      const saving = async () => (await named(dev, 'Standing desk')).saving;
      await openGoal(page, desk);
      await stub(page, 'PUT', `/${desk.id}`, 'hold');
      await press(page, '#sheet .gl-person', 'Sam');
      await page.until('held_.length === 1', 'the owner to be out');
      await typeInto(page, EACH, '1');
      await page.run('held_.pop().go()');
      await page.until(`!document.querySelector('#sheet [aria-busy=true]')`, 'the owner to be saved');
      await page.settled();
      await page.send('Input.insertText', { text: '2' });
      expect((await value(page, EACH)) === '12', `the field typed in holds ${await value(page, EACH)}`);

      await stub(page, 'PUT', `/${desk.id}`, 'hold');
      await press(page, '#sheet .gl-person', 'Sam');
      await page.until('held_.length === 1', 'the owner to be out');
      await hush(page);
      await press(page, KEEP);
      await toastIs(page, 'Not saved · Saving');
      await page.run('held_.pop().go()');
      await page.until(`!document.querySelector('#sheet [aria-busy=true]')`, 'the owner to be saved');
      await page.settled();
      expect((await value(page, EACH)) === '12' && (await saving()) === desk.saving, `the field holds ${await value(page, EACH)} and ${await saving()} is saved`);

      // Of two in a row the first is stored, and the second still there to be pressed.
      await stub(page, 'PUT', '/saving', 'hold');
      await press(page, KEEP);
      await page.until('held_.length === 1', 'the saving to be out');
      await typeInto(page, EACH, '9');
      await page.run('held_.pop().go()');
      await page.until(`!document.querySelector('#sheet [aria-busy=true]')`, 'the 12 to be saved');
      expect((await saving()) === 1200 && (await value(page, EACH)) === '9', `the field holds ${await value(page, EACH)} and ${await saving()} is saved`);
      await press(page, KEEP);
      await page.until(`budget.goals.goal(${desk.id}).saving === 900`, 'the 9 to be saved');
      expect((await saving()) === 900 && !(await page.run(`!document.querySelector('${KEEP}').hidden`)), 'the 9 is not saved');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a save is said once the goal’s sheet takes the next press', async () => {
      const page = await goalsPage(dev);
      await openGoal(page, await named(dev, 'Standing desk'));
      await noteToasts(page);
      await page.run(`(() => {
        window.busy_ = [];
        const box = document.getElementById('toast');
        new MutationObserver(() => box.textContent && busy_.push(!!document.querySelector('#sheet [aria-busy=true]'))).observe(box, { childList: true });
      })()`);
      await stub(page, 'GET', '/api/goals', 'hold');
      await typeInto(page, EACH, '12');
      await press(page, KEEP);
      await page.until('held_.length === 1', 'the read after the save');
      await new Promise((done) => setTimeout(done, 500));
      await page.run('held_.pop().go()');
      await page.until('said_.length === 1', 'the save to be said');
      expect((await page.run('busy_')).join() === 'false', 'it was said while the sheet refused a press');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a saving in doubt can be asked for again though the page shows it by now', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      const paces = (amount) => page.until(`budget.goals.goal(${desk.id}).saving === ${Number(amount.slice(1)) * 100}`, `${amount} to be read`);
      const doubted = async (amount) => {
        await typeInto(page, EACH, amount);
        await stub(page, 'PUT', '/saving', 'lost');
        await stub(page, 'POST', '/settle', 'fail', true);
        await press(page, KEEP);
        await marked(page, DOUBT);
        await paces(`€${amount}`);
        await page.settled();
      };
      await openGoal(page, desk);
      await doubted('7');
      expect(await count(page, RETRY), 'there is no Retry');
      const before = (await writes(page)).length;
      await press(page, RETRY);
      await marked(page, DOUBT);
      await page.settled();
      expect(await count(page, RETRY), 'there is no second Retry');
      await answered(page);
      await press(page, RETRY);
      await page.until(`!document.querySelector('#sheet .gl-failed')`, 'the mark to go');
      await page.until(toastSays('Standing desk · €7 a week'), 'the saving to be said');
      expect((await writes(page)).length === before, 'it was sent again');

      // Another amount typed since is not what Retry stands for.
      await doubted('8');
      await typeInto(page, EACH, '9');
      expect(!(await count(page, RETRY)), 'Retry stands beside another amount');
      await answered(page);
      await press(page, KEEP);
      await paces('€9');
      await page.settled();
      expect((await named(dev, 'Standing desk')).saving === 900, 'the 9 is not saved');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a saving that was cut to the room is no longer said to be cut once the room is back', async () => {
      const page = await goalsPage(dev, computer);
      await openGoal(page, await named(dev, 'Washing machine'));
      await typeInto(page, EACH, '100');
      // Of a room of €145, this leaves €45.
      await addGoal(page, 'Piano', 500000, 10000);
      await stub(page, 'PUT', '/saving', 'fail');
      await enter(page);
      await marked(page);
      await shows(page, '#sheet .gl-planner', 'Up to €45');
      await noRetry(page);
      await stub(page, 'PUT', '/saving', 'hold');
      await press(page, action('pause'), 'Pause');
      await page.until('held_.length === 1', 'the pause to be out');
      await elsewhere(page, 'PUT', `/api/goals/${(await named(dev, 'Piano')).id}/saving`, { amount: 0 });
      await page.run(`document.querySelector('${EACH}').focus()`);
      await page.run('held_.pop().go()');
      await saves(page, 'Paused');
      const { each, share } = await planner(page);
      expect(each === '100' && share.endsWith('of budget'), `the field holds ${each}, and beside it stands ${share}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a saving typed for a goal that saves nothing yet says Up to once the room has gone, and comes back with it', async () => {
      const page = await goalsPage(dev, computer);
      const { room } = await server(dev);
      await addGoal(page, 'Piano', 5000000);
      const piano = await named(dev, 'Piano');
      const takes = (amount) => elsewhere(page, 'PUT', `/api/goals/${piano.id}/saving`, { amount });
      const NONE = 'Each week · Up to €0';
      const back = async () => {
        await page.until(`document.querySelector('${EACH}')?.value === '50'`, 'the 50 to be back');
        await shows(page, KEEP, 'Save €50 a week');
        expect(!(await text(page, '#sheet .gl-detail')).includes('Up to'), 'it is still said to be cut');
      };
      // A press on an owner reads the goal again, and is told of before the next one.
      const owner = async (name) => {
        await press(page, '#sheet .gl-person', name);
        await page.until(`!document.querySelector('#sheet [aria-busy=true]') && !out_`, 'the owner to be saved');
      };
      await openGoal(page, await named(dev, 'Summer trip'));
      await typeInto(page, EACH, '50');
      await takes(room);
      await press(page, KEEP);
      await marked(page);
      await shows(page, '#sheet [data-section=Saving]', NONE);
      await noRetry(page);
      await owner('Jamie');
      await shows(page, '#sheet [data-section=Saving]', NONE);
      await takes(0);
      await owner('Jamie');
      await back();

      // Gone and back as another save of the sheet holds.
      await takes(room);
      await owner('Jamie');
      await shows(page, '#sheet [data-section=Saving]', NONE);
      await takes(0);
      await owner('Jamie');
      await back();
      await press(page, KEEP);
      await saves(page, '€50');
      expect((await named(dev, 'Summer trip')).saving === 5000, 'the 50 is not saved');

      await owner('Jamie');
      expect(await page.run(`document.querySelector('${KEEP}').hidden`), 'what is saved is offered again');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a press on a goal’s sheet that another kind takes the place of is said not to be saved', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      const now = () => named(dev, 'Standing desk');
      const others = await page.run(`budget.goals.data().people.filter((one) => !${quoted(desk.owners)}.includes(one.id)).map((one) => one.name)`);
      const unreachable = async (how) => {
        await stub(page, 'PUT', `/${desk.id}`, how);
        await stub(page, 'POST', '/settle', 'fail', true);
        await stub(page, 'GET', '/api/goals', 'fail', true);
      };
      const quiet = async () => {
        await page.until(`!document.querySelector('#sheet [aria-busy=true]') && !out_`, 'the sheet to be free');
        await page.run('said_.length = 0');
      };
      await noteToasts(page);
      await openGoal(page, desk);
      await unreachable('lost');
      await press(page, '#sheet .gl-person', others[0]);
      await marked(page, DOUBT);
      await quiet();
      await press(page, action('pause'), 'Pause');
      await marked(page, DOUBT);
      await quiet();
      await answered(page);
      await press(page, '#sheet .gl-person', others[1]);
      await page.until(`said_.includes('Not saved · Pause')`, 'the pause to be said');
      await page.until(`said_.includes('Saved · Standing desk')`, 'the first owner to be said');
      await quiet();
      expect((await now()).owners.length > desk.owners.length && (await now()).saving === desk.saving, `the server has ${quoted(await now())}`);

      // One that never got there, with a press of another kind after it.
      await page.run('budget.goals.load()');
      await quiet();
      const { owners } = await now();
      await unreachable('fail');
      await press(page, '#sheet .gl-person', others[0]);
      await marked(page, DOUBT);
      await quiet();
      await answered(page);
      await press(page, action('pause'), 'Pause');
      await page.until(`said_.includes('Not saved · Edit')`, 'the owner to be said');
      await saves(page, 'Paused');
      expect(quoted((await now()).owners) === quoted(owners), 'the owner was saved after all');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals an edit whose answer was lost, or could not be read back, ends saved', async () => {
      const page = await goalsPage(dev);
      const desk = await named(dev, 'Standing desk');
      // Saved, though nothing can be read back to show it.
      await openEdit(page, desk);
      await typeInto(page, field('name'), 'Desk');
      await stub(page, 'GET', '/api/goals', 'fail');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      expect((await title(page)) === 'Desk' && !(await count(page, '.gl-failed')), `the sheet is called ${await title(page)}`);
      // Saved, and every answer that would tell lost: in doubt, and Retry settles it.
      await press(page, action('edit'));
      await sheetWith(page, 'form.gl-edit');
      await typeInto(page, field('name'), 'Big desk');
      await stub(page, 'PUT', `/${desk.id}`, 'lost');
      await stub(page, 'POST', '/settle', 'fail', true);
      await stub(page, 'GET', '/api/goals', 'fail', true);
      await press(page, SUBMIT, 'Save');
      await marked(page, DOUBT);
      await answered(page);
      await press(page, RETRY);
      await sheetWith(page, '.gl-detail');
      expect((await title(page)) === 'Big desk' && !(await count(page, '.gl-failed')), 'Retry did not end it');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a saving that failed is tried again as it was, though the goal is drawn anew', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      await openGoal(page, washing);
      const fail = async (amount) => {
        await typeInto(page, EACH, amount);
        await stub(page, 'PUT', '/saving', 'fail');
        await press(page, KEEP);
        await marked(page);
      };
      await fail('12');
      expect((await writes(page)).length === 1, 'the saving was sent again by itself');
      await typeInto(page, EACH, '20');
      expect(!(await count(page, RETRY)), 'Retry stands beside another amount than the one that failed');
      await typeInto(page, EACH, '12');
      await press(page, RETRY);
      await saves(page, '€12');
      expect((await named(dev, 'Washing machine')).saving === 1200, 'Retry did not send what had failed');
      // Money put in from elsewhere meanwhile: the sheet is drawn again, and keeps what was typed.
      await elsewhere(page, 'POST', `/api/goals/${washing.id}/moves`, { kind: 'put-in', amount: 500, token: crypto.randomUUID() });
      await fail('20');
      await shows(page, '#sheet .gl-dhead', '€350');
      await marked(page);
      expect((await value(page, EACH)) === '20', 'what was typed is gone');
      await press(page, RETRY);
      await saves(page, '€20');
      expect((await named(dev, 'Washing machine')).saving === 2000, 'the amount shown was not the one sent');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a sign-in that ran out while something was typed says so, keeps it and offers no Retry', async () => {
      const page = await goalsPage(dev);
      const loads = page.loads;
      const said = async (what) => {
        await marked(page, DOUBT);
        await shows(page, '#sheet .gl-failed', 'Your sign-in has run out');
        expect(!(await count(page, RETRY)), `${what} offers to try again`);
        expect(page.loads === loads, `${what} loaded the page again`);
      };
      const kept = async (what, selector, words) => {
        await said(what);
        expect((await value(page, selector)) === words, `${what} lost what was typed`);
      };
      const close = async () => {
        await closeSheet(page);
      };
      await stub(page, 'POST', '/api/goals/plan', 'expired', true);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await page.until(`sent_.some(([, path]) => path.endsWith('/plan'))`, 'the guess to be asked for');
      await typeInto(page, '#sheet input[name=price]', '200');
      await shows(page, SUBMIT, 'Add, and save');
      const expired = async (end, method = 'POST') => {
        await stub(page, method, end, 'expired');
        await stub(page, 'POST', '/settle', 'expired', true);
      };
      await expired('/api/goals');
      await press(page, SUBMIT);
      await kept('a new goal', '#sheet input[name=name]', 'Tent');
      await answered(page);
      await close();

      const desk = await named(dev, 'Standing desk');
      await openEdit(page, desk);
      await typeInto(page, field('name'), 'Desk');
      await expired(`/${desk.id}`, 'PUT');
      await press(page, SUBMIT, 'Save');
      await kept('an edit', field('name'), 'Desk');
      await answered(page);
      await close();

      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '30');
      await expired('/moves');
      await press(page, SUBMIT);
      await kept('an amount', AMOUNT, '30');
      await answered(page);
      await close();

      await openAmount(page, desk, 'put');
      await press(page, '#sheet .gl-chip', '¼');
      const quarter = await value(page, AMOUNT);
      await expired('/moves');
      await press(page, SUBMIT);
      await kept('an amount picked with no key', AMOUNT, quarter);
      await answered(page);
      await close();

      await openGoal(page, desk);
      await typeInto(page, EACH, '7');
      await expired('/saving', 'PUT');
      await press(page, KEEP);
      await kept('the planner', EACH, '7');
      await answered(page);

      await press(page, action('bought'));
      await sheetWith(page, '.gl-pick input');
      await press(page, `${PURCHASES}:nth-of-type(2)`);
      await expired('/bought', 'PUT');
      await press(page, SUBMIT, 'Bought');
      await said('marking it bought');
      expect(await page.run(`document.querySelectorAll('#sheet .gl-pick input')[1].checked`), 'the purchase picked is gone');
      await answered(page);
      await close();

      await openGoal(page, desk);
      // With nothing typed it says so too: a write never loads the page.
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await expired(`/${desk.id}`, 'DELETE');
      await press(page, '#sheet .btn.danger');
      await said('removing');
      expect(!!(await named(dev, 'Standing desk')), 'it was removed');
      await finished(page);
    });
  });

  // ---- steps from a goal, drafts, and what a lower price gives back

  await household('goals-usual', async (dev) => {
    await check('goals a step from a goal leads back to the goal, by Close, Escape, the shade, a pull down and the browser’s Back', async () => {
      const page = await goalsPage(dev, computer);
      const washing = await named(dev, 'Washing machine');
      await openGoal(page, washing);
      for (const [name, has] of [['put', 'form.gl-amtform'], ['out', 'form.gl-amtform'], ['edit', 'form.gl-edit'], ['bought', '.gl-buy'], ['remove', '.btn.danger']]) {
        for (const how of ['Close', 'Escape', 'the shade', 'a pull down', 'Back']) {
          await press(page, action(name));
          await sheetWith(page, has);
          if (how === 'Close') await press(page, '#sheet .shut');
          else if (how === 'Escape') await pressKey(page, 'Escape');
          else if (how === 'a pull down') await page.run(`budget.drop(300, 0)`);
          else if (how === 'Back') await page.run('history.back()');
          else {
            const { x, y } = await page.run(`(({ left, top }) => ({ x: left + 12, y: top + 12 }))(document.querySelector('#sheet .dim').getBoundingClientRect())`);
            await clickAt(page, x, y);
          }
          await still(page);
          await page.until(`!!document.querySelector('#sheet:not([hidden]) .panel:not([data-leaving]) .gl-detail')`, `${how} from ${name} to lead back to the goal`);
          expect((await title(page)) === 'Washing machine', `${how} from ${name} led to ${await title(page)}`);
        }
      }
      expect((await writes(page)).length === 0, 'looking at the steps wrote something');
      await closeSheet(page);
      await finished(page);
    });

    await check('goals Put in and Take out open empty, and move nothing until an amount is given', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      for (const [which, words] of [['put', 'Put in'], ['out', 'Take out']]) {
        await openAmount(page, washing, which);
        expect((await value(page, AMOUNT)) === '', `${words} opens filled with ${await value(page, AMOUNT)}`);
        expect(await page.run(`document.querySelector('${SUBMIT}').disabled && document.activeElement?.name === 'amount'`), `${words} can be pressed with no amount, or the field is not focused`);
        await closeSheet(page);
      }
      expect((await writes(page)).length === 0, 'something was moved');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a new goal plans nothing before it has a price, and is kept when closed half filled', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      expect(!(await page.run(`!!byText_('#sheet .gl-planner', '')`)) && !(await page.run(`!!byText_('#sheet .gl-ways', '')`)), 'there is a plan before a price');
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=note]', 'for two');
      await closeSheet(page);
      await newGoal(page);
      expect((await value(page, '#sheet input[name=name]')) === 'Tent' && (await value(page, '#sheet input[name=note]')) === 'for two', 'what was typed is gone');
      await press(page, '#sheet button', 'Start over');
      await page.until(`document.querySelector('#sheet input[name=name]')?.value === ''`, 'an empty form');
      await closeSheet(page);
      await finished(page);
    });
  });

  // Washing machine holds €345 of €520.
  const lowerPrice = async (page, dev, price) => {
    const washing = await named(dev, 'Washing machine');
    await openEdit(page, washing);
    await typeInto(page, field('price'), price);
    return washing;
  };

  await household('goals-usual', async (dev) => {
    await check('goals a price below what is saved says what goes back to Extra, and says it again once saved', async () => {
      const page = await goalsPage(dev);
      const { extra } = await server(dev);
      await lowerPrice(page, dev, '100');
      await shows(page, '#sheet .gl-surplus', '€245 goes back to Extra');
      expect((await writes(page)).length === 0, 'saying it moved something');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      await toastIs(page, 'Saved · Washing machine · €245 back to Extra');
      const [[, , sent]] = await writes(page);
      expect(sent.wasSaved === 34500 && (await server(dev)).extra === extra + 24500, `sent ${quoted(sent)}`);
      await closeSheet(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a price raised is sent with what is saved, which may have grown by then', async () => {
      const page = await goalsPage(dev);
      await lowerPrice(page, dev, '600');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      const [[, , sent]] = await writes(page);
      expect(sent.wasSaved === 34500, `sent ${quoted(sent)}`);
      await closeSheet(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a lower price refused as money moved meanwhile keeps what was typed and says the new sum', async () => {
      const page = await goalsPage(dev);
      const washing = await lowerPrice(page, dev, '100');
      await elsewhere(page, 'POST', `/api/goals/${washing.id}/moves`, { kind: 'take-out', amount: 4500, token: crypto.randomUUID() });
      await press(page, SUBMIT, 'Save');
      await marked(page);
      await shows(page, '#sheet .gl-surplus', '€200 goes back to Extra');
      expect((await value(page, field('price'))) === '100' && (await named(dev, 'Washing machine')).price === 52000, 'what was typed is gone, or it was saved');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      await toastIs(page, 'Saved · Washing machine · €200 back to Extra');
      expect((await named(dev, 'Washing machine')).saved === 10000, 'the goal does not hold its price');
      await closeSheet(page);
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a lower price whose answer was lost gives the money back once, and still says how much', async () => {
      const page = await goalsPage(dev);
      const { extra } = await server(dev);
      await lowerPrice(page, dev, '100');
      await stub(page, 'PUT', `/${(await named(dev, 'Washing machine')).id}`, 'lost');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      await toastIs(page, 'Saved · Washing machine · €245 back to Extra');
      expect((await server(dev)).extra === extra + 24500, 'the money did not come back once');
      await closeSheet(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals an amount reads as it was typed, in whatever currency it is shown', async () => {
      const page = await goalsPage(dev);
      // What was typed is kept in the bank's cents, and shown from those.
      for (const [name, typed, rate, decimals] of [['$25.75', 2575, 1.08, 2], ['$49.99', 4999, 1.08, 2], ['¥12,345', 12345, 165, 0], ['₸120,000', 120000, 600, 0], ['₸2,000', 2000, 600, 0]]) {
        const read = await page.run(`(() => {
          const rate = { rate: ${rate}, to: { decimals: ${decimals} }, from: { decimals: 2 } };
          const cent = (rate.rate * 10 ** ${decimals}) / 100;
          return kit.even(Math.round(Math.round(${typed} / cent) * cent), rate);
        })()`);
        expect(read === typed, `${name} reads ${read}`);
      }
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals the rest of a price and what an all-saved goal holds read in tenge as the price does', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Sofa');
      await typeInto(page, '#sheet input[name=price]', '60250');
      await press(page, '#sheet .gl-ways label', 'Each week');
      await shows(page, SUBMIT, 'Add, and save');
      await press(page, SUBMIT);
      await sheetGone(page);
      const sofa = await named(dev, 'Sofa');
      await elsewhere(page, 'PUT', `/api/goals/${sofa.id}/saving`, { amount: 0, currency: 'KZT' });
      await page.run('budget.goals.load()');
      await shows(page, `.gl-card[data-goal="${sofa.id}"] .gl-fix`, 'Put in ₸60,250');
      await openGoal(page, sofa);
      await shows(page, '#sheet .gl-rest-in', 'Put in ₸60,250 from Extra');
      await press(page, '#sheet .gl-rest-in');
      await later(page);
      const held = await named(dev, 'Sofa');
      expect(held.saved === sofa.price, `it holds ${held.saved}, not ${sofa.price}`);
      await openGoal(page, sofa);
      expect((await text(page, '#sheet .gl-dfig')) === '₸60,250 of ₸60,250', `it reads ${await text(page, '#sheet .gl-dfig')}`);
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals the amounts to start from read in tenge as the price and the field beside them do', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      // A price that does not come back from the bank's cents as it was typed, at whatever rate this household has.
      const price = await page.run(`(() => {
        const cent = budget.goals.data().rate.rate / 100;
        for (let at = 1000; ; at += 10) if (Math.round(Math.round(at / cent) * cent) !== at) return at;
      })()`);
      const told = `₸${price.toLocaleString('en-IE')}`;
      await typeInto(page, '#sheet input[name=price]', String(price));
      await press(page, '#sheet .gl-ways label', 'Each week');
      const chips = () => page.run(`[...document.querySelectorAll('#sheet .gl-presets button b')].map((b) => b.textContent)`);
      // Those of this price, which the server works out.
      await page.until(`document.querySelector('#sheet .gl-presets').textContent.endsWith('Fast${told}')`, 'the amounts for the price');
      expect((await chips()).at(-1) === told, `the amounts to start from are ${await chips()}`);
      await press(page, '#sheet .gl-presets button', 'Fast');
      const easy = (await chips()).at(-1);
      expect(`₸${await value(page, EACH)}` === easy, `the field holds ${await value(page, EACH)}, beside ${easy}`);
      await press(page, SUBMIT);
      await sheetGone(page);
      await openGoal(page, await named(dev, 'Lamp'));
      const pressed = await page.run(`document.querySelector('#sheet .gl-presets button[aria-pressed=true] b')?.textContent`);
      expect(`₸${await value(page, EACH)}` === pressed, `the field holds ${await value(page, EACH)}, beside ${pressed}`);
      expect((await chips()).at(-1) === told, `the amounts to start from are ${await chips()}`);
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals a new goal’s button names the amount the field holds, and that is what is saved', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Kettle');
      const differ = [];
      const compare = async (at) => {
        const field = `₸${await value(page, EACH)}`;
        const button = await text(page, SUBMIT);
        if (!button.includes(`save ${field} a `)) differ.push(`${at}: the field holds ${field}, the button says ${button}`);
      };
      for (const price of [5010, 9990, 1000]) {
        await typeInto(page, '#sheet input[name=price]', String(price));
        if (price === 5010) await press(page, '#sheet .gl-ways label', 'Each week');
        // The server works out the amounts for a price, and the last is all of so small a one.
        const told = `Fast₸${price.toLocaleString('en-IE')}`;
        await page.until(`document.querySelector('#sheet .gl-presets').textContent.endsWith('${told}')`, told);
        for (const place of [200, 500, 800]) {
          await page.run(`(() => {
            const range = document.querySelector('#sheet .gl-range');
            range.value = ${place};
            range.dispatchEvent(new Event('input', { bubbles: true }));
          })()`);
          await compare(`${price} at ${place}`);
        }
        for (const kind of ['Easy', 'Fast']) {
          await press(page, '#sheet .gl-presets button', kind);
          await compare(`${price}, ${kind}`);
        }
      }
      expect(!differ.length, differ.join('; '));
      const shown = await value(page, EACH);
      await press(page, SUBMIT);
      await sheetGone(page);
      const kettle = await named(dev, 'Kettle');
      expect(kettle.saving === kettle.price, `it saves ${kettle.saving} of ${kettle.price} each week`);
      await openGoal(page, kettle);
      expect((await value(page, EACH)) === shown, `saved, the field holds ${await value(page, EACH)}, and held ${shown}`);
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals money put in reads in tenge as it was typed, on the chips and in the history too', async () => {
      const page = await goalsPage(dev);
      const goal = (await server(dev)).goals.find((g) => g.state !== 'bought' && !g.saved);
      await openAmount(page, goal, 'put');
      await typeInto(page, AMOUNT, '10000');
      await press(page, SUBMIT);
      await sheetWith(page, '.gl-detail');
      await shows(page, '#sheet .gl-dhead', '₸10,000 of');
      await shows(page, '#sheet .gl-hrow', '+₸10,000');
      await press(page, action('out'));
      await sheetWith(page, 'form.gl-amtform');
      await shows(page, '#sheet .gl-chips', 'All ₸10,000');
      await shows(page, '#sheet .gl-chips', '½ ₸5,000');
      await press(page, '#sheet .gl-chip', 'All');
      await press(page, SUBMIT);
      await sheetWith(page, '.gl-detail');
      expect((await server(dev)).goals.find((g) => g.id === goal.id).saved === 0, 'taking all out left some behind');
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals a lower price in tenge gives back what it said it would, and the goal holds that price', async () => {
      const page = await goalsPage(dev);
      const goal = (await server(dev)).goals.find((g) => g.state !== 'bought' && !g.saved);
      await openAmount(page, goal, 'put');
      await typeInto(page, AMOUNT, '10000');
      await press(page, SUBMIT);
      await sheetWith(page, '.gl-detail');
      await press(page, action('edit'));
      await sheetWith(page, 'form.gl-edit');
      await typeInto(page, field('price'), '5000');
      // Cents do not come in whole tenge, so what goes back is the server's figure, said the same beforehand and after.
      await page.until(`!!document.querySelector('#sheet .gl-surplus:not([hidden])')`, 'what goes back');
      const said = (await text(page, '#sheet .gl-surplus')).replace(' goes back to Extra', '');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      await page.until(`document.getElementById('toast').textContent.startsWith('Saved')`, 'the save to be said');
      expect((await toast(page)) === `Saved · ${goal.name} · ${said} back to Extra`, `it says ${await toast(page)}, not ${said}`);
      await shows(page, '#sheet .gl-dhead', '₸5,000 of ₸5,000');
      await finished(page);
    });
  });

  await household('goals-never', async (dev) => {
    await check('goals a finish years off is told at the top by its month and year', async () => {
      const page = await goalsPage(dev);
      const lines = await text(page, '.gl-figures .gl-lines');
      expect(/finish by \w{3,4} \d{4}/i.test(lines), `it reads ${lines}`);
      await finished(page);
    });
  });

  // As the server would answer with this rate and these figures, where a round figure stands for the same cents.
  async function putInAll(page, dev, rate, extra, price, saved) {
    const goal = (await server(dev)).goals.find((g) => g.state !== 'bought' && !g.saved);
    // Made here, as the page is handed a function's words and nothing this file holds.
    const answered = new Function('body', `
      body.rate.rate = ${rate};
      body.extra = ${extra};
      Object.assign(body.goals.find((g) => g.id === ${goal.id}), { price: ${price}, saved: ${saved} });
    `);
    await stub(page, 'GET', '/api/goals', answered, true);
    await page.run('budget.goals.load()');
    await openAmount(page, goal, 'put');
    await press(page, '#sheet .gl-chip', 'All');
  }

  await household('goals-kzt', async (dev) => {
    await check('goals All on Put in sends the whole rest, not the round figure it reads as', async () => {
      const page = await goalsPage(dev);
      // A cent worth 1.08 of what is shown: 291 reads 290, which is the rest of a price that a cent may be short of.
      await putInAll(page, dev, 108, 100000, 1000, 709);
      await stub(page, 'POST', '/moves', 'fail');
      await press(page, SUBMIT);
      await page.until(`!!document.querySelector('#sheet .gl-failed')`, 'the save to be out');
      const sent = (await writes(page)).at(-1)[2];
      expect(sent.amount === 291, `it sent ${sent.amount}`);
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals putting all of Extra in leaves nothing of it in tenge', async () => {
      const page = await goalsPage(dev);
      await putInAll(page, dev, 500, 274461, 900000, 0);
      const said = await text(page, '#sheet .gl-flow');
      expect(said === 'Extra ₸274,460 → ₸0', `it reads ${said}`);
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals a price and a weekly amount typed in tenge read back as typed, and left alone are sent as shown', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Sofa');
      await typeInto(page, '#sheet input[name=price]', '120000');
      await press(page, '#sheet .gl-ways label', 'Each week');
      await shows(page, SUBMIT, 'Add, and save');
      await typeInto(page, EACH, '2000');
      await press(page, SUBMIT);
      await sheetGone(page);
      const sofa = await named(dev, 'Sofa');
      await shows(page, `.gl-card[data-goal="${sofa.id}"]`, '₸120,000');
      await openGoal(page, sofa);
      await shows(page, '#sheet .gl-dhead', 'of ₸120,000');
      expect((await value(page, EACH)) === '2,000', `it saves ${await value(page, EACH)}`);
      await press(page, action('edit'));
      await sheetWith(page, 'form.gl-edit');
      expect((await value(page, field('price'))) === '120,000', `the price reads ${await value(page, field('price'))}`);
      await typeInto(page, field('note'), 'grey');
      await press(page, SUBMIT, 'Save');
      await sheetWith(page, '.gl-detail');
      const sent = (await writes(page)).at(-1)[2];
      expect(sent.price === sofa.price && !('wasSaved' in sent), `a price left alone was sent as ${sent.price}, not ${sofa.price}`);
      await closeSheet(page);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a paused goal says so, and gives no day it would finish', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      await openGoal(page, washing);
      await press(page, action('pause'), 'Pause');
      await saves(page, 'Paused');
      expect((await text(page, '#sheet .gl-fin')) === 'Finish Paused', `it reads ${await text(page, '#sheet .gl-fin')}`);
      await closeSheet(page);
      await finished(page);
    });
  });

  // ---- fields that cannot be saved

  await household('goals-usual', async (dev) => {
    await check('goals a field that cannot be read, is too large or holds a passed day is marked, and nothing is written', async () => {
      const page = await goalsPage(dev);
      const kept = async (what, selector, words) => {
        await page.until(`document.querySelector(${quoted(selector)}).getAttribute('aria-invalid') === 'true'`, `${what} to be marked`);
        // Put in is off while there is no amount to move, so only Enter is left to try.
        if (await page.run(`document.querySelector('${SUBMIT}').disabled`)) await enter(page);
        else await press(page, SUBMIT);
        await page.settled();
        expect((await value(page, selector)) === words && (await writes(page)).length === 0, `${what} became ${await value(page, selector)}, with ${quoted(await writes(page))} written`);
      };
      const close = async () => {
        await closeSheet(page);
      };
      // Read as fewer decimals, 1.500 would be saved as a thousandth of what was meant.
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Tent');
      await typeInto(page, '#sheet input[name=price]', '1.500');
      await kept('a price with three decimals', '#sheet input[name=price]', '1.500');
      await typeInto(page, '#sheet input[name=price]', '99999999999');
      await kept('a price past the most', '#sheet input[name=price]', '99,999,999,999');
      await close();

      const desk = await named(dev, 'Standing desk');
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '1.500');
      await kept('an amount with three decimals', AMOUNT, '1.500');
      await close();

      await openGoal(page, desk);
      await typeInto(page, EACH, '1.500');
      await page.until(`document.querySelector('${EACH}').getAttribute('aria-invalid') === 'true'`, 'the amount each week to be marked');
      await enter(page);
      await page.settled();
      expect(!(await page.run(`!!byText_('${KEEP}', '')`)) && (await writes(page)).length === 0, `a saving that cannot be read is offered or written`);
      await finished(page);
    });
  });

  // The household with no room has €112.40 of extra.
  const putFromExtra = async (dev, page) => {
    await newGoal(page);
    await typeInto(page, '#sheet input[name=name]', 'Tent');
    await typeInto(page, '#sheet input[name=price]', '500');
    await shows(page, SUBMIT, 'Add');
    await typeInto(page, '#sheet input[name=first]', '100');
    await shows(page, SUBMIT, 'Add, and put in €100');
    return named(dev, 'Standing desk');
  };

  await household('goals-full', async (dev) => {
    await check('goals a new goal refused for money gone elsewhere says Up to what is left', async () => {
      const page = await goalsPage(dev);
      const desk = await putFromExtra(dev, page);
      await putElsewhere(page, desk, 8000);
      await press(page, SUBMIT);
      await marked(page);
      // The sheet's own button: the mark's Retry submits too.
      await shows(page, '#sheet .gl-add .btn.main', 'Add, and put in €32.40');
      expect((await value(page, '#sheet input[name=first]')) === '32.40', `the field holds ${await value(page, '#sheet input[name=first]')}`);
      expect((await text(page, '#sheet .gl-fromextra .gl-lab')) === 'Up to €32.40', `the label reads ${await text(page, '#sheet .gl-fromextra .gl-lab')}`);
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals Retry goes once the sheet would send something else than what was tried', async () => {
      const page = await goalsPage(dev, computer);
      const desk = await named(dev, 'Standing desk');
      const { extra } = await server(dev);
      // Refused for money gone elsewhere, a buy has nothing left to say but a saving nobody chose.
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      await typeInto(page, '#sheet input[name=price]', '100');
      await shows(page, SUBMIT, 'Add, and put in');
      await putElsewhere(page, desk, extra - 8000);
      await enter(page);
      await marked(page);
      await shows(page, '#sheet .gl-add > .btn.main', 'Add, and save');
      await noRetry(page);
      expect(!(await named(dev, 'Lamp')), 'it was added all the same');
      await closeSheet(page);

      // Shown on the field and the button, less than was tried is not the same again.
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '70');
      await putElsewhere(page, desk, 3000);
      await enter(page);
      await shows(page, '#sheet .gl-amtform > .btn.main', 'Put in €50');
      await noRetry(page);
      await closeSheet(page);

      // A saving cut to the room that others left.
      const washing = await named(dev, 'Washing machine');
      await openGoal(page, washing);
      await typeInto(page, EACH, '100');
      await addGoal(page, 'Piano', 500000, 10000);
      await stub(page, 'PUT', '/saving', 'fail');
      await enter(page);
      await marked(page);
      await shows(page, '#sheet .gl-planner', 'Up to');
      await noRetry(page);
      expect((await named(dev, 'Washing machine')).saving === washing.saving, 'the saving was changed');
      await finished(page, ['409']);
    });
  });

  // A new goal that did not reach the server, closed again.
  async function unsent(page, name, price, amount) {
    await newGoal(page);
    await typeInto(page, '#sheet input[name=name]', name);
    await typeInto(page, '#sheet input[name=price]', price);
    await shows(page, SUBMIT, amount ? 'Add, and save' : 'Add, and put in');
    if (amount) {
      await typeInto(page, EACH, amount);
      await shows(page, SUBMIT, `€${amount} a week`);
    }
    await stub(page, 'POST', '/api/goals', 'fail');
    await press(page, SUBMIT);
    await marked(page);
    await closeSheet(page);
  }
  const tokens = async (page, name) =>
    (await writes(page)).filter(([, path, body]) => path === '/api/goals' && body.name === name).map(([, , body]) => body.token);

  await household('goals-usual', async (dev) => {
    await check('goals a new goal shown again no longer offers a buy that Extra stopped covering', async () => {
      const page = await goalsPage(dev);
      await unsent(page, 'Lamp', '100');
      await putElsewhere(page, await named(dev, 'Standing desk'), 10000);
      await page.run('budget.goals.load()');
      await press(page, '[data-key=new]');
      await shows(page, '#sheet .gl-add .btn.main', 'Add, and save');
      expect(!(await page.run(`!!byText_('#sheet .gl-ways, #sheet .gl-extrarow', '')`)), 'buying at once is still offered');
      expect((await value(page, '#sheet input[name=name]')) === 'Lamp', 'what was typed is gone');
      await press(page, '#sheet .gl-add .btn.main');
      await saveEnded(page);
      const lamp = await named(dev, 'Lamp');
      expect(lamp.saved === 0 && lamp.saving > 0, `the server has ${quoted([lamp.saved, lamp.saving])}`);
      expect(new Set(await tokens(page, 'Lamp')).size === 2, `the tries went with the tokens ${quoted(await tokens(page, 'Lamp'))}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a new goal shown again cuts its saving to the room there now is', async () => {
      const page = await goalsPage(dev);
      await unsent(page, 'Tent', '3000', '100');
      // Of a room of €135, this leaves €35.
      await addGoal(page, 'Piano', 500000, 10000);
      await page.run('budget.goals.load()');
      await press(page, '[data-key=new]');
      await shows(page, '#sheet .gl-planner', 'Up to €35');
      expect((await value(page, EACH)) === '35', `the field holds ${await value(page, EACH)}`);
      await shows(page, '#sheet .gl-add .btn.main', '€35 a week');
      await noRetry(page);
      await press(page, SUBMIT);
      await saveEnded(page);
      const tent = await named(dev, 'Tent');
      expect(tent.saving === 3500, `the server has ${tent.saving}`);
      expect(new Set(await tokens(page, 'Tent')).size === 2, `the tries went with the tokens ${quoted(await tokens(page, 'Tent'))}`);
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a new goal shown again once the room has gone takes money from Extra, and saves from the budget again once it is back', async () => {
      const page = await goalsPage(dev);
      const show = async () => {
        await page.run('budget.goals.load()');
        await press(page, '[data-key=new]');
        await sheetWith(page, 'form.gl-add');
      };
      await unsent(page, 'Tent', '3000', '100');
      const { room } = await server(dev);
      await addGoal(page, 'Piano', 5000000, room);
      await show();
      await shows(page, '#sheet .gl-fromextra', 'Each week · Up to €0');
      expect((await count(page, '#sheet input[name=saving]')) === 0 && (await count(page, TARGET)) === 1, 'it still plans a saving, or has no date');
      await shows(page, '#sheet .gl-add > .btn.main', 'Add');
      await noRetry(page);

      await closeSheet(page);
      await elsewhere(page, 'PUT', `/api/goals/${(await named(dev, 'Piano')).id}/saving`, { amount: 0 });
      await show();
      await shows(page, '#sheet .gl-add > .btn.main', '€100 a week');
      expect((await count(page, '#sheet .gl-fromextra')) === 0 && (await count(page, RETRY)) === 1, 'the saving asked for is not back as it was');

      // Gone again while the sheet is up: the refusal says so, and money can still go in.
      await elsewhere(page, 'PUT', `/api/goals/${(await named(dev, 'Piano')).id}/saving`, { amount: room });
      await press(page, SUBMIT);
      await shows(page, '#sheet .gl-fromextra', 'Each week · Up to €0');
      await noRetry(page);
      await typeInto(page, '#sheet input[name=first]', '20');
      await shows(page, '#sheet .gl-add > .btn.main', 'Add, and put in €20');
      await press(page, '#sheet .gl-add > .btn.main');
      await saveEnded(page);
      const tent = await named(dev, 'Tent');
      expect(tent.saved === 2000 && tent.saving === 0, `the server has ${quoted([tent.saved, tent.saving])}`);
      await finished(page, ['409']);
    });
  });

  await household('goals-full', async (dev) => {
    await check('goals an amount typed to put in comes back once Extra has it again', async () => {
      const page = await goalsPage(dev);
      const FIRST = '#sheet input[name=first]';
      const desk = await putFromExtra(dev, page);
      await stub(page, 'POST', '/api/goals', 'fail');
      await press(page, SUBMIT);
      await marked(page);
      const again = async () => {
        await closeSheet(page);
        await page.run('budget.goals.load()');
        await newGoal(page);
      };
      const { extra } = await server(dev);
      await putElsewhere(page, desk, extra);
      await again();
      await shows(page, '#sheet .gl-fromextra', 'Up to €0');
      expect((await value(page, FIRST)) === '0', `the field holds ${await value(page, FIRST)}`);
      await noRetry(page);
      await elsewhere(page, 'POST', `/api/goals/${desk.id}/moves`, { kind: 'take-out', amount: extra, token: crypto.randomUUID() });
      await again();
      await shows(page, '#sheet .gl-add > .btn.main', 'Add, and put in €100');
      expect((await value(page, FIRST)) === '100' && !(await text(page, '#sheet .gl-fromextra .gl-lab')).startsWith('Up to'), `the field holds ${await value(page, FIRST)}`);
      await press(page, RETRY);
      await saveEnded(page);
      expect((await named(dev, 'Tent')).saved === 10000, 'it did not go in');

      // The same on a goal's own sheet.
      await openAmount(page, desk, 'put');
      await typeInto(page, AMOUNT, '10');
      const left = (await server(dev)).extra;
      await putElsewhere(page, desk, left);
      await press(page, SUBMIT);
      await shows(page, '#sheet .gl-upto', 'Up to €0');
      await noRetry(page);
      await elsewhere(page, 'POST', `/api/goals/${desk.id}/moves`, { kind: 'take-out', amount: left, token: crypto.randomUUID() });
      await page.run('budget.goals.load()');
      await press(page, '#sheet .gl-amtform > .btn.main');
      await shows(page, '#sheet .gl-amtform > .btn.main', 'Put in €10');
      expect((await value(page, AMOUNT)) === '10.00' && (await server(dev)).extra === left, 'it was sent before it was shown, or is gone');
      await press(page, SUBMIT);
      await saveEnded(page);
      expect((await server(dev)).extra === left - 1000, 'it did not go in');
      await finished(page, ['409']);
    });
  });

  // ---- a new goal that has not been saved yet

  await household('goals-usual', async (dev) => {
    await check('goals a new goal whose save has not held is kept until it is saved or started over', async () => {
      const page = await goalsPage(dev);
      await elsewhere(page, 'POST', '/api/categories', { name: 'Hobbies', icon: 'drop' });
      await page.run('budget.goals.load()');
      const fill = async (name, price) => {
        await newGoal(page);
        await typeInto(page, '#sheet input[name=name]', name);
        await typeInto(page, '#sheet input[name=price]', price);
        await shows(page, SUBMIT, 'Add, and save');
      };
      const added = async (name) => (await server(dev)).goals.filter((g) => g.name === name);

      await fill('Tent', '200');
      await typeInto(page, '#sheet input[name=note]', 'for two');
      await stub(page, 'POST', '/api/goals', 'hold');
      await press(page, SUBMIT);
      await page.until(`held_.length === 1`, 'the save to be out');
      await closeSheet(page);
      await page.run('held_[0].stop()');
      await page.until(notSavedToast, 'it to fail');
      await newGoal(page);
      const [name, price, note] = [await value(page, '#sheet input[name=name]'), await value(page, '#sheet input[name=price]'), await value(page, '#sheet input[name=note]')];
      expect(name === 'Tent' && price === '200' && note === 'for two', `New goal shows ${quoted([name, price, note])}`);
      await press(page, RETRY);
      await saveEnded(page);
      const tokens = (await writes(page)).filter(([method, path]) => method === 'POST' && path === '/api/goals').map(([, , body]) => body.token);
      expect(tokens.length === 2 && new Set(tokens).size === 2, `the tries went with the tokens ${quoted(tokens)}`);
      expect((await added('Tent')).length === 1, 'the goal was not added once');

      await fill('Lamp', '3000');
      await stub(page, 'POST', '/api/goals', 'fail');
      await press(page, SUBMIT);
      await marked(page);
      await closeSheet(page);
      await newGoal(page);
      await press(page, '#sheet .gl-over');
      await page.until(`document.querySelector('#sheet input[name=name]')?.value === ''`, 'it to start over');
      expect((await value(page, '#sheet input[name=price]')) === '' && !(await count(page, '#sheet .gl-failed')), 'the old draft is still there');
      await closeSheet(page);

      // A category removed while the sheet is up is refused once, and no longer offered.
      const hobbies = (await server(dev)).categories.find((c) => c.name === 'Hobbies').id;
      await fill('Kayak', '200');
      await press(page, '#sheet .gl-cat');
      await press(page, '#sheet .gl-cats label[title=Hobbies]');
      await elsewhere(page, 'DELETE', `/api/categories/${hobbies}`);
      await press(page, SUBMIT);
      await marked(page);
      await page.until(`!document.querySelector('#sheet .gl-cats label[title=Hobbies]')`, 'the removed category to be offered no more');
      await press(page, RETRY);
      await saveEnded(page);
      expect((await added('Kayak')).length === 1 && (await added('Lamp')).length === 0, 'the goals added are not the ones asked for');
      await finished(page, ['400']);
    });
  });

  // ---- the amounts offered to start from

  for (const [state, name] of [['goals-kzt', 'Weekend in Almaty'], ['goals-usual', 'Standing desk']]) {
    await household(state, async (dev) => {
      await check(`goals each amount offered to start from stays marked once saved, in ${state.slice(6)}`, async () => {
        const page = await goalsPage(dev);
        await openGoal(page, await named(dev, name));
        for (const kind of ['Easy', 'Balanced', 'Fast']) {
          await press(page, '#sheet .gl-presets button', kind);
          if (await page.run(`!!byText_('${KEEP}', '')`)) {
            const before = (await writes(page)).length;
            await press(page, KEEP);
            await page.until(`sent_.length > ${before} && !document.querySelector('#sheet [aria-busy]')`, `${kind} to be saved`);
          }
          await page.settled();
          const marked = await page.run(`[...document.querySelectorAll('#sheet .gl-presets button[aria-pressed=true] span')].map((s) => s.textContent).join()`);
          expect(marked === kind && !(await page.run(`!!byText_('${KEEP}', '')`)), `${kind} was saved, and ${marked || 'none'} is marked`);
          // Picked again, it changes nothing.
          await press(page, '#sheet .gl-presets button', kind);
          expect(!(await page.run(`!!byText_('${KEEP}', '')`)), `${kind}, saved already, is offered as a change`);
        }
        await finished(page);
      });
    });
  }

  // ---- what someone else did while a sheet was up

  await household('goals-usual', async (dev) => {
    await check('goals what someone else saved meanwhile is kept by saving, pause, owners, bought and remove', async () => {
      const page = await goalsPage(dev);
      const now = (name) => named(dev, name);
      const close = async () => {
        await closeSheet(page);
      };
      const each = (goal, amount) => elsewhere(page, 'PUT', `/api/goals/${goal.id}/saving`, { amount });
      const refused = (what, mark) => page.until(`!!document.querySelector('#sheet .gl-failed') && !!document.querySelector('#sheet ${mark}')`, `${what} to be refused and marked`);
      const [washing, desk, trip] = [await now('Washing machine'), await now('Standing desk'), await now('Summer trip')];

      // Others take the room a new saving was planned with: what is said is what is saved.
      await openGoal(page, trip);
      await typeInto(page, EACH, '50');
      await each(washing, 10000);
      await press(page, KEEP);
      await page.until(`document.getElementById('toast').textContent.startsWith('Summer trip · Up to')`, 'less than asked to be said');
      expect((await now('Summer trip')).saving < 5000, 'the room was not taken');
      await close();

      await openGoal(page, washing);
      await each(washing, 1500);
      await press(page, action('pause'), 'Pause');
      await refused('a pause', '.gl-pair .gl-side:first-child .gl-took');
      expect((await now('Washing machine')).saving === 1500, 'the pause took the place of their amount');
      await typeInto(page, EACH, '20');
      await each(washing, 1200);
      await press(page, KEEP);
      await refused('a saving', '.gl-pair .gl-side:first-child .gl-took');
      expect((await now('Washing machine')).saving === 1200, 'the saving took the place of theirs');

      const details = (g) => ({ name: g.name, price: g.price, target: g.target, category: g.category, note: g.note, owners: g.owners });
      const before = await now('Washing machine');
      const people = (await server(dev)).people;
      const id = (name) => people.find((p) => p.name === name).id;
      await elsewhere(page, 'PUT', `/api/goals/${washing.id}`, { ...details(before), owners: [id('Alex'), id('Jamie')], was: details(before) });
      await press(page, '#sheet .gl-person', 'Jamie');
      await refused('an owner', '[data-section=Owners] .gl-took');
      expect(quoted((await now('Washing machine')).owners) === quoted([id('Alex'), id('Jamie')]), 'the owners went back to what this page had');

      await press(page, action('bought'));
      await sheetWith(page, '.gl-pick input');
      const [, theirs] = await page.run(`[...document.querySelectorAll('#sheet .gl-pick input')].map((i) => i.value)`);
      const state = (await now('Washing machine')).state;
      await elsewhere(page, 'PUT', `/api/goals/${washing.id}/bought`, { purchase: theirs, was: { state, purchase: '' } });
      await press(page, `${PURCHASES}:nth-of-type(3)`);
      await press(page, SUBMIT, 'Bought');
      await refused('a purchase', '.gl-pick .gl-changed');
      expect((await now('Washing machine')).purchase === theirs, 'their purchase was replaced');
      await close();

      const { extra } = await server(dev);
      await openGoal(page, desk);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await hush(page);
      await stub(page, 'DELETE', `/${desk.id}`, 'fail');
      await press(page, '#sheet .btn.danger');
      await marked(page);
      expect((await count(page, '.gl-failed')) === 1 && (await toast(page)) === '', `the failure is said twice: ${await toast(page)}`);
      await putElsewhere(page, desk, 500);
      await press(page, RETRY);
      await page.until(`document.querySelector('#sheet .sheet-body')?.textContent.includes('€125')`, 'to be asked again, with what would go back now');
      expect(!!(await now('Standing desk')) && (await count(page, '.gl-failed')) === 1, 'it was removed without being asked again');
      await press(page, '#sheet .btn.danger');
      await sheetGone(page);
      expect(!(await now('Standing desk')) && (await server(dev)).extra === extra + 12000, 'the money did not come back');
      await finished(page, ['409']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a goal removed elsewhere closes its edit, put in, take out and bought sheets, saying so', async () => {
      const page = await mainPage(dev);
      const sheets = [
        ['Edited', 'edit', 'form.gl-edit'],
        ['Filled', 'put', 'form.gl-amtform'],
        ['Emptied', 'out', 'form.gl-amtform'],
        ['Sold', 'bought', '.gl-pick input'],
      ];
      for (const [name] of sheets) await addGoal(page, name, 10000);
      await putElsewhere(page, await named(dev, 'Emptied'), 500);
      await toGoals(page);
      const said = await page.run(`kit.words(new kit.Failure('not-found'))`);
      for (const [name, key, has] of sheets) {
        const goal = await named(dev, name);
        await openGoal(page, goal);
        await press(page, action(key));
        await sheetWith(page, has);
        if (has === 'form.gl-amtform') await typeInto(page, AMOUNT, '1');
        await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
        await hush(page);
        await press(page, SUBMIT);
        await page.until(`document.getElementById('sheet').hidden || !!document.querySelector('#sheet .gl-failed')`, `${key} to end`);
        expect(!(await count(page, '.gl-failed')), `${key} is left open`);
        await toastIs(page, said);
        await page.until(`!document.querySelector('.gl-card[data-goal="${goal.id}"]')`, 'the card to go');
      }
      await finished(page, ['404']);
    });

    await check('goals a goal removed elsewhere before the answer to its save closes the sheet, saying so', async () => {
      const page = await mainPage(dev);
      for (const name of ['Edited', 'Sold', 'Paused', 'Cut', 'open', 'edit', 'put', 'bought']) await addGoal(page, name, 10000, 100);
      const sold = await named(dev, 'Sold');
      await elsewhere(page, 'PUT', `/api/goals/${sold.id}/bought`, { purchase: null, was: { state: sold.state, purchase: '' } });
      await toGoals(page);
      await noteToasts(page);
      const gone = await page.run(`kit.words(new kit.Failure('not-found'))`);
      const ends = async (what, goal, words) => {
        await page.run('said_.length = 0');
        await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
        await page.run('held_.pop().go()');
        await page.until(`document.getElementById('sheet').hidden`, `the sheet to go after ${what}`);
        await page.until(`said_.length === ${words.length}`, `what is said after ${what}`);
        expect(quoted(await page.run('said_')) === quoted(words), `after ${what} it says ${quoted(await page.run('said_'))}`);
      };
      const out = (what) => page.until('held_.length === 1', `${what} to be out`);

      const edited = await named(dev, 'Edited');
      await openEdit(page, edited);
      await typeInto(page, field('note'), 'mine');
      await stub(page, 'PUT', `/${edited.id}`, 'late');
      await press(page, SUBMIT, 'Save');
      await out('the edit');
      await ends('the edit', edited, ['Saved · Edited', gone]);

      await openGoal(page, sold);
      await press(page, action('purchase'));
      await sheetWith(page, '.gl-pick input');
      await press(page, `${PURCHASES}:nth-of-type(2)`);
      await stub(page, 'PUT', '/bought', 'late');
      await press(page, SUBMIT, 'Save');
      await out('the purchase');
      await ends('the purchase', sold, [gone]);

      const paused = await named(dev, 'Paused');
      await openGoal(page, paused);
      await stub(page, 'PUT', '/saving', 'late');
      await press(page, action('pause'), 'Pause');
      await out('the pause');
      await ends('the pause', paused, [gone]);

      // One that never got there is told of as well.
      const cut = await named(dev, 'Cut');
      await openGoal(page, cut);
      await stub(page, 'PUT', '/saving', 'fail');
      await stub(page, 'POST', '/settle', 'late');
      await press(page, action('pause'), 'Pause');
      await out('the question of the pause');
      await ends('the pause that was cut', cut, ['Not saved · Pause', gone]);

      // The page has read that the goal is gone while its sheet, or a step from it, is up.
      for (const key of ['open', 'edit', 'put', 'bought']) {
        const goal = await named(dev, key);
        await openGoal(page, goal);
        if (key !== 'open') {
          await press(page, action(key));
          await sheetWith(page, { edit: 'form.gl-edit', put: 'form.gl-amtform', bought: '.gl-buy' }[key]);
        }
        await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
        await page.run('said_.length = 0');
        await page.run('budget.goals.load()');
        // The goal's own sheet goes by itself; a step stays until it is left, which would lead back to the goal.
        if (key !== 'open') await press(page, '#sheet .shut');
        await page.until(`document.getElementById('sheet').hidden`, `the sheet to go with ${key} up`);
        await page.until('said_.length', `what is said with ${key} up`);
        expect(quoted(await page.run('said_')) === quoted([gone]), `with ${key} up it says ${quoted(await page.run('said_'))}`);
      }
      await finished(page, ['404']);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a goal removed elsewhere closes a put in, a take out and a removal that never got there, saying so', async () => {
      const page = await mainPage(dev);
      const all = [
        ['Filled', 'put', 'form.gl-amtform', SUBMIT, 'POST'],
        ['Emptied', 'out', 'form.gl-amtform', SUBMIT, 'POST'],
        ['Dropped', 'remove', '.btn.danger', '#sheet .btn.danger', 'DELETE'],
      ];
      for (const [name] of all) await addGoal(page, name, 10000);
      await putElsewhere(page, await named(dev, 'Emptied'), 500);
      await toGoals(page);
      const gone = await page.run(`kit.words(new kit.Failure('not-found'))`);
      for (const [name, key, has, button, method] of all) {
        const goal = await named(dev, name);
        await openGoal(page, goal);
        await press(page, action(key));
        await sheetWith(page, has);
        if (has === 'form.gl-amtform') await typeInto(page, AMOUNT, '1');
        await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
        await hush(page);
        await stub(page, method, method === 'POST' ? '/moves' : `/${goal.id}`, 'fail');
        await press(page, button);
        await page.until(`document.getElementById('sheet').hidden`, `the sheet to go after ${key}`);
        await toastIs(page, gone);
      }

      // Asked to be removed twice, the second is told that there is nothing left to remove.
      const twice = await addGoal(page, 'Twice', 10000).then(() => named(dev, 'Twice'));
      await page.run('budget.goals.load()');
      await openGoal(page, twice);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await elsewhere(page, 'DELETE', `/api/goals/${twice.id}`);
      await hush(page);
      await press(page, '#sheet .btn.danger');
      await sheetGone(page);
      await toastIs(page, gone);
      await finished(page, ['404']);
    });

    await check('goals a removal closed while it is out says nothing of a goal somebody else has removed', async () => {
      const page = await goalsPage(dev);
      const goal = await addGoal(page, 'Kettle', 10000).then(() => named(dev, 'Kettle'));
      await page.run('budget.goals.load()');
      await openGoal(page, goal);
      await press(page, action('remove'));
      await sheetWith(page, '.btn.danger');
      await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
      await stub(page, 'DELETE', `/${goal.id}`, 'hold');
      await press(page, '#sheet .btn.danger');
      await page.until('held_.length === 1', 'it to be out');
      await press(page, '#sheet button', 'Keep');
      await page.until(`!document.querySelector('#sheet .btn.danger')`, 'the question to go');
      await noteToasts(page);
      await page.run('held_.pop().go()');
      await page.settled();
      expect(!(await page.run(`said_.some((said) => said.startsWith('Not saved'))`)), `it says ${quoted(await page.run('said_'))}`);
      await finished(page, ['404']);
    });

    await check('goals an amount in doubt for a goal somebody else has removed stays typed, with Retry', async () => {
      const page = await goalsPage(dev);
      for (const which of ['put', 'out']) {
        const name = `Lamp ${which}`;
        const goal = await addGoal(page, name, 10000).then(() => named(dev, name));
        await putElsewhere(page, goal, 500);
        await page.run('budget.goals.load()');
        await openAmount(page, goal, which);
        await typeInto(page, AMOUNT, '3');
        await elsewhere(page, 'DELETE', `/api/goals/${goal.id}`);
        await stub(page, 'POST', '/moves', 'fail');
        await stub(page, 'POST', '/settle', 'fail', true);
        await press(page, SUBMIT);
        await marked(page, DOUBT);
        await page.settled();
        expect(!(await page.run(`!!budget.goals.goal(${goal.id})`)), 'the page has not read that it is gone');
        expect((await value(page, AMOUNT)) === '3', `the field holds ${await value(page, AMOUNT)}`);
        await page.run('stubs_.length = 0');
        await hush(page);
        await press(page, RETRY);
        await saveEnded(page);
        await toastIs(page, await page.run(`kit.words(new kit.Failure('not-found'))`));
      }
      await finished(page, ['404']);
    });
  });

  // ---- the keyboard's place

  const focusOn = (page, selector) => page.run(`document.querySelector(${quoted(selector)}).focus()`);

  await household('goals-usual', async (dev) => {
    await check('goals the keyboard keeps its place as what it acted on is saved, fails or goes', async () => {
      // Low enough that Done starts off the screen.
      const page = await goalsPage(dev, { width: computer.width, height: 420 });
      const washing = await named(dev, 'Washing machine');
      const trip = await named(dev, 'Summer trip');
      const open = async (goal) => {
        await focusOn(page, card(goal));
        await enter(page);
        await sheetWith(page, '.gl-detail');
      };
      const act = async (selector) => {
        await focusOn(page, selector);
        await enter(page);
      };

      await stub(page, 'POST', '/moves', 'fail');
      await act('.gl-pour');
      await page.until(notSavedToast, 'the leftover to fail');
      // The toast can be up before the button is drawn again.
      await page.until(`document.querySelector('.gl-pour')?.getAttribute('aria-label') === 'Retry: put €48.70 in Washing machine'`, 'the button to offer a Retry');
      await atFocus(page, '.gl-pour', 'the button that failed');
      await enter(page);
      await atFocus(page, card(washing), 'the goal the leftover went to');

      await open(washing);
      await typeInto(page, EACH, '20');
      await enter(page);
      await saves(page, '€20');
      await atFocus(page, '#sheet .gl-range', 'the planner, once its button has gone');
      await typeInto(page, EACH, '12');
      for (const what of ['a save that fails', 'a Retry that fails too']) {
        await stub(page, 'PUT', '/saving', 'fail');
        await act(what === 'a save that fails' ? KEEP : RETRY);
        await page.until(`stubs_.length === 0 && !!document.querySelector('${RETRY}')`, `${what} to be marked`);
        if (what === 'a Retry that fails too') await atFocus(page, RETRY, 'Retry');
      }
      await act('#sheet .gl-person[data-k="owner 1"]');
      await page.until(`document.querySelector('#sheet .gl-person[data-k="owner 1"]').getAttribute('aria-pressed') === 'false'`, 'the owner to be taken away');
      await atFocus(page, '#sheet .gl-person[data-k="owner 1"]', 'the owner pressed');
      await pressKey(page, 'Escape');
      await pressKey(page, 'Tab');
      expect(!(await page.run(`document.querySelector('#sheet').contains(document.activeElement)`)), 'the sheet on its way out has the focus');
      await sheetGone(page);

      await open(trip);
      await act(action('remove'));
      await sheetWith(page, '.btn.danger');
      await act('#sheet .btn.danger');
      await sheetGone(page);
      await page.until(`!document.querySelector(${quoted(card(trip))}) && !!document.activeElement?.matches('.gl-head, .gl-new')`, 'focus on what stands next to the goal removed');

      await open(washing);
      await act(action('bought'));
      await sheetWith(page, '.gl-pick input');
      await act(SUBMIT);
      await sheetWith(page, '.gl-detail');
      await pressKey(page, 'Escape');
      await sheetGone(page);
      await atFocus(page, `.gl-finished ${card(washing)}`, 'the goal under Done');
      await still(page);
      await page.until(`(({ top, bottom }) => top >= 0 && bottom <= innerHeight)(document.activeElement.getBoundingClientRect())`, 'the goal under Done to be in view');
      await finished(page);
    });
  });

  // ---- a history too long for the sheet

  await household('goals-usual', async (dev) => {
    await check('goals a long history opens whole, and a leftover whose answers were lost counts once', async () => {
      const page = await mainPage(dev);
      await addGoal(page, 'Kayak', 10000);
      const kayak = await named(dev, 'Kayak');
      for (let i = 0; i < 44; i++) await putElsewhere(page, kayak, 100);
      await toGoals(page);
      await openGoal(page, kayak);
      const rows = () => count(page, '#sheet .gl-hrow');
      expect((await rows()) === 40, `the sheet begins with ${await rows()} entries`);
      await page.run(`byText_('#sheet .gl-hist ~ button', 'More').focus()`);
      await enter(page);
      await page.until(`document.querySelectorAll('#sheet .gl-hrow').length === 44`, 'the rest of the history');
      await atFocus(page, '#sheet .gl-hist', 'the history');
      await closeSheet(page);

      await choose(page, '.gl-offer select', String(kayak.id));
      await shows(page, '.gl-to span', 'Kayak');
      await stub(page, 'POST', '/moves', 'lost');
      // Every toast is noted, as a later one takes the place of the one before.
      await page.run(`window.said_ = []; new MutationObserver(() => said_.push(document.getElementById('toast').textContent)).observe(document.getElementById('toast'), { childList: true, characterData: true, subtree: true })`);
      await press(page, '.gl-pour');
      await page.until(`said_.includes('Halfway · Kayak')`, 'halfway to be said');
      expect(!(await page.run(`said_.some((said) => said.startsWith('Not saved'))`)), 'a leftover that went in is said to have failed');
      expect((await named(dev, 'Kayak')).saved === 4400 + 4870, 'the leftover did not go in once');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals a leftover that went in unseen stays where it went, and is said to be there, though another goal is chosen', async () => {
      const page = await goalsPage(dev);
      const [desk, washing] = [await named(dev, 'Standing desk'), await named(dev, 'Washing machine')];
      const { leftover } = await server(dev);
      await choose(page, '.gl-offer select', String(desk.id));
      await shows(page, '.gl-to span', desk.name);
      await stub(page, 'POST', '/moves', 'lost');
      await stub(page, 'POST', '/settle', 'fail', true);
      await stub(page, 'GET', '/api/goals', 'fail', true);
      await press(page, '.gl-pour');
      await page.until(toastSays(DOUBT), 'it to be in doubt');
      await choose(page, '.gl-offer select', String(washing.id));
      await shows(page, '.gl-to span', washing.name);
      await hush(page);
      await page.run('stubs_.length = 0');
      await press(page, '.gl-pour');
      await page.until(`!document.querySelector('.gl-offer')`, 'the offer to go');
      await toastIs(page, `€${leftover.amount / 100}0 · ${desk.name}`);
      const now = await server(dev);
      const saved = (goal) => now.goals.find((g) => g.id === goal.id).saved - goal.saved;
      expect(saved(desk) === leftover.amount && saved(washing) === 0, `they gained ${quoted([saved(desk), saved(washing)])}`);
      await finished(page);
    });
  });

  // ---- a currency changed under what was drawn in the old one

  await household('goals-usual', async (dev) => {
    await check('goals nothing drawn in a currency no longer shown is written, by any sheet or button', async () => {
      const page = await mainPage(dev);
      // Saving so little that it is not at this pace, which gets it a button.
      await addGoal(page, 'Piano', 300000, 100);
      const facts = async () => {
        const all = await server(dev);
        return quoted([all.leftover, all.goals.map((g) => [g.name, g.price, g.saved, g.saving, g.owners, g.note])]);
      };
      const before = await facts();
      await toGoals(page);
      const tenge = async () => {
        await elsewhere(page, 'PATCH', '/api/people/1', { currency: 'KZT' });
        await page.run('budget.goals.load()');
        await page.settled();
        await still(page);
      };
      // Drawn in tenge, then sent once the person has turned to euros elsewhere.
      async function refused(what, open, send) {
        await tenge();
        await open();
        // A read still out would draw it again in euros.
        await page.settled();
        await toEuros(page);
        await hush(page);
        await send();
        await page.until(notSavedToast, `${what} to be refused`);
        const [, , body] = (await writes(page)).at(-1);
        expect(body.currency === 'KZT', `${what} was sent as ${body.currency}`);
        await still(page);
        if (await page.run(`!document.getElementById('sheet').hidden`)) {
          await closeSheet(page);
        }
      }
      const [washing, desk] = [await named(dev, 'Washing machine'), await named(dev, 'Standing desk')];
      const amount = (goal, which) => async () => {
        await openAmount(page, goal, which);
        await typeInto(page, AMOUNT, '1000');
      };
      await refused('money put in', amount(desk, 'put'), () => press(page, SUBMIT));
      await refused('money taken out', amount(washing, 'out'), () => press(page, SUBMIT));
      await refused(
        'an edit',
        async () => {
          await openEdit(page, desk);
          await typeInto(page, field('note'), 'mine');
        },
        () => press(page, SUBMIT, 'Save'),
      );
      await refused(
        'an owner',
        () => openGoal(page, desk),
        () => press(page, '#sheet .gl-person', 'Alex'),
      );
      await refused(
        'the leftover',
        async () => {},
        () => press(page, '.gl-pour'),
      );
      await refused(
        'the nearer amount',
        async () => {},
        () => press(page, '.gl-fix'),
      );
      expect((await facts()) === before, `the server has ${await facts()}, and had ${before}`);

      // A draft that was not saved keeps its words in another currency, and no figure.
      await tenge();
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      await typeInto(page, '#sheet input[name=price]', '900000');
      await shows(page, SUBMIT, 'Add, and save');
      await typeInto(page, '#sheet input[name=note]', 'blue');
      await stub(page, 'POST', '/api/goals', 'fail');
      await press(page, SUBMIT);
      await marked(page);
      await closeSheet(page);
      await toEuros(page);
      await page.run('budget.goals.load()');
      await newGoal(page);
      const [name, price, note] = [await value(page, '#sheet input[name=name]'), await value(page, '#sheet input[name=price]'), await value(page, '#sheet input[name=note]')];
      expect(name === 'Lamp' && price === '' && note === 'blue', `New goal shows ${quoted([name, price, note])}`);
      await finished(page, ['409']);
    });
  });

  // ---- a second press, too soon to be meant

  // A press and another after it, as a double click or two quick taps.
  async function twice(page, gap, selector, words) {
    const at = await aim(page, selector, words);
    for (const clickCount of [1, 2]) {
      if (page.touch) await tapAt(page, at);
      else {
        for (const type of ['mousePressed', 'mouseReleased']) {
          await page.send('Input.dispatchMouseEvent', { type, ...at, button: 'left', buttons: type === 'mousePressed' ? 1 : 0, clickCount });
        }
      }
      if (clickCount === 1) await pause(gap);
    }
    await page.settled();
    await still(page);
  }

  for (const [how, size, gap] of [['a double click', computer, 40], ['a slow double click', computer, 200], ['two taps', phone, 100]]) {
    await household('goals-usual', async (dev) => {
      await check(`goals ${how} writes once and leaves what the first press opened`, async () => {
        const page = await goalsPage(dev, size, { moving: true });
        const washing = await named(dev, 'Washing machine');
        let sent = 0;
        async function once(what, wrote, has, selector, words) {
          await twice(page, gap, selector, words);
          sent += wrote;
          const all = await writes(page);
          expect(all.length === sent, `${what} wrote ${all.length - sent + wrote} times`);
          // A sheet closes or is drawn again a moment after its answer, on a slow machine later than the page is quiet.
          await page.until(`!document.querySelector('#sheet [aria-busy=true]') && ${has}`, `what ${what} opens to be left`);
          await still(page);
        }
        const sheet = (selector) => `!!document.querySelector('#sheet:not([hidden]) ${selector}')`;
        const gone = `document.getElementById('sheet').hidden`;
        await once('a card', 0, sheet('.gl-detail'), card(washing));
        await once('an owner', 1, sheet('.gl-detail'), '#sheet .gl-person', 'Sam');
        await typeInto(page, EACH, '20');
        await once('Change', 1, sheet('.gl-detail'), KEEP);
        await once('Pause', 1, sheet('[data-k=pause]'), action('pause'), 'Pause');
        await once('Edit', 0, sheet('form.gl-edit'), action('edit'));
        await typeInto(page, field('note'), 'quiet');
        await once('Save', 1, sheet('.gl-detail'), SUBMIT, 'Save');
        await once('Remove goal', 0, sheet('.btn.danger'), action('remove'));
        await press(page, '#sheet button', 'Keep');
        await closeSheet(page);
        await openGoal(page, washing);
        await once('Bought', 0, sheet('.gl-buy'), action('bought'));
        await page.until(sheet('.gl-pick input'), 'the purchases');
        await once('marking it bought', 1, sheet('.gl-detail'), SUBMIT, 'Bought');
        await closeSheet(page);
        const desk = await named(dev, 'Standing desk');
        await openGoal(page, desk);
        await press(page, action('remove'));
        await sheetWith(page, '.btn.danger');
        await once('removing', 1, gone, '#sheet .btn.danger');
        await once('the leftover', 1, gone, '.gl-pour');
        await finished(page);
      });
    });
  }

  // ---- a press just as the list is drawn again

  async function down(page, at) {
    if (page.touch) return page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [at] });
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...at });
    await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', ...at, button: 'left', buttons: 1, clickCount: 1 });
  }
  const up = (page, at) =>
    page.touch
      ? page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
      : page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...at, button: 'left', buttons: 0, clickCount: 1 });

  for (const [how, size] of [['a mouse', computer], ['a finger', phone]]) {
    for (const moving of [true, false]) {
      await household('goals-usual', async (dev) => {
        await check(`goals a press of ${how} as the list is drawn again opens what it was aimed at or nothing, with ${moving ? '' : 'less '}movement`, async () => {
          const page = await goalsPage(dev, size, { moving });
          const washing = await named(dev, 'Washing machine');
          const at = await aim(page, card(washing));
          const bad = [];
          // A goal that one week's saving finishes comes first on the scale, so that it takes the washing machine's place.
          const add = () => addGoal(page, 'Tent', 500, 500);
          const read = () => page.run(`budget.goals.load().then(() => void (window.read_ = performance.now()))`);
          const listed = () => page.until(`!!byText_('.gl-card b', 'Tent')`, 'the tent to be listed');
          await page.run(`addEventListener('pointerdown', (e) => (window.pressed_ = e.timeStamp), true);
            addEventListener('pointerup', (e) => (window.released_ = e.timeStamp), true)`);
          async function opened() {
            await pause(150);
            if (await page.run(`document.getElementById('sheet').hidden`)) return 'nothing';
            await sheetWith(page, '.gl-detail');
            const name = await title(page);
            await page.run('budget.shut()');
            await sheetGone(page);
            return name;
          }
          async function without() {
            await listed();
            await elsewhere(page, 'DELETE', `/api/goals/${(await named(dev, 'Tent')).id}`);
            await read();
            await page.until(`!byText_('.gl-card b', 'Tent')`, 'the tent to go');
            await still(page);
            // Two taps in one place are a double one unless they are apart.
            await pause(600);
          }

          await add();
          await down(page, at);
          await read();
          await up(page, at);
          const during = await opened();
          // Let go of late, on a slow machine, it is one that the list no longer waits for.
          const long = (await page.run('released_ - pressed_')) > 250;
          if (during !== 'Washing machine' && !(long && during === 'nothing')) bad.push(`drawn again during it, it opens ${during}`);
          await without();

          for (const gap of [0, 80, 160]) {
            let late = Infinity;
            // A slow machine can press later than meant, which then tells nothing.
            for (let tries = 0; late > 250 && tries < 5; tries++) {
              await add();
              await read();
              await pause(gap);
              await down(page, at);
              await up(page, at);
              const name = await opened();
              late = await page.run('pressed_ - read_');
              if (late <= 250 && !['Washing machine', 'nothing'].includes(name)) bad.push(`${Math.round(late)} ms after it is drawn again, it opens ${name}`);
              await without();
            }
            expect(late <= 250, `no press came within 250 ms, the last after ${late}`);
          }

          await add();
          await read();
          await listed();
          await still(page);
          await page.until('performance.now() - read_ > 340', 'a third of a second');
          await down(page, at);
          await up(page, at);
          const after = await opened();
          if (after !== 'Tent') bad.push(`a third of a second after, it opens ${after}`);
          await without();

          await add();
          await down(page, at);
          await read();
          await listed();
          const waited = await page.run('drawn_ - Math.max(pressed_, read_)');
          if (waited > 450) bad.push(`held down, it keeps the list undrawn for ${Math.round(waited)} ms`);
          await up(page, at);
          const held = await opened();
          if (!['Washing machine', 'nothing'].includes(held)) bad.push(`held until the list is drawn, it opens ${held}`);
          await without();

          // The leftover's offer goes once it is saved, and every card moves up.
          await aim(page, '.gl-pour');
          await page.run(`window.gone_ = new Promise((then) => {
            const watch = new MutationObserver(() => {
              if (document.querySelector('.gl-pour:enabled')) return;
              if (document.querySelector('.gl-offer:not(.gl-leaving)')) return;
              watch.disconnect();
              then((window.read_ = performance.now()));
            });
            watch.observe(document.querySelector('.gl-panel'), { childList: true, subtree: true });
          }); undefined`);
          await press(page, '.gl-pour');
          await page.run('gone_');
          await down(page, at);
          await up(page, at);
          const saved = await opened();
          const late = await page.run('pressed_ - read_');
          if (late <= 250 && !['Washing machine', 'nothing'].includes(saved)) bad.push(`${Math.round(late)} ms after a save, it opens ${saved}`);
          expect(!bad.length, bad.join('; '));
          await finished(page);
        });
      });
    }
  }

  // ---- a key held down

  async function hold(page, selector, words, ms, key = 'Enter') {
    await page.run(`byText_(${quoted(selector)}, ${quoted(words)}).focus()`);
    await holdKey(page, key, ms);
    await page.settled();
    await still(page);
  }

  await household('goals-usual', async (dev) => {
    await check('goals a key held down presses once, whatever the first press opens or draws', async () => {
      const page = await goalsPage(dev, computer, { moving: true });
      const [washing, desk] = [await named(dev, 'Washing machine'), await named(dev, 'Standing desk')];
      const sent = [];
      async function once(what, wrote, ends, ...held) {
        const before = (await writes(page)).length;
        await hold(page, ...held);
        const now = await page.run(ends);
        const more = (await writes(page)).length - before;
        if (more !== wrote || !now) sent.push(`${what} wrote ${more} times${now ? '' : ' and led elsewhere'}`);
        await page.run('budget.shut({ whole: true })');
        await sheetGone(page);
      }
      const up = (selector) => `!!document.querySelector('#sheet:not([hidden]) ${selector}')`;
      for (const [what, name, selector, ms] of [
        ['Put in', 'put', 'form.gl-amtform', 900],
        ['Take out', 'out', 'form.gl-amtform', 700],
        ['Edit', 'edit', 'form.gl-edit', 900],
        ['Bought', 'bought', 'form.gl-buy', 900],
        ['Remove goal', 'remove', '.btn.danger', 900],
      ]) {
        await openGoal(page, washing);
        await once(what, 0, up(selector), action(name), '', ms);
      }
      await openGoal(page, desk);
      await once('Pause', 1, up('[data-k=pause]'), action('pause'), 'Pause', 900);
      await openGoal(page, desk);
      await once('an owner', 1, up('.gl-people'), '#sheet .gl-person', 'Sam', 900);
      await openGoal(page, desk);
      await once('Space on Edit', 0, up('form.gl-edit'), action('edit'), '', 900, 'Space');
      await once('a card', 0, up('.gl-detail'), card(desk), '', 900);
      await openGoal(page, desk);
      await once('Close', 0, `document.getElementById('sheet').hidden`, '#sheet .shut', '', 1500);

      await openGoal(page, desk);
      await stub(page, 'PUT', `/${desk.id}`, 'fail', true);
      await press(page, '#sheet .gl-person', 'Alex');
      await marked(page);
      await once('Retry', 1, up('.gl-failed'), RETRY, '', 900);
      expect(!sent.length, sent.join(', '));

      await newGoal(page);
      await hold(page, '#sheet input[name=note]', '', 500, 'Space');
      expect((await value(page, '#sheet input[name=note]')).length > 2, 'a space held in a field is typed once');
      await finished(page);
    });
  });

  await withState('regular', '', async (dev) => {
    await check('goals a key held down presses once on the pages without a sheet too', async () => {
      const page = await mainPage(dev, computer, { moving: true });
      const bad = [];
      await hold(page, 'button.me', '', 900);
      const on = await page.run(`heading_()`);
      if (!(await count(page, '.menu:not([hidden]) [role=menuitem]')) || on === 'Plan') bad.push(`the menu led to ${on}`);
      await pressKey(page, 'Escape');

      await page.run(`budget.push('regular')`);
      const rows = `[...top_().querySelectorAll('.reg-tick[aria-checked=true]')]`;
      for (const key of ['Enter', 'Space']) {
        await page.until(`${rows}.length > 0`, 'the payments');
        await page.run(`(sent_.length = 0, ${rows}[0].focus())`);
        await holdKey(page, key, 900);
        await page.settled();
        const sent = await page.run(`sent_.map(([method]) => method).join()`);
        if (sent !== 'PUT') bad.push(`${key} on a regular payment sent ${sent}`);
      }
      await page.run('budget.leave()');
      await home(page);

      await page.run(`document.querySelector('.lookup').click()`);
      await page.until(`!!top_().querySelector('.chips .chip')`, 'the filters');
      await still(page);
      await page.run(`window.turns_ = 0; new MutationObserver((all) => (turns_ += all.length)).observe(top_().querySelector('.chips'), { subtree: true, attributeFilter: ['aria-pressed'] })`);
      await hold(page, '.chips .chip', '', 900);
      if ((await page.run('turns_')) !== 1) bad.push(`a filter turned ${await page.run('turns_')} times`);
      await hold(page, '#search-q', '', 500, 'Space');
      if ((await value(page, '#search-q')).length < 3) bad.push('a space held in the search field is typed once');
      expect(!bad.length, bad.join('; '));
      await finished(page);
    });
  }, '2027-05-04');

  // ---- reading

  await household('goals-usual', async (dev) => {
    await check('goals a read that fails offers to try again, and a later one that fails keeps the figures', async () => {
      const page = await mainPage(dev);
      await stub(page, 'GET', '/api/goals', 'fail');
      await page.run(`budget.push('goals')`);
      await press(page, '.gl-panel button', 'Try again');
      await drawn(page);
      expect((await count(page, '.gl-card')) === 3, 'the goals did not load');
      const shown = await text(page, '.gl-frame');
      await press(page, '.backto');
      await page.until(`!document.querySelector('.gl-frame')`, 'the main page');
      await stub(page, 'GET', '/api/goals', 'fail');
      await toGoals(page);
      await page.until(`stubs_.length === 0`, 'the goals to be read again');
      await still(page);
      expect((await text(page, '.gl-frame')) === shown, `a failed read changed the page to ${await text(page, '.gl-frame')}`);
      await finished(page);
    });

    await check('goals a category renamed, repictured or added elsewhere shows as it is now', async () => {
      const page = await goalsPage(dev);
      const washing = await named(dev, 'Washing machine');
      const picture = () => page.run(`document.querySelector('.gl-card[data-goal="${washing.id}"] .caticon').innerHTML`);
      const before = await picture();
      await press(page, '.backto');
      await page.until(`!document.querySelector('.gl-frame')`, 'the main page');
      await elsewhere(page, 'PATCH', `/api/categories/${washing.category}`, { name: 'House', icon: 'paw' });
      await elsewhere(page, 'POST', '/api/categories', { name: 'Hobbies', icon: 'drop' });
      await toGoals(page);
      await page.until(`document.querySelector('.gl-card[data-goal="${washing.id}"] .caticon').innerHTML !== ${quoted(before)}`, 'the new picture');
      await openEdit(page, washing);
      expect((await count(page, '#sheet .icongrid label[title=House] input:checked')) === 1, 'the category does not have its new name');
      expect((await count(page, '#sheet .icongrid label[title=Hobbies]')) === 1, 'the new category is not offered');
      await finished(page);
    });
  });

  // ---- goals the top cannot count

  const DORMANT = `g.dormant = true, g.currency = { code: 'GBP', decimals: 2 }`;
  const rewrite = (change) => `(body) => { ${change} }`;

  await household('goals-usual', async (dev) => {
    await check('goals the top counts no goal of another currency, and stands low with Extra where none counts', async () => {
      const page = await goalsPage(dev);
      const full = await page.run(`document.querySelector('.gl-frame .deck-card').offsetHeight`);
      async function top(change, heading) {
        await press(page, '.backto');
        await page.until(`!document.querySelector('.gl-frame')`, 'the main page');
        await page.run(`stubs_.length = 0; stubs_.push({ method: 'GET', end: '/api/goals', keep: true, how: ${rewrite(change)} })`);
        await toGoals(page);
        await page.until(`document.querySelector('.gl-frame .deck-head b').textContent === ${quoted(heading)}`, heading);
        await still(page);
      }
      const low = async (amount) => {
        const money = await leading(page, amount);
        // What was last read is drawn first, under the same heading, so the figure is waited for.
        await page.until(`document.querySelector('.gl-big')?.textContent.trim() === ${quoted(money)}`, `the top to show ${money}`);
        expect((await page.run(`document.querySelector('.gl-frame .deck-card').offsetHeight`)) < full * 0.75, 'the top stands as high as with figures');
      };
      const { extra } = await server(dev);
      await top(`body.goals.forEach((g) => (${DORMANT}))`, 'Extra, on top of the budget');
      await low(extra);
      await top(`body.goals.forEach((g) => (${DORMANT})); body.extra = -2500`, 'Extra');
      await low(-2500);
      await top(`body.goals.forEach((g) => (g.state = 'bought'))`, 'Extra, on top of the budget');
      await low(extra);
      await top(`const g = body.goals[2]; ${DORMANT}`, 'Saved for goals');
      await shows(page, '.gl-big', 'of €760');
      await finished(page);
    });
  });

  // ---- another currency

  await household('goals-kzt', async (dev) => {
    await check('goals in another currency a new goal finishes on the day the planner showed', async () => {
      const page = await goalsPage(dev);
      async function add(name, how) {
        await newGoal(page);
        await typeInto(page, '#sheet input[name=name]', name);
        await typeInto(page, '#sheet input[name=price]', '8000');
        await press(page, '#sheet .gl-ways label', 'Each week');
        await shows(page, SUBMIT, 'Add, and save');
        await how();
        const plan = await planner(page);
        await press(page, SUBMIT);
        await saveEnded(page);
        const goal = await named(dev, name);
        expect(plan.finish === (await day(page, goal.finish)), `${name}: ${quoted(plan)} was shown and ${goal.finish} came`);
        await shows(page, `.gl-card[data-goal="${goal.id}"] .gl-when`, plan.finish);
        return goal;
      }
      await add('Tent', () => typeInto(page, EACH, '2000'));
      const dated = await add('Kayak', () => pickDay(page, TARGET, '2027-02-17'));
      expect(dated.finish <= '2027-02-17', `the day picked is missed: ${dated.finish}`);
      // A far day is said whole, with its year, which the narrowest phone has to hold.
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Canoe');
      await typeInto(page, '#sheet input[name=price]', '8000');
      await press(page, '#sheet .gl-ways label', 'Each week');
      await shows(page, SUBMIT, 'Add, and save');
      await typeInto(page, EACH, '112');
      await page.send('Emulation.setDeviceMetricsOverride', { width: 320, height: 640, deviceScaleFactor: 1, mobile: true });
      const read = (selector) => page.run(`(({ textContent, scrollWidth, clientWidth }) => ({ textContent, cut: scrollWidth > clientWidth }))(document.querySelector(${quoted(selector)}))`);
      const far = await read('#sheet .gl-fin b');
      expect(/^\d+ \w+ \d{4}$/.test(far.textContent) && !far.cut, `the finish ${far.textContent} is ${far.cut ? 'cut off' : 'not a far one'}`);
      await pickDay(page, TARGET, '2028-09-27');
      const picked = await read('#sheet .gl-by .shown');
      expect(picked.textContent === '27 Sept 2028' && !picked.cut, `the day picked reads ${picked.textContent}${picked.cut ? ', cut off' : ''}`);
      const { finish: last } = await planner(page);
      expect(/^\d+ \w+ \d{4}$/.test(last), `the finish under it reads ${last}`);
      expect(!(await text(page, '.gl-frame')).includes('.00'), 'amounts in tenge show decimals');
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals in another currency a saving or a price whose answer was lost shows as saved', async () => {
      const page = await goalsPage(dev);
      const headphones = await named(dev, 'Headphones');
      await openGoal(page, headphones);
      await typeInto(page, EACH, '72');
      await stub(page, 'PUT', '/saving', 'lost');
      await press(page, KEEP);
      // Read back through the rate it can differ by a digit, which does not make it another amount.
      await page.until(`!!document.querySelector('#sheet .gl-failed') || document.getElementById('toast').textContent.includes('a week')`, 'the save to end');
      expect(!(await count(page, '.gl-failed')) && (await named(dev, 'Headphones')).saving > 0, 'a saved saving is said to have failed');
      await press(page, action('edit'));
      await sheetWith(page, 'form.gl-edit');
      await typeInto(page, field('price'), '4023');
      await stub(page, 'PUT', `/${headphones.id}`, 'lost');
      await press(page, SUBMIT, 'Save');
      await page.until(`!!document.querySelector('#sheet .gl-failed') || !!document.querySelector('#sheet .gl-detail')`, 'the save to end');
      expect(!(await count(page, '.gl-failed')), 'a saved price is said to have failed');
      expect((await writes(page)).length === 2, 'it was written more than once');
      await finished(page);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals a new goal typed in a currency no longer shown is not added, and is asked for again', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      await typeInto(page, '#sheet input[name=price]', '5000');
      await shows(page, SUBMIT, 'Add, and put in');
      await toEuros(page);
      await press(page, SUBMIT);
      await page.until(notSavedToast, 'it to be refused');
      await shows(page, '#sheet .gl-pricerow', '€');
      expect((await value(page, '#sheet input[name=name]')) === 'Lamp' && (await value(page, '#sheet input[name=price]')) === '', 'the name is gone or the price stayed');
      expect(!(await named(dev, 'Lamp')), 'it was added all the same');
      await finished(page, ['409']);
    });
  });

  await household('goals-kzt', async (dev) => {
    await check('goals what was sent in a currency no longer shown is said in the one now shown, and counts once', async () => {
      const page = await goalsPage(dev);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Lamp');
      await typeInto(page, '#sheet input[name=price]', '900000');
      await shows(page, SUBMIT, 'Add, and save');
      await unanswered(page, '/api/goals');
      await press(page, SUBMIT);
      await marked(page, DOUBT);
      await closeSheet(page);
      await toEuros(page);
      await answered(page);
      await page.run('budget.goals.load()');
      await page.until(`/^Lamp · €\\d/.test(document.getElementById('toast').textContent)`, 'what was added to be said in euros');
      expect((await server(dev)).goals.filter((g) => g.name === 'Lamp').length === 1, 'it was not added once');
      await finished(page);
    });
  });

  for (const [how, expected] of [['is refused', ['409']], ['does not get there', []]]) {
    await household('goals-kzt', async (dev) => {
      await check(`goals a saving typed in a currency no longer shown ${how}, and is not kept to be sent again`, async () => {
        const page = await goalsPage(dev);
        const before = await named(dev, 'Weekend in Almaty');
        await openGoal(page, before);
        await typeInto(page, EACH, '3000');
        if (!expected.length) await stub(page, 'PUT', '/saving', 'fail');
        await toEuros(page);
        await press(page, KEEP);
        await page.until(notSavedToast, 'it not to be saved');
        await page.until(`!!document.querySelector('#sheet .gl-dhead')?.textContent.includes('€')`, 'the sheet in euros');
        expect((await value(page, EACH)) !== '3000' && !(await count(page, RETRY)), 'what was typed is still there to send');
        const after = (await named(dev, 'Weekend in Almaty')).saving;
        expect(after === 1500, `the server saves ${after} each week`);
        await finished(page, expected);
      });
    });
  }

  // ---- budgets that changed

  await household('goals-usual', async (dev) => {
    await check('goals with the budget below what is saved each week a saving stays until it is moved', async () => {
      const page = await mainPage(dev);
      await budgetOf(page, 1300);
      await toGoals(page);
      for (const [name, kept, held] of [['Washing machine', '10', '10'], ['Standing desk', '5', '3']]) {
        const goal = await named(dev, name);
        await openGoal(page, goal);
        const same = async () => {
          const plan = await planner(page);
          expect(plan.each === kept && plan.finish === (await day(page, goal.finish)), `${name} shows ${quoted(plan)}`);
          expect(!(await page.run(`!!byText_('${KEEP}', '')`)), `${name} offers a change nobody made`);
        };
        await same();
        await page.run(`document.querySelector('${EACH}').focus(); document.querySelector('${EACH}').blur()`);
        await same();
        await page.run(`document.querySelector('#sheet .gl-range').focus()`);
        await pressKey(page, 'ArrowRight');
        expect((await value(page, EACH)) === held, `${name} moves to ${await value(page, EACH)}, not ${held}`);
        await closeSheet(page);
      }
      await finished(page);
    });
  });

  // 4 each week is all the goals can take: the washing machine takes it, and the desk has no room.
  for (const [name, kept, most] of [['Washing machine', '10', '4'], ['Standing desk', '5', '5']]) {
    await household('goals-usual', async (dev) => {
      await check(`goals with room for less than it saves the ${name.toLowerCase()} can still be lowered, stopped or paused`, async () => {
        const page = await mainPage(dev);
        await budgetOf(page, 400);
        await toGoals(page);
        const goal = await named(dev, name);
        await openGoal(page, goal);
        expect((await value(page, EACH)) === kept, `it shows ${await value(page, EACH)}`);
        if (!goal.finish) await shows(page, '#sheet .gl-dstatus', 'No room');
        expect((await text(page, '#sheet .gl-fin b')) === (goal.finish ? await day(page, goal.finish) : 'Not saving'), 'the date is not the server’s');
        expect(!(await page.run(`!!byText_('${KEEP}', '')`)), 'a change nobody made is offered');
        await typeInto(page, EACH, '50');
        expect((await value(page, EACH)) === most, `typing 50 gives ${await value(page, EACH)}`);
        await typeInto(page, EACH, '3');
        await press(page, KEEP, 'Save €3 a week from 28 Dec');
        await saves(page, '€3');
        expect((await named(dev, name)).saving === 300, 'it was not lowered');
        await press(page, action('pause'), 'Pause');
        await saves(page, 'Paused');
        await closeSheet(page);

        const other = await named(dev, name === 'Washing machine' ? 'Standing desk' : 'Washing machine');
        await openGoal(page, other);
        await typeInto(page, EACH, '0');
        await press(page, KEEP, 'Stop saving from 28 Dec');
        await saves(page, '–');
        expect((await named(dev, other.name)).saving === 0, 'it was not stopped');
        await finished(page);
      });
    });
  }

  await household('goals-usual', async (dev) => {
    await check('goals with a budget changed to months that start on the 31st, figures go by the month and dates agree', async () => {
      const page = await mainPage(dev);
      await elsewhere(page, 'POST', '/api/budgets', { first: '2026-11-30', amount: 60000, every: 'month', day: 31 });
      await toGoals(page);
      await shows(page, '.gl-lines', 'From each month’s budget');
      await openGoal(page, await named(dev, 'Washing machine'));
      await page.until(`!!byText_('#sheet .gl-hrow b', 'Each week')`, 'money saved by the week to still say so');
      await closeSheet(page);
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Kayak');
      await typeInto(page, '#sheet input[name=price]', '900');
      await shows(page, SUBMIT, 'Add, and save');
      await typeInto(page, EACH, '100');
      const plan = await planner(page);
      await press(page, SUBMIT);
      await saveEnded(page);
      const goal = await named(dev, 'Kayak');
      expect(plan.count === '9 mo' && plan.finish === (await day(page, goal.finish)), `${quoted(plan)} was shown and ${goal.finish} came`);
      await fits(page);
      await finished(page);
    });
  });

  // ---- reaching half and the full price

  await household('goals-reached', async (dev) => {
    await check('goals money that reaches the price is celebrated once, and leaves focus on the goal', async () => {
      const page = await goalsPage(dev, phone, { moving: true });
      const desk = await named(dev, 'Standing desk');
      await openAmount(page, desk, 'put');
      await press(page, '#sheet .gl-chip', 'All');
      await press(page, SUBMIT, 'Put in €5');
      await sheetWith(page, '.gl-win');
      await shows(page, '#sheet .gl-win', '€240');
      expect((await title(page)) === 'All saved' && (await count(page, '#sheet .gl-win button')) === 2, 'the card is not the one expected');
      await later(page);
      await page.until(`document.activeElement?.dataset.key === 'goal${desk.id}'`, 'focus back on the goal');
      await press(page, '.backto');
      await page.until(`!document.querySelector('.gl-frame')`, 'the main page');
      await page.run(`window.raised_ = 0; new MutationObserver(() => { if (document.querySelector('#sheet .gl-win')) raised_++; }).observe(document.getElementById('sheet'), { childList: true })`);
      await toGoals(page);
      await page.settled();
      // Past the longest wait before a celebration.
      await pause(1600);
      expect((await page.run('raised_')) === 0, 'it is celebrated again');

      await addGoal(page, 'Lamp', 500);
      await page.run('budget.goals.load()');
      const lamp = await named(dev, 'Lamp');
      await openAmount(page, lamp, 'put');
      await press(page, '#sheet .gl-chip', 'All');
      // Back the moment the goal is under Done, and a note of when the wait for its card is over.
      await page.run(`(() => {
        window.waited_ = false;
        const wait = window.setTimeout;
        window.setTimeout = (run, ms, ...rest) => wait(ms === 600 ? () => { run(); waited_ = true; } : run, ms, ...rest);
        new MutationObserver((_, watch) => {
          if (!byText_('.gl-reached .gl-card b', 'Lamp')) return;
          watch.disconnect();
          document.querySelector('.backto').click();
        }).observe(document.querySelector('.gl-panel'), { childList: true, subtree: true });
      })()`);
      await press(page, SUBMIT, 'Put in €5');
      await page.until(`waited_ && !document.querySelector('.gl-frame')`, 'the main page, past the wait for its card');
      expect((await page.run('raised_')) === 0, 'its card opened over the main page');
      await finished(page);
    });
  });

  await household('goals-usual', async (dev) => {
    await check('goals money that takes a goal past half says so once', async () => {
      const page = await mainPage(dev);
      await addGoal(page, 'Kayak', 10000);
      await toGoals(page);
      const goal = await named(dev, 'Kayak');
      await openAmount(page, goal, 'put');
      await typeInto(page, AMOUNT, '50');
      await press(page, SUBMIT);
      // Said once the page is seen again, the goal's sheet closed.
      await saveEnded(page);
      await page.until(`document.getElementById('toast').textContent === 'Halfway · Kayak'`, 'halfway to be said');
      expect((await count(page, `.gl-card.gl-shine[data-goal="${goal.id}"]`)) === 1, 'the card does not shine');
      await page.run(`document.getElementById('toast').textContent = ''`);
      await openAmount(page, goal, 'put');
      await typeInto(page, AMOUNT, '1');
      await press(page, SUBMIT);
      await saveEnded(page);
      await shows(page, `.gl-card[data-goal="${goal.id}"]`, '€51');
      await pause(900);
      expect((await toast(page)) === '', `it says ${await toast(page)} again`);
      await finished(page);
    });
  });

  for (const moving of [true, false]) {
    await household('goals-many', async (dev) => {
      await check(`goals the message at half way leaves the goal it is about in sight, with ${moving ? '' : 'less '}movement`, async () => {
        const page = await goalsPage(dev, phone, { moving });
        const goal = await named(dev, 'Concert tickets');
        const at = `document.querySelector('.gl-card[data-goal="${goal.id}"]').getBoundingClientRect()`;
        // So low that only its name shows, which is enough to press it by.
        await page.run(`top_().scrollTop += ${at}.bottom - innerHeight - 40`);
        await openAmount(page, goal, 'put');
        await typeInto(page, AMOUNT, '60');
        await press(page, SUBMIT);
        await saveEnded(page);
        await page.until(toastSays('Halfway'), 'halfway to be said');
        // Where the message comes to stand, whatever its way there.
        const seen = await page.run(`(() => {
          const toast = document.getElementById('toast');
          return { top: ${at}.top - document.querySelector('.gl-rhead').getBoundingClientRect().bottom, bottom: toast.offsetTop - ${at}.bottom };
        })()`);
        expect(seen.top >= 0 && seen.bottom >= 0, `the card stands ${seen.top} below the heading and ${seen.bottom} above the message`);
        await finished(page);
      });
    });
  }

  for (const dark of [false, true]) {
    await household('goals-usual', async (dev) => {
      await check(`goals what is left of a ring shows on a card hovered or pressed, ${dark ? 'dark' : 'light'}`, async () => {
        const page = await goalsPage(dev, computer, { dark, moving: true });
        // A headless Chrome may say it has no mouse to hover with.
        await page.run(`[...document.styleSheets].flatMap((s) => [...s.cssRules]).filter((r) => r.conditionText === '(hover: hover)').forEach((r) => (r.media.mediaText = 'all'))`);
        const { x, y } = await page.run(`(({ left, top }) => ({ x: left + 100, y: top + 20 }))(document.querySelector('.gl-card').getBoundingClientRect())`);
        // How far the ring's colour is from the card's, both as drawn on the page's own.
        const contrast = () =>
          page.run(`(() => {
            const card = document.querySelector('.gl-card');
            const canvas = new OffscreenCanvas(1, 1).getContext('2d');
            const light = (...layers) => {
              for (const layer of layers) {
                canvas.fillStyle = layer;
                canvas.fillRect(0, 0, 1, 1);
              }
              const [r, g, b] = [...canvas.getImageData(0, 0, 1, 1).data].map((c) => (c / 255 <= 0.04045 ? c / 255 / 12.92 : ((c / 255 + 0.055) / 1.055) ** 2.4));
              return 0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05;
            };
            const under = [getComputedStyle(card.closest('.gl-panel')).backgroundColor, getComputedStyle(card).backgroundColor];
            const two = [light(...under), light(...under, getComputedStyle(card.querySelector('.gl-track')).stroke)];
            return Math.max(...two) / Math.min(...two);
          })()`);
        await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
        await page.until(`getComputedStyle(document.querySelector('.gl-card')).backgroundColor !== 'rgba(0, 0, 0, 0)'`, 'the card to light up');
        await still(page);
        expect((await contrast()) > 1.2, `hovered, the two are ${await contrast()} apart`);
        await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', clickCount: 1 });
        await still(page);
        expect((await contrast()) > 1.2, `pressed, the two are ${await contrast()} apart`);
        await finished(page);
      });
    });
  }

  // ---- words, sizes and motion

  // Every line of what shows, less what people typed and the figures: a label is a few words, never a sentence.
  const wordy = (page, within, typed) =>
    page.run(`(() => {
      const typed = ${quoted(typed)};
      return document.querySelector(${quoted(within)}).innerText.split('\\n').filter((line) => {
        let rest = line;
        for (const words of typed) rest = rest.split(words).join(' ');
        return /set aside/i.test(rest) || /[a-z]\\.(\\s|$)/.test(rest) || (rest.match(/\\p{L}{2,}/gu) || []).length > 4;
      });
    })()`);

  await household('goals-many', async (dev) => {
    await check('goals the page and its sheets hold figures and short labels, and no sentence', async () => {
      const page = await goalsPage(dev);
      const all = await server(dev);
      const purchases = (await server(dev, `/api/goals/${all.goals[0].id}/purchases`)).purchases;
      const typed = [...all.goals.flatMap((g) => [g.name, g.note]), ...all.people.map((p) => p.name), ...purchases.map((p) => p.name)].filter(Boolean);
      const plain = async (what, within) => {
        // What picking a purchase does is the one sentence: nothing else would say that it leaves the week's spending.
        const lines = (await wordy(page, within, typed)).filter((line) => !line.startsWith('It then leaves the '));
        expect(lines.length === 0, `${what} says ${quoted(lines)}`);
      };
      await plain('the page', '.gl-frame');
      const washing = all.goals.find((g) => g.name === 'Washing machine');
      for (const [what, ask, has] of [
        ['a goal', `open(${washing.id})`, '.gl-detail'],
        ['putting in', `putIn(${washing.id})`, '.gl-amtform'],
        ['taking out', `takeOut(${washing.id})`, '.gl-amtform'],
        ['a new goal', 'add()', '.gl-add'],
      ]) {
        await page.run(`budget.goalSheets.${ask}`);
        await sheetWith(page, has);
        if (has === '.gl-add') {
          await typeInto(page, '#sheet input[name=price]', '50');
          await shows(page, SUBMIT, 'Add, and put in');
          await plain('a new goal Extra covers', '#sheet .panel');
          await typeInto(page, '#sheet input[name=price]', '5000');
          await shows(page, SUBMIT, 'Add, and save');
        }
        await plain(what, '#sheet .panel');
        await closeSheet(page);
      }
      for (const [what, name, has] of [['editing', 'edit', 'form.gl-edit'], ['bought', 'bought', '.gl-pick input'], ['removing', 'remove', '.btn.danger']]) {
        await openGoal(page, washing);
        await press(page, action(name));
        await sheetWith(page, has);
        await plain(what, '#sheet .panel');
        await closeSheet(page);
      }
      await finished(page);
    });
  });

  // What a finger must hit, within a sheet or the page: each control has room for one 44 pixels each way, and a name
  // for a screen reader.
  const controls = (page, within) =>
    page.run(`(() => {
      const bad = { small: [], nameless: [] };
      for (const el of document.querySelector(${quoted(within)}).querySelectorAll('button, input, select, textarea')) {
        // A field laid over its label, or inside it, is pressed by the label.
        const target = el.closest('label') || el;
        if (el.disabled || !target.offsetParent || el.closest('[inert]')) continue;
        const name = el.getAttribute('aria-label') || el.textContent.trim() || el.labels?.[0]?.textContent.trim() || el.title || el.placeholder;
        const what = el.tagName + '.' + el.className + ' ' + (name || el.name);
        if (!name) bad.nameless.push(what);
        target.scrollIntoView({ block: 'center' });
        const r = target.getBoundingClientRect();
        const [x, y] = [r.left + r.width / 2, r.top + r.height / 2];
        // How far a press from the middle still lands on it, which counts what is laid over it to widen it.
        const run = (dx, dy) => {
          let n = 0;
          while (n < 44 && target.contains(document.elementFromPoint(x + dx * (n + 1), y + dy * (n + 1)))) n++;
          return n;
        };
        const [wide, high] = [run(-1, 0) + run(1, 0), run(0, -1) + run(0, 1)];
        // The middle pixel itself makes up the last one.
        if (wide < 43 || high < 43) bad.small.push(what + ' ' + (wide + 1) + 'x' + (high + 1));
      }
      return bad;
    })()`);

  async function sound(page, what, within) {
    await still(page);
    await fits(page);
    const { small, nameless } = await controls(page, within);
    expect(nameless.length === 0, `${what}: no name for ${quoted(nameless)}`);
    if (page.touch) expect(small.length === 0, `${what}: too small for a finger ${quoted(small)}`);
  }

  for (const [state, name] of [
    ['goals-long', 'Family holiday to the lakes, July, all 4'],
    ['goals-people-five', 'Washing machine'],
    ['goals-many', 'Washing machine'],
    ['goals-twelve', 'Piano'],
    ['goals-kzt', 'Weekend in Almaty'],
  ]) {
    await household(state, async (dev) => {
      for (const size of [phone, computer]) {
        await check(`goals ${state.slice(6)} fits ${size.width} wide, with names and room for a finger`, async () => {
          const page = await goalsPage(dev, size);
          await sound(page, 'the page', '.gl-frame');
          await openGoal(page, await named(dev, name));
          await sound(page, 'the goal’s sheet', '#sheet .panel');
          await finished(page);
        });
      }
    });
  }

  await household('goals-usual', async (dev) => {
    await check('goals huge and tiny amounts stay within a phone', async () => {
      const page = await mainPage(dev);
      await addGoal(page, 'The largest price the app can hold', 1000000000000);
      await addGoal(page, 'Tiny', 1);
      await toGoals(page);
      await fits(page);
      for (const name of ['The largest price the app can hold', 'Tiny']) {
        await openGoal(page, await named(dev, name));
        await fits(page);
        await closeSheet(page);
      }
      await newGoal(page);
      await typeInto(page, '#sheet input[name=name]', 'Yacht');
      await typeInto(page, '#sheet input[name=price]', '10000000000');
      await shows(page, SUBMIT, 'Add, and save');
      await sound(page, 'a new goal', '#sheet .panel');
      await closeSheet(page);
      for (const [width, mobile] of [[320, true], [800, false]]) {
        await page.send('Emulation.setDeviceMetricsOverride', { width, height: 700, deviceScaleFactor: 1, mobile });
        await fits(page);
        // A card reaches a little past the list, into the page's edge, but nothing in one may pass the screen.
        const over = await page.run(`Math.max(...[...document.querySelectorAll('.gl-head > *, .gl-head small')].map((e) => e.getBoundingClientRect().right)) - innerWidth`);
        expect(over <= 0, `at ${width} wide a goal reaches ${over} pixels past the screen`);
      }
      await finished(page);
    });

    await check('goals with less motion asked for, nothing slides or grows', async () => {
      const page = await mainPage(dev);
      await page.run(`(() => {
        window.slid_ = [];
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (frames, timing) {
          if (timing.duration > 1 && [].concat(frames).some((f) => 'transform' in f)) slid_.push(this.className + ' ' + timing.duration);
          return animate.call(this, frames, timing);
        };
      })()`);
      await toGoals(page);
      await openAmount(page, await named(dev, 'Standing desk'), 'put');
      await typeInto(page, AMOUNT, '30');
      await press(page, SUBMIT);
      await saveEnded(page);
      await shows(page, '.gl-runway', '€150 / €240');
      // The first card goes, and those under it move up.
      await elsewhere(page, 'DELETE', `/api/goals/${(await named(dev, 'Washing machine')).id}`);
      await page.run('budget.goals.load()');
      await page.until(`!byText_('.gl-card b', 'Washing machine')`, 'the card to go');
      const slid = await page.run('slid_');
      expect(slid.length === 0, `these moved: ${quoted(slid)}`);
      await finished(page);
    });
  });

  await pictures({ ...helpers, household, mainPage, toGoals, still, press, typeInto, stub, sheetWith, named });
}
