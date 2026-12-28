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

    await check('piggy-whole snow that lies there stays in sight as it begins to fall', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.until('budget.piggy.x !== undefined', 'the piggy');
      await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.8 })`);
      await page.until(`document.querySelector('.wx-ground')?.width > 0 && !budget.sky.state.moving`, 'the snow to lie there');
      // The most that any one picture of it shows, looked at while the old one makes way.
      const least = await page.run(`(async () => {
        budget.sky.plays();
        let least = 1;
        for (let i = 0; i < 12; i++) {
          await new Promise((done) => requestAnimationFrame(done));
          least = Math.min(least, Math.max(...[...document.querySelectorAll('.wx-ground')].map((c) => +getComputedStyle(c).opacity)));
        }
        return least;
      })()`);
      expect(least === 1, `the snow shows by ${least} at the least`);
      await page.until(`document.querySelectorAll('.wx-ground').length === 1`, 'the old picture to go');
      await finished(page);
    });

    // Safari finds nothing under a finger that is drawn outside its svg, and Chrome does.
    await check('piggy-whole every thing of a pile lies inside the drawing that a finger can find it in', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.until(`budget.piggy.at === 'bar' && !budget.piggy.entering && !budget.piggy.pet.busy`, 'the piggy on the bar');
      const outside = await page.run(`(() => {
        const { Heap } = PiggyPiles;
        budget.piggy.pile.lies('eating', 3);
        const out = () => Heap.things.filter(({ el }) => {
          const [own, svg] = [el.getBoundingClientRect(), el.ownerSVGElement.getBoundingClientRect()];
          return own.left < svg.left || own.right > svg.right || own.top < svg.top || own.bottom > svg.bottom;
        }).map(({ name }) => name);
        const lying = [Heap.things.length, out()];
        for (const thing of Heap.things) Heap.into(thing, 'loose');
        return [...lying, out()];
      })()`);
      expect(outside[0] > 9 && !outside[1].length && !outside[2].length, `of ${outside[0]} things, outside: ${outside[1]}; in the air: ${outside[2]}`);
      await finished(page);
    });
  });
}
