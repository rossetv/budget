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
//   act(method, path, body)    one save, path as after /api/goals: '', '/3', '/3/moves'. It ends within 6 seconds, with
//                              the answer or with a failure carrying words to show (message) and, for a bad field,
//                              field. A POST carries body.token, or a new one when the caller gives none; one that
//                              got no answer is sent once more with it, so it can take 12. After a failure the
//                              caller calls load(): the save may have held with its answer lost.
//     A body with amounts carries currency, the code they were typed in, which the server refuses once it would
//     read them in another.
//   token()                    a new token. Whatever is sent with one counts once, and the answer to it is what was
//                              stored first. So what is to be added keeps the token of its first try, though it is
//                              changed since, until the server has it.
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
//   person(id)  category(id)  catTile(goal, cls)  ring(key, share, options)  pill(goal) -> elements  owners(goal, size)
{
  const { h, vars, icons, catIcon, face, api, words, cash, day, addDays, daysBetween, Failure } = kit;

  const SAVE_LIMIT = 6000;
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
      if (was && JSON.stringify(was) === JSON.stringify(answer)) return true;
      data = answer;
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
  const token = () => crypto.randomUUID();

  async function act(method, path, body) {
    const sent = method === 'POST' && body ? { ...body, token: body.token || token() } : body;
    const send = () => timed(api(method, `/api/goals${path}`, sent), SAVE_LIMIT);
    try {
      return await send().catch((failure) => {
        // No answer says nothing of whether it held, and with its token it counts once however often it goes.
        if (failure.code !== 'offline' || !sent?.token) throw failure;
        return send();
      });
    } catch (failure) {
      failure.message = failure.message_ = (failure.code === 'bad-request' && FIELDS[failure.field]) || words(failure);
      throw failure;
    }
  }

  // ---- figures and dates

  // Amounts are in the minor unit of the person's currency, a dormant goal's in its own, which its row names.
  const money = (amount, whole = false, currency = data.currency) =>
    cash(amount, currency, whole || amount % 10 ** currency.decimals === 0);
  // Near days by the day; one most of a year or more away by its month.
  const date = (of, long = false) => {
    if (!of) return '–';
    const near = Math.abs(daysBetween(data.today, of)) < 330;
    return day(of, near ? { day: 'numeric', month: long ? 'long' : 'short' } : { month: 'short', year: 'numeric' });
  };
  // The day itself however far off, for one a person picked.
  const fullDate = (of) =>
    Math.abs(daysBetween(data.today, of)) < 330 ? date(of) : day(of, { day: 'numeric', month: 'short', year: 'numeric' });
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
  function typed(amount) {
    if (!data.own) return amount;
    const [num, den] = ratio();
    return rounded(amount, den, num);
  }
  const MOST_PRICE = 1e12; // the most the server takes, in the budget's currency
  const priceOver = (price) => (typed(price) > MOST_PRICE ? shown(MOST_PRICE) : 0);
  function savingSaid(goal, asked) {
    const when = date(data.first);
    if (!goal.saving) return asked ? 'No room' : `Stops ${when}`;
    // A unit apart is only the rate's rounding.
    const less = typed(asked) - (goal.own || goal).saving > 1;
    return `${less ? 'Up to ' : ''}${money(goal.saving)} a ${data.every} from ${when}`;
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
    vars(arc, { '--o': 1 - was });
    if (was !== share) when(() => vars(arc, { '--o': 1 - share }));
    return svg;
  }

  const pause = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M7.5 5v10M12.5 5v10"></path></svg>',
  );

  // A goal's state in a word or two, as one or two pills.
  function pill(goal) {
    const tag = (cls, ...words_) => h(`span.gl-pill.${cls}`, ...words_);
    if (goal.state === 'bought') return [tag('gl-good', icons.tick(), 'Bought')];
    if (goal.state === 'done') return [tag('gl-good', icons.tick(), 'Done')];
    // Extra could pay for it today: said beside how it is going, never instead of it.
    const ready = goal.ready ? [tag('gl-ready', 'Ready')] : [];
    const off = apart(goal.off);
    const state = {
      'on-track': () => tag('gl-on', 'On track'),
      early: () => tag('gl-good', `${off} early`),
      late: () => tag('gl-late', `${off} late`),
      'over-date': () => tag('gl-late.gl-strong', `${off} over`),
      paused: () => tag('gl-quiet', pause(), 'Paused'),
      'no-room': () => tag('gl-quiet', 'No room'),
      'no-plan': () => (ready.length || goal.dormant ? null : tag('gl-quiet', 'No plan')),
    }[goal.state];
    return [state?.(), ...ready].filter(Boolean);
  }

  budget.goals = {
    data: () => data,
    goal: (id) => data?.goals.find((one) => one.id === id),
    load,
    act,
    token,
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
    savingSaid,
    priceOver,
    person,
    category,
    catTile,
    ring,
    pill,
    owners,
    // The page's own: reading without the week, what its last read failed with, and being told of a new answer.
    read,
    failure: () => failed,
    on: (tell) => listeners.push(tell),
  };
}
