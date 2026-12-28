'use strict';
// Limits: what each spending category may take, shared by the household, each for a week or a month.
{
  const { h, vars, icons, api, words, wholeCash, parseAmount, writeNumber, currencySymbol, day, weekday, ordinal, toast, shake, swap, unfold, catIcon } = kit;

  const text = (failure) =>
    failure.code === 'bad-request' && failure.field === 'amount' ? 'That amount can’t be used. Try another one.' : words(failure);
  const meterTone = { caution: 'caution', over: 'problem' };
  const per = { week: 'a week', month: 'a month' };
  const during = { week: 'this week', month: 'this month' };
  const CLEARED = 'What was typed in other rows was cleared, as the currency changed';

  budget.register('limits', (p) => {
    let page = null;
    let open = null; // the row being edited: { id, li, box, form }
    let saving = 0; // the saves that are out
    const out = new Map(); // category id -> the fields of a save or a removal that is out
    // The requests that answer with the limits, numbered as they are sent.
    let sent = 0;
    let latest = 0;
    const typed = new Map(); // category id -> { text, every } typed and not saved, kept while the page is open
    // Leaving asks first while a form on the page is marked. A row's fields go with the row when it closes, so
    // the mark is on a form of its own.
    const unsaved = h('form', { hidden: true });
    const mark = () => unsaved.toggleAttribute('data-changed', typed.size > 0);

    const card = h('.lim-card');
    const list = h('.lim-list');

    // Escape closes what is open under a row, and not the page.
    list.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || !open) return;
      e.preventDefault();
      e.stopPropagation();
      // Cancelling would forget what a save that is out may still give back.
      if (!out.has(open.id)) open.box.querySelector('.cancel').click();
    });

    const unit = () => 10 ** page.currency.decimals;
    // What one unit of the bank's currency is in the person's.
    const rate = () => page.rate?.rate || 1;
    const money = (amount) => wholeCash(amount, page.currency);
    const inBank = (amount) => wholeCash(amount, page.rate.from);
    const rowOf = (id) => page.rows.find((row) => row.category === id);
    const categoryOf = (id) => rowOf(id) || page.unset.find((c) => c.id === id);

    // 1, 2 or 5 and noughts, nearest to n.
    function round(n) {
      const size = 10 ** Math.floor(Math.log10(n));
      const lead = n / size;
      return (lead < 1.5 ? 1 : lead < 3.5 ? 2 : lead < 7.5 ? 5 : 10) * size;
    }
    // What − and + move by: about ten of the bank's currency.
    const step = () => Math.max(1, round(10 * rate())) * unit();

    const shortDay = (date) => day(date, { day: 'numeric', month: 'short' });
    const endOf = (row) => (row.every === 'week' ? weekday(row.last) : `the ${ordinal(Number(row.last.slice(8)))}`);
    const cut = (row) => row.left == null; // the person sees only a part of what was spent
    // limit is another amount to hold the spending against, as one being typed.
    function pace(row, limit = row.limit) {
      if (cut(row)) return '';
      if (row.early) return 'Too early to tell where this lands.';
      const rough = Math.max(1, 10 ** Math.floor(Math.log10(rate()))) * unit();
      const gap = Math.round(Math.abs(row.forecast - limit) / rough) * rough;
      return gap
        ? `At this pace, about ${money(gap)} ${row.forecast > limit ? 'over' : 'to spare'} by ${endOf(row)}.`
        : `On course to land right on the limit by ${endOf(row)}.`;
    }

    // The account's figure beside "left" or "over". Added up at today's rate it can fall on the other side of the
    // limit than the person's, and then says nothing.
    const ownLeft = (row) => (row.own && row.own.left < 0 === row.left < 0 ? Math.abs(row.own.left) : null);

    // How much of what was spent the limit allowed, and how many limits it comes to. None of a limit of 0.
    const share = (row) => Math.round((row.limit / row.spent) * 100);
    const times = (row) => (row.limit ? row.spent / row.limit : 0);
    const timesOver = (row) => {
      const n = Math.round(times(row) * 10) / 10;
      return `${n >= 10 ? Math.round(n) : n}× the limit`;
    };

    // ---- the card: the limit that needs a look first

    function drawCard() {
      // anything spent over a limit of 0 is the furthest over
      const rank = (row) => (row.limit || row.spent <= 0 ? times(row) : Number.MAX_VALUE);
      const first = page.rows.filter((row) => !cut(row)).sort((a, b) => rank(b) - rank(a))[0];
      if (!first) {
        card.replaceChildren(
          h('.deck-fig', h('p.lim-say', page.rows.length ? 'Shared by the household' : 'No limits yet')),
        );
        return;
      }
      const over = first.left < 0;
      card.replaceChildren(
        h('.deck-head', h('b', first.name)),
        h(
          '.deck-fig',
          h('.lim-fig', h('span.fig', money(Math.abs(first.left))), ownLeft(first) != null && h('small', inBank(ownLeft(first)))),
          h('.what', `${over ? 'over the' : 'left of'} ${money(first.limit)} ${during[first.every]}`),
          vars(h(`.sw-limit${over ? '.over' : ''}`, { 'aria-hidden': 'true' }, h('i'), h('i')), { '--v': `${over ? share(first) : Math.round(times(first) * 100)}%` }),
          h('p', pace(first)),
        ),
      );
    }

    // ---- the list

    function drawRow(row) {
      const tone = meterTone[row.state] || '';
      const used = Math.round(times(row) * 100);
      const since = row.since ? `since ${shortDay(row.since)}` : during[row.every];
      const left = cut(row)
        ? `${money(row.spent)} spent`
        : row.left < 0
          ? `${money(-row.left)} over`
          : `${money(row.left)} left`;
      const own = cut(row) ? row.own?.spent : ownLeft(row);
      return item(row.category, row.icon, [
        h(
          'span.lim-line',
          h('b', row.name, row.state === 'caution' && h('span.flag.caution', `${used}% used`), row.left < 0 && used >= 150 && h('span.flag.problem', timesOver(row))),
          h(tone ? `span.left.${tone}` : 'span.left', left),
        ),
        h(
          'span.lim-line.sub',
          h('span', cut(row) ? `${since}, of ${money(row.limit)} ${per[row.every]}` : `${money(row.spent)} of ${money(row.limit)} ${since}`),
          own != null && h('span', inBank(own)),
        ),
        // Part of the spending against the whole limit would look like room that may not be there.
        !cut(row) &&
          h(
            tone ? `span.meter.${tone}` : 'span.meter',
            { 'aria-hidden': 'true' },
            // Over it, the bar is all that was spent, and what is past the limit stands apart from what was within it.
            row.left < 0
              ? [vars(h('i.within'), { '--v': `${share(row)}%` }), vars(h('i.past'), { '--from': `${share(row)}%` })]
              : [vars(h('i'), { '--v': `${used}%` }), vars(h('b'), { '--at': `${Math.round(row.pace * 100)}%` })],
          ),
      ]);
    }

    const drawUnset = (c) =>
      item(c.id, c.icon, [
        h('span.lim-line', h('b', c.name), h(c.spent ? 'span.left' : 'span.left.none-yet', money(c.spent))),
        h('span.lim-line.sub', h('span.add', 'Set a limit'), c.own && c.spent ? h('span', inBank(c.own.spent)) : null),
      ]);

    function item(id, icon, lines) {
      const li = h(
        'li.lim',
        { 'data-key': id },
        h(
          'button.lim-row',
          { type: 'button', 'data-go': `limits-row/${id}`, 'aria-expanded': 'false', onclick: () => toggle(id, li) },
          h('span.reg-icon', catIcon(icon)),
          h('span.lim-text', lines),
        ),
      );
      return li;
    }

    const heading = (key, words, end) => h('li.lim-head', { 'data-key': key }, h('h2', words), end && h('span', end));

    function draw() {
      open = null;
      drawCard();
      const since = page.unset[0]?.since;
      list.replaceChildren(
        h(
          'ul',
          page.rows.length > 0 && heading('set', 'For the household', page.rows.some((row) => !cut(row) && row.left >= 0) && [h('i.lim-tick'), 'even pace today']),
          page.rows.map(drawRow),
          page.unset.length > 0 && heading('unset', 'No limit', since ? `spent since ${shortDay(since)}` : 'spent this month'),
          page.unset.map(drawUnset),
        ),
      );
    }
    // Asks for the limits. An answer overtaken by a later request's may lack its change, or undo it, so the
    // list is read again instead.
    async function ask(method, path, body) {
      const mine = ++sent;
      const answer = await api(method, path, body);
      if (mine < latest) return ask('GET', '/api/limits').catch(() => page);
      latest = mine;
      return answer;
    }
    // What the server answered, drawn over what was there: a row that got or lost its limit glides to its place.
    // Gives whether amounts typed under other rows had to go.
    function take(answer, id) {
      // Digits typed in one currency are another amount in the next.
      const gone = answer.currency.code === page.currency.code ? [] : [...typed.keys()].filter((key) => key !== id);
      for (const key of gone) typed.delete(key);
      mark();
      const parts = () => list.querySelectorAll('li');
      // A row other than the one just saved stays open over the new figures.
      const other = open && open.id !== id ? open.id : null;
      // A field being typed in is drawn again with its row, and takes the focus back where it was.
      const was = other !== null && open.box.querySelector('input');
      const at = was === document.activeElement && [was.selectionStart, was.selectionEnd];
      budget.keepFocus([list], () => list.querySelector(`[data-go="limits-row/${other ?? id}"]`), () =>
        swap(() => [...parts()], () => {
          page = answer;
          draw();
          // The row that changes its place glides over the others.
          list.querySelector(`[data-go="limits-row/${id}"]`)?.closest('li').classList.add('moving');
          if (other !== null) attach(other);
        }, card.closest('.deck-card')),
      );
      const field = at && open?.box.querySelector('input');
      if (field) {
        field.focus({ preventScroll: true });
        field.setSelectionRange(...at);
      }
      return gone.length > 0;
    }

    // Puts the fields under the category's row, without the movement of opening it.
    function attach(id, said) {
      const row = list.querySelector(`[data-go="limits-row/${id}"]`);
      if (!row) return null;
      const li = row.closest('li');
      // While its save is out a row has the fields it was left with, so that the answer lands on what is on show.
      const box = out.get(id) || h('.lim-fold', { id: 'limit-edit' }, editor(id, said));
      li.append(box);
      li.classList.add('open');
      row.setAttribute('aria-expanded', 'true');
      open = { id, li, row, box };
      return box;
    }

    // ---- one limit, changed under its row

    function toggle(id, li) {
      const was = open;
      if (was) {
        open = null;
        was.row.setAttribute('aria-expanded', 'false');
        was.li.classList.remove('open');
        unfold(was.box, false).then((shut) => shut && was.box.remove());
        if (was.id === id) return;
      }
      li.querySelector('.lim-fold')?.remove();
      const box = attach(id);
      box.hidden = true;
      unfold(box, true, li);
      const input = box.querySelector('input');
      // A keyboard coming up over an amount already filled in would hide more than it helps.
      if (!input.value || matchMedia('(hover: hover)').matches) {
        input.focus({ preventScroll: true });
        input.select();
      }
    }

    // said is why the last save was not taken, when the fields are drawn again after one.
    function editor(id, said) {
      const row = rowOf(id);
      const c = categoryOf(id);
      const kept = typed.get(id);
      // What a new limit starts from: what is usually spent, rounded up to a step.
      const guess = (every) => (c.usual?.[every] ? Math.ceil(c.usual[every] / step()) * step() : 0);
      let every = kept?.every || row?.every || 'month';
      let hand = !!kept; // whether the amount is the person's own, and no longer the guess
      const symbol = currencySymbol(page.currency.code) || page.currency.code;

      const written = (amount) => (amount ? writeNumber(amount / unit(), page.currency.decimals, { grouped: true }) : '');
      const input = h('input', {
        type: 'text',
        name: 'amount',
        inputmode: page.currency.decimals ? 'decimal' : 'numeric',
        enterkeyhint: 'done',
        autocomplete: 'off',
        placeholder: '0',
        'aria-label': `Limit for ${c.name}, in ${kit.currencyName(page.currency.code)}`,
        oninput: () => changed(),
      });
      input.value = kept ? kept.text : written(row ? row.limit : guess(every));
      const amount = () => parseAmount(input.value, page.currency.decimals) || 0;
      const own = h('small.lim-own');
      const note = h('p.lim-note', { 'aria-live': 'polite' });
      const wrong = h('small.wrong', { role: 'alert', hidden: true });
      const verb = row ? 'Save' : 'Set limit';
      const label = h('span', verb);
      const save = h('button.btn.main', { type: 'submit' }, label, icons.tick());

      const same = () => row && every === row.every && amount() === row.limit;
      function show() {
        own.textContent = page.rate?.rate && amount() ? inBank(Math.round((amount() / unit() / rate()) * 10 ** page.rate.from.decimals)) : '';
        note.textContent = row && every === row.every && amount() ? pace(row, amount()) : c.usual?.[every] ? `Usually ${money(c.usual[every])} ${per[every]}` : '';
        note.hidden = !note.textContent;
        // A suggestion stays quiet until the person takes it up.
        input.classList.toggle('guess', !hand && !row);
        // A long figure has no room beside it for the account's.
        fields.classList.toggle('long', input.value.length + own.textContent.length > 16);
        lower.disabled = amount() <= step();
        save.disabled = !amount() || same();
        for (const button of segment.children) button.setAttribute('aria-pressed', String(button.value === every));
        if (hand && !same()) typed.set(id, { text: input.value, every });
        else typed.delete(id);
        mark();
      }
      function changed() {
        hand = true;
        wrong.hidden = true;
        label.textContent = verb;
        show();
      }
      // Goes to the next whole step, so that an uneven amount becomes an even one.
      function nudge(by) {
        const at = amount() / step();
        input.value = written((by > 0 ? Math.floor(at + 1) : Math.ceil(at - 1)) * step());
        changed();
      }
      const lower = h('button', { type: 'button', 'aria-label': `Lower by ${money(step())}`, onclick: () => nudge(-1) }, '−');
      const raise = h('button', { type: 'button', 'aria-label': `Raise by ${money(step())}`, onclick: () => nudge(1) }, '+');
      const choose = (value, words) =>
        h(
          'button',
          {
            type: 'button',
            value,
            onclick: () => {
              every = value;
              if (!hand && !row) input.value = written(guess(every));
              else hand = true;
              wrong.hidden = true;
              show();
            },
          },
          words,
        );
      const segment = h('.segment', choose('week', 'Each week'), choose('month', 'Each month'));

      // The focus went as the form went inert. It goes back to what was pressed, unless it has moved on since.
      const refocus = (within, method) => {
        if (document.activeElement === document.body)
          within.querySelector(method === 'PUT' ? '[type=submit]' : '.catdel')?.focus({ preventScroll: true });
      };

      async function send(method, body, done) {
        form.inert = true;
        out.set(id, form.parentElement);
        label.textContent = method === 'PUT' ? 'Saving…' : label.textContent;
        let counted = method === 'PUT';
        if (counted) {
          saving++;
          p.isSaving = Date.now();
        }
        // A failure after the answer comes through here a second time.
        const settled = () => {
          out.delete(id);
          if (counted && !--saving) p.isSaving = false;
          counted = false;
        };
        try {
          const answer = await ask(method, `/api/limits/${id}`, body);
          typed.delete(id);
          mark();
          settled();
          const cleared = take(answer, id);
          if (!saving) budget.saveDone();
          // The fields went with the focus; it goes back to the row they stood under, unless another is open.
          if (!open) list.querySelector(`[data-go="limits-row/${id}"]`)?.focus({ preventScroll: true });
          done(cleared ? `. ${CLEARED}` : '');
        } catch (failure) {
          settled();
          budget.saveFailed();
          const not = `${method === 'PUT' ? 'Not saved' : 'Not removed'}. ${text(failure)}`;
          if (failure.code === 'changed') return again(not, method);
          // Its row has been closed meanwhile, so nothing under it can say why.
          if (!form.isConnected) toast(not);
          form.inert = false;
          wrong.textContent = not;
          wrong.hidden = false;
          label.textContent = method === 'PUT' ? 'Try again' : verb;
          if (failure.field === 'amount') shake(input);
          else refocus(form, method);
        }
      }
      // The amounts are read in another currency than the one they were shown in, or the limit is gone: what was
      // typed stays in the field, over the figures as they now are.
      async function again(said, method) {
        const fresh = await ask('GET', '/api/limits').catch(() => null);
        if (!fresh) {
          form.inert = false;
          wrong.textContent = said;
          wrong.hidden = false;
          label.textContent = 'Try again';
          refocus(form, method);
          return;
        }
        typed.set(id, { text: input.value, every });
        // Another row opened meanwhile stays the open one.
        const elsewhere = open && open.id !== id;
        if (!elsewhere) open = null;
        const cleared = take(fresh, id);
        const box = !elsewhere && attach(id, said);
        if (box) {
          refocus(box, method);
          if (cleared) toast(CLEARED);
        } else {
          if (!categoryOf(id)) typed.delete(id);
          toast(cleared ? `${said.replace(/\.$/, '')}. ${CLEARED}` : said);
        }
        mark();
      }
      const put = (limit, currency = page.currency.code) => ({ amount: limit.amount, every: limit.every, currency });

      function remove() {
        // The figure shown is rounded, so what is stored is what goes back.
        const before = { amount: row.own ? row.own.limit : row.limit, every: row.every };
        const currency = row.own ? page.rate.from.code : page.currency.code;
        send('DELETE', undefined, (cleared) =>
          toast(`${c.name} has no limit now${cleared}`, true, {
            label: 'Undo',
            act: async () => {
              try {
                if (take(await ask('PUT', `/api/limits/${id}`, put(before, currency)), id)) toast(CLEARED);
              } catch (failure) {
                toast(`Not put back. ${text(failure)}`);
              }
            },
          }),
        );
      }

      const fields = h('.lim-amount', lower, vars(h('span.money', h('span.unit', symbol), input, own), { '--unit': symbol.length }), raise);
      const form = h(
        'form.lim-edit',
        { novalidate: true },
        fields,
        segment,
        note,
        wrong,
        h(
          '.catacts',
          row && h('button.quiet.catdel', { type: 'button', onclick: remove }, 'Remove'),
          h('button.quiet.cancel', { type: 'button', onclick: cancel }, 'Cancel'),
          save,
        ),
      );
      function cancel() {
        const { li, row: button } = open;
        typed.delete(id);
        mark();
        toggle(id, li);
        button.focus({ preventScroll: true });
      }
      form.addEventListener('submit', (e) => {
        e.preventDefault();
        if (save.disabled || form.inert) return;
        const limit = { amount: amount(), every };
        document.activeElement?.blur();
        // The row may be gone by now: the limit removed meanwhile, or the list not read again.
        send('PUT', put(limit), (cleared) => rowOf(id) && toast(`${c.name}: ${money(rowOf(id).limit)} ${per[limit.every]}${cleared}`, true));
      });
      show();
      if (said) {
        wrong.textContent = said;
        wrong.hidden = false;
        label.textContent = 'Try again';
      }
      return form;
    }

    async function load() {
      try {
        page = await api('GET', '/api/limits');
        if (!page.rows.length && !page.unset.length) {
          card.replaceChildren(h('.deck-head', h('b', 'No limits yet')));
          list.replaceChildren(h('p', 'There are no spending categories to limit yet.'));
          return;
        }
        // The card grows to its figures, and the list goes along.
        swap(() => [list, ...list.children, ...card.children], draw, card.closest('.deck-card'));
      } catch (failure) {
        card.replaceChildren();
        list.replaceChildren(kit.didNotLoad(failure, load));
      }
    }
    load();

    return budget.screen({ title: 'Limits', look: '.sw', card, body: [list, unsaved] });
  });
}
