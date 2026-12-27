'use strict';
// The goals page. On the card, what is saved for goals and what they take. Below it the goals by what is to be done
// about them: those all saved, to be bought; those being saved for in the year ahead, as lanes on one scale of months
// from today to the day each finishes, the day it is wanted by a flag on it; those further off, under Later; those
// nobody saves for, each with the one press that changes that; and the bought ones.
{
  const { $, $$, h, vars, icons, move, calm, toast, didNotLoad, addDays, daysBetween, day, cash } = kit;
  const G = budget.goals;
  const { money } = G;
  const HORIZON = 365; // the lanes show the year ahead
  const SHORTEST = 28; // px: a goal three weeks away still has a lane to see

  const flagPole = kit.drawing(
    '<svg aria-hidden="true" width="18" height="26" viewBox="0 0 18 26" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 25V2.5M4.5 3h9l-2.2 3 2.2 3h-9"></path></svg>',
  );
  // ---- where a goal stands

  const isDone = (g) => g.state === 'done' || g.state === 'bought';
  const shareOf = (g) => (isDone(g) ? 1 : Math.min(1, g.saved / g.price));
  // A row's figures in the budget's currency, which a change of rate between two reads leaves as they were.
  const ownOf = (g) => g.own || g;

  // The day a goal's own saving finishes it, and nothing where nobody saves for it: a day it could have is offered on
  // a button, never shown as one it has.
  const finishOf = (g) => (isDone(g) || g.dormant ? '' : g.finish);
  function placeOf(g) {
    if (isDone(g)) return g.state;
    if (!finishOf(g)) return 'idle';
    return finishOf(g) > addDays(G.data().today, HORIZON) ? 'later' : 'near';
  }
  const byDate = (list) => [...list].sort((a, b) => finishOf(a).localeCompare(finishOf(b)) || a.name.localeCompare(b.name));

  // ---- the scale: today on the left, the month after the last date of the year ahead on the right

  const firstOfMonth = (year, month) => new Date(Date.UTC(year, month, 1)).toISOString().slice(0, 10);
  function scaleFor(near) {
    const { today } = G.data();
    const edge = addDays(today, HORIZON);
    let last = addDays(today, 92);
    for (const g of near) {
      const date = finishOf(g);
      if (date > last) last = date;
      if (g.target && g.target <= edge && g.target > last) last = g.target;
    }
    const [lastYear, lastMonth] = last.split('-').map(Number);
    const end = firstOfMonth(lastYear, lastMonth);
    const total = daysBetween(today, end);
    const x = (date) => Math.max(0, Math.min(100, (daysBetween(today, date) / total) * 100));
    const [year, month] = today.split('-').map(Number);
    const months = [];
    for (let k = 0; ; k++) {
      const first = firstOfMonth(year, month + k);
      if (first >= end) break;
      months.push(first);
    }
    // The scale begins at today, which has its own label, and the first month shown of a new year carries the year.
    const GAP = 15;
    const every = months.length > 8 ? 3 : months.length > 5 ? 2 : 1;
    const ticks = months.map((m) => ({ m, x: x(m) }));
    const shown = [];
    ticks.forEach((t, i) => {
      if (i % every !== every - 1 || t.x < (shown.length ? GAP : 25) || t.x > 94) return;
      if (shown.every((s) => Math.abs(s.x - t.x) >= GAP)) shown.push(t);
    });
    let years = today.slice(0, 4);
    for (const t of shown) {
      t.year = t.m.slice(0, 4) !== years;
      years = t.m.slice(0, 4);
    }
    return { x, end, ticks: shown };
  }
  const axis = (scale) =>
    h(
      '.gl-axis',
      { 'aria-hidden': 'true' },
      h('span.gl-start', 'Today'),
      scale.ticks.map((t) => vars(h('span', day(t.m, t.year ? { month: 'short', year: 'numeric' } : { month: 'short' })), { '--x': `${t.x}%` })),
    );
  const grid = (scale) =>
    h('.gl-grid', { 'aria-hidden': 'true' }, scale.ticks.map((t) => vars(h('i'), { '--x': `${t.x}%` })));

  const flagged = (g, scale) => g.target >= G.data().today && g.target <= scale.end;

  // ---- what was last on show, so that a change can be seen moving

  let shown;
  const forget = () => (shown = { lanes: new Map(), saved: new Map(), dates: new Map(), part: null });
  // How far a goal was filled when last drawn; asking notes how far it is now.
  function wasSaved(g) {
    const was = shown.saved.get(g.id);
    shown.saved.set(g.id, shareOf(g));
    return was;
  }

  // The ring of a near finish is drawn later than its day, so the flag beside it keeps to its side, not to its day.
  function besideRing(target, date, scale) {
    const ring = `max(${scale.x(date)}cqi, ${SHORTEST}px)`;
    if (target >= date) return `max(${scale.x(target)}cqi, ${ring} + 11px)`;
    const { today } = G.data();
    return `min(${ring} * ${daysBetween(today, target) / daysBetween(today, date)}, ${ring} - 11px)`;
  }

  // A goal's lane: a bar from today to its finish, filled as far as it is saved; past its target only a thin
  // line in the late colour.
  function lane(g, scale, { first, laneWidth }) {
    const date = finishOf(g);
    const fx = scale.x(date);
    const flagAt = flagged(g, scale) && besideRing(g.target, date, scale);
    const cut = G.isLate(g) ? flagAt || '0px' : '100%';
    const share = shareOf(g);
    const barOf = (cls, fill, styles) => vars(h(`.gl-bar${cls}`, fill), styles);
    const fill = vars(h('i.gl-fill'), { '--p': share });
    const bar = barOf('', fill, { '--w': `${fx}%`, '--t': cut });
    const end = vars(h('span.gl-end'), { '--x': `${fx}%` });
    const flag = flagAt && vars(h('span.gl-flag', flagPole()), { '--x': flagAt });
    const el = h('.gl-lane', grid(scale), bar, end, flag);

    const was = shown.lanes.get(g.id);
    const before = wasSaved(g) ?? share;
    shown.lanes.set(g.id, { x: fx, date });
    const appear = (parts, delay) => parts.filter(Boolean).forEach((part) => move(part, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, delay, easing: 'ease-out' }));
    const grow = (delay) => move(bar, [{ transform: 'scaleX(0)' }, { transform: 'none' }], { duration: 640, delay });
    if (first) {
      grow(250);
      appear([end, flag], 690);
      return el;
    }
    if (calm()) return el;
    if (!was) {
      grow(0);
      appear([end, flag], 440);
      return el;
    }
    // First the fill grows to what is saved now, on the lane as it was; then the lane draws in to its new date.
    const width = (x) => Math.max(SHORTEST, (x / 100) * laneWidth);
    const [from, to] = [width(was.x), width(fx)];
    const filled = Math.abs(before - share) > 1e-4;
    if (Math.abs(from - to) < 0.5) {
      if (filled) move(fill, [{ transform: `scaleX(${before})` }, { transform: `scaleX(${share})` }], { duration: 700 });
      return el;
    }
    // A stand-in as wide as the longer of the two plays it. It is cut by sliding a window one way and what is in
    // it the other, so that its ends stay round and only transforms move.
    const wide = Math.max(from, to);
    const saves = h('i.gl-fill');
    const inner = barOf('', saves, { '--w': '100%', '--t': cut });
    const cutter = vars(h('.gl-play', inner), { '--w': `${wide}px` });
    const step1 = filled ? 650 : 0;
    const step2 = 700;
    const scaled = (p, w) => ({ transform: `scaleX(${(p * w) / wide})` });
    const at = (x) => ({ transform: `translateX(${x}px)` });
    bar.after(cutter);
    move(bar, [{ opacity: 0 }, { opacity: 0 }], { duration: step1 + step2, easing: 'linear' });
    if (step1) move(saves, [scaled(before, from), scaled(share, from)], { duration: step1 });
    move(saves, [scaled(share, from), scaled(share, to)], { duration: step2, delay: step1, fill: step1 ? 'forwards' : 'both' });
    move(cutter, [at(from - wide), at(to - wide)], { duration: step2, delay: step1, fill: 'both' }).onfinish = () => cutter.remove();
    move(inner, [at(wide - from), at(wide - to)], { duration: step2, delay: step1, fill: 'both' });
    move(end, [at(from - to), { transform: 'none' }], { duration: step2, delay: step1 });
    // Only an earlier date wins time: a lane also moves when the scale does.
    if (from > to && date < was.date) {
      const won = vars(h('i.gl-won'), { '--a': `${fx}%`, '--b': `${was.x}%` });
      el.insertBefore(won, bar);
      move(won, [{ opacity: 0 }, { opacity: 1, offset: 0.05 }, { opacity: 1, offset: 0.6 }, { opacity: 0 }], {
        duration: 1500,
        delay: step1,
        easing: 'linear',
        fill: 'both',
      }).onfinish = () => won.remove();
    }
    return el;
  }

  // ---- last week's leftover: one goal chosen for it, and how much sooner that one finishes

  let chosen = null;
  function offer() {
    const d = G.data();
    const o = d.leftover;
    if (!o) return null;
    const open = d.goals.filter((g) => !g.dormant && !isDone(g) && g.price > g.saved);
    let g = open.find((one) => one.id === chosen);
    if (!g) {
      const rest = open.filter((one) => !one.ready);
      const behind = rest.filter((one) => one.state === 'late' || one.state === 'over-date').sort((a, b) => b.off - a.off);
      g = behind[0] || rest.filter((one) => one.finish).sort((a, b) => shareOf(b) - shareOf(a))[0] || rest[0] || open[0];
    }
    if (!g) return null;
    const amount = Math.min(o.amount, g.price - g.saved);
    const then = G.finishWith(g, amount);
    const gain = then ? g.periods - then.periods : 0;
    const days = daysBetween(o.first, o.last) + 1;
    const span = days <= 1 ? 'yesterday' : days <= 7 ? 'last week' : 'last month';
    // The offer is cut to what Extra holds and to what a goal still needs, so it is what the period left only
    // where neither can have cut it and this goal takes all of it.
    const sums = d.own || { extra: d.extra, leftover: o.amount };
    const needed = Math.max(...open.map((one) => ownOf(one).price - ownOf(one).saved));
    const all = amount === o.amount && sums.leftover < sums.extra && sums.leftover < needed;
    return { g, open, amount, gain, span, all };
  }

  // Puts the focus on a goal's card or what stands in its place. For the keyboard it is brought into view too; a
  // press with a pointer or a finger never moves the page.
  function focusOn(el) {
    el.focus({ preventScroll: true });
    if (!el.matches(':focus-visible')) return;
    (el.closest('.gl-card') || el).scrollIntoView({ block: 'nearest', behavior: calm() ? 'instant' : 'smooth' });
  }

  // Where the focus goes once a button's save has held: the button goes with it, so to the goal it was about.
  function past(button, id) {
    const card = $(`[data-key="goal${id}"]`, page.panel);
    if (card && [button, document.body].includes(document.activeElement)) focusOn(card);
  }
  function tryAgain(button, focused, relabel) {
    button.disabled = false;
    if (focused && document.activeElement === document.body) button.focus({ preventScroll: true });
    relabel();
  }

  // The saves of the page's own buttons, by what they save: the leftover's is one, whichever goal it is for, so that all
  // of its tries are told here. Each is told by the button last pressed for it, and said gives the words of one that held.
  const buttons = new Map();
  function save(what, button, relabel, said, kind, ask) {
    let one = buttons.get(what);
    if (!one) {
      const mine = { tell: (told) => saved(mine, told) };
      buttons.set(what, (one = mine));
    }
    Object.assign(one, { button, relabel, said, focused: document.activeElement === button });
    button.disabled = true;
    G.press(kind, ask, one.tell);
  }
  async function saved({ button, relabel, said, focused }, { state, kind, stored, answer, ask, why, again, loaded }) {
    if (again) return;
    if (state !== 'held') {
      tryAgain(button, focused, relabel);
      return G.say(G.unsaid(why, kind, state));
    }
    if (focused) past(button, stored.goal);
    G.say(said(stored, answer, ask[2]), true);
    // Saved, but not read back: the button may be tried again, for the same amount.
    if (!(await loaded)) button.disabled = false;
  }
  // How much sooner is known only from the answer to the save itself.
  function pouredSaid(stored, { before: was, after: now }, { amount, currency }) {
    const sooner = was?.finish && now && (now.finish || now.state === 'done') ? was.periods - now.periods : 0;
    return sooner > 0 ? `${G.count(sooner)} sooner · ${stored.name}` : G.storedSaid(stored, amount, currency);
  }

  function offerCard(of) {
    if (!of) return null;
    const { g, open, amount, gain, span, all } = of;
    const code = G.data().currency.code;
    const figure = money(G.even(amount));
    // Which goal gets it: the browser's own list, laid over the goal's name.
    const pick = h(
      'select',
      {
        'aria-label': 'Goal for the leftover',
        'data-key': 'pick',
        onchange: () => {
          chosen = +pick.value;
          draw();
        },
      },
      [...open].sort((a, b) => a.name.localeCompare(b.name)).map((one) => h('option', { value: one.id, selected: one.id === g.id }, one.name)),
    );
    const label = h('span', 'Put in');
    const button = h(
      'button.btn.gl-pour',
      {
        type: 'button',
        'data-key': 'pour',
        'aria-label': `Put ${figure} in ${g.name}`,
        onclick: () => {
          const relabel = () => {
            label.textContent = 'Retry';
            button.setAttribute('aria-label', `Retry: put ${figure} in ${g.name}`);
          };
          save('leftover', button, relabel, pouredSaid, 'leftover', ['POST', `/${g.id}/moves`, { kind: 'leftover', amount, currency: code }]);
        },
      },
      label,
      icons.tick(),
    );
    return h(
      'section.gl-offer',
      { 'data-glide': 'offer' },
      h('span.gl-lefticon', icons.in()),
      h(
        'span.gl-t',
        h('b', all ? `${span[0].toUpperCase()}${span.slice(1)} left ` : '', h('span.gl-num', figure), all ? '' : ` from ${span}`),
        h('span.gl-toline', h('label.gl-to', h('span', g.name), icons.down(), pick), gain > 0 && h('span.gl-sooner', `${G.count(gain)} sooner`)),
      ),
      button,
    );
  }

  // ---- the cards

  // The goal's tile: its category inside a ring that fills as it is saved.
  const tile = (g) => h('span.gl-tile', G.ring(`r${g.id}`, shareOf(g), { size: 40, width: 3, cls: isDone(g) ? 'gl-full' : '' }), G.catTile(g));
  // A bought goal's money is released, and one all saved holds its price, so only that is left to say.
  const priceOf = (g) => money(G.even(g.price, g.currency), false, g.currency);
  const figures = (g) =>
    h(
      'span.gl-line2',
      h(
        'small',
        isDone(g) ? priceOf(g) : [money(G.even(g.saved, g.currency), false, g.currency), ' ', h('span.approx', `/ ${priceOf(g)}`)],
      ),
      g.owners.length > 1 && G.owners(g),
    );
  // Off the lanes, what is saved still shows as a line that fills.
  function mini(g) {
    const share = shareOf(g);
    const fill = vars(h('i'), { '--p': share });
    const was = wasSaved(g);
    shown.lanes.delete(g.id);
    if (was != null && Math.abs(was - share) > 1e-4 && !calm()) move(fill, [{ transform: `scaleX(${was})` }, { transform: `scaleX(${share})` }], { duration: 900 });
    return h(`span.gl-mini${isDone(g) ? '.gl-full' : ''}`, { 'aria-hidden': 'true' }, fill);
  }
  // A date that changed slides in, so the eye catches it.
  function dateEl(g, text, cls = '') {
    const el = h(`em${cls}`, text);
    const was = shown.dates.get(g.id);
    shown.dates.set(g.id, text);
    if (was && was !== text && !calm()) move(el, [{ opacity: 0, transform: 'translateY(6px)' }, { opacity: 1, transform: 'none' }], { duration: 420, delay: 250 });
    return el;
  }
  // A goal's card is one surface: its button is stretched over all of it, so it lights up and presses whole.
  const head = (g, ...parts) =>
    h('button.gl-head', { type: 'button', 'data-key': `goal${g.id}`, onclick: () => budget.goalSheets.open(g.id) }, parts);

  // The goals Extra can pay the rest of today, together: the smallest rests first, for as long as it lasts.
  let covers = new Set();
  function covered() {
    let left = G.data().extra;
    const ready = G.data().goals.filter((g) => g.ready && !isDone(g));
    const fits = ready.sort((a, b) => a.price - a.saved - (b.price - b.saved)).filter((g) => (left -= g.price - g.saved) >= 0);
    return new Set(fits.map((g) => g.id));
  }

  function nearCard(g, scale, how) {
    return h(
      `.gl-card${flagged(g, scale) ? '' : '.gl-flat'}`,
      { 'data-goal': g.id, 'data-glide': `goal${g.id}` },
      head(
        g,
        tile(g),
        h('span.gl-t', h('b', g.name), figures(g)),
        h('span.gl-when', dateEl(g, G.date(finishOf(g))), G.wanted(g), covers.has(g.id) && G.covered()),
      ),
      h('.gl-under', { 'aria-hidden': 'true' }, lane(g, scale, how)),
    );
  }

  // One press for one goal: what it does, and what comes of it. It holds at once, and the goal goes to where it then
  // belongs.
  function offered(g, what, does, then, said, kind, ask) {
    const label = h('b', does);
    const button = h(
      'button.gl-fix',
      {
        type: 'button',
        'data-key': `fix${g.id}`,
        // By its words, so that a press meant for one offer never takes another drawn in its place.
        'aria-label': [does, then].filter(Boolean).join(', '),
        onclick: () => {
          const relabel = () => {
            label.textContent = `Retry · ${does}`;
            button.setAttribute('aria-label', [label.textContent, then].filter(Boolean).join(', '));
          };
          save(`${what} ${g.id}`, button, relabel, said, kind, ask);
        },
      },
      label,
      then && h('span', then),
    );
    return button;
  }
  // What would finish a goal that nothing finishes, or not in years: the rest of its price where Extra holds it, else
  // an amount each period.
  function offerFor(g) {
    const code = G.data().currency.code;
    if (!finishOf(g) && covers.has(g.id)) {
      const amount = g.price - g.saved;
      const does = `Put in ${g.saved ? 'the rest, ' : ''}${money(G.even(amount))}`;
      const said = (stored) => G.storedSaid(stored, amount, code);
      return offered(g, 'rest', does, 'from Extra', said, 'put-in', ['POST', `/${g.id}/moves`, { kind: 'put-in', amount, currency: code }]);
    }
    const amount = g.nearer || g.suggested?.amount;
    if (!amount) return null;
    const { date } = g.nearer ? G.finishFor(amount, g.price - g.saved, g) : { date: g.suggested.finish };
    const said = (stored, { after }) => (after ? G.savingSaid(after, amount) : G.storedSaid(stored, amount, code));
    return offered(g, 'saving', `Save ${money(G.even(amount))} a ${G.data().every}`, `done ${G.date(date)}`, said, 'saving', [
      'PUT',
      `/${g.id}/saving`,
      { amount, currency: code },
    ]);
  }

  // Off the lanes: further away than the year, saved for by nobody, or done.
  function row(g, place) {
    const right = {
      later: () => [dateEl(g, G.far(finishOf(g))), G.wanted(g), covers.has(g.id) && G.covered()],
      idle: () => [G.wanted(g), G.pill(g)],
      done: () => [],
      bought: () => [g.bought && h('em.approx', G.date(g.bought))],
    }[place]();
    let under = ['later', 'idle'].includes(place) && offerFor(g);
    const ask = (label, cls) =>
      h(`button.gl-fix${cls}`, { type: 'button', 'data-key': `fix${g.id}`, onclick: () => budget.goalSheets.bought(g.id) }, h('b', label));
    if (place === 'done') under = ask('Bought it?', '');
    // One never tied to its purchase leaves that purchase in the week's spending, so it goes on asking.
    if (place === 'bought' && !g.purchase && !g.purchaseHidden && !g.dormant) under = ask('Pick purchase', '.gl-soft');
    return h(
      '.gl-card.gl-row',
      { 'data-goal': g.id, 'data-glide': `goal${g.id}` },
      head(g, tile(g), h('span.gl-t', h('b', g.name), h('span.gl-figs', figures(g), !isDone(g) && mini(g))), h('span.gl-when', right)),
      under && h('.gl-fixrow', under),
    );
  }

  // ---- the card: what is saved, what that takes from each budget, when it is all there, and what more could go in

  // Euros big and cents small, as the week's balance is, and no cents where there are none.
  function bigMoney(amount) {
    const { currency } = G.data();
    const full = cash(amount, currency);
    if (!currency.decimals) return full;
    if (amount % 10 ** currency.decimals === 0) return money(amount);
    const at = full.length - currency.decimals - 1;
    return [full.slice(0, at), h('small', full.slice(at))];
  }

  const top2 = (title, about) => h('.deck-head', h('b', title), h('small', about));
  // One in another currency than the budget's counts in no figure.
  function topFigures() {
    const d = G.data();
    const counted = d.goals.filter((g) => !g.dormant && g.state !== 'bought');
    const price = counted.reduce((sum, g) => sum + G.even(g.price), 0);
    const saved = counted.reduce((sum, g) => sum + G.even(g.saved), 0);
    // With no goal there is nothing saved: what could go into one today.
    if (!price) {
      return [h('.deck-head', h('b', d.extra < 0 ? 'Extra' : 'Extra, on top of the budget')), h(`.gl-big${d.extra < 0 ? '.gl-neg' : ''}`, h('span', bigMoney(d.extra)))];
    }
    const line = (label, value, cls = '') => h(`div${cls}`, h('dt', label), h('dd', value));
    const part = Math.min(1, d.saved / price);
    const total = vars(h('i'), { '--v': part });
    if (shown.part != null && part && Math.abs(shown.part - part) > 1e-3 && !calm()) {
      const filled = (share) => ({ transform: `translateX(${(share - 1) * 100}%)` });
      move(total, [filled(shown.part), filled(part)], { duration: 700 });
    }
    shown.part = part;
    // The day the last of them finishes, and of how many that is said.
    const open = counted.filter((g) => !isDone(g));
    const dated = byDate(open.filter(finishOf));
    const last = dated.length ? finishOf(dated.at(-1)) : '';
    const whose = dated.length < open.length ? `${dated.length} of ${open.length} finish by` : open.length > 1 ? 'All finish by' : 'Finishes';
    return [
      top2('Saved for goals', 'Still in the bank'),
      h('.gl-big', h('span', bigMoney(saved)), h('span.gl-ofall', `of ${money(price)}`)),
      h('.gl-total', { 'aria-hidden': 'true' }, total),
      h(
        'dl.gl-lines',
        line(`From each ${d.every}’s budget`, d.budget == null ? 'No budget' : money(G.even(d.saving))),
        last && line(whose, G.date(last)),
        line('Extra', money(d.extra), `.gl-x${d.extra < 0 ? '.gl-neg' : ''}`),
      ),
    ];
  }

  // ---- the page

  let page = null; // { p, figures, panel }

  // The big figure shrinks to the room it has.
  function fit() {
    const big = $('.gl-big', page.figures);
    if (!big?.clientWidth) return;
    vars(big, { '--fs': '' });
    const room = page.figures.clientWidth;
    if (room > 0 && big.scrollWidth > room) {
      vars(big, { '--fs': `${Math.floor((parseFloat(getComputedStyle(big).fontSize) * room) / big.scrollWidth)}px` });
    }
  }

  function top(parts) {
    page.figures.replaceChildren(...parts);
    fit();
  }

  const heading = (title, extra) => h('.gl-rhead', { 'data-glide': title }, h('h2', title), extra);
  const section = (title, cls, ...parts) => h(`section${cls}`, heading(title), parts);
  const newGoal = () =>
    h(
      'button.gl-new',
      { type: 'button', 'data-key': 'new', 'data-glide': 'new', onclick: () => budget.goalSheets.add() },
      h('span.av.plus', icons.plus()),
      h('b', 'New goal'),
    );
  const empty = () =>
    h(
      '.gl-empty',
      h('.gl-lane.gl-demo', { 'aria-hidden': 'true' }, h('.gl-bar'), h('span.gl-end'), h('span.gl-flag', flagPole())),
      h('h2', 'No goals yet'),
      h('button.btn.main', { type: 'button', 'data-key': 'new', onclick: () => budget.goalSheets.add() }, h('span', 'New goal')),
    );

  // ---- a redraw seen as movement: what stays glides from where it stood, and the leftover's offer folds away

  const pieces = () => $$('[data-glide]', page.panel);
  // Where each piece is as seen, a glide still under way included, so that the next one starts from there.
  const places = () => new Map(pieces().map((el) => [el.dataset.glide, { el, box: el.getBoundingClientRect() }]));

  function glide(was) {
    // All are measured before any is moved.
    const now = pieces().map((el) => ({ el, from: was.get(el.dataset.glide)?.box, to: el.getBoundingClientRect() }));
    let furthest;
    let most = 0;
    for (const { el, from, to } of now) {
      if (!from) {
        move(el, [{ opacity: 0, transform: 'translateY(10px)' }, { opacity: 1, transform: 'none' }], { duration: 360, delay: 160 });
        continue;
      }
      const [x, y] = [from.left - to.left, from.top - to.top];
      if (Math.abs(x) < 0.5 && Math.abs(y) < 0.5) continue;
      // Cards that cross hide one another, the one that travels furthest on top.
      if (el.dataset.goal) {
        el.classList.add('gl-moving');
        if (Math.abs(y) > most) [furthest, most] = [el, Math.abs(y)];
      }
      move(el, [{ transform: `translate(${x}px, ${y}px)` }, { transform: 'none' }]).onfinish = () => el.classList.remove('gl-moving', 'gl-over');
    }
    furthest?.classList.add('gl-over');
    const offered = was.get('offer');
    if (offered && !now.some(({ el }) => el.dataset.glide === 'offer')) foldAway(offered);
  }

  // ---- a press does what it was aimed at or nothing, though the list is drawn again around it

  const UNSEEN = 300; // ms: sooner after a draw than this, a press was aimed at what stood there before it
  const LONGEST = 300; // ms: a long press, or some in a row, hold the list no longer
  const TAP = 100; // ms: the click of a finger comes this long after it is lifted, or not at all
  // The leftover's button is another once it is for another goal or amount.
  const nameOf = (button) => button && `${button.dataset.key} ${button.getAttribute('aria-label') || ''}`;
  const buttonAt = (el) => el.closest?.('.gl-panel button[data-key]');

  let stood = []; // where the buttons were before each draw of the last moment
  let aimed; // the button the last press was meant for, by name
  let holding = 0; // the timer that ends a press under way
  let since = 0; // when the list began to be held
  let held = []; // the glides it holds
  let owed = false; // whether a draw waits for its end

  const buttonsNow = () =>
    $$('button[data-key]', page.panel).map((el) => ({
      name: nameOf(el),
      box: (el.matches('.gl-head') ? el.parentNode : el).getBoundingClientRect(),
    }));
  const under = (buttons, { clientX: x, clientY: y }) =>
    buttons.findLast(({ box }) => x >= box.left && x < box.right && y >= box.top && y < box.bottom)?.name;

  function letGo() {
    holding = 0;
    held.splice(0).forEach((one) => one.play());
    if (!owed) return;
    owed = false;
    show();
  }
  const letGoIn = (ms) => {
    clearTimeout(holding);
    holding = setTimeout(letGo, Math.min(ms, since + LONGEST - performance.now()));
  };
  function holdStill() {
    if (!holding) since = performance.now();
    for (const one of pieces().flatMap((el) => el.getAnimations())) {
      const at = one.currentTime;
      one.pause();
      // A pause alone takes hold a frame later, and the card would have left the finger by then.
      one.currentTime = at;
      held.push(one);
    }
    letGoIn(LONGEST);
  }

  addEventListener(
    'pointerdown',
    (e) => {
      if (!e.isPrimary) return;
      const name = nameOf(buttonAt(e.target));
      const moved = stood.some(({ time, buttons }) => e.timeStamp - time < UNSEEN && under(buttons, e) !== name);
      aimed = moved ? undefined : name;
      if (page?.panel.contains(e.target)) holdStill();
    },
    true,
  );
  for (const end of ['pointerup', 'pointercancel']) addEventListener(end, () => holding && letGoIn(TAP), true);
  addEventListener(
    'click',
    (e) => {
      if (holding) letGoIn(0);
      const button = buttonAt(e.target);
      // One of a key, a screen reader or a script has no place, and is never aimed amiss.
      if (!button || !e.detail || nameOf(button) === aimed) return;
      e.stopPropagation();
      e.preventDefault();
    },
    true,
  );

  // The offer as it was, left where it stood while it goes, out of reach of a press or a screen reader.
  function foldAway({ el, box }) {
    const panel = page.panel.getBoundingClientRect();
    delete el.dataset.glide;
    $$('[data-key]', el).forEach((one) => delete one.dataset.key);
    el.inert = true;
    el.setAttribute('aria-hidden', 'true');
    el.classList.add('gl-leaving');
    const top = box.top - panel.top + page.panel.scrollTop;
    page.panel.append(vars(el, { top: `${top}px`, left: `${box.left - panel.left}px`, width: `${box.width}px` }));
    const gone = [{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'scaleY(0.4)' }];
    move(el, gone, { duration: 260, easing: 'ease-out', fill: 'forwards' }).onfinish = () => el.remove();
  }

  // A goal that has just reached its price fills its lane and ring where it stands, before it goes to Done.
  function fillUp() {
    return G.data().goals.flatMap((g) => {
      const card = g.state === 'done' && $(`.gl-card[data-goal="${g.id}"]`, page.panel);
      if (!card || card.matches('.gl-reached *, .gl-finished *, [data-full]')) return [];
      card.dataset.full = '';
      const from = wasSaved(g);
      const fill = $('.gl-lane > .gl-bar > .gl-fill, .gl-mini > i', card);
      $('.gl-ring', card).replaceWith(G.ring(`r${g.id}`, 1, { size: 40, width: 3 }));
      vars(fill, { '--p': 1 });
      // As long as the ring takes.
      return move(fill, [{ transform: `scaleX(${from})` }, { transform: 'none' }], { duration: 1100 });
    });
  }

  // Where the focus goes after a redraw: to what had it, else to that goal's card, else to the card after it or
  // before it, else to New goal.
  function refocus(key, cards) {
    const at = cards.indexOf(key.replace(/^fix/, 'goal'));
    const near = at < 0 ? [] : [...cards.slice(at), ...cards.slice(0, at).reverse()];
    return [key, ...near, 'new'].map((one) => $(`[data-key="${one}"]`, page.panel)).find(Boolean);
  }

  let drawn = 0;

  // first: the page is new, and its lanes grow from today.
  function draw(first = false) {
    drawn++;
    const d = G.data();
    const was = first || calm() ? new Map() : places();
    const at = (place) => d.goals.filter((g) => placeOf(g) === place);
    covers = covered();
    const near = byDate(at('near'));
    const scale = scaleFor(near);
    const how = { first, laneWidth: $('.gl-lane', page.panel)?.clientWidth || 280 };
    top(topFigures());
    const of = offer();
    const part = (title, cls, place, list = at(place)) => list.length > 0 && section(title, `.gl-later${cls}`, list.map((g) => row(g, place)));
    const focused = document.activeElement;
    const key = page.panel.contains(focused) && focused.dataset.key;
    const stood = key && focused.getBoundingClientRect().top;
    const cards = $$('.gl-head', page.panel).map((one) => one.dataset.key);
    page.panel.removeAttribute('aria-busy');
    // WebKit keeps no place of its own: what replaces the list would open at its top.
    const { scrollTop } = page.p.el;
    page.panel.replaceChildren(
      ...(d.goals.length
        ? [
            offerCard(of),
            part('All saved', '.gl-reached', 'done'),
            near.length > 0 &&
              h('section.gl-runway', h('.gl-rhead', { 'data-glide': 'axis' }, h('h2.sr', 'Being saved for'), axis(scale)), near.map((g) => nearCard(g, scale, how))),
            part('Later', '', 'later', byDate(at('later'))),
            part('Not saving', '', 'idle'),
            newGoal(),
            part('Bought', '.gl-finished', 'bought'),
          ].filter(Boolean)
        : [empty()]),
    );
    page.p.el.scrollTop = scrollTop;
    const next = key && refocus(key, cards);
    if (next) {
      // What stayed where it was is left alone: the page may have been scrolled away from it on purpose.
      if (next.dataset.key === key && Math.abs(next.getBoundingClientRect().top - stood) < 1) next.focus({ preventScroll: true });
      else focusOn(next);
    }
    // Measured before a scroll under way has moved anything.
    if (was.size) glide(was);
    budget.piggy?.moved();
  }

  const loading = () =>
    [70, 52, 64].map((width) =>
      h(
        '.bones',
        vars(h('i.bone'), { width: '40px', height: '40px', 'border-radius': '50%' }),
        h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })),
      ),
    );

  async function firstRead() {
    page.panel.setAttribute('aria-busy', 'true');
    page.panel.replaceChildren(...loading());
    const mine = page;
    if ((await G.read()) || page !== mine) return;
    page.panel.removeAttribute('aria-busy');
    const failed = didNotLoad(G.failure(), firstRead);
    $('h3', failed).ariaLevel = 2;
    page.panel.replaceChildren(failed);
  }

  // ---- changes, shown once no sheet is over them

  const { sheet } = budget;
  let waiting = false;
  let toCelebrate = [];
  function show() {
    if (!page?.panel.isConnected) return;
    if (!sheet.hidden) {
      if (waiting) return;
      waiting = true;
      new MutationObserver((_, watch) => {
        if (!sheet.hidden) return;
        watch.disconnect();
        waiting = false;
        show();
      }).observe(sheet, { attributes: true, attributeFilter: ['hidden'] });
      return;
    }
    if (holding) {
      owed = true;
      return;
    }
    // One left over from an earlier visit may no longer be so.
    toCelebrate = toCelebrate.filter(({ id, kind }) => {
      const g = G.goal(id);
      return g && (kind === 'done' ? g.state === 'done' : !isDone(g) && g.saved >= g.price / 2);
    });
    // While the lane fills, so that the full price is not kept waiting for it.
    for (const one of toCelebrate) if (one.kind === 'done') one.cheered ??= budget.goalSheets.cheerOn();
    // Lanes not yet on show grow from today.
    const first = !shown.lanes.size && !shown.saved.size;
    const filling = first || calm() ? [] : fillUp();
    if (filling.length) {
      const before = drawn;
      // Another change draws at once, and this one then has nothing left to do.
      Promise.all(filling.map((one) => one.finished)).then(
        () => drawn === before && show(),
        () => {},
      );
      return;
    }
    const filled = !!$('[data-full]', page.panel);
    const buttons = buttonsNow();
    // The goals take the place of the bones by fading in, and the panel glides if the figures above it grow.
    if ($('.bones', page.panel)) kit.swap(() => [page.panel, ...page.panel.children], () => draw(first));
    else draw(first);
    const time = performance.now();
    stood = stood.filter((one) => time - one.time < UNSEEN);
    if (buttons.length) stood.push({ time, buttons });
    // After the lane has moved, so that it is seen. Not over another page, should this one be left by then.
    const mine = page.p;
    for (const { id, kind, cheered } of toCelebrate.splice(0)) {
      const wait = kind === 'half' ? 700 : filled ? 600 : 1400;
      setTimeout(async () => {
        await cheered?.();
        if (budget.stack.at(-1) === mine) budget.goalSheets.celebrate(id, kind);
        // Left before it could be shown: kept for the next time Goals is drawn.
        else toCelebrate.push({ id, kind });
      }, wait);
    }
  }

  // The goals that a put-in of this person's has just taken past half, or to their price.
  function crossed(was, now) {
    return now.goals.flatMap((g) => {
      const before = was.goals.find((one) => one.id === g.id);
      const last = g.history[0];
      if (g.state === 'bought' || last?.person !== now.me || (last.kind !== 'put-in' && last.kind !== 'leftover')) return [];
      // The newest entry alone can be an old one, and the list is cut short, so money must have come in since.
      if (before && ownOf(g).saved <= ownOf(before).saved) return [];
      const [from, to] = [before ? before.saved / before.price : 0, g.saved / g.price];
      if (from < 1 && to >= 1) return [{ id: g.id, kind: 'done' }];
      return from < 0.5 && to >= 0.5 ? [{ id: g.id, kind: 'half' }] : [];
    });
  }

  G.on((was) => {
    if (was) toCelebrate.push(...crossed(was, G.data()));
    show();
  });

  budget.register('goals', (p) => {
    // The piggy stands on the bar in here.
    const hero = h('.gl-figures', top2('Saved for goals', 'Still in the bank'), h('.gl-big', '…'));
    const panel = h('.gl-panel');
    const root = budget.screen({ title: 'Goals', card: hero, body: panel });
    root.classList.add('gl-frame');
    page = { p, figures: hero, panel };
    p.again = G.read;
    chosen = null;
    forget();
    new ResizeObserver(() => page.figures === hero && fit()).observe(root);
    if (G.data()) {
      // What was last read is shown at once, and read again behind it. It is drawn once it is on the page.
      queueMicrotask(() => {
        // A read that finds nothing new tells nobody, so what is still to be shown is seen to here.
        if (toCelebrate.length) show();
        else draw(true);
        G.read();
      });
    } else firstRead();
    return root;
  });
}
