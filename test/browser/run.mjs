// Opens the whole app, as the development program serves it, in a headless Chrome: the pages people use, at
// a phone's size and a computer's, light and dark. Run it from anywhere: node test/browser/run.mjs
// It needs Go and an installed Chrome (or CHROME=/path/to/chrome), and skips with a message without one.
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { findChrome, launchChrome, startDev } from './cdp.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const phone = { width: 390, height: 844 };
const computer = { width: 1280, height: 800 };
// With SHOTS=a folder, the screens these checks walk through are saved there as pictures.
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const chromePath = findChrome();
if (!chromePath) {
  console.log('skipped: no Chrome found; set CHROME to its path to run these checks');
  process.exit(0);
}

const scratch = mkdtempSync(join(tmpdir(), 'budget-browser-'));
const binary = join(scratch, 'dev');
const built = spawnSync('go', ['build', '-o', binary, './cmd/dev'], { cwd: root, stdio: 'inherit' });
if (built.status !== 0) {
  rmSync(scratch, { recursive: true, force: true });
  process.exit(1);
}

// In the page: the screen on top, an element on it by its text, and the page wider than the window.
const PAGE_HELPERS = `
  window.top_ = () => [...document.querySelectorAll('#app > .screen')].at(-1);
  window.byText_ = (selector, text, within = document) =>
    [...within.querySelectorAll(selector)].filter((e) => e.offsetParent && e.textContent.includes(text)).at(-1);
  window.heading_ = () => top_()?.querySelector('h1')?.textContent || '';
  window.overflow_ = () => document.documentElement.scrollWidth - innerWidth;
`;

let browser;
const failures = [];
let checks = 0;

async function check(name, work) {
  if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) return;
  checks++;
  try {
    await work();
    console.log(`ok    ${name}`);
  } catch (err) {
    failures.push(name);
    console.log(`FAIL  ${name}\n      ${String(err.message).split('\n').join('\n      ')}`);
  }
}

// The word on the way back of the screen on top.
const backWord = (page) => page.run(`top_().querySelector('button.backto').textContent.trim()`);

// withState runs the program in a state for the checks given, and stops it after.
async function withState(state, as, checks) {
  const dev = await startDev(binary, root, state, as);
  try {
    await checks(dev);
  } finally {
    await dev.stop();
  }
}

