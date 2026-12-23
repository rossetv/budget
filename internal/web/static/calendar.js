'use strict';
// A field that holds a day, and the calendar it is picked in. A day is text such as 2006-01-02, '' for none.
//
// kit.dateField({ name, id, label, value, cls, say, empty, about }) -> a button
//   value              the day it holds. A pick or a Clear changes it, and then an input event comes from it.
//   set(value, text)   changes it with no event. text is what shows, say(value) where it is not given, and empty for
//                      no day.
//   about()            asked each time the calendar opens:
//     today            the person's day
//     min, max         the first and the last day that can be picked
//     clear            whether to offer an empty field, as is done for one that holds a day
{
  const { $, $$, h, vars, icons, move, shake, day, addDays, daysBetween, EASE } = kit;
  const app = $('#app');
  const wide = () => app.clientWidth >= 760 && app.clientHeight >= 560;

  const FULL = { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' };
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
  // The day typed as 24, 24/3, 24 mar, 24/3/27, 24032027 or 2027-03-24, or '' while it is none. What is left out is
  // taken from near, or without a year is the next such day from today on that can be picked, else the last.
  function typedDay(text, near, today, can) {
    let parts = text.toLowerCase().match(/\d+|[a-z]+/g) || [];
    if (parts.length === 1) parts = parts[0].match(/^(\d\d)(\d\d)(\d\d|\d{4})$/)?.slice(1) || parts;
    if (parts[0]?.length === 4) parts.reverse();
    const [dom, named, year] = parts;
    if (!/^\d\d?$/.test(dom) || parts.length > 3) return '';
    const month = !named
      ? monthOf(near) % 12
      : /^\d/.test(named)
        ? named - 1
        : named.length > 2
          ? MONTHS.findIndex((name) => name.startsWith(named))
          : -1;
    if (!(month >= 0 && month < 12) || (year && !/^(\d\d|\d{4})$/.test(year))) return '';
    const on = (y) => (dom > 0 && dom <= lengthOf(y * 12 + month) ? dayIn(y * 12 + month, Number(dom)) : '');
    if (year) return on(Number(year.length === 2 ? `20${year}` : year));
    if (!named) return on(yearOf(near));
    const from = yearOf(today);
    const found = [on(from), on(from + 1), on(from - 1)].filter(Boolean);
    return found.find((of) => of >= today && can(of)) || found.find(can) || found[0] || '';
  }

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
    field.set = (to, text = to ? say(to) : empty) => {
      field.value = to;
      shown.textContent = text;
      shown.classList.toggle('blank', !to);
      field.setAttribute('aria-label', `${label}, ${to ? day(to, FULL) : empty}`);
    };
    field.set(value);
    // Typing a day on the field itself opens the calendar with it.
    field.addEventListener('keydown', (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey || !(e.key === 'ArrowDown' || /^\d$/.test(e.key))) return;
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
    const { today, min = '1900-01-01', max = '9999-12-31', clear = !!field.value } = options;
    const low = dayIn(monthOf(min), 1);
    const high = dayIn(monthOf(max), 31);
    const holds = field.value;
    const can = (of) => of >= min && of <= max;
    let at = [holds || today, max].sort()[0]; // the day the keys are on
    if (at < min) at = min;
    let view = 'days';

    const title = h('span');
    const heading = h('button.cal-title', { type: 'button', onclick: () => zoom(VIEWS[view].up) }, title, icons.down());
    const entry = h('input.cal-typed', { type: 'text', autocomplete: 'off', 'aria-label': 'Date', hidden: true });
    const back = h('button.cal-turn', { type: 'button', onclick: () => turn(-1) }, icons.arrow());
    const on = h('button.cal-turn.cal-on', { type: 'button', onclick: () => turn(1) }, icons.arrow());
    const told = h('span.sr', { 'aria-live': 'polite' });
    const grid = h('.cal-grid', { role: 'grid' });
    const card = h(
      '.cal-card',
      { role: 'dialog', 'aria-modal': 'true', 'aria-label': label, tabindex: '-1' },
      h(
        '.cal-head',
        heading,
        entry,
        told,
        clear && h('button.cal-clear', { type: 'button', onclick: () => pick('') }, 'Clear'),
        back,
        on,
      ),
      grid,
    );
    // The second press of a double one, which lands here once the first has opened it, is passed over.
    const cover = h('.cal-cover', { onclick: (e) => e.detail < 2 && close() });
    const layer = h('.cal', cover, card);

    function pick(to) {
      close();
      picked(to);
    }

    // ---- moving about

    const byDays = (n) => (at = addDays(at, clamp(n, daysBetween(at, low), daysBetween(at, high))));
    const byMonths = (n) => (at = dayIn(clamp(monthOf(at) + n, monthOf(low), monthOf(high)), Number(at.slice(8))));
    // Twelve years at a time, from the first there is.
    const pageStart = () => yearOf(at) - ((yearOf(at) - yearOf(low)) % 12);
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
    const drawn = {
      days() {
        const first = dayIn(monthOf(at), 1);
        const names = Array.from({ length: 7 }, (_, i) => addDays(MONDAY, i));
        const days = Array.from({ length: lengthOf(monthOf(at)) }, (_, i) => dayIn(monthOf(at), i + 1));
        return [
          h(
            '.cal-row.cal-names',
            { role: 'row' },
            names.map((of) =>
              h('span', { role: 'columnheader', 'aria-label': day(of, { weekday: 'long' }) }, day(of, { weekday: 'narrow' })),
            ),
          ),
          ...rows([
            ...Array.from({ length: inWeek(first) }, () => h('span', { role: 'gridcell' })),
            ...days.map((of) =>
              cell(Number(of.slice(8)), {
                said: day(of, FULL),
                off: !can(of),
                now: of === today,
                chosen: of === holds,
                here: of === at,
                go: () => pick(of),
              }),
            ),
          ]),
        ];
      },
      months() {
        const first = yearOf(at) * 12;
        return rows(
          MONTHS.map((_, i) => {
            const of = dayIn(first + i, 1);
            return cell(day(of, { month: 'short' }), {
              said: day(of, { month: 'long', year: 'numeric' }),
              off: first + i < monthOf(low) || first + i > monthOf(high),
              now: monthOf(today) === first + i,
              chosen: !!holds && monthOf(holds) === first + i,
              here: monthOf(at) === first + i,
              go: () => into('days', first + i - monthOf(at)),
            });
          }),
        );
      },
      years() {
        return rows(
          Array.from({ length: 12 }, (_, i) => {
            const year = pageStart() + i;
            return cell(year, {
              off: year < yearOf(low) || year > yearOf(high),
              now: yearOf(today) === year,
              chosen: !!holds && yearOf(holds) === year,
              here: yearOf(at) === year,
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
    function draw(frames) {
      const focused = grid.contains(document.activeElement);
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
      const page = h(`.cal-${view}`, { role: 'rowgroup' }, drawn[view]());
      grid.replaceChildren(page);
      if (frames) move(page, frames, { duration: 260 });
      if (focused) focusDay();
    }
    const focusDay = () => $('[tabindex="0"]', grid).focus({ preventScroll: true });

    // ---- a day typed

    let near = at;
    function startTyping(text) {
      near = at;
      heading.hidden = true;
      entry.hidden = false;
      entry.value = text;
      entry.focus({ preventScroll: true });
      follow();
    }
    const read = () => typedDay(entry.value, near, today, can);
    function follow() {
      const to = read();
      if (to < low || to > high || to === at) return;
      view = 'days';
      at = to;
      draw();
    }
    entry.addEventListener('input', follow);
    entry.addEventListener('blur', () => {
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
        const stops = $$('button, input', card).filter((el) => el.tabIndex === 0 && !el.hidden);
        done();
        return stops.at((stops.indexOf(document.activeElement) + (e.shiftKey ? -1 : 1)) % stops.length).focus();
      }
      if (typing) {
        if (e.key === 'ArrowDown') {
          done();
          focusDay();
        } else if (e.key === 'Enter') {
          done();
          const to = read();
          if (to && can(to)) pick(to);
          else shake(entry);
        }
        return;
      }
      if (/^\d$/.test(e.key)) {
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
      else focusDay();
    };

    // ---- opening and closing

    const beneath = field.closest('.panel, .screen');
    // At the field on a computer, over or under it as there is room; along the bottom on a phone.
    function place() {
      const isWide = wide();
      layer.classList.toggle('cal-at', isWide);
      if (!isWide) return;
      const [room, of] = [app, field].map((el) => el.getBoundingClientRect());
      const [width, height, gap, edge] = [card.offsetWidth, card.offsetHeight, 8, 12];
      const under = of.bottom - room.top + gap;
      const over = of.top - room.top - gap - height;
      const fits = under + height <= room.height - edge;
      const isOver = !fits && over >= edge;
      vars(card, {
        '--x': `${clamp(of.left - room.left, edge, room.width - edge - width)}px`,
        '--y': `${isOver ? over : Math.min(under, room.height - edge - height)}px`,
        '--from': isOver ? '100%' : '0%',
      });
    }
    // The field can leave the page beneath an open calendar, with the sheet it is in.
    const watch = new MutationObserver(() => {
      if (!field.isConnected || field.closest('[data-leaving]')) close();
    });
    const away = () => (wide() ? { opacity: 0, transform: 'scale(.94)' } : { transform: 'translateY(105%)' });
    function close() {
      if (!shut) return;
      shut = null;
      watch.disconnect();
      removeEventListener('keydown', escape, true);
      removeEventListener('resize', place);
      if (beneath) beneath.inert = false;
      field.setAttribute('aria-expanded', 'false');
      field.focus({ preventScroll: true });
      // It takes the presses until it has gone, or a second one would land on what lies beneath.
      leaving = layer;
      const { opacity, transform } = getComputedStyle(card);
      const out = { duration: 200, easing: 'ease-out', fill: 'both' };
      const gone = [
        move(card, [{ opacity, transform }, { opacity, ...away() }], { ...out, ...(!wide() && { easing: EASE }) }),
        move(cover, [{ opacity: getComputedStyle(cover).opacity }, { opacity: 0 }], out),
      ];
      const end = () => layer.remove();
      Promise.allSettled(gone.map((motion) => motion.finished)).then(end);
      setTimeout(end, 500);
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
    move(card, [away(), {}], wide() ? { duration: 220 } : { duration: 420, easing: EASE });
  }
}
