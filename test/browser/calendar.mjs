// The calendar every date field opens, on the page of the day tracking starts, which takes no day to come. Today is
// Wednesday 23 December 2026.
export default async function calendar(helpers) {
  const { withState, check, open, finished, phone, computer, expect, tap, inSettings, pressKey, typeDay, clickAt, quoted } = helpers;

  const FIELD = `top_().querySelector('button[name=from]')`;
  const held = (page) => page.run(`${FIELD}.value`);
  const isOpen = (page) => page.run(`${FIELD}.getAttribute('aria-expanded') === 'true'`);
  const gone = (page) => page.until(`!document.querySelector('.cal')`, 'the calendar to go');
  const onDay = (page) => page.run(`document.activeElement.getAttribute('aria-label')`);
  const back = (page) => page.run(`document.activeElement === ${FIELD}`);
  async function tracking(dev, size) {
    const page = await open(dev.address, size);
    await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
    await page.settled();
    await inSettings(page);
    await tap(page, 'button.row', 'Tracking');
    await page.until(`!!${FIELD}`, 'the field');
    return page;
  }
  // Clicks what is shown there with a real mouse.
  async function click(page, find) {
    const [x, y] = await page.run(`(({ left, top, width, height }) => [left + width / 2, top + height / 2])(${find}.getBoundingClientRect())`);
    await clickAt(page, x, y);
  }
  const cell = (label) => `document.querySelector('.cal [aria-label=${quoted(label)}]')`;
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
        expect((await held(page)) === '2024-02-29' && (await page.run(`${FIELD}.textContent`)) === 'Thursday 29 February 2024', `the field shows ${await page.run(`${FIELD}.textContent`)}`);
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
      for (const [typed, day] of [['7', '2026-12-07'], ['3 mar 26', '2026-03-03'], ['25 dec', '2025-12-25'], ['03042025', '2025-04-03'], ['2024-02-29', '2024-02-29']]) {
        await gone(page);
        await page.run(`${FIELD}.focus()`);
        await pressKey(page, 'ArrowDown');
        await typeDay(page, typed);
        await gone(page);
        expect((await held(page)) === day, `${typed} is taken as ${await held(page)}`);
      }
      // Neither a day there is not nor one to come.
      for (const typed of ['30/2/2026', '24/12/2026']) {
        await page.run(`${FIELD}.focus()`);
        await pressKey(page, 'ArrowDown');
        await typeDay(page, typed);
        expect((await isOpen(page)) && (await held(page)) === '2024-02-29', `${typed} is taken as ${await held(page)}`);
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
      expect((await page.run('heading_()')) === 'Tracking from' && (await back(page)), 'Escape went further than the calendar');
      await start(page);
      expect(!(await page.run(`!!document.querySelector('.cal-clear')`)), 'an empty field can be cleared');
      const at = await page.run(`(({ left, top }) => [left + 6, top + 6])(document.getElementById('app').getBoundingClientRect())`);
      await clickAt(page, ...at);
      await gone(page);
      expect((await page.run('heading_()')) === 'Tracking from' && !(await held(page)), 'a press outside went further than the calendar');
      await start(page);
      await click(page, cell('Tuesday 22 December 2026'));
      await start(page);
      await click(page, `document.querySelector('.cal-clear')`);
      await gone(page);
      expect((await held(page)) === '' && (await page.run(`${FIELD}.textContent`)) === 'Choose a day', 'the field is not empty');
      await finished(page);
    });
  }, '2026-12-23');
}
