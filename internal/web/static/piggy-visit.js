'use strict';
// Decides what the piggy does about money on a visit, and in what order. It alone composes a scene about money and
// calls play() for it; piggy-money.js hands out the acts for coins.
//
// The new figures are compared with what this device remembers. What is due is played once the piggy can be seen,
// and is remembered as played only when it begins, so that what never began is still owed at the next opening.
{
  const { calm } = kit;
  const { view } = budget;
  const { pet, play, money, hands, line } = budget.piggy;

  const KEPT = 'piggy-visit';
  const VERSION = 1;
  const MINUTE = 60e3;
  const FORGOTTEN = 35 * 24 * 60 * MINUTE;
  const AGAIN_AFTER = 120 * MINUTE;
  const AWAY = 30 * MINUTE;
  // The sizes piggy-change.js goes by: a change is seen only when the nearest of them changes.
  const SIZES = [-1, -0.5, 0, 0.6, 1];
  const BEAUTY = 7;
  const PILES = { fork: 'eating', bag: 'shopping', play: 'entertainment', plane: 'travel', bus: 'transport', car: 'transport', cup: 'coffee', paw: 'pets' };
  // The most important first.
  const RANK = { huge: 3, over: 4, torn: 5, near: 6, fourth: 7, quiet: 8, bill: 9 };
  const BIG = new Set([...Object.keys(RANK), 'usedUp', 'newLife', 'trophy']);

  let rec = load();
  let todo = false; // whether something may still be due
  let nod = false; // for ordinary new purchases; unlike the rest it does not wait
  let onStage = false; // whether the scene under way holds any of it
  let walk = null; // asking the bank: null, 'asked', 'out' once it has set off, then 'found' or 'failed'
  let last = null; // the act that closes the scene it was given
  let mine = false; // whether that scene has nothing of the money's own in it
  let back = false; // whether that scene is the trot back
  let held = false; // whether this file holds flesh or bone
  let sized = false; // whether it holds the size
  let bigAt = 0; // when the last big reaction of this visit began
  let hiddenAt = 0;
  let laid = ''; // the pile that has been shown on this page
  let timer = 0;

  function load() {
    try {
      return JSON.parse(localStorage.getItem(KEPT));
    } catch {
      return null;
    }
  }
  function save() {
    try {
      localStorage.setItem(KEPT, JSON.stringify(rec));
    } catch {
      // Nothing is remembered where the browser keeps nothing; the scenes play all the same.
    }
  }

  const bigUsed = () => bigAt > 0 && Date.now() - bigAt < AGAIN_AFTER;
  const stageOf = (size) => SIZES.reduce((best, at) => (Math.abs(at - size) < Math.abs(best - size) ? at : best));
  // Its own closing act is gone from the queue once something else has taken the piggy over.
  const running = () => !!last && (pet.act === last || pet.queue.includes(last));
  const today = () => new Date().toLocaleDateString('en-CA');

  // ---- what the figures say

  const late = (period) => !!period.now.expected;
  const broke = (period) => period.budget > 0 && period.now.budgetLeft <= 0;
  // Whether it has to turn into a skeleton or back.
  const fleshDue = (period) => !late(period) && rec.bones !== broke(period) && (broke(period) || period.budget > 0);
  const rowsOf = (period) => period.days.flatMap((d) => d.purchases);
  const spends = (p) => p.as === 'spending' && !p.excluded;
  const lineOf = (coach, category) => coach.lines.find((l) => l.category === category);
  const nameOf = (category) => view.page.categories.find((c) => c.id === category)?.name;
  const marksOf = (coach) => new Map(coach.marks.map((m) => [m.id, m.kind]));
  const ranked = { over: 2, caution: 1 };

  const trophyDue = (page) => {
    const { period, coach } = page;
    const days = kit.daysBetween(period.first, page.today);
    return (
      rec.trophy !== period.first && days >= 0 && days < 3 && coach?.before?.leftOver > 0 &&
      period.every !== 'day' && coach.before.every !== 'day'
    );
  };

  // Half or more of what was left before it: the share, else 0.
  function share(period, rows, p) {
    const after = rows.slice(0, rows.indexOf(p)).filter((r) => !r.excluded && (r.as === 'spending' || r.as === 'refund'));
    const left = period.budget - period.spent + p.amount + after.reduce((sum, r) => sum + r.amount, 0);
    return period.budget > 0 && left > 0 && p.amount * 2 >= left ? p.amount / left : 0;
  }

  // The pile that should lie there, or none.
  function pileOf(page) {
    for (const l of page.coach.lines) {
      if (!(l.step > 0 && l.spent)) continue;
      const what = l.category === BEAUTY ? l.set && 'beauty' : PILES[page.categories.find((c) => c.id === l.category)?.icon];
      if (what) return { what, step: l.step, week: page.coach.week };
    }
    return null;
  }

  function words(kind, page, of = {}) {
    const { period, today: day, currency } = page;
    if (kind === 'usedUp') {
      const far = kit.daysBetween(day, period.next) > 6;
      return `Down to the bones until ${far ? kit.day(period.next, { day: 'numeric', month: 'long' }) : kit.weekday(period.next)}.`;
    }
    if (kind === 'trophy') {
      const unit = 10 ** currency.decimals;
      const whole = Math.floor(page.coach.before.leftOver / unit);
      const won = page.coach.before.every === 'month' ? 'Month won' : 'Week won';
      return `${won}, with ${whole ? kit.cash(whole * unit, currency, true) : 'a little'} to spare.`;
    }
    if (kind === 'huge') return `${of.share >= 0.65 ? 'Most' : 'Half'} of what was left, in one bite.`;
    if (kind === 'over') return `${nameOf(of.category)} has eaten its limit.`;
    return undefined;
  }

  const same = (a, b) => !!a && a.kind === b.kind && a.id === b.id && a.category === b.category && a.since === b.since;

  // What waits, if the newest figures still say it, with what they say of it now. Figures that come without a coach
  // say nothing either way.
  function still(owed, page) {
    const { period, coach } = page;
    if (!owed || !coach) return owed;
    const rows = rowsOf(period);
    const p = rows.find((r) => r.id === owed.id) || rows.find((r) => r.name === owed.name && r.amount === owed.amount);
    // Set to Ignore, its purchase is not spoken of.
    if (owed.id && (!p || p.excluded)) return null;
    if (owed.kind === 'quiet') return coach.quiet > 0 && coach.since === owed.since ? owed : null;
    if (owed.kind === 'over' || owed.kind === 'near' || owed.kind === 'torn') {
      const l = lineOf(coach, owed.category);
      const same = l && l.first === owed.first;
      const state = owed.kind === 'over' ? l?.state === 'over' : owed.kind === 'near' ? l?.state === 'caution' : l?.state !== 'over';
      return same && state ? owed : null;
    }
    if (owed.kind !== 'huge') return owed;
    const of = share(period, rows, p);
    return of && !['bill', 'spared'].includes(marksOf(coach).get(p.id)) ? { ...owed, share: of } : null;
  }

  // ---- new figures: what is noted, and what is due

  const ids = ({ id, name, amount, date, pending, as, topUp }) => ({ id, name, amount, date, pending, as, topUp });

  function noteCats(coach) {
    for (const l of coach.lines) {
      if (l.set) rec.cats[l.category] = { first: l.first, said: ranked[l.state] || 0 };
    }
  }

  function firstTime(page) {
    const { period, coach } = page;
    rec = {
      version: VERSION, me: page.me, currency: page.currency.code, every: period.every,
      bones: !late(period) && broke(period), trophy: period.first, cats: {}, cards: {}, quiet: {}, pile: null,
      weather: '', owed: null,
    };
    if (!coach) return;
    noteCats(coach);
    rec.quiet = { since: coach.since, at: coach.quiet >= 7 ? 7 : coach.quiet >= 3 ? 3 : 0 };
    rec.pile = pileOf(page);
  }

  // What the rows that are new, and the figures with them, have brought.
  function events(page, added) {
    const { period, coach } = page;
    const out = [];
    const rows = rowsOf(period);
    const marks = marksOf(coach);
    const bought = added.filter(spends);
    const told = (p) => !['bill', 'spared'].includes(marks.get(p.id));
    const purchase = (kind, p, more) => ({ kind, id: p.id, name: p.name, amount: p.amount, ...more });

    const huge = bought.filter(told).map((p) => [p, share(period, rows, p)]).filter(([, of]) => of).sort((a, b) => b[1] - a[1])[0];
    if (huge) out.push(purchase('huge', huge[0], { share: huge[1] }));

    for (const l of coach.lines) {
      if (!l.set || l.category === BEAUTY) continue;
      let cat = rec.cats[l.category];
      if (cat?.first !== l.first) cat = rec.cats[l.category] = { first: l.first, said: 0 };
      const rank = ranked[l.state] || 0;
      if (rank <= cat.said) continue;
      cat.said = rank;
      const brought = bought.find((p) => p.categoryId === l.category && told(p));
      if (brought) {
        out.push(purchase(rank === 2 ? 'over' : 'near', brought, { category: l.category, first: l.first, merchant: brought.merchant }));
      }
    }

    for (const [id, card] of Object.entries(rec.cards)) {
      const category = Number(id);
      const l = lineOf(coach, category);
      if (l?.first === card.first) {
        if (l.state === 'over') continue;
        const given = added.some((p) => p.as === 'refund' && !p.excluded && p.categoryId === category && p.merchant === card.merchant);
        if (given) out.push({ kind: 'torn', category, first: l.first });
        // Without a card to tear it may still be shown another one.
        rec.cats[id] = { first: l.first, said: ranked[l.state] || 0 };
      }
      delete rec.cards[id];
    }

    const fourth = bought.find((p) => marks.get(p.id) === 'fourth');
    if (fourth) out.push(purchase('fourth', fourth));
    const bill = bought.find((p) => marks.get(p.id) === 'bill');
    if (bill) out.push(purchase('bill', bill));

    const at = coach.quiet >= 7 ? 7 : coach.quiet >= 3 ? 3 : 0;
    if (at && (rec.quiet.since !== coach.since || rec.quiet.at < at)) {
      out.push({ kind: 'quiet', since: coach.since });
      rec.quiet = { since: coach.since, at };
    }
    return out;
  }

  function figures(before, page) {
    if (!page) return;
    // Another person's record, or an old one, goes at once, whether or not there are figures to start another.
    if (rec && (rec.me !== page.me || !(Date.now() - rec.at < FORGOTTEN))) {
      rec = null;
      localStorage.removeItem(KEPT);
    }
    const period = page.period;
    if (!period?.now) return;
    // What lies on the digits goes before they roll.
    if (before && budget.sky?.has) budget.sky.rolls();
    const forgotten = rec?.version !== VERSION || rec.currency !== page.currency.code || rec.every !== period.every;
    let added = [];
    let found = [];
    if (forgotten) firstTime(page);
    else {
      // At an opening there is no answer before this one: what was kept stands in for it.
      const old = before?.period || { days: [{ purchases: rec.purchases }] };
      // With the period's start moved back, what is from before the old one is not new.
      const since = before?.period?.first || rec.first;
      added = budget.arrived(old, period).filter((p) => !since || p.date >= since);
      if (page.coach) found = events(page, added);
    }
    rec.at = Date.now();
    rec.first = period.first;
    rec.purchases = rowsOf(period).map(ids);
    if (!late(period) && !(period.budget > 0)) rec.bones = false;

    // One big reaction a visit; the skeleton and new life always play, as the look changes with them.
    const flesh = fleshDue(period);
    const trophy = trophyDue(page);
    let owed = null;
    if ((flesh && broke(period)) || (bigUsed() && !flesh)) {
      if (trophy) rec.trophy = period.first;
    } else if (!flesh && !trophy) {
      owed = [still(rec.owed, page), ...found].filter(Boolean).sort((a, b) => RANK[a.kind] - RANK[b.kind])[0] || null;
    }
    rec.owed = owed;
    const marks = page.coach && marksOf(page.coach);
    nod = !forgotten && !flesh && !trophy && !owed && !found.length &&
      added.some((p) => spends(p) && !['bill', 'spared'].includes(marks?.get(p.id)));
    save();
    todo = true;
    look();
    schedule(0);
  }

  // ---- the look, held as it was until the scene that changes it has begun

  function look() {
    const period = view.page?.period;
    if (!rec || !period?.now || onStage) return;
    const waits = late(period);
    const was = String([pet.keeps, pet.flesh, pet.asked]);
    const flesh = !calm() && fleshDue(period);
    if ((waits && rec.bones) || flesh) {
      held = true;
      pet.keeps = true;
      pet.flesh = rec.bones ? 0 : 1;
      // Turning back into a pig, the meat comes with the coins.
      pet.reviving = flesh && rec.bones;
      if (pet.reviving) pet.sent = 0;
      if (rec.bones) pet.wear('bare');
    } else if (held) {
      held = false;
      pet.keeps = pet.reviving = false;
    }
    // While money is late it stays the size it was, also where nothing may move.
    if (rec.size !== undefined && (waits || (!calm() && (flesh || sizeDue())))) {
      sized = true;
      // Off the bar there is little room beside it.
      pet.asked = ['bar', undefined].includes(hands.under) ? rec.size : Math.min(rec.size, 0.35);
    } else if (sized) {
      sized = false;
      pet.asked = undefined;
    }
    // Looked at again and again while a scene waits: drawn anew only for a change.
    if (String([pet.keeps, pet.flesh, pet.asked]) !== was) pet.wake();
  }

  // Whether the figures have taken it to another size than the one it was last seen at. Before it has come in
  // there is no telling.
  function sizeDue() {
    if (budget.piggy.x === undefined) return true;
    // Asking where it is brings its size up to the figures.
    void budget.piggy.at;
    return stageOf(pet.fed_) !== stageOf(rec.size);
  }

  // ---- what there is to do now

  // Whether a big scene would be seen: on the bar, with nothing over it and no hand on it.
  const seen = () =>
    money.atHome() && budget.piggy.at === 'bar' && !document.hidden && !view.ago && !budget.piggy.entering &&
    !hands.free && !('held' in hands.holder.dataset) && !budget.piggy.carrying && !pet.onBalance();

  // What is due, in the order it plays. An item's begin() remembers it as played.
  function compose() {
    const page = view.page;
    const period = page?.period;
    if (!rec || !period?.now) return [];
    const { coach } = page;
    // holds() says whether the figures there are when its turn comes still call for it.
    const item = (name, holds, begin, more) => ({
      name,
      holds,
      ...more,
      begin() {
        if (BIG.has(name)) bigAt = Date.now();
        begin?.();
        save();
      },
    });
    const first = [];
    const then = [];

    if (trophyDue(page)) {
      first.push(item('trophy', () => trophyDue(view.page), () => (rec.trophy = period.first), { words: words('trophy', page) }));
    }
    const sweeping = () => !!view.page.coach && !!rec.pile && rec.pile.week !== view.page.coach.week;
    const sweep = !!coach && sweeping();
    if (sweep) first.push(item('sweep', sweeping, () => (rec.pile = null), { pile: rec.pile }));

    const flesh = fleshDue(period);
    // Without a coach there is nothing to check it against: it waits for an answer that has one.
    const owed = !flesh && coach && still(rec.owed, page);
    if (!flesh && coach) rec.owed = owed || null;
    if (flesh) {
      const name = broke(period) ? 'usedUp' : 'newLife';
      const due = () => fleshDue(view.page.period) && broke(view.page.period) === (name === 'usedUp');
      const become = () => Object.assign(rec, { bones: name === 'usedUp', size: pet.fed_ });
      then.push(item(name, due, become, { words: words(name, page) }));
    } else if (owed) {
      // Newer figures may have dropped it, or put a more important one in its place.
      const due = () => same(rec.owed, owed) && !!view.page.coach && !!still(rec.owed, view.page);
      const told = () => {
        rec.owed = null;
        if (owed.kind === 'over') rec.cards[owed.category] = { first: owed.first, merchant: owed.merchant };
      };
      then.push(item(owed.kind, due, told, { of: owed, words: words(owed.kind, page, owed) }));
    }
    const big = first.some((i) => BIG.has(i.name)) || then.length > 0 || bigUsed();
    if (nod && !big) then.push(item('nod', () => true, () => (nod = false)));

    if (!flesh && !late(period)) {
      const [from, to] = [rec.size, pet.fed_];
      if (from !== undefined && stageOf(from) !== stageOf(to)) then.push(item('resize', () => stageOf(pet.fed_) === stageOf(to), () => (rec.size = to), { from, to }));
      else rec.size = to;
    }

    if (coach) {
      const now = sweep ? null : rec.pile;
      const next = pileOf(page);
      if (next) {
        const key = `${next.what} ${next.step}`;
        const grown = !now || now.what !== next.what || next.step > now.step;
        const due = () => !!view.page.coach && pileOf(view.page)?.what === next.what && pileOf(view.page).step === next.step;
        const shown = (name, more) =>
          item(name, due, () => {
            rec.pile = next;
            laid = key;
          }, { pile: next, ...more });
        // A skeleton stands among it, without the scene.
        if (grown && !broke(period)) then.push(shown('comes', { line: !big }));
        else if (laid !== key || now?.step !== next.step) then.push(shown('lies'));
      } else if (now) {
        then.push(item('goes', () => !!view.page.coach && !pileOf(view.page), () => {
          rec.pile = null;
          laid = '';
        }));
      }
    }

    if (budget.sky?.has && rec.weather !== today()) then.push(item('weather', () => !!budget.sky?.has, () => (rec.weather = today())));
    return [...first.map((i) => ({ ...i, before: true })), ...then];
  }

  // ---- the acts

  // A stand-in for each thing decided: a short wait that notes its name.
  const noted = [];
  const note = (name) =>
    pet.do(() => {
      // The page may stay open for days.
      if (noted.push(name) > 20) noted.shift();
    });
  const stand = (name) => () => [pet.wait(0.3), note(name)];
  const ACTS = Object.fromEntries(
    ['usedUp', 'newLife', 'trophy', 'huge', 'over', 'torn', 'near', 'fourth', 'quiet', 'bill', 'nod', 'sweep', 'comes', 'resize', 'weather']
      .map((name) => [name, stand(name)]),
  );
  Object.assign(ACTS, { lies: () => [note('lies')], goes: () => [note('goes')] });

  // Each is asked again as its turn comes: figures may have come since the scene was made.
  const actsOf = (items) =>
    items.map((i) =>
      pet.do(() => {
        if (!i.holds()) return;
        i.begin();
        pet.next(...ACTS[i.name](i));
      }),
    );

  // Made only once the piggy is free to play it, so it holds whatever has come by then.
  function scene() {
    onStage = false;
    if (!money.atHome()) {
      drop();
      return [];
    }
    Object.assign(pet, { mood: 'fine', night: false, face: null, lookAt: [0, 0] });
    const away = (back && running()) || walk === 'found' || walk === 'failed';
    // With news to tell, that comes instead of the trot back.
    back = !money.waiting() && (walk === 'found' || walk === 'failed');
    let acts;
    mine = false;
    if (walk === 'asked' && budget.piggy.at === 'bar') {
      walk = 'out';
      acts = money.walks(true);
    } else if (back) {
      acts = money.walks(false, walk === 'found');
      walk = null;
    } else {
      walk = null;
      const items = todo && !calm() && seen() ? compose() : [];
      onStage = items.length > 0;
      mine = !money.waiting();
      // The top-up comes after the trophy and the broom; new life has coins of its own.
      acts = money.acts(away, actsOf(items.filter((i) => i.before)), !items.some((i) => i.name === 'newLife'));
      acts.push(...actsOf(items.filter((i) => !i.before)));
    }
    last = pet.do(() => {
      last = null;
      onStage = false;
      look();
      if (walk === 'asked' || money.waiting()) play(scene);
      else schedule(0);
    });
    return [...acts, last];
  }
  function drop() {
    money.drop();
    walk = null;
    schedule();
  }
  scene.dropped = drop;

  function schedule(time = 300) {
    timer ||= setTimeout(safely(pump), time);
  }

  // Plays what is due as soon as it can be seen; until then the look stays as it was.
  function pump() {
    timer = 0;
    if (!todo || running()) return todo && schedule();
    if (onStage) {
      // Cut short: what had not begun is still due.
      onStage = false;
      last = null;
    }
    if (money.waiting() || walk || (pet.busy && !pet.idling) || !seen()) {
      if (!seen()) nod = false;
      look();
      return schedule();
    }
    const items = compose();
    save();
    if (!items.length) todo = false;
    else if (calm()) {
      // Nothing moves: the look is right at once, and what has words says them.
      items.forEach((i) => i.begin());
      const said = items.find((i) => i.words);
      if (said) line.say(said.words, 4.5);
      todo = false;
    } else play(scene);
    look();
    // A scene can be cut short, and nothing but this would take up what is left of it.
    if (todo) schedule();
  }

  // The app's own work goes on whatever goes wrong here, and no row stays unseen.
  const safely =
    (work) =>
    (...args) => {
      try {
        work(...args);
      } catch (error) {
        todo = onStage = false;
        money.showAll();
        look();
        console.error(error);
      }
    };

  // What has no money of its own gives way to news of it.
  function giveWay() {
    if (!running() || !mine) return;
    last = null;
    onStage = false;
    look();
  }

  addEventListener('visibilitychange', () => {
    if (document.hidden) hiddenAt = Date.now();
    else if (hiddenAt && Date.now() - hiddenAt >= AWAY) bigAt = 0;
  });

  Object.assign(budget.piggy, {
    // What was played, by name, for the checks.
    noted,
    figures: safely(figures),
    weathered: safely(() => {
      todo = true;
      schedule(0);
    }),
    // New rows, by their keys in the list.
    news: safely((fresh) => {
      if (calm()) return;
      // Something else took over the scene under way: what it had yet to tell has been seen since.
      if (last && !running()) {
        last = null;
        money.drop();
        walk = null;
      }
      if (fresh.purchases.length || fresh.refunds.length || fresh.topUp) giveWay();
      money.take(fresh, running() && !back, () => !!last && !running());
      // A scene under way takes them up as it ends; the trot back gives way to them at once.
      if (money.waiting() && (!running() || back)) play(scene);
    }),
    // The bank is being asked, and then has answered.
    check: safely((asking, found) => {
      if (calm()) return;
      if (asking) {
        walk = 'asked';
        giveWay();
        if (!running()) play(scene);
      } else if (walk === 'out' && running()) {
        // Played even where it cannot be seen, which is what stops the sniffing.
        walk = found ? 'found' : 'failed';
        play(scene);
      } else walk = null;
    }),
  });

  // The figures may have come before this file.
  if (view.page) safely(figures)(null, view.page);
}
