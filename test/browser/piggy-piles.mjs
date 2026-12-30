// The piles about the piggy, on the app's own home screen, with the piggy's clock and the page's timers moved by hand.

const KINDS = ['eating', 'beauty', 'shopping', 'coffee', 'entertainment', 'travel', 'transport', 'pets'];

// What can be put to the piggy one thing at a time.
const GIVEN = [
  'burger', 'pizza', 'chips', 'takeaway', 'popcorn', 'biscuit', 'beans', 'cup', 'tocup', 'mug', 'espresso', 'mugs',
  'bagpink', 'bagstripe', 'shoebox', 'present', 'glasses', 'cone', 'bowl', 'lipstick', 'jar', 'perfume', 'mirror', 'polish',
  'parcel', 'controller', 'tele', 'clapper', 'trunk', 'trolley', 'map', 'camera', 'passport', 'ticket', 'car', 'bus',
  'signal', 'ball', 'yarn', 'mouse',
];

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  ...Object.fromEntries(KINDS.flatMap((what) => [1, 2, 3].map((step) => [`${what} ${step}`, `(p) => p.revel('${what}', ${step})`]))),
  ...Object.fromEntries(GIVEN.map((what) => [`given ${what}`, `(p) => p.gets('${what}')`])),
  sweeps: (p) => p.sweeps(),
};

// In the page: the piggy stands on the bar, and from here on only what is stepped here happens to it.
const HELPERS = `
  const { pet } = budget.piggy;
  pet.stop();
  let now = performance.now(), id = 1e6;
  const timers = new Map();
  window.setTimeout = (f, ms = 0) => (timers.set(++id, [now + ms, f]), id);
  window.clearTimeout = (which) => timers.delete(which);
  pet.fidget = pet.blink = 1e9;
  // Whatever the day and the hour, it has nothing on of its own.
  Object.assign(PiggyClothes, { outfitFor: () => 'bare', isLate: () => false, feastOn: () => '' });
  pet.wear('bare');
  window.clock_ = () => (now - start_) / 1000;
  const start_ = now;
  window.pass_ = (seconds, each) => {
    for (let i = 0; i < seconds * 60; i++) {
      now += 1000 / 60;
      for (const [key, [at, f]] of [...timers]) if (at <= now) { timers.delete(key); f(); }
      // A key pressed now and then, or it would doze off.
      if (i % 300 === 0) dispatchEvent(new KeyboardEvent('keydown'));
      pet.fidget = 1e9;
      pet.each?.(1 / 60);
      pet.tick(1 / 60);
      each?.();
    }
  };
  window.things_ = () => [...document.querySelectorAll('.petheap .thing')];
  window.frame_ = () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  window.look_ = () => ({ outfit: pet.outfit, kissed: pet.kissed, heap: pet.heap, loll: pet.loll > 0.5, wears: pet.wears });
`;

// What it is like while nothing happens, at each step: the outfit or the pieces it has on, and whether it was kissed or lies back.
const RESTING = {
  beauty: [{ kissed: true }, { kissed: true }, { outfit: 'spa' }],
  shopping: [{ outfit: 'bag' }, {}, { outfit: 'bag' }],
  entertainment: [{ loll: true }, { loll: true }, { loll: true, specs: 'threed' }],
  transport: [{}, { hat: 'cone' }, {}],
};

