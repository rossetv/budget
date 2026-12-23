'use strict';
// The sheets of Trends: every category, every place, the purchases of one of them or of one day,
// and the card of the week that has just ended.
{
  const { h, vars, drawing, catIcon, cash, wholeCash, day, daysBetween, yearOf } = kit;
  const { view, placeName } = budget;

  const get = (path, query) => kit.api('GET', `/api/insights/${path}?${new URLSearchParams(query)}`);

  // Nothing opens until its data is here and its parts are built, so a sheet never shows half-made.
  async function open(load, build, options) {
    const still = budget.latestTap();
    try {
      const data = await load();
      if (still()) budget.raise(build(data).flat().filter(Boolean), options);
    } catch (failure) {
      if (still()) kit.toast(kit.words(failure));
    }
  }

  // An exact amount reads as on the week page; one that was translated or pro-rated is in whole units, behind a grey tilde.
  const amount = (cents, currency, exact = true) =>
    h('span.sx-amt', !exact && h('span.sx-approx', '~'), exact ? wholeCash(cents, currency) : cash(cents, currency, true));

  const title = (text) => h('h2', { id: 'sheet-title' }, text);
  const hero = (figure, sub, long = false) =>
    h('.sx-hero', h(`p.sx-big${long ? '.sx-long' : ''}`, figure), sub && h('p.sx-sub', sub));
  const periodName = (range, period) => (range === 'month' ? day(period.first, { month: 'long' }) : 'This week');

  // Bars scaled to the tallest; a missing value is a short pale bar, and the week that holds today is blue.
  function bars(values, spans, tall, className) {
    const top = Math.max(1, ...values.filter((v) => v != null));
    const today = view.page.today;
    return h(
      `.${className}`,
      { 'aria-hidden': 'true' },
      values.map((v, i) => {
        const here = spans[i].first <= today && today <= spans[i].last;
        const bar = h(`span${here ? '.sx-now' : ''}${v == null ? '.sx-gap' : ''}`);
        return vars(bar, { '--h': `${Math.max(v == null ? 3 : 4, Math.round((Math.max(0, v ?? 0) / top) * tall))}px`, '--i': i });
      }),
    );
  }

  const change = (percent) =>
    percent != null &&
    h(`small.sx-chg${percent >= 10 ? '.hot' : ''}`, `${percent > 0 ? '↑' : percent < 0 ? '↓' : ''}${Math.abs(percent)}%`);

  const rule = (list) => h('ul.sx-list', list.map((row) => h('li', row)));

  // ---- the full lists

  function categories(range) {
    return open(
      () => get('categories', { range }),
      (d) => [
        title('Where it went'),
        hero(amount(d.total, d.currency, d.exact), d.categories.length ? periodName(range, d.period) : 'Nothing spent'),
        !!d.categories.length &&
          h(
          'div',
          h('.sx-cols', h('span', 'Each week'), h('span', 'Total')),
          rule(
            d.categories.map((c) =>
              h(
                'button.sx-row',
                { type: 'button', onclick: () => purchases({ range, category: c.id }) },
                h('span.sx-tile', catIcon(c.icon)),
                h('span.sx-name', h('b', c.name), h('small', `${Math.round(c.share * 100)}% of spending`)),
                bars(c.trend, d.weeks, 26, 'sx-spark'),
                h('span.sx-fig', amount(c.amount, d.currency, d.exact), change(c.change)),
              ),
            ),
          ),
        ),
      ],
      { cls: 'sx' },
    );
  }

  const visits = (n) => `${n} ${n === 1 ? 'visit' : 'visits'}`;

  function places(range) {
    return open(
      () => get('places', { range }),
      (d) => {
        const lead = d.places[0];
        const widest = lead ? lead.share || 1 : 1;
        return [
          title('Top places'),
          lead
            ? hero(placeName(lead.name), [visits(lead.visits), ' · ', amount(lead.amount, d.currency, d.exact)], placeName(lead.name).length > 12)
            : hero(amount(0, d.currency), 'Nothing spent'),
          rule(
            d.places.map((p) => {
              const fill = h('span.sx-fill');
              vars(fill, { '--w': `${Math.round((p.share / widest) * 100)}%` });
              return h(
                'button.sx-row.sx-place',
                { type: 'button', onclick: () => purchases({ range, place: p.key }) },
                h('span.sx-tile.init', p.initial || '?'),
                h('span.sx-name', h('span.sx-twin', h('b', placeName(p.name)), h('small', visits(p.visits))), h('span.sx-share', fill)),
                h('span.sx-fig', amount(p.amount, d.currency, d.exact)),
              );
            }),
          ),
        ];
      },
      { cls: 'sx' },
    );
  }

  // ---- purchases

  function dayName(date) {
    const ago = daysBetween(date, view.page.today);
    if (ago === 0) return 'Today';
    if (ago === 1) return 'Yesterday';
    const long = ago > 0 && ago < 7 ? { weekday: 'long' } : { weekday: 'long', day: 'numeric', month: 'short', ...yearOf(date, view.page.today) };
    return day(date, long);
  }

  function group(label, g, currency, exact) {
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
              { type: 'button', onclick: () => budget.openPurchase(p.id) },
              h('span.sx-tile.init', { 'aria-hidden': 'true' }, p.initial || '?'),
              h('span.sx-name', h('b', placeName(p.name)), h('small', [p.time, p.category].filter(Boolean).join(' · '))),
              h('span.sx-fig', amount(p.amount, currency, exact)),
            ),
          ),
        ),
      ),
    );
  }

  // arg is { range, category: id }, { range, place: key } or { day: 'YYYY-MM-DD' }.
  function purchases(arg) {
    if (arg.day) {
      return open(
        () => get('day', { date: arg.day }),
        (d) => {
          const name = day(d.date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(d.date, view.page.today) });
          const empty = !d.purchases?.length;
          const under = d.left != null && d.left >= 0;
          const sub = empty
            ? 'Nothing spent'
            : d.left != null && [amount(Math.abs(d.left), d.currency, d.budgetExact), under ? ' under' : ' over'];
          return [
            title(name),
            hero(amount(d.total, d.currency, d.exact), sub),
            !empty && group('Purchases', d, d.currency, d.exact),
          ];
        },
        { cls: 'sx' },
      );
    }
    const query = arg.category != null ? { range: arg.range, category: arg.category } : { range: arg.range, place: arg.place };
    return open(
      () => get('purchases', query),
      (d) => [
        title(placeName(d.name)),
        hero(
          amount(d.total, d.currency, d.exact),
          d.kind === 'place' ? [visits(d.visits), d.category && ` · ${d.category}`] : periodName(d.range, d.period),
        ),
        bars(
          d.weeks.map((w) => w.amount),
          d.weeks,
          54,
          'sx-strip',
        ),
        (d.days || []).map((g) => group(dayName(g.date), g, d.currency, d.exact)),
      ],
      { cls: 'sx' },
    );
  }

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
