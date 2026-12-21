'use strict';
// Trends: counted spending by week or month, for everything or one category, and how a period compares.
{
  const { h, vars, api, words, cash } = kit;

  budget.register('trends', () => {
    let by = 'week';
    let category = 0;
    let picked = -1;
    let data = null;
    let asked = 0;
    const names = new Map();

    const card = h('.tr-card');
    const chart = h('.tr-chart');
    const note = h('p.tr-note');
    const chips = h('.chips', { role: 'group', 'aria-label': 'Category' });
    const segment = h(
      '.segment',
      { role: 'group', 'aria-label': 'Period' },
      [
        ['week', 'Weeks'],
        ['month', 'Months'],
      ].map(([value, label]) =>
        h('button', { type: 'button', 'aria-pressed': String(value === by), onclick: () => change({ by: value }) }, label),
      ),
    );

    const unit = () => (data.by === 'month' ? 'month' : 'week');
    const money = (cents) => cash(Math.abs(cents), data.currency, true);
    const when = (bar) => (data.by === 'month' ? bar.label : `Week of ${bar.label}`);
    const what = () => (data.category ? names.get(data.category) || 'This category' : 'All spending');
    // With one category the line is the same average over every bar, so it runs across the chart; the budget
    // differs from bar to bar, so each bar carries its own tick.
    const average = () => (data.line === 'average' ? (data.bars.find((bar) => bar.line != null)?.line ?? null) : null);

    function change(next) {
      if (next.by && next.by !== by) {
        by = next.by;
        picked = -1;
      }
      if ('category' in next) category = next.category;
      [...segment.children].forEach((button, i) => button.setAttribute('aria-pressed', String((i === 1) === (by === 'month'))));
      load();
    }

    async function load() {
      const mine = ++asked;
      chart.setAttribute('aria-busy', 'true');
      try {
        const answer = await api('GET', `/api/trends?by=${by}${category ? `&category=${category}` : ''}`);
        if (mine !== asked) return;
        data = answer;
        for (const one of data.categories) names.set(one.id, one.name);
        const last = data.bars.length - 1;
        // The latest finished period, as the thing to compare, unless there is only the one.
        if (picked < 0 || picked > last) picked = Math.max(0, data.bars.length > 1 ? last - 1 : last);
        draw();
      } catch (failure) {
        if (mine !== asked) return;
        data = null;
        card.replaceChildren(h('.deck-head', h('b', 'Trends')));
        chart.replaceChildren(
          h('.none', h('h3', 'This didn’t load'), words(failure), h('button.btn', { onclick: load }, h('span', 'Try again'))),
        );
        chart.removeAttribute('aria-busy');
        note.hidden = true;
      }
    }

    function drawChips() {
      const wanted = [{ id: 0, name: 'All' }, ...data.categories];
      if (category && !wanted.some((one) => one.id === category)) wanted.push({ id: category, name: names.get(category) || 'Category' });
      chips.replaceChildren(
        ...wanted.map((one) =>
          h(
            'button.chip',
            { type: 'button', 'aria-pressed': String(one.id === category), onclick: () => change({ category: one.id }) },
            h('span', one.name),
          ),
        ),
      );
    }

    // A bar's own budget as a short dashed tick across it.
    function tick(bar, top) {
      return vars(h('span.tr-tick', { 'aria-hidden': 'true' }), { '--at': String(Math.max(0, bar.line) / top) });
    }

    function drawChart() {
      const value = average();
      const top = Math.max(1, value ?? 0, ...data.bars.flatMap((bar) => [bar.total, bar.line ?? 0])) * 1.12;
      const budgets = data.line === 'budget';
      const amounts = data.bars.map((bar) => money(bar.total));
      // Eight wide amounts do not fit side by side on a narrow screen.
      chart.classList.toggle('crowded', data.bars.length > 6 && amounts.some((text) => text.length > 5));
      const shown = (bar, i) => {
        const [day, month] = bar.label.split(' ');
        const before = data.bars[i - 1]?.label.split(' ')[1];
        return data.by === 'week' && month && i > 0 && month === before ? day : bar.label;
      };
      const plot = h(
        '.tr-plot',
        data.bars.map((bar, i) => {
          const spoken = [`${when(bar)}: ${money(bar.total)}`, bar.soFar && 'so far', bar.over && (budgets ? 'over budget' : 'over average'), budgets && bar.line != null && `budget ${money(bar.line)}`];
          return h(
            'button.tr-bar',
            { type: 'button', 'aria-pressed': String(i === picked), 'aria-label': spoken.filter(Boolean).join(', '), onclick: () => pick(i) },
            h('span.tr-amt', { 'aria-hidden': 'true' }, amounts[i]),
            vars(h('span', { class: `tr-fill${bar.soFar ? ' sofar' : ''}${bar.over ? ' above' : ''}` }), { '--v': String(Math.max(0, bar.total) / top) }),
            h('span.tr-lab', { 'aria-hidden': 'true' }, shown(bar, i)),
            budgets && bar.line != null && tick(bar, top),
          );
        }),
      );
      const kids = [plot];
      if (value != null) {
        const mark = vars(h('.tr-line'), { '--at': String(value / top) });
        mark.append(h('span', `${data.line === 'budget' ? 'Budget' : 'Average'} ${money(value)}`));
        kids.push(mark);
      }
      // The figure of the newest budget sits at the chart's right edge, above its height, clear of any one bar.
      const newest = data.bars.findLast((bar) => bar.line != null);
      if (budgets && newest) {
        const mark = vars(h('.tr-line.bare'), { '--at': String(Math.max(0, newest.line) / top) });
        mark.append(h('span', `Budget ${money(newest.line)}`));
        kids.push(mark);
      }
      chart.replaceChildren(...kids);
      chart.setAttribute('role', 'group');
      chart.setAttribute('aria-label', `Spending by ${unit()}`);
      chart.removeAttribute('aria-busy');
      const over = data.bars.some((bar) => bar.over);
      note.hidden = false;
      note.textContent = `Counted spending only.${data.bars.some((bar) => bar.soFar) ? ' The striped bar is the period so far.' : ''}${over ? ` ▲ marks a period over the ${data.line}.` : ''} Tap a bar to compare it.`;
    }

    function pick(i) {
      picked = i;
      [...chart.querySelectorAll('.tr-bar')].forEach((button, at) => button.setAttribute('aria-pressed', String(at === i)));
      drawCard();
    }

    function drawCard() {
      const bar = data.bars[picked];
      if (!bar) {
        card.replaceChildren(h('.deck-head', h('b', 'Trends'), h('small', what())), h('.deck-fig', h('p', 'No spending to show yet.')));
        return;
      }
      const { compare } = bar;
      const sub = unit();
      let sentence;
      if (compare.against == null) sentence = bar.soFar ? 'So far. Nothing to compare it with yet.' : 'Nothing to compare it with yet.';
      else if (data.line === 'budget') {
        const budgetLine = money(compare.against);
        if (compare.same) sentence = `About the same as the ${budgetLine} budget.`;
        else if (bar.soFar && compare.diff < 0) sentence = `So far, with ${money(compare.diff)} of the ${budgetLine} budget left.`;
        else sentence = `${money(compare.diff)} ${compare.diff > 0 ? 'over' : 'under'} the ${budgetLine} budget.`;
      } else if (compare.same) sentence = `${bar.soFar ? 'So far. ' : ''}About the same as the average ${sub} (${money(compare.against)}).`;
      else sentence = `${bar.soFar ? 'So far. ' : ''}${money(compare.diff)} ${compare.diff > 0 ? 'more' : 'less'} than the average ${sub} (${money(compare.against)}).`;
      const top = compare.top || [];
      const foot =
        top.length > 0 &&
        h(
          '.deck-foot',
          h('b.tr-cap', `${bar.soFar ? 'So far, against' : 'Against'} the average ${sub}`),
          h(
            'ul.tr-top',
            top.map((one) =>
              h(
                'li',
                h('span', one.name),
                one.same
                  ? h('em', 'about the same')
                  : h('b', { class: one.diff > 0 ? 'up' : 'down' }, `${one.diff > 0 ? '+' : '−'}${money(one.diff)}`),
              ),
            ),
          ),
        );
      card.replaceChildren(
        h('.deck-head', h('b', `${when(bar)}${bar.soFar ? ', so far' : ''}`), h('small', what())),
        h('.deck-fig', h('span.fig', cash(compare.total, data.currency, true)), h('p', sentence)),
        ...(foot ? [foot] : []),
      );
    }

    function draw() {
      drawChips();
      drawChart();
      drawCard();
    }

    card.replaceChildren(h('.deck-head', h('b', 'Trends'), h('small', 'Spending, period by period')), h('.deck-fig', h('span.fig', '…')));
    chart.append(h('.tr-plot.waiting', { 'aria-hidden': 'true' }));
    load();

    const el = budget.screen({ title: 'Trends', card, body: [segment, chips, chart, note] });
    el.classList.add('trends');
    return el;
  });
}
