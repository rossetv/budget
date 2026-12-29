// The things of a pile under a hand, with real touches: where the browser decides what a finger becomes.

const HELPERS = `
  window.pet_ = () => budget.piggy.pet;
  window.bar_ = () => document.querySelector('.foot .bar').getBoundingClientRect();
  // Where a thing is on the screen.
  window.spot_ = (thing) => {
    const own = thing.el.lastChild.getBoundingClientRect();
    return [own.left + own.width / 2, own.top + own.height / 2];
  };
  // One of that name, or any, that a finger on its middle really comes down on.
  window.find_ = (name) => {
    window.had_ = PiggyPiles.Heap.things.find((thing) => (!name || thing.name === name)
      && document.elementFromPoint(...spot_(thing))?.closest('.thing') === thing.el);
    return had_ && spot_(had_);
  };
  // What the hand has done to the page and to what it took.
  window.state_ = () => ({ ago: budget.view.ago, scrolled: budget.home.scrollTop, pulled: budget.pulled(),
    led: !!budget.piggy.led, dragged: !!budget.view.held, held: had_?.el.dataset.held !== undefined, gone: !!had_?.gone,
    x: had_?.x, y: had_?.y, frame: PiggyPiles.Heap.frame, busy: pet_().busy, face: pet_().face,
    moving: PiggyPiles.Heap.things.reduce((sum, thing) => sum + thing.el.getAnimations({ subtree: true }).length, 0) });
  // Where a finger has to be for the thing it holds to be at the snout.
  window.snout_ = () => {
    const [x, y] = PiggyPiles.Heap.where(pet_());
    return [bar_().left + x, bar_().top - (y + 4 - 24)];
  };
`;

