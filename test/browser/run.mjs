// Opens the whole app, as the development program serves it, in a headless Chrome: the pages people use, at
// a phone's size and a computer's, light and dark. Run it from anywhere: node test/browser/run.mjs
// It needs Go and an installed Chrome (or CHROME=/path/to/chrome), and skips with a message without one.
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { findChrome, launchChrome, startDev } from './cdp.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const phone = { width: 390, height: 844 };
const computer = { width: 1280, height: 800 };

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
  checks++;
  try {
    await work();
    console.log(`ok    ${name}`);
  } catch (err) {
    failures.push(name);
    console.log(`FAIL  ${name}\n      ${String(err.message).split('\n').join('\n      ')}`);
  }
}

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

  // ---- every size and theme, with nothing wider than the window and no error

  const looks = [
    ['usual', ''],
    ['month', ''],
    ['pending', ''],
    ['disconnected-unread-member', ''],
    ['new-member', ''],
    ['setup', ''],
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
        const [height, low, top] = await page.run(`(() => {
          const line = document.querySelector('.sync').getBoundingClientRect();
          return [line.height, line.bottom, document.querySelector('.big').getBoundingClientRect().top];
        })()`);
        expect(height > 30, 'the age line no longer wraps here, so this check shows nothing');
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
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
      await page.until(`heading_() === 'Your profile' && [...top_().querySelectorAll('input')].some((i) => i.value === 'Alex')`, 'the profile');
      await fits(page);
      await finished(page);
    });

    await check('Settings shows the budget and the banks, and opens each', async () => {
      const page = await open(dev.address, phone);
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Settings')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Settings').click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings');
      for (const section of ['Budget', 'People', 'Banks', 'Time']) {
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

  // ---- a member

  await withState('usual', 'sam', async (dev) => {
    await check('a member has no Settings, and the server refuses them', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      expect(!(await page.run(`!!byText_('[role=menuitem], button', 'Settings')`)), 'a member is offered Settings');
      // Sent from here, as the page would log the refusal; the program signs it in as Sam all the same.
      const answer = await fetch(dev.site + '/api/settings');
      expect(answer.status === 403, `the server answered ${answer.status} for Settings`);
      await finished(page);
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

  // ---- setup from the start

  await withState('setup', '', async (dev) => {
    await check('setup goes from the code through the bank to the budget', async () => {
      const page = await open(dev.address, phone);
      const type = (code) =>
        page.run(`(() => {
          const input = document.querySelector('input[name=code]');
          input.value = ${JSON.stringify(code)};
          input.dispatchEvent(new Event('input', { bubbles: true }));
          input.form.requestSubmit();
        })()`);
      await type('AAAAAAAA');
      await page.until(`!document.querySelector('p.wrong').hidden`, 'a wrong code to be refused');
      await page.until(() => dev.code(), 'the code in the log');
      await type(dev.code());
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

      await page.until(`location.origin !== ${JSON.stringify(dev.site)}`, 'the bank’s approval page');
      await page.until(`!!document.querySelector('button[value=yes]')`, 'the Allow button');
      await page.run(`document.querySelector('button[value=yes]').click()`);
      await page.until(`location.origin === ${JSON.stringify(dev.site)} && location.pathname === '/setup'`, 'the way back');
      await page.run(PAGE_HELPERS);

      await page.until(`heading_() === 'Which accounts do you spend from?' || /budget/i.test(heading_())`, 'the accounts or the budget');
      if ((await page.run('heading_()')) === 'Which accounts do you spend from?') {
        await page.run(`(() => {
          const first = top_().querySelector('label.way input:not(:disabled)');
          if (!first.checked) first.click();
          first.form.requestSubmit();
        })()`);
      }
      await page.until(`!!top_().querySelector('form button[type=submit]:not(:disabled), button.btn.main')
        && heading_() !== 'Looking for your budget' && heading_() !== 'Which accounts do you spend from?'`, 'the budget step');
      await fits(page);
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
      await finished(page, ['403 (Forbidden) ' + dev.site + '/api/setup/claim']);
    });
  });
} finally {
  await browser?.close();
  rmSync(scratch, { recursive: true, force: true });
}
console.log(failures.length ? `\n${failures.length} of ${checks} checks failed` : `\nall ${checks} checks passed`);
process.exit(failures.length ? 1 : 0);