try {
  browser = await launchChrome(chromePath);
  // open gives a page at an address, ready once a heading shows, with the helpers above.
  async function open(address, size, dark = false) {
    const page = await browser.newPage({ ...size, dark });
    page.look = `${dark ? 'dark' : 'light'}-${size.width}`;
    await page.open(address);
    await page.run(PAGE_HELPERS);
    await page.until(`!!document.querySelector('#app h1, #app h2')`, `a heading at ${address}`);
    return page;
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
    if (over > 0) throw new Error(`the page is ${over} pixels wider than the window`);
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

  // dayFrom is the day a number of days from the one a date field stops at, or from today.
  const dayFrom = (page, selector, days) =>
    page.run(`(() => {
      const input = top_().querySelector(${quoted(selector)});
      const day = new Date((input.max || input.value || new Date().toISOString().slice(0, 10)) + 'T00:00:00Z');
      day.setUTCDate(day.getUTCDate() + ${days});
      return day.toISOString().slice(0, 10);
    })()`);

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

    await check('the admin opens Categories from Settings, adds a category, renames it and removes it', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const saved = async () => ((await (await fetch(dev.site + '/api/settings')).json()).categories || []).map((c) => c.name);
      await tap(page, 'button.row', 'Categories');
      await page.until(`heading_() === 'Categories'`, 'Categories');
      await tap(page, 'button.row', 'Add a category');
      await page.until(`heading_() === 'Add a category'`, 'the form');
      await type(page, 'input[name=name]', 'Pets');
      await tap(page, 'button', 'Add');
      await page.until(`heading_() === 'Categories' && !!byText_('button.row', 'Pets')`, 'Pets in the list');
      expect((await saved()).includes('Pets'), 'Pets was not saved');
      await tap(page, 'button.row', 'Pets');
      await type(page, 'input[name=name]', 'Animals');
      await tap(page, 'button', 'Save');
      await page.until(`heading_() === 'Categories' && !!byText_('button.row', 'Animals')`, 'Animals in the list');
      const renamed = await saved();
      expect(renamed.includes('Animals') && !renamed.includes('Pets'), `the rename was not saved: ${renamed}`);
      await tap(page, 'button.row', 'Animals');
      await tap(page, 'button', 'Remove Animals');
      await tap(page, 'button', 'Remove Animals', 'document');
      await page.until(`heading_() === 'Categories' && !byText_('button.row', 'Animals')`, 'Animals gone');
      expect(!(await saved()).includes('Animals'), 'Animals was not removed');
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

  await withState('usual', 'sam', async (dev) => {
    await check('a member opens Categories from their profile, adds a category and removes it', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await page.until(`!!byText_('button.row', 'Categories')`, 'the Categories row');
      await snap(page, 'member-profile');
      await tap(page, 'button.row', 'Categories');
      await page.until(`heading_() === 'Categories'`, 'Categories');
      await tap(page, 'button.row', 'Add a category');
      await page.until(`heading_() === 'Add a category'`, 'the form');
      await page.run(`top_().querySelector('label[for]').click()`);
      await page.until(
        `document.activeElement === top_().querySelector('input[name=name]') && document.activeElement.id !== 'name'`,
        'the Name label to focus the category field',
      );
      await type(page, 'input[name=name]', 'Pets');
      await tap(page, 'button', 'Add');
      await page.until(`heading_() === 'Categories' && !!byText_('button.row', 'Pets')`, 'Pets in the list');
      await tap(page, 'button.row', 'Pets');
      await tap(page, 'button', 'Remove Pets');
      await tap(page, 'button', 'Remove Pets', 'document');
      await page.until(`heading_() === 'Categories' && !byText_('button.row', 'Pets')`, 'Pets gone');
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
    const keys = { Tab: { code: 'Tab', vk: 9 }, Escape: { code: 'Escape', vk: 27 } };
    const { code, vk } = keys[name];
    for (const type of ['rawKeyDown', 'keyUp']) {
      await page.send('Input.dispatchKeyEvent', {
        type,
        key: name,
        code,
        windowsVirtualKeyCode: vk,
        nativeVirtualKeyCode: vk,
        modifiers: shift ? 8 : 0,
      });
    }
  };
  // Clicks at a point with a real mouse, as a person would.
  const clickAt = async (page, x, y) => {
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
    await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
    await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
  };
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
        inRename: !!el.closest('.rename'),
        inPick: !!el.closest('.catpick'),
      };
    })()`);
  const stamp = (el) => `${el.tag}|${el.cls}|${el.name}|${el.text}`;
  // The controls of the sheet a keyboard can reach, in the order Tab would visit them.
  const tabbables = (page) =>
    page.run(`(() => {
      const sheet = document.getElementById('sheet');
      return [...sheet.querySelectorAll('button, input, select, a[href]')]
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
            const read = (selector) =>
              page.run(`(() => {
                const box = document.querySelector(${quoted(selector)});
                const svg = box.querySelector('svg');
                const b = box.getBoundingClientRect(), s = svg.getBoundingClientRect();
                return { box: [b.left, b.top, b.width, b.height], svg: [s.left, s.top, s.width, s.height] };
              })()`);
            const row = await read('.catbtn .caticon');
            expect(
              Math.abs(row.box[2] - 36) <= 0.5 && Math.abs(row.box[3] - 36) <= 0.5,
              `the category icon well is ${row.box[2]}x${row.box[3]}, not 36x36`,
            );
            expect(centredIn(row.box, row.svg), `the closed category icon sits at ${row.svg} in a well at ${row.box}`);
            await page.run(`document.querySelector('.catbtn').click()`);
            await settleSheet(page);
            const option = await read('.catnone .caticon');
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
      await page.run(`document.querySelector('.catbtn').click()`);
      await settleSheet(page);
      const found = await page.run(`(() => {
        const close = document.querySelector('#sheet .shut svg').outerHTML;
        const row = document.querySelector('.catbtn .caticon svg').outerHTML;
        const option = document.querySelector('.catnone .caticon svg').outerHTML;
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
    await check('the purchase sheet says a rename applies to every purchase from the merchant', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`document.querySelector('#sheet .editlink').click()`);
      await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
      const rename = await page.run(`(() => {
        const input = document.querySelector('#sheet .rename input[name=name]');
        const hint = document.querySelector('#sheet .rename .hint');
        const said = input.getAttribute('aria-describedby');
        return {
          text: hint.textContent.trim(),
          by: said,
          matches: !!said && document.getElementById(said) === hint,
          open: !!input.offsetParent,
        };
      })()`);
      expect(rename.open, 'the rename form did not open');
      expect(
        /^Shown instead of Quickdish\.example for every purchase from this merchant\. Leave empty to use the bank['’]s name\.$/.test(rename.text),
        `the rename hint says: ${rename.text}`,
      );
      expect(rename.matches, `the rename input does not describe itself by its hint: ${JSON.stringify(rename.by)}`);
      await finished(page);
    });
  });

  const readSheetHead = (page) =>
    page.run(`(() => {
      const panel = document.querySelector('#sheet .panel');
      const body = panel.querySelector('.sheet-body');
      const title = document.getElementById('sheet-title');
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
        rename: !!panel.querySelector('.rename')?.offsetParent,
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
            // after choosing a category, while the picker stays open
            await page.run(`byText_('.cato', 'Eating out').click()`);
            await page.until(
              `!!document.querySelector('#sheet .cato.on') && !document.querySelector('#sheet .catpick').hidden`,
              'the chosen category with the picker open',
            );
            await page.settled();
            await settleSheet(page);
            now = await readSheetHead(page);
            expect(now.picker, 'the picker closed on choosing a category');
            headOnScreen(now, 'after choosing a category');
            // with the rename form open too
            await page.run(`document.querySelector('#sheet .editlink').click()`);
            await settleSheet(page);
            now = await readSheetHead(page);
            expect(now.rename, 'the rename form did not open');
            headOnScreen(now, 'with rename open');
            expect(now.body[1] > now.body[2], 'the sheet body does not scroll with all its parts open');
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
            await page.run(`byText_('.cato', 'Eating out').click()`);
            await page.until(
              `!!document.querySelector('#sheet .cato.on') && !document.querySelector('#sheet .catpick').hidden`,
              'the chosen category with the picker open',
            );
            await page.settled();
            await settleSheet(page);
            whole(await read(), 'after choosing a category');
            const toggleShown = await page.run(
              `(() => { const t = document.querySelector('#sheet .catpick .toggle'); return !!t && !t.hidden && !!t.offsetParent; })()`,
            );
            expect(toggleShown, 'the merchant default toggle is not shown after choosing a category');
            await page.run(`document.querySelector('#sheet .catpick .toggle input').click()`);
            await page.settled();
            await settleSheet(page);
            whole(await read(), 'after making the category the merchant default');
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
        const grid = panel.querySelector('.catgrid');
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
          gridTop: panel?.querySelector('.catgrid').scrollTop || 0,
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
      await check(`the purchase sheet cancels rename on Escape and returns focus to its toggle at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        const title = await page.run(`document.getElementById('sheet-title').textContent`);
        const read = () =>
          page.run(`(() => {
            const sheet = document.getElementById('sheet');
            const form = sheet.querySelector('.rename');
            const toggle = sheet.querySelector('.editlink');
            return {
              open: !sheet.hidden && !!sheet.querySelector('.panel'),
              formShown: !!form?.offsetParent,
              expanded: toggle.getAttribute('aria-expanded'),
              title: document.getElementById('sheet-title').textContent,
              focusToggle: document.activeElement === toggle,
              typed: form?.querySelector('input[name=name]').value,
            };
          })()`);
        const openRename = async () => {
          await page.run(`document.querySelector('#sheet .editlink').click()`);
          await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
        };
        // Escape in the text field cancels only the form, keeping the sheet and the merchant's name
        await openRename();
        await page.run(`(() => {
          const input = document.querySelector('#sheet .rename input[name=name]');
          input.focus();
          input.value = 'Typed name';
          input.dispatchEvent(new Event('input', { bubbles: true }));
        })()`);
        await pressKey(page, 'Escape');
        let now = await read();
        expect(now.open, 'Escape in the rename field closed the sheet');
        expect(!now.formShown, 'the rename form stayed open after Escape');
        expect(now.title === title, `the title changed to ${now.title}`);
        expect(now.expanded === 'false', `the rename toggle says it is expanded: ${now.expanded}`);
        expect(now.focusToggle, 'focus did not return to the rename toggle');
        expect(now.typed === '', `the typed name was kept: ${now.typed}`);
        await openRename();
        expect(
          (await read()).typed === '',
          `reopening the form shows the cancelled text: ${(await read()).typed}`,
        );
        // Escape on Save cancels the form too
        await page.run(`document.querySelector('#sheet .rename input[name=name]').value = 'Other name'`);
        await page.run(`document.querySelector('#sheet .rename button[type=submit]').focus()`);
        await pressKey(page, 'Escape');
        now = await read();
        expect(now.open && !now.formShown, 'Escape on Save did not cancel the rename');
        expect(now.title === title, `Escape on Save changed the title to ${now.title}`);
        expect(now.focusToggle, 'Escape on Save did not return focus to the rename toggle');
        // with neither the form nor a picker open, Escape still closes the sheet
        await pressKey(page, 'Escape');
        await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet has a Cancel button beside Save that cancels rename at 390x844', async () => {
      const page = await open(dev.address, { width: 390, height: 844 });
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const title = await page.run(`document.getElementById('sheet-title').textContent`);
      await page.run(`document.querySelector('#sheet .editlink').click()`);
      await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
      const buttons = await page.run(`(() => {
        const form = document.querySelector('#sheet .rename');
        const cancel = [...form.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Cancel');
        const save = form.querySelector('button[type=submit]');
        if (!cancel) return { found: false };
        const c = cancel.getBoundingClientRect(), s = save.getBoundingClientRect();
        return {
          found: true,
          shown: !!cancel.offsetParent,
          height: c.height,
          beside: Math.abs(c.top - s.top) <= 1 && c.left >= s.right,
        };
      })()`);
      expect(buttons.found && buttons.shown, 'the rename form has no visible Cancel button');
      expect(buttons.height >= 44, `the Cancel button is ${buttons.height}px tall, not 44`);
      expect(buttons.beside, 'Cancel is not beside Save on the same row');
      await page.run(`(() => {
        const input = document.querySelector('#sheet .rename input[name=name]');
        input.focus();
        input.value = 'Cancelled name';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`);
      const after = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const form = sheet.querySelector('.rename');
        const toggle = sheet.querySelector('.editlink');
        return {
          open: !sheet.hidden,
          formShown: !!form?.offsetParent,
          expanded: toggle.getAttribute('aria-expanded'),
          focusToggle: document.activeElement === toggle,
          title: document.getElementById('sheet-title').textContent,
          typed: form.querySelector('input[name=name]').value,
        };
      })()`);
      expect(after.open && !after.formShown, 'Cancel left the rename form or closed the sheet');
      expect(after.expanded === 'false', `the rename toggle still says it is expanded: ${after.expanded}`);
      expect(after.focusToggle, 'Cancel did not return focus to the rename toggle');
      expect(after.title === title, `Cancel changed the title to ${after.title}`);
      expect(after.typed === '', `Cancel kept the typed name: ${after.typed}`);
      await page.run(`document.querySelector('#sheet .editlink').click()`);
      await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form again');
      const reopened = await page.run(`document.querySelector('#sheet .rename input[name=name]').value`);
      expect(reopened === '', `reopening after Cancel shows ${JSON.stringify(reopened)}`);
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
        await page.run(`document.querySelector('#sheet .cato, #sheet .catnone').focus()`);
        await pressKey(page, 'Escape');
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
        // rename form and picker closed: Close, the rename toggle and the category button only
        let tour = await tabAround(page);
        expect(tour.names.length === 3, `with both closed the sheet has ${tour.names.length} controls: ${tour.names.map(stamp)}`);
        expect(!tour.seen.some((el) => el.inRename || el.inPick), 'Tab reached a closed rename form or picker');
        // Shift+Tab from the first control wraps to the last
        await page.run(`document.querySelector('#sheet .shut').focus()`);
        await pressKey(page, 'Tab', { shift: true });
        expect(stamp(await focused(page)) === stamp(tour.names.at(-1)), 'Shift+Tab from Close did not wrap to the last control');
        // focus on the page body comes back into the sheet
        await page.run(`document.activeElement.blur()`);
        await pressKey(page, 'Tab');
        expect(!(await focused(page)).body, 'Tab from the page body left focus on it');
        await page.run(`document.querySelector('#sheet .shut').focus()`);

        // rename form open: its controls join the cycle and the picker's stay out
        await page.run(`document.querySelector('#sheet .editlink').click()`);
        await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
        tour = await tabAround(page);
        expect(
          tour.names.some((el) => el.tag === 'INPUT' && el.name === 'name'),
          `the rename input is missing from the tab order: ${tour.names.map((e) => e.text || e.name)}`,
        );
        for (const wanted of ['Save', 'Cancel']) {
          expect(
            tour.names.some((el) => el.text === wanted),
            `the rename form's ${wanted} button is missing from the tab order: ${tour.names.map((e) => e.text || e.name)}`,
          );
        }
        expect(!tour.seen.some((el) => el.inPick), 'Tab reached the closed picker');
        await page.run(`document.querySelector('#sheet .editlink').click()`);

        // picker open: it joins the cycle and the rename form's controls stay out
        await page.run(`document.querySelector('#sheet .catbtn').click()`);
        await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
        await settleSheet(page);
        tour = await tabAround(page);
        expect(tour.names.some((el) => el.cls.includes('cato')), `the picker's categories are missing from the tab order: ${tour.names.length}`);
        expect(!tour.seen.some((el) => el.inRename), 'Tab reached the closed rename form');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet names the rename field and wires its hint, toggle and category button', async () => {
      const page = await open(dev.address, { width: 390, height: 844 });
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const wiring = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const input = sheet.querySelector('.rename input[name=name]');
        const hint = sheet.querySelector('.rename .hint');
        const form = sheet.querySelector('.rename');
        const toggle = sheet.querySelector('.editlink');
        const btn = sheet.querySelector('.catbtn');
        const picker = sheet.querySelector('.catpick');
        const namedBy = [
          input.getAttribute('aria-label'),
          ...[...input.labels || []].map((label) => label.textContent.trim()),
        ].filter(Boolean);
        const describedBy = input.getAttribute('aria-describedby');
        const icons = [...sheet.querySelectorAll('svg:not([role=img])')];
        return {
          namedBy,
          describedText: describedBy ? document.getElementById(describedBy)?.textContent.trim() : null,
          describesHint: !!describedBy && document.getElementById(describedBy) === hint,
          toggleExpanded: toggle.getAttribute('aria-expanded'),
          toggleControls: toggle.getAttribute('aria-controls'),
          toggleTarget: toggle.getAttribute('aria-controls') ? document.getElementById(toggle.getAttribute('aria-controls')) === form : false,
          formId: form.id,
          catExpanded: btn.getAttribute('aria-expanded'),
          catControls: btn.getAttribute('aria-controls'),
          catTarget: btn.getAttribute('aria-controls') ? document.getElementById(btn.getAttribute('aria-controls')) === picker : false,
          pickerId: picker.id,
          iconsHidden: icons.every((svg) => svg.getAttribute('aria-hidden') === 'true'),
          iconCount: icons.length,
        };
      })()`);
      expect(
        wiring.namedBy.includes('Merchant name'),
        `the rename input is named ${JSON.stringify(wiring.namedBy)}, not “Merchant name”`,
      );
      expect(
        wiring.describesHint && /\S/.test(wiring.describedText || ''),
        `the rename input is not described by its hint: ${JSON.stringify(wiring.describedText)}`,
      );
      expect(wiring.toggleExpanded === 'false', `the rename toggle starts with aria-expanded=${wiring.toggleExpanded}`);
      expect(wiring.toggleControls && wiring.toggleTarget, `the rename toggle controls ${JSON.stringify(wiring.toggleControls)}, not its form`);
      expect(wiring.catExpanded === 'false', `the category button starts with aria-expanded=${wiring.catExpanded}`);
      expect(wiring.catControls && wiring.catTarget, `the category button controls ${JSON.stringify(wiring.catControls)}, not the picker`);
      expect(wiring.iconsHidden && wiring.iconCount > 0, `${wiring.iconCount} sheet icons are not all aria-hidden`);

      // the toggle and the category button keep aria-expanded in step with what they open
      await page.run(`document.querySelector('#sheet .editlink').click()`);
      await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
      expect(
        (await page.run(`document.querySelector('#sheet .editlink').getAttribute('aria-expanded')`)) === 'true',
        'opening the rename form did not set aria-expanded on its toggle',
      );
      await page.run(`document.querySelector('#sheet .editlink').click()`);
      await page.until(`document.querySelector('#sheet .rename').hidden`, 'the rename form to close');
      expect(
        (await page.run(`document.querySelector('#sheet .editlink').getAttribute('aria-expanded')`)) === 'false',
        'closing the rename form did not clear aria-expanded on its toggle',
      );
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
            await page.run(`document.querySelector('#sheet .editlink').click()`);
            await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
            await page.run(`document.querySelector('#sheet .catbtn').click()`);
            await page.until(`!document.querySelector('#sheet .catpick').hidden`, 'the category picker');
            await settleSheet(page);
            const count = await page.run(`(() => {
              const sheet = document.getElementById('sheet');
              return [...sheet.querySelectorAll('button, input, select, a[href]')]
                .filter((el) => !el.disabled && el.offsetParent !== null && !el.closest('[hidden]') && !el.closest('[inert]') && getComputedStyle(el).visibility !== 'hidden').length;
            })()`);
            await page.run(`document.querySelector('#sheet .shut').focus()`);
            const stops = [];
            for (let i = 0; i < count; i++) {
              await pressKey(page, 'Tab');
              stops.push(await page.run(`(() => {
                const el = document.activeElement;
                if (!el || !el.closest || !el.closest('#sheet')) return { kind: 'outside' };
                const cs = getComputedStyle(el);
                const r = el.getBoundingClientRect();
                const kind =
                  el.matches('.editlink') ? 'toggle' :
                  el.matches('.catbtn') ? 'category' :
                  el.matches('.catnone') ? 'uncategorised' :
                  el.matches('.cato') ? 'option' :
                  el.matches('.rename input[name=name]') ? 'input' :
                  el.matches('.rename button[type=submit]') ? 'save' :
                  el.matches('.rename button[type=button]') ? 'cancel' : 'other';
                let clip = null;
                for (let a = el.parentElement; a; a = a.parentElement) {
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
                  firstOption: el.matches('.cato') && el === el.parentElement.firstElementChild,
                  lastOption: el.matches('.cato') && el === el.parentElement.lastElementChild,
                };
              })()`));
            }
            const wanted = ['toggle', 'category', 'uncategorised', 'input', 'save', 'cancel'];
            const relevant = stops.filter((s) => wanted.includes(s.kind) || s.kind === 'option');
            for (const kind of wanted) {
              const found = relevant.filter((s) => s.kind === kind);
              expect(found.length > 0, `the tab order never reached the ${kind} control: ${stops.map((s) => s.kind)}`);
              for (const stop of found) {
                const label = kind === 'input' ? 'the rename input' : `the ${kind} control`;
                expect(stop.focusVisible, `${label} did not match :focus-visible when tabbed to`);
                expect(stop.clip, `${label} has no scrolling container`);
                if (kind === 'input') {
                  expect(stop.reach >= 4, `${label} shows a ${stop.reach}px focus indicator, not its 4px ring`);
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
                  stop.clip.padLeft >= stop.reach && stop.clip.padRight >= stop.reach,
                  `the ${stop.clip.cls} scroll container has no horizontal gutter for the focus ring: ${stop.clip.padLeft}px / ${stop.clip.padRight}px`,
                );
              }
            }
            const options = relevant.filter((s) => s.kind === 'option');
            expect(options.some((s) => s.firstOption), 'the first category option was not in the tab order');
            expect(options.some((s) => s.lastOption), 'the last category option was not in the tab order');
            expect(options.some((s) => s.clip && s.clip.cls.includes('catgrid')), 'the category options are not clipped by the grid scroll container');
            await finished(page);
          },
        );
      });
    }
  }

  for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
    await withState('details', '', async (dev) => {
      await check(
        `the purchase sheet gives the rename field room for the full merchant name at ${width}x${height}, light and dark`,
        async () => {
          for (const dark of [false, true]) {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Quickdish.example');
            await page.run(`document.querySelector('#sheet .editlink').click()`);
            await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
            const rename = await page.run(`(() => {
              const input = document.querySelector('#sheet .rename input[name=name]');
              const cs = getComputedStyle(input);
              const form = input.closest('.rename');
              const save = form.querySelector('button[type=submit]');
              const cancel = form.querySelector('button[type=button]');
              const probe = document.createElement('span');
              probe.style.position = 'absolute';
              probe.style.visibility = 'hidden';
              probe.style.whiteSpace = 'pre';
              probe.style.font = cs.font;
              probe.style.letterSpacing = cs.letterSpacing;
              probe.textContent = input.placeholder;
              document.body.appendChild(probe);
              const textWidth = probe.getBoundingClientRect().width;
              probe.remove();
              const contentWidth = input.clientWidth - (parseFloat(cs.paddingLeft) || 0) - (parseFloat(cs.paddingRight) || 0);
              const placeholder = input.placeholder;
              input.value = placeholder;
              const typed = { scrollWidth: input.scrollWidth, clientWidth: input.clientWidth };
              input.value = '';
              const rect = (el) => { const r = el.getBoundingClientRect(); return [r.left, r.top, r.width, r.height]; };
              const panel = document.querySelector('#sheet .panel');
              const body = document.querySelector('#sheet .sheet-body');
              return {
                placeholder,
                contentWidth,
                textWidth,
                typed,
                save: rect(save),
                cancel: rect(cancel),
                buttonsShown: !!save.offsetParent && !!cancel.offsetParent && !save.disabled && !cancel.disabled,
                wide: Math.max(
                  panel.scrollWidth - panel.clientWidth,
                  body.scrollWidth - body.clientWidth,
                  document.documentElement.scrollWidth - innerWidth,
                ),
                title: document.getElementById('sheet-title').textContent,
                hint: form.querySelector('.hint').textContent.trim(),
              };
            })()`);
            const look = `${width}x${height} ${dark ? 'dark' : 'light'}`;
            expect(rename.placeholder === 'Quickdish.example', `the rename field placeholder says ${JSON.stringify(rename.placeholder)}`);
            expect(
              rename.contentWidth >= rename.textWidth,
              `the rename input has ${rename.contentWidth}px of content room for a ${rename.textWidth}px placeholder at ${look}`,
            );
            expect(
              rename.typed.scrollWidth <= rename.typed.clientWidth,
              `the rename input scrolls ${rename.typed.scrollWidth}px for a ${rename.typed.clientWidth}px field at ${look}`,
            );
            expect(rename.buttonsShown, `the rename Save and Cancel buttons are not both usable at ${look}`);
            expect(rename.save[3] >= 44, `the Save button is ${rename.save[3]}px tall at ${look}, not 44`);
            expect(rename.cancel[3] >= 44, `the Cancel button is ${rename.cancel[3]}px tall at ${look}, not 44`);
            expect(rename.wide <= 1, `the sheet is ${rename.wide}px wider than its room at ${look}`);
            expect(
              rename.title === 'Quickdish.example' && rename.hint.includes('Quickdish.example'),
              `the title or hint lost the merchant name at ${look}: ${rename.title} / ${rename.hint}`,
            );
            await finished(page);
          }
        },
      );
    });
  }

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

  // ---- the tracking start: older purchases go, and come back with the start

  await everyLook('the admin sets the tracking start, and moves it back', 'usual', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await page.settled();
    const before = await asJson(page, '/api/period?ago=0');
    await inSettings(page);
    await tap(page, 'button.row', 'Tracking everything');
    await page.until(`heading_() === 'Tracking from'`, 'the tracking screen');
    const from = await dayFrom(page, 'input[name=from]', -3);
    await type(page, 'input[name=from]', from);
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
      const first = await dayFrom(page, 'input[name=first]', daysFromToday);
      await type(page, 'input[name=first]', first);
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
      await type(page, 'input[name=first]', '');
      expect(!/From the beginning/.test(await page.run(`top_().querySelector('.shown').textContent`)), 'the empty first day offers the beginning');
    });
    await check('the preview does not say a budget without an amount ends', async () => {
      const page = await toNew();
      await type(page, 'input[name=first]', '2026-10-05');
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
    await type(page, 'input[name=from]', await dayFrom(page, 'input[name=from]', 0));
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
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await tap(page, 'label', 'KZT');
      await page.until(`/Translated from euros/.test(top_().innerText)`, 'the line about translating');
      await fits(page);
      await snap(page, 'profile-currency');
      await page.run(`top_().querySelector('button.save').click()`);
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

  // ---- a member

  await withState('usual', 'sam', async (dev) => {
    await check('a member has no Settings, and the server refuses what is the admin’s', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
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
    await page.until(`!!top_().querySelector('input[name=from]')?.offsetParent`, 'the field for the day');
    const from = await dayFrom(page, 'input[name=from]', -2);
    await type(page, 'input[name=from]', from);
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
} finally {
  await browser?.close();
  rmSync(scratch, { recursive: true, force: true });
}
console.log(failures.length ? `\n${failures.length} of ${checks} checks failed` : `\nall ${checks} checks passed`);
process.exit(failures.length ? 1 : 0);
