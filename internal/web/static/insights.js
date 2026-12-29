'use strict';
// The top of Trends: how the week or the month stands against the budget, ring by ring and bar by bar, and
// where the money went. The sheets that list more open from here.
{
  const { h, vars, catIcon, calm, move, cash, api, words, day } = kit;

  // The height of the budget line above the foot of the bars, and the most a bar rises above it.
  const LINE = 96;
  const ABOVE = 36;

  const sheet = (name, ...args) => budget.insightsSheets?.[name]?.(...args);

  // A tap that is not answered at once shows that it registered.
  budget.busy = async (el, work) => {
    const slow = setTimeout(() => el.setAttribute('aria-busy', 'true'), 150);
    try {
      return await work;
    } finally {
      clearTimeout(slow);
      el.removeAttribute('aria-busy');
    }
  };

  // Weeks that the month or a change of budget cuts. One marked part may still be whole.
  const isPart = (w) => kit.daysBetween(w.first, w.last) < 6;
  const dayNumbers = (w) => {
    const first = Number(w.first.slice(8));
    return w.first === w.last ? String(first) : `${first}–${Number(w.last.slice(8))}`;
  };
  const daysIn = (w) => {
    const n = kit.daysBetween(w.first, w.last) + 1;
    return n === 1 ? '1 day' : `${n} days`;
  };
  // The earlier days that changes are against, in as few words as say it.
  budget.versus = (range, { first, last }) => {
    if (range === 'week') {
      const days = kit.daysBetween(first, last) + 1;
      if (days >= 7) return 'vs last week';
      const to = day(last, { weekday: 'long' });
      return days === 1 ? `vs last ${to}` : `vs last week by ${to}`;
    }
    const short = (date) => day(date, { day: 'numeric', month: 'short' });
    if (first === last) return `vs ${short(first)}`;
    return `vs ${first.slice(0, 7) === last.slice(0, 7) ? Number(first.slice(8)) : short(first)}–${short(last)}`;
  };
  Object.assign(budget, { isPart, dayNumbers, daysIn });
  // Not a button until the page says there is something to open. A button's content is presentational, so
  // its name carries the content too.
  const pressable = (el, press) => {
    el.addEventListener('click', press);
    el.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      press();
    });
  };

  // ---- figures. An exact amount is written as the week writes it. One that is not exact is shown in whole
  // units, after a grey ~, unless that leaves 0, which is not about anything, or is below nothing.

  const whole = (amount, currency) =>
    currency.code
      ? cash(amount, currency, true)
      : Math.round(amount / 10 ** currency.decimals).toLocaleString('en-IE').replace('-', '−');
  const about = (amount, currency) => Math.round(amount / 10 ** currency.decimals) > 0 ? '~' : '';
  budget.about = about;
  const text = (a, currency) =>
    a.exact ? kit.wholeCash(a.amount, currency) : about(a.amount, currency) + whole(a.amount, currency);
  const figure = (a, currency) => {
    if (a.exact) return [kit.wholeCash(a.amount, currency)];
    const sign = about(a.amount, currency);
    return [sign && h('span.ip-about', sign), whole(a.amount, currency)].filter(Boolean);
  };
  const cents = (amount, exact) => ({ amount, exact });

  // The card's figure: dollars big and cents small, as the week's balance is.
  function bigFigure(a, currency) {
    if (!a.exact || !currency.decimals || !currency.code) return figure(a, currency);
    const full = cash(a.amount, currency);
    const cut = full.length - currency.decimals - 1;
    return [full.slice(0, cut), h('small', full.slice(cut))];
  }

  const ringShape = kit.drawing(
    '<svg class="ip-ring" viewBox="0 0 32 32" role="img"><circle cx="16" cy="16" r="12"></circle><path d="m10.5 16.5 3.8 3.8 7.4-8"></path></svg>',
  );
  const ringWords = {
    under: 'Under budget, spent',
    over: 'Over budget, spent',
    current: 'So far, spent',
    done: 'Spent',
    future: 'Not yet',
    hidden: 'Not shown',
  };

  // Which day or week a ring or a bar stands for.
  const whichOf = (b, unit) => {
    if (unit !== 'week') return day(b.first, { weekday: 'long' });
    const short = (date) => day(date, { day: 'numeric', month: 'short' });
    return b.first === b.last ? short(b.first) : `${short(b.first)} to ${short(b.last)}`;
  };
  const stateOf = (b, currency) => ringWords[b.state] + (b.spent && b.state !== 'future' ? ' ' + text(b.spent, currency) : '');

  // The purchases that name no merchant are one place, and come with no name.
  budget.placeName = (name) => name || 'Other';

  // Runs a redraw of parts and, if it threw away the element that had the focus, gives the focus to the one
  // with the same data-go, or else to what fallback gives.
  budget.keepFocus = (parts, fallback, redraw) => {
    const held = parts.some((part) => part.contains(document.activeElement)) && document.activeElement;
    redraw();
    if (!held || (held.isConnected && held.offsetParent)) return;
    const { go } = held.dataset;
    const next = go && parts.map((part) => part.querySelector(`[data-go="${go}"]`)).find((el) => el?.offsetParent && !el.disabled);
    (next || fallback()).focus({ preventScroll: true });
  };

  // Gives the blue card's content, the two sections under it, and load(range) to fill them.
  budget.insights = () => {
    const title = h('h2');
    const sub = h('.ip-sub');
    const big = h('.ip-big');
    const rings = h('.ip-rings');
    const lines = h('dl.ip-lines');
    const figures = h('.ip-figures', title, sub, big, rings, lines);
    const failed = h('.ip-failed', { hidden: true });
    failed.setAttribute('role', 'alert');
    const card = h('.ip-card', { tabindex: '-1' }, figures, failed);

    const eachName = h('h3');
    const eachNote = h('span');
    const budgetLine = h('i.ip-budget', { hidden: true });
    const columns = h('.ip-cols');
    const labels = h('.ip-labels');
    // Said where a person's own currency gives way to the bank's, as on the main page.
    const norate = h('p.norate', { hidden: true });
    const barsSection = h(
      'section.ip-each',
      norate,
      h('.ip-hd', eachName, eachNote),
      h('.ip-bars', budgetLine, columns),
      labels,
    );

    const total = h('span');
    const catList = h('.ip-list.ip-cats');
    const versus = h('small.ip-vs');
    const placeList = h('.ip-list');
    // The range of the figures on show, which is what their rows open.
    let shown = null;
    const all = (kind, words) =>
      h('button.ip-all', { 'data-go': `trends-${kind}/`, onclick: (e) => shown && budget.busy(e.currentTarget, sheet(kind, shown)) }, words);
    const allCats = all('categories', 'All categories');
    const allPlaces = all('places', 'All places');
    const where = h(
      'section.ip-where',
      h('.ip-hd', h('h3', 'Where it went'), total),
      h(
        '.ip-two',
        h('div', h('.ip-sort', 'Categories', versus), catList, allCats),
        h('div', h('.ip-sort', 'Places'), placeList, allPlaces),
      ),
    );

    function fit() {
      vars(big, { '--fs': '' });
      const room = card.clientWidth;
      const size = parseFloat(getComputedStyle(big).fontSize);
      if (room > 0 && big.offsetWidth > room) vars(big, { '--fs': Math.floor(((size * room) / big.offsetWidth) * 10) / 10 + 'px' });
    }
    // The figure is measured again when the card changes size and when its own size changes, as it does when
    // the font arrives.
    const sizes = new ResizeObserver(fit);
    sizes.observe(card);
    sizes.observe(big);

    let recap = null;
    for (const el of [rings, lines]) pressable(el, () => el.classList.contains('open') && sheet('recap', recap));
    // The rings say what the bars below say too; the lines are said nowhere else, and a button's content is not read.
    const name = (el) =>
      el === rings
        ? 'Weekly recap'
        : ['Recap', ...[...lines.children].map((r) => [...r.children].map((c) => c.textContent).join(' '))].join('. ');
    const arm = () => {
      // The recap is of a week, so the month's rings and lines lead nowhere.
      const leads = !!recap && shown === 'week';
      for (const el of [rings, lines]) {
        el.classList.toggle('open', leads);
        if (leads) {
          el.setAttribute('role', 'button');
          el.tabIndex = 0;
          el.setAttribute('aria-label', name(el));
        } else {
          el.removeAttribute('role');
          el.removeAttribute('tabindex');
          el.removeAttribute('aria-label');
        }
      }
    };

    // The large figure is what was spent, since the page is about that. How it stands against the budget is a line
    // under it: where the range is the budget's own week, Home's figure in Home's words, and otherwise the budget
    // itself, as its days cut across other budgets and are not what may still be spent.
    let drawn = null;
    function drawCard(d, page = budget.view.page) {
      drawn = d;
      const { hero, currency } = d;
      const month = d.range === 'month' && day(d.period.first, { month: 'long' });
      const { period } = page;
      norate.hidden = !d.rate?.why;
      if (d.rate?.why) norate.textContent = `No ${d.rate.to.code} rate for this ${month ? 'month' : 'week'}`;
      const own = !month && period?.every === 'week' && period.budget !== null && !period.now.expected && !hero.hidden;
      // Someone who sees back to a day only is told which, and the sheets the card opens say it too.
      budget.seenFrom = hero.since || '';
      const since = hero.since && day(hero.since, { day: 'numeric', month: 'short' });
      title.textContent = since ? `Spent since ${since}` : month ? `Spent in ${month}` : 'Spent this week';
      sub.textContent = '';
      big.replaceChildren(...(own ? bigFigure(cents(period.spent, true), page.currency) : bigFigure(hero.spent, currency)));
      big.setAttribute('role', 'img');
      big.setAttribute('aria-label', big.textContent);
      fit();

      const row = (name, value) => h('div', h('dt', name), h('dd', value));
      const of = (a) => (a ? h('span.ip-of', [' of ', figure(a, currency)]) : null);
      const rows = [];
      if (own) {
        const s = budget.spending(period);
        const whole = h('span.ip-of', ` of ${kit.wholeCash(period.budget, page.currency)}`);
        rows.push(
          s.over > 0
            ? row(['Over budget', s.paidFromExtra && h('small', 'Paid from Extra')], [budget.cash(s.over, false, 0), whole])
            : row('Left of the budget', [budget.cash(s.left, false, 0), whole]),
        );
      } else if (hero.over) rows.push(row('Over budget', [figure(hero.over, currency), of(hero.budget)]));
      else if (hero.budget && !hero.hidden) rows.push(row(month ? `Budget for ${month}` : 'Budget this week', figure(hero.budget, currency)));
      // Fewer than seven days seen make no week to average.
      if (!(month && hero.since && kit.daysBetween(hero.since, d.today) < 6))
        rows.push(row(month ? 'Average week' : 'Average day', hero.average ? [figure(hero.average, currency), of(d.line)] : '–'));
      if (!month && d.streak) rows.push(row('In a row under budget', `${d.streak.weeks}${d.streak.edge ? '+' : ''} week${d.streak.weeks === 1 ? '' : 's'}`));
      lines.replaceChildren(...rows);
      // Longer figures, as in yen or past a thousand, still leave the label its line on a phone.
      lines.classList.toggle('tight', rows.some((r) => r.lastChild.textContent.length > 16));
      // The lines keep their room while the next figures are on their way, so that nothing below them moves.
      vars(lines, { '--keep': '0px' });
      if (lines.offsetHeight || !rows.length) vars(lines, { '--keep': lines.offsetHeight + 'px' });
      else vars(lines, { '--keep': '' });
      if (recap) arm();
      // The main page waits with its figures while anything is open over it, such as the purchase just changed.
      if (own && page === budget.view.page) {
        api('GET', '/api/period?ago=0').then((fresh) => {
          if (drawn === d && fresh.period) drawCard(d, fresh);
        }, () => {});
      }
    }

    function drawRings(d) {
      rings.replaceChildren(
        ...d.buckets.map((b) => {
          const svg = ringShape();
          svg.classList.add('ip-' + b.state);
          svg.setAttribute('aria-label', `${whichOf(b, d.unit)}: ${stateOf(b, d.currency)}`);
          return svg;
        }),
      );
      vars(rings, { '--n': d.buckets.length });
      // With no budget there is nothing to have kept to.
      rings.hidden = !d.buckets.some((b) => b.budget);
      recap = d.recap ? d : null;
      arm();
    }

    function drop() {
      [...rings.children].forEach((ring, i) =>
        move(
          ring,
          [
            { opacity: 0, transform: 'translateY(-56px)', easing: 'cubic-bezier(.5,0,.9,.5)' },
            { opacity: 1, transform: 'translateY(0)', offset: 0.55, easing: 'cubic-bezier(.2,.6,.4,1)' },
            { opacity: 1, transform: 'translateY(-5px)', offset: 0.78, easing: 'cubic-bezier(.6,0,.8,.4)' },
            { opacity: 1, transform: 'translateY(0)' },
          ],
          { duration: 600, delay: i * 60, easing: 'linear' },
        ),
      );
    }

    // Each bar is measured against its own budget, and all the budgets stand at one line.
    function heights(b, scale) {
      if (b.state === 'hidden' || (b.state === 'future' && !b.spent)) return [4, 0];
      const spent = b.spent?.amount ?? 0;
      const own = b.budget?.amount;
      const full = own > 0 ? own : scale;
      if (b.over) return [LINE, Math.min(ABOVE, Math.max(4, Math.round((b.over.amount / full) * LINE)))];
      // A bar that rounds up to the line still stops short of it while something is left.
      const most = spent < own ? LINE - 3 : LINE;
      return [Math.max(4, Math.min(most, Math.round((spent / full) * LINE))), 0];
    }

    // Past twice its budget, how many times over a bar is, rounded as a limit's tag is.
    function timesOver(b, scale) {
      const full = b.budget?.amount > 0 ? b.budget.amount : scale;
      const n = (b.spent?.amount ?? 0) / full;
      if (!b.over || !(n > 2)) return 0;
      const round = Math.round(n * 10) / 10;
      return round >= 10 ? Math.round(round) : round;
    }

    function drawBars(d, rise) {
      const { currency, buckets } = d;
      eachName.textContent = d.unit === 'week' ? 'Each week' : 'Each day';
      eachNote.replaceChildren(...(d.line ? [...figure(d.line, currency), ` a ${d.unit}`] : []));
      // What a bar with no budget of its own is measured against.
      const scale = d.line?.amount || Math.max(1, ...buckets.map((b) => b.spent?.amount ?? 0));
      budgetLine.hidden = !buckets.some((b) => b.budget);
      vars(columns, { '--n': buckets.length });
      vars(labels, { '--n': buckets.length });
      columns.replaceChildren(
        ...buckets.map((b, i) => {
          const [base, over] = heights(b, scale);
          // A day to come has an amount only when spending is already dated in it.
          const dated = b.state === 'future' && !!b.spent;
          const opens = d.range === 'week' && b.state !== 'hidden' && (b.state !== 'future' || dated);
          const bar = h(opens ? 'button.ip-bar' : '.ip-bar', h('i.top'), h('i.base'));
          bar.classList.add('ip-' + (dated ? 'done' : b.state));
          const part = d.unit === 'week' && isPart(b);
          if (part) bar.classList.add('ip-part');
          if (over) bar.classList.add('capped');
          const times = timesOver(b, scale);
          if (times) {
            bar.classList.add('ip-far');
            // Ahead of the parts of the bar, so that a piggy on the bar stands on the figure and leaves it in sight.
            bar.prepend(h('i.ip-times', `${times}×`));
          }
          const overWords = times ? `, over budget, ${times} times the budget` : b.over ? ', over budget' : '';
          if (opens) {
            bar.classList.add('open');
            bar.type = 'button';
            bar.dataset.go = `trends-day/${b.first}`;
            bar.addEventListener('click', () => budget.busy(bar, sheet('purchases', { day: b.first })));
            const spent = text(b.spent ?? cents(0, true), currency);
            bar.setAttribute('aria-label', `${whichOf(b, d.unit)}, ${spent}${overWords}`);
          } else {
            const said = dated ? text(b.spent, currency) : stateOf(b, currency);
            bar.setAttribute('role', 'img');
            bar.setAttribute('aria-label', `${whichOf(b, d.unit)}${part ? `, ${daysIn(b)}` : ''}: ${said}${dated || times ? overWords : ''}`);
          }
          vars(bar, { '--b': base + 'px', '--o': over + 'px' });
          if (rise && !calm()) move(bar, [{ transform: 'scaleY(0)' }, { transform: 'none' }], { duration: 800, delay: i * 50 });
          return bar;
        }),
      );
      labels.replaceChildren(
        ...buckets.map((b) =>
          h('span', d.range === 'week' ? day(b.first, { weekday: 'narrow' }) : isPart(b) ? dayNumbers(b) : String(Number(b.first.slice(8)))),
        ),
      );
    }

    function drawWhere(d) {
      const { currency, range } = d;
      total.replaceChildren(...figure(cents(d.total, d.exact), currency));
      for (const list of [catList, placeList]) vars(list, { '--keep': '' });
      const quiet = () => h('.ip-empty', 'Nothing spent');
      const amount = (value) => h('span.ip-amt', figure(cents(value, d.exact), currency));
      const row = (go, arg, tile, name, ...sum) =>
        h(
          'button.ip-row',
          { type: 'button', 'data-go': go, onclick: (e) => budget.busy(e.currentTarget, sheet('purchases', { range, ...arg })) },
          tile,
          h('span.ip-what', h('span.ip-name', name), h('span.ip-sum', sum)),
        );
      const compares = d.categories.some((c) => c.change != null || c.new);
      versus.textContent = d.compared && compares ? budget.versus(range, d.compared) : '';
      catList.replaceChildren(
        ...(d.categories.length
          ? d.categories.map((c) => {
              const hot = c.change != null && c.change >= 10;
              const change = c.new
                ? h('b', 'new')
                : c.change == null
                  ? null
                  : h(hot ? 'b.hot' : 'b', `${c.change > 0 ? '↑' : c.change < 0 ? '↓' : ''}${Math.abs(c.change)}%`);
              return row(`trends-category/${c.id}`, { category: c.id }, h('span.ip-tile', catIcon(c.icon)), c.name, amount(c.amount), ' ', change);
            })
          : [quiet()]),
      );
      placeList.replaceChildren(
        ...(d.places.length
          ? d.places.map((p) =>
              // A key is free text, and data-go is read back inside a quoted selector.
              row(`trends-place/${encodeURIComponent(p.key)}`, { place: p.key }, h('span.ip-tile.initial', p.initial), budget.placeName(p.name), amount(p.amount), p.amount < 0 ? ' refunded' : ` ${p.visits}×`),
            )
          : [quiet()]),
      );
    }

    function draw(d) {
      // Only a range that was not on show comes in moving; new figures for the same one just change.
      const fresh = d.range !== shown;
      const first = !shown;
      shown = d.range;
      failed.hidden = true;
      failed.replaceChildren();
      figures.hidden = barsSection.hidden = where.hidden = false;
      drawCard(d);
      drawRings(d);
      // With no budget the card's figure is all that was spent, which its first line and empty rings only repeat.
      const bare = !d.line && !d.hero.budget;
      rings.hidden = bare;
      const repeat = [...lines.children].find((row) => row.firstElementChild?.textContent === 'Spent so far');
      if (repeat) repeat.hidden = bare;
      if (first) drop();
      drawBars(d, fresh);
      drawWhere(d);
      budget.piggy?.moved();
    }

    function fail(failure, range) {
      shown = null;
      figures.hidden = barsSection.hidden = where.hidden = true;
      failed.hidden = false;
      failed.replaceChildren(
        h('h2', 'This didn’t load'),
        h('p', words(failure)),
        h('button.btn.white', { type: 'button', 'data-go': 'trends-reload/', onclick: () => load(range) }, h('span', 'Try again')),
      );
      barsSection.standIn = where.standIn = failed.lastElementChild;
    }

    // Takes every figure of another range off the page before this one's arrive.
    function waiting(range) {
      shown = null;
      drawn = null;
      failed.hidden = true;
      failed.replaceChildren();
      figures.hidden = barsSection.hidden = where.hidden = false;
      title.textContent = 'Loading…';
      sub.textContent = '';
      big.removeAttribute('role');
      big.removeAttribute('aria-label');
      big.textContent = '…';
      rings.replaceChildren();
      rings.hidden = false;
      lines.replaceChildren();
      recap = null;
      arm();
      eachName.textContent = range === 'week' ? 'Each day' : 'Each week';
      budgetLine.hidden = true;
      norate.hidden = true;
      for (const part of [eachNote, columns, labels, total, versus]) part.replaceChildren();
      // The lists keep the room they had, so that nothing below them moves.
      for (const list of [catList, placeList]) {
        vars(list, { '--keep': list.offsetHeight ? list.offsetHeight + 'px' : '' });
        list.replaceChildren();
      }
    }

    const redraw = (work) =>
      budget.keepFocus([card, barsSection, where], () => failed.querySelector('button') || card, work);

    // An answer to a range that has since been left is dropped.
    let asked = 0;
    async function load(range) {
      const mine = ++asked;
      // A reload of the range on show keeps its figures up.
      if (range !== shown) redraw(() => waiting(range));
      card.setAttribute('aria-busy', 'true');
      try {
        const answer = await api('GET', `/api/insights?range=${range}`);
        if (mine === asked) redraw(() => draw(answer));
      } catch (failure) {
        if (mine === asked) redraw(() => fail(failure, range));
      }
      if (mine === asked) card.removeAttribute('aria-busy');
    }

    return { card, sections: [barsSection, where], load };
  };
}
