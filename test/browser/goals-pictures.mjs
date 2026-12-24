// Pictures of the states of the goals page and its sheets, for looking at, saved in SHOTS as
// <state>-<width>-<light|dark>.png. A name ending -2 or -3 before the width is the lower part of the same state.
// Without SHOTS nothing is done. ONLY='^goals picture usual ' takes one state alone.
import { join } from 'node:path';

export default async function pictures(helpers) {
  const { check, finished, household, mainPage, toGoals, still, press, typeInto, pickDay, stub, sheetWith, named } = helpers;
  const dir = process.env.SHOTS;
  if (!dir) return;

  const sizes = [{ width: 390, height: 844 }, { width: 1280, height: 900 }];

  // What scrolls: the sheet's body where one is up, else the page, or on a computer the part of it beside the top.
  const scroll = (page, by) =>
    page.run(`(() => {
      const scrolls = (e) => e.scrollHeight > e.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(e).overflowY);
      const box = document.querySelector('#sheet:not([hidden]) .sheet-body') || [top_(), ...top_().querySelectorAll('*')].find(scrolls);
      box.scrollTop = ${by === 'end' ? 'box.scrollHeight' : `box.clientHeight * ${by}`};
    })()`);

  async function shot(page, name, size, dark) {
    await still(page);
    await page.run('document.fonts.ready.then(() => true)');
    await page.settled();
    await page.shot(join(dir, `${name}-${size.width}-${dark ? 'dark' : 'light'}.png`));
  }

  // steps brings the state about on the goals page. lower takes the parts below the first, as [suffix, how far], and
  // only at the widths it names, if it names any.
  async function take(name, state, steps, { lower = [], main = false } = {}) {
    for (const size of sizes) {
      for (const dark of [false, true]) {
        await household(state, async (dev) => {
          await check(`goals picture ${name} ${size.width} ${dark ? 'dark' : 'light'}`, async () => {
            const page = await mainPage(dev, size, { dark, moving: true });
            // Twice the points of the screen, as the screens people hold have.
            await page.send('Emulation.setDeviceMetricsOverride', { ...size, deviceScaleFactor: 2, mobile: size.width < 600 });
            if (!main) await toGoals(page);
            await steps?.(page, dev);
            await shot(page, name, size, dark);
            for (const [suffix, by, widths = [390, 1280]] of lower) {
              if (!widths.includes(size.width)) continue;
              await scroll(page, by);
              await shot(page, `${name}-${suffix}`, size, dark);
            }
            await finished(page);
          });
        });
      }
    }
  }

  const goalSheet = async (page, dev, name = 'Washing machine') => {
    const { id } = await named(dev, name);
    await press(page, `.gl-card[data-goal="${id}"] .gl-head`);
    await sheetWith(page, '.gl-detail');
  };
  const fromSheet = (action, has) => async (page, dev) => {
    await goalSheet(page, dev);
    await press(page, `#sheet [data-k="${action}"]`);
    await sheetWith(page, has);
    // The amount is selected, and the field focused, a moment after the sheet is up.
    if (has === '.gl-amtform') await page.until(`document.activeElement?.name === 'amount'`, 'the amount to be selected');
  };
  // With no room there is no plan, and the button goes on saying Add.
  const typed = (name, price, more, planned = true) => async (page) => {
    await press(page, '[data-key=new]');
    await sheetWith(page, 'form.gl-add');
    // The name takes the focus once the sheet is up.
    await page.until(`document.activeElement?.name === 'name'`, 'the name to be focused');
    await typeInto(page, '#sheet input[name=name]', name);
    await typeInto(page, '#sheet input[name=price]', price);
    if (planned) await page.until(`!/^Add$/.test(document.querySelector('#sheet form button[type=submit]').textContent)`, 'the plan');
    await more?.(page);
  };

  await take('menu', 'goals-usual', async (page) => {
    await press(page, '.acct .me');
    await page.until(`!!byText_('.acct .menu .goals', 'Goals')`, 'the menu');
  }, { main: true });
  await take('main-next', 'goals-main-next', null, { main: true });

  await take('usual', 'goals-usual');
  for (const state of ['empty', 'nobudget', 'kzt', 'later', 'never', 'full', 'overspent']) await take(state, `goals-${state}`);
  await take('long', 'goals-long', null, { lower: [['2', 'end', [390]]] });
  await take('twelve', 'goals-twelve', null, { lower: [['2', 'end']] });
  await take('many', 'goals-many', null, { lower: [['2', 0.85], ['3', 'end', [390]]] });

  await take('goal', 'goals-usual', goalSheet, { lower: [['2', 'end']] });
  await take('people-five', 'goals-people-five', goalSheet, { lower: [['2', 'end']] });
  await take('add', 'goals-usual', typed('Tent', '240'));
  await take('add-soon', 'goals-usual', typed('New sofa', '1400', (page) => pickDay(page, '#sheet button[name=target]', '2027-03-01')));
  await take('add-buynow', 'goals-add-buynow', typed('Headphones', '95'));
  await take('add-full', 'goals-full', typed('New sofa', '1400', null, false));
  const failed = (label, ...lost) => async (page) => {
    for (const end of lost) await stub(page, 'POST', end, 'fail', true);
    await press(page, '#sheet form button[type=submit]');
    await page.until(`!!document.querySelector('#sheet .gl-failed')?.textContent.includes('${label}')`, label);
  };
  await take('add-failed', 'goals-usual', typed('Tent', '240', failed('Not saved', '/api/goals')));
  await take('add-doubt', 'goals-usual', typed('Tent', '240', failed('Not confirmed', '/api/goals', '/settle')));
  await take('putin', 'goals-usual', fromSheet('put', '.gl-amtform'));
  await take('takeout', 'goals-usual', fromSheet('out', '.gl-amtform'));
  await take('edit', 'goals-usual', fromSheet('edit', 'form.gl-edit'));
  await take('remove', 'goals-usual', fromSheet('remove', '.btn.danger'));
  await take('reached', 'goals-reached', async (page, dev) => {
    await goalSheet(page, dev, 'Standing desk');
    await press(page, '#sheet [data-k="put"]');
    await sheetWith(page, '.gl-amtform');
    await press(page, '#sheet form button[type=submit]', 'Put in');
    await sheetWith(page, '.gl-win');
  });
}
