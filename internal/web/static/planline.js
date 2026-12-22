'use strict';
// One line of the Plan: adding or changing it, and saying what was paid this month.
{
  const { h, icons, api, words, field, select, day, yearOf, cash, parseAmount, writeNumber, ordinal, WEEKDAYS, toast } = kit;
  const { decimalsOf, currencyName, didNotLoad } = kit;

  const EVERY = [
    ['week', 'Every week'],
    ['2weeks', 'Every 2 weeks'],
    ['4weeks', 'Every 4 weeks'],
    ['month', 'Every month'],
    ['3months', 'Every 3 months'],
    ['year', 'Every year'],
    ['once', 'Just once'],
  ];
  // The choice of the account a line has when the person can't see it.
  const GONE = 'gone';
  const inAMonth = (every) => every === '3months' || every === 'year' || every === 'once';
  const counted = (every) => every === '2weeks' || every === '4weeks';

  const currencyOf = (code) => ({ code, decimals: decimalsOf(code) });
  const typedAmount = (amount, code) => {
    const { decimals } = currencyOf(code);
    return writeNumber(amount / 10 ** decimals, decimals);
  };

  const monthOf = (date, today) => day(date, { month: 'long', ...yearOf(date, today) });
  const addMonths = (first, n) => {
    const at = new Date(`${first}T00:00:00Z`);
    at.setUTCMonth(at.getUTCMonth() + n);
    return at.toISOString().slice(0, 10);
  };

  function control(label, attributes) {
    return field(label, h('input', { autocomplete: 'off', ...attributes }));
  }

  function dateField(label, attributes) {
    const input = h('input', { type: 'date', ...attributes });
    const shown = h('span.shown');
    const paint = () => {
      shown.textContent = input.value
        ? day(input.value, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' })
        : 'Choose a day';
      shown.classList.toggle('blank', !input.value);
    };
    input.addEventListener('input', paint);
    paint();
    return h('.field.tall', h('label', h('b', label), h('span.date', shown, icons.calendar(), input)));
  }

  // A message under a field, put in when it is left wrong. The app's own listener takes it out at the first key.
  function need(box, wrong, message, now) {
    const note = h('small.wrong', { role: 'alert' }, message);
    const say = () => wrong() && !note.isConnected && box.append(note);
    box.querySelector('input').addEventListener('blur', say);
    if (now) say();
    return say;
  }

  // The line's form. plan is the person's own month, accounts those they see; line is absent for a new one.
  function formFor(p, plan, accounts, line) {
    const today = plan.today;
    const thisMonth = `${today.slice(0, 8)}01`;
    const own = plan.currency.code;
    const sections = plan.lines.filter((l) => !l.incoming && l.section);

    // The account most of the plan goes through, else one that counts.
    const times = (a) => plan.lines.filter((l) => !l.by_hand && l.account?.id === a.id).length;
    const usual = [...accounts].sort((a, b) => times(b) - times(a) || b.counts - a.counts)[0]?.id || '';
    // An account that can't be seen has no id here: the line is told to keep the one it has.
    const gone = !!line?.account_gone && !line.by_hand;
    const first = gone ? GONE : line ? (line.by_hand ? '' : line.account?.id || '') : usual;

    const d = {
      incoming: !!line?.incoming,
      name: line?.name || '',
      amount: line ? typedAmount(line.amount, line.currency) : '',
      varies: !!line?.varies,
      every: line?.every || 'month',
      weekday: line?.weekday || 1,
      monthday: line?.monthday || 1,
      start: line?.start || '',
      // Money in has no section, so one switched to money out starts under what "Goes under" shows.
      section: line && !line.incoming ? line.section : sections[0]?.section || '',
      group: line?.group || '',
      account: first,
      adding: null,
      picked: false,
      fresh: '',
    };
    const chosen = () => accounts.find((a) => a.id === d.account);
    const currency = () => {
      const code = chosen()?.currency;
      if (code && code !== 'XXX') return code;
      // With no currency of the person's own yet, a line keeps the one it has.
      return (line && d.account === first ? line.currency : own) || line?.currency || '';
    };
    const cents = () => parseAmount(d.amount, currencyOf(currency()).decimals);

    // A name typed again for what there already is means that one.
    const match = (typed, names) => names.find((n) => n.toLowerCase() === typed.trim().toLowerCase()) || typed.trim();
    const place = () => {
      if (d.incoming) return { section: '', group: '' };
      const fresh = d.fresh.trim();
      // The line's own names are left out, so that their capitals can be put right.
      const others = sections.filter((l) => l.id !== line?.id);
      if (d.adding === 'section' && fresh) return { section: match(fresh, others.map((l) => l.section)), group: '' };
      if (d.adding === 'group' && fresh) {
        const groups = others.filter((l) => l.section === d.section && l.group).map((l) => l.group);
        return { section: d.section, group: match(fresh, groups) };
      }
      return { section: d.section, group: d.group };
    };
    const body = () => {
      const asWas = line && d.account === first;
      return {
        incoming: d.incoming,
        name: d.name.trim(),
        amount: cents(),
        currency: currency(),
        varies: d.varies,
        every: d.every,
        weekday: d.every === 'week' ? d.weekday : 0,
        monthday: d.every === 'month' ? d.monthday : 0,
        start: counted(d.every) || inAMonth(d.every) ? d.start : '',
        ...place(),
        account: asWas ? line.account?.id || '' : d.account,
        by_hand: asWas ? line.by_hand : !d.account,
        ...(asWas && line.account_gone && { keep_account: true }),
      };
    };
    const filled = () => !!d.name.trim() && !!currency() && cents() > 0 && (!counted(d.every) || !!d.start);
    const valid = () => filled() && (d.incoming || !d.adding || !!d.fresh.trim());

    const act = h(
      'button.btn.main.wide',
      { form: 'pl-form', disabled: true },
      h('span', line ? 'Save' : 'Add it'),
      icons.tick(),
    );
    const form = budget.saving(p, act, {
      id: 'pl-form',
      check: valid,
      save: () =>
        line ? api('PUT', `/api/plan/lines/${line.id}`, body()) : api('POST', '/api/plan/lines', [body()]),
    });
    const fields = h('div');
    let was = '';
    let sayUnnamed; // says that the new section or group has no name yet
    p.changed = () => {
      act.disabled = !valid();
      // With no section to pick, its box is there without having been chosen or left.
      if (act.disabled && filled()) sayUnnamed?.();
      form.toggleAttribute('data-changed', JSON.stringify([body(), d.amount]) !== was);
    };

    const redraw = () => {
      const focused = form.contains(document.activeElement) && document.activeElement.name;
      fields.replaceChildren(...parts().filter(Boolean));
      p.changed();
      if (focused) form.querySelector(`[name="${focused}"]`)?.focus({ preventScroll: true });
    };

    function onField() {
      if (d.every === 'week') {
        const options = WEEKDAYS.map((name, i) => [i + 1, name]);
        return field('On', select({ name: 'on', onchange: (e) => (d.weekday = +e.target.value) }, options, d.weekday));
      }
      if (d.every === 'month') {
        const options = Array.from({ length: 30 }, (_, i) => [i + 1, `The ${ordinal(i + 1)}`]);
        options.push([31, 'The last day']);
        return field('On', select({ name: 'on', onchange: (e) => (d.monthday = +e.target.value) }, options, d.monthday));
      }
      if (counted(d.every)) {
        return dateField('Starting', { name: 'on', value: d.start, oninput: (e) => (d.start = e.target.value) });
      }
      const months = Array.from({ length: 12 }, (_, i) => addMonths(thisMonth, i));
      let options = months.map((date) => [date, monthOf(date, today)]);
      if (d.every === 'year') {
        // Only the month matters from year to year, so the start it has stands for its month.
        options = months
          .map((date) => (date.slice(5, 7) === d.start.slice(5, 7) ? d.start : date))
          .sort((a, b) => a.slice(5).localeCompare(b.slice(5)))
          .map((date) => [date, day(date, { month: 'long' })]);
      } else if (!months.includes(d.start)) {
        options.unshift([d.start, day(d.start, { month: 'long', year: 'numeric' })]);
      }
      return field(
        d.every === '3months' ? 'Starting' : 'In',
        select({ name: 'on', onchange: (e) => (d.start = e.target.value) }, options, d.start),
      );
    }

    function setEvery(every) {
      d.every = every;
      if (every === line?.every) d.start = line.start;
      else d.start = inAMonth(every) ? thisMonth : '';
      redraw();
    }

    function under() {
      const places = [];
      for (const { section } of sections) {
        if (places.some((x) => x.section === section)) continue;
        places.push({ section, group: '' });
        for (const l of sections) {
          if (l.section !== section || !l.group) continue;
          if (!places.some((x) => x.section === section && x.group === l.group)) places.push({ section, group: l.group });
        }
      }
      if (line && !line.incoming && !line.section) places.unshift({ section: '', group: '' });
      if (!places.length) d.adding = 'section';
      const options = places.map((x, i) => [i, x.group ? `${x.section}, in ${x.group}` : x.section || 'Money out']);
      if (d.section) options.push(['group', `A new group in ${d.section}…`]);
      options.push(['section', 'A new section…']);
      const now = d.adding || places.findIndex((x) => x.section === d.section && x.group === d.group);
      const pick = (e) => {
        const to = places[e.target.value];
        d.adding = to ? null : e.target.value;
        d.fresh = '';
        d.picked = !to;
        if (to) Object.assign(d, to);
        redraw();
      };
      const names = (list) => [...new Set(list.filter(Boolean))].map((value) => h('option', { value }));
      const typing = (label, list, items, hint) => {
        const box = control(label, {
          type: 'text',
          name: 'fresh',
          maxlength: 60,
          list,
          value: d.fresh,
          oninput: (e) => (d.fresh = e.target.value),
        });
        box.append(h('datalist', { id: list }, names(items)));
        if (hint) box.append(h('span.hint', hint));
        // Chosen just now, it says at once why the button is off.
        sayUnnamed = need(box, () => !d.fresh.trim(), `${label}.`, d.picked);
        return box;
      };
      return [
        places.length > 0 && field('Goes under', select({ name: 'under', onchange: pick }, options, now)),
        d.adding === 'section' &&
          typing(
            'Name the section',
            'pl-sections',
            sections.map((l) => l.section),
            'Sections are yours: make as many as you like, or just one.',
          ),
        d.adding === 'group' &&
          typing(
            `Name the group in ${d.section}`,
            'pl-groups',
            sections.map((l) => l.group),
          ),
      ];
    }

    function accountField() {
      const twice = (a) => accounts.some((b) => b !== a && b.name === a.name);
      const options = accounts.map((a) => [a.id, twice(a) && a.ending ? `${a.name} ending ${a.ending}` : a.name]);
      if (gone) options.unshift([GONE, 'The one it has, which you can’t see']);
      options.push(['', 'None of these: I tick it off myself']);
      const hint =
        d.account === GONE
          ? 'The account it went through can’t be seen any more. Pick another, or tick it off yourself.'
          : d.account
            ? 'The app looks for it there and ticks it off.'
            : 'You tick it off yourself.';
      const pick = (e) => {
        d.account = e.target.value;
        redraw();
      };
      return field(d.incoming ? 'Comes into' : 'Leaves', select({ name: 'account', onchange: pick }, options, d.account), hint);
    }

    function parts() {
      const unit = currencyName(currency());
      const amount = control(unit ? `How much, in ${unit}` : 'How much', {
        type: 'text',
        name: 'amount',
        inputmode: 'decimal',
        placeholder: '0',
        value: d.amount,
        oninput: (e) => (d.amount = e.target.value),
      });
      need(amount, () => d.amount.trim() && !(cents() > 0), 'Enter an amount more than zero.', true);
      if (!currency()) {
        const or = accounts.some((a) => a.currency && a.currency !== 'XXX') ? 'pick the account it goes through, or ' : '';
        amount.append(h('span.hint', `There is no currency yet. To add a line, ${or}choose yours in Your profile, from the menu.`));
      }
      const varies = h('input.switch', {
        type: 'checkbox',
        name: 'varies',
        checked: d.varies,
        onchange: (e) => {
          d.varies = e.target.checked;
          p.changed();
        },
      });
      const often = select({ name: 'every', onchange: (e) => setEvery(e.target.value) }, EVERY, d.every);
      return [
        control('What it is', {
          type: 'text',
          name: 'name',
          maxlength: 60,
          placeholder: d.incoming ? 'Salary, child benefit, rent from a tenant' : 'Rent, gym, school fees',
          value: d.name,
          oninput: (e) => (d.name = e.target.value),
        }),
        amount,
        h(
          'label.plan-line-varies',
          h(
            'span.t',
            h('b', 'It varies'),
            h('span.hint', 'Shown with a ~, and never called over for a small change'),
          ),
          varies,
        ),
        h('.plan-line-two', field('How often', often), onField()),
        ...(d.incoming ? [] : under()),
        accountField(),
      ];
    }

    const seg = budget.segments(
      'direction',
      [
        ['out', 'Money out'],
        ['in', 'Money in'],
      ],
      d.incoming ? 'in' : 'out',
      (value) => {
        d.incoming = value === 'in';
        redraw();
      },
      'Money out or money in',
      true,
    );
    seg.classList.add('plan-line-seg');
    form.append(seg, fields, act);
    redraw();
    was = JSON.stringify([body(), d.amount]);
    p.changed();
    return form;
  }

  // ---- this month

  function monthTimes(p, first) {
    let line = first.line;
    let { today } = first.plan;
    let picking = null; // { due, payments } or { due, failure }
    let busy = false;
    const box = h('div');
    const short = (date) => day(date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(date, today) });
    const dueName = (t) => (inAMonth(line.every) ? monthOf(t.due, today) : short(t.due));
    const money = (amount) => cash(amount, currencyOf(line.currency));

    function said(t) {
      const arrived = line.incoming ? 'Arrived' : 'Paid';
      if (t.state === 'paid') {
        const what = [t.day && `${arrived} ${short(t.day)}`, t.amount !== null && money(t.amount)].filter(Boolean);
        return [what.join(', ') || arrived, t.by === 'hand' ? 'as you said' : 'found at the bank'].join(', ');
      }
      if (t.by === 'hand') return line.incoming ? 'Not arrived, as you said' : 'Not paid, as you said';
      if (t.state === 'late') return 'Late';
      if (t.state === 'unknown') {
        const since = line.not_read_since;
        return `The app can’t tell${since ? `: the account was last read ${short(since)}` : ''}`;
      }
      return line.incoming ? 'Not arrived yet' : 'Not paid yet';
    }

    async function tick(t, body) {
      if (busy) return;
      busy = true;
      try {
        await api('PUT', `/api/plan/lines/${line.id}/tick`, { due: t.due, ...body });
        picking = null;
        await budget.reread();
      } catch (failure) {
        toast(words(failure));
      }
      busy = false;
    }

    async function pick(t) {
      if (picking?.due === t.due) {
        picking = null;
        draw();
        return;
      }
      const mine = (picking = { due: t.due });
      draw();
      try {
        mine.payments = await api('GET', `/api/plan/lines/${line.id}/payments?due=${t.due}`);
      } catch (failure) {
        mine.failure = failure;
      }
      if (picking === mine) draw();
    }

    function picker(t) {
      const { payments, failure } = picking;
      if (failure) {
        const again = () => {
          picking = null;
          pick(t);
        };
        return h('.plan-line-picks', didNotLoad(failure, again));
      }
      if (!payments) return h('.plan-line-picks', h('p.hint', 'Looking…'));
      if (!payments.length) return h('.plan-line-picks', h('p.hint', 'No payment in that account fits these days.'));
      return h(
        '.plan-line-picks',
        payments.map((x) =>
          h(
            'button.row',
            { type: 'button', 'data-k': `pay ${x.id}`, onclick: () => tick(t, { paid: true, payment: x.id }) },
            h(
              'span.t',
              h('b', x.name),
              h('span.hint', short(x.day)),
              x.ticks_off && h('span.hint', `Ticks off ${x.ticks_off} now`),
            ),
            h('b', money(x.amount)),
          ),
        ),
      );
    }

    function row(t) {
      const [label, paid] =
        t.by === 'hand'
          ? ['Take back', null]
          : t.state === 'paid'
            ? [line.incoming ? 'Not arrived' : 'Not paid', false]
            : [line.incoming ? 'Arrived' : 'Paid', true];
      const button = h(
        'button.btn',
        { type: 'button', 'data-k': `tick ${t.due}`, 'aria-label': `${label}: ${dueName(t)}`, onclick: () => tick(t, { paid }) },
        h('span', label),
      );
      const which =
        line.account &&
        !line.by_hand &&
        h(
          'button.plan-line-which',
          {
            type: 'button',
            'data-k': `pick ${t.due}`,
            'aria-expanded': String(picking?.due === t.due),
            onclick: () => pick(t),
          },
          'Which payment was it?',
        );
      return h(
        '.plan-line-time',
        h('.row', h('span.t', h('b', dueName(t)), h('span.hint', said(t))), button),
        which,
        picking?.due === t.due && picker(t),
      );
    }

    function draw() {
      const focused = box.contains(document.activeElement) && document.activeElement.dataset.k;
      const parts = [['Last month', line.late_before || []], ['This month', line.times]];
      box.replaceChildren(...parts.flatMap(([title, times]) => (times.length ? [h('h2.sec', title), ...times.map(row)] : [])));
      if (focused) box.querySelector(`[data-k="${focused}"]`)?.focus({ preventScroll: true });
    }

    draw();
    return {
      el: box,
      async show(plan, now) {
        line = now;
        today = plan.today;
        const open = picking;
        if (open?.payments) {
          try {
            open.payments = await api('GET', `/api/plan/lines/${line.id}/payments?due=${open.due}`);
          } catch {
            // The list shown stays.
          }
        }
        draw();
      },
    };
  }

  function remove(p, line) {
    budget.ask({
      heading: `Take ${line.name} out of the plan?`,
      body: 'It goes for good, with what you said about its payments. The payments themselves stay at the bank.',
      yes: 'Take it out',
      no: 'Keep it',
      act: async () => {
        await api('DELETE', `/api/plan/lines/${line.id}`);
        p.gone = true;
        budget.reread();
        setTimeout(() => budget.stack.at(-1) === p && budget.pop(), 420);
      },
    });
  }

  budget.register('plan-line', (p) => {
    const body = h('div', h('p.hint', { role: 'status' }, 'Loading…'));
    const el = budget.page(p.id ? '\u00a0' : 'Add to your plan', body);
    const heading = el.querySelector('h1');

    async function load() {
      try {
        const [plan, { accounts }] = await Promise.all([api('GET', '/api/plan'), api('GET', '/api/accounts')]);
        const line = p.id ? plan.lines.find((l) => l.id === p.id) : null;
        if (p.id && !line) throw Object.assign(new Error(), { code: 'not-found' });
        if (line) heading.textContent = line.name;
        const month = line && monthTimes(p, { plan, line });
        body.replaceChildren(
          ...[
            formFor(p, plan, accounts, line),
            month?.el,
            line && h('button.acc-remove', { type: 'button', onclick: () => remove(p, line) }, 'Take it out of the plan'),
          ].filter(Boolean),
        );
        // What was typed stays: only this month's times are read again.
        p.again = month
          ? async () => {
              if (p.gone) return;
              try {
                const next = await api('GET', '/api/plan');
                const now = next.lines.find((l) => l.id === p.id);
                if (now) month.show(next, now);
              } catch {
                // What is shown stays.
              }
            }
          : null;
      } catch (failure) {
        const again = () => {
          body.replaceChildren(h('p.hint', { role: 'status' }, 'Loading…'));
          load();
        };
        body.replaceChildren(didNotLoad(failure, again));
      }
    }
    load();
    return el;
  });
}
