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

    await check('piggy weather: at night it wears there what it wears without weather', async () => {
      const page = await standing();
      const worn = await page.run(`(() => {
        ${IN({ weather: 'snow' })}
        const night = new Date(2027, 2, 3, 23);
        return ['bar', 'trends', 'sheet'].map((place) => PiggyClothes.outfitFor(night, place));
      })()`);
      expect(worn.join() === 'pyjamas,pyjamas,reader', `it wears ${worn.join(' then ')}`);
      await finished(page);
    });

    await check('piggy weather: bones keep their hat and scarf in the snow wherever they are, and are bare in the rain', async () => {
      const page = await standing();
      const worn = await page.run(`(() => {
        ${IN({ weather: 'snow' })}
        // It is as cold in an earlier week.
        budget.view.ago = 1;
        const past = PiggyClothes.outfitFor(new Date(2027, 2, 3, 12), 'bar');
        budget.view.ago = 0;
        Object.defineProperty(pet, 'bony', { get: () => true });
        const feast = new Date(2027, 11, 25, 12);
        const snow = PiggyClothes.outfitFor(feast, 'bar');
        const elsewhere = PiggyClothes.outfitFor(feast, 'trends');
        budget.sky.set({ weather: 'rain', night: '', level: 0.6 });
        return [past, snow, elsewhere, PiggyClothes.outfitFor(feast, 'bar')];
      })()`);
      expect(worn.join() === 'w-snow,w-bones,w-bones,bare', `it wears ${worn.join(' then ')}`);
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

  await withState('goals-usual', '', async (dev) => {
    // On the budget, in a weather, on a day that is no feast and an hour that is no night.
    const under = async (scene) => {
      const page = await open(dev.address, phone);
      await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.pet.busy && !budget.piggy.entering`, 'it to stand there');
      await page.run(`Object.assign(PiggyClothes, { isLate: () => false, feastOn: () => null })`);
      if (scene) await page.run(`budget.sky.set(${JSON.stringify({ night: '', level: 0.6, ...scene })})`);
      return page;
    };
    const arrive = async (page, way, at) => {
      await page.run(way);
      await page.until(`[${at.map((name) => `'${name}'`)}].includes(budget.piggy.at)`, `it at ${at[0]}`);
    };
    const toWorth = (page) => arrive(page, `budget.deck.to('worth')`, ['bar']);

    await check('piggy weather: it stays dressed for each kind of weather on every screen it goes to', async () => {
      const page = await under({ weather: 'snow' });
      await page.run('budget.piggy.hands.dress()');
      const KINDS = { snow: 'w-snow', rain: 'w-rain', thunder: 'w-rain', fog: 'w-fog', sun: 'w-sun', leaves: 'w-leaves' };
      const screens = [
        ['Budget', `void 0`, ['bar']],
        ['Net worth', `budget.deck.to('worth')`, ['bar']],
        ['an account', `kit.api('GET', '/api/accounts').then((all) => budget.push('account', all.accounts[0].id))`, ['line', 'months', 'edge']],
        ['Goals', `budget.pop(), budget.push('goals')`, ['goals']],
        ['Trends', `budget.pop(), budget.push('trends')`, ['trends']],
        ['a purchase', `budget.pop(), budget.deck.to('budget'), document.querySelector('.buy').click()`, ['sheet']],
      ];
      const wrong = [];
      for (const [screen, way, at] of screens) {
        await arrive(page, way, at);
        const reads = screen === 'a purchase' ? ' reader' : '';
        // As it arrives, with nobody dressing it, and then in every other kind.
        const came = await page.run('budget.piggy.pet.paint(), budget.piggy.pet.outfit');
        if (came !== `w-snow${reads}`) wrong.push(`${screen}: came in ${came}`);
        for (const [weather, worn] of Object.entries(KINDS)) {
          const got = await page.run(`budget.sky.set(${JSON.stringify({ weather, night: '', level: 0.6 })}), budget.piggy.hands.dress(), budget.piggy.pet.outfit`);
          if (got !== worn + reads) wrong.push(`${screen} in ${weather}: ${got}`);
        }
        await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.6 }), budget.piggy.hands.dress()`);
      }
      expect(!wrong.length, wrong.join('; '));
      await finished(page);
    });

    await check('piggy weather: on a feast day with rain it wears the feast on Budget and on Net worth', async () => {
      const page = await under({ weather: 'rain' });
      const worn = [await page.run(`PiggyClothes.feastOn = () => 'christmas', budget.piggy.hands.dress(), budget.piggy.pet.outfit`)];
      await toWorth(page);
      worn.push(await page.run('budget.piggy.pet.paint(), budget.piggy.pet.outfit'));
      expect(worn.join() === 'christmas,christmas', `it wears ${worn.join(' then ')}`);
      await finished(page);
    });

    await check('piggy weather: what lies on it and the wind go with it to Net worth, where its size and mood stay as without weather', async () => {
      const onWorth = async (scene) => {
        const page = await under(scene);
        if (scene) await page.run(`budget.piggy.pet.load = 0.6, budget.piggy.pet.wind = 0.25`);
        await toWorth(page);
        const got = await page.run(`(({ pet }) => {
          pet.paint();
          return { size: [pet.build, pet.full, pet.flesh, pet.mood], load: pet.load, wind: pet.wind || 0, lies: pet.laid[0].head.childElementCount > 0 };
        })(budget.piggy)`);
        await finished(page);
        return got;
      };
      const [dry, snow] = [await onWorth(null), await onWorth({ weather: 'snow' })];
      expect(JSON.stringify(dry.size) === JSON.stringify(snow.size), `it is ${snow.size} in the snow, ${dry.size} without`);
      expect(snow.load === 0.6 && snow.wind === 0.25 && snow.lies, `load ${snow.load}, wind ${snow.wind}, lying on it: ${snow.lies}`);
    });
  });
}
