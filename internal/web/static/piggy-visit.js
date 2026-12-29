'use strict';
// Decides what the piggy does about money on a visit, and in what order. It alone composes a scene about money and
// calls play() for it; piggy-money.js hands out the acts for coins.
//
// The new figures are compared with what this device remembers. What is due is played once the piggy can be seen,
// and is remembered as played only when it begins, so that what never began is still owed at the next opening.
{
  const { $, calm } = kit;
  const { view } = budget;
  const { pet, play, money, hands, line } = budget.piggy;

  const KEPT = 'piggy-visit';
  const VERSION = 2;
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
  let elsewhere; // whether the app was opened on another screen than the budget's; unset until the first figures
  let nod = false; // for ordinary new purchases; unlike the rest it does not wait
  let onStage = false; // whether the scene under way holds any of it
  let walk = null; // asking the bank: null, 'asked', 'out' once it has set off, then 'found' or 'failed'
  let last = null; // the act that closes the scene it was given
  let yields = false; // whether that scene gives way to news of money now
  let back = false; // whether that scene is the trot back
  let held = false; // whether this file holds flesh or bone
  let sized = false; // whether it holds the size
  let bigAt = 0; // when the last big reaction of this visit began
  let unsaid = false; // the skeleton's line, owed until it has been said
  let hiddenAt = 0;
  let telling = null; // what it is saying now, until it has been up long enough to be read
  let laid = false; // whether the pile remembered has been put on this page
  let standing = 0; // with less motion, the timer that ends the pose it holds
  let timer = 0;
  let waits = false; // whether something is due that cannot be seen now
  let waited = 0;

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

  // A shop or an amount is only ever compared, so what is kept of it is a short mark, which another device makes
  // otherwise. (FNV-1a, stirred once more at the end.)
  function mark(value) {
    let sum = 0x811c9dc5;
    for (const c of `${rec.salt}|${value}`) sum = Math.imul(sum ^ c.codePointAt(0), 0x01000193);
    sum = Math.imul(sum ^ (sum >>> 15), 0x2c1b3c6d);
    return ((sum ^ (sum >>> 13)) >>> 0).toString(36);
  }

  const bigUsed = () => bigAt > 0 && Date.now() - bigAt < AGAIN_AFTER;
  const stageOf = (size) => SIZES.reduce((best, at) => (Math.abs(at - size) < Math.abs(best - size) ? at : best));
  // Its own closing act is gone from the queue once something else has taken the piggy over.
  const running = () => !!last && (pet.act === last || pet.queue.includes(last));
  const today = () => new Date().toLocaleDateString('en-CA');
  const skyDue = () => !!rec && rec.weather !== today();
  const skyKnown = () => !!budget.sky?.has && !budget.whereabouts?.asking;

  // ---- what the figures say

  const late = (period) => !!period.now.expected;
  const broke = (period) => period.budget > 0 && period.now.budgetLeft <= 0;
  // Whether it has to turn into a skeleton or back.
  const fleshDue = (period) => !late(period) && rec.bones !== broke(period) && (broke(period) || period.budget > 0);
  const rowsOf = (period) => period.days.flatMap((d) => d.purchases);
  const spends = (p) => p.as === 'spending' && !p.excluded;
  const lineOf = (coach, category) => coach.lines.find((l) => l.category === category);
  const catOf = (category) => view.page.categories.find((c) => c.id === category);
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

  // What was left of the budget before that purchase.
  function leftBefore(period, p) {
    const rows = rowsOf(period);
    const after = rows.slice(0, rows.indexOf(p)).filter((r) => !r.excluded && (r.as === 'spending' || r.as === 'refund'));
    return period.budget - period.spent + p.amount + after.reduce((sum, r) => sum + r.amount, 0);
  }
  // Half or more of that: the share, else 0.
  function share(period, p) {
    const left = leftBefore(period, p);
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
    if (kind === 'huge') return `${share(period, boughtFor(of, period)) >= 0.65 ? 'Most' : 'Half'} of what was left, in one bite.`;
    if (kind === 'over') return `${catOf(of.category)?.name} has eaten its limit.`;
    return undefined;
  }

  const same = (a, b) => !!a && a.kind === b.kind && a.id === b.id && a.category === b.category && a.since === b.since;

  // The purchase that something waits for, in these figures; booked, it may have another id.
  function boughtFor(owed, period) {
    const rows = rowsOf(period);
    return rows.find((r) => r.id === owed.id) || rows.find((r) => mark(r.name) === owed.name && mark(r.amount) === owed.amount);
  }

  // What waits, if the newest figures still say it. Figures that come without a coach say nothing either way.
  function still(owed, page) {
    const { period, coach } = page;
    if (!owed || !coach) return owed;
    const p = owed.id && boughtFor(owed, period);
    // Set to Ignore, its purchase is not spoken of. One not found may be booked with a tip: a card goes by its limit.
    if (owed.id && (p ? p.excluded : !['over', 'near'].includes(owed.kind))) return null;
    if (owed.kind === 'quiet') return coach.quiet > 0 && coach.since === owed.since ? owed : null;
    if (owed.kind === 'over' || owed.kind === 'near' || owed.kind === 'torn') {
      const l = lineOf(coach, owed.category);
      const same = l && l.first === owed.first;
      const state = owed.kind === 'over' ? l?.state === 'over' : owed.kind === 'near' ? l?.state === 'caution' : l?.state !== 'over';
      return same && state ? owed : null;
    }
    if (owed.kind !== 'huge') return owed;
    return share(period, p) && !['bill', 'spared'].includes(marksOf(coach).get(p.id)) ? owed : null;
  }

  // ---- new figures: what is noted, and what is due

  // What budget.arrived goes by, with nothing in it to be read.
  const kept = ({ id, name, amount, date, pending, as, topUp }) => ({ id, name: mark(name), amount: mark(amount), date, pending, as, topUp });

  function noteCats(coach) {
    for (const l of coach.lines) {
      if (l.set) rec.cats[l.category] = { first: l.first, said: ranked[l.state] || 0 };
    }
  }

  function firstTime(page) {
    const { period, coach } = page;
    rec = {
      version: VERSION, salt: crypto.getRandomValues(new Uint32Array(4)).join('.'), me: page.me, currency: page.currency.code, every: period.every,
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
    const marks = marksOf(coach);
    const bought = added.filter(spends);
    const told = (p) => !['bill', 'spared'].includes(marks.get(p.id));
    const purchase = (kind, p, more) => ({ kind, id: p.id, name: mark(p.name), amount: mark(p.amount), category: p.categoryId, ...more });

    const huge = bought.filter(told).map((p) => [p, share(period, p)]).filter(([, of]) => of).sort((a, b) => b[1] - a[1])[0];
    if (huge) out.push(purchase('huge', huge[0]));

    for (const l of coach.lines) {
      if (!l.set || l.category === BEAUTY) continue;
      let cat = rec.cats[l.category];
      if (cat?.first !== l.first) cat = rec.cats[l.category] = { first: l.first, said: 0 };
      const rank = ranked[l.state] || 0;
      if (rank <= cat.said) continue;
      cat.said = rank;
      const brought = bought.find((p) => p.categoryId === l.category && told(p));
      if (brought) {
        out.push(purchase(rank === 2 ? 'over' : 'near', brought, { category: l.category, first: l.first, merchant: mark(brought.merchant) }));
      }
    }

    for (const [id, card] of Object.entries(rec.cards)) {
      const category = Number(id);
      const l = lineOf(coach, category);
      if (l?.first === card.first) {
        if (l.state === 'over') continue;
        const given = added.some((p) => p.as === 'refund' && !p.excluded && p.categoryId === category && mark(p.merchant) === card.merchant);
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
    // The first figures come once the pages of the address the app was opened at are up.
    elsewhere ??= gone();
    if (!page) return;
    // Another person's record, an old one or one of another make goes at once, whether or not there are figures to start another.
    if (rec && (rec.version !== VERSION || rec.me !== page.me || !(Date.now() - rec.at < FORGOTTEN))) {
      rec = null;
      localStorage.removeItem(KEPT);
    }
    const period = page.period;
    if (!period?.now) return;
    // What lies on the digits goes before they roll.
    if (before && budget.sky?.has) budget.sky.rolls();
    const forgotten = !rec || rec.currency !== page.currency.code || rec.every !== period.every;
    let added = [];
    let found = [];
    if (forgotten) firstTime(page);
    else {
      // At an opening there is no answer before this one: what was kept stands in for it.
      // With the period's start moved back, what is from before the old one is not new.
      const since = before?.period?.first || rec.first;
      const news = before?.period
        ? new Set(budget.arrived(before.period, period))
        : new Set(budget.arrived({ days: [{ purchases: rec.purchases }] }, { ...period, days: [{ purchases: rowsOf(period).map(kept) }] }).map((p) => p.id));
      added = rowsOf(period).filter((p) => (news.has(p) || news.has(p.id)) && (!since || p.date >= since));
      if (page.coach) found = events(page, added);
    }
    rec.at = Date.now();
    rec.first = period.first;
    rec.purchases = rowsOf(period).map(kept);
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
    // Without a coach there is no telling a bill or a health purchase from another.
    nod = !!marks && !forgotten && !flesh && !trophy && !owed && !found.length &&
      added.some((p) => spends(p) && !['bill', 'spared'].includes(marks.get(p.id)));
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
      // In snow it has a hat and a scarf on, which would go and come back at each look.
      if (rec.bones && pet.outfit !== 'w-bones') pet.wear('bare');
    } else if (held) {
      held = false;
      pet.keeps = false;
      // Cut short, it is still filling up, and is whole in a moment.
      if (!pet.filling && !pet.rush) pet.reviving = false;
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
        const before = { bigAt, rec: { ...rec } };
        if (BIG.has(name)) bigAt = Date.now();
        begin?.();
        save();
        if (STILL[name] || (more?.line && !calm())) telling = { name, before, after: { bigAt, rec: { ...rec } }, of: rec };
      },
    });
    const first = [];
    const then = [];

    if (trophyDue(page)) {
      first.push(item('trophy', () => trophyDue(view.page), () => (rec.trophy = period.first), { words: words('trophy', page) }));
    }
    const sweeping = () => !!view.page.coach && !!rec.pile && rec.pile.week !== view.page.coach.week;
    const sweep = !!coach && sweeping();
    if (sweep) first.push(item('sweep', sweeping, () => (rec.pile = null)));

    const flesh = fleshDue(period);
    // Without a coach there is nothing to check it against: it waits for an answer that has one.
    const owed = !flesh && coach && still(rec.owed, page);
    if (!flesh && coach) rec.owed = owed || null;
    if (flesh) {
      const name = broke(period) ? 'usedUp' : 'newLife';
      const due = () => fleshDue(view.page.period) && broke(view.page.period) === (name === 'usedUp');
      const become = () => {
        unsaid = name === 'usedUp';
        Object.assign(rec, { bones: name === 'usedUp', size: pet.fed_ });
      };
      then.push(item(name, due, become, { words: words(name, page) }));
    } else if (unsaid && broke(period)) {
      // A hand cut the scene before its line.
      then.push(item('line', () => unsaid && broke(view.page.period), null, { words: words('usedUp', page) }));
    }
    if (owed) {
      // Newer figures may have dropped it, or put a more important one in its place.
      const due = () => same(rec.owed, owed) && !!view.page.coach && !!still(rec.owed, view.page);
      const told = () => {
        rec.owed = null;
        if (owed.kind === 'over') rec.cards = { ...rec.cards, [owed.category]: { first: owed.first, merchant: owed.merchant } };
      };
      then.push(item(owed.kind, due, told, { of: owed, words: words(owed.kind, page, owed) }));
    }
    const big = first.some((i) => BIG.has(i.name)) || then.length > 0;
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
        const grown = !now || now.what !== next.what || next.step > now.step;
        const due = () => !!view.page.coach && pileOf(view.page)?.what === next.what && pileOf(view.page).step === next.step;
        const shown = (name, more) =>
          item(name, due, () => (rec.pile = next), { pile: next, ...more });
        // A skeleton stands among it, without the scene.
        if (grown && !broke(period)) then.push(shown('comes', { line: !big && !bigUsed() }));
        else if (grown || now.step !== next.step) then.push(shown('lies'));
      } else if (now) {
        then.push(item('goes', () => !!view.page.coach && !pileOf(view.page), () => (rec.pile = null)));
      }
    }

    if (skyKnown() && skyDue()) then.push(item('weather', skyKnown, () => (rec.weather = today())));
    return [...first.map((i) => ({ ...i, before: true })), ...then];
  }

  // ---- what it was saying when the budget was left

  const gone = () => budget.stack.length > 0 || !!budget.deck?.away;

  // The day's first weather plays on the screen the app was opened on. Away from the budget the piggy has no part in
  // it. Opened on the budget, it waits for the piggy there, wherever the person goes meanwhile. Where no figures have
  // yet made a record to remember it by, it plays at every opening.
  function greets() {
    const none = budget.home.classList.contains('new');
    if (calm() || !skyKnown() || (rec && !skyDue()) || !(none || (elsewhere && gone()))) return;
    const page = none || budget.stack.length;
    if (page) budget.air.start(budget.air.PLAYS[budget.air.kind]);
    else budget.sky.show();
    if (!rec) return;
    if (page) budget.sky.over();
    rec.weather = today();
    save();
  }

  // It has been read, or something has cut it. Where a view or a page took the budget away meanwhile it is due again as
  // if it had never begun; cut by a hand it counts as seen.
  function heard() {
    if (!telling) return;
    const { name, before, after, of } = telling;
    telling = null;
    if (!gone() || rec !== of) return;
    // A skeleton that has come since takes the place of what was said, and new life that of all but the trophy.
    const { period } = view.page;
    if (period?.now && fleshDue(period) && (broke(period) || name !== 'trophy')) return;
    if (bigAt === after.bigAt) bigAt = before.bigAt;
    for (const key of Object.keys(after.rec)) {
      if (after.rec[key] !== before.rec[key] && rec[key] === after.rec[key]) rec[key] = before.rec[key];
    }
    if (name === 'comes') rec.pile ? PILE.lies(rec) : PILE.goes();
    save();
    todo = true;
    schedule();
  }
  pet.said = heard;

  // ---- the acts

  const icon = (i) => catOf(i.of.category)?.icon;
  const full = (i) => lineOf(view.page.coach, i.of.category)?.share;
  // Where it holds something up as it speaks, its words are on its other side.
  const says = (i, seconds) => () => {
    if (i.name === 'usedUp' || i.name === 'line') unsaid = false;
    line.say(i.words, seconds, ['over', 'huge'].includes(i.name) ? (pet.hand > 0 ? 'left' : 'right') : undefined);
  };
  // How much of the budget there was before a huge purchase, and how much there is now.
  function shares({ of }) {
    const { period } = view.page;
    const before = leftBefore(period, boughtFor(of, period));
    const part = (left) => Math.max(0, Math.min(1, left / period.budget));
    return [part(before), part(period.now.budgetLeft)];
  }
  // It stands where its bar ends, and holds things up on the side away from its words.
  const turned = () => (pet.hand = budget.piggy.x > $('.foot').clientWidth / 2 ? 1 : -1);

  // Whether the sentence hangs where a trophy over its head would be.
  function hangs() {
    const bar = $('.foot .bar').getBoundingClientRect();
    const x = bar.left + pet.x;
    return line.covers({ left: x - 27, right: x + 27, top: bar.top - 81 + pet.crest, bottom: bar.top });
  }

  const PILE = {
    sweep: () => budget.piggy.pile.sweeps(),
    comes: ({ pile, line: speaks }) => budget.piggy.pile.comes(pile.what, pile.step, speaks),
    lies: ({ pile }) => budget.piggy.pile.lies(pile.what, pile.step),
    goes: () => budget.piggy.pile.goes(),
  };
  // One that plays does so by itself and takes the piggy over: what was still to come follows it.
  function piled(i) {
    const rest = [...pet.queue];
    PILE[i.name](i);
    // Before the last act there is, which ends the whole.
    if (!pet.queue.includes(last)) pet.queue.splice(-1, 0, ...rest);
    return [];
  }

  const ACTS = {
    usedUp: (i) => {
      const [gulps, fills, ...slips] = pet.wane();
      // Its new size is that of bones, and is not to be seen before the skin goes.
      const bare = pet.do(() => (pet.asked = undefined));
      return [gulps, fills, bare, ...slips, pet.do(() => pet.next(...pet.go(budget.piggy.x), pet.do(says(i, 2.6)), pet.wait(2.7)))];
    },
    line: (i) => [pet.do(says(i, 2.6)), pet.wait(2.7)],
    newLife: () => {
      // It fills out to the size of the new figures.
      pet.asked = undefined;
      return money.revives();
    },
    trophy: (i) => pet.lifts(says(i, 2.2), hangs()),
    huge: (i) => pet.reckon(shares(i), says(i, 1.9)),
    over: (i) => pet.fouls(icon(i), says(i, 2.1), full(i)),
    torn: (i) => pet.takesBack(icon(i)),
    near: (i) => pet.nears(icon(i), full(i)),
    fourth: (i) => pet.counts(4, icon(i)),
    quiet: () => pet.flexes(view.page.coach.quiet),
    bill: () => pet.ticks(),
    nod: () => pet.approve(() => {}),
    resize: ({ from, to }) => {
      // Cut short, it lets go of its size at once.
      pet.resizing = true;
      return pet.resizes(from, to);
    },
    sweep: piled,
    comes: piled,
    lies: (i) => [pet.do(() => PILE.lies(i))],
    goes: () => (PILE.goes(), []),
    weather: () => (budget.sky.plays(), []),
  };

  // Each is asked again as its turn comes: figures, or a page over the piggy, may have come since the scene was made.
  const actsOf = (items) =>
    items.map((i) =>
      pet.do(() => {
        if (!seen() || !i.holds()) return;
        i.begin();
        turned();
        const acts = ACTS[i.name](i);
        // Remembered as played, a big one is not cut by news: that is taken up as it ends, before the rest.
        if (yields && BIG.has(i.name)) {
          yields = false;
          acts.push(pet.do(() => {
            yields = true;
            if (walk !== 'asked' && !money.waiting()) return;
            giveWay();
            play(scene);
          }));
        }
        pet.next(...acts);
      }),
    );

  // With less motion: what it holds up, with the face for it, by the names stillOf() has for them.
  const STILL = {
    trophy: ['won', 'beam'], over: ['over', 'cool'], torn: ['back', 'beam'], near: ['near', 'doubt'],
    fourth: ['again', 'oops'], quiet: ['none', 'proud'], bill: ['bill', 'bliss'], huge: ['huge', 'worry'],
  };
  const HOLDS = 4500;

  function stand(i) {
    const [kind, face] = STILL[i.name];
    const hand = turned();
    if (['over', 'near', 'torn'].includes(i.name)) pet.dressCard(i.name === 'near' ? 'yellow' : 'red', icon(i), full(i));
    if (i.name === 'fourth') for (const el of pet.has.tokens) el.querySelector('[data-c=mark]').innerHTML = kit.catIcon(icon(i)).innerHTML;
    const left = i.name === 'huge' && shares(i)[1];
    const pose =
      i.name === 'huge'
        ? () => {
            Object.assign(pet.pose, { board: 1, left, roll: hand * -4 });
            pet.raise(1, 13, -11, 96);
          }
        : pet.stillOf(kind, i.name === 'trophy' && hangs());
    const worn = pet.outfit;
    pet.stand = () => {
      pet.face = face;
      pose();
    };
    pet.wear('coach');
    pet.wake();
    standing = setTimeout(
      safely(() => {
        standing = 0;
        heard();
        pet.stand = null;
        pet.rest();
        pet.up = 0;
        pet.wear(worn);
        hands.settle();
        schedule(0);
      }),
      HOLDS,
    );
  }

  // Nothing moves: each has its look at once. After one that holds something up, what is left waits for that to end.
  function shows(items) {
    for (const i of items) {
      i.begin();
      PILE[i.name]?.(i);
      if (STILL[i.name]) stand(i);
      if (i.words) says(i, HOLDS / 1000)();
      if (STILL[i.name]) return;
      // Bones say their line before anything lies about them.
      if (i.words) return schedule(HOLDS);
    }
    todo = false;
  }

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
    yields = false;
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
      yields = !money.waiting();
      const huge = items.find((i) => i.name === 'huge');
      // What it does it does at its place, which new figures move; after news of money it is there already.
      const home = yields && items.length ? [pet.do(() => pet.next(...pet.go(budget.piggy.x)))] : [];
      // The top-up comes after the trophy and the broom; new life has coins of its own.
      acts = home.concat(money.acts(away, {
        between: actsOf(items.filter((i) => i.before)),
        party: !items.some((i) => i.name === 'newLife'),
        huge: huge && boughtFor(huge.of, view.page.period)?.id,
      }));
      acts.push(...actsOf(items.filter((i) => !i.before)));
    }
    last = pet.do(() => {
      last = null;
      onStage = false;
      look();
      if (walk === 'asked' || money.waiting()) play(scene);
      else schedule(0);
    });
    // Nothing but this would take up what is left of a scene that is cut short.
    schedule();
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

  // Something else took over the scene under way: what it had yet to tell of money has been seen since, and what had
  // not begun is still due.
  function tidy() {
    if (!last || running()) return;
    heard();
    last = null;
    onStage = false;
    pet.hurry = false;
    money.drop();
    walk = null;
  }

  // The remembered pile lies there from the start, once the piggy has a place to have it about.
  function lay() {
    if (laid || !rec || budget.piggy.x === undefined || !$('.foot .bar')?.clientWidth) return;
    laid = true;
    if (rec.pile) budget.piggy.pile.lies(rec.pile.what, rec.pile.step);
  }

  // Plays what is due as soon as it can be seen; until then the look stays as it was.
  function pump() {
    clearTimeout(timer);
    timer = 0;
    waits = false;
    if (running()) {
      if (!document.hidden) return schedule();
      // Put away in the middle, the scene stands still: the piggy's clock looks again once it goes on.
      waits = true;
      waited = 0;
      return;
    }
    tidy();
    lay();
    if (!todo || standing) return look();
    const hidden = !seen();
    if (hidden || money.waiting() || walk || (pet.busy && !pet.idling)) {
      if (hidden) nod = false;
      look();
      if (!hidden) return schedule();
      waits = true;
      waited = 0;
      return;
    }
    const items = compose();
    save();
    if (!items.length) todo = false;
    else if (calm()) shows(items);
    else play(scene);
    look();
    if (todo && !standing) schedule();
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
        // The look is that of the figures, with nothing owed.
        const period = view.page?.period;
        if (rec && period?.now && !late(period)) Object.assign(rec, { bones: broke(period), size: undefined });
        look();
        // A record it cannot read would fail at every opening: the next figures start another, with its pile.
        if (work === figures || work === pump) {
          rec = null;
          laid = false;
          localStorage.removeItem(KEPT);
        }
        console.error(error);
      }
    };

  // Until it can be seen there is nothing to wake for, so the piggy's own clock, slow at rest, does the looking.
  const each = pet.each;
  const again = safely(pump);
  pet.each = (dt) => {
    each(dt);
    if (telling && !standing && !running()) heard();
    if (waits && (waited += dt) >= 0.25) again();
  };

  function giveWay() {
    if (!running() || !yields) return;
    last = null;
    onStage = false;
    look();
  }

  addEventListener('visibilitychange', () => {
    if (document.hidden) hiddenAt = Date.now();
    else if (hiddenAt && Date.now() - hiddenAt >= AWAY) {
      bigAt = 0;
      elsewhere = gone(); // coming back after so long is opening it again
    }
  });

  Object.assign(budget.piggy, {
    figures: safely(figures),
    // Whether the weather has yet to play today.
    skyDue,
    weathered: safely(() => {
      greets();
      todo = true;
      schedule(0);
    }),
    // New rows, as the purchases they are for.
    news: safely((fresh) => {
      if (calm()) return;
      tidy();
      if (fresh.purchases.length || fresh.refunds.length || fresh.topUp) giveWay();
      money.take(fresh, running() && !back, () => !!last && !running());
      // A scene under way takes them up as it ends; the trot back gives way to them at once.
      if (money.waiting() && (!running() || back)) play(scene);
    }),
    // The bank is being asked, and then has answered.
    check: safely((asking, found) => {
      if (calm()) return;
      if (asking) {
        tidy();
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
