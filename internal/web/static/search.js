'use strict';
// Search: every purchase since tracking started, found as you type and narrowed by chips, with what each
// person paid within the match.
{
  const { h, icons, api, words, face, day, cash, yearOf } = kit;

  const WAIT = 250;
  const NEEDLE_MAX = 200;
  const PAGE = 100;

  // A purchase edited in the sheet is read again by budget.reread; the open search follows, if it is on screen.
  let refresh = null;
  const reread = budget.reread;
  budget.reread = (...args) => {
    refresh?.();
    return reread(...args);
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
    const chip = (label, pressed, toggle) => {
      const el = h('button.chip', { type: 'button', 'aria-pressed': String(pressed) }, label);
      el.onclick = () => {
        toggle();
        el.setAttribute('aria-pressed', String(!pressed));
        pressed = !pressed;
        find(0);
      };
      return el;
    };
    const flip = (set, id) => () => (set.has(id) ? set.delete(id) : set.add(id));
    const minChip = chip(minLabel(), false, () => (on.min = !on.min));
    const chips = h('.chips', [
      ...people.map((one) => chip(one.name, false, flip(on.persons, one.id))),
      ...categories.map((c) => chip(c.name, false, flip(on.categories, c.id))),
      minChip,
    ]);

    const figure = h('span.fig.srch-fig', cash(0, page.currency));
    const count = h('p', ' ');
    const shares = h('.srch-shares');
    const line = h('.srch-line', h('b', cash(0, page.currency)), h('span'), h('.srch-each'));
    line.hidden = true;
    const trackDay = (long) =>
      day(page.trackFrom, { day: 'numeric', month: long ? 'long' : 'short', ...yearOf(page.trackFrom, page.today) });
    const since = h('small', page.trackFrom ? `Every purchase since ${trackDay(true)}` : 'Every purchase');
    const list = h('ul.srch-list');
    const status = h('.none');
    status.hidden = true;
    const more = h('button.btn.srch-more', { type: 'button', onclick: () => find(drawn) }, h('span', 'Show more'));
    more.hidden = true;
    const box = h('.srch-results', { 'aria-live': 'polite' }, list, status, more);

    function totals() {
      figure.textContent = cash(result.total, result.currency);
      count.textContent = `${result.count} ${result.count === 1 ? 'transaction' : 'transactions'}`;
      shares.replaceChildren(
        ...result.persons
          .filter((s) => personOf(s.person) && s.total > 0)
          .map((s) => {
            const one = personOf(s.person);
            return h('.srch-share', face(one), h('span', one.name), h('b', cash(s.total, result.currency)));
          }),
      );
      olderToo ||= result.older;
      if (olderToo) since.textContent = 'Every transaction you can see';
      const from = page.trackFrom && !olderToo ? ` since ${trackDay(false)}` : '';
      line.firstChild.textContent = cash(result.total, result.currency);
      line.children[1].textContent = ` ${count.textContent}${from}`;
      line.lastChild.replaceChildren(
        ...result.persons
          .filter((s) => personOf(s.person) && s.total > 0)
          .map((s) => h('span', `${personOf(s.person).name} ${cash(s.total, result.currency)}`)),
      );
      line.hidden = false;
      minChip.firstChild.textContent = minLabel();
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
          say(icons.search(), h('h3', 'Nothing matches'), on.persons.size + on.categories.size || on.min || text ? 'Try fewer filters or other words.' : 'Nothing has been bought yet.');
        } else say();
      } catch (failure) {
        if (mine !== asked || again) return;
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
    refresh = () => {
      if (screen.isConnected) find(0, true);
    };
    return screen;
  });
}
