'use strict';
// A field that holds a day, and the calendar it is picked in. A day is text such as 2006-01-02, '' for none.
//
// kit.dateField({ name, id, label, value, cls, say, empty, about }) -> a button
//   value              the day it holds. A pick or a Clear changes it, and then an input event comes from it.
//   set(value, text)   changes it with no event. text is what shows. Where it is not given that is empty for no day,
//                      and else say(value), or a shorter way of writing the day where the field has no room for that.
//   about()            asked each time the calendar opens:
//     today            the person's day
//     min, max         the first and the last day that can be picked
//     clear            whether to offer an empty field, as is done for one that holds a day
{
  const { $, $$, h, vars, icons, move, spring, shake, day, addDays, daysBetween, EASE } = kit;
  const app = $('#app');
  const wide = () => app.clientWidth >= 760 && app.clientHeight >= 560;
  const byFinger = () => matchMedia('(pointer: coarse)').matches;

  const FULL = { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' };
  const SHORT = { day: 'numeric', month: 'short', year: 'numeric' };
  const MONDAY = '1970-01-05';
  // How many days after the Monday before it a day comes.
  const inWeek = (of) => ((daysBetween(MONDAY, of) % 7) + 7) % 7;
  const clamp = (n, low, high) => Math.max(low, Math.min(high, n));

  // Months are counted from the year 0, so that moving by one is adding one.
  const yearOf = (of) => Number(of.slice(0, 4));
  const monthOf = (of) => yearOf(of) * 12 + Number(of.slice(5, 7)) - 1;
  const lengthOf = (month) => new Date(Date.UTC(Math.floor(month / 12), (month % 12) + 1, 0)).getUTCDate();
  const dayIn = (month, dom) =>
    [String(Math.floor(month / 12)).padStart(4, '0'), (month % 12) + 1, Math.min(dom, lengthOf(month))]
      .map((part) => String(part).padStart(2, '0'))
      .join('-');

  const MONTHS = Array.from({ length: 12 }, (_, i) => day(dayIn(i + 24000, 1), { month: 'long' }).toLowerCase());
  const WEEKDAYS = Array.from({ length: 7 }, (_, i) => day(addDays(MONDAY, i), { weekday: 'long' }).toLowerCase());
  const isWeekday = (word) => word.length > 2 && WEEKDAYS.some((name) => name.startsWith(word));
  // The day typed as 24, 24/3, 24 mar, mar 24, 24/3/27, 24032027, 20270324 or 2027-03-24, or '' while it is none. A
  // weekday, and the ending of 24th, are passed over. With its month or year left out it is the next such day from today
  // on that can be picked, else the last one before.
  function typedDay(text, today, can) {
    const words = text.toLowerCase().replace(/(\d)(st|nd|rd|th)\b/g, '$1');
    let parts = (words.match(/\d+|[a-z]+/g) || []).filter((part) => !isWeekday(part));
    // A year of these centuries and then a month is never a day and then a month.
    const run = /^((?:19|20)\d\d)(0[1-9]|1[0-2])(\d\d)$|^(\d\d)(\d\d)(\d\d|\d{4})$/;
    if (parts.length === 1) parts = parts[0].match(run)?.slice(1).filter(Boolean) || parts;
    if (parts[0]?.length === 4 && /^\d/.test(parts[0])) parts.reverse();
    if (/^[a-z]/.test(parts[0])) [parts[0], parts[1]] = [parts[1], parts[0]];
    const [dom, named, year] = parts;
    if (!/^\d\d?$/.test(dom) || parts.length > 3 || (year && !/^(\d\d|\d{4})$/.test(year))) return '';
    const month = !named || /^\d/.test(named) ? named - 1 : named.length > 2 ? MONTHS.findIndex((name) => name.startsWith(named)) : -1;
    if (named && !(month >= 0 && month < 12)) return '';
    const on = (of) => (dom > 0 && dom <= lengthOf(of) ? dayIn(of, Number(dom)) : '');
    if (year) return on(Number(year.length === 2 ? `20${year}` : year) * 12 + month);
    const [from, apart] = named ? [yearOf(today) * 12 + month, 12] : [monthOf(today), 1];
    // Eight years can part one 29 February from the next.
    const found = [0, 1, 2, 3, 4, 5, 6, 7, 8, -1, -2, -3, -4, -5, -6, -7, -8].map((n) => on(from + n * apart)).filter(Boolean);
    return found.find((of) => of >= today && can(of)) || found.find(can) || found[0] || '';
  }

  const TYPED = /^[\da-z]$/i; // what a day typed can begin with

  let shut = null; // closes the calendar that is open
  let leaving = null; // the one still on its way out

  kit.dateField = ({ name, id, label, value = '', cls = '.date', say, empty = '–', about }) => {
    const shown = h('span.shown');
    const field = h(
      `button${cls}`,
      { type: 'button', name, id, 'aria-haspopup': 'dialog', 'aria-expanded': 'false', onclick: () => open() },
      shown,
      icons.calendar(),
    );
    let forms = []; // the ways to write what it holds, the best first
    function fit() {
      for (const text of forms) {
        shown.textContent = text;
        if (forms.length === 1 || shown.scrollWidth <= shown.clientWidth) return;
      }
    }
    field.set = (to, text) => {
      field.value = to;
      forms = text || !to ? [text || empty] : [say(to), day(to, { weekday: 'short', ...SHORT }), day(to, SHORT)];
      fit();
      shown.classList.toggle('blank', !to);
      field.setAttribute('aria-label', `${label}, ${to ? day(to, FULL) : empty}`);
    };
    field.set(value);
    new ResizeObserver(fit).observe(field);
    // Typing a day on the field itself opens the calendar with it.
    field.addEventListener('keydown', (e) => {
      // Enter still held from the day it took would open it again.
      if (e.key === 'Enter' && e.repeat) return e.preventDefault();
      if (e.ctrlKey || e.metaKey || e.altKey || !(e.key === 'ArrowDown' || TYPED.test(e.key))) return;
      e.preventDefault();
      open(e.key === 'ArrowDown' ? '' : e.key);
    });
    function open(typed) {
      if (shut) return;
      calendar(field, label, about(), typed, (to) => {
        field.set(to);
        field.dispatchEvent(new Event('input', { bubbles: true }));
      });
    }
    return field;
  };

  // up is the view a title leads to, of what the arrows go by, unit the months in one cell and page those in a view.
  const VIEWS = {
    days: { up: 'months', of: 'month', row: 7, page: 1 },
    months: { up: 'years', of: 'year', row: 3, unit: 1, page: 12 },
    years: { up: 'days', of: '12 years', row: 3, unit: 12, page: 144 },
  };

  function calendar(field, label, options, typed, picked) {
    const { today, min = '0001-01-01', max = '9999-12-31', clear = !!field.value } = options;
    const low = dayIn(monthOf(min), 1);
    const high = dayIn(monthOf(max), 31);
    const holds = field.value;
    const can = (of) => of >= min && of <= max;
    const start = [[holds || today, max].sort()[0], min].sort()[1];
    let at = start; // the day the keys are on
    let view = 'days';

    const title = h('span');
    const heading = h('button.cal-title', { type: 'button', onclick: () => zoom(VIEWS[view].up) }, title, icons.down());
    const entry = h('input.cal-typed', { type: 'text', autocomplete: 'off', 'aria-label': 'Date', hidden: true });
    const back = h('button.cal-turn', { type: 'button', onclick: () => turn(-1) }, icons.arrow());
    const on = h('button.cal-turn.cal-on', { type: 'button', onclick: () => turn(1) }, icons.arrow());
    const told = h('span.sr', { 'aria-live': 'polite' });
    const names = h(
      '.cal-names',
      { role: 'row' },
      Array.from({ length: 7 }, (_, i) => addDays(MONDAY, i)).map((of) =>
        h('span', { role: 'columnheader', 'aria-label': day(of, { weekday: 'long' }) }, day(of, { weekday: 'narrow' })),
      ),
    );
    const pages = h('.cal-pages', { role: 'presentation' });
    const grid = h('.cal-grid', { role: 'grid' }, names, pages);
    const wrong = h('small.wrong', { role: 'alert' });
    const card = h(
      '.cal-card',
      { role: 'dialog', 'aria-modal': 'true', 'aria-label': label, tabindex: '-1' },
      h('.cal-grip'),
      h('h2', label),
      h('button.cal-shut', { type: 'button', 'aria-label': 'Close', onclick: () => close() }, icons.cross()),
      h(
        '.cal-head',
        heading,
        entry,
        told,
        clear && h('button.cal-clear', { type: 'button', onclick: () => pick('') }, 'Clear'),
        back,
        on,
        wrong,
      ),
      grid,
    );
    // The second press of a double one, which lands here once the first has opened it, is passed over.
    const cover = h('.cal-cover', { onclick: (e) => e.detail < 2 && close() });
    const layer = h('.cal', cover, card);
    // Neither the cover nor anything on its way out takes the focus from where it is.
    layer.addEventListener('mousedown', (e) => (e.target === cover || leaving === layer) && e.preventDefault());

    function pick(to) {
      if (leaving === layer) return;
      close();
      picked(to);
    }

    // ---- moving about

    const byDays = (n) => (at = addDays(at, clamp(n, daysBetween(at, low), daysBetween(at, high))));
    const monthsOn = (n) => dayIn(clamp(monthOf(at) + n, monthOf(low), monthOf(high)), Number(at.slice(8)));
    const byMonths = (n) => (at = monthsOn(n));
    // Twelve years at a time, from the first there is.
    const pageStart = (of = at) => yearOf(of) - ((yearOf(of) - yearOf(low)) % 12);
    const ends = () =>
      ({
        days: [at.slice(0, 7) <= low.slice(0, 7), at.slice(0, 7) >= high.slice(0, 7)],
        months: [yearOf(at) <= yearOf(low), yearOf(at) >= yearOf(high)],
        years: [pageStart() <= yearOf(low), pageStart() + 11 >= yearOf(high)],
      })[view];
    const pageOf = () => ({ days: at.slice(0, 7), months: at.slice(0, 4), years: String(pageStart()) })[view];
    // Draws where a step led to, sliding in from its side when that is another page.
    function step(by, n) {
      const was = pageOf();
      by(n);
      draw(pageOf() === was ? null : [{ opacity: 0, transform: `translateX(${n < 0 ? -28 : 28}px)` }, {}]);
    }
    function turn(way) {
      if (!ends()[way < 0 ? 0 : 1]) step(byMonths, way * VIEWS[view].page);
    }
    function zoom(to) {
      const out = to !== 'days' && view !== 'years';
      view = to;
      draw([{ opacity: 0, transform: `scale(${out ? 1.06 : 0.94})` }, {}]);
    }

    // ---- drawing

    // One day, month or year. One that cannot be picked is still reached by the keys and said as such.
    const cell = (text, { said, off, now, chosen, here, go }) =>
      h(
        'button.cal-cell',
        {
          type: 'button',
          role: 'gridcell',
          tabindex: here ? 0 : -1,
          'aria-label': said,
          'aria-selected': String(chosen),
          'aria-disabled': off && 'true',
          'aria-current': now && 'date',
          onclick: (e) => !off && e.detail < 2 && go(),
        },
        h('span', text),
      );
    const rows = (cells) =>
      Array.from({ length: Math.ceil(cells.length / VIEWS[view].row) }, (_, i) =>
        h('.cal-row', { role: 'row' }, cells.slice(i * VIEWS[view].row, (i + 1) * VIEWS[view].row)),
      );
    // The page with the day, month or year of here, which the keys start from.
    const drawn = {
      days(here) {
        const month = monthOf(here);
        const days = Array.from({ length: lengthOf(month) }, (_, i) => dayIn(month, i + 1));
        return rows([
          ...Array.from({ length: inWeek(days[0]) }, () => h('span', { role: 'gridcell' })),
          ...days.map((of) =>
            cell(Number(of.slice(8)), {
              said: day(of, FULL),
              off: !can(of),
              now: of === today,
              chosen: of === holds,
              here: of === here,
              go: () => pick(of),
            }),
          ),
        ]);
      },
      months(here) {
        const first = yearOf(here) * 12;
        return rows(
          MONTHS.map((_, i) => {
            const of = dayIn(first + i, 1);
            return cell(day(of, { month: 'short' }), {
              said: day(of, { month: 'long', year: 'numeric' }),
              off: first + i < monthOf(low) || first + i > monthOf(high),
              now: monthOf(today) === first + i,
              chosen: !!holds && monthOf(holds) === first + i,
              here: monthOf(here) === first + i,
              go: () => into('days', first + i - monthOf(at)),
            });
          }),
        );
      },
      years(here) {
        return rows(
          Array.from({ length: 12 }, (_, i) => {
            const year = pageStart(here) + i;
            return cell(year, {
              off: year < yearOf(low) || year > yearOf(high),
              now: yearOf(today) === year,
              chosen: !!holds && yearOf(holds) === year,
              here: yearOf(here) === year,
              go: () => into('months', (year - yearOf(at)) * 12),
            });
          }),
        );
      },
    };
    function into(to, months) {
      byMonths(months);
      zoom(to);
    }
    const pageOn = (here) => h(`.cal-${view}`, { role: 'rowgroup' }, drawn[view](here));
    let page = null; // the one shown
    function draw(frames) {
      const focused = grid.contains(document.activeElement);
      rest();
      tidy();
      page = pageOn(at);
      pages.replaceChildren(page);
      names.hidden = view !== 'days';
      if (frames) move(page, frames, { duration: 260 });
      caption();
      reveal();
      if (focused) focusDay();
    }
    // Where the weeks scroll, the one the keys are on is brought into sight, with a part of the next to say there is more.
    function reveal() {
      const { offsetTop: top, offsetHeight: height } = $('[tabindex="0"]', page).parentNode;
      grid.scrollTop = clamp(grid.scrollTop, top + height + 18 + names.offsetHeight - grid.clientHeight, top - 18);
    }
    function caption() {
      const said = {
        days: () => day(at, { month: 'long', year: 'numeric' }),
        months: () => String(yearOf(at)),
        years: () => `${pageStart()} – ${Math.min(9999, pageStart() + 11)}`,
      }[view]();
      if (title.textContent !== said) told.textContent = said;
      title.textContent = said;
      heading.classList.toggle('cal-open', view !== 'days');
      grid.setAttribute('aria-label', said);
      const { of } = VIEWS[view];
      back.setAttribute('aria-label', `Previous ${of}`);
      on.setAttribute('aria-label', `Next ${of}`);
      [back, on].forEach((button, i) => button.setAttribute('aria-disabled', String(ends()[i])));
    }
    const focusDay = () => $('[tabindex="0"]', page).focus({ preventScroll: true });

    // ---- held by a finger: sideways turns the page, which follows it, and on a phone down closes

    let hold = null; // the press, and what it has become
    let dragged = false; // the click that ends a drag picks nothing
    let sides = {}; // the pages before (-1) and after (1) the one shown, while they are needed
    let slid = 0; // how far the pages stand from their place
    let rest = () => {}; // stops what a finger let go of
    const GAP = 48; // between two pages, as the sheet's own edges
    const SIDE = { [-1]: 'cal-before', 1: 'cal-after' };

    function put(x) {
      slid = x;
      pages.style.transform = x ? `translate3d(${x}px,0,0)` : '';
    }
    function slide(x) {
      const way = x < 0 ? 1 : -1;
      if (ends()[way < 0 ? 0 : 1]) return put(-way * 46 * (1 - Math.exp(-Math.abs(x) / 120)));
      if (!sides[way]) {
        const to = monthsOn(way * VIEWS[view].page);
        sides[way] = { to, page: pageOn(to) };
        sides[way].page.classList.add(SIDE[way]);
        sides[way].page.inert = true;
        pages.append(sides[way].page);
      }
      put(x);
    }
    function tidy() {
      for (const side of Object.values(sides)) side.page.remove();
      sides = {};
      put(0);
    }
    // The page beside becomes the one shown, and that one leaves on its other side.
    function pass(way) {
      const focused = page.contains(document.activeElement);
      sides[-way]?.page.remove();
      const left = { to: at, page };
      ({ to: at, page } = sides[way]);
      sides = { [-way]: left };
      page.classList.remove(SIDE[way]);
      page.inert = false;
      left.page.classList.add(SIDE[-way]);
      if (focused) focusDay();
      left.page.inert = true;
      put(slid + way * (pages.clientWidth + GAP));
      caption();
      reveal();
    }
    const pull = (y) => (card.style.transform = y ? `translateY(${y}px)` : '');

    card.addEventListener('pointerdown', (e) => {
      dragged = false;
      hold = null;
      if (e.button || !e.isPrimary || e.target === entry) return;
      hold = { id: e.pointerId, x: e.clientX, y: e.clientY, seen: [{ x: e.clientX, y: e.clientY, t: e.timeStamp }] };
    });
    card.addEventListener('pointermove', (e) => {
      if (e.pointerId !== hold?.id) return;
      const [dx, dy] = [e.clientX - hold.x, e.clientY - hold.y];
      hold.seen = [...hold.seen.slice(-11), { x: e.clientX, y: e.clientY, t: e.timeStamp }];
      if (!hold.as) {
        if (Math.hypot(dx, dy) < 7) return;
        const isSideways = Math.abs(dx) > Math.abs(dy) * 1.2;
        if (!isSideways && (isAt || (layer.classList.contains('cal-rolls') && grid.contains(e.target)))) return (hold = null);
        dragged = true;
        rest();
        // What the last drag left on its way in the other direction is put in its place.
        if (isSideways) {
          pull(0);
          Object.assign(hold, { as: 'turn', from: slid - dx });
        } else {
          tidy();
          // It can be caught while it still comes up.
          const { m42 } = new DOMMatrix(getComputedStyle(card).transform);
          coming.cancel();
          Object.assign(hold, { as: 'pull', from: m42 - dy });
        }
        try {
          card.setPointerCapture(e.pointerId);
        } catch {
          // The finger has already gone.
        }
      }
      if (hold.as === 'turn') return slide(hold.from + dx);
      const y = hold.from + dy;
      pull(y > 0 ? y : -18 * (1 - Math.exp(y / 60)));
    });
    function letGo(e) {
      if (e.pointerId !== hold?.id) return;
      const { as, from, y, seen } = hold;
      hold = null;
      if (!as || !shut) return;
      const last = seen.at(-1);
      const first = seen.find((s) => last.t - s.t < 90) || last;
      const speed = (axis) => ((last[axis] - first[axis]) / Math.max(8, last.t - first.t)) * 1000;
      const isOff = e.type === 'pointercancel';
      if (as === 'pull') {
        const down = from + e.clientY - y;
        if (!isOff && (down > 110 || (speed('y') > 550 && down > 12))) return close();
        rest = spring(new DOMMatrix(getComputedStyle(card).transform).m42, 0, 0, pull);
        return;
      }
      const way = slid < 0 ? 1 : -1;
      const far = Math.abs(slid) > pages.clientWidth * 0.32 || speed('x') * -way > 420;
      if (!isOff && far && !ends()[way < 0 ? 0 : 1]) pass(way);
      rest = spring(slid, 0, speed('x'), put, tidy);
    }
    card.addEventListener('pointerup', letGo);
    card.addEventListener('pointercancel', letGo);
    card.addEventListener(
      'click',
      (e) => {
        // One made by a key has no detail.
        if (!dragged || !e.detail) return;
        dragged = false;
        e.stopPropagation();
        e.preventDefault();
      },
      true,
    );

    // ---- a day typed

    function startTyping(text) {
      if (view !== 'days') {
        view = 'days';
        draw();
      }
      heading.hidden = true;
      entry.hidden = false;
      entry.value = text;
      entry.focus({ preventScroll: true });
      follow();
    }
    const read = () => typedDay(entry.value, today, can);
    function follow() {
      const to = read();
      entry.classList.toggle('cal-none', !to || !can(to));
      if (to < low || to > high || to === at) return;
      view = 'days';
      at = to;
      draw();
    }
    // To the days, from the first again where what was typed is none of them.
    function stopTyping() {
      if (entry.classList.contains('cal-none')) {
        at = start;
        draw();
      }
      focusDay();
    }
    // Why a day typed is not taken, or '' once it is changed.
    function refuse(why) {
      wrong.textContent = why;
      entry.setAttribute('aria-invalid', String(!!why));
    }
    entry.addEventListener('input', () => {
      refuse('');
      follow();
    });
    entry.addEventListener('blur', () => {
      refuse('');
      entry.hidden = true;
      heading.hidden = false;
    });

    // ---- keys

    layer.addEventListener('keydown', (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      const typing = e.target === entry;
      const done = () => {
        e.preventDefault();
        e.stopPropagation();
      };
      if (e.key === 'Tab') {
        const stops = $$('button, input', card).filter((el) => el.tabIndex === 0 && !el.closest('[inert]') && el.getClientRects().length);
        done();
        return stops.at((stops.indexOf(document.activeElement) + (e.shiftKey ? -1 : 1)) % stops.length).focus();
      }
      if (typing) {
        if (e.key === 'ArrowDown') {
          done();
          stopTyping();
        } else if (e.key === 'Enter') {
          done();
          const to = read();
          if (to && can(to)) return pick(to);
          refuse(!to ? 'Not a date' : to < min ? 'Already past' : 'Still to come');
          shake(entry);
        }
        return;
      }
      // Held down since the calendar opened, or since a month was chosen.
      if (e.key === 'Enter' && e.repeat && grid.contains(e.target)) return done();
      if (TYPED.test(e.key)) {
        done();
        return startTyping(e.key);
      }
      const { row, unit, page } = VIEWS[view];
      if (['PageUp', 'PageDown'].includes(e.key)) {
        done();
        return step(byMonths, (e.key === 'PageUp' ? -1 : 1) * page * (view === 'days' && e.shiftKey ? 12 : 1));
      }
      if (e.target.closest('.cal-head')) return;
      const places = { days: () => inWeek(at), months: () => monthOf(at) % 12, years: () => yearOf(at) - pageStart() };
      const place = places[view]();
      const steps = {
        ArrowLeft: -1,
        ArrowRight: 1,
        ArrowUp: -row,
        ArrowDown: row,
        Home: -place,
        End: (view === 'days' ? 6 : 11) - place,
      };
      if (!Object.hasOwn(steps, e.key)) return;
      done();
      if (view === 'days') step(byDays, steps[e.key]);
      else step(byMonths, steps[e.key] * unit);
      focusDay();
    });
    // Before the sheet beneath hears of it.
    const escape = (e) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      if (entry.hidden) close();
      else stopTyping();
    };

    // ---- opening and closing

    const beneath = field.closest('.panel, .screen');
    const scroller = field.closest('.sheet-body, .screen');
    const { scrollTop } = scroller;
    const box = (el) => el.getBoundingClientRect();
    let isAt = false; // at its field, and not along the bottom
    let raised = null; // holds what lies beneath up, or narrow, while the calendar would else cover its field
    function raise(by, was, turned) {
      const { translate, paddingRight } = getComputedStyle(beneath);
      const [x, y = '0px'] = translate.replace('none', '0px').split(' ');
      const frames = [
        { translate: `${x} ${y}`, paddingRight: was },
        { translate: `${x} calc(${y} - ${by}px)`, paddingRight },
      ];
      raised = move(beneath, frames, { duration: turned ? 0 : 420, easing: EASE, fill: 'both' });
    }
    // At the field on a computer. Along the bottom on a phone, and where a finger would find the days there too small.
    function place(turned) {
      raised?.cancel();
      raised = null;
      beneath.style.paddingRight = '';
      if (!isAt) scroller.scrollTop = scrollTop;
      ['--week', '--rolls'].forEach((name) => card.style.removeProperty(name));
      layer.classList.remove('cal-side', 'cal-low', 'cal-rolls');
      isAt = wide();
      layer.classList.toggle('cal-at', isAt);
      if (isAt && !atField()) {
        isAt = false;
        layer.classList.remove('cal-at');
      }
      if (!isAt) alongBottom(!!turned);
      reveal();
    }
    // Over or under the field as there is room, or false where there is not enough for a finger.
    function atField() {
      const [room, of] = [app, field].map(box);
      const [edge, gap] = [12, 8];
      const bottom = room.height - edge;
      const under = of.bottom - room.top + gap;
      const free = Math.max(bottom - under, of.top - room.top - gap - edge);
      if (card.offsetHeight > free) {
        if (byFinger()) return false;
        // In a low window its six weeks of 44 give way first.
        vars(card, { '--week': `${clamp(Math.floor(44 - (card.offsetHeight - free) / 6), 34, 44)}px` });
      }
      const [width, height] = [card.offsetWidth, card.offsetHeight];
      const over = of.top - room.top - gap - height;
      const isOver = under + height > bottom && over >= edge;
      // How far the field has to rise to stand clear of the calendar, as far as it can.
      let rise = isOver ? 0 : clamp(under + height - bottom, 0, Math.max(0, of.top - room.top - edge));
      if (rise && beneath.matches('.screen')) {
        // Raised, a whole page would show what is behind it, which on a computer the calendar does not cover.
        const was = beneath.scrollTop;
        beneath.scrollTop += rise;
        rise = beneath.scrollTop - was;
      } else if (rise) raise(rise, getComputedStyle(beneath).paddingRight);
      const panel = field.closest('.panel');
      const end = panel ? box(panel).right - edge : box(field.closest('form') || app).right;
      const isLeft = of.left + width <= end;
      vars(card, {
        '--x': `${clamp((isLeft ? of.left : of.right - width) - room.left, edge, room.width - edge - width)}px`,
        '--y': `${isOver ? over : Math.min(under - rise, bottom - height)}px`,
        '--from': `${isLeft ? '0%' : '100%'} ${isOver ? '100%' : '0%'}`,
      });
      return true;
    }
    // Under the field, which rises for it. In a window too low for both it stands beside it, and in one too narrow for
    // that as well its weeks scroll.
    function alongBottom(turned) {
      const [gap, side, least] = [12, 340, 320];
      const room = box(app);
      const { paddingRight } = getComputedStyle(beneath);
      let free = room.height - field.offsetHeight - 2 * gap;
      const isBeside = card.offsetHeight > free && room.width - side >= least;
      if (isBeside) {
        layer.classList.add('cal-side');
        beneath.style.paddingRight = `calc(${paddingRight} + ${side}px + env(safe-area-inset-right))`;
        free = room.height - 8;
      }
      if (card.offsetHeight > free) layer.classList.add('cal-low');
      const over = card.offsetHeight - free;
      if (over > 0) {
        vars(card, { '--rolls': `${Math.max(116, grid.offsetHeight - over)}px` });
        layer.classList.add('cal-rolls');
      }
      field.scrollIntoView({ block: 'nearest' });
      const of = box(field);
      const under = of.bottom - room.top + gap + card.offsetHeight - room.height;
      const rise = isBeside ? 0 : clamp(under, 0, Math.max(0, of.top - room.top - gap));
      vars(beneath, { '--rise': `${rise}px` });
      if (rise || isBeside) raise(rise, paddingRight, turned);
    }
    // The field can leave the page beneath an open calendar, with the sheet it is in.
    const watch = new MutationObserver(() => {
      if (!field.isConnected || field.closest('[data-leaving]')) close();
    });
    const away = () => (isAt ? { opacity: 0, transform: 'scale(.94)' } : { transform: 'translateY(105%)' });
    function close() {
      if (!shut) return;
      shut = null;
      watch.disconnect();
      removeEventListener('keydown', escape, true);
      removeEventListener('resize', place);
      if (beneath) beneath.inert = false;
      field.setAttribute('aria-expanded', 'false');
      field.focus({ preventScroll: true });
      rest();
      if (raised) {
        const { translate, paddingRight } = getComputedStyle(beneath);
        raised.cancel();
        beneath.style.paddingRight = '';
        move(beneath, [{ translate, paddingRight }, {}], { duration: 340, easing: EASE });
      }
      if (!isAt) scroller.scrollTop = scrollTop;
      // It takes the presses until it has gone, or a second one would land on what lies beneath.
      leaving = layer;
      const { opacity, transform } = getComputedStyle(card);
      const out = { duration: 200, easing: 'ease-out', fill: 'both' };
      const gone = [
        move(card, [{ opacity, transform }, { opacity, ...away() }], { ...out, ...(!isAt && { duration: 340, easing: EASE }) }),
        move(cover, [{ opacity: getComputedStyle(cover).opacity }, { opacity: 0 }], out),
      ];
      const end = () => layer.remove();
      Promise.allSettled(gone.map((motion) => motion.finished)).then(end);
      setTimeout(end, 700);
    }

    leaving?.remove();
    shut = close;
    draw();
    // Within an open sheet, which keeps the keys to itself.
    ($('#sheet:not([hidden])') || app).append(layer);
    place();
    field.setAttribute('aria-expanded', 'true');
    addEventListener('keydown', escape, true);
    addEventListener('resize', place);
    watch.observe(app, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-leaving'] });
    if (typed) startTyping(typed);
    else focusDay();
    if (beneath) beneath.inert = true;
    move(cover, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: 'ease-out' });
    const coming = move(card, [away(), {}], isAt ? { duration: 220 } : { duration: 420, easing: EASE });
  }
}
