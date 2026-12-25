'use strict';
// The goals page. The goals of the year ahead are lanes on one scale of months: from today to the day each is
// done, filled as far as it is saved, its target a flag on it. Goals further off stand under Later, with a date.
{
  const { $, $$, h, vars, icons, move, calm, toast, face, didNotLoad, addDays, daysBetween, day, cash } = kit;
  const G = budget.goals;
  const { money } = G;
  const HORIZON = 365; // the lanes show the year ahead
  const SHORTEST = 28; // px: a goal three weeks away still has a lane to see

  const flagPole = kit.drawing(
    '<svg aria-hidden="true" width="18" height="26" viewBox="0 0 18 26" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 25V2.5M4.5 3h9l-2.2 3 2.2 3h-9"></path></svg>',
  );
  const later = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M4 10h11.5M11.5 5.5l4.5 4.5-4.5 4.5"></path></svg>',
  );

  // ---- where a goal stands

  const isDone = (g) => g.state === 'done' || g.state === 'bought';
  const shareOf = (g) => (isDone(g) ? 1 : Math.min(1, g.saved / g.price));
  // A row's figures in the budget's currency, which a change of rate between two reads leaves as they were.
  const ownOf = (g) => g.own || g;

  // The day a goal is done: by its saving, today where Extra could pay for it, or by the amount suggested.
  function finishOf(g) {
    if (isDone(g) || g.dormant) return null;
    if (g.finish) return { date: g.finish, kind: 'run' };
    if (g.ready && g.state !== 'paused') return { date: G.data().today, kind: 'ready' };
    return g.suggested ? { date: g.suggested.finish, kind: 'ghost' } : null;
  }
  function placeOf(g) {
    if (isDone(g)) return 'done';
    const f = finishOf(g);
    if (!f) return 'nodate';
    const { today } = G.data();
    if (f.date > `${+today.slice(0, 4) + 5}${today.slice(4)}`) return 'never';
    return f.date > addDays(today, HORIZON) ? 'later' : 'near';
  }
  const byDate = (list) => [...list].sort((a, b) => finishOf(a).date.localeCompare(finishOf(b).date) || a.name.localeCompare(b.name));

  // ---- the scale: today on the left, the month after the last date of the year ahead on the right

  const firstOfMonth = (year, month) => new Date(Date.UTC(year, month, 1)).toISOString().slice(0, 10);
  function scaleFor(near) {
    const { today } = G.data();
    const edge = addDays(today, HORIZON);
    let last = addDays(today, 92);
    for (const g of near) {
      const { date } = finishOf(g);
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
    // January carries its year and always shows; other months fill in where they do not crowd it.
    const GAP = 14;
    const ticks = months.map((m) => ({ m, x: x(m), year: m.slice(5, 7) === '01' }));
    const shown = ticks.filter((t) => t.year && t.x < 92).map((t) => ({ ...t, start: t.x < 8 }));
    const every = months.length > 8 ? 3 : months.length > 5 ? 2 : 1;
    ticks.forEach((t, i) => {
      if (t.year || i % every !== every - 1 || t.x < 6 || t.x > 94) return;
      if (shown.every((s) => Math.abs(s.x - t.x) >= (s.start ? GAP + 6 : GAP))) shown.push(t);
    });
    shown.sort((a, b) => a.x - b.x);
    return { x, end, ticks: shown };
  }
  const axis = (scale) =>
    h(
      '.gl-axis',
      { 'aria-hidden': 'true' },
      scale.ticks.map((t) =>
        vars(h(`span${t.year ? '.gl-year' : ''}${t.start ? '.gl-start' : ''}`, t.year ? t.m.slice(0, 4) : day(t.m, { month: 'short' })), {
          '--x': `${t.x}%`,
        }),
      ),
    );
  const grid = (scale) =>
    h('.gl-grid', { 'aria-hidden': 'true' }, scale.ticks.map((t) => vars(h(`i${t.year ? '.gl-year' : ''}`), { '--x': `${t.x}%` })));

  const flagged = (g, scale) => g.target >= G.data().today && g.target <= scale.end;
  const inFull = (date) => day(date, { day: 'numeric', month: 'long', year: 'numeric' });

  // ---- what was last on show, so that a change can be seen moving

  let shown;
  const forget = () => (shown = { lanes: new Map(), saved: new Map(), dates: new Map(), part: null });
  // How far a goal was filled when last drawn; asking notes how far it is now.
  function wasSaved(g) {
    const was = shown.saved.get(g.id);
    shown.saved.set(g.id, shareOf(g));
    return was;
  }

  // The ring of a near finish is drawn later than its day, so what stands beside it keeps to its side, not to its day.
  function besideRing(target, next, { date, kind }, scale) {
    const { today } = G.data();
    const at = (of) => `max(${scale.x(of)}cqi, ${SHORTEST}px)`;
    const ring = at(date);
    const nextAt = next && `min(${at(next)}, ${ring} - 16px)`;
    if (!target) return { nextAt };
    if (target >= date) return { nextAt, flagAt: `max(${scale.x(target)}cqi, ${ring} + ${kind === 'ready' ? 13 : 11}px)` };
    const onDay = `${ring} * ${daysBetween(today, target) / daysBetween(today, date)}`;
    if (!next) return { flagAt: `min(${onDay}, ${ring} - 11px)` };
    if (next > target) return { nextAt, flagAt: `min(${onDay}, ${nextAt} - 9px)` };
    // Room is kept before the flag for the ring.
    const flagAt = `max(min(${onDay}, ${ring} - 11px), 17px)`;
    return { nextAt: `min(${at(next)}, ${flagAt} - 9px)`, flagAt };
  }

  // A goal's lane: a bar from today to its finish, filled as far as it is saved; past its target only a thin
  // line in the late colour.
  function lane(g, scale, { preview, first, laneWidth }) {
    const f = finishOf(g);
    const { today } = G.data();
    const fx = scale.x(f.date);
    const late = f.kind === 'run' && (g.state === 'late' || g.state === 'over-date');
    const sooner = f.kind === 'run' && preview < f.date && preview;
    const { flagAt, nextAt } = besideRing(flagged(g, scale) && g.target, sooner, f, scale);
    const cut = late ? flagAt || '0px' : '100%';
    const share = shareOf(g);
    const barOf = (cls, fill, styles) => vars(h(`.gl-bar${cls}`, fill), styles);
    const kind = f.kind === 'run' ? '' : `.gl-${f.kind}`;
    const fill = vars(h('i.gl-fill'), { '--p': share });
    const bar = barOf(kind, fill, { '--w': `${fx}%`, '--t': cut });
    const end = vars(h(`span.gl-end${kind}`, f.kind === 'ready' && icons.tick()), { '--x': `${fx}%` });
    const gain = nextAt && vars(h('span.gl-end.gl-next'), { '--x': nextAt });
    const flag = flagAt && vars(h('span.gl-flag', flagPole()), { '--x': flagAt });
    const el = h('.gl-lane', grid(scale), bar, gain, end, flag);

    const was = shown.lanes.get(g.id);
    const before = wasSaved(g) ?? share;
    shown.lanes.set(g.id, { x: fx, date: f.date });
    const appear = (parts, delay) => parts.filter(Boolean).forEach((part) => move(part, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, delay, easing: 'ease-out' }));
    const grow = (delay) => move(bar, [{ transform: 'scaleX(0)' }, { transform: 'none' }], { duration: 640, delay });
    if (first) {
      grow(250);
      appear([end, gain, flag], 690);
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
    const inner = barOf(kind, saves, { '--w': '100%', '--t': cut });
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
    if (from > to && f.date < was.date) {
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

  // ---- last week's leftover: one goal chosen for it, its lane showing what it gains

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
    let after = null;
    let gain = 0;
    const then = G.finishWith(g, amount);
    if (then) {
      after = then.date || d.today;
      gain = g.periods - then.periods;
    }
    const days = daysBetween(o.first, o.last) + 1;
    const span = days <= 1 ? 'yesterday' : days <= 7 ? 'last week' : 'last month';
    // The offer is cut to what Extra holds and to what a goal still needs, so it is what the period left only
    // where neither can have cut it and this goal takes all of it.
    const sums = d.own || { extra: d.extra, leftover: o.amount };
    const needed = Math.max(...open.map((one) => ownOf(one).price - ownOf(one).saved));
    const all = amount === o.amount && sums.leftover < sums.extra && sums.leftover < needed;
    return { g, open, amount, after, gain, span, all };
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
    const label = h('span', gain > 0 ? `−${G.count(gain)}` : 'Put in');
    const button = h(
      'button.btn.gl-pour',
      {
        type: 'button',
        'data-key': 'pour',
        'aria-label': `Put ${money(amount)} in ${g.name}`,
        onclick: () => {
          const relabel = () => {
            label.textContent = 'Retry';
            button.setAttribute('aria-label', `Retry: put ${money(amount)} in ${g.name}`);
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
        h('b', all ? `${span[0].toUpperCase()}${span.slice(1)} left ` : '', h('span.gl-num', money(amount)), all ? '' : ` from ${span}`),
        h('label.gl-to', h('span', g.name), icons.down(), pick),
      ),
      button,
    );
  }

  // ---- the cards

  // The goal's tile: its category inside a ring that fills as it is saved.
  const tile = (g) => h('span.gl-tile', G.ring(`r${g.id}`, shareOf(g), { size: 40, width: 3, cls: isDone(g) ? 'gl-full' : '' }), G.catTile(g));
  // A bought goal's money is released, so only what it cost is left to say.
  const figures = (g) =>
    g.state === 'bought'
      ? h('small', money(g.price, false, g.currency))
      : h('small', money(g.saved, false, g.currency), ' ', h('span.approx', `/ ${money(g.price, false, g.currency)}`));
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
  const suggestion = (g) => h('span.gl-pill.gl-suggest', icons.plus(), `${money(g.suggested.amount)} /${G.unit()}`);
  const sharedBy = (g) => g.owners.length > 1 && G.owners(g);
  // A goal with no saving says how it could be saved for, and still that its date has gone.
  const pills = (g, f) => h('span.gl-pills', f?.kind === 'ghost' ? [g.state === 'over-date' && G.pill(g), suggestion(g)] : G.pill(g));

  // A goal's card is one surface: its button is stretched over all of it, so it lights up and presses whole.
  const head = (g, ...parts) =>
    h('button.gl-head', { type: 'button', 'data-key': `goal${g.id}`, onclick: () => budget.goalSheets.open(g.id) }, parts);

  function nearCard(g, scale, of, how) {
    const f = finishOf(g);
    return h(
      `.gl-card${flagged(g, scale) ? '' : '.gl-flat'}`,
      { 'data-goal': g.id, 'data-glide': `goal${g.id}` },
      head(
        g,
        tile(g),
        h('span.gl-t', h('b', g.name), figures(g)),
        // One that only Extra could pay for has no day of its own: it could be had today.
        h('span.gl-when', dateEl(g, f.kind === 'ready' ? 'Today' : G.date(f.date), f.kind === 'ghost' ? '.approx' : ''), pills(g, f), sharedBy(g)),
        flagged(g, scale) && h('span.sr', `Target ${inFull(g.target)}`),
      ),
      h('.gl-under', { 'aria-hidden': 'true' }, lane(g, scale, { ...how, preview: of?.g.id === g.id && of.after })),
    );
  }

  // Further off than the year: the date and an arrow. Not at this pace: the amount that brings it back.
  function laterCard(g, place) {
    const f = finishOf(g);
    let right;
    let fix = null;
    if (place === 'later') {
      right = [
        h('span.gl-far', later(), dateEl(g, G.date(f.date), f.kind === 'ghost' ? '.approx' : '')),
        pills(g, f),
      ];
    } else if (place === 'never') {
      right = h('span.gl-pills', h('span.gl-pill.gl-late', 'Not at this pace'), g.ready && G.pill(g).filter((one) => one.matches('.gl-ready')));
      if (g.nearer) {
        const code = G.data().currency.code;
        const amount = `${money(g.nearer)} /${G.unit()}`;
        const label = h('b', amount);
        fix = h(
          'button.gl-fix',
          {
            type: 'button',
            'data-key': `fix${g.id}`,
            onclick: () =>
              save(
                `saving ${g.id}`,
                fix,
                () => (label.textContent = `Retry · ${amount}`),
                (stored, { after }, { amount: asked }) => (after ? G.savingSaid(after, asked) : G.storedSaid(stored, asked, code)),
                'saving',
                ['PUT', `/${g.id}/saving`, { amount: g.nearer, currency: code }],
              ),
          },
          icons.plus(),
          label,
          h('span', '→ ', G.date(G.finishFor(g.nearer, g.price - g.saved, g).date)),
        );
      }
    } else {
      right = pills(g);
    }
    return h(
      '.gl-card.gl-row',
      { 'data-goal': g.id, 'data-glide': `goal${g.id}` },
      head(g, tile(g), h('span.gl-t', h('b', g.name), h('span.gl-figs', figures(g), mini(g))), h('span.gl-when', right, sharedBy(g))),
      fix && h('.gl-fixrow', fix),
    );
  }

  // ---- the top: the day all goals of the year ahead are reached, what is saved, and what saving takes

  // Euros big and cents small, as the week's balance is.
  function bigMoney(amount) {
    const { currency } = G.data();
    const full = cash(amount, currency);
    if (!currency.decimals) return full;
    const at = full.length - currency.decimals - 1;
    return [full.slice(0, at), h('small', full.slice(at))];
  }

  // active are the goals not yet done. One in another currency than the budget's counts in no figure.
  function topFigures(active, near) {
    const d = G.data();
    const list = active.filter((g) => !g.dormant);
    const price = d.goals.filter((g) => !g.dormant && g.state !== 'bought').reduce((sum, g) => sum + g.price, 0);
    const goals = `${active.length} ${active.length === 1 ? 'goal' : 'goals'}`;
    // With no goal that counts there is nothing to date or to total: what could go into one today. With goals listed
    // below, the top stands low.
    if (!price) {
      const cls = `${d.goals.length ? '.gl-alone' : ''}${d.goals.length && d.extra < 0 ? '.gl-neg' : ''}`;
      return { title: 'Extra', name: 'Goals, extra', sub: goals, parts: [h(`.gl-big.gl-sum${cls}`, bigMoney(d.extra))] };
    }
    // Each goal Ready today counts against the same Extra, so they are done today only if it holds them all.
    const ready = near.filter((g) => finishOf(g).kind === 'ready');
    const fit = ready.reduce((sum, g) => sum + g.price - g.saved, 0) <= d.extra;
    const inside = near.filter((g) => finishOf(g).kind !== 'ghost' && (fit || finishOf(g).kind !== 'ready'));
    const latest = inside.map((g) => finishOf(g).date).sort().at(-1);
    const line = (label, value, cls = '') => h(`div${cls}`, h('dt', label), h('dd', value));
    const part = Math.min(1, d.saved / price);
    const total = vars(h('i'), { '--v': part });
    if (shown.part != null && part && Math.abs(shown.part - part) > 1e-3 && !calm()) {
      const filled = (share) => ({ transform: `translateX(${(share - 1) * 100}%)` });
      move(total, [filled(shown.part), filled(part)], { duration: 700 });
    }
    shown.part = part;
    let big = [list.some((g) => ['later', 'never'].includes(placeOf(g))) ? '1 yr+' : '–'];
    if (latest === d.today) big = ['Today'];
    else if (latest) big = [day(latest, { day: 'numeric', month: 'short' }), h('small', ` ${latest.slice(0, 4)}`)];
    const lines = [
      line('Saved', [money(d.saved), h('span.gl-of', `of ${money(price)}`)]),
      line('Saving', d.budget == null ? '–' : [money(d.saving), h('span.gl-of', `/${G.unit()}`)]),
    ];
    if (d.extra < 0) lines.push(line('Extra', money(d.extra), '.gl-neg'));
    return {
      title: latest ? 'All by' : 'Goals',
      name: latest ? `Goals, all by ${inFull(latest)}` : 'Goals',
      sub: latest && inside.length < active.length ? `${inside.length} of ${goals}` : goals,
      parts: [h('.gl-big', big), h('.gl-total', { 'aria-hidden': 'true' }, total), h('dl.gl-lines', lines)],
    };
  }

  // ---- the page

  let page = null; // { p, title, sub, figures, panel }

  // The big figure shrinks to the room it has.
  function fit() {
    const big = $('.gl-big', page.figures);
    if (!big?.clientWidth) return;
    vars(big, { '--fs': '' });
    const room = page.figures.parentNode.clientWidth - 2 * big.offsetLeft;
    if (room > 0 && big.scrollWidth > room) {
      vars(big, { '--fs': `${Math.floor((parseFloat(getComputedStyle(big).fontSize) * room) / big.scrollWidth)}px` });
    }
  }

  function top({ title, name, sub, parts }) {
    page.title.textContent = title;
    page.title.setAttribute('aria-label', name);
    page.sub.textContent = sub;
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
      h('.gl-lane.gl-demo', { 'aria-hidden': 'true' }, h('.gl-bar.gl-ghost'), h('span.gl-end.gl-ghost'), h('span.gl-flag', flagPole())),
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
      if (!card || card.matches('.gl-finished *, [data-full]')) return [];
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
    const active = d.goals.filter((g) => !isDone(g));
    const at = (place) => active.filter((g) => placeOf(g) === place);
    const near = byDate(at('near'));
    const scale = scaleFor(near);
    const how = { first, laneWidth: $('.gl-lane', page.panel)?.clientWidth || 280 };
    top(topFigures(active, near));
    const of = offer();
    const further = [
      ...byDate(at('later')).map((g) => laterCard(g, 'later')),
      ...at('never').map((g) => laterCard(g, 'never')),
      ...at('nodate').map((g) => laterCard(g, 'nodate')),
    ];
    const done = d.goals.filter(isDone);
    const focused = document.activeElement;
    const key = page.panel.contains(focused) && focused.dataset.key;
    const stood = key && focused.getBoundingClientRect().top;
    const cards = $$('.gl-head', page.panel).map((one) => one.dataset.key);
    page.panel.removeAttribute('aria-busy');
    page.panel.replaceChildren(
      ...(d.goals.length
        ? [
            offerCard(of),
            near.length > 0 &&
              h('section.gl-runway', heading('Runway', axis(scale)), near.map((g) => nearCard(g, scale, of, how))),
            further.length > 0 && section('Later', '.gl-later', further),
            newGoal(),
            done.length > 0 && section('Done', '.gl-later.gl-finished', done.map((g) => laterCard(g, 'done'))),
          ].filter(Boolean)
        : [empty()]),
    );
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
    const me = budget.me();
    const title = h('h1', 'Goals');
    const sub = h('.gl-sub');
    const hero = h('.gl-figures');
    const panel = h('.gl-panel');
    const root = h(
      '.gl-frame',
      h(
        'header.gl-hero',
        kit.sky(),
        h('.gl-title', title, sub),
        h('button.gl-back', { type: 'button', 'aria-label': 'Back', onclick: () => budget.leave() }, icons.arrow()),
        h('button.me.gl-me', { type: 'button', 'aria-label': 'Your profile', onclick: () => budget.push('profile') }, face(me)),
        hero,
      ),
      panel,
    );
    page = { p, title, sub, figures: hero, panel };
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
