'use strict';
// The sheets of Trends: every category, every place, the purchases of one of them or of one day,
// and the card of the week that has just ended.
{
  const { h, vars, icons, drawing, catIcon, cash, wholeCash, day, daysBetween, yearOf } = kit;
  const { view, placeName } = budget;

  const get = (path, query) => kit.api('GET', `/api/insights/${path}?${new URLSearchParams(query)}`);

  // An exact amount reads as on the week page; one that was translated or pro-rated is in whole units, behind a grey
  // tilde unless it comes to 0.
  const amount = (cents, currency, exact = true) => {
    const sign = exact ? '' : budget.about(cents, currency);
    return h('span.sx-amt', sign && h('span.sx-approx', sign), exact ? wholeCash(cents, currency) : cash(cents, currency, true));
  };

  const title = (text) => h('h2', { id: 'sheet-title' }, text);
  const hero = (figure, sub, long = false) =>
    h('.sx-hero', h(`p.sx-big${long ? '.sx-long' : ''}`, figure), sub && h('p.sx-sub', sub));
  const periodName = (range, period) => {
    if (budget.seenFrom > period.first) return `Since ${day(budget.seenFrom, { day: 'numeric', month: 'short' })}`;
    return range === 'month' ? day(period.first, { month: 'long' }) : 'This week';
  };

  // ---- the levels
  // A list, as { load, build, name, from }: from is the list it was opened from, which closing leads back to.

  let listed = null; // the list on show, and the panel it is on
  let reading = 0; // only the newest read of the list redraws it
  let saves = 0; // how many there have been, as far as the page was told

  // The back arrow at the left of the head of a step.
  function arrow(panel, name) {
    const head = panel.querySelector('.sheet-head');
    head.classList.add('sx-backed');
    head.prepend(h('button.sx-back', { type: 'button', 'aria-label': `Back to ${name}`, onclick: () => budget.shut() }, icons.arrow()));
  }
  const panelNow = () => budget.sheet.querySelector('.panel:not([data-leaving])');
  // A read on a hanging connection fails in time, as Close and Escape wait for the one on the way back.
  const inTime = (read) =>
    Promise.race([read, new Promise((_, fail) => setTimeout(() => fail(new Error('No answer in time')), 5000))]);
  const gone = (failure) => failure.code === 'not-found' || failure.code === 'out-of-reach';

  function parts(level) {
    return level.build(level.data, level).flat().filter(Boolean);
  }

  function show(level, step = 0) {
    budget.raise(parts(level), { cls: 'sx', step, back: level.from && (() => backTo(level.from)) });
    const panel = panelNow();
    listed = { level, panel };
    if (level.from) arrow(panel, level.from.name);
  }

  // The list as it was left. With nothing saved since it was read, it is drawn at once and read again after; else it
  // is read first, so that what was changed never shows as it was.
  async function backTo(level) {
    if (level.read !== saves) {
      const still = budget.latestTap();
      const read = saves;
      try {
        const data = await budget.busy(panelNow(), inTime(level.load()));
        if (!still()) return;
        level.data = data;
        level.read = read;
      } catch (failure) {
        if (!still()) return;
        // What it listed is gone, so it leads back past it.
        if (gone(failure)) return level.from ? backTo(level.from) : budget.shut({ whole: true });
      }
    }
    show(level, -1);
    const { panel } = listed;
    panel.querySelector('.sheet-body').scrollTop = level.left.top;
    panel.querySelector(`[data-key="${CSS.escape(level.left.key)}"]`)?.focus({ preventScroll: true });
    reread();
  }

  async function reread() {
    const { level, panel } = listed || {};
    const up = () => listed?.panel === panel && panel.isConnected && panel.dataset.leaving === undefined;
    if (!level || !up()) return;
    const mine = ++reading;
    const read = saves;
    try {
      const data = await level.load();
      if (mine !== reading || !up()) return;
      level.read = read;
      if (JSON.stringify(data) === JSON.stringify(level.data)) return;
      level.data = data;
      repaint(panel, level);
    } catch (failure) {
      // What it listed is gone, so it is closed as its Close would.
      if (mine === reading && up() && gone(failure)) budget.shut();
    }
  }

  // New figures in the sheet that is up, which stays where it was scrolled to and keeps the focus.
  function repaint(panel, level) {
    const body = panel.querySelector('.sheet-body');
    const [heading, ...rest] = parts(level);
    const key = body.contains(document.activeElement) && document.activeElement.dataset.key;
    const top = body.scrollTop;
    body.classList.add('sx-still');
    panel.querySelector('#sheet-title').replaceWith(heading);
    body.replaceChildren(...rest);
    body.scrollTop = top;
    if (key) (body.querySelector(`[data-key="${CSS.escape(key)}"]`) || panel).focus({ preventScroll: true });
  }

  const reloadPage = budget.reread;
  budget.reread = (...args) => {
    saves++;
    reread();
    return reloadPage(...args);
  };

  // Nothing opens until its data is here and its parts are built, so a sheet never shows half-made.
  async function open(level, step) {
    const still = budget.latestTap();
    const read = saves;
    try {
      const data = await level.load();
      if (!still()) return;
      level.data = data;
      level.read = read;
      show(level, step);
    } catch (failure) {
      if (still()) kit.toast(kit.words(failure));
    }
  }

  // A row of the list that is up leads on, and remembers where it was for the way back.
  const leave = (level, row) => (level.left = { top: row.closest('.sheet-body').scrollTop, key: row.dataset.key });

  function into(level, row, next) {
    leave(level, row);
    next.from = level;
    budget.busy(row, open(next, 1));
  }

  async function buy(level, row, id) {
    leave(level, row);
    const opened = await budget.busy(row, budget.openPurchase(id, { step: 1, back: () => backTo(level) }));
    if (opened) arrow(panelNow(), level.name);
  }

  // ---- what they hold

  // Bars scaled to the tallest; a week with nothing spent is a hairline on the base, a missing value a short pale bar,
  // the week that holds today is blue, and a week seen only in part is narrow.
  function measure(values, spans, tall) {
    const top = Math.max(1, ...values.filter((v) => v != null));
    const today = view.page.today;
    return values.map((v, i) => {
      const here = spans[i].first <= today && today <= spans[i].last;
      const bar = h(`span${here ? '.sx-now' : ''}${v == null ? '.sx-gap' : ''}${budget.isPart(spans[i]) ? '.sx-part' : ''}`);
      const least = v == null ? 3 : v > 0 ? 4 : 1;
      return vars(bar, { '--h': `${Math.max(least, Math.round((Math.max(0, v ?? 0) / top) * tall))}px`, '--i': i });
    });
  }
  const spark = (values, spans) => h('.sx-spark', { 'aria-hidden': 'true' }, measure(values, spans, 26));

  // The strip of one category or place, with the day each week starts on and, where they fit at 360 wide, every
  // week's amount, else the current one's and the tallest one's.
  function strip(weeks, currency) {
    if (!weeks.length) return null;
    const today = view.page.today;
    const values = weeks.map((w) => w.amount);
    const said = values.map((v) => (v == null ? '' : cash(v, currency, true)));
    const tallest = values.indexOf(Math.max(...values.filter((v) => v != null)));
    const current = weeks.findIndex((w) => w.first <= today && today <= w.last);
    const room = (312 - 6 * (weeks.length - 1)) / weeks.length;
    const all = Math.max(...said.map((text) => text.length)) * 6.2 <= room;
    const short = (w) => (budget.isPart(w) ? budget.dayNumbers(w) : day(w.first, { day: 'numeric', month: 'short' }));
    const long = (w) => {
      const from = day(w.first, { day: 'numeric', month: 'short' });
      const to = w.first === w.last ? '' : ` to ${day(w.last, { day: 'numeric', month: 'short' })}`;
      if (w.part) return `${from}${to}, may not be all of it`;
      return budget.isPart(w) ? `${from}${to}, ${budget.daysIn(w)}` : `Week of ${from}`;
    };
    // Two amounts side by side grow away from one another.
    const beside = !all && current >= 0 && Math.abs(current - tallest) === 1;
    const lean = (i) => (beside && i === Math.min(current, tallest) ? '.sx-end' : beside && i === Math.max(current, tallest) ? '.sx-start' : '');
    return h(
      `.sx-strip${all ? '' : '.sx-some'}`,
      { role: 'img', 'aria-label': weeks.map((w, i) => `${long(w)}: ${said[i] || 'not known'}`).join('; ') },
      measure(values, weeks, 54).map((bar, i) =>
        h(
          '.sx-col',
          // Refunds that outweigh the spending have no bar, so their figure is always said.
          h(`b${lean(i)}`, all || i === current || i === tallest || values[i] < 0 ? said[i] : ''),
          bar,
          h('small', short(weeks[i])),
        ),
      ),
    );
  }

  const change = (c) =>
    c.new
      ? h('small.sx-chg', 'new')
      : c.change != null && h(`small.sx-chg${c.change >= 10 ? '.hot' : ''}`, `${c.change > 0 ? '↑' : c.change < 0 ? '↓' : ''}${Math.abs(c.change)}%`);

  const rule = (list) => h('ul.sx-list', list.map((row) => h('li', row)));

  // ---- the full lists

  function categories(range) {
    return open({
      name: 'categories',
      load: () => get('categories', { range }),
      build: (d, level) => {
        const weeks = d.weeks.length > 0;
        const compares = d.compared && d.categories.some((c) => c.change != null || c.new);
        return [
          title('Categories'),
          hero(amount(d.total, d.currency, d.exact), d.categories.length ? periodName(range, d.period) : 'Nothing spent'),
          !!d.categories.length &&
            h(
              'div',
              h('.sx-cols', weeks && h('span', 'Each week'), h('span', 'Total', compares && h('small', budget.versus(range, d.compared)))),
              rule(
                d.categories.map((c) =>
                  h(
                    'button.sx-row',
                    { type: 'button', 'data-key': `c${c.id}`, onclick: (e) => into(level, e.currentTarget, listOf({ range, category: c.id })) },
                    h('span.sx-tile', catIcon(c.icon)),
                    h('span.sx-name', h('b', c.name), h('small', c.share == null ? 'refunded' : `${Math.round(c.share * 100)}%`)),
                    weeks && spark(c.trend, d.weeks),
                    h('span.sx-fig', amount(c.amount, d.currency, d.exact), change(c)),
                  ),
                ),
              ),
            ),
        ];
      },
    });
  }

  const visits = (n) => `${n} ${n === 1 ? 'visit' : 'visits'}`;
  // A place or a category that only refunds came to has no visit and no share of the spending.
  const visited = (n, total) => (total < 0 ? 'refunded' : visits(n));

  function places(range) {
    return open({
      name: 'places',
      load: () => get('places', { range }),
      build: (d, level) => {
        const widest = d.places[0]?.share || 1;
        return [
          title('Places'),
          hero(amount(d.total, d.currency, d.exact), d.places.length ? periodName(range, d.period) : 'Nothing spent'),
          rule(
            d.places.map((p) => {
              const fill = h('span.sx-fill');
              vars(fill, { '--w': `${Math.round(((p.share ?? 0) / widest) * 100)}%` });
              return h(
                'button.sx-row.sx-place',
                { type: 'button', 'data-key': `p${p.key}`, onclick: (e) => into(level, e.currentTarget, listOf({ range, place: p.key })) },
                h('span.sx-tile.init', p.initial || '?'),
                h(
                  'span.sx-name',
                  h('span.sx-twin', h('b', placeName(p.name)), h('small', visited(p.visits, p.amount))),
                  p.share != null && h('span.sx-share', fill),
                ),
                h('span.sx-fig', amount(p.amount, d.currency, d.exact)),
              );
            }),
          ),
        ];
      },
    });
  }

  // ---- purchases

  function dayName(date) {
    const ago = daysBetween(date, view.page.today);
    if (ago === 0) return 'Today';
    if (ago === 1) return 'Yesterday';
    const long = ago > 0 && ago < 7 ? { weekday: 'long' } : { weekday: 'long', day: 'numeric', month: 'short', ...yearOf(date, view.page.today) };
    return day(date, long);
  }

  function group(level, label, g, currency, exact) {
    return h(
      'section.sx-day',
      h('.sx-dayhead', h('h3', label), h('span', amount(g.total, currency, exact))),
      h(
        'ul.sx-buys',
        g.purchases.map((p) =>
          h(
            'li',
            h(
              'button.sx-buy',
              { type: 'button', 'data-key': `b${p.id}`, onclick: (e) => buy(level, e.currentTarget, p.id) },
              h('span.sx-tile.init', { 'aria-hidden': 'true' }, p.initial || '?'),
              h('span.sx-name', h('b', placeName(p.name)), h('small', [p.time, p.category].filter(Boolean).join(' · '))),
              h('span.sx-fig', amount(p.amount, currency, exact)),
            ),
          ),
        ),
      ),
    );
  }

  // arg is { range, category: id }, { range, place: key }, { day: 'YYYY-MM-DD' } or, for one bar of the chart over
  // time, { category: id, first, last, name }.
  function listOf(arg) {
    if (arg.day) {
      return {
        name: 'the day',
        load: () => get('day', { date: arg.day }),
        build: (d, level) => {
          const name = day(d.date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(d.date, view.page.today) });
          level.name = name;
          const empty = !d.purchases?.length;
          const under = d.left != null && d.left >= 0;
          const sub = empty
            ? 'Nothing spent'
            : d.left != null && [amount(Math.abs(d.left), d.currency, d.budgetExact), under ? ' under' : ' over'];
          return [
            title(name),
            hero(amount(d.total, d.currency, d.exact), sub),
            !empty && group(level, 'Purchases', d, d.currency, d.exact),
          ];
        },
      };
    }
    const of = arg.category != null ? { category: arg.category } : { place: arg.place };
    const query = arg.first ? { ...of, first: arg.first, last: arg.last } : { range: arg.range, ...of };
    return {
      load: () => get('purchases', query),
      build: (d, level) => {
        level.name = placeName(d.name);
        return [
          title(placeName(d.name)),
          hero(
            amount(d.total, d.currency, d.exact),
            d.kind === 'place' ? [visited(d.visits, d.total), d.category && ` · ${d.category}`] : arg.name || periodName(d.range, d.period),
          ),
          strip(d.weeks, d.currency),
          (d.days || []).map((g) => group(level, dayName(g.date), g, d.currency, d.exact)),
        ];
      },
    };
  }

  const purchases = (arg) => open(listOf(arg));

  // ---- the weekly recap

  const RING = {
    under: drawing(
      '<svg viewBox="0 0 32 32" width="40" height="40" role="img"><circle cx="16" cy="16" r="12" fill="#fff" stroke="#fff" stroke-width="3"></circle><path d="m10.5 16.5 3.8 3.8 7.4-8" fill="none" stroke="#1d3fd1" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"></path></svg>',
    ),
    over: drawing(
      '<svg viewBox="0 0 32 32" width="40" height="40" role="img"><circle cx="16" cy="16" r="12" fill="none" stroke="#ffd166" stroke-width="3"></circle></svg>',
    ),
    other: drawing(
      '<svg viewBox="0 0 32 32" width="40" height="40" role="img"><circle cx="16" cy="16" r="12" fill="none" stroke="#fff" stroke-opacity=".4" stroke-width="3"></circle></svg>',
    ),
  };
  const SAID = { under: 'under budget', over: 'over budget' };

  // page is the answer of /api/insights, with its recap and its streak.
  function recap(page) {
    const r = page.recap;
    if (!r) return;
    // The recap is in the account's currency where the page's has no rate for one of its days.
    const cur = r.currency;
    const streak = page.streak?.weeks > 0 ? page.streak : null;
    const sameMonth = r.first.slice(0, 7) === r.last.slice(0, 7);
    const dates = `${day(r.first, sameMonth ? { day: 'numeric' } : { day: 'numeric', month: 'short' })} to ${day(r.last, { day: 'numeric', month: 'short' })}`;
    const line = (name, ...value) => h('div', h('dt', name), h('dd', value));
    budget.raise(
      [
        h('div', { id: 'sheet-title' }, h('h2', 'Your week'), h('p', dates)),
        h(
          '.sx-lead',
          streak && h('p.sx-count', `${streak.weeks}${streak.edge ? '+' : ''}`),
          streak && h('p.sx-in', streak.weeks === 1 && !streak.edge ? 'week in a row' : 'weeks in a row', h('br'), 'under budget'),
          h(
            '.sx-rings',
            r.days.map((d, i) => {
              const ring = (RING[d.state] || RING.other)();
              ring.setAttribute('aria-label', `${day(d.first, { weekday: 'long' })}, ${SAID[d.state] || 'not measured'}`);
              return vars(ring, { '--i': i });
            }),
          ),
        ),
        h(
          'dl.sx-totals',
          line('Spent', amount(r.spent.amount, cur, r.spent.exact), r.budget && h('span.sx-of', ' of ', amount(r.budget.amount, cur, r.budget.exact))),
          r.leftOver &&
            line(r.leftOver.amount < 0 ? 'Over budget' : 'Left over', amount(Math.abs(r.leftOver.amount), cur, r.leftOver.exact)),
          page.streak?.best && line('Your best run', h('span.sx-record', 'New record')),
        ),
      ],
      { cls: 'sx recap' },
    );
  }

  window.budget.insightsSheets = { categories, places, purchases, recap };
}
