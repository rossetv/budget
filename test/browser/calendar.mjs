// The calendar every date field opens: on the page of the day tracking starts, which takes no day to come, on a goal,
// which takes none that has passed, and on a budget and a line of the plan. Today is Wednesday 23 December 2026.
export default async function calendar(helpers) {
  const { withState, check, open, finished, phone, computer, expect, tap, type, inSettings, pressKey, typeDay, pickDay, clickAt, pause, quoted, fits, asJson } = helpers;

  const FIELD = `top_().querySelector('button[name=from]')`;
  const held = (page) => page.run(`${FIELD}.value`);
  const isOpen = (page) => page.run(`${FIELD}.getAttribute('aria-expanded') === 'true'`);
  const isOpenAt = (page) => page.run(`!!document.querySelector('.cal-card')`);
  const gone = (page) => page.until(`!document.querySelector('.cal')`, 'the calendar to go');
  const onDay = (page) => page.run(`document.activeElement.getAttribute('aria-label')`);
  const back = (page) => page.run(`document.activeElement === ${FIELD}`);
  // What is asked for replaces what the page was opened with, so its light colours are named again.
  const CALM = { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }, { name: 'prefers-color-scheme', value: 'light' }] };
  async function tracking(dev, size) {
    const page = await open(dev.address, size);
    await page.send('Emulation.setEmulatedMedia', CALM);
    await page.settled();
    await inSettings(page);
    await page.run(`top_().querySelector('button.sw-grand').click()`);
    await tap(page, 'button.row', 'Purchases since');
    await page.until(`!!${FIELD}`, 'the field');
    return page;
  }
  // Clicks what is shown there with a real mouse.
  async function click(page, find) {
    const [x, y] = await page.run(`(({ left, top, width, height }) => [left + width / 2, top + height / 2])(${find}.getBoundingClientRect())`);
    await clickAt(page, x, y);
  }
  const cell = (label) => `document.querySelector('.cal [aria-label=${quoted(label)}]')`;
  // Why a day typed is not taken, as it is seen and as a screen reader is told.
  const refusal = (page) =>
    page.run(`(() => {
      const alert = document.querySelector('.cal [role=alert]');
      return alert && alert.getClientRects().length && document.querySelector('.cal input').ariaInvalid === 'true' ? alert.textContent : '';
    })()`);
  const start = async (page) => {
    await gone(page);
    await click(page, FIELD);
    await page.until(`!!document.querySelector('.cal') && !document.querySelector('.cal').getAnimations({ subtree: true }).length`, 'the calendar');
  };

  await withState('usual', '', async (dev) => {
    for (const size of [phone, computer]) {
      await check(`calendar a day is picked with a press, and one the field cannot take is not, at ${size.width} wide`, async () => {
        const page = await tracking(dev, size);
        await start(page);
        const [left, top, right, bottom] = await page.run(`(({ left, top, right, bottom }) => [left, top, innerWidth - right, innerHeight - bottom])(document.querySelector('.cal-card').getBoundingClientRect())`);
        expect(Math.min(left, top, right, bottom) >= 0, `the calendar is cut off: ${[left, top, right, bottom]}`);
        await click(page, cell('Thursday 24 December 2026'));
        expect((await isOpen(page)) && !(await held(page)), 'it took a day to come');
        const said = await page.run(`[${cell('Thursday 24 December 2026')}.ariaDisabled, ${cell('Wednesday 23 December 2026')}.getAttribute('aria-current')].join()`);
        expect(said === 'true,date', `a day it cannot take and today are said as ${said}`);
        await click(page, `document.querySelector('.cal-title')`);
        await click(page, `document.querySelector('.cal-title')`);
        await click(page, `[...document.querySelectorAll('.cal-cell')].find((e) => e.textContent === '2024')`);
        await click(page, cell('February 2024'));
        await click(page, cell('Thursday 29 February 2024'));
        await gone(page);
        expect((await held(page)) === '2024-02-29' && (await page.run(`${FIELD}.textContent`)) === '29 Feb 2024', `the field shows ${await page.run(`${FIELD}.textContent`)}`);
        expect(await back(page), 'the field has not the focus');
        await start(page);
        expect((await page.run(`document.querySelector('.cal [aria-selected=true]').textContent`)) === '29', 'the day picked is not marked');
        await finished(page);
      });
    }

    await check('calendar the keys move by day, week, month and year, and Enter picks', async () => {
      const page = await tracking(dev, computer);
      await page.run(`${FIELD}.focus()`);
      await pressKey(page, 'ArrowDown');
      const seen = [await onDay(page)];
      for (const [key, how] of [['ArrowLeft'], ['ArrowUp'], ['Home'], ['End'], ['PageUp'], ['PageUp', { shift: true }], ['ArrowRight'], ['ArrowDown'], ['PageDown']]) {
        await pressKey(page, key, how);
        seen.push(await onDay(page));
      }
      const days = ['23 December 2026', '22 December 2026', '15 December 2026', '14 December 2026', '20 December 2026', '20 November 2026', '20 November 2025', '21 November 2025', '28 November 2025', '28 December 2025'];
      expect(seen.every((label, i) => label?.endsWith(` ${days[i]}`)), `the keys went ${seen.join(', ')}`);
      for (const type of ['keyDown', 'keyUp']) {
        await page.send('Input.dispatchKeyEvent', { type, key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, ...(type === 'keyDown' && { text: '\r' }) });
      }
      await gone(page);
      expect((await held(page)) === '2025-12-28' && (await back(page)), `Enter took ${await held(page)}`);
      await finished(page);
    });

    await check('calendar a day is typed in the ways people write one', async () => {
      const page = await tracking(dev, computer);
      for (const [typed, day] of [['7', '2026-12-07'], ['3 mar 26', '2026-03-03'], ['25 dec', '2025-12-25'], ['03042025', '2025-04-03'], ['29 feb', '2024-02-29'], ['2024-02-29', '2024-02-29']]) {
        await gone(page);
        await page.run(`${FIELD}.focus()`);
        await pressKey(page, 'ArrowDown');
        await typeDay(page, typed);
        await gone(page);
        expect((await held(page)) === day, `${typed} is taken as ${await held(page)}`);
      }
      // Neither a day there is not nor one to come.
      for (const [typed, why] of [['30/2/2026', 'Not a date'], ['24/12/2026', 'Still to come']]) {
        await page.run(`${FIELD}.focus()`);
        await pressKey(page, 'ArrowDown');
        await typeDay(page, typed);
        expect((await isOpen(page)) && (await held(page)) === '2024-02-29', `${typed} is taken as ${await held(page)}`);
        expect((await refusal(page)) === why, `${typed} is said to be ${quoted(await refusal(page))}`);
        await pressKey(page, 'Escape');
        await pressKey(page, 'Escape');
        await gone(page);
      }
      await finished(page);
    });

    await check('calendar Escape and a press outside close it alone, and Clear empties the field', async () => {
      const page = await tracking(dev, computer);
      await start(page);
      await pressKey(page, 'Escape');
      await gone(page);
      expect((await page.run('heading_()')) === 'Purchases' && (await back(page)), 'Escape went further than the calendar');
      await start(page);
      expect(!(await page.run(`!!document.querySelector('.cal-clear')`)), 'an empty field can be cleared');
      const at = await page.run(`(({ left, top }) => [left + 6, top + 6])(document.getElementById('app').getBoundingClientRect())`);
      await clickAt(page, ...at);
      await gone(page);
      expect((await page.run('heading_()')) === 'Purchases' && !(await held(page)), 'a press outside went further than the calendar');
      await start(page);
      await click(page, cell('Tuesday 22 December 2026'));
      await start(page);
      await click(page, `document.querySelector('.cal-clear')`);
      await gone(page);
      expect((await held(page)) === '' && (await page.run(`${FIELD}.textContent`)) === 'The beginning', 'the field is not empty');
      await finished(page);
    });
  }, '2026-12-23');

  // ---- on the other pages, and in the windows people have

  const small = { width: 320, height: 640 };
  const low = { width: 390, height: 600 };
  const visible = `[...document.querySelectorAll('button.date, button.gl-by')].filter((e) => e.getClientRects().length).at(-1)`;
  const still = (page) =>
    page.until(`document.getAnimations().every((a) => a.playState !== 'running' || a.effect.getComputedTiming().endTime === Infinity)`, 'the movement to end');
  async function at(dev, size, show, moving = false) {
    const page = await open(dev.address, size);
    if (!moving) await page.send('Emulation.setEmulatedMedia', CALM);
    await page.settled();
    await show(page);
    await page.until(`!!${visible}`, 'a date field');
    await still(page);
    return page;
  }
  async function goals(page) {
    await page.run(`budget.push('goals')`);
    await page.until(`!!budget.goals.data() && !!document.querySelector('.gl-card')`, 'the goals');
    await still(page);
  }
  const PLACES = {
    async 'New goal'(page) {
      await goals(page);
      await page.run(`budget.goalSheets.add()`);
      for (const [name, value] of [['name', 'New sofa'], ['price', '1400']]) {
        await page.run(`(() => { const input = document.querySelector('#sheet input[name=${name}]'); input.value = '${value}'; input.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      }
      // The plan says its finish by itself; the day it is wanted by is the person's to pick.
      await page.until(`/\\d/.test(document.querySelector('#sheet .gl-fin b')?.textContent) && document.querySelector('#sheet .gl-by')?.textContent === 'No date'`, 'the plan');
    },
    async Edit(page) {
      await goals(page);
      await page.run(`budget.goalSheets.open(budget.goals.data().goals.find((g) => g.name === 'Washing machine').id)`);
      await page.until(`!!document.querySelector('#sheet [data-k=edit]')`, 'the goal');
      await page.run(`document.querySelector('#sheet [data-k=edit]').click()`);
      await page.until(`!!document.querySelector('#sheet form.gl-edit')`, 'its form');
    },
    'New budget': (page) => page.run(`budget.push('budget', 'new')`),
    async Plan(page) {
      await page.run(`budget.push('plan-line', null)`);
      await page.until(`!!top_().querySelector('form [name=every]')`, 'the form');
      await type(page, 'form [name=every]', '2weeks');
    },
  };
  const opened = async (page) => {
    await gone(page);
    await click(page, visible);
    await page.until(`!!document.querySelector('.cal')`, 'the calendar');
    await still(page);
  };
  const box = (page, find) =>
    page.run(`(({ left, top, right, bottom, height }) => ({ left, top, right, bottom, height }))(${find}.getBoundingClientRect())`);
  // Touches at each of these points in turn, and lets go unless told to hold.
  async function drag(page, points, hold = false) {
    for (const [i, [x, y]] of points.entries()) {
      await page.send('Input.dispatchTouchEvent', { type: i ? 'touchMove' : 'touchStart', touchPoints: [{ x, y, id: 1 }] });
      await pause(20);
    }
    if (!hold) await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  }
  const along = (x, y, dx, dy) => Array.from({ length: 9 }, (_, i) => [x + (dx * i) / 8, y + (dy * i) / 8]);
  const title = (page) => page.run(`document.querySelector('.cal-title').textContent`);

  await withState('goals-usual', '', async (dev) => {
    for (const size of [phone, computer]) {
      await check(`calendar each month is as high, and each week of it, at ${size.width} wide`, async () => {
        const page = await at(dev, size, PLACES['New budget']);
        const heights = [];
        // Four weeks, five and six.
        for (const first of ['2027-02-01', '2027-04-01', '2027-08-01']) {
          await pickDay(page, 'button[name=first]', first);
          await opened(page);
          heights.push(await page.run(`[document.querySelector('.cal-card'), ...document.querySelectorAll('.cal-cell')].map((e) => Math.round(e.getBoundingClientRect().height)).filter((n, i, all) => all.indexOf(n) === i).join()`));
          await pressKey(page, 'Escape');
        }
        expect(new Set(heights).size === 1 && heights[0].split(',').length === 2, `the calendar and its days are ${heights.join(' then ')} high`);
        await finished(page);
      });
    }

    for (const [place, size] of [['New goal', phone], ['New goal', low], ['Edit', low], ['New budget', low], ['Plan', low], ['Edit', { width: 1280, height: 600 }], ['New budget', { width: 1280, height: 600 }]]) {
      await check(`calendar its field stays in sight on ${place} at ${size.width}x${size.height}`, async () => {
        const page = await at(dev, size, PLACES[place]);
        const was = await box(page, visible);
        await opened(page);
        const [field, card] = [await box(page, visible), await box(page, `document.querySelector('.cal-card')`)];
        const apart = field.bottom <= card.top || field.top >= card.bottom || field.right <= card.left || field.left >= card.right;
        expect(apart && field.top >= 0 && field.bottom <= size.height && card.bottom <= size.height, `the field is at ${quoted(field)} and the calendar at ${quoted(card)}`);
        await pressKey(page, 'Escape');
        await gone(page);
        await still(page);
        if (size.width < 600) expect((await box(page, visible)).top === was.top, 'what lies beneath did not go back');
        await finished(page);
      });
    }

    for (const place of ['New goal', 'Edit']) {
      await check(`calendar it stays inside the sheet’s sides on ${place} on a computer`, async () => {
        const page = await at(dev, computer, PLACES[place]);
        await opened(page);
        const [sheet, card] = [await box(page, `document.querySelector('#sheet .panel')`), await box(page, `document.querySelector('.cal-card')`)];
        expect(card.left >= sheet.left && card.right <= sheet.right, `the sheet goes from ${sheet.left} to ${sheet.right}, the calendar from ${card.left} to ${card.right}`);
        await finished(page);
      });
    }

    for (const size of [small, phone]) {
      for (const [place, day] of [['New goal', '2028-09-27'], ['Edit', '2028-09-27'], ['New budget', '2027-09-30'], ['Plan', '2027-09-29']]) {
        await check(`calendar a day is whole on one line on ${place} at ${size.width} wide`, async () => {
          const page = await at(dev, size, PLACES[place]);
          const name = await page.run(`${visible}.name`);
          await pickDay(page, `button[name=${name}]`, day);
          await still(page);
          const shown = await page.run(`(() => {
            const text = ${visible}.querySelector('.shown');
            const range = document.createRange();
            range.selectNodeContents(text);
            const icon = ${visible}.querySelector('svg').getBoundingClientRect().width;
            return { says: text.textContent, lines: new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size, cut: text.scrollWidth > text.clientWidth, icon };
          })()`);
          const [year, , dom] = day.split('-');
          expect(shown.lines === 1 && !shown.cut && shown.icon > 0 && shown.says.includes(year) && shown.says.includes(String(Number(dom))), `the field shows ${quoted(shown)}`);
          await fits(page);
          await finished(page);
        });
      }
    }

    await check('calendar a finger turns the month sideways, and pulls the calendar down to close it', async () => {
      const page = await at(dev, phone, PLACES['New budget'], true);
      const first = `${visible}.value`;
      const was = await page.run(first);
      await opened(page);
      const card = await box(page, `document.querySelector('.cal-card')`);
      const y = card.bottom - 150;
      const left = () => page.run(`document.querySelector('.cal [aria-label="Tuesday 15 December 2026"]').getBoundingClientRect().left`);
      const from = await left();
      await drag(page, along(300, y, -150, 0), true);
      const moved = (await left()) - from;
      expect(moved < -130 && moved > -160, `under a finger 150 to the left the days stand ${moved} off`);
      expect(await page.run(`!!document.querySelector('.cal [aria-label="Friday 15 January 2027"]')`), 'January does not come with it');
      await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      await page.until(`document.querySelector('.cal-title').textContent === 'January 2027' && document.querySelectorAll('.cal-days').length === 1`, 'January alone');
      await drag(page, along(80, y, 220, 0));
      await page.until(`document.querySelector('.cal-title').textContent === 'December 2026' && document.querySelectorAll('.cal-days').length === 1`, 'December again');
      // A little way and back at rest is no turn, nor a pick.
      await drag(page, [...along(300, y, -60, 0), ...Array(8).fill([240, y])]);
      await page.until(`document.querySelectorAll('.cal-days').length === 1`, 'the month to come back');
      expect((await title(page)) === 'December 2026', `a small move led to ${await title(page)}`);
      await drag(page, [...along(200, y, 0, 60), ...Array(8).fill([200, y + 60])]);
      await page.until(`document.querySelector('.cal-card').getBoundingClientRect().top === ${card.top}`, 'the calendar to come back');
      await drag(page, along(200, card.top + 12, 0, 160));
      await gone(page);
      expect((await page.run(first)) === was && (await page.run('heading_()')) === 'New budget', 'the pull did more than close it');
      await finished(page);
    });

    await check('calendar a day typed without its month or year is the next there is, and one refused says why', async () => {
      const page = await at(dev, computer, PLACES.Edit);
      const target = 'button[name=target]';
      const value = () => page.run(`document.querySelector('${target}').value`);
      const typeIn = async (typed) => {
        await gone(page);
        await page.run(`document.querySelector('${target}').focus()`);
        await typeDay(page, typed);
      };
      for (const [typed, day] of [
        ['5', '2027-01-05'],
        ['23', '2026-12-23'],
        ['31', '2026-12-31'],
        ['29 feb', '2028-02-29'],
        ['Jan 5', '2027-01-05'],
        ['march 9 2028', '2028-03-09'],
        ['20270106', '2027-01-06'],
        ['07012027', '2027-01-07'],
        ['01/02/2027', '2027-02-01'],
        ['2027-01-08', '2027-01-08'],
        ['5th Jan', '2027-01-05'],
        ['Jan 6th', '2027-01-06'],
        ['1st may 2028', '2028-05-01'],
        ['Fri 5 Jan 2027', '2027-01-05'],
        ['Tuesday 5 January 2027', '2027-01-05'],
        ['2027-01-08', '2027-01-08'],
      ]) {
        await typeIn(typed);
        await page.until(`!document.querySelector('.cal') || document.querySelector('.cal .bad')`, `an answer to ${typed}`);
        expect((await value()) === day, `${typed} is taken as ${await value()}`);
      }
      for (const [typed, why] of [['soon', 'Not a date'], ['29/2/2027', 'Not a date'], ['22/12/2026', 'Already past']]) {
        await typeIn(typed);
        expect((await isOpenAt(page)) && (await refusal(page)) === why && (await value()) === '2027-01-08', `${typed} is said to be ${quoted(await refusal(page))}`);
        await page.send('Input.insertText', { text: '1' });
        expect(!(await refusal(page)), 'it is still refused once it is changed');
        await pressKey(page, 'Escape');
        await pressKey(page, 'Escape');
      }
      await finished(page);
    });

    // ---- pressed twice, held, and again on its way out

    const FIRST = `document.querySelector('button[name=first]')`;
    const focusedName = (page) => page.run(`document.activeElement.name || document.activeElement.className || document.activeElement.tagName`);
    const doubleAt = async (page, [x, y]) => {
      for (const clickCount of [1, 2]) {
        for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount });
      }
    };
    const middle = (page, find) => page.run(`(({ left, top, width, height }) => [left + width / 2, top + height / 2])(${find}.getBoundingClientRect())`);

    await check('calendar the keys work after a double click, on the field to open it and outside to close it', async () => {
      const page = await at(dev, computer, PLACES['New budget'], true);
      await doubleAt(page, await middle(page, FIRST));
      await still(page);
      expect((await onDay(page)) === 'Wednesday 23 December 2026', `opened, the focus is on ${await focusedName(page)}`);
      await doubleAt(page, [300, 400]);
      await gone(page);
      expect((await focusedName(page)) === 'first', `closed, the focus is on ${await focusedName(page)}`);
      await finished(page);
    });

    await check('calendar Enter held down opens it and no more, and on a day takes that and no more', async () => {
      const page = await at(dev, computer, PLACES['New budget']);
      const hold = async () => {
        for (const autoRepeat of [false, true]) {
          await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, text: '\r', autoRepeat });
          await pause(60);
        }
        await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
      };
      await page.run(`${FIRST}.focus()`);
      await hold();
      expect(await isOpenAt(page), 'held on the field, it took a day');
      await pressKey(page, 'ArrowRight');
      await hold();
      expect(!(await isOpenAt(page)) && (await page.run(`${FIRST}.value`)) === '2026-12-24', 'held on a day, it opened again');
      await finished(page);
    });

    await check('calendar a second day pressed while it closes changes nothing', async () => {
      const page = await at(dev, phone, PLACES['New budget'], true);
      await opened(page);
      const [one, two] = [await middle(page, cell('Thursday 10 December 2026')), await middle(page, cell('Friday 11 December 2026'))];
      await clickAt(page, ...one);
      await clickAt(page, ...two);
      expect(await isOpenAt(page), 'it had gone before the second press');
      await gone(page);
      expect((await page.run(`${FIRST}.value`)) === '2026-12-10', `it holds ${await page.run(`${FIRST}.value`)}`);
      await finished(page);
    });

    await check('calendar a day long ago is taken where the field has no first day', async () => {
      const page = await at(dev, computer, PLACES['New budget']);
      await page.run(`${FIRST}.focus()`);
      await typeDay(page, '31/12/1899');
      expect((await page.run(`${FIRST}.value`)) === '1899-12-31', `it says ${quoted(await refusal(page))}`);
      await finished(page);
    });

    await check('calendar no day is ringed for one typed that there is not', async () => {
      const page = await at(dev, computer, PLACES['New budget']);
      await page.run(`${FIRST}.focus()`);
      const ringed = () => page.run(`[...document.querySelectorAll('.cal-cell')].filter((e) => getComputedStyle(e.firstChild).outlineStyle === 'solid').map((e) => e.ariaLabel).join()`);
      await pressKey(page, '3');
      await page.send('Input.insertText', { text: '0' });
      expect((await ringed()) === 'Wednesday 30 December 2026', `for 30 there is a ring on ${await ringed()}`);
      await page.send('Input.insertText', { text: ' feb' });
      await pressKey(page, 'Enter');
      expect((await refusal(page)) === 'Not a date' && !(await ringed()), `for 30 feb there is a ring on ${await ringed()}`);
      await pressKey(page, 'Escape');
      expect((await onDay(page)) === 'Wednesday 23 December 2026', `the keys start again from ${await onDay(page)}`);
      await finished(page);
    });

    for (const size of [{ width: 768, height: 1024 }, computer]) {
      await check(`calendar it ends where the form does on Plan at ${size.width} wide`, async () => {
        const page = await at(dev, size, PLACES.Plan);
        await opened(page);
        const [form, card] = [await box(page, `top_().querySelector('form')`), await box(page, `document.querySelector('.cal-card')`)];
        expect(card.right === form.right, `the form ends at ${form.right}, the calendar at ${card.right}`);
        await finished(page);
      });
    }

    // ---- low windows, for a finger

    // The colours at these points of what is seen.
    async function colours(page, points) {
      const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
      return page.run(`(async () => {
        const image = await createImageBitmap(new Blob([Uint8Array.from(atob('${data}'), (c) => c.charCodeAt(0))]));
        const canvas = new OffscreenCanvas(image.width, image.height).getContext('2d');
        canvas.drawImage(image, 0, 0);
        return ${quoted(points)}.map(([x, y]) => [...canvas.getImageData(x, y, 1, 1).data].slice(0, 3).join());
      })()`);
    }
    const byFinger = async (page, { width, height }) => {
      await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: true });
      await page.send('Emulation.setTouchEmulationEnabled', { enabled: true });
    };
    const turn = async (page, size) => {
      await byFinger(page, size);
      await page.until(`innerWidth === ${size.width} && innerHeight === ${size.height}`, 'the turn');
      await page.run('new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done(true))))');
      await still(page);
    };
    // Its field is whole and clear of it, its days are as large as a finger, and beside it is the dimmed page alone.
    async function stands(page, { width, height }) {
      const seen = await page.run(`(() => {
        const [field, card, grid] = [${visible}, document.querySelector('.cal-card'), document.querySelector('.cal-grid')].map((e) => e.getBoundingClientRect());
        const day = document.querySelector('.cal-cell').getBoundingClientRect();
        return {
          coarse: matchMedia('(pointer: coarse)').matches,
          field: [field.left, field.top, field.right, field.bottom].map(Math.round),
          card: [card.left, card.top, card.right, card.bottom].map(Math.round),
          apart: field.bottom <= card.top || field.top >= card.bottom || field.right <= card.left || field.left >= card.right,
          // A page scrolls by whole pixels, so a field brought to its edge can end a fraction past it.
          inside: field.top >= 0 && field.left >= 0 && field.bottom < innerHeight + 1 && card.top >= 0 && card.bottom <= innerHeight && grid.bottom <= card.bottom,
          day: [day.width, day.height],
        };
      })()`);
      const at = `at ${width}x${height}`;
      expect(seen.coarse, `no finger ${at}`);
      expect(seen.apart && seen.inside, `${at} the field is at ${seen.field} and the calendar at ${seen.card}`);
      expect(Math.min(...seen.day) >= 44, `${at} a day is ${seen.day}`);
      if ((width >= 760 && height >= 560) || seen.card[2] - seen.card[0] === width) return;
      const beside = await colours(page, [[3, height - 3], [width - 3, height - 3]]);
      // White under the cover, a little darker where the calendar's shadow falls.
      expect(beside.every((colour) => colour.split(',').every((part, i) => Math.abs(part - [114, 115, 120][i]) < 6)), `${at} beside it is ${beside.join(' and ')}`);
    }
    for (const place of ['Edit', 'New budget', 'Plan']) {
      await check(`calendar it stands clear of its field in low windows on ${place}, with nothing showing through`, async () => {
        const page = await at(dev, phone, PLACES[place]);
        for (const size of [{ width: 844, height: 390 }, { width: 568, height: 320 }, { width: 600, height: 500 }, { width: 600, height: 960 }, { width: 1280, height: 480 }, { width: 1024, height: 690 }, { width: 780, height: 570 }]) {
          await turn(page, size);
          await page.run(`${visible}.scrollIntoView({ block: 'end' })`);
          await opened(page);
          await stands(page, size);
          await pressKey(page, 'Escape');
        }
        await finished(page);
      });
    }

    // The sheets of shares, where one row holds a day and two figures.
    await withState('shares-history', '', async (shares) => {
      for (const [name, go] of [['several purchases', 'holding-several/'], ['a purchase', 'holding-buy/'], ['a count', 'holding-count/']]) {
        await check(`calendar it stands clear of the day of ${name} in low windows, which stays whole`, async () => {
          const page = await at(shares, phone, async (page) => {
            const { assets } = await asJson(page, '/api/accounts');
            await page.run(`budget.push('accounts'); budget.push('asset', ${quoted(assets.find((a) => a.name === 'Example World ETF').id)})`);
            await page.until(`!!top_().querySelector('[data-go="${go}"]')`, 'the page of its shares');
            await page.run(`top_().querySelector('[data-go="${go}"]').click()`);
            await page.until(`!!document.querySelector('#sheet button[name=day], #sheet .mv-row .date')`, 'the sheet');
          });
          await page.run(`${visible}.set('2026-09-30')`);
          for (const size of [{ width: 844, height: 390 }, { width: 667, height: 375 }, { width: 568, height: 320 }, { width: 780, height: 570 }, phone]) {
            await turn(page, size);
            await opened(page);
            await stands(page, size);
            const shown = await page.run(`(({ textContent, scrollWidth, clientWidth }) => [textContent, scrollWidth <= clientWidth].join())(${visible}.querySelector('.shown'))`);
            expect(/30 Sept? 2026,true$/.test(shown), `at ${size.width}x${size.height} the field shows ${shown}`);
            await pressKey(page, 'Escape');
          }
          await finished(page);
        });
      }
    }, '2027-05-04');

    await check('calendar it finds its place again as the phone is turned, and leaves the page as it was', async () => {
      const page = await at(dev, phone, PLACES.Edit);
      const was = await box(page, visible);
      await opened(page);
      for (const size of [{ width: 844, height: 390 }, phone, { width: 667, height: 375 }, phone]) {
        await turn(page, size);
        await stands(page, size);
      }
      await pressKey(page, 'Escape');
      await gone(page);
      await still(page);
      expect(quoted(await box(page, visible)) === quoted(was), `the field was at ${quoted(was)} and is at ${quoted(await box(page, visible))}`);
      await finished(page);
    });

    await check('calendar the finish of a goal is whole beside it on a small phone on its side', async () => {
      const size = { width: 667, height: 375 };
      const page = await at(dev, size, PLACES['New goal']);
      await byFinger(page, size);
      await pickDay(page, '#sheet button[name=target]', '2028-09-27');
      await opened(page);
      await stands(page, size);
      const shown = await page.run(`(({ textContent, scrollWidth, clientWidth }) => [textContent, scrollWidth <= clientWidth].join())(${visible}.querySelector('.shown'))`);
      expect(/27 Sep.* 2028,true$/.test(shown), `the field shows ${shown}`);
      await finished(page);
    });

    await check('calendar the days scroll under a finger where they have no room, and the one the keys are on shows', async () => {
      const size = { width: 568, height: 320 };
      const page = await at(dev, size, PLACES['New budget'], true);
      await byFinger(page, size);
      await page.run(`${visible}.scrollIntoView({ block: 'center' })`);
      await opened(page);
      const shows = (label) => page.run(`(() => { const [day, grid] = [${cell(label)}, document.querySelector('.cal-grid')].map((e) => e.getBoundingClientRect()); return day.top >= grid.top + 28 && day.bottom <= grid.bottom; })()`);
      expect(await shows('Wednesday 23 December 2026'), 'the day it holds is not in sight');
      const { left, right, bottom } = await box(page, `document.querySelector('.cal-grid')`);
      const scrolled = () => page.run(`document.querySelector('.cal-grid').scrollTop`);
      const from = await scrolled();
      await drag(page, along((left + right) / 2, bottom - 90, 0, 80));
      await page.until(`document.querySelector('.cal-grid').scrollTop < ${from}`, 'the days to scroll');
      expect(await isOpenAt(page), 'scrolling the days closed it');
      await pressKey(page, 'End');
      await pressKey(page, 'ArrowUp');
      expect(await shows('Sunday 20 December 2026'), 'the day the keys went to is not in sight');
      await typeDay(page, '30 feb');
      const under = await page.run(`(() => { const { left, top, height } = document.querySelector('.cal .wrong').getBoundingClientRect(); return document.elementsFromPoint(left + 200, top + height / 2).findIndex((e) => e.matches('.cal-names')) === 0; })()`);
      expect((await refusal(page)) === 'Not a date' && under, 'days show beside why it is not taken');
      await finished(page);
    });
  }, '2026-12-23');
}
