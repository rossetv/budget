'use strict';
// Search: every purchase since tracking started, found as you type and narrowed by chips, with what each
// person paid within the match.
{
  const { h, icons, api, words, face, capital, day, daysBetween, cash } = kit;

  const WAIT = 250;
  const NEEDLE_MAX = 200;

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

    const figure = h('span.fig', cash(0, page.currency));
    const count = h('p', ' ');
    const shares = h('.srch-shares');
    const since = h('small', page.trackFrom ? `Every purchase since ${day(page.trackFrom, { day: 'numeric', month: 'long' })}` : 'Every purchase');
    const list = h('ul.srch-list');
    const status = h('.none');
    status.hidden = true;
    const more = h('button.btn.srch-more', { type: 'button', onclick: () => find(drawn) }, h('span', 'Show more'));
    more.hidden = true;
    const box = h('.srch-results', { 'aria-live': 'polite' }, list, status, more);

    // The date as the list of purchases shows it: the weekday and day for this year, with the year for older.
    function when(p) {
      const ago = daysBetween(p.date, page.today);
      const date =
        ago === 0
          ? 'Today'
          : ago === 1
            ? 'Yesterday'
            : day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...(p.date.slice(0, 4) === page.today.slice(0, 4) ? {} : { year: 'numeric' }) });
      return [date, p.time].filter(Boolean).join(' ');
    }

    function row(p) {
      const moneyIn = p.as === 'refund' || p.as === 'income';
      const green = moneyIn && !p.excluded;
      const { big, small } = budget.amounts(p);
      const kind = budget.rowKind(p) || (p.as === 'refund' ? 'refund' : p.as === 'income' ? 'money in' : p.excluded && p.excludedBy === 'person' ? 'excluded' : '');
      const buyer = personOf(p.by);
      const mark = !buyer && (p.as === 'income' ? 'in' : 'tag');
      return h(
        `li${p.excluded ? '.off' : ''}`,
        h(
          'button.buy',
          { type: 'button', onclick: (e) => budget.details(p, e.currentTarget) },
          mark ? h(`span.mark${green ? '.in' : ''}`, (icons[mark] || kit.catIcon)()) : face(buyer),
          h(
            'span.what',
            h('b', p.name),
            h('small', capital([when(p), kind].filter(Boolean).join(', '))),
            p.category && h('small.cat', kit.catIcon(categories.find((c) => c.id === p.categoryId)?.icon), p.category),
            (p.note || p.receipt) && h('small.memo', p.receipt && icons.camera(), p.note && h('span.memotext', `“${p.note}”`)),
          ),
          h('span.sum', h(`em${green ? '.back' : ''}`, moneyIn && p.amount !== 0 && '+', big), small && h('small', small)),
        ),
      );
    }

    function totals() {
      figure.textContent = cash(result.total, result.currency);
      count.textContent = `${result.count} ${result.count === 1 ? 'transaction' : 'transactions'}`;
      shares.replaceChildren(
        ...result.persons
          .filter((s) => personOf(s.person))
          .map((s) => {
            const one = personOf(s.person);
            return h('.srch-share', face(one), h('span', one.name), h('b', cash(s.total, result.currency)));
          }),
      );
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
    const PAGE = 100;

    async function find(from) {
      const mine = ++asked;
      const next = from > 0;
      box.setAttribute('aria-busy', 'true');
      more.disabled = true;
      try {
        const answer = await api('GET', `/api/search?${paramsOf(from)}`);
        if (mine !== asked) return;
        result = answer;
        totals();
        const rows = answer.rows.map(row);
        if (next) list.append(...rows);
        else list.replaceChildren(...rows);
        drawn = from + answer.rows.length;
        more.hidden = !answer.more;
        if (!list.children.length) {
          say(icons.search(), h('h3', 'Nothing matches'), on.persons.size + on.categories.size || on.min || text ? 'Try fewer filters or other words.' : 'Nothing has been bought yet.');
        } else say();
      } catch (failure) {
        if (mine !== asked) return;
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

    return budget.screen({
      title: 'Search',
      card: [
        h('.deck-head', h('b', 'What you found'), since),
        h('.deck-fig', figure, h('.what', count)),
        shares,
      ],
      body: [
        h('label.srch-box', h('span.srch-hide', 'Search purchases'), icons.search(), input),
        chips,
        box,
      ],
    });
  });
}
