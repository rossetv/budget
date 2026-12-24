// Opens the whole app, as the development program serves it, in a headless Chrome: the pages people use, at
// a phone's size and a computer's, light and dark. Run it from anywhere: node test/browser/run.mjs
// It needs Go and an installed Chrome (or CHROME=/path/to/chrome), and skips with a message without one.
// MODULE=home runs the checks of home.mjs alone, and ONLY=a pattern those whose names match it.
import { spawnSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import accounts from './accounts.mjs';
import assets from './assets.mjs';
import calendar from './calendar.mjs';
import { findChrome, launchChrome, removeFolder, startDev, tempFolder } from './cdp.mjs';
import goals from './goals.mjs';
import holding from './holding.mjs';
import home from './home.mjs';
import insights from './insights.mjs';
import insightsSheets from './insights-sheets.mjs';
import plan from './plan.mjs';
import planline from './planline.mjs';
import prices from './prices.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const phone = { width: 390, height: 844 };
const computer = { width: 1280, height: 800 };
// With SHOTS=a folder, the screens these checks walk through are saved there as pictures.
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const parts = { home, calendar, accounts, assets, holding, prices, plan, planline, goals, insights, 'insights-sheets': insightsSheets };
const only = process.env.MODULE;
if (only && !Object.hasOwn(parts, only)) {
  console.log(`MODULE=${only} names no module; the modules are ${Object.keys(parts).join(', ')}.`);
  process.exit(1);
}
// True while the checks written in this file are passed over, so that nothing is started for them.
let skipping = !!only;

const chromePath = findChrome();
if (!chromePath) {
  console.log('skipped: no Chrome found; set CHROME to its path to run these checks');
  process.exit(0);
}

const scratch = tempFolder('budget-browser-');
const binary = join(scratch, 'dev');
const built = spawnSync('go', ['build', '-o', binary, './cmd/dev'], { cwd: root, stdio: 'inherit' });
if (built.status !== 0) {
  removeFolder(scratch);
  process.exit(1);
}

// In the page: the screen on top, an element on it by its text, and how far anything spills sideways.
const PAGE_HELPERS = `
  window.top_ = () => [...document.querySelectorAll('#app > .screen')].at(-1);
  window.byText_ = (selector, text, within = document) =>
    [...within.querySelectorAll(selector)].filter((e) => e.offsetParent && e.textContent.includes(text)).at(-1);
  window.heading_ = () => top_()?.querySelector('h1')?.textContent || '';
  // A screen and a sheet hide what spills over them, so the document's width alone says nothing about them.
  window.overflow_ = async () => {
    const boxes = () => [top_(), ...document.querySelectorAll('#sheet:not([hidden]) :is(.panel, .sheet-body)')];
    const spill = () => Math.max(document.documentElement.scrollWidth - innerWidth, ...boxes().map((b) => b.scrollWidth - b.clientWidth));
    // Something still sliding in reads a few pixels wide, so a wide reading is taken again with all of it arrived.
    if (spill() > 0) {
      for (const moving of document.getAnimations())
        if (moving.playState === 'running' && moving.effect.getComputedTiming().endTime !== Infinity) moving.finish();
      // Chrome can keep counting the room something took while it flew into place, until the box changes.
      for (const box of boxes()) {
        const nudge = box.appendChild(document.createElement('i'));
        spill();
        nudge.remove();
      }
    }
    return spill();
  };
`;

// True once the home page has its figures. A slow answer shows the page's shape before that, search button and
// all, so being no longer blank is not enough.
const LOADED = `!!document.querySelector('.week:not(.blank, .wait) .lookup')`;

let browser;
const failures = [];
let checks = 0;

async function check(name, work) {
  if (skipping) return;
  if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) return;
  checks++;
  try {
    await startProgram();
    await work();
    console.log(`ok    ${name}`);
  } catch (err) {
    failures.push(name);
    console.log(`FAIL  ${name}\n      ${String(err.message).split('\n').join('\n      ')}`);
  }
}

// The word on the way back of the screen on top.
const backWord = (page) => page.run(`top_().querySelector('button.backto').textContent.trim()`);

// A missing value printed as text: the page handed something left out to a call that writes it as it is.
const printsMissing = /\b(?:null|undefined|NaN|false)\b/;

// A figure of nothing: 0.00 on its own (not the end of 10.00 or 1,000.00), or a bare currency zero such as €0.
const zeroMoney = /(?<![\d.,])0\.00|[€£$₸]0(?![\d.,])/;

// Starts the program of the state whose checks are running, if it is not running yet.
let startProgram = async () => {};

// withState runs the program in a state for the checks given, and stops it after. The program starts with the
// first of them to run, so a narrowed run starts no more than it needs; only a check may use what `checks` is
// given. A day of the year it is not can be given, for what depends on the day, such as the regular payments
// still to come.
async function withState(state, as, checks, day) {
  if (skipping) return;
  const dev = {};
  let program;
  const outer = startProgram;
  startProgram = () => (program ??= startDev(binary, root, state, as, day).then((started) => Object.assign(dev, started)));
  try {
    await checks(dev);
  } finally {
    startProgram = outer;
    // A program that would not start has already failed its checks.
    await (await program?.catch(() => {}))?.stop();
  }
}

