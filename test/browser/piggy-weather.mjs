// The piggy in the weather.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  shiver: (p, under) => (under('snow'), p.shiver()),
  catchFlake: (p, under) => (under('snow'), p.catchFlake()),
  powdered: (p, under) => (under('snow'), p.powdered()),
  splash: (p, under) => (under('rain'), p.splash(60)),
  drip: (p, under) => (under('rain'), p.drip()),
  bask: (p, under) => (under('sun'), p.bask()),
  kickBall: (p, under) => (under('sun'), p.kickBall()),
  gaze: (p, under) => (under('sun'), p.gaze()),
  watchCloud: (p, under) => (under('cloud'), p.watchCloud()),
  showered: (p, under) => (under('cloud'), p.showered()),
  peer: (p, under) => (under('fog'), p.peer()),
  shelter: (p, under) => (under('thunder'), p.shelter()),
  holdHat: (p, under) => (under('leaves'), p.holdHat()),
  dive: (p, under) => (under('leaves'), p.dive(60)),
};

// The app's own piggy on the bar, in a weather, on a clock moved by hand.
const IN = (weather) => `const { pet } = budget.piggy;
  pet.stop();
  budget.sky.set(${JSON.stringify({ night: '', level: 0.6, ...weather })});
  const steps = (n) => { for (let i = 0; i < n; i++) pet.tick(1 / 60); };`;

export default async function piggyWeather({ withState, check, open, finished, phone, expect }) {
  await withState('usual', '', async (dev) => {
    const standing = async () => {
      const page = await open(dev.address, phone);
      await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.pet.busy && !budget.piggy.entering`, 'it to stand there');
      return page;
    };

    await check('piggy weather: with a pile\'s hat on it keeps its weather clothes under it and still plays its part', async () => {
      const page = await standing();
      await page.run(`(() => {
        // Neither the hour nor a feast takes the pile's clothes off, whenever this runs.
        Object.assign(PiggyClothes, { isLate: () => false, feastOn: () => null });
        const { pet, hands } = budget.piggy;
        window.played_ = 0;
        const own = pet.catchFlake.bind(pet);
        pet.catchFlake = () => (played_++, own());
        budget.sky.set(${JSON.stringify({ weather: 'snow', night: '', level: 0.6 })}, true);
        hands.wears('spa');
        budget.sky.plays();
      })()`);
      await page.until('played_ > 0', 'its part in the snow');
      const worn = await page.run('(({ hat, specs, wrap, boots }) => [hat, specs, !!wrap, !!boots])(budget.piggy.pet.wears)');
      expect(worn.join() === 'towel,facemask,true,true', `it wears ${worn.join()}`);
      await finished(page);
    });

    await check('piggy weather: its scarf flies with the wind, also under a pile\'s hat', async () => {
      const page = await standing();
      const ways = await page.run(`(() => {
        ${IN({ weather: 'leaves' })}
        const { OUTFITS } = PiggyClothes;
        OUTFITS['w-leaves bag'] = { ...OUTFITS['w-leaves'], hat: 'bag' };
        const way = () => pet.parts.neck[0].innerHTML.includes('scale(-1 1)');
        pet.wear('bare');
        pet.blown(-1);
        pet.wear('w-leaves bag');
        const put = way();
        pet.blown(1);
        return [put, way()];
      })()`);
      expect(ways.join() === 'true,false', `to the left, then to the right, it flies left: ${ways}`);
      await finished(page);
    });

    await check('piggy weather: bones keep their hat and scarf in the snow on a feast day, and are bare in the rain', async () => {
      const page = await standing();
      const worn = await page.run(`(() => {
        ${IN({ weather: 'snow' })}
        // An earlier week has no weather to dress for.
        budget.view.ago = 1;
        const past = PiggyClothes.outfitFor(new Date(2027, 2, 3, 12), 'bar').startsWith('w-');
        budget.view.ago = 0;
        Object.defineProperty(pet, 'bony', { get: () => true });
        const feast = new Date(2027, 11, 25, 12);
        const snow = PiggyClothes.outfitFor(feast, 'bar');
        const elsewhere = PiggyClothes.outfitFor(feast, 'trends');
        budget.sky.set({ weather: 'rain', night: '', level: 0.6 });
        return [past, snow, elsewhere, PiggyClothes.outfitFor(feast, 'bar')];
      })()`);
      expect(worn.join() === 'false,w-bones,bare,bare', `it wears ${worn.join(' then ')}`);
      await finished(page);
    });

    await check('piggy weather: sent elsewhere while it hides from the storm, it comes out whole and gets there', async () => {
      const page = await standing();
      const [hidden, left] = await page.run(`(() => {
        ${IN({ weather: 'thunder' })}
        const from = pet.x;
        const to = from - 60;
        pet.fidget = 1e9;
        pet.now(...pet.shelter());
        // Until it looks over the edge again.
        for (let i = 0; i < 1000 && !pet.perch; i++) steps(1);
        const hidden = pet.perch;
        pet.now(...pet.go(to));
        steps(300);
        return [hidden, [pet.h, pet.perch, pet.clip, pet.busy, Math.round(pet.x - to)]];
      })()`);
      expect(hidden, 'it never hid');
      expect(JSON.stringify(left) === '[0,false,false,false,0]', `left at height, perch, clip, busy, short by: ${left}`);
      await finished(page);
    });

    await check('piggy weather: on a windy day, left to itself, it holds its hat', async () => {
      const page = await standing();
      const held = await page.run(`(() => {
        ${IN({ weather: 'cloud' })}
        Object.defineProperty(budget.sky, 'windy', { configurable: true, get: () => true });
        let held = 0;
        pet.holdHat = () => (held++, [pet.wait(0.1)]);
        Math.random = () => 0;
        Object.assign(pet, { fidget: 0, mood: 'fine' });
        steps(2);
        return held;
      })()`);
      expect(held === 1, `it held its hat ${held} times`);
      await finished(page);
    });
  });
}
