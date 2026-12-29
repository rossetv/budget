'use strict';
// Trends: the week or the month against the budget and where the money went (insights.js), then counted
// spending over time, for everything or one category, and how a period compares.
{
  const { h, vars, api, words, cash } = kit;

  budget.register('trends', (p) => {
    let by = 'week';
    let category = 0;
    let picked = -1;
    let data = null;
    let asked = 0;
    let running = null; // the label of the bar still running, and what to call it
    const names = new Map();

    const top = budget.insights();
    const compare = h('.tr-compare');
    const chart = h('.tr-chart', { tabindex: '-1' });
    const chips = h('.chips', { role: 'group', 'aria-label': 'Category' });
    const segment = h(
      '.segment',
      { role: 'group', 'aria-label': 'Range' },
      [
        ['week', 'Week'],
        ['month', 'Month'],
      ].map(([value, label]) =>
        h('button', { type: 'button', 'aria-pressed': String(value === by), onclick: () => change({ by: value }) }, label),
      ),
    );
    const heading = h('h3', 'Over time');
    // Under Week a bar of the chart is a budget period, which a budget of another rhythm makes no week of.
    function nameChart() {
      const every = budget.view.page.period?.every;
      const rhythm = by === 'week' && { month: 'by budget month', day: 'by day' }[every];
      heading.textContent = rhythm ? `Over time · ${rhythm}` : 'Over time';
    }

    const days = (bar) => kit.daysBetween(bar.first, bar.last) + 1;
    const unit = () => {
      if (data.by === 'month') return 'month';
      const every = (least, most) => data.bars.every((bar) => days(bar) >= least && days(bar) <= most);
      return every(7, 7) ? 'week' : every(28, 31) ? 'month' : 'period';
    };
    const calendarMonth = (bar) => bar.first.endsWith('-01') && bar.first.slice(0, 7) === bar.last.slice(0, 7) && kit.addDays(bar.last, 1).endsWith('-01');
    // With its own sign; a difference, whose sign or word is said beside it, is handed in without one.
    const money = (cents) => cash(cents, data.currency, true);
    const apart = (cents) => money(Math.abs(cents));

    // At most five characters where the currency's sign allows it: "€1.2k", "−€12k". It gives up the decimal and
    // then the sign before it gives up a figure.
    function shortMoney(cents) {
      const whole = Math.round(Math.abs(cents) / 10 ** data.currency.decimals);
      const units = ['', 'k', 'm', 'b'];
      let at = 0;
      let figure = whole;
      while (figure >= 999.5 && at < units.length - 1) {
        figure /= 1000;
        at++;
      }
      const sign = cents < 0 && whole ? '−' : '';
      const symbol = cash(0, data.currency, true).replace('0', '');
      const tenths = at && figure < 9.95 ? Math.round(figure * 10) / 10 : Math.round(figure);
      const text = (mark, n) => `${sign}${mark}${n}${units[at]}`;
      return [text(symbol, tenths), text(symbol, Math.round(figure)), text('', tenths)].find((one) => one.length <= 5) ?? text('', Math.round(figure));
    }
    // As the server writes a bar's label, which en-GB does not for September.
    const date = (iso) => `${Number(iso.slice(8))} ${new Date(`${iso}T00:00:00Z`).toLocaleDateString('en-US', { month: 'short', timeZone: 'UTC' })}`;
    const when = (bar) => {
      if (data.by === 'month') return bar.label;
      if (days(bar) === 7) return `Week of ${bar.label}`;
      if (calendarMonth(bar)) return bar.label.split(' ')[1];
      return bar.first === bar.last ? bar.label : `${bar.label} to ${date(bar.last)}`;
    };
    const what = () => (data.category ? names.get(data.category) || 'This category' : 'All spending');
    // With one category the line is the same average over every bar, so it runs across the chart; the budget
    // differs from bar to bar, so each bar carries its own tick.
    const average = () => (data.line === 'average' ? (data.bars.find((bar) => bar.line != null)?.line ?? null) : null);

    function change(next) {
      if (next.by && next.by !== by) {
        by = next.by;
        picked = -1;
        top.load(by);
      }
      if ('category' in next) category = next.category;
      [...segment.children].forEach((button, i) => button.setAttribute('aria-pressed', String((i === 1) === (by === 'month'))));
      nameChart();
      load();
    }

    function waiting() {
      data = null;
      chart.removeAttribute('role');
      chart.removeAttribute('aria-label');
      chart.classList.remove('short', 'refunds');
      chart.replaceChildren(h('.tr-plot.waiting', h('p', 'Loading…')));
      running = null;
      compare.removeAttribute('aria-live');
      compare.replaceChildren();
    }

    async function load() {
      const mine = ++asked;
      // Bars of the other range, or a failure being tried again, do not stay up.
      if (data?.by !== by) redraw(waiting);
      chart.setAttribute('aria-busy', 'true');
      try {
        const answer = await api('GET', `/api/trends?by=${by}${category ? `&category=${category}` : ''}`);
        if (mine !== asked) return;
        data = answer;
        // No whole week or month to show, as for someone who sees back to a day only: the part is left out.
        over.hidden = !data.bars.length;
        // The answer names only categories with spending, and the chosen one may have none.
        for (const one of [...(budget.view.page.categories || []), ...data.categories]) names.set(one.id, one.name);
        const last = data.bars.length - 1;
        // The latest finished period, as the thing to compare, unless there is only the one.
        if (picked < 0 || picked > last) picked = Math.max(0, data.bars.length > 1 ? last - 1 : last);
        redraw(draw);
      } catch (failure) {
        if (mine !== asked) return;
        // The chosen category has been deleted.
        if (category && failure.code === 'not-found') return change({ category: 0 });
        data = null;
        over.hidden = false;
        compare.removeAttribute('aria-live');
        compare.replaceChildren();
        redraw(() =>
          chart.replaceChildren(
            h('.none', { role: 'alert' }, h('h3', 'This didn’t load'), words(failure), h('button.btn', { 'data-go': 'trends-retry/', onclick: load }, h('span', 'Try again'))),
          ),
        );
        chart.removeAttribute('aria-busy');
        running = null;
      }
    }

    const redraw = (work) => budget.keepFocus([chips, chart], () => chart.querySelector('.none button') || chart, work);

    function drawChips() {
      const wanted = [{ id: 0, name: 'All' }, ...data.categories];
      if (category && !wanted.some((one) => one.id === category)) wanted.push({ id: category, name: names.get(category) || 'Category' });
      chips.replaceChildren(
        ...wanted.map((one) =>
          h(
            'button.chip',
            { type: 'button', 'data-go': `trends-chip/${one.id}`, 'aria-pressed': String(one.id === category), onclick: () => change({ category: one.id }) },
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
      const above = Math.max(1, value ?? 0, ...data.bars.flatMap((bar) => [bar.total, bar.line ?? 0])) * 1.12;
      // A week that got back more than it spent hangs below the base line, in room taken from the same height.
      const deep = Math.max(0, ...data.bars.map((bar) => -bar.total));
      const top = above + deep;
      chart.classList.toggle('refunds', deep > 0);
      vars(chart, { '--deep': String(deep / top) });
      const budgets = data.line === 'budget';
      const shown = (bar, i) => {
        if (data.by === 'week' && calendarMonth(bar)) return when(bar);
        const [day, month] = bar.label.split(' ');
        const before = data.bars[i - 1]?.label.split(' ')[1];
        return data.by === 'week' && month && i > 0 && month === before ? day : bar.label;
      };
      running = null;
      const plot = h(
        '.tr-plot',
        data.bars.map((bar, i) => {
          const spoken = [`${when(bar)}: ${money(bar.total)}`, bar.soFar && 'so far', bar.over && (budgets ? 'over budget' : 'over average'), budgets && bar.line != null && `budget ${money(bar.line)}`];
          const label = h('span.tr-lab', { 'aria-hidden': 'true' }, shown(bar, i));
          if (bar.soFar) running = { label, name: { week: 'This week', month: 'This month' }[unit()] || 'So far' };
          return h(
            'button.tr-bar',
            { type: 'button', 'data-go': `trends-bar/${bar.first}`, 'aria-pressed': String(i === picked), 'aria-label': spoken.filter(Boolean).join(', '), onclick: () => pick(i) },
            h('span.tr-amt', { 'aria-hidden': 'true' }, money(bar.total)),
            vars(h('span', { class: `tr-fill${bar.soFar ? ' sofar' : ''}${bar.over ? ' above' : ''}${bar.total < 0 ? ' below' : ''}` }), {
              '--v': String(Math.abs(bar.total) / top),
            }),
            label,
            budgets && bar.line != null && tick(bar, top),
          );
        }),
      );
      const kids = [plot];
      if (deep > 0) kids.push(h('.tr-base', { 'aria-hidden': 'true' }));
      if (value != null) kids.push(vars(h('.tr-line'), { '--at': String(Math.max(0, value) / top) }));
      // The line's figure sits in the margin above the chart, where no bar, amount or mark reaches: the average,
      // or the newest budget's.
      const newest = data.bars.findLast((bar) => bar.line != null);
      const line = value != null ? `Average ${money(value)}` : budgets && newest ? `Budget ${money(newest.line)}` : '';
      const mark = data.bars.some((bar) => bar.over) && h('span.tr-mark', '▲ over');
      if (line) kids.push(h('span.tr-key', line, mark));
      chart.replaceChildren(...kids);
      chart.setAttribute('role', 'group');
      chart.setAttribute('aria-label', `Spending by ${unit()}`);
      chart.removeAttribute('aria-busy');
      fitAmounts();
      nameRunning();
    }

    // The amounts are whole where each stands clear of its neighbour, and all short where one would not.
    function fitAmounts() {
      const bars = [...chart.querySelectorAll('.tr-bar')];
      if (!bars[0]?.clientWidth) return;
      const write = (short) => {
        chart.classList.toggle('short', short);
        bars.forEach((button, i) => (button.querySelector('.tr-amt').textContent = (short ? shortMoney : money)(data.bars[i].total)));
      };
      write(false);
      const gap = parseFloat(getComputedStyle(bars[0].parentElement).columnGap) || 0;
      if (bars.some((button) => button.querySelector('.tr-amt').offsetWidth > button.clientWidth + gap - 2)) write(true);
    }

    // The bar still running is named as the page calls it, where its narrow column has the room.
    function nameRunning() {
      if (!running?.label.clientWidth) return;
      const { label, name } = running;
      label.textContent = name;
      if (label.scrollWidth > label.clientWidth) label.textContent = 'So far';
    }
    new ResizeObserver(() => {
      fitAmounts();
      nameRunning();
    }).observe(chart);

    function pick(i) {
      picked = i;
      [...chart.querySelectorAll('.tr-bar')].forEach((button, at) => button.setAttribute('aria-pressed', String(at === i)));
      // Read out after a tap only, not each time the figures arrive.
      compare.setAttribute('aria-live', 'polite');
      drawCompare();
    }

    // How the bar stands to the budget or the average: what it is measured against, and by how much.
    function versusRow(bar, found) {
      const row = (label, figure) => h('li', h('span', label), figure);
      const by = (tone, figure) => h('b', { class: tone }, figure);
      const same = h('em', 'about the same');
      const up = found.diff > 0;
      if (data.line !== 'budget') {
        return row(`vs average ${money(found.against)}`, found.same ? same : by(up ? 'up' : 'down', `${up ? '+' : '−'}${apart(found.diff)}`));
      }
      // A week still running with nothing left has a difference of nothing, and that is its "Left".
      if (bar.soFar && !up) {
        // A running month's budget of another rhythm is a sum of shares, and nobody has that much left.
        const shares = data.by === 'month' && budget.view.page.period?.every !== 'month';
        return shares ? null : row('Left', by('down', apart(found.diff)));
      }
      // The card above calls a week so far over by any amount, so this does too.
      const sliver = found.same && bar.soFar && up;
      if (found.same && !sliver) return row(`vs ${money(found.against)} budget`, same);
      const amount = sliver ? kit.wholeCash(found.diff, data.currency) : apart(found.diff);
      return row(up ? 'Over budget' : 'Under budget', by(up ? 'up' : 'down', amount));
    }

    // With one category the line under the chart leads to the purchases behind it.
    function head(bar, text) {
      if (!data.category) return h('b.tr-head', text);
      const month = calendarMonth(bar) && kit.day(bar.first, { month: 'long', ...kit.yearOf(bar.first, budget.view.page.today) });
      const arg = { category: data.category, first: bar.first, last: bar.last, name: month || when(bar) };
      const press = (e) => budget.busy(e.currentTarget, budget.insightsSheets.purchases(arg));
      return h('button.tr-head', { type: 'button', 'data-go': 'trends-line/', onclick: press }, h('span', text), kit.icons.arrow());
    }

    function drawCompare() {
      const bar = data.bars[picked];
      if (!bar) return compare.replaceChildren();
      const { compare: found } = bar;
      const sub = unit();
      const versus = found.against == null ? null : versusRow(bar, found);
      const largest = found.top || [];
      const name = [`${when(bar)}${bar.soFar ? ', so far' : ''}`, data.category && what(), cash(found.total, data.currency, true)];
      compare.replaceChildren(
        head(bar, name.filter(Boolean).join(' · ')),
        ...(versus ? [h('ul.tr-top.tr-vs', versus)] : []),
        ...(largest.length
          ? [
              h('b.tr-cap', `${bar.soFar ? 'So far, against' : 'Against'} the average ${sub}`),
              h(
                'ul.tr-top',
                largest.map((one) =>
                  h(
                    'li',
                    h('span', one.name),
                    one.same
                      ? h('em', 'about the same')
                      : h('b', { class: one.diff > 0 ? 'up' : 'down' }, `${one.diff > 0 ? '+' : '−'}${apart(one.diff)}`),
                  ),
                ),
              ),
            ]
          : []),
      );
    }

    function draw() {
      // Nothing to compare yet means the figures are only now arriving.
      const arriving = !compare.childElementCount;
      drawChips();
      drawChart();
      compare.removeAttribute('aria-live');
      drawCompare();
      if (!arriving) return;
      compare.hidden = true;
      kit.fold(compare, true);
    }

    // The two parts load apart, so that one that fails leaves the other working.
    const read = () => {
      nameChart();
      top.load(by);
      load();
    };
    // A purchase changed while the screen is open changes its figures.
    p.again = read;
    read();

    const over = h('section.tr-over', heading, chips, chart, compare);
    const el = budget.screen({ title: 'Trends', card: top.card, body: [...top.sections, over] });
    el.classList.add('trends');
    // The switch stands above the card, as it governs the card too.
    el.querySelector('.lead').after(segment);
    return el;
  });
}