try {
  browser = await launchChrome(chromePath);
  // open gives a page at an address, ready once a heading shows, with the helpers above. before may set the page up first.
  async function open(address, size, dark = false, before) {
    const page = await browser.newPage({ ...size, dark });
    page.look = `${dark ? 'dark' : 'light'}-${size.width}`;
    if (before) await before(page);
    await page.open(address);
    await page.run(PAGE_HELPERS);
    await page.until(`!!document.querySelector('#app h1, #app h2')`, `a heading at ${address}`);
    return page;
  }

  // reload is over only once the new page is there: helpers put in at once can land in the one going away.
  async function reload(page) {
    const before = page.loads;
    await page.send('Page.reload');
    await page.until(() => page.loads > before, 'the page to load again');
    await page.run(PAGE_HELPERS);
  }

  // finished closes a page, and fails for anything it wrote as an error but the refusals the check expects.
  async function finished(page, expected = []) {
    await page.close();
    // The browser asks for /favicon.ico by itself, and the app has none.
    const errors = page.errors.filter((e) => ![...expected, '/favicon.ico'].some((x) => e.includes(x)));
    if (errors.length) throw new Error(errors.join('\n'));
  }

  async function fits(page) {
    const over = await page.run('overflow_()');
    if (over > 0) throw new Error(`the page is ${over} pixels wider than its room`);
  }

  function expect(ok, what) {
    if (!ok) throw new Error(what);
  }

  const quoted = JSON.stringify;
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));

  // tap clicks the button or label on the screen on top that has the text, once it shows.
  async function tap(page, selector, text, within = 'top_()') {
    const find = `byText_(${quoted(selector)}, ${quoted(text)}, ${within})`;
    await page.until(`!!${find}`, `${text} on ${await page.run('heading_()')}`);
    await page.run(`${find}.click()`);
  }

  // type puts a value in a field of the screen on top, as typing or choosing it would.
  const type = (page, selector, value) =>
    page.run(`(() => {
      const input = top_().querySelector(${quoted(selector)});
      input.value = ${quoted(String(value))};
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);

  // dayFrom is the day a number of days from the household's today.
  const dayFrom = (page, days) =>
    page.run(`kit.addDays(window.budget?.view.page?.today || new Date().toISOString().slice(0, 10), ${days})`);

  // typeDay types a day where a calendar or its field has the focus, and presses Enter.
  async function typeDay(page, words) {
    await pressKey(page, words[0]);
    await page.send('Input.insertText', { text: words.slice(1) });
    await pressKey(page, 'Enter');
  }

  // pickDay types a day on a date field, which opens its calendar with it, and takes it there with Enter.
  async function pickDay(page, selector, iso) {
    const [year, month, dom] = iso.split('-');
    const field = `[...document.querySelectorAll(${quoted(selector)})].at(-1)`;
    await page.until(`!!${field} && !document.querySelector('.cal')`, selector);
    await page.run(`${field}.focus()`);
    await typeDay(page, `${dom}/${month}/${year}`);
    await page.until(`!document.querySelector('.cal')`, `the calendar to take ${iso}`);
  }

  // snap saves the screen as it stands, named by what it shows and by the size and theme.
  async function snap(page, name) {
    if (!shots) return;
    await pause(900);
    await page.shot(join(shots, `${name}-${page.look}.png`));
  }

  // asks the server as the page does, and gives the answer's status and text.
  const ask = (page, method, path, body) =>
    page.run(`fetch(${quoted(path)}, {
      method: ${quoted(method)},
      headers: { 'Content-Type': 'application/json' },
      body: ${body === undefined ? 'undefined' : quoted(JSON.stringify(body))},
    }).then(async (r) => [r.status, await r.text()])`);

  async function asJson(page, path) {
    const [status, text] = await ask(page, 'GET', path);
    expect(status === 200, `${path} answered ${status}`);
    return JSON.parse(text);
  }

  // periods are the figures of every period there is, newest first.
  async function periods(page) {
    const found = [];
    for (let ago = 0; ; ago++) {
      const [status, text] = await ask(page, 'GET', `/api/period?ago=${ago}`);
      if (status !== 200) break;
      const { period, trackFrom } = JSON.parse(text);
      if (!period) break;
      found.push({ first: period.first, last: period.last, budget: period.budget, spent: period.spent, trackFrom });
    }
    return found;
  }

  // everyLook runs a check, each time on a program of its own, at a phone's size and a computer's, light and dark.
  async function everyLook(name, state, as, work) {
    for (const size of [phone, computer]) {
      for (const dark of [false, true]) {
        if (process.env.ONLY && !new RegExp(process.env.ONLY).test(`${name} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`)) continue;
        await withState(state, as, (dev) =>
          check(`${name} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`, () => work(dev, size, dark)),
        );
      }
    }
  }

  // inProfile opens Your profile from the menu, which a member has as well.
  async function inProfile(page) {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await page.run(`document.querySelector('button.me').click()`);
    await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
    await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
  }

  // inSettings opens Settings from the menu of the admin's page.
  async function inSettings(page) {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await page.run(`document.querySelector('button.me').click()`);
    await page.until(`!!byText_('[role=menuitem]', 'Settings')`, 'the menu');
    await page.run(`byText_('[role=menuitem]', 'Settings').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings');
    await page.until(`!!top_().querySelector('button.row')`, 'the rows of Settings');
  }

  // ---- every size and theme, with nothing wider than the window and no error

  const looks = [
    ['usual', ''],
    ['month', ''],
    ['pending', ''],
    ['disconnected-unread-member', ''],
    ['new-member', ''],
    ['setup', ''],
    ['tenge', ''],
    ['tenge-long', ''],
    ['no-rate', ''],
    ['short', ''],
    ['settings-many', ''],
  ];
  for (const [state, as] of looks) {
    await withState(state, as, async (dev) => {
      for (const size of [phone, computer]) {
        for (const dark of [false, true]) {
          await check(`${state} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`, async () => {
            const page = await open(dev.address, size, dark);
            await page.settled();
            await fits(page);
            await finished(page);
          });
        }
      }
    });
  }

  // ---- the figure of the balance fits in its panel, however many digits a currency needs

  for (const state of ['tenge', 'tenge-long']) {
    await withState(state, '', async (dev) => {
      for (const size of [phone, computer]) {
        await check(`the balance in ${state} is whole at ${size.width} wide`, async () => {
          const page = await open(dev.address, size);
          await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'the balance');
          await page.settled();
          const [shown, room] = await page.run(`(() => {
            const big = document.querySelector('.big');
            const [from, to] = [big.querySelector('.num').getBoundingClientRect(), big.parentElement.getBoundingClientRect()];
            return [from.right, to.right - 8];
          })()`);
          expect(shown <= room, `the balance reaches ${Math.round(shown)} where the panel allows ${Math.round(room)}`);
          await finished(page);
        });
      }
    });
  }

  // ---- the figure of the balance fits at every width, for six, seven and nine digits

  await withState('tenge', '', async (dev) => {
    for (const width of [320, 360, 390, 1280]) {
      for (const digits of [6, 7, 9]) {
        for (const dark of [false, true]) {
          await check(`a balance of ${digits} digits is whole at ${width} wide, ${dark ? 'dark' : 'light'}`, async () => {
            const amount = 10 ** (digits - 1) + 234567 - (digits === 6 ? 134567 : 0);
            const page = await browser.newPage({ width, height: width > 600 ? 800 : 700, dark });
            await page.send('Page.addScriptToEvaluateOnNewDocument', {
              source: `(() => {
                const ask = window.fetch;
                window.fetch = async (...args) => {
                  const answer = await ask(...args);
                  if (!String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
                  const body = await answer.json();
                  if (body.period?.now) body.period.now.balance = ${amount};
                  return new Response(JSON.stringify(body), answer);
                };
              })()`,
            });
            page.look = `${dark ? 'dark' : 'light'}-${width}`;
            await page.open(dev.address);
            await page.run(PAGE_HELPERS);
            await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'the balance');
            await page.until(`document.querySelector('.big').value?.replace(/[^0-9]/g, '').length === ${digits}`, 'the amount');
            await page.settled();
            await page.run(`new Promise((done) => setTimeout(done, 900))`);
            const [shown, left, panel, size, own] = await page.run(`(() => {
              const big = document.querySelector('.big');
              const from = big.querySelector('.num').getBoundingClientRect();
              const to = big.parentElement.getBoundingClientRect();
              return [from.right, from.left, to.right, parseFloat(getComputedStyle(big).fontSize), big.style.fontSize];
            })()`);
            const margin = left - (await page.run(`document.querySelector('.big').parentElement.getBoundingClientRect().left`));
            expect(shown <= panel - margin + 0.5, `${digits} digits reach ${Math.round(shown)} where the panel allows ${Math.round(panel - margin)}`);
            if (shots) await page.shot(join(shots, `balance-${digits}-${page.look}.png`));
            await finished(page);
          });
        }
      }
    }
  });

  // euro amounts keep the size their length gives on a phone and on a computer

  await withState('usual', '', async (dev) => {
    for (const width of [390, 1280]) {
      for (const cents of [123456, 1234567, 12345678, 123456789]) {
        await check(`a balance of ${cents} cents keeps its size at ${width} wide`, async () => {
          const page = await browser.newPage({ width, height: width > 600 ? 800 : 700 });
          await page.send('Page.addScriptToEvaluateOnNewDocument', {
            source: `(() => {
              const ask = window.fetch;
              window.fetch = async (...args) => {
                const answer = await ask(...args);
                if (!String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
                const body = await answer.json();
                if (body.period?.now) body.period.now.balance = ${cents};
                return new Response(JSON.stringify(body), answer);
              };
            })()`,
          });
          await page.open(dev.address);
          await page.until(`document.querySelector('.big')?.value?.includes('€')`, 'the amount');
          await page.settled();
          const own = await page.run(`document.querySelector('.big').style.fontSize`);
          expect(own === '', `the size was changed to ${own}`);
          await finished(page);
        });
      }
    }
  });

  // ---- the age line under the budget wraps where it is long, and is never cut

  for (const state of ['hours', 'two-banks-refused', 'two-accounts']) {
    await withState(state, '', async (dev) => {
      for (const dark of [false, true]) {
        await check(`the age line is whole in ${state} at 390 wide, ${dark ? 'dark' : 'light'}`, async () => {
          const page = await open(dev.address, phone, dark);
          await page.until(`!!document.querySelector('.sync > span')?.offsetParent`, 'the age line');
          // The longest line there is: the bank's next turn is on another day.
          const longest = '12 hours old, next update after 00:06 tomorrow';
          const read = `(() => {
            const line = document.querySelector('.sync > span');
            if (!line || !line.offsetParent) return [];
            const own = [line.textContent, line.scrollWidth > line.clientWidth];
            line.textContent = ${JSON.stringify(longest)};
            const big = document.querySelector('.big').getBoundingClientRect();
            const low = line.getBoundingClientRect().bottom;
            return [own, [line.textContent, line.scrollWidth > line.clientWidth], [low, big.top]];
          })()`;
          const [own, long, geometry] = await page.run(read);
          expect(own && !own[1], `the age line is cut: ${own?.[0]}`);
          expect(!long[1], `the longest age line is cut: ${long[0]}`);
          await finished(page);
        });
      }
    });
  }

  // ---- a long age line on two lines keeps off the balance

  await withState('limit', 'sam', async (dev) => {
    for (const dark of [false, true]) {
      await check(`a wrapped age line leaves room above the balance at 390 wide, ${dark ? 'dark' : 'light'}`, async () => {
        const page = await open(dev.address, phone, dark);
        await page.until(`!!document.querySelector('.sync > span')?.offsetParent`, 'the age line');
        await page.settled();
        // The age line fits on one line at 390 now; make it wrap to check the room the figure leaves.
        await page.run(`document.querySelector('.sync').style.maxWidth = '180px'`);
        await page.until(`document.querySelector('.cap').classList.contains('wraps')`, 'the age line to wrap');
        const [height, low, top] = await page.run(`(() => {
          const line = document.querySelector('.sync').getBoundingClientRect();
          return [line.height, line.bottom, document.querySelector('.big').getBoundingClientRect().top];
        })()`);
        expect(height > 30, 'the age line did not wrap');
        expect(top >= low - 4, `the balance starts at ${top} under an age line that ends at ${low}`);
        await finished(page);
      });
    }
  });

  // ---- the balance is read as its amount, not as ten digits for every place

  await withState('usual', '', async (dev) => {
    await check('the balance names its amount for a screen reader', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'the balance');
      const [label, rolling] = await page.run(`(() => {
        const big = document.querySelector('.big');
        return [big.getAttribute('aria-label'), big.querySelector('.num').getAttribute('aria-hidden')];
      })()`);
      expect(/^\D*[\d,]+\.\d\d$/.test(label || ''), `the balance is labelled ${JSON.stringify(label)}`);
      expect(rolling === 'true', 'the rolling digits are read out');
      await finished(page);
    });
  });

  // ---- coming back from the bank's page unapproved says so

  await withState('disconnected-unread-admin', '', async (dev) => {
    await check('refusing the approval of a bank that needs reconnecting is told', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('button', 'Reconnect')`, 'the Reconnect button');
      await page.run(`byText_('button', 'Reconnect').click()`);
      await page.until(`location.origin !== ${JSON.stringify(dev.site)}`, 'the bank’s approval page');
      await page.until(`!!document.querySelector('button[value=no]')`, 'the Not now button');
      await page.run(`document.querySelector('button[value=no]').click()`);
      await page.until(`location.origin === ${JSON.stringify(dev.site)}`, 'the way back');
      await page.run(PAGE_HELPERS);
      await page.until(`document.getElementById('toast')?.textContent.includes('Not approved')`, 'the notice');
      await finished(page);
    });
  });

  // ---- the budget's amount

  await withState('setup-budget-none', '', async (dev) => {
    await check('a negative amount is refused, not read as a positive one', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('button', 'Set it myself')`, 'the way to set it by hand');
      await page.run(`byText_('button', 'Set it myself').click()`);
      await page.until(`!!top_().querySelector('input[name=amount]')`, 'the amount');
      await page.run(`(() => {
        const input = top_().querySelector('input[name=amount]');
        input.value = '-5';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.form.requestSubmit();
      })()`);
      await page.until(`!!top_().querySelector('.wrong')`, 'the amount to be refused');
      expect((await page.run('heading_()')) !== 'Everything is ready', 'the budget was saved');
      await finished(page);
    });
  });

  await withState('setup-budget-none', '', async (dev) => {
    await check('setup does not carry a weekday over as a day of the month or back', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!byText_('button', 'Set it myself')`, 'the way to set it by hand');
      await page.run(`byText_('button', 'Set it myself').click()`);
      await page.until(`!!top_().querySelector('input[name=every]')`, 'the lengths');
      const day = () => page.run(`top_().querySelector('select[name=day]').selectedOptions[0].textContent`);
      const pick = (every) => page.run(`top_().querySelector('input[name=every][value=${every}]').click()`);
      const choose = () => page.run(`(() => { const s = top_().querySelector('select[name=day]'); s.value = '7'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`);
      await pick('week');
      await choose();
      expect((await day()) === 'Sunday', `the weekly day is ${await day()}, not Sunday`);
      await pick('month');
      expect((await day()) === 'The 1st', `from Sunday, monthly starts on ${await day()}, not The 1st`);
      await choose();
      await pick('week');
      expect((await day()) === 'Monday', `from the 7th, weekly starts on ${await day()}, not Monday`);
      await finished(page);
    });
  });

  await withState('setup-accounts', '', async (dev) => {
    await check('setup draws an account that has a number but cannot be used, and goes on', async () => {
      // No pretend bank gives a closed account at this step, so the page's answer is given one.
      const page = await open(dev.address, phone, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const send = window.fetch;
            window.fetch = async (url, options) => {
              const answer = await send(url, options);
              if (!String(url).endsWith('/api/setup')) return answer;
              const setup = await answer.json();
              setup.settings.banks[0].accounts.at(-1).state = 'closed';
              return new Response(JSON.stringify(setup), answer);
            };
          })()`,
        }),
      );
      await page.until(`heading_() === 'Which accounts do you spend from?'`, 'the accounts step');
      const closed = (await asJson(page, '/api/setup')).settings.banks[0].accounts.at(-1);
      const row = await page.run(`top_().querySelector('label.way.off')?.innerText || ''`);
      expect(closed.ending && row.includes(closed.name) && row.includes('Closed'), `the closed account reads ${row}`);
      await page.run(`(() => {
        const first = top_().querySelector('label.way input:not(:disabled)');
        first.click();
        first.form.requestSubmit();
        top_().querySelector('.sure:not([hidden]) .danger')?.click();
      })()`);
      await page.until(`heading_() === 'Track from when?'`, 'the tracking question');
      await finished(page);
    });
  });

  // ---- the week page and what opens from it, for the admin

  await withState('usual', '', async (dev) => {
    await check('a purchase opens its details', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.list button.buy')`, 'a purchase');
      const shop = await page.run(`(() => { const b = document.querySelector('.list button.buy'); b.click(); return b.querySelector('.what b').textContent; })()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      expect((await page.run(`document.getElementById('sheet-title').textContent`)) === shop, 'the details name another shop');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      await fits(page);
      await finished(page);
    });

    await check('the profile opens from the menu', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
      await page.until(`heading_() === 'Your profile' && [...top_().querySelectorAll('input')].some((i) => i.value === 'Alex')`, 'the profile');
      await page.until(`!!byText_('button.row', 'Time zone', top_())`, 'the time zone row');
      await fits(page);
      await finished(page);
    });

    await check('Settings shows the budget and the banks, and opens each', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Settings')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Settings').click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings');
      for (const section of ['Budget', 'People', 'Banks']) {
        await page.until(`!!byText_('h2.sec', ${JSON.stringify(section)})`, `${section} in Settings`);
      }
      expect(!(await page.run(`!!byText_('button.row', 'Categories')`)), 'Settings still leads to the categories');
      await page.run(`byText_('button.row', 'every').click()`);
      await page.until(`heading_() !== 'Settings'`, 'the budget');
      await fits(page);
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings again');
      await page.run(`byText_('button.row', 'Example Bank').click()`);
      await page.until(`heading_().includes('Example Bank')`, 'the bank');
      await fits(page);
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
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      const rows = await page.run(`top_().innerText`);
      expect(rows.includes('from Bills, joint'), `the list of budgets reads ${rows}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a budget from an account nobody named is cut at the bank’s comma', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Another person's account, which is listed under the bank's whole label.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (!String(url).endsWith('/api/settings')) return answer;
          const found = await answer.json();
          found.budgets.entries.find((entry) => entry.matched).source = 'Side money, pocket';
          found.banks[0].accounts.push({ ...found.banks[0].accounts[0], id: 'side', name: 'Side money, pocket', bank_name: undefined });
          return new Response(JSON.stringify(found), { headers: { 'Content-Type': 'application/json' } });
        };
      })()`);
      await inSettings(page);
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      const rows = await page.run(`top_().innerText`);
      expect(rows.includes('from Side money') && !rows.includes('pocket'), `the list of budgets reads ${rows}`);
      await finished(page);
    });
  });

  await withState('usual', 'sam', async (dev) => {
    await check('the profile of a member does not hold the categories', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await snap(page, 'member-profile');
      expect(!(await page.run(`!!byText_('button.row', 'Categories')`)), 'the profile still leads to the categories');
      await finished(page);
    });
  });

  // ---- the purchase details sheet

  // Opens the details of the named purchase from the list, once its opening motion has settled.
  const settleSheet = (page) =>
    page.until(
      `[...document.getElementById('sheet').getAnimations({ subtree: true })].every((a) => a.playState !== 'running')`,
      'the sheet to settle',
    );
  const openPurchaseSheet = async (page, name) => {
    await page.until(`!!byText_('.list button.buy', ${quoted(name)})`, `the ${name} purchase`);
    await page.run(`byText_('.list button.buy', ${quoted(name)}).click()`);
    await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
    await settleSheet(page);
  };
  // Presses a key in the page, as a keyboard would, so the browser's own focus moves happen too.
  const pressKey = async (page, name, { shift = false } = {}) => {
    const keys = {
      Tab: { code: 'Tab', vk: 9 },
      Escape: { code: 'Escape', vk: 27 },
      Enter: { code: 'Enter', vk: 13 },
      Space: { code: 'Space', vk: 32, key: ' ' },
      ArrowDown: { code: 'ArrowDown', vk: 40 },
      ArrowUp: { code: 'ArrowUp', vk: 38 },
      PageUp: { code: 'PageUp', vk: 33 },
      PageDown: { code: 'PageDown', vk: 34 },
      Home: { code: 'Home', vk: 36 },
      End: { code: 'End', vk: 35 },
      ArrowLeft: { code: 'ArrowLeft', vk: 37 },
      ArrowRight: { code: 'ArrowRight', vk: 39 },
    };
    const { code, vk, key = name } = keys[name] || { code: `Digit${name}`, vk: name.charCodeAt(0) };
    for (const type of ['rawKeyDown', 'keyUp']) {
      await page.send('Input.dispatchKeyEvent', {
        type,
        key,
        code,
        windowsVirtualKeyCode: vk, // no native code: each system numbers its keys its own way
        modifiers: shift ? 8 : 0,
      });
    }
  };
  // Holds Enter or Space down on what has the focus, repeating as a keyboard does, and lets it go after so long.
  const holdKey = async (page, name, ms) => {
    const { vk, key, text } = { Enter: { vk: 13, key: 'Enter', text: '\r' }, Space: { vk: 32, key: ' ', text: ' ' } }[name];
    const of = { key, code: name, windowsVirtualKeyCode: vk };
    const until = Date.now() + ms;
    await page.send('Input.dispatchKeyEvent', { type: 'keyDown', text, ...of });
    await pause(250);
    while (Date.now() < until) {
      await page.send('Input.dispatchKeyEvent', { type: 'keyDown', text, autoRepeat: true, ...of });
      await pause(30);
    }
    await page.send('Input.dispatchKeyEvent', { type: 'keyUp', ...of });
  };
  // Clicks at a point with a real mouse, as a person would.
  const clickAt = async (page, x, y) => {
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
    await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
    await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
  };
  // Opens the newest purchase of a merchant, where the list shows several.
  const openNewestPurchaseSheet = async (page, name) => {
    await page.until(`!!byText_('.list button.buy', ${quoted(name)})`, `the ${name} purchase`);
    await page.run(`[...document.querySelectorAll('.list button.buy')].find((b) => b.textContent.includes(${quoted(name)})).click()`);
    await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
    await settleSheet(page);
  };
  // The week's purchases of a merchant as the server has them, newest first.
  const purchasesOf = async (page, merchant) => {
    const { period } = await asJson(page, '/api/period?ago=0');
    return period.days.flatMap((day) => day.purchases).filter((p) => p.merchant === merchant);
  };
  const categoryId = async (page, name) => {
    const { categories } = await asJson(page, '/api/period?ago=0');
    return categories.find((c) => c.name === name).id;
  };
  // Opens the category list of the open sheet.
  const openList = async (page) => {
    await page.run(`document.querySelector('#sheet .catbtn').click()`);
    await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category list');
    await settleSheet(page);
  };
  const rowsOfList = (page) =>
    page.run(`[...document.querySelectorAll('#sheet .catlist label.way')].map((r) => r.textContent.trim())`);
  // Picks a row of the open list with a real click, as a finger or a mouse would.
  const pickRow = async (page, name) => {
    const at = await page.run(`(() => {
      const row = byText_('#sheet .catlist label.way', ${quoted(name)});
      row.scrollIntoView({ block: 'nearest' });
      const r = row.getBoundingClientRect();
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    })()`);
    await clickAt(page, at.x, at.y);
  };
  // Records the bodies of the category saves the page sends.
  const watchCategorySaves = (page) =>
    page.run(`(() => {
      window.saves_ = [];
      const send = window.fetch;
      window.fetch = (url, options) => {
        if (options?.method === 'PUT' && String(url).endsWith('/category')) saves_.push(JSON.parse(options.body));
        return send(url, options);
      };
    })()`);
  const savesSoFar = (page) => page.run('saves_');
  // Makes the server's answer to a request a failure, as a lost connection or a refusal would.
  const failRequests = (page, method, pathEnd) =>
    page.run(`(() => {
      const send = window.fetch;
      window.fetch = (url, options) =>
        options?.method === ${quoted(method)} && String(url).endsWith(${quoted(pathEnd)})
          ? Promise.resolve(new Response('{"error":"refused"}', { status: 500, headers: { 'Content-Type': 'application/json' } }))
          : send(url, options);
    })()`);
  const toastText = (page) => page.run(`document.getElementById('toast').textContent`);
  // Types into a field of the sheet, as typing would.
  const setField = (page, selector, value) =>
    page.run(`(() => {
      const field = document.querySelector(${quoted(selector)});
      field.focus();
      field.value = ${quoted(value)};
      field.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
  const sheetOpen = (page) => page.run(`!document.getElementById('sheet').hidden`);
  // The sheet only turns hidden once its closing motion ends, so a close shows after the motion's longest wait.
  const holdsOpen = async (page) => {
    await pause(2500);
    return sheetOpen(page);
  };
  const titleOf = (page) => page.run(`document.getElementById('sheet-title').textContent.trim()`);
  // The week list's line for a purchase, by its merchant's shown name.
  const rowText = (page, name) =>
    page.run(`(byText_('.list button.buy', ${quoted(name)}) || {}).textContent || ''`);
  // The control that holds focus in the sheet, or the fact that focus escaped to the page itself.
  const focused = (page) =>
    page.run(`(() => {
      const el = document.activeElement;
      const sheet = document.getElementById('sheet');
      if (!el || el === document.body || el === document.documentElement) return { body: true };
      const r = el.getBoundingClientRect();
      return {
        body: false,
        tag: el.tagName,
        cls: String(el.className || ''),
        name: el.getAttribute('name') || '',
        text: el.textContent.trim().slice(0, 40),
        inSheet: !!el.closest('#sheet'),
        shown: r.width > 0 && r.height > 0 && el.offsetParent !== null,
        hidden: !!el.closest('[hidden]'),
        inPick: !!el.closest('.catpick'),
      };
    })()`);
  const stamp = (el) => `${el.tag}|${el.cls}|${el.name}|${el.text}`;
  // The controls of the sheet a keyboard can reach, in the order Tab would visit them.
  const tabbables = (page) =>
    page.run(`(() => {
      const sheet = document.getElementById('sheet');
      return [...sheet.querySelectorAll('button, input, select, textarea, a[href]')]
        .filter((el) => !el.disabled && el.offsetParent !== null && !el.closest('[hidden]') && !el.closest('[inert]') && getComputedStyle(el).visibility !== 'hidden')
        .map((el) => ({
          tag: el.tagName,
          cls: String(el.className || ''),
          name: el.getAttribute('name') || '',
          text: el.textContent.trim().slice(0, 40),
        }));
    })()`);
  // Tabs once round the sheet from Close and checks each stop is a visible control inside the sheet.
  async function tabAround(page) {
    const names = await tabbables(page);
    await page.run(`document.querySelector('#sheet .shut').focus()`);
    const seen = [];
    for (let i = 1; i <= names.length; i++) {
      await pressKey(page, 'Tab');
      const at = await focused(page);
      expect(!at.body, `Tab ${i} landed focus on the page body`);
      expect(at.inSheet && at.shown && !at.hidden, `Tab ${i} landed on a hidden or outside control: ${JSON.stringify(at)}`);
      expect(
        stamp(at) === stamp(names[i % names.length]),
        `Tab ${i} landed on ${stamp(at)}, not ${stamp(names[i % names.length])}`,
      );
      seen.push(at);
    }
    return { names, seen };
  }
  // Drags a finger across the screen, in steps, as a person would.
  const touchDrag = async (page, x, y, dx, dy, steps = 8) => {
    await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y, id: 1 }] });
    for (let i = 1; i <= steps; i++) {
      await page.send('Input.dispatchTouchEvent', {
        type: 'touchMove',
        touchPoints: [{ x: x + (dx * i) / steps, y: y + (dy * i) / steps, id: 1 }],
      });
      await pause(30);
    }
    await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  const centredIn = (box, svg) =>
    Math.abs(svg[0] + svg[2] / 2 - (box[0] + box[2] / 2)) <= 1 &&
    Math.abs(svg[1] + svg[3] / 2 - (box[1] + box[3] / 2)) <= 1 &&
    svg[0] >= box[0] - 0.5 &&
    svg[1] >= box[1] - 0.5 &&
    svg[0] + svg[2] <= box[0] + box[2] + 0.5 &&
    svg[1] + svg[3] <= box[1] + box[3] + 0.5;

  for (const [width, height] of [[390, 844], [360, 640]]) {
    for (const dark of [false, true]) {
      await withState('details', '', async (dev) => {
        await check(
          `the purchase sheet places the uncategorised icon inside its well at ${width}x${height}, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
            const read = (find) =>
              page.run(`(() => {
                const box = ${find};
                const svg = box.querySelector('svg');
                const b = box.getBoundingClientRect(), s = svg.getBoundingClientRect();
                return { box: [b.left, b.top, b.width, b.height], svg: [s.left, s.top, s.width, s.height] };
              })()`);
            const row = await read(`document.querySelector('.catbox .catbtn .caticon')`);
            expect(
              Math.abs(row.box[2] - 36) <= 0.5 && Math.abs(row.box[3] - 36) <= 0.5,
              `the category icon well is ${row.box[2]}x${row.box[3]}, not 36x36`,
            );
            expect(centredIn(row.box, row.svg), `the closed category icon sits at ${row.svg} in a well at ${row.box}`);
            await openList(page);
            const option = await read(`byText_('#sheet .catlist label.way', 'Uncategorised').querySelector('.caticon')`);
            expect(option.box[2] > 0 && option.box[3] > 0, 'the uncategorised option has no icon well');
            expect(centredIn(option.box, option.svg), `the picker's uncategorised icon sits at ${option.svg} in a well at ${option.box}`);
            await snap(page, 'sheet-uncategorised');
            await finished(page);
          },
        );
      });
    }
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet uses a distinct icon for uncategorised', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
      await openList(page);
      const found = await page.run(`(() => {
        const close = document.querySelector('#sheet .shut svg').outerHTML;
        const row = document.querySelector('.catbox .catbtn .caticon svg').outerHTML;
        const option = byText_('#sheet .catlist label.way', 'Uncategorised').querySelector('.caticon svg').outerHTML;
        const cats = [...document.querySelectorAll('#sheet .catbox svg')].map((s) => s.outerHTML);
        return { close, row, option, crossInCats: cats.filter((s) => s === close).length };
      })()`);
      const cross = 'm5.5 5.5 9 9m0-9-9 9';
      expect(found.close.includes(cross), 'the Close button no longer draws its cross');
      expect(found.row !== found.close && !found.row.includes(cross), `the uncategorised row icon is the Close button's cross: ${found.row}`);
      expect(found.option !== found.close && !found.option.includes(cross), `the uncategorised option icon is the Close button's cross: ${found.option}`);
      expect(found.row === found.option, 'the uncategorised option and row use different icons');
      for (const [what, svg] of [['row', found.row], ['option', found.option]]) {
        expect(/<rect[^>]*stroke-dasharray=/.test(svg), `the ${what} uncategorised icon is not a dashed rounded square: ${svg}`);
        expect(svg.includes('aria-hidden="true"'), `the ${what} uncategorised icon is not hidden from screen readers`);
        expect(svg.includes('stroke="currentColor"'), `the ${what} uncategorised icon does not use currentColor`);
      }
      expect(found.crossInCats === 0, 'a category control still uses the Close cross');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a custom name shows the bank’s own name under it, smaller', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      const found = await page.run(`(() => {
        const bank = document.querySelector('#sheet .bankname');
        const title = document.getElementById('sheet-title');
        return {
          text: bank.textContent.trim(),
          shown: !!bank.offsetParent,
          smaller: parseFloat(getComputedStyle(bank).fontSize) < parseFloat(getComputedStyle(title).fontSize),
          below: bank.getBoundingClientRect().top >= title.getBoundingClientRect().bottom - 1,
        };
      })()`);
      expect(found.shown && found.text === 'Harbour Cafe', `the bank's name shows as ${JSON.stringify(found.text)}`);
      expect(found.smaller && found.below, 'the bank’s name is not smaller and under the title');
      await finished(page);
    });

    await check('a merchant under its own bank name shows no second name', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const shown = await page.run(`!!document.querySelector('#sheet .bankname')?.offsetParent`);
      expect(!shown, 'a second name shows under a name that is the bank’s own');
      await finished(page);
    });

    await check('Escape in the note field puts the saved note back and leaves the sheet open', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      const saved = await page.run(`document.querySelector('#sheet textarea.notefield').value`);
      await setField(page, '#sheet textarea.notefield', 'a draft that is dropped');
      await pressKey(page, 'Escape');
      expect((await page.run(`document.querySelector('#sheet textarea.notefield').value`)) === saved, 'Escape kept the draft in the note');
      expect(await holdsOpen(page), 'Escape in the note field closed the sheet');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('tapping the title edits the name in place, and Enter saves it for the merchant', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const naming = await page.run(`(() => {
        const label = document.querySelector('#sheet [role=dialog]').getAttribute('aria-labelledby');
        const named = document.getElementById(label);
        return { tag: named.tagName, text: named.textContent.trim(), button: document.querySelector('#sheet .titlebtn').getAttribute('aria-label') };
      })()`);
      expect(naming.tag === 'SPAN' && naming.text === 'Quickdish.example', `the dialog is named by ${JSON.stringify(naming)}`);
      expect(naming.button === 'Rename merchant', `the title button says ${naming.button}`);
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await page.until(`document.activeElement === document.querySelector('#sheet input.titleedit')`, 'the title field to take focus');
      expect((await page.run(`document.activeElement.value`)) === 'Quickdish.example', 'the field does not start with the shown name');
      await setField(page, '#sheet input.titleedit', 'Fast food');
      await pressKey(page, 'Enter');
      await page.until(`document.getElementById('sheet-title').textContent.trim() === 'Fast food'`, 'the new name in the title');
      const bank = await page.run(`document.querySelector('#sheet .bankname').textContent.trim()`);
      expect(bank === 'Quickdish.example', `the bank's name under the title is ${JSON.stringify(bank)}`);
      expect(await sheetOpen(page), 'Enter closed the sheet');
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .titlebtn')`), 'focus did not go back to the title after Enter');
      const names = (await purchasesOf(page, 'Quickdish.example')).map((p) => p.name);
      expect(names.length > 1 && names.every((n) => n === 'Fast food'), `the merchant's purchases are named ${names}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('leaving the title field saves the typed name for the merchant', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', 'Takeaway');
      await page.run(`document.querySelector('#sheet .notefield').focus()`);
      await page.until(`document.getElementById('sheet-title').textContent.trim() === 'Takeaway'`, 'the new name in the title');
      const names = (await purchasesOf(page, 'Quickdish.example')).map((p) => p.name);
      expect(names.length > 1 && names.every((n) => n === 'Takeaway'), `the merchant's purchases are named ${names}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('Escape in the title edit puts the name back and leaves the sheet open', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', 'Typed name');
      await pressKey(page, 'Escape');
      expect(await holdsOpen(page), 'Escape in the title field closed the sheet');
      expect((await titleOf(page)) === 'Quickdish.example', `the title is ${await titleOf(page)}`);
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .titlebtn')`), 'focus did not return to the title');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      expect((await page.run(`document.activeElement.value`)) === 'Quickdish.example', 'the field reopens with the cancelled text');
      const names = (await purchasesOf(page, 'Quickdish.example')).map((p) => p.name);
      expect(names.every((n) => n === 'Quickdish.example'), `a cancelled name was saved: ${names}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a rename that cannot be saved keeps the field with what was typed and says Not saved', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await failRequests(page, 'PATCH', '/api/merchants');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', 'Typed name');
      await pressKey(page, 'Enter');
      await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the Not saved message');
      expect((await page.run(`document.querySelector('#sheet input.titleedit')?.value`)) === 'Typed name', 'the field lost what was typed');
      expect(await page.run(`document.activeElement === document.querySelector('#sheet input.titleedit')`), 'the field does not hold focus');
      expect(await holdsOpen(page), 'a failed rename closed the sheet');
      const names = (await purchasesOf(page, 'Quickdish.example')).map((p) => p.name);
      expect(names.every((n) => n === 'Quickdish.example'), `a refused name was saved: ${names}`);
      await finished(page);
    });

    await check('a rename that fails on leaving the field does not take focus from the note', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await failRequests(page, 'PATCH', '/api/merchants');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', 'Typed name');
      await page.run(`document.querySelector('#sheet .notefield').focus()`);
      await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the Not saved message');
      expect((await page.run(`document.querySelector('#sheet input.titleedit')?.value`)) === 'Typed name', 'the field lost what was typed');
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .notefield')`), 'focus left the note field');
      await finished(page);
    });

    await check('an empty name returns the merchant to the bank’s name', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', '');
      await pressKey(page, 'Enter');
      await page.until(`document.getElementById('sheet-title').textContent.trim() === 'Harbour Cafe'`, 'the bank’s name in the title');
      expect(!(await page.run(`!!document.querySelector('#sheet .bankname')?.offsetParent`)), 'the bank’s name still shows under itself');
      const [coffee] = await purchasesOf(page, 'Harbour Cafe');
      expect(coffee.name === 'Harbour Cafe', `the purchase is still named ${coffee.name}`);
      await finished(page);
    });
  });

  const readSheetHead = (page) =>
    page.run(`(() => {
      const panel = document.querySelector('#sheet .panel');
      const body = panel.querySelector('.sheet-body');
      // While the name is edited, the field stands where the name was.
      const title = panel.querySelector('input.titleedit') || document.getElementById('sheet-title');
      const close = panel.querySelector('.shut');
      const rect = (el) => { const r = el.getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom]; };
      return {
        vw: innerWidth,
        vh: innerHeight,
        panel: rect(panel),
        title: rect(title),
        close: rect(close),
        titleShown: !!title.offsetParent && getComputedStyle(title).visibility !== 'hidden',
        wide: Math.max(
          panel.scrollWidth - panel.clientWidth,
          body ? body.scrollWidth - body.clientWidth : 0,
          document.documentElement.scrollWidth - innerWidth,
        ),
        body: body ? [body.scrollTop, body.scrollHeight, body.clientHeight] : null,
        picker: !panel.querySelector('.catpick').hidden,
        editing: !!panel.querySelector('input.titleedit'),
      };
    })()`);
  const headOnScreen = (r, what) => {
    expect(r.panel[1] >= 0, `${what}: the panel starts at ${r.panel[1]}, above the window`);
    expect(r.panel[3] <= r.vh + 0.5, `${what}: the panel ends at ${r.panel[3]}, past ${r.vh}`);
    expect(r.titleShown, `${what}: the title is hidden`);
    expect(r.title[1] >= 0 && r.title[3] <= r.vh + 0.5, `${what}: the title is at ${r.title[1]}..${r.title[3]} of ${r.vh}`);
    expect(
      r.close[0] >= 0 && r.close[2] <= r.vw + 0.5 && r.close[1] >= 0 && r.close[3] <= r.vh + 0.5,
      `${what}: Close is at ${r.close} of ${r.vw}x${r.vh}`,
    );
    expect(r.wide <= 1, `${what}: the sheet is ${r.wide}px wider than its room`);
  };

  for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
    for (const dark of width === 1280 ? [false] : [false, true]) {
      await withState('details', '', async (dev) => {
        await check(
          `the purchase sheet keeps its title and Close on screen at ${width}x${height} with the category picker open, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
            // the picker open
            await page.run(`document.querySelector('.catbtn').click()`);
            await settleSheet(page);
            let now = await readSheetHead(page);
            expect(now.picker, 'the category picker did not open');
            headOnScreen(now, 'with the picker open');
            expect(now.body, 'the sheet has no scrollable body');
            if (now.body[1] > now.body[2]) {
              await page.run(`(() => { const b = document.querySelector('#sheet .sheet-body'); b.scrollTop = b.scrollHeight; })()`);
              await pause(100);
              const scrolled = await readSheetHead(page);
              expect(scrolled.body[0] > 0, 'the sheet body did not scroll');
              headOnScreen(scrolled, 'scrolled to the end');
              await page.run(`document.querySelector('#sheet .sheet-body').scrollTop = 0`);
            }
            // after choosing a category, the list folds
            await pickRow(page, 'Eating out');
            await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold after a pick');
            await settleSheet(page);
            now = await readSheetHead(page);
            headOnScreen(now, 'after choosing a category');
            // with the title being edited
            await page.run(`document.querySelector('#sheet .titlebtn').click()`);
            await settleSheet(page);
            now = await readSheetHead(page);
            expect(now.editing, 'the title did not open for editing');
            headOnScreen(now, 'with the title edited');
            await snap(page, 'sheet-picker');
            await finished(page);
          },
        );
      });
    }
  }

  for (const [width, height] of [[360, 640], [390, 844]]) {
    for (const dark of [false, true]) {
      await withState('details', '', async (dev) => {
        await check(
          `the purchase sheet keeps the amount whole when the category picker opens at ${width}x${height}, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
            const read = () =>
              page.run(`(() => {
                const body = document.querySelector('#sheet .sheet-body');
                const paid = document.querySelector('#sheet .paid');
                const b = body.getBoundingClientRect();
                const r = paid.getBoundingClientRect();
                return {
                  scrollTop: body.scrollTop,
                  bodyTop: b.top,
                  bodyBottom: b.bottom,
                  paidTop: r.top,
                  paidBottom: r.bottom,
                  paidHeight: r.height,
                };
              })()`);
            const whole = (state, what) => {
              expect(state.scrollTop === 0, `${what}: the sheet body scrolled to ${state.scrollTop}`);
              expect(state.paidHeight > 0, `${what}: the amount is not shown`);
              expect(
                state.paidTop >= state.bodyTop - 0.5,
                `${what}: the amount starts at ${state.paidTop}, above the body's clip at ${state.bodyTop}`,
              );
              expect(
                state.paidBottom <= state.bodyBottom + 0.5,
                `${what}: the amount ends at ${state.paidBottom}, below the body's clip at ${state.bodyBottom}`,
              );
            };
            whole(await read(), 'before the picker opens');
            await page.run(`document.querySelector('.catbtn').click()`);
            await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
            await settleSheet(page);
            whole(await read(), 'with the picker open');
            await pickRow(page, 'Eating out');
            await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold after a pick');
            await page.settled();
            await settleSheet(page);
            whole(await read(), 'after choosing a category');
            await finished(page);
          },
        );
      });
    }
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet scrolls the category picker by touch without closing at 360x640', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await page.settled();
      await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
      await page.run(`document.querySelector('.catbtn').click()`);
      await settleSheet(page);
      const point = await page.run(`(() => {
        const panel = document.querySelector('#sheet .panel');
        const body = panel.querySelector('.sheet-body');
        const grid = panel.querySelector('.catlist');
        const target = grid.scrollHeight > grid.clientHeight + 4 ? grid : body;
        const r = target.getBoundingClientRect();
        const y = Math.min(r.top + r.height * 0.7, r.bottom - 20);
        return {
          x: r.left + r.width / 2,
          y,
          room: Math.max(40, Math.min(120, y - Math.max(r.top, 30) - 10)),
          gridTouch: getComputedStyle(grid).touchAction,
          bodyTouch: getComputedStyle(body).touchAction,
          panelTouch: getComputedStyle(panel).touchAction,
        };
      })()`);
      expect(!point.panelTouch.includes('none'), `the panel's touch-action is ${point.panelTouch}`);
      expect(point.gridTouch.includes('pan-y') || point.bodyTouch.includes('pan-y'), `touch-action blocks panning: grid ${point.gridTouch}, body ${point.bodyTouch}`);
      await touchDrag(page, point.x, point.y, 0, -point.room, 8);
      await pause(600);
      const after = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const panel = sheet.querySelector('.panel');
        return {
          hidden: sheet.hidden || !panel,
          gridTop: panel?.querySelector('.catlist').scrollTop || 0,
          bodyTop: panel?.querySelector('.sheet-body')?.scrollTop || 0,
          picker: !!panel && !panel.querySelector('.catpick').hidden,
          title: document.getElementById('sheet-title')?.getBoundingClientRect().top,
          close: document.querySelector('#sheet .shut')?.getBoundingClientRect().bottom,
          vh: innerHeight,
        };
      })()`);
      expect(!after.hidden, 'scrolling inside the picker closed the sheet');
      expect(after.gridTop + after.bodyTop > 0, `touching inside the picker did not scroll it: grid ${after.gridTop}, body ${after.bodyTop}`);
      expect(after.picker, 'the picker closed while scrolling');
      expect(after.title >= 0 && after.close <= after.vh, `the title or Close left the window: ${after.title}, ${after.close} of ${after.vh}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet still closes when dragged down from its head at 360x640', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await page.settled();
      await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
      const point = await page.run(`(() => {
        const r = document.getElementById('sheet-title').getBoundingClientRect();
        return { x: r.left + Math.min(r.width / 2, 100), y: r.top + r.height / 2 };
      })()`);
      await touchDrag(page, point.x, point.y, 0, 140, 8);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close after a drag down');
      await fits(page);
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet closes from a real click on Close at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        const at = await page.run(`(() => {
          const close = document.querySelector('#sheet .shut');
          const r = close.getBoundingClientRect();
          const x = r.left + r.width / 2, y = r.top + r.height / 2;
          const hit = document.elementFromPoint(x, y);
          return {
            x,
            y,
            hitsClose: !!hit && (hit === close || close.contains(hit)),
            hit: hit ? hit.tagName + '.' + String(hit.className || '') : 'nothing',
          };
        })()`);
        expect(at.hitsClose, `the Close button at ${Math.round(at.x)},${Math.round(at.y)} is covered by ${at.hit}`);
        await clickAt(page, at.x, at.y);
        await page.until(`document.getElementById('sheet').hidden`, 'a real click on Close to close the sheet');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet closes when a drag down starts on a body that does not scroll at 360x640', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      const start = await page.run(`(() => {
        const body = document.querySelector('#sheet .sheet-body');
        const area = body.querySelector('.who').getBoundingClientRect();
        const x = area.left + area.width / 2, y = area.top + area.height / 2;
        const hit = document.elementFromPoint(x, y);
        return {
          x,
          y,
          inBody: !!hit && !!hit.closest('.sheet-body'),
          scrollable: body.scrollHeight > body.clientHeight + 1,
          touchAction: getComputedStyle(body).touchAction,
        };
      })()`);
      expect(!start.scrollable, 'the sheet body already has room to scroll, so the drag would pan it');
      expect(start.inBody, 'the drag does not start inside the sheet body');
      await touchDrag(page, start.x, start.y, 0, 140, 8);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close after a drag down on its body');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet scrolls an overflowing body by touch without closing at 360x640', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
      await settleSheet(page);
      const start = await page.run(`(() => {
        const body = document.querySelector('#sheet .sheet-body');
        body.scrollTop = 0;
        const area = body.querySelector('.who').getBoundingClientRect();
        const x = area.left + area.width / 2, y = area.top + area.height / 2;
        const hit = document.elementFromPoint(x, y);
        return {
          x,
          y,
          inBody: !!hit && !!hit.closest('.sheet-body'),
          scrollable: body.scrollHeight > body.clientHeight + 1,
          touchAction: getComputedStyle(body).touchAction,
        };
      })()`);
      expect(start.scrollable, 'the sheet body did not overflow with the picker open');
      expect(start.inBody, 'the drag does not start inside the sheet body');
      expect(start.touchAction.includes('pan-y'), `the overflowing body has touch-action ${start.touchAction}`);
      await touchDrag(page, start.x, start.y, 0, -80, 8);
      await pause(600);
      const after = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const body = sheet.querySelector('.sheet-body');
        return { open: !sheet.hidden, scrollTop: body.scrollTop, picker: !sheet.querySelector('.catpick').hidden };
      })()`);
      expect(after.open && after.picker, 'scrolling the body closed the sheet or its picker');
      expect(after.scrollTop > 0, `the body did not scroll: ${after.scrollTop}`);
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`with nothing open, Escape closes the sheet, and one Escape ends a title edit first at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        await page.run(`document.querySelector('#sheet .titlebtn').click()`);
        await setField(page, '#sheet input.titleedit', 'Typed name');
        await pressKey(page, 'Escape');
        expect(await holdsOpen(page), 'Escape in the title field closed the sheet');
        await pressKey(page, 'Escape');
        await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
        await finished(page);
      });
    });
  }

  // How far the sheet's surface has got 80 ms after being dismissed, and how far it jumped on the spot.
  const dismissal = (page, dismiss) =>
    page.run(`(async () => {
      const edges = () => {
        const r = document.querySelector('#sheet .slab').getBoundingClientRect();
        return [r.top, r.right, r.bottom, r.left];
      };
      const far = (a, b) => Math.max(...a.map((v, i) => Math.abs(v - b[i])));
      const before = edges();
      const at = performance.now();
      ${dismiss};
      const jump = far(before, edges());
      while (performance.now() - at < 80) await new Promise(requestAnimationFrame);
      const after = edges();
      return { jump, moved: far(before, after), down: after[0] - before[0] };
    })()`);
  const dismissals = {
    'a tap outside': `document.querySelector('#sheet .dim').click()`,
    Escape: `dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))`,
    'its close button': `document.querySelector('#sheet button.shut').click()`,
  };
  const question = `budget.ask({ heading: 'Sure?', body: 'This cannot be undone.', yes: 'Yes', no: 'No', act: async () => {} })`;
  const gone = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to go');
  // A sheet that grew out of a row goes back to it; a question goes down and away.
  const startsAtOnce = ({ jump, moved, down }, how) => {
    expect(jump < 3, `${how}: the sheet jumped ${jump}px as it was dismissed`);
    const got = how.startsWith('a question') ? down : moved;
    expect(got > 40, `${how}: the sheet had moved only ${got}px after 80 ms`);
  };

  for (const [name, size] of [['a phone', phone], ['a computer', computer]]) {
    await withState('details', '', async (dev) => {
      await check(`a dismissed sheet starts to move at once on ${name}`, async () => {
        const page = await open(dev.address, size);
        await page.settled();
        for (const [how, dismiss] of Object.entries(dismissals)) {
          await openPurchaseSheet(page, 'Quickdish.example');
          startsAtOnce(await dismissal(page, dismiss), `a purchase, ${how}`);
          await gone(page);
          await page.run(question);
          await settleSheet(page);
          startsAtOnce(await dismissal(page, dismiss), `a question, ${how}`);
          await gone(page);
        }
        await page.run(question);
        await settleSheet(page);
        await page.run(`budget.drag(200)`);
        startsAtOnce(await dismissal(page, `budget.drop(200, 0, false)`), 'a question, pulled down');
        await gone(page);
        // Dismissed while still on its way up.
        await page.run(`(async () => { ${question}; await new Promise((done) => setTimeout(done, 90)); })()`);
        startsAtOnce(await dismissal(page, dismissals.Escape), 'a question still opening');
        await gone(page);
        expect(!(await page.run(`!!document.querySelector('.sunk, .lifted')`)), 'the page or a row kept the look of an open sheet');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('a sheet raised while another leaves ends up open and usable', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`budget.shut(); budget.raise([kit.h('h2', { id: 'sheet-title' }, 'Second'), kit.h('p', 'Body')], { cls: 'second' })`);
      // Longer than the first one could take to leave, so its end would have run by now.
      await pause(1000);
      expect((await sheetOpen(page)) && (await titleOf(page)) === 'Second', 'the second sheet is not open');
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .panel.second')`), 'the second sheet lacks its class or focus');
      expect(!(await page.run(`!!document.querySelector('.lifted')`)), 'the first sheet’s row stayed lifted');
      // A sheet is gone only when its own leaving ends, not when an earlier one's time runs out.
      const took = await page.run(`(async () => {
        const sheet = document.getElementById('sheet');
        budget.shut();
        ${question};
        await new Promise((done) => setTimeout(done, 500));
        const at = performance.now();
        const hidden = new Promise((done) => new MutationObserver(done).observe(sheet, { attributeFilter: ['hidden'] }));
        budget.shut();
        await hidden;
        return performance.now() - at;
      })()`);
      expect(took >= 300, `the last sheet was gone after ${took} ms`);
      expect(!(await page.run(`!!document.querySelector('.second, .sunk') || !!document.querySelector('[inert] .list')`)), 'something of the sheets was left behind');
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a sheet that takes the place of a purchase’s leaves the page behind it as it is, and goes at once', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const behind = `getComputedStyle(document.querySelector('.sunk')).transform + getComputedStyle(document.querySelector('#sheet .dim')).opacity`;
      await openPurchaseSheet(page, 'Quickdish.example');
      const before = await page.run(behind);
      await page.run(question);
      const after = await page.run(behind);
      expect(before === after && !after.includes('none'), `the page behind and the shade went from ${before} to ${after}`);
      await settleSheet(page);
      startsAtOnce(await dismissal(page, dismissals.Escape), 'a question over a purchase');
      await gone(page);
      expect(!(await page.run(`!!document.querySelector('.sunk, .lifted')`)), 'the page or a row kept the look of an open sheet');
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet collapses only the category picker on Escape at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
        const category = await page.run(`document.querySelector('#sheet .catbtn small').textContent`);
        await page.run(`document.querySelector('#sheet .catbtn').click()`);
        await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
        await settleSheet(page);
        await page.run(`document.querySelector('#sheet .catlist input').focus()`);
        await pressKey(page, 'Escape');
        await pause(2500);
        const after = await page.run(`(() => {
          const sheet = document.getElementById('sheet');
          const picker = sheet.querySelector('.catpick');
          const btn = sheet.querySelector('.catbtn');
          return {
            open: !sheet.hidden && !!sheet.querySelector('.panel'),
            pickerOpen: !picker.hidden,
            expanded: btn.getAttribute('aria-expanded'),
            focusBtn: document.activeElement === btn,
            category: btn.querySelector('small').textContent,
          };
        })()`);
        expect(after.open, 'Escape with the picker open closed the sheet');
        expect(!after.pickerOpen, 'the picker stayed open after Escape');
        expect(after.expanded === 'false', `the category button still says it is expanded: ${after.expanded}`);
        expect(after.focusBtn, 'focus did not return to the category button');
        expect(after.category === category, `the category changed to ${after.category}`);
        await finished(page);
      });
    });
  }

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet keeps keyboard focus inside it and skips hidden controls at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        // list closed: Close, the title, the category row, the exclude switch, the note and the receipt button only
        let tour = await tabAround(page);
        expect(tour.names.length === 6, `with the list closed the sheet has ${tour.names.length} controls: ${tour.names.map(stamp)}`);
        expect(!tour.seen.some((el) => el.inPick), 'Tab reached a closed category list');
        // Shift+Tab from the first control wraps to the last
        await page.run(`document.querySelector('#sheet .shut').focus()`);
        await pressKey(page, 'Tab', { shift: true });
        expect(stamp(await focused(page)) === stamp(tour.names.at(-1)), 'Shift+Tab from Close did not wrap to the last control');
        // focus on the page body comes back into the sheet
        await page.run(`document.activeElement.blur()`);
        await pressKey(page, 'Tab');
        expect(!(await focused(page)).body, 'Tab from the page body left focus on it');
        await page.run(`document.querySelector('#sheet .shut').focus()`);

        // list open: Tab from the search field goes into the list; the row in use adds its picture and its name,
        // and no other row does
        await openList(page);
        await page.run(`document.querySelector('#sheet input.search').focus()`);
        await pressKey(page, 'Tab');
        const into = await focused(page);
        expect(into.inSheet && into.inPick && into.tag === 'INPUT' && !into.body, `Tab from the search field reached ${stamp(into)}`);
        for (const part of ['catpic', 'catword']) {
          await pressKey(page, 'Tab');
          expect((await focused(page)).cls.includes(part), `Tab did not reach the ${part} of the row in use`);
        }
        await pressKey(page, 'Tab');
        expect(!(await focused(page)).inPick, 'Tab from the name went to another row');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet names its fields and wires the category button to its list', async () => {
      const page = await open(dev.address, { width: 390, height: 844 });
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      const wiring = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const input = sheet.querySelector('input.titleedit');
        const note = sheet.querySelector('textarea.notefield');
        const search = sheet.querySelector('input.search');
        const btn = sheet.querySelector('.catbtn');
        const picker = sheet.querySelector('.catpick');
        const icons = [...sheet.querySelectorAll('svg:not([role=img])')];
        return {
          names: [input, note, search].map((el) => el.getAttribute('aria-label')),
          catExpanded: btn.getAttribute('aria-expanded'),
          catControls: btn.getAttribute('aria-controls'),
          catTarget: btn.getAttribute('aria-controls') ? document.getElementById(btn.getAttribute('aria-controls')) === picker : false,
          pickerId: picker.id,
          iconsHidden: icons.every((svg) => svg.getAttribute('aria-hidden') === 'true'),
          iconCount: icons.length,
        };
      })()`);
      expect(
        wiring.names.join() === 'Merchant name,Note,Search categories',
        `the fields are named ${JSON.stringify(wiring.names)}`,
      );
      expect(wiring.catExpanded === 'false', `the category button starts with aria-expanded=${wiring.catExpanded}`);
      expect(wiring.catControls && wiring.catTarget, `the category button controls ${JSON.stringify(wiring.catControls)}, not the picker`);
      expect(wiring.iconsHidden && wiring.iconCount > 0, `${wiring.iconCount} sheet icons are not all aria-hidden`);

      // the category button keeps aria-expanded in step with what it opens
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
      expect(
        (await page.run(`document.querySelector('#sheet .catbtn').getAttribute('aria-expanded')`)) === 'true',
        'opening the picker did not set aria-expanded on the category button',
      );
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the picker to close');
      expect(
        (await page.run(`document.querySelector('#sheet .catbtn').getAttribute('aria-expanded')`)) === 'false',
        'closing the picker did not clear aria-expanded on the category button',
      );
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    for (const dark of [false, true]) {
      await withState('details', '', async (dev) => {
        await check(
          `the purchase sheet keeps every focus ring inside its scrolling container at ${width}x${height}, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Quickdish.example');
            await openList(page);
            await page.run(`document.querySelector('#sheet .shut').focus()`);
            const stops = [];
            // The title, the category row, the search field, three stops for the list (the option, its picture and its
            // name), the exclude switch, the note
            for (let i = 0; i < 8; i++) {
              await pressKey(page, 'Tab');
              await settleSheet(page);
              stops.push(await page.run(`(() => {
                const el = document.activeElement;
                if (!el || !el.closest || !el.closest('#sheet')) return { kind: 'outside' };
                const kind =
                  el.matches('.titlebtn') ? 'title' :
                  el.matches('.catbtn') ? 'category' :
                  el.matches('input.search') ? 'search' :
                  el.matches('.catlist input') ? 'option' :
                  el.matches('textarea.notefield') ? 'note' : 'other';
                // A list row or the note row carries its ring on the row, not on the field inside it.
                const ringed = el.closest('label.way, .noterow') || el;
                const cs = getComputedStyle(ringed);
                const r = ringed.getBoundingClientRect();
                let clip = null;
                for (let a = ringed.parentElement; a; a = a.parentElement) {
                  const as = getComputedStyle(a);
                  if (['hidden', 'auto', 'scroll', 'clip'].includes(as.overflowX) || ['hidden', 'auto', 'scroll', 'clip'].includes(as.overflowY)) {
                    const ar = a.getBoundingClientRect();
                    clip = {
                      cls: String(a.className || ''),
                      left: ar.left + (parseFloat(as.borderLeftWidth) || 0),
                      right: ar.right - (parseFloat(as.borderRightWidth) || 0),
                      top: ar.top + (parseFloat(as.borderTopWidth) || 0),
                      bottom: ar.bottom - (parseFloat(as.borderBottomWidth) || 0),
                      padLeft: parseFloat(as.paddingLeft) || 0,
                      padRight: parseFloat(as.paddingRight) || 0,
                    };
                    break;
                  }
                }
                const outlineWidth = parseFloat(cs.outlineWidth) || 0;
                const outlineOffset = parseFloat(cs.outlineOffset) || 0;
                const outlineReach = cs.outlineStyle !== 'none' && outlineWidth > 0 ? outlineWidth + outlineOffset : 0;
                let shadowReach = 0;
                if (cs.boxShadow && cs.boxShadow !== 'none') {
                  for (const px of cs.boxShadow.match(/-?[\\d.]+px/g) || []) {
                    shadowReach = Math.max(shadowReach, parseFloat(px));
                  }
                }
                return {
                  kind,
                  focusVisible: el.matches(':focus-visible'),
                  outline: [cs.outlineStyle, outlineWidth, outlineOffset],
                  reach: Math.max(outlineReach, shadowReach),
                  box: [r.left, r.right, r.top, r.bottom],
                  clip,
                };
              })()`));
            }
            const wanted = ['title', 'category', 'search', 'option', 'note'];
            for (const kind of wanted) {
              const found = stops.filter((s) => s.kind === kind);
              expect(found.length > 0, `the tab order never reached the ${kind} control: ${stops.map((s) => s.kind)}`);
              for (const stop of found) {
                const label = `the ${kind} control`;
                expect(stop.focusVisible, `${label} did not match :focus-visible when tabbed to`);
                expect(stop.clip, `${label} has no scrolling container`);
                if (kind === 'search') {
                  expect(stop.reach >= 3, `${label} shows a ${stop.reach}px focus indicator, not a ring`);
                } else if (kind === 'option') {
                  // A list row draws its ring inside itself, so the list's edge cannot cut it.
                  expect(stop.outline[0] === 'solid' && Math.abs(stop.outline[1] - 3) < 0.01, `${label} has outline ${JSON.stringify(stop.outline)}, not a 3px solid ring`);
                } else {
                  expect(
                    stop.outline[0] === 'solid' && Math.abs(stop.outline[1] - 3) < 0.01 && Math.abs(stop.outline[2] - 2) < 0.01,
                    `${label} has outline ${JSON.stringify(stop.outline)}, not 3px solid with 2px offset`,
                  );
                }
                const [left, right, top, bottom] = stop.box;
                expect(
                  left - stop.reach >= stop.clip.left - 0.5 && right + stop.reach <= stop.clip.right + 0.5,
                  `${label} focus ring spans ${left - stop.reach}..${right + stop.reach}, clipped by ${stop.clip.cls} at ${stop.clip.left}..${stop.clip.right}`,
                );
                expect(
                  top - stop.reach >= stop.clip.top - 0.5 && bottom + stop.reach <= stop.clip.bottom + 0.5,
                  `${label} focus ring spans ${top - stop.reach}..${bottom + stop.reach}, clipped vertically by ${stop.clip.cls} at ${stop.clip.top}..${stop.clip.bottom}`,
                );
                expect(
                  !/sheet-body|catlist/.test(stop.clip.cls) || (stop.clip.padLeft >= stop.reach && stop.clip.padRight >= stop.reach),
                  `the container of ${label} (${stop.clip.cls || 'no class'}) has no horizontal gutter for the focus ring: ${stop.clip.padLeft}px / ${stop.clip.padRight}px`,
                );
              }
            }
            const options = stops.filter((s) => s.kind === 'option');
            expect(options.some((s) => s.clip && s.clip.cls.includes('catlist')), 'the category options are not clipped by the list scroll container');
            await finished(page);
          },
        );
      });
    }
  }

  for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
    await withState('details', '', async (dev) => {
      await check(
        `the purchase sheet gives the title field room for the full merchant name at ${width}x${height}, light and dark`,
        async () => {
          for (const dark of [false, true]) {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Quickdish.example');
            await page.run(`document.querySelector('#sheet .titlebtn').click()`);
            const found = await page.run(`(() => {
              const input = document.querySelector('#sheet input.titleedit');
              const panel = document.querySelector('#sheet .panel');
              const body = document.querySelector('#sheet .sheet-body');
              const close = document.querySelector('#sheet .shut').getBoundingClientRect();
              input.value = 'Quickdish.example';
              return {
                scrolls: input.scrollWidth > input.clientWidth,
                clear: input.getBoundingClientRect().right <= close.left + 0.5,
                wide: Math.max(
                  panel.scrollWidth - panel.clientWidth,
                  body.scrollWidth - body.clientWidth,
                  document.documentElement.scrollWidth - innerWidth,
                ),
              };
            })()`);
            const look = `${width}x${height} ${dark ? 'dark' : 'light'}`;
            expect(!found.scrolls, `the title field scrolls for a merchant name at ${look}`);
            expect(found.clear, `the title field runs under Close at ${look}`);
            expect(found.wide <= 1, `the sheet is ${found.wide}px wider than its room at ${look}`);
            await finished(page);
          }
        },
      );
    });
  }

  // ---- the category list of the purchase sheet

  await withState('details', '', async (dev) => {
    await check('the category row opens a searchable list of every category, and says it is open', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      expect(!(await page.run(`!!document.querySelector('#sheet .catlist')?.offsetParent`)), 'the list shows before the row is tapped');
      await openList(page);
      const { categories } = await asJson(page, '/api/period?ago=0');
      const rows = await rowsOfList(page);
      const spending = categories.filter((c) => !c.income).length;
      expect(rows.length === spending + 1, `the list has ${rows.length} rows for ${spending} spending categories`);
      expect(rows.at(-1) === 'Uncategorised', `the list ends with ${rows.at(-1)}`);
      expect(await page.run(`!!document.querySelector('#sheet input.search')?.offsetParent`), 'the search field is not shown');
      expect((await page.run(`document.querySelector('#sheet .catbtn').getAttribute('aria-expanded')`)) === 'true', 'the row does not say the list is open');
      await finished(page);
    });

    await check('typing in the category search narrows the list, and a miss offers to add it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      await setField(page, '#sheet input.search', 'eat');
      expect((await rowsOfList(page)).join() === 'Eating out', `searching “eat” leaves ${await rowsOfList(page)}`);
      await setField(page, '#sheet input.search', 'zzz');
      expect((await rowsOfList(page)).length === 0, 'searching “zzz” still lists rows');
      expect((await page.run(`document.querySelector('#sheet .catadd').textContent`)) === 'Add “zzz”', 'a search with no match does not offer to add it');
      await setField(page, '#sheet input.search', 'GROCERIES');
      expect(!(await page.run(`!!document.querySelector('#sheet .catadd')`)), 'a name already in the list is offered again');
      await setField(page, '#sheet input.search', 'salary');
      expect((await page.run(`document.querySelector('#sheet .catempty')?.textContent`)) === '“Salary” is an income category.', 'a name of the other list is not explained');
      expect(!(await page.run(`!!document.querySelector('#sheet .catadd')`)), 'a name of the other list is offered');
      await setField(page, '#sheet input.search', 'uncat');
      expect((await rowsOfList(page)).join() === 'Uncategorised', `searching “uncat” leaves ${await rowsOfList(page)}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a click on a category saves it, folds the list and puts focus on the Category row', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await watchCategorySaves(page);
      await openList(page);
      await pickRow(page, 'Eating out');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      const eating = await categoryId(page, 'Eating out');
      expect(JSON.stringify(await savesSoFar(page)) === JSON.stringify([{ categoryId: eating }]), `the page saved ${JSON.stringify(await savesSoFar(page))}`);
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .catbtn')`), 'focus is not on the Category row');
      expect((await page.run(`document.querySelector('#sheet .catbtn small').textContent`)) === 'Eating out', 'the row does not name the new category');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.categoryId === eating, `the server has category ${newest.categoryId}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a pick on the newest purchase of a merchant leaves its earlier purchase as it was', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const before = await purchasesOf(page, 'Quickdish.example');
      // Each purchase follows its merchant's category, so a pick that moved the merchant would move them all.
      const start = before[0].categoryId;
      expect(before.length >= 2 && start !== 0 && before.every((p) => p.categoryId === start), 'the merchant does not start with two purchases in one category');
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      await pickRow(page, 'Groceries');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      const after = await purchasesOf(page, 'Quickdish.example');
      const groceries = await categoryId(page, 'Groceries');
      expect(start !== groceries, 'the merchant already starts under Groceries');
      const newest = after.reduce((a, b) => (b.date > a.date ? b : a));
      expect(newest.categoryId === groceries, 'the picked purchase did not take the category');
      expect(after.filter((p) => p !== newest).every((p) => p.categoryId === start), `an earlier purchase changed: ${after.map((p) => p.categoryId)}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('Uncategorised in the list saves 0 and the row says so', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      await pickRow(page, 'Groceries');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      await watchCategorySaves(page);
      await openList(page);
      await pickRow(page, 'Uncategorised');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      expect(JSON.stringify(await savesSoFar(page)) === JSON.stringify([{ categoryId: 0 }]), `the page saved ${JSON.stringify(await savesSoFar(page))}`);
      expect((await page.run(`document.querySelector('#sheet .catbtn small').textContent`)) === 'Uncategorised', 'the row still names a category');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.categoryId === 0, `the server has category ${newest.categoryId}`);
      await finished(page);
    });

    await check('tapping the current category saves it once and folds the list', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      await pickRow(page, 'Groceries');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      await watchCategorySaves(page);
      await openList(page);
      await pickRow(page, 'Groceries');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      const groceries = await categoryId(page, 'Groceries');
      expect(JSON.stringify(await savesSoFar(page)) === JSON.stringify([{ categoryId: groceries }]), `tapping the current category sent ${JSON.stringify(await savesSoFar(page))}`);
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .catbtn')`), 'focus is not on the Category row');
      await finished(page);
    });

    await check('Enter and Space on a focused category each pick it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      for (const [key, name] of [['Enter', 'Transport'], ['Space', 'Shopping']]) {
        await openList(page);
        await page.run(`byText_('#sheet .catlist label.way', ${quoted(name)}).querySelector('input').focus()`);
        await pressKey(page, key);
        await page.until(`document.querySelector('#sheet .catpick').hidden`, `the list to fold after ${key}`);
        const [newest] = await purchasesOf(page, 'Quickdish.example');
        expect(newest.categoryId === (await categoryId(page, name)), `${key} on ${name} left category ${newest.categoryId}`);
      }
      await finished(page);
    });

  });

  await withState('details', '', async (dev) => {
    await check('arrow keys move through the category list without saving or folding it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      const [was] = await purchasesOf(page, 'Quickdish.example');
      await watchCategorySaves(page);
      await openList(page);
      await page.run(`document.querySelector('#sheet .catlist input').focus()`);
      const first = await page.run(`document.activeElement.closest('label').textContent.trim()`);
      await pressKey(page, 'ArrowDown');
      await pressKey(page, 'ArrowDown');
      expect((await page.run(`document.activeElement.closest('label').textContent.trim()`)) !== first, 'the arrow keys did not move focus');
      // a save would answer and a fold would follow within this time
      await pause(900);
      expect((await savesSoFar(page)).length === 0, `the arrow keys saved ${JSON.stringify(await savesSoFar(page))}`);
      expect(await page.run(`!document.querySelector('#sheet .catpick').hidden`), 'the arrow keys folded the list');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.categoryId === was.categoryId, `the server has category ${newest.categoryId}, not ${was.categoryId}`);
      await finished(page);
    });
  });

  // ---- adding, changing and removing a category in that list

  const pictureOf = (name) => `document.querySelector('#sheet .catpic[aria-label="Change the picture of ${name}"]')`;
  const wordOf = (name) => `document.querySelector('#sheet .catword[aria-label="Rename ${name}"]')`;
  // A real press in the middle of an element, so that what lies over what counts.
  const pressOn = async (page, element) => {
    const [x, y] = await page.run(`(() => {
      const el = ${element};
      el.scrollIntoView({ block: 'nearest' });
      const r = el.getBoundingClientRect();
      return [r.x + r.width / 2, r.y + r.height / 2];
    })()`);
    await clickAt(page, x, y);
  };
  const editorOpen = (page) => page.run(`!!document.querySelector('#sheet .catform:not([inert]) .cateditor')`);
  const openPictures = async (page, name) => {
    await pressOn(page, pictureOf(name));
    await settleSheet(page);
    expect(await editorOpen(page), `the picture of ${name} opened nothing`);
  };
  const askToDelete = async (page) => {
    await page.run(`document.querySelector('#sheet .catdel').click()`);
    await page.until(`!document.querySelector('#sheet .catsure').hidden`, 'the question');
    await settleSheet(page);
    return page.run(`document.querySelector('#sheet .catsure p').textContent`);
  };
  const serverCategory = async (page, name) => (await asJson(page, '/api/period?ago=0')).categories.find((c) => c.name === name);
  const listShut = `document.querySelector('#sheet .catpick').hidden`;
  const categoryShown = `document.querySelector('#sheet .catbtn small').textContent`;

  await everyLook('the category list adds, renames, repictures and removes a category', 'details', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openPurchaseSheet(page, 'Quickdish.example');
    await watchCategorySaves(page);
    await openList(page);
    await page.run(`document.querySelector('#sheet input.search').focus()`);
    await page.send('Input.insertText', { text: 'Pets' });
    await pressKey(page, 'Enter');
    await settleSheet(page);
    expect((await page.run(`document.querySelector('#sheet .catname')?.value`)) === 'Pets', 'Enter did not open the form with the name typed');
    await fits(page);
    await snap(page, 'category-add');
    await page.run(`document.querySelector('#sheet .cateditor input[value=paw]').click()`);
    await page.run(`document.querySelector('#sheet .catsave').click()`);
    await page.until(listShut, 'the list to fold after adding');
    await page.until(`${categoryShown} === 'Pets'`, 'Pets to be picked');
    const pets = await serverCategory(page, 'Pets');
    expect(pets?.icon === 'paw' && !pets.income, `the server has ${JSON.stringify(pets)}`);
    const saves = (await savesSoFar(page)).length;

    await openList(page);
    await snap(page, 'category-list');
    await pressOn(page, wordOf('Pets'));
    expect(await page.run(`document.activeElement.matches('#sheet .catrename')`), 'the letters of the name are not a field');
    await settleSheet(page);
    await snap(page, 'category-rename');
    await page.send('Input.insertText', { text: 'Animals' });
    await pressKey(page, 'Enter');
    await page.until(`!!${wordOf('Animals')}`, 'the new name in the list');
    expect((await page.run(categoryShown)) === 'Animals', 'the purchase keeps the old name');
    expect((await serverCategory(page, 'Animals'))?.icon === 'paw', 'the rename lost the picture');

    await openPictures(page, 'Animals');
    const cut = await page.run(`(() => {
      const list = document.querySelector('#sheet .catlist').getBoundingClientRect();
      return document.querySelector('#sheet .catdel').getBoundingClientRect().bottom - Math.min(list.bottom, innerHeight);
    })()`);
    expect(cut <= 0, `Delete is cut off by ${cut}px`);
    await fits(page);
    await snap(page, 'category-picture');
    await pressOn(page, `document.querySelector('#sheet .cateditor input[value=star]')`);
    await page.until(`!document.querySelector('#sheet .cateditor')`, 'the pictures to fold after a choice');
    expect((await serverCategory(page, 'Animals'))?.icon === 'star', 'the picture was not saved');

    await openPictures(page, 'Animals');
    const asked = await askToDelete(page);
    // This state is seen by someone with a look-back, who is not told that what they see is all there is.
    expect(asked === '1 payment you can see becomes uncategorised.', `the question says ${asked}`);
    await fits(page);
    await snap(page, 'category-delete');
    await page.run(`document.querySelector('#sheet .catkeep').click()`);
    await settleSheet(page);
    expect(await serverCategory(page, 'Animals'), 'Keep removed it');
    expect(!(await page.run(listShut)) && (await savesSoFar(page)).length === saves, 'changing a category also picked one');
    await askToDelete(page);
    await page.run(`document.querySelector('#sheet .catgone').click()`);
    await page.until(`!${pictureOf('Animals')}`, 'Animals to leave the list');
    expect(!(await serverCategory(page, 'Animals')), 'the server still has it');
    expect((await page.run(categoryShown)) === 'Uncategorised', 'the purchase still names it');
    await finished(page);
  });

  await withState('rules', 'alex', async (dev) => {
    await check('deleting a category says which rules go with it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`document.querySelector('.list button.buy').click()`);
      await settleSheet(page);
      await openList(page);
      await openPictures(page, 'Eating out');
      const asked = await askToDelete(page);
      expect(/^\d+ payments become uncategorised\. Its 2 rules are deleted too\.$/.test(asked), `the question says ${asked}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('a name is saved on leaving its field, and Escape, an empty name or a taken one changes nothing', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      const rename = async (from, to) => {
        await pressOn(page, wordOf(from));
        await setField(page, '#sheet .catrename', to);
      };
      await rename('Transport', 'Buses');
      await page.run(`document.querySelector('#sheet input.search').focus()`);
      await page.until(`!!${wordOf('Buses')}`, 'the name saved on leaving');
      expect(await serverCategory(page, 'Buses'), 'the server does not have the name');

      await rename('Buses', 'Trams');
      await pressKey(page, 'Escape');
      expect(await page.run(`!!${wordOf('Buses')} && document.activeElement === ${wordOf('Buses')}`), 'Escape did not put the name back');
      expect(!(await page.run(listShut)), 'Escape in the name also folded the list');
      await rename('Buses', '  ');
      await pressKey(page, 'Enter');
      await page.until(`!!${wordOf('Buses')}`, 'the name back after an empty one');
      await rename('Buses', 'Groceries');
      await pressKey(page, 'Enter');
      await page.until(`document.querySelector('#sheet .catrename')?.classList.contains('bad')`, 'the taken name refused');
      expect((await serverCategory(page, 'Buses')) && !(await serverCategory(page, 'Trams')), 'a refused or dropped name was saved');
      await finished(page, ['409']);
    });

    await check('Escape leaves the delete question, then the pictures, then the list', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openList(page);
      await openPictures(page, 'Groceries');
      await askToDelete(page);
      await pressKey(page, 'Escape');
      await page.until(`document.querySelector('#sheet .catsure').hidden`, 'the question to go');
      expect(await editorOpen(page), 'Escape on the question also closed the pictures');
      await pressKey(page, 'Escape');
      await page.until(`!document.querySelector('#sheet .cateditor')`, 'the pictures to go');
      expect(!(await page.run(listShut)), 'Escape on the pictures also folded the list');
      expect(await page.run(`document.activeElement === ${pictureOf('Groceries')}`), 'focus is not back on the picture');
      await pressKey(page, 'Escape');
      await page.until(listShut, 'the list to fold');
      expect(await sheetOpen(page), 'Escape on the list closed the sheet');
      await finished(page);
    });

    await check('arrow keys pass over the pictures without saving, and a category picked next is saved', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await watchCategorySaves(page);
      await openList(page);
      const was = await serverCategory(page, 'Eating out');
      await openPictures(page, 'Eating out');
      await page.run(`document.querySelector('#sheet .cateditor .ico :checked').focus()`);
      await pressKey(page, 'ArrowDown');
      expect(await editorOpen(page), 'an arrow key closed the pictures');
      await pressOn(page, pictureOf('Eating out'));
      await page.until(`!document.querySelector('#sheet .cateditor')`, 'the pictures to go');
      expect((await serverCategory(page, 'Eating out')).icon === was.icon, 'an arrow key saved a picture');
      await pickRow(page, 'Groceries');
      await page.until(listShut, 'the list to fold');
      expect((await savesSoFar(page)).length === 1, 'the pick was not saved');
      await finished(page);
    });

    await check('the category list opens and folds by degrees, and turns back from where it is', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const at = (ms) => page.run(`(() => {
        const list = document.querySelector('#sheet .catpick');
        const motion = list.getAnimations()[0];
        if (!motion) return -1;
        motion.pause();
        motion.currentTime = ${ms};
        return list.offsetHeight;
      })()`);
      const press = () => page.run(`document.querySelector('#sheet .catbtn').click()`);
      await press();
      const heights = [await at(0), await at(60), await at(140), await at(339)];
      expect(heights[0] === 0 && heights.every((x, i) => !i || x > heights[i - 1]), `opening goes through ${heights}`);
      const midway = await at(60);
      await press();
      expect(Math.abs((await at(0)) - midway) <= 1, `folding starts at ${await at(0)}, not at ${midway}`);
      expect((await at(100)) < midway, 'folding does not shrink the list');
      expect(await page.run(`document.querySelector('#sheet .catpick').inert`), 'a list that is folding can still be used');
      await page.run(`document.querySelector('#sheet .catpick').getAnimations()[0].finish()`);
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to end hidden');
      await finished(page);
    });
  });

  // ---- the note and the receipt

  await withState('details', '', async (dev) => {
    await check('a note saves on Enter and shows in quotes on the week list', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await setField(page, '#sheet textarea.notefield', 'Split with Sam');
      await pressKey(page, 'Enter');
      await page.until(`document.activeElement !== document.querySelector('#sheet textarea.notefield')`, 'the note field to let go');
      expect(await sheetOpen(page), 'Enter closed the sheet');
      // The sheet is still open, so the save came from Enter and not from closing.
      for (let tries = 0; tries < 50 && (await purchasesOf(page, 'Quickdish.example'))[0].note !== 'Split with Sam'; tries++) await pause(100);
      expect((await purchasesOf(page, 'Quickdish.example'))[0].note === 'Split with Sam', 'Enter did not save the note');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await page.until(`!!byText_('.list button.buy .memo', '“Split with Sam”')`, 'the note on the week list');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.note === 'Split with Sam', `the server has the note ${JSON.stringify(newest.note)}`);
      await finished(page);
    });

    await check('a note still being typed is saved when the sheet closes', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await setField(page, '#sheet textarea.notefield', 'Left while typing');
      // Closing removes the focused field, and the browser may blur it then; with blur cut off, only the close itself can save.
      await page.run(`window.addEventListener('blur', (e) => e.stopImmediatePropagation(), true)`);
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await page.until(`!!byText_('.list button.buy .memo', '“Left while typing”')`, 'the note on the week list');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.note === 'Left while typing', `the server has the note ${JSON.stringify(newest.note)}`);
      await finished(page);
    });

    await check('a note that cannot be saved says Not saved and keeps the sheet open', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      await failRequests(page, 'PUT', '/note');
      await setField(page, '#sheet textarea.notefield', 'Never arrives');
      await pressKey(page, 'Enter');
      await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the Not saved message');
      expect(await sheetOpen(page), 'a failed save closed the sheet');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(newest.note !== 'Never arrives', 'the server kept a note it was refused');
      await finished(page);
    });

    await check('a long note stays on one line with an ellipsis in the week list', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const [coffee] = await purchasesOf(page, 'Harbour Cafe');
      const long = 'A long note about the whole morning, who came, what was said, and what was ordered after';
      const [status] = await ask(page, 'PUT', `/api/purchases/${encodeURIComponent(coffee.id)}/note`, { note: long });
      expect(status === 204, `saving the note answered ${status}`);
      await page.open(dev.address);
      await page.run(PAGE_HELPERS);
      await page.until(`!!byText_('.list button.buy .memo', 'A long note')`, 'the note on the week list');
      const found = await page.run(`(() => {
        const text = byText_('.list button.buy .memo', 'A long note').querySelector('span');
        const cs = getComputedStyle(text);
        return { nowrap: cs.whiteSpace === 'nowrap', ellipsis: cs.textOverflow === 'ellipsis', cut: text.scrollWidth > text.clientWidth };
      })()`);
      expect(found.nowrap && found.ellipsis && found.cut, `the note is ${JSON.stringify(found)}`);
      await fits(page);
      await finished(page);
    });
  });

  // A small picture the page makes and picks as a file, as a phone's photo picker would.
  const pickReceiptFile = (page) =>
    page.run(`(async () => {
      const canvas = document.createElement('canvas');
      canvas.width = 40;
      canvas.height = 60;
      const c = canvas.getContext('2d');
      c.fillStyle = '#eee';
      c.fillRect(0, 0, 40, 60);
      c.fillStyle = '#333';
      c.fillRect(6, 8, 28, 4);
      const blob = await new Promise((done) => canvas.toBlob(done, 'image/png'));
      const files = new DataTransfer();
      files.items.add(new File([blob], 'till.png', { type: 'image/png' }));
      const input = document.querySelector('#sheet input[type=file]');
      input.files = files.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);

  await withState('details', '', async (dev) => {
    await check('a receipt added to a purchase shows in the sheet and as a camera on the week row', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openNewestPurchaseSheet(page, 'Quickdish.example');
      expect(!!(await page.run(`byText_('#sheet button', 'Add a receipt')`)), 'the sheet has no “Add a receipt”');
      await pickReceiptFile(page);
      await page.until(`!!document.querySelector('#sheet .receiptview img')`, 'the receipt in the sheet');
      expect(!(await page.run(`!!byText_('#sheet button', 'Add a receipt')`)), '“Add a receipt” stays beside a receipt');
      const [newest] = await purchasesOf(page, 'Quickdish.example');
      expect(!!newest.receipt, 'the server has no receipt');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.textContent.includes('Quickdish.example') && b.querySelector('.memo svg'))`,
        'the camera on the week row',
      );
      await finished(page);
    });
  });

  // A tiny valid PDF the page builds and picks as a file.
  const pickPdfFile = (page, type = 'application/pdf', name = 'till.pdf') =>
    page.run(`(async () => {
      const text = '%PDF-1.4\\n1 0 obj<</Type/Catalog>>endobj\\ntrailer<</Root 1 0 R>>\\n%%EOF\\n';
      const files = new DataTransfer();
      files.items.add(new File([text], ${JSON.stringify(name)}, { type: ${JSON.stringify(type)} }));
      const input = document.querySelector('#sheet input[type=file]');
      input.files = files.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);

  await everyLook('a pdf receipt shows as a PDF tile, downloads from its address and can be removed', 'details', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openNewestPurchaseSheet(page, 'Quickdish.example');
    await pickPdfFile(page);
    await page.until(`!!document.querySelector('#sheet a.receiptview .pdftile')`, 'the PDF tile');
    await snap(page, 'pdf-tile');
    expect(!(await page.run(`!!document.querySelector('#sheet .receiptview img')`)), 'a photo thumbnail beside a PDF');
    expect((await page.run(`document.querySelector('#sheet a.receiptview').textContent`)).includes('PDF · tap to open it'), 'the PDF line is missing');
    const [newest] = await purchasesOf(page, 'Quickdish.example');
    expect(newest.receiptKind === 'pdf', `the server says ${newest.receiptKind}`);
    const served = await page.run(`(async () => {
      const r = await fetch(document.querySelector('#sheet a.receiptview').getAttribute('href'));
      return [r.headers.get('content-type'), r.headers.get('content-disposition')];
    })()`);
    expect(served[0] === 'application/pdf' && /^attachment/.test(served[1] || ''), `the receipt is served as ${served}`);
    await fits(page);
    await page.run(`document.querySelector('#sheet .receiptoff').click()`);
    await page.until(`!!byText_('#sheet button', 'Add a receipt')`, '“Add a receipt” after removing the PDF');
    // Some phones give a PDF no type at all.
    await pickPdfFile(page, '', 'TILL.PDF');
    await page.until(`!!document.querySelector('#sheet a.receiptview .pdftile')`, 'the PDF tile for a PDF picked with an empty type');
    const [typeless] = await purchasesOf(page, 'Quickdish.example');
    expect(typeless.receiptKind === 'pdf', `a typeless PDF is ${typeless.receiptKind}`);
    await page.run(`document.querySelector('#sheet .receiptoff').click()`);
    await page.until(`!!byText_('#sheet button', 'Add a receipt')`, '“Add a receipt” after removing the typeless PDF');
    await finished(page);
  });

  await withState('details', '', async (dev) => {
    await check('a receipt opens full screen on a tap, and Escape closes only the view', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      await page.run(`document.querySelector('#sheet .receiptview').click()`);
      await page.until(`!!document.querySelector('#sheet .receiptfull img')`, 'the full view');
      const size = await page.run(`(() => {
        const r = document.querySelector('#sheet .receiptfull').getBoundingClientRect();
        const p = document.querySelector('#sheet .panel').getBoundingClientRect();
        return r.width >= p.width - 1 && r.height >= p.height - 1;
      })()`);
      expect(size, 'the full view does not cover the sheet');
      await pressKey(page, 'Escape');
      await page.until(`!document.querySelector('#sheet .receiptfull')`, 'the view to close');
      expect(await holdsOpen(page), 'Escape closed the sheet with the view');
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .receiptview')`), 'focus did not return to the receipt');
      await page.run(`document.querySelector('#sheet .receiptview').click()`);
      await page.until(`!!document.querySelector('#sheet .receiptfull')`, 'the full view again');
      await page.run(`document.querySelector('#sheet .receiptfull').click()`);
      await page.until(`!document.querySelector('#sheet .receiptfull')`, 'a tap to close the view');
      await finished(page);
    });

    await check('removing the receipt brings “Add a receipt” back and drops the camera', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      await page.run(`document.querySelector('#sheet .receiptoff').click()`);
      await page.until(`!!byText_('#sheet button', 'Add a receipt')`, '“Add a receipt”');
      const [coffee] = await purchasesOf(page, 'Harbour Cafe');
      expect(!coffee.receipt, 'the server still has the receipt');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await page.until(
        `!!byText_('.list button.buy', 'Morning coffee') && !byText_('.list button.buy', 'Morning coffee').querySelector('.memo svg')`,
        'the camera to leave the week row',
      );
      await finished(page);
    });

  });

  await withState('details', '', async (dev) => {
    await check('Escape closes the receipt view, then a title edit, then the open list, then the sheet', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Morning coffee');
      await openList(page);
      await page.run(`document.querySelector('#sheet .receiptview').click()`);
      await page.until(`!!document.querySelector('#sheet .receiptfull')`, 'the full view');
      await pressKey(page, 'Escape');
      await page.until(`!document.querySelector('#sheet .receiptfull')`, 'the view to close');
      expect(await page.run(`!document.querySelector('#sheet .catpick').hidden`), 'Escape on the view also folded the list');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await pressKey(page, 'Escape');
      expect(!(await page.run(`!!document.querySelector('#sheet input.titleedit')`)), 'Escape did not end the title edit');
      expect(await page.run(`!document.querySelector('#sheet .catpick').hidden`), 'Escape on the edit also folded the list');
      await pressKey(page, 'Escape');
      await page.until(`document.querySelector('#sheet .catpick').hidden`, 'the list to fold');
      expect(await holdsOpen(page), 'Escape on the list also closed the sheet');
      await pressKey(page, 'Escape');
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a person chooses their time zone from their profile', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await tap(page, 'button.row', 'Time zone');
      await page.until(`heading_() === 'Time zone'`, 'the time zone picker');
      expect(/Automatic/.test(await page.run(`top_().innerText`)), 'the picker does not offer automatic');
      await tap(page, 'label.way', 'Asia/Tokyo');
      await fits(page);
      await page.run(`top_().querySelector('button.save').click()`);
      await page.until(`heading_() === 'Your profile' && /Asia\\/Tokyo/.test(top_().innerText)`, 'the chosen zone on the profile');
      const profile = await asJson(page, '/api/profile');
      expect(profile.person.timeZone === 'Asia/Tokyo', `the profile saved ${profile.person.timeZone}`);
      await tap(page, 'button.row', 'Time zone');
      await page.until(`heading_() === 'Time zone'`, 'the time zone picker');
      await tap(page, 'label.way', 'Automatic');
      await page.run(`top_().querySelector('button.save').click()`);
      await page.until(`heading_() === 'Your profile' && /Automatic/.test(top_().innerText)`, 'automatic again');
      const cleared = await asJson(page, '/api/profile');
      expect(cleared.person.timeZone === '', `the profile kept ${cleared.person.timeZone}`);
      await fits(page);
      await finished(page);
    });
  });

  // ---- every transaction in the list, and the budget's top-up due and late

  // The list's row that holds every one of the words, as the page shows it.
  const rowWith = (...words) =>
    `[...document.querySelectorAll('.list li')].find((li) => ${quoted(words)}.every((w) => li.textContent.includes(w)))`;
  const listRow = async (page, ...words) => {
    await page.until(`!!(${rowWith(...words)})`, `the row with ${words.join(' and ')}`);
    return page.run(`${rowWith(...words)}.textContent`);
  };
  const rowIs = (page, selector, ...words) => page.run(`!!(${rowWith(...words)})?.matches(${quoted(selector)})`);
  const dayTotal = (page, date) => page.run(`document.querySelector('.list .day[data-k=${quoted(date)}] span')?.textContent.trim()`);
  const nowOf = async (page) => (await asJson(page, '/api/period?ago=0')).period.now;
  const daysOf = async (page) => (await asJson(page, '/api/period?ago=0')).period.days;
  // Flips the switch of the open sheet, waits for the server to have it, and closes the sheet, where the list catches up.
  const flipExcluded = async (page, id, excluded) => {
    await page.run(`document.getElementById('exclude-switch').click()`);
    await page.until(
      `fetch('/api/period?ago=0').then((r) => r.json()).then((j) => j.period.days.flatMap((d) => d.purchases).find((p) => p.id === ${quoted(id)}).excluded === ${excluded})`,
      `the purchase to be ${excluded ? 'left out' : 'counted'}`,
    );
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
  };

  await everyLook('the list says what each kind of transaction is, and fades the ones that do not count', 'every-kind', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const words = [
      [['Roadside Fuel'], 'refund'],
      [['Sam Quill'], 'money in'],
      [['Interest'], 'money in'],
      [['To EUR Savings'], 'between your accounts'],
      [['Amazon'], 'card check'],
      [['Harbour Cafe', 'declined'], 'declined'],
      [['Exchanged to USD'], 'exchange'],
      [['Lantern Books'], 'cancelled'],
    ];
    for (const [find, word] of words) {
      const text = await listRow(page, ...find);
      expect(text.includes(word), `the row of ${find} reads “${text}” and not ${word}`);
    }
    expect(!(await page.run(`document.querySelector('.list').textContent.includes('oney back')`)), 'a row still says money back');
    for (const find of [['Amazon'], ['To EUR Savings'], ['Harbour Cafe', 'declined'], ['Lantern Books'], ['Exchanged to USD']]) {
      expect(await rowIs(page, 'li.off', ...find), `${find} is not faded and struck`);
    }
    for (const find of [['Alex Robin Sample'], ['Roadside Fuel'], ['Sam Quill'], ['Corner Grocer']]) {
      expect(!(await rowIs(page, 'li.off', ...find)), `${find} is faded though it counts`);
    }
    // Money in that counts is green with a plus.
    for (const name of ['Sam Quill', 'Roadside Fuel']) {
      const text = await page.run(`${rowWith(name)}.querySelector('.sum em').textContent`);
      const green = await page.run(`${rowWith(name)}.querySelector('.sum em').classList.contains('back')`);
      expect(text.startsWith('+') && green, `${name} shows “${text}”, green ${green}`);
    }
    // The card repayment counts as spending, and is not left out.
    expect(!(await listRow(page, 'Alex Robin Sample')).includes('xcluded'), 'the card repayment is called excluded');
    await fits(page);
    await snap(page, 'every-kind');
    await finished(page);
  });

  await withState('every-kind', '', async (dev) => {
    await check('a day with only rows that do not count shows no total, and a day with spending does', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const days = await daysOf(page);
      const [today, ...older] = days;
      expect(/\d/.test(await dayTotal(page, today.date)), `the day of spending shows “${await dayTotal(page, today.date)}”`);
      // The oldest day counts one purchase and one top-up; leaving the purchase out leaves nothing that counts.
      const last = older.at(-1);
      expect(/\d/.test(await dayTotal(page, last.date)), 'the oldest day has a total to begin with');
      const spent = last.purchases.find((p) => !p.topUp);
      await openPurchaseSheet(page, 'Quickdish.example');
      await flipExcluded(page, spent.id, true);
      await page.until(`document.querySelector('.list .day[data-k=${quoted(last.date)}] span')?.textContent.trim() === ''`, 'the day total to go');
      await finished(page);
    });

    await check('money in that is left out stays faded with its plus, and is no longer green', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const sam = (await daysOf(page)).flatMap((d) => d.purchases).find((p) => p.name === 'Sam Quill');
      await openPurchaseSheet(page, 'Sam Quill');
      await flipExcluded(page, sam.id, true);
      await page.until(`!!(${rowWith('Sam Quill')})?.matches('li.off')`, 'the row to fade');
      const text = await page.run(`${rowWith('Sam Quill')}.querySelector('.sum em').textContent`);
      const green = await page.run(`${rowWith('Sam Quill')}.querySelector('.sum em').classList.contains('back')`);
      expect(text.startsWith('+') && !green, `Sam Quill left out shows “${text}”, green ${green}`);
      await openPurchaseSheet(page, 'Sam Quill');
      const big = await page.run(`document.querySelector('#sheet .paid').className + '|' + document.querySelector('#sheet .paid').textContent`);
      expect(!big.includes('back') && big.includes('+'), `the sheet amount of Sam Quill left out reads ${big}`);
      const paidBack = () => page.run(`document.querySelector('#sheet .paid').classList.contains('back')`);
      await flipExcluded(page, sam.id, false);
      await openPurchaseSheet(page, 'Sam Quill');
      expect(await paidBack(), 'the sheet amount of Sam Quill counted is not green');
      await page.run(`document.getElementById('exclude-switch').click()`);
      await page.until(`document.querySelector('#sheet .paid').classList.contains('off')`, 'the sheet amount to fade');
      expect(!(await paidBack()), 'the sheet amount stays green right after leaving it out');
      await page.run(`document.getElementById('exclude-switch').click()`);
      await page.until(`!document.querySelector('#sheet .paid').classList.contains('off')`, 'the sheet amount to come back');
      expect(await paidBack(), 'the sheet amount is not green again right after counting it');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      await finished(page);
    });

    await check('the category list of money in holds income categories only', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Sam Quill');
      await openList(page);
      const { categories } = await asJson(page, '/api/period?ago=0');
      const rows = await rowsOfList(page);
      const income = categories.filter((c) => c.income).map((c) => c.name);
      expect(rows.join() === [...income, 'Uncategorised'].join(), `the list reads ${rows.join(', ')}, not ${income.join(', ')} and Uncategorised`);
      for (const name of ['Budget allowance', 'Salary', 'Interest', 'Gifts', 'Other income']) {
        expect(rows.includes(name), `the income list has no ${name}`);
      }
      await finished(page);
    });

    await check('the sheet of a declined row says declined and not pending', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await listRow(page, 'Harbour Cafe', 'declined');
      await page.run(`${rowWith('Harbour Cafe', 'declined')}.querySelector('button.buy').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
      await settleSheet(page);
      const line = await page.run(`document.querySelector('#sheet .kindline').textContent`);
      expect(/declined/i.test(line) && !/pending/i.test(line), `the kind line reads “${line}”`);
      await finished(page);
    });

    await check('the card repayment can be left out of the figures from its sheet, and put back', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // The week is already overspent here, so budget left stays at nothing; what was spent shows the change.
      const spent = async () => (await asJson(page, '/api/period?ago=0')).period.spent;
      const before = await spent();
      const repayment = (await daysOf(page))[0].purchases.find((p) => p.name === 'Alex Robin Sample');
      await openPurchaseSheet(page, 'Alex Robin Sample');
      expect(await page.run(`document.getElementById('sheet').textContent.includes('Exclude from analytics')`), 'the sheet has no Exclude from analytics');
      expect(!(await page.run(`document.getElementById('exclude-switch').checked`)), 'the repayment starts counted, not excluded');
      await flipExcluded(page, repayment.id, true);
      await page.until(`!!(${rowWith('Alex Robin Sample')})?.matches('li.off')`, 'the row to fade');
      expect((await spent()) === before - 612_35, `the spending went from ${before} to ${await spent()}`);
      expect((await daysOf(page))[0].purchases.find((p) => p.name === 'Alex Robin Sample').excluded, 'the server does not have it excluded');
      await openPurchaseSheet(page, 'Alex Robin Sample');
      await flipExcluded(page, repayment.id, false);
      await page.until(`!(${rowWith('Alex Robin Sample')})?.matches('li.off')`, 'the row to come back');
      expect((await spent()) === before, `the spending is ${await spent()} and not ${before} again`);
      await finished(page);
    });
  });

  await everyLook('the budget top-up that came is tinted, named, and cannot be left out', 'budget-here', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const text = await listRow(page, 'Budget allowance');
    expect(text.includes('Budget allowance'), 'the top-up has no badge');
    expect(await rowIs(page, 'li.topup', 'Budget allowance'), 'the top-up row is not tinted');
    const said = await page.run(`${rowWith('Budget allowance')}.querySelectorAll('small.badge, small.cat').length`);
    expect(said === 1, `the top-up row names its allowance ${said} times, not once`);
    // A top-up given another category shows it beside the badge.
    const topUp = (await daysOf(page)).flatMap((d) => d.purchases).find((p) => p.topUp);
    const { categories } = await asJson(page, '/api/period?ago=0');
    const salary = categories.find((c) => c.name === 'Salary');
    const give = (id) => ask(page, 'PUT', `/api/purchases/${encodeURIComponent(topUp.id)}/category`, { categoryId: id });
    const [saved] = await give(salary.id);
    expect(saved === 200, `giving the top-up Salary answered ${saved}`);
    await page.open(dev.address);
    await page.run(PAGE_HELPERS);
    await page.settled();
    const named = await page.run(`${rowWith('Budget allowance')}.querySelectorAll('small.badge, small.cat').length`);
    expect(named === 2 && (await listRow(page, 'Budget allowance')).includes('Salary'), `the top-up given Salary shows ${named} lines`);
    const [back] = await give(categories.find((c) => c.allowance).id);
    expect(back === 200, `putting the top-up back answered ${back}`);
    await page.open(dev.address);
    await page.run(PAGE_HELPERS);
    await page.settled();
    await openPurchaseSheet(page, 'Budget allowance');
    const locked = await page.run(`document.getElementById('exclude-switch').disabled && !document.getElementById('exclude-switch').checked`);
    expect(locked, 'the switch of the top-up is not locked off');
    const sheet = await page.run(`document.getElementById('sheet').textContent`);
    expect(sheet.includes('This sets the budget'), `the sheet does not say the top-up sets the budget: ${sheet.slice(0, 200)}`);
    await fits(page);
    await snap(page, 'budget-here');
    await finished(page);
  });

  await everyLook('a budget top-up due today shows a hollow budget and says it has not come', 'budget-due', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await page.until(`!!document.querySelector('.split > .due')`, 'the hollow budget line');
    const line = await page.run(`document.querySelector('.split > .due').textContent`);
    expect(line.includes('due today'), `the budget line reads “${line}”`);
    expect(!(await page.run(`!!document.querySelector('.split > .late')`)), 'the budget line is late on the day it is due');
    const said = await page.run(`document.querySelector('p.say').textContent`);
    expect(/hasn.t arrived yet/.test(said) && said.includes('due today'), `the sentence reads “${said}”`);
    expect((await page.run(`document.querySelector('.week').dataset.tone`)) === 'ok', 'the top kept the calm colour on the day it is due');
    await fits(page);
    await snap(page, 'budget-due');
    await finished(page);
  });

  await everyLook('a budget top-up a day late turns the top to the warning colour and says so', 'budget-late', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const { expected } = await nowOf(page);
    const weekday = new Date(`${expected.on}T00:00:00Z`).toLocaleDateString('en-GB', { weekday: 'long', timeZone: 'UTC' });
    await page.until(`!!document.querySelector('.split > .due.late')`, 'the hollow, late budget line');
    const line = await page.run(`document.querySelector('.split > .due.late').textContent`);
    expect(line.includes(`due ${weekday}`), `the budget line reads “${line}”, expected due ${weekday}`);
    await page.until(`document.querySelector('.week').dataset.tone === 'fast'`, 'the warning colour');
    const said = await page.run(`document.querySelector('p.say').textContent`);
    expect(said.includes('is a day late') && said.includes(`It was due ${weekday}.`), `the sentence reads “${said}”, expected a day late, due ${weekday}`);
    await fits(page);
    await snap(page, 'budget-late');
    await finished(page);
  });

  await withState('every-kind', '', async (dev) => {
    await check('a category added from money in is an income category, and is the one picked', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Sam Quill');
      await openList(page);
      await setField(page, '#sheet input.search', 'Side work');
      await page.run(`document.querySelector('#sheet .catadd').click()`);
      await settleSheet(page);
      await page.run(`document.querySelector('#sheet .catsave').click()`);
      await page.until(`document.querySelector('#sheet .catbtn small').textContent === 'Side work'`, 'Side work to be picked');
      const saved = (await asJson(page, '/api/period?ago=0')).categories.find((c) => c.name === 'Side work');
      expect(saved?.income === true, `the server has ${JSON.stringify(saved)}`);
      await finished(page);
    });
  });

  // ---- a category removed while a goal's sheet still offers it

  const goalsOf = async (page) => (await asJson(page, '/api/goals')).goals;
  const onGoals = async (dev) => {
    const page = await open(dev.address, phone);
    await page.settled();
    await page.run(`document.querySelector('button.me').click()`);
    await tap(page, '[role=menuitem]', 'Goals', 'document');
    await page.until(`!!top_().querySelector('.gl-new')`, 'the goals');
    return page;
  };
  const removeCategory = async (page, id) => {
    const [status] = await ask(page, 'DELETE', `/api/categories/${id}`);
    expect(status === 204, `removing the category answered ${status}`);
  };
  // The first try is refused, and Retry then holds.
  const retried = async (page, id) => {
    await page.run(`document.querySelector('#sheet form button[type=submit]').click()`);
    await page.until(`!!document.querySelector('#sheet .gl-failed')`, 'Not saved');
    await page.until(`!document.querySelector('#sheet form input[name=category][value="${id}"]')`, 'the removed category to leave the sheet');
    await page.run(`document.querySelector('#sheet .gl-failed button').click()`);
  };

  await withState('goals-usual', '', async (dev) => {
    await check('a goal is still saved after the category its edit sheet shows was removed', async () => {
      const page = await onGoals(dev);
      const goal = (await goalsOf(page)).find((g) => g.name === 'Washing machine');
      await page.run(`budget.goalSheets.open(${goal.id})`);
      await tap(page, '#sheet button', 'Edit', 'document');
      await page.until(`!!document.querySelector('#sheet form.gl-edit')`, 'the edit sheet');
      await setField(page, '#sheet input[name=name]', 'Washer');
      await removeCategory(page, goal.category);
      await retried(page, goal.category);
      await page.until(`!document.querySelector('#sheet form.gl-edit')`, 'the save to hold');
      const now = (await goalsOf(page)).find((g) => g.id === goal.id);
      expect(now.name === 'Washer' && now.category === 0, `the server has ${JSON.stringify([now.name, now.category])}`);
      await finished(page, ['400']);
    });

    await check('a new goal is still added after the category picked for it was removed', async () => {
      const page = await onGoals(dev);
      await page.run(`budget.goalSheets.add()`);
      await setField(page, '#sheet input[name=name]', 'Paddle board');
      await setField(page, '#sheet input[name=price]', '300');
      const id = (await asJson(page, '/api/goals')).categories.find((c) => c.name === 'Travel').id;
      await page.run(`document.querySelector('#sheet input[name=category][value="${id}"]').click()`);
      await removeCategory(page, id);
      await retried(page, id);
      await page.until(`document.getElementById('sheet').hidden`, 'the save to hold');
      expect((await goalsOf(page)).some((g) => g.name === 'Paddle board'), 'the goal was not added');
      await finished(page, ['400']);
    });
  });

  // ---- the tracking start: older purchases go, and come back with the start

  await everyLook('the admin sets the tracking start, and moves it back', 'usual', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const before = await asJson(page, '/api/period?ago=0');
    await inSettings(page);
    await tap(page, 'button.row', 'Tracking everything');
    await page.until(`heading_() === 'Tracking from'`, 'the tracking screen');
    const from = await dayFrom(page, -3);
    await pickDay(page, 'button[name=from]', from);
    await page.until(`/\\d+ older purchases will be hidden/.test(top_().innerText)`, 'the count of purchases to hide');
    const note = await page.run(`top_().querySelector('.note').innerText`);
    expect(/stay stored/.test(note) && /balance does not change/.test(note), `the note says: ${note}`);
    await fits(page);
    await snap(page, 'tracking-from');
    await page.run(`top_().querySelector('button.save').click()`);
    await page.until(`heading_() === 'Settings' && !!byText_('button.row', 'Tracking from', top_())`, 'the row that names the start');
    await snap(page, 'settings-tracking');

    for (const found of await periods(page)) {
      expect(found.trackFrom === from, `a period says tracking starts ${found.trackFrom}, not ${from}`);
    }
    const after = await asJson(page, '/api/period?ago=0');
    const dates = after.period.days.flatMap((day) => day.purchases.map((one) => one.date));
    expect(dates.length > 0 && dates.every((date) => date >= from), `a purchase before ${from} is still shown: ${dates}`);
    expect(dates.length < before.period.days.flatMap((day) => day.purchases).length, 'no purchase was hidden');
    const [status] = await ask(page, 'GET', `/api/period?ago=${(await periods(page)).length}`);
    expect(status === 404, `going back past the start answered ${status}`);

    await tap(page, 'button.row', 'Tracking from');
    await page.until(`heading_() === 'Tracking from'`, 'the tracking screen again');
    await tap(page, 'button', 'Track everything instead');
    await page.run(`top_().querySelector('button.save').click()`);
    await page.until(`heading_() === 'Settings' && !!byText_('button.row', 'Tracking everything', top_())`, 'tracking everything again');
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

    const openBudgets = async () => {
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
    };
    const group = (name) => page.run(`!!byText_('h2, h3, .sec, .group', ${quoted(name)}, top_())`);
    async function newBudget(daysFromToday, amount) {
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget screen');
      const first = await dayFrom(page, daysFromToday);
      await pickDay(page, 'button[name=first]', first);
      await type(page, 'input[name=amount]', amount);
      await page.run(`top_().querySelector('input[name=every][value=week]').click()`);
      await page.until(`!!top_().querySelector('.note') && !top_().querySelector('.note').hidden`, 'what the screen says of it');
      return first;
    }
    const save = async () => {
      await page.run(`top_().querySelector('button.save').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list again');
      await pause(500);
    };

    // a later one changes nothing that has been
    await openBudgets();
    await snap(page, 'budgets');
    await newBudget(14, '500');
    await fits(page);
    await snap(page, 'budget-new');
    await save();
    expect((await backWord(page)) === 'Settings', `the list of budgets leads back to ${await backWord(page)} after adding one`);
    expect(await group('Later'), 'no later group in the list');
    expect(/€500 a week/.test(await page.run(`top_().innerText`)), 'the later budget is not listed');
    expect(same(await periods(page)), 'a budget that begins later changed a period');
    await snap(page, 'budgets-later');

    // an earlier one covers the weeks since its day and no others
    const first = await newBudget(-21, '400');
    await save();
    expect(await group('Earlier'), 'no earlier group in the list');
    const found = await periods(page);
    expect(found[0].budget === 40000, `this week has ${found[0].budget}, not 40000`);
    expect(before(found, first), 'a week before the new budget changed');
    await snap(page, 'budgets-earlier');

    // changing it changes its weeks
    await tap(page, 'button.row', '€400 a week');
    await page.until(`heading_() === '€400 a week'`, 'the screen of that budget');
    await type(page, 'input[name=amount]', '420');
    await page.until(`/Changes the \\d+ weeks?/.test(top_().innerText)`, 'what the change would do');
    // another length changes the days periods begin on, and the count still says what the periods are
    await page.run(`top_().querySelector('input[name=every][value=month]').click()`);
    await page.until(`/A new month starts/.test(top_().innerText)`, 'the words about the new length');
    expect(/Changes the \d+ weeks?/.test(await page.run(`top_().innerText`)), 'the count of periods changed by a month budget is not in weeks');
    await page.run(`top_().querySelector('input[name=every][value=week]').click()`);
    await page.until(`/Changes the \\d+ weeks?/.test(top_().innerText) && !/A new month starts/.test(top_().innerText)`, 'the words for the same length');
    await snap(page, 'budget-change');
    await save();
    expect(/€420 a week/.test(await page.run(`top_().innerText`)), 'the changed amount is not listed');
    const changed = await periods(page);
    expect(changed[0].budget === 42000 && before(changed, first), 'changing it changed more or less than its weeks');

    // removing it lets the one before carry on
    await tap(page, 'button.row', '€420 a week');
    await page.until(`heading_() === '€420 a week'`, 'the screen of that budget again');
    await tap(page, 'button', 'Remove this budget');
    await tap(page, 'button', 'Remove budget', 'document');
    await page.until(`heading_() === 'Budgets' && !/€420/.test(top_().innerText)`, 'the list without it');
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
      const day = () => page.run(`top_().querySelector('select[name=day]').selectedOptions[0].textContent`);
      const pick = (every) => page.run(`top_().querySelector('input[name=every][value=${every}]').click()`);
      for (const [every, saved, other, start] of [
        ['week', 'Sunday', 'month', 'The 1st'],
        ['month', 'The 7th', 'week', 'Monday'],
      ]) {
        const budget = { first: '', matched: false, pick: '', amount: 40000, every, day: 7 };
        const [status] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
        expect(status === 204, `saving the budget answered ${status}`);
        await page.open(`${dev.site}/`);
        await page.run(PAGE_HELPERS);
        await inSettings(page);
        await page.run(`top_().querySelector('button.row').click()`);
        await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
        await tap(page, 'button.row', '€400');
        await page.until(`!!top_().querySelector('select[name=day]')`, 'the day it starts on');
        expect((await day()) === saved, `a budget that starts on ${saved} shows ${await day()}`);
        await pick(other);
        expect((await day()) === start, `from ${saved}, another length starts on ${await day()}, not ${start}`);
        await pick(every);
        expect((await day()) === saved, `back at the saved length it starts on ${await day()}, not ${saved}`);
      }
      await finished(page);
    });
  });

  // ---- an installation from before the list of budgets keeps its finished days as single days

  await withState('updated', '', async (dev) => {
    const toBudgets = async (page) => {
      await inSettings(page);
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
    };
    const saved = async (page) => {
      await page.run(`top_().querySelector('button.save').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list again');
    };
    await check('days kept without a budget claim no amount, and turn into weeks once the transfer is saved', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const days = (await periods(page)).filter((one) => one.first === one.last);
      expect(days.length > 50 && days.every((one) => one.budget === null), `${days.length} single days, with budgets`);
      await toBudgets(page);
      const row = await page.run(`byText_('.row', 'The beginning to', top_()).innerText`);
      expect(/No budget/.test(row) && !/€|every day/.test(row), `the row for the days reads: ${row}`);
      await tap(page, 'button.row', 'No budget');
      await page.until(`!!top_().querySelector('#matched')`, 'the screen of those days');
      expect(await page.run(`top_().querySelector('#matched').checked`), 'matching is not on for the days');
      expect(await page.run(`!top_().querySelector('button.save').disabled`), 'the weekly transfer cannot be saved over the days');
      await page.until(`/Changes the \\d+ (days|weeks)/.test(top_().innerText)`, 'what the change would do');
      await saved(page);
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
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      await tap(page, 'button.row', 'No budget');
      await page.until(`!!top_().querySelector('#matched')`, 'the screen of those days');
      await page.run(`top_().querySelector('#matched').click()`);
      await page.until(`!!top_().querySelector('input[name=every]')`, 'the fields by hand');
      expect(await page.run(`top_().querySelector('input[name=every]:checked').value`) === 'week', 'it does not start on weeks');
      await type(page, 'input[name=amount]', '400');
      await page.run(`top_().querySelector('button.save').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list again');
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
      await page.run(`top_().querySelector('button.row').click()`);
      await page.until(`heading_() === 'Budgets'`, 'the list of budgets');
      await tap(page, 'button', 'Add a budget');
      await page.until(`heading_() === 'New budget'`, 'the new budget screen');
      return page;
    };
    await check('the first day of a budget that cannot start from the beginning does not say it can', async () => {
      const page = await toNew();
      expect(!/From the beginning/.test(await page.run(`top_().querySelector('.shown').textContent`)), 'the empty first day offers the beginning');
      await pickDay(page, 'button[name=first]', '2026-10-05');
      await page.run(`top_().querySelector('button[name=first]').click()`);
      expect(!(await page.run(`!!document.querySelector('.cal-clear')`)), 'the first day can be cleared');
    });
    await check('the preview does not say a budget without an amount ends', async () => {
      const page = await toNew();
      await pickDay(page, 'button[name=first]', '2026-10-05');
      await type(page, 'input[name=amount]', '200');
      await page.run(`top_().querySelector('input[name=every][value=week]').click()`);
      await page.until(`/Changes the \\d+/.test(top_().innerText)`, 'what the change would do');
      const said = await page.run(`top_().innerText`);
      expect(!/No budget ends on/.test(said), `the preview says: ${said}`);
    });
  });

  // ---- choosing among 25 cards

  await everyLook('the admin chooses cards among many, by search and by digits', 'settings-many', 'alex', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await inSettings(page);
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    const older = () => page.run(`+(top_().innerText.match(/(\\d+) older cards? (?:aren|isn)’t listed/) || [])[1]`);
    const olderBefore = await older();
    expect(olderBefore === 6, `Sam’s page counts ${olderBefore} older cards, not 6`);
    expect((await backWord(page)) === 'Settings', `a person’s page leads back to ${await backWord(page)}`);
    await snap(page, 'person-cards');
    await tap(page, 'button', 'Choose cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards');
    await fits(page);

    const rows = () => page.run(`[...top_().querySelectorAll('label.way, .way')].filter((r) => r.offsetParent && r.querySelector('input[type=checkbox]')).map((r) => r.innerText.replace(/\\s+/g, ' ').trim())`);
    const done = () => page.run(`byText_('button.btn.main', 'Done', top_()).textContent.trim()`);
    const tickedRows = () => page.run(`[...top_().querySelectorAll('input[type=checkbox]')].filter((i) => i.offsetParent && i.checked).length`);
    const all = await rows();
    expect(all.length >= 19, `only ${all.length} cards are listed of the 19 that were used lately or are Sam’s`);
    expect((await done()) === 'Done, 6 cards', `the button says ${await done()}`);
    const inReach = await page.run(`(() => { const b = byText_('button.btn.main', 'Done', top_()).getBoundingClientRect(); return b.bottom <= innerHeight && b.top >= 0; })()`);
    expect(inReach, 'the button that finishes is out of reach of the window');
    await snap(page, 'cards');

    // by the name of a shop: only the cards used at one of that name
    await type(page, 'input.search', 'tide');
    await page.until(`/cards? used at a shop like/.test(top_().innerText)`, 'the search to narrow the list');
    const found = await rows();
    expect(found.some((row) => /4113/.test(row)) && !found.some((row) => /4101/.test(row)), `searching tide found ${JSON.stringify(found)}`);
    await snap(page, 'cards-search');
    // by digits, and a tick made during a search is kept
    await type(page, 'input.search', '4107');
    await page.until(`/Lantern Books/.test(top_().innerText) && !/Mastercard 4113/.test(top_().innerText)`, 'the search by digits');
    expect((await rows()).length === 1, `searching 4107 found ${JSON.stringify(await rows())}`);
    await page.run(`top_().querySelector('input[type=checkbox]:not(:checked)').click()`);
    expect((await done()) === 'Done, 7 cards', `after a tick the button says ${await done()}`);
    // nothing fits
    await type(page, 'input.search', 'zzzzq');
    await page.until(`/nothing|no card|No card/i.test(top_().innerText)`, 'the line that nothing fits');
    await snap(page, 'cards-none');
    await type(page, 'input.search', '');
    await page.until(`/Mastercard 4101/.test(top_().innerText)`, 'the whole list again');
    expect((await tickedRows()) === 7 && (await done()) === 'Done, 7 cards', 'the ticks made before and during the search were not all kept');
    await page.run(`byText_('button.btn.main', 'Done', top_()).click()`);
    await page.until(`heading_() === 'Sam'`, 'Sam’s page again');
    await page.run(`top_().querySelector('button.save').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings after saving');

    // the cards of Sam now include it, and the older ones are still not listed, or ticked away
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam' && /Card 4107|Mastercard 4107/.test(top_().innerText)`, 'the card on Sam’s page');
    expect((await older()) === 6, 'saving the list changed how many older cards there are');
    await fits(page);
    await page.run(`top_().querySelector('button.backto').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings');

    // a later tracking start leaves more cards out, and says so
    await tap(page, 'button.row', 'Tracking from');
    await page.until(`heading_() === 'Tracking from'`, 'the tracking screen');
    await pickDay(page, 'button[name=from]', await dayFrom(page, 0));
    await page.until(`/\\d+ older purchases will be hidden/.test(top_().innerText)`, 'the note');
    await page.run(`top_().querySelector('button.save').click()`);
    await page.until(`heading_() === 'Settings'`, 'Settings after the start');
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    const now = await older();
    expect(now > 6, `with tracking from today, ${now} older cards are not listed`);

    // the digits of an older card say that it was used before, and whose it is
    await tap(page, 'button', 'Choose cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards again');
    await type(page, 'input.digits', '4101');
    await page.until(`/Mastercard 4101/.test(top_().innerText)`, 'the older card in the list');
    const said = await page.run(`byText_('label.way', '4101', top_()).innerText.replace(/\\s+/g, ' ')`);
    expect(/before tracking began/.test(said) && /Alex/.test(said) && !/Not used yet/.test(said), `the older card reads: ${said}`);
    await finished(page);
  });

  // ---- naming a card

  const toCards = async (page) => {
    await page.settled();
    await inSettings(page);
    await tap(page, 'button.row', 'Sam');
    await page.until(`heading_() === 'Sam'`, 'Sam’s page');
    await tap(page, 'button', 'Choose cards');
    await page.until(`heading_() === 'Sam’s cards'`, 'the screen to choose cards');
    // The page slides in, and a real press has to land where it ends up.
    await page.until(`/\\(0px/.test(top_().style.transform) && !top_().getAnimations({ subtree: true }).some((a) => a.playState === 'running' && a.effect.getTiming().iterations === 1)`, 'the page to come to rest');
  };
  const cardRow = (digits) => `top_().querySelector('[data-way="card/${digits}"]')`;
  const ticked = (page, digits) => page.run(`${cardRow(digits)}.querySelector('input[type=checkbox]').checked`);
  const rowSays = (page, digits) => page.run(`${cardRow(digits)}.innerText.replace(/\\s+/g, ' ').trim()`);
  const nameField = (digits) => `${cardRow(digits)}?.querySelector('input.titleedit')`;
  const cardName = async (page, digits) =>
    (await asJson(page, '/api/settings')).ways.find((way) => way.kind === 'card' && way.last4 === digits).name || '';
  // Keys a character at a time, so that a Space reaches the row as a key and not only as text.
  const typeKeys = async (page, text) => {
    for (const key of text) {
      const code = key === ' ' ? { code: 'Space', windowsVirtualKeyCode: 32 } : {};
      await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key, text: key, ...code });
      await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key, ...code });
    }
  };
  const startRename = async (page, digits) => {
    await pressOn(page, `${cardRow(digits)}.querySelector('button.pencil')`);
    await page.until(`document.activeElement === ${nameField(digits)}`, `the field for card ${digits}`);
  };

  await everyLook('a card is renamed in its row without being ticked, and found by its new name', 'settings-many', 'alex', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await toCards(page);
    const [digits, other] = await page.run(
      `[...top_().querySelectorAll('[data-way^="card/"]')].slice(0, 2).map((row) => row.dataset.way.slice(5))`,
    );
    const plain = await page.run(
      `[...top_().querySelectorAll('label.way')].every((row) => !!row.querySelector('button.pencil') === row.dataset.way.startsWith('card/'))`,
    );
    expect(plain, 'the pencils are not on the cards alone');
    const was = await ticked(page, digits);
    const old = `Mastercard ${digits}`;

    await startRename(page, digits);
    expect((await ticked(page, digits)) === was, 'the pencil changed the tick');
    await typeKeys(page, 'Holiday pot');
    await pressOn(page, nameField(digits));
    expect((await ticked(page, digits)) === was, 'typing in the field changed the tick');
    await snap(page, 'card-editing');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(digits)} && ${cardRow(digits)}.innerText.includes('Holiday pot')`, 'the new name');
    expect((await cardName(page, digits)) === 'Holiday pot', 'the server did not get the name');
    expect((await ticked(page, digits)) === was, 'saving the name changed the tick');
    expect((await rowSays(page, digits)).startsWith(`Holiday pot ${old} `), `the renamed card reads: ${await rowSays(page, digits)}`);
    expect(
      await page.run(`document.activeElement === ${cardRow(digits)}.querySelector('button.pencil[aria-label="Rename Holiday pot"]')`),
      'focus is not back on the pencil',
    );
    await fits(page);
    await snap(page, 'card-renamed');

    // a tick not yet saved, made by a tap elsewhere in the row, survives a rename
    await pressOn(page, `${cardRow(other)}.querySelector('.t .hint')`);
    const draft = await ticked(page, other);
    await startRename(page, other);
    await typeKeys(page, 'Spare');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(other)} && ${cardRow(other)}.innerText.includes('Spare')`, 'the second name');
    expect((await ticked(page, other)) === draft, 'renaming lost a tick not yet saved');

    await startRename(page, digits);
    await typeKeys(page, 'Dropped');
    await pressKey(page, 'Escape');
    await page.until(`!${nameField(digits)}`, 'the field to close');
    expect((await page.run(`heading_()`)) === 'Sam’s cards', 'Escape left the page');
    expect((await cardName(page, digits)) === 'Holiday pot', 'Escape saved what was typed');

    for (const wanted of ['holiday', digits, `mastercard ${digits}`]) {
      await type(page, 'input.search', wanted);
      await page.until(`top_().querySelectorAll('[data-way^="card/"]').length === 1`, `the search for ${wanted}`);
      expect((await rowSays(page, digits)).includes('Holiday pot'), `searching ${wanted} lost the name`);
      expect(
        (await page.run(`${cardRow(digits)}.querySelector('mark.hit')?.textContent.toLowerCase()`)) === wanted,
        `searching ${wanted} marks nothing`,
      );
      expect(/1 card matching/.test(await page.run(`top_().innerText`)), `searching ${wanted} is headed as a shop`);
    }
    await type(page, 'input.search', '');

    await reload(page);
    await toCards(page);
    expect((await rowSays(page, digits)).startsWith(`Holiday pot ${old} `), 'the name was lost by a reload');

    await startRename(page, digits);
    await setField(page, 'input.titleedit', '');
    await pressKey(page, 'Enter');
    await page.until(`!${nameField(digits)} && !${cardRow(digits)}.innerText.includes('Holiday pot')`, 'the bank’s name again');
    expect((await cardName(page, digits)) === '', 'the empty name was not cleared');
    expect((await rowSays(page, digits)).startsWith(`${old} `), `the cleared card reads: ${await rowSays(page, digits)}`);

    await failRequests(page, 'PATCH', `/api/cards/${digits}`);
    await startRename(page, digits);
    await typeKeys(page, 'Not kept');
    await pressKey(page, 'Enter');
    await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'the Not saved message');
    expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', 'the field lost what was typed');
    // A search draws the list again, and the field must come through it.
    await type(page, 'input.search', digits);
    expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', 'a search dropped what was typed');
    await finished(page);
  });

  // Holds back every save until the check lets it go, so that what happens meanwhile is no matter of timing.
  const holdSaves = (page) =>
    page.run(`(() => {
      const send = window.fetch;
      window.held_ = [];
      window.fetch = (url, options) =>
        options?.method === 'PATCH' ? new Promise((go) => window.held_.push(go)).then(() => send(url, options)) : send(url, options);
    })()`);
  const saveHeld = (page) => page.until('window.held_.length === 1', 'the save to be on its way');
  const firstCards = (page) =>
    page.run(`[...top_().querySelectorAll('[data-way^="card/"]')].slice(0, 3).map((row) => row.dataset.way.slice(5))`);

  await withState('settings-many', 'alex', async (dev) => {
    await check('a card’s saved name leaves alone the one being typed on another, and a tap meanwhile lands', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const [first, second, third] = await firstCards(page);
      await holdSaves(page);
      await startRename(page, first);
      await typeKeys(page, 'First');
      await startRename(page, second);
      await saveHeld(page);
      await typeKeys(page, 'Half');
      await page.run('window.held_.shift()()');
      await page.until(`!${nameField(first)} && ${cardRow(first)}.innerText.includes('First')`, 'the first name');
      await page.settled();
      expect(
        await page.run(`${nameField(second)}?.value === 'Half' && document.activeElement === ${nameField(second)}`),
        'the name being typed lost its field or the focus',
      );
      expect((await cardName(page, second)) === '', 'half a name was saved');

      await pressKey(page, 'Enter');
      await saveHeld(page);
      const was = await ticked(page, third);
      // Near the row's top edge, where a row above that grows would take the finger's release.
      const [x, y] = await page.run(`(() => {
        const row = ${cardRow(third)};
        row.scrollIntoView({ block: 'center' });
        const box = row.querySelector('.tickbox').getBoundingClientRect();
        return [box.x + box.width / 2, row.getBoundingClientRect().y + 5];
      })()`);
      await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
      await page.run('window.held_.shift()()');
      // The finger is still down when the save has been answered.
      await page.run('new Promise((done) => setTimeout(done, 300))');
      await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
      await page.until(`!${nameField(second)} && ${cardRow(second)}.innerText.includes('Half')`, 'the second name');
      expect((await ticked(page, third)) !== was, 'the tap during the save did nothing');
      await finished(page);
    });

    await check('the cards page takes nothing while Done waits for a name to be saved', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      // Cards no check before this one has named.
      const [first, second] = await page.run(
        `[...top_().querySelectorAll('[data-way^="card/"]')].slice(3, 5).map((row) => row.dataset.way.slice(5))`,
      );
      await holdSaves(page);
      await startRename(page, first);
      await typeKeys(page, 'Waited for');
      await pressOn(page, `top_().querySelector('.foot button')`);
      await saveHeld(page);
      await pressOn(page, `${cardRow(second)}.querySelector('button.pencil')`);
      await typeKeys(page, 'Half ty');
      expect(await page.run(`!${nameField(second)} && top_().querySelector('.foot button').disabled`), 'the page can still be used');
      await page.run('window.held_.shift()()');
      await page.until(`heading_() === 'Sam'`, 'Sam’s page');
      expect((await cardName(page, first)) === 'Waited for', 'the name was not saved');
      expect((await cardName(page, second)) === '', 'half a name was saved');
      await finished(page);
    });

    await check('a press on a card’s pencil or name field that ends elsewhere on the row ticks nothing', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const digits = await page.run(`[...top_().querySelectorAll('[data-way^="card/"]')].at(5).dataset.way.slice(5)`);
      const drag = async (from) => {
        const [x, y, toX, toY] = await page.run(`(() => {
          const row = ${cardRow(digits)};
          row.scrollIntoView({ block: 'center' });
          const a = row.querySelector('${from}').getBoundingClientRect(), b = row.querySelector('.t .hint').getBoundingClientRect();
          return [a.x + a.width / 2, a.y + a.height / 2, b.x + 4, b.y + b.height / 2];
        })()`);
        await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
        await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: toX, y: toY, button: 'left', buttons: 1 });
        await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: toX, y: toY, button: 'left', buttons: 0, clickCount: 1 });
      };
      const was = await ticked(page, digits);
      await drag('button.pencil');
      expect((await ticked(page, digits)) === was && !(await page.run(`!!${nameField(digits)}`)), 'the press from the pencil did something');
      // The keyboard still ticks after such a press.
      await page.run(`${cardRow(digits)}.querySelector('input[type=checkbox]').focus()`);
      await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: ' ', code: 'Space', windowsVirtualKeyCode: 32, text: ' ' });
      await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: ' ', code: 'Space', windowsVirtualKeyCode: 32 });
      expect((await ticked(page, digits)) !== was, 'the keyboard no longer ticks');
      await startRename(page, digits);
      await drag('input.titleedit');
      expect((await ticked(page, digits)) !== was, 'the press from the field changed the tick');
      await pressKey(page, 'Escape');
      await finished(page);
    });

    await check('a card’s name that cannot be saved keeps its page the first time, and can then be left behind', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const [, , digits] = await firstCards(page);
      await failRequests(page, 'PATCH', `/api/cards/${digits}`);
      await startRename(page, digits);
      await typeKeys(page, 'Not kept');
      const done = async () => {
        await page.run(`document.getElementById('toast').textContent = ''`);
        await pressOn(page, `top_().querySelector('.foot button')`);
        await page.until(`/Not saved/.test(document.getElementById('toast').textContent)`, 'why it was not saved');
      };
      await done();
      await page.settled();
      expect((await page.run(`heading_()`)) === 'Sam’s cards' && !(await sheetOpen(page)), 'Done did not simply stay on the page');
      expect(await page.run(`!top_().querySelector('.in[inert], .foot button:disabled')`), 'the page stayed busy');
      for (const wanted of ['zzzz', '']) {
        await type(page, 'input.search', wanted);
        expect((await page.run(`${nameField(digits)}?.value`)) === 'Not kept', `searching “${wanted}” dropped what was typed`);
      }
      await done();
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Discard your changes?'`, 'the question');
      expect(await page.run(`!document.getElementById('toast').classList.contains('on')`), 'the message lies over the question');
      await page.run(`byText_('#sheet button', 'Discard changes', document).click()`);
      await page.until(`heading_() === 'Sam'`, 'Sam’s page');
      expect((await cardName(page, digits)) === '', 'the name was saved after all');
      await finished(page, ['500']);
    });

    await check('a card is found by its name, however its apostrophe was typed', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      const digits = (await firstCards(page)).at(-1);
      await startRename(page, digits);
      // A phone's keyboard curls an apostrophe in one field and may not in another.
      await setField(page, 'input.titleedit', 'Kim’s card');
      await pressKey(page, 'Enter');
      await page.until(`!${nameField(digits)}`, 'the field to close');
      for (const wanted of ["kim's", 'KIM’S']) {
        await type(page, 'input.search', wanted);
        expect((await firstCards(page)).join() === digits, `searching ${wanted} finds ${(await firstCards(page)).join() || 'nothing'}`);
        expect(await page.run(`!!${cardRow(digits)}.querySelector('mark.hit')`), `searching ${wanted} marks nothing`);
      }
      await finished(page);
    });

    await check('a card named as it is called without a name has none, and reads so at once', async () => {
      const page = await open(dev.address, phone);
      await toCards(page);
      // One with a network, which no check before this one has named.
      const digits = await page.run(
        `[...top_().querySelectorAll('[data-way^="card/"]')].find((row) => row.innerText.startsWith('Mastercard ')).dataset.way.slice(5)`,
      );
      // Clear of the Done button, which stays over the foot of the list.
      await page.run(`${cardRow(digits)}.scrollIntoView({ block: 'center' })`);
      await startRename(page, digits);
      await setField(page, 'input.titleedit', `Card ${digits}`);
      await pressKey(page, 'Enter');
      await page.until(`!${nameField(digits)}`, 'the field to close');
      expect((await cardName(page, digits)) === '', 'it was kept as a name');
      expect((await rowSays(page, digits)).startsWith(`Mastercard ${digits} `), `the card reads: ${await rowSays(page, digits)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a card’s name keeps its digits where a person’s cards are summed up, and a member cannot rename', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const sam = (await asJson(page, '/api/settings')).people.find((person) => !person.admin);
      const mine = (await asJson(page, '/api/settings')).ways.filter((way) => way.kind === 'card' && way.person === sam.id);
      expect(mine.length > 0 && mine.length < 3, `Sam has ${mine.length} cards`);
      const [{ last4 }] = mine;
      const [status] = await ask(page, 'PATCH', `/api/cards/${last4}`, { name: 'Pocket card' });
      expect(status === 204, `naming the card answered ${status}`);
      await inSettings(page);
      await page.until(`!!byText_('button.row', 'Pocket card (${last4})', top_())`, 'the name in the list of people');

      // Cookies are not kept apart by port, so the next program would open as the person left signed in here.
      await page.run(`document.cookie = 'dev-as=${sam.email}; path=/'`);
      try {
        await page.open(dev.address);
        await page.run(PAGE_HELPERS);
        await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'Sam’s balance');
        await inProfile(page);
        await page.until(`top_().innerText.includes('Pocket card (${last4})')`, 'the name on Sam’s profile');
        expect(await page.run(`!top_().querySelector('button.pencil, [data-go^="cards/"]')`), 'a member can reach a rename');
      } finally {
        await page.run(`document.cookie = 'dev-as=; path=/; max-age=0'`);
      }
      await finished(page);
    });
  });

  // ---- one person's own currency

  await everyLook('Sam sees everything in tenge, and Alex still sees euros', 'usual', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    // Cookies are not kept apart by port, so the next program would open as the person left signed in here.
    const signOut = () => page.run(`document.cookie = 'dev-as=; path=/; max-age=0'`);
    const as = async (email) => {
      await page.run(`document.cookie = 'dev-as=${email}; path=/'`);
      await page.open(dev.address);
      await page.run(PAGE_HELPERS);
      await page.until(`!!document.querySelector('.big .num .a')?.children.length`, 'the balance');
      await page.settled();
    };
    const balance = () => page.run(`document.querySelector('.big').getAttribute('aria-label')`);
    try {
      await as('sam@example.com');
      expect(/^€/.test(await balance()), 'Sam sees something else than euros before choosing');
      await inProfile(page);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await tap(page, 'label', 'KZT');
      await page.until(`/Translated from euros/.test(top_().innerText)`, 'the line about translating');
      await page.until(`/^₸/.test(top_().querySelector('.holds-sum').textContent)`, 'the total in tenge');
      expect(await page.run(`top_().querySelector('button.save').disabled`), 'a currency already saved is left to be saved');
      await fits(page);
      await snap(page, 'profile-currency');
      await page.run(`top_().querySelector('button.backto').click()`);
      // The rate is fetched as soon as it is chosen, and the page does not wait: it shows tenge once it is kept.
      for (let tries = 0; !/^₸/.test(await balance()); tries++) {
        expect(tries < 40, `Sam still sees ${await balance()} after choosing tenge`);
        await pause(500);
        await as('sam@example.com');
      }
      await page.settled();

      const text = await page.run(`document.querySelector('.screen').innerText`);
      expect(!/Translated from euros|No rate for/.test(text), 'the page explains how it translated');
      expect(!/₸\d+\.\d\d\b/.test(text), 'tenge is shown with decimals');
      await fits(page);
      await snap(page, 'week-tenge');
      await page.run(`document.querySelector('.list button.buy').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      await pause(700);
      const sheet = await page.run(`document.getElementById('sheet').innerText`);
      expect(/₸[\d,]+/.test(sheet) && !/Taken from the account|Back to the account/.test(sheet), `the details read: ${sheet.split('\\n').slice(0, 4)}`);
      await snap(page, 'purchase-tenge');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      expect(!(await page.run(`!!byText_('[role=menuitem], button', 'Settings')`)), 'a member is offered Settings');

      // another person's page is as it was
      await as('alex@example.com');
      expect(/^€/.test(await balance()), `Alex sees ${await balance()}`);
      expect(!/₸/.test(await page.run(`document.querySelector('.big').innerText`)), 'tenge shows in the admin’s balance');
      await snap(page, 'week-admin-euros');
      await inSettings(page);
      expect(/€/.test(await page.run(`top_().innerText`)) && !/₸/.test(await page.run(`top_().innerText`)), 'Settings is not in euros');
    } finally {
      await signOut();
    }
    await fits(page);
    await finished(page);
  });

  // ---- a worked-out original shows with a tilde, and the pair of a row is the pair of its details

  const rowsOf = (page) =>
    page.run(`[...document.querySelectorAll('.list button.buy')].map((b) => ({
      name: b.querySelector('.what b').textContent,
      big: b.querySelector('.sum em').innerText.trim(),
      small: b.querySelector('.sum small')?.innerText.trim(),
      tilde: !!b.querySelector('.sum em .approx, .sum small .approx'),
    }))`);

  await withState('tenge', '', async (dev) => {
    await check('in tenge, a worked-out original leads with a grey tilde and the euro under it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.list button.buy .sum small')`, 'the rows');
      await page.settled();
      const rows = await rowsOf(page);
      const worked = rows.find((r) => r.tilde);
      expect(worked && /^~₸[\d,]+$/.test(worked.big) && /^€[\d,]+\.\d\d$/.test(worked.small), `rows read: ${JSON.stringify(rows)}`);
      const look = await page.run(`(() => {
        const t = document.querySelector('.list .sum em .approx');
        return [getComputedStyle(t).fontWeight, getComputedStyle(t).color !== getComputedStyle(t.parentElement).color];
      })()`);
      expect(look[0] === '400' && look[1], `the tilde has weight ${look[0]}, and differs in colour from the figure: ${look[1]}`);
      const exact = rows.find((r) => !r.tilde && /^₸[\d,]+$/.test(r.big) && /^US\$\d+\.\d\d$/.test(r.small));
      expect(exact, `no exact dollar row reads in tenge over dollars: ${JSON.stringify(rows)}`);
      const text = await page.run(`document.querySelector('.screen').innerText`);
      expect(!/Translated from euros|No rate for/.test(text), 'the page explains how it translated');
      await snap(page, 'week-tenge-originals');
      await page.run(`[...document.querySelectorAll('.list button.buy')].find((b) => b.querySelector('.approx')).click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      await pause(700);
      const sheet = await page.run(`document.getElementById('sheet').innerText`);
      expect(sheet.includes(worked.big) && sheet.includes(worked.small), `the details do not show ${worked.big} over ${worked.small}: ${sheet.split('\\n').slice(0, 6)}`);
      expect(!/Taken from the account|Back to the account/.test(sheet), 'the details say what was taken from the account');
      await snap(page, 'purchase-tenge-original');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      await page.run(`document.querySelector('button[aria-label="Earlier week"]').click()`);
      await page.until(`!!document.querySelector('.list button.buy .approx, .list button.buy .sum small')`, 'last week');
      await page.settled();
      const earlier = await rowsOf(page);
      expect(earlier.some((r) => /^₸[\d,]+$/.test(r.big) && r.small), `last week reads: ${JSON.stringify(earlier)}`);
      await snap(page, 'week-tenge-earlier');
      await finished(page);
    });
  });

  await withState('tenge', 'alex', async (dev) => {
    await check('in euros, a worked-out original is under the euro with a tilde', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.list button.buy .sum small')`, 'the rows');
      await page.settled();
      const rows = await rowsOf(page);
      expect(rows.some((r) => /^€[\d,]+\.\d\d$/.test(r.big) && /^~₸[\d,]+$/.test(r.small)), `rows read: ${JSON.stringify(rows)}`);
      await snap(page, 'week-euros-originals');
      await finished(page);
    });
  });

  // ---- where there is no rate for the period, it stays in the account's currency

  await everyLook('a purchase one period back with no rate shows euros', 'tenge-earlier', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.until(`/^₸/.test(document.querySelector('.big')?.getAttribute('aria-label') || '')`, 'tenge for this week');
    await page.settled();
    await page.run(`document.querySelector('button[aria-label="Earlier week"]').click()`);
    await page.until(`/^€/.test(document.querySelector('.big')?.getAttribute('aria-label') || '') && !!document.querySelector('.list button.buy')`, 'the week before, in euros');
    // Until it has slid in, the list it replaces is there too, in tenge.
    await page.until(`document.querySelectorAll('.list').length === 1`, 'the week before to slide in');
    await page.settled();
    await page.run(`document.querySelector('.list button.buy').click()`);
    await page.until(`!document.getElementById('sheet').hidden`, 'the details');
    await pause(700);
    const sheet = await page.run(`document.getElementById('sheet').innerText`);
    expect(/€\d/.test(sheet) && !/₸/.test(sheet), `the details read: ${sheet.split('\\n').slice(0, 4)}`);
    await snap(page, 'purchase-earlier-euros');
    await fits(page);
    await finished(page);
  });

  // ---- regular payments and search, from the home page and the menu

  async function fromMenu(page, item, heading) {
    await page.until(`!!document.querySelector('button.me')`, 'the page');
    await page.run(`document.querySelector('button.me').click()`);
    await tap(page, '[role=menuitem]', item, 'document');
    await page.until(`heading_() === ${quoted(heading)}`, heading);
  }

  for (const size of [phone, computer]) {
    for (const dark of [false, true]) {
      const name = `regular payments open from the menu and from the line on the home page at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('regular', '', (dev) => check(name, async () => {
        const page = await open(dev.address, size, dark);
        await page.until(`!!document.querySelector('.still:not([hidden])')?.getAttribute('aria-label')`, 'the still-to-come line');
        const line = await page.run(`document.querySelector('.still').getAttribute('aria-label')`);
        expect(/still to come/.test(line), `the line reads “${line}”`);
        await page.run(`document.querySelector('.still').click()`);
        await page.until(`heading_() === 'Regular payments'`, 'Regular payments');
        await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
        await page.settled();
        const text = await page.run(`top_().innerText`);
        for (const word of ['Free to spend', 'Still to come this period', 'Harbour Gym', 'StreamBox', 'Up from']) {
          expect(text.includes(word), `Regular payments lacks “${word}”: ${text.slice(0, 200)}`);
        }
        await fits(page);
        await snap(page, 'regular');
        await page.run(`top_().querySelector('button.backto').click()`);
        await page.until(`!!document.querySelector('button.me')`, 'home');
        await fromMenu(page, 'Regular payments', 'Regular payments');
        await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
        // a payment can be left out
        const before = await page.run(`top_().querySelectorAll('button.reg[aria-pressed=true]').length`);
        await page.run(`top_().querySelector('button.reg[aria-pressed=false]').click()`);
        await page.until(`top_().querySelectorAll('button.reg[aria-pressed=true]').length === ${before + 1}`, 'a payment left out');
        await finished(page);
      }), '2027-05-04');
    }
  }

  await withState('regular', '', async (dev) => {
    await check('quick taps on regular payments all settle, leave no button disabled, and show every change', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Regular payments', 'Regular payments');
      await page.until(`top_().querySelectorAll('button.reg[aria-pressed=false]').length > 2`, 'the payments');
      const before = await page.run(`top_().querySelectorAll('button.reg[aria-pressed=true]').length`);
      await page.run(`top_().querySelectorAll('button.reg[aria-pressed=false]').forEach((b, i) => i < 3 && b.click())`);
      await page.until(`top_().querySelectorAll('button.reg[aria-pressed=true]').length === ${before + 3} && !top_().querySelector('button.reg:disabled')`, 'three payments left out and every button free');
      // one failing tap leaves its own button free again, and the others still show
      await page.run(`(() => { const f = window.fetch; window.fetch = (u, o) => (o && o.method === 'DELETE' ? Promise.resolve(new Response('{}', { status: 500 })) : f(u, o)); })()`);
      await page.run(`top_().querySelectorAll('button.reg[aria-pressed=true]').forEach((b, i) => i < 2 && b.click())`);
      await page.until(`!top_().querySelector('button.reg:disabled')`, 'every button free after a failure');
      expect(await page.run(`top_().querySelectorAll('button.reg[aria-pressed=true]').length`) === before + 3, 'a failed tap changed the page');
      await finished(page, ['500']);
    });
  }, '2027-05-04');

  // a control inside a label is tapped by the label
  const small = (page) =>
    page.run(`[...top_().querySelectorAll('button, input')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);
  // what the page says in the group of a payment, by its name
  const regularRow = (page, name) =>
    page.run(`(() => {
      const row = [...top_().querySelectorAll('button.reg')].find((r) => r.querySelector('.reg-name').textContent === ${quoted(name)});
      return row && { group: row.closest('section').querySelector('h2').textContent, text: row.innerText.replace(/\\s+/g, ' ').trim() };
    })()`);

  for (const size of [{ width: 360, height: 640 }, phone, computer]) {
    for (const dark of [false, true]) {
      const name = `regular payments sort what stopped under Later and fit the card to the size at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('regular', '', (dev) => check(name, async () => {
        const page = await open(dev.address, size, dark);
        await fromMenu(page, 'Regular payments', 'Regular payments');
        await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
        await page.settled();
        const heads = await page.run(`[...top_().querySelectorAll('.reg-head h2')].map((h) => h.textContent).join('|')`);
        expect(heads === 'Still to come this period|Later', `the groups read ${heads}`);
        const stopped = await regularRow(page, 'Pocket Reads');
        expect(stopped.group === 'Later', `the stopped payment is under ${stopped.group}`);
        expect(/Not seen since [A-Z][a-z]+: stopped\?/.test(stopped.text) && /usually the \d+(?:st|nd|rd|th)/.test(stopped.text), `the stopped payment reads “${stopped.text}”`);
        expect(!/Not seen lately/.test(await page.run(`top_().innerText`)), 'a group or a line says Not seen lately');
        expect(!printsMissing.test(await page.run(`top_().innerText`)), 'Regular payments print a missing value');
        const gym = await regularRow(page, 'Harbour Gym');
        expect(gym.group === 'Still to come this period' && !/×/.test(gym.text), `the weekly payment reads “${gym.text}”`);
        const card = await page.run(`(() => {
          const shown = (s) => !!top_().querySelector(s)?.offsetParent;
          return {
            phoneLine: shown('.reg-phone') && top_().querySelector('.reg-phone').textContent,
            wideLine: shown('.reg-wide-text') && top_().querySelector('.reg-wide-text').textContent,
            bar: shown('.reg-bar'),
            legend: [...top_().querySelectorAll('.reg-legend div')].map((d) => d.innerText.replace(/\\s+/g, ' ')),
          };
        })()`);
        if (size === computer) {
          expect(/^Of the €[\d,.]+ left, €[\d,.]+ is already promised to \d+ regular payments? before [A-Za-z0-9 ]+\.$/.test(card.wideLine), `the card reads “${card.wideLine}”`);
          expect(!card.phoneLine && card.bar && card.legend.length >= 2, `the card shows ${JSON.stringify(card)}`);
        } else {
          expect(/^of €[\d,.]+ left, after €[\d,.]+ still to come before [A-Za-z0-9 ]+$/.test(card.phoneLine), `the card reads “${card.phoneLine}”`);
          expect(!card.wideLine && !card.bar, `a phone shows the bar: ${JSON.stringify(card)}`);
        }
        await fits(page);
        const tiny = await small(page);
        expect(!tiny.length, `targets under 44px: ${tiny}`);
        await snap(page, 'regular-groups');
        await finished(page);
      }), '2027-05-04');
    }
  }

  // The wide card's legend: Spent is the period's own spent figure and only shows above nothing, and what is
  // free never reads as a negative figure beside a legend of nothing.
  await withState('regular', 'alex', async (dev) => {
    await check('the regular payments card legend shows what was spent only when something was, and reads short by when payments exceed what is left', async () => {
      const page = await open(dev.address, computer);
      const { today } = await asJson(page, '/api/period?ago=0');
      const first = `${today.slice(0, 8)}01`;
      const legend = async () => {
        await reload(page);
        await fromMenu(page, 'Regular payments', 'Regular payments');
        await page.until(`!!top_().querySelector('button.reg') && top_().querySelectorAll('.reg-legend div').length >= 2`, 'the legend');
        await page.settled();
        return page.run(`({
          lines: [...top_().querySelectorAll('.reg-legend div')].map((d) => [d.querySelector('span').textContent, d.querySelector('b').textContent]),
          big: top_().querySelector('.deck-fig .fig').textContent,
          free: top_().querySelector('.reg-bar i:first-child').getBoundingClientRect().width,
        })`);
      };
      const body = { amount: 120000, every: 'month', day: 1 };
      const budgetOf = async (amount) => {
        const [saved] = await (amount === 120000
          ? ask(page, 'POST', '/api/budgets', { first, ...body })
          : ask(page, 'PUT', `/api/budgets/${first}`, { first, ...body, amount }));
        expect(saved === 204, `a monthly budget of ${amount} answered ${saved}`);
      };
      const euros = (cents) => `€${(cents / 100).toLocaleString('en-GB', { minimumFractionDigits: 2 })}`;

      await budgetOf(120000);
      const roomy = await legend();
      const { period } = await asJson(page, '/api/period?ago=0');
      const spent = roomy.lines.find(([label]) => label === 'Spent');
      expect(period.spent > 0, `nothing was spent by ${today}, so the legend has no figure to match`);
      expect(spent?.[1] === euros(period.spent), `the legend reads ${JSON.stringify(roomy.lines)} with ${period.spent} spent`);
      expect(roomy.lines[0][0] === 'Free to spend' && roomy.lines[0][1] === roomy.big && roomy.free > 0, `the free line reads ${JSON.stringify(roomy)}`);

      // a budget the payments to come do not fit in: the free line says how short, and the bar has no free part
      await budgetOf(5000);
      const short = await legend();
      const owed = short.lines.find(([label]) => label === 'Still to come')?.[1];
      expect(short.big.startsWith('-') || short.big.startsWith('−'), `the big figure reads ${short.big}, not a negative`);
      expect(short.lines[0][0] === 'Short by' && short.lines[0][1] === short.big.replace(/^[-−]/, '') && short.free === 0, `the legend reads ${JSON.stringify(short)}`);
      expect(owed && !/Free to spend/.test(short.lines.map((l) => l[0]).join()), `the legend reads ${JSON.stringify(short.lines)}`);
      // a period that has begun today has spent nothing, and the legend has no Spent line
      expect((await ask(page, 'POST', '/api/budgets', { first: today, amount: 120000, every: 'month', day: Number(today.slice(8)) }))[0] === 204, 'a budget from today was not saved');
      const none = await legend();
      expect(!none.lines.some(([label]) => label === 'Spent'), `the legend reads ${JSON.stringify(none.lines)} with nothing spent`);
      await fits(page);
      await finished(page);
    });
  }, '2027-05-04');

  await withState('regular', 'alex', async (dev) => {
    await check('a weekly payment is counted each time it falls before the end of a month’s budget', async () => {
      const page = await open(dev.address, phone);
      const { today } = await asJson(page, '/api/period?ago=0');
      const [saved] = await ask(page, 'POST', '/api/budgets', { first: today, amount: 120000, every: 'month', day: Number(today.slice(8)) });
      expect(saved === 204, `a monthly budget answered ${saved}`);
      await fromMenu(page, 'Regular payments', 'Regular payments');
      await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
      await page.settled();
      const gym = await regularRow(page, 'Harbour Gym');
      expect(/€12\.00 ×5 Next Thu 6 May/.test(gym.text), `the weekly payment reads “${gym.text}”`);
      const sum = await page.run(`top_().querySelector('.reg-head span').textContent`);
      expect(sum === '€97.99', `what is still to come reads ${sum}`);
      await fits(page);
      await finished(page);
    });
  }, '2027-05-04');

  // With no budget there is nothing free to speak of: no figure and no bar, only the word and what is to come.
  for (const size of [{ width: 360, height: 640 }, computer]) {
    const name = `regular payments with no budget say so and show no figure or bar at ${size.width}x${size.height}`;
    if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
    await withState('no-budget', 'sam', (dev) => check(name, async () => {
      const page = await open(dev.address, size);
      await fromMenu(page, 'Regular payments', 'Regular payments');
      await page.until(`!!top_().querySelector('.deck-fig p')`, 'the card');
      await page.settled();
      const card = await page.run(`(() => ({
        said: top_().querySelector('.deck-fig').innerText.replace(/\\s+/g, ' ').trim(),
        figure: !!top_().querySelector('.deck-fig .fig'),
        bar: !!top_().querySelector('.reg-bar')?.offsetParent,
      }))()`);
      expect(/^There is no budget for this period/.test(card.said) && !card.figure && !card.bar && !zeroMoney.test(card.said), `the card shows ${JSON.stringify(card)}`);
      expect(!printsMissing.test(await page.run(`top_().innerText`)), 'the page prints a missing group as text');
      await fits(page);
      await snap(page, 'regular-no-budget');
      await finished(page);
    }));
  }

  await everyLook('search finds a shop, narrows by a person, and says when nothing matches', 'search', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.until(LOADED, 'the home page');
    await page.run(`document.querySelector('.lookup').click()`);
    await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li')`, `Search with purchases, now ${await page.run('heading_() + top_().innerText.slice(0, 80)')}`);
    expect(/\d+ transactions/.test(await page.run(`top_().innerText`)), 'Search does not count what it found');
    await type(page, '#search-q', 'Harbour');
    await page.until(`top_().querySelectorAll('.srch-list li').length > 0 && [...top_().querySelectorAll('.srch-list li')].every((r) => /Harbour/i.test(r.innerText))`, 'only Harbour');
    const all = await page.run(`top_().querySelectorAll('.srch-list li').length`);
    await tap(page, 'button.chip', 'Sam');
    await page.until(`top_().querySelectorAll('.srch-list li').length < ${all}`, 'fewer purchases for one person');
    await fits(page);
    await snap(page, 'search');
    await type(page, '#search-q', 'zzzzqx');
    await page.until(`/Nothing matches/.test(top_().innerText)`, 'the empty answer');
    await finished(page);
  });

  await withState('search', '', async (dev) => {
    await check('Search opened at once is ignored until the home page has loaded, then works', async () => {
      // the home page's answer is held until released, so the tap lands while the page is still blank
      const page = await open(dev.address, { width: 360, height: 640 }, false, (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.release = null;
            const held = new Promise((go) => (window.release = go));
            window.fetch = async (...args) => {
              if (String(args[0]?.url || args[0]).includes('/api/period?ago=0')) await held;
              return ask(...args);
            };
          })()`,
        }));
      await page.until(`!!document.querySelector('.lookup')`, 'the search button');
      // A slow answer brings out the shape of the page, on which a tap still does nothing.
      await page.until(`!document.querySelector('.week.blank')`, 'the shape of the page');
      expect(!(await page.run(LOADED)), 'the shape of the page is taken for the loaded page');
      await page.run(`document.querySelector('.lookup').click()`);
      await page.settled();
      expect(await page.run(`heading_() !== 'Search'`), 'Search opened before the home page had loaded');
      await fits(page);
      await page.run(`window.release()`);
      await page.until(`/€\\d/.test(document.querySelector('.week').innerText)`, 'the home page');
      await page.until(LOADED, 'the home page');
      expect(await page.run(`heading_() !== 'Search'`), 'the early tap opened Search later');
      await page.run(`document.querySelector('.lookup').click()`);
      await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li')`, 'Search after the home page loaded');
      await finished(page);
    });
    await check('Search fits a 360 wide phone in both colour schemes, with targets of 44px', async () => {
      for (const dark of [false, true]) {
        const page = await open(dev.address, { width: 360, height: 640 }, dark);
        await page.until(LOADED, 'the home page');
        await page.run(`document.querySelector('.lookup').click()`);
        await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li')`, 'Search');
        await fits(page);
        const small = await page.run(`[...top_().querySelectorAll('button, input')].filter((e) => e.offsetParent && e.getBoundingClientRect().height < 44).map((e) => e.className)`);
        expect(!small.length, `targets under 44px: ${small}`);
        await finished(page);
      }
    });
  });

  await withState('regular-member', 'sam', async (dev) => {
    await check('a member sees no amount of 0.00 on a regular payment, and finds Regular payments in the menu', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Regular payments', 'Regular payments');
      await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
      await page.settled();
      expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a hidden amount shows as 0.00');
      await fits(page);
      await finished(page);
    });
  }, '2027-05-04');

  // ---- limits and trends

  const limitOf = (name) => `fetch('/api/limits').then((r) => r.json()).then((j) => j.rows.find((r) => r.name === ${quoted(name)}))`;
  // every bar is wide enough to tap, and its label stays under it.
  async function barsFit(page) {
    const shape = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.getBoundingClientRect().width, b.querySelector('.tr-lab').scrollWidth - b.querySelector('.tr-lab').clientWidth])`);
    expect(shape.every(([width]) => width >= 30), `a bar is under 30px wide: ${shape.map(([w]) => Math.round(w))}`);
    // a bar drawn over its budget is as wide as the rest, and its column is no wider than its neighbours'
    const fills = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.getBoundingClientRect().width, b.querySelector('.tr-fill').getBoundingClientRect().width])`);
    const widest = Math.max(...fills.map(([bar]) => bar));
    expect(fills.every(([bar, fill]) => fill <= bar + 0.5 && widest - bar <= 1), `the bars and their fills are ${fills.map(([b, f]) => `${Math.round(b)}/${Math.round(f)}`)}`);
    expect(shape.every(([, spill]) => spill <= 0), 'a bar’s label spills over its neighbour');
  }
  const raise = (page) => page.run(`top_().querySelectorAll('.stepper button')[1].click()`);
  // every bar that has a budget carries its own dashed tick across it, at the height of that budget against the bar's own figure
  async function ticksAlign(page, by) {
    const { bars } = await asJson(page, `/api/trends?by=${by}`);
    await pause(600);
    const found = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => {
      const tick = b.querySelector('.tr-tick');
      const [box, fill] = [b, b.querySelector('.tr-fill')].map((e) => e.getBoundingClientRect());
      if (!tick) return null;
      const line = tick.getBoundingClientRect();
      return { across: line.left >= box.left - 4 && line.right <= box.right + 4, up: fill.bottom - line.bottom, fill: fill.height };
    })`);
    expect(found.length === bars.length, `${found.length} bars drawn for ${bars.length}`);
    bars.forEach((bar, i) => {
      if (bar.line == null) return expect(found[i] === null, `a bar with no budget has a tick (${by} ${i})`);
      expect(found[i]?.across, `the tick of bar ${i} does not lie across it`);
      if (bar.total > 0 && found[i].fill >= 20) {
        const wanted = (found[i].fill * bar.line) / bar.total;
        expect(Math.abs(found[i].up - wanted) <= 3, `the tick of bar ${i} is ${found[i].up.toFixed(1)}px up, not ${wanted.toFixed(1)}`);
      }
    });
    expect(bars.some((bar) => bar.line != null), `no ${by} has a budget to draw`);
  }
  // the newest budget's figure sits above the chart, inside its width, and touches no bar, amount or ▲ mark
  async function keyClear(page) {
    await pause(600);
    const found = await page.run(`(() => {
      const chart = top_().querySelector('.tr-chart');
      const key = top_().querySelector('.tr-key')?.getBoundingClientRect();
      if (!key) return null;
      const box = (r) => ({ left: r.left, right: r.right, top: r.top, bottom: r.bottom });
      const crowded = chart.classList.contains('crowded');
      const others = [];
      for (const bar of chart.querySelectorAll('.tr-bar')) {
        const fill = bar.querySelector('.tr-fill');
        const f = fill.getBoundingClientRect();
        others.push(['bar', box(f)]);
        const amount = bar.querySelector('.tr-amt');
        if (amount.offsetParent) others.push(['amount', box(amount.getBoundingClientRect())]);
        if (fill.classList.contains('above')) others.push(['mark', { left: f.left, right: f.right, top: f.top - (crowded ? 17 : 35), bottom: f.top - (crowded ? 17 : 35) + 11 }]);
      }
      const c = chart.getBoundingClientRect();
      const chips = top_().querySelector('.chips').getBoundingClientRect();
      if (key.top < chips.bottom + 4) others.push(['row of chips', box(chips)]);
      const hit = others.find(([, o]) => key.left < o.right && o.left < key.right && key.top < o.bottom && o.top < key.bottom);
      return { inside: key.left >= c.left - 0.5 && key.right <= c.right + 0.5, hit: hit?.[0] || null, marks: others.filter(([what]) => what === 'mark').length };
    })()`);
    expect(found, 'the chart has no budget figure above it');
    expect(found.inside, 'the budget figure spills outside the chart');
    expect(!found.hit, `the budget figure lies over a ${found.hit}`);
    return found;
  }
  // the comparison of each bar tapped in turn, with nothing printed as a missing value
  async function everyBarCompares(page) {
    const count = await page.run(`top_().querySelectorAll('.tr-bar').length`);
    for (let i = 0; i < count; i++) {
      await page.run(`top_().querySelectorAll('.tr-bar')[${i}].click()`);
      const text = await page.run(`top_().innerText`);
      const missing = text.match(new RegExp(`.{0,40}${printsMissing.source}.{0,20}`, 's'));
      expect(!missing, `the comparison of bar ${i} prints a missing value: ${missing?.[0]}`);
    }
  }

  // ---- Search on a phone: the field, then the filters, then the total as a line; and the home line of what is to come

  const narrowPhones = [{ width: 360, height: 640 }, phone];
  for (const [state, as, who] of [['search', 'alex', 'the admin'], ['search-member', 'sam', 'a member']]) {
    await withState(state, as, async (dev) => {
      for (const size of narrowPhones) {
        for (const dark of [false, true]) {
          await check(`Search for ${who} reads field, filters, then the total as a line, with no 0.00, at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`, async () => {
            const page = await open(dev.address, size, dark);
            await page.until(LOADED, 'the home page');
            await page.run(`document.querySelector('.lookup').click()`);
            await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li') && !top_().querySelector('.srch-line').hidden`, 'Search with purchases');
            await page.settled();
            const order = await page.run(`['.srch-box', '.chips', '.srch-line', '.srch-list'].map((s) => top_().querySelector(s).getBoundingClientRect().top)`);
            expect(order.every((top, i) => i === 0 || top > order[i - 1]), `Search reads in the order of ${order.map(Math.round)}`);
            expect(await page.run(`!top_().querySelector('.deck-card').offsetParent`), 'the blue card shows on a phone');
            const text = await page.run(`top_().innerText`);
            expect(!zeroMoney.test(text), `a figure shows as 0.00: ${text.slice(Math.max(0, text.indexOf('0.00') - 60), text.indexOf('0.00') + 10)}`);
            expect(!printsMissing.test(text), 'Search prints a missing value');
            const total = await page.run(`top_().querySelector('.srch-line').innerText`);
            expect(/^[^\n]*\d+ transactions/.test(total), `the total line reads “${total}”`);
            await fits(page);
            const tiny = await small(page);
            expect(!tiny.length, `targets under 44px: ${tiny}`);
            await snap(page, `search-${state}`);
            await finished(page);
          });
        }
      }
    });
  }

  // Search rows say which day they are from, and the time only on today's; an edit in the sheet shows in the results.
  for (const size of [{ width: 360, height: 640 }, computer]) {
    await withState('search', 'alex', (dev) => check(`Search dates its rows, follows an edit made in the sheet and keeps its card and chips tidy at ${size.width}x${size.height}`, async () => {
      const page = await open(dev.address, size);
      // tracking from the first of a month two back, so that the total names where it counts from
      const { today } = await asJson(page, '/api/period?ago=0');
      const began = new Date(Date.parse(`${today}T00:00:00Z`));
      began.setUTCMonth(began.getUTCMonth() - 2, 1);
      expect((await ask(page, 'PUT', '/api/tracking', { from: began.toISOString().slice(0, 10) }))[0] === 204, 'the tracking start was not saved');
      const search = async () => {
        await reload(page);
        await page.until(LOADED, 'the home page');
        await page.run(`document.querySelector('.lookup').click()`);
        await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li') && !top_().querySelector('.srch-line').hidden`, 'Search with purchases');
        await page.settled();
      };
      // the account's owner finds what is older than the tracking start too, so no total counts from it
      await search();
      const owners = await page.run(`[...top_().querySelectorAll('.srch-line, .deck-card .deck-head small')].map((e) => e.textContent).join(' / ')`);
      expect(!owners.includes('since'), `the owner is told “${owners}”`);
      // The cookie outlives the page and every program on this address, so it is taken away whatever happens.
      const cookie = { name: 'dev-as', url: dev.site };
      await page.send('Network.setCookie', { ...cookie, value: 'sam@example.com' });
      try {
        await search();
        const rows = await page.run(`[...top_().querySelectorAll('.srch-list li')].map((li) => li.querySelector('.what small').textContent)`);
        const dated = /^(?:Today(?: \d{1,2}:\d{2})?|Yesterday|[A-Z][a-z]{2} \d{1,2} [A-Z][a-z]{2}(?: \d{4})?)(?:, [^·]+)?(?: · [^·]+)?$/;
        expect(rows.length > 10 && rows.every((r) => dated.test(r)), `a row does not read as a dated one: ${rows.find((r) => !dated.test(r))}`);
        expect(rows.every((r) => /^Today /.test(r) || !/\d:\d\d/.test(r)), 'a row that is not from today shows a time');
        expect(rows.some((r) => /^(?:Yesterday|[A-Z][a-z]{2} \d{1,2} [A-Z][a-z]{2}) · [A-Z]/.test(r)), `no row reads day · category: ${rows.slice(0, 4)}`);
        const month = (style) => began.toLocaleDateString('en-GB', { month: style, timeZone: 'UTC' });
        if (size === computer) {
          // the card beside the list has room for the month in full
          const head = await page.run(`top_().querySelector('.srch > .deck-card .deck-head small, .deck-card .deck-head small').textContent`);
          expect(head.endsWith(`since 1 ${month('long')}`), `the card reads “${head}”, not since 1 ${month('long')}`);
        } else {
          // the line on a phone is short, and the date does not come apart over two lines
          const found = await page.run(`(() => {
            const span = top_().querySelector('.srch-line').children[1];
            const text = span.firstChild;
            const at = text.data.indexOf('since');
            const range = document.createRange();
            range.setStart(text, at);
            range.setEnd(text, text.data.length);
            return { line: top_().querySelector('.srch-line').innerText, pieces: new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size };
          })()`);
          expect(new RegExp(` since 1 ${month('short')}(?![a-z])`).test(found.line), `the total line reads “${found.line}”, not since 1 ${month('short')}`);
          expect(found.pieces === 1, `the date of “${found.line}” is on ${found.pieces} lines`);
        }
        await snap(page, 'search-dated');

        // a note written in the sheet shows on the row behind it
        await page.run(`top_().querySelector('.srch-list li button.buy').click()`);
        await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
        await settleSheet(page);
        await setField(page, '#sheet textarea.notefield', 'found again');
        await pressKey(page, 'Enter');
        await page.until(`!!top_().querySelector('.srch-list li .memo')?.textContent.includes('found again')`, 'the note on the first result');
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');

        if (size === computer) {
          const chips = await page.run(`(() => {
            const box = top_().querySelector('.chips');
            const tops = new Set([...box.children].map((c) => Math.round(c.getBoundingClientRect().top)));
            return { wrap: getComputedStyle(box).flexWrap, lines: tops.size, spill: box.scrollWidth - box.clientWidth };
          })()`);
          expect(chips.wrap === 'wrap' && chips.lines > 1 && chips.spill <= 0, `the chips are ${JSON.stringify(chips)}`);
          // with a person chosen, the other person's nothing is not listed on the card
          await tap(page, 'button.chip', 'Sam');
          await page.until(`top_().querySelectorAll('.srch-share').length === 1`, 'one person on the card');
          const card = await page.run(`top_().querySelector('.srch-shares').innerText`);
          expect(/Sam/.test(card) && !/Alex/.test(card) && !zeroMoney.test(card), `the card lists “${card}”`);
          await snap(page, 'search-shares');
        }
        await fits(page);
      } finally {
        await page.send('Network.deleteCookies', cookie);
      }
      await finished(page);
    }));
  }

  // A top-up reads as the budget allowance by its badge alone, and the other rows keep their category.
  for (const size of [{ width: 360, height: 640 }, computer]) {
    await withState('search', 'alex', (dev) => check(`Search shows a top-up by its badge only, and other rows with their category at ${size.width}x${size.height}`, async () => {
      const page = await open(dev.address, size);
      await page.until(LOADED, 'the home page');
      await page.run(`document.querySelector('.lookup').click()`);
      await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li')`, 'Search with purchases');
      for (let i = 0; i < 30 && (await page.run(`!top_().querySelector('.srch-more').hidden`)); i++) {
        const had = await page.run(`top_().querySelectorAll('.srch-list li').length`);
        await page.run(`top_().querySelector('.srch-more').click()`);
        await page.until(`top_().querySelectorAll('.srch-list li').length > ${had}`, 'more results');
      }
      const rows = await page.run(`[...top_().querySelectorAll('.srch-list li')].map((li) => ({ up: li.classList.contains('topup'), small: li.querySelector('.what small').textContent, badge: li.querySelector('small.badge')?.textContent || '' }))`);
      const ups = rows.filter((r) => r.up);
      expect(ups.length > 0, `no top-up among ${rows.length} results`);
      expect(ups.every((r) => r.badge === 'Budget allowance' && !/Allowance/i.test(r.small)), `a top-up reads ${JSON.stringify(ups.find((r) => r.badge !== 'Budget allowance' || /Allowance/i.test(r.small)))}`);
      expect(rows.some((r) => !r.up && / · [A-Z]/.test(r.small)), 'no ordinary row names its category');
      await finished(page);
    }));
  }

  // A search that falls back to the account's currency, where a rate is missing, opens sheets in that currency, not the one the home page shows.
  for (const [state, symbol] of [['tenge', '₸'], ['tenge-earlier', '€']]) await withState(state, '', async (dev) => {
    await check(`a result of a search in ${state} opens a sheet in the currency of its row`, async () => {
      const page = await open(dev.address, phone);
      await page.until(LOADED, 'the home page');
      await page.run(`document.querySelector('.lookup').click()`);
      await page.until(`heading_() === 'Search' && !!top_().querySelector('.srch-list li')`, 'Search with purchases');
      await page.settled();
      for (const at of [0, 1, 2]) {
        const row = await page.run(`top_().querySelectorAll('.srch-list .buy')[${at}].innerText.match(/${symbol}[\\d,.]+/)?.[0]`);
        await page.run(`top_().querySelectorAll('.srch-list .buy')[${at}].click()`);
        await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
        await settleSheet(page);
        const big = await page.run(`document.querySelector('#sheet .paid').innerText`);
        expect(row && big.includes(row), `the row reads ${row} and its sheet ${JSON.stringify(big)}`);
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      }
      await finished(page);
    });
  });

  for (const size of narrowPhones) {
    for (const dark of [false, true]) {
      const name = `the still-to-come line on the home page ends in a day, wrapping and never cut, at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('regular', '', (dev) => check(name, async () => {
        const page = await open(dev.address, size, dark);
        await page.until(`!!document.querySelector('.still:not([hidden])')?.getAttribute('aria-label')`, 'the still-to-come line');
        await page.settled();
        const line = await page.run(`(() => {
          const e = document.querySelector('.still');
          return { said: e.innerText.replace(/\\s+/g, ' ').trim(), spill: e.scrollWidth - e.clientWidth, cut: [...e.querySelectorAll('*')].some((c) => c.scrollWidth > c.clientWidth + 1 && getComputedStyle(c).textOverflow === 'ellipsis') };
        })()`);
        expect(/still to come (?:before (?:tomorrow|[A-Z][a-z]+day|\d{1,2} [A-Z][a-z]{2})|today)$/.test(line.said) && !line.said.includes('…') && line.spill <= 0 && !line.cut, `the line reads ${JSON.stringify(line)}`);
        // what is still to come is cut from the end of what is left: it starts where the rest of it ends, and the bar stays whole
        const [left, extra, due] = await page.run(`[...document.querySelectorAll('.week .bar > i')].map((i) => ({ at: parseFloat(i.style.getPropertyValue('--l')) || 0, size: parseFloat(i.style.getPropertyValue('--v')) || 0 }))`);
        expect(due.size > 0 && Math.abs(due.at - left.size) < 0.01 && Math.abs(extra.at - (left.size + due.size)) < 0.01 && left.size + due.size + extra.size <= 100.01, `the home bar holds ${JSON.stringify({ left, extra, due })}`);
        await fits(page);
        await snap(page, 'home-still');
        await finished(page);
      }), '2027-05-04');
    }
  }

  // the closer the end of the period, the shorter the day: tomorrow, then today; a month's budget names the date
  for (const [today_, every, back, wanted] of [['2027-05-05', 'week', 5, /still to come before tomorrow$/], ['2027-05-06', 'week', 6, /still to come today$/], ['2027-05-04', 'month', 0, /still to come before 3 Jun$/]]) {
    const name = `the still-to-come line on the home page reads “${wanted.source.replace(/\\/g, '').replace(/\$$/, '')}” on ${today_} for a budget by the ${every}, begun ${back} days ago`;
    if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
    await withState('regular', 'alex', (dev) => check(name, async () => {
      const page = await open(dev.address, phone);
      const { today } = await asJson(page, '/api/period?ago=0');
      const first = new Date(Date.parse(`${today}T00:00:00Z`) - back * 86400000);
      const day = every === 'week' ? first.getUTCDay() : first.getUTCDate();
      expect((await ask(page, 'POST', '/api/budgets', { first: first.toISOString().slice(0, 10), amount: 120000, every, day }))[0] === 204, 'the budget was not saved');
      await reload(page);
      await page.until(`!!document.querySelector('.still:not([hidden])')?.getAttribute('aria-label')`, 'the still-to-come line');
      const said = await page.run(`document.querySelector('.still').innerText.replace(/\\s+/g, ' ').trim()`);
      expect(wanted.test(said) && !said.includes('…'), `the line reads “${said}”`);
      await fits(page);
      await finished(page);
    }), today_);
  }

  for (const size of narrowPhones) {
    for (const dark of [false, true]) {
      const name = `a member’s Regular payments show no 0.00 at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('regular-member', 'sam', (dev) => check(name, async () => {
        const page = await open(dev.address, size, dark);
        await fromMenu(page, 'Regular payments', 'Regular payments');
        await page.until(`!!top_().querySelector('button.reg')`, 'the payments');
        await page.settled();
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a hidden amount shows as 0.00');
        await fits(page);
        const tiny = await small(page);
        expect(!tiny.length, `targets under 44px: ${tiny}`);
        await snap(page, 'regular-member');
        await finished(page);
      }), '2027-05-04');
    }
  }

  await everyLook('limits show each category with its state, and a raised limit is saved after a pause', 'limits', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await fromMenu(page, 'Limits', 'Limits');
    await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
    await page.settled();
    const text = await page.run(`top_().innerText`);
    for (const word of ['Groceries', 'Eating out', 'Transport', 'Set a limit', 'even pace today', 'Shared by the household']) {
      expect(text.includes(word), `Limits lacks “${word}”: ${text.slice(0, 200)}`);
    }
    // eating out is 80% used, transport is over, groceries is neither; each limit has its even-pace marker
    const flag = (name) => page.run(`byText_('button.limits-row', ${quoted(name)}, top_()).querySelector('.flag')?.textContent || ''`);
    expect((await flag('Eating out')) === '80% used', `Eating out is flagged “${await flag('Eating out')}”`);
    expect((await flag('Transport')) === 'Over the limit', `Transport is flagged “${await flag('Transport')}”`);
    expect((await flag('Groceries')) === '', 'Groceries is flagged');
    expect(await page.run(`top_().querySelectorAll('.limits-row .meter b[style*="--at"]').length`) === 3, 'a limit lacks its even-pace marker');
    expect(!zeroMoney.test(text) && !printsMissing.test(text), 'a figure shows as 0.00, or a missing value is printed');
    expect(await page.run(`top_().querySelector('.limits-card .deck-foot .limits-note')?.textContent`) === 'Limits sit inside the budget, never on top of it.', 'the card foot does not say limits sit inside the budget');
    // the caution bar is the app's amber for the scheme: a deep one on paper, a light one on dark
    const amber = await page.run(`getComputedStyle(byText_('button.limits-row', 'Eating out', top_()).querySelector('.meter.caution i')).backgroundColor`);
    expect(amber === (dark ? 'rgb(255, 209, 102)' : 'rgb(138, 90, 0)'), `the caution bar is ${amber}`);
    await fits(page);
    const tiny = await small(page);
    expect(!tiny.length, `targets under 44px: ${tiny}`);
    await snap(page, 'limits');
    await tap(page, 'button.limits-row', 'Eating out');
    await raise(page);
    await page.until(`${limitOf('Eating out')}.then((r) => r.limit === 13000)`, 'the raised limit to be saved');
    await page.until(`top_().querySelector('.limits-card').innerText.includes('€130')`, 'the card to show €130');
    await finished(page);
  });

  await withState('limits', 'alex', async (dev) => {
    await check('a category with no limit says what was spent in it this month', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      const lines = await page.run(`[...top_().querySelectorAll('.limits-row')].filter((r) => r.querySelector('.left.add')).map((r) => r.querySelector('.sub')?.textContent || '')`);
      expect(lines.length > 0 && lines.every((l) => /^(?:[€£$]\S+ spent this month|Nothing spent this month)$/.test(l)), `the unset rows read ${JSON.stringify(lines)}`);
      await finished(page);
    });
  });

  // the second day of a month has no forecast, the third has
  for (const [day, early] of [['2027-05-02', true], ['2027-05-03', false]]) {
    await withState('limits', 'alex', async (dev) => {
      await check(`a month's limit gives no forecast on its ${early ? 'second' : 'third'} day`, async () => {
        const page = await open(dev.address, { width: 360, height: 640 });
        await fromMenu(page, 'Limits', 'Limits');
        await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
        expect(!!(await page.run(`${limitOf('Eating out')}`)).early === early, `Eating out on ${day} is ${early ? 'not ' : ''}early`);
        await tap(page, 'button.limits-row', 'Eating out');
        await page.settled();
        const card = await page.run(`top_().querySelector('.limits-card').innerText`);
        expect(card.includes('Too early to tell where this lands.') === early, `Eating out on ${day} reads “${card}”`);
        expect(early ? !/At this pace|On course/.test(card) : /At this pace|On course/.test(card), `Eating out on ${day} reads “${card}”`);
        await finished(page);
      });
    }, day);
  }

  // a week's second day has a forecast; counted from where tracking began, its first has none
  await withState('limits', 'alex', async (dev) => {
    await check('a week limit gives no forecast on the day tracking began, and one the day after', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      const { today } = await asJson(page, '/api/period?ago=0');
      for (const [back, early] of [[0, true], [1, false]]) {
        const from = new Date(Date.parse(`${today}T00:00:00Z`) - back * 86400000).toISOString().slice(0, 10);
        expect((await ask(page, 'PUT', '/api/tracking', { from }))[0] === 204, 'the tracking start was not saved');
        expect(!!(await asJson(page, '/api/limits')).rows.find((r) => r.name === 'Transport').early === early, `Transport with tracking from ${from} is ${early ? 'not ' : ''}early`);
      }
      await ask(page, 'PUT', '/api/tracking', { from: today });
      await reload(page);
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      await tap(page, 'button.limits-row', 'Transport');
      await page.settled();
      const card = await page.run(`top_().querySelector('.limits-card').innerText`);
      expect(card.includes('Too early to tell where this lands.'), `Transport reads “${card}”`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('limits changed in two categories at once are both kept, and a limit is each week or each month', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      await tap(page, 'button.limits-row', 'Groceries');
      await raise(page);
      await tap(page, 'button.limits-row', 'Eating out');
      await raise(page);
      await page.until(`Promise.all([${limitOf('Groceries')}, ${limitOf('Eating out')}]).then(([g, e]) => g.limit === 31000 && e.limit === 13000)`, 'both limits to be saved');
      await tap(page, 'button', 'Each week');
      await page.until(`${limitOf('Eating out')}.then((r) => r.every === 'week')`, 'a weekly limit');
      await page.until(`byText_('button.limits-row', 'Eating out', top_()).innerText.includes('a week')`, 'the row to say a week');
      await tap(page, 'button', 'Each month');
      await page.until(`${limitOf('Eating out')}.then((r) => r.every === 'month')`, 'a monthly limit');
      await fits(page);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('lowering a limit stops at 10, and a week that tracking began in says where it counts from', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      await tap(page, 'button.limits-row', 'Transport');
      const lower = () => page.run(`top_().querySelectorAll('.stepper button')[0].click()`);
      const lowerOff = () => page.run(`top_().querySelectorAll('.stepper button')[0].disabled`);
      expect(!(await lowerOff()), 'a limit of 40 cannot be lowered');
      for (let step = 0; step < 3; step++) await lower();
      await page.until(`top_().querySelector('.stepper output').textContent === '€10' && top_().querySelectorAll('.stepper button')[0].disabled`, 'the lower button to be off at 10');
      await lower();
      await page.until(`${limitOf('Transport')}.then((r) => r.limit === 1000)`, 'the limit of 10 to be saved');
      expect(await page.run(`top_().querySelector('.stepper output').textContent`) === '€10', 'a limit went under 10');
      await tap(page, 'button.limits-row', 'Groceries');
      await tap(page, 'button.limits-row', 'Transport');
      expect(await lowerOff(), 'the lower button is on again for a limit of 10');

      // tracking began a day into the week: its figure counts from that day, and says so
      const { period, today } = await asJson(page, '/api/period?ago=0');
      expect(period.first < today, `the week began on ${period.first}, today is ${today}`);
      const from = new Date(Date.parse(`${period.first}T00:00:00Z`) + 86400000).toISOString().slice(0, 10);
      expect((await ask(page, 'PUT', '/api/tracking', { from }))[0] === 204, 'the tracking start was not saved');
      await reload(page);
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      const said = await page.run(`byText_('button.limits-row', 'Transport', top_()).querySelector('.sub span').textContent`);
      const day = new Date(`${from}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });
      expect(said.endsWith(` spent since ${day}`), `Transport reads “${said}”, not since ${day}`);
      // the forecast counts from that day, so the card's pace is the API's figure, put in words
      await tap(page, 'button.limits-row', 'Transport');
      const row = await page.run(`${limitOf('Transport')}`);
      const pace = await page.run(`top_().querySelector('.limits-card').innerText`);
      const gap = Math.round(Math.abs(row.forecast - row.limit) / 100);
      const wanted = row.over ? `about €${gap.toLocaleString('en-GB')} over` : `about €${gap.toLocaleString('en-GB')} to spare`;
      expect(Math.abs(row.forecast - row.limit) < 50 || pace.includes(`At this pace, ${wanted} by `), `Transport's card reads “${pace}” for a forecast of ${row.forecast} against ${row.limit}`);
      await fits(page);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('a forecast within half a unit of a limit reads as on course, and a larger gap as a figure', async () => {
      for (const [extra, words] of [[40, /^On course to land right on the limit by \S/m], [-40, /^On course to land right on the limit by \S/m], [150, /^At this pace, about €[\d,]+ over by /m]]) {
        const page = await open(dev.address, { width: 360, height: 640 }, false, (page) =>
          page.send('Page.addScriptToEvaluateOnNewDocument', {
            source: `(() => {
              const ask = window.fetch;
              window.fetch = async (...args) => {
                const answer = await ask(...args);
                if (!String(args[0]?.url || args[0]).endsWith('/api/limits')) return answer;
                const found = await answer.json();
                for (const row of found.rows) if (row.limit) { row.forecast = row.limit + ${extra}; row.over = ${extra} > 0; }
                return new Response(JSON.stringify(found), { status: 200, headers: { 'Content-Type': 'application/json' } });
              };
            })()`,
          }),
        );
        await fromMenu(page, 'Limits', 'Limits');
        await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
        await tap(page, 'button.limits-row', 'Groceries');
        await page.settled();
        const card = await page.run(`top_().querySelector('.limits-card').innerText`);
        expect(words.test(card), `a forecast ${extra} from the limit reads “${card}”`);
        await fits(page);
        await finished(page);
      }
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('a limit the server refuses is told on its own card only', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Limits', 'Limits');
      await page.until(`top_().querySelectorAll('.limits-row').length > 3`, 'the categories');
      const id = (await page.run(`${limitOf('Transport')}`)).category;
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = (url, init) =>
          init?.method === 'PUT' && String(url).endsWith('/api/limits/${id}')
            ? Promise.resolve(new Response('{"code":"bad-request","field":"amount"}', { status: 400 }))
            : real(url, init);
      })()`);
      await tap(page, 'button.limits-row', 'Transport');
      await raise(page);
      await page.until(`!!top_().querySelector('.limits-wrong')`, 'the refusal on Transport');
      const card = await page.run(`top_().querySelector('.limits-card').innerText`);
      expect(/Not saved/.test(card) && !/Saving/.test(card), `the card of a refused limit reads: ${card.split('\\n').slice(0, 6)}`);
      await tap(page, 'button.limits-row', 'Groceries');
      await page.settled();
      expect(await page.run(`!top_().querySelector('.limits-wrong')`), 'Groceries shows Transport’s refusal');
      await tap(page, 'button.limits-row', 'Transport');
      await page.until(`!!top_().querySelector('.limits-wrong')`, 'the refusal to stay with Transport');
      expect(await page.run(`${limitOf('Transport')}.then((r) => r.limit === 4000)`), 'the refused amount was saved');
      await finished(page);
    });
  });

  await everyLook('trends switch between weeks and months and pick a category, and a bar compares with the average', 'trends', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await fromMenu(page, 'Trends', 'Trends');
    await page.until(`top_().querySelectorAll('.tr-bar').length > 3`, 'the bars');
    await page.settled();
    const text = await page.run(`top_().innerText`);
    for (const word of ['Week', 'Month', 'Over time', 'All', 'Groceries', 'Budget €', 'Against the average week', 'Counted spending only', 'Tap a bar to compare it.']) {
      expect(text.includes(word), `Trends lacks “${word}”: ${text.slice(0, 200)}`);
    }
    const weeks = await page.run(`top_().querySelectorAll('.tr-bar').length`);
    await barsFit(page);
    // an amount stands over each bar, and fits its width
    const amounts = await page.run(`[...top_().querySelectorAll('.tr-bar')].map((b) => [b.querySelector('.tr-amt').textContent, !!b.querySelector('.tr-amt').offsetParent, b.querySelector('.tr-amt').scrollWidth - b.clientWidth])`);
    expect(amounts.every(([said, shown, spill]) => /^€[\d,]+$/.test(said) && shown && spill <= 0), `the amounts over the bars read ${JSON.stringify(amounts)}`);
    await ticksAlign(page, 'week');
    expect((await keyClear(page)).marks > 0, 'no bar is over its budget to check the figure against');
    await everyBarCompares(page);
    // the bar of the week so far is compared against the average of the others, and says so
    await page.run(`top_().querySelectorAll('.tr-bar')[${weeks - 1}].click()`);
    expect(await page.run(`top_().querySelector('.tr-cap')?.textContent`) === 'So far, against the average week', `the week so far is headed “${await page.run(`top_().querySelector('.tr-cap')?.textContent`)}”`);
    await fits(page);
    const tiny = await small(page);
    expect(!tiny.length, `targets under 44px: ${tiny}`);
    await snap(page, 'trends');
    const head = () => page.run(`top_().querySelector('.tr-head').textContent`);
    const first = await head();
    await page.run(`top_().querySelectorAll('.tr-bar')[1].click()`);
    expect((await head()) !== first && (await page.run(`top_().querySelectorAll('.tr-bar')[1].getAttribute('aria-pressed')`)) === 'true', 'a tapped bar is not compared');
    await tap(page, '.segment button', 'Month');
    await page.until(`top_().querySelectorAll('.tr-bar').length !== ${weeks} && /^[A-Z][a-z]{2}$/.test(top_().querySelector('.tr-lab').textContent)`, 'the months');
    await page.until(`/Budget €/.test(top_().innerText) && /Against the average month/.test(top_().innerText)`, 'the months against their budget');
    await ticksAlign(page, 'month');
    await keyClear(page);
    await everyBarCompares(page);
    await page.run(`top_().querySelectorAll('.tr-bar')[top_().querySelectorAll('.tr-bar').length - 1].click()`);
    expect(await page.run(`top_().querySelector('.tr-cap')?.textContent`) === 'So far, against the average month', 'the month so far is not headed so');
    await tap(page, 'button.chip', 'Groceries');
    await page.until(`/Groceries/.test(top_().querySelector('.tr-head').textContent) && top_().querySelector('.tr-compare').innerText.includes('than the average month')`, 'Groceries against its average');
    await everyBarCompares(page);
    await fits(page);
    await finished(page);
  });

  await withState('trends', 'alex', async (dev) => {
    await check('every category chip of trends can be reached on a computer, where they wrap, and the budget key has its dashed swatch', async () => {
      const page = await open(dev.address, computer);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length > 3 && top_().querySelectorAll('.chips .chip').length > 4`, 'the chips');
      await page.settled();
      const chips = await page.run(`(() => {
        const row = top_().querySelector('.chips');
        const box = row.getBoundingClientRect();
        const all = [...row.querySelectorAll('.chip')].map((c) => c.getBoundingClientRect());
        return { spill: row.scrollWidth - row.clientWidth, cut: all.filter((r) => r.right > box.right + 1 || r.right > innerWidth).length, count: all.length };
      })()`);
      expect(chips.spill <= 0 && chips.cut === 0, `the chips scroll sideways or are cut: ${JSON.stringify(chips)}`);
      const swatch = await page.run(`(() => { const s = getComputedStyle(top_().querySelector('.tr-key'), '::before'); return s.borderTopStyle + ' ' + s.width; })()`);
      expect(swatch === 'dashed 16px', `the budget key's swatch is “${swatch}”`);
      await snap(page, 'trends-chips');
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends bars stay readable on a 360 wide phone, by week and by month, in both colour schemes', async () => {
      for (const dark of [false, true]) {
        const page = await open(dev.address, { width: 360, height: 640 }, dark);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length > 6`, 'the weeks');
        await barsFit(page);
        await fits(page);
        await ticksAlign(page, 'week');
        await keyClear(page);
        await tap(page, '.segment button', 'Month');
        await page.until(`top_().querySelectorAll('.tr-bar').length <= 6`, 'the months');
        await barsFit(page);
        await fits(page);
        await ticksAlign(page, 'month');
        await keyClear(page);
        await finished(page);
      }
    });

  });

  await withState('trends', 'alex', async (dev) => {
    await check('every category chip of trends has spending behind it', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`top_().querySelectorAll('.tr-bar').length > 3`, 'the bars');
      for (const by of ['week', 'month']) {
        const { categories } = await asJson(page, `/api/trends?by=${by}`);
        expect(categories.length > 1, `${by}: ${categories.length} categories to chip`);
        for (const one of categories) {
          const { bars } = await asJson(page, `/api/trends?by=${by}&category=${one.id}`);
          expect(bars.some((bar) => bar.total > 0), `${one.name} has a chip by ${by} and no spending`);
        }
      }
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('the months leave out a first month that tracking began in the middle of', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      const { today } = await asJson(page, '/api/period?ago=0');
      const began = new Date(Date.parse(`${today}T00:00:00Z`));
      began.setUTCMonth(began.getUTCMonth() - 3, 10);
      expect((await ask(page, 'PUT', '/api/tracking', { from: began.toISOString().slice(0, 10) }))[0] === 204, 'the tracking start was not saved');
      await reload(page);
      await fromMenu(page, 'Trends', 'Trends');
      await tap(page, '.segment button', 'Month');
      await page.until(`top_().querySelectorAll('.tr-bar').length <= 6`, 'the months');
      await page.settled();
      const labels = await page.run(`[...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent)`);
      const month = (back) => {
        const day = new Date(Date.parse(`${today}T00:00:00Z`));
        day.setUTCMonth(day.getUTCMonth() - back, 1);
        return day.toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' });
      };
      expect(labels.join() === [2, 1, 0].map(month).join(), `the months read ${labels}, not the three after the one tracking began in`);
      await fits(page);
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends hide the amounts over the bars when they are too wide for a narrow phone, and keep them on a computer', async () => {
      // the answer's figures made a hundred times larger, so that eight amounts are too wide to sit side by side
      const larger = (page) =>
        page.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `(() => {
            const ask = window.fetch;
            window.fetch = async (...args) => {
              const answer = await ask(...args);
              if (!String(args[0]?.url || args[0]).includes('/api/trends')) return answer;
              const found = await answer.json();
              for (const bar of found.bars) {
                bar.total *= 100;
                if (bar.line != null) bar.line *= 100;
              }
              return new Response(JSON.stringify(found), { status: 200, headers: { 'Content-Type': 'application/json' } });
            };
          })()`,
        });
      for (const [size, hidden] of [[{ width: 360, height: 640 }, true], [computer, false]]) {
        const page = await open(dev.address, size, false, larger);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length > 6`, 'the weeks');
        await page.settled();
        const shown = await page.run(`({ crowded: top_().querySelector('.tr-chart').classList.contains('crowded'), amounts: [...top_().querySelectorAll('.tr-amt')].filter((e) => e.offsetParent).length })`);
        expect(shown.crowded && (hidden ? shown.amounts === 0 : shown.amounts > 6), `at ${size.width} the chart shows ${JSON.stringify(shown)}`);
        await barsFit(page);
        await fits(page);
        await keyClear(page);
        await snap(page, 'trends-crowded');
        await finished(page);
      }
    });
  });

  // Lets a check change what the page is told: window.answer(path, answer) may alter it, or give false to fail it.
  const telling = (answer) => (page) =>
    page.send('Page.addScriptToEvaluateOnNewDocument', {
      source: `(() => {
        window.answer = ${answer};
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const path = String(args[0]?.url || args[0]);
          const real = await ask(...args);
          if (!/\\/api\\/(insights|trends)\\?/.test(path)) return real;
          const found = await real.json();
          if (window.answer(path, found) === false) throw new TypeError('Failed to fetch');
          return new Response(JSON.stringify(found), { status: real.status, headers: { 'Content-Type': 'application/json' } });
        };
      })()`,
    });

  await withState('trends', 'alex', async (dev) => {
    await check('trends call a bar and its average a week only when the periods are weeks', async () => {
      const page = await open(dev.address, phone);
      for (const [every, day, label, lab, noun] of [
        ['month', 1, /^[A-Z][a-z]{2}$/, /^[A-Z][a-z]{2}$/, 'month'],
        ['month', 25, /^25 [A-Z][a-z]{2} to 24 [A-Z][a-z]{2}$/, /^25 [A-Z][a-z]{2}$/, 'month'],
        ['day', 0, /^\d{1,2} [A-Z][a-z]{2}$/, /^\d{1,2}( [A-Z][a-z]{2})?$/, 'period'],
      ]) {
        const budget = { first: '', matched: false, pick: '', amount: every === 'day' ? 4000 : 120000, every, day };
        const [status] = await ask(page, 'PUT', '/api/budgets/beginning', budget);
        expect(status === 204, `saving a budget by the ${every} answered ${status}`);
        await reload(page);
        await fromMenu(page, 'Trends', 'Trends');
        await page.until(`top_().querySelectorAll('.tr-bar').length > 1 && !!top_().querySelector('.tr-cap')`, `the bars of a budget by the ${every}`);
        const seen = await page.run(`({
          spoken: [...top_().querySelectorAll('.tr-bar')].map((b) => b.getAttribute('aria-label').split(': ')[0]),
          axis: [...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent),
          head: top_().querySelector('.tr-head').textContent.split(' · ')[0],
          cap: top_().querySelector('.tr-cap').textContent,
          chart: top_().querySelector('.tr-chart').getAttribute('aria-label'),
        })`);
        const what = `by the ${every} from the ${day}: ${JSON.stringify(seen)}`;
        expect(seen.spoken.every((said) => label.test(said)) && label.test(seen.head), `the bars are misnamed ${what}`);
        expect(seen.axis.every((said) => lab.test(said)), `the axis is mislabelled ${what}`);
        expect(seen.cap === `Against the average ${noun}` && seen.chart === `Spending by ${noun}`, `the comparison is misnamed ${what}`);
        await tap(page, 'button.chip', 'Groceries');
        await page.until(`top_().querySelector('.tr-compare p').textContent.includes('average ${noun} (')`, `Groceries against the average ${noun}`);
      }
      await finished(page);

      // A month is named for itself only when the bar reaches its last day; the one still running does.
      const months = telling(`(path, found) => {
        if (!path.includes('/trends')) return;
        found.bars = [['2027-02-01', '2027-02-28', '1 Feb'], ['2027-03-01', '2027-03-28', '1 Mar'], ['2027-04-01', '2027-04-30', '1 Apr']]
          .map(([first, last, label], i) => ({ ...found.bars[0], first, last, label, soFar: i === 2 }));
      }`);
      const cut = await open(dev.address, phone, false, months);
      await fromMenu(cut, 'Trends', 'Trends');
      await cut.until(`top_().querySelectorAll('.tr-bar').length === 3 && !!top_().querySelector('.tr-head')`, 'the three months');
      const named = await cut.run(`({
        spoken: [...top_().querySelectorAll('.tr-bar')].map((b) => b.getAttribute('aria-label').split(': ')[0]),
        axis: [...top_().querySelectorAll('.tr-lab')].map((l) => l.textContent),
        head: top_().querySelector('.tr-head').textContent.split(' · ')[0],
      })`);
      expect(named.spoken.join() === 'Feb,1 Mar to 28 Mar,Apr' && named.axis.join() === 'Feb,1 Mar,Apr' && named.head === '1 Mar to 28 Mar', `a month cut short reads ${JSON.stringify(named)}`);
      await finished(cut);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends name the place that has no merchant', async () => {
      const page = await open(dev.address, phone, false, telling(`(path, found) => { if (found.places) Object.assign(found.places[0], { name: '', initial: '?' }); }`));
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-two > div:last-child .ip-row')`, 'the places');
      const name = await page.run(`top_().querySelector('.ip-two > div:last-child .ip-name').textContent`);
      expect(name === 'Other', `the place reads “${name}”`);
      await finished(page);
    });
  });

  const holding = (page) =>
    page.run(`(() => { const e = document.activeElement; return e === document.body ? 'the body' : (e.dataset.go || e.className) + (e.offsetParent ? '' : ', hidden'); })()`);

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep the keyboard focus after Try again in either part', async () => {
      const down = telling(`(path) => !(window.down ??= { insights: true, trends: true })[path.includes('/insights') ? 'insights' : 'trends']`);
      const page = await open(dev.address, phone, false, down);
      await fromMenu(page, 'Trends', 'Trends');
      for (const [part, holder, path] of [['.ip-card', 'ip-card', 'insights'], ['.tr-chart', 'tr-chart', 'trends']]) {
        const retry = `top_().querySelector('${part} button.btn')`;
        await page.until(`!!${retry}`, `Try again in ${part}`);
        // once while it still fails, then once it answers
        await page.run(`(() => { const b = ${retry}; window.old = b; b.focus(); b.click(); })()`);
        await page.until(`!!${retry} && ${retry} !== window.old`, `${part} to fail again`);
        const still = await holding(page);
        expect(still !== 'the body', `after a second failure in ${part} the focus is on ${still}`);
        await page.run(`(() => { window.down.${path} = false; const b = ${retry}; b.focus(); b.click(); })()`);
        await page.until(`!${retry} && !!top_().querySelector('${part === '.ip-card' ? '.ip-bar' : '.tr-bar'}')`, `${part} on a try that works`);
        const after = await holding(page);
        expect(after.startsWith(holder), `after Try again in ${part} the focus is on ${after}`);
      }
      await finished(page);
    });
  });

  await withState('trends', 'alex', async (dev) => {
    await check('trends keep the keyboard focus when a purchase edited from a sheet redraws the page', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Trends', 'Trends');
      await page.until(`!!top_().querySelector('.ip-row') && !!top_().querySelector('.tr-bar')`, 'the figures');
      await page.settled();
      const [found] = (await asJson(page, '/api/insights?range=week')).places;
      const { days } = await asJson(page, `/api/insights/purchases?range=week&place=${encodeURIComponent(found.key)}`);
      const { id } = days[0].purchases[0];
      // What says each thing is the same one after a redraw.
      for (const [what, from, said] of [
        ['a category row', `top_().querySelector('.ip-row')`, `e.querySelector('.ip-name')?.textContent`],
        ['a place row', `top_().querySelector('.ip-two > div:last-child .ip-row')`, `e.querySelector('.ip-name')?.textContent`],
        ['a day bar', `[...top_().querySelectorAll('.ip-bar.open')].at(-1)`, `e.getAttribute?.('aria-label')?.split(',')[0]`],
        ['a bar over time', `[...top_().querySelectorAll('.tr-bar')].at(-2)`, `e.getAttribute?.('aria-label')?.split(':')[0]`],
      ]) {
        const name = () => page.run(`(() => { const e = document.activeElement; return e.tagName + ' ' + ${said}; })()`);
        await page.run(`(() => { const e = ${from}; window.old = e; e.focus(); })()`);
        const before = await name();
        // a row opens its own sheet; the purchase then takes that one's place
        if (what !== 'a bar over time') {
          await page.run(`window.old.click()`);
          await page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel.sx')`, `the sheet of ${what}`);
        }
        await page.run(`budget.openPurchase(${quoted(id)})`);
        await page.until(`!!document.querySelector('#sheet #exclude-switch')`, 'the purchase');
        await page.run(`document.querySelector('#sheet #exclude-switch').click()`);
        await page.until(`!window.old.isConnected`, `${what} to be drawn again`);
        await page.settled();
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
        const after = await name();
        expect(after === before && (await page.run(`document.activeElement.isConnected`)), `the focus was on ${before} of ${what} and is on ${after}`);
      }
      await page.run(`(() => { const chip = byText_('button.chip', 'Groceries'); window.old = chip; chip.focus(); chip.click(); })()`);
      await page.until(`!window.old.isConnected`, 'the chips to be drawn again');
      const chip = await page.run(`document.activeElement.textContent`);
      expect(chip === 'Groceries', `after a chip is pressed the focus is on “${chip.slice(0, 40)}”`);
      await finished(page);
    });
  });

  for (const [state, screen] of [['limits', 'Limits'], ['trends', 'Trends']]) {
    await withState(state, 'sam', async (dev) => {
      await check(`a member sees no amount of 0.00 on ${screen}, and it fits a 360 wide phone`, async () => {
        for (const dark of [false, true]) {
          const page = await open(dev.address, { width: 360, height: 640 }, dark);
          await fromMenu(page, screen, screen);
          await page.until(`!!top_().querySelector('.limits-row, .tr-bar')`, 'the screen');
          await page.settled();
          expect(!zeroMoney.test(await page.run(`top_().innerText`)), `${screen} shows 0.00`);
          await fits(page);
          await finished(page);
        }
      });
    });
  }

  // ---- category rules

  const hits = (page) => page.run(`[...top_().querySelectorAll('.rl-hit')].map((r) => r.innerText.replace(/\\s+/g, ' ').trim())`);
  const summary = (page) => page.run(`top_().querySelector('.rl-sum').textContent`);
  const rulesPreview = (page, d) => ask(page, 'POST', '/api/rules/preview', d).then(([, text]) => JSON.parse(text));
  // fill types a draft: what the name contains, its band and amount if any, and the category's pill.
  async function fill(page, contains, category, band = '', amount = '') {
    await type(page, '#rule-contains', contains);
    if (band) {
      await tap(page, 'button.rl-pill', band);
      await type(page, '#rule-amount', amount);
    }
    await tap(page, 'button.rl-pill', category);
  }
  const hasRows = (page, pattern) => page.until(`[...top_().querySelectorAll('.rl-hit')].some((r) => ${pattern}.test(r.innerText))`, `a row like ${pattern}`);
  const rulesCount = (page) => page.run(`top_().querySelectorAll('.rl-rule').length`);

  await everyLook('category rules list the rules, preview a draft, and a rule is saved, moved and deleted', 'rules', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await fromMenu(page, 'Category rules', 'Category rules');
    await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the three rules');
    await page.settled();
    const text = await page.run(`top_().innerText`);
    for (const word of ['New rule', 'When the name contains', 'and the amount is', 'put it in', 'Past purchases too', 'Save rule', 'Rules, first match wins', '“cafe”', 'under €10', '€40 or more', 'Eating out', 'Transport']) {
      expect(text.includes(word), `Category rules lacks “${word}”: ${text.slice(0, 300)}`);
    }
    const order = await page.run(`[...top_().querySelectorAll('.rl-rule b')].map((b) => b.textContent)`);
    expect(order.join() === '“cafe”,“fuel”,“deli”', `the rules read in the order ${order}`);
    expect(await page.run(`top_().querySelector('.rl-rule [data-move$="/-1"]').disabled`), 'the first rule can move up');
    expect(await page.run(`top_().querySelector('.rl-rule:last-child [data-move$="/1"]').disabled`), 'the last rule can move down');
    // a rule's category and its note are apart, not run together
    const gap = await page.run(`(() => {
      const [one, two] = [...top_().querySelector('.rl-rule .rl-tags').children].map((e) => e.getBoundingClientRect());
      return two.top < one.bottom ? two.left - one.right : two.top - one.bottom;
    })()`);
    expect(gap >= 4, `the category and the note of a rule are ${gap}px apart`);
    await fits(page);
    const tiny = await small(page);
    expect(!tiny.length, `targets under 44px: ${tiny}`);
    await snap(page, 'rules');

    // the preview follows what is typed: one purchase changes, a hand pick is kept
    await fill(page, 'cafe', 'Eating out');
    await page.until(`/^Matches \\d+ past purchases; \\d+ would change/.test(top_().querySelector('.rl-sum').textContent)`, 'the preview');
    await hasRows(page, /Entertainment → Eating out/);
    expect(!printsMissing.test(await page.run(`top_().querySelector('.rl-preview').innerText`)), 'the preview prints a missing value');
    await hasRows(page, /Groceries, picked for this purchase: kept/);
    await hasRows(page, /Eating out, set by an earlier rule: kept/);
    await fits(page);
    await page.run(`top_().querySelector('.rl-sum').scrollIntoView({ block: 'center' })`);
    await snap(page, 'rules-preview');
    // an amount band narrows it, and the pill says the figure
    await tap(page, 'button.rl-pill', 'Under…');
    await type(page, '#rule-amount', '10');
    await page.until(`!!byText_('button.rl-pill', 'Under €10', top_())`, 'the band to name its figure');
    expect(await page.run(`!!byText_('button.rl-pill', '€10 or more', top_())`), 'the other band does not name its figure');
    await page.until(`/^Matches/.test(top_().querySelector('.rl-sum').textContent)`, 'the preview of the band');
    const narrow = await rulesPreview(page, { contains: 'cafe', band: 'under', amount: 1000, category: 2, past: true });
    expect((await summary(page)).includes(`Matches ${narrow.matches} past purchases`), `the band reads “${await summary(page)}”, the server ${narrow.matches}`);
    // once a merchant's category has been picked, its other purchases are already in it
    await tap(page, 'button.rl-pill', 'Any amount');
    const deli = (await asJson(page, '/api/search?q=Harbour%20Deli')).rows[0];
    expect((await ask(page, 'PUT', `/api/purchases/${deli.id}/category`, { categoryId: 1 }))[0] === 200, 'the pick was not saved');
    await fill(page, 'harbour deli', 'Groceries');
    await hasRows(page, /already Groceries/);
    await hasRows(page, /Groceries, picked for this purchase: kept/);
    await page.run(`top_().querySelector('.rl-preview').scrollIntoView()`);
    await snap(page, 'rules-same');
    await tap(page, 'button.rl-pill', 'Transport');
    await hasRows(page, /Groceries → Transport/);
    // with past purchases off, the same rows say they stay as they are
    await page.run(`top_().querySelector('.rl-past input').click()`);
    await page.until(`/Would match, left as they are/.test(top_().innerText) && /^\\d+ past purchases? match(?:es)?\\. (?:They stay|It stays) as (?:they are|it is); new ones will follow this rule\\.$/.test(top_().querySelector('.rl-sum').textContent)`, 'the rows of a rule for later purchases only');
    expect(!(await page.run(`top_().querySelector('.rl-preview').innerText`)).includes('→'), 'a row of a rule that leaves past purchases alone shows a change');
    await page.run(`top_().querySelector('.rl-past input').click()`);

    // a broad draft lists the newest 50 and counts all of them
    await type(page, '#rule-contains', 'a');
    await page.until(`top_().querySelectorAll('.rl-hit').length === 50`, 'fifty rows');
    const all = await rulesPreview(page, { contains: 'a', band: 'any', category: 3, past: true });
    expect(all.matches > 50 && all.changes.length + all.stays.length === 50, `the server counts ${all.matches}, lists ${all.changes.length + all.stays.length}`);
    expect((await summary(page)).includes(`Matches ${all.matches} past purchases; ${all.change} would change`), `the preview reads “${await summary(page)}”, the server ${all.matches} and ${all.change}`);
    await page.until(`/and ${all.matches - 50} more/.test(top_().innerText)`, `“and ${all.matches - 50} more”`);
    await fits(page);
    await page.run(`top_().querySelector('.rl-preview .hint').scrollIntoView({ block: 'end' })`);
    await snap(page, 'rules-more');

    // saving: the rule joins the list, past purchases take it, and the form is empty again
    await fill(page, 'pier', 'Transport');
    await page.until(`/Entertainment → Transport/.test(top_().innerText)`, 'the preview');
    // a preview that lists every purchase it matches has no “and more” under it, and nothing in its place
    expect(!printsMissing.test(await page.run(`top_().querySelector('.rl-preview').innerText`)), 'a preview with no more to list prints a missing value');
    await tap(page, 'button', 'Save rule');
    await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the new rule in the list');
    expect(await page.run(`top_().querySelector('#rule-contains').value === ''`), 'the field keeps what was saved');
    expect(/Rule saved\./.test(await page.run(`document.getElementById('toast').textContent`)), 'no word that it was saved');
    const saved = (await asJson(page, '/api/rules')).rules;
    expect(saved.length === 4 && saved[3].contains === 'pier' && saved[3].category === 3 && saved[3].past, `the rules are ${JSON.stringify(saved)}`);
    // moving it up puts it third
    await page.run(`top_().querySelector('.rl-rule:last-child [data-move$="/-1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rule b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the rule moved up');
    expect((await asJson(page, '/api/rules')).rules.map((r) => r.contains).join() === 'cafe,fuel,pier,deli', 'the server kept the old order');
    await page.run(`top_().querySelector('.rl-rule:nth-child(3) [data-move$="/1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rule b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“deli”,“pier”'`, 'the rule moved down');
    await page.run(`top_().querySelector('.rl-rules').scrollIntoView()`);
    await snap(page, 'rules-saved');
    // deleting asks first
    await page.run(`top_().querySelector('[aria-label="Delete the rule for pier"]').click()`);
    await tap(page, 'button', 'Keep it', 'document');
    await page.settled();
    expect((await rulesCount(page)) === 4, 'a rule went without being confirmed');
    await page.run(`top_().querySelector('[aria-label="Delete the rule for pier"]').click()`);
    await snap(page, 'rules-delete');
    await tap(page, 'button', 'Delete rule', 'document');
    await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rule gone');
    expect((await asJson(page, '/api/rules')).rules.length === 3, 'the server kept the deleted rule');
    await fits(page);
    await finished(page);
  });

  await withState('rules', 'alex', async (dev) => {
    await check('a rule needs a name and an amount, and the form says what is missing at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await open(dev.address, { width: 360, height: 640 }, dark);
        await fromMenu(page, 'Category rules', 'Category rules');
        await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rules');
        await tap(page, 'button', 'Save rule');
        await page.until(`!!top_().querySelector('[data-field=contains] .wrong')`, 'a word on the name');
        await type(page, '#rule-contains', 'zzz');
        await tap(page, 'button.rl-pill', 'Under…');
        await tap(page, 'button', 'Save rule');
        await page.until(`!!top_().querySelector('[data-field=amount] .wrong')`, 'a word on the amount');
        await page.run(`top_().querySelector('[data-field=amount]').scrollIntoView({ block: 'center' })`);
        await snap(page, 'rules-missing');
        await fits(page);
        const tiny = await small(page);
        expect(!tiny.length, `targets under 44px: ${tiny}`);
        expect((await rulesCount(page)) === 3, 'a rule was saved without its amount');
        await finished(page);
      }
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('the word on a missing amount is in view inside the card on a computer', async () => {
      const page = await open(dev.address, { width: 1280, height: 720 });
      await fromMenu(page, 'Category rules', 'Category rules');
      await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rules');
      await type(page, '#rule-contains', 'zzz');
      await tap(page, 'button.rl-pill', 'Under…');
      await page.run(`top_().querySelector('.deck-in').scrollTop = 1e6`);
      await tap(page, 'button', 'Save rule');
      await page.until(`!!top_().querySelector('[data-field=amount] .wrong')`, 'a word on the amount');
      await page.settled();
      const seen = await page.run(`(() => {
        const note = top_().querySelector('[data-field=amount] .wrong').getBoundingClientRect();
        const card = top_().querySelector('.deck-in').getBoundingClientRect();
        const foot = top_().querySelector('.rl-foot').getBoundingClientRect();
        return note.height > 0 && note.top >= card.top && note.bottom <= card.bottom && note.bottom <= foot.top + 1;
      })()`);
      expect(seen, 'the word on the amount is out of view');
      await finished(page);
    });
  });

  // the server keeps the change, but its answer is lost on the way: the list is read again, not left as it was
  await withState('rules', 'alex', async (dev) => {
    await check('a rule saved or moved whose answer failed shows the list as the server has it', async () => {
      const page = await open(dev.address, { width: 360, height: 640 });
      await fromMenu(page, 'Category rules', 'Category rules');
      await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rules');
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          const lost = (init?.method === 'POST' && String(url).endsWith('/api/rules')) || (init?.method === 'PUT' && String(url).endsWith('/api/rules/order'));
          return lost ? new Response('{}', { status: 500 }) : answer;
        };
      })()`);
      await fill(page, 'pier', 'Transport');
      await tap(page, 'button', 'Save rule');
      await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the rule the server kept');
      await page.run(`top_().querySelector('.rl-rule:last-child [data-move$="/-1"]').click()`);
      await page.until(`[...top_().querySelectorAll('.rl-rule b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the order the server kept');
      await fits(page);
      await finished(page, ['500']);
    });
  });

  await withState('rules', 'sam', async (dev) => {
    await check('a member sees the rules, with no amount of 0.00, and can write one, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await open(dev.address, { width: 360, height: 640 }, dark);
        await fromMenu(page, 'Category rules', 'Category rules');
        await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rules');
        await fill(page, 'cafe', 'Eating out');
        await page.until(`/^Matches \\d+ past/.test(top_().querySelector('.rl-sum').textContent)`, 'the preview');
        await page.settled();
        const text = await page.run(`top_().innerText`);
        expect(!zeroMoney.test(text), 'a figure shows as 0.00');
        expect(/^Matches \d+ past purchases? within what you can see; /.test(await summary(page)), `a member’s preview reads “${await summary(page)}”`);
        await page.run(`top_().querySelector('.rl-past input').click()`);
        await page.until(`/^\\d+ past purchases? match(?:es)? within what you can see\\. /.test(top_().querySelector('.rl-sum').textContent)`, 'the preview of a rule for later purchases only');
        await page.run(`top_().querySelector('.rl-past input').click()`);
        await fits(page);
        await page.run(`top_().querySelector('.rl-preview').scrollIntoView()`);
        await snap(page, 'rules-member');
        await fill(page, 'sam only', 'Groceries');
        await tap(page, 'button', 'Save rule');
        await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'a member’s rule');
        // so that the second look starts with the three rules
        await ask(page, 'DELETE', `/api/rules/${(await asJson(page, '/api/rules')).rules.at(-1).id}`);
        await finished(page);
      }
    });
  });

  // on a computer the blue card keeps its height: what the form holds scrolls inside, and the line under it and Save stay in reach
  await withState('rules', 'alex', async (dev) => {
    await check('the preview line and Save of a new rule can be reached by mouse on a computer, with every amount band', async () => {
      for (const size of [{ width: 1280, height: 800 }, { width: 1280, height: 720 }]) {
        const page = await open(dev.address, size, true);
        await fromMenu(page, 'Category rules', 'Category rules');
        await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rules');
        const reach = (selector, text) => page.run(`(() => {
          const e = byText_(${quoted(selector)}, ${quoted(text)}, top_());
          const r = e.getBoundingClientRect();
          const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
          return !!at && e.contains(at) && r.top >= 0 && r.bottom <= innerHeight;
        })()`);
        for (const [band, amount] of [['', ''], ['Under…', '10'], ['or more', '40']]) {
          await fill(page, 'cafe', 'Eating out', band, amount);
          await page.until(`/match|Matches/.test(top_().querySelector('.rl-sum').textContent)`, 'the preview');
          await page.settled();
          expect(await reach('button', 'Save rule'), `Save cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          expect(await reach('p.rl-sum', ''), `the preview line cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          await snap(page, `rules-reach-${size.height}`);
          if (band) await tap(page, 'button.rl-pill', 'Any amount');
        }
        await fits(page);
        await finished(page);
      }
    });
  });

  // ---- alerts on this phone, in Your profile

  // A headless Chrome can neither be given a notification permission nor a subscription from a push service, so the
  // page is told it has them: what the page asks of the browser is answered here, and what it asks of the server is real.
  const SAMPLE_ENDPOINT = 'https://fcm.googleapis.com/fcm/send/dev-sample';
  const phoneWith = ({ permission = 'default', subscribed = false, push = true, standalone = false }) => `(() => {
    if (${standalone}) Object.defineProperty(navigator, 'standalone', { get: () => true, configurable: true });
    if (!${push}) { delete window.PushManager; return; }
    Object.defineProperty(Notification, 'permission', { get: () => ${quoted(permission)}, configurable: true });
    Notification.requestPermission = async () => ${quoted(permission === 'default' ? 'granted' : permission)};
    let held = null;
    const sample = {
      endpoint: ${quoted(SAMPLE_ENDPOINT)},
      toJSON() { return { endpoint: this.endpoint, keys: { p256dh: 'dev-sample-p256dh-key', auth: 'dev-sample-auth' } }; },
      async unsubscribe() { held = null; return true; },
    };
    if (${subscribed}) held = sample;
    PushManager.prototype.getSubscription = async () => held;
    PushManager.prototype.subscribe = async () => (held = sample);
  })()`;
  const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';
  // inAlerts opens Your profile on a page that has the phone given, and waits for the section to be settled.
  async function inAlerts(dev, size, dark, phoneLike, agent) {
    const page = await open(dev.address, size, dark, async (p) => {
      await p.send('Page.addScriptToEvaluateOnNewDocument', { source: phoneWith(phoneLike) });
      if (agent) await p.send('Emulation.setUserAgentOverride', { userAgent: agent });
    });
    await inProfile(page);
    await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.alerts') && top_().querySelector('.alerts').getAttribute('aria-busy') === 'false'`, 'the alerts section');
    await page.run(`top_().querySelector('.alerts').scrollIntoView()`);
    await page.settled();
    return page;
  }
  const sectionText = (page) => page.run(`top_().querySelector('.alerts').innerText`);
  const switches = (page) => page.run(`[...top_().querySelectorAll('.alerts-row input')].map((i) => i.checked)`);
  const kindsOnServer = (page) =>
    ask(page, 'POST', '/api/push/check', { endpoint: SAMPLE_ENDPOINT }).then(([, text]) => JSON.parse(text).kinds.join());
  async function sectionFits(page) {
    await fits(page);
    const tiny = await page.run(`[...top_().querySelector('.alerts').querySelectorAll('button, input')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);
    expect(!tiny.length, `targets under 44px in the alerts: ${tiny}`);
  }

  await everyLook('alerts on this phone show the kinds, their previews, and a kind is switched on and off', 'alerts', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'granted', subscribed: true });
    const text = await sectionText(page);
    for (const word of ['Alerts on this phone', 'We’re on course to go over', 'The budget top-up is late', 'A regular payment changes', 'A category nears its limit', 'Each evening', 'Stop alerts on this phone', 'What they look like', 'On course to go over', 'The top-up is late', 'StreamBox went up', 'Eating out is at 80%', 'Apple’s, Google’s, Microsoft’s or Mozilla’s', 'The €365 usually arrives on Monday.', '€13.99 a month, was €11.99.']) {
      expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
    }
    expect(!printsMissing.test(text), 'the alerts print a missing value');
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)}`);
    expect(!/left this week/.test(text), 'the evening alert is previewed while it is off');
    expect((await page.run(`top_().querySelectorAll('.alerts-push').length`)) === 4, 'the previews are not one for each kind that is on');
    await sectionFits(page);
    await snap(page, 'alerts-on');
    // the evening summary on: the server keeps it and a preview appears
    await page.run(`top_().querySelectorAll('.alerts-row input')[4].click()`);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 5 && /left this week/.test(top_().querySelector('.alerts').innerText)`, 'the evening preview');
    expect((await kindsOnServer(page)) === '1,2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await page.run(`[...top_().querySelectorAll('.alerts-push')].at(-1).scrollIntoView({ block: 'end' })`);
    await snap(page, 'alerts-evening');
    // a kind off goes from the previews too
    await page.run(`top_().querySelectorAll('.alerts-row input')[0].click()`);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 4 && !/On course to go over\\n/.test(top_().querySelector('.alerts-push').innerText)`, 'the first preview to go');
    expect((await kindsOnServer(page)) === '2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await sectionFits(page);
    // stopping forgets the phone
    await tap(page, 'button', 'Stop alerts on this phone');
    await page.until(`!!byText_('button', 'Switch alerts on', top_())`, 'the section to offer switching on again');
    expect((await kindsOnServer(page)) === '', 'the server still holds the phone');
    await finished(page);
  });

  await withState('alerts', '', async (dev) => {
    await check('alerts on this phone, with their previews, fit a 360 wide phone in both colour schemes', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, { width: 360, height: 640 }, dark, { permission: 'granted', subscribed: true });
        expect(await page.run(`top_().querySelectorAll('.alerts-push').length`) === 4, 'the previews are not shown');
        await sectionFits(page);
        await snap(page, 'alerts-on');
        await page.run(`top_().querySelector('.alerts-push').scrollIntoView({ block: 'start' })`);
        await snap(page, 'alerts-previews');
        await finished(page);
      }
    });
  });

  await everyLook('alerts are switched on from the browser with the evening summary off', 'usual', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'default' });
    expect(!(await page.run(`!!top_().querySelector('.alerts-guide')`)), 'a guide shows where alerts can be switched on');
    expect((await switches(page)).join() === 'false,false,false,false,false,false', `the switches read ${await switches(page)} before alerts are on`);
    expect(await page.run(`[...top_().querySelectorAll('.alerts-row input')].every((i) => i.disabled)`), 'the switches can be used before alerts are on');
    await sectionFits(page);
    await snap(page, 'alerts-off');
    await tap(page, 'button', 'Switch alerts on');
    await page.until(`!!byText_('button', 'Stop alerts on this phone', top_())`, 'alerts to be on');
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
    expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
    expect(!/left this week/.test(await sectionText(page)), 'the evening alert is previewed while it is off');
    await finished(page);
  });

  // The states with no switches: an iPhone not yet on the Home Screen, a browser with no push, and a refusal.
  const noSwitches = [
    ['iphone', 'alerts on an iPhone not on the Home Screen show the way to add it', {}, IPHONE, ['To get alerts on an iPhone', 'Tap Share', 'Tap Add to Home Screen', 'Open budget from its icon and sign in once', 'Then come back here']],
    ['nopush', 'a browser that cannot show alerts says so', { push: false }, null, ['This browser can’t show alerts']],
    ['denied', 'alerts the person refused say how to allow them', { permission: 'denied' }, null, ['Alerts are blocked on this phone', 'allow notifications']],
  ];
  for (const [shot, what, phoneLike, agent, words] of noSwitches) {
    for (const size of [phone, { width: 360, height: 640 }, computer]) {
      for (const dark of [false, true]) {
        const name = `${what} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
        if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
        await withState('usual', '', (dev) => check(name, async () => {
          const page = await inAlerts(dev, size, dark, phoneLike, agent);
          const text = await sectionText(page);
          for (const word of words) expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
          expect(!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'a button to switch alerts on shows');
          expect(await page.run(`top_().querySelector('.alerts-rows').inert`), 'the switches can be used');
          expect(await page.run(`(() => {
            const [section, rows] = ['.alerts', '.alerts-rows'].map((s) => top_().querySelector(s).getBoundingClientRect());
            return rows.top >= section.top && rows.bottom <= section.bottom && rows.height > 200;
          })()`), 'the switches are not laid out inside the section');
          await sectionFits(page);
          await snap(page, `alerts-${shot}`);
          await finished(page);
        }));
      }
    }
  }

  // An iPhone with the page on its Home Screen can take alerts: no guide, and the switches work.
  for (const size of [phone, { width: 360, height: 640 }]) {
    for (const dark of [false, true]) {
      const name = `alerts on an iPhone opened from its Home Screen are switched on from the page at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('usual', '', (dev) => check(name, async () => {
        const page = await inAlerts(dev, size, dark, { permission: 'default', standalone: true }, IPHONE);
        const text = await sectionText(page);
        expect(!/Add to Home Screen|To get alerts on an iPhone/.test(text), `an iPhone on its Home Screen is told to add the page: ${text.slice(0, 200)}`);
        expect(await page.run(`!top_().querySelector('.alerts-rows').inert && !!byText_('button', 'Switch alerts on', top_())`), 'the way to switch alerts on is not offered');
        await sectionFits(page);
        await snap(page, 'alerts-iphone-home-screen');
        await tap(page, 'button', 'Switch alerts on');
        await page.until(`!!byText_('button', 'Stop alerts on this phone', top_())`, 'alerts to be on');
        expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
        expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
        await sectionFits(page);
        await finished(page);
      }));
    }
  }

  await withState('alerts', 'sam', async (dev) => {
    await check('alerts a person switched on for their phone are not a member’s, and show no amount of 0.00, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, { width: 360, height: 640 }, dark, { permission: 'granted', subscribed: true });
        expect(!!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'the member is shown Alex’s switches');
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a figure shows as 0.00');
        await sectionFits(page);
        await snap(page, 'alerts-member');
        await finished(page);
      }
    });
  });

  // ---- a member

  await withState('usual', 'sam', async (dev) => {
    await check('a member has no Settings, and the server refuses what is the admin’s', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      const items = await page.run(`[...document.querySelectorAll('.menu [role=menuitem]')].map((i) => i.textContent.trim()).join('|')`);
      expect(items === 'Plan|Goals|Trends|Regular payments|Limits|Category rules|Your profile', `a member’s menu reads ${items}`);
      expect(!(await page.run(`!!byText_('[role=menuitem], button', 'Settings')`)), 'a member is offered Settings');
      // Sent from here, as the page would log the refusal; the program signs it in as Sam all the same.
      const answer = await fetch(dev.site + '/api/settings');
      expect(answer.status === 403, `the server answered ${answer.status} for Settings`);
      // What is the admin's is refused to a member, and nothing is changed.
      for (const [method, path, body] of [
        ['PUT', '/api/tracking', { from: '2026-12-01' }],
        ['POST', '/api/tracking/preview', { from: '2026-12-01' }],
        ['POST', '/api/budgets', { first: '2027-01-04', amount: 50000, every: 'week', day: 1 }],
        ['DELETE', '/api/budgets/beginning'],
        ['PATCH', '/api/people/1', { currency: 'GBP' }],
      ]) {
        const [status] = await ask(page, method, path, body);
        expect(status === 403, `${method} ${path} answered ${status} to a member`);
      }
      expect((await asJson(page, '/api/period?ago=0')).trackFrom === '', 'a member set the tracking start');
      await finished(page, ['status of 403']);
    });
  });

  // ---- somebody who is not one of the people

  await withState('setup-admin', 'sam', async (dev) => {
    await check('an address that is nobody’s gets an empty 403', async () => {
      for (const path of ['/', '/setup', '/api/period?ago=0', '/static/week.js']) {
        const answer = await fetch(dev.site + path, { redirect: 'manual' }).catch(() => null);
        expect(answer, `${path} did not answer`);
        const body = await answer.text();
        expect(answer.status === 403 && body === '', `${path} answered ${answer.status} with ${body.length} bytes`);
      }
    });
  });

  // ---- setup from the start, with the question about where to track from

  await everyLook('setup goes from the code through the bank, the tracking start and the budget', 'setup', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    const typeCode = (code) =>
      page.run(`(() => {
        const input = document.querySelector('input[name=code]');
        input.value = ${quoted(code)};
        input.dispatchEvent(new Event('input', { bubbles: true }));
        input.form.requestSubmit();
      })()`);
    await typeCode('AAAAAAAA');
    await page.until(`!document.querySelector('p.wrong').hidden`, 'a wrong code to be refused');
    await page.until(() => dev.code(), 'the code in the log');
    await typeCode(dev.code());
    await page.until(`heading_() === 'You’re the admin'`, 'the admin step');

    await page.run(`(() => {
      const name = top_().querySelector('input[name=name]');
      name.value = 'Alex';
      name.dispatchEvent(new Event('input', { bubbles: true }));
      name.form.requestSubmit();
    })()`);
    await page.until(`heading_() === 'Who else can see it?'`, 'the people step');
    await page.run(`byText_('button.btn.main', 'Continue', top_()).click()`);
    await page.until(`heading_() === 'Where is the account?'`, 'the bank step');
    await page.until(`!!top_().querySelector('select[name=country]')`, 'the list of countries');
    await page.run(`(() => {
      const country = top_().querySelector('select[name=country]');
      country.value = 'IE';
      country.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
    await page.until(`!!top_().querySelector('label.way[data-name="Example Bank"] input')`, 'the list of banks');
    await fits(page);
    await page.run(`(() => {
      const bank = top_().querySelector('label.way[data-name="Example Bank"] input');
      bank.click();
      bank.form.requestSubmit();
    })()`);

    await page.until(`location.origin !== ${quoted(dev.site)}`, 'the bank’s approval page');
    await page.until(`!!document.querySelector('button[value=yes]')`, 'the Allow button');
    await page.run(`document.querySelector('button[value=yes]').click()`);
    await page.until(`location.origin === ${quoted(dev.site)} && location.pathname === '/setup'`, 'the way back');
    await page.run(PAGE_HELPERS);

    await page.until(`['Which accounts do you spend from?', 'Track from when?'].includes(heading_())`, 'the accounts or the tracking question');
    if ((await page.run('heading_()')) === 'Which accounts do you spend from?') {
      await page.run(`(() => {
        const first = top_().querySelector('label.way input:not(:disabled)');
        if (!first.checked) first.click();
        first.form.requestSubmit();
      })()`);
    }
    await page.until(`heading_() === 'Track from when?'`, 'the tracking question');
    await pause(500);
    const question = await page.run(`top_().innerText`);
    for (const option of ['This month', 'Everything the bank gives', 'Another day']) {
      expect(question.includes(option), `the question does not offer “${option}”`);
    }
    expect(await page.run(`top_().querySelector('input[name=tracking][value=month]').checked`), 'this month is not chosen to begin with');
    await fits(page);
    await snap(page, 'setup-tracking');
    await tap(page, 'label', 'Another day');
    await page.until(`!!top_().querySelector('button[name=from]')?.offsetParent`, 'the field for the day');
    const from = await dayFrom(page, -2);
    await pickDay(page, 'button[name=from]', from);
    await snap(page, 'setup-tracking-day');
    await page.run(`top_().querySelector('form').requestSubmit()`);

    await page.until(`!!top_().querySelector('form button[type=submit]:not(:disabled), button.btn.main')
      && !['Looking for your budget', 'Track from when?', 'Which accounts do you spend from?'].includes(heading_())`, 'the budget step');
    await fits(page);
    await snap(page, 'setup-budget');
    await page.run(`(() => {
      const form = top_().querySelector('form');
      const submit = form?.querySelector('button[type=submit]:not(:disabled)');
      if (submit) form.requestSubmit(submit);
      else byText_('button.btn.main', '', top_()).click();
    })()`);
    await page.until(`heading_() === 'Everything is ready'`, 'the end of setup');
    await page.run(`byText_('button', 'Open the budget').click()`);
    await page.until(`location.pathname === '/' && !!document.querySelector('.list, .first')`, 'the budget page');
    await page.run(PAGE_HELPERS);
    await fits(page);
    const [status, body] = await ask(page, 'GET', '/api/settings');
    expect(status === 200 && JSON.parse(body).trackFrom === from, `the tracking start is ${status === 200 && JSON.parse(body).trackFrom}, not ${from}`);
    await finished(page, ['403 (Forbidden) ' + dev.site + '/api/setup/claim']);
  });

  // ---- each part's own checks, in a file each

  // Start every check's name with its file's name and a space, so that ONLY='^plan ' runs that file's alone.
  const helpers = {
    // programs and pages: open(address, size, dark, before) gives a page, finished(page, expectedErrors) closes it
    withState, everyLook, check, open, finished, reload, browser, phone, computer,
    // on a page
    fits, expect, tap, pressKey, holdKey, type, setField, dayFrom, typeDay, pickDay, snap, pause, quoted, backWord, inProfile, inSettings, fromMenu,
    ask, asJson, periods, failRequests, toastText,
    // the purchase's sheet
    openPurchaseSheet, openNewestPurchaseSheet, settleSheet, sheetOpen, titleOf, rowText, purchasesOf, categoryId,
    // a real mouse, and what has the focus
    clickAt, focused,
    // how a sheet leaves
    dismissal, dismissals, startsAtOnce,
    // what text must not hold
    printsMissing, zeroMoney,
  };
  skipping = false;
  for (const part of only ? [parts[only]] : Object.values(parts)) await part(helpers);
} finally {
  await browser?.close();
  removeFolder(scratch);
}
console.log(failures.length ? `\n${failures.length} of ${checks} checks failed` : `\nall ${checks} checks passed`);
process.exit(failures.length ? 1 : 0);
