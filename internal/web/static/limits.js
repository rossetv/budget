'use strict';
// Limits: what each spending category may take, shared by the household, each for a week or a month.
{
  const { h, vars, api, words, wholeCash, day, weekday, ordinal, toast, fold, swap } = kit;

  const STEP = 10; // whole units of the currency
  const SAVE_AFTER = 500;
  // The page never sends an amount of none, so a refused amount is one too large.
  const text = (failure) => {
    if (failure.code !== 'bad-request') return words(failure);
    if (failure.field === 'every') return 'Choose each week or each month.';
    return failure.field === 'amount' ? 'That amount is too large. Try a smaller one.' : words(failure);
  };
  const unit = (page) => 10 ** page.currency.decimals;
  const meterTone = { caution: 'caution', over: 'problem' };
  const flagWords = { caution: '80% used', over: 'Over the limit' };

  budget.register('limits', () => {
    let page = null;
    let sel = 0; // the category chosen, set or not
    const drafts = new Map(); // category id -> { amount, every } being changed to, until it is saved
    let timer = 0;
    let saving = false;
    const wrong = new Map(); // category id -> what its save was refused with, until it saves or is edited again

    const card = h('.limits-card');
    const list = h('.limits-list');
    const body = h('div', list);
    // Kept from one drawing to the next, so that it can fold in and out.
    const removal = h(
      '.limits-removal',
      { hidden: true },
      h('button.limits-remove', { type: 'button', 'data-go': 'limits-remove/', onclick: () => remove() }, 'Remove this limit'),
    );
    let offered = false;

    const draftOf = () => drafts.get(sel);
    const rowOf = (id) => page.rows.find((row) => row.category === id);
    const chosen = () => rowOf(sel) || page.unset.find((c) => c.id === sel);

    function take(answer) {
      page = answer;
      if (!chosen()) sel = page.rows[0]?.category || page.unset[0]?.id || 0;
    }

    const money = (amount) => wholeCash(amount, page.currency);
    const wholeMoney = (amount) => money(Math.round(amount / unit(page)) * unit(page));
    const period = (every) => (every === 'week' ? 'a week' : 'a month');
    const thisPeriod = (every) => (every === 'week' ? 'this week' : 'this month');
    const endOf = (row) => (row.every === 'week' ? weekday(row.last) : `the ${ordinal(Number(row.last.slice(8)))}`);
    const spentText = (row) =>
      row.since
        ? `${money(row.spent)} spent since ${day(row.since, { day: 'numeric', month: 'short' })}`
        : `${money(row.spent)} spent ${thisPeriod(row.every)}`;
    const leftText = (row) => (row.left < 0 ? `${money(-row.left)} over` : `${money(row.left)} left`);

    // ---- saving

    async function send(id, method, body) {
      try {
        take(await api(method, `/api/limits/${id}`, body));
        wrong.delete(id);
        return true;
      } catch (failure) {
        const said = text(failure);
        wrong.set(id, said);
        if (failure.field !== 'amount' && failure.field !== 'every') toast(`Not saved. ${said}`);
        return false;
      }
    }

    const waiting = ([, d]) => d.amount > 0 && !d.refused; // an amount of none is only a chosen period, not yet a limit

    async function save() {
      clearTimeout(timer);
      if (saving) return;
      const next = [...drafts].find(waiting);
      if (!next) return;
      const [id, sent] = next;
      saving = true;
      const ok = await send(id, 'PUT', { amount: sent.amount, every: sent.every });
      saving = false;
      // A tap that came while this was on its way, or for another category, is saved as well; a refused one stays.
      if (drafts.get(id) === sent) {
        if (ok) drafts.delete(id);
        else sent.refused = true;
      }
      if ([...drafts].some(waiting)) return save();
      draw();
    }
    const later = () => {
      clearTimeout(timer);
      timer = setTimeout(save, SAVE_AFTER);
    };

    function nudge(by) {
      const row = rowOf(sel);
      const now = draftOf() || (row && { amount: row.limit, every: row.every }) || { amount: 0, every: 'month' };
      const amount = now.amount + by * STEP * unit(page);
      if (amount <= 0) return;
      wrong.delete(sel);
      drafts.set(sel, { amount, every: now.every });
      later();
      draw();
    }

    function every(choice) {
      const row = rowOf(sel);
      const draft = draftOf();
      if (!row && !draft) {
        drafts.set(sel, { amount: 0, every: choice });
        return draw();
      }
      drafts.set(sel, { amount: draft ? draft.amount : row.limit, every: choice });
      wrong.delete(sel);
      later();
      draw();
    }

    async function remove() {
      const id = sel;
      clearTimeout(timer);
      drafts.delete(id);
      // A save on its way answers with the limit set; the removal goes after it so the last word is the server's.
      while (saving) await new Promise((done) => setTimeout(done, 20));
      drafts.delete(id);
      await send(id, 'DELETE');
      draw();
    }

    // ---- drawing

    function drawCard() {
      const row = rowOf(sel);
      const name = (row || chosen()).name;
      const draft = draftOf();
      const now = draft || (row && { amount: row.limit, every: row.every }) || { amount: 0, every: 'month' };
      const set = now.amount > 0;
      const lead = row && !draft && row;
      const fig = lead ? money(Math.abs(row.left)) : '—';
      const what = lead
        ? `${row.left < 0 ? 'over the' : 'left of'} ${money(row.limit)} ${thisPeriod(row.every)}`
        : set
          ? draft?.refused
            ? 'Not saved'
            : 'Saving…'
          : 'No limit yet';
      const gap = lead ? Math.abs(row.forecast - row.limit) : 0;
      const pace = !lead
        ? 'Choose how often, then raise it with + to set a limit.'
        : row.early
          ? 'Too early to tell where this lands.'
          : gap < unit(page) / 2
            ? `On course to land right on the limit by ${endOf(row)}.`
            : `At this pace, about ${wholeMoney(gap)} ${row.over ? 'over' : 'to spare'} by ${endOf(row)}.`;
      const pick = (choice, label) =>
        h('button', { type: 'button', 'data-go': `limits-every/${choice}`, 'aria-pressed': String(now.every === choice), onclick: () => every(choice) }, label);
      const output = h('output', { 'aria-live': 'polite' }, set ? money(now.amount) : 'None');
      const flags = wrong.has(sel) ? [h('small.limits-wrong', { role: 'alert' }, wrong.get(sel))] : [];
      card.replaceChildren(
        h('.deck-head', h('b', name), h('small', 'Shared by the household')),
        h('.deck-fig', h('span.fig', fig), h('.what', what), h('p', pace)),
        h(
          '.deck-foot',
          h('.segment', pick('week', 'Each week'), pick('month', 'Each month')),
          h(
            '.stepper',
            h('button', {
              type: 'button',
              'data-go': 'limits-lower/',
              'aria-label': `Lower the limit by ${STEP}`,
              disabled: now.amount <= STEP * unit(page),
              onclick: () => nudge(-1),
            }, '−'),
            output,
            h('button', { type: 'button', 'data-go': 'limits-raise/', 'aria-label': `Raise the limit by ${STEP}`, onclick: () => nudge(1) }, '+'),
          ),
          ...flags,
          h('p.limits-note', 'Limits sit inside the budget, never on top of it.'),
          removal,
        ),
      );
    }

    function drawRow(row) {
      const tone = meterTone[row.state] || '';
      const meter = h(
        tone ? `.meter.${tone}` : '.meter',
        { 'aria-hidden': 'true' },
        vars(h('i'), { '--v': `${Math.round((row.spent / row.limit) * 100)}%` }),
        vars(h('b'), { '--at': `${Math.round(row.pace * 100)}%` }),
      );
      return h(
        'button.limits-row',
        { type: 'button', 'data-key': row.category, 'data-go': `limits-row/${row.category}`, 'aria-pressed': String(row.category === sel), onclick: () => pick(row.category) },
        h(
          '.top',
          h('b.name', row.name),
          h(
            tone ? `span.left.${tone}` : 'span.left',
            row.state !== 'ok' && h(`span.flag.${tone}`, flagWords[row.state]),
            leftText(row),
          ),
        ),
        h('.sub', h('span', spentText(row)), h('span', `of ${money(row.limit)} ${period(row.every)}`)),
        meter,
      );
    }

    const drawUnset = (category) =>
      h(
        'button.limits-row',
        { type: 'button', 'data-key': category.id, 'data-go': `limits-row/${category.id}`, 'aria-pressed': String(category.id === sel), onclick: () => pick(category.id) },
        h('.top', h('b.name', category.name), h('span.left.add', 'Set a limit')),
        h('.sub', h('span', category.spent > 0 ? `${money(category.spent)} spent this month` : 'Nothing spent this month')),
      );

    function pick(id) {
      if (id === sel) return;
      save();
      sel = id;
      draw();
    }

    const chosenRow = () => list.querySelector('[aria-pressed="true"]');

    function draw() {
      const first = !list.querySelector('.limits-row');
      const parts = () => [body, ...list.children, ...(first ? card.children : [])];
      budget.keepFocus([card, list], chosenRow, () => {
        swap(parts, () => redraw(first), card.closest('.deck-card'));
        const offer = !!rowOf(sel);
        // Folded only now, so that the card's edge has been sent to where it ends up.
        if (!first && offer !== offered) {
          removal.hidden = !offered;
          fold(removal, offer);
        }
        offered = offer;
      });
    }

    function redraw(first) {
      const held = removal.contains(document.activeElement);
      drawCard();
      // A fold still under way would be measured part way.
      removal.getAnimations().forEach((motion) => motion.cancel());
      removal.classList.remove('folding');
      removal.hidden = !rowOf(sel);
      list.replaceChildren(
        h(
          '.limits-key',
          { 'data-key': 'key' },
          h('span', h('i.tick'), 'even pace today'),
          h('span', h('i.swatch.caution'), '80% or more'),
          h('span', h('i.swatch.problem'), 'over'),
        ),
        ...page.rows.map(drawRow),
        ...page.unset.map(drawUnset),
      );
      // Drawing the card again moves the button, which takes the focus from it; one going away passes it on.
      if (held) (rowOf(sel) ? removal.firstElementChild : chosenRow()).focus({ preventScroll: true });
    }

    async function load() {
      try {
        take(await api('GET', '/api/limits'));
        if (!chosen()) {
          card.replaceChildren(h('.deck-head', h('b', 'Limits')));
          list.replaceChildren(h('p', 'There are no spending categories to limit yet.'));
          return;
        }
        draw();
      } catch (failure) {
        card.replaceChildren(h('.deck-head', h('b', 'Limits')));
        list.replaceChildren(
          h('.none', h('h3', 'This didn’t load'), words(failure), h('button.btn', { onclick: load }, h('span', 'Try again'))),
        );
      }
    }
    load();

    return budget.screen({ title: 'Limits', card, body });
  });
}
