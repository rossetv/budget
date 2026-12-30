// Opens the whole app, as the development program serves it, in a headless Chrome: the pages people use, at
// a phone's size and a computer's, light and dark. Run it from anywhere: node test/browser/run.mjs
// It needs Go and an installed Chrome (or CHROME=/path/to/chrome), and skips with a message without one.
// MODULE=home runs the checks of home.mjs alone, and ONLY=a pattern those whose names match it.
// SHARD=0/4 runs the first of four parts of them, SHARD=3/4 the last; together the parts run each check once.
// JOBS=7 builds the program once and runs that many shards side by side, each with its own Chrome.
import { spawn, spawnSync } from 'node:child_process';
import { linkSync, mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import accounts from './accounts.mjs';
import alerts from './alerts.mjs';
import assets from './assets.mjs';
import back from './back.mjs';
import banks from './banks.mjs';
import budgets from './budgets.mjs';
import calendar from './calendar.mjs';
import cards from './cards.mjs';
import { findChrome, launchChrome, removeFolder, startDev, tempFolder } from './cdp.mjs';
import deck from './deck.mjs';
import goals from './goals.mjs';
import holding from './holding.mjs';
import home from './home.mjs';
import insights from './insights.mjs';
import people from './people.mjs';
import insightsSheets from './insights-sheets.mjs';
import limits from './limits.mjs';
import menu from './menu.mjs';
import plan from './plan.mjs';
import piggy from './piggy.mjs';
import piggyActs from './piggy-acts.mjs';
import piggyBones from './piggy-bones.mjs';
import piggyChange from './piggy-change.mjs';
import piggyPileHands from './piggy-pile-hands.mjs';
import piggyPiles from './piggy-piles.mjs';
import piggySize from './piggy-size.mjs';
import piggyVisit from './piggy-visit.mjs';
import piggyWeather from './piggy-weather.mjs';
import piggyWhole from './piggy-whole.mjs';
import weather from './weather.mjs';
import weatherPlace from './weather-place.mjs';
import weatherPages from './weather-pages.mjs';
import weatherSheet from './weather-sheet.mjs';
import weatherLooks from './weather-looks.mjs';
import weatherWalk from './weather-walk.mjs';
import whole from './whole.mjs';
import piggyGoal from './piggy-goal.mjs';
import piggyHome from './piggy-home.mjs';
import piggyMoney from './piggy-money.mjs';
import piggyTouch from './piggy-touch.mjs';
import planline from './planline.mjs';
import prices from './prices.mjs';
import purchase from './purchase.mjs';
import quick from './quick.mjs';
import receipts from './receipts.mjs';
import regular from './regular.mjs';
import rules from './rules.mjs';
import settings from './settings.mjs';
import setup from './setup.mjs';
import smooth from './smooth.mjs';
import trends from './trends.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const phone = { width: 390, height: 844 };
const computer = { width: 1280, height: 800 };
// With SHOTS=a folder, the screens these checks walk through are saved there as pictures.
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

// Those with a long state come first, so that the later ones can even out the shards.
const parts = {
  'piggy-visit': piggyVisit, receipts, deck, piggy, 'piggy-touch': piggyTouch, 'piggy-pile-hands': piggyPileHands, 'piggy-piles': piggyPiles, weather,
  budgets, calendar, 'piggy-home': piggyHome, 'piggy-money': piggyMoney, 'piggy-goal': piggyGoal, planline, quick,
  smooth, goals, home, regular, back, people, accounts, assets, holding, prices, plan, insights, 'insights-sheets': insightsSheets,
  purchase, limits, alerts, rules, settings, banks, cards, trends, menu, setup,
  'piggy-bones': piggyBones, 'piggy-size': piggySize, 'piggy-change': piggyChange, 'piggy-acts': piggyActs,
  'piggy-weather': piggyWeather, 'weather-place': weatherPlace,
  'weather-pages': weatherPages, 'weather-sheet': weatherSheet, 'weather-looks': weatherLooks, 'weather-walk': weatherWalk,
  'piggy-whole': piggyWhole, whole,
};

// About how long a check takes on GitHub, in twos of seconds: by the start of its name where one stands far out
// from its module, else by its module, and 1 for whatever is not named.
const slow = { 'deck what a total leaves out': 45, 'weather-walk every page': 20, 'settings the first day the page names': 15, 'piggy, ': 10, 'weather words read': 10 };
const weights = {
  whole: 7, 'piggy-pile-hands': 4, 'piggy-visit': 4, weather: 4, 'piggy-acts': 3, 'piggy-goal': 3, 'piggy-weather': 3,
  'weather-pages': 4, 'weather-sheet': 4, 'weather-looks': 4, 'weather-walk': 4,
  accounts: 2, budgets: 2, cards: 2, goals: 2, holding: 2, insights: 2, 'piggy-piles': 2, purchase: 2, receipts: 2, rules: 2, trends: 2,
};
// The module whose checks are being read; none for those written in this file.
let reading;
const only = process.env.MODULE;
if (only && !Object.hasOwn(parts, only)) {
  console.log(`MODULE=${only} names no module; the modules are ${Object.keys(parts).join(', ')}.`);
  process.exit(1);
}
// True while the checks written in this file are passed over, so that nothing is started for them.
let skipping = !!only;

const shard = process.env.SHARD;
const [mine, shards] = shard === undefined ? [0, 1] : (shard.match(/^(\d{1,4})\/(\d{1,4})$/)?.slice(1).map(Number) ?? []);
if (!(mine < shards)) {
  console.log(`SHARD=${shard} names no shard; it is a number from 0, a slash and how many there are, such as 0/4.`);
  process.exit(1);
}

const jobs = process.env.JOBS;
if (jobs !== undefined && (!/^[1-9]\d?$/.test(jobs) || shard !== undefined)) {
  console.log(`JOBS=${jobs} is how many shards to run side by side, from 1 to 99, and goes without SHARD.`);
  process.exit(1);
}
// The program that a run with JOBS has built for each of its shards.
const prebuilt = process.env.PREBUILT;

const chromePath = findChrome();
if (!chromePath) {
  console.log('skipped: no Chrome found; set CHROME to its path to run these checks');
  process.exit(0);
}

const scratch = tempFolder('budget-browser-');
const binary = join(scratch, 'dev');
// A link of its own, which outlives the folder of a parent that was killed and whose folder a later run clears.
if (prebuilt) linkSync(prebuilt, binary);
if (!prebuilt && spawnSync('go', ['build', '-o', binary, './cmd/dev'], { cwd: root, stdio: 'inherit' }).status !== 0) {
  removeFolder(scratch);
  process.exit(1);
}
if (jobs) process.exit(await sideBySide(Number(jobs)));

// Runs this file once for each shard, all at once, and gives the status to end with.
async function sideBySide(count) {
  const running = [];
  // A run that is stopped takes its shards with it.
  process.on('exit', () => running.forEach((child) => child.kill('SIGTERM')));
  const failed = [];
  let ran = 0;
  await Promise.all(
    Array.from({ length: count }, (_, i) => {
      const env = { ...process.env, JOBS: undefined, SHARD: `${i}/${count}`, PREBUILT: binary };
      const child = spawn(process.execPath, [fileURLToPath(import.meta.url)], { env, stdio: ['ignore', 'pipe', 'pipe'] });
      running.push(child);
      let finished = false;
      for (const stream of [child.stdout, child.stderr]) {
        createInterface({ input: stream }).on('line', (line) => {
          console.log(`[${i}] ${line}`);
          if (line.startsWith('FAIL  ')) failed.push(`[${i}] ${line.slice(6)}`);
          const summary = line.match(/^shard \S+ ran (\d+) of \d+ checks$/);
          if (summary) {
            finished = true;
            ran += Number(summary[1]);
          }
        });
      }
      return new Promise((done) => {
        child.on('close', (status, signal) => {
          if (!finished) failed.push(`[${i}] the shard did not finish, ending with ${signal ?? `status ${status}`}`);
          done();
        });
      });
    }),
  );
  removeFolder(scratch);
  if (process.env.ONLY && !ran && !failed.length) {
    console.log(`\nONLY=${process.env.ONLY} matches no check`);
    return 1;
  }
  console.log(failed.length ? `\n${failed.length} failed, ${ran} checks run:\n${failed.join('\n')}` : `\nall ${ran} checks passed`);
  return failed.length ? 1 : 0;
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

// What each shard has been given, by those weights, and the shard of the state whose checks are running. The checks
// of a state share its program and what earlier ones left in it, so they stay on one shard, the one with the least so
// far. Every shard counts every check, run or not, and so comes to the same answer.
const loads = Array(shards).fill(0);
let found = 0;
let placed;

function inShard(name) {
  found++;
  if (placed === undefined) {
    placed = loads.indexOf(Math.min(...loads));
    // Starting a state's program takes about as long as a check.
    loads[placed]++;
  }
  loads[placed] += slow[Object.keys(slow).find((start) => name.startsWith(start))] ?? weights[reading] ?? 1;
  return placed === mine;
}

async function check(name, work) {
  if (skipping) return;
  if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) return;
  if (!inShard(name)) return;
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
  const [outer, outerPlaced] = [startProgram, placed];
  placed = undefined;
  startProgram = () => (program ??= startDev(binary, root, state, as, day).then((started) => Object.assign(dev, started)));
  try {
    await checks(dev);
  } finally {
    [startProgram, placed] = [outer, outerPlaced];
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
    const sent = page.send('Page.reload');
    // Over something not saved the browser asks whether to leave, and is told yes.
    const go = () => page.send('Page.handleJavaScriptDialog', { accept: true }).catch(() => {});
    await page.until(() => (go(), page.loads > before), 'the page to load again');
    await sent;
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

  // pressPicture presses the person's picture once their menu is shut: one still closing ignores the press.
  async function pressPicture(page) {
    await page.until(`!!document.querySelector('button.me') && !document.querySelector('.menu:not([hidden])')`, 'the page, its menu shut');
    await page.run(`document.querySelector('button.me').click()`);
  }

  // inProfile opens Your profile from the menu, which a member has as well.
  async function inProfile(page) {
    await pressPicture(page);
    await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
    await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
  }

  // inSettings opens Settings from the menu of the admin's page.
  async function inSettings(page) {
    await pressPicture(page);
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
              Object.assign(setup.settings.banks[0].accounts.at(-1), { state: 'closed', ending: '0003' });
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
    await check('a rename that cannot be saved keeps the field with what was typed and says Not saved under it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await failRequests(page, 'PATCH', '/api/merchants');
      await page.run(`document.querySelector('#sheet .titlebtn').click()`);
      await setField(page, '#sheet input.titleedit', 'Typed name');
      await pressKey(page, 'Enter');
      await page.until(`/Not saved/.test(document.querySelector('#sheet .titlebox .unsaved')?.textContent)`, 'the Not saved line');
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
      await page.until(`/Not saved/.test(document.querySelector('#sheet .titlebox .unsaved')?.textContent)`, 'the Not saved line');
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
  // A busy machine may paint nothing in 80 ms, so at least five frames are waited for too.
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
      let after = edges();
      for (let frames = 0; performance.now() - at < 80 || frames < 5; frames++) {
        await new Promise(requestAnimationFrame);
        // Slow frames can outlast the whole leaving, and a hidden sheet has no edges to read.
        if (document.getElementById('sheet').hidden) break;
        after = edges();
      }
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

        // list open: Tab from the search field goes into the list; the row in use adds its picture,
        // and no other row does
        await openList(page);
        await page.run(`document.querySelector('#sheet input.search').focus()`);
        await pressKey(page, 'Tab');
        const into = await focused(page);
        expect(into.inSheet && into.inPick && into.tag === 'INPUT' && !into.body, `Tab from the search field reached ${stamp(into)}`);
        await pressKey(page, 'Tab');
        expect((await focused(page)).cls.includes('catpic'), 'Tab did not reach the picture of the row in use');
        await pressKey(page, 'Tab');
        expect(!(await focused(page)).inPick, 'Tab from the picture went to another row');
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
                  // The title's ring lies just inside its button, clear of the line under it.
                  const offset = kind === 'title' ? -3 : 2;
                  expect(
                    stop.outline[0] === 'solid' && Math.abs(stop.outline[1] - 3) < 0.01 && Math.abs(stop.outline[2] - offset) < 0.01,
                    `${label} has outline ${JSON.stringify(stop.outline)}, not 3px solid with ${offset}px offset`,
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
      expect(JSON.stringify((await savesSoFar(page)).map((s) => s.categoryId)) === '[' + eating + ']', `the page saved ${JSON.stringify(await savesSoFar(page))}`);
      expect(await page.run(`document.activeElement === document.querySelector('#sheet .catbtn')`), 'focus is not on the Category row');
      expect((await page.run(`document.querySelector('#sheet .catbtn small').textContent`)).startsWith('Eating out'), 'the row does not name the new category');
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
      expect(JSON.stringify((await savesSoFar(page)).map((s) => s.categoryId)) === '[' + 0 + ']', `the page saved ${JSON.stringify(await savesSoFar(page))}`);
      expect((await page.run(`document.querySelector('#sheet .catbtn small').textContent`)).startsWith('Uncategorised'), 'the row still names a category');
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
      expect(JSON.stringify((await savesSoFar(page)).map((s) => s.categoryId)) === '[' + groceries + ']', `tapping the current category sent ${JSON.stringify(await savesSoFar(page))}`);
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

  const pictureOf = (name) => `document.querySelector('#sheet .catpic[aria-label="Edit ${name}"]')`;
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
    await page.until(`${categoryShown}.startsWith('Pets')`, 'Pets to be picked');
    const pets = await serverCategory(page, 'Pets');
    expect(pets?.icon === 'paw' && !pets.income, `the server has ${JSON.stringify(pets)}`);
    const saves = (await savesSoFar(page)).length;

    await openList(page);
    await snap(page, 'category-list');
    await openPictures(page, 'Pets');
    await pressOn(page, `document.querySelector('#sheet .catrename')`);
    expect(await page.run(`document.activeElement.matches('#sheet .catrename')`), 'the name in the row is not a field');
    await snap(page, 'category-rename');
    await page.run(`document.activeElement.select()`);
    await page.send('Input.insertText', { text: 'Animals' });
    await pressKey(page, 'Enter');
    // The form folds once the name is stored, and the rows move until it has.
    await page.until(`!!${pictureOf('Animals')} && !document.querySelector('#sheet .cateditor')`, 'the new name in the list');
    await settleSheet(page);
    // The row has the new name at once, the purchase only when the categories have been read again.
    await page.until(`${categoryShown}.startsWith('Animals')`, 'the purchase to take the new name');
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
    expect((await page.run(categoryShown)).startsWith('Uncategorised'), 'the purchase still names it');
    await finished(page);
  });

  await withState('rules', 'alex', async (dev) => {
    await check('deleting a category says which rules go with it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Money in has categories of its own, and it is the first row for part of the day.
      await page.run(`[...document.querySelectorAll('.list button.buy')].find((row) => !row.textContent.includes('money in')).click()`);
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
        if (!(await page.run(`!!document.querySelector('#sheet .catrename')`))) await openPictures(page, from);
        await setField(page, '#sheet .catrename', to);
      };
      await rename('Transport', 'Buses');
      await page.run(`document.querySelector('#sheet input.search').focus()`);
      await page.until(`!!${pictureOf('Buses')}`, 'the name saved on leaving');
      expect(await serverCategory(page, 'Buses'), 'the server does not have the name');

      await rename('Buses', 'Trams');
      await pressKey(page, 'Escape');
      expect(await page.run(`!!${pictureOf('Buses')} && document.activeElement === ${pictureOf('Buses')}`), 'Escape did not put the name back');
      expect(!(await page.run(listShut)), 'Escape in the name also folded the list');
      await rename('Buses', '  ');
      await pressKey(page, 'Enter');
      await page.until(`!!${pictureOf('Buses')} && !document.querySelector('#sheet .catrename')`, 'the name back after an empty one');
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

  // ---- the note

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
      await page.until(`/Not saved/.test(document.querySelector('#sheet .edits > .unsaved')?.textContent)`, 'the Not saved line');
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
    expect(!(await listRow(page, 'Alex Robin Sample')).includes('gnored'), 'the card repayment is called ignored');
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
      expect(await page.run(`document.getElementById('sheet').textContent.includes('Ignore')`), 'the sheet has no Ignore');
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
    // An ordinary purchase has the way to leave it out, so its absence on the top-up means something.
    const offered = () => page.run(`!!document.querySelector('#sheet #exclude-switch') || document.getElementById('sheet').textContent.includes('Ignore')`);
    const ordinary = (await daysOf(page)).flatMap((d) => d.purchases).find((p) => !p.topUp && !p.locked);
    await openPurchaseSheet(page, ordinary.name);
    expect(await offered(), `the sheet of ${ordinary.name} has no way to leave it out`);
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
    await openPurchaseSheet(page, 'Budget allowance');
    expect(await page.run(`!!document.querySelector('#sheet .kindline') && !!document.querySelector('#sheet textarea')`), 'the top-up sheet does not show its details');
    expect(!(await offered()), 'the top-up can be left out');
    await fits(page);
    await snap(page, 'budget-here');
    await finished(page);
  });

  await everyLook('a budget top-up due today shows a hollow budget and says it has not come', 'budget-due', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await page.until(`!!document.querySelector('.split > .awaited')`, 'the hollow budget line');
    const line = await page.run(`document.querySelector('.split > .awaited').textContent`);
    expect(line.includes('due today'), `the budget line reads “${line}”`);
    expect(!(await page.run(`!!document.querySelector('.split > .late')`)), 'the budget line is late on the day it is due');
    const said = await page.run(`document.querySelector('p.say').textContent.trim()`);
    expect(said === '', `the sentence repeats the row: “${said}”`);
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
    await page.until(`!!document.querySelector('.split > .awaited.late')`, 'the hollow, late budget line');
    const line = await page.run(`document.querySelector('.split > .awaited.late').textContent`);
    expect(line.includes(`was due ${weekday}`), `the budget line reads “${line}”, expected was due ${weekday}`);
    await page.until(`document.querySelector('.week').dataset.tone === 'fast'`, 'the warning colour');
    const said = await page.run(`document.querySelector('p.say').textContent.trim()`);
    expect(said === '', `the sentence repeats the row: “${said}”`);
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
      await page.until(`document.querySelector('#sheet .catbtn small').textContent.startsWith('Side work')`, 'Side work to be picked');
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
      await page.until(`top_().querySelector('input[value=KZT]').checked`, 'tenge to be picked');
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

  // ---- an original that was only worked out is no figure to show, and the pair of a row is the pair of its details

  const rowsOf = (page) =>
    page.run(`[...document.querySelectorAll('.list button.buy')].map((b) => ({
      name: b.querySelector('.what b').textContent,
      big: b.querySelector('.sum em').innerText.trim(),
      small: b.querySelector('.sum small')?.innerText.trim() || '',
    }))`);

  await withState('tenge', '', async (dev) => {
    await check('in tenge, a worked-out original is named by its currency, with no estimate', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.list button.buy .sum small')`, 'the rows');
      await page.settled();
      const rows = await rowsOf(page);
      expect(!rows.some((r) => `${r.big}${r.small}`.includes('~')), `rows read: ${JSON.stringify(rows)}`);
      const worked = rows.find((r) => !r.small && /^₸[\d,]+$/.test(r.big));
      expect(worked && !rows.some((r) => r.small === 'in KZT'), `rows read: ${JSON.stringify(rows)}`);
      const exact = rows.find((r) => /^₸[\d,]+$/.test(r.big) && /^US\$\d+\.\d\d$/.test(r.small));
      expect(exact, `no exact dollar row reads in tenge over dollars: ${JSON.stringify(rows)}`);
      const text = await page.run(`document.querySelector('.screen').innerText`);
      expect(!/Translated from euros|No rate for/.test(text), 'the page explains how it translated');
      await snap(page, 'week-tenge-originals');
      await page.run(`[...document.querySelectorAll('.list button.buy')].find((b) => !b.querySelector('.sum small') && b.querySelector('.what b').textContent === ${quoted(worked.name)}).click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      await pause(700);
      const sheet = await page.run(`document.getElementById('sheet').innerText`);
      expect(sheet.includes(worked.big) && !sheet.includes('in KZT') && !sheet.includes('~'), `the details do not show ${worked.big} alone: ${sheet.split('\\n').slice(0, 6)}`);
      expect(!/Taken from the account|Back to the account/.test(sheet), 'the details say what was taken from the account');
      await snap(page, 'purchase-tenge-original');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      await page.run(`document.querySelector('button[aria-label="Earlier week"]').click()`);
      await page.until(`!!document.querySelector('.list button.buy .sum small')`, 'last week');
      await page.settled();
      const earlier = await rowsOf(page);
      expect(earlier.some((r) => /^₸[\d,]+$/.test(r.big) && r.small), `last week reads: ${JSON.stringify(earlier)}`);
      await snap(page, 'week-tenge-earlier');
      await finished(page);
    });
  });

  await withState('tenge', 'alex', async (dev) => {
    await check('in euros, a worked-out original is named by its currency under the euro', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('.list button.buy .sum small')`, 'the rows');
      await page.settled();
      const rows = await rowsOf(page);
      expect(rows.some((r) => /^€[\d,]+\.\d\d$/.test(r.big) && r.small === 'in KZT') && !rows.some((r) => `${r.big}${r.small}`.includes('~')), `rows read: ${JSON.stringify(rows)}`);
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

  // ---- search, from the home page and the menu

  async function fromMenu(page, item, heading) {
    await pressPicture(page);
    await tap(page, '[role=menuitem]', item, 'document');
    await page.until(`heading_() === ${quoted(heading)}`, heading);
  }

  // a control inside a label is tapped by the label
  const small = (page) =>
    page.run(`[...top_().querySelectorAll('button, input')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);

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
          expect(new RegExp(`\\ssince\\s1\\s${month('short')}(?![a-z])`).test(found.line), `the total line reads “${found.line}”, not since 1 ${month('short')}`);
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
        await page.until(`!!document.querySelector('.split .coming')`, 'the still-to-come line');
        await page.settled();
        const line = await page.run(`(() => {
          const e = document.querySelector('.split .coming');
          const [label, amount] = [e.querySelector('dt span'), e.querySelector('.n')];
          return { said: label.textContent + ' ' + amount.value, cut: [label, amount].some((c) => c.scrollWidth > c.clientWidth + 1) };
        })()`);
        expect(/^Still to come (?:by (?:tomorrow|[A-Z][a-z]+day|\d{1,2} [A-Z][a-z]{2})|today) €/.test(line.said) && !line.cut, `the line reads ${JSON.stringify(line)}`);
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
  for (const [today_, every, back, wanted] of [['2027-05-05', 'week', 5, /^Still to come by tomorrow /], ['2027-05-06', 'week', 6, /^Still to come today /], ['2027-05-04', 'month', 0, /^Still to come by 3 Jun /]]) {
    const name = `the still-to-come line on the home page reads “${wanted.source.replace(/^\^| $/g, '')}” on ${today_} for a budget by the ${every}, begun ${back} days ago`;
    if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
    await withState('regular', 'alex', (dev) => check(name, async () => {
      const page = await open(dev.address, phone);
      const { today } = await asJson(page, '/api/period?ago=0');
      const first = new Date(Date.parse(`${today}T00:00:00Z`) - back * 86400000);
      const day = every === 'week' ? first.getUTCDay() : first.getUTCDate();
      expect((await ask(page, 'POST', '/api/budgets', { first: first.toISOString().slice(0, 10), amount: 120000, every, day }))[0] === 204, 'the budget was not saved');
      await reload(page);
      await page.until(`!!document.querySelector('.split .coming')`, 'the still-to-come line');
      const said = await page.run(`document.querySelector('.split .coming').innerText.replace(/\\s+/g, ' ').trim()`);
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
        await page.until(`!!top_().querySelector('.reg')`, 'the payments');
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

  // ---- a member

  await withState('usual', 'sam', async (dev) => {
    await check('a member has no Settings, and the server refuses what is the admin’s', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      // The entry for the profile also shows who is signed in, so its own words are its small line.
      const items = await page.run(`[...document.querySelectorAll('.menu [role=menuitem]')]
        .map((i) => (i.querySelector('small') ?? i).textContent.trim()).join('|')`);
      expect(items === 'Your profile|Plan|Goals|Limits|Trends|Accounts|Regular payments|Category rules', `a member’s menu reads ${items}`);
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

  // MODULE=plan runs a file's checks alone; a name need not say which file it is in.
  const helpers = {
    // programs and pages: open(address, size, dark, before) gives a page, finished(page, expectedErrors) closes it
    withState, everyLook, check, open, finished, reload, browser, phone, computer,
    // on a page
    fits, expect, tap, pressKey, holdKey, type, setField, dayFrom, typeDay, pickDay, snap, pause, quoted, backWord, inProfile, inSettings, fromMenu,
    ask, asJson, periods, failRequests, toastText,
    // the purchase's sheet
    openPurchaseSheet, openNewestPurchaseSheet, touchDrag, holdsOpen, settleSheet, sheetOpen, titleOf, rowText, purchasesOf, categoryId,
    // a real mouse, and what has the focus
    clickAt, focused,
    // how a sheet leaves
    dismissal, dismissals, startsAtOnce,
    // what text must not hold
    printsMissing, zeroMoney,
    // a real press on an element, the targets too small to tap, and what puts the helpers into a page opened again
    pressOn, small, PAGE_HELPERS,
  };
  skipping = false;
  for (const name of only ? [only] : Object.keys(parts)) {
    reading = name;
    await parts[name](helpers);
  }
} finally {
  await browser?.close();
  removeFolder(scratch);
}
if (shard === undefined && process.env.ONLY && !checks) {
  console.log(`\nONLY=${process.env.ONLY} matches no check`);
  process.exit(1);
}
if (shard !== undefined) {
  console.log(`\nshard ${shard} ran ${checks} of ${found} checks`);
  // Side by side, a narrowed run can leave some shards without a check.
  if (!checks && !prebuilt) {
    console.log('a shard with nothing to run checks nothing: ask for fewer shards');
    process.exit(1);
  }
}
console.log(failures.length ? `\n${failures.length} of ${checks} checks failed` : `\nall ${checks} checks passed`);
process.exit(failures.length ? 1 : 0);
