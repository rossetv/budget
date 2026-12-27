'use strict';
// What the page of one holding of shares shows of its history: the chart, the growth and the list of what was
// bought and sold. assets.js owns the page; the server works out every figure.
{
  const { h, vars, icons } = kit;

  const RANGES = [
    ['1m', '1M', 1, 'in a month'],
    ['6m', '6M', 6, 'in six months'],
    ['1y', '1Y', 12, 'in a year'],
    ['3y', '3Y', 36, 'in three years'],
    ['all', 'All', null, ''],
  ];
  const LATEST = 5;
  // A percentage in hundredths, and money in a currency's smallest unit, always with their sign.
  const sign = (n) => (n < 0 ? '−' : '+');
  const pct = (n) => `${sign(n)}${(Math.abs(n) / 100).toFixed(1)}%`;
  const tone = (n) => (n < 0 ? 'sh-down' : 'sh-up');
  // In hundredths like the server's, and like it rounded once, to the tenth that is shown.
  const change = (from, to) => Math.sign(to - from) * Math.round((Math.abs(to - from) * 1e3) / from) * 10;
  const long = (date) => kit.day(date, { day: 'numeric', month: 'short', year: 'numeric' });

  // The same day so many months back, or that month's last day where it is shorter.
  function monthsBack(date, months) {
    const [year, month, day] = date.split('-').map(Number);
    const last = new Date(Date.UTC(year, month - months, 0)).getUTCDate();
    return new Date(Date.UTC(year, month - 1 - months, Math.min(day, last))).toISOString().slice(0, 10);
  }

  // Whether a line of points, in percent of a plot so large, passes through a rectangle of it, stroke and all.
  function crosses(line, width, height, [left, right, top, bottom]) {
    return line.some(([x1, y1], i) => {
      if (!i) return false;
      const [x0, y0] = line[i - 1];
      const [a, b] = [(x0 * width) / 100, (x1 * width) / 100];
      const [from, to] = [Math.max(a, left), Math.min(b, right)];
      if (from > to) return false;
      const at = (x) => ((y0 + (b > a ? (x - a) / (b - a) : 0) * (y1 - y0)) * height) / 100;
      const [one, other] = b > a ? [at(from), at(to)] : [(y0 * height) / 100, (y1 * height) / 100];
      return Math.min(one, other) <= bottom + 1 && Math.max(one, other) >= top - 1;
    });
  }

  budget.holding = (p) => {
    const { amountOf, priceOf, unitsOf } = budget.assetWords;
    const ui = { chart: 'price', range: '1y', growth: 'year', all: false };
    let data = null;
    const code = () => data.asset.currency;
    // Money is shown in the person's currency where the server gave it so; a price stays in the holding's.
    const money = () => data.theirs?.own ?? data.own;
    const inCurrency = () => data.theirs?.currency ?? { code: code(), decimals: kit.decimalsOf(code()) };
    const show = (cents) => (data.theirs ? kit.cash(cents, data.theirs.currency) : amountOf(cents, code()));
    // The word joiner keeps a line from breaking between the sign and the amount.
    const signed = (cents) => `${sign(cents)}\u2060${show(Math.abs(cents))}`;

    // ---- the chart

    const chartSwitch = h('div');
    const said = h('.sh-said', { 'aria-live': 'polite' });
    const coming = h('p.hint', 'Its price history comes by itself, usually within a few days. A few shares have none.');
    const plot = h('.sh-plot');
    const at = h('i.sh-at', { hidden: true });
    const box = h('.sh-chart', { tabindex: '0', role: 'application' }, plot, at);
    const axis = h('.sh-axis', { 'aria-hidden': 'true' });
    const key = h('.sh-key');
    const ranges = h(
      '.sh-range',
      { role: 'group', 'aria-label': 'How far back' },
      RANGES.map(([value, label]) =>
        h(
          'button',
          {
            type: 'button',
            'data-go': `holding-range/${value}`,
            onclick: () => {
              ui.range = value;
              drawChart();
            },
          },
          label,
        ),
      ),
    );
    const summary = h('p.sr');
    const jumps = h('p.tr-note');
    const graph = h('div', said, box, axis, key, ranges, summary);
    const chart = h('section', { hidden: true }, chartSwitch, coming, graph, jumps);

    // What is drawn: the points, where each one stands, and the one being read.
    let points = [];
    let picked = -1;
    let xOf = () => 0;
    let placeLow = () => {};
    // The plot has no size until the page is on the screen, and another one when the screen turns.
    new ResizeObserver(() => placeLow()).observe(plot);
    const worthShown = () => ui.chart === 'worth' && data.own?.line.length > 1;
    const valueOf = (value) => (worthShown() ? show(value) : priceOf(value, code()));
    // The line of worth leaves out the units with no date, which the card's figure counts: it says what it counts.
    const figure = (value) =>
      worthShown() && data.own.undated > 0
        ? h('.sh-fig', h('b', valueOf(value)), h('small', `${unitsOf(data.own.dated)} with a date`))
        : h('b', valueOf(value));


    function rest() {
      picked = -1;
      at.hidden = true;
      const [first, last] = [points[0], points.at(-1)];
      let against;
      if (worthShown()) {
        const over = last.value - last.paid;
        against = [h(`b.${tone(over)}`, signed(over)), over < 0 ? ' under what you paid' : ' over what you paid'];
      } else {
        const by = change(first.value, last.value);
        // A range that reaches back past the first close says where it starts instead.
        const range = RANGES.find(([value]) => value === ui.range);
        against = [h(`b.${tone(by)}`, pct(by)), ` ${first.whole ? range[3] : `since ${long(first.day)}`}`];
      }
      said.replaceChildren(figure(last.value), h('span', against));
      box.removeAttribute('data-day');
    }

    function read(i) {
      picked = Math.max(0, Math.min(points.length - 1, i));
      const point = points[picked];
      at.hidden = false;
      vars(at, { '--x': `${xOf(point.day)}%` });
      said.replaceChildren(
        figure(point.value),
        h('span', long(point.day), worthShown() && `, ${signed(point.value - point.paid)}`),
      );
      box.dataset.day = point.day;
    }

    function pointed(e) {
      const bounds = box.getBoundingClientRect();
      const x = ((e.clientX - bounds.left) / bounds.width) * 100;
      let near = 0;
      points.forEach((point, i) => {
        if (Math.abs(xOf(point.day) - x) < Math.abs(xOf(points[near].day) - x)) near = i;
      });
      read(near);
    }
    box.addEventListener('pointermove', pointed);
    box.addEventListener('pointerdown', pointed);
    box.addEventListener('pointerleave', rest);
    box.addEventListener('pointercancel', rest);
    box.addEventListener('blur', rest);
    box.addEventListener('keydown', (e) => {
      const from = picked < 0 ? points.length - 1 : picked;
      // With one of these an arrow is the browser's, such as back a page.
      if (e.altKey || e.metaKey || e.ctrlKey) return;
      const to = { ArrowLeft: from - 1, ArrowRight: from + 1, Home: 0, End: points.length - 1 }[e.key];
      if (to === undefined) return;
      e.preventDefault();
      read(to);
    });

    // The points of the range: it begins at the last known close on or before the day it reaches back to.
    function pointsOf(all) {
      const months = RANGES.find(([value]) => value === ui.range)[2];
      if (months === null) return all.map((point, i) => (i ? point : { ...point, whole: false }));
      const start = monthsBack(budget.view.page.today, months);
      const known = all.findLastIndex((point) => point.day <= start);
      const out = all.slice(Math.max(0, known));
      // A range with a single close in it still needs a line.
      if (out.length < 2) return all.slice(-2).map((point) => ({ ...point }));
      out[0] = { ...out[0], whole: known >= 0 };
      return out;
    }

    function drawSwitch() {
      const can = data.own?.line.length > 1;
      chartSwitch.hidden = !can;
      if (!can || chartSwitch.childElementCount) return;
      chartSwitch.append(
        budget.segments(
          `holding-chart-${p.id}`,
          [
            ['price', 'Price'],
            ['worth', 'Worth'],
          ],
          ui.chart,
          (value) => {
            ui.chart = value;
            drawChart();
          },
          'What the chart shows',
          true,
        ),
      );
    }

    function drawChart() {
      const has = data.history !== 'none';
      const drawn = has && data.closes.length > 1;
      chart.hidden = !has || (!drawn && data.history === 'ready');
      coming.hidden = data.history !== 'coming';
      graph.hidden = !drawn;
      jumps.hidden = !data.own?.jumps.length;
      if (!jumps.hidden) {
        const days = kit.both(data.own.jumps.map(long));
        jumps.textContent = `The price jumped by more than 40% on ${days}. If the fund split its units, growth across ${data.own.jumps.length > 1 ? 'those days' : 'that day'} may be wrong.`;
      }
      chartSwitch.hidden = true;
      if (!drawn) return;
      drawSwitch();
      for (const button of ranges.children) button.setAttribute('aria-pressed', String(button.dataset.go === `holding-range/${ui.range}`));

      const worth = worthShown();
      // Room for the label on both lines, so that the chart stays put between them.
      said.classList.toggle('labelled', data.own?.line.length > 1 && data.own.undated > 0);
      points = pointsOf(
        worth
          ? money().line.map(([day, value, paid]) => ({ day, value, paid }))
          : data.closes.map(([day, value]) => ({ day, value })),
      );
      const [first, last] = [points[0], points.at(-1)];
      const time = (date) => Date.parse(`${date}T00:00:00Z`);
      const [t0, t1] = [time(first.day), time(last.day)];
      xOf = (date) => Math.max(0, Math.min(100, ((time(date) - t0) / (t1 - t0 || 1)) * 100));

      // Only the owner has moves to mark: each at its day and the price it was made at.
      const marks = worth ? [] : (data.own?.moves || []).filter((move) => move.day >= first.day);
      const closeOn = (date) => (points.findLast((point) => point.day <= date) || first).value;
      const marked = marks.map((move) => ({ ...move, value: move.price || closeOn(move.day) }));
      const shown = points.flatMap((point) => (worth ? [point.value, point.paid] : [point.value]));
      const all = [...shown, ...marked.map((move) => move.value)];
      const [low, high] = [Math.min(...all), Math.max(...all)];
      const pad = (high - low) * 0.08 || high * 0.02 || 1;
      const yOf = (value) => 100 - ((value - low + pad) / (high - low + 2 * pad)) * 100;
      const path = (of) => points.map((point, i) => `${i ? 'L' : 'M'}${xOf(point.day).toFixed(2)} ${yOf(point[of]).toFixed(2)}`).join('');

      // Numbers only, written here.
      plot.innerHTML = `<svg aria-hidden="true" viewBox="0 0 100 100" preserveAspectRatio="none"><path class="area" d="${path('value')}L100 100L0 100Z"></path>${worth ? `<path class="paid" d="${path('paid')}"></path>` : ''}<path class="line" d="${path('value')}"></path></svg>`;
      for (const move of marked) {
        plot.append(vars(h(`i.sh-dot${move.kind === 'sell' ? '.sold' : ''}`), { '--x': `${xOf(move.day)}%`, '--y': `${yOf(move.value)}%` }));
      }
      const [top, bottom] = [Math.max(...shown), Math.min(...shown)];
      const label = (value) =>
        worth
          ? kit.wholeCash(value, inCurrency())
          : // The edge of a chart needs no more digits than money has; a price under one keeps its own.
            priceOf(value >= 1e6 ? Math.round(value / 1e4) * 1e4 : value, code());
      const lowest = vars(h('span.sh-y.low', label(bottom)), { '--y': `${yOf(bottom)}%` });
      plot.append(h('span.sh-y.high', label(top)), lowest);
      // The lowest figure stands at its height on the right, else on the left, wherever the line leaves room, else
      // under the plot.
      const lines = (worth ? ['value', 'paid'] : ['value']).map((of) => points.map((point) => [xOf(point.day), yOf(point[of])]));
      placeLow = () => {
        const [width, height] = [plot.clientWidth, plot.clientHeight];
        if (!width) return;
        const y = (yOf(bottom) / 100) * height;
        const free = (from) => !lines.some((line) => crosses(line, width, height, [from, from + lowest.offsetWidth, y - lowest.offsetHeight / 2, y + lowest.offsetHeight / 2]));
        const right = free(width - lowest.offsetWidth);
        const left = !right && free(0);
        lowest.classList.toggle('left', left);
        box.classList.toggle('under', !right && !left);
      };
      placeLow();

      const what = !worth ? 'The price of one' : data.own.undated > 0 ? 'What the units with a date were worth' : 'What it was worth';
      box.setAttribute('aria-label', `${what} over time. The left and right arrow keys move along the line.`);
      axis.replaceChildren(h('span', long(first.day)), h('span', long(last.day)));
      const kinds = worth
        ? [h('span', h('i.dash'), 'What you paid')]
        : [
            marked.some((move) => move.kind === 'buy') && h('span', h('i'), 'Bought'),
            marked.some((move) => move.kind === 'sell') && h('span', h('i.sold'), 'Sold'),
          ].filter(Boolean);
      key.hidden = !kinds.length;
      key.replaceChildren(...kinds);
      const count = (kind, one, many) => {
        const n = marked.filter((move) => move.kind === kind).length;
        return n ? ` ${n} ${n === 1 ? one : many} marked.` : '';
      };
      summary.textContent = `${what} from ${valueOf(first.value)} on ${long(first.day)} to ${valueOf(last.value)} on ${long(last.day)}. Highest ${label(top)}, lowest ${label(bottom)}.${count('buy', 'purchase', 'purchases')}${count('sell', 'sale', 'sales')}`;
      rest();
    }

    // ---- growth by year and by month

    const growthList = h('ul.tr-top');
    const growthHead = h('.sh-cols');
    let growthSwitch = null;
    const growthHolder = h('.sh-seg');
    const growth = h('section', { hidden: true }, h('.reg-head', h('h2', 'Growth')), growthHolder, growthHead, growthList);

    function periodName({ key: at, so_far: soFar }) {
      if (at === 'last-12') return 'Last 12 months';
      const name = at.length === 4 ? at : kit.day(`${at}-01`, { month: 'long', year: 'numeric' });
      return soFar ? `${name} so far` : name;
    }

    function drawGrowth() {
      growth.hidden = data.history === 'none' || !(data.years.length || data.months.length);
      if (growth.hidden) return;
      if (!growthSwitch) {
        growthSwitch = budget.segments(
          `holding-growth-${p.id}`,
          [
            ['year', 'By year'],
            ['month', 'By month'],
          ],
          ui.growth,
          (value) => {
            ui.growth = value;
            drawGrowth();
          },
          'Growth by',
          true,
        );
        growthHolder.append(growthSwitch);
      }
      // A fund whose prices began this year has months and no year yet.
      const both = data.years.length > 0 && data.months.length > 0;
      growthHolder.hidden = !both;
      const by = both ? ui.growth : data.years.length ? 'year' : 'month';
      const periods = (data.theirs ?? data)[by === 'year' ? 'years' : 'months'];
      growthList.replaceChildren(
        ...periods.map((period) =>
          h(
            'li',
            h('span', periodName(period)),
            period.money != null && h('em', signed(period.money)),
            period.change != null && h(`b.${tone(period.change)}`, pct(period.change)),
          ),
        ),
      );
      const yours = periods.some((period) => period.money != null);
      growthHead.replaceChildren(...[yours && h('span', 'Yours'), h('b', 'Price')].filter(Boolean));
    }

    // ---- what was bought and sold

    const moves = h('section', { hidden: true });
    const open = (what, ...args) => budget.moves?.[what](...args);

    // Of a sale that the purchases entered so far may not cover whole, the figure is about.
    const about = (partial) => (partial ? '~' : '');

    function moveRow(move) {
      const bought = move.kind === 'buy';
      let end;
      if (!bought) {
        end =
          move.made == null || !move.made_on
            ? [h('small', data.asset.problem === 'too-large' ? 'No figure' : 'Made: not known')]
            : [
                h(`b.${tone(move.made)}`, about(data.own.provisional || move.made_on < move.units) + signed(move.made)),
                h('small', move.made_on < move.units ? `made on ${unitsOf(move.made_on)}` : 'made'),
              ];
      } else if (!move.left) end = [h('small', 'All sold since')];
      else if (move.grown == null) end = [h('small', data.asset.price === null ? 'No price yet' : 'No figure')];
      // What cost nothing has money and no percentage.
      else end = [move.growth != null && h(`b.${tone(move.growth)}`, pct(move.growth)), h('small', signed(move.grown))];
      // The growth of a purchase part sold is that of the units still held.
      const held = bought && move.left > 0 && move.left < move.units;
      const units = held ? `${(move.left / 1e8).toLocaleString('en-IE', { maximumFractionDigits: 8 })} of ${unitsOf(move.units)}` : unitsOf(move.units);
      return h(
        'button.reg',
        { type: 'button', 'data-go': `holding-move/${move.id}`, onclick: () => open('open', data.own.moves.find((one) => one.id === move.id), data) },
        h(
          'span.reg-text',
          h('span.reg-name', `${bought ? 'Bought' : 'Sold'} ${long(move.day)}`),
          h('small', `${units} at ${priceOf(move.price, code())}`),
        ),
        h('span.reg-end', end),
      );
    }

    // What a year's purchases cost, fees and all.
    function yearRow(year, all) {
      const bought = all.filter((move) => move.kind === 'buy' && move.day.startsWith(year));
      const cost = data.theirs ? data.theirs.bought[year] || 0 : bought.reduce((sum, move) => sum + budget.moves.inAll(move, code()), 0);
      return h('.sh-year', h('h3', year), h('span', `${bought.length} ${bought.length === 1 ? 'purchase' : 'purchases'}, ${show(cost)}`));
    }

    // What was typed, or the offer to type it: a note under the list, as it is neither a purchase nor a sale.
    function countNote({ count }) {
      const said = !count
        ? ['No count typed', 'Say how many you had on a day']
        : [
            `${unitsOf(count.units)} on ${long(count.day)}`,
            count.covered ? 'Your purchases cover this count. You can drop it' : 'The count you typed, of all you had',
          ];
      return h(
        'button.sh-count',
        { type: 'button', 'data-go': 'holding-count/', onclick: () => open('count', data) },
        h('span', h('span', said[0]), h('small', said[1])),
        h('span.flag', !count ? 'Set a count' : count.covered ? 'Drop it' : 'Correct it'),
      );
    }

    function drawMoves() {
      const own = money();
      moves.hidden = !own;
      if (!own) return;
      const sold = own.moves.some((move) => move.kind === 'sell');
      // A sale not wholly covered by purchases leaves the total short of what it will come to.
      const partial = own.provisional || own.moves.some((move) => move.kind === 'sell' && move.made_on < move.units);
      const shown = ui.all ? own.moves : own.moves.slice(0, LATEST);
      const rows = [];
      let year = '';
      for (const move of shown) {
        if (ui.all && move.day.slice(0, 4) !== year) {
          year = move.day.slice(0, 4);
          rows.push(yearRow(year, own.moves));
        }
        rows.push(moveRow(move));
      }
      const button = (go, label, onclick) => h('button.btn', { type: 'button', 'data-go': go, onclick }, h('span', label));
      const link = (go, label, onclick) => h('button.quiet.acc-link', { type: 'button', 'data-go': go, onclick }, label);
      budget.keepFocus(
        [moves],
        () => moves.querySelector('button'),
        () =>
          moves.replaceChildren(
            ...[
              h(
                '.reg-head',
                h('h2', 'Bought and sold'),
                sold && own.made != null && h('span', `${about(partial)}${signed(own.made)} made on sales`),
              ),
              h('.sh-two', button('holding-buy/', 'I bought', () => open('add', 'buy', data)), button('holding-sell/', 'I sold', () => open('add', 'sell', data))),
              h(
                '.sh-list',
                !own.dated && !own.undated && h('p.hint', 'You hold none of it now. What you bought and sold stays here.'),
                own.undated > 0 &&
                  h(
                    'button.reg',
                    { type: 'button', 'data-go': 'holding-undated/', onclick: () => open('date', data) },
                    h(
                      'span.reg-text',
                      h('span.reg-name', `${unitsOf(own.undated)} with no date`),
                      h('small', 'Not in the growth until you say when'),
                    ),
                    h('span.reg-end', h('span.flag', 'Add the date')),
                  ),
                rows,
              ),
              own.moves.length > LATEST &&
                link('holding-all/', ui.all ? 'Show the latest only' : `Show all ${own.moves.length}`, () => {
                  ui.all = !ui.all;
                  drawMoves();
                }),
              link('holding-several/', 'Add several at once', () => open('several', data)),
              countNote(own),
            ].filter(Boolean),
          ),
      );
    }

    // ---- the card's foot: what was paid for the dated units, how they grew, and what the rest is worth

    const foot = h('.deck-foot', { hidden: true });
    function drawFoot() {
      const { asset } = data;
      const own = money();
      foot.hidden = !own?.moves.length || (!own.undated && (!own.dated || own.paid == null));
      if (foot.hidden) return foot.replaceChildren();
      const paid = own.dated > 0 && own.paid != null;
      const line = (cls, label, figure, typed) => h('div', h(`i${cls}`), h('span', label), h('b', figure, typed && h('small', typed)));
      foot.replaceChildren(
        h(
          '.acc-legend',
          paid && line('', 'You paid', show(own.paid), data.theirs && amountOf(data.own.paid, code())),
          paid && own.grown != null && line('.left', 'Grown since', `${signed(own.grown)}${own.growth == null ? '' : `, ${pct(own.growth)}`}`),
          own.undated > 0 &&
            line('.sh-nodate', `${unitsOf(own.undated)} with no date`, own.undated_worth != null ? show(own.undated_worth) : asset.price === null ? 'No price yet' : 'No figure'),
        ),
      );
    }

    const failed = h('div', { hidden: true });
    const el = h('.sh-page', failed, chart, growth, moves);
    return {
      el,
      foot,
      own: () => data?.own,
      draw(answer) {
        data = answer;
        failed.hidden = true;
        drawFoot();
        drawChart();
        drawGrowth();
        drawMoves();
      },
      // A page already drawn stays as it is.
      failed(failure, again) {
        if (data) return;
        failed.hidden = false;
        failed.replaceChildren(kit.didNotLoad(failure, again));
      },
    };
  };
}
