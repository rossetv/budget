'use strict';
// What the page of one holding of shares shows of its history: the chart, the growth and the list of what was
// bought and sold. assets.js owns the page; the server works out every figure.
{
  const { h } = kit;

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
  const short = (date) => kit.day(date, { day: 'numeric', month: 'short', ...kit.yearOf(date, budget.view.page.today) });
  const time = (date) => Date.parse(`${date}T00:00:00Z`);
  const median = (list) => list.sort((a, b) => a - b)[list.length >> 1] || 0;

  // The days whose close begins a new piece of the line: after a jump, or after longer without a close than how often
  // they come there explains, by the day, the week or the month.
  function breaksOf(closes, jumps) {
    const gaps = closes.slice(1).map(([day], i) => (time(day) - time(closes[i][0])) / 864e5);
    const broken = closes.slice(1).filter(([day], i) => {
      const often = Math.max(median(gaps.slice(Math.max(0, i - 3), i)), median(gaps.slice(i + 1, i + 4)));
      return jumps.includes(day) || gaps[i] > (often <= 4 ? 10 : often <= 10 ? 21 : 75);
    });
    return new Set(broken.map(([day]) => day));
  }

  // The same day so many months back, or that month's last day where it is shorter.
  function monthsBack(date, months) {
    const [year, month, day] = date.split('-').map(Number);
    const last = new Date(Date.UTC(year, month - months, 0)).getUTCDate();
    return new Date(Date.UTC(year, month - 1 - months, Math.min(day, last))).toISOString().slice(0, 10);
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

    // ---- the chart, on the blue

    // Room over the line for the piggy that walks on it, and beside it for the figures of the grid.
    const [HEAD, FOOT, GUTTER] = [54, 6, 54];
    // How many heights of the line are kept, for one range to bend into the next.
    const BENDS = 160;
    // How far to the side of a mark the piggy has to stand to leave it in sight.
    const BESIDE = 36;
    // What the piggy takes up over the place it stands on, its hat and tail too, and how much of the line its feet may
    // hide.
    const PIGGY = { left: 28, right: 35, tall: 60, feet: 8 };
    const chartSwitch = h('.sh-kind');
    const said = h('.sh-said', { 'aria-live': 'polite' });
    const coming = h('p.sh-coming', 'Its price history comes by itself, usually within a few days. A few shares have none.');
    const plot = h('.sh-plot');
    const box = h('.sh-chart', { tabindex: '0', role: 'application' }, plot);
    const axis = h('.sh-axis', { 'aria-hidden': 'true' });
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
              drawChart(true);
            },
          },
          label,
        ),
      ),
    );
    const summary = h('p.sr');
    const note = h('p.sh-coming.sh-jumped', { hidden: true });
    const tooFew = h('p.sh-coming', { hidden: true }, 'Not enough prices to draw yet');
    const graph = h('div', h('.sh-read', said, chartSwitch), box, axis, note, ranges, summary);
    const hero = h('.sh-hero', { hidden: true }, coming, tooFew, graph);

    const NS = 'http://www.w3.org/2000/svg';
    const draws = (tag, name) => {
      const el = document.createElementNS(NS, tag);
      if (name) el.setAttribute('class', name);
      return el;
    };
    const svg = draws('svg');
    svg.setAttribute('aria-hidden', 'true');
    const [grid, paidLine, line, dots, cursor] = [draws('g', 'grid'), draws('path', 'paid'), draws('path', 'line'), draws('g'), draws('g', 'cursor')];
    const [rule, knob] = [draws('path'), draws('circle')];
    knob.setAttribute('r', '6');
    cursor.append(rule, knob);
    svg.append(grid, paidLine, line, dots, cursor);
    plot.append(svg);

    // What is drawn: the points, the days with a purchase or a sale, and the one being read.
    let points = [];
    let marks = [];
    let stops = [];
    let picked = -1;
    let scale = null;
    let bending = 0;
    // Where the line stops for the piggy, and where it rests.
    let [far, resting] = [0, 0];
    const worthShown = () => ui.chart === 'worth' && data.own?.line.length > 1;
    const valueOf = (value) => (worthShown() ? show(value) : priceOf(value, code()));
    // The line of worth leaves out the units with no date, which the card's figure counts: it says what it counts.
    const figure = (value) =>
      worthShown() && data.own.undated > 0
        ? h('.sh-fig', h('b', valueOf(value)), h('small', `${unitsOf(data.own.dated)} with a date`))
        : h('b', valueOf(value));

    // The height of the drawn line at a place along it, so that whatever stands on it stands on it. In a break, and
    // past the end, it is that of the last point before.
    function lineAt(x) {
      const found = points.findIndex((point) => point.x >= x);
      const at = found < 0 ? points.length - 1 : Math.max(1, found);
      const [a, b] = [points[at - 1], points[at]];
      if (b.broken && x < b.x) return a.y;
      const u = Math.max(0, Math.min(1, (x - a.x) / (b.x - a.x || 1)));
      return a.y + (b.y - a.y) * u;
    }

    // A line in pieces, a new one at each break. A piece of one point is drawn as a dot.
    const pieces = (list) =>
      list
        .map((point, i) => {
          const starts = !i || point.broken;
          const alone = starts && (i === list.length - 1 || list[i + 1].broken);
          return `${starts ? 'M' : 'L'}${point.x.toFixed(1)} ${point.y.toFixed(1)}${alone ? 'h.01' : ''}`;
        })
        .join('');

    // The days of a jump after one day and up to another, and whether the gain up to a day is taken across one.
    const jumpedIn = (after, upTo) => data.jumps.filter((day) => day > after && day <= upTo);
    const crossed = (upTo) => data.jumps.some((jump) => jump <= upTo && data.own.moves.some((move) => move.kind === 'buy' && move.day < jump));
    const bigMove = (days) => [h('b', 'Moved over 40%'), ` on ${kit.both(days.map(short))}`];
    const lastYear = () => data.years.find((period) => period.key === 'last-12');

    function rest() {
      picked = -1;
      cursor.style.display = 'none';
      const [first, last] = [points[0], points.at(-1)];
      let against;
      const year = ui.range === '1y' ? lastYear() : undefined;
      if (worthShown()) {
        const over = last.value - last.paid;
        // The server gives no gain across a jump, and then neither is one worked out here.
        against =
          money().grown == null && crossed(last.day)
            ? bigMove(data.jumps)
            : [h('b', signed(over)), over < 0 ? ' under what you paid' : ' over what you paid'];
      } else {
        const jumped = year ? jumpedIn(year.from, year.to) : jumpedIn(first.day, last.day);
        // A range that reaches back past the first close says where it starts instead.
        const range = RANGES.find(([value]) => value === ui.range);
        if (jumped.length) against = bigMove(jumped);
        else if (year?.change != null) against = [h('b', pct(year.change)), ' in a year'];
        else {
          const since = ui.range !== '1y' && first.whole ? range[3] : `since ${long(first.day)}`;
          against = [h('b', pct(change(first.value, last.value))), ` ${since}`];
        }
      }
      said.replaceChildren(figure(last.value), h('span', against));
      box.removeAttribute('data-day');
      out.onread?.(null);
    }

    function read(i) {
      picked = Math.max(0, Math.min(stops.length - 1, i));
      const stop = stops[picked];
      cursor.style.display = '';
      rule.setAttribute('d', `M${stop.x.toFixed(1)} ${HEAD - 8}V${plot.clientHeight}`);
      knob.setAttribute('cx', stop.x.toFixed(1));
      knob.setAttribute('cy', stop.y.toFixed(1));
      const done = stop.moves
        ?.slice(0, 2)
        .map((move) => h('span', h('b', `${move.kind === 'buy' ? 'Bought' : 'Sold'} ${unitsOf(move.units)}`), ` at ${priceOf(move.price, code())}`));
      said.replaceChildren(
        figure(stop.value),
        ...(done || []),
        h(
          'span',
          long(stop.of ?? stop.day),
          worthShown() && !crossed(stop.day) && `, ${signed(stop.value - stop.paid)}`,
          stop.moves?.length > 2 && ` and ${stop.moves.length - 2} more`,
        ),
      );
      box.dataset.day = stop.day;
      out.onread?.(stop.x, stop);
    }

    // Under a finger the nearest day is read; near a purchase or a sale, that one.
    function pointed(e) {
      const x = e.clientX - plot.getBoundingClientRect().left;
      let near = 0;
      const far = (stop) => Math.abs(stop.x - x) - (stop.moves ? 10 : 0);
      stops.forEach((stop, i) => {
        if (far(stop) < far(stops[near])) near = i;
      });
      if (near !== picked) read(near);
    }
    let down = false;
    box.addEventListener('pointerdown', (e) => {
      if (e.target.closest('.pet')) return;
      down = true;
      pointed(e);
    });
    box.addEventListener('pointermove', (e) => {
      if (e.pointerType === 'mouse' ? !e.target.closest('.pet') || down : down) pointed(e);
    });
    for (const end of ['pointerup', 'pointercancel', 'pointerleave']) {
      box.addEventListener(end, (e) => {
        down = false;
        if (picked >= 0 && (e.pointerType !== 'mouse' || end === 'pointerleave')) rest();
      });
    }
    box.addEventListener('blur', () => picked >= 0 && rest());
    box.addEventListener('keydown', (e) => {
      const from = picked < 0 ? stops.length - 1 : picked;
      // With one of these an arrow is the browser's, such as back a page.
      if (e.altKey || e.metaKey || e.ctrlKey) return;
      const to = { ArrowLeft: from - 1, ArrowRight: from + 1, Home: 0, End: stops.length - 1 }[e.key];
      if (to === undefined) return;
      e.preventDefault();
      read(to);
    });

    // The points of the range: it begins at the last known close on or before the day it reaches back to, and a year
    // where the server's year does.
    function pointsOf(all) {
      const months = RANGES.find(([value]) => value === ui.range)[2];
      if (months === null) return even(all.map((point, i) => (i ? point : { ...point, whole: false })));
      const year = ui.range === '1y' && lastYear();
      if (year) {
        const from = all.filter((point) => point.day >= year.from);
        return even(from.length < 2 ? all.slice(-2) : from);
      }
      const start = monthsBack(budget.view.page.today, months);
      const known = all.findLastIndex((point) => point.day <= start);
      const out = all.slice(Math.max(0, known));
      // A range with a single close in it still needs a line.
      if (out.length < 2) return all.slice(-2).map((point) => ({ ...point }));
      // Where no prices reach the day the range goes back to, the line begins before it, and the words say when.
      out[0] = { ...out[0], whole: known >= 0 && !out[1].broken };
      return even(out);
    }

    // Closes are kept by the day for the last months, by the week before and by the month before that. Drawn as they
    // are, one line would be rough at one end and smooth at the other: the widest step in it is taken throughout. The
    // closes on either side of a break stay.
    function even(list) {
      const gaps = list.slice(1).map((point, i) => (time(point.day) - time(list[i].day)) / 864e5);
      const many = (days) => gaps.filter((gap) => gap >= days).length > 2;
      const week = (day) => Math.floor((time(day) / 864e5 - 4) / 7);
      const of = many(20) ? (day) => day.slice(0, 7) : many(6) || list.length > 190 ? week : null;
      const stays = (point, i) => !i || i === list.length - 1 || point.broken || list[i + 1].broken || of(point.day) !== of(list[i + 1].day);
      return (of ? list.filter(stays) : list).map((point) => ({ ...point }));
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
            drawChart(true);
          },
          'What the chart shows',
          true,
        ),
      );
    }

    // Round figures for the grid, three or four of them.
    function ticks(low, high) {
      const rough = (high - low) / 3 || 1;
      const ten = 10 ** Math.floor(Math.log10(rough));
      const steps = [10, 5, 2.5, 2, 1, 0.5].map((n) => n * ten).filter((n) => n <= rough * 2);
      let list = [];
      for (const step of steps) {
        list = [];
        for (let value = Math.ceil(low / step) * step; value <= high; value += step) list.push(value);
        if (list.length > 2) break;
      }
      return list;
    }

    function drawChart(bend) {
      const has = data.history !== 'none';
      const drawn = has && data.closes.length > 1;
      hero.hidden = !has;
      hero.classList.toggle('sh-flat', !drawn);
      coming.hidden = data.history !== 'coming';
      tooFew.hidden = drawn || data.history !== 'ready';
      graph.hidden = !drawn;
      out.drawn = drawn;
      const may = data.jumps.length > 1 ? 'splits' : 'a split';
      note.hidden = !data.jumps.length;
      note.textContent = note.hidden ? '' : `The price moved by more than 40% on ${kit.both(data.jumps.map(short))}, which may be ${may}.`;
      if (!drawn) return;
      drawSwitch();
      for (const button of ranges.children) button.setAttribute('aria-pressed', String(button.dataset.go === `holding-range/${ui.range}`));

      const worth = worthShown();
      // Room for the label on both lines, so that the chart stays put between them.
      said.classList.toggle('labelled', data.own?.line.length > 1 && data.own.undated > 0);
      const breaks = breaksOf(data.closes, data.jumps);
      const all = (worth ? money().line.map(([day, value, paid]) => ({ day, value, paid })) : data.closes.map(([day, value]) => ({ day, value }))).map(
        (point) => ({ ...point, broken: breaks.has(point.day) }),
      );
      points = pointsOf(all);
      const [first, last] = [points[0], points.at(-1)];
      // Only the owner has moves to mark, the ones of a day together.
      const byDay = new Map();
      for (const move of worth ? [] : data.own?.moves || []) if (move.day >= first.day) byDay.set(move.day, [...(byDay.get(move.day) || []), move]);
      // A mark reads the last close up to its day, and says that close's day.
      marks = [...byDay].map(([day, moves]) => {
        const close = all.findLast((point) => point.day <= day) || first;
        return { day, moves, value: close.value, of: close.day };
      });
      // One made after the last close stands past the end of the line, so the chart reaches its day.
      const end = marks.reduce((latest, mark) => (mark.day > latest ? mark.day : latest), last.day);

      // What was paid stays level from one trade to the next.
      const steps = worth ? money().steps.filter(([day]) => day > first.day && day <= end) : [];
      const paid = worth ? [[first.day, money().steps.findLast(([day]) => day <= first.day)?.[1] ?? first.paid], ...steps] : [];
      const shown = [...points.map((point) => point.value), ...paid.map(([, cents]) => cents)];
      const [low, high] = [Math.min(...shown), Math.max(...shown)];
      scale = { low, high: high > low ? high : low + (Math.abs(low) * 0.02 || 1), t0: time(first.day), t1: time(end), paid };
      place(bend);

      const what = !worth ? 'The price of one' : data.own.undated > 0 ? 'What the units with a date were worth' : 'What it was worth';
      box.setAttribute('aria-label', `${what} over time. The left and right arrow keys move along the line.`);
      const named = (date) => kit.day(date, end > monthsBack(first.day, -10) ? { month: 'short', year: 'numeric' } : { day: 'numeric', month: 'short' });
      axis.replaceChildren(h('span', named(first.day)), h('span', named(end)));
      const moves = marks.flatMap((mark) => mark.moves);
      const count = (kind, one, several) => {
        const n = moves.filter((move) => move.kind === kind).length;
        return n ? ` ${n} ${n === 1 ? one : several} marked.` : '';
      };
      // Of every value in the range, the ones thinned from the line too, and not of the scale, which has what was paid.
      const values = all.filter((point) => point.day >= first.day).map((point) => point.value);
      summary.textContent = `${what} from ${valueOf(first.value)} on ${long(first.day)} to ${valueOf(last.value)} on ${long(last.day)}. Highest ${valueOf(Math.max(...values))}, lowest ${valueOf(Math.min(...values))}.${count('buy', 'purchase', 'purchases')}${count('sell', 'sale', 'sales')}`;
      rest();
    }

    // Everything at its place for the room there is: none until the page is on the screen, another when it turns.
    function place(bend) {
      const [wide, tall] = [plot.clientWidth, plot.clientHeight];
      if (!scale || !wide) return;
      const bottom = tall - FOOT;
      const { low, high, t0, t1, paid } = scale;
      const worth = worthShown();
      const yOf = (value) => bottom - ((value - low) / (high - low)) * (bottom - HEAD);
      // The figures of the grid come first, as the line ends where the widest of them begins.
      const label = (value) => (worth ? kit.wholeCash(value, inCurrency()) : priceOf(value >= 1e7 ? Math.round(value / 1e4) * 1e4 : Math.round(value), code())).replace(/\.00$/, '');
      const rows = ticks(low, high).map((value) => {
        const [rule, text] = [draws('path'), draws('text')];
        const y = yOf(value).toFixed(1);
        text.setAttribute('x', wide);
        text.setAttribute('y', Number(y) + 4);
        text.textContent = label(value);
        return { rule, text, y };
      });
      grid.replaceChildren(...rows.flatMap((row) => [row.rule, row.text]));
      const gutter = Math.max(GUTTER, ...rows.map((row) => Math.ceil(row.text.getComputedTextLength()) + 10));
      const right = wide - gutter;
      axis.style.marginRight = `${gutter}px`;
      for (const row of rows) row.rule.setAttribute('d', `M0 ${row.y}H${right}`);

      const xOf = (day) => 2 + ((time(day) - t0) / (t1 - t0 || 1)) * (right - 2);
      const was = out.heights;
      for (const point of points) Object.assign(point, { x: xOf(point.day), y: yOf(point.value) });
      for (const mark of marks) {
        mark.x = xOf(mark.day);
        mark.y = lineAt(mark.x);
      }
      stops = [...points.filter((point) => !marks.some((mark) => mark.day === point.day)), ...marks].sort((a, b) => a.x - b.x);
      const reach = points.at(-1).x;
      const past = marks.find((mark) => mark.day > points.at(-1).day && mark.x - reach < BESIDE);
      far = past ? Math.max(20, past.x - BESIDE) : reach;
      resting = clearOf(rows.map((row) => row.text.getBBox()));
      const along = (i) => 2 + ((reach - 2) * i) / BENDS;
      out.heights = Array.from({ length: BENDS + 1 }, (_, i) => lineAt(along(i)));

      // What was paid does not grow from day to day: it goes up on the day something is bought.
      paidLine.setAttribute(
        'd',
        paid.length
          ? `${paid.map(([day, cents], i) => `${i ? `H${xOf(day).toFixed(1)}V` : `M${xOf(day).toFixed(1)} `}${yOf(cents).toFixed(1)}`).join('')}H${right.toFixed(1)}`
          : '',
      );
      // One made after the last close is joined to the line, level: no price is known since.
      const last = points.at(-1);
      const late = marks.find((mark) => mark.day > last.day); // the newest comes first
      const level = late && draws('path', 'level');
      level?.setAttribute('d', `M${last.x.toFixed(1)} ${last.y.toFixed(1)}H${late.x.toFixed(1)}`);
      dots.replaceChildren(
        ...(level ? [level] : []),
        ...marks.map((mark) => {
          const dot = draws('circle', mark.moves.some((move) => move.kind === 'buy') ? 'bought' : 'sold');
          dot.setAttribute('cx', mark.x.toFixed(1));
          dot.setAttribute('cy', mark.y.toFixed(1));
          dot.setAttribute('r', dot.getAttribute('class') === 'bought' ? 5 : 4.6);
          return dot;
        }),
      );
      cancelAnimationFrame(bending);
      const whole = () => line.setAttribute('d', pieces(points));
      if (!bend || !was || kit.calm()) {
        whole();
        return void budget.piggy?.moved();
      }
      // The line of one range bends into the next, and what is marked on it fades in where it ends.
      dots.animate([{ opacity: 0 }, { opacity: 0, offset: 0.6 }, { opacity: 1 }], { duration: 620 });
      grid.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 420 });
      const [begun, to] = [performance.now(), out.heights];
      // Which piece of the line each height is on, or none in a break: no stroke goes from one piece to another.
      const breaks = points.flatMap((point, i) => (i && point.broken ? [[points[i - 1].x, point.x]] : []));
      const piece = (x) => (breaks.some(([a, b]) => x > a && x < b) ? -1 : breaks.filter(([, b]) => b <= x).length);
      const on = to.map((_, i) => piece(along(i)));
      const step = (now) => {
        const u = Math.min(1, Math.max(0, (now - begun) / 460));
        if (u === 1) return whole();
        const e = u < 0.5 ? 4 * u ** 3 : 1 - (2 - 2 * u) ** 3 / 2;
        const bent = to.map((y, i) =>
          on[i] < 0 ? '' : `${i && on[i] === on[i - 1] ? 'L' : 'M'}${along(i).toFixed(1)} ${(was[i] + (y - was[i]) * e).toFixed(1)}`,
        );
        line.setAttribute('d', bent.join(''));
        bending = requestAnimationFrame(step);
      };
      step(begun);
      budget.piggy?.moved();
    }
    // The place nearest the end of the line where the piggy hides no figure of the grid, no price over its feet and no
    // mark; where every place has a mark, the marks give way.
    function clearOf(figures) {
      let marked;
      for (let x = far; x >= 20; x--) {
        const y = lineAt(x);
        const [left, right] = [x - PIGGY.left, x + PIGGY.right];
        const onFigure = figures.some((box) => box.x < right && box.x + box.width > left && box.y < y && box.y + box.height > y - PIGGY.tall);
        if (onFigure) continue;
        const prices = [lineAt(left), lineAt(right), ...points.filter((point) => point.x > left && point.x < right).map((point) => point.y)];
        if (!prices.every((price) => price >= y - PIGGY.feet)) continue;
        // A mark is some 5 pixels from its middle to its rim.
        if (!marks.some((mark) => mark.x + 5 > left && mark.x - 5 < right && mark.y - 5 < y && mark.y + 5 > y - PIGGY.tall)) return x;
        marked ??= x;
      }
      return marked ?? far;
    }

    let placed = '';
    new ResizeObserver(() => {
      const size = `${plot.clientWidth} ${plot.clientHeight}`;
      if (size === placed) return;
      placed = size;
      place(false);
      if (picked >= 0) rest();
    }).observe(plot);
    // For the piggy: the line it can stand on, where its end is, and the place being read.
    const out = {
      plot,
      drawn: false,
      heights: null,
      onread: null,
      lineAt: (x) => lineAt(x),
      // As far as the piggy goes: while the line is read, its end; at rest, back from there where it would hide a figure
      // of the grid, a price or a mark.
      get end() {
        return picked < 0 ? resting : far;
      },
      // On its way back from a reading it keeps to the line.
      get far() {
        return far;
      },
      get reading() {
        return picked < 0 ? null : stops[picked].x;
      },
    };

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
            // Across a jump in the price there is neither.
            period.money == null && period.change == null && h('small', 'No figure'),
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
    const el = h('.sh-page', failed, growth, moves);
    return {
      el,
      hero,
      chart: out,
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
      // Nothing stays of a holding this person may no longer see.
      forget() {
        data = null;
        points = marks = stops = [];
        // Nothing is being read any more, so that leaving the chart draws nothing.
        picked = -1;
        out.drawn = false;
        out.heights = scale = null;
        foot.hidden = hero.hidden = true;
        for (const el of [foot, said, axis, note, summary, grid, dots]) el.replaceChildren();
        for (const el of [line, paidLine]) el.removeAttribute('d');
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
