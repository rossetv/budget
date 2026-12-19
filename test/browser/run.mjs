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

  // ---- the purchase details sheet

  // Waits for the sheet's finite animations to finish: a spinner or other looping animation never
  // settles. The page comes to the front so animations on a tab left in the background still advance.
  const settleSheet = async (page) => {
    await page.send('Page.bringToFront');
    await page.until(
      `[...document.getElementById('sheet').getAnimations({ subtree: true })]
        .filter((a) => a.playState === 'running' && a.effect.getComputedTiming().iterations !== Infinity)
        .length === 0`,
      'the sheet to settle',
    );
  };
  // Opens the details of the named purchase from the list, once its opening motion has settled.
  const openPurchaseSheet = async (page, name) => {
    await page.until(`!!byText_('.list button.buy', ${quoted(name)})`, `the ${name} purchase`);
    await page.run(`byText_('.list button.buy', ${quoted(name)}).click()`);
    await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
    await settleSheet(page);
  };
  // Opens the details of the purchase row whose amount shows these digits, from the list.
  const openPurchaseSheetAt = async (page, amount) => {
    const find = `[...document.querySelectorAll('.list button.buy')].find((b) => b.querySelector('.amt')?.textContent.includes(${quoted(amount)}))`;
    await page.until(`!!(${find})`, `the ${amount} purchase`);
    await page.run(`(${find}).click()`);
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
        inPick: !!el.closest('.cat-exp'),
      };
    })()`);
  const stamp = (el) => `${el.tag}|${el.cls}|${el.name}|${el.text}`;
  // The controls of the sheet a keyboard can reach, in the order Tab would visit them.
  const tabbables = (page) =>
    page.run(`(() => {
      const sheet = document.getElementById('sheet');
      return [...sheet.querySelectorAll('button, input, select, a[href]')]
        .filter((el) => !el.disabled && el.offsetParent !== null && !el.closest('[hidden]') && !el.closest('[inert]') && getComputedStyle(el).visibility !== 'hidden' && !(el.type === 'radio' && !el.checked))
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
  // Opens the category chooser in place and waits for its height to settle.
  const openChooser = async (page) => {
    await page.run(`document.querySelector('#sheet .cat-card').click()`);
    await page.until(`!!document.querySelector('#sheet .cat-exp.open')`, 'the category chooser');
    await settleSheet(page);
  };
  // Opens the rename form from the sheet title and waits for it to settle.
  const openRename = async (page) => {
    await page.run(`document.querySelector('#sheet .title-edit').click()`);
    await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
    await settleSheet(page);
  };
  const closePurchaseSheet = async (page) => {
    await page.run(`document.querySelector('#sheet .shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the purchase sheet to close');
  };
  // Picks up a purchase's id from its row in the list.
  const rowId = (page, name) =>
    page.run(`(() => {
      const row = [...document.querySelectorAll('.list button.buy')].find(
        (b) => b.querySelector('.buy-name')?.textContent === ${quoted(name)},
      );
      return row ? row.getAttribute('data-id') || '' : null;
    })()`);
  // Renames the purchase open in the sheet and waits for the server's figures to come back.
  const renameTo = async (page, typed, shown) => {
    await openRename(page);
    await page.run(`(() => {
      const input = document.querySelector('#sheet #rename-input');
      input.value = ${quoted(typed)};
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
    await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
    await page.until(
      `document.getElementById('sheet-title')?.textContent === ${quoted(shown)} && !document.querySelector('#sheet .rename')?.offsetParent`,
      `the sheet title ${shown}`,
    );
    await page.until(`document.activeElement === document.querySelector('#sheet .title-edit')`, 'focus back on the title');
    await settleSheet(page);
    await page.settled();
  };
  // Clicks the sheet's Close button with a real mouse.
  const clickCloseAt = async (page) => {
    const at = await page.run(`(() => {
      const r = document.querySelector('#sheet .shut').getBoundingClientRect();
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    })()`);
    await clickAt(page, at.x, at.y);
  };
  // Reads the row that holds focus in the list, or that focus fell to the page itself.
  const activeListRow = (page) =>
    page.run(`(() => {
      const el = document.activeElement;
      if (!el || el === document.body || el === document.documentElement) return { body: true };
      return {
        body: false,
        buy: !!el.matches?.('.list button.buy'),
        name: el.querySelector?.('.buy-name')?.textContent || '',
        id: el.getAttribute?.('data-id') || '',
        k: el.getAttribute?.('data-k') || '',
      };
    })()`);
  // Waits for the list to settle and checks focus stays on this purchase's row.
  const expectRowFocus = async (page, name, id) => {
    await page.until(
      `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === ${quoted(name)})`,
      `the ${name} row to show`,
    );
    await page.settled();
    const at = await activeListRow(page);
    expect(at.buy && !at.body && at.name === name && at.id === id, `focus is not on the ${name} row: ${JSON.stringify(at)}`);
  };
  const catCard = (page) =>
    page.run(`(() => {
      const card = document.querySelector('#sheet .cat-card');
      const src = card.querySelector('.cat-src');
      const dot = src.querySelector('i');
      return {
        name: card.querySelector('.cat-name').textContent,
        src: src.getAttribute('data-src'),
        label: src.textContent.trim(),
        dot: dot ? getComputedStyle(dot).backgroundColor : null,
        wide: card.scrollWidth - card.clientWidth,
      };
    })()`);
  const visibleCats = (page) =>
    page.run(`[...document.querySelectorAll('#sheet .cat-opt')]
      .filter((b) => !b.hidden && b.offsetParent !== null)
      .map((b) => b.querySelector('.lbl').textContent)`);
  const openReduced = async (dev, size, dark) => {
    const page = await browser.newPage({ ...size, dark });
    page.look = `${dark ? 'dark' : 'light'}-${size.width}`;
    await page.send('Emulation.setEmulatedMedia', {
      features: [
        { name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' },
        { name: 'prefers-reduced-motion', value: 'reduce' },
      ],
    });
    await page.open(dev.address);
    await page.run(PAGE_HELPERS);
    await page.until(`!!document.querySelector('#app h1, #app h2')`, `a heading at ${dev.address}`);
    return page;
  };

  for (const [width, height] of [[390, 844], [360, 640]]) {
    for (const dark of [false, true]) {
      await withState('details', '', async (dev) => {
        await check(
          `the purchase sheet places the uncategorised icon inside its well at ${width}x${height}, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
            await settleSheet(page);
            const read = (selector) =>
              page.run(`(() => {
                const box = document.querySelector(${quoted(selector)});
                const svg = box.querySelector('svg');
                const b = box.getBoundingClientRect(), s = svg.getBoundingClientRect();
                return { box: [b.left, b.top, b.width, b.height], svg: [s.left, s.top, s.width, s.height] };
              })()`);
            const row = await read('.cat-card .cat-ic');
            expect(
              Math.abs(row.box[2] - 40) <= 0.5 && Math.abs(row.box[3] - 40) <= 0.5,
              `the category icon well is ${row.box[2]}x${row.box[3]}, not 40x40`,
            );
            expect(centredIn(row.box, row.svg), `the closed category icon sits at ${row.svg} in a well at ${row.box}`);
            await openChooser(page);
            const option = await read('.pin-opt[data-key="uncat"] .pin-pic');
            expect(option.box[2] > 0 && option.box[3] > 0, 'the uncategorised option has no icon well');
            expect(centredIn(option.box, option.svg), `the chooser's uncategorised icon sits at ${option.svg} in a well at ${option.box}`);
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
      await openChooser(page);
      const found = await page.run(`(() => {
        const close = document.querySelector('#sheet .shut svg').outerHTML;
        const row = document.querySelector('#sheet .cat-card .cat-ic svg').outerHTML;
        const option = document.querySelector('#sheet .pin-opt[data-key="uncat"] .pin-pic svg').outerHTML;
        const cats = [...document.querySelectorAll('#sheet .cat-card .cat-ic svg, #sheet .pin-opt .pin-pic svg, #sheet .cat-opt svg')].map((s) => s.outerHTML);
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
      await openRename(page);
      const rename = await page.run(`(() => {
        const input = document.querySelector('#sheet .rename #rename-input');
        const preview = document.querySelector('#sheet .rename .rf-pscope');
        const hint = document.querySelector('#sheet .rename #rf-hint');
        const said = input.getAttribute('aria-describedby') || '';
        const ids = said.split(/\\s+/).filter(Boolean);
        return {
          preview: preview.textContent.trim(),
          text: hint.textContent.trim(),
          by: said,
          matches: ids.includes(hint.id) && ids.includes('rf-preview'),
          open: !!input.offsetParent,
        };
      })()`);
      expect(rename.open, 'the rename form did not open');
      expect(rename.preview === 'Every Quickdish.example purchase', `the rename preview says: ${rename.preview}`);
      expect(rename.text === 'Empty uses the bank’s name.', `the rename hint says: ${rename.text}`);
      expect(rename.matches, `the rename input does not describe itself by its preview and hint: ${JSON.stringify(rename.by)}`);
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
        picker: !!panel.querySelector('.cat-exp.open'),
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
            await settleSheet(page);
            // the chooser open in place
            await openChooser(page);
            let now = await readSheetHead(page);
            expect(now.picker, 'the category chooser did not open');
            headOnScreen(now, 'with the chooser open');
            expect(now.body, 'the sheet has no scrollable body');
            if (now.body[1] > now.body[2]) {
              await page.run(`(() => { const b = document.querySelector('#sheet .sheet-body'); b.scrollTop = b.scrollHeight; })()`);
              await pause(100);
              const scrolled = await readSheetHead(page);
              expect(scrolled.body[0] > 0, 'the sheet body did not scroll');
              headOnScreen(scrolled, 'scrolled to the end');
              await page.run(`document.querySelector('#sheet .sheet-body').scrollTop = 0`);
            }
            // after choosing a category, while the chooser stays open
            await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
            await page.until(
              `!!document.querySelector('#sheet .cat-opt[aria-pressed="true"]') && !!document.querySelector('#sheet .cat-exp.open') && !document.querySelector('#sheet .cat-opt.busy')`,
              'the chosen category with the chooser open',
            );
            await page.settled();
            await settleSheet(page);
            now = await readSheetHead(page);
            expect(now.picker, 'the chooser closed on choosing a category');
            headOnScreen(now, 'after choosing a category');
            // the rename form opens from the title, folding the chooser away first
            await openRename(page);
            now = await readSheetHead(page);
            expect(now.rename && !now.picker, 'the rename form did not open in place of the chooser');
            expect(now.panel[1] >= 0 && now.panel[3] <= now.vh + 0.5, `the panel spans ${now.panel[1]}..${now.panel[3]} of ${now.vh} with rename open`);
            expect(now.close[0] >= 0 && now.close[2] <= now.vw + 0.5 && now.close[1] >= 0 && now.close[3] <= now.vh + 0.5, `Close is at ${now.close} with rename open`);
            expect(now.wide <= 1, `the sheet is ${now.wide}px wider than its room with rename open`);
            const input = await page.run(`(() => { const r = document.querySelector('#sheet #rename-input').getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom]; })()`);
            expect(input[0] >= 0 && input[1] >= 0 && input[2] <= now.vw + 0.5 && input[3] <= now.vh + 0.5, `the rename field sits at ${input}`);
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
                const paid = document.querySelector('#sheet .hero-amt');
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
            whole(await read(), 'before the chooser opens');
            await openChooser(page);
            whole(await read(), 'with the chooser open');
            await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
            await page.until(
              `!!document.querySelector('#sheet .cat-opt[aria-pressed="true"]') && !!document.querySelector('#sheet .cat-exp.open') && !document.querySelector('#sheet .cat-opt.busy')`,
              'the chosen category with the chooser open',
            );
            await page.settled();
            await settleSheet(page);
            whole(await read(), 'after choosing a category');
            await page.run(`(() => { const r = document.querySelector('#sheet .scope-seg input[value="merchant"]'); r.click(); })()`);
            await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
            await settleSheet(page);
            whole(await read(), 'after switching to every purchase');
            await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
            await page.until(
              `document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'merchant' && !document.querySelector('#sheet .cat-opt.busy')`,
              'the merchant default saved',
            );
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
      await openChooser(page);
      const point = await page.run(`(() => {
        const panel = document.querySelector('#sheet .panel');
        const body = panel.querySelector('.sheet-body');
        const grid = panel.querySelector('.cat-grid');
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
          gridTop: panel?.querySelector('.cat-grid').scrollTop || 0,
          bodyTop: panel?.querySelector('.sheet-body')?.scrollTop || 0,
          picker: !!panel && !!panel.querySelector('.cat-exp.open'),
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
      await settleSheet(page);
      const start = await page.run(`(() => {
        const body = document.querySelector('#sheet .sheet-body');
        const area = body.querySelector('.pay-hero').getBoundingClientRect();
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
      await openChooser(page);
      const start = await page.run(`(() => {
        const body = document.querySelector('#sheet .sheet-body');
        body.scrollTop = 0;
        const area = body.querySelector('.pay-hero').getBoundingClientRect();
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
        return { open: !sheet.hidden, scrollTop: body.scrollTop, picker: !!sheet.querySelector('.cat-exp.open') };
      })()`);
      expect(after.open && after.picker, 'scrolling the body closed the sheet or its picker');
      expect(after.scrollTop > 0, `the body did not scroll: ${after.scrollTop}`);
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet cancels rename on Escape and returns focus to its title at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        await settleSheet(page);
        const title = await page.run(`document.getElementById('sheet-title').textContent`);
        const read = () =>
          page.run(`(() => {
            const sheet = document.getElementById('sheet');
            const form = sheet.querySelector('.rename');
            const toggle = sheet.querySelector('.title-edit');
            return {
              open: !sheet.hidden && !!sheet.querySelector('.panel'),
              formShown: !!form?.offsetParent,
              expanded: toggle.getAttribute('aria-expanded'),
              title: document.getElementById('sheet-title').textContent,
              focusToggle: document.activeElement === toggle,
              typed: form?.querySelector('#rename-input').value,
            };
          })()`);
        // Escape in the text field cancels only the form, keeping the sheet and the merchant's name
        await openRename(page);
        await page.run(`(() => {
          const input = document.querySelector('#sheet #rename-input');
          input.focus();
          input.value = 'Typed name';
          input.dispatchEvent(new Event('input', { bubbles: true }));
        })()`);
        await pressKey(page, 'Escape');
        await settleSheet(page);
        let now = await read();
        expect(now.open, 'Escape in the rename field closed the sheet');
        expect(!now.formShown, 'the rename form stayed open after Escape');
        expect(now.title === title, `the title changed to ${now.title}`);
        expect(now.expanded === 'false', `the title control says it is expanded: ${now.expanded}`);
        expect(now.focusToggle, 'focus did not return to the title control');
        expect(now.typed === '', `the typed name was kept: ${now.typed}`);
        await openRename(page);
        expect((await read()).typed === '', `reopening the form shows the cancelled text: ${(await read()).typed}`);
        // Escape on Save cancels the form too
        await page.run(`document.querySelector('#sheet #rename-input').value = 'Other name'`);
        await page.run(`document.querySelector('#sheet .rename button[type=submit]').focus()`);
        await pressKey(page, 'Escape');
        await settleSheet(page);
        now = await read();
        expect(now.open && !now.formShown, 'Escape on Save did not cancel the rename');
        expect(now.title === title, `Escape on Save changed the title to ${now.title}`);
        expect(now.focusToggle, 'Escape on Save did not return focus to the title control');
        // with neither the form nor a chooser open, Escape still closes the sheet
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
      await settleSheet(page);
      const title = await page.run(`document.getElementById('sheet-title').textContent`);
      await openRename(page);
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
          beside: Math.abs(c.top - s.top) <= 1 && (c.right <= s.left + 1 || s.right <= c.left + 1),
        };
      })()`);
      expect(buttons.found && buttons.shown, 'the rename form has no visible Cancel button');
      expect(buttons.height >= 44, `the Cancel button is ${buttons.height}px tall, not 44`);
      expect(buttons.beside, 'Cancel is not beside Save on the same row');
      await page.run(`(() => {
        const input = document.querySelector('#sheet #rename-input');
        input.focus();
        input.value = 'Cancelled name';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`);
      await settleSheet(page);
      const after = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const form = sheet.querySelector('.rename');
        const toggle = sheet.querySelector('.title-edit');
        return {
          open: !sheet.hidden,
          formShown: !!form?.offsetParent,
          expanded: toggle.getAttribute('aria-expanded'),
          focusToggle: document.activeElement === toggle,
          title: document.getElementById('sheet-title').textContent,
          typed: form.querySelector('#rename-input').value,
        };
      })()`);
      expect(after.open && !after.formShown, 'Cancel left the rename form or closed the sheet');
      expect(after.expanded === 'false', `the title control still says it is expanded: ${after.expanded}`);
      expect(after.focusToggle, 'Cancel did not return focus to the title control');
      expect(after.title === title, `Cancel changed the title to ${after.title}`);
      expect(after.typed === '', `Cancel kept the typed name: ${after.typed}`);
      await openRename(page);
      const reopened = await page.run(`document.querySelector('#sheet #rename-input').value`);
      expect(reopened === '', `reopening after Cancel shows ${JSON.stringify(reopened)}`);
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet collapses only the category chooser on Escape at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
        await settleSheet(page);
        const category = await page.run(`document.querySelector('#sheet .cat-card .cat-name').textContent`);
        await openChooser(page);
        await page.run(`document.querySelector('#sheet .cat-opt, #sheet .pin-opt').focus()`);
        await pressKey(page, 'Escape');
        await settleSheet(page);
        const after = await page.run(`(() => {
          const sheet = document.getElementById('sheet');
          const exp = sheet.querySelector('.cat-exp');
          const btn = sheet.querySelector('.cat-card');
          return {
            open: !sheet.hidden && !!sheet.querySelector('.panel'),
            pickerOpen: exp.classList.contains('open'),
            inert: !!exp.querySelector('.cat-exp-in').hasAttribute('inert'),
            expanded: btn.getAttribute('aria-expanded'),
            focusBtn: document.activeElement === btn,
            category: btn.querySelector('.cat-name').textContent,
          };
        })()`);
        expect(after.open, 'Escape with the chooser open closed the sheet');
        expect(!after.pickerOpen && after.inert, 'the chooser stayed open or interactive after Escape');
        expect(after.expanded === 'false', `the category card still says it is expanded: ${after.expanded}`);
        expect(after.focusBtn, 'focus did not return to the category card');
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
        // rename form and chooser closed: Close, the title control and the category card only
        let tour = await tabAround(page);
        expect(tour.names.length === 3, `with both closed the sheet has ${tour.names.length} controls: ${tour.names.map(stamp)}`);
        expect(!tour.seen.some((el) => el.inRename || el.inPick), 'Tab reached a closed rename form or chooser');
        // Shift+Tab from the first control wraps to the last
        await page.run(`document.querySelector('#sheet .shut').focus()`);
        await pressKey(page, 'Tab', { shift: true });
        expect(stamp(await focused(page)) === stamp(tour.names.at(-1)), 'Shift+Tab from Close did not wrap to the last control');
        // focus on the page body comes back into the sheet
        await page.run(`document.activeElement.blur()`);
        await pressKey(page, 'Tab');
        expect(!(await focused(page)).body, 'Tab from the page body left focus on it');
        await page.run(`document.querySelector('#sheet .shut').focus()`);

        // rename form open: its controls join the cycle and the chooser's stay out
        await openRename(page);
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
        expect(!tour.seen.some((el) => el.inPick), 'Tab reached the closed chooser');
        await page.run(`[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`);
        await page.until(`!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form to close');
        await page.run(`document.querySelector('#sheet .shut').focus()`);

        // chooser open: it joins the cycle and the rename form's controls stay out
        await openChooser(page);
        tour = await tabAround(page);
        expect(tour.names.some((el) => el.cls.includes('cat-opt')), `the chooser's categories are missing from the tab order: ${tour.names.length}`);
        expect(!tour.seen.some((el) => el.inRename), 'Tab reached the closed rename form');
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet names the rename field and wires its preview, title control and category card', async () => {
      const page = await open(dev.address, { width: 390, height: 844 });
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await settleSheet(page);
      const wiring = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const input = sheet.querySelector('.rename #rename-input');
        const hint = sheet.querySelector('.rename #rf-hint');
        const preview = sheet.querySelector('.rename #rf-preview');
        const form = sheet.querySelector('.rename');
        const toggle = sheet.querySelector('.title-edit');
        const btn = sheet.querySelector('.cat-card');
        const picker = sheet.querySelector('.cat-exp');
        const namedBy = [
          input.getAttribute('aria-label'),
          ...[...input.labels || []].map((label) => label.textContent.trim()),
        ].filter(Boolean);
        const describedBy = (input.getAttribute('aria-describedby') || '').split(/\\s+/).filter(Boolean);
        const described = describedBy.map((id) => document.getElementById(id)).filter(Boolean);
        const icons = [...sheet.querySelectorAll('svg:not([role=img])')];
        return {
          namedBy,
          describedText: described.map((el) => el.textContent.trim()).join(' '),
          describesHint: described.includes(hint) && described.includes(preview),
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
        wiring.namedBy.some((n) => /Quickdish\.example/.test(n)) && wiring.namedBy.includes('Name'),
        `the rename input is named ${JSON.stringify(wiring.namedBy)}`,
      );
      expect(
        wiring.describesHint && /Empty uses the bank’s name/.test(wiring.describedText) && /Every Quickdish\.example purchase/.test(wiring.describedText),
        `the rename input is described by ${JSON.stringify(wiring.describedText)}`,
      );
      expect(wiring.toggleExpanded === 'false', `the title control starts with aria-expanded=${wiring.toggleExpanded}`);
      expect(wiring.toggleControls && wiring.toggleTarget, `the title control controls ${JSON.stringify(wiring.toggleControls)}, not its form`);
      expect(wiring.catExpanded === 'false', `the category card starts with aria-expanded=${wiring.catExpanded}`);
      expect(wiring.catControls && wiring.catTarget, `the category card controls ${JSON.stringify(wiring.catControls)}, not the chooser`);
      expect(wiring.iconsHidden && wiring.iconCount > 0, `${wiring.iconCount} sheet icons are not all aria-hidden`);

      // the title control and the category card keep aria-expanded in step with what they open
      await openRename(page);
      expect(
        (await page.run(`document.querySelector('#sheet .title-edit').getAttribute('aria-expanded')`)) === 'true',
        'opening the rename form did not set aria-expanded on the title control',
      );
      await page.run(`[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`);
      await page.until(`!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form to close');
      expect(
        (await page.run(`document.querySelector('#sheet .title-edit').getAttribute('aria-expanded')`)) === 'false',
        'closing the rename form did not clear aria-expanded on the title control',
      );
      await page.run(`document.querySelector('#sheet .cat-card').click()`);
      await page.until(`document.querySelector('#sheet .cat-exp').classList.contains('open')`, 'the category chooser');
      expect(
        (await page.run(`document.querySelector('#sheet .cat-card').getAttribute('aria-expanded')`)) === 'true',
        'opening the chooser did not set aria-expanded on the category card',
      );
      await settleSheet(page);
      await page.run(`document.querySelector('#sheet .cat-card').click()`);
      await page.until(`!document.querySelector('#sheet .cat-exp').classList.contains('open')`, 'the chooser to close');
      await settleSheet(page);
      expect(
        (await page.run(`document.querySelector('#sheet .cat-card').getAttribute('aria-expanded')`)) === 'false',
        'closing the chooser did not clear aria-expanded on the category card',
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
            await settleSheet(page);
            const collect = async () => {
              const count = await page.run(`(() => {
                const sheet = document.getElementById('sheet');
                return [...sheet.querySelectorAll('button, input, select, a[href]')]
                  .filter((el) => !el.disabled && el.offsetParent !== null && !el.closest('[hidden]') && !el.closest('[inert]') && getComputedStyle(el).visibility !== 'hidden' && !(el.type === 'radio' && !el.checked)).length;
              })()`);
              await page.run(`document.querySelector('#sheet .shut').focus()`);
              const stopCode = `(() => {
                  const el = document.activeElement;
                  if (!el || !el.closest || !el.closest('#sheet')) return { kind: 'outside' };
                  const cs = getComputedStyle(el);
                  const r = el.getBoundingClientRect();
                  const kind =
                    el.matches('.title-edit') ? 'title' :
                    el.matches('.cat-card') ? 'category' :
                    el.matches('.pin-opt[data-key="uncat"]') ? 'uncat' :
                    el.matches('.pin-opt') ? 'pinned' :
                    el.matches('.cat-opt') ? 'option' :
                    el.matches('#cat-search') ? 'search' :
                    el.matches('.scope-seg input') ? 'scope' :
                    el.matches('.search-clear') ? 'clear' :
                    el.matches('#rename-input') ? 'input' :
                    el.matches('.rename button[type=submit]') ? 'save' :
                    el.matches('.rename button[type=button]') ? 'cancel' : 'other';
                  let clip = null;
                  for (let a = el.parentElement; a; a = a.parentElement) {
                    const as = getComputedStyle(a);
                    if (['hidden', 'auto', 'scroll', 'clip'].includes(as.overflowX) || ['hidden', 'auto', 'scroll', 'clip'].includes(as.overflowY)) {
                      const ar = a.getBoundingClientRect();
                      clip = {
                        id: a.id,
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
                  const tiles = [...el.parentElement.querySelectorAll('.cat-opt')];
                  return {
                    kind,
                    focusVisible: el.matches(':focus-visible'),
                    outline: [cs.outlineStyle, outlineWidth, outlineOffset],
                    reach: Math.max(outlineReach, shadowReach),
                    box: [r.left, r.right, r.top, r.bottom],
                    clip,
                    firstOption: el.matches('.cat-opt') && el === tiles[0],
                    lastOption: el.matches('.cat-opt') && el === tiles.at(-1),
                  };
                })()`;
              const stops = [];
              for (let i = 0; i < count; i++) {
                await pressKey(page, 'Tab');
                let stop = await page.run(stopCode);
                if (stop.kind === 'input' || stop.kind === 'search') {
                  // The field's ring fades in; let it reach its full width before measuring it.
                  await pause(260);
                  stop = await page.run(stopCode);
                }
                stops.push(stop);
              }
              return stops;
            };
            const check = (stops, wanted) => {
              const relevant = stops.filter((s) => wanted.includes(s.kind));
              for (const kind of wanted) {
                const found = relevant.filter((s) => s.kind === kind);
                expect(found.length > 0, `the tab order never reached the ${kind} control: ${stops.map((s) => s.kind)}`);
                for (const stop of found) {
                  const label = `the ${kind} control`;
                  expect(stop.focusVisible, `${label} did not match :focus-visible when tabbed to`);
                  expect(stop.clip, `${label} has no clipping container`);
                  if (kind === 'input' || kind === 'search') {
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
                  if (stop.clip.id !== 'sheet') {
                    expect(
                      stop.clip.padLeft >= stop.reach && stop.clip.padRight >= stop.reach,
                      `the ${stop.clip.cls} scroll container has no horizontal gutter for the focus ring: ${stop.clip.padLeft}px / ${stop.clip.padRight}px`,
                    );
                  }
                }
              }
              return relevant;
            };
            // chooser open: its controls show their rings inside the sheet and the grid
            await openChooser(page);
            let relevant = check(await collect(), ['title', 'category', 'uncat', 'search', 'option']);
            const options = relevant.filter((s) => s.kind === 'option');
            expect(options.some((s) => s.firstOption), 'the first category option was not in the tab order');
            expect(options.some((s) => s.lastOption), 'the last category option was not in the tab order');
            expect(options.some((s) => s.clip && s.clip.cls.includes('cat-grid')), 'the category options are not clipped by the grid scroll container');
            await page.run(`document.querySelector('#sheet .cat-card').click()`);
            await settleSheet(page);
            // rename open: its field and buttons show their rings
            await openRename(page);
            check(await collect(), ['input', 'save', 'cancel']);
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
            await settleSheet(page);
            await openRename(page);
            const rename = await page.run(`(() => {
              const input = document.querySelector('#sheet .rename #rename-input');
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
                hint: form.querySelector('.rf-pscope').textContent.trim(),
                ellipsis: cs.textOverflow,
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
              `the title or preview lost the merchant name at ${look}: ${rename.title} / ${rename.hint}`,
            );
            expect(rename.ellipsis === 'ellipsis', `the rename field clips a long placeholder with ${rename.ellipsis}`);
            await finished(page);
          }
        },
      );
    });
  }

  // ---- the rebuilt purchase sheet: title rename, category chooser and details

  for (const [width, height] of [[390, 844], [360, 640]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet opens rename from its title at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Quickdish.example');
        const title = await page.run(`(() => {
          const b = document.querySelector('#sheet .title-edit');
          const h = document.getElementById('sheet-title');
          const pen = b && b.querySelector('.title-pen');
          const r = b ? b.getBoundingClientRect() : { height: 0 };
          return {
            exists: !!b,
            text: h && h.textContent,
            inButton: !!h && !!b && b.contains(h),
            pen: !!pen,
            penSvg: !!pen && !!pen.querySelector('svg'),
            height: r.height,
            label: b && b.getAttribute('aria-label'),
            expanded: b && b.getAttribute('aria-expanded'),
            controls: b && b.getAttribute('aria-controls'),
            target: b && b.getAttribute('aria-controls') ? document.getElementById(b.getAttribute('aria-controls')) : null,
            targetIsForm: !!b && !!b.getAttribute('aria-controls') && !!document.getElementById(b.getAttribute('aria-controls'))?.classList.contains('rename'),
          };
        })()`);
        expect(title.exists && title.inButton && title.text === 'Quickdish.example', `the title is not the rename control: ${JSON.stringify(title)}`);
        expect(title.pen && title.penSvg, 'the title has no pencil chip');
        expect(title.height >= 44, `the title control is ${title.height}px tall, not 44`);
        expect(title.expanded === 'false' && title.targetIsForm, `the title control is not wired to the rename form: ${JSON.stringify(title)}`);
        expect(/Quickdish\.example/.test(title.label || ''), `the title control is labelled ${JSON.stringify(title.label)}`);
        // The whole title is the tap target.
        const at = await page.run(`(() => {
          const r = document.getElementById('sheet-title').getBoundingClientRect();
          return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
        })()`);
        await clickAt(page, at.x, at.y);
        await page.until(`!!document.querySelector('#sheet .rename')?.offsetParent`, 'the rename form');
        await settleSheet(page);
        const form = await page.run(`(() => {
          const sheet = document.getElementById('sheet');
          const form = sheet.querySelector('.rename');
          const input = form.querySelector('#rename-input');
          const label = [...form.querySelectorAll('label')].find((l) => l.htmlFor === 'rename-input' || l.contains(input));
          const counter = form.querySelector('#rf-count');
          const scope = form.querySelector('.rf-pscope');
          const badge = form.querySelector('#rf-badge');
          const pname = form.querySelector('#rf-pname');
          const rname = form.querySelector('#rf-name');
          const hint = form.querySelector('#rf-hint');
          const cancel = [...form.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Cancel');
          const save = form.querySelector('button[type=submit]');
          const rect = (el) => { const r = el.getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom]; };
          const described = (input.getAttribute('aria-describedby') || '').split(/\\s+/).filter(Boolean).map((id) => document.getElementById(id)).filter(Boolean);
          return {
            open: !!form.offsetParent,
            focused: document.activeElement === input,
            value: input.value,
            placeholder: input.placeholder,
            label: label && label.textContent.trim(),
            aria: input.getAttribute('aria-label'),
            counter: counter && counter.textContent.trim(),
            scope: scope && scope.textContent.trim(),
            scopeTitle: scope && scope.getAttribute('title'),
            badge: badge && badge.textContent.trim(),
            name: rname && rname.textContent,
            arrow: !!pname && pname.textContent.includes('→'),
            hint: hint && hint.textContent.trim(),
            desc: described.map((el) => el.textContent.trim()),
            cancel: cancel ? rect(cancel) : null,
            save: save ? rect(save) : null,
            cancelShown: !!cancel && !!cancel.offsetParent,
            saveShown: !!save && !!save.offsetParent,
            saveType: save && save.getAttribute('type'),
            inputRect: rect(input),
            titleHidden: !document.querySelector('#sheet .title-edit')?.offsetParent,
            sheetOpen: !sheet.hidden && !!sheet.querySelector('.panel'),
            close: rect(sheet.querySelector('.shut')),
            vw: innerWidth,
            vh: innerHeight,
          };
        })()`);
        expect(form.open && form.focused, 'the rename field is not open and focused');
        expect(form.value === '' && form.placeholder === 'Quickdish.example', `the rename field starts with ${JSON.stringify(form.value)} and placeholder ${form.placeholder}`);
        expect(form.label === 'Name' && /Quickdish\.example/.test(form.aria || ''), `rename field label ${form.label}, aria ${form.aria}`);
        expect(form.counter === '0/30', `the counter reads ${form.counter}`);
        expect(form.scope === 'Every Quickdish.example purchase', `the preview scope reads ${form.scope}`);
        expect(/Every Quickdish\.example purchase/.test(form.scopeTitle || ''), `the preview scope title is ${form.scopeTitle}`);
        expect(form.badge === 'Bank name', `the preview badge reads ${form.badge}`);
        expect(form.name === 'Quickdish.example' && form.arrow, `the preview name reads ${form.name}`);
        expect(form.hint === 'Empty uses the bank’s name.', `the hint reads ${form.hint}`);
        expect(
          form.desc.some((t) => /Empty uses the bank’s name/.test(t)) && form.desc.some((t) => /Every Quickdish\.example purchase/.test(t)),
          `the field is described by ${JSON.stringify(form.desc)}`,
        );
        expect(form.cancelShown && form.saveShown && form.saveType === 'submit', 'Cancel and Save are not both shown');
        expect(form.cancel[3] - form.cancel[1] >= 44 && form.save[3] - form.save[1] >= 44, `rename buttons are ${form.cancel[3] - form.cancel[1]}px and ${form.save[3] - form.save[1]}px tall`);
        expect(form.cancel[2] <= form.save[0] && Math.abs(form.cancel[1] - form.save[1]) <= 1, 'Cancel is not beside Save on one row');
        expect(form.titleHidden, 'the title stays shown behind the rename form');
        expect(form.close[1] >= 0 && form.close[3] <= form.vh, `Close is off screen with rename open: ${form.close}`);
        expect(
          form.inputRect[1] >= 0 && form.inputRect[3] <= form.vh && form.inputRect[0] >= 0 && form.inputRect[2] <= form.vw,
          `the rename input sits at ${form.inputRect} of ${form.vw}x${form.vh}`,
        );
        // Live preview and counter.
        await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'My corner shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
        const typed = await page.run(`(() => {
          const f = document.querySelector('#sheet .rename');
          return {
            count: f.querySelector('#rf-count').textContent.trim(),
            badge: f.querySelector('#rf-badge').textContent.trim(),
            name: f.querySelector('#rf-name').textContent,
            bank: f.querySelector('#rf-pname').classList.contains('bank'),
            custom: f.querySelector('#rf-badge').classList.contains('custom'),
          };
        })()`);
        expect(typed.count === '14/30' && typed.badge === 'Custom' && typed.custom && typed.name === 'My corner shop' && !typed.bank, `the typed preview reads ${JSON.stringify(typed)}`);
        await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = ''; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
        const cleared = await page.run(`(() => {
          const f = document.querySelector('#sheet .rename');
          return { count: f.querySelector('#rf-count').textContent.trim(), badge: f.querySelector('#rf-badge').textContent.trim(), name: f.querySelector('#rf-name').textContent };
        })()`);
        expect(cleared.count === '0/30' && cleared.badge === 'Bank name' && cleared.name === 'Quickdish.example', `the empty preview reads ${JSON.stringify(cleared)}`);
        // Cancel leaves the title and the sheet as they were.
        await page.run(`[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`);
        await settleSheet(page);
        const after = await page.run(`(() => {
          const s = document.getElementById('sheet');
          return {
            open: !s.hidden,
            form: !!s.querySelector('.rename')?.offsetParent,
            title: document.getElementById('sheet-title').textContent,
            focusTitle: document.activeElement === s.querySelector('.title-edit'),
            expanded: s.querySelector('.title-edit').getAttribute('aria-expanded'),
          };
        })()`);
        expect(after.open && !after.form && after.title === 'Quickdish.example' && after.focusTitle, `Cancel left ${JSON.stringify(after)}`);
        expect(after.expanded === 'false', `the title control still says it is expanded: ${after.expanded}`);
        // The chooser and the rename field fold each other away.
        await openRename(page);
        await page.run(`document.querySelector('#sheet .cat-card').click()`);
        await page.until(
          `document.querySelector('#sheet .cat-exp').classList.contains('open') && !document.querySelector('#sheet .rename')?.offsetParent`,
          'the chooser in place of rename',
        );
        await settleSheet(page);
        let swapped = await page.run(`(() => ({
          chooser: document.querySelector('#sheet .cat-exp').classList.contains('open'),
          rename: !!document.querySelector('#sheet .rename')?.offsetParent,
          cardExpanded: document.querySelector('#sheet .cat-card').getAttribute('aria-expanded'),
        }))()`);
        expect(swapped.chooser && !swapped.rename && swapped.cardExpanded === 'true', `opening the chooser left ${JSON.stringify(swapped)}`);
        await openRename(page);
        swapped = await page.run(`(() => ({
          chooser: document.querySelector('#sheet .cat-exp').classList.contains('open'),
          rename: !!document.querySelector('#sheet .rename')?.offsetParent,
          titleExpanded: document.querySelector('#sheet .title-edit').getAttribute('aria-expanded'),
          close: document.querySelector('#sheet .shut').getBoundingClientRect().bottom,
        }))()`);
        expect(swapped.rename && !swapped.chooser && swapped.titleExpanded === 'true', `opening rename left ${JSON.stringify(swapped)}`);
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet saves a rename and returns focus to the title control with an announcement', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'My Shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'My Shop' && !document.querySelector('#sheet .rename')?.offsetParent`, 'the renamed title');
      await settleSheet(page);
      const saved = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const toggle = sheet.querySelector('.title-edit');
        const bankline = sheet.querySelector('.bankline');
        const toast = document.getElementById('toast');
        return {
          title: document.getElementById('sheet-title').textContent,
          focusTitle: document.activeElement === toggle,
          label: toggle.getAttribute('aria-label'),
          expanded: toggle.getAttribute('aria-expanded'),
          banklineShown: !!bankline && !!bankline.offsetParent,
          bankline: bankline && bankline.textContent.trim(),
          toastOn: toast.classList.contains('on'),
          toast: toast.textContent.trim(),
          open: !sheet.hidden,
        };
      })()`);
      expect(saved.title === 'My Shop' && saved.open, `the rename left ${JSON.stringify(saved)}`);
      expect(saved.focusTitle, 'focus did not return to the title control after saving');
      expect(saved.expanded === 'false', `the title control still says expanded: ${saved.expanded}`);
      expect(/My Shop/.test(saved.label || ''), `the title control label is ${JSON.stringify(saved.label)}`);
      expect(saved.banklineShown && saved.bankline.includes('Bank name') && saved.bankline.includes('Quickdish.example'), `the bank name line reads ${JSON.stringify(saved.bankline)}`);
      expect(saved.toastOn && /Renamed for every Quickdish\.example purchase/.test(saved.toast), `the announcement reads ${JSON.stringify(saved.toast)}`);
      // Reopening shows the custom name; restoring the bank's name clears it.
      await openRename(page);
      const reopened = await page.run(`(() => {
        const f = document.querySelector('#sheet .rename');
        return { value: f.querySelector('#rename-input').value, count: f.querySelector('#rf-count').textContent.trim(), badge: f.querySelector('#rf-badge').textContent.trim() };
      })()`);
      expect(reopened.value === 'My Shop' && reopened.count === '7/30' && reopened.badge === 'Custom', `reopening shows ${JSON.stringify(reopened)}`);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = ''; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Quickdish.example' && !document.querySelector('#sheet .rename')?.offsetParent`, 'the bank name restored');
      await settleSheet(page);
      const restored = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const toast = document.getElementById('toast');
        return {
          title: document.getElementById('sheet-title').textContent,
          focusTitle: document.activeElement === sheet.querySelector('.title-edit'),
          bankline: !!sheet.querySelector('.bankline')?.offsetParent,
          toast: toast.textContent.trim(),
        };
      })()`);
      expect(restored.title === 'Quickdish.example' && !restored.bankline, `restoring left ${JSON.stringify(restored)}`);
      expect(restored.focusTitle, 'focus did not return to the title control after restoring');
      expect(/Bank name restored/.test(restored.toast), `the restore announcement reads ${JSON.stringify(restored.toast)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a rename failure inline and keeps the typed name', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`(() => {
        const ask = window.fetch;
        window.__failRename = true;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (window.__failRename && url.includes('/api/merchants')) {
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Draft shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`(() => { const a = document.querySelector('#sheet .rename [role=alert]'); return !!a && !a.hidden && a.textContent.trim().length > 0; })()`, 'the rename error');
      const failed = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const form = sheet.querySelector('.rename');
        const input = form.querySelector('#rename-input');
        const alert = form.querySelector('[role=alert]');
        const described = (input.getAttribute('aria-describedby') || '').split(/\\s+/);
        return {
          sheetOpen: !sheet.hidden,
          formOpen: !!form.offsetParent,
          value: input.value,
          alertText: alert.textContent.trim(),
          alertRole: alert.getAttribute('role'),
          alertId: alert.id,
          described: !!alert.id && described.includes(alert.id),
          invalid: input.getAttribute('aria-invalid'),
          focusInput: document.activeElement === input,
          title: document.getElementById('sheet-title').textContent,
          enabled: !input.disabled && !form.querySelector('button[type=submit]').disabled,
        };
      })()`);
      expect(failed.sheetOpen && failed.formOpen, 'the rename failure closed the sheet or form');
      expect(failed.value === 'Draft shop', `the typed name was lost: ${JSON.stringify(failed.value)}`);
      expect(failed.alertText.length > 0 && failed.alertRole === 'alert', `the inline alert reads ${JSON.stringify(failed.alertText)}`);
      expect(failed.described, 'the rename field is not described by its alert');
      expect(failed.invalid === 'true', `the rename field aria-invalid is ${failed.invalid}`);
      expect(failed.focusInput, 'focus did not stay on the rename field');
      expect(failed.title === 'Quickdish.example', `the title changed on failure to ${failed.title}`);
      expect(failed.enabled, 'the rename field or Save stayed disabled after the failure');
      // Typing again clears the error and the next save succeeds.
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Draft shop 2'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const cleared = await page.run(`(() => {
        const a = document.querySelector('#sheet .rename [role=alert]');
        const i = document.querySelector('#sheet #rename-input');
        return { shown: !!a && !a.hidden && a.textContent.trim().length > 0, invalid: i.getAttribute('aria-invalid') };
      })()`);
      expect(!cleared.shown && !cleared.invalid, `typing did not clear the rename error: ${JSON.stringify(cleared)}`);
      await page.run(`window.__failRename = false`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Draft shop 2' && !document.querySelector('#sheet .rename')?.offsetParent`, 'the saved draft');
      await page.settled();
      await finished(page);
    });
  });

  await withState('categorised', '', async (dev) => {
    await check('the purchase sheet labels categories from your choice, the merchant default, the bank and none', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const seenDots = {};
      const show = async (name) => {
        await openPurchaseSheet(page, name);
      };
      const hide = async () => {
        await closePurchaseSheet(page);
        await page.settled();
      };

      await show('Corner Shop');
      let card = await catCard(page);
      expect(card.name === 'Specialist kitchenware & tools' && card.src === 'own' && card.label === 'Your choice', `the own-choice card reads ${JSON.stringify(card)}`);
      expect(card.wide <= 0, `the long category name overflows the card by ${card.wide}px`);
      seenDots.own = card.dot;
      await openChooser(page);
      const ownPanel = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const uncat = panel.querySelector('.pin-opt[data-key="uncat"]');
        const reset = panel.querySelector('.pin-opt[data-key="reset"]');
        const pressed = [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')];
        return {
          uncatOn: uncat && uncat.getAttribute('aria-pressed') === 'true',
          resetShown: !!reset && !!reset.offsetParent,
          resetLabel: reset && reset.querySelector('.plbl').textContent,
          resetAria: reset && reset.getAttribute('aria-label'),
          pressed: pressed.map((b) => b.querySelector('.lbl').textContent),
          focusPressed: document.activeElement === pressed[0],
        };
      })()`);
      expect(!ownPanel.uncatOn, 'an own choice shows Uncategorised as chosen');
      expect(ownPanel.resetShown && ownPanel.resetLabel === 'Use the bank’s category', `without a merchant default the reset row reads ${JSON.stringify(ownPanel)}`);
      expect(/Use the bank’s category/.test(ownPanel.resetAria || ''), `the reset row is labelled ${ownPanel.resetAria}`);
      expect(ownPanel.pressed.length === 1 && ownPanel.pressed[0] === 'Specialist kitchenware & tools', `the own-choice tile is ${JSON.stringify(ownPanel.pressed)}`);
      await hide();

      await show('The Old Town Artisanal Grocery');
      card = await catCard(page);
      expect(card.name === 'Household & cleaning' && card.src === 'merchant' && card.label === 'Merchant default', `the merchant-default card reads ${JSON.stringify(card)}`);
      seenDots.merchant = card.dot;
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      const merchantPanel = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const uncat = panel.querySelector('.pin-opt[data-key="uncat"]');
        const reset = panel.querySelector('.pin-opt[data-key="reset"]');
        const nodef = panel.querySelector('.pin-opt[data-key="nodef"]');
        const pressed = [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')];
        return {
          uncatHidden: !uncat || !uncat.offsetParent,
          resetHidden: !reset || !reset.offsetParent,
          nodefShown: !!nodef && !!nodef.offsetParent,
          nodefLabel: nodef && nodef.querySelector('.plbl').textContent,
          nodefAria: nodef && nodef.getAttribute('aria-label'),
          pressed: pressed.map((b) => b.querySelector('.lbl').textContent),
          focusPressed: document.activeElement === pressed[0],
        };
      })()`);
      expect(merchantPanel.uncatHidden, 'Uncategorised is shown in the every-purchase scope');
      expect(merchantPanel.resetHidden, 'a reset row is shown when the merchant default is in force');
      expect(merchantPanel.nodefShown && merchantPanel.nodefLabel === 'No default', `the No default row reads ${JSON.stringify(merchantPanel)}`);
      expect(/Remove the default for every Pantry Lane purchase/.test(merchantPanel.nodefAria || ''), `the No default row is labelled ${merchantPanel.nodefAria}`);
      expect(merchantPanel.pressed.length === 1 && merchantPanel.pressed[0] === 'Household & cleaning', `the default tile is ${JSON.stringify(merchantPanel.pressed)}`);
      expect(merchantPanel.focusPressed, 'the chooser did not focus the tile in force on opening');
      await hide();

      await show('Harbour Cafe');
      card = await catCard(page);
      expect(card.name === 'Uncategorised' && card.src === 'ownNone' && card.label === 'Your choice', `the explicitly uncategorised card reads ${JSON.stringify(card)}`);
      seenDots.ownNone = card.dot;
      await openChooser(page);
      const uncatPanel = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const uncat = panel.querySelector('.pin-opt[data-key="uncat"]');
        const pressed = [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')];
        return {
          uncatOn: uncat && uncat.getAttribute('aria-pressed') === 'true',
          focusUncat: document.activeElement === uncat,
          pressed: pressed.length,
        };
      })()`);
      expect(uncatPanel.uncatOn && uncatPanel.focusUncat, 'opening the chooser for an explicitly uncategorised purchase did not focus Uncategorised');
      expect(uncatPanel.pressed === 0, 'an explicit uncategorised purchase shows a category tile pressed');
      await hide();

      await show('TIDEWATER');
      card = await catCard(page);
      expect(card.name === 'Bills & utilities' && card.src === 'bank' && card.label === 'From the bank', `the bank-category card reads ${JSON.stringify(card)}`);
      seenDots.bank = card.dot;
      await hide();

      await show('Roaming Data Store Trip*Bundle');
      card = await catCard(page);
      expect(card.name === 'Uncategorised' && card.src === 'none' && card.label === 'Not set', `the unset card reads ${JSON.stringify(card)}`);
      seenDots.none = card.dot;
      const icon = await page.run(`(() => {
        const box = document.querySelector('#sheet .cat-card .cat-ic');
        const b = box.getBoundingClientRect(), s = box.querySelector('svg').getBoundingClientRect();
        return { box: [b.left, b.top, b.width, b.height], svg: [s.left, s.top, s.width, s.height], dashed: /stroke-dasharray/.test(box.querySelector('svg').outerHTML) };
      })()`);
      expect(icon.dashed, 'the unset card does not use the dashed uncategorised icon');
      expect(centredIn(icon.box, icon.svg), `the unset card icon sits at ${icon.svg} in ${icon.box}`);
      await hide();
      expect(
        seenDots.own !== seenDots.merchant && seenDots.own !== seenDots.none && seenDots.merchant !== seenDots.none && seenDots.bank === seenDots.none,
        `the source dots read ${JSON.stringify(seenDots)}`,
      );
      await finished(page);
    });
  });

  await withState('categorised', '', async (dev) => {
    await check('the purchase sheet offers Automatic with the merchant default and No default when it is set', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Give the merchant-default purchase a choice of its own, so both rows of the chooser apply.
      const seeded = await page.run(`(async () => {
        const page = await (await fetch('/api/period?ago=0')).json();
        const p = page.period.days.flatMap((d) => d.purchases).find((x) => x.name === 'The Old Town Artisanal Grocery');
        const groceries = page.categories.find((c) => c.name === 'Groceries');
        const household = page.categories.find((c) => c.name === 'Household & cleaning');
        const r = await fetch('/api/purchases/' + p.id + '/category', {
          method: 'PUT', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ merchant: false, categoryId: groceries.id }),
        });
        return [r.status, await r.json(), household.id];
      })()`);
      expect(seeded[0] === 200 && seeded[1].ownCategory === true && seeded[1].merchantCategoryId === seeded[2], `seeding the own choice answered ${JSON.stringify(seeded)}`);
      await page.run(`budget.reread()`);
      await page.settled();
      await page.until(`!!byText_('.list button.buy', 'The Old Town Artisanal Grocery')`, 'the refresh');
      await openPurchaseSheet(page, 'The Old Town Artisanal Grocery');
      let card = await catCard(page);
      expect(card.src === 'own' && card.label === 'Your choice', `the own-choice card reads ${JSON.stringify(card)}`);
      await openChooser(page);
      const pins = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const reset = panel.querySelector('.pin-opt[data-key="reset"]');
        return {
          resetShown: !!reset && !!reset.offsetParent,
          label: reset && reset.querySelector('.plbl').textContent,
          trail: reset && reset.querySelector('.ptrail')?.textContent || '',
          aria: reset && reset.getAttribute('aria-label'),
          focus: document.activeElement === [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')][0],
        };
      })()`);
      expect(pins.resetShown && pins.label === 'Automatic' && pins.trail === 'Household & cleaning', `the Automatic row reads ${JSON.stringify(pins)}`);
      expect(/Follow automatic/.test(pins.aria || '') && /Household & cleaning/.test(pins.aria || ''), `the Automatic row is labelled ${pins.aria}`);
      expect(pins.focus, 'the chooser did not focus the chosen tile');
      await page.run(`document.querySelector('#sheet .pin-opt[data-key="reset"]').click()`);
      await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'merchant'`, 'the category following the default');
      await settleSheet(page);
      card = await catCard(page);
      expect(card.name === 'Household & cleaning' && card.src === 'merchant' && card.label === 'Merchant default', `after Automatic the card reads ${JSON.stringify(card)}`);
      const toast = await page.run(`document.getElementById('toast').textContent.trim()`);
      expect(/Follows Household & cleaning/.test(toast), `the Automatic announcement reads ${JSON.stringify(toast)}`);
      // In the every-purchase scope, removing the default falls back to the bank.
      await page.run(`(() => { const r = document.querySelector('#sheet .scope-seg input[value="merchant"]'); r.click(); })()`);
      await page.until(`!!document.querySelector('#sheet .pin-opt[data-key="nodef"]')?.offsetParent`, 'the No default row');
      await settleSheet(page);
      await page.run(`document.querySelector('#sheet .pin-opt[data-key="nodef"]').click()`);
      await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'bank'`, 'the bank category after removing the default');
      await settleSheet(page);
      card = await catCard(page);
      expect(card.src === 'bank' && card.label === 'From the bank', `after No default the card reads ${JSON.stringify(card)}`);
      const removed = await page.run(`(() => ({
        toast: document.getElementById('toast').textContent.trim(),
        nodef: !!document.querySelector('#sheet .pin-opt[data-key="nodef"]')?.offsetParent,
        pressed: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].length,
        focusSearch: document.activeElement === document.querySelector('#sheet #cat-search'),
      }))()`);
      expect(/Default removed/.test(removed.toast), `the No default announcement reads ${JSON.stringify(removed.toast)}`);
      expect(!removed.nodef && removed.pressed === 0 && removed.focusSearch, `after removing the default ${JSON.stringify(removed)}`);
      await finished(page);
    });
  });

  await withState('categorised', '', async (dev) => {
    await check('the purchase sheet does not contradict the merchant default when the chosen category equals it', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const seeded = await page.run(`(async () => {
        const page = await (await fetch('/api/period?ago=0')).json();
        const p = page.period.days.flatMap((d) => d.purchases).find((x) => x.name === 'The Old Town Artisanal Grocery');
        const r = await fetch('/api/purchases/' + p.id + '/category', {
          method: 'PUT', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ merchant: false, categoryId: p.merchantCategoryId }),
        });
        return [r.status, await r.json()];
      })()`);
      expect(seeded[0] === 200 && seeded[1].ownCategory === true && seeded[1].categoryId === seeded[1].merchantCategoryId, `seeding an own choice equal to the default answered ${JSON.stringify(seeded)}`);
      await page.run(`budget.reread()`);
      await page.settled();
      await page.until(`!!byText_('.list button.buy', 'The Old Town Artisanal Grocery')`, 'the refresh');
      await openPurchaseSheet(page, 'The Old Town Artisanal Grocery');
      const card = await catCard(page);
      expect(card.src === 'merchant' && card.label === 'Merchant default', `a chosen category equal to the default reads ${JSON.stringify(card)}`);
      await openChooser(page);
      const panel = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const reset = panel.querySelector('.pin-opt[data-key="reset"]');
        const pressed = [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')];
        return { resetShown: !!reset && !!reset.offsetParent, pressed: pressed.map((b) => b.querySelector('.lbl').textContent) };
      })()`);
      expect(!panel.resetShown, 'the chooser shows the reset row while the default is in force');
      expect(panel.pressed.length === 1 && panel.pressed[0] === 'Household & cleaning', `the tiles pressed are ${JSON.stringify(panel.pressed)}`);
      await finished(page);
    });
  });

  for (const [width, height] of [[390, 844], [360, 640]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet switches to every purchase for a long merchant name at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
        await openChooser(page);
        const scope = await page.run(`(() => {
          const seg = document.querySelector('#sheet .scope-seg');
          const labels = [...seg.querySelectorAll('label')];
          const spans = labels.map((l) => l.querySelector('span'));
          const full = 'Every Roaming Data Store Trip*Bundle';
          return {
            names: spans.map((s) => s.textContent),
            heights: labels.map((l) => l.getBoundingClientRect().height),
            widths: labels.map((l) => l.getBoundingClientRect().width),
            clipped: spans.map((s) => s.scrollWidth > s.clientWidth + 1),
            ellipsis: spans.map((s) => getComputedStyle(s).textOverflow),
            titles: labels.map((l) => l.getAttribute('title') || ''),
            segWide: seg.scrollWidth - seg.clientWidth,
            panelWide: document.querySelector('#sheet .cat-panel').scrollWidth - document.querySelector('#sheet .cat-panel').clientWidth,
            full: full,
            pressed: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].length,
            focusSearch: document.activeElement === document.querySelector('#sheet #cat-search'),
          };
        })()`);
        expect(scope.names[0] === 'This purchase' && scope.names[1] === 'Every Roaming Data Store Trip*Bundle', `scope labels read ${JSON.stringify(scope.names)}`);
        expect(scope.heights.every((h) => h >= 44 && Math.abs(h - 44) <= 1), `scope labels are ${scope.heights}px tall, not 44`);
        expect(Math.abs(scope.widths[0] - scope.widths[1]) <= 1, `scope label widths are ${scope.widths}, not equal`);
        expect(scope.clipped[1] && scope.ellipsis[1] === 'ellipsis', `the long merchant label is not ellipsised: ${JSON.stringify(scope)}`);
        expect(scope.titles[1].includes('Roaming Data Store Trip*Bundle'), `the long scope label title is ${JSON.stringify(scope.titles[1])}`);
        expect(scope.segWide <= 0 && scope.panelWide <= 0, `the long merchant name distorts the switch: seg ${scope.segWide}, panel ${scope.panelWide}`);
        expect(scope.pressed === 0 && scope.focusSearch, `opening with nothing selected should focus search: ${JSON.stringify(scope)}`);
        // Switch to every purchase from this merchant, then choose a category as its default.
        await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
        await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
        await settleSheet(page);
        const switched = await page.run(`(() => ({
          i: getComputedStyle(document.querySelector('#sheet .scope-seg')).getPropertyValue('--i').trim(),
          pressed: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].length,
          focusSearch: document.activeElement === document.querySelector('#sheet #cat-search'),
        }))()`);
        expect(switched.i === '1' && switched.pressed === 0 && switched.focusSearch, `after switching scope ${JSON.stringify(switched)}`);
        await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
        await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'merchant'`, 'the merchant default saved');
        await settleSheet(page);
        const after = await page.run(`(() => {
          const card = document.querySelector('#sheet .cat-card');
          const toast = document.getElementById('toast').textContent.trim();
          const chosen = [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent);
          return {
            name: card.querySelector('.cat-name').textContent,
            src: card.querySelector('.cat-src').textContent.trim(),
            toast,
            chosen,
            focusChosen: document.activeElement === [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')][0],
            nodef: !!document.querySelector('#sheet .pin-opt[data-key="nodef"]')?.offsetParent,
          };
        })()`);
        expect(after.name === 'Eating out' && after.src === 'Merchant default' && after.chosen.length === 1 && after.chosen[0] === 'Eating out', `the merchant default reads ${JSON.stringify(after)}`);
        expect(/Default saved/.test(after.toast), `the merchant default announcement reads ${JSON.stringify(after.toast)}`);
        expect(after.focusChosen && after.nodef, `after saving the default ${JSON.stringify(after)}`);
        // Remove the default: it falls back to the bank's category.
        await page.run(`document.querySelector('#sheet .pin-opt[data-key="nodef"]').click()`);
        await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'none'`, 'the default removed');
        await settleSheet(page);
        const gone = await page.run(`(() => ({
          toast: document.getElementById('toast').textContent.trim(),
          nodef: !!document.querySelector('#sheet .pin-opt[data-key="nodef"]')?.offsetParent,
          focusSearch: document.activeElement === document.querySelector('#sheet #cat-search'),
        }))()`);
        expect(/Default removed/.test(gone.toast), `the default removal announcement reads ${JSON.stringify(gone.toast)}`);
        expect(!gone.nodef && gone.focusSearch, `after removing the default ${JSON.stringify(gone)}`);
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet expands the category chooser in place with animation and settles at once under reduced motion', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      const sample = async (p) => {
        await p.run(`document.querySelector('#sheet .cat-card').click()`);
        return p.run(`new Promise((done) => {
          const exp = document.querySelector('#sheet .cat-exp');
          const heights = [];
          const start = performance.now();
          const tick = () => {
            heights.push(exp.getBoundingClientRect().height);
            if (performance.now() - start < 500) requestAnimationFrame(tick);
            else done({ heights, open: exp.classList.contains('open'), inert: !!exp.querySelector('.cat-exp-in').hasAttribute('inert'), duration: getComputedStyle(exp).transitionDuration });
          };
          requestAnimationFrame(tick);
        })`);
      };
      const moving = await sample(page);
      const top = Math.max(...moving.heights);
      const between = moving.heights.filter((h) => h > 1 && h < top - 1).length;
      expect(moving.open && !moving.inert, 'the chooser did not open or stayed inert');
      expect(top > 50, `the open chooser is only ${top}px tall`);
      expect(between >= 2, `the chooser jumped open without animating: ${moving.heights.map((h) => Math.round(h)).join(', ')}`);
      expect(!/^0s/.test(moving.duration), `the chooser has no transition duration: ${moving.duration}`);
      await settleSheet(page);
      await page.run(`document.querySelector('#sheet .cat-card').click()`);
      const closing = await page.run(`new Promise((done) => {
        const exp = document.querySelector('#sheet .cat-exp');
        const heights = [];
        const start = performance.now();
        const tick = () => {
          heights.push(exp.getBoundingClientRect().height);
          if (performance.now() - start < 500) requestAnimationFrame(tick);
          else done({ heights, open: exp.classList.contains('open'), inert: !!exp.querySelector('.cat-exp-in').hasAttribute('inert') });
        };
        requestAnimationFrame(tick);
      })`);
      const ctop = Math.max(...closing.heights);
      const cbetween = closing.heights.filter((h) => h > 1 && h < ctop - 1).length;
      expect(!closing.open && closing.inert, 'the chooser did not close or stayed interactive');
      expect(ctop > 50 && cbetween >= 2, `the chooser jumped shut without animating: ${closing.heights.map((h) => Math.round(h)).join(', ')}`);
      await settleSheet(page);
      await finished(page);

      const still = await openReduced(dev, phone, false);
      await still.settled();
      await openPurchaseSheet(still, 'Corner Grocer');
      const reduced = await sample(still);
      const rtop = Math.max(...reduced.heights);
      expect(reduced.heights.every((h) => Math.abs(h - rtop) <= 1), `the reduced-motion chooser animated: ${reduced.heights.map((h) => Math.round(h)).join(', ')}`);
      expect(/^0s/.test(reduced.duration) || reduced.duration === '', `the reduced-motion chooser keeps a transition: ${reduced.duration}`);
      await still.run(`document.querySelector('#sheet .cat-card').click()`);
      const shutAtOnce = await still.run(`new Promise((done) => requestAnimationFrame(() => done(document.querySelector('#sheet .cat-exp').getBoundingClientRect().height)))`);
      expect(shutAtOnce <= 1, `the reduced-motion chooser took ${shutAtOnce}px to close`);
      await finished(still);
    });
  });

  for (const [width, height] of [[360, 640], [320, 568]]) {
    await withState('categorised', '', async (dev) => {
      await check(`the purchase sheet animates chooser pinned rows appearing and disappearing at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'The Old Town Artisanal Grocery');
        await openChooser(page);
        const geometry = (p) =>
          p.run(`(() => {
            const panel = document.querySelector('#sheet .cat-panel');
            const reset = panel.querySelector('.pin-opt[data-key="reset"]');
            const r = reset.getBoundingClientRect();
            return {
              pinned: panel.querySelector('.pinned').getBoundingClientRect().height,
              grid: panel.querySelector('.grid-wrap').getBoundingClientRect().top,
              shown: !!reset.offsetParent && !reset.hidden,
              height: r.height,
              width: r.width,
            };
          })()`);
        const sample = (p, trigger) =>
          p.run(`new Promise((done) => {
            const panel = document.querySelector('#sheet .cat-panel');
            const pinned = panel.querySelector('.pinned');
            const reset = panel.querySelector('.pin-opt[data-key="reset"]');
            const grid = panel.querySelector('.grid-wrap');
            const pick = [...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Groceries');
            const frames = [];
            const start = performance.now();
            let clicked = false;
            const tick = () => {
              if (!clicked && performance.now() - start > 60) { clicked = true; ${trigger} }
              const r = reset.getBoundingClientRect();
              frames.push({
                pinned: pinned.getBoundingClientRect().height,
                grid: grid.getBoundingClientRect().top,
                shown: !!reset.offsetParent && !reset.hidden && r.height > 0,
                height: r.height,
                width: r.width,
                opacity: parseFloat(getComputedStyle(reset).opacity),
              });
              if (performance.now() - start >= 900) done(frames);
              else requestAnimationFrame(tick);
            };
            requestAnimationFrame(tick);
          })`);
        const between = (frames, key, a, b) =>
          frames.filter((f) => f[key] > Math.min(a, b) + 0.5 && f[key] < Math.max(a, b) - 0.5).length;
        const faded = (frames) => frames.some((f) => f.shown && f.opacity > 0.02 && f.opacity < 0.98);

        const start = await geometry(page);
        expect(!start.shown && start.height <= 1, `the Automatic row shows before a category is picked: ${JSON.stringify(start)}`);
        const appear = await sample(page, 'pick.click();');
        await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'own'`, 'the chosen category');
        await settleSheet(page);
        const full = await geometry(page);
        expect(full.shown && full.height >= 44, `the Automatic row did not appear: ${JSON.stringify(full)}`);
        expect(
          appear.filter((f) => f.shown && f.height > 1 && f.height < full.height - 1).length >= 2,
          `the Automatic row jumped in without animating its height: ${appear.map((f) => (f.shown ? Math.round(f.height) : '-')).join(', ')}`,
        );
        expect(faded(appear), `the Automatic row did not fade in: ${appear.map((f) => f.opacity.toFixed(2)).join(', ')}`);
        const wrapped = full.pinned > start.pinned + 20;
        if (wrapped) {
          expect(
            between(appear, 'pinned', start.pinned, full.pinned) >= 2 && between(appear, 'grid', start.grid, full.grid) >= 2,
            `the grid jumped as the wrapped pinned row appeared: pinned ${appear.map((f) => Math.round(f.pinned)).join(', ')}; grid ${appear.map((f) => Math.round(f.grid)).join(', ')}`,
          );
        } else {
          expect(
            appear.filter((f) => f.shown && f.width > 1 && f.width < full.width - 1).length >= 2,
            `the side-by-side pinned rows snapped in width: ${appear.map((f) => (f.shown ? Math.round(f.width) : '-')).join(', ')}`,
          );
          expect(
            appear.every((f) => Math.abs(f.pinned - start.pinned) <= 1 && Math.abs(f.grid - start.grid) <= 1),
            `the pinned height or grid moved as a side-by-side row appeared: pinned ${appear.map((f) => Math.round(f.pinned)).join(', ')}, grid ${appear.map((f) => Math.round(f.grid)).join(', ')}`,
          );
        }

        const vanish = await sample(page, 'reset.click();');
        await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'merchant'`, 'the automatic category');
        await settleSheet(page);
        const after = await geometry(page);
        expect(!after.shown && after.height <= 1, `the Automatic row stayed after choosing it: ${JSON.stringify(after)}`);
        expect(
          vanish.filter((f) => f.shown && f.height > 1 && f.height < full.height - 1).length >= 2,
          `the Automatic row dropped out without animating its height: ${vanish.map((f) => (f.shown ? Math.round(f.height) : '-')).join(', ')}`,
        );
        expect(
          vanish.some((f) => f.shown && f.opacity > 0.02 && f.opacity < 0.98),
          `the Automatic row did not fade out: ${vanish.map((f) => f.opacity.toFixed(2)).join(', ')}`,
        );
        if (wrapped) {
          expect(
            between(vanish, 'pinned', full.pinned, start.pinned) >= 2 && between(vanish, 'grid', full.grid, start.grid) >= 2,
            `the grid jumped as the wrapped pinned row was removed: pinned ${vanish.map((f) => Math.round(f.pinned)).join(', ')}; grid ${vanish.map((f) => Math.round(f.grid)).join(', ')}`,
          );
        } else {
          expect(
            vanish.filter((f) => f.shown && f.width > 1 && f.width < full.width - 1).length >= 2,
            `the side-by-side pinned rows snapped in width: ${vanish.map((f) => (f.shown ? Math.round(f.width) : '-')).join(', ')}`,
          );
        }
        await finished(page);

        // Reduced motion keeps the rows still: they are there or gone in one frame.
        const still = await openReduced(dev, { width, height }, false);
        await still.settled();
        await openPurchaseSheet(still, 'The Old Town Artisanal Grocery');
        await openChooser(still);
        const stillStart = await geometry(still);
        const stillAppear = await sample(still, 'pick.click();');
        await still.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'own'`, 'the chosen category');
        await settleSheet(still);
        const stillFull = await geometry(still);
        expect(stillFull.shown && stillFull.height >= 44, `the reduced-motion Automatic row did not appear: ${JSON.stringify(stillFull)}`);
        expect(
          stillAppear.every((f) => !f.shown || (Math.abs(f.height - stillFull.height) <= 1 && Math.abs(f.width - stillFull.width) <= 1 && f.opacity >= 0.99)),
          `the reduced-motion Automatic row animated in: ${stillAppear.filter((f) => f.shown).map((f) => `${Math.round(f.height)}x${Math.round(f.width)}@${f.opacity.toFixed(2)}`).join(', ')}`,
        );
        expect(
          stillAppear.some((f) => f.shown && Math.abs(f.height - stillFull.height) <= 1),
          'the reduced-motion Automatic row never showed at full size',
        );
        expect(
          between(stillAppear, 'pinned', stillStart.pinned, stillFull.pinned) === 0 && between(stillAppear, 'grid', stillStart.grid, stillFull.grid) === 0,
          `the reduced-motion pinned strip animated: pinned ${stillAppear.map((f) => Math.round(f.pinned)).join(', ')}; grid ${stillAppear.map((f) => Math.round(f.grid)).join(', ')}`,
        );
        const stillVanish = await sample(still, 'reset.click();');
        await still.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'merchant'`, 'the automatic category');
        await settleSheet(still);
        expect(
          stillVanish.every((f) => !f.shown || (Math.abs(f.height - stillFull.height) <= 1 && Math.abs(f.width - stillFull.width) <= 1 && f.opacity >= 0.99)),
          `the reduced-motion Automatic row animated out: ${stillVanish.filter((f) => f.shown).map((f) => `${Math.round(f.height)}x${Math.round(f.width)}@${f.opacity.toFixed(2)}`).join(', ')}`,
        );
        expect(
          between(stillVanish, 'pinned', stillFull.pinned, stillStart.pinned) === 0 && between(stillVanish, 'grid', stillFull.grid, stillStart.grid) === 0,
          `the reduced-motion pinned strip animated: pinned ${stillVanish.map((f) => Math.round(f.pinned)).join(', ')}; grid ${stillVanish.map((f) => Math.round(f.grid)).join(', ')}`,
        );
        const stillAfter = await geometry(still);
        expect(!stillAfter.shown && stillAfter.height <= 1, `the reduced-motion Automatic row stayed: ${JSON.stringify(stillAfter)}`);
        await finished(still);
      });
    });
  }

  for (const [width, height] of [[360, 640], [390, 844]]) {
    await withState('details', '', async (dev) => {
      await check(`the purchase sheet opens and folds the rename field with the panel height animating at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Corner Grocer');
        const panelHeight = () => page.run(`document.querySelector('#sheet .panel').getBoundingClientRect().height`);
        const sample = (trigger, { ms = 650, stop = 'false' } = {}) =>
          page.run(`new Promise((done) => {
            const panel = document.querySelector('#sheet .panel');
            const form = document.querySelector('#sheet .rename');
            const frames = [];
            const start = performance.now();
            ${trigger}
            const tick = () => {
              const r = form.getBoundingClientRect();
              const style = getComputedStyle(form);
              frames.push({
                h: panel.getBoundingClientRect().height,
                shown: !!form.offsetParent && r.height > 0,
                opacity: parseFloat(style.opacity),
                transform: style.transform,
              });
              if ((${stop}) || performance.now() - start >= ${ms}) done(frames);
              else requestAnimationFrame(tick);
            };
            requestAnimationFrame(tick);
          })`);
        const between = (frames, a, b) =>
          frames.filter((f) => f.h > Math.min(a, b) + 1 && f.h < Math.max(a, b) - 1).length;
        const faded = (frames) => frames.some((f) => f.shown && f.opacity > 0.02 && f.opacity < 0.98);
        const closedBase = await panelHeight();
        const opening = await sample(`document.querySelector('#sheet .title-edit').click()`);
        await settleSheet(page);
        const openHeight = await panelHeight();
        expect(openHeight > closedBase + 20, `opening rename did not grow the panel: ${closedBase} -> ${openHeight}`);
        expect(between(opening, closedBase, openHeight) >= 2, `the panel jumped open without animating: ${opening.map((f) => Math.round(f.h)).join(', ')}`);
        expect(faded(opening), `the rename form did not fade in: ${opening.map((f) => f.opacity.toFixed(2)).join(', ')}`);
        expect(opening.some((f) => f.shown && f.transform !== 'none'), 'the rename form did not move in');

        // Cancel folds the form and the panel back together.
        const canceling = await sample(
          `[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`,
          { ms: 1200, stop: 'form.hidden' },
        );
        await settleSheet(page);
        const closed = await panelHeight();
        expect(closed < openHeight - 20, `cancelling rename did not shrink the panel: ${openHeight} -> ${closed}`);
        expect(between(canceling, openHeight, closed) >= 2, `the panel jumped shut on Cancel: ${canceling.map((f) => Math.round(f.h)).join(', ')}`);
        expect(canceling.some((f) => f.shown), 'the rename form vanished before folding shut');
        expect(faded(canceling), `the rename form did not fade out: ${canceling.map((f) => f.opacity.toFixed(2)).join(', ')}`);

        // Save folds it the same way when the server accepts the new name.
        await openRename(page);
        const openForSave = await panelHeight();
        const saving = await sample(
          `(() => {
            const input = document.querySelector('#sheet #rename-input');
            input.value = 'Corner Grocer Deli';
            input.dispatchEvent(new Event('input', { bubbles: true }));
            document.querySelector('#sheet .rename button[type=submit]').click();
          })()`,
          { ms: 4000, stop: 'form.hidden' },
        );
        await settleSheet(page);
        const savedClosed = await panelHeight();
        expect(savedClosed < openForSave - 20, `saving rename did not shrink the panel: ${openForSave} -> ${savedClosed}`);
        expect(between(saving, openForSave, savedClosed) >= 2, `the panel jumped shut on Save: ${saving.map((f) => Math.round(f.h)).join(', ')}`);
        expect(saving.some((f) => f.shown) && faded(saving), 'the rename form did not fade out on Save');
        expect((await page.run(`document.getElementById('sheet-title').textContent`)) === 'Corner Grocer Deli', 'the saved name did not reach the title');
        await finished(page);

        // Reduced motion folds at once, in both directions.
        const still = await openReduced(dev, { width, height }, false);
        await still.settled();
        await openPurchaseSheet(still, 'Corner Grocer');
        const stillPanel = () => still.run(`document.querySelector('#sheet .panel').getBoundingClientRect().height`);
        const sampleStill = (trigger, { ms = 100, stop = 'false' } = {}) =>
          still.run(`new Promise((done) => {
            const panel = document.querySelector('#sheet .panel');
            const form = document.querySelector('#sheet .rename');
            const frames = [];
            const start = performance.now();
            ${trigger}
            const tick = () => {
              const r = form.getBoundingClientRect();
              const style = getComputedStyle(form);
              frames.push({
                h: panel.getBoundingClientRect().height,
                shown: !!form.offsetParent && r.height > 0,
                opacity: parseFloat(style.opacity),
              });
              if ((${stop}) || performance.now() - start >= ${ms}) done(frames);
              else requestAnimationFrame(tick);
            };
            requestAnimationFrame(tick);
          })`);
        const stillBase = await stillPanel();
        const stillOpen = await sampleStill(`document.querySelector('#sheet .title-edit').click()`);
        await settleSheet(still);
        const stillTop = await stillPanel();
        expect(stillTop > stillBase + 20, `the reduced-motion rename did not open: ${stillBase} -> ${stillTop}`);
        expect(stillOpen.every((f) => Math.abs(f.h - stillTop) <= 1), `the reduced-motion rename animated open: ${stillOpen.map((f) => Math.round(f.h)).join(', ')}`);
        expect(stillOpen.some((f) => f.shown && f.opacity >= 0.99), 'the reduced-motion rename form did not show at once');
        const stillClose = await sampleStill(
          `[...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click()`,
          { ms: 500, stop: 'form.hidden' },
        );
        await settleSheet(still);
        const stillClosed = await stillPanel();
        expect(Math.abs(stillClosed - stillBase) <= 1, `the reduced-motion rename left the panel at ${stillClosed}, not ${stillBase}`);
        expect(stillClose.every((f) => Math.abs(f.h - stillBase) <= 1), `the reduced-motion rename animated shut: ${stillClose.map((f) => Math.round(f.h)).join(', ')}`);
        expect(!(await still.run(`!!document.querySelector('#sheet .rename')?.offsetParent`)), 'the reduced-motion rename form stayed open');
        await finished(still);
      });
    });
  }

  await withState('categorised', '', async (dev) => {
    await check('the purchase sheet filters categories by search with a clear button and a no-match state', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Shop');
      await openChooser(page);
      const all = await visibleCats(page);
      expect(all.length === 40, `the chooser lists ${all.length} categories, not 40`);
      await page.run(`(() => { const i = document.querySelector('#sheet #cat-search'); i.value = 'eat'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const eating = await visibleCats(page);
      expect(eating.length > 0 && eating.every((n) => /eat/i.test(n)) && eating.includes('Eating out'), `searching “eat” shows ${JSON.stringify(eating)}`);
      expect(eating.length < all.length, 'searching “eat” did not hide any categories');
      const clearShown = await page.run(`(() => { const b = document.querySelector('#sheet .search-clear'); return !!b && !b.hidden && !!b.offsetParent; })()`);
      expect(clearShown, 'the search clear button is not shown while searching');
      await page.run(`(() => { const i = document.querySelector('#sheet #cat-search'); i.value = 'zzzz'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const none = await page.run(`(() => {
        const hit = document.querySelector('#sheet .cat-grid .no-hit');
        const btn = hit && hit.querySelector('button');
        return {
          visible: [...document.querySelectorAll('#sheet .cat-opt')].filter((b) => !b.hidden).length,
          text: hit && hit.textContent.trim(),
          button: btn && btn.textContent.trim(),
          buttonShown: !!btn && !!btn.offsetParent,
          uncat: !!document.querySelector('#sheet .pin-opt[data-key="uncat"]')?.offsetParent,
        };
      })()`);
      expect(none.visible === 0 && none.buttonShown && /No categories match/.test(none.text) && none.button === 'Clear search', `the no-match state reads ${JSON.stringify(none)}`);
      expect(none.uncat, 'the pinned Uncategorised row is not reachable in the no-match state');
      // Clear search from the no-match state restores the grid and focuses the field.
      await page.run(`document.querySelector('#sheet .cat-grid .no-hit button').click()`);
      const cleared = await page.run(`(() => ({
        value: document.querySelector('#sheet #cat-search').value,
        focus: document.activeElement === document.querySelector('#sheet #cat-search'),
        hit: !!document.querySelector('#sheet .cat-grid .no-hit') && !document.querySelector('#sheet .cat-grid .no-hit').hidden,
        visible: [...document.querySelectorAll('#sheet .cat-opt')].filter((b) => !b.hidden).length,
        clearShown: !document.querySelector('#sheet .search-clear').hidden,
      }))()`);
      expect(cleared.value === '' && cleared.focus && !cleared.hit && cleared.visible === 40 && !cleared.clearShown, `clearing from no-match left ${JSON.stringify(cleared)}`);
      // The × clear button does the same.
      await page.run(`(() => { const i = document.querySelector('#sheet #cat-search'); i.value = 'trans'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const filtered = await visibleCats(page);
      expect(filtered.some((n) => n === 'Transport') && filtered.every((n) => /trans/i.test(n)), `searching “trans” shows ${JSON.stringify(filtered)}`);
      await page.run(`document.querySelector('#sheet .search-clear').click()`);
      const cleared2 = await page.run(`(() => ({
        value: document.querySelector('#sheet #cat-search').value,
        focus: document.activeElement === document.querySelector('#sheet #cat-search'),
        visible: [...document.querySelectorAll('#sheet .cat-opt')].filter((b) => !b.hidden).length,
      }))()`);
      expect(cleared2.value === '' && cleared2.focus && cleared2.visible === 40, `the × clear left ${JSON.stringify(cleared2)}`);
      await finished(page);
    });
  });

  for (const [width, height] of [[390, 844], [360, 640]]) {
    await withState('categorised', '', async (dev) => {
      await check(`the purchase sheet caps the category grid and scrolls the active tile into view without moving the sheet body at ${width}x${height}`, async () => {
        const page = await open(dev.address, { width, height });
        await page.settled();
        await openPurchaseSheet(page, 'Corner Shop');
        await openChooser(page);
        const grid = await page.run(`(() => {
          const sheet = document.getElementById('sheet');
          const body = sheet.querySelector('.sheet-body');
          const grid = sheet.querySelector('#cat-grid');
          const active = grid.querySelector('.cat-opt[aria-pressed="true"]');
          const c = grid.getBoundingClientRect(), a = active.getBoundingClientRect();
          const uncat = sheet.querySelector('.pin-opt[data-key="uncat"]');
          const reset = sheet.querySelector('.pin-opt[data-key="reset"]');
          const pins = [uncat, reset].filter((p) => p && p.offsetParent).map((p) => {
            const b = p.getBoundingClientRect();
            const lbl = p.querySelector('.plbl');
            return {
              key: p.getAttribute('data-key'),
              top: b.top,
              left: b.left,
              right: b.right,
              bottom: b.bottom,
              wide: p.scrollWidth - p.clientWidth,
              labelClipped: lbl.scrollWidth > lbl.clientWidth + 1 || lbl.scrollHeight > lbl.clientHeight + 1,
            };
          });
          return {
            vw: innerWidth,
            vh: innerHeight,
            maxHeight: parseFloat(getComputedStyle(grid).maxHeight),
            clientHeight: grid.clientHeight,
            scrollHeight: grid.scrollHeight,
            scrollTop: grid.scrollTop,
            bodyTop: body.scrollTop,
            activeName: active.querySelector('.lbl').textContent,
            activeRect: [a.left, a.top, a.right, a.bottom],
            inGrid: a.top >= c.top - 0.5 && a.bottom <= c.bottom + 0.5 && a.left >= c.left - 0.5 && a.right <= c.right + 0.5,
            inViewport: a.top >= -0.5 && a.bottom <= innerHeight + 0.5 && a.left >= -0.5 && a.right <= innerWidth + 0.5,
            focusActive: document.activeElement === active,
            focusInViewport: (() => { const f = document.activeElement?.getBoundingClientRect(); return !!f && f.top >= -0.5 && f.bottom <= innerHeight + 0.5 && f.left >= -0.5 && f.right <= innerWidth + 0.5; })(),
            pins,
            gridTop: c.top,
            pinsBottom: Math.max(...pins.map((p) => p.bottom)),
          };
        })()`);
        expect(grid.maxHeight <= 292 && grid.clientHeight <= grid.maxHeight + 1, `the grid is ${grid.clientHeight}px tall, not capped near ${grid.maxHeight}`);
        expect(grid.scrollHeight > grid.clientHeight + 20, 'the grid with 40 categories does not scroll');
        expect(grid.activeName === 'Specialist kitchenware & tools' && grid.scrollTop > 0, `the active last tile is at scrollTop ${grid.scrollTop}`);
        expect(grid.inGrid && grid.focusActive, `the active tile is not in the grid and focused: ${JSON.stringify(grid)}`);
        expect(grid.inViewport && grid.focusInViewport, `the focused active tile is outside the ${width}x${height} viewport: ${JSON.stringify({ rect: grid.activeRect, vw: grid.vw, vh: grid.vh })}`);
        expect(grid.bodyTop === 0, `the sheet body scrolled to ${grid.bodyTop} to show the active tile`);
        expect(grid.pins.length === 2 && grid.pinsBottom < grid.gridTop, `the pinned rows are not above the scrolling grid: ${JSON.stringify(grid.pins)}`);
        expect(
          Math.abs(grid.pins[0].top - grid.pins[1].top) <= 1 && grid.pins[0].right <= grid.pins[1].left + 0.5,
          `the pinned rows stack instead of sitting side by side at ${width}x${height}: ${JSON.stringify(grid.pins)}`,
        );
        expect(
          grid.pins.every((p) => p.wide <= 1 && !p.labelClipped),
          `a pinned row overflows or clips its label at ${width}x${height}: ${JSON.stringify(grid.pins)}`,
        );
        const labels = await page.run(`(() => ({ wrap: getComputedStyle(document.querySelector('#sheet .cat-opt .lbl')).wordBreak, wide: [...document.querySelectorAll('#sheet .cat-opt .lbl')].every((l) => l.scrollWidth <= l.clientWidth + 1 || l.scrollHeight > l.clientHeight) }))()`);
        expect(labels.wrap === 'normal' || labels.wrap === 'break-word', `tile labels wrap with ${labels.wrap}`);
        if (width === 360) {
          const one = await page.run(`(() => {
            const tile = [...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Entertainment');
            const lbl = tile.querySelector('.lbl');
            const cs = getComputedStyle(lbl);
            return { height: lbl.getBoundingClientRect().height, line: parseFloat(cs.lineHeight) || 14.4, wide: lbl.scrollWidth > lbl.clientWidth + 1, top: lbl.getBoundingClientRect().top, bottom: lbl.getBoundingClientRect().bottom };
          })()`);
          expect(!one.wide && one.height <= one.line * 1.6, `Entertainment breaks mid-word or wraps at 360: ${JSON.stringify(one)}`);
        }
        // Choose Uncategorised from the pinned row while the grid is at its end.
        await page.run(`document.querySelector('#sheet .pin-opt[data-key="uncat"]').click()`);
        await page.until(`document.querySelector('#sheet .cat-src')?.getAttribute('data-src') === 'ownNone'`, 'the uncategorised choice');
        await settleSheet(page);
        const chosen = await page.run(`(() => ({
          card: document.querySelector('#sheet .cat-card .cat-name').textContent,
          label: document.querySelector('#sheet .cat-card .cat-src').textContent.trim(),
          pinned: document.querySelector('#sheet .pin-opt[data-key="uncat"]').getAttribute('aria-pressed'),
          focusPinned: document.activeElement === document.querySelector('#sheet .pin-opt[data-key="uncat"]'),
          tiles: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].length,
          toast: document.getElementById('toast').textContent.trim(),
          bodyTop: document.querySelector('#sheet .sheet-body').scrollTop,
        }))()`);
        expect(chosen.card === 'Uncategorised' && chosen.label === 'Your choice' && chosen.pinned === 'true' && chosen.tiles === 0, `choosing Uncategorised gave ${JSON.stringify(chosen)}`);
        expect(chosen.focusPinned, 'focus did not stay on the pinned Uncategorised row');
        expect(/Saved/.test(chosen.toast), `the Uncategorised announcement reads ${JSON.stringify(chosen.toast)}`);
        expect(chosen.bodyTop === 0, `choosing Uncategorised moved the sheet body to ${chosen.bodyTop}`);
        await finished(page);
      });
    });
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a busy state while a category save is in flight and ignores further taps', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.__delayCategory = 700;
        window.__putCount = 0;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) {
            window.__putCount++;
            if (window.__delayCategory) await new Promise((done) => setTimeout(done, window.__delayCategory));
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await pause(80);
      const busy = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const grid = document.querySelector('#sheet #cat-grid');
        const tiles = [...document.querySelectorAll('#sheet .cat-opt')];
        const chosen = tiles.find((b) => b.querySelector('.lbl').textContent === 'Eating out');
        const others = tiles.filter((b) => b !== chosen);
        const pins = [...document.querySelectorAll('#sheet .pin-opt')];
        const rad = [...document.querySelectorAll('#sheet .scope-seg input')];
        const spinner = chosen.querySelector('.spinner');
        return {
          ariaBusy: panel.getAttribute('aria-busy'),
          panelBusy: panel.classList.contains('busy'),
          chosenDisabled: chosen.disabled,
          othersDisabled: others.every((b) => b.disabled),
          pinsDisabled: pins.every((b) => b.disabled),
          scopeDisabled: rad.every((r) => r.disabled),
          spinnerShown: !!spinner && getComputedStyle(spinner).display !== 'none' && spinner.getBoundingClientRect().width > 0,
          dimmed: parseFloat(getComputedStyle(others[0]).opacity),
          focusBody: document.activeElement === document.body || document.activeElement === document.documentElement,
          focusInSheet: !!document.activeElement.closest && !!document.activeElement.closest('#sheet'),
          puts: window.__putCount,
          pressed: tiles.filter((b) => b.getAttribute('aria-pressed') === 'true').map((b) => b.querySelector('.lbl').textContent),
        };
      })()`);
      expect(busy.ariaBusy === 'true' && busy.panelBusy, `the chooser busy state is ${JSON.stringify(busy)}`);
      expect(busy.chosenDisabled && busy.othersDisabled && busy.pinsDisabled && busy.scopeDisabled, `options are not disabled while saving: ${JSON.stringify(busy)}`);
      expect(busy.spinnerShown, 'the chosen option shows no spinner while saving');
      expect(busy.dimmed < 0.75, `the sibling options are not dimmed while saving: ${busy.dimmed}`);
      expect(!busy.focusBody && busy.focusInSheet, 'focus fell to the page body while saving');
      expect(busy.pressed.length === 1 && busy.pressed[0] === 'Groceries', `the previous choice is not shown pressed while saving: ${JSON.stringify(busy.pressed)}`);
      // Further taps are ignored: the disabled button does nothing and no second request starts.
      await page.run(`(() => {
        const tile = [...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Home');
        tile.disabled = false;
        tile.click();
      })()`);
      await page.until(`document.querySelector('#sheet .cat-panel')?.getAttribute('aria-busy') !== 'true'`, 'the category save to settle');
      const after = await page.run(`(() => {
        const panel = document.querySelector('#sheet .cat-panel');
        const chosen = [...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out');
        return {
          puts: window.__putCount,
          pressed: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent),
          ariaBusy: panel.getAttribute('aria-busy'),
          busy: panel.classList.contains('busy'),
          enabled: [...document.querySelectorAll('#sheet .cat-opt')].every((b) => !b.disabled),
          focusChosen: document.activeElement === chosen,
          card: document.querySelector('#sheet .cat-card .cat-name').textContent,
          toast: document.getElementById('toast').textContent.trim(),
          spinner: getComputedStyle(chosen.querySelector('.spinner')).display,
        };
      })()`);
      expect(after.puts === 1, `further taps sent ${after.puts} requests`);
      expect(after.pressed.length === 1 && after.pressed[0] === 'Eating out' && after.card === 'Eating out', `the save ended with ${JSON.stringify(after)}`);
      expect(after.ariaBusy !== 'true' && !after.busy && after.enabled, `the busy state did not clear: ${JSON.stringify(after)}`);
      expect(after.focusChosen, 'focus did not return to the chosen option');
      expect(/Saved/.test(after.toast), `the save announcement reads ${JSON.stringify(after.toast)}`);
      expect(after.spinner === 'none', 'the spinner stayed after the save finished');
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet refreshes the list when a rename finishes after it closes', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Draft shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/api/merchants')) await new Promise((done) => { window.__releaseRename = done; });
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseRename`, 'the rename request to wait');
      await closePurchaseSheet(page);
      await page.run(`window.__releaseRename()`);
      await page.until(`!!byText_('.list button.buy', 'Draft shop')`, 'the list to show the renamed merchant');
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet refreshes the list when a category save finishes after it closes', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) await new Promise((done) => { window.__releaseCategory = done; });
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!!window.__releaseCategory`, 'the category request to wait');
      await closePurchaseSheet(page);
      await page.run(`window.__releaseCategory()`);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer' && b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the saved category',
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a failure toast when a rename fails after it closes', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Draft shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/api/merchants')) {
            await new Promise((done) => { window.__releaseRename = done; });
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseRename`, 'the rename request to wait');
      await closePurchaseSheet(page);
      await page.run(`window.__releaseRename()`);
      await page.until(
        `document.getElementById('toast').classList.contains('on') && document.getElementById('toast').textContent.includes('Not saved')`,
        'the rename failure toast',
      );
      const failed = await page.run(`(() => {
        const toast = document.getElementById('toast');
        return {
          toast: toast.textContent.trim(),
          toastOn: toast.classList.contains('on'),
          tick: !!toast.querySelector('svg'),
          sheetHidden: document.getElementById('sheet').hidden,
          listed: [...document.querySelectorAll('.list button.buy .buy-name')].map((b) => b.textContent),
        };
      })()`);
      expect(failed.toastOn && /Not saved/.test(failed.toast), `the failure toast reads ${JSON.stringify(failed.toast)}`);
      expect(!failed.tick, 'the failure toast is marked as a success');
      expect(failed.sheetHidden, 'the sheet reopened for the failure');
      expect(failed.listed.includes('Quickdish.example') && !failed.listed.includes('Draft shop'), `the list reads ${JSON.stringify(failed.listed)}`);
      await openPurchaseSheet(page, 'Quickdish.example');
      const title = await page.run(`document.getElementById('sheet-title').textContent`);
      expect(title === 'Quickdish.example', `the purchase now shows ${JSON.stringify(title)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a failure toast when a category save fails after it closes', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) {
            await new Promise((done) => { window.__releaseCategory = done; });
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!!window.__releaseCategory`, 'the category request to wait');
      await closePurchaseSheet(page);
      await page.run(`window.__releaseCategory()`);
      await page.until(
        `document.getElementById('toast').classList.contains('on') && document.getElementById('toast').textContent.includes('Not saved')`,
        'the category failure toast',
      );
      const failed = await page.run(`(() => {
        const toast = document.getElementById('toast');
        const row = [...document.querySelectorAll('.list button.buy')].find((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer');
        return {
          toast: toast.textContent.trim(),
          toastOn: toast.classList.contains('on'),
          tick: !!toast.querySelector('svg'),
          sheetHidden: document.getElementById('sheet').hidden,
          category: row && row.querySelector('.cat-label')?.textContent,
        };
      })()`);
      expect(failed.toastOn && /Not saved/.test(failed.toast), `the failure toast reads ${JSON.stringify(failed.toast)}`);
      expect(!failed.tick, 'the failure toast is marked as a success');
      expect(failed.sheetHidden, 'the sheet reopened for the failure');
      expect(failed.category === 'Groceries', `the list category became ${JSON.stringify(failed.category)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet brings a reopened sheet in line when a rename finishes after it closed', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Draft shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/api/merchants')) await new Promise((done) => { window.__releaseRename = done; });
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseRename`, 'the rename request to wait');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Quickdish.example');
      await page.run(`window.__releaseRename()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Draft shop'`, 'the reopened sheet to show the saved name');
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const bankline = sheet.querySelector('.bankline');
        return {
          open: !sheet.hidden,
          title: document.getElementById('sheet-title').textContent,
          bankline: bankline && bankline.textContent.trim(),
          banklineShown: !!bankline && !!bankline.offsetParent,
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed when the rename finished');
      expect(shown.title === 'Draft shop', `the reopened sheet still shows ${JSON.stringify(shown.title)}`);
      expect(shown.banklineShown && shown.bankline.includes('Quickdish.example'), `the opened sheet bank line reads ${JSON.stringify(shown.bankline)}`);
      await closePurchaseSheet(page);
      await page.until(`!!byText_('.list button.buy', 'Draft shop')`, 'the list to show the renamed merchant');
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet brings a reopened sheet in line when a category save finishes after it closed', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) await new Promise((done) => { window.__releaseCategory = done; });
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!!window.__releaseCategory`, 'the category request to wait');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      await page.run(`window.__releaseCategory()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out'`, 'the reopened sheet to show the saved category');
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        return {
          open: !sheet.hidden,
          card: sheet.querySelector('.cat-card .cat-name').textContent,
          pressed: [...sheet.querySelectorAll('.cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed when the category save finished');
      expect(shown.card === 'Eating out', `the reopened sheet category card shows ${JSON.stringify(shown.card)}`);
      expect(shown.pressed.length === 1 && shown.pressed[0] === 'Eating out', `the reopened sheet has ${JSON.stringify(shown.pressed)} pressed`);
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer' && b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the saved category',
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late rename response when the reopened sheet has a newer name', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'First shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/api/merchants')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstRename = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseFirstRename`, 'the first rename to reach the server');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Second shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Second shop'`, 'the reopened sheet to show the newer name');
      await page.run(`window.__releaseFirstRename()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => ({
        open: !document.getElementById('sheet').hidden,
        title: document.getElementById('sheet-title')?.textContent,
      }))()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.title === 'Second shop', `the reopened sheet title became ${JSON.stringify(shown.title)}`);
      await closePurchaseSheet(page);
      await page.until(`!!byText_('.list button.buy', 'Second shop')`, 'the list to show the newer name');
      const names = await page.run(`[...document.querySelectorAll('.list button.buy .buy-name')].map((b) => b.textContent)`);
      expect(names.includes('Second shop') && !names.includes('First shop'), `the list reads ${JSON.stringify(names)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late category response when the reopened sheet has a newer category', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstCategory = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Home').click()`);
      await page.until(`!!window.__releaseFirstCategory`, 'the first category save to reach the server');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out'`, 'the reopened sheet to show the newer category');
      await page.run(`window.__releaseFirstCategory()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        return {
          open: !sheet.hidden,
          card: sheet.querySelector('.cat-card .cat-name')?.textContent,
          pressed: [...sheet.querySelectorAll('.cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out', `the reopened sheet category became ${JSON.stringify(shown.card)}`);
      expect(shown.pressed.length === 1 && shown.pressed[0] === 'Eating out', `the reopened sheet has ${JSON.stringify(shown.pressed)} pressed`);
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer' && b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the newer category',
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet does not report a late save failure over a newer rename on a reopened sheet', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'First shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/api/merchants')) {
            held = true;
            await new Promise((done) => { window.__releaseFirstRename = done; });
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseFirstRename`, 'the first rename to wait');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Second shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Second shop'`, 'the reopened sheet to show the newer name');
      await page.run(`(() => {
        window.__toasts = [];
        const toast = document.getElementById('toast');
        new MutationObserver(() => window.__toasts.push(toast.textContent)).observe(toast, { childList: true, characterData: true, subtree: true });
      })()`);
      await page.run(`window.__releaseFirstRename()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => ({
        title: document.getElementById('sheet-title')?.textContent,
        toasts: [...window.__toasts, document.getElementById('toast').textContent],
      }))()`);
      expect(shown.title === 'Second shop', `the reopened sheet title became ${JSON.stringify(shown.title)}`);
      expect(!shown.toasts.some((t) => t.includes('Not saved')), `the toast reported the older failure: ${JSON.stringify(shown.toasts)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet refreshes the list when a late rename succeeds after an unrelated failed save', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'First shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/api/merchants')) {
            held = true;
            await new Promise((done) => { window.__releaseRename = done; });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseRename`, 'the rename request to wait');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) {
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!document.querySelector('#sheet .cat-error')?.hidden`, 'the unrelated category save to fail');
      await closePurchaseSheet(page);
      await page.run(`window.__releaseRename()`);
      await page.until(`!!byText_('.list button.buy', 'First shop')`, 'the list to show the renamed merchant');
      const names = await page.run(`[...document.querySelectorAll('.list button.buy .buy-name')].map((b) => b.textContent)`);
      expect(names.includes('First shop') && !names.includes('Quickdish.example'), `the list reads ${JSON.stringify(names)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a saved category when its late response arrives after a newer rename', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            await new Promise((done) => { window.__releaseCategory = done; });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!!window.__releaseCategory`, 'the category save to wait');
      await closePurchaseSheet(page);
      await openPurchaseSheet(page, 'Corner Grocer');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Second shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Second shop'`, 'the reopened sheet to show the newer name');
      await page.run(`window.__releaseCategory()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out'`, 'the reopened sheet to show the saved category');
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        return {
          open: !sheet.hidden,
          card: sheet.querySelector('.cat-card .cat-name')?.textContent,
          pressed: [...sheet.querySelectorAll('.cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out', `the reopened sheet category card shows ${JSON.stringify(shown.card)}`);
      expect(shown.pressed.length === 1 && shown.pressed[0] === 'Eating out', `the reopened sheet has ${JSON.stringify(shown.pressed)} pressed`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late every-merchant category response when another purchase saved a newer default', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // The newer Quickdish purchase saves Groceries as the merchant default, holding its response.
      await openPurchaseSheetAt(page, '16.63');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstCategory = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Groceries').click()`);
      await page.until(`!!window.__releaseFirstCategory`, 'the first default save to reach the server');
      await closePurchaseSheet(page);
      // The older Quickdish purchase saves Eating out as the newer default and finishes.
      await openPurchaseSheetAt(page, '10.53');
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(
        `document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out' && document.querySelector('#sheet .cat-card .cat-src')?.getAttribute('data-src') === 'merchant'`,
        'the newer default to be saved',
      );
      await closePurchaseSheet(page);
      const quick = `b.querySelector('.buy-name')?.textContent === 'Quickdish.example'`;
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].filter((b) => ${quick}).every((b) => b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the newer default',
      );
      // The reopened earlier sheet shows the newer default; its held response must not revert it.
      await openPurchaseSheetAt(page, '16.63');
      const card = await catCard(page);
      expect(card.name === 'Eating out' && card.src === 'merchant', `the reopened purchase reads ${JSON.stringify(card)}`);
      await page.run(`window.__releaseFirstCategory()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        return {
          open: !sheet.hidden,
          card: sheet.querySelector('.cat-card .cat-name')?.textContent,
          src: sheet.querySelector('.cat-card .cat-src')?.getAttribute('data-src'),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out' && shown.src === 'merchant', `the reopened sheet became ${JSON.stringify(shown)}`);
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].filter((b) => ${quick}).every((b) => b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to keep the newer default',
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shares one rename target between raw spellings of the same merchant', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // The two Quickdish purchases share one server merchant key, while this one's raw bank name
      // differs in case and spacing on every read.
      const variant = '  QUICKDISH.EXAMPLE  ';
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          const res = await ask(...args);
          if (!url.includes('/api/period?ago=0') || !res.ok) return res;
          const page = await res.clone().json();
          for (const d of page.period.days) {
            for (const p of d.purchases) {
              if (p.amount === 1663) p.merchant = ${quoted(variant)};
            }
          }
          return new Response(JSON.stringify(page), { status: res.status, headers: { 'Content-Type': 'application/json' } });
        };
      })()`);
      await page.run(`budget.reread()`);
      await page.until(
        `budget.view.page.period.days.flatMap((d) => d.purchases).some((p) => p.amount === 1663 && p.merchant === ${quoted(variant)})`,
        'the varied merchant spelling to load',
      );
      await page.settled();
      // The varied-spelling purchase renames to First shop, holding its response.
      await openPurchaseSheetAt(page, '16.63');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'First shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/api/merchants')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstRename = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`!!window.__releaseFirstRename`, 'the first rename to reach the server');
      await closePurchaseSheet(page);
      // The other spelling of the same merchant renames to Second shop and finishes.
      await openPurchaseSheetAt(page, '10.53');
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Second shop'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await page.run(`document.querySelector('#sheet .rename button[type=submit]').click()`);
      await page.until(`document.getElementById('sheet-title')?.textContent === 'Second shop'`, 'the reopened sheet to show the newer name');
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].filter((b) => b.querySelector('.amt')?.textContent.includes('16.63') || b.querySelector('.amt')?.textContent.includes('10.53')).every((b) => b.querySelector('.buy-name')?.textContent === 'Second shop')`,
        'the list to show the newer name',
      );
      // Reopen the varied-spelling purchase and release its older response; the newer name stays.
      await openPurchaseSheetAt(page, '16.63');
      const before = await page.run(`document.getElementById('sheet-title')?.textContent`);
      expect(before === 'Second shop', `the reopened sheet shows ${JSON.stringify(before)}`);
      await page.run(`window.__releaseFirstRename()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => ({
        open: !document.getElementById('sheet').hidden,
        title: document.getElementById('sheet-title')?.textContent,
      }))()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.title === 'Second shop', `the reopened sheet title became ${JSON.stringify(shown.title)}`);
      await closePurchaseSheet(page);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late every-merchant category response when a newer save on the same purchase finished', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // The purchase saves Groceries as its merchant's default, holding that response.
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstCategory = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Groceries').click()`);
      await page.until(`!!window.__releaseFirstCategory`, 'the first category save to reach the server');
      await closePurchaseSheet(page);
      // The same purchase takes its own newer category and finishes while that response is held.
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out'`, 'the same purchase to show its own newer category');
      const before = await catCard(page);
      expect(before.src === 'own', `the newer own category reads ${JSON.stringify(before)}`);
      await page.run(`window.__releaseFirstCategory()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const card = sheet.querySelector('.cat-card');
        return {
          open: !sheet.hidden,
          card: card.querySelector('.cat-name')?.textContent,
          src: card.querySelector('.cat-src')?.getAttribute('data-src'),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out' && shown.src === 'own', `the reopened sheet became ${JSON.stringify(shown)}`);
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer' && b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the newer category',
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late this-purchase category response when a newer every-merchant save on the same purchase finished', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Give the purchase its own category first, so it can take it back to automatic.
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Home').click()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Home'`, 'the seeded own category to be saved');
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].some((b) => b.querySelector('.buy-name')?.textContent === 'Corner Grocer' && b.querySelector('.cat-label')?.textContent === 'Home')`,
        'the list to show the seeded own category',
      );
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstCategory = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .pin-opt[data-key="reset"]').click()`);
      await page.until(`!!window.__releaseFirstCategory`, 'the automatic save to reach the server');
      await closePurchaseSheet(page);
      // The same purchase sets its merchant default to Eating out and finishes while that response is held.
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(
        `document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out' && document.querySelector('#sheet .cat-card .cat-src')?.getAttribute('data-src') === 'merchant'`,
        'the same purchase to show its newer merchant default',
      );
      await page.run(`window.__releaseFirstCategory()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const card = sheet.querySelector('.cat-card');
        return {
          open: !sheet.hidden,
          card: card.querySelector('.cat-name')?.textContent,
          src: card.querySelector('.cat-src')?.getAttribute('data-src'),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out' && shown.src === 'merchant', `the reopened sheet became ${JSON.stringify(shown)}`);
      await closePurchaseSheet(page);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet ignores a late merchant category response when a newer save on the same merchant and another purchase finished', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Hold the first two merchant-default saves in flight so they return out of order.
      await page.run(`(() => {
        const ask = window.fetch;
        let held = 0;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category') && held < 2) {
            held += 1;
            const n = held;
            const res = await ask(...args);
            await new Promise((done) => { window['__releaseCategory' + n] = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      // The older Quickdish purchase saves Groceries as the merchant default, holding its response.
      await openPurchaseSheetAt(page, '10.53');
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Groceries').click()`);
      await page.until(`!!window.__releaseCategory1`, 'the first default save to reach the server');
      await closePurchaseSheet(page);
      // The newer Quickdish purchase saves Eating out as the newer default, also held.
      await openPurchaseSheetAt(page, '16.63');
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`!!window.__releaseCategory2`, 'the second default save to reach the server');
      await closePurchaseSheet(page);
      // The newer purchase takes its own Home category and finishes while both default saves wait.
      await openPurchaseSheetAt(page, '16.63');
      await openChooser(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Home').click()`);
      await page.until(
        `document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Home' && document.querySelector('#sheet .cat-card .cat-src')?.getAttribute('data-src') === 'own'`,
        'the newer own category to be saved',
      );
      await closePurchaseSheet(page);
      // The reopened older purchase follows the newer default; neither held response may revert it.
      await openPurchaseSheetAt(page, '10.53');
      const before = await catCard(page);
      expect(before.name === 'Eating out' && before.src === 'merchant', `the reopened purchase reads ${JSON.stringify(before)}`);
      await page.run(`window.__releaseCategory2()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      await page.run(`window.__releaseCategory1()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const card = sheet.querySelector('.cat-card');
        return {
          open: !sheet.hidden,
          card: card.querySelector('.cat-name')?.textContent,
          src: card.querySelector('.cat-src')?.getAttribute('data-src'),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out' && shown.src === 'merchant', `the reopened sheet became ${JSON.stringify(shown)}`);
      await closePurchaseSheet(page);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet keys a merchant by the server’s own case and spacing rules for a non-ASCII name', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      // Two purchases get raw spellings the server counts as one merchant: U+0130 lowers to a plain i and
      // U+0085 separates fields, whereas a browser's usual lowercasing and spacing split would differ.
      const first = 'İstanbul\u0085Market';
      const second = 'istanbul market';
      await page.run(`(() => {
        const ask = window.fetch;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          const res = await ask(...args);
          if (!url.includes('/api/period?ago=0') || !res.ok) return res;
          const page = await res.clone().json();
          for (const d of page.period.days) {
            for (const p of d.purchases) {
              if (p.amount === 1663) p.merchant = ${quoted(first)};
              if (p.amount === 1053) p.merchant = ${quoted(second)};
            }
          }
          return new Response(JSON.stringify(page), { status: res.status, headers: { 'Content-Type': 'application/json' } });
        };
      })()`);
      await page.run(`budget.reread()`);
      await page.until(
        `budget.view.page.period.days.flatMap((d) => d.purchases).some((p) => p.amount === 1663 && p.merchant === ${quoted(first)}) && budget.view.page.period.days.flatMap((d) => d.purchases).some((p) => p.amount === 1053 && p.merchant === ${quoted(second)})`,
        'the varied merchant spellings to load',
      );
      await page.settled();
      // The newer Quickdish purchase saves Groceries as the merchant default, holding its response.
      await openPurchaseSheetAt(page, '16.63');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        let held = false;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (!held && url.includes('/category')) {
            held = true;
            const res = await ask(...args);
            await new Promise((done) => { window.__releaseFirstCategory = done; });
            return res;
          }
          return ask(...args);
        };
      })()`);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Groceries').click()`);
      await page.until(`!!window.__releaseFirstCategory`, 'the first default save to reach the server');
      await closePurchaseSheet(page);
      // The older purchase under the other spelling saves Eating out as the newer default and finishes.
      await openPurchaseSheetAt(page, '10.53');
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]').click()`);
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope');
      await settleSheet(page);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(
        `document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out' && document.querySelector('#sheet .cat-card .cat-src')?.getAttribute('data-src') === 'merchant'`,
        'the newer default to be saved',
      );
      await closePurchaseSheet(page);
      await page.until(
        `[...document.querySelectorAll('.list button.buy')].filter((b) => b.querySelector('.amt')?.textContent.includes('16.63') || b.querySelector('.amt')?.textContent.includes('10.53')).every((b) => b.querySelector('.cat-label')?.textContent === 'Eating out')`,
        'the list to show the newer default',
      );
      // The reopened first purchase shows the newer default; its held response must not revert it.
      await openPurchaseSheetAt(page, '16.63');
      const before = await catCard(page);
      expect(before.name === 'Eating out' && before.src === 'merchant', `the reopened purchase reads ${JSON.stringify(before)}`);
      await page.run(`window.__releaseFirstCategory()`);
      await page.run(`new Promise((done) => setTimeout(done, 0))`);
      const shown = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const card = sheet.querySelector('.cat-card');
        return {
          open: !sheet.hidden,
          card: card.querySelector('.cat-name')?.textContent,
          src: card.querySelector('.cat-src')?.getAttribute('data-src'),
        };
      })()`);
      expect(shown.open, 'the reopened sheet closed');
      expect(shown.card === 'Eating out' && shown.src === 'merchant', `the reopened sheet became ${JSON.stringify(shown)}`);
      await closePurchaseSheet(page);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet keys a merchant by per-code-point lowercasing and Go whitespace for Greek sigma and U+FEFF', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const keys = await page.run(`({
        wordEndSigma: budget.merchantKey('ΟΣ'),
        sigma: budget.merchantKey('οσ'),
        zeroWidth: budget.merchantKey('A' + String.fromCharCode(0xfeff) + 'B'),
        spaced: budget.merchantKey('A B'),
      })`);
      expect(
        keys.wordEndSigma === 'οσ' && keys.sigma === 'οσ',
        `the two sigmas key as ${JSON.stringify([keys.wordEndSigma, keys.sigma])}`,
      );
      expect(
        keys.zeroWidth === 'a' + String.fromCharCode(0xfeff) + 'b' && keys.spaced === 'a b',
        `U+FEFF and space key as ${JSON.stringify([keys.zeroWidth, keys.spaced])}`,
      );
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows a category failure inline and keeps the previous choice', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      await openChooser(page);
      await page.run(`(() => {
        const ask = window.fetch;
        window.__failCategory = true;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (window.__failCategory && url.includes('/category')) {
            return new Response(JSON.stringify({ code: 'internal' }), { status: 500, headers: { 'Content-Type': 'application/json' } });
          }
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`(() => { const a = document.querySelector('#sheet .cat-panel [role=alert]'); return !!a && !a.hidden && a.textContent.trim().length > 0; })()`, 'the category error');
      const failed = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const panel = sheet.querySelector('.cat-panel');
        const card = sheet.querySelector('.cat-card');
        const pressed = [...panel.querySelectorAll('.cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent);
        const eating = [...panel.querySelectorAll('.cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out');
        const alert = panel.querySelector('[role=alert]');
        return {
          open: !sheet.hidden && !!sheet.querySelector('.cat-exp.open'),
          alertRole: alert.getAttribute('role'),
          alertText: alert.textContent.trim(),
          alertFocused: document.activeElement === alert,
          pressed,
          eatingPressed: eating.getAttribute('aria-pressed'),
          card: card.querySelector('.cat-name').textContent,
          ariaBusy: panel.getAttribute('aria-busy'),
          enabled: [...panel.querySelectorAll('.cat-opt')].every((b) => !b.disabled),
          spinner: getComputedStyle(eating.querySelector('.spinner')).display,
        };
      })()`);
      expect(failed.open, 'the category failure closed the sheet or the chooser');
      expect(failed.alertRole === 'alert' && failed.alertText.length > 0, `the category error reads ${JSON.stringify(failed.alertText)}`);
      expect(failed.pressed.length === 1 && failed.pressed[0] === 'Shopping' && failed.eatingPressed === 'false', `the previous choice was not kept: ${JSON.stringify(failed)}`);
      expect(failed.card === 'Shopping', `the card changed to ${failed.card} on failure`);
      expect(failed.ariaBusy !== 'true' && failed.enabled, `the chooser stayed busy after the failure: ${JSON.stringify(failed)}`);
      expect(failed.spinner === 'none', 'the spinner stayed after the failure');
      expect(failed.alertFocused, 'focus did not move to the inline category error');
      // A later try succeeds and clears the inline error.
      await page.run(`window.__failCategory = false`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Eating out'`, 'the category saved on retry');
      await settleSheet(page);
      const retried = await page.run(`(() => ({
        alert: !!document.querySelector('#sheet .cat-panel [role=alert]') && !document.querySelector('#sheet .cat-panel [role=alert]').hidden,
        pressed: [...document.querySelectorAll('#sheet .cat-opt[aria-pressed="true"]')].map((b) => b.querySelector('.lbl').textContent),
      }))()`);
      expect(!retried.alert && retried.pressed.length === 1 && retried.pressed[0] === 'Eating out', `the successful retry left ${JSON.stringify(retried)}`);
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet shows money-back and pending chips with a static dot', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Wardrobestreetshop');
      const back = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const amount = sheet.querySelector('.hero-amt');
        const chip = sheet.querySelector('.hero-chips .tag.refund');
        return {
          amount: amount && amount.textContent.trim(),
          amountBack: !!amount && amount.className.includes('back'),
          chip: chip && chip.textContent.trim(),
          icon: !!chip && !!chip.querySelector('svg'),
          pending: !!sheet.querySelector('.hero-chips .tag.pending'),
        };
      })()`);
      expect(/^\+€/.test(back.amount || '') && back.amountBack, `the money-back amount reads ${JSON.stringify(back)}`);
      expect(back.chip === 'Money back' && back.icon && !back.pending, `the money-back chip reads ${JSON.stringify(back)}`);
      await closePurchaseSheet(page);
      await page.settled();
      await openPurchaseSheet(page, 'TIDEWATER');
      const pending = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const chip = sheet.querySelector('.hero-chips .tag.pending');
        const dot = chip && chip.querySelector('i');
        return {
          chip: chip && chip.textContent.trim(),
          dot: !!dot,
          animation: dot ? getComputedStyle(dot).animationName : null,
          refund: !!sheet.querySelector('.hero-chips .tag.refund'),
        };
      })()`);
      expect(pending.chip === 'Pending' && pending.dot && !pending.refund, `the pending chip reads ${JSON.stringify(pending)}`);
      expect(pending.animation === 'none', `the pending dot animates inside the sheet: ${pending.animation}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet lists the payment facts and bank details', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const facts = (sel = '#sheet') =>
        page.run(`(() => {
          const facts = [...document.querySelectorAll('#sheet .fact')].map((f) => [f.querySelector('.fk').textContent.trim(), f.querySelector('.fv').textContent.trim(), f.closest('.bank-block') ? 'bank' : 'facts']);
          return {
            facts,
            keys: facts.map((f) => f[0]),
            block: !!document.querySelector('#sheet .bank-block'),
            wide: Math.max(document.querySelector('#sheet .panel').scrollWidth - document.querySelector('#sheet .panel').clientWidth, document.querySelector('#sheet .sheet-body').scrollWidth - document.querySelector('#sheet .sheet-body').clientWidth),
          };
        })()`);
      await openPurchaseSheet(page, 'Toby Marsh');
      let read = await facts();
      const byKey = Object.fromEntries(read.facts.map(([k, v]) => [k, v]));
      expect(read.keys.includes('Paid by') && read.keys.includes('When') && read.keys.includes('Paid with'), `the facts keys are ${JSON.stringify(read.keys)}`);
      expect(/Alex$/.test(byKey['Paid by']), `Paid by reads ${byKey['Paid by']}`);
      expect(/^\w+ \d+ \w+/.test(byKey['When']) && /\d\d:\d\d/.test(byKey['When']), `When reads ${byKey['When']}`);
      expect(byKey['Paid with'] === 'Bank transfer', `Paid with reads ${byKey['Paid with']}`);
      expect(!read.keys.includes('Account'), 'an Account fact shows with a single account');
      expect(read.block && read.keys.includes('IBAN') && read.keys.includes('Reference'), `the bank block keys are ${JSON.stringify(read.keys)}`);
      expect(byKey['IBAN'].replace(/\s/g, '') === 'NL91ABNA0417164300' && /\s/.test(byKey['IBAN']), `IBAN reads ${byKey['IBAN']}`);
      expect(/^[0-9a-f-]{36}$/.test(byKey['Reference']), `Reference reads ${byKey['Reference']}`);
      expect(read.wide <= 1, `the sheet overflows sideways by ${read.wide}px`);
      await closePurchaseSheet(page);
      await page.settled();
      await openPurchaseSheet(page, 'TIDEWATER');
      read = await facts();
      const tid = Object.fromEntries(read.facts.map(([k, v]) => [k, v]));
      expect(tid['Bank text'].includes('Bill No : 100200300400'), `Bank text reads ${tid['Bank text']}`);
      expect(tid['Paid with'] === 'Direct debit', `Paid with reads ${tid['Paid with']}`);
      await closePurchaseSheet(page);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      const orig = await page.run(`document.querySelector('#sheet .pay-hero')?.textContent`);
      expect(/Paid in KZT/.test(orig || ''), `the original-currency line reads ${JSON.stringify(orig)}`);
      const paidWith = await page.run(`(() => {
        const fact = [...document.querySelectorAll('#sheet .fact')].find((f) => f.querySelector('.fk').textContent.trim() === 'Paid with');
        return { text: fact && fact.querySelector('.fv').textContent.trim(), mark: !!fact && !!fact.querySelector('.way-ic svg, .way-ic em') };
      })()`);
      expect(/\d{4}/.test(paidWith.text) && paidWith.mark, `the card Paid with fact reads ${JSON.stringify(paidWith)}`);
      await finished(page);
    });
  });

  await withState('categorised', '', async (dev) => {
    await check('the purchase sheet names the card network and last four digits in the Paid with row', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      const paidWith = () =>
        page.run(`(() => {
          const fact = [...document.querySelectorAll('#sheet .fact')].find((f) => f.querySelector('.fk').textContent.trim() === 'Paid with');
          const row = fact && fact.querySelector('.way-row');
          const fv = fact && fact.querySelector('.fv');
          const visible = row && [...row.children].filter((c) => !c.matches('.way-ic, .sr')).map((c) => c.textContent.trim()).join(' ');
          const shown = row && [...row.children].filter((c) => !c.matches('.sr')).map((c) => c.textContent.trim()).join(' ');
          return {
            visible: visible || null,
            shown: shown ? shown.replace(/\\s+/g, ' ').trim() : null,
            mark: !!row && !!row.querySelector('.way-ic svg, .way-ic em'),
            wide: fv ? fv.scrollWidth - fv.clientWidth : 0,
          };
        })()`);
      const spoken = async () => {
        await page.send('Accessibility.enable');
        const { nodes } = await page.send('Accessibility.getFullAXTree');
        return nodes.filter((n) => !n.ignored).map((n) => ({ role: n.role?.value, name: n.name?.value || '' }));
      };
      const readCard = async (network, last4) => {
        const row = await paidWith();
        expect(row.visible === `${network} ···· ${last4}`, `the Paid with row shows ${JSON.stringify(row)}`);
        const mentions = (row.shown || '').match(new RegExp(`\\b${network}\\b`, 'gi')) || [];
        expect(mentions.length === 1, `the Paid with row repeats the network word ${mentions.length} times: ${JSON.stringify(row)}`);
        expect(row.mark && row.wide <= 0, `the Paid with row's mark or width reads ${JSON.stringify(row)}`);
        const tree = await spoken();
        const said = tree.findIndex((n) => n.role === 'StaticText' && n.name === `${network} ending ${last4}`);
        const key = tree.findIndex((n) => n.role === 'StaticText' && n.name === 'Paid with');
        expect(said >= 0, `the accessibility tree lacks ${JSON.stringify(`${network} ending ${last4}`)}: ${JSON.stringify(tree.filter((n) => /\\d{4}|·|Card|Mastercard|Visa/.test(n.name)))}`);
        expect(key >= 0 && key < said, `Paid with is not read before the card: ${JSON.stringify(tree.filter((n) => n.name === 'Paid with' || n.name === `${network} ending ${last4}`))}`);
        expect(!tree.some((n) => n.name.includes('····')), `the visible card text is read aloud too: ${JSON.stringify(tree.filter((n) => n.name.includes('·')))}`);
      };
      await openPurchaseSheet(page, 'Corner Shop');
      await readCard('Mastercard', '2222');
      await closePurchaseSheet(page);
      await page.settled();
      for (let back = 1; back <= 4; back++) {
        await page.run(`document.querySelector('button[aria-label="Earlier week"]').click()`);
        await page.until(`window.budget.view.ago === ${back}`, `the week ${back} back`);
        await page.settled();
      }
      await openPurchaseSheet(page, 'Green Basket');
      await readCard('Visa', '3333');
      await finished(page);
    });
  });

  await withState('two-accounts', '', async (dev) => {
    await check('the purchase sheet shows the account when several count', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'TIDEWATER');
      const account = await page.run(`(() => {
        const fact = [...document.querySelectorAll('#sheet .fact')].find((f) => f.querySelector('.fk').textContent.trim() === 'Account');
        return fact ? fact.querySelector('.fv').textContent.trim() : null;
      })()`);
      expect(account === 'Current, EUR, ending 5678', `the Account fact reads ${JSON.stringify(account)}`);
      await finished(page);
    });
  });

  await withState('two-accounts', '', async (dev) => {
    await check('the purchase sheet leaves the chip words out of the hero line and keeps account names whole', async () => {
      const page = await browser.newPage({ ...phone });
      await page.send('Page.addScriptToEvaluateOnNewDocument', {
        source: `(() => {
          const ask = window.fetch;
          window.fetch = async (...args) => {
            const answer = await ask(...args);
            if (!String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
            const body = await answer.json();
            for (const d of body.period?.days || []) {
              for (const p of d.purchases) if (p.name === 'Harbour Cafe') p.amount = -p.amount;
            }
            return new Response(JSON.stringify(body), answer);
          };
        })()`,
      });
      await page.open(dev.address);
      await page.run(PAGE_HELPERS);
      await page.until(`!!document.querySelector('#app h1, #app h2')`, 'a heading');
      await page.settled();
      const readHero = () =>
        page.run(`(() => {
          const hero = document.querySelector('#sheet .pay-hero');
          const about = hero.querySelector('.hero-sub.about');
          return {
            chipRefund: !!hero.querySelector('.hero-chips .tag.refund'),
            chipPending: !!hero.querySelector('.hero-chips .tag.pending'),
            about: about ? about.textContent.trim() : null,
          };
        })()`);
      await openPurchaseSheet(page, 'TIDEWATER');
      const pending = await readHero();
      expect(pending.chipPending && !pending.chipRefund, `the pending purchase chips read ${JSON.stringify(pending)}`);
      expect(
        pending.about && pending.about.includes('Current, EUR, ending 5678'),
        `the pending hero line does not keep the account name whole: ${JSON.stringify(pending.about)}`,
      );
      expect(
        !/pending/i.test(pending.about || ''),
        `the pending hero line repeats the chip: ${JSON.stringify(pending.about)}`,
      );
      await closePurchaseSheet(page);
      await page.settled();
      await openPurchaseSheet(page, 'Harbour Cafe');
      const back = await readHero();
      expect(back.chipRefund && !back.chipPending, `the refund purchase chips read ${JSON.stringify(back)}`);
      expect(
        !back.about,
        `the refund hero line leaves a dangling account phrase under the chip: ${JSON.stringify(back.about)}`,
      );
      await finished(page);
    });
  });

  for (const [width, height] of [[360, 640], [390, 844]]) {
    for (const dark of [false, true]) {
      await withState('details', '', async (dev) => {
        await check(`the purchase sheet fits a huge amount at ${width}x${height}, ${dark ? 'dark' : 'light'}`, async () => {
          const page = await browser.newPage({ width, height, dark });
          await page.send('Page.addScriptToEvaluateOnNewDocument', {
            source: `(() => {
              const ask = window.fetch;
              window.fetch = async (...args) => {
                const answer = await ask(...args);
                if (!String(args[0]?.url || args[0]).includes('/api/period?ago=0')) return answer;
                const body = await answer.json();
                for (const d of body.period?.days || []) {
                  for (const p of d.purchases) if (p.name === 'Roaming Data Store Trip*Bundle') { p.amount = 99999999999999; p.paid = null; }
                }
                return new Response(JSON.stringify(body), answer);
              };
            })()`,
          });
          await page.open(dev.address);
          await page.run(PAGE_HELPERS);
          await page.until(`!!document.querySelector('#app h1, #app h2')`, 'a heading');
          await page.settled();
          await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
          const fit = await page.run(`(() => {
            const sheet = document.getElementById('sheet');
            const panel = sheet.querySelector('.panel');
            const body = sheet.querySelector('.sheet-body');
            const hero = sheet.querySelector('.pay-hero');
            const amount = sheet.querySelector('.hero-amt');
            const bcs = getComputedStyle(body);
            const pr = panel.getBoundingClientRect(), br = body.getBoundingClientRect(), ar = amount.getBoundingClientRect(), hr = hero.getBoundingClientRect();
            return {
              text: amount.textContent.trim(),
              panelWide: panel.scrollWidth - panel.clientWidth,
              bodyWide: body.scrollWidth - body.clientWidth,
              heroWide: hero.scrollWidth - hero.clientWidth,
              amountWide: amount.scrollWidth - amount.clientWidth,
              doc: overflow_(),
              panel: [pr.left, pr.right],
              content: [br.left + (parseFloat(bcs.paddingLeft) || 0), br.right - (parseFloat(bcs.paddingRight) || 0)],
              amountRect: [ar.left, ar.right, ar.top, ar.bottom],
              bodyRect: [br.left, br.right, br.top, br.bottom],
              heroRect: [hr.left, hr.right, hr.top, hr.bottom],
            };
          })()`);
          expect(/€999,999,999,999\.99/.test(fit.text), `the huge amount reads ${JSON.stringify(fit.text)}`);
          expect(
            fit.panelWide <= 1 && fit.bodyWide <= 1 && fit.heroWide <= 1 && fit.amountWide <= 1 && fit.doc <= 0,
            `the huge amount overflows: ${JSON.stringify(fit)}`,
          );
          expect(
            fit.amountRect[0] >= fit.content[0] - 0.5 && fit.amountRect[1] <= fit.content[1] + 0.5,
            `the amount spans ${fit.amountRect[0]}..${fit.amountRect[1]}, outside ${fit.content[0]}..${fit.content[1]}`,
          );
          expect(
            fit.amountRect[2] >= fit.bodyRect[2] - 0.5 && fit.amountRect[3] <= fit.bodyRect[3] + 0.5,
            `the amount is clipped vertically: ${fit.amountRect} in ${fit.bodyRect}`,
          );
          await finished(page);
        });
      });
    }
  }

  await withState('details', '', async (dev) => {
    await check('the purchase sheet keeps its tap targets at least 44 pixels', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      await openChooser(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #cat-search'); i.value = 'e'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const small = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const els = [
          ['close', sheet.querySelector('.shut')],
          ['title', sheet.querySelector('.title-edit')],
          ['category card', sheet.querySelector('.cat-card')],
          ...[...sheet.querySelectorAll('.scope-seg label')].map((el) => ['scope', el]),
          ['search', sheet.querySelector('#cat-search')],
          ['search clear', sheet.querySelector('.search-clear')],
          ...[...sheet.querySelectorAll('.pin-opt')].map((el) => ['pinned', el]),
          ...[...sheet.querySelectorAll('.cat-opt')].map((el) => ['option', el]),
        ].filter(([, el]) => el && el.offsetParent);
        return els.map(([name, el]) => {
          const r = el.getBoundingClientRect();
          return { name: name || el.className || el.tagName, w: r.width, h: r.height };
        }).filter((x) => x.w < 44 || x.h < 44);
      })()`);
      expect(small.length === 0, `controls under 44px: ${JSON.stringify(small)}`);
      await page.run(`(() => { const i = document.querySelector('#sheet #cat-search'); i.value = 'zzzz'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const nohit = await page.run(`(() => {
        const b = document.querySelector('#sheet .no-hit-clear');
        const r = b.getBoundingClientRect();
        return { w: r.width, h: r.height, shown: !!b.offsetParent };
      })()`);
      expect(nohit.shown && nohit.w >= 44 && nohit.h >= 44, `the Clear search button is ${nohit.w}x${nohit.h}`);
      await openRename(page);
      const rename = await page.run(`(() => {
        const form = document.querySelector('#sheet .rename');
        const items = [
          ['rename input', form.querySelector('#rename-input')],
          ['Cancel', [...form.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Cancel')],
          ['Save', form.querySelector('button[type=submit]')],
        ];
        return items.map(([name, el]) => {
          const r = el.getBoundingClientRect();
          return { name, w: r.width, h: r.height };
        }).filter((x) => x.w < 44 || x.h < 44);
      })()`);
      expect(rename.length === 0, `rename controls under 44px: ${JSON.stringify(rename)}`);
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet gives the category card and options hover and press feedback', async () => {
      const page = await open(dev.address, { width: 1280, height: 800 });
      await page.settled();
      await openPurchaseSheet(page, 'Corner Grocer');
      const centre = (selector, text) =>
        page.run(`(() => {
          const els = [...document.querySelectorAll(${quoted(selector)})].filter((e) => e.offsetParent && (!${quoted(text)} || e.textContent.includes(${quoted(text)})));
          const r = els[0].getBoundingClientRect();
          return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
        })()`);
      const look = (selector, text) =>
        page.run(`(() => {
          const el = [...document.querySelectorAll(${quoted(selector)})].find((e) => e.offsetParent && (!${quoted(text)} || e.textContent.includes(${quoted(text)})));
          const cs = getComputedStyle(el);
          return { bg: cs.backgroundColor, scale: cs.scale, transform: cs.transform, transition: cs.transitionDuration };
        })()`);
      const hoverPress = async (selector, text) => {
        await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 1, y: 1 });
        await pause(340);
        const before = await look(selector, text);
        const { x, y } = await centre(selector, text);
        await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
        await pause(260);
        const hover = await look(selector, text);
        await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
        await pause(400);
        const press = await look(selector, text);
        await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
        await pause(80);
        return { before, hover, press };
      };
      const card = await hoverPress('#sheet .cat-card', '');
      expect(card.hover.bg !== card.before.bg, `the category card does not change on hover: ${JSON.stringify(card)}`);
      expect(
        card.press.scale !== 'none' && card.press.scale !== '1' && parseFloat(card.press.scale) < 1,
        `the category card does not press: ${JSON.stringify(card.press)}`,
      );
      await page.until(`!!document.querySelector('#sheet .cat-exp.open')`, 'the chooser after the card press');
      await settleSheet(page);
      const pin = await hoverPress('#sheet .pin-opt:not(.on)', '');
      expect(pin.hover.bg !== pin.before.bg, `the pinned row does not change on hover: ${JSON.stringify(pin)}`);
      const tile = await hoverPress('#sheet .cat-opt:not([aria-pressed="true"])', 'Transport');
      expect(tile.hover.bg !== tile.before.bg, `the category option does not change on hover: ${JSON.stringify(tile)}`);
      expect(
        tile.press.scale !== 'none' && tile.press.scale !== '1' && parseFloat(tile.press.scale) < 1,
        `the category option does not press: ${JSON.stringify(tile.press)}`,
      );
      await page.until(`document.querySelector('#sheet .cat-card .cat-name')?.textContent === 'Transport'`, 'the tile choice from the press');
      await page.settled();
      // The two halves of the scope switch: the unselected half tints and presses, and the checked half
      // deepens on hover. Pressing the unselected half switches scope.
      const scopeUnchosen = await hoverPress('#sheet .scope-seg label', 'Every');
      expect(scopeUnchosen.hover.bg !== scopeUnchosen.before.bg, `the unselected scope row does not change on hover: ${JSON.stringify(scopeUnchosen)}`);
      expect(
        scopeUnchosen.press.scale !== 'none' && scopeUnchosen.press.scale !== '1' && parseFloat(scopeUnchosen.press.scale) < 1,
        `the unselected scope row does not press: ${JSON.stringify(scopeUnchosen.press)}`,
      );
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the every-purchase scope from the pressed row');
      await settleSheet(page);
      const scopeChosen = await hoverPress('#sheet .scope-seg label', 'Every');
      expect(scopeChosen.hover.bg !== scopeChosen.before.bg, `the checked scope row does not change on hover: ${JSON.stringify(scopeChosen)}`);
      // Pressing on an already chosen scope must not switch it back.
      expect(
        scopeChosen.press.scale !== 'none' && scopeChosen.press.scale !== '1' && parseFloat(scopeChosen.press.scale) < 1,
        `the checked scope row does not press: ${JSON.stringify(scopeChosen.press)}`,
      );
      await page.until(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`, 'the scope to stay on every purchase');
      // While a category save is in flight the scope radios are disabled: neither half may react to the pointer.
      await page.run(`(() => {
        const ask = window.fetch;
        window.__releaseCategory = null;
        window.fetch = async (...args) => {
          const url = String(args[0]?.url || args[0]);
          if (url.includes('/category')) await new Promise((done) => { window.__releaseCategory = done; });
          return ask(...args);
        };
      })()`);
      await page.run(`[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl').textContent === 'Eating out').click()`);
      await page.until(`document.querySelector('#sheet .cat-panel')?.classList.contains('busy')`, 'the chooser busy state');
      const busyUnchosen = await hoverPress('#sheet .scope-seg label', 'This purchase');
      expect(busyUnchosen.hover.bg === busyUnchosen.before.bg, `the disabled scope row still changes on hover: ${JSON.stringify(busyUnchosen)}`);
      expect(busyUnchosen.press.scale === busyUnchosen.before.scale, `the disabled scope row still presses: ${JSON.stringify(busyUnchosen.press)}`);
      const busyChosen = await hoverPress('#sheet .scope-seg label', 'Every');
      expect(busyChosen.hover.bg === busyChosen.before.bg, `the checked disabled scope row still changes on hover: ${JSON.stringify(busyChosen)}`);
      expect(busyChosen.press.scale === busyChosen.before.scale, `the checked disabled scope row still presses: ${JSON.stringify(busyChosen.press)}`);
      expect(
        await page.run(`document.querySelector('#sheet .scope-seg input[value="merchant"]')?.checked`),
        'the disabled scope row switched scope on press',
      );
      await page.run(`window.__releaseCategory?.()`);
      await page.until(`!document.querySelector('#sheet .cat-panel')?.classList.contains('busy')`, 'the category save to settle');
      await page.settled();
      await finished(page);
    });
  });

  await withState('details', '', async (dev) => {
    await check('the purchase sheet orders Escape from the chooser, then rename, then the sheet', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await openPurchaseSheet(page, 'Quickdish.example');
      // Chooser open: Escape folds it and focuses the category card; the sheet stays.
      await openChooser(page);
      await page.run(`document.querySelector('#sheet .cat-opt').focus()`);
      await pressKey(page, 'Escape');
      await settleSheet(page);
      let now = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const card = sheet.querySelector('.cat-card');
        const exp = sheet.querySelector('.cat-exp');
        return {
          sheetOpen: !sheet.hidden,
          chooserOpen: exp.classList.contains('open'),
          expanded: card.getAttribute('aria-expanded'),
          inert: !!exp.querySelector('.cat-exp-in').hasAttribute('inert'),
          focusCard: document.activeElement === card,
          focusBody: document.activeElement === document.body,
        };
      })()`);
      expect(now.sheetOpen && !now.chooserOpen && now.expanded === 'false' && now.inert, `Escape with the chooser open left ${JSON.stringify(now)}`);
      expect(now.focusCard && !now.focusBody, 'Escape did not return focus to the category card');
      // Rename open with typed text: Escape cancels only the rename; the sheet stays.
      await openRename(page);
      await page.run(`(() => { const i = document.querySelector('#sheet #rename-input'); i.value = 'Not saved'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await pressKey(page, 'Escape');
      await settleSheet(page);
      now = await page.run(`(() => {
        const sheet = document.getElementById('sheet');
        const toggle = sheet.querySelector('.title-edit');
        return {
          sheetOpen: !sheet.hidden,
          formOpen: !!sheet.querySelector('.rename')?.offsetParent,
          focusTitle: document.activeElement === toggle,
          expanded: toggle.getAttribute('aria-expanded'),
          title: document.getElementById('sheet-title').textContent,
          focusBody: document.activeElement === document.body,
        };
      })()`);
      expect(now.sheetOpen && !now.formOpen && now.expanded === 'false', `Escape with rename open left ${JSON.stringify(now)}`);
      expect(now.focusTitle && !now.focusBody, 'Escape did not return focus to the title control');
      expect(now.title === 'Quickdish.example', `Escape changed the title to ${now.title}`);
      // With neither open, Escape closes the sheet and returns focus to its row.
      await pressKey(page, 'Escape');
      await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
      const closed = await page.run(`(() => {
        const el = document.activeElement;
        return { body: !el || el === document.body, row: !!el && el.closest && !!el.closest('.list button.buy') };
      })()`);
      expect(!closed.body && closed.row, `Escape closing the sheet left focus at ${JSON.stringify(closed)}`);
      await finished(page);
    });
  });

  // The rename field and title state of the open purchase sheet, including inline leftovers.
  const readRename = (page) =>
    page.run(`(() => {
      const sheet = document.getElementById('sheet');
      const form = sheet.querySelector('.rename');
      const toggle = sheet.querySelector('.title-edit');
      const title = document.getElementById('sheet-title');
      return {
        open: !sheet.hidden && !!sheet.querySelector('.panel'),
        formShown: !!form?.offsetParent,
        formHidden: form?.hidden,
        formInert: form?.inert,
        pointerEvents: form?.style.pointerEvents,
        overflow: form?.style.overflow,
        expanded: toggle?.getAttribute('aria-expanded'),
        title: title?.textContent,
        titleShown: !!title?.offsetParent,
        titleInRow: !!toggle?.contains(title),
      };
    })()`);
  // Pauses the rename fold on the same Escape that starts it, so a following Escape lands before it settles.
  const escapeDuringFold = async (page) => {
    await page.run(`(() => {
      const freeze = (e) => {
        if (e.key !== 'Escape') return;
        document.querySelector('#sheet .rename')?.getAnimations({ subtree: true }).forEach((a) => a.pause());
        removeEventListener('keydown', freeze);
      };
      addEventListener('keydown', freeze);
    })()`);
    await pressKey(page, 'Escape');
    await page.until(
      `document.querySelector('#sheet .rename')?.getAnimations({ subtree: true }).some((a) => a.playState === 'paused')`,
      'the rename fold to pause',
    );
  };
  const cancelDuringFold = async (page) => {
    await page.run(`(() => {
      [...document.querySelectorAll('#sheet .rename button')].find((b) => b.textContent.trim() === 'Cancel').click();
      document.querySelector('#sheet .rename').getAnimations({ subtree: true }).forEach((a) => a.pause());
    })()`);
  };
  const expectRenameClean = (now, title, where) => {
    expect(now.open && now.formHidden && !now.formShown, `${where}: the rename form is showing: ${JSON.stringify(now)}`);
    expect(
      now.formInert === false && now.pointerEvents === '' && now.overflow === '',
      `${where}: the rename form kept inline or inert state: ${JSON.stringify(now)}`,
    );
    expect(
      now.titleShown && now.titleInRow && now.expanded === 'false' && now.title === title,
      `${where}: the title is wrong: ${JSON.stringify(now)}`,
    );
  };

  for (const state of ['details', 'categorised']) {
    const second = state === 'details' ? 'Corner Grocer' : 'Corner Shop';
    for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
      for (const dark of [false, true]) {
        await withState(state, '', async (dev) => {
          await check(
            `the purchase sheet closes on Escape while the rename field folds shut at ${width}x${height}, ${dark ? 'dark' : 'light'}, ${state}`,
            async () => {
              const page = await open(dev.address, { width, height }, dark);
              await page.settled();
              await openPurchaseSheet(page, 'Quickdish.example');
              await settleSheet(page);
              const firstTitle = await page.run(`document.getElementById('sheet-title').textContent`);
              await openRename(page);

              // Escape cancels the rename and starts its closing fold; Escape before the fold settles closes the sheet.
              await escapeDuringFold(page);
              const folding = await readRename(page);
              expect(
                folding.open && folding.formShown && folding.formHidden === false && folding.formInert,
                `the rename form was not mid-fold after Escape: ${JSON.stringify(folding)}`,
              );
              await pressKey(page, 'Escape');
              await page.until(`document.getElementById('sheet').hidden`, 'the second Escape to close the sheet');

              // Reopening another purchase shows the title in the title row with a fresh, hidden rename form.
              await openPurchaseSheet(page, second);
              await settleSheet(page);
              expectRenameClean(await readRename(page), second, 'after Escape closed the sheet mid-fold');

              // Cancel starts the same fold, and Escape during it closes the sheet too.
              await openRename(page);
              await cancelDuringFold(page);
              const canceling = await readRename(page);
              expect(
                canceling.open && canceling.formShown && canceling.formHidden === false && canceling.formInert,
                `the rename form was not mid-fold after Cancel: ${JSON.stringify(canceling)}`,
              );
              await pressKey(page, 'Escape');
              await page.until(`document.getElementById('sheet').hidden`, 'Escape during the Cancel fold to close the sheet');

              await openPurchaseSheet(page, 'Quickdish.example');
              await settleSheet(page);
              expectRenameClean(await readRename(page), firstTitle, 'after Escape closed the sheet mid-Cancel fold');
              await finished(page);
            },
          );
        });
      }
    }
  }

  for (const dark of [false, true]) {
    await withState('details', '', async (dev) => {
      await check(
        `the purchase sheet closes on Escape after renaming cancels at once under reduced motion at 390x844, ${dark ? 'dark' : 'light'}`,
        async () => {
          const page = await openReduced(dev, phone, dark);
          await page.settled();
          await openPurchaseSheet(page, 'Quickdish.example');
          const title = await page.run(`document.getElementById('sheet-title').textContent`);
          await openRename(page);
          await pressKey(page, 'Escape');
          await settleSheet(page);
          let now = await readRename(page);
          expect(now.open && now.formHidden && !now.formShown, `Escape left the rename form open under reduced motion: ${JSON.stringify(now)}`);
          expect(now.titleShown && now.titleInRow && now.expanded === 'false' && now.title === title, `Escape left the title wrong: ${JSON.stringify(now)}`);
          await pressKey(page, 'Escape');
          await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
          await openPurchaseSheet(page, 'Corner Grocer');
          await settleSheet(page);
          expectRenameClean(await readRename(page), 'Corner Grocer', 'after reduced-motion Escape closed the sheet');
          await finished(page);
        },
      );
    });
  }

  for (const [width, height] of [[360, 640], [390, 844], [1280, 800]]) {
    for (const dark of [false, true]) {
      await withState('categorised', '', async (dev) => {
        await check(
          `the purchase sheet has no horizontal overflow at ${width}x${height}, ${dark ? 'dark' : 'light'}`,
          async () => {
            const page = await open(dev.address, { width, height }, dark);
            await page.settled();
            const worth = () =>
              page.run(`(() => {
                const sheet = document.getElementById('sheet');
                const panel = sheet.querySelector('.panel');
                const body = sheet.querySelector('.sheet-body');
                const head = sheet.querySelector('.sheet-head');
                const close = sheet.querySelector('.shut');
                const scope = sheet.querySelector('.scope-seg');
                const catPanel = sheet.querySelector('.cat-panel');
                const grid = sheet.querySelector('#cat-grid');
                const exp = sheet.querySelector('.cat-exp');
                const r = (el) => { const b = el.getBoundingClientRect(); return [b.left, b.right, b.top, b.bottom]; };
                return {
                  doc: overflow_(),
                  panel: r(panel),
                  close: r(close),
                  panelWide: panel.scrollWidth - panel.clientWidth,
                  bodyWide: body.scrollWidth - body.clientWidth,
                  headWide: head.scrollWidth - head.clientWidth,
                  scopeWide: scope ? scope.scrollWidth - scope.clientWidth : 0,
                  catWide: catPanel ? catPanel.scrollWidth - catPanel.clientWidth : 0,
                  gridWide: grid ? grid.scrollWidth - grid.clientWidth : 0,
                  expWide: exp ? exp.scrollWidth - exp.clientWidth : 0,
                  vw: innerWidth,
                  vh: innerHeight,
                };
              })()`);
            const onScreen = (r, what) => {
              expect(r.doc <= 0, `${what}: the page is ${r.doc}px wider than the window`);
              expect(r.panelWide <= 1 && r.bodyWide <= 1 && r.headWide <= 1, `${what}: the sheet overflows sideways: ${JSON.stringify(r)}`);
              expect(r.scopeWide <= 1 && r.catWide <= 1 && r.gridWide <= 1 && r.expWide <= 1, `${what}: the chooser overflows sideways: ${JSON.stringify(r)}`);
              expect(r.panel[2] >= -0.5 && r.panel[3] <= r.vh + 0.5, `${what}: the panel spans ${r.panel[2]}..${r.panel[3]} of ${r.vh}`);
              expect(r.close[0] >= 0 && r.close[1] <= r.vw + 0.5 && r.close[2] >= 0 && r.close[3] <= r.vh + 0.5, `${what}: Close sits at ${r.close} of ${r.vw}x${r.vh}`);
            };
            await openPurchaseSheet(page, 'The Old Town Artisanal Grocery');
            onScreen(await worth(), 'with the long merchant title');
            await openChooser(page);
            onScreen(await worth(), 'with the chooser open');
            await openRename(page);
            onScreen(await worth(), 'with rename open');
            const input = await page.run(`(() => {
              const r = document.querySelector('#sheet #rename-input').getBoundingClientRect();
              return [r.left, r.right, r.top, r.bottom, innerWidth, innerHeight];
            })()`);
            expect(input[0] >= 0 && input[1] <= input[4] + 0.5 && input[2] >= 0 && input[3] <= input[5] + 0.5, `the rename input sits at ${input}`);
            await closePurchaseSheet(page);
            await page.settled();
            await openPurchaseSheet(page, 'Corner Shop');
            onScreen(await worth(), 'with the long category name');
            const card = await catCard(page);
            expect(card.wide <= 0, `the long category card overflows by ${card.wide}px`);
            await openChooser(page);
            onScreen(await worth(), 'with the long category in the chooser');
            await finished(page);
          },
        );
      });
    }
  }

  // ---- the purchase list: compact statement rows for every kind of purchase

  // Reads one purchase's row from the list, as a statement row shows it.
  const listRow = (page, name) =>
    page.run(`(() => {
      const row = [...document.querySelectorAll('.list button.buy')].find(
        (b) => b.querySelector('.buy-name')?.textContent === ${quoted(name)},
      );
      if (!row) return null;
      const box = (el) => { if (!el) return null; const b = el.getBoundingClientRect(); return [b.left, b.top, b.right, b.bottom, b.width, b.height]; };
      const style = (el) => el ? getComputedStyle(el) : null;
      const nameEl = row.querySelector('.buy-name');
      const what = row.querySelector('.what');
      const meta = row.querySelector('.buy-meta');
      const cat = row.querySelector('.cat-mi');
      const catName = cat?.querySelector('.cat-label');
      const amt = row.querySelector('.buy-amt .amt');
      const orig = row.querySelector('.buy-amt .orig');
      const pending = row.querySelector('.mini-tag.pending');
      const refund = row.querySelector('.mini-tag.refund');
      const pager = document.querySelector('.pager');
      return {
        cls: String(row.className),
        dataK: row.getAttribute('data-k'),
        name: nameEl?.textContent || '',
        nameBox: box(nameEl),
        nameStyle: nameEl ? { overflow: style(nameEl).overflowX, ellipsis: style(nameEl).textOverflow, nowrap: style(nameEl).whiteSpace } : null,
        whatBox: box(what),
        meta: meta?.textContent || '',
        catBox: box(cat),
        catName: catName?.textContent || '',
        catStyle: catName ? { overflow: style(catName).overflowX, ellipsis: style(catName).textOverflow, nowrap: style(catName).whiteSpace } : null,
        catKids: cat ? [...cat.children].map((c) => c.tagName.toLowerCase() + (c.getAttribute('class') ? '.' + c.className : '')) : [],
        catText: cat?.textContent.trim() || '',
        catSrc: cat?.hasAttribute('data-src') || false,
        catTitle: cat?.getAttribute('title') || null,
        catSr: !!cat?.querySelector('.sr'),
        dashed: !!cat?.querySelector('svg rect[stroke-dasharray]'),
        cross: !!cat?.querySelector('svg path'),
        svg: !!cat?.querySelector('svg'),
        amount: amt?.textContent || '',
        amountBox: box(amt),
        amountColor: amt ? style(amt).color : null,
        amountBack: !!amt && amt.className.includes('back'),
        orig: orig?.textContent || '',
        origBox: box(orig),
        pending: pending ? {
          text: pending.textContent.trim(),
          label: pending.getAttribute('aria-label'),
          title: pending.getAttribute('title'),
          dot: !!pending.querySelector('i'),
          animation: pending.querySelector('i') ? style(pending.querySelector('i')).animationName : null,
          duration: pending.querySelector('i') ? style(pending.querySelector('i')).animationDuration : null,
          iteration: pending.querySelector('i') ? style(pending.querySelector('i')).animationIterationCount : null,
          box: box(pending),
        } : null,
        refund: refund ? {
          text: refund.textContent.trim(),
          icon: !!refund.querySelector('svg'),
          box: box(refund),
        } : null,
        rowBox: box(row),
        over: row.scrollWidth - row.clientWidth,
        pagerOver: pager ? pager.scrollWidth - pager.clientWidth : 0,
        docOver: overflow_(),
        vw: innerWidth,
      };
    })()`);

  for (const size of [
    { width: 360, height: 640 },
    { width: 390, height: 844 },
    { width: 1280, height: 800 },
  ]) {
    for (const dark of [false, true]) {
      const look = `${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      await withState('categorised', '', async (dev) => {
        const fresh = async () => {
          const page = await open(dev.address, size, dark);
          await page.settled();
          return page;
        };

        await check(`the purchase list marks a pending purchase with a tag and a label at ${look}`, async () => {
          const page = await fresh();
          const waited = await listRow(page, 'TIDEWATER');
          const booked = await listRow(page, 'Corner Shop');
          expect(waited && booked, 'the pending or a booked row is missing from the list');
          expect(waited.pending, `the pending purchase shows no tag: ${waited.meta}`);
          expect(waited.pending.text === 'Pending' && waited.pending.dot, `the pending tag reads ${JSON.stringify(waited.pending)}`);
          expect(/pending/i.test(waited.pending.label || ''), `the pending tag is labelled ${JSON.stringify(waited.pending.label)}`);
          expect(
            waited.pending.animation === 'blinkdot' && waited.pending.duration === '1.5s' && waited.pending.iteration === 'infinite',
            `the pending dot's pulse reads ${JSON.stringify({ name: waited.pending.animation, duration: waited.pending.duration, iteration: waited.pending.iteration })}`,
          );
          expect(waited.cls.includes('pending-row'), `the pending row has class ${JSON.stringify(waited.cls)}`);
          expect(waited.amountColor !== booked.amountColor, `the pending amount is coloured like a booked one: ${waited.amountColor}`);
          expect(waited.pending.box[2] <= waited.rowBox[2] + 0.5 && waited.pending.box[3] <= waited.rowBox[3] + 0.5, `the pending tag sits at ${waited.pending.box} in a row at ${waited.rowBox}`);
          await finished(page);
        });

        await check(`the purchase list shows uncategorised rows with the dashed icon and name at ${look}`, async () => {
          const page = await fresh();
          for (const name of ['Roaming Data Store Trip*Bundle', 'Harbour Cafe']) {
            const row = await listRow(page, name);
            expect(row, `the ${name} row is missing from the list`);
            expect(row.catName === 'Uncategorised', `the ${name} category reads ${JSON.stringify(row.catName)}`);
            expect(row.dashed && !row.cross, `the ${name} row does not use the dashed uncategorised icon: ${JSON.stringify(row.svg)}`);
            expect(row.catBox[0] >= row.rowBox[0] - 0.5 && row.catBox[2] <= row.rowBox[2] + 0.5, `the ${name} category overflows its row: ${row.catBox} in ${row.rowBox}`);
          }
          await finished(page);
        });

        await check(`the purchase list keeps long merchant and category names inside the row at ${look}`, async () => {
          const page = await fresh();
          for (const name of ['The Old Town Artisanal Grocery', 'Corner Shop']) {
            const row = await listRow(page, name);
            expect(row, `the ${name} row is missing from the list`);
            expect(row.name === name, `the row names the merchant ${JSON.stringify(row.name)}`);
            expect(row.nameBox[2] <= row.whatBox[2] + 0.5 && row.nameBox[2] <= row.amountBox[0] + 0.5, `the ${name} name reaches ${row.nameBox[2]} past its column ending at ${row.whatBox[2]}`);
            expect(row.catBox[0] >= row.rowBox[0] - 0.5 && row.catBox[2] <= row.whatBox[2] + 0.5 && row.catBox[2] <= row.amountBox[0] + 0.5, `the ${name} category reaches ${row.catBox[2]} past its column ending at ${row.whatBox[2]}`);
            expect(row.nameBox[0] >= 0 && row.nameBox[2] <= row.vw + 0.5, `the ${name} row extends off screen at ${row.nameBox} of ${row.vw}`);
            expect(row.nameStyle.overflow === 'hidden' && row.nameStyle.ellipsis === 'ellipsis', `the ${name} name trims with ${JSON.stringify(row.nameStyle)}`);
            expect(row.catStyle.overflow === 'hidden' && row.catStyle.ellipsis === 'ellipsis', `the ${name} category trims with ${JSON.stringify(row.catStyle)}`);
            expect(row.over <= 0 && row.pagerOver <= 0 && row.docOver <= 0, `the ${name} row overflows sideways: ${JSON.stringify({ row: row.over, pager: row.pagerOver, doc: row.docOver })}`);
          }
          await finished(page);
        });

        await check(`the purchase list shows only the category icon and name in each row at ${look}`, async () => {
          const page = await fresh();
          const cases = [
            ['Corner Shop', 'Specialist kitchenware & tools'],
            ['Harbour Cafe', 'Uncategorised'],
            ['The Old Town Artisanal Grocery', 'Household & cleaning'],
            ['TIDEWATER', 'Bills & utilities'],
            ['Roaming Data Store Trip*Bundle', 'Uncategorised'],
          ];
          for (const [name, category] of cases) {
            const row = await listRow(page, name);
            expect(row, `the ${name} row is missing from the list`);
            expect(row.catName === category, `the ${name} category reads ${JSON.stringify(row.catName)}, not ${category}`);
            expect(row.catText === category, `the ${name} category line carries extra text ${JSON.stringify(row.catText)}`);
            expect(row.catKids.length === 2 && row.catKids[0] === 'svg' && row.catKids[1] === 'span.cat-label', `the ${name} category line holds ${JSON.stringify(row.catKids)}`);
            expect(!row.catSrc && row.catTitle === null && !row.catSr, `the ${name} row still carries a source marker: ${JSON.stringify({ src: row.catSrc, title: row.catTitle, sr: row.catSr })}`);
            expect(row.catBox[0] >= row.rowBox[0] - 0.5 && row.catBox[2] <= row.whatBox[2] + 0.5, `the ${name} category overflows its column: ${row.catBox} in ${row.whatBox}`);
          }
          await finished(page);
        });

        await check(`the purchase list shows money-back and foreign amounts at ${look}`, async () => {
          const page = await fresh();
          const back = await listRow(page, 'Wardrobestreetshop');
          expect(back, 'the money-back row is missing from the list');
          expect(/^\+€34\.60$/.test(back.amount) && back.amountBack, `the money-back amount reads ${JSON.stringify(back.amount)}`);
          expect(back.refund && back.refund.text === 'Money back' && back.refund.icon, `the money-back tag reads ${JSON.stringify(back.refund)}`);
          expect(back.refund.box[2] <= back.rowBox[2] + 0.5, `the money-back tag overflows its row`);
          const pounds = await listRow(page, 'Copper Kettle Inn');
          expect(pounds, 'the foreign-currency row is missing from the list');
          expect(pounds.orig === '£48.75', `the original amount reads ${JSON.stringify(pounds.orig)}`);
          expect(/^€/.test(pounds.amount), `the translated amount reads ${JSON.stringify(pounds.amount)}`);
          expect(pounds.origBox[2] <= pounds.rowBox[2] + 0.5 && pounds.origBox[1] >= pounds.amountBox[3] - 1, `the original currency line sits at ${pounds.origBox} under ${pounds.amountBox}`);
          const tenge = await listRow(page, 'Quickdish.example');
          expect(tenge, 'the row paid in tenge is missing from the list');
          expect(tenge.orig === 'in KZT', `the tenge row's original line reads ${JSON.stringify(tenge.orig)}`);
          await finished(page);
        });

        await check(`the purchase list opens the sheet from a row and returns focus after close at ${look}`, async () => {
          const page = await fresh();
          const row = await page.run(`(() => {
            const b = [...document.querySelectorAll('.list button.buy')].find((x) => x.querySelector('.buy-name')?.textContent === 'Corner Shop');
            if (!b) return null;
            const k = b.dataset.k;
            b.focus({ preventScroll: true });
            b.click();
            return k;
          })()`);
          expect(row, 'the Corner Shop row is missing from the list');
          await page.until(`!document.getElementById('sheet').hidden`, 'the purchase details');
          await page.until(`document.getElementById('sheet-title')?.textContent === 'Corner Shop'`, 'the sheet title');
          await page.run(`document.querySelector('#sheet .shut').click()`);
          await page.until(`document.getElementById('sheet').hidden`, 'the purchase sheet to close');
          await page.until(`document.activeElement?.dataset?.k === ${quoted(row)}`, 'focus back on the row');
          const back = await page.run(`(() => {
            const el = document.activeElement;
            return { k: el?.dataset?.k || '', name: el?.querySelector?.('.buy-name')?.textContent || '', buy: !!el?.closest?.('.list') };
          })()`);
          expect(back.buy && back.k === row && back.name === 'Corner Shop', `focus returned to ${JSON.stringify(back)}`);
          await finished(page);
        });

        await check(`the purchase list keeps focus on the renamed purchase’s row after closing at ${look}`, async () => {
          const page = await fresh();
          try {
            const id = await rowId(page, 'Corner Shop');
            expect(id, 'the Corner Shop row carries no purchase id');
            // Rename, then close with a real mouse click on Close.
            await openPurchaseSheet(page, 'Corner Shop');
            await renameTo(page, 'Saved Name', 'Saved Name');
            await clickCloseAt(page);
            await page.until(`document.getElementById('sheet').hidden`, 'the purchase sheet to close');
            await expectRowFocus(page, 'Saved Name', id);
            // Rename again, then close with Escape.
            await openPurchaseSheet(page, 'Saved Name');
            await renameTo(page, 'Another Name', 'Another Name');
            await pressKey(page, 'Escape');
            await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
            await expectRowFocus(page, 'Another Name', id);
          } finally {
            await ask(page, 'PATCH', '/api/merchants', { merchant: 'Corner Grocer', name: 'Corner Shop' });
            await finished(page);
          }
        });

        await check(`the purchase list keeps focus on the restored bank-name row after closing at ${look}`, async () => {
          const page = await fresh();
          try {
            const id = await rowId(page, 'Corner Shop');
            expect(id, 'the Corner Shop row carries no purchase id');
            await openPurchaseSheet(page, 'Corner Shop');
            await renameTo(page, 'Saved Name', 'Saved Name');
            await renameTo(page, '', 'Corner Grocer');
            await clickCloseAt(page);
            await page.until(`document.getElementById('sheet').hidden`, 'the purchase sheet to close');
            await expectRowFocus(page, 'Corner Grocer', id);
          } finally {
            await ask(page, 'PATCH', '/api/merchants', { merchant: 'Corner Grocer', name: 'Corner Shop' });
            await finished(page);
          }
        });

        await check(`the purchase list keeps focus on a category-saved row after closing at ${look}`, async () => {
          const page = await fresh();
          let original = null;
          try {
            const id = await rowId(page, 'Corner Shop');
            expect(id, 'the Corner Shop row carries no purchase id');
            original = await page.run(`(() => {
              const p = budget.view.page.period.days.flatMap((d) => d.purchases).find((x) => x.name === 'Corner Shop');
              return p ? { id: p.id, categoryId: p.categoryId } : null;
            })()`);
            expect(original && original.id === id && original.categoryId, `the Corner Shop purchase reads ${JSON.stringify(original)}`);
            await openPurchaseSheet(page, 'Corner Shop');
            await openChooser(page);
            await page.run(
              `[...document.querySelectorAll('#sheet .cat-opt')].find((b) => b.querySelector('.lbl')?.textContent === 'Eating out').click()`,
            );
            await page.until(`document.querySelector('#sheet .cat-name')?.textContent === 'Eating out'`, 'the chosen category');
            await page.until(`!document.querySelector('#sheet .cat-panel')?.classList.contains('busy')`, 'the category save to settle');
            await settleSheet(page);
            await page.settled();
            await clickCloseAt(page);
            await page.until(`document.getElementById('sheet').hidden`, 'the purchase sheet to close');
            await expectRowFocus(page, 'Corner Shop', id);
            const row = await listRow(page, 'Corner Shop');
            expect(row && row.catName === 'Eating out', `the saved category row reads ${JSON.stringify(row && row.catName)}`);
          } finally {
            if (original) {
              await ask(page, 'PUT', `/api/purchases/${encodeURIComponent(original.id)}/category`, {
                merchant: false,
                categoryId: original.categoryId,
              });
            }
            await finished(page);
          }
        });

        await check(`the purchase list has no horizontal overflow at ${look}`, async () => {
          const page = await fresh();
          await fits(page);
          const rows = await page.run(`(() => {
            const all = [...document.querySelectorAll('.list button.buy')];
            const pager = document.querySelector('.pager');
            return {
              doc: overflow_(),
              pager: pager.scrollWidth - pager.clientWidth,
              rows: all.map((r) => [r.querySelector('.buy-name')?.textContent || '', r.scrollWidth - r.clientWidth, r.getBoundingClientRect().right - innerWidth]),
            };
          })()`);
          expect(rows.rows.length >= 10, `the list shows only ${rows.rows.length} rows`);
          expect(rows.doc <= 0 && rows.pager <= 1, `the list is wider than the window: ${JSON.stringify(rows)}`);
          for (const [name, over, past] of rows.rows) {
            expect(over <= 1 && past <= 0.5, `the ${name} row overflows: ${JSON.stringify({ over, past })}`);
          }
          await finished(page);
        });
      });
    }
  }

  for (const dark of [false, true]) {
    await withState('categorised', '', async (dev) => {
      await check(`the purchase list keeps the pending dot still under reduced motion at 390x844, ${dark ? 'dark' : 'light'}`, async () => {
        const page = await openReduced(dev, { width: 390, height: 844 }, dark);
        await page.settled();
        const waited = await listRow(page, 'TIDEWATER');
        expect(waited && waited.pending, 'the pending purchase shows no tag');
        expect(
          waited.pending.animation === 'none' && waited.pending.duration === '0s' && waited.pending.iteration === '1',
          `the reduced-motion pending dot pulses ${JSON.stringify({ name: waited.pending.animation, duration: waited.pending.duration, iteration: waited.pending.iteration })}`,
        );
        await finished(page);
      });

      await check(`the purchase list keeps focus on the renamed row after closing under reduced motion at 390x844, ${dark ? 'dark' : 'light'}`, async () => {
        const page = await openReduced(dev, { width: 390, height: 844 }, dark);
        await page.settled();
        const id = await rowId(page, 'Corner Shop');
        expect(id, 'the Corner Shop row carries no purchase id');
        await openPurchaseSheet(page, 'Corner Shop');
        await renameTo(page, 'Saved Name', 'Saved Name');
        await pressKey(page, 'Escape');
        await page.until(`document.getElementById('sheet').hidden`, 'Escape to close the sheet');
        await expectRowFocus(page, 'Saved Name', id);
        await finished(page);
      });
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
    expect(JSON.stringify(back.period.days) === JSON.stringify(before.period.days), 'the purchases did not come back as they were');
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

      // every figure of the page, the details of a purchase included
      const text = await page.run(`document.querySelector('.screen').innerText`);
      const euros = await page.run(`(() => {
        const shown = [document.querySelector('#app > .screen')];
        return shown.map((e) => e.innerText).join('\\n').match(/^(?!Translated from).*€.*/gm);
      })()`);
      expect(!euros, `euros are left on a page in tenge: ${euros}`);
      expect(/Translated from euros, €1 = ₸\d+/.test(text), 'the page does not say that it is translated, and at what rate');
      expect(!/₸\d+\.\d\d\b/.test(text), 'tenge is shown with decimals');
      await fits(page);
      await snap(page, 'week-tenge');
      await page.run(`document.querySelector('.list button.buy').click()`);
      await page.until(`!document.getElementById('sheet').hidden`, 'the details');
      await pause(700);
      const sheet = await page.run(`document.getElementById('sheet').innerText`);
      expect(/₸[\d,]+/.test(sheet) && /Taken from the account: €\d+\.\d\d/.test(sheet), `the details read: ${sheet.split('\\n').slice(0, 4)}`);
      expect(!/rate/i.test(sheet.replace(/Taken from the account/, '')), 'the details have a row for a rate');
      await snap(page, 'purchase-tenge');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await page.until(`document.getElementById('sheet').hidden`, 'the details to close');
      expect(!(await page.run(`!!byText_('[role=menuitem], button', 'Settings')`)), 'a member is offered Settings');

      // another person's page is as it was
      await as('alex@example.com');
      expect(/^€/.test(await balance()), `Alex sees ${await balance()}`);
      expect(!/₸/.test(await page.run(`document.querySelector('.screen').innerText`)), 'tenge shows on the admin’s page');
      await snap(page, 'week-admin-euros');
      await inSettings(page);
      expect(/€/.test(await page.run(`top_().innerText`)) && !/₸/.test(await page.run(`top_().innerText`)), 'Settings is not in euros');
    } finally {
      await signOut();
    }
    await fits(page);
    await finished(page);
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
