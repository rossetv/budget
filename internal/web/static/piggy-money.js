'use strict';
// What the piggy does about money on the home screen: a coin for each new purchase and refund, a party for the
// top-up, and a trot along the bar while the bank is asked.
{
  const { $, $$, calm } = kit;
  const { app, cap, pager } = budget;
  const { pet, play, coins } = budget.piggy;

  // Half its width: the near end of the bar it trots to.
  const HALF = 21;
  // A row each, and no more: beyond that it would be a shower.
  const MOST = 5;

  let purchases = [];
  let refunds = [];
  let topUp = false;
  // Asking the bank: null, 'asked', 'out' once it has set off, then 'found' or 'failed'.
  let walk = null;
  let last = null; // the act that closes the scene it was given

  // Scrolled a little, the list covers the bar before the piggy has moved up to the small header.
  const behindList = () =>
    budget.piggy.at === 'bar' &&
    !budget.wide() &&
    $('.pet', budget.home).getBoundingClientRect().top - 30 > $('.paper', budget.home).getBoundingClientRect().top;
  const atHome = () =>
    ['bar', 'cap'].includes(budget.piggy.at) && budget.sheet.hidden && !budget.stack.length && !behindList();
  const waiting = () => purchases.length > 0 || refunds.length > 0 || topUp;
  // Its closing act is gone from the queue once something else has taken the piggy over.
  const running = () => !!last && (pet.act === last || pet.queue.includes(last));

  function drop() {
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
        if (row) coins.spit(row);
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
    let acts;
    if (walk === 'asked' && budget.piggy.at === 'bar') acts = trotOut();
    else if (walk === 'found' || walk === 'failed') acts = trotBack();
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

  // The app's own work goes on whatever goes wrong here.
  const safely =
    (work) =>
    (...args) => {
      try {
        work(...args);
      } catch (error) {
        console.error(error);
      }
    };

  Object.assign(budget.piggy, {
    // New rows, by their keys in the list.
    news: safely((fresh) => {
      if (calm()) return;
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