export default async function piggyPileHands({ withState, check, open, finished, phone, expect, quoted, pause, touchDrag }) {
  const touch = (page, type, x, y, timestamp) =>
    page.send('Input.dispatchTouchEvent', { type, timestamp, touchPoints: type === 'touchEnd' || type === 'touchCancel' ? [] : [{ x, y, id: 1 }] });
  async function move(page, from, to, steps = 8) {
    for (let i = 1; i <= steps; i++) {
      await touch(page, 'touchMove', from[0] + ((to[0] - from[0]) * i) / steps, from[1] + ((to[1] - from[1]) * i) / steps);
      await pause(16);
    }
  }
  // Takes a thing and leaves the finger there, with the thing in it.
  async function take(page, name, to) {
    const from = await page.run(`find_(${quoted(name)})`);
    expect(from, `no ${name || 'thing'} can be touched`);
    await touch(page, 'touchStart', ...from);
    await move(page, from, to || [from[0], from[1] - 40]);
    return from;
  }
  // Each touch says when it was, so that a slow machine throws as hard as a quick one.
  async function flick(page, name, dx, dy, apart) {
    const [x, y] = await page.run(`find_(${quoted(name)})`);
    const start = Date.now() / 1000;
    await touch(page, 'touchStart', x, y, start);
    for (let i = 1; i <= 5; i++) await touch(page, 'touchMove', x + dx * i, y + dy * i, start + i * apart);
    await touch(page, 'touchEnd', 0, 0, start + 6 * apart);
  }
  const tap = async (page, [x, y]) => {
    await touch(page, 'touchStart', x, y);
    await touch(page, 'touchEnd');
  };

  // The piggy on the bar with a pile about it, and nothing of its own to do.
  async function amongOn(dev, what, { size = phone, before } = {}) {
    const page = await open(dev.address, size, false, before);
    await page.settled();
    await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.entering && !budget.piggy.pet.busy`, 'the piggy on the bar');
    await page.run(HELPERS);
    await page.run(`(() => {
      Object.assign(PiggyClothes, { outfitFor: () => 'bare', isLate: () => false, feastOn: () => '' });
      pet_().wear('bare');
      pet_().fidget = 1e9;
      budget.piggy.pile.lies(${quoted(what)}, 3);
    })()`);
    await page.until(`!PiggyPiles.Heap.frame && !pet_().busy && !PiggyPiles.Heap.things.some((t) => t.el.getAnimations({ subtree: true }).length)`, 'the pile to lie still');
    return page;
  }
  // Right beside the leftmost of them.
  const beside = (page) =>
    page.run(`(() => { const box = PiggyPiles.Heap.things.map((t) => t.el.lastChild.getBoundingClientRect()).sort((a, b) => a.left - b.left)[0]; return [box.left - 8, box.top + box.height / 2]; })()`);

  await withState('usual', '', async (dev) => {
    const among = (what, how) => amongOn(dev, what, how);
    const still = (page) => page.until(`!PiggyPiles.Heap.frame && !pet_().busy`, 'everything to come to rest');

    await check('pile hands: a thing dragged follows the finger, and the page is not scrolled, pulled or turned', async () => {
      const page = await among('eating');
      for (const [dx, dy] of [[220, 10], [-20, 260]]) {
        const [x, y] = await page.run('find_()');
        const to = [Math.min(phone.width - 8, x + dx), y + dy];
        await take(page, '', to);
        await pause(150);
        const held = await page.run('({ ...state_(), at: spot_(had_) })');
        expect(held.held && Math.abs(held.at[0] - to[0]) < 4 && Math.abs(held.at[1] - (to[1] - 24)) < 6, `under a finger at ${to} it is ${quoted(held)}`);
        expect(!held.dragged && !held.scrolled && !held.pulled && !held.led, `with it the page moved: ${quoted(held)}`);
        await touch(page, 'touchEnd');
        await still(page);
        await pause(600);
        expect(!(await page.run('budget.view.ago')), 'the week turned');
      }
      await finished(page);
    });

    await check('pile hands: a finger on a thing beside the piggy has the thing, on a narrow phone too', async () => {
      const page = await among('eating', { size: { width: 320, height: 700 } });
      const spots = await page.run(`PiggyPiles.Heap.things.map((thing) => [spot_(thing), thing]).filter(([at, thing]) => document.elementFromPoint(...at)?.closest('.thing') === thing.el).map(([at]) => at)`);
      await page.run(`(window.missed_ = [], addEventListener('pointerdown', (e) => e.composedPath()[0].closest('.thing') || missed_.push([e.clientX, e.clientY]), true))`);
      for (const at of spots) await tap(page, at);
      const missed = await page.run('missed_');
      expect(spots.length > 8 && !missed.length, `of ${spots.length} things, the finger missed at ${quoted(missed)}`);
      await finished(page);
    });

    await check('pile hands: a swipe and a pull begun between the things are as before', async () => {
      const page = await among('eating');
      const top = await page.run('bar_().top');
      await touch(page, 'touchStart', 200, top - 90);
      await move(page, [200, top - 90], [200, top + 90]);
      expect((await page.run('budget.pulled()')) > 20, 'the page is not pulled');
      await touch(page, 'touchCancel');
      await page.until('!budget.pulled()', 'the page to go back');
      const [x, y] = await beside(page);
      await touchDrag(page, x, y, 10 - x, 0, 5);
      await page.until(`budget.deck.id === 'worth' && !budget.deck.moving`, 'a swipe to move to what they have');
      await finished(page);
    });

    await check('pile hands: a finger held still on a thing leads the piggy, and takes nothing', async () => {
      const page = await among('eating');
      const from = await page.run('find_()');
      const before = await page.run('({ ...state_(), piggy: pet_().x })');
      await touch(page, 'touchStart', ...from);
      await page.until('budget.piggy.led === true', 'it to be led');
      await move(page, from, [from[0] - 60, from[1]]);
      await page.until(`Math.abs(pet_().x - ${before.piggy}) > 10`, 'the piggy to run after it');
      const led = await page.run('state_()');
      expect(!led.held && led.x === before.x && led.y === before.y && !led.ago, `led, the thing is ${quoted(led)}`);
      await touch(page, 'touchEnd');
      await finished(page);
    });

    await check('pile hands: a tap or two on a thing do nothing to the piggy', async () => {
      const page = await among('eating');
      await page.run('(window.blues_ = 0, budget.piggy.blue = () => blues_++)');
      const at = await page.run('find_()');
      await tap(page, at);
      await pause(500);
      await tap(page, at);
      await tap(page, at);
      await pause(500);
      const got = await page.run('({ ...state_(), blues: blues_, food: pet_().bits.length })');
      expect(!got.blues && !got.food && !got.busy && !got.held, quoted(got));
      await finished(page);
    });

    await check('pile hands: a finger that has taken a thing does not lead the piggy, however still it is held', async () => {
      const page = await among('eating');
      for (const by of [6.5, 40]) {
        const [x, y] = await page.run('find_()');
        await touch(page, 'touchStart', x, y);
        await touch(page, 'touchMove', x, y - by);
        await pause(600);
        const got = await page.run('state_()');
        expect(got.held && !got.led, `${by} pixels on: ${quoted(got)}`);
        await touch(page, 'touchEnd');
        await still(page);
      }
      await finished(page);
    });

    await check('pile hands: a burger put to its snout is eaten', async () => {
      const page = await among('eating');
      await take(page, 'burger', await page.run('snout_()'));
      await page.until('had_.gone && pet_().busy', 'it to take the burger');
      await touch(page, 'touchEnd');
      await finished(page);
    });

    await check('pile hands: a thing flicked is gone, and a ball thrown is fetched', async () => {
      const page = await among('eating');
      await flick(page, 'pizza', -30, -55, 0.016);
      await page.until('had_.gone && !had_.el.isConnected', 'it to fly off the screen');
      await finished(page);

      const pets = await among('pets');
      await pets.run(`(() => { const real = pet_().fetches.bind(pet_()); window.fetched_ = 0; pet_().fetches = (thing) => (fetched_++, real(thing)); })()`);
      await flick(pets, 'ball', -8, -8, 0.03);
      await pets.until('fetched_ === 1 && had_.gone', 'it to go and get the ball');
      await pets.until(`PiggyPiles.Heap.things.filter((t) => t.name === 'ball').length > 1 || !pet_().busy`, 'it to bring it back');
      await finished(pets);
    });

    const calm = (page) => page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });

    await check('pile hands: with less motion a thing moves with the finger, and wherever it is let go it lies on the bar', async () => {
      const page = await among('eating', { before: calm });
      // In the sentence, under the bar, over the balance, and past the end of the bar.
      for (const [dx, dy] of [[120, -90], [90, 60], [100, -200], [400, 10]]) {
        const [x, y] = await page.run('find_()');
        const to = [Math.min(phone.width - 4, x + dx), y + dy];
        await take(page, '', to);
        const held = await page.run('({ ...state_(), at: spot_(had_) })');
        expect(held.held && Math.abs(held.at[0] - to[0]) < 2 && Math.abs(held.at[1] - (to[1] - 24)) < 3, `under a finger at ${to} it is ${quoted(held)}`);
        expect(!held.moving && !held.frame && !held.busy && !held.ago && !held.scrolled && !held.pulled, quoted(held));
        // Held still a moment, so that it is let go and not flicked.
        await pause(120);
        await touch(page, 'touchEnd');
        const lies = await page.run(`(({ Heap }) => ({ ...state_(), under: had_.y - Heap.half(had_), top: had_.y + Heap.half(had_), width: Heap.width }))(PiggyPiles)`);
        expect(!lies.held && !lies.gone && lies.under >= 0 && lies.top < 62 && lies.x > 0 && lies.x < lies.width, `let go at ${to}, it is ${quoted(lies)}`);
        expect(!lies.moving && !lies.frame && !lies.busy, `something moves: ${quoted(lies)}`);
        expect(await page.run(`document.elementFromPoint(...spot_(had_))?.closest('.thing') === had_.el`), `let go at ${to}, it cannot be taken again`);
      }
      // Over the piggy's head, too high to be put to its snout.
      await take(page, '', await page.run('[snout_()[0], snout_()[1] - 45]'));
      await pause(120);
      await touch(page, 'touchEnd');
      const beside = await page.run(`({ ...state_(), taken: document.elementFromPoint(...spot_(had_))?.closest('.thing') === had_.el })`);
      expect(!beside.gone && beside.taken, `let go over the piggy, it is ${quoted(beside)}`);
      await finished(page);
    });

    await check('pile hands: a thing whose pile goes while a finger is on it is gone', async () => {
      for (const before of [undefined, calm]) {
        for (const taken of [false, true]) {
          const page = await among('eating', { before });
          const [x, y] = await page.run('find_()');
          await touch(page, 'touchStart', x, y);
          if (taken) await move(page, [x, y], [x, y - 40]);
          await page.run('PiggyPiles.Heap.clear()');
          await move(page, [x, y - 40], [x, y - 80]);
          await touch(page, 'touchEnd');
          const got = await page.run('({ drawn: had_.el.isConnected, carrying: budget.piggy.carrying })');
          expect(!got.drawn && !got.carrying, `${taken ? 'held' : 'touched'}${before ? ' with less motion' : ''}: ${quoted(got)}`);
          await finished(page);
        }
      }
    });

    await check('pile hands: without the hands for the pile, a swipe still turns the week', async () => {
      const page = await open(dev.address, phone, false, (p) => p.send('Network.setBlockedURLs', { urls: ['*/static/piggy-pile-hands.js*'] }));
      await page.settled();
      expect(await page.run('!budget.piggy.thingAt'), 'the file was not kept away');
      await touchDrag(page, 60, 500, 240, 0, 5);
      await page.until('budget.view.ago === 1', 'a swipe to turn the week');
      await page.close();
    });

    await check('pile hands: with less motion one put to it is taken and one flicked is gone, with no animation', async () => {
      const page = await among('eating', { before: calm });
      await take(page, 'burger', await page.run('snout_()'));
      await touch(page, 'touchEnd');
      const eaten = await page.run('state_()');
      expect(eaten.gone && eaten.face === 'happy' && !eaten.busy && !eaten.frame && !eaten.moving, `given a burger: ${quoted(eaten)}`);
      await flick(page, 'pizza', -30, -55, 0.016);
      const flung = await page.run('state_()');
      expect(flung.gone && !flung.busy && !flung.frame && !flung.moving, `flicked: ${quoted(flung)}`);
      expect(!(await page.run('had_.el.isConnected')), 'it is still drawn');
      await finished(page);

      const shop = await among('shopping', { before: calm });
      await take(shop, 'present', await shop.run('snout_()'));
      await touch(shop, 'touchEnd');
      const worn = await shop.run('({ ...state_(), wears: pet_().wears, hatH: pet_().hatH })');
      expect(worn.gone && !worn.busy && !worn.hatH && worn.wears.hat === 'bow', `given a present: ${quoted(worn)}`);
      await finished(shop);
    });
  });

  await withState('one-account', '', async (dev) => {
    await check('pile hands: with no other view, a swipe begun between the things still turns the week', async () => {
      const page = await amongOn(dev, 'eating');
      const [x, y] = await beside(page);
      await touchDrag(page, x, y, 240, 0, 5);
      await page.until('budget.view.ago === 1', 'a swipe to turn the week');
      await finished(page);
    });
  });

  // Here the piggy stands elsewhere on the other views, far enough that a pile would follow it.
  await withState('swipe', 'alex', async (dev) => {
    await check('pile hands: the things are where they were left after a look at another view', async () => {
      const page = await amongOn(dev, 'eating');
      const where = `PiggyPiles.Heap.things.map((t) => [t.name, Math.round(t.x), Math.round(t.y)])`;
      const hidden = `Object.values(PiggyPiles.Heap.layers).every((el) => el.style.visibility === 'hidden')`;
      // One of them is put at the far end, as a hand would.
      const left = await page.run(`(() => { const [thing] = PiggyPiles.Heap.things; thing.x = 30; PiggyPiles.Heap.draw(thing); window.kept_ = [...PiggyPiles.Heap.things]; return ${where}; })()`);
      await page.run(`budget.deck.to('worth')`);
      await page.until(`!budget.deck.moving && ${hidden}`, 'the pile to be out of sight on the other view');
      await page.run(`budget.deck.to('budget')`);
      await page.until(`!budget.deck.moving && !(${hidden})`, 'the pile to be back');
      const same = await page.run('PiggyPiles.Heap.things.length === kept_.length && kept_.every((t, i) => PiggyPiles.Heap.things[i] === t)');
      expect(same, 'the pile was laid anew');
      const now = await page.run(where);
      expect(quoted(now) === quoted(left), `they lie at ${quoted(now)}, not at ${quoted(left)}`);
      await finished(page);
    });
  });
}
