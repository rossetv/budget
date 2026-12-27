'use strict';
// What the goals page and the sheets opened from it share: the answer of GET /api/goals, saving a change to it, and
// how its figures, dates and states are said.
//
// budget.goals
//   data()                     the last answer, null before the first
//   goal(id)                   its row
//   load()                     reads it all again, the week too, and redraws what changed. It never rejects, and what
//                              is drawn stays when the read fails. The page itself calls goalSheets.celebrate when a
//                              put-in takes a goal past half or to its price, so a sheet never calls it.
//   get(path)                  reads what hangs on a goal, path as after /api/goals: '/3/moves'. It ends within 6 seconds,
//                              with the answer or with a failure carrying words to show (message)
//   press(kind, [method, path, body], tell, what)   every save of a goal: '', '/3/moves', '/3', '/3/saving'. tell is
//                              called with what becomes of it, as goals-tries.js says, more than once where it was in
//                              doubt, and with loaded, the read that follows. The same tell stands for the same sheet,
//                              and what tells apart its saves of one kind. A body that has was says what the save was
//                              made from
//   drop(tell)                 takes back a press of that sheet's that still waits; says if there was one
//   owe(kind)                  a press that waits for something before it can be saved, as goals-tries.js says
//   refuse(kind, why)          says that a press was not taken, on the next page too where this one goes before that is read
//   settle()                   asks again what became of a save in doubt    trying(tell)  whether one of that sheet's
//                              is open or waits
//     A body with amounts carries currency, the code they were typed in, which the server refuses once it would
//     read them in another.
//   mark(state)                'Not saved', or 'Not confirmed' where the server has not said
//   unsaid(failure, kind, state)       that a save did not hold, or may not have, as a toast
//   storedSaid(stored, asked, code)    what a save stored
//   say(message, good)         a toast, which waits until one of a save not held has been seen, or is one and waits
//                              until the one before it has
//   money(amount, whole, currency)   date(day, long)   fullDate(day)   unit()   count(periods)   pct(share)
//   finishFor(amount, remaining, goal) -> { periods, date }    amountFor(date, remaining, goal) -> amount
//     remaining is what a goal still needs, or with no goal the price typed for a new one
//   lateBy(target, finish)     how many periods a finish comes after a target, less than 0 before it, as the server
//                              counts them    apart(periods) -> the same in words
//   finishWith(goal, add) -> { periods, date } with that much more saved, null where no saving dates it
//   savingSaid(goal, asked)    what to say of a goal's saving once asked for, by what it now holds
//   priceOver(price)           the most a price may be, where this one is more, else 0
//   typed(amount)  keeps(goal, amount)   a typed price, and a typed saving, as the server holds them, in the budget's
//     currency: compared with a row's own figures, as those read back in another can differ by a digit
//   person(id)  category(id)  catTile(goal, cls)  ring(key, share, options)  owners(goal, size)
//   far(day)                   a finish however far off: past five years, in how many
//   wanted(goal)               the day a goal is wanted by, with the flag that marks it on its lane
//   pill(goal)                 the state of a goal whose saving does not say it, or nothing
//   whyNoRoom()                why nothing more can be saved each period
{
  const { h, vars, icons, catIcon, face, api, words, cash, day, addDays, daysBetween, toast, wait, Failure } = kit;

  const SAVE_LIMIT = 6000;
  const SETTLE_LIMIT = 4000;
  const READ_LIMIT = 15000;

  let data = null;
  let failed = null;
  let asked = 0;
  let applied = 0;
  const listeners = [];

  // kit.api itself never gives up, and nothing here may wait for ever.
  function timed(promise, limit) {
    let timer;
    const late = new Promise((_, no) => (timer = setTimeout(() => no(new Failure('offline')), limit)));
    return Promise.race([promise, late]).finally(() => clearTimeout(timer));
  }

  // Reads what the server has, and tells the listeners when it is not what was here.
  async function read() {
    const mine = ++asked;
    try {
      const answer = await timed(api('GET', '/api/goals'), READ_LIMIT);
      if (mine < applied) return true;
      applied = mine;
      failed = null;
      const was = data;
      data = answer;
      // The server can be reached, so it can be asked what became of a save in doubt.
      tries.check();
      if (was && JSON.stringify(was) === JSON.stringify(answer)) return true;
      listeners.forEach((tell) => tell(was));
      return true;
    } catch (failure) {
      if (mine > applied) failed = failure;
      return false;
    }
  }

  function load() {
    const done = read();
    budget.reread();
    return done;
  }

  // ---- saving

  const FIELDS = {
    name: 'Enter a name of 1 to 40 characters.',
    price: 'Enter a price more than zero.',
    amount: 'Enter an amount more than zero.',
    saving: 'Enter an amount more than zero.',
    first: 'Enter an amount more than zero.',
    target: 'Choose a day.',
    note: 'Enter a shorter note.',
  };
  const refusal = (failure) => ['bad-request', 'conflict', 'changed', 'not-found'].includes(failure?.code);
  function worded(failure) {
    failure.message = failure.message_ = (failure.code === 'bad-request' && FIELDS[failure.field]) || words(failure);
    return failure;
  }

  async function get(path) {
    try {
      return await timed(api('GET', `/api/goals${path}`), SAVE_LIMIT);
    } catch (failure) {
      throw worded(failure);
    }
  }

  // The period now running, as the week's page reads it.
  async function week() {
    try {
      return (await timed(api('GET', '/api/period?ago=0'), SAVE_LIMIT)).period;
    } catch (failure) {
      throw worded(failure);
    }
  }

  // ---- saving: one at a time, its token kept until the server has said of it

  // The presses not known of yet, by the person whose they are: a list of { token, kind }, with known for one
  // that ended as the page it was made on went, and nothing else.
  const KEPT = 'goal-tries-';
  const kept = {
    read() {
      try {
        return JSON.parse(localStorage.getItem(KEPT + data.me)) || [];
      } catch {
        return [];
      }
    },
    write(all) {
      try {
        if (all.length) localStorage.setItem(KEPT + data.me, JSON.stringify(all));
        else localStorage.removeItem(KEPT + data.me);
      } catch {}
    },
    add(slot) {
      const all = this.read();
      if (!all.some(({ token }) => token === slot.token)) this.write([...all, slot]);
    },
    drop(token) {
      this.write(this.read().filter((one) => one.token !== token));
    },
    back(all) {
      this.write([...all, ...this.read().filter((one) => !all.some(({ token }) => token === one.token))]);
    },
  };
  // A token begins with when it was made, so that another page can tell how long ago that was.
  const newToken = () => `${Date.now().toString(36)}-${crypto.randomUUID()}`;
  const leftOf = (token) => {
    const age = Date.now() - parseInt(token, 36);
    return age >= 0 ? SAVE_LIMIT - age : 0;
  };

  // An answer is taken whenever it comes; the limit only says that none has come yet. One that does not name the token,
  // as from a sign-in or a proxy, is no answer.
  let shows = 0; // how often the page has been shown: what was asked before is given up as it is shown again
  function ask(token, [method, path, body], limit) {
    let over = false;
    const at = shows;
    const silent = (failure) => {
      if (over || at !== shows) return;
      over = true;
      tries.silent(token, worded(failure));
    };
    const timer = setTimeout(() => silent(new Failure('offline')), limit);
    const heard = (answer, failure) => {
      if (answer?.token !== token || !answer.state) return silent(failure || new Failure('offline'));
      over = true;
      tries.answered(answer, failure && worded(failure));
    };
    api(method, `/api/goals${path}`, { ...body, token })
      .then(heard, (failure) => heard(failure.answer, failure))
      .finally(() => clearTimeout(timer));
  }

  let waiting = 0;
  const tries = budget.goalTries({
    newToken,
    kept,
    young: (token) => leftOf(token) > 0,
    wait(token) {
      clearTimeout(waiting);
      waiting = setTimeout(() => tries.check(), leftOf(token));
    },
    send: (token, what) => ask(token, what, SAVE_LIMIT),
    settle: (token) => ask(token, ['POST', '/settle'], SETTLE_LIMIT),
    tell(key, told) {
      // Not when it is only in doubt still: that would ask again without end.
      const loaded = told.again ? null : load();
      if (key) key({ ...told, loaded });
      else if (told.state === 'held') say(storedSaid(told.stored), true);
      else if (!told.again) say(unsaid(told.why, told.kind, told.state));
      // One in doubt is told of again under the same token, and that is still to be read.
      if (told.state !== 'unsure') onceRead(() => tries.seen(told.token));
    },
  });
  // Read a moment after it shows, which another toast can put off.
  const onceRead = (seen) => queue.then(() => wait(1000)).then(seen);
  function refuse(kind, why) {
    const seen = tries.owe(kind);
    say(unsaid(why && worded(why), kind, 'unsent'));
    onceRead(seen);
  }
  addEventListener('pagehide', () => tries.leave());
  addEventListener('pageshow', (e) => {
    if (!e.persisted) return;
    shows++;
    tries.back();
  });
  function press(kind, ask, tell, what) {
    if (navigator.onLine === false && !tries.open()) {
      return tell({ state: 'unsent', kind, why: worded(new Failure('offline')), loaded: load() });
    }
    tries.press(tell, kind, ask, { guarded: !!ask[2].was, what });
  }
  // Another page of this person's has heard of its save, or has one that waits.
  addEventListener('storage', (e) => data && e.key === KEPT + data.me && tries.check());
  // One left when the page was last closed is settled by the first read, which nothing else may ask for.
  const left = () => Object.keys(localStorage).some((key) => key.startsWith(KEPT));
  const catchUp = () => {
    try {
      if (left()) read();
    } catch {}
  };
  catchUp();
  addEventListener('online', catchUp);

  // ---- what is said of a save

  const KINDS = {
    add: 'New goal',
    'put-in': 'Put in',
    'take-out': 'Take out',
    leftover: 'Leftover',
    edit: 'Edit',
    saving: 'Saving',
    pause: 'Pause',
    resume: 'Resume',
    bought: 'Bought',
    remove: 'Remove goal',
  };
  const DONE = { edit: 'Saved', saving: 'Saved', pause: 'Paused', resume: 'Resumed', bought: 'Bought', remove: 'Removed' };
  const mark = (state) => (state === 'unsure' ? 'Not confirmed' : 'Not saved');
  const unsaid = (failure, kind, state) => {
    const why = refusal(failure) || failure?.code === 'signed-out';
    return `${mark(state)}${why ? `. ${failure.message}` : ` · ${KINDS[kind]}`}`;
  };
  // asked is the amount or the saving that was typed, which others may have left less room for, and code its currency.
  function storedSaid({ kind, name, amount, saving, every, from, currency }, asked = 0, code = '') {
    const upTo = (got) => `${code === currency.code && typed(asked) - typed(got) > 1 ? 'Up to ' : ''}${money(even(got, currency), false, currency)}`;
    if (saving) return `${name} · ${upTo(even(saving, currency))} a ${every} from ${date(from)}`;
    if (kind === 'saving' && from) return `${name} · Stops ${date(from)}`;
    // A lower price takes back what the goal held above it.
    const back = kind === 'edit' && amount ? ` · ${money(even(amount, currency), false, currency)} back to Extra` : '';
    if (DONE[kind]) return `${DONE[kind]} · ${name}${back}`;
    if (!amount) return name;
    const verb = kind === 'put-in' || kind === 'take-out' ? `${KINDS[kind]} ` : '';
    return `${verb}${upTo(amount)} · ${name}`;
  }
  // One of a save that did not hold neither covers another nor is covered before it has been seen.
  let queue = Promise.resolve();
  let latest = null;
  const say = (message, good) =>
    (queue = queue.then(async () => {
      if (latest && !(latest.good && good)) await wait(Math.max(0, latest.at + 1800 - Date.now()));
      toast(message, good);
      latest = { good, at: Date.now() };
    }));

  // ---- figures and dates

  // Amounts are in the minor unit of the person's currency, a dormant goal's in its own, which its row names.
  const money = (amount, whole = false, currency = data.currency) =>
    cash(amount, currency, whole || amount % 10 ** currency.decimals === 0);
  // An amount of a goal as it is shown: a price, a saving, and what was saved or moved. A goal in another currency
  // than the page's has no rate here.
  const even = (amount, currency = data.currency) =>
    currency.code === data.currency.code ? kit.even(amount, data.rate) : amount;
  // Near days by the day; one most of a year or more away by its month.
  const date = (of, long = false) => {
    if (!of) return '–';
    const near = Math.abs(daysBetween(data.today, of)) < 330;
    return day(of, near ? { day: 'numeric', month: long ? 'long' : 'short' } : { month: 'short', year: 'numeric' });
  };
  // The day itself however far off, for one a person picked.
  const fullDate = (of) =>
    Math.abs(daysBetween(data.today, of)) < 330 ? date(of) : day(of, { day: 'numeric', month: 'short', year: 'numeric' });
  const yearsOff = (of) => daysBetween(data.today, of) / 365.25;
  const far = (of) => (yearsOff(of) > 99 ? 'in 99 yr+' : yearsOff(of) > 5 ? `in ${Math.round(yearsOff(of))} yr` : date(of));
  const unit = () => ({ day: 'day', week: 'wk', month: 'mo' })[data.every];
  // So many periods: days are the one unit whose short word has a plural.
  const count = (periods) => `${periods} ${data.every === 'day' && periods !== 1 ? 'days' : unit()}`;
  // Two years and more of weeks read as years.
  const apart = (periods) => (data.every === 'week' && periods >= 104 ? `${Math.round(periods / 52)} yr` : count(periods));
  // Never 100% short of the whole.
  const pct = (share) => `${share < 1 ? Math.min(99, Math.round(share * 100)) : Math.round(share * 100)}%`;

  // ---- the server's sums

  // It works in the budget's currency. In another, the answer gives its figures there too (own), and the rate that
  // shows them: taken here as it takes it, to the last digit, so that no finish shown differs from the one it gives.
  function ratio() {
    const [digits, exponent = 0] = String(data.rate.rate).split('e');
    const [whole, part = ''] = digits.split('.');
    const tens = Number(exponent) - part.length + data.currency.decimals - data.rate.from.decimals;
    return [BigInt(whole + part) * 10n ** BigInt(Math.max(0, tens)), 10n ** BigInt(Math.max(0, -tens))];
  }
  const rounded = (amount, num, den) => Number((2n * BigInt(amount) * num + den) / (2n * den));
  function shown(own) {
    if (!data.own) return own;
    const [num, den] = ratio();
    return rounded(own, num, den);
  }
  // What a lower price gives back, worked out in the budget's cents as the server does.
  const givenBack = (goal, price) =>
    price === goal.saved ? 0 : Math.max(0, goal.own ? shown(goal.own.saved - typed(price)) : goal.saved - price);
  function typed(amount) {
    if (!data.own) return amount;
    const [num, den] = ratio();
    return rounded(amount, den, num);
  }
  const MOST_PRICE = 1e12; // the most the server takes, in the budget's currency
  const priceOver = (price) => (typed(price) > MOST_PRICE ? shown(MOST_PRICE) : 0);
  function savingSaid(goal, asked) {
    const when = date(data.first);
    if (!goal.saving) return `${goal.name} · ${asked ? whyNoRoom() : `Stops ${when}`}`;
    // A unit apart is only the rate's rounding.
    const less = typed(asked) - (goal.own || goal).saving > 1;
    return `${goal.name} · ${less ? 'Up to ' : ''}${money(even(goal.saving))} a ${data.every} from ${when}`;
  }
  // What the server takes an amount to mean: a limit it is shown as, else its worth.
  const meant = (amount, ...limits) => {
    const said = limits.filter((limit) => shown(limit) === amount);
    return said.length ? Math.min(...said) : typed(amount);
  };
  const pageSums = () => data.own || { ...data, leftover: data.leftover?.amount };

  const parts = (of) => of.split('-').map(Number);
  const monthDay = (year, month, dom) => {
    const last = new Date(Date.UTC(year, month, 0)).getUTCDate();
    return new Date(Date.UTC(year, month - 1, Math.min(dom, last))).toISOString().slice(0, 10);
  };
  // The first period can be a cut one, so the others are counted from the second. A short month cuts the day a monthly
  // budget begins on, but of two months in a row one is long enough to show it.
  const startDay = () => Math.max(...data.then.map((of) => parts(of)[2]));
  function periodsOn(count) {
    if (!count) return data.first;
    const [second] = data.then;
    if (data.every === 'month') {
      const [year, month] = parts(second);
      return monthDay(year, month + Math.min(count, 200 * 12) - 1, startDay());
    }
    return addDays(second, data.every === 'week' ? 7 * (Math.min(count, 200 * 52) - 1) : Math.min(count, 200 * 365) - 1);
  }
  // How many periods after the first one the period holding a day comes, less than 0 before it.
  function periodOf(of) {
    const [second] = data.then;
    if (data.every !== 'month') return 1 + Math.floor(daysBetween(second, of) / (data.every === 'week' ? 7 : 1));
    const [year, month] = parts(second);
    const [toYear, toMonth] = parts(of);
    const early = of < monthDay(toYear, toMonth, startDay()) ? 1 : 0;
    return 1 + (toYear - year) * 12 + toMonth - month - early;
  }
  const lateBy = (target, finish) => periodOf(finish) - periodOf(target);

  const NEVER = { periods: 0, date: '' };
  function reaching(left, each) {
    if (!(left > 0) || !(each > 0)) return NEVER;
    const periods = Math.ceil(left / each);
    return { periods, date: periodsOn(periods - 1) };
  }
  // What a goal, or a new one of a typed price, still needs, and what would be kept of a saving typed for it.
  function planned(remaining, goal) {
    if (!goal) {
      const left = typed(remaining);
      const { room } = pageSums();
      return { left, saves: (amount) => Math.min(meant(amount, room, left), room, left) };
    }
    const of = goal.own || goal;
    const left = of.price - of.saved;
    const saves = (amount) => {
      if (of.room === left && amount === goal.price - goal.saved) return left;
      return Math.min(meant(amount, of.room, of.saving || of.resume), of.room);
    };
    return { left, saves };
  }

  // With no room left a saving can still be lowered.
  function keeps(goal, amount) {
    const of = goal.own || goal;
    return of.room > 0 ? planned(0, goal).saves(amount) : Math.min(typed(amount), of.saving);
  }

  function finishFor(amount, remaining, goal) {
    if (!(amount > 0) || !(remaining > 0)) return NEVER;
    const { left, saves } = planned(remaining, goal);
    return reaching(left, saves(amount));
  }
  // What a put-in of an amount, or the leftover taken as offered, adds to a goal.
  function added(goal, add) {
    const of = goal.own || goal;
    const left = of.price - of.saved;
    const { extra, leftover } = pageSums();
    if (add === data.leftover?.amount) return leftover;
    if (add === goal.price - goal.saved && add <= data.extra) return Math.min(left, extra);
    return meant(add, extra, left);
  }
  // Goals added earlier take from the budget first, which a budget lowered since can leave too small for all.
  function finishWith(goal, add) {
    if (!goal.finish) return null;
    let free = pageSums().budget;
    for (const one of data.goals) {
      if (one.id === goal.id) break;
      const of = one.own || one;
      free -= Math.min(of.saving, Math.max(0, of.price - of.saved), free);
    }
    const of = goal.own || goal;
    const left = of.price - of.saved - (add ? added(goal, add) : 0);
    if (left <= 0) return { periods: 0, date: data.today };
    const each = Math.min(of.saving, left, free);
    return each > 0 ? reaching(left, each) : null;
  }
  // The amount each period that has it all by a day, in whole units; a day needing more than the room gets all of it.
  function amountFor(by, remaining, goal) {
    if (!(remaining > 0)) return 0;
    if (by < data.first) return remaining;
    const whole = 10 ** data.currency.decimals;
    const { left, saves } = planned(remaining, goal);
    const { room } = goal ? goal.own || goal : pageSums();
    const need = Math.min(Math.ceil(left / (periodOf(by) + 1)), room);
    let amount = Math.ceil(shown(need) / whole) * whole;
    // Typed back, a rounded amount can come to less.
    while (amount < remaining && saves(amount) < need) amount += whole;
    return Math.min(remaining, amount);
  }

  // ---- people, categories and drawings

  const person = (id) => data.people.find((one) => one.id === id);
  const category = (id) => data.categories.find((one) => one.id === id);
  const catTile = (goal, cls = '') => {
    const of = category(goal.category);
    return h(`span.caticon${cls}${of ? '' : '.unset'}`, of ? catIcon(of.icon) : icons.uncat());
  };
  const owners = (goal, size = 'xs') => {
    const people = goal.owners.map(person).filter(Boolean);
    return h(
      'span.gl-owners',
      { role: 'img', 'aria-label': people.map((one) => one.name).join(', ') },
      people.map((one) => face(one, size)),
    );
  };

  // A ring that fills to share, from where the one with this key was last shown.
  const filled = new Map();
  const nextFrame = (then) => requestAnimationFrame(() => requestAnimationFrame(then));
  function ring(key, share, { size = 46, width = 3.5, cls = '', when = nextFrame } = {}) {
    const r = (size - width) / 2;
    const circle = `cx="${size / 2}" cy="${size / 2}" r="${r}" stroke-width="${width}"`;
    const svg = kit.drawing(
      `<svg class="gl-ring" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}" aria-hidden="true"><circle class="gl-track" ${circle}></circle><circle class="gl-arc" ${circle} pathLength="1"></circle></svg>`,
    )();
    if (cls) svg.classList.add(cls);
    const arc = svg.lastChild;
    const was = filled.get(key) ?? 0;
    filled.set(key, share);
    // An arc of no length still shows its round ends, so for 0 it is moved past the start.
    const offset = (part) => (part > 0 ? 1 - part : 1.1);
    vars(arc, { '--o': offset(was) });
    if (was !== share) when(() => vars(arc, { '--o': offset(share) }));
    return svg;
  }

  const pause = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M7.5 5v10M12.5 5v10"></path></svg>',
  );

  const flag = kit.drawing(
    '<svg aria-hidden="true" width="14" height="14" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 17V3.5M5.5 4h9l-2.2 3 2.2 3h-9"></path></svg>',
  );
  const isLate = (goal) => goal.state === 'late' || goal.state === 'over-date';
  // How late it is stands on the goal's own sheet, and here only for a screen reader: the dates say it to the eye.
  function wanted(goal) {
    if (!goal.target) return null;
    const off = isLate(goal) && goal.off > 0 && h('span.sr', `, ${apart(goal.off)} late`);
    return h(`span.gl-wanted${isLate(goal) ? '.gl-behind' : ''}`, flag(), h('span', h('i', 'Wanted '), fullDate(goal.target)), off);
  }
  const whyNoRoom = () => (data.budget == null ? 'No budget to save from' : 'Other goals take the whole budget');

  // What the dates do not say of a goal, in a word or two.
  function pill(goal) {
    const tag = (cls, ...words_) => h(`span.gl-pill.${cls}`, ...words_);
    return {
      bought: () => tag('gl-good', icons.tick(), 'Bought'),
      done: () => tag('gl-good', icons.tick(), 'All saved'),
      paused: () => tag('gl-quiet', pause(), 'Paused'),
      'no-room': () => tag('gl-quiet', 'No room'),
    }[goal.state]?.();
  }
  // Extra holds all that a goal still needs.
  const covered = () => h('span.gl-pill.gl-ready', 'Extra covers it');

  budget.goals = {
    data: () => data,
    goal: (id) => data?.goals.find((one) => one.id === id),
    load,
    get,
    press,
    settle: () => tries.check(),
    drop: tries.drop,
    owe: tries.owe,
    refuse,
    trying: (tell) => [tries.open(), tries.state.next].some((one) => one?.key === tell),
    mark,
    unsaid,
    storedSaid,
    say,
    money,
    date,
    fullDate,
    unit,
    count,
    apart,
    pct,
    finishFor,
    finishWith,
    lateBy,
    amountFor,
    typed,
    keeps,
    givenBack,
    savingSaid,
    priceOver,
    person,
    category,
    catTile,
    even,
    ring,
    pill,
    covered,
    wanted,
    isLate,
    far,
    whyNoRoom,
    owners,
    week,
    // The page's own: reading without the week, what its last read failed with, and being told of a new answer.
    read,
    failure: () => failed,
    on: (tell) => listeners.push(tell),
  };
}
