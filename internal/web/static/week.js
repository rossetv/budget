// The week: the coloured part with the balance, the list of purchases, other weeks and asking for fresh figures.
{
  ('use strict');
  const { $, $$, h, vars, icons, calm, wait, move, spring, POP, euro, money, addDays, daysBetween } = kit;
  const { day, weekday, clock, capital, face, api, words, toast, WEEK } = kit;

  // ---- the parts of the page

  const bold = (text) => ({ strong: text });
  const ring = kit.drawing(
    '<svg class="ring" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="12" pathLength="1"></circle><path d="m10.5 16.5 3.8 3.8 7.4-8" pathLength="1"></path></svg>',
  )();
  const title = h('h1');
  const age = h('button.sync', { onclick: () => refresh(true) });
  const big = h('.big');
  const corner = h('.acct');
  const cap = h('.cap', h('.capbg'), ring, title, age, big, corner);
  const say = h('p.say', { 'aria-live': 'polite' });
  const bar = h('.bar', { 'aria-hidden': 'true' }, h('i'), h('i'));
  const split = h('dl.split');
  const foot = h('.foot', bar, split);
  const sky = () => h('.sky', { 'aria-hidden': 'true' }, h('i.glow.a'), h('i.glow.b'));
  const hero = h('header.hero', sky(), h('.stay', say, foot));
  const notice = h('.notice');
  const earlier = h('button', { 'aria-label': WEEK.earlier, onclick: () => step(1) }, icons.arrow());
  const later = h('button', { 'aria-label': WEEK.later, onclick: () => step(-1) }, icons.arrow());
  const which = h('h2');
  const steps = h('.step', earlier, which, later);
  const edge = h('p.edge', 'This is as far back as you can see');
  const pager = h('.pager');
  const paper = h('.paper', notice, steps, edge, pager);
  const week = h('.week.blank', { 'data-tone': 'ok' }, cap, hero, paper);
  const first = h('.first', { 'data-tone': 'ok' });
  const home = h('.screen', { id: 'home' }, week, first);
  const pill = h(
    'button.now',
    {
      onclick: () => {
        turn(0);
        home.focus({ preventScroll: true });
      },
    },
    WEEK.back,
  );
  const app = $('#app');
  app.prepend(home, pill);

  const BAR = 68;
  const wide = () => app.clientWidth >= 760 && app.clientHeight >= 560;

  // ---- what the server said

  // What is shown: the last answer for this week, how many weeks back, and what is moving.
  const view = { page: null, ago: 0, busy: false, slide: null, settle: null, held: false };
  const earlierWeeks = new Map();
  const asking = new Map();
  const gone = new Set();
  let answers = 0;
  let tries = 0;
  let stuck = false;
  let heard = { steady: 0, clock: 0 };

  const me = () => view.page.people.find((person) => person.id === view.page.me);
  const admin = () => view.page.people.find((person) => person.admin);
  const buyer = (id) => view.page.people.find((person) => person.id === id) || admin();
  const bank = () => view.page.bank || 'the bank';
  const weekAt = (ago) => (ago ? earlierWeeks.get(ago)?.week : view.page.week);
  const startOf = (ago) => addDays(view.page.week.start, -7 * ago);
  const kindOf = (page) => (page.week ? 'week' : page.state === 'loading' ? 'loading' : 'first');

  function take(page) {
    view.page = page;
    answers++;
    heard = { steady: performance.now(), clock: Date.now() };
    for (const known of earlierWeeks.values()) known.old = true;
  }

  // Some devices stop the steady clock while they sleep. The longer of the two counts, so that old
  // figures never look fresh.
  const seconds = () =>
    view.page.ageSeconds + Math.max(performance.now() - heard.steady, Date.now() - heard.clock, 0) / 1000;

  // The time the bank may be asked again, until it has passed.
  function nextTry() {
    const { updated, nextTry: next } = view.page;
    if (!next) return '';
    const left = updated ? Date.parse(next) - Date.parse(updated) - seconds() * 1000 : 1;
    return left > 0 ? clock(next) : '';
  }

  // Reads an earlier week, once for every answer about this one.
  function load(ago) {
    const known = earlierWeeks.get(ago);
    if (ago < 1 || ago > view.page.oldest || (known && !known.old)) return;
    const key = `${answers}/${ago}`;
    if (asking.has(key)) return;
    const asked = api('GET', `/api/week?ago=${ago}`)
      .then((answer) => {
        if (!key.startsWith(`${answers}/`)) return;
        if (!answer.week) throw new kit.Failure('internal');
        const changed = JSON.stringify(answer.week) !== JSON.stringify(known?.week);
        earlierWeeks.set(ago, { week: answer.week });
        if (changed) arrive(ago, !!known);
      })
      .catch((failure) => {
        if (!key.startsWith(`${answers}/`)) return;
        // The look-back has become shorter, or older weeks are gone: this week's answer says how far it goes now.
        if (['out-of-reach', 'not-found'].includes(failure.code) && !gone.has(ago)) {
          gone.add(ago);
          return reread();
        }
        if (!known) for (const list of listsOf(ago)) list.replaceChildren(failed(ago));
      })
      .finally(() => asking.delete(key));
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

  const digit = {};
  function measure() {
    const pen = document.createElement('canvas').getContext('2d');
    pen.font = '600 100px "Space Grotesk",ui-rounded,system-ui,sans-serif';
    for (const c of '0123456789€.,-') digit[c] = +(pen.measureText(c).width / 100).toFixed(3);
  }
  const widthOf = (c, tight) => digit[c] - tight + 'em';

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

  function roll(el, value, still) {
    if (!el.firstChild) {
      el.append(h('span.sr'), h('span.num', { 'aria-hidden': 'true' }, h('span.a'), h('small')));
    }
    const num = $('.num', el);
    const [whole, cents] = value.split('.');
    const tight = el === big ? 0.02 : 0;
    $('.sr', el).textContent = value;
    el.value = value;
    num.classList.toggle('still', !!still || calm());
    const isStill = num.classList.contains('still');
    const key = (c, right) => (c === '€' ? 'e' : c === '-' ? 'm' : (c === ',' ? 'c' : 'i') + right);
    const chars = [...whole].map((c, i, all) => [
      key(c, all.length - i),
      c,
      Math.max(0, 5 - (all.length - i)),
    ]);
    put($('.a', num), chars, tight, isStill);
    put(
      $('small', num),
      cents === undefined
        ? []
        : [
            ['dot', '.', 4],
            ['tens', cents[0], 5],
            ['ones', cents[1], 6],
          ],
      tight,
      isStill,
    );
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

  function span(week) {
    const sameMonth = week.start.slice(0, 7) === week.end.slice(0, 7);
    const short = { day: 'numeric', month: 'short' };
    const year = week.end.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const from = sameMonth ? day(week.start, { day: 'numeric' }) : day(week.start, short);
    return `${from} to ${day(week.end, { ...short, ...year })}`;
  }

  // "today", "yesterday" or the date, for when the figures are from
  function when(time) {
    const date = time.slice(0, 10);
    const ago = daysBetween(date, view.page.today);
    if (ago <= 0) return clock(time);
    return `${ago === 1 ? 'yesterday' : day(date, { day: 'numeric', month: 'long' })} at ${clock(time)}`;
  }

  function oldness(s) {
    const count = (n, unit) => `${n} ${unit}${n === 1 ? '' : 's'}`;
    if (s < 3600) return count(Math.max(1, Math.floor(s / 60)), 'minute');
    if (s < 48 * 3600) return count(Math.floor(s / 3600), 'hour');
    return count(Math.floor(s / 86400), 'day');
  }

  const isLate = () => seconds() >= 3 * 3600;
  function ageWords() {
    if (view.busy) return `Checking ${bank()}…`;
    const next = nextTry();
    if (!view.page.updated) return next ? `Next update after ${next}` : 'Nothing yet, pull down to refresh';
    if (next) return `${oldness(seconds())} old, next update after ${next}`;
    if (isLate()) return `${oldness(seconds())} old, pull down to refresh`;
    return seconds() < 60 ? 'Updated just now' : `Updated ${oldness(seconds())} ago`;
  }

  function pastWords(week) {
    if (week.topUp === null) return WEEK.noTopUp;
    if (week.leftOver === 0) return WEEK.allSpent;
    if (week.leftOver < 0) return [bold(euro(-week.leftOver)), WEEK.overspent];
    return [bold(euro(week.leftOver)), ' was left over'];
  }

  function paceWords(week) {
    const { kind, runsOut, daysBefore, amount } = week.now.pace;
    const next = weekday(week.nextTopUp);
    if (kind === 'spent') return `Everything is spent. The next top-up is on ${next}`;
    if (kind === 'new-week') return WEEK.started;
    if (kind === 'runs-out') {
      const ahead = daysBetween(view.page.today, runsOut);
      const end = ahead <= 0 ? 'today' : ahead === 1 ? 'tomorrow' : `on ${weekday(runsOut)}`;
      const before = `${daysBefore} ${daysBefore === 1 ? 'day' : 'days'} before ${next}’s top-up`;
      return ['At this pace, the money runs out ', bold(end), `, ${before}`];
    }
    const about = bold(euro(amount, 0));
    if (kind === 'use-extra') return ['At this pace, you’ll use about ', about, ` of the extra by ${next}`];
    return ['At this pace, about ', about, ` will be left on ${next}`];
  }

  const isOld = () => view.page?.state === 'disconnected';
  const SKIN = { ok: '#1d3fd1', fast: '#b5360b', old: '#4a5160', past: '#22306b' };
  function toneOf(week) {
    if (view.ago) return 'past';
    if (isOld()) return 'old';
    return ['spent', 'runs-out'].includes(week.now.pace?.kind) ? 'fast' : 'ok';
  }
  function tint(tone) {
    $('meta[name=theme-color]').content = SKIN[tone];
  }

  // ---- the coloured part: everything in it moves to its new state in place

  let collapse = 1;
  function scrolled() {
    const p = wide() ? 0 : Math.min(1, Math.max(0, home.scrollTop / collapse));
    vars(cap, { '--p': p.toFixed(4) });
    cap.classList.toggle('tight', p >= 1);
  }
  function fit() {
    collapse = Math.max(1, hero.offsetHeight - 28 - BAR);
    scrolled();
  }
  home.addEventListener('scroll', scrolled, { passive: true });
  addEventListener('resize', fit);

  // The shares of the bar. The whole is what the week began with: its budget and the extra from before.
  function shares(week) {
    if (view.ago)
      return [week.topUp > 0 ? Math.min(100, (Math.max(0, week.spent) / week.topUp) * 100) : 0, 0];
    const { budgetLeft, extra } = week.now;
    const topUp = week.topUp || 0;
    const begun = topUp + Math.max(0, extra + (topUp ? Math.max(0, week.spent - topUp) : 0));
    return begun ? [(budgetLeft / begun) * 100, (Math.max(0, extra) / begun) * 100] : [0, 0];
  }

  function rowsOfSplit(kind, still) {
    if (split.kind === kind) return;
    split.kind = kind;
    const row = (name, label) =>
      h(`div${name}`, h('dt', label), h('dd', h('span.n'), name ? null : h('span.of')));
    const rows = {
      past: [row('', WEEK.pastBudget)],
      budget: [row('', WEEK.budget), row('.x', 'Extra')],
      extra: [row('.x', 'Extra')],
    }[kind];
    split.replaceChildren(...rows);
    if (still) return;
    rows.forEach((el, i) =>
      move(
        el,
        [
          { opacity: 0, transform: 'translateY(8px)' },
          { opacity: 1, transform: 'none' },
        ],
        {
          delay: 80 + i * 50,
        },
      ),
    );
  }

  // still changes at once; dir is where another week comes from.
  function paint(still, dir = 0) {
    const { page, ago } = view;
    const known = weekAt(ago);
    const past = ago > 0;
    const w = known || {
      start: startOf(ago),
      end: addDays(startOf(ago), 6),
      topUp: page.week.topUp,
      spent: 0,
    };
    const top = paper.getBoundingClientRect().top;
    const tone = toneOf(w);
    week.dataset.tone = tone;
    week.classList.toggle('wait', !known);
    text(
      title,
      past ? `Spent ${span(w)}` : isOld() ? 'Last known amount' : 'Balance',
      dir * -14,
      dir ? 0 : 6,
      still,
    );
    cap.classList.toggle('bare', past || isOld());
    sayAge(still);

    const amount = euro(past ? w.spent : w.now.balance);
    const { length } = amount;
    big.className = 'big' + (length > 11 ? ' six' : length > 9 ? ' five' : length > 8 ? ' four' : '');
    roll(big, amount, still);
    text(
      say,
      !known
        ? ' '
        : past
          ? pastWords(w)
          : isOld()
            ? `Not updated since ${when(page.updated)}. The real amount may be lower.`
            : paceWords(w),
      0,
      8,
      still,
    );

    const [budget, extra] = shares(w);
    foot.hidden = past && w.topUp === null;
    bar.classList.toggle('two', extra > 0 && budget > 0);
    vars(bar.children[0], { '--v': `${budget}%` });
    vars(bar.children[1], { '--l': `${budget}%`, '--v': `${extra}%` });
    rowsOfSplit(past ? 'past' : w.topUp === null ? 'extra' : 'budget', still);
    const figures = $$('.n', split);
    if (past) roll(figures[0], euro(w.topUp || 0, 0), still);
    else {
      if (w.topUp !== null) {
        roll(figures[0], euro(w.now.budgetLeft), still);
        $('.of', split).textContent = `of ${euro(w.topUp, 0)}`;
      }
      roll(figures.at(-1), euro(w.now.extra), still);
    }

    warn(still);
    steps.hidden = !page.oldest;
    text(which, past ? span(w) : WEEK.now, dir * -26, 0, still);
    earlier.disabled = ago >= page.oldest;
    later.disabled = !ago;
    edge.classList.toggle('on', ago >= page.oldest && page.limited);
    pill.classList.toggle('on', ago > 1);
    account();
    fit();
    tint(tone);
    const moved = top - paper.getBoundingClientRect().top;
    if (!still && Math.abs(moved) > 1 && !wide()) {
      move(paper, [{ transform: `translateY(${moved}px)` }, { transform: 'none' }], { duration: 550 });
    }
  }

  function sayAge(still) {
    const quiet = view.ago > 0 || isOld();
    age.hidden = quiet;
    if (quiet) return;
    const now = ageWords();
    text(age, now, 0, 5, still);
    age.setAttribute('aria-label', `${now}. Refresh`);
    age.classList.toggle('aged', isLate() && !view.busy);
  }
  setInterval(() => {
    if ((view.page?.week || stuck) && !('on' in age.dataset)) sayAge();
  }, 5000);

  const reconnect = (label, kind = 'main') =>
    h(`button.btn.${kind.replace(' ', '.')}`, { onclick: connect }, h('span', label));

  function warn(still) {
    const { page, ago } = view;
    const isAdmin = me().admin;
    const key = ago
      ? ''
      : isOld()
        ? 'old'
        : page.accessDaysLeft !== null
          ? `soon ${page.accessDaysLeft}`
          : '';
    const full = JSON.stringify([key, isAdmin, page.bank, admin().name]);
    if (notice.key === full) return;
    notice.key = full;
    const n = page.accessDaysLeft;
    const ends = n <= 0 ? 'today' : n === 1 ? 'tomorrow' : `in ${n} days`;
    const box = !key
      ? null
      : isOld()
        ? h(
            '.warn',
            h('.small', icons.link()),
            h('div', h('h2', `${capital(bank())} needs reconnecting`), h('p', reconnectWords())),
            isAdmin && reconnect(`Reconnect ${bank()}`),
          )
        : h(
            '.warn.lean',
            h('div', h('b', `Access ends ${ends}`), h('p', 'Approving it again takes about a minute')),
            reconnect('Renew'),
          );
    notice.replaceChildren(...(box ? [box] : []));
    if (box && !still) {
      move(
        box,
        [
          { opacity: 0, transform: 'translateY(16px) scale(.97)' },
          { opacity: 1, transform: 'none' },
        ],
        {
          duration: 600,
          delay: 120,
        },
      );
    }
  }
  const reconnectWords = () =>
    me().admin
      ? 'Access to the account has run out. Approving it again takes about a minute.'
      : `${admin().name} can reconnect it in Settings. It takes about a minute.`;

  // The person's picture, which opens their profile, or the admin's menu.
  function account(box = corner) {
    const person = me();
    const key = JSON.stringify(person);
    if (box.key === key) return;
    box.key = key;
    if (!person.admin) {
      const open = () => budget.push('profile');
      return box.replaceChildren(
        h('button.me', { 'aria-label': 'Your profile', onclick: open }, face(person)),
      );
    }
    const go = (page) => () => budget.push(page);
    box.replaceChildren(
      h(
        'button.me',
        {
          'aria-haspopup': 'menu',
          'aria-expanded': 'false',
          'aria-label': 'Your menu',
          onclick: (e) => menu($('.menu', box).hidden, !e.detail),
        },
        face(person),
      ),
      h(
        '.menu',
        { role: 'menu', tabindex: '-1', hidden: true },
        h('button', { role: 'menuitem', onclick: go('profile') }, icons.face(), 'Your profile'),
        h('button', { role: 'menuitem', onclick: go('settings') }, icons.knobs(), 'Settings'),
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
  function nameKeys(week) {
    const seen = {};
    for (const p of week.days.flatMap((d) => d.purchases).reverse()) {
      const key = [p.date, p.name, p.amount].join('|');
      seen[key] = (seen[key] || 0) + 1;
      keys.set(p, `${key}|${seen[key]}`);
    }
  }
  const keysOf = (week) => week.days.flatMap((d) => d.purchases).map((p) => keys.get(p));

  const paidAs = ({ currency, amount }) => (amount ? money(currency, amount) : `in ${currency}`);

  function row(p) {
    const back = p.amount < 0;
    const how = { transfer: 'bank transfer', debit: 'direct debit' }[p.way.kind];
    return h(
      'li',
      h(
        'button.buy',
        { 'data-k': keys.get(p), onclick: (e) => budget.details(p, e.currentTarget) },
        face(buyer(p.by)),
        h(
          'span.what',
          h('b', p.name),
          h('small', capital([p.time, how, back && 'money back'].filter(Boolean).join(', '))),
        ),
        h(
          'span.sum',
          h(`em${back ? '.back' : ''}`, (back ? '+' : '') + euro(Math.abs(p.amount))),
          p.original && h('small', paidAs(p.original)),
        ),
      ),
    );
  }

  function dayName(date) {
    const ago = daysBetween(date, view.page.today);
    return ago === 0 ? 'Today' : ago === 1 ? 'Yesterday' : weekday(date);
  }

  function sections(ago) {
    const week = weekAt(ago);
    if (!week) return bones();
    nameKeys(week);
    if (week.days.length) {
      return week.days.map((d) =>
        h(
          'section',
          h(
            '.day',
            { 'data-k': d.date },
            h('h3', ago ? weekday(d.date) : dayName(d.date)),
            h('span', euro(d.total)),
          ),
          h('ul', d.purchases.map(row)),
        ),
      );
    }
    return ago
      ? [h('.none', h('h3', 'Nothing was spent'), WEEK.noPurchases)]
      : [h('.none', icons.sun(), h('h3', 'Nothing spent yet'), WEEK.soon)];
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
      h('h3', WEEK.failed),
      'Check your connection and try again.',
      h(
        'button.btn',
        {
          onclick: () => {
            for (const list of listsOf(ago)) list.replaceChildren(...bones());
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
  const madeOf = () => JSON.stringify([view.page.week.days, view.page.people, view.page.today]);

  // The list changes: rows that stay glide to their place, new ones open up.
  function relist() {
    const now = pager.firstElementChild;
    if (!view.ago && now?.ago === 0 && now.made === madeOf()) return;
    const old = new Map($$('[data-k]', pager).map((e) => [e.dataset.k, e.getBoundingClientRect().top]));
    const focused = pager.contains(document.activeElement) && document.activeElement.dataset.k;
    // Someone reading further down keeps what they are reading where it is.
    const edgeOfView = home.getBoundingClientRect().top + BAR;
    const isDeep = home.scrollTop > dock();
    const list = listEl(view.ago);
    pager.replaceChildren(list);
    const rows = $$('[data-k]', list);
    if (isDeep) {
      const anchor = rows.find((e) => e.matches('.buy') && old.get(e.dataset.k) >= edgeOfView);
      if (anchor) home.scrollTop += anchor.getBoundingClientRect().top - old.get(anchor.dataset.k);
    }
    if (focused) rows.find((e) => e.dataset.k === focused)?.focus({ preventScroll: true });
    if (!old.size) return;
    for (const e of rows) {
      const top = old.get(e.dataset.k);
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

  // The opening: the colour is there, then the amount counts, the bar fills and the purchases come in.
  function open() {
    view.settle?.();
    view.ago = 0;
    week.classList.remove('blank', 'stuck');
    home.classList.remove('new');
    pager.replaceChildren(listEl(0));
    paint(true);
    home.scrollTop = 0;
    scrolled();
    if (calm()) return;
    const total = big.value;
    const figures = $$('.split .n').map((el) => [el, el.value]);
    const parts = [...bar.children].map((el) => [el, el.style.cssText]);
    const zeros = (value) => value.replace(/\d/g, '0');
    roll(big, zeros(total), true);
    figures.forEach(([el, value]) => roll(el, zeros(value), true));
    parts.forEach(([el]) => (el.style.cssText = '--l:0%;--v:0%;transition:none'));
    bar.offsetWidth;
    parts.forEach(([el, css]) => (el.style.cssText = css));
    roll(big, total);
    figures.forEach(([el, value]) => roll(el, value));
    bar.classList.remove('shine');
    bar.offsetWidth;
    bar.classList.add('shine');
    [title, age, say, bar, split].forEach((el, i) =>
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
    move(paper, [{ translate: '0 60px' }, { translate: '0 0' }], { duration: 750 });
    enter();
  }

  // The shape of the page while there are no figures. It is also the very first thing there is, unseen.
  function placeholder() {
    view.settle?.();
    view.ago = 0;
    home.classList.remove('new');
    week.dataset.tone = 'ok';
    tint('ok');
    week.classList.add('wait');
    week.classList.toggle('stuck', stuck);
    cap.classList.remove('bare');
    text(title, 'Balance', 0, 6, true);
    text(say, ' ', 0, 8, true);
    age.hidden = !stuck;
    foot.hidden = false;
    for (const part of bar.children) vars(part, { '--l': '0%', '--v': '0%' });
    rowsOfSplit('budget', true);
    pill.classList.remove('on');
    if (view.page) {
      warn(true);
      account();
      if (stuck) sayAge(true);
    }
    pager.replaceChildren(h('.list', bones()));
    home.scrollTop = 0;
    fit();
  }

  // A screen of one colour with one thing to say, for when there is nothing else to show.
  function screen({ tone = 'ok', heading, body, button, withAccount }) {
    home.classList.add('new');
    first.dataset.tone = tone;
    tint(tone);
    pill.classList.remove('on');
    const full = h('.full', h('.art', icons.link()), h('h2', heading), h('p', body), button);
    const box = h('.acct');
    if (withAccount) account(box);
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
  }

  function notYet() {
    const isAdmin = me().admin;
    if (isOld()) {
      return screen({
        tone: 'old',
        heading: `${capital(bank())} needs reconnecting`,
        body: reconnectWords(),
        button: isAdmin && reconnect(`Reconnect ${bank()}`, 'white wide'),
        withAccount: true,
      });
    }
    const connectIt = `Connect ${view.page.bank || 'your bank'}`;
    screen({
      heading: isAdmin ? `${connectIt} to start` : 'Nearly ready',
      body: isAdmin
        ? 'The balance and the purchases of your account show up here. This page can read them, and can’t move money.'
        : `${admin().name} still has to connect ${bank()}. The balance shows up here after that.`,
      button: isAdmin && reconnect(connectIt, 'white wide'),
    });
  }

  function show() {
    const kind = kindOf(view.page);
    if (kind === 'week') open();
    else if (kind === 'loading') {
      week.classList.remove('blank');
      placeholder();
    } else notYet();
  }

  // A fresh answer for this week goes in where the old one was.
  function apply(page) {
    const before = view.page;
    take(page);
    budget.forgetHouse();
    const isSame = kindOf(page) === kindOf(before) && page.week?.start === before.week?.start;
    if (!isSame || view.ago > page.oldest) {
      stuck = false;
      earlierWeeks.clear();
      show();
    } else if (page.week) {
      const { ago } = view;
      if (!ago) relist();
      else if (JSON.stringify(before.people) !== JSON.stringify(page.people)) relist();
      paint(budget.stack.length > 0);
    } else if (kindOf(page) === 'loading') placeholder();
    else if (JSON.stringify(before) !== JSON.stringify(page)) notYet();
    prefetch();
  }

  // The weeks beside the one shown, so that a swipe has something to bring in, and the profile.
  function prefetch() {
    if (view.page.week) for (const ago of [view.ago, view.ago + 1, view.ago - 1]) load(ago);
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
      take(await api('GET', '/api/week?ago=0'));
    } catch (failure) {
      // Nobody has claimed the site yet, so this page has nothing to show.
      if (failure.code === 'setup') return location.replace('/setup');
      return screen({
        heading: 'The figures didn’t load',
        body: words(failure),
        button: h(
          'button.btn.white.wide',
          { onclick: failure.code === 'signed-out' ? () => location.reload() : again },
          h('span', failure.code === 'signed-out' ? 'Sign in again' : 'Try again'),
        ),
      });
    } finally {
      clearTimeout(slow);
    }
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

  // Reads what the server has, without the bank.
  async function reread() {
    try {
      const page = await api('GET', '/api/week?ago=0');
      whenStill(() => {
        apply(page);
        askBank();
      });
    } catch {
      // The figures stay, and their age goes on counting.
    }
  }

  // On opening, the page itself asks the bank for figures that are missing or no longer fresh.
  function askBank() {
    tries = 0;
    const { state } = view.page;
    if (nextTry()) {
      if (state === 'loading') giveUp();
    } else if (state === 'loading' || (state === 'live' && seconds() > 15 * 60)) refresh(false);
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
    if (view.busy || !before || isOld() || kindOf(before) === 'first') return;
    if (byPerson && (view.ago || budget.stack.length)) return;
    const justNow = seconds() < 60;
    view.busy = true;
    if (byPerson) {
      tries = 0;
      ring.dataset.s = 'busy';
      vars(ring, { opacity: 1 });
      toY(56);
    }
    if (before.week || stuck) sayAge();
    let page;
    let failure;
    const asked = api('POST', '/api/refresh').then(
      (answer) => (page = answer),
      (e) => (failure = e),
    );
    // The ring turns long enough to be seen.
    await Promise.all([asked, byPerson && wait(700)]);
    view.busy = false;
    const isLoading = page?.state === 'loading';
    const isFresh = page?.state === 'live' && !page.nextTry;
    if (isLoading && !page.nextTry && tries < 5) {
      tries++;
      setTimeout(() => refresh(false), 2000);
    } else if (isLoading || (failure && !before.week)) stuck = true;

    if (byPerson) {
      if (isFresh && before.week && before.week.start === page.week.start) {
        tellNews(before.week, page.week, justNow ? 'the last check' : when(before.updated));
      } else if (failure) toast(words(failure));
      if (isFresh) ring.dataset.s = 'done';
      else ringOff();
      setTimeout(() => toY(0, ringOff), isFresh ? 520 : 120);
    }
    if (page) whenStill(() => apply(page));
    else if (before.week) sayAge();
    else placeholder();
  }

  function tellNews(old, fresh, since) {
    nameKeys(old);
    nameKeys(fresh);
    const known = new Set(keysOf(old));
    const news = fresh.days.flatMap((d) => d.purchases).filter((p) => !known.has(keys.get(p)));
    if (news.length > 1) toast(`${news.length} new purchases`, true);
    else if (!news.length) toast(`Nothing new since ${since}`, true);
    else if (news[0].amount < 0) toast(`Money back, ${euro(-news[0].amount)}`, true);
    else toast(`1 new purchase, ${euro(news[0].amount)}`, true);
  }

  // To the bank's own page for approving access, which leads back here.
  async function connect(e) {
    const button = e.currentTarget;
    if (!view.page.bank) return location.assign('/setup');
    button.disabled = true;
    try {
      const { url } = await api('POST', '/api/connect', { country: '', name: '' });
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
    history.replaceState(null, '', address);
    if (result === 'done') toast(`${capital(bank())} connected`, true);
    else if (result === 'cancelled') toast('Not approved. Nothing has changed.');
    else if (result === 'no-account')
      toast('The account shown here wasn’t approved. Try again and include it.');
    else toast('The approval didn’t go through. Try again.');
  }

  // Coming back to a page left open counts as opening it.
  let left = 0;
  function comeBack() {
    if (view.page) reread();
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

  // ---- another week: by arrow, by key or by dragging the page sideways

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
    if (!view.page?.week) return;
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
      (y) => view.slide && shift(y),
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
    budget.sheet.hidden &&
    !view.busy &&
    !view.ago &&
    (view.page?.state === 'live' || (view.page?.state === 'loading' && stuck)) &&
    home.scrollTop <= 0;
  function pullTo(distance) {
    const y = distance <= 0 ? 0 : 110 * (1 - Math.exp(-distance / 190));
    const isFar = y > PULL;
    setY(y);
    if (y > 6 && age.dataset.on !== String(isFar)) {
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
    weekAt,
    me,
    admin,
    buyer,
    bank,
    when,
    paidAs,
    menu,
    openMenu,
    turn,
    bring,
    shift,
    dropSlide,
    unslide,
    stillAgain,
    canPull,
    pullTo,
    letGo,
    pullBack,
    stopPull: () => stopY?.(),
    pulled: () => Y,
    farPulled: () => Y > PULL + 10,
    reread,
    apply,
    connect,
    start,
  };

  measure();
  document.fonts.load('600 76px "Space Grotesk"').then(() => {
    measure();
    for (const s of $$('.num s'))
      if (!s.dead) vars(s, { width: widthOf(s.char, s.closest('.big') ? 0.02 : 0) });
  });
  placeholder();
}
