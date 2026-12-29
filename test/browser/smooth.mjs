// How evenly the app moves: what gives way to something else gets there frame by frame.

// Put in before the page loads: an answer can be held back until the check lets it go.
const HELD = `(() => {
  const send = window.fetch;
  let open;
  let gate;
  window.hold = (path) => {
    window.held = path;
    gate = new Promise((done) => (open = done));
  };
  window.release = () => {
    window.held = '';
    open();
  };
  window.fetch = async (url, options) => {
    if (window.held && String(url).includes(window.held)) await gate;
    return send(url, options);
  };
})()`;

export default async function smooth({
  withState, check, open, finished, expect, tap, quoted, fromMenu, phone, pressKey, pause, openNewestPurchaseSheet, settleSheet, asJson,
}) {
  async function start(dev, size = phone) {
    const page = await open(dev.address, size, false, (page) => page.send('Page.addScriptToEvaluateOnNewDocument', { source: HELD }));
    await page.settled();
    // Ten times slower, so that a frame's step is small however busy the machine is.
    await page.send('Animation.enable');
    await page.send('Animation.setPlaybackRate', { playbackRate: 0.1 });
    return page;
  }
  const rest = (page) =>
    page.run(`document.getAnimations().forEach((a) => { if (a.effect.getComputedTiming().endTime !== Infinity) a.finish(); })`);
  const hold = (page, path) => page.run(`window.hold(${quoted(path)})`);
  const release = 'window.release()';

  // Does `act`, then follows the top of a part frame by frame until `ready` has held for ten frames. Gives the
  // largest step of one frame, and how far the part ends from where it began; the same of the blue card's lower
  // edge, and how far the room under the card ever strayed from what it was.
  async function follow(page, part, act, ready) {
    await page.run(`new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))`);
    const [most, edge, gap] = await page.run(`new Promise((done, failed) => {
      const at = () => (${part}).getBoundingClientRect().top;
      const low = () => top_().querySelector('.deck-card').getBoundingClientRect().bottom;
      const room = () => top_().querySelector('.deck-body').getBoundingClientRect().top - low();
      let last = (window.began = at());
      let lowest = (window.beganLow = low());
      const stood = room();
      let most = 0;
      let edge = 0;
      let gap = 0;
      let after = 0;
      let frames = 0;
      const tick = () => {
        const now = at();
        most = Math.max(most, Math.abs(now - last));
        last = now;
        edge = Math.max(edge, Math.abs(low() - lowest));
        lowest = low();
        gap = Math.max(gap, Math.abs(room() - stood));
        if (${ready}) after++;
        if (after >= 10) done([most, edge, gap]);
        else if (++frames > 900) failed(new Error('never ready'));
        else requestAnimationFrame(tick);
      };
      ${act};
      requestAnimationFrame(tick);
    })`);
    await rest(page);
    const way = await page.run(`Math.abs((${part}).getBoundingClientRect().top - window.began)`);
    const edgeWay = await page.run(`Math.abs(top_().querySelector('.deck-card').getBoundingClientRect().bottom - window.beganLow)`);
    return { most, way, edge, edgeWay, gap };
  }
  function even({ most, way, edge, edgeWay, gap }, what) {
    expect(way > 25, `${what} moved only ${Math.round(way)}px, so nothing was tried`);
    expect(most < 20, `${what} jumped ${Math.round(most)}px of ${Math.round(way)}px in one frame`);
    expect(edgeWay > 25, `the card under ${what} changed by only ${Math.round(edgeWay)}px, so nothing was tried`);
    expect(edge < 20, `the card under ${what} jumped ${Math.round(edge)}px of ${Math.round(edgeWay)}px in one frame`);
    expect(gap < 2, `the card and ${what} came ${Math.round(gap)}px apart or together`);
  }
  async function leftNothing(page, parts) {
    const left = await page.run(`[
      document.getAnimations().filter((a) => a.effect.getComputedTiming().endTime !== Infinity).length,
      top_().querySelectorAll('.bones, .folding').length,
      [...top_().querySelectorAll(${quoted(parts)})].filter((e) => e.getAttribute('style')).length,
    ]`);
    expect(left.join() === '0,0,0', `left behind: ${left[0]} motions, ${left[1]} placeholders or folds, ${left[2]} inline styles`);
  }

  // Lets the answer come as something is drawn into `root`, and tells whether every part of it starts unseen.
  const fadesIn = (page, root) =>
    page.run(`new Promise((done) => {
      const into = ${root};
      new MutationObserver((_, watch) => {
        if (into.querySelector('.bones') || into.querySelector(':scope > p[role=status]')) return;
        watch.disconnect();
        done([...into.children].every((part) => part.getAnimations().some((a) => a.effect.getKeyframes()[0].opacity === '0')));
      }).observe(into, { childList: true });
      window.release();
    })`);
  // The largest step of one frame a part takes as the answer comes, and how far it goes in all.
  const step = (page, part, ready = `!top_().querySelector('.bones')`) =>
    page.run(`new Promise((done) => {
      const at = () => (${part}).getBoundingClientRect().top;
      const from = at();
      let last = from;
      let most = 0;
      let frames = 0;
      const tick = () => {
        most = Math.max(most, Math.abs(at() - last));
        last = at();
        if (${ready} && !document.getAnimations().some((a) => a.effect.getComputedTiming().endTime !== Infinity && a.playState === 'running')) done([most, Math.abs(at() - from)]);
        else if (++frames > 900) done([Infinity, 0]);
        else requestAnimationFrame(tick);
      };
      window.release();
      requestAnimationFrame(tick);
    })`);
  async function pushHeld(dev, path, name, id, size) {
    const page = await start(dev, size);
    await hold(page, path);
    await page.run(`budget.push(${quoted(name)}${id ? `, ${quoted(id)}` : ''})`);
    await page.until(`!!top_().querySelector('.bones, .deck-body, [role=status]')`, 'the placeholder');
    await rest(page);
    return page;
  }

  const body = `top_().querySelector('.deck-body > *')?.parentElement`;
  const drawn = '.deck-card, .deck-body, .deck-body > *, .deck-in > *';
  const running = `document.getAnimations().filter((a) => a.effect.getComputedTiming().endTime !== Infinity).length`;

  // Opens a page from the menu with its answer held, and checks how what takes the place of the bones comes in.
  async function fromHeld(dev, name, path, waiting, ready) {
    const page = await start(dev);
    await hold(page, path);
    await fromMenu(page, name, name);
    await page.until(`heading_() === ${quoted(name)} && ${waiting}`, 'the placeholder');
    await rest(page);
    even(await follow(page, body, release, ready), 'the body');
    await leftNothing(page, drawn);
    return page;
  }
  // With something owed, so that the card grows as the figures come and the body has a way to travel.
  await withState('swipe', '', (dev) =>
    check('smooth: the Accounts placeholder gives way to the accounts without a jump', async () => {
      const page = await start(dev);
      await hold(page, '/api/accounts');
      await fromMenu(page, 'Accounts', 'Accounts');
      await page.until(`!!top_().querySelector('.bones')`, 'the placeholder');
      await rest(page);
      even(await follow(page, body, release, `!!top_().querySelector('.acc-list')`), 'the body');
      await leftNothing(page, drawn);
      await finished(page);
    }),
  );

  await withState('several-accounts', '', async (dev) => {
    await check('smooth: the Plan placeholder gives way to the plan without a jump', async () => {
      const page = await fromHeld(dev, 'Plan', '/api/plan', `!!top_().querySelector('.bones')`, `!top_().querySelector('.bones')`);
      await finished(page);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    await check('smooth: the page of one asset comes in without a jump', async () => {
      const probe = await start(dev);
      const id = (await asJson(probe, '/api/accounts')).assets[0].id;
      await probe.close();
      const page = await pushHeld(dev, '/api/accounts', 'asset', id);
      even(await follow(page, body, release, `!top_().querySelector('.bones')`), 'the body');
      await leftNothing(page, drawn);
      await finished(page);
    });

    for (const [what, path, name, part] of [
      ['adding an asset', '/api/currencies', 'add-asset', `top_().querySelector('form > button.btn.main')`],
      ['connecting a bank', '/api/banks', 'connect', `top_().querySelector('form > .foot > button.btn.main')`],
    ]) {
      await check(`smooth: the button under the placeholder for ${what} glides to its place`, async () => {
        const page = await pushHeld(dev, path, name);
        // The page may show a first placeholder, with no button yet, while the household is read.
        await page.until(`!!(${part})`, 'the button');
        await rest(page);
        const [most, way] = await step(page, part);
        expect(way > 25, `the button moved only ${Math.round(way)}px, so nothing was tried`);
        expect(most < 20, `the button jumped ${Math.round(most)}px of ${Math.round(way)}px in one frame`);
        await finished(page);
      });
    }

    for (const [what, path, name, root] of [
      ['the payments that repeat', '/api/plan/repeats', 'plan-found', `top_().querySelector('.bones').parentElement`],
      ['a new line of the plan', '/api/plan', 'plan-line', `top_().querySelector('[role=status]').parentElement`],
      ['the key for share prices', '/api/price-key', 'share-prices', `top_().querySelector('.bones').parentElement`],
    ]) {
      await check(`smooth: ${what} fade in over the placeholder`, async () => {
        const page = await pushHeld(dev, path, name);
        expect(await fadesIn(page, root), 'they appeared at once');
        await finished(page);
      });
    }
  });

  await withState('regular', '', async (dev) => {
    await check('smooth: Regular payments come in without a jump, and a redraw after that does not glide', async () => {
      const page = await fromHeld(dev, 'Regular payments', '/api/regular', `!!top_().querySelector('.regular .bones')`, `!!top_().querySelector('.reg-tick')`);
      const moving = await page.run(`new Promise((done) => {
        new MutationObserver((_, watch) => {
          watch.disconnect();
          done(top_().getAnimations({ subtree: true }).filter((a) => a.effect.getComputedTiming().endTime !== Infinity).length);
        }).observe(top_().querySelector('.regular'), { childList: true });
        top_().querySelector('.reg-tick').click();
      })`);
      expect(moving === 0, `${moving} parts were set moving`);
      await finished(page);
    });

    await check('smooth: on a computer the bar of Regular payments glides to its place', async () => {
      const page = await pushHeld(dev, '/api/regular', 'regular', undefined, { width: 1280, height: 800 });
      const [most, way] = await step(page, `top_().querySelector('.reg-wide')`, `top_().querySelector('.reg')`);
      expect(way > 60, `the bar moved only ${Math.round(way)}px, so nothing was tried`);
      expect(most < way / 2, `the bar jumped ${Math.round(most)}px of ${Math.round(way)}px in one frame`);
      await finished(page);
    });
  });

  await withState('rules', '', async (dev) => {
    await check('smooth: the Category rules form comes in without a jump', async () => {
      const page = await fromHeld(dev, 'Category rules', '/api/rules', `!!top_().querySelector('.rl-host .fine')`, `!!top_().querySelector('.rl-form .rl-field')`);
      await finished(page);
    });
  });

  async function limits(dev) {
    const page = await start(dev);
    await hold(page, '/api/limits');
    await fromMenu(page, 'Limits', 'Limits');
    await rest(page);
    return page;
  }
  const rows = '.deck-card, .deck-body > *, .lim-list li, .lim-fold';

  await withState('limits', 'alex', async (dev) => {
    await check('smooth: the Limits card moves its lower edge when the limit it shows is removed', async () => {
      // The one limit left is the one the card shows. Another limit in its place may make a card just as tall,
      // as their sentences wrap alike on some days; no limit at all never does.
      const before = await start(dev);
      const [, ...others] = (await asJson(before, '/api/limits')).rows.sort((a, b) => b.spent / b.limit - a.spent / a.limit);
      for (const { category } of others) await before.run(`fetch('/api/limits/${category}', { method: 'DELETE' }).then((r) => r.status)`);
      await finished(before);
      const page = await limits(dev);
      await page.run(release);
      await page.until(`!!top_().querySelector('.lim-row')`, 'the categories');
      await rest(page);
      await tap(page, '.lim-row', await page.run(`top_().querySelector('.lim-card .deck-head b').textContent`));
      await page.until(`!!top_().querySelector('.lim.open .catdel')`, 'the row to open');
      await rest(page);
      const { edge, edgeWay } = await follow(page, `top_().querySelector('.lim-list')`, `top_().querySelector('.lim.open .catdel').click()`, `!top_().querySelector('.lim.open')`);
      expect(edgeWay > 10, `the card changed by only ${Math.round(edgeWay)}px, so nothing was tried`);
      expect(edge < edgeWay / 2, `the card jumped ${Math.round(edge)}px of ${Math.round(edgeWay)}px in one frame`);
      await finished(page);
    });
  });

  await withState('limits', 'alex', async (dev) => {
    await check('smooth: the Limits list comes in without a jump', async () => {
      const page = await limits(dev);
      even(await follow(page, `top_().querySelector('.lim-list')`, release, `!!top_().querySelector('.lim-row')`), 'the list');
      await leftNothing(page, rows);
      await finished(page);
    });

    // The row pressed scrolls only as far as what opens under it needs, a little at each frame.
    await check('smooth: a row of Limits opens and closes without a jump, and a saved limit glides to its group', async () => {
      const page = await limits(dev);
      await page.run(release);
      await page.until(`!!top_().querySelector('.lim-row')`, 'the categories');
      await rest(page);
      const unset = `top_().querySelector('.lim-row:has(.add)')`;
      const [stepped, shown] = await page.run(`new Promise((done) => {
        const at = () => ${unset}.getBoundingClientRect().top;
        let last = at();
        let most = 0;
        let frames = 0;
        const tick = () => {
          most = Math.max(most, Math.abs(at() - last));
          last = at();
          if (++frames > 30 && !top_().querySelector('.lim-fold.folding')) done([most, top_().querySelector('.lim.open button[type=submit]').getBoundingClientRect().bottom <= innerHeight]);
          else if (frames > 900) done([Infinity, false]);
          else requestAnimationFrame(tick);
        };
        ${unset}.click();
        requestAnimationFrame(tick);
      })`);
      expect(stepped < 20, `the pressed row jumped ${Math.round(stepped)}px in one frame`);
      expect(shown, 'the button that sets the limit is out of view');
      await rest(page);
      const id = await page.run(`top_().querySelector('.lim.open').dataset.key`);
      await page.run(`(() => {
        const input = top_().querySelector('.lim.open input');
        input.value = '50';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      })()`);
      const row = `top_().querySelector('[data-go="limits-row/${id}"]')`;
      const [most, way] = await page.run(`new Promise((done) => {
        const at = () => (${row})?.getBoundingClientRect().top ?? 0;
        let last = at();
        const from = last;
        let most = 0;
        let frames = 0;
        const tick = () => {
          most = Math.max(most, Math.abs(at() - last));
          last = at();
          if (++frames > 30 && !document.getAnimations().some((a) => a.effect.getComputedTiming().endTime !== Infinity && a.playState === 'running') && !top_().querySelector('.lim.open')) done([most, Math.abs(at() - from)]);
          else if (frames > 900) done([Infinity, 0]);
          else requestAnimationFrame(tick);
        };
        top_().querySelector('.lim.open button[type=submit]').click();
        requestAnimationFrame(tick);
      })`);
      expect(way > 25, `the row moved only ${Math.round(way)}px, so nothing was tried`);
      expect(most < way / 2, `the row jumped ${Math.round(most)}px of ${Math.round(way)}px in one frame`);
      await leftNothing(page, rows);
      await finished(page);
    });

    await check('smooth: with reduced motion the Limits list is there at once, and a row opens at once', async () => {
      const page = await limits(dev);
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      // Looked at the moment the rows are put in, before any frame.
      const moving = await page.run(`new Promise((done) => {
        new MutationObserver((_, watch) => {
          if (!top_().querySelector('.lim-row')) return;
          watch.disconnect();
          done(top_().getAnimations({ subtree: true }).filter((a) => a.effect.getComputedTiming().endTime !== Infinity).length);
        }).observe(top_().querySelector('.lim-list'), { childList: true });
        window.release();
      })`);
      expect(moving === 0, `${moving} parts were set moving`);
      await page.run(`top_().querySelector('.lim-row').click()`);
      // at a tenth of the speed, the one millisecond a calm motion takes is over by now
      await page.run(`new Promise((done) => setTimeout(done, 100))`);
      expect((await page.run(running)) === 0, 'opening a row set parts moving');
      await finished(page);
    });
  });

  await withState('goals-usual', '', async (dev) => {
    await check('smooth: the Goals placeholder gives way to the goals by fading', async () => {
      const page = await open(dev.address, phone, false, async (page) => {
        await page.send('Page.addScriptToEvaluateOnNewDocument', { source: `${HELD}; window.hold('/api/goals')` });
      });
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await tap(page, '.menu .goals', 'Goals', 'document');
      await page.until(`!!top_().querySelector('.gl-panel .bones')`, 'the placeholder');
      const faded = await page.run(`new Promise((done) => {
        new MutationObserver((_, watch) => {
          if (top_().querySelector('.gl-panel .bones')) return;
          watch.disconnect();
          done([...top_().querySelector('.gl-panel').children].every((part) =>
            part.getAnimations().some((a) => a.effect.getKeyframes()[0].opacity === '0')));
        }).observe(top_().querySelector('.gl-panel'), { childList: true });
        window.release();
      })`);
      expect(faded, 'the goals appeared at once');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('smooth: the comparison on Trends folds open as its figures arrive', async () => {
      const page = await start(dev);
      await hold(page, '/api/trends');
      await fromMenu(page, 'Trends', 'Trends');
      await page.settled();
      await rest(page);
      const height = `top_().querySelector('.tr-compare').getBoundingClientRect().height`;
      const grown = await page.run(`new Promise((done) => {
        new MutationObserver((_, watch) => {
          if (!top_().querySelector('.tr-compare').childElementCount) return;
          watch.disconnect();
          requestAnimationFrame(() => done(${height}));
        }).observe(top_().querySelector('.tr-compare'), { childList: true });
        window.release();
      })`);
      await rest(page);
      await page.until(`!top_().querySelector('.folding')`, 'the fold to end');
      const full = await page.run(height);
      expect(full > 25 && grown < full / 2, `the comparison stood ${Math.round(grown)}px of ${Math.round(full)}px at once`);
      await finished(page);
    });
  });

  const viewers = `document.querySelectorAll('#sheet .viewer').length`;
  async function receipt(dev) {
    const page = await open(dev.address, phone);
    await page.settled();
    await openNewestPurchaseSheet(page, 'Pantry Lane');
    return page;
  }
  async function see(page) {
    await page.run(`document.querySelector('#sheet .rx-slip[data-receipt]').click()`);
    await page.until(`!!document.querySelector('#sheet .viewer:not([inert])')`, 'the receipt over the window');
    await rest(page);
  }
  // Closes and looks in the same breath: how many viewers there are, whether the panel can be used, and
  // whether a tap in the middle of the window reaches the one leaving.
  const shutAndLook = (page) =>
    page.run(`(() => {
      document.querySelector('#sheet .viewer:not([inert]) button[aria-label=Close]').click();
      return [${viewers}, document.querySelector('#sheet .panel').inert, !!document.elementFromPoint(195, 420)?.closest('.viewer')];
    })()`);
  const goneAll = (page) => page.until(`!${viewers}`, 'the receipt to be gone');

  await withState('receipts', '', async (dev) => {
    await check('smooth: a receipt fades away with the sheet usable at once, and leaves nothing', async () => {
      const page = await receipt(dev);
      await settleSheet(page);
      await see(page);
      const [left, inert, caught] = await shutAndLook(page);
      expect(left === 1, 'the receipt was gone at once');
      expect(!inert && !caught, `while it leaves the panel is inert: ${inert}, the tap is caught: ${caught}`);
      await goneAll(page);

      await see(page);
      await shutAndLook(page);
      await see(page);
      expect((await page.run(viewers)) === 1, 'another opened over the one leaving');
      await pressKey(page, 'Escape');
      await goneAll(page);
      expect(!(await page.run(`document.getElementById('sheet').hidden`)), 'Escape on a receipt shut the sheet');

      await see(page);
      await shutAndLook(page);
      await pressKey(page, 'Escape');
      await page.until(`document.getElementById('sheet').hidden`, 'Escape to shut the sheet while the receipt left');
      expect(!(await page.run(viewers)), 'a viewer stayed with the sheet shut');
      await finished(page);
    });

    await check('smooth: with reduced motion a receipt is gone at once', async () => {
      const page = await receipt(dev);
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      await settleSheet(page);
      await see(page);
      expect((await shutAndLook(page))[0] === 0, 'the receipt stayed');
      await finished(page);
    });
  });

  await withState('usual', 'alex', async (dev) => {
    await check('smooth: going back to this week from a scrolled week moves the list sideways only', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await pressKey(page, 'ArrowLeft');
      await page.settled();
      await page.run(`(() => {
        let at = document.querySelector('.pager');
        while (!/auto|scroll/.test(getComputedStyle(at).overflowY)) at = at.parentElement;
        at.scrollTop = 700;
      })()`);
      await pause(400);
      await page.run(`(() => {
        const pager = document.querySelector('.pager');
        const seen = (window.seen_ = []);
        const look = () => {
          seen.push([pager.lastElementChild.getBoundingClientRect().top, pager.childElementCount]);
          requestAnimationFrame(look);
        };
        document.querySelector('.now').click();
        look();
      })()`);
      await page.until(`window.seen_.at(-1)[1] === 1`, 'the slide to end');
      await pause(400);
      const seen = await page.run(`window.seen_`);
      const tops = seen.map(([top]) => top);
      const strayed = Math.max(...tops) - Math.min(...tops);
      expect(strayed < 2, `the list moved ${strayed}px up or down`);
      await finished(page);
    });
  });
}
