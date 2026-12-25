'use strict';
// What the piggy does about money on the home screen: a coin for each new purchase and refund, a party for the
// top-up, and a trot along the bar while the bank is asked.
{
  const { $, $$, calm, move, POP } = kit;
  const { app, cap, pager } = budget;
  const { pet, play, coins } = budget.piggy;

  // Half its width: the near end of the bar it trots to.
  const HALF = 21;
  // A row each, and no more: beyond that it would be a shower.
  const MOST = 5;
  // The longest a new row stays unseen, whatever becomes of its coin: the last of five is due well within it.
  const HELD = 3500;

  let purchases = [];
  let refunds = [];
  let topUp = false;
  // Asking the bank: null, 'asked', 'out' once it has set off, then 'found' or 'failed'.
  let walk = null;
  let last = null; // the act that closes the scene it was given
  let back = false; // whether that scene is the trot back
  const held = new Map(); // by key, the rows that wait unseen for their coins
  let watching = 0;

  // Scrolled a little, the list covers the bar before the piggy has moved up to the small header.
  const behindList = () =>
    budget.piggy.at === 'bar' &&
    !budget.wide() &&
    $('.pet', budget.home)?.getBoundingClientRect().top - 30 > $('.paper', budget.home).getBoundingClientRect().top;
  const atHome = () =>
    ['bar', 'cap'].includes(budget.piggy.at) && budget.sheet.hidden && !budget.stack.length && !behindList();
  const waiting = () => purchases.length > 0 || refunds.length > 0 || topUp;
  // Its closing act is gone from the queue once something else has taken the piggy over.
  const running = () => !!last && (pet.act === last || pet.queue.includes(last));

  // Drawn unseen and no more: the row is still there to be read and tapped, and the animation ends by itself.
  function hide(key, until) {
    const row = $$('.buy', pager).find((el) => el.dataset.k === key);
    if (!row) return held.delete(key);
    const time = until - performance.now();
    const animation = row.closest('li').animate([{ opacity: 0 }, { opacity: 0 }], { duration: Math.max(0, time) });
    animation.onfinish = () => held.delete(key);
    held.set(key, { until, animation });
  }

  function show(key) {
    held.get(key)?.animation.cancel();
    held.delete(key);
  }
  const showAll = () => [...held.keys()].forEach(show);

  // Its coin has landed.
  function reveal(key) {
    if (!held.has(key)) return;
    const row = held.get(key).animation.effect.target;
    show(key);
    move(row, [{ opacity: 0, transform: 'scale(.95)' }, { opacity: 1, transform: 'none' }], { duration: 380, easing: POP });
  }

  // While rows are held, anything that keeps their coins from coming shows them.
  function watch() {
    watching = 0;
    if (!held.size) return;
    if (calm() || !atHome() || (last && !running())) showAll();
    else watching = requestAnimationFrame(watch);
  }

  // A list drawn afresh has new rows, which are held for what is left of their time.
  new MutationObserver(() => {
    for (const [key, { until, animation }] of held) {
      if (animation.effect.target.isConnected && pager.contains(animation.effect.target)) continue;
      animation.cancel();
      hide(key, until);
    }
  }).observe(pager, { childList: true });
  // Someone who does anything is not kept from a row.
  for (const type of ['pointerdown', 'keydown', 'scroll', 'visibilitychange']) {
    addEventListener(type, showAll, { capture: true, passive: true });
  }

  // Holds back the rows whose coins are on their way, unless a scene under way would keep them waiting; first is
  // the place of the first in the queue.
  function hold(keys, first) {
    if (!atHome() || budget.piggy.entering || (running() && !back)) return;
    keys.slice(0, Math.max(0, MOST - first)).forEach((key) => hide(key, performance.now() + HELD));
    watching ||= requestAnimationFrame(watch);
  }

  function drop() {
    showAll();
    purchases = [];
    refunds = [];
    topUp = false;
    walk = null;
  }

  // A purchase's row, if it is still in the list and clear of the header and the foot of the screen.
  function rowOf(key) {
    const row = $$('.buy', pager).find((el) => el.dataset.k === key);
    if (!row) return null;
    const { top, bottom, height } = row.getBoundingClientRect();
    // Where it comes to rest once the page, pulled down for fresh figures, is let go.
    const y = budget.pulled();
    const clear =
      height > 0 && top - y >= cap.getBoundingClientRect().bottom && bottom - y <= app.getBoundingClientRect().bottom;
    return clear ? row : null;
  }

  const gulp = () => atHome() && pet.gulp();
  const toEnd = () => pet.do(() => atHome() && pet.next(...pet.go(budget.piggy.x)));

  function spending(keys) {
    const spit = (key) => {
      const row = atHome() && rowOf(key);
      if (row) coins.spit(row).then(() => reveal(key));
      else show(key);
    };
    const each = keys.flatMap((key, i) => [
      // With its row out of sight there is no coin, so no hiccup either.
      pet.do(() => (atHome() && rowOf(key) ? pet.next(...pet.hiccup(), pet.do(() => spit(key))) : show(key))),
      pet.wait(i < keys.length - 1 ? 0.25 : 0.62),
    ]);
    return [...each, pet.wait(0.25, 'open', [0, 0]), toEnd()];
  }

  function refunded(keys) {
    const each = keys.flatMap((key) => [
      pet.do(() => {
        const row = atHome() && rowOf(key);
        if (row) coins.toss($('.sum', row) || row, 'slot', { up: 46, stare: true }).then(gulp);
      }),
      pet.wait(0.135),
    ]);
    const pleased = [pet.wait(0.62), pet.do(() => (pet.face = 'happy')), ...pet.wiggle(0.6), pet.wait(0.2)];
    return [pet.wait(0.35, 'wow', [0, 4]), ...each, ...pleased, toEnd()];
  }

  // Where the i-th of five coins leaves the balance.
  function balance(i) {
    const outer = app.getBoundingClientRect();
    const big = $('.big', cap).getBoundingClientRect();
    return [big.left - outer.left + big.width / 2 - 60 + i * 28, big.top - outer.top + big.height * 0.6];
  }

  // Away at the far end of the bar, it eats where it stands and walks back after.
  function toppedUp(away) {
    const feed = Array.from({ length: 5 }, (_, i) => [
      pet.do(() => atHome() && coins.toss(balance(i), 'slot', { up: 60, stare: i === 0 }).then(gulp)),
      pet.wait(0.135),
    ]).flat();
    // The small header has no room above it to turn over in.
    const party =
      budget.piggy.at === 'bar'
        ? [
            pet.do(() => setTimeout(() => atHome() && pet.confetti(), 330)),
            ...pet.flip(),
            pet.do(() => (pet.face = 'happy')),
            ...pet.cheer(2, 13),
            ...pet.wiggle(),
          ]
        : [pet.do(() => (pet.face = 'happy')), ...pet.wiggle()];
    const star = pet.do(() => (pet.face = 'star'));
    const meal = [star, ...feed, pet.wait(0.5)];
    return [pet.wait(0.15, 'wow'), ...(away ? [...meal, toEnd()] : [toEnd(), ...meal]), ...party, pet.wait(0.2)];
  }

  function trotOut() {
    walk = 'out';
    // Until the answer is here it goes on sniffing about.
    const again = pet.do(() => pet.next(pet.wait(0.7, null, [-3, -1]), ...pet.sniff(-1), again));
    return [...pet.go(HALF), pet.wait(0.28, null, [-3, -1]), ...pet.sniff(-1), again];
  }

  function trotBack() {
    const found = walk === 'found';
    walk = null;
    // News that came on the way is told instead of the little cheer.
    const cheer = pet.do(() => {
      if (found && !waiting()) pet.next(pet.do(() => (pet.face = 'happy')), ...pet.cheer(1, 11), pet.wait(0.4));
    });
    return [toEnd(), cheer];
  }

  function news(away) {
    const bought = purchases.splice(0).slice(0, MOST);
    const returned = refunds.splice(0).slice(0, MOST);
    const party = topUp;
    topUp = false;
    return [
      ...(bought.length ? spending(bought) : []),
      ...(returned.length ? refunded(returned) : []),
      ...(party ? toppedUp(away) : []),
    ];
  }

  // Made only once the piggy is free to play it, so it holds whatever has come by then.
  function scene() {
    if (!atHome()) {
      drop();
      return [];
    }
    Object.assign(pet, { mood: 'fine', night: false, face: null, lookAt: [0, 0] });
    const away = (back && running()) || walk === 'found' || walk === 'failed';
    // With news to tell, that comes instead of the trot back.
    back = !waiting() && (walk === 'found' || walk === 'failed');
    let acts;
    if (walk === 'asked' && budget.piggy.at === 'bar') acts = trotOut();
    else if (back) acts = trotBack();
    else {
      walk = null;
      acts = news(away);
    }
    last = pet.do(() => {
      last = null;
      if (walk === 'asked' || waiting()) play(scene);
    });
    return [...acts, last];
  }
  scene.dropped = drop;

  // The app's own work goes on whatever goes wrong here, and no row stays unseen.
  const safely =
    (work) =>
    (...args) => {
      try {
        work(...args);
      } catch (error) {
        showAll();
        console.error(error);
      }
    };

  Object.assign(budget.piggy, {
    // New rows, by their keys in the list.
    news: safely((fresh) => {
      if (calm()) return;
      // Something else took over the scene under way: what it had yet to tell has been seen since.
      if (last && !running()) {
        last = null;
        drop();
      }
      hold(fresh.purchases, purchases.length);
      purchases.push(...fresh.purchases);
      refunds.push(...fresh.refunds);
      topUp ||= fresh.topUp;
      // A scene under way takes them up as it ends; the trot back gives way to them at once.
      if (waiting() && (!running() || back)) play(scene);
    }),
    // The bank is being asked, and then has answered.
    check: safely((asking, found) => {
      if (calm()) return;
      if (asking) {
        walk = 'asked';
        if (!running()) play(scene);
      } else if (walk === 'out' && running()) {
        // Played even where it cannot be seen, which is what stops the sniffing.
        walk = found ? 'found' : 'failed';
        play(scene);
      } else walk = null;
    }),
  });
}
