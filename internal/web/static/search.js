'use strict';
// Search: every purchase since tracking started, found as you type and narrowed by chips, with what each
// person paid within the match.
{
  const { h, icons, api, words, face, day, cash, yearOf } = kit;

  const WAIT = 250;
  const NEEDLE_MAX = 200;
  const PAGE = 100;
  const NOBODY = 'Nobody’s';

  // A purchase edited in the sheet is read again by budget.reread; the open search follows, if it is on screen.
  let refresh = null;
  const reread = budget.reread;
  budget.reread = (...args) => {
    refresh?.();
    return reread(...args);
  };

  // The field takes the cursor inside the tap that opens Search, or an iPhone raises no keyboard.
  const push = budget.push;
  budget.push = (name, id) => {
    push(name, id);
    if (name === 'search') budget.stack.at(-1).el.querySelector('#search-q').focus({ preventScroll: true });
  };

  budget.register('search', () => {
    const page = budget.view.page;
    const people = page.people || [];
    const categories = (page.categories || []).filter((c) => !c.income);
    const personOf = (id) => people.find((one) => one.id === id);
    const on = { persons: new Set(), categories: new Set(), min: false };
    let text = '';
    let result = null;
    let drawn = 0; // how many pages are in the list
    let asked = 0; // the newest request; an older answer is dropped
    let olderToo = false; // what can be found reaches back before tracking started

    const input = h('input', {
      type: 'search',
      id: 'search-q',
      placeholder: 'Shop, note, category or amount',
      autocomplete: 'off',
      enterkeyhint: 'search',
      maxlength: String(NEEDLE_MAX),
      oninput: () => {
        text = input.value.trim();
        clearTimeout(timer);
        timer = setTimeout(() => find(0), WAIT);
      },
      onkeydown: (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        clearTimeout(timer);
        find(0);
        input.blur();
      },
    });
    let timer = 0;

    const minLabel = () => {
      const c = result?.currency || page.currency;
      const units = c.code === 'KZT' ? 10000 : 20;
      return `${cash(units * 10 ** c.decimals, c, true)} or more`;
    };
    const chip = (label, toggle) => {
      const el = h('button.chip', { type: 'button', 'aria-pressed': 'false' }, label);
      el.onclick = () => {
        toggle();
        el.setAttribute('aria-pressed', String(el.getAttribute('aria-pressed') !== 'true'));
        arrange(el);
        find(0);
      };
      return el;
    };
    const flip = (set, id) => () => (set.has(id) ? set.delete(id) : set.add(id));
    const minChip = chip(minLabel(), () => (on.min = !on.min));
    const filters = [
      ...people.map((one) => chip(one.name, flip(on.persons, one.id))),
      ...categories.map((c) => chip(c.name, flip(on.categories, c.id))),
    ];
    const clear = h('button.chip.srch-clear', { type: 'button' }, 'Clear');
    function unfilter() {
      on.persons.clear();
      on.categories.clear();
      on.min = false;
      for (const el of [minChip, ...filters]) el.setAttribute('aria-pressed', 'false');
      arrange(null);
      minChip.focus({ preventScroll: true });
      find(0);
    }
    clear.onclick = unfilter;
    // Where nothing matches, what was typed goes with the filters.
    function startOver() {
      clearTimeout(timer);
      input.value = '';
      text = '';
      unfilter();
    }
    const chips = h('.chips', minChip, filters);

    // The chosen filters lead the row, then the amount's. held is the one just pressed.
    function arrange(held) {
      const chosen = (el) => el.getAttribute('aria-pressed') === 'true';
      const all = [minChip, ...filters];
      // A tap on an iPhone gives a button no focus, and taking it would put the keyboard away.
      const focused = document.activeElement === held;
      const before = new Map([...chips.children].map((el) => [el, el.getBoundingClientRect()]));
      const some = all.some(chosen);
      // The amount's is first when nothing else is chosen, and follows the chosen ones when it is not one of them.
      chips.replaceChildren(
        ...[some && clear, ...filters.filter(chosen), minChip, ...filters.filter((el) => !chosen(el))].filter(Boolean),
      );
      // Moving a button takes the focus off it.
      if (focused) held.focus({ preventScroll: true });
      if (held && chosen(held)) chips.scrollLeft = 0;
      for (const el of chips.children) {
        const was = before.get(el);
        const is = el.getBoundingClientRect();
        if (!was) kit.move(el, [{ opacity: 0 }, {}], { duration: 250 });
        else if (was.left !== is.left || was.top !== is.top)
          kit.move(el, [{ translate: `${was.left - is.left}px ${was.top - is.top}px` }, { translate: '0 0' }], { duration: 350 });
      }
    }

    const figure = h('span.fig.srch-fig', cash(0, page.currency));
    const count = h('p', ' ');
    const shares = h('.srch-shares');
    const line = h('.srch-line', h('b', cash(0, page.currency)), h('span'), h('.srch-each'));
    line.hidden = true;
    const trackDay = (long) =>
      day(page.trackFrom, { day: 'numeric', month: long ? 'long' : 'short', ...yearOf(page.trackFrom, page.today) });
    const since = h('small', page.trackFrom ? `Every transaction since ${trackDay(true)}` : 'Every transaction');
    const list = h('ul.srch-list');
    const status = h('.none');
    status.hidden = true;
    const more = h('button.btn.srch-more', { type: 'button', onclick: () => find(drawn) }, h('span', 'Show more'));
    more.hidden = true;
    const box = h('.srch-results', { 'aria-live': 'polite' }, list, status, more);

    // Who the total was spent by, adding up to it: what is left after the people has no payer.
    function split() {
      const parts = result.persons
        .map((s) => ({ one: personOf(s.person), total: s.total }))
        .filter((s) => s.one && s.total);
      const rest = parts.reduce((left, s) => left - s.total, result.total);
      return rest ? [...parts, { one: null, total: rest }] : parts;
    }

    function totals() {
      figure.textContent = cash(result.total, result.currency);
      const found = `${result.count} ${result.count === 1 ? 'transaction' : 'transactions'}`;
      count.textContent = `spent · ${found}`;
      const parts = split();
      shares.replaceChildren(
        ...parts.map(({ one, total }) =>
          h(
            '.srch-share',
            one ? face(one) : h('span.srch-noface', icons.check()),
            h('span', one ? one.name : NOBODY),
            h('b', cash(total, result.currency)),
          ),
        ),
      );
      olderToo ||= result.older;
      if (olderToo) since.textContent = 'Every transaction you can see';
      // The date does not come apart over two lines.
      const from = page.trackFrom && !olderToo ? ` since ${trackDay(false)}`.replace(/(?<!^) /g, '\u00a0') : '';
      line.firstChild.textContent = cash(result.total, result.currency);
      line.children[1].textContent = ` spent · ${found}${from}`;
      line.lastChild.replaceChildren(
        ...parts.map(({ one, total }) => h('span', `${one ? one.name : NOBODY} ${cash(total, result.currency)}`)),
      );
      line.hidden = false;
      minChip.firstChild.textContent = minLabel();
    }

    // The totals of the search before are not those of the one that failed.
    function forget() {
      figure.textContent = '–';
      count.textContent = '';
      shares.replaceChildren();
      line.hidden = true;
    }

    function say(...lines) {
      status.replaceChildren(...lines);
      status.hidden = !lines.length;
    }

    function paramsOf(pageNo) {
      const q = new URLSearchParams();
      if (text) q.set('q', text);
      for (const id of on.persons) q.append('person', id);
      for (const id of on.categories) q.append('category', id);
      if (on.min) q.set('min', '1');
      if (pageNo) q.set('page', String(pageNo / PAGE));
      return q.toString();
    }

    // Every page drawn so far, asked for again, as one.
    async function allPages() {
      const asks = Array.from({ length: Math.max(1, Math.ceil(drawn / PAGE)) }, (_, i) =>
        api('GET', `/api/search?${paramsOf(i * PAGE)}`),
      );
      const answers = await Promise.all(asks);
      return { ...answers[0], rows: answers.flatMap((a) => a.rows), more: answers.at(-1).more };
    }

    // again redraws what is shown without dimming it, and keeps it as it is when the answer fails.
    async function find(from, again = false) {
      const mine = ++asked;
      const next = from > 0;
      if (!again) {
        box.setAttribute('aria-busy', 'true');
        more.disabled = true;
      }
      try {
        const answer = again ? await allPages() : await api('GET', `/api/search?${paramsOf(from)}`);
        if (mine !== asked) return;
        result = answer;
        totals();
        const rows = answer.rows.map((p) => budget.row(p, { dated: true, currency: answer.currency, named: true }));
        if (next) list.append(...rows);
        else list.replaceChildren(...rows);
        drawn = from + answer.rows.length;
        more.hidden = !answer.more;
        if (!list.children.length) {
          const narrowed = on.persons.size + on.categories.size || on.min || text;
          say(
            icons.search(),
            h('h3', 'Nothing matches'),
            narrowed ? h('button.btn', { type: 'button', onclick: startOver }, h('span', 'Clear')) : 'Nothing has been bought yet.',
          );
        } else say();
      } catch (failure) {
        if (mine !== asked || again) return;
        if (!next) forget();
        list.replaceChildren();
        more.hidden = true;
        say(
          h('h3', 'This didn’t load'),
          words(failure),
          h('button.btn', { type: 'button', onclick: () => find(0) }, h('span', 'Try again')),
        );
      } finally {
        if (mine === asked) {
          box.removeAttribute('aria-busy');
          more.disabled = false;
        }
      }
    }

    find(0);

    const screen = budget.screen({
      title: 'Search',
      card: [
        h('.deck-head', h('b', 'What you found'), since),
        h('.deck-fig', figure, h('.what', count)),
        shares,
      ],
      body: [
        h('label.srch-box', h('span.srch-hide', 'Search purchases'), icons.search(), input),
        chips,
        line,
        box,
      ],
    });
    screen.classList.add('srch');
    // Only a phone hides the card, and leaves the bar with no colour.
    const wide = () => budget.app.clientWidth >= 760 && budget.app.clientHeight >= 560;
    budget.band(screen, !wide());
    new ResizeObserver(() => budget.band(screen, !wide())).observe(screen);
    refresh = () => {
      if (screen.isConnected) find(0, true);
    };
    return screen;
  });
}
