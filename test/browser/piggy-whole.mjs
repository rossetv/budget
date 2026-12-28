// The piggy with all its parts at once: what shows only where they meet.

const REDUCED = { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] };

export default async function piggyWhole(helpers) {
  const { withState, check, open, finished, expect, phone } = helpers;
  const calm = (page) => page.send('Emulation.setEmulatedMedia', REDUCED);

  await withState('usual', '', async (dev) => {
    await check('piggy-whole with less motion it stands at its new place as soon as the figures are there', async () => {
      const page = await open(dev.address, phone, false, calm);
      await page.settled();
      await page.until('budget.piggy.x !== undefined && !!budget.piggy.pet.timer', 'the piggy to rest');
      const [from, to, frames] = await page.run(`(async () => {
        const at = () => {
          const { left, width } = document.querySelector('.foot .pet').shadowRoot.querySelector('[data-p=root]').getBoundingClientRect();
          return Math.round(left + width / 2);
        };
        const frame = () => new Promise((done) => requestAnimationFrame(done));
        const from = at();
        const next = JSON.parse(JSON.stringify(budget.view.page));
        next.period.now.extra = 0;
        next.period.now.budgetLeft = Math.round(next.period.budget / 3);
        budget.apply(next, false);
        let frames = 0;
        for (; frames < 90 && at() === from; frames++) await frame();
        return [from, at(), frames];
      })()`);
      expect(to !== from, `it stayed at ${from}`);
      expect(frames <= 4, `it went from ${from} to ${to} only after ${frames} frames`);
      await finished(page);
    });
  });
}
