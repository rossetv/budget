'use strict';
// The home as a deck: the blue swipes from the budget to all they have, their savings and their investments. One bar
// is all of it, and each view looks at its part from nearer or from further away. The budget's own view is week.js's,
// untouched; with nothing but the budget's account there is no deck at all.
{
  const { $, $$, h, vars, icons, calm, spring, move, cash, both, api, face, drawing } = kit;
  const { view, app, home, cap, wide } = budget;
  const { place, worthOf, pairOf, noFigure, updated, bankBoxes, MARK, warnings, remember } = budget.accountWords;
  const week = $('.week', home);
  const hero = $('.hero', home);
  const stay = $('.stay', hero);
  const foot = $('.foot', stay);
  const bar = $('.bar', foot);
  const paper = $('.paper', home);
  const title = $('h1', cap);
  const age = $('.sync', cap);
  const clamp = (n, low, high) => Math.max(low, Math.min(high, n));
  const lerp = (a, b, u) => a + (b - a) * u;

  // The bar on the budget's view, as week.css has it, and on the others.
  const [LOW, TALL] = [14, 60];
  const NAMES = { budget: 'Budget', worth: 'Net worth', savings: 'Savings', investments: 'Investments' };
  // Where the piggy stands on each, along the bar.
  const SPOTS = { worth: 0.7, savings: 0.8, investments: 0.62 };

  // ---- what they have, by group

  let data = null; // the last answer of /api/accounts
  let groups = [];
  let views = ['budget'];
  const more = new Map(); // by its id, what a list says besides: a holding's history, a savings account's entries

  const groupOf = (a) =>
    a.owes != null || a.kind === 'card' || a.kind === 'loan' ? 'owed' : a.kind === 'savings' ? 'savings' : 'everyday';
  const ASSETS = { cash: 'everyday', shares: 'investments', other: 'owned' };

  function sort() {
    const rows = [
      ...data.accounts.map((a) => ({ of: a, id: a.id, name: a.name, group: groupOf(a), worth: a.owes != null ? -a.owes : worthOf(a), account: true })),
      ...data.assets.map((a) => ({ of: a, id: a.id, name: a.name, group: ASSETS[a.kind], worth: a.why ? null : a.worth })),
    ];
    const own = (id) => rows.filter((row) => row.group === id);
    // The budget's account first, then the largest.
    const large = (a, b) => !!b.of.counts - !!a.of.counts || (b.worth ?? 0) - (a.worth ?? 0);
    const named = { everyday: 'Everyday', savings: 'Savings', investments: 'Investments', owned: 'Other things', owed: 'Owed' };
    groups = Object.entries(named)
      .map(([id, name]) => {
        const items = own(id).sort(id === 'owed' ? (a, b) => (a.worth ?? 0) - (b.worth ?? 0) : large);
        return { id, name, items, worth: items.reduce((sum, row) => sum + (row.worth ?? 0), 0) };
      })
      .filter((group) => group.items.length);
    for (const { items } of groups) {
      items.forEach((row, i) => (row.step = items.length > 1 ? Math.round((i / (items.length - 1)) * Math.min(62, 24 * (items.length - 1))) : 0));
    }
    const has = (id) => groups.some((group) => group.id === id && group.worth > 0);
    const only = rows.every((row) => row.of.counts);
    views = !view.page?.period || !data.currency.code || only ? ['budget'] : ['budget', 'worth', ...['savings', 'investments'].filter(has)];
  }
  const group = (id) => groups.find((one) => one.id === id);
  const amount = (n) => cash(n, data.currency);
  const round = (n) => kit.wholeCash(Math.round(n / 100) * 100, data.currency);

  // ---- the parts of the page the deck adds

  const names = h('.sw-list');
  const strip = h('nav.sw-names', { 'aria-label': 'What the home shows', hidden: true }, names);
  const faces = h('.sw-faces');
  const says = h('.sw-says');
  const whole = h('.sw-whole');
  const owing = h('i.sw-owing');
  const lists = h('.sw-lists');
  $('.capbg', cap).after(strip, faces);
  stay.append(says);
  bar.append(whole);
  bar.after(owing);
  paper.append(lists);
  let sheets = []; // for each view but the budget's: its title, age, figure, sentence and list

  function face_(id) {
    const name = h('p.sw-title', NAMES[id]);
    const note = h('p.sw-age');
    const sum = h('.sw-sum');
    const face = h('.sw-face', { role: 'group', 'aria-label': NAMES[id] }, name, note, sum);
    const say = h('p.sw-say');
    const list = h('.sw-panel', { 'data-view': id });
    return { id, face, name, note, sum, say, list };
  }

  // ---- the lists

  const people = () => budget.view.page.people || [];
  const lock = drawing('<svg class="dk-lock" viewBox="0 0 20 20" width="15" height="15" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="4.5" y="9" width="11" height="7.5" rx="2"></rect><path d="M7 9V6.6a3 3 0 0 1 6 0V9"></path></svg>');
  // Who else sees it, quietly: a lock where nobody does.
  function seers(of) {
    if (people().length < 2) return null;
    if (!of.mine) {
      const owner = people().find((one) => one.id === of.owner);
      return owner && h('span.dk-sees', { role: 'img', 'aria-label': `${owner.name} shares it` }, face(owner));
    }
    const others = people().filter((one) => one.id !== budget.me().id && (of.counts || of.viewers?.includes(one.id)));
    if (!others.length) return h('span.dk-sees', { role: 'img', 'aria-label': 'Only you see it' }, lock());
    return h('span.dk-sees', { role: 'img', 'aria-label': `${both(others.map((one) => one.name))} see${others.length > 1 ? '' : 's'} it` }, others.map((one) => face(one)));
  }
  const tone = (n) => (n < 0 ? 'sh-down' : 'sh-up');
  const percent = (n) => `${n < 0 ? '−' : '+'}${(Math.abs(n) / 100).toFixed(1)}%`;

  function line(row, { rich = false } = {}) {
    const { of } = row;
    // A bank may give what is owed as a plus; here it is always a minus.
    const owes = of.owes != null && { ...of, balance: -Math.abs(of.balance), worth: of.worth == null ? null : -of.owes, converted: of.converted == null ? null : -of.owes };
    const [figure, own] = row.account ? pairOf(owes || of, data.currency) : budget.assetWords.pairOf(of, data.currency);
    const { about, WHY } = budget.assetWords;
    if (row.account) remember(of, data.currency);
    const at = of.kind === 'pocket' ? place(of) : [of.bank, of.ending].filter(Boolean).join('\u00a0');
    const words = row.account ? [of.counts && 'Budget', at].filter(Boolean).join(', ') : rich ? (of.units == null ? '' : budget.assetWords.unitsOf(of.units)) : about(of) || own;
    const marks = [
      ...(row.account ? warnings(of) : [of.old && 'Old price', of.rate_day && 'Old rate']),
      row.account && !['card', 'loan'].includes(of.why) && MARK[of.why],
    ].filter(Boolean);
    const missing = row.account ? noFigure(of) : WHY[of.why] || 'No figure';
    const end = h('span.sw-end', figure ? h('em', figure) : h('small', missing));
    if (rich && of.growth != null) end.append(h(`small.${tone(of.growth)}`, percent(of.growth)));
    else if (own && own !== words) end.append(h('small', own));
    return h(
      'li',
      vars(
        h(
          `button.sw-line.${row.group}`,
          {
            type: 'button',
            'data-go': `${row.account ? 'account' : 'asset'}/${row.id}`,
            onclick: () => budget.push(row.account ? 'account' : 'asset', row.id),
          },
          h('i.sw-rule'),
          h('span.t', h('b', row.name), h('small', seers(of), h('span', words)), marks.length > 0 && h('span.acc-marks', marks.map((text) => h('span.flag.down', text)))),
          rich && spark(row.id),
          end,
        ),
        { '--step': `${row.step}%` },
      ),
    );
  }

  // The year's price, small. Its place is kept until it is known.
  function spark(id) {
    const closes = more.get(id)?.closes || [];
    const from = kit.addDays(view.page.today, -365);
    const year = closes.filter(([day]) => day >= from);
    if (year.length < 8) return h('span.sw-spark');
    const time = (day) => Date.parse(day);
    // One close every two weeks throughout, so that the line has one texture, and a calm one at this size.
    const fortnight = (day) => Math.floor((time(day) / 864e5 - 4) / 14);
    const weekly = year.filter(([day], i) => i === year.length - 1 || fortnight(day) !== fortnight(year[i + 1][0]));
    const values = weekly.map(([, value]) => value);
    const [low, high] = [Math.min(...values), Math.max(...values)];
    const [t0, t1] = [time(weekly[0][0]), time(weekly.at(-1)[0])];
    const at = weekly.map(([day, value]) => [(1 + ((time(day) - t0) / (t1 - t0)) * 54).toFixed(1), (25 - ((value - low) / (high - low || 1)) * 22).toFixed(1)]);
    const [x, y] = at.at(-1);
    return drawing(`<svg class="sw-spark" viewBox="0 0 58 28" width="58" height="28" aria-hidden="true"><path d="M${at.join('L')}"></path><circle cx="${x}" cy="${y}" r="2.2"></circle></svg>`)();
  }

  const top = (words, add) =>
    h('.sw-top', h('h2', words), add && h('button.lookup', { type: 'button', 'aria-label': add, 'data-go': 'add-asset/', onclick: () => budget.push('add-asset') }, icons.plus()));
  const rows = (items, options) => h('ul', items.map((row) => line(row, options)));

  const PANELS = {
    worth: () => [
      ...bankBoxes(data.accounts),
      top('Everything', 'Add something you own'),
      groups.map((one) => h('section', { 'data-group': one.id }, h('.day', h('h3', one.name), h('span', amount(one.worth))), rows(one.items))),
      left(),
    ],
    savings: () => [
      top('Accounts'),
      rows(group('savings').items),
      flows(),
    ],
    investments: () => [
      top('Holdings', 'Add something you own'),
      h('p.sw-cols', { 'aria-hidden': 'true' }, h('span', 'A year'), h('span', 'Since bought')),
      rows(group('investments').items, { rich: true }),
    ],
  };
  // What is in no total and does not say so by its nature.
  function left() {
    const without = data.left_out.filter((one) => !['gone', 'card', 'loan'].includes(one.why)).map((one) => one.name);
    const gone = data.left_out.filter((one) => one.why === 'gone').map((one) => one.name);
    const words = [without.length && `Without ${both(without)}.`, gone.length && `No longer given by the bank: ${both(gone)}.`].filter(Boolean);
    return words.length > 0 && h('p.sw-left', words.join(' '));
  }
  // What went into the savings and out of them, the latest first.
  function flows() {
    const all = group('savings')
      .items.flatMap(({ of }) => (more.get(of.id)?.entries || []).map((entry) => ({ entry, of, in: entry.currency || more.get(of.id).currency })))
      .sort((a, b) => (a.entry.date < b.entry.date ? 1 : a.entry.date > b.entry.date ? -1 : 0))
      .slice(0, 12);
    if (!all.length) return null;
    const said = (date) => kit.day(date, { day: 'numeric', month: 'long', ...kit.yearOf(date, view.page.today) });
    return h(
      'section',
      h('.day', h('h3', 'In and out')),
      h(
        'ul.sw-flows',
        all.map(({ entry, of, in: currency }) =>
          h(
            'li',
            h(
              'button.sw-line.plain',
              { type: 'button', 'data-go': `account/${of.id}`, onclick: () => budget.push('account', of.id) },
              h('span.t', h('b', entry.name), h('small', `${said(entry.date)}, ${of.name}`)),
              h('span.sw-end', h(`em${entry.signed > 0 ? '.sh-up' : ''}`, `${entry.signed > 0 ? '+' : '−'}${cash(Math.abs(entry.signed), currency)}`)),
            ),
          ),
        ),
      ),
    );
  }

  // ---- what each view says

  const strong = (text) => h('b', text);
  const SAYS = {
    worth: () => (data.owed ? [strong(amount(data.have)), ' less ', h('span.sw-nb', h('i.sw-owes'), strong(amount(data.owed)), ' owed')] : ''),
    savings: () => (data.have > 0 ? [strong(`${Math.round((100 * group('savings').worth) / data.have)}%`), ' of what you have'] : ''),
    investments() {
      const mine = group('investments').items.filter(({ of }) => of.mine);
      const known = mine.map((row) => [row, (more.get(row.id)?.theirs?.own ?? more.get(row.id)?.own)?.grown]);
      if (known.some(([row]) => row.of.growth != null && !more.has(row.id))) return ' ';
      const sums = known.filter(([, grown]) => grown != null);
      if (!sums.length) return '';
      const grown = sums.reduce((sum, [, one]) => sum + one, 0);
      const all = sums.length === group('investments').items.length;
      return [grown < 0 ? 'Down ' : 'Up ', strong(amount(Math.abs(grown))), all ? ' since you bought' : ` on ${sums.length} of ${group('investments').items.length}`];
    },
  };
  const oldest = (items) => items.map((row) => row.of.read).filter(Boolean).sort()[0];
  const AGES = {
    worth: () => ({ since: data.oldest, words: updated(data.oldest) }),
    savings: () => ({ since: oldest(group('savings').items), words: updated(oldest(group('savings').items)) }),
    investments() {
      const days = group('investments').items.filter(({ of }) => of.symbol && of.price_day).map(({ of }) => of.price_day).sort();
      return { words: days.length ? `Prices of ${kit.day(days[0], { day: 'numeric', month: 'long', ...kit.yearOf(days[0], view.page.today) })}` : '' };
    },
  };
  const SUMS = { worth: () => data.net, savings: () => group('savings').worth, investments: () => group('investments').worth };

  function write(sheet, still) {
    const { id, note, sum, say, list } = sheet;
    const { since, words } = AGES[id]();
    note.textContent = words;
    if (since) note.dataset.since = since;
    else delete note.dataset.since;
    const text = amount(SUMS[id]());
    sum.className = `sw-sum${text.length > 11 ? ' six' : text.length > 9 ? ' five' : text.length > 8 ? ' four' : ''}`;
    budget.roll(sum, text, still);
    say.replaceChildren(...[SAYS[id]()].flat());
    const key = JSON.stringify([data, view.page.people, ...group(id === 'worth' ? 'everyday' : id)?.items.map((row) => more.has(row.id)) ?? []]);
    if (list.key === key) return;
    list.key = key;
    list.replaceChildren(...PANELS[id]().flat(Infinity).filter(Boolean));
  }

  // ---- the bar

  let parts = []; // every part of the bar, from the budget's account on
  let marks = []; // the words on it
  let spent = 0; // of the budget: the room the bar leaves for it, gone once all is in view
  let cams = [];
  let width = 0;

  function build() {
    const counted = groups.flatMap((one) => one.items).filter((row) => row.of.counts && row.worth > 0);
    const has = counted.reduce((sum, row) => sum + row.worth, 0);
    const period = !view.ago && view.page.period;
    const { free = 0, due = 0, extra = 0 } = period ? budget.shares(period) : {};
    const full = free + due + extra;
    const matched = has > 0 && full > 0;
    spent = matched ? (has * (100 - full)) / full : 0;
    parts = matched
      ? [['left', free], ['due', due], ['extra', extra]].filter(([, share]) => share > 0).map(([kind, share]) => ({ kind, size: (has * share) / full, group: 'everyday', budget: true }))
      : has > 0 ? [{ kind: 'everyday', size: has, group: 'everyday', budget: true, step: 0 }] : [];
    for (const { id, items } of groups) {
      if (id === 'owed') continue;
      for (const row of items) if (row.worth > 0 && !row.of.counts) parts.push({ kind: id, size: row.worth, group: id, step: row.step, row });
    }
    let x = 0;
    for (const part of parts) {
      part.x = x;
      x += part.size;
    }
    const spans = groups
      .filter(({ id }) => id !== 'owed')
      .map(({ id, name, worth }) => {
        const own = parts.filter((part) => part.group === id);
        return own.length && { id, name, worth, x: own[0].x, end: own.at(-1).x + own.at(-1).size };
      })
      .filter(Boolean);
    const total = Math.max(1, x);
    const begun = matched ? has + spent : has || total;
    cams = views.map((id) => {
      if (id === 'budget') return [0, begun];
      if (id === 'worth') return [0, total];
      const span = spans.find((one) => one.id === id);
      return [span.x, span.end];
    });
    parts.total = total;
    for (const part of parts) {
      part.el = h(`b.sw-part.${part.kind}`);
      if (part.step !== undefined) vars(part.el, { '--step': `${part.step}%` });
    }
    const tag = (kind, words, figure) => h(`span.sw-tag${kind}`, h('small', words), h('strong', figure));
    marks = [
      ...parts.filter((part) => part.row && views.includes(part.group)).map((part) => ({ x: part.x, end: part.x + part.size, at: views.indexOf(part.group), el: tag('', part.row.name, round(part.size)), part })),
      ...spans.map((span) => ({ x: span.x, end: span.end, at: 1, el: tag('.all', span.name, `${Math.round((100 * span.worth) / total)}%`), span })),
    ];
    whole.replaceChildren(...parts.map((part) => part.el), ...marks.map((mark) => mark.el));
    measure();
  }
  function measure() {
    width = bar.clientWidth;
    marks.forEach((mark) => (mark.need = mark.el.offsetWidth));
    const room = strip.clientWidth - 24 - 38;
    const most = Math.max(0, names.scrollWidth - room);
    ways = [...names.children].map((el, i, all) => (i ? clamp(el.offsetLeft - (all[i - 1].offsetWidth + 18), 0, most) : 0));
    if (names.lastElementChild && ways.length) ways[ways.length - 1] = most;
  }
  let ways = []; // how far the names are scrolled for each view

  // Between two views it zooms at an even rate, about the point that stays still between them.
  function camera(t) {
    const i = clamp(Math.floor(t), 0, cams.length - 2);
    const u = clamp(t - i, 0, 1);
    const [a, b] = [cams[i], cams[i + 1]];
    const [wa, wb] = [a[1] - a[0], b[1] - b[0]];
    if (Math.abs(wb - wa) < 1) return [lerp(a[0], b[0], u), wa];
    const w = Math.exp(lerp(Math.log(wa), Math.log(wb), u));
    return [lerp(a[0], b[0], (w - wa) / (wb - wa)), w];
  }

  // ---- one moment of the deck

  let p = 0; // where it is, between the views
  let at = 0; // the view it is on, or on its way to
  let moving = false;
  const on = () => views.length > 1 && !home.classList.contains('new');
  const budgets = () => [title, age, $('.big', cap), $('.say', stay), $('.setit', stay), $('.split', foot), ...$$(':scope > :not(.sw-lists, .wx, canvas)', paper)];
  let slid = []; // the parts of the budget's view that are pushed aside

  function draw() {
    const across = hero.clientWidth;
    const last = views.length - 1;
    const over = p < 0 ? -p : p > last ? last - p : 0;
    const [from, w] = camera(p);
    const scale = width / w;
    const near = clamp(p, 0, 1);
    const gap = spent * (1 - near);
    const px = (x, own) => (x + (own ? 0 : gap) - from) * scale;

    // The budget's own things go aside as they are; what the weather left goes first. The list goes by whole pixels:
    // the browser keeps its picture, and drawn between two pixels it would stay soft.
    const off = -p * across;
    const fades = clamp(1.1 - Math.abs(p) * 1.7, 0, 1);
    for (const el of slid) {
      el.style.translate = el === title ? `${off.toFixed(1)}px calc(var(--drop) * (1 - var(--p)))` : el.parentElement === paper ? `${Math.round(off * 0.16)}px 0` : `${off.toFixed(1)}px 0`;
      if (el !== age && !(el === title && el.matches('.plain'))) el.style.opacity = el.parentElement === paper ? clamp(1 - Math.abs(p) * 1.7, 0, 1) : fades;
    }
    if (slid.length) vars(week, { '--here': clamp(1 - p * 4, 0, 1).toFixed(3) });

    sheets.forEach((sheet, n) => {
      const far = n + 1 - p;
      const shown = Math.abs(far) < 1;
      const x = `${(far * across).toFixed(1)}px 0`;
      for (const el of [sheet.face, sheet.say]) {
        el.hidden = !shown;
        if (!shown) continue;
        el.style.translate = far ? x : '';
        el.style.opacity = far ? clamp(1.15 - Math.abs(far) * 1.3, 0, 1) : '';
      }
      const close = clamp(1 - Math.abs(far) * 1.7, 0, 1);
      sheet.list.hidden = !close && n + 1 !== at;
      sheet.list.style.translate = far ? `${(far * across * 0.16).toFixed(1)}px 0` : '';
      sheet.list.style.opacity = far ? close : '';
    });

    // The bar grows from the thin one of the budget, and its parts move as the look goes nearer or further.
    const tall = lerp(LOW, TALL, near);
    vars(bar, { height: near ? `${tall.toFixed(1)}px` : '', 'border-radius': near ? `${lerp(7, 17, near).toFixed(1)}px` : '', translate: over ? `${(over * 60).toFixed(1)}px 0` : '' });
    week.classList.toggle('sw-strip', near > 0);
    week.classList.toggle('sw-gone', near === 1);
    const apart = clamp(Math.abs(p - 1) * 2.2, 0, 1);
    vars(whole, { '--apart': apart.toFixed(3) });
    parts.forEach((part, i) => {
      const [a, b] = [px(part.x, part.budget), px(part.x + part.size, part.budget)];
      const next = parts[i + 1];
      // With all in view a group is one block; nearer by, it comes apart into what is in it.
      const room = !next || part.budget ? 0 : Math.min(3, (b - a) * 0.4) * (next.group === part.group ? apart : 1);
      const hidden = b < -2 || a > width + 2;
      part.el.style.visibility = hidden ? 'hidden' : '';
      if (hidden) return;
      const start = Math.max(-20, a);
      part.el.style.translate = `${start.toFixed(2)}px 0`;
      part.el.style.width = `${clamp(b - start - room + (next?.group === part.group && !apart ? 0.6 : 0), 0, width + 60).toFixed(2)}px`;
    });
    for (const mark of marks) {
      const [a, b] = [Math.max(0, px(mark.x)), Math.min(width, px(mark.end))];
      const fits = clamp((b - a - mark.need) / 4, 0, 1);
      const seen = moving ? clamp(1 - Math.abs(p - mark.at) * 2.4, 0, 1) * fits : +(fits > 0 && p === mark.at);
      mark.el.style.visibility = seen ? '' : 'hidden';
      if (!seen) continue;
      mark.el.style.opacity = seen.toFixed(3);
      mark.el.style.translate = `${a.toFixed(1)}px 0`;
    }
    const owed = Math.min(data?.owed || 0, parts.total);
    vars(owing, { opacity: owed ? clamp(1 - Math.abs(p - 1) * 3, 0, 1) : 0, '--x': `${px(parts.total - owed).toFixed(1)}px`, '--w': `${Math.max(owed ? 6 : 0, owed * scale).toFixed(1)}px` });

    // The room under the bar goes from the budget's rows to what the others need.
    foot.style.height = near ? `${lerp(tallFoot, 54 + TALL + 14, near).toFixed(1)}px` : '';
    [...names.children].forEach((el, i) => vars(el, { '--on': clamp(1 - Math.abs(p - i), 0, 1).toFixed(3) }));
    const i = clamp(Math.floor(p), 0, last - 1);
    names.style.translate = `${-lerp(ways[i] || 0, ways[i + 1] || 0, clamp(p - i, 0, 1)).toFixed(1)}px 0`;
    if (near !== drawnNear) {
      drawnNear = near;
      budget.fit();
    }
    // Drawn anew at rest on the budget's view, nothing has moved for the piggy, which may be asleep.
    if (moving || at) budget.piggy?.moved();
    budget.deck.onMove?.(p);
  }
  let drawnNear = 0;
  let tallFoot = 0; // the budget's own, as last seen

  // Anything that moves begins here, and ends in rest().
  function stir() {
    if (moving) return;
    moving = true;
    if (!at) {
      foot.style.height = '';
      tallFoot = foot.hidden ? 0 : foot.offsetHeight;
    }
    week.classList.add('sw-moving');
    slid = budgets();
    measure();
    if (budget.piggy?.hands?.free) budget.piggy.hands.leave();
    budget.piggy?.line?.hush();
    budget.deck.onStir?.();
  }
  function rest() {
    moving = false;
    p = at;
    draw();
    week.classList.remove('sw-moving');
    for (const el of slid) el.style.translate = el.style.opacity = '';
    week.style.removeProperty('--here');
    slid = [];
    // The weather and the piggy look anew at where they are.
    if (!at) budget.piggy?.moved();
    budget.deck.onRest?.(views[at]);
  }

  let stop = () => {};
  function to(next, v = 0) {
    next = clamp(next, 0, views.length - 1);
    if (!on()) return;
    stop();
    stir();
    const changed = next !== at;
    const before = at;
    at = next;
    settled();
    if (changed) {
      // Scrolled into a list, the next one begins at its top.
      const most = Math.max(0, hero.offsetHeight - 28 - 68);
      if (home.scrollTop > most) home.scrollTop = wide() ? 0 : most;
      budget.deck.onTurn?.(views[at], views[before]);
    }
    const across = hero.clientWidth || 390;
    stop = spring(p * across, at * across, v, (x) => ((p = x / across), draw()), rest, Math.abs(at - p) > 1.2 ? 90 : 150);
  }
  // Which view is on, for the styles, the keyboard and who reads the page aloud.
  function settled() {
    if (at) week.dataset.view = views[at];
    else delete week.dataset.view;
    week.dataset.tone = at ? 'ok' : view.tone;
    budget.tint(week.dataset.tone);
    [...names.children].forEach((el, i) => (i === at ? el.setAttribute('aria-current', 'true') : el.removeAttribute('aria-current')));
    sheets.forEach((sheet, n) => {
      const here = n + 1 === at;
      sheet.list.classList.toggle('here', here);
      sheet.list.inert = !here;
      sheet.list.hidden = !here && !moving;
    });
  }

  // ---- drawn from the server's answer

  let page = null; // the answer of the budget the deck was last read for
  async function load() {
    let answer;
    try {
      answer = await api('GET', '/api/accounts');
    } catch {
      return; // the budget says what is wrong; what is drawn stays
    }
    if (JSON.stringify(answer) !== JSON.stringify(data)) {
      data = answer;
      paint(true);
    }
    // Then what the lists say besides, one after another and unseen.
    for (const { id, items } of groups.filter((one) => views.includes(one.id))) {
      for (const row of items) {
        if (id === 'investments' && !row.of.symbol && row.of.growth == null) continue;
        const path = id === 'savings' ? `/api/accounts/${encodeURIComponent(row.id)}/entries` : `/api/assets/${row.id}`;
        await api('GET', path).then((got) => more.set(row.id, got), () => {});
      }
      const sheet = sheets.find((one) => one.id === id);
      if (sheet && data === answer) {
        sheet.list.key = '';
        write(sheet, true);
      }
    }
  }

  function paint(still) {
    if (!data || !view.page?.period) return;
    const was = views[at];
    sort();
    const now = Math.max(0, views.indexOf(was));
    const active = on();
    week.classList.toggle('decked', active);
    strip.hidden = !active;
    if (names.key !== views.join()) {
      names.key = views.join();
      names.replaceChildren(...views.map((id, i) => h('button', { type: 'button', 'data-view': id, onclick: () => to(i) }, NAMES[id])));
      sheets = views.slice(1).map(face_);
      faces.replaceChildren(...sheets.map((sheet) => sheet.face));
      says.replaceChildren(...sheets.map((sheet) => sheet.say));
      lists.replaceChildren(...sheets.map((sheet) => sheet.list));
      if (active) move(strip, [{ opacity: 0 }, { opacity: 1 }], { duration: 400 });
    }
    if (!active) {
      if (at) {
        stop();
        at = p = 0;
        settled();
        rest();
      }
      return;
    }
    for (const sheet of sheets) write(sheet, still);
    build();
    if (now !== at) {
      at = now;
      if (!moving) p = at;
    }
    settled();
    draw();
  }

  // The budget has been drawn: with a new answer, what they have is read again too.
  function painted() {
    if (view.page !== page) {
      page = view.page;
      load();
    }
    title.classList.toggle('plain', title.said === JSON.stringify('Balance'));
    if (on() && !moving) paint(true);
  }
  let sized = 0;
  new ResizeObserver(() => {
    if (!on() || moving || bar.clientWidth === sized) return;
    sized = bar.clientWidth;
    measure();
    draw();
  }).observe(bar);
  document.fonts.ready.then(() => on() && !moving && (measure(), draw()));

  // ---- the bar pressed: nearer to a group, or into one thing

  bar.addEventListener('click', (e) => {
    if (!at || moving) return;
    const x = e.clientX - bar.getBoundingClientRect().left;
    const [from, w] = camera(at);
    const value = from + (x / width) * w;
    if (at > 1) {
      const part = parts.find((one) => value >= one.x && value < one.x + one.size);
      if (part?.row) budget.push(part.row.account ? 'account' : 'asset', part.row.id);
      return;
    }
    const span = marks.find((mark) => mark.span && value >= mark.x && value < mark.end)?.span;
    if (!span) return;
    const next = views.indexOf(span.id);
    if (next > 0) return to(next);
    const section = $(`[data-group="${span.id}"]`, sheets[at - 1].list);
    home.scrollTo({ top: home.scrollTop + section.getBoundingClientRect().top - home.getBoundingClientRect().top - (wide() ? 0 : 68), behavior: calm() ? 'auto' : 'smooth' });
    section.animate([{ background: 'var(--tint)' }, { background: 'transparent' }], { duration: 1400, easing: 'ease-in' });
  });

  // ---- two fingers on a trackpad

  let rolled = null; // what they have pushed so far; false once that was enough
  let quiet;
  home.addEventListener(
    'wheel',
    (e) => {
      if (!on() || Math.abs(e.deltaX) <= Math.abs(e.deltaY) || !(at || e.target.closest('.hero, .cap'))) return;
      e.preventDefault();
      clearTimeout(quiet);
      quiet = setTimeout(() => {
        if (typeof rolled === 'number') to(Math.round(clamp(p, at - 1, at + 1)));
        rolled = null;
      }, 130);
      if (rolled === false) return;
      if (rolled === null) {
        rolled = 0;
        budget.deck.start();
      }
      rolled += e.deltaX;
      budget.deck.drag(-rolled * 1.1);
      if (Math.abs(p - from) > 0.4) {
        rolled = false;
        to(clamp(at + Math.sign(p - from), 0, views.length - 1));
      }
    },
    { passive: false },
  );

  let from = 0;
  budget.deck = {
    get on() {
      return on();
    },
    // On a view other than the budget's, or on the way to it.
    get away() {
      return at > 0;
    },
    get id() {
      return views[at];
    },
    get moving() {
      return moving;
    },
    get where() {
      return p;
    },
    to: (id) => to(typeof id === 'string' ? views.indexOf(id) : id),
    painted,
    load,
    // Whether a sideways drag that starts there is the deck's: on the blue, and on the lists that have no weeks.
    takes: (el) => on() && (at > 0 || !!el.closest('.hero, .cap')) && !el.closest('.menu'),
    start() {
      stop();
      from = clamp(p, 0, views.length - 1);
      stir();
      p = from;
    },
    drag(dx) {
      const next = from - dx / (hero.clientWidth || 390);
      const end = views.length - 1;
      p = next < 0 ? next / 3 : next > end ? end + (next - end) / 3 : next;
      draw();
    },
    drop(vx) {
      const across = hero.clientWidth || 390;
      const goal = p - (vx / across) * 0.18;
      const near = Math.round(goal);
      to(clamp(Math.abs(p - at) > 0.32 && near === at ? at + Math.sign(p - at) : near, at - 1, at + 1), -vx);
    },
    key(e) {
      if (!on() || (!at && document.activeElement?.closest('.paper'))) return false;
      e.preventDefault();
      to(at + (e.key === 'ArrowRight' ? 1 : -1));
      return true;
    },
    // Where the piggy stands along the bar; x is its place on the budget's view.
    stand(x, wide) {
      if (!on() || (!at && !moving)) return undefined;
      const spots = views.map((id, i) => (i ? clamp(wide * SPOTS[id], 21, wide - 21) : x));
      const i = clamp(Math.floor(p), 0, views.length - 2);
      return lerp(spots[i], spots[i + 1], clamp(p - i, 0, 1));
    },
    // The title and the figure in the small header, and the large figure.
    get heads() {
      return at ? [sheets[at - 1].name, sheets[at - 1].sum] : undefined;
    },
    get figure() {
      return at ? sheets[at - 1].sum : undefined;
    },
    get data() {
      return data;
    },
    whole: () => ({ bar, parts, camera: () => camera(p) }),
    row: (id) => groups.flatMap((one) => one.items).find((row) => row.id === id),
  };
}