export default async function piggyPiles({ withState, check, open, finished, phone, expect, quoted, pause }) {
  // A day on which the household's own spending heaps nothing on the home before a check does.
  await withState('usual', '', async (dev) => {
    const home = async (size = phone, before) => {
      const page = await open(dev.address, size, false, before);
      await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.entering`, 'the piggy to stand on the bar');
      await page.run(HELPERS);
      return page;
    };

    await check('piggy piles: each thing that lies in one can be given to it', async () => {
      const page = await home();
      const wrong = await page.run(`(() => {
        const wrong = [];
        for (const name of Object.values(PiggyPiles.HEAPS).flat()) {
          try { pet.gets(name); } catch (error) { wrong.push(name + ': ' + error); }
        }
        return wrong;
      })()`);
      expect(wrong.length === 0, wrong.join(', '));
      await finished(page);
    });

    await check('piggy piles: the line is gone before the things pop up, and what it wears is by the step', async () => {
      const page = await home();
      const seen = await page.run(`(() => {
        const said = [], laid = [];
        const { say } = budget.piggy.line;
        budget.piggy.line.say = (words, seconds) => (said.push([clock_(), words, seconds]), say(words, seconds));
        budget.piggy.pile.comes('eating', 1, true);
        pass_(8, () => { if (!laid.length && things_().length) laid.push(clock_()); });
        return { said, laid, things: things_().length };
      })()`);
      const [at, words, seconds] = seen.said[0];
      expect(words === 'The cooker would like a word.', `it said ${words}`);
      expect(seen.laid[0] >= at + seconds, `said at ${at} for ${seconds} s, and the things came at ${seen.laid[0]}`);
      expect(seen.things > 0, 'nothing lies there');
      await finished(page);
    });

    await check('piggy piles: a pile rests as its step says, however it came', async () => {
      const page = await home();
      for (const [what, steps] of Object.entries(RESTING)) {
        for (const step of [1, 2, 3]) {
          for (const how of ['lies', 'comes']) {
            const got = await page.run(`(() => {
              budget.piggy.pile.goes();
              pet.now();
              pass_(3);
              budget.piggy.pile.${how}(${quoted(what)}, ${step}, true);
              pass_(${how === 'lies' ? 3 : 40});
              return look_();
            })()`);
            const want = steps[step - 1];
            const has = {
              kissed: got.kissed, loll: got.loll, outfit: got.outfit, hat: got.wears.hat, specs: got.wears.specs,
            };
            for (const [key, value] of Object.entries(want)) expect(has[key] === value, `${what} ${step}, ${how}: ${key} is ${has[key]}, not ${value}`);
            if (!want.specs) expect(got.wears.specs !== 'threed', `${what} ${step}, ${how}: glasses`);
            if (!want.kissed) expect(!got.kissed, `${what} ${step}, ${how}: a kiss`);
          }
        }
      }
      await finished(page);
    });

    await check('piggy piles: taken away at any moment of its coming, nothing is left', async () => {
      const page = await home();
      for (const after of [0, 0.5, 2, 2.5, 3.5, 6, 12]) {
        for (const what of ['shopping', 'transport']) {
          await page.run(`(() => {
            budget.piggy.pile.comes(${quoted(what)}, 3, true);
            pass_(${after});
            budget.piggy.pile.goes();
            pass_(20);
          })()`);
          await pause(250);
          const left = await page.run(`({ things: things_().length, ...look_() })`);
          const clean = !left.things && !left.heap && !left.kissed && !['bag', 'spa'].includes(left.outfit) && !left.wears.hat?.match(/bag|cone|pants/);
          expect(clean, `${what} taken away after ${after} s: ${quoted(left)}`);
        }
      }
      await finished(page);
    });

    await check('piggy piles: something else it is sent to do leaves the pile lying, dressed as it rests', async () => {
      const page = await home();
      for (const after of [0.5, 2.5, 4]) {
        const got = await page.run(`(() => {
          budget.piggy.pile.goes();
          pet.now();
          pass_(3);
          budget.piggy.pile.comes('shopping', 3, true);
          pass_(${after});
          pet.now(pet.wait(0.2));
          pass_(3);
          return { things: things_().length, ...look_() };
        })()`);
        expect(got.things > 10 && got.heap === 'shopping' && got.outfit === 'bag', `cut after ${after} s: ${quoted(got)}`);
      }
      await finished(page);
    });

    await check('piggy piles: a pile without words drops in with no line, and no scene', async () => {
      const page = await home();
      const got = await page.run(`(() => {
        budget.piggy.pile.comes('eating', 3, false);
        pass_(3);
        return { line: !!document.querySelector('.petline'), things: things_().length, heap: pet.heap, busy: pet.busy };
      })()`);
      expect(!got.line && got.things > 10 && got.heap === 'eating' && !got.busy, quoted(got));
      await finished(page);
    });

    await check('piggy piles: a pile that gives way to another, or drops a step, fades out', async () => {
      const page = await home();
      for (const [what, step] of [['shopping', 3], ['eating', 1]]) {
        const got = await page.run(`(() => {
          budget.piggy.pile.lies('eating', 3);
          pass_(1);
          window.old_ = things_();
          budget.piggy.pile.lies(${quoted(what)}, ${step});
          return { old: old_.length, fading: old_.filter((el) => el.isConnected && el.getAnimations().length).length };
        })()`);
        expect(got.old && got.fading === got.old, `${what} ${step}: ${quoted(got)}`);
        await page.until(`!old_.some((el) => el.isConnected)`, 'the pile before it to be gone');
        await page.run(`budget.piggy.pile.goes()`);
      }
      await finished(page);
    });

    await check('piggy piles: a first line that speaks of a limit is not said where none is set', async () => {
      const page = await home();
      const said = await page.run(`(() => {
        const said = [];
        budget.piggy.line.say = (words) => said.push(words);
        const bag = budget.view.page.categories.find((c) => c.icon === 'bag');
        for (const set of [false, true]) {
          budget.view.page.coach = { week: '', lines: [{ category: bag.id, set, step: 1, spent: true }] };
          budget.piggy.pile.goes();
          budget.piggy.pile.comes('shopping', 1, true);
          pass_(12);
        }
        // One of the same pile, with a limit but nothing spent this week, does not speak for it.
        const [one, two] = budget.view.page.categories.filter((c) => c !== bag);
        Object.assign(one, { icon: 'bus' }), Object.assign(two, { icon: 'car' });
        budget.view.page.coach = { week: '', lines: [{ category: one.id, set: true, step: 1, spent: false }, { category: two.id, set: false, step: 1, spent: true }] };
        budget.piggy.pile.goes();
        budget.piggy.pile.comes('transport', 1, true);
        pass_(12);
        return said;
      })()`);
      expect(quoted(said) === quoted(['One bag over the line.']), `it said ${quoted(said)}`);
      await finished(page);
    });

    await check('piggy piles: a skeleton stands among it, with no line, no outfit and no lying back', async () => {
      const page = await home();
      const got = await page.run(`(() => {
        Object.defineProperty(pet, 'bony', { configurable: true, get: () => true });
        const worn = [];
        for (const what of ['shopping', 'entertainment', 'beauty']) {
          budget.piggy.pile.comes(what, 3, true);
          pass_(8);
          worn.push({ things: things_().length, line: !!document.querySelector('.petline'), loll: pet.loll > 0.5, outfit: pet.outfit });
        }
        return worn;
      })()`);
      for (const one of got) expect(one.things > 0 && !one.line && !one.loll && !['bag', 'spa'].includes(one.outfit), quoted(one));
      await finished(page);
    });

    await check('piggy piles: a skeleton has the same things in use as the pig, before it and behind it alike', async () => {
      const page = await home();
      const [pig, bones] = await page.run(`(() => {
        const props = Object.entries({ ...pet.big, ...pet.own_, ...Object.fromEntries(pet.parts.held.map((el) => [el.dataset.h, el])) }).filter(([name]) => name !== 'kiss');
        const seen = (el) => el.getBoundingClientRect().width > 0;
        const plays = { sweep: () => pet.sweeps(), sack: () => pet.stuck(), ${['burger', 'takeaway', 'tocup', 'lipstick', 'mirror', 'parcel', 'controller', 'trunk', 'map', 'car', 'yarn'].map((what) => `${what}: () => pet.gets('${what}')`).join(', ')} };
        return [false, true].map((broke) => {
          Object.defineProperty(pet, 'broke', { configurable: true, value: broke });
          const used = {};
          for (const [play, acts] of Object.entries(plays)) {
            pet.now(...acts());
            const had = new Set();
            pass_(3, () => {
              const body = [...pet.box.querySelectorAll('[data-p=squash]')].find(seen);
              for (const [name, el] of props) if (seen(el)) had.add(name + (body.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING ? ' before it' : ' behind it'));
            });
            used[play] = [...had].sort();
            pet.now();
            pass_(1);
          }
          return used;
        });
      })()`);
      for (const [play, had] of Object.entries(pig)) {
        expect(had.length > 0, `${play}: the pig has nothing in use`);
        expect(quoted(bones[play]) === quoted(had), `${play}: the pig has ${quoted(had)}, the skeleton ${quoted(bones[play])}`);
      }
      await finished(page);
    });

    await check('piggy piles: a ball it plays with is put down after, and none is lost or stirred for it', async () => {
      const page = await home();
      const played = await page.run(`(() => {
        const { Heap } = PiggyPiles;
        const balls = () => Heap.things.filter((thing) => thing.name === 'ball');
        const plays = {
          fetched: (ball) => pet.fetches(ball),
          // As a hand gives it: out of the heap first.
          given: (ball) => (Heap.lose(ball), pet.gets('ball')),
          picked: () => pet.heads(2),
        };
        return Object.entries(plays).map(([how, acts]) => {
          budget.piggy.pile.goes();
          budget.piggy.pile.lies('pets', 3);
          pass_(1);
          const all = balls();
          const spots = all.map(({ x, y }) => [x, y]);
          pet.now(...acts(all[0]));
          pass_(12);
          return [how, all.length, balls().length, all.slice(1).filter((ball, i) => ball.x !== spots[i + 1][0] || ball.y !== spots[i + 1][1]).length];
        }).concat(Object.entries(plays).flatMap(([how, acts]) => [0.3, 0.6, 0.9, 1.2, 1.8, 2.4].map((cut) => {
          budget.piggy.pile.goes();
          budget.piggy.pile.lies('pets', 3);
          pass_(1);
          const before = balls().length;
          pet.now(...acts(balls()[0]));
          pass_(cut);
          pet.now(pet.plain());
          pass_(6);
          return [how + ', cut short after ' + cut + ' s', before, balls().length, 0];
        })));
      })()`);
      for (const [how, before, after, stirred] of played) {
        expect(before > 1 && after === before, `${how}: of ${before} balls there are ${after}`);
        expect(!stirred, `${how}: ${stirred} of the others moved`);
      }
      await finished(page);
    });

    await check('piggy piles: in the snow it keeps its jumper on through a scene, and only the piece of the pile changes', async () => {
      const page = await home();
      const worn = await page.run(`(() => {
        PiggyClothes.outfitFor = () => 'w-snow';
        const { pile, hands } = budget.piggy;
        return [['entertainment', 3], ['transport', 2], ['shopping', 1], ['shopping', 3], ['beauty', 3]].map(([what, step]) => {
          pile.goes();
          pass_(3);
          // From the season's clothes, whose hat is no part of the pile.
          pet.wear('reindeer');
          pile.lies(what, step);
          pass_(3);
          const { hat, specs } = pet.wears;
          pile.goes();
          pass_(3);
          pile.comes(what, step, true);
          let bare = 0;
          pass_(40, () => (bare += !pet.wears.wrap));
          return [what, step, hat, specs, bare, pet.outfit === hands.dressed()].join(' ');
        });
      })()`);
      const want = ['entertainment 3 woolly threed 0 true', 'transport 2 cone  0 true', 'shopping 1 bag  0 true', 'shopping 3 bag  0 true', 'beauty 3 towel facemask 0 true'];
      expect(quoted(worn) === quoted(want), `it wore ${quoted(worn)}`);
      await finished(page);
    });

    await check('piggy piles: a new week sweeps them all off, also when a hand cuts it short', async () => {
      const page = await home();
      for (const after of [null, 0.2, 1, 2]) {
        const got = await page.run(`(() => {
          budget.piggy.pile.lies('coffee', 3);
          pass_(3);
          budget.piggy.pile.sweeps();
          pass_(${after ?? 12});
          ${after === null ? '' : 'pet.now(...pet.go(budget.piggy.x)); pass_(12);'}
          return { x: pet.x, at: budget.piggy.x };
        })()`);
        await pause(250);
        // Things thrown off the end fly on frames of their own.
        await page.until('!things_().length', `the broom to leave nothing, cut after ${after}`);
        expect(Math.abs(got.x - got.at) < 1, `cut after ${after}: it ends at ${got.x}, not ${got.at}`);
      }
      await finished(page);
    });

    await check('piggy piles: a thing in the hand goes with the heap, and does not come back', async () => {
      const page = await home();
      const back = await page.run(`(() => {
        const { Heap } = PiggyPiles;
        budget.piggy.pile.lies('eating', 3);
        const thing = Heap.things[0];
        thing.held = true;
        budget.piggy.pile.goes();
        thing.held = false;
        Heap.stir(thing, 100, 100);
        return [thing.el.isConnected, Heap.things.length];
      })()`);
      await pause(250);
      expect((await page.run(`things_().length`)) === 0 && back[1] === 0, `still there: ${quoted(back)}`);
      await finished(page);
    });

    await check('piggy piles: a fat piggy shakes the bar once for each landing of its own in them', async () => {
      const page = await home();
      const thuds = await page.run(`(() => {
        Math.random = () => 0.9;
        Object.defineProperty(pet, 'fat', { get: () => 1 });
        let count = 0;
        const { thuds } = pet;
        pet.thuds = (...of) => (count++, thuds.apply(pet, of));
        return [() => pet.revel('eating', 3), () => pet.revel('travel', 1)].map((acts) => {
          count = 0;
          pet.now(...acts());
          pass_(20);
          return count;
        });
      })()`);
      // Into the heap and out of it; onto the case, its lid shut under it, and down again.
      expect(quoted(thuds) === quoted([2, 3]), `it thudded ${thuds}`);
      await finished(page);
    });

    await check('piggy piles: the heap stays for a small move of the piggy, and comes after it for a big one', async () => {
      const page = await home();
      const spots = [];
      await page.run(`budget.piggy.pile.lies('eating', 2)`);
      for (const at of [200, 220, 100]) {
        await page.run(`Object.defineProperty(PiggyPiles.Heap, 'home', { configurable: true, get: () => ${at} }); budget.piggy.moved(); frame_()`);
        spots.push(await page.run(`PiggyPiles.Heap.spot`));
      }
      expect(spots[0] === 200 && spots[1] === 200 && spots[2] === 100, `it lay at ${spots}`);
      await finished(page);
    });

    await check('piggy piles: there is none at an earlier week, and it is there again on the way back', async () => {
      const page = await home();
      const shown = () => page.run(`things_().filter((t) => getComputedStyle(t).visibility === 'visible').length`);
      await page.run(`budget.piggy.pile.lies('eating', 3)`);
      expect((await shown()) > 10, 'no heap to begin with');
      await page.run(`document.querySelector('.step button').click()`);
      await page.until(`budget.view.ago === 1`, 'the week before');
      await page.run(`frame_()`);
      expect((await shown()) === 0, 'the heap is shown at an earlier week');
      await page.run(`document.querySelectorAll('.step button')[1].click()`);
      await page.until(`budget.view.ago === 0`, 'this week');
      await page.run(`frame_()`);
      expect((await shown()) > 10, 'the heap has not come back');
      await finished(page);
    });

    await check('piggy piles: no heap is cut off, or reaches the words, at 320 and 390', async () => {
      for (const width of [320, 390]) {
        const page = await home({ width, height: 844 });
        const wrong = await page.run(`(() => {
          const wrong = [];
          const words = document.querySelector('.say').getBoundingClientRect().bottom;
          const bar = document.querySelector('.foot .bar').clientWidth;
          const { Heap } = PiggyPiles;
          for (const at of [21, bar / 2, bar - 21]) {
            Object.defineProperty(Heap, 'home', { configurable: true, get: () => at });
            for (const what of ${quoted(KINDS)}) for (const step of [1, 2, 3]) {
              budget.piggy.pile.goes();
              Heap.clear();
              Heap.make(what, step, true);
              for (const thing of Heap.things) {
                const r = thing.el.querySelector('g').getBoundingClientRect();
                const where = what + ' ' + step + ' at ' + Math.round(at) + ': ' + thing.name;
                if (r.left < 0 || r.right > innerWidth) wrong.push(where + ' is cut off by ' + Math.round(Math.max(-r.left, r.right - innerWidth)));
                if (r.top < words - 0.5) wrong.push(where + ' is ' + Math.round(words - r.top) + ' into the words');
              }
            }
          }
          return wrong;
        })()`);
        expect(wrong.length === 0, `at ${width}: ${wrong.slice(0, 8).join('; ')}`);
        await finished(page);
      }
    });

    await check('piggy piles: with less motion the line comes, then the pile, and nothing moves', async () => {
      const page = await home(phone, (p) => p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }));
      const got = await page.run(`(() => {
        const at = [];
        const { say } = budget.piggy.line;
        budget.piggy.line.say = (words, seconds) => (at.push(clock_()), say(words, seconds));
        budget.piggy.pile.comes('entertainment', 3, true);
        pass_(5, () => { if (at.length < 2 && things_().length) at.push(clock_()); });
        return { at, moving: document.getAnimations().filter((a) => a.effect.target?.closest?.('.petheap')).length, ...look_() };
      })()`);
      expect(Math.abs(got.at[0] - 0.45) < 0.05 && Math.abs(got.at[1] - 2.9) < 0.05, `the line and the pile came at ${got.at}`);
      expect(got.wears.specs === 'threed' && got.moving === 0, quoted(got));
      await finished(page);
    });
  }, '2026-10-14');
}
