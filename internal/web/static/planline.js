'use strict';
// One line of the Plan: adding or changing it, and saying what was paid this month.
{
  const { h, icons, api, words, field, select, day, yearOf, cash, wholeCash, parseAmount, writeNumber, ordinal, both, WEEKDAYS, toast } = kit;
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
      typedIn: '', // the currency the amount stood in before the account was changed
      kept: {}, // what was typed in each currency
    };
    const chosen = () => accounts.find((a) => a.id === d.account);
    const currency = () => {
      const code = chosen()?.currency;
      if (code && code !== 'XXX') return code;
      // Ticked off by hand, an amount already there keeps the currency it was typed in. So does one typed since
      // the account was changed, unless the line is back on the account it has, whose currency the server keeps.
      const back = d.account === first && !!(first || line?.account || line?.account_gone);
      return (!back && d.typedIn) || line?.currency || d.typedIn || own || '';
    };
    // Worth in the person's own currency, at the rate the plan's lines were converted at; null without one.
    const like = (code) =>
      plan.lines.filter((l) => l.currency === code && l.amount_now).sort((a, b) => b.amount - a.amount)[0];
    const worth = () => {
      const rate = own && currency() !== own && like(currency());
      return rate && cents() > 0 ? wholeCash(Math.round((cents() * rate.amount_now) / rate.amount), plan.currency) : '';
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
    const had = new Set(plan.lines.map((l) => l.id));
    let sent;
    const form = budget.saving(p, act, {
      id: 'pl-form',
      check: valid,
      save: () => {
        sent = body();
        return line ? api('PUT', `/api/plan/lines/${line.id}`, sent) : api('POST', '/api/plan/lines', [sent]);
      },
      // Adding twice would make two lines.
      unsure: line
        ? null
        : async (shown) => {
            const now = await kit.readAnew(() => api('GET', '/api/plan'), shown);
            return now && now.lines.some((l) => !had.has(l.id) && l.name === sent.name);
          },
      named: () => sent.name,
    });
    const fields = h('div');
    let was = '';
    p.changed = () => {
      act.disabled = form.hasAttribute('data-unsure') || !valid();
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
        const start = kit.dateField({
          name: 'on',
          label: 'Starting',
          value: d.start,
          say: (of) => day(of, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' }),
          empty: 'Choose a day',
          about: () => ({ today, clear: false }),
        });
        start.addEventListener('input', () => (d.start = start.value));
        return field('Starting', start);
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
      // Without a section a line stands under "Money out", so none has to be named.
      if (!places.some((x) => !x.section)) places.push({ section: '', group: '' });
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
      const typing = (label, list, items) => {
        const box = control(label, {
          type: 'text',
          name: 'fresh',
          maxlength: 60,
          list,
          value: d.fresh,
          oninput: (e) => (d.fresh = e.target.value),
        });
        box.append(h('datalist', { id: list }, names(items)));
        // Chosen just now, it says at once why the button is off.
        need(box, () => !d.fresh.trim(), `${label}.`, d.picked);
        return box;
      };
      return [
        field('Goes under', select({ name: 'under', onchange: pick }, options, now)),
        d.adding === 'section' &&
          typing(
            'Name the section',
            'pl-sections',
            sections.map((l) => l.section),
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
      const told = (a) => (a.ending ? `${a.name} ending ${a.ending}` : `${a.name} (${a.bank})`);
      const options = accounts.map((a) => [a.id, twice(a) ? told(a) : a.name]);
      if (gone) options.unshift([GONE, 'The one it has, which you can’t see']);
      options.push(['', 'None: I tick it off myself']);
      const hint =
        d.account === GONE && 'Pick another account';
      const pick = (e) => {
        const was = currency();
        // Only a typed figure takes its currency along; what is typed later is in the one the label names.
        if (d.amount.trim()) d.typedIn = was;
        d.account = e.target.value;
        const now = currency();
        // An amount is never carried into another currency as it stands: each keeps its own.
        if (now !== was) {
          d.kept[was] = d.amount;
          d.amount = d.kept[now] || '';
        }
        redraw();
      };
      return field(d.incoming ? 'Comes into' : 'Paid from', select({ name: 'account', onchange: pick }, options, d.account), hint);
    }

    function parts() {
      const unit = currencyName(currency());
      const titled = (of) => (of ? `How much, in ${of}` : 'How much');
      const amount = control(titled(unit), {
        type: 'text',
        name: 'amount',
        inputmode: 'decimal',
        placeholder: '0',
        value: d.amount,
        oninput: (e) => {
          d.amount = e.target.value;
          // An emptied field has no figure to hold to its currency: it is the account's, or one's own, again.
          if (!d.amount.trim() && d.typedIn) {
            d.typedIn = '';
            title.textContent = titled(currencyName(currency()));
          }
          about.textContent = worth();
        },
      });
      const about = h('span.plan-worth', worth());
      const title = document.createElement('span');
      const head = amount.querySelector('b');
      title.textContent = head.textContent;
      head.replaceChildren(title, about);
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
            h('b', 'Amount varies'),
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
    // The payment last picked for a due day. The server keeps its day and amount, so of two alike it cannot say which.
    const tapped = new Map();
    let busy = false;
    // The data-k of the button greyed for a save that is out, which the times drawn again keep grey.
    let out = null;
    let answered = false;
    const box = h('.plan-line-times');
    const short = (date) => day(date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(date, today) });
    const dueName = (t) => (inAMonth(line.every) ? monthOf(t.due, today) : short(t.due));
    let mine = first.plan.currency;
    const money = (amount) => cash(amount, currencyOf(line.currency));
    // The person's currency first, and the bank's own after it.
    const theirs = (now) => (now != null && mine.code && mine.code !== line.currency ? wholeCash(now, mine) : '');

    // What became of a time, a line for each thing to know.
    function said(t) {
      const arrived = line.incoming ? 'Arrived' : 'Paid';
      const days = t.part && both([...new Set(t.part.payments.map((one) => short(one.day)))]);
      if (t.state === 'paid') {
        const sum = t.amount !== null && [theirs(t.amount_now), money(t.amount)].filter(Boolean).join(' · ');
        return [
          [t.day ? `${arrived} ${days || short(t.day)}` : arrived, t.by === 'hand' ? 'as you said' : 'found at the bank'].join(', '),
          sum,
        ];
      }
      if (t.part) {
        const sum = `${theirs(t.part.amount_now) || money(t.part.amount)} of ${theirs(line.amount_now) || money(line.amount)}`;
        return [t.state === 'late' ? `Late, ${sum}` : sum, `${arrived} ${days}`];
      }
      if (t.by === 'hand') return [line.incoming ? 'Not arrived, as you said' : 'Not paid, as you said'];
      if (t.maybe) {
        const reply = (text, body) =>
          h(
            'button.btn',
            {
              type: 'button',
              'data-k': `${text.toLowerCase()} ${t.due}`,
              'aria-label': `${text}, ${line.incoming ? 'from' : 'to'} ${t.maybe.name}: ${dueName(t)}`,
              onclick: (e) => {
                answered = true;
                tick(t, body, e.currentTarget);
              },
            },
            h('span', text),
          );
        return [
          t.state === 'late' && 'Late',
          h(
            'span.plan-ask',
            h('small', `${line.incoming ? 'Arrived from' : 'Paid to'} ${t.maybe.name}${line.times.length > 1 ? ` on ${short(t.maybe.day)}` : ''}, ${theirs(t.maybe.amount_now) || money(t.maybe.amount)}?`),
            h('span.plan-answers', reply('Yes', { paid: true, payment: t.maybe.id }), reply('No', { paid: false, payment: t.maybe.id })),
          ),
        ];
      }
      if (t.state === 'late') return ['Late'];
      if (t.state === 'unknown') {
        const since = line.not_read_since;
        return [`The app can’t tell${since ? `: the account was last read ${short(since)}` : ''}`];
      }
      return [line.incoming ? 'Not arrived yet' : 'Not paid yet'];
    }

    const buttonOf = (k) => box.querySelector(`[data-k="${k}"]`);
    const greyOut = () => {
      const button = out && buttonOf(out);
      if (button) button.disabled = true;
    };

    async function tick(t, body, button) {
      if (busy) return;
      busy = true;
      const keyed = button && document.activeElement === button;
      // Greyed only once the save is slow, so that nothing flashes at a quick one.
      const slow =
        button &&
        setTimeout(() => {
          out = button.dataset.k;
          greyOut();
        }, 150);
      try {
        await api('PUT', `/api/plan/lines/${line.id}/tick`, { due: t.due, ...body });
        keepTapped(t, body.payment);
        picking = null;
        await budget.reread();
      } catch (failure) {
        toast(words(failure));
      }
      clearTimeout(slow);
      const greyed = out && buttonOf(out);
      out = null;
      if (greyed) {
        greyed.disabled = false;
        // Greying it dropped the focus, which the page drawn again takes along.
        if (keyed && document.activeElement === document.body) greyed.focus({ preventScroll: true });
      }
      busy = false;
    }

    // Ticked or unticked with no payment picked, the tap says nothing of the time any more.
    const keepTapped = (t, payment) => (payment ? tapped.set(t.due, payment) : tapped.delete(t.due));

    async function pick(t) {
      if (picking?.due === t.due) {
        picking = null;
        glide();
        return;
      }
      const asked = (picking = { due: t.due });
      glide();
      try {
        asked.payments = await api('GET', `/api/plan/lines/${line.id}/payments?due=${t.due}`);
      } catch (failure) {
        asked.failure = failure;
      }
      if (picking === asked) glide();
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
      const used = paidAs(t, payments);
      // Free and of about the amount: those it is likely to be. The rest wait behind one tap.
      const likely = payments.filter((x) => used.includes(x.id) || (!x.ticks_off && Math.abs(x.amount - line.amount) * 4 <= line.amount));
      const rest = payments.filter((x) => !likely.includes(x));
      const open = picking.all || !likely.length;
      return h(
        '.plan-line-picks',
        !likely.length && h('p.hint', `No match near ${theirs(line.amount_now) || money(line.amount)}`),
        likely.map((x) => choice(t, x, used)),
        rest.length > 0 &&
          !open &&
          h(
            'button.plan-line-which.plan-line-others',
            {
              type: 'button',
              'data-k': `others ${t.due}`,
              'data-key': `others ${t.due}`,
              onclick: (e) => {
                const keyed = document.activeElement === e.currentTarget;
                picking.all = true;
                glide();
                // The button is gone, so the focus goes to the first it showed.
                if (keyed) box.querySelector(`[data-k="pay ${rest[0].id}"]`)?.focus();
              },
            },
            rest.length === 1 ? 'Show 1 other' : `Show ${rest.length} others`,
          ),
        open && rest.map((x) => choice(t, x, used)),
      );
    }

    // The payments the time is paid with now, picked or found. One that is only a part can still be picked as all of it.
    const paidWith = (t) => [t.payment, ...(t.part?.payments || []).map((one) => one.id)];
    // With the tapped one in the place of the one alike in all that is shown.
    const alike = (a, b) => ['name', 'day', 'amount', 'amount_now', 'rate_day', 'ticks_off'].every((key) => a[key] === b[key]);
    function paidAs(t, payments) {
      const mine = payments.find((x) => x.id === tapped.get(t.due));
      return paidWith(t).map((id) => (mine && payments.some((x) => x.id === id && alike(x, mine)) ? mine.id : id));
    }

    function choice(t, x, used) {
      const use = () => tick(t, { paid: true, payment: x.id });
      const here = t.state === 'paid' && used.includes(x.id);
      return h(
        'button.row',
        {
          type: 'button',
          'data-k': `pay ${x.id}`,
          'data-key': `pay ${x.id}`,
          onclick: () => (here ? pick(t) : x.ticks_off ? askToTake(t, x) : use()),
        },
        h(
          'span.t',
          h('b', x.name),
          h(
            'span.hint',
            [short(x.day), x.ticks_off && `ticks off ${x.ticks_off}`, x.rate_day && `rate of ${day(x.rate_day, { day: 'numeric', month: 'short' })}`]
              .filter(Boolean)
              .join(', '),
          ),
        ),
        here && h('span.plan-line-now', { role: 'img', 'aria-label': 'This one now' }, icons.tick()),
        h('span.plan-sum', h('b', theirs(x.amount_now) || money(x.amount)), theirs(x.amount_now) && h('small', money(x.amount))),
      );
    }

    // A payment ticks off one line only, so another's is not taken without a word.
    function askToTake(t, x) {
      budget.ask({
        heading: `Take it from ${x.ticks_off}?`,
        yes: `Use it for ${line.name}`,
        no: `Leave it with ${x.ticks_off}`,
        act: async () => {
          await api('PUT', `/api/plan/lines/${line.id}/tick`, { due: t.due, paid: true, payment: x.id });
          keepTapped(t, x.id);
          picking = null;
          budget.reread();
        },
      });
    }

    function row(t) {
      const [label, paid] =
        t.state === 'paid'
          ? ['Untick', t.by === 'hand' ? null : false]
          : t.by === 'hand'
            ? ['Take back', null]
            : ['Tick off', true];
      const button = h(
        'button.btn',
        { type: 'button', 'data-k': `tick ${t.due}`, 'data-key': `tick ${t.due}`, 'aria-label': `${label}: ${dueName(t)}`, onclick: (e) => tick(t, { paid }, e.currentTarget) },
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
            'data-key': `pick ${t.due}`,
            'aria-expanded': String(picking?.due === t.due),
            onclick: () => pick(t),
          },
          'Pick payment',
        );
      return h(
        '.plan-line-time',
        { 'data-key': `time ${t.due}` },
        h('.row', h('span.t', h('b', dueName(t)), said(t).map((one) => (typeof one === 'string' && one ? h('span.hint', one) : one))), button),
        which,
        picking?.due === t.due && picker(t),
      );
    }

    // The page glides open and shut around the picker.
    // Where a row loses its question, its button and the link under it move within the time, so they glide too.
    const gliding = '.plan-line-time, .plan-line-time > .row > .btn, .plan-line-time > .plan-line-which, .plan-line-picks > *';
    const glide = () => kit.swap(() => [...box.parentElement.children, ...box.querySelectorAll(gliding)], draw);

    function draw() {
      const focused = box.contains(document.activeElement) && document.activeElement.dataset.k;
      const before = line.every === 'once' ? 'Not paid' : 'Last month';
      const ticked = line.ticked_before ? [line.ticked_before] : [];
      // What was ticked of last month stands among what is still late, so that it can be unticked.
      const earlier = [...(line.late_before || []), ...(line.done_before || [])].sort((a, b) => a.due.localeCompare(b.due));
      const parts = [[before, earlier], [line.incoming ? 'Arrived' : 'Paid', ticked], ['This month', line.times]];
      box.replaceChildren(...parts.flatMap(([title, times]) => (times.length ? [h('h2.sec', title), ...times.map(row)] : [])));
      greyOut();
      if (focused) box.querySelector(`[data-k="${focused}"]`)?.focus({ preventScroll: true });
    }

    draw();
    return {
      el: box,
      async show(plan, now) {
        line = now;
        mine = plan.currency;
        today = plan.today;
        const open = picking;
        if (open?.payments) {
          try {
            open.payments = await api('GET', `/api/plan/lines/${line.id}/payments?due=${open.due}`);
          } catch {
            // The list shown stays.
          }
        }
        // An answered question takes its height with it, and what is below glides up.
        if (answered) glide();
        else draw();
        answered = false;
      },
    };
  }

  function remove(p, line) {
    budget.ask({
      heading: `Take ${line.name} out of the plan?`,
      body: 'Your ticks are deleted. Bank payments stay.',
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
        kit.swap(() => [...body.children], () =>
          body.replaceChildren(
            ...[
              month?.el,
              formFor(p, plan, accounts, line),
              line && h('button.acc-remove', { type: 'button', onclick: () => remove(p, line) }, 'Take it out of the plan'),
            ].filter(Boolean),
          ),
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
