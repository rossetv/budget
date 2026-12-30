'use strict';
// The home as a deck: the blue swipes from the budget to all they have, their savings and their investments. One bar
// is all of it, and each view looks at its part from nearer or from further away. The budget's own view is week.js's,
// untouched; with nothing but the budget's account there is no deck at all.
{
  const { $, $$, h, vars, icons, calm, spring, move, cash, api } = kit;
  const { view, home, cap, wide } = budget;
  const { updated, bankBoxes } = budget.accountWords;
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

  let latest = null; // the last answer of /api/accounts
  let data = null; // the one that groups and all that is drawn are of: during a movement still the one before
  let groups = [];
  let views = ['budget'];
  const more = new Map(); // by its id, what a list says besides: a holding's history, a savings account's entries

  // A view is there for what is listed, not for what it comes to: there is something besides the one account of the
  // budget, and something to put in it.
  function sort() {
    data = latest;
    groups = data ? budget.worth.groups(data) : [];
    const rows = groups.flatMap((one) => one.items);
    const more = rows.length > 1 || rows.some((row) => !row.of.counts);
    views = !view.page?.period || !data?.currency.code || !more ? ['budget'] : ['budget', 'worth', ...['savings', 'investments'].filter(group)];
  }
  const group = (id) => groups.find((one) => one.id === id);
  const amount = (n) => cash(n, data.currency);
  const round = (n) => kit.wholeCash(Math.round(n / 100) * 100, data.currency);
  const drawn = (items) => items.reduce((sum, row) => sum + Math.max(0, row.worth ?? 0), 0);
  // A group's part of all that the bar draws, which is what every share of it says.
  function share(id) {
    const all = drawn(groups.filter((one) => one.id !== 'owed').flatMap((one) => one.items));
    return all > 0 ? Math.round((100 * drawn(group(id).items)) / all) : null;
  }
  // Nothing to show in a group of which no figure is known.
  const known = (id) => group(id).items.some((row) => row.worth != null);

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

  const top = (words, add) =>
    h('.sw-top', h('h2', words), add && h('button.lookup', { type: 'button', 'aria-label': add, 'data-go': 'add-asset/', onclick: () => budget.push('add-asset') }, icons.plus()));
  const rows = (items, rich) =>
    h('ul', items.map((row) => budget.worth.line(row, data.currency, { rich, closes: more.get(row.id)?.closes, jumps: more.get(row.id)?.jumps })));

  // A name said under the figure is not said again, unless the list has the reason for it.
  function missing(id) {
    const own = id !== 'worth' && new Set(group(id).items.map((row) => row.id));
    const out = data.left_out.filter((one) => !own || own.has(one.id));
    return budget.worth.left(oneShort(leftOf(id)) ? out.filter((one) => one.why === 'gone') : out);
  }
  const PANELS = {
    worth: () => [
      ...bankBoxes(data.accounts),
      top('Everything', 'Add something you own'),
      groups.map((one) => h('section', { 'data-group': one.id }, h('.day', h('h3', one.name), h('span', known(one.id) ? amount(one.worth) : '')), rows(one.items))),
      missing('worth'),
    ],
    savings: () => [
      ...bankBoxes(group('savings').items.map((row) => row.of)),
      top('Accounts'),
      rows(group('savings').items),
      missing('savings'),
      flows(),
    ],
    investments: () => [
      top('Holdings', 'Add a holding'),
      h('p.sw-cols', { 'aria-hidden': 'true' }, h('span', 'A year'), h('span', 'Since bought')),
      rows(group('investments').items, true),
      missing('investments'),
    ],
  };
  // What went into the savings and out of them, the latest first. What never moved money is in neither, nor is what
  // was in another currency than the account's: how much it moved is not known.
  function flows() {
    const { NEVER } = budget.accountWords;
    const all = group('savings')
      .items.flatMap(({ of }) => (more.get(of.id)?.entries || []).map((entry) => ({ entry, of, in: entry.currency || more.get(of.id).currency })))
      .filter(({ entry }) => !NEVER.includes(entry.kind) && entry.kind !== 'foreign')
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
    savings: () => (known('savings') && share('savings') != null ? [strong(`${share('savings')}%`), ' of what you have'] : ''),
    investments() {
      const all = group('investments').items;
      const mine = all.filter(({ of }) => of.mine && of.growth != null);
      if (mine.some((row) => !more.has(row.id))) return ' ';
      const gains = mine.map(grownOf).filter((grown) => grown != null);
      if (!gains.length) return '';
      const grown = gains.reduce((sum, one) => sum + one, 0);
      return [grown < 0 ? 'Down ' : 'Up ', strong(amount(Math.abs(grown))), gains.length === all.length ? ' since you bought' : ` on ${gains.length} of ${all.length}`];
    },
  };
  // What a view's figure leaves out: said under it, one short name, or else how many, and the list names them.
  function leftOf(id) {
    if (SUMS[id]() == null) return [];
    const own = id !== 'worth' && new Set(group(id).items.map((row) => row.id));
    return data.left_out.filter((one) => !own || own.has(one.id));
  }
  const oneShort = (out) => out.length === 1 && out[0].name.length <= 14;
  function without(id) {
    const out = leftOf(id);
    if (!out.length) return '';
    const things = id === 'investments' ? 'holding' : out.some((one) => data.assets.some((asset) => asset.id === one.id)) ? 'thing' : 'account';
    return h('span.sw-out', `Without ${oneShort(out) ? out[0].name : `${out.length} ${things}${out.length > 1 ? 's' : ''}`}`);
  }
  // What a holding has grown by, in the list's currency: with no rate to it, that is not known.
  function grownOf({ id, of }) {
    const got = more.get(id);
    return (got.theirs?.own ?? (of.currency === data.currency.code ? got.own : null))?.grown;
  }
  const oldest = (items) => items.map((row) => row.of.read).filter(Boolean).sort()[0];
  const AGES = {
    worth: () => ({ since: data.oldest, words: updated(data.oldest) }),
    savings: () => ({ since: oldest(group('savings').items), words: updated(oldest(group('savings').items)) }),
    investments() {
      // Of the looked up prices the oldest day; where every price was typed, of those.
      const items = group('investments').items.filter(({ of }) => of.price_day);
      const looked = items.filter(({ of }) => of.symbol);
      const [first] = (looked.length ? looked : items).map(({ of }) => of.price_day).sort();
      return { words: first ? `Prices of ${budget.pageWords.longDay(first)}` : '' };
    },
  };
  const SUMS = {
    worth: () => data.net,
    savings: () => (known('savings') ? group('savings').worth : null),
    investments: () => (known('investments') ? group('investments').worth : null),
  };

  function write(sheet, still) {
    const { id, note, sum, say, list } = sheet;
    const { since, words } = AGES[id]();
    note.textContent = words;
    if (since) note.dataset.since = since;
    else delete note.dataset.since;
    const value = SUMS[id]();
    const text = value == null ? '–' : amount(value);
    sum.className = `sw-sum${text.length > 11 ? ' six' : text.length > 9 ? ' five' : text.length > 8 ? ' four' : ''}`;
    budget.roll(sum, text, still);
    say.replaceChildren(...[SAYS[id](), without(id)].flat());
    const key = JSON.stringify([data, view.page.people, view.page.today]);
    if (list.key === key) return;
    list.key = key;
    const focused = list.contains(document.activeElement) && document.activeElement.dataset.go;
    list.replaceChildren(...PANELS[id]().flat(Infinity).filter(Boolean));
    if (focused) $(`[data-go="${focused}"]`, list)?.focus({ preventScroll: true });
  }

  // ---- the bar

  let parts = []; // every part of the bar, from the budget's account on
  let marks = []; // the words on it
  let spent = 0; // of the budget: the room the bar leaves for it, gone once all is in view
  let cams = [];
  let width = 0;
  let lift = 0; // how much lower than on the budget's view the bar stands on the others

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
      .map(({ id, name }) => {
        const own = parts.filter((part) => part.group === id);
        return own.length && { id, name, x: own[0].x, end: own.at(-1).x + own.at(-1).size };
      })
      .filter(Boolean);
    const total = Math.max(1, x);
    const begun = matched ? has + spent : has || total;
    cams = views.map((id) => {
      if (id === 'budget') return [0, begun];
      if (id === 'worth') return [0, total];
      const span = spans.find((one) => one.id === id);
      // A view with nothing to draw looks past the end of the bar.
      return span ? [span.x, span.end] : [1.1 * total, 2.1 * total];
    });
    parts.total = total;
    for (const part of parts) {
      part.el = h(`b.sw-part.${part.kind}`);
      if (part.step !== undefined) vars(part.el, { '--step': `${part.step}%` });
    }
    const tag = (kind, words, figure) => h(`span.sw-tag${kind}`, h('small', words), h('strong', figure));
    marks = [
      ...parts.filter((part) => part.row && views.includes(part.group)).map((part) => ({ x: part.x, end: part.x + part.size, at: views.indexOf(part.group), el: tag('', part.row.name, round(part.size)), part })),
      ...spans.map((span) => ({ x: span.x, end: span.end, at: 1, el: tag('.all', span.name, `${share(span.id)}%`), span })),
    ];
    whole.replaceChildren(...parts.map((part) => part.el), ...marks.map((mark) => mark.el));
    measure();
  }
  function measure() {
    width = bar.clientWidth;
    marks.forEach((mark) => (mark.need = mark.el.offsetWidth));
    // What is left out is a third line under what is owed, and needs the room of the budget's sentence also where the
    // budget has none.
    lift = !wide() && data?.owed && leftOf('worth').length && $('.say', stay).matches('.empty') ? 48 : 0;
    const room = strip.clientWidth - 24 - 38;
    // In a computer's window all the names are in reach at once, and none moves.
    const most = wide() ? 0 : Math.max(0, names.scrollWidth - room);
    ways = [...names.children].map((el, i, all) => (i ? clamp(el.offsetLeft - (all[i - 1].offsetWidth + 18), 0, most) : 0));
    if (names.lastElementChild && ways.length) ways[ways.length - 1] = most;
  }
  let ways = []; // how far the names are scrolled for each view

  // Between two views it zooms at an even rate, about the point that stays still between them.
  function camera(t) {
    // With the budget's view alone there is nowhere to look.
    if (cams.length < 2) return [0, 1];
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
    vars(whole, { '--apart': apart.toFixed(3), '--near': `${(near * 100).toFixed(1)}%` });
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
    stay.style.paddingTop = near && lift ? `${(lift * near).toFixed(1)}px` : '';
    [...names.children].forEach((el, i) => vars(el, { '--on': clamp(1 - Math.abs(p - i), 0, 1).toFixed(3) }));
    const i = clamp(Math.floor(p), 0, last - 1);
    names.style.translate = `${-lerp(ways[i] || 0, ways[i + 1] || 0, clamp(p - i, 0, 1)).toFixed(1)}px 0`;
    if (near !== drawnNear || lift !== drawnLift) {
      [drawnNear, drawnLift] = [near, lift];
      budget.fit();
    }
    // Drawn anew at rest on the budget's view, nothing has moved for the piggy, which may be asleep.
    if (moving || at) budget.piggy?.moved();
    budget.deck.onMove?.(p);
    budget.sky?.slide?.();
    if (!left && p > 0.02) {
      left = true;
      besides();
    }
  }
  let drawnNear = 0;
  let drawnLift = 0;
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
    // The window may have changed its size under the movement.
    if (bar.clientWidth && bar.clientWidth !== width) measure();
    draw();
    week.classList.remove('sw-moving');
    for (const el of slid) el.style.translate = el.style.opacity = '';
    week.style.removeProperty('--here');
    slid = [];
    // The weather and the piggy look anew at where they are.
    if (!at) budget.piggy?.moved();
    budget.deck.onRest?.(views[at]);
    if (stale) paint(true);
  }

  let stop = () => {};
  function to(next, v = 0) {
    // The views may have gone from the page while a finger held them.
    if (!on()) return void (moving && (stop(), rest()));
    next = clamp(next, 0, views.length - 1);
    stop();
    stir();
    if (next !== at) {
      // Scrolled into a list, the next one begins at its top.
      const most = Math.max(0, hero.offsetHeight - 28 - 68);
      if (home.scrollTop > most) home.scrollTop = wide() ? 0 : most;
      turn(next);
    } else settled();
    const across = hero.clientWidth || 390;
    stop = spring(p * across, at * across, v, (x) => ((p = x / across), draw()), rest, Math.abs(at - p) > 1.2 ? 90 : 150);
  }
  function turn(next) {
    at = next;
    settled();
    // Whether the age of the figures is said depends on the view: an earlier week has none.
    if (view.page.period) budget.sayAge(true);
    budget.deck.onTurn?.(views[at]);
    // Another view opens: the weather plays at full for a moment.
    budget.air?.opens();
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

  // The accounts are read with the home. An answer that comes after a newer one has been drawn is let go.
  let page = null; // the answer of the budget the deck was last read for
  let sent = 0;
  let taken = 0;
  async function load() {
    const mine = ++sent;
    let answer;
    try {
      answer = await api('GET', '/api/accounts');
    } catch {
      return; // the budget says what is wrong; what is drawn stays
    }
    if (mine < taken) return;
    taken = mine;
    if (JSON.stringify(answer) !== JSON.stringify(latest)) {
      latest = answer;
      paint(true);
    }
    besides();
  }

  // What the lists say besides, read one after another and unseen: once the budget has been left, and again only
  // when the accounts have answered differently. A read that failed is made again with the next one.
  let left = false;
  const readFor = new Map(); // by its id, the answer of the accounts a row's own was read after
  async function besides() {
    if (!left) return;
    for (const { id, items } of groups.filter((one) => views.includes(one.id) && one.id !== 'worth')) {
      for (const row of items) {
        if (id === 'investments' && !row.of.symbol && row.of.growth == null) continue;
        const after = data;
        if (readFor.get(row.id) === after) continue;
        readFor.set(row.id, after);
        const path = id === 'savings' ? `/api/accounts/${encodeURIComponent(row.id)}/entries` : `/api/assets/${row.id}`;
        const got = await api('GET', path).catch(() => null);
        // A newer answer of the accounts has asked for it again meanwhile.
        if (readFor.get(row.id) !== after) continue;
        if (!got) {
          readFor.delete(row.id);
          continue;
        }
        more.set(row.id, got);
        const sheet = sheets.find((one) => one.id === id);
        if (sheet) {
          sheet.list.key = '';
          write(sheet, true);
        }
      }
    }
  }

  // The parts the deck puts into the page, there only while it has views besides the budget's.
  function mount(is) {
    if (is === strip.isConnected) return;
    if (!is) return [strip, faces, says, whole, owing, lists].forEach((el) => el.remove());
    $('.capbg', cap).after(strip, faces);
    stay.append(says);
    bar.append(whole);
    bar.after(owing);
    paper.append(lists);
  }

  let stale = false; // to be drawn again once it stands still
  function paint(still) {
    // Nothing is drawn anew under a movement: it is once that is over.
    stale = moving;
    if (moving) return;
    const was = views[at];
    sort();
    const active = on();
    const now = active ? Math.max(0, views.indexOf(was)) : 0;
    const turned = now !== at;
    at = now;
    week.classList.toggle('decked', active);
    strip.hidden = !active;
    mount(active);
    budget.nameHome?.();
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
      if (turned) {
        cams = [];
        parts = Object.assign([], { total: 0 });
        marks = [];
        turn(at);
        rest();
      }
      return;
    }
    for (const sheet of sheets) write(sheet, still);
    build();
    if (turned) {
      turn(at);
      rest();
    } else {
      p = at;
      settled();
      draw();
    }
    besides();
  }

  // The budget has been drawn: with a new answer, what they have is read again too.
  function painted() {
    if (view.page !== page) {
      page = view.page;
      load();
    }
    title.classList.toggle('plain', title.said === JSON.stringify('Balance'));
    if (latest) paint(true);
  }
  // The home shut behind a page or a sheet is come back to: something may have been added elsewhere meanwhile.
  new MutationObserver(() => !home.inert && load()).observe(home, { attributeFilter: ['inert'] });
  // Styles cannot tell from --p, which fades the age line, when it is no longer seen.
  new MutationObserver(() => age.classList.toggle('sw-faded', +cap.style.getPropertyValue('--p') >= 0.24)).observe(cap, { attributeFilter: ['style'] });
  new ResizeObserver(() => {
    if (!on() || moving || bar.clientWidth === width) return;
    measure();
    draw();
  }).observe(bar);
  document.fonts.ready.then(() => on() && !moving && data && (measure(), draw()));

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
      if (!on() || Math.abs(e.deltaX) <= Math.abs(e.deltaY) || !(at || e.target.closest('.hero, .cap')) || e.target.closest('.menu')) return;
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
    get name() {
      return NAMES[views[at]];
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
    // What has a drag of its own keeps it.
    takes: (el) => on() && (at > 0 || !!el.closest('.hero, .cap')) && !el.closest('.menu, input, select, textarea'),
    start() {
      stop();
      from = clamp(p, 0, views.length - 1);
      stir();
      p = from;
    },
    drag(dx) {
      // The deck may have gone from under the finger.
      if (!moving) return;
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
      // On the budget the arrows turn the weeks as they always have; only past the present one does the right go on.
      if (!at && (e.key === 'ArrowLeft' || view.ago)) return false;
      e.preventDefault();
      to(at + (e.key === 'ArrowRight' ? 1 : -1));
      return true;
    },
    // Where the piggy stands along the bar; x is its place on the budget's view.
    stand(x, wide) {
      if (!on() || (!at && !moving)) return undefined;
      // Under "owed", what is left out is a third line, low enough to meet the piggy: it stands further along then.
      const clear = (id, i) => (id === 'worth' && data.owed ? ($('.sw-out', sheets[i - 1].say)?.offsetWidth ?? -40) + 40 : 0);
      const spots = views.map((id, i) => (i ? clamp(Math.max(wide * SPOTS[id], clear(id, i)), 21, wide - 21) : x));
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
    whole: () => ({ bar, parts, camera: () => camera(p) }),
    // How far the bar still goes down on the way to the other views.
    get sinks() {
      return on() ? lift * (1 - clamp(p, 0, 1)) : 0;
    },
    // Of each view but the budget's, for what is drawn about its words.
    get sheets() {
      return on() ? sheets : [];
    },
    row: (id) => groups.flatMap((one) => one.items).find((row) => row.id === id),
  };
}
