// Snow on the edge of a sheet.
export default async function weatherSheet({ withState, check, open, finished, phone, computer, expect, openPurchaseSheet, touchDrag, sheetOpen }) {
  const SNOW = `{ weather: 'snow', night: '', level: 0.75 }`;
  const PANEL = `document.querySelector('#sheet .panel:not([data-leaving])')`;
  // How much of the sheet's snow stands above its edge, or null where the sheet has no such picture.
  const ABOVE = `(() => {
    const c = ${PANEL}?.querySelector('.wx-rim');
    if (!c) return null;
    const edge = Math.round(c.width / parseFloat(getComputedStyle(${PANEL}).width)) * 24;
    const { data } = c.getContext('2d').getImageData(0, 0, c.width, edge);
    let n = 0;
    for (let i = 3; i < data.length; i += 4) n += data[i] > 200;
    return n;
  })()`;
  const covered = `(() => {
    const [c, panel] = [${PANEL}.querySelector('.wx-rim'), ${PANEL}];
    return c.width / panel.clientWidth / Math.min(2, devicePixelRatio);
  })()`;

  async function purchase(dev, weather, size = phone) {
    const page = await open(dev.address, size);
    await page.settled();
    // No weather of the place's own may take over from the one set here.
    await page.run(`Object.defineProperty(budget.whereabouts, 'asking', { get: () => true }), budget.piggy.pet.fidget = 1e9`);
    await page.run(`budget.sky.set(${weather})`);
    await openPurchaseSheet(page, 'Roaming Data Store Trip*Bundle');
    return page;
  }
  const closed = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');

  await withState('details', '', async (dev) => {
    await check('weather-sheet snow lies on a sheet, and on the step that takes its place, and takes no touch', async () => {
      const page = await purchase(dev, SNOW);
      expect((await page.run(ABOVE)) > 500, 'no snow on the edge');
      expect((await page.run(covered)) === 1, 'the snow is not as wide as the sheet');
      const [hidden, touch] = await page.run(`(() => { const c = ${PANEL}.querySelector('.wx-rim'); return [c.getAttribute('aria-hidden'), getComputedStyle(c).pointerEvents]; })()`);
      expect(hidden === 'true' && touch === 'none', `the snow is read or takes a touch: ${hidden}, ${touch}`);
      await page.run(`window.first = ${PANEL}, void budget.ask({ heading: 'Sure?', body: 'Really.', yes: 'Yes', no: 'No', step: 1, back: () => {} })`);
      await page.until(`${PANEL} !== window.first`, 'the step');
      expect((await page.run(ABOVE)) > 500, 'no snow on the step');
      await page.run(`${PANEL}.querySelector('.shut').click()`);
      await page.run(`document.querySelector('#sheet:not([hidden]) .shut')?.click()`);
      await closed(page);
      await finished(page);
    });

    await check('weather-sheet the grip still pulls a sheet with snow on it away', async () => {
      const page = await purchase(dev, SNOW);
      const { x, y } = await page.run(`(() => { const r = ${PANEL}.querySelector('.grip').getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + 2 }; })()`);
      const top = await page.run(`document.elementFromPoint(${x}, ${y}).className`);
      expect(top === 'grip', `the handle is under ${top}`);
      await touchDrag(page, x, y, 0, 200, 8);
      await closed(page);
      await finished(page);
    });

    await check('weather-sheet the edge follows the weather, its depth and the sheet’s width', async () => {
      const page = await purchase(dev, `{ weather: 'rain', night: '', level: 0.6 }`);
      expect((await page.run(ABOVE)) === null, 'rain left something on the edge');
      await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.3 })`);
      const thin = await page.run(ABOVE);
      expect(thin > 0, 'snow that came with the sheet open does not lie on it');
      // Told of more snow, it gets there as time goes by, which is passed here by hand: first in full motion.
      await page.run(`budget.air.hold(), budget.sky.set({ weather: 'snow', night: '', level: 0.7 }), budget.air.start(60)`);
      await page.run(`budget.air.run(20)`);
      const partly = await page.run(ABOVE);
      expect(partly > thin * 1.1, `the edge does not grow with the snow: ${thin} then ${partly}`);
      await page.run(`budget.air.run(40)`);
      const [level, deep] = [await page.run(`budget.air.level`), await page.run(ABOVE)];
      expect(level === 0.7 && deep > partly * 1.1, `the edge stops short: ${partly} then ${deep} at ${level}`);
      // The same depth, there from the start.
      await page.run(`budget.sky.set({ weather: '' }), budget.sky.set({ weather: 'snow', night: '', level: 0.7 })`);
      const atOnce = await page.run(ABOVE);
      expect(Math.abs(deep - atOnce) < atOnce * 0.02, `grown to ${deep}, set at once ${atOnce}`);
      await page.run(`budget.air.hold(false)`);
      await page.send('Emulation.setDeviceMetricsOverride', { ...computer, deviceScaleFactor: 2, mobile: false });
      await page.until(`${PANEL}.clientWidth === 440 && ${covered} === 1`, 'the snow to take the sheet’s new width');
      await page.run(`budget.sky.set({ weather: '' })`);
      expect((await page.run(ABOVE)) === null, 'the snow stays with no weather');
      expect(await sheetOpen(page), 'the sheet closed');
      await finished(page);
    });

    await check('weather-sheet a panel that fills the window has no edge for snow', async () => {
      const page = await purchase(dev, SNOW);
      for (const fill of ['recap', 'gl-done']) {
        await page.run(`budget.raise([kit.h('div', kit.h('h2#sheet-title', 'All saved')), kit.h('p', 'Today')]), ${PANEL}.classList.add('${fill}')`);
        await page.until(`${PANEL}.classList.contains('${fill}')`, fill);
        expect((await page.run(ABOVE)) === null, `snow on the ${fill} panel`);
      }
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather-sheet the calendar has no snow of its own', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(`budget.sky.set(${SNOW}), void kit.calendar`);
      await page.run(`location.hash = '#/settings/tracking'`);
      await page.until(`!!top_().querySelector('button[name=from]')`, 'the field');
      await page.run(`top_().querySelector('button[name=from]').click()`);
      await page.until(`!!document.querySelector('.cal-card')`, 'the calendar');
      expect(!(await page.run(`!!document.querySelector('.cal .wx')`)), 'snow on the calendar');
      await finished(page);
    });
  });
}
