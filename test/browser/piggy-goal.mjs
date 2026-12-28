// A goal reached on the goals page: the piggy's coins and somersault on the bar, then its dance on the full price.

// In the page: what the piggy does, noted with where it was, and a goal filled or emptied as this person would.
const HELPERS = `
  window.did_ = [];
  window.noted_ = () => {
    const { pet } = budget.piggy;
    for (const act of ['gulp', 'flip', 'dance', 'confetti', 'heart', 'rise']) {
      const own = pet[act].bind(pet);
      pet[act] = (...of) => {
        did_.push(act + ' ' + budget.piggy.at + (document.querySelector('.gl-win') ? ' with the full price' : ''));
        return own(...of);
      };
    }
    // The somersault as it is seen: the scene that holds it is made long before.
    const tick = pet.tick.bind(pet);
    let over = false;
    pet.tick = (dt) => {
      tick(dt);
      if (!over && pet.pose.spin > 180) did_.push('somersault ' + document.querySelector('.pet')?.dataset.at);
      over = pet.pose.spin > 180;
    };
  };
  // Its clock run on, so that nothing waits for a whole climb or dance.
  window.hurry_ = () => {
    for (let i = 0; i < 8; i++) budget.piggy.pet.tick(0.034);
    return true;
  };
  // A small goal half saved, then given the rest, as this person would.
  window.reach_ = async () => {
    const send = async (path, body) => {
      const headers = { 'Content-Type': 'application/json' };
      const answer = await fetch(path, { method: 'POST', headers, body: JSON.stringify({ ...body, token: crypto.randomUUID() }) });
      if (!answer.ok) throw new Error(await answer.text());
      return answer.json();
    };
    const goal = { name: 'Kettle', price: 200, target: '', category: 0, note: '', owners: [1], saving: 0, first: 100 };
    await send('/api/goals', goal);
    await budget.goals.load();
    const added = budget.goals.data().goals.findLast((g) => g.name === 'Kettle' && g.state !== 'done');
    await send('/api/goals/' + added.id + '/moves', { kind: 'put-in', amount: 100 });
    await budget.goals.load();
    return true;
  };
`;

