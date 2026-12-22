// The sheets of the insights page, opened straight from their entry points: their bars, empty states and figures.
// run.mjs calls this with what it shares between its checks.
export default async function insightsSheets({ everyLook, open, finished, expect, pause, quoted }) {
  const sheetOpen = (page, what) => page.until(`!document.getElementById('sheet').hidden && !!document.querySelector('#sheet .panel')`, what);
  const sheetText = (page) => page.run(`document.querySelector('#sheet .panel').textContent`);
  const sheetShut = async (page) => {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  };
  const ready = async (page) => {
    await page.settled();
    await page.until(`!!window.budget?.insightsSheets && !!kit.api`, 'the sheets');
  };

  // The strip of a category: the week that holds today is blue and tall enough to see, a week not reached is a short
  // bar, and there is one bar for each week of the data.
  for (const range of ['week', 'month']) {
    await everyLook(`insights-sheets category sheet strip marks the current ${range} and shows every week`, 'insights', '', async (dev, size, dark) => {
      const page = await open(dev.address, size, dark);
      await ready(page);
      const id = await page.run(`kit.api('GET', '/api/insights/categories?range=${range}').then((d) => d.categories[0].id)`);
      const weeks = await page.run(`kit.api('GET', '/api/insights/purchases?range=${range}&category=' + ${quoted(String(id))}).then((d) => d.weeks.length)`);
      await page.run(`budget.insightsSheets.purchases({ range: '${range}', category: ${quoted(String(id))} })`);
      await sheetOpen(page, 'the purchases of a category');
      await pause(1200);
      const strip = await page.run(`(() => {
        const bars = [...document.querySelectorAll('#sheet .sx-strip span')];
        const box = (e) => e.getBoundingClientRect();
        return {
          count: bars.filter((b) => box(b).width > 0 && box(b).height > 0).length,
          now: bars.filter((b) => b.classList.contains('sx-now') && box(b).width > 2 && box(b).height > 2).length,
          gaps: bars.filter((b) => b.classList.contains('sx-gap')).map((b) => box(b).height),
        };
      })()`);
      expect(strip.count === weeks, `${strip.count} bars show for ${weeks} weeks`);
      expect(strip.now === 1, `${strip.now} blue bars show for the current ${range}`);
      expect(strip.gaps.every((hgt) => hgt < 12), `a week with no figure is ${Math.max(...strip.gaps)} pixels tall`);
      await finished(page);
    });
  }

  await everyLook('insights-sheets category list shows Nothing spent when nothing was', 'monday', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    await page.run(`budget.insightsSheets.categories('week')`);
    await sheetOpen(page, 'the categories');
    const text = await sheetText(page);
    expect(text.includes('Nothing spent') || text.includes('% of spending'), `the categories say neither what was spent nor that nothing was: ${text}`);
    if (!text.includes('% of spending')) expect(!text.includes('Total'), 'an empty list still has its column labels');
    await sheetShut(page);
    await finished(page);
  });

  await everyLook('insights-sheets recap has no streak line without a budget', 'no-budget', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    await page.run(`kit.api('GET', '/api/insights?range=week').then((d) => budget.insightsSheets.recap(d))`);
    await sheetOpen(page, 'the recap');
    const text = await sheetText(page);
    expect(!/\b0 weeks|weeks? in a row/.test(text), `the recap talks of a streak without a budget: ${text}`);
    await sheetShut(page);
    await finished(page);
  });

  await everyLook('insights-sheets show translated amounts in whole units', 'tenge', '', async (dev, size, dark) => {
    const page = await open(dev.address, size, dark);
    await ready(page);
    const tildes = [];
    const cents = /~\s*[^\d\s]*\s*\d[\d,]*\.\d/;
    for (const call of [`categories('week')`, `places('month')`, `purchases({ range: 'week', category: 0 })`]) {
      await page.run(`budget.insightsSheets.${call}`);
      await sheetOpen(page, call);
      await pause(500);
      const text = await sheetText(page);
      tildes.push(...(text.match(/~/g) || []));
      expect(!cents.test(text), `${call} shows cents on a translated amount: ${text}`);
      await sheetShut(page);
    }
    expect(tildes.length > 0, 'no sheet shows a translated amount');
    await finished(page);
  });
}
