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
//                              field. A POST carries body.token, or a new one when the caller gives none. After a
//                              failure the caller calls load(): the save may have held with its answer lost.
//   token()                    a new token. A retry counts once only with the token of the first try, so whoever
//                              offers Retry keeps it, and only as long as what was typed stands.
//   money(amount, whole, currency)   date(day, long)   unit()   count(periods)   pct(share)
//   finishFor(amount, remaining) -> { periods, date }          amountFor(date, remaining) -> amount
//   finishWith(goal, add) -> { periods, date } with that much more saved, null where the page cannot tell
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
    try {
      return await timed(api(method, `/api/goals${path}`, sent), SAVE_LIMIT);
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
  const date = (of, long = false) =>
    day(of, Math.abs(daysBetween(data.today, of)) < 330 ? { day: 'numeric', month: long ? 'long' : 'short' } : { month: 'short', year: 'numeric' });
  const unit = () => ({ day: 'day', week: 'wk', month: 'mo' })[data.every];
  // So many periods: days are the one unit whose short word has a plural.
  const count = (periods) => `${periods} ${data.every === 'day' && periods !== 1 ? 'days' : unit()}`;
  const pct = (share) => `${Math.round(share * 100)}%`;

  // The server's sums, so that no figure jumps after a save: what completes in which period, and that period's first day.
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
  // How many periods after the first one the period holding a day comes.
  function periodOf(of) {
    const [second] = data.then;
    if (of < second) return 0;
    if (data.every !== 'month') return 1 + Math.floor(daysBetween(second, of) / (data.every === 'week' ? 7 : 1));
    const [year, month] = parts(second);
    const [toYear, toMonth] = parts(of);
    const early = of < monthDay(toYear, toMonth, startDay()) ? 1 : 0;
    return 1 + (toYear - year) * 12 + toMonth - month - early;
  }

  function finishFor(amount, remaining) {
    if (!(amount > 0) || !(remaining > 0)) return { periods: 0, date: '' };
    const periods = Math.ceil(remaining / amount);
    return { periods, date: periodsOn(periods - 1) };
  }
  // A budget lowered since can leave a goal less than it is set to save, the goals before it taking theirs first:
  // the server then dates it by an amount the page is not given.
  function finishWith(goal, add) {
    let free = data.budget;
    for (const one of data.goals) {
      free -= Math.min(one.saving, Math.max(0, one.price - one.saved));
      if (one.id === goal.id) break;
    }
    const left = goal.price - goal.saved;
    if (!goal.finish || free < 0 || finishFor(goal.saving, left).date !== goal.finish) return null;
    return finishFor(goal.saving, left - add);
  }
  // The amount each period that has it all by a day, in whole units; not cut to any room.
  function amountFor(by, remaining) {
    if (!(remaining > 0)) return 0;
    if (by < data.first) return remaining;
    const whole = 10 ** data.currency.decimals;
    return Math.min(remaining, Math.ceil(Math.ceil(remaining / (periodOf(by) + 1)) / whole) * whole);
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
    // Two years and more of weeks read as years.
    const long = data.every === 'week' && goal.off >= 104;
    const off = long ? `${Math.round(goal.off / 52)} yr` : count(goal.off);
    const state = {
      'on-track': () => tag('gl-on', 'On track'),
      early: () => tag('gl-good', `${off} early`),
      late: () => tag('gl-late', `${off} late`),
      'over-date': () => tag('gl-late.gl-strong', `${off} over`),
      paused: () => tag('gl-quiet', pause(), 'Paused'),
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
    unit,
    count,
    pct,
    finishFor,
    finishWith,
    amountFor,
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
