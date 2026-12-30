// Where the piggy lives on the home screen and the pages. Its clock is stepped by hand where that will do, so
// that nothing here waits for a whole play or for half a minute.

// In the page: the piggy's state, its box's edges, time passed at once, and what it stands in front of.
const HELPERS = `
  window.pig_ = () => {
    const { pet, at } = budget.piggy;
    return { at, x: pet.x, h: pet.h, busy: pet.busy, mood: pet.mood, night: pet.night, n: document.querySelectorAll('.pet').length };
  };
  // Long enough for its entrance, or whatever else it is doing, to be over.
  window.pass_ = () => {
    const { pet } = budget.piggy;
    pet.each(1);
    pet.each(0.3);
    for (let i = 0; i < 300 && pet.busy; i++) pet.tick(0.034);
    return true;
  };
  window.body_ = () => document.querySelector('.pet').shadowRoot.querySelector('[data-p=root]').getBoundingClientRect();
  // Every piece of text on show that the standing piggy, or another box, lies over.
  window.covered_ = (a = body_()) => {
    const found = [];
    // Text that lets the pointer through cannot be asked for by a point.
    for (const el of document.querySelectorAll('.gl-figures')) el.style.pointerEvents = 'auto';
    const walk = document.createTreeWalker(document.querySelector('#app'), NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode()) {
      const el = node.parentElement;
      if (!node.data.trim() || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      for (const b of range.getClientRects()) {
        const left = Math.max(a.left, b.left), right = Math.min(a.right, b.right);
        const top = Math.max(a.top, b.top), bottom = Math.min(a.bottom, b.bottom);
        if (right - left < 1 || bottom - top < 1) continue;
        // Only what would be seen there without it: not a digit rolled out of sight, nor what lies under a card.
        const seen = document.elementsFromPoint((left + right) / 2, (top + bottom) / 2).find((e) => !e.matches('.pet, .petline') && !e.closest('.petheap'));
        if (seen && el.contains(seen)) found.push(node.data);
      }
    }
    return found;
  };
  // Frames it spends off the ground without moving.
  window.hung_ = { run: 0, worst: 0 };
  let before_ = 0;
  const watch_ = () => {
    requestAnimationFrame(watch_);
    const { h } = budget.piggy.pet;
    hung_.run = h > 0.5 && Math.abs(h - before_) < 0.03 ? hung_.run + 1 : 0;
    hung_.worst = Math.max(hung_.worst, hung_.run);
    before_ = h;
  };
  requestAnimationFrame(watch_);
`;

// Where its feet should be on the screen: a little inside the end of the filled part of the bar.
const BAR_END = `Math.max(...[...document.querySelectorAll('.foot .bar i')].filter((i) => i.offsetWidth > 0)
  .map((i) => i.getBoundingClientRect().right)) - 11`;
const AT_END = `budget.piggy.at === 'bar' && !budget.piggy.pet.busy &&
  Math.abs(document.querySelector('.pet').getBoundingClientRect().left + budget.piggy.pet.x - (${BAR_END})) < 2`;

// What it wears on some day or other of itself.
const WORN = [
  'bare', 'pyjamas', 'teddies', 'winter', 'spring', 'summer', 'autumn', 'monday', 'newyear', 'grand', 'brigid', 'valentine', 'clover',
  'aran', 'easter', 'chick', 'bealtaine', 'bloomsday', 'lughnasa', 'halloween', 'witch', 'christmas', 'reindeer', 'pigday', 'fool',
];

// The words it covers where it stands, by what it wears and how thin or fat it is.
const DRESSED = `(() => {
  const { pet } = budget.piggy;
  const was = [pet.outfit, pet.B.x];
  const dress = (name, build) => (pet.wear(name), Object.assign(pet.B, { x: build, v: 0 }), pet.paint());
  const found = {};
  // And what a pile or the weather puts on it.
  const put = Object.keys(PiggyClothes.OUTFITS).filter((name) => name.startsWith('w-') || name === 'spa' || name === 'bag');
  for (const name of [...${JSON.stringify(WORN)}, ...put]) {
    for (const build of [-1, 0, 1]) {
      dress(name, build);
      const words = covered_();
      if (words.length) found[name + ' ' + build] = words;
    }
  }
  dress(...was);
  const { flesh } = pet;
  pet.flesh = 0;
  for (const name of ['bare', 'w-bones']) {
    dress(name, 0);
    const words = covered_();
    if (words.length) found['skeleton ' + name] = words;
  }
  pet.flesh = flesh;
  dress(...was);
  return found;
})()`;

