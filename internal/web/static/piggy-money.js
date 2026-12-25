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
  // The longest a new row stays unseen, whatever becomes of its coin: the first of them, and those in line behind it.
  const HELD = 3000;
  const IN_LINE = 4500;
  // Seconds from one coin to the next, and from a hiccup to its landing.
  const APART = 0.36;
  const FLIGHT = 1;
  // Milliseconds a row waits past the time its coin is due, for a coin that is late.
  const SPARE = 500;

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

  // How long until a scene asked for now would start, in seconds.
  function ahead() {
    if (budget.piggy.entering) return Infinity;
    if (!running()) return 0;
    // The trot back takes as long as it has to go, and no longer than a long walk does.
    return back ? Math.min(1.7, Math.abs(budget.piggy.x - pet.x) / 165) : Infinity;
  }

  // Holds back the rows whose coins will be there in time; first is the place of the first in the queue.
  function hold(keys, first) {
    if (!atHome()) return;
    const wait = ahead();
    keys.forEach((key, i) => {
      const place = first + i;
      const due = (wait + place * APART + FLIGHT) * 1000;
      const longest = place ? Math.min(IN_LINE, Math.max(HELD, due + SPARE)) : HELD;
      if (place < MOST && due < longest && rowOf(key)) hide(key, performance.now() + longest);
    });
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
    const clear = height > 0 && top >= cap.getBoundingClientRect().bottom && bottom <= app.getBoundingClientRect().bottom;
    return clear ? row : null;
  }

  const gulp = () => atHome() && pet.gulp();
  const toEnd = () => pet.do(() => atHome() && pet.next(...pet.go(budget.piggy.x)));

  function spending(keys) {
    const each = keys.flatMap((key, i) => [
      ...pet.hiccup(),
      pet.do(() => {
        const row = atHome() && rowOf(key);
        if (row) coins.spit(row).then(() => reveal(key));
        else show(key);
      }),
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

  function toppedUp() {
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
    return [pet.wait(0.15, 'wow'), toEnd(), pet.do(() => (pet.face = 'star')), ...feed, pet.wait(0.5), ...party, pet.wait(0.2)];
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
    // With news to tell, that comes instead of the little cheer.
    const cheer = pet.do(() => {
      if (found && !waiting()) pet.next(pet.do(() => (pet.face = 'happy')), ...pet.cheer(1, 11), pet.wait(0.4));
    });
    return [toEnd(), cheer];
  }

  function news() {
    const bought = purchases.splice(0).slice(0, MOST);
    const returned = refunds.splice(0).slice(0, MOST);
    const party = topUp;
    topUp = false;
    return [
      ...(bought.length ? spending(bought) : []),
      ...(returned.length ? refunded(returned) : []),
      ...(party ? toppedUp() : []),
    ];
  }

  // Made only once the piggy is free to play it, so it holds whatever has come by then.
  function scene() {
    if (!atHome()) {
      drop();
      return [];
    }
    Object.assign(pet, { mood: 'fine', night: false, face: null, lookAt: [0, 0] });
    back = walk === 'found' || walk === 'failed';
    let acts;
    if (walk === 'asked' && budget.piggy.at === 'bar') acts = trotOut();
    else if (back) acts = trotBack();
    else {
      // No bar to trot along.
      if (walk === 'asked') walk = null;
      acts = news();
    }
    last = pet.do(() => {
      last = null;
      if (walk === 'asked' || waiting()) play(scene);
    });
    return [...acts, last];
  }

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
      hold(fresh.purchases, purchases.length);
      // With no place, no scene will come for them, and they will have been seen before the next one.
      if (budget.piggy.x === undefined) return drop();
      purchases.push(...fresh.purchases);
      refunds.push(...fresh.refunds);
      topUp ||= fresh.topUp;
      // A scene under way takes them up as it ends.
      if (waiting() && !running()) play(scene);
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
