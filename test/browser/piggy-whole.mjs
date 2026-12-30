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
      // Its first moments, which are in full motion, are over.
      await page.run(`(budget.sky.set({ weather: 'snow', night: '', level: 0.8 }), budget.air.rest())`);
      await page.until(`document.querySelector('.wx-ground')?.width > 0 && budget.sky.state.pace === 'gentle'`, 'the snow to lie there');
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

    await check('piggy-whole a pile lies in deep snow and not under it, whichever came first', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.until(`budget.piggy.at === 'bar' && !budget.piggy.entering && !budget.piggy.pet.busy`, 'the piggy on the bar');
      const snow = `budget.sky.set({ weather: 'snow', night: '', level: 1 })`;
      const pile = `budget.piggy.pile.lies('eating', 2)`;
      // Frames are taken by hand here, so that what lies there is drawn anew before it is read.
      await page.run('budget.air.hold()');
      for (const [first, then] of [[snow, pile], [pile, snow]]) {
        const [things, under] = await page.run(`(() => {
          budget.sky.set(null);
          budget.piggy.pile.goes();
          ${first};
          budget.air.run(0.1);
          ${then};
          budget.air.run(0.1);
          const canvas = document.querySelector('.wx-ground');
          const outer = canvas.getBoundingClientRect();
          const k = canvas.width / outer.width;
          const { things } = PiggyPiles.Heap;
          // What of the snow lies over the middle of each.
          return [things.length, things.filter(({ el }) => {
            const { x, y } = new DOMPoint().matrixTransform(el.getScreenCTM());
            return canvas.getContext('2d').getImageData((x - outer.left) * k, (y - outer.top) * k, 1, 1).data[3] > 60;
          }).map(({ name }) => name)];
        })()`);
        expect(things > 4 && !under.length, `of ${things} things, under the snow: ${under}`);
      }
      await finished(page);
    });

    await check('piggy-whole snow that is yet to melt lies there from the start, and what was swept of it stays swept', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.until('budget.piggy.x !== undefined', 'the piggy');
      const lies = await page.run(`(() => {
        const ground = document.querySelector('.foot');
        const bar = ground.querySelector('.bar').getBoundingClientRect();
        // Frames are taken by hand, so that what lies there is drawn anew before each reading.
        budget.air.hold();
        budget.sky.set({ weather: 'sun', night: '', level: 0, wet: { kind: 'snow', level: 0.6 }, thaw: 0 }, true);
        const before = budget.sky.level;
        // How much is drawn over the left end of the bar.
        window.snow_ = () => {
          const c = document.querySelector('.wx-ground');
          const k = c.width / c.clientWidth;
          const { data } = c.getContext('2d').getImageData((24 + 30) * k, 0, 40 * k, c.height);
          return data.filter((a, i) => i % 4 === 3 && a > 200).length;
        };
        const fire = (type, x) => ground.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerId: 7, pointerType: 'touch', isPrimary: true, clientX: x, clientY: bar.top - 4 }));
        budget.air.run(0.1);
        const full = snow_();
        fire('pointerdown', bar.left + 4);
        for (let x = 10; x < 110; x += 10) fire('pointermove', bar.left + x);
        fire('pointerup', bar.left + 110);
        budget.air.run(0.1);
        const swept = snow_();
        budget.sky.plays();
        budget.air.run(0.1);
        return { before, full, swept, playing: snow_() };
      })()`);
      expect(lies.before === 0.6 && lies.full > 0, `it lies there as ${JSON.stringify(lies)}`);
      expect(lies.swept < lies.full / 2 && lies.playing < lies.full / 2, `swept, it lies there as ${JSON.stringify(lies)}`);
      await finished(page);
    });
  });
}
