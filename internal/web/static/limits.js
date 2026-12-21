'use strict';
// Limits: what each spending category may take, shared by the household, each for a week or a month.
{
  const { h, vars, api, words, wholeCash, day, weekday, ordinal, toast } = kit;

  const STEP = 10; // whole units of the currency
  const SAVE_AFTER = 500;
  const text = (failure) =>
    failure.code === 'bad-request' && failure.field === 'every' ? 'Choose each week or each month.' : words(failure);
  const unit = (page) => 10 ** page.currency.decimals;
  const meterTone = { caution: 'caution', over: 'problem' };
  const flagWords = { caution: '80% used', over: 'Over the limit' };

  budget.register('limits', () => {
    let page = null;
    let sel = 0; // the category chosen, set or not
    let draft = null; // { amount, every } the chosen category is being changed to, until it is saved
    let timer = 0;
    let saving = false;
    let wrong = '';

    const card = h('.limits-card');
    const list = h('.limits-list');
    const body = h('div', list);

    const rowOf = (id) => page.rows.find((row) => row.category === id);
    const chosen = () => rowOf(sel) || page.unset.find((c) => c.id === sel);

    function take(answer) {
      page = answer;
      if (!chosen()) sel = page.rows[0]?.category || page.unset[0]?.id || 0;
    }

    const money = (amount) => wholeCash(amount, page.currency);
    const period = (every) => (every === 'week' ? 'a week' : 'a month');
    const thisPeriod = (every) => (every === 'week' ? 'this week' : 'this month');
    const endOf = (row) => (row.every === 'week' ? weekday(row.last) : `the ${ordinal(Number(row.last.slice(8)))}`);
    const spentText = (row) =>
      row.since
        ? `${money(row.spent)} spent since ${day(row.since, { day: 'numeric', month: 'short' })}`
        : `${money(row.spent)} spent ${thisPeriod(row.every)}`;
    const leftText = (row) => (row.left < 0 ? `${money(-row.left)} over` : `${money(row.left)} left`);

    // ---- saving

    async function send(method, path, body) {
      try {
        take(await api(method, path, body));
        wrong = '';
      } catch (failure) {
        wrong = text(failure);
        if (failure.field !== 'amount' && failure.field !== 'every') toast(`Not saved. ${wrong}`);
      }
    }

    async function save() {
      clearTimeout(timer);
      if (saving || !draft) return;
      saving = true;
      const sent = draft;
      await send('PUT', `/api/limits/${sel}`, { amount: sent.amount, every: sent.every });
      saving = false;
      // A tap that came while this was on its way is saved as well; a refused one stays for the person to see.
      if (draft === sent) draft = wrong ? draft : null;
      else if (!wrong) return save();
      draw();
    }
    const later = () => {
      clearTimeout(timer);
      timer = setTimeout(save, SAVE_AFTER);
    };

    function nudge(by) {
      const row = rowOf(sel);
      const now = draft || (row && { amount: row.limit, every: row.every }) || { amount: 0, every: 'month' };
      draft = { ...now, amount: Math.max(0, now.amount + by * STEP * unit(page)) };
      wrong = '';
      if (draft.amount === 0) draft = null;
      else later();
      draw();
    }

    function every(choice) {
      const row = rowOf(sel);
      if (!row && !draft) {
        draft = { amount: 0, every: choice };
        return draw();
      }
      draft = { amount: draft ? draft.amount : row.limit, every: choice };
      wrong = '';
      later();
      draw();
    }

    async function remove() {
      clearTimeout(timer);
      draft = null;
      await send('DELETE', `/api/limits/${sel}`);
      draw();
    }

    // ---- drawing

    function drawCard() {
      const row = rowOf(sel);
      const name = (row || chosen()).name;
      const now = draft || (row && { amount: row.limit, every: row.every }) || { amount: 0, every: 'month' };
      const set = now.amount > 0;
      const lead = row && !draft && row;
      const fig = lead ? money(Math.abs(row.left)) : '—';
      const what = lead
        ? `${row.left < 0 ? 'over the' : 'left of'} ${money(row.limit)} ${thisPeriod(row.every)}`
        : set
          ? 'Saving…'
          : 'No limit yet';
      const pace = lead
        ? `At this pace, about ${money(Math.abs(row.forecast - row.limit))} ${row.over ? 'over' : 'to spare'} by ${endOf(row)}.`
        : 'Choose how often, then raise it with + to set a limit.';
      const pick = (choice, label) =>
        h('button', { type: 'button', 'aria-pressed': String(now.every === choice), onclick: () => every(choice) }, label);
      const output = h('output', { 'aria-live': 'polite' }, set ? money(now.amount) : 'None');
      const flags = wrong ? [h('small.limits-wrong', { role: 'alert' }, wrong)] : [];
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
              'aria-label': `Lower the limit by ${STEP}`,
              disabled: !set,
              onclick: () => nudge(-1),
            }, '−'),
            output,
            h('button', { type: 'button', 'aria-label': `Raise the limit by ${STEP}`, onclick: () => nudge(1) }, '+'),
          ),
          ...flags,
          row && h('button.limits-remove', { type: 'button', onclick: remove }, 'Remove this limit'),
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
        { type: 'button', 'aria-pressed': String(row.category === sel), onclick: () => pick(row.category) },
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
        { type: 'button', 'aria-pressed': String(category.id === sel), onclick: () => pick(category.id) },
        h('.top', h('b.name', category.name), h('span.left.add', 'Set a limit')),
      );

    function pick(id) {
      if (id === sel) return;
      save();
      sel = id;
      draft = null;
      wrong = '';
      draw();
    }

    function draw() {
      drawCard();
      list.replaceChildren(
        h(
          '.limits-key',
          h('span', h('i.tick'), 'even pace today'),
          h('span', h('i.dot.caution'), '80% or more'),
          h('span', h('i.dot.problem'), 'over'),
        ),
        ...page.rows.map(drawRow),
        ...page.unset.map(drawUnset),
      );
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
