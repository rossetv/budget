'use strict';
// Money on the home screen as the piggy shows it: the rows that wait for their coins, the coins, and the acts for a
// purchase, a refund, the top-up and the walk while the bank is asked. None of it starts by itself.
{
  const { $, $$, calm, move, POP } = kit;
  const { app, cap, pager, keyOf } = budget;
  const { pet, coins } = budget.piggy;

  // Half its width: the near end of the bar it trots to.
  const HALF = 21;
  // A row each, and no more: beyond that it would be a shower.
  const MOST = 5;
  // The longest a new row stays unseen, whatever becomes of its coin: the last of five is due well within it.
  const HELD = 3500;

  let purchases = [];
  let refunds = [];
  let topUp = false;
  const held = new Map(); // by key, the rows that wait unseen for their coins
  let watching = 0;
  let cut = () => false; // whether the scene that was to bring them has been taken over

  // Scrolled a little, the list covers the bar before the piggy has moved up to the small header.
  const behindList = () =>
    budget.piggy.at === 'bar' &&
    !budget.wide() &&
    $('.pet', budget.home)?.getBoundingClientRect().top - 30 > $('.paper', budget.home).getBoundingClientRect().top;
  const atHome = () =>
    ['bar', 'cap'].includes(budget.piggy.at) && !budget.deck?.away && budget.sheet.hidden && !budget.stack.length && !behindList();
  const waiting = () => purchases.length > 0 || refunds.length > 0 || topUp;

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
    if (calm() || !atHome() || cut()) showAll();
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

  // Holds back the rows whose coins are on their way; first is the place of the first in the queue.
  function hold(keys, first) {
    if (!atHome() || budget.piggy.entering) return;
    keys.slice(0, Math.max(0, MOST - first)).forEach((key) => hide(key, performance.now() + HELD));
    watching ||= requestAnimationFrame(watch);
  }

  // Takes up news. busy says that a scene under way would keep the coins waiting.
  function take(fresh, busy, takenOver) {
    cut = takenOver;
    if (!busy) hold(fresh.purchases.map(keyOf), purchases.length);
    purchases.push(...fresh.purchases);
    refunds.push(...fresh.refunds);
    topUp ||= fresh.topUp;
  }

  function drop() {
    showAll();
    purchases = [];
    refunds = [];
    topUp = false;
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

  // huge: the id of the one that has a huge coin, if any.
  function spending(bought, huge) {
    const spit = (key, big) => {
      const row = atHome() && rowOf(key);
      if (!row) return show(key);
      const landing = coins.spit(row);
      const coin = big && $$('.petcoin', app).at(-1);
      // The drawing in it: the coin itself is on its way, which would grow with it.
      if (coin) coin.firstChild.style.scale = '2.3';
      landing.then(() => {
        reveal(key);
        if (!coin) return;
        row.animate([{ transform: 'none' }, { transform: 'translateY(5px)' }, { transform: 'none' }], { duration: 260, easing: 'ease-out' });
        pet.S.v = 2;
      });
    };
    const cough = (key, big) => {
      // With its row out of sight there is no coin, so no hiccup either.
      if (!atHome() || !rowOf(key)) return show(key);
      // Told only while the acts are made, so that nothing cut short leaves it set.
      pet.huge = big;
      const acts = pet.hiccup();
      pet.huge = false;
      pet.next(...acts, pet.do(() => spit(key, big)));
    };
    const each = bought.flatMap((p, i) => [pet.do(() => cough(keyOf(p), p.id === huge)), pet.wait(i < bought.length - 1 ? 0.25 : 0.62)]);
    return [...each, pet.wait(0.25, 'open', [0, 0]), toEnd()];
  }

  function refunded(returned) {
    const each = returned.flatMap((p) => [
      pet.do(() => {
        const row = atHome() && rowOf(keyOf(p));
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

  // New money for what is only bones: six coins from the balance blow it up again.
  function revives() {
    const from = (i) => {
      const outer = app.getBoundingClientRect();
      const big = $('.big', cap).getBoundingClientRect();
      return [big.left - outer.left + 26 + i * 24, big.top - outer.top + big.height * 0.7];
    };
    const feed = (i, landed) => coins.toss(from(i), 'slot', { up: 44, stare: true }).then(landed);
    return [...pet.revive(6, feed), pet.do(() => pet.next(...pet.go(budget.piggy.x), pet.wait(0.5, 'happy')))];
  }

  // What it does while the bank is asked, and once it has answered.
  function walks(out, found) {
    if (out) {
      // Until the answer is here it goes on sniffing about.
      const again = pet.do(() => pet.next(pet.wait(0.7, null, [-3, -1]), ...pet.sniff(-1), again));
      return [...pet.go(HALF), pet.wait(0.28, null, [-3, -1]), ...pet.sniff(-1), again];
    }
    // News that came on the way is told instead of the little cheer.
    const cheer = pet.do(() => {
      if (found && !waiting()) pet.next(pet.do(() => (pet.face = 'happy')), ...pet.cheer(1, 11), pet.wait(0.4));
    });
    return [toEnd(), cheer];
  }

  // The acts for all the news there is. between comes before the top-up; without party the top-up gets none; huge is
  // the id of a purchase that is huge.
  function acts(away, { between = [], party = true, huge } = {}) {
    const bought = purchases.splice(0).slice(0, MOST);
    const returned = refunds.splice(0).slice(0, MOST);
    const fed = topUp && party;
    topUp = false;
    // Nobody is kept waiting for a row, whatever the piggy's size.
    const hurries = (quick) => (bought.length || returned.length ? [pet.do(() => (pet.hurry = quick))] : []);
    return [
      ...hurries(true),
      ...(bought.length ? spending(bought, huge) : []),
      ...(returned.length ? refunded(returned) : []),
      ...hurries(false),
      ...between,
      ...(fed ? toppedUp(away) : []),
    ];
  }

  budget.piggy.money = { take, waiting, acts, revives, walks, drop, showAll, atHome };
}
