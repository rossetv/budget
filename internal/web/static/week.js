'use strict';
// The budget's period, a day, a week or a month: the coloured part with the balance, the list of purchases,
// earlier periods and asking for fresh figures.
{
  const { $, $$, h, vars, icons, calm, wait, move, fold, spring, POP, money, addDays, daysBetween } = kit;
  const { day, weekday, yearOf, clock, localDay, setZone, both, capital, face, api, words, toast, periodOf, sky } = kit;

  // ---- the parts of the page

  const draw = (shapes, width = 1.9) =>
    kit.drawing(
      `<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round">${shapes}</svg>`,
    );
  // For the menu and the list's header, and the screens they lead to.
  Object.assign(icons, {
    search: draw('<circle cx="9" cy="9" r="5.6"></circle><path d="m13.4 13.4 4 4"></path>', 2),
    trends: draw('<path d="M4.5 16.5V9.5M10 16.5V3.5M15.5 16.5v-5.5"></path>', 2),
    regular: draw('<path d="M4 10a6 6 0 0 1 10.6-3.8L16 7.6M16 3.8v3.8h-3.8M16 10a6 6 0 0 1-10.6 3.8L4 12.4M4 16.2v-3.8h3.8"></path>', 1.8),
    limits: draw('<path d="M3.5 5h13M3.5 10h8M3.5 15h11"></path>', 2),
    rules: draw('<path d="M3.5 6h9M10 3.2 12.8 6 10 8.8M3.5 14h13"></path>', 1.9),
    flag: draw('<path d="M5.5 17V3.5M5.5 4h9l-2.2 3 2.2 3h-9"></path>', 1.8),
  });

  const bold = (text) => ({ strong: text });
  const ring = kit.drawing(
    '<svg class="ring" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="12" pathLength="1"></circle><path d="m10.5 16.5 3.8 3.8 7.4-8" pathLength="1"></path></svg>',
  )();
  const title = h('h1');
  const age = h('button.sync', { onclick: () => refresh(true) });
  const big = h('.big');
  const corner = h('.acct');
  const cap = h('.cap', h('.capbg'), ring, title, age, big, corner);
  new ResizeObserver(() => cap.classList.toggle('wraps', age.offsetHeight > 30)).observe(age);
  const say = h('p.say', { 'aria-live': 'polite' });
  const bar = h('.bar', { 'aria-hidden': 'true' }, h('i'), h('i'), h('i.due'));
  const split = h('dl.split');
  // With no budget, the admin is led to where one is set.
  const setIt = h('button.setit', { hidden: true, onclick: () => budget.push('budgets') }, h('span', 'Set a budget'), icons.arrow());
  const foot = h('.foot', bar, split);
  const hero = h('header.hero', sky(), h('.stay', say, setIt, foot));
  const notice = h('.notice');
  const earlier = h('button', { onclick: () => step(1) }, icons.arrow());
  const later = h('button', { onclick: () => step(-1) }, icons.arrow());
  const which = h('h2');
  const steps = h('.step', earlier, which, later);
  const lookup = h('button.lookup', { 'aria-label': 'Search', onclick: () => view.page && budget.push('search') }, icons.search());
  const listtop = h('.listtop', steps, lookup);
  // Said where a person's own currency gives way to the bank's.
  const norate = h('p.norate', { hidden: true });
  const edge = h('p.edge', 'This is as far back as you can see');
  const pager = h('.pager');
  const paper = h('.paper', notice, listtop, norate, edge, pager);
  const week = h('.week.blank', { 'data-tone': 'ok' }, cap, hero, paper);
  const first = h('.first', { 'data-tone': 'ok' });
  const home = h('.screen', { id: 'home' }, week, first);
  const pill = h('button.now', {
    onclick: () => {
      turn(0);
      home.focus({ preventScroll: true });
    },
  });
  const app = $('#app');
  app.prepend(home, pill);

  const BAR = 68;
  const wide = () => app.clientWidth >= 760 && app.clientHeight >= 560;

  // ---- what the server said

  // What is shown: the last answer for this period, how many periods back, and what is moving.
  const view = { page: null, ago: 0, busy: false, slide: null, settle: null, held: false };
  const earlierPeriods = new Map();
  const asking = new Map();
  const gone = new Set();
  // The earlier periods whose last read failed.
  const broken = new Set();
  let answers = 0;
  let tries = 0;
  let stuck = false;
  let heard = { steady: 0, clock: 0 };

  const me = () => view.page.people.find((person) => person.id === view.page.me);
  const admin = () => view.page.people.find((person) => person.admin);
  const buyer = (id) => view.page.people.find((person) => person.id === id) || admin();
  // The bank asked, or the banks, whose accounts count.
  const checking = () => (view.page.banks.length > 1 ? 'your banks' : view.page.banks[0] || 'the bank');
  const periodAt = (ago) => (ago ? earlierPeriods.get(ago)?.period : view.page.period);
  // Read, but with no balance yet, is 'pending': the page waits for the next update as when it is stuck.
  const kindOf = (page) =>
    page.period
      ? 'period'
      : page.state === 'live'
        ? 'pending'
        : page.state === 'loading'
          ? 'loading'
          : 'first';
  const named = (period) => periodOf(period?.every);
  // Each period is in the currency of its own answer: an earlier one can be in the account's while this one
  // is translated, when no rate was known for it.
  const answerAt = (ago) => (ago ? earlierPeriods.get(ago) || view.page : view.page);
  const cash = (amount, whole, ago = view.ago) => kit.cash(amount, answerAt(ago).currency, whole);
  // A budget is written without decimals when it has none.
  const round = (amount) => kit.wholeCash(amount, answerAt(view.ago).currency);

  // An earlier period not read yet is drawn by stepping back from the nearest one known. Its days can be
  // other than guessed when the budget changed then; the answer puts them right.
  function guess(ago) {
    let from = ago - 1;
    while (from > 0 && !periodAt(from)) from--;
    const known = periodAt(from);
    let { first, last } = known;
    for (let i = from; i < ago; i++) {
      last = addDays(first, -1);
      first = known.every === 'day' ? last : known.every === 'month' ? monthBefore(first) : addDays(last, -6);
    }
    return {
      ...known,
      ago,
      first,
      last,
      next: addDays(last, 1),
      spent: 0,
      leftOver: null,
      now: null,
      days: [],
    };
  }
  // The same day a month earlier, or the last day of that month when it is shorter.
  function monthBefore(date) {
    const [y, m, d] = date.split('-').map(Number);
    const days = new Date(Date.UTC(y, m - 1, 0)).getUTCDate();
    return new Date(Date.UTC(y, m - 2, Math.min(d, days))).toISOString().slice(0, 10);
  }

  function take(page) {
    view.page = page;
    setZone(page.timeZone);
    answers++;
    heard = { steady: performance.now(), clock: Date.now() };
    for (const known of earlierPeriods.values()) known.old = true;
  }

  // Some devices stop the steady clock while they sleep. The longer of the two counts, so that old
  // figures never look fresh.
  const seconds = () =>
    view.page.ageSeconds + Math.max(performance.now() - heard.steady, Date.now() - heard.clock, 0) / 1000;

  // The time the bank may be asked again, with its day when that is not today, until it has passed.
  // Without a read to count from, the device's clock is all there is.
  function nextTry() {
    const { updated, nextTry: next, today } = view.page;
    if (!next) return '';
    const left = Date.parse(next) - (updated ? Date.parse(updated) + seconds() * 1000 : Date.now());
    if (left <= 0) return '';
    const date = localDay(next);
    return daysBetween(today, date) > 0 ? `${clock(next)} ${on(date)}` : clock(next);
  }

  // Reads an earlier period, once for every answer about this one.
  function load(ago) {
    const known = earlierPeriods.get(ago);
    // An answer without a rate is not kept: the rates arrive later, and it would stay in euros till then.
    if (ago < 1 || ago > view.page.oldest || (known && !known.old && !known.rate?.why)) return;
    const key = `${answers}/${ago}`;
    if (asking.has(key)) return;
    const written = kit.written();
    let overtaken = false;
    const asked = api('GET', `/api/period?ago=${ago}`)
      .then((answer) => {
        if (!key.startsWith(`${answers}/`)) return;
        // The copy there is stays until it is read again, where this one was asked before something was written.
        overtaken = known && written !== kit.written();
        if (overtaken) return;
        if (!answer.period) throw new kit.Failure('internal');
        broken.delete(ago);
        const changed =
          JSON.stringify([answer.period, answer.rate, answer.currency]) !==
          JSON.stringify([known?.period, known?.rate, known?.currency]);
        earlierPeriods.set(ago, { period: answer.period, rate: answer.rate, currency: answer.currency });
        if (changed) arrive(ago, !!known);
      })
      .catch((failure) => {
        if (!key.startsWith(`${answers}/`)) return;
        // The look-back has become shorter, or older periods are gone: this answer says how far it goes now.
        if (['out-of-reach', 'not-found'].includes(failure.code) && !gone.has(ago)) {
          gone.add(ago);
          return reread();
        }
        if (known) return;
        broken.add(ago);
        for (const list of listsOf(ago)) list.replaceChildren(failed(ago));
        if (ago === view.ago) paint();
      })
      .finally(() => {
        asking.delete(key);
        if (overtaken) load(ago);
      });
    asking.set(key, asked);
  }
  const listsOf = (ago) => $$(':scope>.list', pager).filter((list) => list.ago === ago);

  function arrive(ago, known) {
    if (known && ago === view.ago) {
      return whenStill(() => {
        relist();
        paint();
      });
    }
    for (const list of listsOf(ago)) list.replaceChildren(...sections(ago));
    if (ago !== view.ago) return;
    paint();
    if (!view.slide) enter();
  }

  // ---- a number whose digits roll to their new value

  // How wide each character is, in em, measured when first needed: a currency can bring any symbol.
  const digit = {};
  const pen = document.createElement('canvas').getContext('2d');
  function measure(c) {
    pen.font = '600 100px "Space Grotesk",ui-rounded,system-ui,sans-serif';
    return (digit[c] = +(pen.measureText(c).width / 100).toFixed(3));
  }
  const widthOf = (c, tight) => (digit[c] ?? measure(c)) - tight + 'em';

  // The class gives the size for the characters' number; where the panel is narrower than that needs, the
  // size is the one that fits, set at once from the value it is going to hold, so that it never moves while
  // the digits roll.
  function fitBig() {
    big.style.fontSize = '';
    if (!big.value) return;
    const [, whole, decimals = ''] = /^(.*?)(?:\.(\d+))?$/.exec(big.value);
    const em = (text, tight) => [...text].reduce((sum, c) => sum + (digit[c] ?? measure(c)) - tight, 0);
    const wide = em(whole, 0.02) + (decimals ? 0.5 * em('.' + decimals, 0.02) : 0);
    const style = getComputedStyle(big);
    const room = big.parentElement.clientWidth - 2 * parseFloat(style.left);
    const size = parseFloat(style.fontSize);
    if (room > 0 && size * wide > room) big.style.fontSize = Math.floor((room / wide) * 10) / 10 + 'px';
  }

  // Puts characters in a box. Each is [key, character, turn]: the same key keeps its element and rolls.
  function put(box, chars, tight, still) {
    const was = new Map([...box.children].filter((s) => !s.dead).map((s) => [s.key, s]));
    const made = [];
    const next = [];
    let before = null;
    for (const [key, c, turn] of chars) {
      let s = was.get(key);
      was.delete(key);
      if (!s) {
        if (/\d/.test(c)) {
          s = h(
            's.d',
            h(
              'i',
              [...'0123456789'].map((n) => h('u', n)),
            ),
          );
          vars(s, { '--n': 0 });
        } else s = h('s', c);
        s.key = key;
        vars(s, { width: 0, opacity: 0 });
        box.insertBefore(s, before ? before.nextSibling : box.firstChild);
        made.push(s);
      }
      vars(s, { '--k': turn });
      s.char = c;
      next.push(() => vars(s, { width: widthOf(c, tight), opacity: 1, ...(/\d/.test(c) && { '--n': c }) }));
      before = s;
    }
    if (made.length) made[0].offsetWidth;
    for (const show of next) show();
    for (const s of was.values()) {
      s.dead = true;
      if (still) s.remove();
      else {
        vars(s, { width: 0, opacity: 0 });
        setTimeout(() => s.remove(), 600);
      }
    }
  }

  // value is an amount as written, such as −€1,234.56, ¥5,400 or CHF 12.50.
  function roll(el, value, still) {
    if (!el.firstChild) {
      el.append(h('span.sr', { 'aria-hidden': 'true' }), h('span.num', { 'aria-hidden': 'true' }, h('span.a'), h('small')));
      el.setAttribute('role', 'img');
    }
    const num = $('.num', el);
    const [, whole, decimals = ''] = /^(.*?)(?:\.(\d+))?$/.exec(value);
    const tight = el === big ? 0.02 : 0;
    $('.sr', el).textContent = value;
    el.setAttribute('aria-label', value);
    el.value = value;
    num.classList.toggle('still', !!still || calm());
    const isStill = num.classList.contains('still');
    // Digits and commas are known by their place from the right, so that they roll; the rest, such as the
    // currency's symbol or the minus, by its place from the left and by itself, so a sign change swaps it.
    const key = (c, i, right) => (/\d/.test(c) ? 'i' + right : c === ',' ? 'c' + right : 's' + i + c);
    const chars = [...whole].map((c, i, all) => [
      key(c, i, all.length - i),
      c,
      Math.max(0, 5 - (all.length - i)),
    ]);
    put($('.a', num), chars, tight, isStill);
    put(
      $('small', num),
      decimals ? [['dot', '.', 4], ...[...decimals].map((c, i) => [`d${i}`, c, 5 + i])] : [],
      tight,
      isStill,
    );
    if (el === big) fitBig();
    if (isStill) {
      num.offsetWidth;
      num.classList.remove('still');
    }
  }

  // Text that gives way to other text. A part is a string or bold().
  function text(el, parts, x = 0, y = 6, still) {
    const key = JSON.stringify(parts);
    if (el.said === key) return;
    const isFirst = el.said === undefined;
    el.said = key;
    $$(':scope>.was', el).forEach((s) => s.remove());
    const was = $(':scope>span', el);
    const next = h(
      'span',
      [parts].flat().map((part) => (part.strong ? h('b', part.strong) : part)),
    );
    if (was) {
      was.className = 'was';
      was.setAttribute('aria-hidden', 'true');
      if (still || calm()) was.remove();
      else {
        move(was, [{ opacity: 1 }, { opacity: 0, transform: `translate(${-x}px,${-y}px)` }], {
          duration: 190,
          easing: 'ease-out',
          fill: 'both',
        }).onfinish = () => was.remove();
      }
    }
    el.append(next);
    if (!isFirst && !still) {
      move(
        next,
        [
          { opacity: 0, transform: `translate(${x}px,${y}px)` },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: 460,
          delay: 70,
        },
      );
    }
  }

  // ---- words

  const isMonth = ({ first, last }) => first.endsWith('-01') && addDays(last, 1).endsWith('-01');

  // A period by its days: "7 to 13 Dec", "November", "Thursday 17 Dec".
  function span({ first, last }) {
    if (first === last)
      return day(first, {
        weekday: 'long',
        day: 'numeric',
        month: 'short',
        ...yearOf(first, view.page.today),
      });
    if (isMonth({ first, last })) return day(first, { month: 'long', ...yearOf(first, view.page.today) });
    const sameMonth = first.slice(0, 7) === last.slice(0, 7);
    const short = { day: 'numeric', month: 'short' };
    const from = sameMonth ? day(first, { day: 'numeric' }) : day(first, short);
    return `${from} to ${day(last, { ...short, ...yearOf(last, view.page.today) })}`;
  }
  const spentIn = (period) =>
    `Spent ${period.first === period.last ? 'on ' : isMonth(period) ? 'in ' : ''}${span(period)}`;

  // "today", "tomorrow", a weekday up to six days off, and further off the date. The first day of a
  // month is named by its date, as a weekday would not say which month.
  function dayCalled(date, every) {
    const ahead = daysBetween(view.page.today, date);
    if (ahead <= 0) return 'today';
    if (ahead === 1) return 'tomorrow';
    if (ahead <= 6 && every !== 'month') return weekday(date);
    return day(date, { day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });
  }
  // The last day something can come on, that day included.
  function byDay(date) {
    const ahead = daysBetween(view.page.today, date);
    if (ahead <= 0) return 'today';
    if (ahead === 1) return 'by tomorrow';
    if (ahead <= 6) return `by ${weekday(date)}`;
    return `by ${day(date, { day: 'numeric', month: 'short', ...yearOf(date, view.page.today) })}`;
  }
  const on = (date, every) => (daysBetween(view.page.today, date) <= 1 ? '' : 'on ') + dayCalled(date, every);

  // "today", "yesterday" or the date, for when the figures are from
  function when(time) {
    const date = localDay(time);
    const ago = daysBetween(date, view.page.today);
    if (ago <= 0) return clock(time);
    const long = { day: 'numeric', month: 'long', ...yearOf(date, view.page.today) };
    return `${ago === 1 ? 'yesterday' : day(date, long)} at ${clock(time)}`;
  }

  function oldness(s) {
    const count = (n, unit) => `${n} ${unit}${n === 1 ? '' : 's'}`;
    if (s < 3600) return count(Math.max(1, Math.floor(s / 60)), 'minute');
    if (s < 48 * 3600) return count(Math.floor(s / 3600), 'hour');
    return count(Math.floor(s / 86400), 'day');
  }

  const isLate = () => seconds() >= 3 * 3600;
  // An earlier period is on show: not while the home is on a view of what there is now.
  const isPast = () => view.ago > 0 && !window.budget?.deck?.away;
  // A finger is told to pull the page down. A mouse is shown that the line itself can be clicked.
  const byFinger = () => matchMedia('(pointer: coarse)').matches;
  // Whether the figures are old enough, or missing, for the person to ask for them.
  const toAsk = () => !view.busy && !nextTry() && (!view.page.updated || isLate());
  function ageWords() {
    if (view.busy) return `Checking ${checking()}…`;
    const next = nextTry();
    const pull = byFinger() ? ', pull down to refresh' : '';
    if (!view.page.updated) return next ? `Next update after ${next}` : `Nothing yet${pull}`;
    if (next) return `${oldness(seconds())} old, next update after ${next}`;
    if (isLate()) return `${oldness(seconds())} old${pull}`;
    return seconds() < 60 ? 'Updated just now' : `Updated ${oldness(seconds())} ago`;
  }

  function pastWords(period) {
    const said = named(period);
    if (period.budget === null) return period.topUp ? said.noTopUp : said.noBudget;
    if (period.leftOver === 0) return period.saving ? 'Everything but what was saved was spent' : said.allSpent;
    if (period.leftOver < 0) return [bold(cash(-period.leftOver, false, period.ago)), said.overspent];
    return [bold(cash(period.leftOver, false, period.ago)), ' was left over'];
  }

  // A budget that is awaited, or that there is none of, leaves only what the bank holds to speak of.
  const hasBudget = (period) => period.budget !== null && !period.now?.expected;

  // Where the household's money stands, for every page that says it. All of the balance but what goals hold can
  // be spent: what is left of the budget, and Extra. free is that, once what is still to come is taken off it, and
  // short what is missing for it. over is what was spent beyond the budget.
  function spending(period = view.page.period, coming = period.stillToCome?.amount || 0, left = period.now.budgetLeft, extra = period.now.extra) {
    const after = left + extra - coming;
    const over = hasBudget(period) ? Math.max(0, period.spent - period.budget) : 0;
    return { left, extra, coming, over, paidFromExtra: over > 0 && extra > 0, free: Math.max(0, after), short: Math.max(0, -after) };
  }

  // The rows the balance is made of, which add up to it. Home and Regular payments say them alike.
  function partsOf(period, s = spending(period)) {
    const { now, budget } = period;
    const money = (amount) => cash(amount, false, 0);
    const label = named(period).budget;
    const rows = [];
    if (hasBudget(period)) {
      const whole = kit.wholeCash(budget, view.page.currency);
      if (s.over > 0) rows.push({ name: 'budget.drained', label, amount: money(s.over), of: `over ${whole}` });
      else if (s.left <= 0 && period.spent >= budget) rows.push({ name: 'budget.drained', label, amount: whole, of: 'used up' });
      else rows.push({ name: 'budget', label, amount: money(s.left), of: `of ${whole}` });
    }
    if (hasBudget(period) || now.expected) {
      if (s.extra) rows.push({ name: 'extra', label: s.extra > 0 ? 'Extra, on top of the budget' : 'Extra', amount: money(s.extra) });
    } else if (now.saved > 0) rows.push({ name: 'extra', label: 'Outside goals', amount: money(s.extra) });
    if (now.saved > 0) rows.push({ name: 'saved', label: 'In goals', amount: money(now.saved), press: () => window.budget.push('goals') });
    // A bank that gives only its booked balance has yet to take off what is pending.
    if (now.pending) rows.push({ name: 'pending', label: 'Pending', amount: money(now.pending) });
    return rows;
  }

  // The day a budget is due: "today", a weekday within a week of today, or the date.
  function dueDay({ on: date }) {
    const gap = Math.abs(daysBetween(view.page.today, date));
    if (gap === 0) return 'today';
    if (gap <= 6) return weekday(date);
    return day(date, { day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });
  }

  // Only a budget matched with a transfer speaks of a top-up.
  function paceWords(period) {
    const s = spending(period);
    const { kind, amount } = period.now.pace || {};
    const unit = period.every;
    const said = named(period);
    // A budget that ends in the middle of a period is followed by another, of its own length.
    const after = period.nextEvery || unit;
    const next = dayCalled(period.next, after);
    const topUp = period.nextEvery ? period.nextTopUp : period.topUp;
    // Going over the budget comes first, and with it what pays for it. One just used up is said by its row.
    const gone = s.over > 0 ? [bold(cash(s.over)), said.over, ...(s.paidFromExtra ? [', paid from Extra'] : [])] : null;
    if (kind === 'spent') {
      // What goals hold is still in the bank, so it has not been spent.
      const spent = s.over > 0 ? gone : [period.now.saved > 0 ? 'Everything but what is saved is spent' : 'Everything is spent'];
      if (topUp) return [...spent, `. The next top-up is ${on(period.next, after)}`];
      return after === 'day' ? spent : [...spent, `. The new ${after} starts ${on(period.next, after)}`];
    }
    if (s.short > 0) return ['Short by ', bold(cash(s.short))];
    if (kind === 'runs-out') {
      const { runsOut, daysBefore } = period.now.pace;
      if (gone) return [...gone, '. The money runs out ', bold(on(runsOut)), ' at this pace'];
      const days = `${daysBefore} ${daysBefore === 1 ? 'day' : 'days'} before`;
      const topUpDay = /\d/.test(next) ? `the top-up on ${next}` : `${next}’s top-up`;
      const before = topUp ? `${days} ${topUpDay}` : `${days} the new ${after} starts`;
      return ['At this pace, the money runs out ', bold(on(runsOut)), `, ${before}`];
    }
    if (kind === 'use-extra') {
      if (s.over > 0) return [...gone, '. At this pace, about ', bold(cash(s.over + amount, true)), ` over ${byDay(period.last)}`];
      const lead = gone ? [...gone, '. At this pace'] : ['At this pace'];
      return [...lead, ', you’ll use about ', bold(cash(amount, true)), ` of Extra ${byDay(period.last)}`];
    }
    if (gone) return gone;
    if (kind === 'new-period') return said.started;
    if (kind !== 'left') return '';
    return ['At this pace, about ', bold(cash(amount, true)), ` will be left ${on(period.last)}${period.now.saved > 0 ? ', besides goals' : ''}`];
  }

  const isOld = () => view.page?.state === 'disconnected';
  // A bank whose access has ended leaves the figures old, while another that counts can still be asked.
  const canAsk = (page = view.page) =>
    page.state !== 'disconnected' ||
    page.banks.some(
      (bank) => !page.access.some((ended) => ended.ended && ended.counts && ended.bank === bank),
    );
  const SKIN = { ok: '#1d3fd1', fast: '#b5360b', old: '#4a5160', past: '#22306b' };
  function toneOf(period) {
    if (view.ago) return 'past';
    if (isOld()) return 'old';
    if (period.now.expected?.late) return 'fast';
    if (hasBudget(period) && spending(period).short > 0) return 'fast';
    return ['spent', 'runs-out'].includes(period.now.pace?.kind) ? 'fast' : 'ok';
  }
  function tint(tone) {
    $('meta[name=theme-color]').content = SKIN[tone];
  }

  // ---- the coloured part: everything in it moves to its new state in place

  let collapse = 1;
  function scrolled() {
    const p = wide() ? 0 : Math.min(1, Math.max(0, home.scrollTop / collapse));
    vars(cap, { '--p': p.toFixed(4) });
    const was = cap.classList.contains('tight');
    if (cap.classList.toggle('tight', p >= 1) !== was) window.budget?.piggy?.moved();
  }
  function fit() {
    collapse = Math.max(1, hero.offsetHeight - 28 - BAR);
    scrolled();
  }
  home.addEventListener('scroll', scrolled, { passive: true });
  addEventListener('resize', fit);

  // The shares of the bar. The whole is what the period began with: its budget and the extra from before. What is
  // still to come is cut from the end of what is left, and past that from Extra, so it never grows past its whole.
  // An earlier period's whole is its budget: what was left over, and at the far end what went over it.
  function shares(period, s = !view.ago && spending(period)) {
    const budget = period.budget || 0;
    const parts = (whole, free, extra, due, at) => {
      const part = (amount) => (whole > 0 ? (amount / whole) * 100 : 0);
      return { free: part(free), extra: part(extra), due: part(due), at: part(at) };
    };
    if (!s) {
      const over = Math.max(0, period.spent - budget);
      return parts(budget + over, Math.max(0, period.leftOver ?? 0), over, 0, budget);
    }
    // Goals can take the whole of a budget, and what is then spent of it is still over it.
    const budgeted = budget > 0 || (period.budget !== null && !!period.saving);
    const begun = budget + Math.max(0, s.extra + (budgeted ? Math.max(0, period.spent - budget) : 0));
    const left = Math.max(0, s.left);
    const extra = Math.max(0, s.extra);
    const owed = Math.min(s.coming, left + extra);
    const free = left - Math.min(owed, left);
    return parts(begun, free, extra - Math.max(0, owed - left), owed, free + owed);
  }
  function fillBar(el, { free, extra, due, at }) {
    el.classList.toggle('two', free > 0 && extra + due > 0);
    vars(el.children[0], { '--v': `${free}%` });
    vars(el.children[1], { '--l': `${at}%`, '--v': `${extra}%` });
    vars(el.children[2], { '--l': `${free}%`, '--v': `${due}%` });
  }

  // The rows under the bar: each has a name, a label, an amount, and what follows it. A row that stays keeps its
  // element, so that its figure rolls.
  function rowsOfSplit(rows, still) {
    const key = rows.map((row) => row.name).join();
    if (split.key !== key) {
      const had = new Map([...split.children].map((el) => [el.name, el]));
      split.key = key;
      split.replaceChildren(
        ...rows.map(({ name, press }) => {
          const kept = had.get(name);
          if (kept) return kept;
          const label = press ? h('button.golabel', { onclick: press }, h('span'), icons.arrow()) : h('span');
          const el = h(`div.${name}`, h('dt', label), h('dd', h('span.n'), h('span.of')));
          el.name = name;
          if (!still) move(el, [{ opacity: 0, transform: 'translateY(8px)' }, { opacity: 1, transform: 'none' }], { delay: 80 });
          return el;
        }),
      );
    }
    rows.forEach(({ label, amount, of = '' }, i) => {
      const el = split.children[i];
      $('dt span', el).textContent = label;
      if (amount) roll($('.n', el), amount, still);
      $('.of', el).textContent = of;
    });
  }

  // Whether a row's figures are too long to stand beside its label on a phone.
  const isTight = (rows, most = 34) => rows.some(({ label, amount, of }) => (label + amount + (of || '')).length > (of ? most : most + 3));

  // First the balance, part by part. Under the line, what comes in or goes out of it.
  function rowsOf(w, past) {
    const said = named(w);
    if (past) return [{ name: 'whole', label: said.pastBudget, amount: round(w.budget || 0) }];
    const { now } = w;
    const parts = partsOf(w);
    const rows = [];
    if (now.expected) {
      const { amount, late } = now.expected;
      rows.push({ name: late ? 'awaited.late' : 'awaited', label: said.budget, amount: cash(amount), of: `${late ? 'was due' : 'due'} ${dueDay(now.expected)}` });
    }
    if (w.budget === null && !now.expected) rows.push({ name: 'bare', label: said.spent, amount: cash(w.spent) });
    if (w.stillToCome) {
      const { amount, by } = w.stillToCome;
      rows.push({ name: 'coming', label: `Still to come ${byDay(by)}`, amount: cash(amount), press: () => budget.push('regular') });
    }
    if (now.nextBudget !== undefined) {
      // A budget that ends in the middle of a period is followed by one of another length.
      const unit = w.nextEvery || w.every;
      rows.push({ name: 'awaited.next', label: unit === 'day' ? 'Tomorrow’s budget' : `Next ${unit}’s budget`, amount: cash(now.nextBudget) });
    }
    if (parts.length && rows.length) rows[0].name += '.apart';
    return [...parts, ...rows];
  }

  // still changes at once; dir is where another period comes from.
  function paint(still, dir = 0) {
    const { page, ago } = view;
    const known = periodAt(ago);
    const past = ago > 0;
    const w = known || guess(ago);
    const said = named(page.period);
    const top = paper.getBoundingClientRect().top;
    const tone = toneOf(w);
    view.tone = tone;
    week.dataset.tone = budget.deck?.away ? 'ok' : tone;
    const broke = !known && broken.has(ago);
    const has = !past && hasBudget(w);
    week.classList.toggle('wait', !known && !broke);
    week.classList.toggle('broke', broke);
    week.classList.remove('unread');
    text(
      title,
      past ? spentIn(w) : isOld() ? 'Last known amount' : w.now.booked ? 'Booked balance' : 'Balance',
      dir * -14,
      dir ? 0 : 6,
      still,
    );
    cap.classList.toggle('bare', past || !canAsk());
    sayAge(still);

    const amount = cash(past ? w.spent : w.now.balance);
    const { length } = amount;
    big.className = 'big' + (length > 11 ? ' six' : length > 9 ? ' five' : length > 8 ? ' four' : '') + (length === 8 ? ' long' : '');
    roll(big, amount, still);
    const sentence = !known
      ? ' '
      : past
        ? pastWords(w)
        : isOld()
          ? `Not updated since ${when(page.updated)}. The real amount may be lower.`
          : w.now.expected
            ? ''
            : has
              ? paceWords(w)
              : 'No budget yet';
    // A day has no pace to tell, and then nothing stands between the amount and the bar.
    say.classList.toggle('empty', !sentence);
    text(say, sentence || ' ', 0, 8, still);

    setIt.hidden = past || has || !!w.now.expected || !me().admin;
    foot.hidden = (past && w.budget === null) || broke;
    // With no budget there is nothing to share out, and the line is only the ground the rows stand under.
    bar.classList.toggle('ground', !past && w.budget === null && !w.now.expected);
    fillBar(bar, bar.classList.contains('ground') ? { free: 0, extra: 0, due: 0, at: 0 } : shares(w));
    const rows = rowsOf(w, past);
    rowsOfSplit(rows, still);
    // Longer figures, as in yen or past a thousand, still fit on one line on a phone.
    split.classList.toggle('tight', isTight(rows));
    const { rate } = answerAt(ago);
    norate.hidden = !known || !rate?.why;
    if (rate?.why) norate.textContent = `No ${rate.to.code} rate for ${past ? `that ${said.unit}` : said.now.toLowerCase()}`;

    warn(still);
    steps.hidden = !page.oldest;
    text(which, past ? span(w) : said.now, dir * -26, 0, still);
    earlier.setAttribute('aria-label', said.earlier);
    later.setAttribute('aria-label', said.later);
    earlier.disabled = ago >= page.oldest;
    later.disabled = !ago;
    // The oldest period begins on the tracking start when that is what ends the list.
    const tracked = page.trackFrom && periodAt(page.oldest)?.first === page.trackFrom;
    const since = { day: 'numeric', month: 'long', ...kit.yearOf(page.trackFrom || page.today, page.today) };
    edge.textContent = tracked
      ? `Tracking began on ${day(page.trackFrom, since)}`
      : 'This is as far back as you can see';
    edge.classList.toggle('on', ago >= page.oldest && page.limited);
    if (pill.textContent !== said.back) pill.textContent = said.back;
    pill.classList.toggle('on', ago > 1);
    account();
    budget.deck?.painted();
    fit();
    tint(week.dataset.tone);
    const moved = top - paper.getBoundingClientRect().top;
    if (!still && Math.abs(moved) > 1 && !wide()) {
      move(paper, [{ transform: `translateY(${moved}px)` }, { transform: 'none' }], { duration: 550 });
    }
    budget.piggy?.moved();
  }

  function sayAge(still) {
    week.classList.toggle('busy', view.busy);
    const quiet = isPast() || !canAsk();
    age.hidden = quiet;
    if (quiet) return;
    const now = ageWords();
    text(age, toAsk() && !byFinger() ? [now, icons.regular()] : now, 0, 5, still);
    age.setAttribute('aria-label', `${now}. Refresh`);
    age.classList.toggle('aged', isLate() && !view.busy);
  }
  setInterval(() => {
    if ((view.page?.period || stuck) && !('on' in age.dataset)) sayAge();
  }, 5000);

  // Renews the approval of a bank, through its own page.
  const reconnect = (label, connection, kind = 'main') =>
    h(
      `button.btn.${kind.replace(' ', '.')}`,
      { onclick: (e) => connect(e.currentTarget, { connection }) },
      h('span', label),
    );

  // A bank is named where more than one could be meant.
  const speaksOf = (name) => view.page.banks.length !== 1 || view.page.banks[0] !== name;

  // What needs doing about the banks: one that has to be reconnected, access that ends soon, accounts
  // that can no longer be read and accounts not in the figures yet.
  function warn(still) {
    const { page, ago } = view;
    const isAdmin = me().admin;
    const full = JSON.stringify([
      ago > 0,
      isOld(),
      isAdmin,
      page.access,
      page.unusable,
      page.missing,
      page.state,
      admin().name,
    ]);
    if (notice.key === full) return;
    notice.key = full;
    // An account that can't be read is not in the figures either: the admin is told about it once. While
    // the first figures are still coming, none is in them, and that says nothing.
    const missing =
      page.state === 'loading'
        ? []
        : page.missing.filter((name) => !(isAdmin && page.unusable.includes(name)));
    const lean = (heading, body, button) =>
      h('.warn.lean', h('div', h('b', heading), body && h('p', body)), button);
    const boxes = ago
      ? []
      : [
          ...page.access.map((bank) => {
            const named = (box) => [`${bank.connection} ${box.classList.contains('lean') ? 'lean' : 'full'}`, box];
            if (bank.ended && bank.counts && isOld()) {
              return named(
                h(
                  '.warn',
                  h('.small', icons.link()),
                  h('div', h('h2', `${capital(bank.bank)} needs reconnecting`), h('p', reconnectWords())),
                  isAdmin && reconnect(`Reconnect ${bank.bank}`, bank.connection),
                ),
              );
            }
            if (!isAdmin) return null;
            const again = 'Approving it again takes about a minute';
            if (bank.ended) {
              return named(
                lean(`${capital(bank.bank)} needs reconnecting`, again, reconnect('Reconnect', bank.connection)),
              );
            }
            const n = bank.daysLeft;
            const ends = n <= 0 ? 'today' : n === 1 ? 'tomorrow' : `in ${n} days`;
            const which = speaksOf(bank.bank) ? ` to ${bank.bank}` : '';
            return named(lean(`Access${which} ends ${ends}`, again, reconnect('Renew', bank.connection)));
          }),
          isAdmin &&
            page.unusable.length > 0 && [
              'unusable',
              lean(
                `${both(page.unusable)} can’t be read any more`,
                'Choose again which accounts count',
                h('button.btn.main', { onclick: () => budget.push('settings') }, h('span', 'Choose')),
              ),
            ],
          // The bank may refuse an account, or never give its balance, so nobody is promised it comes;
          // the admin, who can act on it, is led to the accounts.
          missing.length > 0 && [
            'missing',
            lean(
              `${both(missing)} ${missing.length > 1 ? 'aren’t' : 'isn’t'} in these figures${isAdmin ? ' yet' : ''}`,
              null,
              isAdmin &&
                h('button.btn.main', { onclick: () => budget.push('settings') }, h('span', 'Open Banks')),
            ),
          ],
        ].filter(Boolean);
    post(boxes, still);
  }

  // Each box has its own wrapper, so that one can open or close while the others stay as they are.
  function post(boxes, still) {
    const standing = new Map([...notice.children].map((wrap) => [wrap.name, wrap]));
    let after = null;
    // From the last, so that a new one goes in before those that stay, and none of them is moved.
    for (const [name, box] of boxes.reverse()) {
      let wrap = standing.get(name);
      standing.delete(name);
      if (!wrap) {
        wrap = h('div', box);
        wrap.name = name;
        notice.insertBefore(wrap, after);
        if (!still) {
          wrap.hidden = true;
          fold(wrap, true).then(() => budget.piggy?.moved());
        }
      } else {
        reword(wrap.firstChild, box);
        if (wrap.inert) fold(wrap, true).then(() => budget.piggy?.moved());
      }
      after = wrap;
    }
    for (const wrap of standing.values()) {
      if (still) wrap.remove();
      else if (!wrap.inert) fold(wrap, false).then((closed) => closed && wrap.remove());
    }
  }

  // Puts the new words into a box already there, so that its button keeps the focus.
  function reword(old, fresh) {
    const [had, has] = [[...old.childNodes], [...fresh.childNodes]];
    if (had.length !== has.length || had.some((node, i) => node.nodeName !== has[i].nodeName)) {
      return old.replaceChildren(...has);
    }
    had.forEach((node, i) => {
      if (node.nodeType === Node.ELEMENT_NODE) reword(node, has[i]);
      else if (node.nodeValue !== has[i].nodeValue) node.nodeValue = has[i].nodeValue;
    });
  }
  const reconnectWords = () =>
    me().admin
      ? 'Access to the account has run out. Approving it again takes about a minute.'
      : `${admin().name} can reconnect it in Settings. It takes about a minute.`;

  // The person's picture, which opens their menu. A bare one has only what works with no shared budget.
  function account(box = corner, bare = false) {
    const person = me();
    const key = JSON.stringify(person);
    if (box.key !== key) {
      box.key = key;
      drawAccount(box, person, bare);
    }
    // Apart from the rebuild: what waits changes while the person stays the same.
    const waiting = !!view.page.period?.now?.goalsWaiting;
    box.classList.toggle('waiting', waiting);
    $('.me', box).setAttribute('aria-label', waiting ? 'Your menu, goals waiting' : 'Your menu');
    const item = $('.goals', box);
    if (waiting) item.setAttribute('aria-label', 'Goals, waiting');
    else item.removeAttribute('aria-label');
  }

  function drawAccount(box, person, bare) {
    const go = (page) => () => budget.push(page);
    box.replaceChildren(
      h(
        'button.me',
        {
          'aria-haspopup': 'menu',
          'aria-expanded': 'false',
          onclick: (e) => menu($('.menu', box).hidden, !e.detail),
        },
        face(person),
      ),
      h(
        '.menu',
        { role: 'menu', tabindex: '-1', hidden: true },
        kit.menuItems(person, go, bare),
      ),
    );
  }

  const openMenu = () => $$('.menu', home).find((box) => !box.hidden && !box.closing);
  function menu(on, byKey) {
    const box = on ? $(home.classList.contains('new') ? '.first .menu' : '.cap .menu') : openMenu();
    if (!box || box.closing || (on && !box.hidden)) return;
    box.previousSibling.setAttribute('aria-expanded', !!on);
    if (on) {
      budget.askHouse();
      box.hidden = false;
      move(
        box,
        [
          { opacity: 0, transform: 'scale(.4)' },
          { opacity: 1, offset: 0.3 },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: 480,
          easing: POP,
        },
      );
      $$('button', box).forEach((item, i) =>
        move(
          item,
          [
            { opacity: 0, transform: 'translateY(-8px)' },
            { opacity: 1, transform: 'none' },
          ],
          {
            duration: 420,
            delay: 50 + i * 45,
          },
        ),
      );
      (byKey ? box.children[0] : box).focus({ preventScroll: true });
    } else {
      box.closing = true;
      move(
        box,
        [
          { opacity: 1, transform: 'none' },
          { opacity: 0, transform: 'scale(.6)' },
        ],
        {
          duration: 150,
          easing: 'ease-in',
          fill: 'both',
        },
      ).onfinish = (e) => {
        box.hidden = true;
        box.closing = false;
        e.target.cancel();
      };
    }
  }

  // ---- the list

  // The same purchase keeps its key when it is booked, so its row stays where it is.
  const keys = new WeakMap();
  // How many periods back each purchase on show is from, for the currency of its own answer.
  const agoOf = new WeakMap();
  function nameKeys(period, ago) {
    const seen = {};
    for (const p of period.days.flatMap((d) => d.purchases).reverse()) {
      const key = [p.date, p.name, p.amount].join('|');
      seen[key] = (seen[key] || 0) + 1;
      keys.set(p, `${key}|${seen[key]}`);
      agoOf.set(p, ago);
    }
  }
  const keysOf = (period) => period.days.flatMap((d) => d.purchases).map((p) => keys.get(p));

  // An original that was only worked out is no figure to show: its currency is.
  const paidAs = ({ currency, amount, approximate }) =>
    amount && !approximate ? money(currency, amount, view.page.currency.code) : `in ${currency}`;

  // The pair a purchase shows: the large figure and the small one under it. With the person's own currency
  // being the one it was paid in, the original leads and what the account paid follows.
  function amounts(p, listed) {
    // An amount with no rate to the answer's currency stays in its own, which it names.
    const own = p.currency || listed;
    // Naming only the currency already on show would say nothing.
    const under = (shown) => {
      const o = p.original;
      return o && !(o.currency === shown && (o.approximate || !o.amount)) ? paidAs(o) : '';
    };
    if (own) {
      // An account's statement also says what a row is worth in the person's own currency, which then leads.
      const into = p.into;
      if (into && into.code !== own.code && p.kind !== 'foreign') {
        const asPaid = p.original?.currency === into.code && p.original.amount && !p.original.approximate;
        if (asPaid || p.worth != null) {
          const big = asPaid ? paidAs(p.original) : kit.cash(Math.abs(p.worth), into);
          return { big, small: kit.cash(Math.abs(p.amount), own) };
        }
      }
      return { big: kit.cash(Math.abs(p.amount), own), small: under(own.code) };
    }
    const ago = agoOf.get(p);
    const { rate, currency } = answerAt(ago);
    const asPaid =
      p.original?.amount && !p.original.approximate && p.paid != null && rate && !rate.why && currency.code === p.original.currency;
    if (asPaid) {
      return { big: paidAs(p.original), small: kit.cash(Math.abs(p.paid), rate.from) };
    }
    return { big: cash(Math.abs(p.amount), false, ago), small: under(currency.code) };
  }

  const categoryOf = (p) => (view.page.categories || []).find((c) => c.id === p.categoryId);

  // Rows with no face show a mark instead; a missing icon falls back to the tag.
  const markIcon = (name) => (icons[name] || kit.catIcon)();
  const markOf = { move: 'between', exchange: 'exchange', check: 'check', foreign: 'globe' };

  // What a row is, when it is not a plain purchase.
  function rowKind(p) {
    if (p.kind === 'check') return p.way.kind === 'card' ? 'card check' : 'no amount';
    return {
      move: p.theirs ? 'between accounts' : 'between your accounts',
      exchange: 'exchange',
      cancelled: 'cancelled',
      declined: 'declined',
      scheduled: 'scheduled',
      other: 'not booked',
      foreign: 'other currency',
    }[p.kind];
  }

  function kindWord(p) {
    const word = rowKind(p);
    if (word) return word;
    if (p.as === 'refund') return 'refund';
    if (p.as === 'income') return 'money in';
    return p.excluded && p.excludedBy === 'person' ? 'ignored' : '';
  }

  const counts = (p) => !p.excluded && (p.as === 'spending' || p.as === 'refund');

  // Where a row stands in a list of many days: its day, and the time on today's.
  function stamp(p) {
    const gap = daysBetween(p.date, view.page.today);
    if (gap === 0) return ['Today', p.time].filter(Boolean).join(' ');
    if (gap === 1) return 'Yesterday';
    return day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(p.date, view.page.today) });
  }

  // A row of the home list; in a list across days, { dated, currency } names the day and the list's currency,
  // and named the account each row is from.
  function row(p, { dated = false, currency = null, named = false } = {}) {
    const moneyIn = p.as === 'refund' || p.as === 'income';
    const green = moneyIn && !p.excluded;
    const how = { transfer: 'bank transfer', debit: 'direct debit' }[p.way.kind];
    const cat = p.category ? categoryOf(p) : null;
    let { big, small } = amounts(p, currency);
    if (p.kind === 'foreign') {
      big = p.original?.amount ? paidAs(p.original) : '';
      small = '';
    }
    const mark = !p.by && (markOf[p.kind] || (p.as === 'income' ? 'in' : 'tag'));
    return h(
      `li${p.topUp ? '.topup' : ''}${p.excluded ? '.off' : ''}`,
      h(
        'button.buy',
        { 'data-k': keys.get(p), onclick: (e) => budget.details(p, e.currentTarget, currency) },
        mark ? h(`span.mark${green ? '.in' : ''}`, markIcon(mark)) : face(buyer(p.by)),
        h(
          'span.what',
          h('b', p.name),
          h(
            'small',
            capital([dated ? stamp(p) : p.time, how, kindWord(p), p.pending && !rowKind(p) && 'pending'].filter(Boolean).join(', ')) +
              (dated && p.category && !(p.topUp && (!cat || cat.allowance)) ? ` · ${p.category}` : ''),
          ),
          named && p.account && h('small.from', kit.accIcon(p.accountIcon), h('span', p.account)),
          p.topUp && h('small.badge', kit.catIcon('star'), 'Budget allowance'),
          !dated && p.category && !(p.topUp && (!cat || cat.allowance)) && h('small.cat', kit.catIcon(cat?.icon), p.category),
          (p.note || p.receipts?.length > 0) && h('small.memo', p.receipts?.length > 0 && icons.camera(), p.note && h('span.memotext', `“${p.note}”`)),
        ),
        h(
          'span.sum',
          h(`em${green ? '.back' : ''}`, moneyIn && p.amount !== 0 && '+', big),
          small && h('small', small),
        ),
      ),
    );
  }

  // In a week gone by its weekdays are enough. Otherwise the date shows, in this period from a week back.
  function dayName(date, period) {
    const ago = daysBetween(date, view.page.today);
    const isWeekday = period.ago ? period.every === 'week' : ago < 7;
    if (!period.ago && ago === 0) return 'Today';
    if (!period.ago && ago === 1) return 'Yesterday';
    // Two months in one list are told apart.
    const spans = period.first.slice(0, 7) !== period.last.slice(0, 7);
    return isWeekday ? weekday(date) : day(date, { weekday: 'long', day: 'numeric', ...(spans && { month: 'short' }) });
  }

  function sections(ago) {
    const period = periodAt(ago);
    if (!period) return bones();
    nameKeys(period, ago);
    const said = named(period);
    if (period.days.length) {
      return [
        ...period.days.map((d) =>
          h(
            'section',
            h(
              '.day',
              { 'data-k': d.date },
              h('h3', dayName(d.date, period)),
              h('span', d.purchases.some(counts) ? cash(d.total, false, ago) : ''),
            ),
            h('ul', d.purchases.map((p) => row(p))),
          ),
        ),
      ];
    }
    return [
      ago
        ? h('.none', h('h3', 'Nothing was spent'), said.noPurchases)
        : h('.none', icons.sun(), h('h3', 'Nothing spent yet'), said.soon),
    ];
  }

  function bones() {
    const bone = (style) => vars(h('i.bone'), style);
    return [
      bone({ width: '34%', height: '20px', display: 'block', margin: '10px 0 8px' }),
      ...[70, 52, 64, 44, 58].map((width) =>
        h(
          '.bones',
          bone({ width: '42px', height: '42px', 'border-radius': '50%' }),
          h('span', bone({ display: 'block', height: '15px', width: `${width}%` })),
          bone({ width: '58px', height: '17px' }),
        ),
      ),
    ];
  }

  const failed = (ago) =>
    h(
      '.none',
      h('h3', named(view.page.period)[ago ? 'failedPast' : 'failed']),
      'Check your connection and try again.',
      h(
        'button.btn',
        {
          onclick: () => {
            broken.delete(ago);
            for (const list of listsOf(ago)) list.replaceChildren(...bones());
            if (ago === view.ago) paint();
            load(ago);
          },
        },
        h('span', 'Try again'),
      ),
    );

  function listEl(ago, next) {
    const list = h(next ? '.list.next' : '.list', sections(ago));
    list.ago = ago;
    if (!ago) list.made = madeOf();
    return list;
  }
  const madeOf = () =>
    JSON.stringify([
      view.page.period.days,
      view.page.people,
      view.page.today,
      view.page.accounts,
      view.page.rate,
    ]);

  // The list changes: rows that stay glide to their place, new ones open up.
  function relist() {
    const now = pager.firstElementChild;
    if (!view.ago && now?.ago === 0 && now.made === madeOf()) return;
    // A purchase's box is its list item's: the row in it reaches further out on each side.
    const old = new Map(
      $$('[data-k]', pager).map((e) => {
        const el = e.closest('li') || e;
        // The row's own top counts a glide it is still on.
        return [e.dataset.k, { el, top: e.getBoundingClientRect().top, box: el.getBoundingClientRect() }];
      }),
    );
    const focused = pager.contains(document.activeElement) && document.activeElement.dataset.k;
    // Someone reading further down keeps what they are reading where it is.
    const edgeOfView = home.getBoundingClientRect().top + BAR;
    const isDeep = home.scrollTop > dock();
    const list = listEl(view.ago);
    pager.replaceChildren(list);
    const rows = $$('[data-k]', list);
    if (isDeep) {
      const anchor = rows.find((e) => e.matches('.buy') && old.get(e.dataset.k)?.top >= edgeOfView);
      if (anchor) home.scrollTop += anchor.getBoundingClientRect().top - old.get(anchor.dataset.k).top;
    }
    if (focused) rows.find((e) => e.dataset.k === focused)?.focus({ preventScroll: true });
    if (!old.size) return;
    const kept = new Set(rows.map((e) => e.dataset.k));
    for (const [k, gone] of old) if (!kept.has(k)) fadeAway(list, gone.el, gone.box);
    for (const e of rows) {
      const top = old.get(e.dataset.k)?.top;
      const by = top - e.getBoundingClientRect().top;
      if (top === undefined) {
        move(
          e,
          [
            { opacity: 0, transform: 'scale(.92)', background: 'var(--tint)' },
            { opacity: 1, transform: 'none', background: 'var(--tint)', offset: 0.45 },
            { background: 'transparent' },
          ],
          { duration: 1500, delay: 160 },
        );
      } else if (Math.abs(by) > 1) {
        move(e, [{ transform: `translateY(${by}px)` }, { transform: 'none' }], { duration: 650 });
      }
    }
  }

  // What is gone fades where it was while the rest closes up. It is inside the list, so it goes with it.
  function fadeAway(list, el, { top, left, width }) {
    const at = list.getBoundingClientRect();
    delete (el.matches('li') ? el.firstElementChild : el).dataset.k;
    const ghost = h(el.matches('li') ? 'ul.ghost' : 'div.ghost', { 'aria-hidden': 'true', inert: true }, el);
    vars(ghost, { top: `${top - at.top}px`, left: `${left - at.left}px`, width: `${width}px` });
    list.append(ghost);
    move(ghost, [{ opacity: 1 }, { opacity: 0 }], { duration: 650, fill: 'both' }).onfinish = () => ghost.remove();
  }

  function enter() {
    $$('.day,li,.none', pager)
      .slice(0, 12)
      .forEach((e, i) =>
        move(
          e,
          [
            { opacity: 0, transform: 'translateY(22px)' },
            { opacity: 1, transform: 'none' },
          ],
          {
            duration: 650,
            delay: 150 + i * 38,
          },
        ),
      );
  }

  // ---- the whole page

  // The opening: the colour is there, then the figures, as they are from the first moment, and the purchases come in.
  function open() {
    view.settle?.();
    view.ago = 0;
    // Where the list stands under the shape of the page, when that was on show.
    const waited = !week.matches('.blank') && week.matches('.wait, .unread') && paper.getBoundingClientRect().top;
    week.classList.remove('blank', 'stuck');
    home.classList.remove('new');
    pager.replaceChildren(listEl(0));
    paint(true);
    home.scrollTop = 0;
    scrolled();
    if (calm()) return;
    bar.classList.remove('shine');
    bar.offsetWidth;
    bar.classList.add('shine');
    // The words of the title and the age, not the lines themselves, which the home's views may hide meanwhile.
    [...$$(':scope > :is(h1, .sync) > span:not(.was)', cap), say, bar, split].forEach((el, i) =>
      move(el, [{ opacity: 0, translate: '0 14px' }, { translate: '0 0' }], { duration: 700, delay: i * 55 }),
    );
    move(
      $('.me', corner),
      [
        { scale: 0.3, opacity: 0 },
        { scale: 1, opacity: 1 },
      ],
      {
        duration: 650,
        easing: POP,
        delay: 160,
      },
    );
    // The list goes on from where it stood, and comes from below only where none was on show.
    const from = waited ? waited - paper.getBoundingClientRect().top : 60;
    move(paper, [{ translate: `0 ${from}px` }, { translate: '0 0' }], { duration: 750 });
    enter();
  }

  // The shape of the page while there are no figures. It is also the very first thing there is, unseen. Once the
  // bank has been asked and has given no balance, it says so and shows no shapes: nothing is on its way by itself.
  function placeholder() {
    view.settle?.();
    view.ago = 0;
    home.classList.remove('new');
    week.dataset.tone = 'ok';
    tint('ok');
    week.classList.toggle('wait', !stuck);
    week.classList.toggle('unread', stuck);
    week.classList.toggle('stuck', stuck);
    week.classList.remove('broke');
    cap.classList.remove('bare');
    text(title, 'Balance', 0, 6, true);
    say.classList.remove('empty');
    text(say, stuck && view.page ? `No balance from ${view.page.banks.length > 1 ? 'your banks' : view.page.banks[0] || 'the bank'} yet` : ' ', 0, 8, true);
    age.hidden = !stuck;
    setIt.hidden = true;
    norate.hidden = true;
    foot.hidden = stuck;
    for (const part of bar.children) vars(part, { '--l': '0%', '--v': '0%' });
    // As tall as the two rows there usually are, so that the list below does not move when they come.
    rowsOfSplit([{ name: 'budget', label: named(view.page?.period).budget }, { name: 'extra', label: 'Extra, on top of the budget' }], true);
    pill.classList.remove('on');
    if (view.page) {
      warn(true);
      account();
      if (stuck) sayAge(true);
    }
    pager.replaceChildren(h('.list', stuck ? [] : bones()));
    home.scrollTop = 0;
    fit();
    // With no period there is no view but the budget's.
    window.budget?.deck?.painted();
  }

  // A screen of one colour with one thing to say, for when there is nothing else to show.
  function screen({ tone = 'ok', heading, body, button, withAccount, bare }) {
    home.classList.add('new');
    first.dataset.tone = tone;
    tint(tone);
    pill.classList.remove('on');
    const full = h('.full', h('.art', icons.link()), h('h2', heading), h('p', body), button);
    const box = h('.acct');
    if (withAccount) account(box, bare);
    first.replaceChildren(sky(), full, ...(withAccount ? [box] : []));
    [...full.children].forEach((e, i) =>
      move(
        e,
        [
          { opacity: 0, transform: 'translateY(24px)' },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: 800,
          delay: 120 + i * 80,
        },
      ),
    );
    window.budget?.deck?.painted();
  }

  function notYet() {
    const isAdmin = me().admin;
    const ended = view.page.access.find((bank) => bank.ended && bank.counts);
    if (isOld() && ended) {
      return screen({
        tone: 'old',
        heading: `${capital(ended.bank)} needs reconnecting`,
        body: reconnectWords(),
        button: isAdmin && reconnect(`Reconnect ${ended.bank}`, ended.connection, 'white wide'),
        withAccount: true,
      });
    }
    const chosen = bankInUse();
    // Connected, and no account ticked yet: what is missing is the choice, not the bank.
    if (view.page.unticked) {
      return screen({
        heading: isAdmin ? 'Choose the accounts you spend from' : 'Nearly ready',
        body: isAdmin
          ? `${capital(chosen || 'the bank')} is connected.`
          : `${admin().name} still has to choose the accounts you spend from.`,
        button: isAdmin && h('button.btn.white.wide', { onclick: (e) => firstBank(e.currentTarget) }, h('span', 'Choose accounts')),
        withAccount: true,
        bare: true,
      });
    }
    const connectIt = `Connect ${chosen || 'your bank'}`;
    screen({
      heading: isAdmin ? `${connectIt} to start` : 'Nearly ready',
      body: isAdmin
        ? 'The balance and the purchases of your accounts show up here. This page can read them, and can’t move money.'
        : `${admin().name} still has to connect ${chosen || 'the bank'}. The balance shows up here after that.`,
      button:
        isAdmin &&
        h('button.btn.white.wide', { onclick: (e) => firstBank(e.currentTarget) }, h('span', connectIt)),
      withAccount: true,
      bare: true,
    });
  }

  // The first bank whose access has not ended: the one that can be said to be connected.
  const bankInUse = () =>
    view.page.banks.find((name) => !view.page.access.some((bank) => bank.ended && bank.bank === name)) ??
    view.page.banks[0];

  // Setup is over, so the bank chosen there is approved again from here. When it is connected and only
  // waits for its accounts to be ticked, or when there is none, Settings has the rest.
  async function firstBank(button) {
    button.disabled = true;
    try {
      const { banks } = await budget.askHouse();
      const chosen = banks.find((bank) => bank.name === bankInUse());
      if (chosen && !(chosen.connected && chosen.accounts.length)) {
        return await connect(button, { connection: chosen.id, country: chosen.country, name: chosen.name });
      }
      button.disabled = false;
      budget.push(chosen ? 'bank' : 'connect', chosen?.id);
    } catch (failure) {
      button.disabled = false;
      toast(words(failure));
    }
  }

  function show() {
    const kind = kindOf(view.page);
    if (kind === 'period') open();
    else if (kind === 'loading' || kind === 'pending') {
      stuck ||= kind === 'pending';
      week.classList.remove('blank');
      placeholder();
    } else notYet();
  }

  // Behind a page, a sheet or another tab, new rows are simply there when the person gets back.
  const isCovered = () => document.hidden || !budget.sheet.hidden || budget.stack.length > 0 || !!budget.deck?.away;

  // The rows the new figures have and the old ones had not. Both id and key must be new: a pending purchase
  // can be booked under another id, and a renamed merchant changes the key. Booked, it may change both.
  function newRows(before, page) {
    const [old, fresh] = [before.period, page.period];
    const comparable =
      old && fresh && old.every === fresh.every && fresh.first >= old.first &&
      JSON.stringify(before.currency) === JSON.stringify(page.currency);
    if (!comparable) return null;
    const added = arrived(old, fresh);
    return {
      purchases: added.filter((p) => p.as === 'spending' && !p.excluded),
      refunds: added.filter((p) => p.as === 'refund' && !p.excluded),
      topUp: added.some((p) => p.topUp === true),
    };
  }

  // The rows that are in fresh and were not in old under any guise, newest first.
  function arrived(old, fresh) {
    nameKeys(old, 0);
    nameKeys(fresh, 0);
    const rows = (period) => period.days.flatMap((d) => d.purchases);
    const ids = new Set(rows(old).map((p) => p.id));
    const known = new Set(keysOf(old));
    const added = rows(fresh).filter((p) => !ids.has(p.id) && !known.has(keys.get(p)));
    const stillIds = new Set(rows(fresh).map((p) => p.id));
    const stillKeys = new Set(keysOf(fresh));
    for (const was of rows(old)) {
      // One from before a new period is gone with its period, and its booking is not looked for.
      if (!was.pending || was.date < fresh.first || stillIds.has(was.id) || stillKeys.has(keys.get(was))) continue;
      // The oldest that could be it, as the list has the newest first and a booking is rarely the newer.
      const booked = added.findLastIndex(
        (p) => p.as === was.as && p.topUp === was.topUp && (p.name === was.name || p.amount === was.amount),
      );
      if (booked >= 0) added.splice(booked, 1);
    }
    return added;
  }

  // A fresh answer for this period goes in where the old one was. covered: how the screen stood when the
  // answer arrived, which may be well before it is drawn.
  function apply(page, covered = isCovered()) {
    const before = view.page;
    const news = !covered && !view.ago && newRows(before, page);
    skipped = false;
    take(page);
    budget.forgetHouse();
    budget.piggy?.figures?.(before, page, covered);
    const isSame =
      kindOf(page) === kindOf(before) &&
      page.period?.first === before.period?.first &&
      JSON.stringify(page.currency) === JSON.stringify(before.currency);
    const changed = !isSame || view.ago > page.oldest;
    if (changed) {
      stuck = false;
      earlierPeriods.clear();
    }
    // A header already on show stays: its figures roll to the new ones, with no entrance to play over.
    if (changed && !(kindOf(before) === 'period' && kindOf(page) === 'period')) show();
    else if (page.period) {
      if (changed) {
        view.settle?.();
        view.ago = 0;
      }
      const { ago } = view;
      if (!ago) relist();
      else if (JSON.stringify(before.people) !== JSON.stringify(page.people)) relist();
      paint(budget.stack.length > 0);
    } else if (kindOf(page) !== 'first') placeholder();
    else if (JSON.stringify(before) !== JSON.stringify(page)) notYet();
    if (news) budget.piggy?.news?.(news);
    prefetch();
  }

  // The periods beside the one shown, so that a swipe has something to bring in, and the profile.
  function prefetch() {
    if (view.page.period) for (const ago of [view.ago, view.ago + 1, view.ago - 1]) load(ago);
    budget.askHouse();
  }

  // What changes the page waits until nothing is held, moving or open on top of the list.
  let waiting = null;
  const isStill = () => !view.held && !view.slide && !view.settle && budget.sheet.hidden;
  function whenStill(change) {
    if (isStill()) return change();
    const before = waiting;
    waiting = () => {
      before?.();
      change();
    };
  }
  function stillAgain() {
    if (!waiting || !isStill()) return;
    const change = waiting;
    waiting = null;
    change();
  }

  // ---- asking the server

  async function start() {
    const slow = setTimeout(() => week.classList.remove('blank'), 350);
    try {
      take(await api('GET', '/api/period?ago=0'));
    } catch (failure) {
      clearTimeout(slow);
      // Nobody has claimed the site yet, so this page has nothing to show.
      if (failure.code === 'setup') return location.replace('/setup');
      return screen({
        heading: 'The figures didn’t load',
        body: kit.wordsByButton(failure),
        button: h(
          'button.btn.white.wide',
          { onclick: failure.code === 'signed-out' ? kit.signIn : again },
          h('span', failure.code === 'signed-out' ? 'Sign in' : 'Try again'),
        ),
      });
    }
    // Opening the address's pages can wait on the server too, with the shape of this one to look at meanwhile.
    await budget.arrive();
    clearTimeout(slow);
    budget.piggy?.figures?.(null, view.page, isCovered());
    show();
    sayReturn();
    askBank();
    setTimeout(prefetch, 900);
  }
  function again() {
    home.classList.remove('new');
    week.classList.remove('blank');
    placeholder();
    start();
  }

  // The count of writes the figures were last read at, unless that read failed.
  let readAt = null;
  // Whether an answer was passed over for a later read, with nothing drawn since.
  let skipped = false;

  // Reads what the server has, without the bank.
  async function reread() {
    const written = (readAt = kit.written());
    try {
      const page = await api('GET', '/api/period?ago=0');
      const covered = isCovered();
      whenStill(() => {
        // Without what was written since, it would put old words back on a row. One read is enough for them all.
        if (written !== kit.written()) {
          if (readAt !== kit.written()) reread();
          else skipped = true;
          return;
        }
        apply(page, covered);
        askBank();
      });
    } catch {
      // The figures stay, and their age goes on counting.
      readAt = null;
      // The answer passed over is gone, so one more read is made for it, and no more should that fail too.
      if (skipped) {
        skipped = false;
        reread();
      }
    }
  }

  // On opening, the page itself asks the bank for figures that are missing or no longer fresh.
  function askBank() {
    tries = 0;
    const { state, due } = view.page;
    if (nextTry()) {
      if (state === 'loading') giveUp();
    } else if (state === 'loading' || (due && (state === 'live' || (isOld() && canAsk())))) refresh(false);
  }
  function giveUp() {
    stuck = true;
    placeholder();
  }

  function ringOff() {
    ring.dataset.s = '';
    vars(ring, { opacity: 0 });
  }

  async function refresh(byPerson) {
    const before = view.page;
    if (view.busy || !before || !canAsk(before) || kindOf(before) === 'first') return;
    if (byPerson && (isPast() || budget.stack.length)) return;
    const justNow = seconds() < 60;
    view.busy = true;
    if (byPerson) {
      tries = 0;
      ring.dataset.s = 'busy';
      vars(ring, { opacity: 1 });
      toY(56);
      budget.piggy?.check?.(true);
    }
    if (before.period || stuck) sayAge();
    let page;
    let failure;
    let covered;
    const written = kit.written();
    const asked = api('POST', '/api/refresh').then(
      (answer) => {
        page = answer;
        covered = isCovered();
      },
      (e) => (failure = e),
    );
    // The ring turns long enough to be seen.
    await Promise.all([asked, byPerson && wait(700)]);
    view.busy = false;
    const isLoading = page?.state === 'loading';
    const isFresh =
      (page?.state === 'live' || (page?.state === 'disconnected' && canAsk(page))) && !page.nextTry;
    if (isLoading && !page.nextTry && tries < 5) {
      tries++;
      setTimeout(() => refresh(false), 2000);
    } else if (isLoading || (failure && !before.period)) stuck = true;

    if (byPerson) {
      budget.piggy?.check?.(false, isFresh);
      if (isFresh && before.period && before.period.first === page.period?.first) {
        tellNews(before.period, page.period, justNow ? 'the last check' : when(before.updated));
      } else if (failure && failure.code !== 'signed-out') toast(words(failure));
      if (isFresh) ring.dataset.s = 'done';
      else ringOff();
      setTimeout(() => toY(0, ringOff), isFresh ? 520 : 120);
    }
    // Where something was written since, a read made meanwhile may lack what the bank brought, so one always follows.
    if (page) whenStill(() => (written === kit.written() ? apply(page, covered) : reread()));
    else if (before.period) sayAge();
    else placeholder();
    // The pull answers the message that says to reload, which a Home Screen has no button for: a read signs in.
    if (byPerson && failure?.code === 'signed-out') {
      $('#toast').classList.remove('on');
      kit.readNow();
      await reread();
      // Still here, so something typed holds the page.
      toast(kit.held() ? `Not saved yet. ${words(failure)}` : words(failure));
    }
  }

  function tellNews(old, fresh, since) {
    const news = arrived(old, fresh);
    if (news.length > 1) toast(`${news.length} new purchases`, true);
    else if (!news.length) toast(`Nothing new since ${since}`, true);
    else if (news[0].as === 'refund') toast(`Refund, ${cash(-news[0].amount)}`, true);
    else if (news[0].as === 'income') toast(`Money in, ${cash(-news[0].amount)}`, true);
    else if (news[0].as !== 'spending') toast('1 new transaction', true);
    else toast(`1 new purchase, ${cash(news[0].amount)}`, true);
  }

  // To the bank's own page for approving access, which leads back here. request is a ConnectRequest:
  // the connection to renew, or a bank to connect anew.
  async function connect(button, { connection = 0, country = '', name = '' }) {
    button.disabled = true;
    try {
      const { url } = await api('POST', '/api/connect', { connection, country, name });
      // The browser may ask whether to leave; told no, this page stays and the button must work again. No time
      // runs while it asks.
      addEventListener('beforeunload', (e) => e.defaultPrevented && setTimeout(() => (button.disabled = false), 500), { once: true });
      location.assign(url);
    } catch (failure) {
      button.disabled = false;
      toast(words(failure));
    }
  }

  // What came of the approval is in the address the bank's page led back to.
  function sayReturn() {
    const address = new URL(location);
    const result = address.searchParams.get('connect');
    if (!result) return;
    address.searchParams.delete('connect');
    history.replaceState(history.state, '', address);
    // Which bank was renewed the address does not say, so none is named.
    if (result === 'done') toast('Connected', true);
    else if (result === 'added' && !me().admin) toast('Connected', true);
    else if (result === 'added') {
      // The one added is the one connected last.
      budget.askHouse().then(
        ({ banks: all }) => {
          const added = all.at(-1);
          const counted = all.flatMap((bank) => bank.accounts).find((account) => account.counts)?.currency;
          const tickable = added?.accounts.some(
            (account) => !account.owner && account.state === 'open' && account.currency && (!counted || account.currency === counted),
          );
          toast(tickable ? 'Connected. Tick the accounts that count.' : 'Connected. It has no account that can count.', true);
          if (added && !budget.stack.length) budget.push('bank', added.id);
        },
        () => toast('Connected', true),
      );
    } else if (result === 'cancelled') toast('Not approved. Nothing has changed.');
    else if (result === 'no-account')
      toast('The bank shared no account. Try again and include one.');
    else toast('The approval didn’t go through. Try again.');
  }

  // Coming back to a page left open counts as opening it.
  let left = 0;
  let came = 0;
  function comeBack() {
    // A page brought back from memory can say so twice over, and it is read once.
    if (!view.page || Date.now() - came < 1000) return;
    came = Date.now();
    // Not the reread of this file: what is open over the list adds its own to budget's.
    budget.reread();
  }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) left = Date.now();
    else if (Date.now() - left > 60e3) comeBack();
  });
  addEventListener('pageshow', (e) => {
    if (!e.persisted) return;
    for (const button of $$('.btn:disabled', app)) if (!button.form) button.disabled = false;
    comeBack();
  });

  // ---- another period: by arrow, by key or by dragging the page sideways

  const dock = () =>
    pager.getBoundingClientRect().top -
    home.getBoundingClientRect().top +
    home.scrollTop -
    (wide() ? 0 : BAR);

  function bring(dir) {
    if (view.slide?.dir === dir) return view.slide;
    view.slide?.next.remove();
    const next = listEl(view.ago + dir, true);
    const deep = Math.max(0, home.scrollTop - dock());
    vars(next, { top: `${deep}px` });
    next.inert = true;
    pager.append(next);
    load(view.ago + dir);
    return (view.slide = { dir, next, deep, now: pager.firstElementChild });
  }
  function dropSlide() {
    view.slide?.next.remove();
    view.slide = null;
  }
  function shift(x) {
    const { now, next, dir } = view.slide;
    now.style.transform = `translate3d(${x}px,0,0)`;
    next.style.transform = `translate3d(${x - dir * pager.clientWidth}px,0,0)`;
  }

  function turn(to, x = 0, v = 0) {
    view.settle?.();
    if (!view.page?.period) return;
    to = Math.max(0, Math.min(view.page.oldest, to));
    if (to === view.ago) return;
    const dir = to > view.ago ? 1 : -1;
    if (Math.abs(to - view.ago) > 1) {
      dropSlide();
      view.ago = to - dir;
    }
    const slide = bring(dir);
    view.ago = to;
    shift(x);
    paint(false, dir);
    let stop = () => {};
    const done = () => {
      view.settle = null;
      view.slide = null;
      stop();
      slide.now.remove();
      slide.next.className = 'list';
      slide.next.style.cssText = '';
      slide.next.inert = false;
      if (slide.deep) home.scrollTop = dock();
      prefetch();
      stillAgain();
    };
    if (calm()) return done();
    view.settle = done;
    stop = spring(
      x,
      dir * pager.clientWidth,
      v,
      (y) => {
        if (!view.slide) return;
        shift(y);
        // What stands above may change its height meanwhile: the list stays where it is read.
        if (slide.deep) home.scrollTop = dock() + slide.deep;
      },
      () => view.settle?.(),
      240,
    );
  }
  function step(by) {
    turn(view.ago + by);
    const pressed = by > 0 ? earlier : later;
    if (pressed.disabled) (by > 0 ? later : earlier).focus({ preventScroll: true });
  }

  function unslide(x, v) {
    const { slide } = view;
    if (!slide) return;
    let stop = () => {};
    const done = () => {
      view.settle = null;
      stop();
      dropSlide();
      slide.now.style.transform = '';
      stillAgain();
    };
    if (calm()) return done();
    view.settle = done;
    stop = spring(
      x,
      0,
      v,
      (y) => view.slide === slide && shift(y),
      () => view.settle?.(),
      300,
    );
  }

  // ---- pull down to refresh

  const PULL = 58;
  let Y = 0;
  let stopY;
  function setY(y) {
    Y = y;
    vars(cap, { '--y': `${y}px` });
    vars(week, { '--y': `${y}px` });
    week.classList.toggle('pulled', y !== 0);
    if (ring.dataset.s) return;
    vars(ring, { '--r': Math.min(1, y / 64), opacity: Math.min(1, y / 46) });
  }
  function toY(y, end) {
    stopY?.();
    stopY = spring(Y, y, 0, setY, end, 220);
  }
  const canPull = () =>
    !budget.stack.length &&
    // A sheet on its way out leaves the page already usable.
    (budget.sheet.hidden || !$('.panel:not([data-leaving])', budget.sheet)) &&
    !view.busy &&
    !isPast() &&
    (view.page?.state === 'live' ||
      (isOld() && view.page.period && canAsk()) ||
      (view.page?.state === 'loading' && stuck)) &&
    home.scrollTop <= 0;
  function pullTo(distance) {
    const y = distance <= 0 ? 0 : 110 * (1 - Math.exp(-distance / 190));
    const isFar = y > PULL;
    setY(y);
    if (y > 6 && age.dataset.on !== String(isFar)) {
      // It was put away with an earlier period, which a view of what there is now can be pulled from.
      age.hidden = false;
      age.dataset.on = isFar;
      text(age, isFar ? 'Let go to refresh' : 'Pull down to refresh', 0, 4);
    }
  }
  function letGo() {
    delete age.dataset.on;
    if (Y > PULL) return refresh(true);
    sayAge();
    toY(0);
  }
  function pullBack() {
    delete age.dataset.on;
    sayAge();
    toY(0);
  }

  // ---- start

  window.budget = {
    view,
    app,
    home,
    pager,
    cap,
    pill,
    wide,
    fit,
    tint,
    roll,
    text,
    periodAt,
    me,
    admin,
    buyer,
    cash,
    when,
    amounts,
    rowKind,
    seconds,
    row,
    menu,
    openMenu,
    turn,
    bring,
    shift,
    dropSlide,
    unslide,
    stillAgain,
    sayAge,
    arrived,
    // The key of a purchase's row in the list.
    keyOf: (p) => keys.get(p),
    canPull,
    pullTo,
    letGo,
    pullBack,
    stopPull: () => stopY?.(),
    pulled: () => Y,
    farPulled: () => Y > PULL + 10,
    reread,
    byDay,
    spending,
    partsOf,
    isTight,
    shares,
    fillBar,
    apply,
    connect,
    start,
  };

  document.fonts.load('600 76px "Space Grotesk"').then(() => {
    for (const c of Object.keys(digit)) measure(c);
    for (const s of $$('.num s'))
      if (!s.dead) vars(s, { width: widthOf(s.char, s.closest('.big') ? 0.02 : 0) });
    fitBig();
  });
  new ResizeObserver(fitBig).observe(cap);
  placeholder();
}
