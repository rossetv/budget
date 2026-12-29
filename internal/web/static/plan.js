'use strict';
// A person's plan for the month, the plans shared with them, and the payments that repeat, to start one from.
{
  const { h, icons, api, words, didNotLoad, toast, wholeCash, day, yearOf, ordinal, both, face, WEEKDAYS, decimalsOf } = kit;

  // A line's amounts are in the smallest unit of its own currency, which the answer names by its code alone.
  const own = (amount, code) => wholeCash(amount, { code, decimals: decimalsOf(code) });

  const total = (lines) => lines.reduce((sum, line) => sum + (line.counts_now ?? 0), 0);
  const monthName = (date, month = 'long') => day(date, { month });
  const shortDay = (date) => day(date, { day: 'numeric', month: 'short' });
  const dueDay = (date) => `${day(date, { weekday: 'short' })} ${Number(date.slice(8))}`;
  // Every 3 months, every year and once name a month and no day.
  const inMonth = (line) => ['3months', 'year', 'once'].includes(line.every);

  function rhythm(line) {
    if (line.every === 'week') return `Every ${WEEKDAYS[line.weekday - 1]}`;
    if (line.every === '2weeks') return `Every second ${day(line.start, { weekday: 'long' })}`;
    if (line.every === '4weeks') return 'Every 4 weeks';
    if (line.every === 'month') return line.monthday >= 31 ? 'Every month-end' : `Every ${ordinal(line.monthday)}`;
    if (line.every === '3months') return 'Every 3 months';
    if (line.every === 'year') return `Every ${monthName(line.start)}`;
    return `Once, in ${monthName(line.start)}`;
  }

  // The month a line that is set aside next falls in.
  function nextMonth(line, today) {
    if (line.every !== '3months' || line.start.slice(0, 7) > today.slice(0, 7)) return line.start;
    const at = (date) => Number(date.slice(0, 4)) * 12 + Number(date.slice(5, 7)) - 1;
    const months = at(today) + ((((at(line.start) - at(today)) % 3) + 3) % 3);
    return `${Math.floor(months / 12)}-${String((months % 12) + 1).padStart(2, '0')}-01`;
  }

  // Every 3 months and every year are set aside for, a share each month.
  const spread = (line) => line.every === '3months' || line.every === 'year';
  // Only a one-off is worth ticking off once its month is over: until then the server keeps it in late_before.
  const past = (line, month) => line.every === 'once' && line.start.slice(0, 7) < month.month;

  const flag = (text, tone = '') => h(`span.flag${tone && `.${tone}`}`, text);
  const oldRate = (of, tone = 'down') => of.rate_day && flag('Old rate', tone);

  // Only the maker is told why something cannot be told: to someone else it would speak of an account.
  const unexplained = (line, month) => !month.mine && line.status === 'unknown' && !line.account;

  // A payment of about the amount is asked about in place of what would be said of its time; for one further off the
  // time is still late.
  const onlyAsked = (t) => t.maybe && t.state !== 'late';

  // What smaller payments have paid of a time so far.
  const partly = (line, month, { part }) =>
    `${inTheirs(line, month, part.amount_now, part.amount)} of ${inTheirs(line, month, line.amount_now, line.amount)}`;

  // What is late from before this month.
  function lateFlag(line, month) {
    const late = (line.late_before || []).filter((t) => !onlyAsked(t));
    if (!late.length) return null;
    const [{ due, state, part }] = late;
    if (past(line, month)) {
      const when = day(due, { month: 'long', ...yearOf(due, month.today) });
      // Whoever may not see how it was paid is not told that it was not.
      return state === 'unknown' ? flag(`Can’t tell, ${when}`, 'caution') : flag(`Not paid, ${when}`, 'problem');
    }
    if (late.length > 1) return flag(`${late.length} late since ${shortDay(due)}`, 'problem');
    if (part) return flag(`${partly(line, month, late[0])}, due ${shortDay(due)}`, 'problem');
    return flag(`Late, due ${inMonth(line) ? monthName(due) : shortDay(due)}`, 'problem');
  }

  // A late one from before comes first, and this month's is left out while it is only still to come.
  function flags(line, month) {
    const late = lateFlag(line, month);
    // The question under them stands for what would be said of the one time it is about.
    const asked = line.times.length === 1 && onlyAsked(line.times[0]);
    if (!late) return [!asked && status(line, month), oldRate(line)];
    const waits = !line.times.length || (line.times.length === 1 && line.times[0].state === 'due');
    return [late, !waits && status(line, month), oldRate(line)];
  }

  function status(line, month) {
    const { times } = line;
    const done = line.incoming ? 'arrived' : 'paid';
    if (!times.length) {
      const before = line.ticked_before;
      if (before) return flag(`${line.incoming ? 'Arrived' : 'Paid'}, ${day(before.due, { month: 'long', ...yearOf(before.due, month.today) })}`, 'acc-good');
      if (line.status === 'aside') {
        const next = nextMonth(line, month.today);
        return flag(line.by_hand ? `${monthName(next, 'short')}, by hand` : monthName(next));
      }
      if (line.every === 'once') return flag(day(line.start, { month: 'long', ...yearOf(line.start, month.today) }));
      return flag(`From ${shortDay(line.start)}`);
    }
    if (unexplained(line, month)) return null;
    if (times.length > 1) {
      const paid = times.filter((t) => t.state === 'paid').length;
      const tone = line.status === 'late' ? 'problem' : line.status === 'unknown' ? 'caution' : paid ? 'acc-good' : '';
      const late = times.filter((t) => t.state === 'late').length;
      return flag(`${paid} of ${times.length} ${done}${late ? `, ${late} late` : ''}`, tone);
    }
    const [t] = times;
    if (t.state === 'paid') {
      const word = done === 'paid' ? 'Paid' : 'Arrived';
      if (t.over_now) return flag(`${word}, ${wholeCash(Math.abs(t.over_now), month.currency)} ${t.over_now > 0 ? 'over' : 'under'}`, 'acc-good');
      return flag(`${word} ${t.day ? shortDay(t.day) : 'by hand'}`, 'acc-good');
    }
    if (t.part) return flag(partly(line, month, t), t.state === 'late' ? 'problem' : '');
    if (t.state === 'late') return flag(inMonth(line) ? 'Late' : `Late, due ${dueDay(t.due)}`, 'problem');
    if (t.state === 'unknown') return flag('Can’t tell', 'caution');
    if (inMonth(line)) return flag('Due this month');
    return flag(t.due < month.today ? `Was due ${shortDay(t.due)}` : `Due ${dueDay(t.due)}`);
  }

  // Why the app cannot tell, or why the person has to.
  function why(line, month) {
    if (line.not_read_since && !unexplained(line, month) && (month.mine || line.account)) {
      return `Its account hasn’t been read since ${shortDay(line.not_read_since)}`;
    }
    if (line.account_gone) return month.mine ? 'You can’t see its account, so tick it by hand' : null;
    return line.status === 'unknown' && month.mine ? 'The app can’t see that far back' : null;
  }

  // An amount of a line in the person's currency, and in its own where there is no rate.
  const inTheirs = (line, month, now, amount) =>
    now == null || !month.currency.code ? own(Math.abs(amount), line.currency) : wholeCash(Math.abs(now), month.currency);

  // The pair a line shows: the person's currency, and under it the line's own where that is another one.
  function amounts(line, month, often = '') {
    const times = line.ticked_before ? [line.ticked_before] : line.times;
    const other = line.currency !== month.currency.code && line.amount_now != null;
    if (times.length > 1) {
      // A time paid with another amount is counted as it was paid, so no multiplication makes the sum.
      const each = times.map((t) => (t.state === 'paid' && t.amount !== null ? t.amount : line.amount));
      const all = line.counts_now === null ? own(each.reduce((sum, n) => sum + n, 0), line.currency) : wholeCash(line.counts_now, month.currency);
      return pair(all, each.every((n) => n === line.amount) && `${times.length} × ${own(line.amount, line.currency)}`);
    }
    const paid = times[0]?.state === 'paid' && times[0].amount;
    if (paid) return pair(inTheirs(line, month, times[0].amount_now, paid), [other && own(paid, line.currency), often].filter(Boolean).join(' '));
    return pair(`${line.varies ? '~' : ''}${inTheirs(line, month, line.amount_now, line.amount)}`, [other && own(line.amount, line.currency), often].filter(Boolean).join(' '));
  }
  const pair = (big, small) => h('span.plan-sum', h('b', big), small && h('small', small));

  async function tickOff(button, line, due) {
    // Not disabled: that would drop the focus it has.
    if (button.classList.contains('on')) return;
    // The tick is drawn at once, and taken back if it could not be kept.
    button.classList.add('on');
    try {
      await Promise.all([api('PUT', `/api/plan/lines/${line.id}/tick`, { due, paid: true }), kit.calm() || new Promise((done) => setTimeout(done, 450))]);
    } catch (failure) {
      button.classList.remove('on');
      toast(`Not ticked. ${words(failure)}`);
      return;
    }
    budget.reread();
  }

  // Answers whether the payment a time was asked about is the one: yes is the same call as picking it.
  async function answer(buttons, line, t, was) {
    if (buttons.classList.contains('on')) return;
    buttons.classList.add('on');
    try {
      // With paid false, the payment is kept as the one it was not: a later one may still pay.
      await api('PUT', `/api/plan/lines/${line.id}/tick`, { due: t.due, paid: was, payment: t.maybe.id });
    } catch (failure) {
      buttons.classList.remove('on');
      toast(`Not kept. ${words(failure)}`);
      return;
    }
    // The buttons go with the answer, and a new question's must not take the focus: the line's name does.
    if (buttons.contains(document.activeElement)) buttons.closest('.reg, .plan-sub').querySelector('.plan-open').focus({ preventScroll: true });
    // Folded before the page is drawn anew, which would jump the rows below.
    await kit.fold(buttons.closest('.plan-ask'), false);
    budget.reread();
  }

  // One line: a row of its own, or one of a group. Only the maker can open it or tick it off.
  function lineRow(line, month, grouped) {
    const byHand = line.by_hand || line.account_gone;
    const often = line.times.length + (line.late_before || []).length + (line.done_before || []).length > 1;
    const open = month.mine && (byHand || past(line, month)) ? [...(line.late_before || []), ...line.times].filter((t) => t.state !== 'paid') : [];
    // Of several in this month only one that is due already: the next tap must not tick off a day still to come.
    const toTick = open.find((t) => line.times.length < 2 || t.due <= month.today);
    const ticked = !!line.ticked_before || (byHand && !open.length && line.times.length > 0 && line.times.every((t) => t.by === 'hand'));
    const tick =
      toTick &&
      h(
        'button.plan-tick',
        {
          type: 'button',
          'data-key': `tick/${line.id}`,
          title: often ? `Tick off ${shortDay(toTick.due)}` : 'Tick off',
          'aria-label': `Tick off ${line.name}${often ? `, ${shortDay(toTick.due)}` : ''}`,
          onclick: (e) => tickOff(e.currentTarget, line, toTick.due),
        },
        h('span.tickbox', icons.tick()),
      );
    // Where a line is ticked off by hand, its box stands in the place of the drawing.
    const mark = tick || ((ticked || open.length > 0) && h(`span.plan-tick${ticked ? '.on' : ''}`, { 'aria-hidden': 'true' }, h('span.tickbox', icons.tick())));
    const asked = [...(line.late_before || []), ...line.times].find((t) => t.maybe);
    const reply = (text, was, label) =>
      h(
        'button.btn',
        {
          type: 'button',
          'data-key': `${text.toLowerCase()}/${line.id}`,
          'aria-label': `${text}, ${line.name} ${label} ${line.incoming ? 'from' : 'to'} ${asked.maybe.name}`,
          onclick: (e) => answer(e.currentTarget.parentElement, line, asked, was),
        },
        h('span', text),
      );
    const question =
      asked &&
      h(
        'span.plan-ask',
        h('small', `${line.incoming ? 'Arrived from' : 'Paid to'} ${asked.maybe.name}${often ? ` on ${shortDay(asked.maybe.day)}` : ''}, ${inTheirs(line, month, asked.maybe.amount_now, asked.maybe.amount)}?`),
        h('span.plan-answers', reply('Yes', true, line.incoming ? 'arrived' : 'was paid'), reply('No', false, line.incoming ? 'did not arrive' : 'was not paid')),
      );
    const reason = why(line, month);
    const go = { type: 'button', 'data-go': `plan-line/${line.id}`, 'data-key': `plan-line/${line.id}`, onclick: () => budget.push('plan-line', line.id) };
    // A row that holds a button of its own cannot be one, so its name is the button, stretched over the row.
    const holds = tick || asked;
    const name = (tag) => (holds ? h('button.plan-open', go, line.name) : h(tag, line.name));
    const box = (selector, ...parts) =>
      month.mine && !holds ? h(`button${selector}`, go, parts) : h(`div${selector}`, parts);
    if (grouped) {
      return box('.plan-sub', mark, h('span.plan-what', name('span.plan-name'), flags(line, month), question, reason && h('small', reason)), amounts(line, month));
    }
    // A flag names the month of a one-off, and the drawing in front says what is ticked off by hand.
    const every = line.every === 'once' ? 'Once' : rhythm(line);
    const said = line.by_hand && !mark && line.status !== 'aside' ? `${every}, by hand` : every;
    // Set aside for, it says its share of a month, which is what the sums count.
    const share = spread(line) && line.counts_now !== null && month.currency.code && `${wholeCash(line.counts_now, month.currency)} a month`;
    return box(
      '.reg',
      mark || h('span.reg-icon', { 'aria-hidden': 'true' }, line.incoming ? icons.in() : icons.regular()),
      h(
        'span.reg-text',
        name('span.reg-name'),
        h('span.plan-meta', h('small', share || said), flags(line, month)),
        question,
        reason && h('small', reason),
      ),
      amounts(line, month, share && (line.every === 'year' ? 'a year' : 'a quarter')),
    );
  }

  function group(name, lines, month) {
    const yearly = lines.every((l) => l.every === 'year' && l.amount_now != null);
    const due = lines.filter((l) => l.times.length);
    const paid = due.filter((l) => l.times.every((t) => t.state === 'paid')).length;
    const chip = due.length ? flag(`${paid} of ${due.length} paid`) : lines.every((l) => l.status === 'aside') && flag('Set aside');
    return [
      h(
        '.reg',
        h('span.reg-icon', { 'aria-hidden': 'true' }, icons.regular()),
        h(
          'span.reg-text',
          h('span.reg-name', name),
          h(
            'span.plan-meta',
            h(
              'small',
              yearly && month.currency.code
                ? `${wholeCash(lines.reduce((sum, l) => sum + l.amount_now, 0), month.currency)} a year`
                : `${lines.length} ${lines.length === 1 ? 'payment' : 'payments'}`,
            ),
            chip,
          ),
        ),
        month.currency.code && pair(wholeCash(total(lines), month.currency), lines.every(spread) && 'a month'),
      ),
      h('.plan-group', lines.map((l) => lineRow(l, month, true))),
    ];
  }

  // A section's lines in their own order, each group where its first line stands.
  function section(title, lines, month, sum = true) {
    const done = new Set();
    return h(
      'section',
      h('.reg-head', h('h2', title), sum && month.currency.code && h('span', wholeCash(total(lines), month.currency))),
      lines.map((line) => {
        if (!sum || !line.group) return lineRow(line, month);
        if (done.has(line.group)) return null;
        done.add(line.group);
        return group(line.group, lines.filter((l) => l.group === line.group), month);
      }),
    );
  }

  function sections(month) {
    const here = month.lines.filter((l) => !(l.every === 'once' && l.status === 'other-month'));
    const out = new Map();
    for (const line of here) {
      if (line.incoming) continue;
      const title = line.section || 'Money out';
      if (!out.has(title)) out.set(title, []);
      out.get(title).push(line);
    }
    const coming = here.filter((l) => l.incoming);
    // A one-off that was not paid stays, first, until it is ticked off or taken out; one ticked by hand, while the server gives it.
    const later = month.lines
      .filter((l) => !here.includes(l) && (!past(l, month) || l.late_before?.length || l.ticked_before))
      .sort((a, b) => past(b, month) - past(a, month));
    return [
      coming.length > 0 && section('Money in', coming, month),
      [...out].map(([title, lines]) => section(title, lines, month)),
      later.length > 0 && section('Not this month', later, month, false),
    ];
  }

  const person = (id) => budget.view.page.people.find((one) => one.id === id);
  const nameOf = (id) => person(id)?.name || 'Someone';

  // Settled once everything written from here has been answered; nothing is read before that.
  let writing = Promise.resolve();
  function write(method, path, body, done) {
    const sent = api(method, path, body);
    writing = sent.then(done, () => {});
    return sent;
  }
  const read = async (path) => {
    await writing;
    return api('GET', path);
  };

  function whoSees(month, saved) {
    const names = (ids) => both(ids.map(nameOf));
    return {
      heading: 'Who sees your plan',
      back: 'Plan',
      owner: month.owner,
      people: budget.view.page.people,
      ticked: month.viewers,
      read: () => read('/api/plan'),
      of: (now) => whoSees(now, saved),
      lead: (ticked) =>
        ticked.length ? `${names(ticked)} can look at your plan, and not change it.` : 'Only you see it',
      note: (one, on) => (one.id === month.owner ? 'It’s your plan' : on ? 'Can look at it' : 'Can’t see it'),
      below: () =>
        h('p.hint', 'They see every line, amount and date, never a hidden account’s name'),
      save: async (people, was) => {
        await write('PUT', '/api/plan/viewers', { people, was }, () => saved(people));
        budget.reread();
      },
    };
  }

  const linkRow = (key, title, hint, start, press) =>
    h(
      'button.row',
      { type: 'button', 'data-go': key, 'data-key': key, onclick: press },
      start,
      h('span.t', h('b', title), hint && h('span.hint', hint)),
      icons.arrow(),
    );

  // The plans others let this person look at, and who may look at this one.
  function sharing(month, open) {
    return h(
      'section',
      month.lines.length > 0 || month.viewers.length > 0
        ? linkRow(
            'sees/',
            'Who sees your plan',
            month.viewers.length ? both(month.viewers.map(nameOf)) : 'Only you',
            h('span.acc-faces', [month.owner, ...month.viewers].map((id) => person(id) && face(person(id)))),
            open,
          )
        : null,
      month.shared.map((id) =>
        linkRow(`plan/${id}`, `${nameOf(id)}’s plan`, 'Shared with you', person(id) && face(person(id)), () =>
          budget.push('plan', id),
        ),
      ),
    );
  }

  function card(month, found) {
    const money = (n) => wholeCash(n, month.currency);
    const empty = !month.lines.length;
    const whose = !month.mine
      ? `From ${nameOf(month.owner)} · view only`
      : month.viewers.length
        ? `${both(['You', ...month.viewers.map(nameOf)])} see your plan`
        : 'Only you see it';
    const name = monthName(`${month.month}-01`);
    if (empty) {
      const fresh = (selector, label) =>
        h(`button.btn.wide${selector}`, { type: 'button', 'data-go': 'plan-line/', 'data-key': 'plan-line/', onclick: () => budget.push('plan-line') }, h('span', label));
      const n = found?.count;
      const say = !month.mine
        ? 'There is nothing in it yet'
        : !n
          ? null
          : n === 1
            ? '1 repeating payment'
            : `${n} repeating payments`;
      return {
        head: [h('b', month.mine ? 'No plan yet' : `${nameOf(month.owner)}’s plan`), h('small', whose)],
        figure: say ? [h('p.plan-say', say)] : [],
        foot: month.mine ? [h('.plan-starts', n > 0 && found.button('white'), fresh(n ? '.clear' : '.white', n ? 'Start from nothing' : 'Add to your plan'))] : null,
      };
    }
    // Without a currency to add up in, every sum would read as nothing.
    if (!month.currency.code) {
      return {
        head: [h('b', name), h('small', whose)],
        figure: [h('p', 'Your lines are in more than one currency, so they aren’t added up.')],
        foot: null,
      };
    }
    const head = [
      h('b', month.left < 0 ? `Short in ${name}` : `Left over in ${name}`),
      h('small', whose),
    ];
    if (month.rate_day) head.push(oldRate(month, 'caution'));
    if (month.left_out.length) head.push(h('small', `Not counted, with no exchange rate: ${month.left_out.join(', ')}`));
    // Each label keeps to its figure where the line breaks.
    const sums = [['In', month.in], ['Out', month.out], month.to_arrive > 0 && ['To\u00a0arrive', month.to_arrive]];
    const left = money(Math.abs(month.left));
    const figure = [
      // A long figure is made smaller, so that it stays on one line.
      kit.vars(h('span.fig', left), { '--n': left.length }),
      h('p.plan-sums', sums.filter(Boolean).map(([label, n]) => h('span', `${label}\u00a0${money(n)}`))),
    ];
    // Short of money, paid and still to pay share what comes in, paid first, and the rest of what goes out is the short part.
    const whole = Math.max(month.in, month.out, 1);
    const paid = Math.min(month.paid, month.in);
    const toPay = Math.min(month.to_pay, month.in - paid);
    const [tone, word] = month.left < 0 ? ['.short', 'Short'] : ['.left', 'Left over'];
    const rest = Math.abs(month.left);
    const part = (n, of) => kit.vars(h(`i${of}`), { width: `${(Math.max(n, 0) / whole) * 100}%` });
    const key = (of, label, n) => h('div', h(`i${of}`), h('span', label), h('b', money(n)));
    return {
      head,
      figure,
      foot: [
        h(
          'div',
          h('.plan-bar', { 'aria-hidden': 'true' }, part(paid, ''), part(toPay, '.due'), part(rest, tone)),
          h(
            '.acc-legend.plan-legend',
            key('', 'Paid', month.paid),
            key('.due', 'Still to pay or set aside', month.to_pay),
            key(tone, word, rest),
          ),
        ),
      ],
    };
  }

  // A move between own accounts, and a payment like a line already in the plan, are offered unticked and not counted.
  const unticked = (r) => r.own || !!r.like;

  // The payments that repeat, each to tick, and the buttons that add the ticked ones. left holds the names of those the person ticked otherwise, so that the list
  // drawn again keeps them. added is called once they are in the plan.
  function finder(repeats, currency, left, added, reload) {
    const shown = (r) => [r.account.id, r.name, r.amount, r.every, r.weekday, r.monthday, r.incoming, unticked(r)].join('|');
    // Two that read alike are told apart by their order, so that a tap stays on the one tapped.
    const keyOf = (r) => `${shown(r)}|${repeats.filter((x) => shown(x) === shown(r)).indexOf(r)}`;
    const ticked = (r) => left.has(keyOf(r)) === unticked(r);
    const picked = () => repeats.filter(ticked);
    const count = repeats.filter((r) => !unticked(r)).length;
    const buttons = [];
    let adding = false;
    const say = () => {
      const n = picked().length;
      for (const button of buttons) {
        button.firstChild.textContent = !n ? 'Add' : repeats.length === 1 ? 'Add it' : n > 1 && n === repeats.length ? `Add all ${n}` : `Add ${n}`;
        button.disabled = adding || !n;
      }
    };
    async function add(e) {
      const button = e.currentTarget;
      adding = true;
      say();
      // What was worked out for the page is no part of a line.
      const lines = picked().map(({ account, amount_now, rate_day, own: move, like, title, ...repeat }) => ({ ...repeat, account: account.id }));
      try {
        await write('POST', '/api/plan/lines', lines);
      } catch (failure) {
        // The lines may have been kept all the same, so the button stays off until this is drawn again from a new read.
        toast(words(failure));
        reload();
        return;
      }
      button.classList.add('done');
      if (!kit.calm()) await new Promise((done) => setTimeout(done, 500));
      added();
    }
    const row = (repeat) =>
      h(
        'label.way.plain',
        h('input', {
          type: 'checkbox',
          'data-key': `found/${repeats.indexOf(repeat)}`,
          checked: ticked(repeat),
          onchange: (e) => {
            left[e.target.checked === unticked(repeat) ? 'add' : 'delete'](keyOf(repeat));
            say();
          },
        }),
        h(
          'span.t',
          h('b', repeat.title || repeat.name),
          h(
            'span.hint',
            [rhythm(repeat), repeat.account.name, repeat.own && 'between your accounts', repeat.like && `like ${repeat.like} in your plan`, repeat.rate_day && `rate of ${shortDay(repeat.rate_day)}`]
              .filter(Boolean)
              .join(', '),
          ),
        ),
        repeat.amount_now != null && currency.code && currency.code !== repeat.currency
          ? pair(wholeCash(repeat.amount_now, currency), own(repeat.amount, repeat.currency))
          : pair(own(repeat.amount, repeat.currency)),
        h('span.tickbox.square', icons.tick()),
      );
    const part = (title, incoming) => {
      const these = repeats.filter((r) => r.incoming === incoming);
      return these.length > 0 && h('section', h('.reg-head', h('h2', title)), h('.ways', these.map(row)));
    };
    return {
      count,
      button(tone) {
        const button = h(`button.btn.wide.${tone}`, { type: 'button', 'data-key': `add/${tone}`, onclick: add }, h('span'), icons.tick());
        buttons.push(button);
        say();
        return button;
      },
      rows: () => [part('Money in', true), part('Money out', false)],
    };
  }

  function body(month, repeats, open, found) {
    if (!month.mine) return month.lines.length ? sections(month) : [];
    // The card holds the buttons; under a long list on a phone there is one more.
    if (!month.lines.length) return [found && [found.rows(), h('.plan-add', found.button('main'))], sharing(month, open)];
    const n = repeats.filter((r) => !unticked(r)).length;
    // With none to add, those like a line are still to be looked at.
    const likes = repeats.filter((r) => r.like).length;
    return [
      sections(month),
      n > 0 &&
        h(
          '.acc-picked',
          h('span.t', h('b', `${n} repeating ${n === 1 ? 'payment' : 'payments'} not in your plan`)),
          h(
            'button.btn',
            { type: 'button', 'data-go': 'plan-found/', 'data-key': 'plan-found/', onclick: () => budget.push('plan-found') },
            h('span', 'Look'),
          ),
        ),
      !n &&
        likes > 0 &&
        h(
          'button.row.add',
          { type: 'button', 'data-go': 'plan-found/', 'data-key': 'plan-found/', onclick: () => budget.push('plan-found') },
          h('span.av.plus.onward', icons.arrow()),
          h('span.t', h('b', likes === 1 ? '1 payment like one in your plan' : `${likes} payments like ones in your plan`)),
          icons.arrow(),
        ),
      h(
        'button.row.add',
        { type: 'button', 'data-go': 'plan-line/', 'data-key': 'plan-line/', onclick: () => budget.push('plan-line') },
        h('span.av.plus', icons.plus()),
        h('span.t', h('b', 'Add to your plan')),
        icons.arrow(),
      ),
      sharing(month, open),
    ];
  }

  const bones = () =>
    [70, 52, 64].map((width) =>
      h(
        '.bones',
        kit.vars(h('i.bone'), { width: '42px', height: '42px', 'border-radius': '50%' }),
        h('span', kit.vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })),
      ),
    );

  budget.register('plan', (p) => {
    const theirs = p.id != null && p.id !== budget.view.page.me;
    const title = theirs ? `${nameOf(p.id)}’s plan` : 'Plan';
    const head = h('.deck-head', h('b', theirs ? title : 'Left over this month'));
    const figure = h('.deck-fig.plan-figure', h('span.fig', '…'));
    const foot = h('.deck-foot.plan-foot', { hidden: true });
    const list = h('.acc-list.plan', bones());
    let asked = 0;
    let shown = false;
    let kept;
    const left = new Set(); // the found payments that were unticked

    // The page of ticks opens with what the server holds, not with what this page was drawn from.
    async function openSees() {
      let fresh;
      try {
        fresh = await read('/api/plan');
      } catch (failure) {
        toast(words(failure));
        return;
      }
      if (budget.stack.at(-1) === p) budget.whoSees(whoSees(fresh, saved));
    }

    // What was saved is shown even when the plan cannot be read again.
    function saved(viewers) {
      asked++;
      draw({ ...kept.month, viewers }, kept.repeats);
    }

    function draw(month, repeats) {
      const filled = kept && !kept.month.lines.length && month.lines.length > 0;
      kept = { month, repeats };
      const found = month.mine && !month.lines.length && repeats.length ? finder(repeats, month.currency, left, () => budget.reread(), startAgain) : null;
      const next = card(month, found);
      const { scrollTop } = p.el;
      // The card of an empty plan holds buttons too.
      const focused = list.contains(document.activeElement) || foot.contains(document.activeElement) ? document.activeElement : null;
      const focus = focused?.dataset.key;
      const fill = () => {
        head.replaceChildren(...next.head);
        figure.replaceChildren(...next.figure);
        foot.hidden = !next.foot;
        foot.replaceChildren(...(next.foot || []));
        list.replaceChildren(...body(month, repeats, openSees, found).flat(3).filter(Boolean));
      };
      // What takes the place of the bones comes in moving, and so does a plan that was empty; the card's heading stays.
      if (shown && !filled) fill();
      else kit.swap(() => [list.parentElement, ...list.children, ...figure.children, ...foot.children], fill, head.closest('.deck-card'));
      p.el.scrollTop = filled ? 0 : scrollTop;
      if (focus) {
        const find = (key) => list.querySelector(`[data-key="${key}"]`) || foot.querySelector(`[data-key="${key}"]`);
        // A line that has been ticked off has no button for it any more.
        const to = find(focus) || find(focus.replace('tick/', 'plan-line/'));
        to?.focus({ preventScroll: true });
      }
      shown = true;
    }

    async function load() {
      const mine = ++asked;
      // A read that left before a save answers with what was there before it.
      const since = writing;
      try {
        const [month, repeats] = await Promise.all([
          read(theirs ? `/api/plan?of=${p.id}` : '/api/plan'),
          theirs ? [] : read('/api/plan/repeats'),
        ]);
        if (mine === asked && since === writing) draw(month, repeats);
      } catch (failure) {
        if (mine !== asked) return;
        if (theirs && failure.code === 'not-found') {
          head.replaceChildren(h('b', title));
          figure.replaceChildren(h('p', 'This plan isn’t shared with you.'));
          foot.hidden = true;
          list.replaceChildren();
          shown = true;
        } else if (!shown) {
          // A plan already on the screen stays as it is: what reads it again is not something the person asked for.
          // Whether there is a plan is not known after an adding that failed.
          if (kept) head.replaceChildren(h('b', title));
          figure.replaceChildren();
          foot.hidden = true;
          list.replaceChildren(didNotLoad(failure, () => (list.replaceChildren(...bones()), load())));
        }
      }
    }

    // Unlike a page read again unasked, this one says so where it could not be read.
    function startAgain() {
      shown = false;
      budget.reread();
    }

    p.again = load;
    load();
    return budget.screen({ title, card: [head, figure, foot], body: list });
  });

  budget.register('plan-found', (p) => {
    const list = h('.acc-list.plan', bones());
    const left = new Set(); // the found payments that were unticked

    function draw(repeats, currency) {
      if (!repeats.length) return list.replaceChildren(h('p.hint', 'All added'));
      const added = async () => {
        // The plan under this page is read again first, so that it stands filled where this page leaves it.
        await budget.stack[budget.stack.indexOf(p) - 1]?.again?.();
        budget.reread();
        if (budget.stack.at(-1) === p) budget.leave();
      };
      const found = finder(repeats, currency, left, added, () => (budget.reread(), load()));
      list.replaceChildren(...found.rows().filter(Boolean), found.button('main'));
    }

    function load() {
      list.replaceChildren(...bones());
      Promise.all([read('/api/plan/repeats'), read('/api/plan')]).then(
        ([repeats, { currency }]) => kit.swap(() => [...list.children], () => draw(repeats, currency)),
        (failure) => list.replaceChildren(didNotLoad(failure, load)),
      );
    }

    load();
    // The name of Regular payments leaves the title no room on the narrowest phones.
    const long = budget.stack[budget.stack.indexOf(p) - 1]?.title === 'Regular payments';
    return budget.page('Payments that repeat', list, null, long ? 'Back' : undefined);
  });
}