export default async function piggyHome(helpers) {
  const { withState, check, open, phone, finished, fits, expect, quoted } = helpers;

  // A page with the piggy come in and standing.
  async function standing(dev, size = phone, before) {
    const page = await open(dev.address, size, false, before);
    await page.settled();
    await page.run(HELPERS);
    await page.run('pass_()');
    return page;
  }

  // For a check that steps its clock by hand: what a visit has due plays on a timer of its own, and is let by first.
  async function visited(dev) {
    const page = await standing(dev);
    const idle = `!budget.piggy.pet.busy && !budget.piggy.entering`;
    await page.until(`(async () => ${idle} && (await new Promise((done) => setTimeout(done, 400)), ${idle}))()`, 'nothing due');
    return page;
  }

  // Waits until it stands in the place, then says what is wrong with there being one piggy in it.
  async function stands(page, at, host) {
    await page.until(`(pass_(), budget.piggy.at === ${quoted(at)} && !budget.piggy.pet.busy)`, `the piggy at ${at}`);
    const state = await page.run('pig_()');
    expect(state.n === 1, `there are ${state.n} piggies at ${at}`);
    expect(await page.run(`!!document.querySelector(${quoted(host)}).querySelector('.pet')`), `it is not in ${host} at ${at}`);
  }

  // The figures as they are, changed, and drawn as a fresh answer.
  const figures = (page, change) =>
    page.run(`(() => { const next = JSON.parse(JSON.stringify(budget.view.page)); const n = next.period.now; ${change}; budget.apply(next); })()`);

  // The phone turned to another size.
  async function turn(page, { width, height }) {
    await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: true });
    await page.until(`innerWidth === ${width}`, `the phone ${width} wide`);
  }
  const side = { width: phone.height, height: phone.width };

  await withState('goals-usual', '', async (dev) => {
    await check('piggy-home it comes in without widening the page, and follows the end of what is left', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(HELPERS);
      const widest = await page.run(`(() => {
        const { pet } = budget.piggy;
        pet.each(1);
        pet.each(0.3);
        let widest = 0;
        for (let i = 0; i < 300 && pet.busy; i++) {
          pet.tick(0.034);
          widest = Math.max(widest, document.documentElement.scrollWidth - innerWidth, budget.home.scrollWidth - budget.home.clientWidth);
        }
        return widest;
      })()`);
      expect(widest <= 0, `coming in made the page ${widest} pixels wider`);
      await page.until(`(pass_(), ${AT_END})`, 'the piggy at the end of the bar');
      const first = await page.run('pig_().x');
      await figures(page, 'next.period.spent += n.budgetLeft / 2; n.balance -= n.budgetLeft / 2; n.budgetLeft /= 2');
      await page.until(`(pass_(), budget.piggy.pet.x < ${first} - 5 && ${AT_END})`, 'the piggy at the new end of the bar');
      expect(await page.run(`document.querySelector('.pet').getAttribute('aria-hidden') === 'true'`), 'a screen reader is told of it');
      const stops = `document.querySelector('.pet').shadowRoot.querySelectorAll('button, a, input, [tabindex]').length`;
      expect((await page.run(stops)) === 0, 'it takes a tab stop');
      // The square around it lets the pointer through; its own shape takes it.
      const hits = await page.run(`(() => {
        const a = body_();
        const b = document.querySelector('.pet').shadowRoot.querySelector('svg').getBoundingClientRect();
        const is = (x, y) => document.elementFromPoint(x, y) === document.querySelector('.pet');
        return [is(b.left + 2, b.top + 2), is(b.right - 2, b.top + 2), is(a.left + a.width / 2, a.top + a.height / 2)];
      })()`);
      expect(quoted(hits) === quoted([false, false, true]), `the pointer reaches ${quoted(hits)}`);
      await fits(page);
      await finished(page);
    });

    await check('piggy-home its place can go while it is still coming in, and it comes again', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(HELPERS);
      await page.run(`(() => {
        const { pet } = budget.piggy;
        pet.each(1);
        pet.each(0.3);
        budget.home.querySelector('.foot').hidden = true;
        pet.each(0.3);
        for (let i = 0; i < 300 && pet.busy; i++) pet.tick(0.034);
      })()`);
      await page.run(`budget.home.querySelector('.foot').hidden = false`);
      await stands(page, 'bar', '.foot');
      await finished(page);
    });

    await check('piggy-home turned on its side and back, it is there at once with no walk across the screen', async () => {
      const page = await visited(dev);
      // With its clock stopped a walk gets nowhere: only being put there brings it to the end of the bar.
      await page.run('void budget.piggy.pet.stop()');
      // The bar itself may still be on its way to new figures.
      const there = (what) => page.until(AT_END, `the piggy at the end of the bar, ${what}`);
      await turn(page, side);
      await there('on its side');
      await turn(page, phone);
      await there('upright again');
      // Turned as it walks.
      await figures(page, 'next.period.spent += n.budgetLeft / 2; n.balance -= n.budgetLeft / 2; n.budgetLeft /= 2');
      await page.until(`budget.piggy.pet.busy`, 'it to set off');
      await turn(page, side);
      await there('turned as it walks');
      // Turned during a scene, which goes on: it is put in its place once that is over.
      await page.run(`budget.piggy.play((pet) => [pet.wait(1)])`);
      await turn(page, phone);
      expect(await page.run('(budget.piggy.at, budget.piggy.pet.busy)'), 'turning cut the scene short');
      await page.run('pass_()');
      await there('after a scene it was turned during');
      // Turned as it shakes itself at a worry, it worries on.
      await figures(page, 'n.pace = { ...n.pace, kind: "runs-out", runsOut: next.period.last, daysBefore: 1 }');
      await page.until(`budget.piggy.pet.busy`, 'it to shake itself');
      await turn(page, side);
      await there('turned as it shakes itself');
      await page.run('pass_()');
      const mood = await page.run('pig_().mood');
      expect(mood === 'worry', `turned as it shook itself, it is ${mood}`);
      // Turned while it is still on its way in, it does not finish that off the screen.
      await page.run(`(() => {
        const foot = budget.home.querySelector('.foot');
        foot.hidden = true;
        budget.piggy.at;
        foot.hidden = false;
        budget.piggy.at;
      })()`);
      expect(await page.run('budget.piggy.entering'), 'it is not on its way in');
      await turn(page, phone);
      const off = await page.run(`(budget.piggy.at, document.querySelector('.pet').getBoundingClientRect().left + budget.piggy.pet.x - (${BAR_END}))`);
      expect(Math.abs(off) < 2, `turned on its way in, it is ${off} pixels from the end of the bar`);
      expect(!(await page.run(`budget.piggy.entering`)), 'put in its place, it still counts itself on its way in');
      await page.run('pass_()');
      await there('once it is in');
      await finished(page);
    });

    await check('piggy-home there is one piggy, landed, wherever the person goes, however fast', async () => {
      const page = await standing(dev);
      await page.run('budget.home.scrollTo(0, 600)');
      await stands(page, 'cap', '.cap');
      await page.run('budget.home.scrollTo(0, 0)');
      await stands(page, 'bar', '.foot');
      await page.run(`document.querySelector('.buy').click()`);
      await stands(page, 'sheet', '#sheet .panel');
      await page.run(`document.querySelector('#sheet .shut').click()`);
      await stands(page, 'bar', '.foot');
      // Closed again while it is still climbing up.
      await page.run(`new Promise((done) => {
        document.querySelector('.buy').click();
        setTimeout(() => { document.querySelector('#sheet .shut').click(); done(); }, 200);
      })`);
      await stands(page, 'bar', '.foot');
      await page.until(`document.querySelector('#sheet').hidden`, 'the sheet gone');
      for (const [name, host] of [['goals', '.gl-figures'], ['trends', '.ip-bars']]) {
        await page.run(`budget.push(${quoted(name)})`);
        await stands(page, name, host);
        // Once the page has come to rest, and the bar or column it stands on with it.
        await page.until(`(pass_(), !document.getAnimations().some((a) => a.playState === 'running' && a.effect.getComputedTiming().endTime !== Infinity) && !budget.piggy.pet.busy)`, `${name} at rest`);
        await page.until(`(pass_(), !covered_().length)`, `the piggy clear of the words on ${name}`);
        let dressed = await page.run(DRESSED);
        expect(!Object.keys(dressed).length, `on ${name}, dressed, it covers ${quoted(dressed)}`);
        // A column as tall as the chart must still leave the heading above it clear.
        if (name === 'trends') {
          // Under the figure at the heading's end, the last column is the one that could reach it.
          await page.run(`(() => {
            const last = top_().querySelector('.ip-cols').lastElementChild;
            top_().querySelector('.ip-bar.ip-current').classList.remove('ip-current');
            last.classList.add('ip-current');
            last.style.setProperty('--b', '132px');
            budget.piggy.moved();
          })()`);
          const over = `body_().right > top_().querySelector('.ip-current.ip-bar').getBoundingClientRect().right`;
          await page.until(`(pass_(), !budget.piggy.pet.busy && ${over})`, 'the piggy on the tall column');
          const under = await page.run('covered_()');
          expect(!under.length, `on a tall column it covers ${quoted(under)}`);
          dressed = await page.run(DRESSED);
          expect(!Object.keys(dressed).length, `on a tall column, dressed, it covers ${quoted(dressed)}`);
        }
        await page.run('budget.pop()');
        await stands(page, 'bar', '.foot');
      }
      // A page pushed while it is in mid-jump, and popped at once.
      await page.run(`void budget.piggy.pet.now(...budget.piggy.pet.leap(0, 40))`);
      await page.until('budget.piggy.pet.h > 10', 'the piggy in the air');
      await page.run(`budget.push('goals')`);
      await stands(page, 'goals', '.gl-figures');
      await page.run('budget.pop()');
      await stands(page, 'bar', '.foot');
      await page.until(AT_END, 'the piggy back at the end of the bar');
      const end = await page.run('pig_()');
      expect(end.h === 0, `it is left ${end.h} off the ground`);
      expect((await page.run('hung_.worst')) < 10, 'it hung in the air');
      await finished(page);
    });

    await check('piggy-home it wears the mood of the figures, sleeps when left alone and wakes to a touch', async () => {
      const page = await visited(dev);
      await page.run('budget.piggy.pet.each(29), pass_()');
      let state = await page.run('pig_()');
      expect(state.mood === 'sleep', `left alone by day it is ${state.mood}`);
      await page.run(`document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, clientX: 5, clientY: 500 })), pass_()`);
      state = await page.run('pig_()');
      expect(state.mood === 'fine', `touched, it is ${state.mood}`);
      await page.run('Date.prototype.getHours = () => 23, budget.piggy.pet.each(29), pass_()');
      state = await page.run('pig_()');
      expect(state.mood === 'sleep' && state.night, 'at night it sleeps without its nightcap');
      for (const [kind, mood] of [['runs-out', 'worry'], ['spent', 'flat']]) {
        await figures(page, `n.pace = { ...n.pace, kind: ${quoted(kind)}, runsOut: next.period.last, daysBefore: 1 }`);
        await page.until(`(pass_(), budget.piggy.pet.mood === ${quoted(mood)})`, `the piggy ${mood}`);
      }
      await finished(page);
    });

    await check('piggy-home over an open purchase it looks down at the sheet for as long as it hangs there', async () => {
      const page = await standing(dev);
      // The pointer's eyes come back on a timer, which is kept here to be run at will.
      await page.run(`(() => {
        const real = window.setTimeout;
        window.setTimeout = (work, ms) => {
          if (ms === 1500) window.gaze_ = work;
          return real(work, ms);
        };
        const b = body_();
        document.body.dispatchEvent(new PointerEvent('pointermove',
          { bubbles: true, pointerType: 'mouse', clientX: b.left - 40, clientY: b.top }));
        document.querySelector('.buy').click();
      })()`);
      await stands(page, 'sheet', '#sheet .panel');
      const down = async (when) => {
        const look = await page.run(`(() => {
          const { pet } = budget.piggy;
          for (let i = 0; i < 30; i++) {
            if (i % 8 === 0) pet.each(0.3);
            pet.tick(0.034);
          }
          return pet.lookAt.join();
        })()`);
        expect(look === '1,4', `${when} it looks at ${look}`);
      };
      await down('climbed up');
      await page.run('gaze_()');
      await down('after the pointer');
      await page.run(`document.querySelector('.pet').click(), pass_()`);
      await down('after a tap');
      await page.run(`(async () => {
        const thrown = budget.piggy.coins.toss([20, 20], 'slot', { stare: true });
        budget.piggy.pet.each(0.01);
        await thrown;
      })()`);
      await down('after a watched coin');
      await page.run(`budget.piggy.play((pet) => [pet.wait(0.1, null, [0, 0])]), pass_()`);
      await down('after a scene');
      // Motion turned down while it is still on its way up.
      await page.run(`document.querySelector('#sheet .shut').click()`);
      await stands(page, 'bar', '.foot');
      await page.run(`document.querySelector('.buy').click()`);
      await page.until(`!!document.querySelector('.pet').closest('#sheet') && budget.piggy.pet.busy`, 'it on its way up');
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      await page.run('budget.piggy.pet.tick(0.034)');
      await down('with motion turned down on the way');
      // And turned down from the start.
      await page.run(`document.querySelector('#sheet .shut').click()`);
      await stands(page, 'bar', '.foot');
      await page.run(`document.querySelector('.buy').click()`);
      await stands(page, 'sheet', '#sheet .panel');
      await down('with motion turned down');
      await finished(page);
    });

    await check('piggy-home a new week does not take away what it stands on', async () => {
      const page = await standing(dev);
      const newWeek = `next.period.first = next.period.next; next.period.next = kit.addDays(next.period.first, 7);
        next.period.last = kit.addDays(next.period.first, 6); next.period.spent = 0; next.period.days = [];
        n.budgetLeft = next.period.budget; n.balance = n.budgetLeft + n.extra`;
      // How solid the bar and the figures under it are, the moment the new figures are drawn.
      const solid = () =>
        page.run(`['.foot .bar', '.split'].map((part) => {
          let opacity = 1;
          for (let el = budget.home.querySelector(part); el; el = el.parentElement) opacity *= getComputedStyle(el).opacity;
          return opacity;
        }).join()`);
      // The first entrance, over in its own time, is not the one looked at.
      const rest = () => page.until(`!document.getAnimations().some((a) => a.playState === 'running' &&
        a.effect.getComputedTiming().endTime !== Infinity)`, 'the page at rest');
      await rest();
      await figures(page, newWeek);
      let seen = await solid();
      expect(seen === '1,1', `with a new week the bar and figures are at ${seen}`);
      await stands(page, 'bar', '.foot');
      // From a look at an earlier week too.
      await page.run('budget.turn(1)');
      await page.until(`(pass_(), !!budget.periodAt(1) && !budget.view.settle)`, 'the earlier week');
      await rest();
      await figures(page, newWeek);
      seen = await solid();
      expect(seen === '1,1', `from an earlier week they are at ${seen}`);
      expect((await page.run('budget.view.ago')) === 0, 'it stayed on the earlier week');
      await stands(page, 'bar', '.foot');
      await finished(page);
    });

    await check('piggy-home following a place that moves, it asks for one frame at a time', async () => {
      const page = await standing(dev);
      // The most looks taken in one frame. Past a few they are dropped, so that a runaway cannot hang the check.
      await page.run(`(() => {
        const real = window.requestAnimationFrame.bind(window);
        window.most_ = 0;
        let at = 0, taken = 0;
        window.requestAnimationFrame = (work) =>
          real(work.name !== 'look' ? work : (time) => {
            taken = time === at ? taken + 1 : 1;
            at = time;
            most_ = Math.max(most_, taken);
            if (taken < 8) work(time);
          });
      })()`);
      for (const [go, at] of [
        [`budget.push('goals')`, 'goals'],
        [`budget.pop()`, 'bar'],
        [`document.querySelector('.buy').click()`, 'sheet'],
        [`document.querySelector('#sheet .shut').click()`, 'bar'],
        [`budget.home.scrollTo({ top: 600, behavior: 'smooth' })`, 'cap'],
      ]) {
        await page.run(go);
        await page.until(`(pass_(), budget.piggy.at === ${quoted(at)})`, `the piggy at ${at}`);
        const most = await page.run('most_');
        expect(most === 1, `after ${go} it looked ${most} times in one frame`);
      }
      await finished(page);
    });

    await check('piggy-home in a new place it is out of sight until it comes in', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await page.run(HELPERS);
      // How it is drawn the moment it is put in another place, which is what the next picture shows.
      await page.run(`(() => {
        window.seen_ = [];
        let last;
        const see = () => {
          const pet = document.querySelector('.pet');
          if (!pet || pet.dataset.at === last) return;
          last = pet.dataset.at;
          const drawn = pet.shadowRoot;
          const down = Number(/translate\\([^ ]+ ([^)]+)\\)/.exec(drawn.querySelector('[data-p=root]').getAttribute('transform'))?.[1]);
          const behind = !!drawn.querySelector('[clip-path]') && down > 30;
          // Round the edge, most of it is still past it.
          const body = body_();
          const beyond = body.left > pet.closest('.hero, .pet-room')?.getBoundingClientRect().right - body.width / 2;
          seen_.push([last, behind || beyond]);
        };
        new MutationObserver(see).observe(document.body, { childList: true, subtree: true });
      })()`);
      // Waited for without passing time, which would have it come in before it is looked at.
      const arrives = async (count, at, host) => {
        await page.until(`seen_.length >= ${count}`, `the piggy moved to ${at}`);
        await stands(page, at, host);
      };
      await arrives(1, 'bar', '.foot');
      for (const [i, [go, at, host]] of [
        [`document.querySelector('.buy').click()`, 'sheet', '#sheet .panel'],
        [`document.querySelector('#sheet .shut').click()`, 'bar', '.foot'],
        [`budget.home.scrollTo(0, 600)`, 'cap', '.cap'],
        [`budget.home.scrollTo(0, 0)`, 'bar', '.foot'],
        [`budget.push('goals')`, 'goals', '.gl-figures'],
      ].entries()) {
        await page.run(go);
        await arrives(i + 2, at, host);
      }
      const seen = await page.run('seen_');
      const places = ['bar', 'sheet', 'bar', 'cap', 'bar', 'goals'];
      expect(quoted(seen) === quoted(places.map((at) => [at, true])), `in its new places it was out of sight: ${quoted(seen)}`);
      await finished(page);
    });

    await check('piggy-home it goes on after a scene whose act throws', async () => {
      const page = await standing(dev);
      await page.run(`budget.piggy.play((pet) => [pet.do(() => { throw new Error('boom'); }), pet.wait(9)]), pass_()`);
      await figures(page, 'next.period.spent += n.budgetLeft / 2; n.balance -= n.budgetLeft / 2; n.budgetLeft /= 2');
      await page.until(`(pass_(), ${AT_END})`, 'the piggy at the new end of the bar');
      await finished(page, ['boom']);
    });

    await check('piggy-home a place drawn anew is the same place, and the scene there goes on', async () => {
      const page = await standing(dev);
      // What a redraw does: the host's content, or the host itself, gives way to a new one without the piggy.
      const redraw = (host, whole) =>
        page.run(`(() => {
          const host = document.querySelector(${quoted(host)});
          const fresh = () => [...host.children].filter((e) => !e.matches('.pet')).map((e) => e.cloneNode(true));
          if (${whole}) {
            const next = host.cloneNode(false);
            next.append(...fresh());
            host.replaceWith(next);
          } else host.replaceChildren(...fresh());
        })()`);
      for (const [at, host, whole, go] of [
        ['goals', '.gl-figures', false, `budget.push('goals')`],
        ['goals', '.gl-figures', true, null],
        ['trends', '.ip-bars', true, `budget.pop(), budget.push('trends')`],
        ['sheet', '#sheet .panel', true, `budget.pop(), document.querySelector('.buy').click()`],
      ]) {
        if (go) await page.run(go);
        await stands(page, at, host);
        await page.run(`budget.piggy.play((pet) => [pet.wait(5), pet.do(() => (window.over_ = true))])`);
        await page.run(`window.over_ = false, budget.piggy.pet.each(0.1), budget.piggy.pet.tick(0.03), (window.act_ = budget.piggy.pet.act)`);
        await redraw(host, whole);
        const [same, h] = await page.run(`(() => {
          const { pet } = budget.piggy;
          pet.each(0.3);
          pet.tick(0.03);
          return [!!pet.act && pet.act === act_, pet.h];
        })()`);
        expect(same, `the ${at} scene was dropped by the redraw`);
        expect(at === 'sheet' || h === 0, `at ${at} it came in again, ${h} off the ground`);
        await stands(page, at, host);
        expect(await page.run('over_'), `the ${at} scene never ended`);
      }
      await finished(page);
    });

    // A scene that notes where the piggy was when it was asked to play it.
    const SCENE = `window.began_ = [];
      window.dropped_ = 0;
      budget.piggy.play(Object.assign((pet) => {
        began_.push([budget.piggy.at, budget.piggy.entering]);
        return [pet.wait(0.1)];
      }, { dropped: () => dropped_++ }))`;

    await check('piggy-home a scene waits for the piggy to have come in where it now belongs', async () => {
      const page = await standing(dev);
      for (const [go, at] of [
        [`document.querySelector('.buy').click()`, 'sheet'],
        [`document.querySelector('#sheet .shut').click()`, 'bar'],
        [`budget.push('goals')`, 'goals'],
        [`budget.pop()`, 'bar'],
      ]) {
        // Asked in the same breath, before the piggy has been told to look.
        const [now, early] = await page.run(`(() => {
          ${go};
          const now = budget.piggy.at;
          ${SCENE};
          return [now, began_.length && began_[0]];
        })()`);
        expect(now === null || now === at, `after ${go} it says it is at ${now}`);
        expect(!early || (early[0] === at && !early[1]), `the scene began at ${early}`);
        // Its acts are hurried, not its wait: that runs on the real clock, as the page it waits for does.
        await page.until(`(() => {
          for (let i = 0; i < 300 && budget.piggy.pet.busy && !began_.length; i++) budget.piggy.pet.tick(0.034);
          return began_.length;
        })()`, `the scene at ${at}`);
        const began = await page.run('began_');
        expect(quoted(began) === quoted([[at, false]]), `after ${go} the scene began ${quoted(began)}`);
        await stands(page, at, { sheet: '#sheet .panel', bar: '.foot', goals: '.gl-figures' }[at]);
      }
      await finished(page);
    });

    await check('piggy-home a scene with no place to play, or kept waiting, is dropped', async () => {
      const page = await standing(dev);
      await page.run(`budget.home.querySelector('.foot').hidden = true`);
      await page.run(`${SCENE}, budget.home.querySelector('.foot').hidden = false`);
      await stands(page, 'bar', '.foot');
      expect((await page.run('began_.length')) === 0, 'a scene with nowhere to play was kept');
      // A page with no place for it: a short wait is sat out, a long one is not.
      for (const [seconds, plays] of [[1, 1], [8, 0]]) {
        await page.run(`budget.push('accounts')`);
        await page.run(SCENE);
        expect((await page.run('budget.piggy.at')) === undefined, 'it says it is on a page it is not on');
        await page.run(`for (let i = 0; i < ${seconds} * 10; i++) budget.piggy.pet.each(0.1)`);
        expect((await page.run('began_.length')) === 0, 'it played under a page');
        await page.run('budget.pop()');
        await stands(page, 'bar', '.foot');
        const began = await page.run('began_.length');
        expect(began === plays, `after ${seconds} s it played ${began} times`);
        const told = await page.run('dropped_');
        expect(told === 1 - plays, `after ${seconds} s it was told ${told} times that it was dropped`);
      }
      // What plays on until another scene takes over ends with the one that was dropped.
      await page.run(`budget.piggy.play((pet) => {
        const again = pet.do(() => pet.next(pet.wait(0.5), again));
        return [again];
      })`);
      await page.run(`budget.push('accounts'), ${SCENE}, pass_()`);
      await page.run(`for (let i = 0; i < 80; i++) budget.piggy.pet.each(0.1)`);
      await page.run('budget.pop()');
      await stands(page, 'bar', '.foot');
      await finished(page);
    });

    await check('piggy-home its eyes follow a coin and come back, and no coin flies without it', async () => {
      const page = await standing(dev);
      const [watching, after] = await page.run(`(async () => {
        const { pet, coins } = budget.piggy;
        const thrown = coins.toss([20, 20], 'slot', { stare: true });
        pet.each(0.01);
        const watching = pet.lookAt.join();
        // A picture with no name, which a screen reader is to pass over.
        if (document.querySelector('.petcoin').getAttribute('aria-hidden') !== 'true') throw new Error('the coin is read out');
        await thrown;
        return [watching, pet.lookAt.join()];
      })()`);
      expect(watching !== '0,0' && after === '0,0', `its eyes were at ${watching}, and are left at ${after}`);
      // With no piggy to fly to or from, nothing is thrown and nothing keeps the caller waiting.
      const flying = await page.run(`(() => {
        const { coins } = budget.piggy;
        budget.home.querySelector('.foot').hidden = true;
        budget.piggy.pet.each(0.3);
        coins.toss([20, 20], 'slot');
        coins.spit(budget.home.querySelector('.buy'));
        return new Promise((done) => setTimeout(() => done(document.querySelectorAll('.petcoin').length), 300));
      })()`);
      expect(flying === 0, `${flying} coins fly with no piggy`);
      await finished(page);
    });

    await check('piggy-home dozing, it wakes before it walks to where the figures put it', async () => {
      const page = await standing(dev);
      await page.run('budget.piggy.pet.each(29), pass_()');
      expect((await page.run('pig_().mood')) === 'sleep', 'left alone it does not doze');
      const from = await page.run('pig_().x');
      await figures(page, 'next.period.spent += n.budgetLeft / 2; n.balance -= n.budgetLeft / 2; n.budgetLeft /= 2');
      // Every step of the way is looked at: not one of them is taken asleep.
      const [asleep, to] = await page.run(`(() => {
        const { pet } = budget.piggy;
        let asleep = 0;
        for (let i = 0; i < 400; i++) {
          if (i % 8 === 0) pet.each(0.3);
          const x = pet.x;
          pet.tick(0.034);
          if (pet.x !== x && pet.mood === 'sleep') asleep++;
        }
        return [asleep, pet.x];
      })()`);
      expect(to < from - 5, `it did not walk: from ${from} to ${to}`);
      expect(asleep === 0, `it took ${asleep} steps asleep`);
      await finished(page);
    });

    await check('piggy-home under a page or a sheet it is not drawn, and is again once that goes', async () => {
      const page = await standing(dev);
      await page.run(`(() => {
        const { pet } = budget.piggy;
        const paint = pet.paint.bind(pet);
        window.drawn_ = 0;
        pet.paint = () => { drawn_++; paint(); };
      })()`);
      // Two seconds of standing there, looked for and stepped.
      const drawn = () =>
        page.run(`(() => {
          const { pet } = budget.piggy;
          pet.each(0.3);
          const from = drawn_;
          for (let i = 0; i < 60; i++) pet.tick(0.034);
          return drawn_ - from;
        })()`);
      expect((await drawn()) > 10, 'it is not drawn on the bar');
      for (const [open, shut] of [
        // A page with no place for it.
        [`budget.push('settings')`, `budget.pop()`],
        // A sheet with no place for it, as tall as the screen.
        [`budget.raise([document.createElement('h2')])`, `budget.shut()`],
      ]) {
        await page.run(open);
        await page.run(`document.querySelector('#sheet .panel')?.style.setProperty('height', '100%')`);
        await page.until(`!document.getAnimations().some((a) => a.playState === 'running' && a.effect.getComputedTiming().endTime !== Infinity)`, 'it open');
        const under = await drawn();
        expect(under === 0, `after ${open} it is drawn ${under} times`);
        // Nor does it ask for every frame: it looks a few times a second.
        await page.until('!!budget.piggy.pet.timer && !budget.piggy.pet.moved', 'it to rest under there');
        await page.run(shut);
        await stands(page, 'bar', '.foot');
        expect((await drawn()) > 10, `after ${shut} it is no longer drawn`);
      }
      await finished(page);
    });

    await check('piggy-home standing, it covers no word at 320 and 390, on the bar or in the small header', async () => {
      for (const width of [320, 390]) {
        const page = await standing(dev, { width, height: 700 });
        await figures(page, 'n.balance = -123456789');
        await page.until(`(pass_(), ${AT_END})`, 'the piggy at the end of the bar');
        let under = await page.run('covered_()');
        expect(!under.length, `on the bar at ${width} it covers ${quoted(under)}`);
        // Whatever the day has it wear, and however thin or fat it is.
        const dressed = await page.run(DRESSED);
        expect(!Object.keys(dressed).length, `on the bar at ${width}, dressed, it covers ${quoted(dressed)}`);
        const said = await page.run(`(() => {
          budget.piggy.line.say('Half of what was left, in one bite.', 30);
          const line = document.querySelector('.petline');
          return line ? covered_(line.getBoundingClientRect()) : null;
        })()`);
        expect(said && !said.length, `its line at ${width} covers ${quoted(said)}`);
        await page.run('budget.piggy.line.hush()');
        await page.run('budget.home.scrollTo(0, 600)');
        await page.until(`(pass_(), budget.piggy.pet.busy === false && budget.home.querySelector('.cap.tight') !== null)`, 'the small header');
        // Where there is no room beside the figures, it is not there at all.
        if (await page.run('!!budget.piggy.at')) {
          await stands(page, 'cap', '.cap');
          // The list runs under the header, so only the header's own words count.
          under = await page.run(`covered_().filter((text) => document.querySelector('.cap').textContent.includes(text))`);
          expect(!under.length, `in the header at ${width} it covers ${quoted(under)}`);
        }
        await finished(page);
      }
    });

    await check('piggy-home as the small header grows again it is out of it at once', async () => {
      const page = await standing(dev);
      await page.run('budget.home.scrollTo(0, 600)');
      await stands(page, 'cap', '.cap');
      // Looked at in the same breath as the header lets go of its small shape.
      const [tight, inIt] = await page.run(`(() => {
        budget.home.scrollTo(0, 0);
        budget.home.dispatchEvent(new Event('scroll'));
        budget.piggy.at;
        return [!!budget.home.querySelector('.cap.tight'), !!budget.home.querySelector('.cap .pet')];
      })()`);
      expect(!tight && !inIt, `the header is ${tight ? 'still small' : 'growing'} and it is ${inIt ? 'still in it' : 'gone'}`);
      await stands(page, 'bar', '.foot');
      await finished(page);
    });

    await check('piggy-home at an earlier period it stands content at the end of what was spent', async () => {
      const page = await standing(dev);
      await figures(page, `n.pace = { ...n.pace, kind: 'spent' }`);
      await page.run('budget.turn(1)');
      await page.until(`!!budget.periodAt(1)`, 'the earlier period');
      await page.until(`(pass_(), budget.piggy.pet.mood === 'fine' && (!budget.piggy.at || (${AT_END})))`, 'the piggy at the end of what was spent');
      expect((await page.run('!!budget.piggy.at')) === (await page.run(`!budget.home.querySelector('.foot').hidden`)), 'there is a piggy without a bar');
      await finished(page);
    });

    await check('piggy-home the open menu is over a loose piggy and a flying coin, which come back on top when it shuts', async () => {
      const page = await standing(dev);
      await page.run(`document.querySelector('.cap .me').click()`);
      const settled = `!document.getAnimations().some((a) => a.playState === 'running' && a.effect.getComputedTiming().endTime !== Infinity)`;
      await page.until(settled, 'the menu open');
      // Both are put over the middle of the menu's first line, the coin stopped where it starts from.
      await page.run(`(() => {
        const { pet, hands, coins } = budget.piggy;
        const line = document.querySelector('.cap .menu button').getBoundingClientRect();
        const app = document.querySelector('#app').getBoundingClientRect();
        window.spot_ = [line.left + line.width / 2, line.top + line.height / 2];
        const at = [spot_[0] - app.left, spot_[1] - app.top];
        hands.loosen();
        hands.standOn(null, at[1] + 20);
        Object.assign(pet, { x: at[0], h: 0 });
        pet.paint();
        coins.toss(at, at);
        // A thing of a pile taken in the hand lies loose on the app too.
        const heap = document.createElement('div');
        heap.className = 'petheap loose';
        const thing = heap.appendChild(document.createElement('div'));
        thing.className = 'thing';
        Object.assign(thing.style, { position: 'absolute', left: '-10px', top: '-10px', width: '20px', height: '20px' });
        heap.style.left = at[0] + 'px';
        heap.style.top = at[1] + 'px';
        document.querySelector('#app').append(heap);
        const coin = document.querySelector('.petcoin');
        coin.style.pointerEvents = 'auto';
        for (const a of coin.getAnimations()) (a.pause(), (a.currentTime = 0));
      })()`);
      // What a tap on the spot lands on, and whether the coin and the piggy are both there to be hit.
      const top = `(() => {
        const all = document.elementsFromPoint(...spot_);
        const name = (el) => (el.closest('.menu') ? 'menu' : el.closest('.petheap') ? 'thing' : el.closest('.petcoin') ? 'coin' : el.closest('.pet') ? 'piggy' : null);
        return [...new Set(all.map(name).filter(Boolean))];
      })()`;
      const open = await page.run(top);
      expect(open[0] === 'menu' && ['coin', 'piggy', 'thing'].every((name) => open.includes(name)), `with the menu open, from the top: ${quoted(open)}`);
      await page.run(`document.querySelector('.cap .me').click()`);
      const closing = await page.run(top);
      expect(closing[0] === 'menu', `while the menu shuts, from the top: ${quoted(closing)}`);
      await page.until(`document.querySelector('.cap .menu').hidden`, 'the menu shut');
      const shut = await page.run(top);
      expect(shut.includes('piggy') && shut.includes('coin') && shut[0] !== 'menu', `once shut, from the top: ${quoted(shut)}`);
      expect((await page.run('pig_().n')) === 1, 'the piggy is not there once');
      await finished(page);
    });

    await check('piggy-home with motion turned down it stands still in its places', async () => {
      const calm = (page) =>
        page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      const page = await standing(dev, phone, calm);
      await page.until(AT_END, 'the piggy at the end of the bar');
      // A tap on the blue still feeds it, and a thing can still be given to it; one in the hand stops the leading.
      const hands = await page.run(`(() => {
        const { hands } = budget.piggy;
        const free = [hands.place, hands.under];
        budget.piggy.carrying = true;
        const busy = [hands.place ?? null, hands.under];
        budget.piggy.carrying = false;
        return [...free, ...busy];
      })()`);
      expect(quoted(hands) === quoted(['bar', 'bar', null, 'bar']), `with motion turned down its hands are at ${quoted(hands)}`);
      await figures(page, 'n.budgetLeft /= 2; n.pace = { ...n.pace, kind: "spent" }');
      await page.until(`(pass_(), ${AT_END} && budget.piggy.pet.mood === 'flat')`, 'the piggy lying at the new end');
      await page.run(`document.querySelector('.pet').click()`);
      // Read in the same breath as it is moved: what the next picture shows.
      const drawn = await page.run(`(document.querySelector('.buy').click(), budget.piggy.at,
        document.querySelector('.pet').shadowRoot.querySelector('[data-p=root]').getAttribute('transform'))`);
      expect(drawn.startsWith('translate(0 15'), `moved to the sheet, it is first drawn as ${drawn}`);
      await page.until(`budget.piggy.at === 'sheet'`, 'the piggy on the sheet');
      const state = await page.run('pig_()');
      expect(!state.busy && state.h < 0, `on the sheet it is ${quoted(state)}`);
      await page.run(`document.querySelector('#sheet .shut').click()`);
      await stands(page, 'bar', '.foot');
      for (const touch of [
        `document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, clientX: 5, clientY: 500 }))`,
        `document.querySelector('.pet').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`,
        `document.body.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'Shift' }))`,
      ]) {
        await figures(page, 'n.pace = { ...n.pace, kind: "ok" }');
        await page.run('budget.piggy.pet.each(29), pass_()');
        expect((await page.run('pig_().mood')) === 'sleep', 'left alone it does not doze');
        const after = await page.run(`(${touch}, pig_())`);
        expect(after.mood === 'fine' && !after.busy && after.h === 0, `after ${touch} it is ${quoted(after)}`);
      }
      await finished(page);
    });
  });

  await withState('goals-usual', '', async (dev) => {
    // A week of 140.00 with four days left, today's among them: 80.00 is what they need.
    const week = (left, kind, extra = 50000) => `next.period.first = kit.addDays(next.today, -3); next.period.last = kit.addDays(next.today, 3);
      next.period.next = kit.addDays(next.today, 4); next.period.budget = 14000; delete n.expected;
      n.budgetLeft = ${left}; n.extra = ${extra}; n.balance = n.budgetLeft + n.extra;
      n.pace = { ...n.pace, kind: ${quoted(kind)}, runsOut: next.period.last, daysBefore: 1 }`;
    const sized = async (page, change) => {
      await figures(page, change);
      return page.run('(pass_(), budget.piggy.pet.fed_)');
    };
    const near = (a, b) => Math.abs(a - b) < 0.005;
    // 500.00 of Extra is 25 days of that budget.
    const spare = Math.log2(1 + 25 / 7) / Math.log2(1 + 90 / 7);

    await check('piggy-home it is as thin as what is left of the week, and as fat as its Extra while that is enough', async () => {
      const page = await standing(dev);
      for (const [left, size] of [[7200, spare], [5760, -0.3], [4800, -0.5], [2400, -1], [0, -1]]) {
        const got = await sized(page, week(left, 'runs-out'));
        expect(near(got, size), `with ${left} of 14000 left it is ${got}, not ${size}`);
        if (!left) {
          // The bones are drawn thin, whatever the forecast and the Extra say.
          const boned = await sized(page, week(left, 'left', 180000));
          expect(boned === -1, `with nothing left that is said to last it is ${boned}`);
          continue;
        }
        const lasting = await sized(page, week(left, 'left'));
        expect(near(lasting, spare), `where ${left} will last it is ${lasting}, not ${spare}`);
        const bare = await sized(page, week(left, 'left', 0));
        expect(bare === 0, `where ${left} will last, with no Extra, it is ${bare}`);
      }
      // A new week counts in full; with no forecast at all, only a little.
      const soon = await sized(page, week(2400, 'new-period'));
      expect(near(soon, -1), `on the first day of a new week it is ${soon}`);
      const unsaid = await sized(page, `${week(2400, 'runs-out')}; n.pace = null`);
      expect(near(unsaid, -0.35), `with no forecast it is ${unsaid}`);
      const fattest = await sized(page, week(12000, 'left', 180000));
      expect(near(fattest, 1), `with 90 days of Extra it is ${fattest}`);
      await finished(page);
    });

    await check('piggy-home while the new money is late it stays thin, or bones, until it comes', async () => {
      const page = await standing(dev);
      const late = `next.period.first = next.period.next; next.period.last = kit.addDays(next.period.first, 6);
        next.period.next = kit.addDays(next.period.first, 7); next.period.budget = null; next.period.spent = 0;
        next.period.days = []; n.budgetLeft = 0; n.extra = 0; n.expected = { amount: 14000, on: next.today, late: false }`;
      for (const [left, size, bony] of [[2400, -1, false], [0, -1, true]]) {
        await figures(page, week(left, 'runs-out'));
        await page.until(`(pass_(), budget.piggy.pet.fed_ === ${size} && budget.piggy.pet.bony === ${bony})`, 'the piggy as thin as that');
        const kept = await sized(page, late);
        // Off the bar, where there is less room, and back: it is the same size still.
        await page.run('budget.home.scrollTo(0, 600)');
        await stands(page, 'cap', '.cap');
        await page.run('budget.home.scrollTo(0, 0)');
        await stands(page, 'bar', '.foot');
        const back = await page.run('[budget.piggy.pet.fed_, budget.piggy.pet.bony]');
        expect(kept === size && quoted(back) === quoted([size, bony]), `with the money late it is ${kept}, then ${quoted(back)}`);
        const paid = await sized(page, week(12000, 'left', 0));
        expect(paid === 0, `once the money is in it is ${paid}`);
        await page.until(`(pass_(), !budget.piggy.pet.bony)`, 'it in the flesh again');
      }
      await finished(page);
    });

    // In the page: what moved the bar and its neighbours while the piggy did something, by how long each dip is.
    const DIPS = `window.dips_ = (size, acts) => {
      const { pet } = budget.piggy;
      Object.assign(pet.B, { x: size, v: 0 });
      pet.build = size;
      pet.paint();
      const real = Element.prototype.animate;
      const found = new Set();
      Element.prototype.animate = function (frames, how) {
        if (this.matches('.foot .bar')) found.add(how.duration);
        return real.call(this, frames, how);
      };
      pet.now(...acts(pet, budget.piggy.x));
      for (let i = 0; i < 400 && pet.busy; i++) pet.tick(0.034);
      Element.prototype.animate = real;
      return [...found];
    }`;

    await check('piggy-home a fat one shakes the bar at a step, a run and a landing, and no other does', async () => {
      const page = await standing(dev);
      await page.run(DIPS);
      for (const [what, acts, time] of [
        ['a walk', '(pet, x) => pet.go(x - 150, 46)', 210],
        ['a run', '(pet, x) => { pet.x = x - 150; return pet.go(x, 200); }', 170],
        ['a leap', '(pet) => pet.leap(0, 16)', 480],
      ]) {
        const fat = await page.run(`dips_(1, ${acts})`);
        expect(fat.includes(time), `fat, ${what} dips the bar for ${quoted(fat)}`);
        const usual = await page.run(`dips_(0, ${acts})`);
        expect(!usual.length, `at its usual size, ${what} dips the bar for ${quoted(usual)}`);
      }
      await finished(page);
    });

    await check('piggy-home the bar, the piggy and what lies on the bar sink together, and only under it', async () => {
      const page = await standing(dev);
      const moved = await page.run(`(() => {
        const foot = budget.home.querySelector('.foot');
        for (const name of ['petheap', 'wx-ground']) foot.appendChild(document.createElement('div')).className = name;
        const sunk = () => ['.bar', '.pet', '.petheap', '.wx-ground'].map((part) =>
          budget.app.querySelector(part).getAnimations().filter((a) => a.effect.getKeyframes().some((f) => f.translate)).length);
        const { pet, hands } = budget.piggy;
        document.getAnimations().forEach((a) => a.cancel());
        pet.trod(3, 400);
        const together = sunk();
        document.getAnimations().forEach((a) => a.cancel());
        // In a hand or on something else it is not on the bar; let down on the bar it is, loose as it is.
        hands.loosen();
        hands.standOn(null, 200);
        pet.trod(3, 400);
        const away = sunk();
        hands.standOn(foot.querySelector('.bar'), 100);
        pet.trod(3, 400);
        return [together, away, sunk()];
      })()`);
      expect(quoted(moved) === quoted([[1, 1, 1, 1], [0, 0, 0, 0], [1, 0, 1, 1]]), `what sank is ${quoted(moved)}`);
      await finished(page);
    });

    await check('piggy-home only a very fat one dropped hard makes the balance hop', async () => {
      const page = await standing(dev);
      const hops = await page.run(`[[1, 90], [1, 20], [0, 90]].map(([size, fell]) => {
        const { pet } = budget.piggy;
        Object.assign(pet.B, { x: size, v: 0 });
        pet.build = size;
        pet.paint();
        document.getAnimations().forEach((a) => a.cancel());
        pet.quake(fell);
        return document.querySelector('.cap .big').getAnimations().length;
      })`);
      expect(quoted(hops) === quoted([1, 0, 0]), `it hopped ${quoted(hops)}`);
      await finished(page);
    });

    await check('piggy-home bones keep the hat and scarf of the snow through a tap, and change no more', async () => {
      const page = await standing(dev);
      await figures(page, week(0, 'spent'));
      await page.until('(pass_(), budget.piggy.pet.bony)', 'the skeleton');
      const [worn, changes] = await page.run(`(() => {
        const { hands, pet } = budget.piggy;
        const { outfitFor } = PiggyClothes;
        PiggyClothes.outfitFor = () => 'w-bones';
        hands.wears(null);
        pass_();
        let changes = 0;
        const change = pet.change.bind(pet);
        pet.change = (name) => (changes++, change(name));
        hands.dressUp('pirate', 75);
        for (let i = 0; i < 20; i++) pass_();
        const worn = pet.outfit;
        Object.assign(PiggyClothes, { outfitFor });
        return [worn, changes];
      })()`);
      expect(worn === 'w-bones' && changes === 0, `bones in the snow wear ${worn} after ${changes} changes`);
      // What the next page would remember of these bones.
      await page.run('localStorage.clear()');
      await finished(page);
    });

    await check('piggy-home what a pile puts on it gives way to a tap, a feast and bed, and goes over the weather\'s clothes', async () => {
      const page = await standing(dev);
      const worn = await page.run(`(() => {
        const { hands, pet } = budget.piggy;
        const { outfitFor, feastOn, isLate } = PiggyClothes;
        const wear = (usual, feast, late) => {
          Object.assign(PiggyClothes, { outfitFor: () => usual, feastOn: () => feast, isLate: () => late });
          hands.wears('bag');
          // Whatever it was at is over first, and then it changes.
          pass_();
          pass_();
          return pet.outfit;
        };
        const out = [wear('bare'), wear('w-rain'), wear('monday'), wear('christmas', 'christmas'), wear('pyjamas', undefined, true)];
        hands.dressUp('pirate', 75);
        out.push(wear('bare'));
        Object.assign(PiggyClothes, { outfitFor, feastOn, isLate });
        return out;
      })()`);
      expect(quoted(worn) === quoted(['bag', 'w-rain bag', 'bag', 'christmas', 'pyjamas', 'pirate']), `it wore ${quoted(worn)}`);
      await finished(page);
    });
  });

  await withState('disconnected-admin', '', async (dev) => {
    await check('piggy-home it sleeps on the card that asks to reconnect, and leaves it as the card folds away', async () => {
      const page = await standing(dev);
      await stands(page, 'notice', '.notice');
      expect((await page.run('pig_().mood')) === 'sleep', 'it is awake on the card');
      const under = await page.run('covered_()');
      expect(!under.length, `on the card it covers ${quoted(under)}`);
      // Scrolled away and back, it is there asleep as it was left, with no second entrance.
      await page.run('budget.home.scrollTo(0, 600)');
      await stands(page, 'cap', '.cap');
      const inCard = `!!document.querySelector('.pet').closest('.notice')`;
      await page.run('budget.home.scrollTo(0, 0)');
      const back = await page.until(`${inCard} && [budget.piggy.pet.busy, budget.piggy.pet.mood, budget.piggy.pet.face]`, 'it back on the card');
      expect(quoted(back) === quoted([false, 'sleep', null]), `back on the card it is ${quoted(back)}`);
      await page.run('window.access_ = budget.view.page.access');
      await figures(page, `next.state = 'live'; next.access = []`);
      await page.until(`budget.piggy.at === 'bar'`, 'the piggy off the folding card');
      expect((await page.run('pig_().n')) === 1, 'there is more than one piggy');
      await stands(page, 'bar', '.foot');
      // Asked to reconnect anew, the card is greeted as a new one.
      await figures(page, `next.state = 'disconnected'; next.access = window.access_`);
      await page.until(inCard, 'it on the new card');
      expect(await page.run('budget.piggy.pet.busy'), 'it did not come onto the new card');
      await stands(page, 'notice', '.notice');
      await finished(page);
    });

    await check('piggy-home turned as a tap wakes it on the card, it is asleep there still', async () => {
      const page = await visited(dev);
      await stands(page, 'notice', '.notice');
      await page.run(`budget.piggy.pet.stop(); document.querySelector('.pet').click()`);
      expect((await page.run('pig_().mood')) === 'fine', 'a tap did not wake it');
      await turn(page, side);
      const mood = await page.run('(budget.piggy.at, pig_().mood)');
      expect(mood === 'sleep', `turned as it woke, it is ${mood} on the card`);
      await finished(page);
    });

    await check('piggy-home long asleep it stops drawing its breath, and a touch or coming back starts it again', async () => {
      const page = await visited(dev);
      await page.run(`(() => {
        const { pet } = budget.piggy;
        const paint = pet.paint.bind(pet);
        window.drawn_ = 0;
        pet.paint = () => { drawn_++; paint(); };
        // Its clock, stepped by hand: so many seconds of it, and how often it was drawn in them.
        window.sleep_ = (seconds) => {
          const from = drawn_;
          for (let t = 0; t < seconds; t += 0.034) pet.tick(0.034);
          return drawn_ - from;
        };
      })()`);
      expect((await page.run('sleep_(10)')) > 100, 'just asleep, it is not drawn breathing');
      for (const [what, wake] of [
        ['a touch', `document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, clientX: 5, clientY: 500 }))`],
        ['coming back to the app', `(Object.defineProperty(document, 'hidden', { configurable: true, value: true }), document.dispatchEvent(new Event('visibilitychange')), delete document.hidden, document.dispatchEvent(new Event('visibilitychange')))`],
      ]) {
        await page.run('sleep_(70)');
        const long = await page.run('sleep_(10)');
        expect(long === 0, `long asleep it is drawn ${long} times in ten seconds`);
        const after = await page.run(`(${wake}, [sleep_(10), budget.piggy.pet.mood])`);
        expect(after[0] > 100 && after[1] === 'sleep', `after ${what} it is drawn ${after[0]} times, ${after[1]}`);
      }
      await finished(page);
    });
  });

  await withState('swipe', 'alex', async (dev) => {
    const turn = async (page, id) => {
      await page.run(`budget.deck.to(${quoted(id)})`);
      await page.until('!budget.deck.moving', `the view of ${id}`);
    };
    // What it wears, and what of the budget's can be seen on it and about it.
    const worn = (page) =>
      page.run(`(() => {
        pass_();
        const { pet } = budget.piggy;
        const layers = Object.values(PiggyPiles.Heap.layers);
        return { mood: pet.mood, bones: pet.bony, size: Math.round(pet.shaped * 10) / 10, outfit: pet.outfit,
          pile: layers.some((el) => el.isConnected && el.style.visibility !== 'hidden') };
      })()`);
    const plain = { mood: 'fine', bones: false, size: 0, outfit: 'w-snow', pile: false };

    await check('piggy-home away from the budget it stays dressed for the weather, at its ordinary size with nothing of the budget on it, which is all there once back', async () => {
      const page = await standing(dev);
      // Nothing is left of the week, there is snow and a pile lies on the bar.
      await page.run(`Object.assign(PiggyClothes, { isLate: () => false, feastOn: () => '' })`);
      await figures(page, `n.budgetLeft = 0; n.pace = { ...n.pace, kind: 'spent' }`);
      await page.run(`budget.sky.set({ weather: 'snow', night: '', level: 0.5 }), budget.piggy.pile.lies('eating', 2)`);
      const spent = { mood: 'flat', bones: true, size: -1, outfit: 'w-bones', pile: true };
      const isSpent = `(pass_(), (({ pet }) => pet.bony && pet.mood === 'flat' && pet.outfit === 'w-bones' && !pet.busy)(budget.piggy))`;
      await page.until(isSpent, 'it to be bones in the snow');
      expect(quoted(await worn(page)) === quoted(spent), `on the budget it is ${quoted(await worn(page))}`);
      for (const id of ['worth', 'savings', 'investments']) {
        await turn(page, id);
        const got = await worn(page);
        expect(quoted(got) === quoted(plain), `on ${id} it is ${quoted(got)}`);
      }
      await page.run(`kit.api('GET', '/api/accounts').then((all) => budget.push('account', all.accounts.find((a) => a.name === 'Rainy day').id))`);
      await page.until(`(pass_(), budget.piggy.at === 'months')`, 'it on the account');
      const there = await worn(page);
      expect(quoted(there) === quoted(plain), `on an account it is ${quoted(there)}`);
      await page.run('history.back()');
      await page.until(`!budget.stack.length`, 'the home');
      await turn(page, 'budget');
      await page.until(isSpent, 'it to be bones again');
      await page.until(`(pass_(), Object.values(PiggyPiles.Heap.layers).some((el) => el.style.visibility !== 'hidden'))`, 'the pile again');
      expect(quoted(await worn(page)) === quoted(spent), `back on the budget it is ${quoted(await worn(page))}`);
      await finished(page);
    });

    // A finger's tap on what a selector finds on the screen on top, or in the document.
    const touch = async (page, find, what) => {
      // A page still sliding in or out is somewhere else by the time the finger lands.
      await page.until(`top_() === (budget.stack.at(-1)?.el ?? budget.home) && !budget.stack.at(-1)?.x`, 'the page to be in its place');
      await page.until(`!!(${find}) && !document.getAnimations().some((a) => a.playState === 'running' && a.effect.getComputedTiming().endTime !== Infinity)`, what);
      const [x, y] = await page.run(`(() => { const b = (${find}).getBoundingClientRect(); return [b.left + b.width / 2, b.top + b.height / 2]; })()`);
      await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
      await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    };
    const fromMenu = async (page, name) => {
      await touch(page, `document.querySelector('.cap button.me')`, 'the menu button');
      await touch(page, `byText_('[role=menuitem]', ${quoted(name)}, document)`, name);
      await page.until('budget.stack.length === 1', `the page of ${name}`);
    };
    const goBack = async (page) => {
      await touch(page, `top_().querySelector('.backto')`, 'the way back');
      await page.until('!budget.stack.length', 'the home');
    };
    // In its own time, with nothing here stepping it: a drawing that fails stops its clock for good. Hidden
    // by a page, it rests once it has done what it was at, and only its clock goes on.
    const lives = async (page, bones, where, hidden = false) => {
      const [from, last] = await page.run('[budget.piggy.pet.t, performance.now()]');
      await page.until(
        hidden
          ? `(({ covered, last, frame, timer }) => covered && last > ${last} && !!(frame || timer))(budget.piggy.pet)`
          : `budget.piggy.pet.t > ${from} + 0.5`,
        `it to move ${where}`,
      );
      const outfit = bones ? 'bare' : 'pyjamas';
      await page.until(`budget.piggy.pet.bony === ${bones} && budget.piggy.pet.outfit === '${outfit}'`, `it ${bones ? 'in bones' : 'whole and dressed'} ${where}`);
    };
    // The week's money is spent, and it has something with cloth to wear.
    const spentInCloth = async () => {
      const page = await standing(dev);
      await page.run(`PiggyClothes.outfitFor = () => 'pyjamas'`);
      await figures(page, `n.budgetLeft = 0; n.pace = { ...n.pace, kind: 'spent' }`);
      await lives(page, true, 'on the budget');
      return page;
    };

    await check('piggy-home with the money spent, a page over another view leaves it whole, dressed and moving', async () => {
      const page = await spentInCloth();
      for (const id of ['worth', 'savings', 'investments']) {
        await turn(page, id);
        await lives(page, false, `on ${id}`);
        await fromMenu(page, 'Settings');
        await lives(page, false, `under Settings over ${id}`, true);
        await goBack(page);
        await lives(page, false, `back on ${id}`);
      }
      await turn(page, 'budget');
      await lives(page, true, 'back on the budget');
      await finished(page);
    });

    await check('piggy-home with the money spent, it is bones again however it comes back to the budget', async () => {
      const page = await spentInCloth();
      await fromMenu(page, 'Accounts');
      await lives(page, false, 'on Accounts');
      await touch(page, `top_().querySelector('[data-go^="account/"]')`, 'an account');
      await page.until(`budget.stack.length === 2`, 'the page of the account');
      await lives(page, false, 'on the account');
      await touch(page, `top_().querySelector('.backto')`, 'the way back');
      await page.until('budget.stack.length === 1', 'Accounts again');
      await lives(page, false, 'back on Accounts');
      await goBack(page);
      await lives(page, true, 'back from Accounts');
      // Dressed for the page before it was ever drawn there, and off again.
      await page.run(`budget.push('accounts'), budget.piggy.hands.dress(), budget.pop()`);
      await lives(page, true, 'back from a page it hardly saw');
      // Out of its place, in a hand's way.
      await turn(page, 'savings');
      await lives(page, false, 'on Savings');
      await page.run(`budget.piggy.hands.loosen(), budget.deck.to('budget'), budget.piggy.pet.paint()`);
      await lives(page, true, 'back from being loose');
      // The money comes while it is away.
      await turn(page, 'worth');
      await lives(page, false, 'on Net worth');
      await figures(page, `n.budgetLeft = 9000; n.pace = { ...n.pace, kind: 'left' }`);
      await turn(page, 'budget');
      await lives(page, false, 'on the budget with money again');
      await finished(page);
    });

    await check('piggy-home a card it holds up on the budget is gone as soon as the view turns', async () => {
      const page = await standing(dev);
      await page.run(`budget.piggy.play((pet) => pet.nears('cup', 0.9))`);
      await page.until('(budget.piggy.pet.tick(0.1), !!budget.piggy.pet.coaching)', 'the card');
      expect(!(await page.run(`(budget.deck.to('worth'), !!budget.piggy.pet.coaching)`)), 'the card goes along');
      await finished(page);
    });
  });
}
