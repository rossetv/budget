'use strict';
// What a person has and owes: its groups and their sums, one row of it with who sees it, and what is in no total.
{
  const { h, both, face, drawing, vars, icons, accIcon, catIcon } = kit;

  // ---- what they have, by group

  // What counts in the budget is for everyday, whatever the bank calls it.
  const isDebt = (a) => a.kind === 'card' || a.kind === 'loan';
  const groupOf = (a) => (isDebt(a) ? 'owed' : a.kind === 'savings' && !a.counts ? 'savings' : 'everyday');
  const ASSETS = { cash: 'everyday', shares: 'investments', other: 'owned' };

  // What /api/accounts answered, by group: each with its rows and their sum, and none without a row.
  function groups(data) {
    const { worthOf } = budget.accountWords;
    const rows = [
      ...data.accounts.map((a) => ({ of: a, id: a.id, name: a.name, group: groupOf(a), worth: a.owes != null ? -a.owes : worthOf(a), account: true })),
      ...data.assets.map((a) => ({ of: a, id: a.id, name: a.name, group: ASSETS[a.kind], worth: a.why ? null : a.worth })),
    ];
    const own = (id) => rows.filter((row) => row.group === id);
    // The budget's account first, then the largest.
    const large = (a, b) => !!b.of.counts - !!a.of.counts || (b.worth ?? 0) - (a.worth ?? 0);
    const named = { everyday: 'Everyday', savings: 'Savings', investments: 'Investments', owned: 'Other things', owed: 'Owed' };
    const found = Object.entries(named)
      .map(([id, name]) => {
        const items = own(id).sort(id === 'owed' ? (a, b) => (a.worth ?? 0) - (b.worth ?? 0) : large);
        return { id, name, items, worth: items.reduce((sum, row) => sum + (row.worth ?? 0), 0) };
      })
      .filter((group) => group.items.length);
    for (const { items } of found) {
      items.forEach((row, i) => (row.step = items.length > 1 ? Math.round((i / (items.length - 1)) * Math.min(62, 24 * (items.length - 1))) : 0));
    }
    return found;
  }

  // ---- one row, and who sees it

  // With what is owed not known, a zero would read as nothing owed: no amount stands there.
  const bare = (of) => of.balance === 0 && budget.accountWords.warnings(of).includes('Owed not known');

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

  // The picture of a thing kept by hand, by its kind.
  const PICTURES = { shares: () => icons.trends(), cash: () => catIcon('cash'), other: () => icons.uncat() };

  // currency is the list's. A tiled row has its picture in place of the bar. A rich row has the year's price, drawn
  // from closes and broken off at the jumps, and the growth since it was bought.
  function line(row, currency, { tiled = false, rich = false, closes, jumps } = {}) {
    const { place, pairOf, noFigure, MARK, warnings, remember } = budget.accountWords;
    const { of } = row;
    const { about, WHY, unitsOf, priceOf } = budget.assetWords;
    const { shortDay } = budget.pageWords;
    const [figure, own] = row.account ? pairOf(of, currency) : budget.assetWords.pairOf(of, currency);
    if (row.account) remember(of, currency);
    const at = of.kind === 'pocket' ? place(of) : [of.bank, of.ending].filter(Boolean).join('\u00a0');
    // An old price says its day in the mark beside it.
    const held = () => (of.old ? `${unitsOf(of.units)} at ${priceOf(of.price, of.currency)}` : about(of) || own);
    // A rich row leaves out a looked up price, but not one typed in: that one is as old as the day it was set.
    const holds = () => (of.typed && !of.old ? about(of) : unitsOf(of.units));
    // Cash in the list's own currency has nothing else to say, and its line must not stand empty.
    const words = row.account ? [of.counts && 'Budget', at].filter(Boolean).join(', ') : (rich ? of.units != null && holds() : held()) || 'Kept by hand';
    const rateOf = of.rate_day && `Old rate of ${shortDay(of.rate_day)}`;
    const marks = [
      ...(row.account
        ? [...warnings(of).map((mark) => (mark === 'Old rate' ? rateOf : mark)), MARK[of.why]]
        : [of.old && `Price of ${shortDay(of.price_day)}`, rateOf]),
    ].filter(Boolean);
    const missing = row.account ? noFigure(of) : WHY[of.why] || 'No figure';
    const empty = row.account && bare(of);
    const end = h('span.sw-end', !empty && (figure ? h('em', figure) : h('small', missing)));
    // A rich row gives the growth in place of the other amount. A tiled one keeps both, and only for the owner.
    const grew = (rich || (tiled && of.mine)) && of.growth != null;
    if (!(rich && grew) && !empty && own && own !== words) end.append(h('small', own));
    if (grew) end.append(h(`small.${tone(of.growth)}`, percent(of.growth)));
    return h(
      'li',
      vars(
        h(
          `button.sw-line.${row.group}${tiled ? '.tiled' : ''}`,
          {
            type: 'button',
            'data-go': `${row.account ? 'account' : 'asset'}/${row.id}`,
            onclick: () => budget.push(row.account ? 'account' : 'asset', row.id),
          },
          tiled ? h('span.sw-tile', { 'aria-hidden': 'true' }, row.account ? accIcon(of.icon) : PICTURES[of.kind]()) : h('i.sw-rule'),
          h('span.t', h('b', row.name), h('small', seers(of), h('span.dk-words', words)), marks.length > 0 && h('span.acc-marks', marks.map((text) => h('span.flag.down', text)))),
          rich && spark(closes, jumps),
          end,
        ),
        { '--step': `${row.step}%` },
      ),
    );
  }

  // The year's price, small. Its place is kept until it is known. Across a split the price is on another scale, so
  // only what came since the last one is drawn, where it stands in the year.
  function spark(closes = [], jumps = []) {
    const from = kit.addDays(budget.view.page.today, -365);
    const year = closes.filter(([day]) => day >= from);
    if (year.length < 8) return h('span.sw-spark');
    const time = (day) => Date.parse(day);
    // One close every two weeks throughout, so that the line has one texture, and a calm one at this size.
    const fortnight = (day) => Math.floor((time(day) / 864e5 - 4) / 14);
    const weekly = year.filter(([day], i) => i === year.length - 1 || fortnight(day) !== fortnight(year[i + 1][0]));
    const split = jumps.filter((day) => day > year[0][0]).sort().at(-1);
    const drawn = split ? weekly.filter(([day]) => day >= split) : weekly;
    if (drawn.length < 2) return h('span.sw-spark');
    const values = drawn.map(([, value]) => value);
    const [low, high] = [Math.min(...values), Math.max(...values)];
    const [t0, t1] = [time(weekly[0][0]), time(weekly.at(-1)[0])];
    const at = drawn.map(([day, value]) => [(1 + ((time(day) - t0) / (t1 - t0)) * 54).toFixed(1), (25 - ((value - low) / (high - low || 1)) * 22).toFixed(1)]);
    const [x, y] = at.at(-1);
    return drawing(`<svg class="sw-spark" viewBox="0 0 58 28" width="58" height="28" aria-hidden="true"><path d="M${at.join('L')}"></path><circle cx="${x}" cy="${y}" r="2.2"></circle></svg>`)();
  }

  // What is in no total, by name.
  function left(out) {
    const without = out.filter((one) => one.why !== 'gone').map((one) => one.name);
    const gone = out.filter((one) => one.why === 'gone').map((one) => one.name);
    const words = [without.length && `Without ${both(without)}.`, gone.length && `No longer given by the bank: ${both(gone)}.`].filter(Boolean);
    return words.length > 0 && h('p.sw-left', words.join(' '));
  }

  budget.worth = { groups, line, seers, left, bare };
}