export default async function piggyGoal(helpers) {
  const { withState, check, open, phone, finished, expect, pause, quoted } = helpers;

  const FULL = `!!document.querySelector('#sheet:not([hidden]) .gl-win')`;
  const did = (page) => page.run('did_');

  // The goals page with the piggy standing on its bar.
  async function onGoals(dev, before) {
    const page = await open(dev.address, phone, false, before);
    await page.settled();
    // The lanes, the coins, the sheets and its clock need not take their time.
    await page.send('Animation.setPlaybackRate', { playbackRate: 8 });
    await page.run(HELPERS);
    await page.run(`budget.push('goals')`);
    await page.until(`!!document.querySelector('.gl-total') && (budget.piggy.pet.each(0.3), hurry_(), budget.piggy.at === 'goals' && !budget.piggy.pet.busy)`, 'the piggy on the goals');
    await page.run('noted_()');
    return page;
  }

  const reached = (page) => page.run('reach_()');

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-goal coins and a somersault on the bar, then the full price, a dance on its line, and it stands there', async () => {
      const page = await onGoals(dev);
      // At their own speed, as how long the full price waits for them is what is checked.
      await page.send('Animation.setPlaybackRate', { playbackRate: 1 });
      await reached(page);
      await page.until(FULL, 'the full price');
      const before = await did(page);
      const bar = ['gulp goals', 'gulp goals', 'gulp goals', 'somersault goals', 'confetti goals'];
      expect(bar.every((one) => before.includes(one)), `before the full price it did ${quoted(before)}`);
      expect(!before.some((one) => one.startsWith('rise goals')), `it climbed up anew on the goals page: ${quoted(before)}`);
      await page.until(`(hurry_(), did_.some((one) => one.startsWith('heart sun')))`, 'hearts under the sun');
      const after = (await did(page)).slice(before.length);
      expect(after.some((one) => one.startsWith('dance sun')), `on the full price it did ${quoted(after)}`);
      expect(!after.some((one) => /^(flip|somersault|gulp|dance goals)/.test(one)), `the bar's scene played on the full price: ${quoted(after)}`);
      const blocked = await page.run(`[...document.querySelectorAll('.gl-win button, #sheet .shut')].filter((b) => {
        const r = b.getBoundingClientRect();
        return !b.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
      }).length`);
      expect(!blocked, `${blocked} buttons are covered during the dance`);
      await page.until('(hurry_(), !budget.piggy.pet.busy)', 'the dance over');
      const stands = await page.run(`(() => {
        const { pet, at } = budget.piggy;
        const ground = document.querySelector('.gl-sun .ground').getBoundingClientRect().top;
        return { at, h: pet.h, off: Math.abs(document.querySelector('.gl-sun > .pet').getBoundingClientRect().top - ground) };
      })()`);
      expect(stands.at === 'sun' && stands.h === 0 && stands.off < 2, `after the dance it is ${quoted(stands)}`);
      await page.run('budget.shut()');
      await finished(page);
    });

    await check('piggy-goal closing the full price early, while it climbs up or dances, leaves no dance behind', async () => {
      const page = await onGoals(dev);
      // Here the climb has to last long enough to be closed during it.
      await page.send('Animation.setPlaybackRate', { playbackRate: 1 });
      const back = `document.querySelector('#sheet').hidden && budget.piggy.at === 'goals' && (hurry_(), !budget.piggy.pet.busy)`;
      await reached(page);
      await page.until(`budget.piggy.at === 'sun'`, 'the piggy under the sun');
      await page.run('budget.shut()');
      await page.until(back, 'the piggy back on the goals');
      let all = await did(page);
      expect(!all.some((one) => one.startsWith('dance')), `it danced after all: ${quoted(all)}`);
      await reached(page);
      await page.until(`(hurry_(), did_.some((one) => one.startsWith('heart sun')))`, 'hearts under the sun');
      await page.run('budget.shut()');
      const bits = await page.until(`budget.piggy.at === 'goals' && [budget.piggy.pet.bits.length]`, 'the piggy off the full price');
      expect(bits[0] === 0, `${bits[0]} hearts or confetti came with it to the bar`);
      await page.until(back, 'the piggy back on the goals');
      expect(!(await page.run(`!!document.querySelector('.petcoin') || budget.piggy.pet.h !== 0`)), 'something is left behind');
      all = await did(page);
      expect(!all.some((one) => one.startsWith('dance goals')), `it danced on the bar: ${quoted(all)}`);
      await finished(page);
    });

    await check('piggy-goal leaving Goals midway opens nothing and leaves the piggy at home', async () => {
      const page = await onGoals(dev);
      // At its own speed, or the coin would have landed before it is looked for.
      await page.send('Animation.setPlaybackRate', { playbackRate: 1 });
      // Left as the first coin sets off, with the others still to throw.
      await page.run(`window.thrown_ = 0, new MutationObserver((changes) => {
        for (const node of changes.flatMap((c) => [...c.addedNodes])) if (node.matches('.petcoin') && !thrown_++) {
          budget.pop();
          requestAnimationFrame(() => requestAnimationFrame(() => (window.flying_ = node.isConnected)));
        }
      }).observe(document.querySelector('#app'), { childList: true })`);
      await reached(page);
      await page.until(`thrown_ > 0`, 'the coins');
      // Longer than the lane, the usual wait and the second on top of it.
      await pause(2000);
      expect(!(await page.run(FULL)), 'the full price opened over the home screen');
      const all = await did(page);
      expect(!all.some((one) => one.startsWith('dance') || one.startsWith('flip bar')), `it went on at home: ${quoted(all)}`);
      await page.until(`budget.piggy.at === 'bar' && !budget.piggy.pet.busy && !document.querySelector('.petcoin')`, 'the piggy at home');
      expect(!(await page.run('flying_')), 'the coin flew on over the home screen');
      const [thrown, face] = await page.run('[thrown_, budget.piggy.pet.face]');
      expect(thrown === 1 && !all.some((one) => one.startsWith('gulp bar')), `${thrown} coins, and at home it did ${quoted(all)}`);
      expect(face !== 'star', 'it is left with stars for eyes');
      await page.run(`budget.push('goals')`);
      await page.until(FULL, 'the full price on Goals opened again');
      await finished(page);
    });

    await check('piggy-goal the full price waits on no piggy: one that has stopped, motion turned down, or none', async () => {
      const calm = (page) =>
        page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const still = await onGoals(dev, calm);
      await reached(still);
      await still.until(FULL, 'the full price with motion turned down');
      const all = await did(still);
      expect(!all.some((one) => /^(gulp|flip|somersault|dance)/.test(one)), `with motion turned down it did ${quoted(all)}`);
      await finished(still);
      const stopped = await onGoals(dev);
      await stopped.run('void (budget.piggy.pet.tick = () => {})');
      await reached(stopped);
      await stopped.until(FULL, 'the full price with a piggy that has stopped');
      await finished(stopped);
      // The weather is made for the piggy, and does not come without it.
      const none = await open(dev.address, phone, false, (page) => page.send('Network.setBlockedURLs', { urls: ['*/static/piggy*', '*/static/weather*'] }));
      await none.settled();
      await none.run(HELPERS);
      await none.run(`budget.push('goals')`);
      await none.until(`!!document.querySelector('.gl-total')`, 'the goals');
      expect(!(await none.run(`budget.piggy || document.querySelector('.pet')`)), 'there is a piggy');
      await reached(none);
      await none.until(FULL, 'the full price without a piggy');
      await finished(none, ['ERR_BLOCKED_BY_CLIENT']);
    });
  }, '2026-12-23');
}
