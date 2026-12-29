'use strict';
// The day purchases are shown from, the budget, and the budgets over time.
{
  const { $, $$, h, vars, icons, wait, move, day } = kit;
  const { api, choices, explain, rhythm, ordinal, WEEKDAYS } = kit;
  const { yearOf, wholeCash, addDays, currencySymbol } = kit;
  const { view, app } = budget;
  const { stack, pop, readAgain, getHouse: house } = budget;
  const { bar, plainPage, section, saveButton, marks, saving, segments } = budget;
  const { top, plus, fact, shortDay, longDay, beside, refuse, REFUSED } = budget.pageWords;
  const { countRows } = budget.bankWords;

  // ---- a budget's money, as it is said

  const inUse = () => house().budget.transfers.find((one) => one.inUse);
  // Every payment found comes from outside, so nothing is the budget until the admin picks one.
  const mustPick = () => house().budget.transfers.length > 0 && !house().budget.transfers.some((one) => one.own);

  // A budget's amount in the currency this person chose, translated to the last digit as the server does it, or
  // null where they see it as the bank has it.
  function inOwn(amount, currency, line = house().rate) {
    if (!line?.rate || line.why || line.from.code !== currency.code) return null;
    const [digits, exponent = 0] = String(line.rate).split('e');
    const [whole, part = ''] = digits.split('.');
    const tens = Number(exponent) - part.length + line.to.decimals - line.from.decimals;
    const num = BigInt(whole + part) * 10n ** BigInt(Math.max(0, tens)) * BigInt(amount);
    const den = 10n ** BigInt(Math.max(0, -tens));
    return wholeCash(Number((2n * num + den) / (2n * den)), line.to);
  }
  const shownCash = (amount, currency) => inOwn(amount, currency) ?? wholeCash(amount, currency);
  // The server names the rate's day only where it is an old one.
  const rateDay = (line = house().rate) => (line?.day ? `, rate of ${shortDay(line.day)}` : '');
  // The bank's own amount, to stand small beside one that is translated.
  const bankFigure = (amount, currency, line) => h('small.bankfig', wholeCash(amount, currency), rateDay(line));
  const bankCash = (amount, currency) =>
    amount !== null && inOwn(amount, currency) !== null && bankFigure(amount, currency);

  // The budget keeps an old amount after its transfer is lost, so whether one is in force is read where the home reads it.
  function lapsed() {
    const { period } = view.page;
    return period?.budget === null && !period.now.expected;
  }

  function budgetTitle() {
    const { matched, amount, looked } = house().budget;
    if (amount !== null) return `${shownCash(amount, house().budget.currency)} ${rhythm(house().budget)}`;
    if (!matched) return 'Not set';
    if (mustPick()) return 'Not chosen yet';
    return looked ? 'No regular transfer found yet' : 'Looking for a regular transfer';
  }

  // ---- the day purchases are shown from

  function trackingPage(p) {
    const was = house().trackFrom;
    const today = view.page.today;
    const input = kit.dateField({
      name: 'from',
      id: 'from',
      label: 'Purchases since',
      value: was,
      say: longDay,
      empty: 'The beginning',
      cls: '.date.sw-bigdate',
      about: () => ({ today, max: today }),
    });
    input.setAttribute('aria-describedby', 'tracking-note');
    const note = h('.note', { id: 'tracking-note', 'aria-live': 'polite', hidden: true });
    const all = h(
      'button.btn.clear.wide',
      { type: 'button', onclick: () => (input.set(''), p.changed(), input.focus()) },
      h('span', 'Show everything'),
    );
    const act = saveButton();
    const form = saving(p, act, { save: () => api('PUT', '/api/tracking', { from: input.value }) });
    const foot = saveBar(note, act);
    let asked = 0;
    p.changed = () => {
      const isChanged = input.value !== was;
      marks(form, act, isChanged);
      foot.show(isChanged);
      // Out of sight it still takes its room, so that nothing jumps.
      all.classList.toggle('away', !input.value);
      all.inert = !input.value;
      preview();
    };
    // How many purchases the day would hide, from the server, which is the one that knows.
    async function preview() {
      const mine = ++asked;
      // What the note says is of the day before.
      note.hidden = true;
      // The day that is saved hides what it hides already.
      if (input.value === was) return;
      try {
        const { hidden } = await api('POST', '/api/tracking/preview', { from: input.value });
        if (mine !== asked) return;
        note.replaceChildren(
          ...(!input.value
            ? [h('b', 'Everything'), ' comes back']
            : hidden
              ? ['Hides ', h('b', `${hidden.toLocaleString('en-IE')} older ${hidden === 1 ? 'purchase' : 'purchases'}`), ', none is deleted']
              : [h('b', 'Nothing'), ' is older than this day']),
        );
        note.hidden = false;
      } catch (failure) {
        if (mine !== asked) return;
        note.hidden = failure.code === 'future';
        if (failure.code === 'future') refuse(failure, form);
        else note.replaceChildren(UNCHECKED);
      }
    }
    form.classList.add('sw-form');
    form.append(
      h('header.deck-card', kit.sky(), h('.deck-in', h('p.sw-note', 'Purchases since'), h('.field.sw-amountfield', input), all)),
      h('.deck-body', h('p.hint', 'Older ones are hidden from every page, and kept.')),
      foot,
    );
    p.changed();
    return h('.in.deck.sw.sw-tracking', bar('Purchases'), form);
  }

  // The bar that comes up from the bottom once something is changed: what it does, and Save.
  function saveBar(...parts) {
    const foot = h('.sw-savebar', { inert: true }, parts);
    // It is inside its form. Named by its id, it would be the form of the page under this one.
    $('.save', foot).removeAttribute('form');
    foot.show = (on) => {
      foot.classList.toggle('on', on);
      foot.inert = !on;
    };
    return foot;
  }

  // The piggy looks over the bar, jumps for it once and is gone. Nothing waits for it but the page's going.
  function cheer(foot) {
    if (kit.calm() || !window.Piggy) return null;
    const holder = h('.sw-pig', { 'aria-hidden': 'true' });
    const box = document.createElement('div');
    holder.attachShadow({ mode: 'open' }).append(box);
    foot.append(holder);
    const pet = new Piggy(box);
    pet.start(() => {});
    pet.now(...pet.rise(false), ...pet.cheer(1, 16), pet.wait(0.3, 'happy'));
    // It goes with the page it is on.
    setTimeout(() => pet.stop(), 2600);
    return wait(1250);
  }

  const MOST_BUDGET = 1e12; // the most the server takes, in the currency's smallest unit
  const UNCHECKED = 'Couldn’t check what this changes.';

  // ---- budgets over time

  const BEGINNING = 'beginning';
  const keyOfBudget = (entry) => entry.first || BEGINNING;
  // An earlier budget comes translated at the rate of its own time, one of several it had: so it is only about that.
  const earlierCash = (entry) =>
    entry.translated === null ? wholeCash(entry.amount, entry.currency) : `~${wholeCash(entry.translated, entry.rate.to)}`;
  const entryTitle = (entry) => {
    if (entry.amount !== null) {
      const cash = entry.phase === 'earlier' ? earlierCash(entry) : shownCash(entry.amount, entry.currency);
      return `${cash} ${entry.matched ? rhythm(entry) : `a ${entry.every}`}`;
    }
    if (entry.phase === 'now') return budgetTitle();
    return entry.phase === 'earlier' ? 'No budget' : 'No regular transfer yet';
  };
  const titled = (entry) => [
    entryTitle(entry),
    entry.phase === 'earlier'
      ? entry.translated !== null && bankFigure(entry.amount, entry.currency, entry.rate)
      : bankCash(entry.amount, entry.currency),
  ];
  // The other budgets over time, the accounts that count and the first day shown, under the budget of now.
  function aroundIt(entry) {
    const { entries } = house().budgets;
    const others = entries.filter((one) => one !== entry);
    const until = (one) =>
      one.phase === 'later' ? `from ${shortDay(one.first)}` : one.phase === 'now' ? 'now' : `until ${shortDay(one.last)}`;
    return [
      house().banks.some((bank) => bank.accounts.length) && [section('Accounts in the budget'), h('.facts', countRows(house().banks))],
      section(others.length ? 'Other budgets' : 'Earlier or later', plus('Add a budget', 'budget', 'new')),
      others.length > 0 && h('.facts', others.map((one) => fact('budget', keyOfBudget(one), titled(one), until(one)))),
      h('.facts.apart', fact('tracking', null, 'Purchases since', house().trackFrom ? shortDay(house().trackFrom) : 'The beginning')),
    ];
  }

  // The weekday of a day, 1 for Monday, or its day of the month.
  const dayOf = (date, every) =>
    every === 'month' ? +date.slice(8) : ((new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7) + 1;

  // Whether a period of this rhythm begins on the date. A month's last day stands for a later day it lacks.
  const beginsOn = (date, every, on) =>
    every === 'day' ||
    dayOf(date, every) === on ||
    (every === 'month' && dayOf(date, every) < on && dayOf(addDays(date, 1), every) === 1);
  // The first such date from this one, going on (1) or back (-1).
  function nearest(date, every, on, step) {
    while (!beginsOn(date, every, on)) date = addDays(date, step);
    return date;
  }

  // One budget, to add or to change. The one of now, opened from Settings, has what goes with it underneath.
  function budgetPage(p) {
    const under = stack[stack.indexOf(p) - 1]?.name;
    const isMain = under !== 'budget' && under !== 'budgets';
    const { entries, current, next } = house().budgets;
    const isCurrent = p.name === 'budgets' || p.id === 'current';
    const wanted = isCurrent ? (current || next) && keyOfBudget(current || next) : p.id;
    const entry = entries.find((one) => keyOfBudget(one) === wanted);
    const isNew = p.id === 'new' || (isCurrent && !entry);
    if (!isNew && !entry) return plainPage('Budget', h('.none', h('h3', 'This budget is no longer here')));
    const key = entry && keyOfBudget(entry);
    const now = house().budget;
    // The budget of now is not in force: its old amount is not said.
    const none = entry?.phase === 'now' && lapsed();
    const currency = entry?.currency.code && !none ? entry.currency : now.currency;
    // One set by hand in a currency the accounts no longer have is to be typed anew.
    const amountWas = entry && !entry.matched && entry.currency.code === currency.code ? entry.amount : null;
    // The transfer in use, or the one the app would follow once matching is on again.
    const usual = (inUse() || now.transfers.find((one) => one.choice))?.id || '';
    const startEvery = entry && !entry.matched ? entry.every : entry?.every === 'month' ? 'month' : 'week';
    const draft = {
      first: entry ? entry.first : view.page.today,
      matched: entry?.matched ?? false,
      pick: entry?.pick || usual,
      amount: amountWas,
      // Set by hand, an automatic budget starts from its weeks, as the days it was frozen in were never its own.
      every: startEvery,
      day: entry?.day || (entry?.first === '' ? 1 : dayOf(entry?.first || view.page.today, startEvery)),
    };
    // Only what differs from this was changed by the person: the accounts' switches in the form are saved by themselves.
    const drawnFrom = JSON.stringify(draft);
    // Only the budget that has no first day may go without one.
    const mayBlank = entry?.first === '';
    const transfer = () => now.transfers.find((one) => one.id === draft.pick);
    const pickOf = (id) => (now.transfers.find((one) => one.id === id)?.choice ? '' : id);
    const dayFor = () => (draft.matched && transfer() ? transfer().day : draft.every === 'day' ? 0 : draft.day);
    // Whether a budget with this first day keeps the day it was stored with: the 31st stays that on 28 February.
    const isOwn = (date) => date === entry?.first && !entry.matched && draft.every === entry.every;
    // The first day from this one, going on (1) or back (-1), that gives the budget the weekday or day of the month chosen.
    function starting(date, step) {
      const on = dayFor();
      const found = nearest(date, draft.every, on, step);
      return isOwn(found) && on !== entry.day ? nearest(addDays(found, step), draft.every, on, step) : found;
    }
    // The first day of the draft, which the page names and Save sends. It is the next that fits. Only where the first day
    // was changed by hand, or the budget is not today's, is it the one before, if the next would leave days without a
    // budget, give today to an older one or come after this budget's own end.
    function firstOf() {
      if (!draft.first || draft.matched) return draft.first;
      const [on, back] = [starting(draft.first, 1), starting(draft.first, -1)];
      if (byWhen()) return on;
      const before = entry && entries[entries.indexOf(entry) + 1];
      if (!before) return !entry || entry.phase === 'later' ? on : back;
      const until = isNow && present && draft.first < periodStart() ? periodStart() : entry.last;
      return until && on > until && back > before.first ? back : on;
    }
    const change = () => ({
      first: firstOf(),
      matched: draft.matched,
      pick: draft.matched ? pickOf(draft.pick) : '',
      amount: draft.matched ? 0 : draft.amount || 0,
      every: draft.matched && transfer() ? transfer().every : draft.every,
      day: dayFor(),
    });
    const complete = () => (draft.first || mayBlank) && (draft.matched || draft.amount > 0);
    const isChanged = () =>
      isNew
        ? complete()
        : draft.first !== entry.first ||
          draft.matched !== entry.matched ||
          (draft.matched
            ? draft.pick !== (entry.pick || usual) ||
              // Days frozen before its transfer was known have another rhythm than the transfer's.
              (entry.matched && !!transfer() && transfer().every !== entry.every)
            : draft.amount !== amountWas || draft.every !== entry.every || draft.day !== entry.day);

    const act = saveButton(isNew ? 'Add' : 'Save');

    // ---- from when: the budget of today is the budget of the past periods it covers too

    // 'now' starts a budget of its own with this period, 'next' with the one after, and 'all' changes this one.
    let from = 'now';
    let choice = null;
    let deciding = false;
    const isNow = entry?.phase === 'now';
    const present = view.page.period;
    // Where its first day is changed by hand, that day says from when.
    const byWhen = () => isNow && !!present?.last && draft.first === entry.first;
    const covers = entry?.periods > 1;
    const when = () => (byWhen() ? from : 'all');
    const reachesBack = () => isNow && isChanged();
    // With none before it, a budget moved later leaves the weeks it had with none. The list is newest first.
    const movesFirst = () => !isNew && entries.at(-1) === entry && firstOf() > entry.first;
    // The day there is a budget again: the one picked, or the next budget's where the pick is past its start.
    const budgetAgain = () => (entry.last && firstOf() > entry.last ? addDays(entry.last, 1) : firstOf());
    // Unless no week that can be seen would be left without a budget.
    const leavesWithout = (o) => movesFirst() && budgetAgain() > view.page.trackFrom && o.span?.from < budgetAgain();
    // The first day of the present period, which the figures give cut where tracking began inside it.
    function periodStart() {
      const { first: start } = present;
      if (start !== view.page.trackFrom) return start;
      const uncut = nearest(start, entry.every, entry.day, -1);
      return uncut > entry.first ? uncut : entry.first;
    }
    // The budget from now on: the draft, begun on the first day of its rhythm from the start of this period or of the
    // next, or from the later day it was given.
    function fromNow(which = 'now') {
      const start = which === 'next' ? addDays(present.last, 1) : periodStart();
      const given = firstOf();
      const base = given > start ? given : start;
      // A week begun before the transfer's day would have its amount, and the next one would have it again.
      const t = draft.matched && !(given > start) && transfer();
      return { ...change(), first: t ? nearest(base, t.every, t.day, 1) : draft.matched ? base : starting(base, 1) };
    }
    // What a save sends, which is also what is asked about before it. A change that begins later than this budget did is a
    // budget of its own, and this one keeps the days before it: moved instead, it would hand them to the budget before.
    function target(chosen = when()) {
      if (isNew) return ['POST', '', change()];
      if (chosen === 'keep') return ['POST', '', afterKeeping()];
      const whole = chosen === 'all' || (chosen === 'now' && byWhen() && !covers);
      const sent = whole ? change() : fromNow(chosen);
      const moved = whole && !byWhen();
      return moved || sent.first === entry.first ? ['PUT', `/${key}`, sent] : ['POST', '', sent];
    }
    // Whether what a save sends begins later than the time chosen says it does.
    const startsLater = ({ first: begins }) => begins > (from === 'next' ? addDays(present.last, 1) : periodStart());
    // The budget that stays on for the earlier weeks hands over on its transfer's day, or one would count twice.
    function afterKeeping() {
      const t = draft.matched && transfer();
      return { ...change(), ...(t && { first: nearest(draft.first, t.every, t.day, 1) }) };
    }
    // Whether the budget kept from that day is this one over again.
    function isTwin() {
      const kept = afterKeeping();
      return (
        draft.matched === entry.matched &&
        kept.every === entry.every &&
        (draft.matched ? draft.pick === (entry.pick || usual) : draft.amount === entry.amount && kept.day === entry.day)
      );
    }
    function askEarlier(go) {
      const heading = `What about earlier ${entry.every}s?`;
      const none = `No budget before ${shortDay(budgetAgain())}`;
      // Past the next budget's start, there are no weeks left for this one to be kept before.
      if (budgetAgain() < firstOf()) {
        return budget.ask({ heading, yes: none, no: 'Keep editing', act: async () => go('all') });
      }
      const twin = isTwin();
      const { first: begins } = afterKeeping();
      budget.ask({
        heading,
        yes:
          twin || begins === firstOf()
            ? `Keep it for earlier ${entry.every}s`
            : `Start on ${shortDay(begins)}, keep earlier ${entry.every}s`,
        no: none,
        plain: true,
        // A second budget like this one would change nothing, so there is nothing to save.
        act: async () => {
          if (twin) return void setTimeout(() => top() === p && pop(), 420);
          if (!cutsNext(afterKeeping().first)) go('keep');
        },
        other: () => go('all'),
      });
    }
    // Begun after the next budget does, it would cut that one short and leave this one as it is.
    function cutsNext(begins) {
      if (!entry.last || begins <= entry.last) return false;
      const next = day(addDays(entry.last, 1), { weekday: 'short', day: 'numeric', month: 'short' });
      beside(first, `The next budget begins first, on ${next}.`);
      return true;
    }
    // Only for a budget whose first day was changed by hand.
    async function decide() {
      if (deciding) return;
      deciding = true;
      // Read at the press: the note can arrive while this waits for its own answer.
      const read = heard === told;
      const values = JSON.stringify(target('all'));
      const answered = () => (known?.values === values ? known.outlook : undefined);
      let outlook;
      try {
        // An answer for these very values serves, however late it came.
        outlook = await (answered() ||
          Promise.race([api('POST', `/api/budgets/${key}/preview`, change()).then((o) => learn(values, o)), wait(8000)]));
        outlook ||= answered();
      } catch (failure) {
        return refuse(failure, form);
      } finally {
        deciding = false;
      }
      if (top() !== p || JSON.stringify(target('all')) !== values) return;
      // No answer: say so, and let the next press ask again.
      if (!outlook) return unchecked();
      const go = (chosen) => {
        choice = chosen;
        form.requestSubmit();
      };
      if (leavesWithout(outlook)) return askEarlier(go);
      // Saved with no question, it is the note that says what changes.
      // A note that came only since the press is left up to be read, and the next press saves.
      const quietly = (chosen) => {
        if (heard !== told) return hold();
        if (read || note.hidden) return go(chosen);
      };
      if (!reachesBack()) return quietly('all');
      if (!present || !outlook.span || outlook.span.from >= periodStart()) return quietly('all');
      // A new start that “From …” could not keep, being before this period or the only change, is saved as
      // written, as the note above Save says.
      const dateAlone =
        draft.matched === entry.matched &&
        (draft.matched
          ? draft.pick === (entry.pick || usual)
          : draft.amount === entry.amount &&
            draft.every === entry.every &&
            (draft.every === 'day' || draft.day === entry.day));
      if (draft.first !== entry.first && (dateAlone || firstOf() < periodStart())) return quietly('all');
      const { first: begins } = fromNow();
      if (cutsNext(begins)) return;
      const seen = outlook.changes - outlook.hidden;
      // Every earlier week it would change is hidden, so they are left as they are.
      if (outlook.hidden && seen <= 1 && !(outlook.span.to < periodStart())) return quietly('now');
      const start =
        begins === periodStart()
          ? `From ${present.every === 'day' ? 'today' : `this ${present.every}`}`
          : `From ${day(begins, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(begins, view.page.today) })}`;
      budget.ask({
        heading: `Change earlier ${present.every}s too?`,
        yes: start,
        no: `All ${seen} ${outlook.length || 'period'}s too`,
        plain: true,
        act: async () => go('now'),
        other: () => go('all'),
      });
    }
    const form = saving(p, act, {
      check: () => {
        if (!draft.first && !mayBlank) {
          beside(first, 'Choose the day it starts on.');
          return false;
        }
        if (!draft.matched && !(draft.amount > 0)) {
          explain(new kit.Failure('bad-request', 'amount'), form);
          return false;
        }
        // Save replaces it only once the page has said so.
        if (followedAgain() && noneYet.textContent === 'No budget yet') {
          p.changed();
          return false;
        }
        if (choice) return true;
        if (byWhen()) {
          if (cutsNext(target()[2].first)) return false;
          return heard === told || hold();
        }
        if (!reachesBack() && !movesFirst()) return heard === told || hold();
        decide();
        return false;
      },
      save: async () => {
        const [method, path, body] = choice ? target(choice) : target();
        choice = null;
        // A preview still to come would be of the budgets as they were.
        clearTimeout(timer);
        asked++;
        await api(method, `/api/budgets${path}`, body);
      },
      done: () => cheer(foot),
    });
    form.classList.add('sw-form');
    const note = h('.note', { id: 'budget-note', hidden: true, 'aria-live': 'polite' });
    const unit = present?.every || 'week';
    const whens = [
      ['now', unit === 'day' ? 'Today' : `This ${unit}`],
      ['next', unit === 'day' ? 'Tomorrow' : `Next ${unit}`],
      ...(covers ? [['all', 'Earlier too']] : []),
    ];
    const whenSeg = isNow && segments('from', whens, from, (value) => {
      from = value;
      p.changed();
    }, 'From when', true);
    const foot = saveBar(whenSeg, note, act);
    // An account switched on can bring the transfer back under an amount typed where there was none.
    const followedAgain = () => !!none && !lapsed() && !draft.matched;
    p.changed = () => {
      if (noneYet) noneYet.textContent = followedAgain() ? `Following ${budgetTitle()} again` : 'No budget yet';
      const changed = isChanged();
      marks(form, act, changed && !!complete());
      form.toggleAttribute('data-changed', JSON.stringify(draft) !== drawnFrom && (changed || (!isNew && draft.amount === 0)));
      foot.show(changed && !!complete());
      if (whenSeg) whenSeg.hidden = !byWhen();
      // Unless its first day was changed by hand, today's budget keeps it, and the bar says from when the change holds.
      const shown = byWhen() ? draft.first : firstOf();
      if (input.value !== shown) input.set(shown);
      preview();
    };

    // ---- what the change would do, from the server, as it alone works out the days

    let asked = 0;
    let timer;
    let told = '';
    // The values the note has answered, and those a press of Save is waiting for it to answer.
    let heard = '';
    let waiting = '';
    // The last answer about a change, and the values it was about.
    let known;
    const learn = (values, outlook) => (known = { values, outlook }).outlook;
    function hold() {
      const mine = asked;
      const values = told;
      waiting = values;
      // A preview with no answer must not keep the budget from being saved.
      setTimeout(() => {
        if (mine === asked && waiting === values) unchecked();
      }, 8000);
      return false;
    }
    function unchecked() {
      heard = told;
      waiting = '';
      note.replaceChildren(UNCHECKED);
      note.hidden = false;
    }
    function preview() {
      clearTimeout(timer);
      const mine = ++asked;
      if (!complete() || (!isNew && !isChanged())) {
        told = heard = waiting = '';
        note.hidden = true;
        return;
      }
      const [method, path, body] = target();
      // What the note says is of other values.
      const values = JSON.stringify([method, path, body]);
      if (values !== told) {
        note.classList.add('old');
        heard = waiting = '';
      }
      told = values;
      timer = setTimeout(async () => {
        try {
          const outlook = learn(values, await api('POST', `/api/budgets${path}/preview`, body));
          if (mine !== asked) return;
          $('.wrong', first.closest('.row'))?.remove();
          const said = byWhen() ? shortly(outlook, body) : outlookWords(outlook);
          note.hidden = !said.length;
          note.classList.remove('old');
          note.replaceChildren(...said);
          const pressed = waiting === values;
          heard = values;
          waiting = '';
          // What Save would do besides what its page already says is read first, and saved with the next press.
          const more = byWhen() ? from === 'all' || outlook.opens || outlook.until || startsLater(body) : !said.plain;
          if (pressed && !more && top() === p) form.requestSubmit();
        } catch (failure) {
          if (mine !== asked) return;
          heard = values;
          waiting = '';
          note.classList.remove('old');
          note.hidden = failure.code === 'same-day';
          if (failure.code === 'same-day') refuse(failure, form);
          else note.replaceChildren(UNCHECKED);
        }
      }, 200);
    }

    const weekdayShort = (date) => day(date, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });
    // For the budget of now, the one thing that matters about when: the day it begins, or how much of the past it
    // changes.
    function shortly(o, body) {
      const words = [];
      if (from === 'all' && body.first === entry.first) {
        words.push('Changes ', h('b', `${o.changes || 'no'} ${o.changes === 1 ? unit : `${unit}s`}`), o.span ? `, since ${shortDay(o.span.from)}` : '');
        if (o.hidden) words.push(`, ${o.hidden} of them hidden`);
      } else words.push('From ', h('b', weekdayShort(body.first || nearest(view.page.today, body.every, body.day, -1))));
      if (o.opens) words.push(`, with a short ${unit} until ${shortDay(addDays(o.opens, -1))}`);
      if (o.until) words.push(`, until ${shortDay(o.until)}`);
      return words;
    }

    // The budget before this one, which ends the day before it begins.
    const earlier = () =>
      entries
        .filter((one) => one !== entry && one.first < firstOf())
        .sort((a, b) => a.first.localeCompare(b.first))
        .at(-1);
    function outlookWords(o) {
      const words = [];
      // Where one of two answers is still to be chosen, what changes is not yet known.
      const either = leavesWithout(o) && budgetAgain() === firstOf();
      if (o.changes && !either) {
        const each = o.length || 'period';
        words.push('Changes ', h('b', `${o.changes} ${o.changes === 1 ? each : `${each}s`}`), o.span ? ` from ${shortDay(o.span.from)}. ` : '. ');
        if (o.hidden) words.push(`${o.hidden === o.changes ? 'All' : o.hidden} of them hidden. `);
      }
      // A budget that keeps its days moves nothing about the ones around it.
      const same =
        !isNew && firstOf() === entry.first && draft.matched === entry.matched && o.every === entry.every && o.day === entry.day;
      if (!same) {
        const was = earlier();
        if (o.before && !(was && was.amount === null)) {
          words.push(`${was && was.amount !== null ? entryTitle(was) : 'The budget before it'} ends on ${shortDay(o.before)}. `);
        }
        // Only one of two answers may open with a short period.
        if (o.opens && !either) words.push(`The first whole ${o.every} begins on ${shortDay(o.opens)}. `);
        if (o.until) words.push(`Runs until ${shortDay(o.until)}.`);
      }
      if (!words.length) return Object.assign(['From ', h('b', draft.first ? weekdayShort(firstOf()) : 'the beginning')], { plain: true });
      return words;
    }

    // ---- the blue: how much, how often and from which day

    const input = kit.dateField({
      name: 'first',
      id: 'first',
      label: 'Starts from',
      value: draft.first,
      say: longDay,
      empty: mayBlank ? 'The beginning' : 'Choose a day',
      about: () => ({ today: view.page.today, clear: mayBlank && !!input.value }),
    });
    input.setAttribute('aria-describedby', 'budget-note');
    const first = input;
    input.addEventListener('input', () => {
      draft.first = input.value;
      if (draft.first && draft.every !== 'day') draft.day = isOwn(draft.first) ? entry.day : dayOf(draft.first, draft.every);
      paint();
      p.changed();
    });

    // Set for an earlier budget that is translated, whose own rate this page goes by.
    const past = entry && entry.translated !== null ? entry : null;
    // The transfer that is the budget, or would be once saved, or nothing.
    function followed() {
      const kept = !none && entry?.matched && entry.amount !== null && draft.pick === (entry.pick || usual) && { ...entry, from: entry.source, last: '' };
      // An earlier budget had its own amount, not what the transfer brings now, and reads as it does in the list.
      const had = entry?.phase === 'earlier' && kept;
      return had || transfer() || kept || null;
    }
    const symbol = currencySymbol(currency.code);
    const written = (value) =>
      value ? kit.writeNumber(value / 10 ** currency.decimals, currency.decimals, { least: 0, grouped: true }) : '';

    const amount = h('input', {
      type: 'text',
      name: 'amount',
      inputmode: currency.decimals ? 'decimal' : 'numeric',
      autocomplete: 'off',
      enterkeyhint: 'done',
      placeholder: '0',
      'aria-label': 'Amount',
      'aria-describedby': 'amount-unfit',
      value: written(draft.amount),
    });
    const mirror = h('span', { 'aria-hidden': 'true' });
    const typed = h('label.sw-typed', symbol && h('span.unit', { 'aria-hidden': 'true' }, symbol), h('span.sw-grow', mirror, amount));
    const translated = h('small.bankfig');
    // Not a .wrong, which typing takes away from a field.
    const unfit = h('small.unfit', { id: 'amount-unfit', role: 'alert', hidden: true });
    const check = () => {
      const text = amount.value.trim();
      const value = kit.parseAmount(text, currency.decimals);
      // A number past what a browser counts exactly is not read at all.
      const over = value > MOST_BUDGET || (value === null && /^\d{14,}([.,]\d*)?$/.test(text.replace(/[\s,]/g, '')));
      const said = over
        ? 'That amount is too large.'
        : !text || value > 0
          ? ''
          : value === 0 || text.startsWith('-')
            ? 'Type an amount above 0.'
            : 'Type a plain number, such as 300.';
      unfit.textContent = said;
      unfit.hidden = !said;
      // An earlier budget with no saved rate has none: today’s is not its own.
      const line = entry?.phase === 'earlier' ? (past?.rate ?? null) : house().rate;
      const shown = !over && value > 0 && inOwn(value, currency, line);
      translated.textContent = shown ? `${past ? '~' : ''}${shown}${rateDay(line)}` : '';
    };
    amount.addEventListener('input', () => {
      const value = kit.parseAmount(amount.value, currency.decimals) ?? 0;
      draft.amount = value > MOST_BUDGET ? 0 : value;
      check();
      size();
      less.disabled = !(draft.amount > step());
    });
    // About a fiftieth of what the budget began as, in a round figure.
    const step = () => {
      const base = Math.max(1, ((entry?.amount || transfer()?.amount || 25000) / 10 ** currency.decimals) / 50);
      const grain = 10 ** Math.floor(Math.log10(base));
      const lead = base / grain;
      return (lead < 1.5 ? 1 : lead < 3.5 ? 2 : lead < 7.5 ? 5 : 10) * grain * 10 ** currency.decimals;
    };
    // Goes to the next whole step, so that an uneven amount becomes an even one.
    function nudge(by) {
      byHand();
      const at = (draft.amount || 0) / step();
      draft.amount = Math.max(step(), (by > 0 ? Math.floor(at + 1) : Math.ceil(at - 1)) * step());
      amount.value = written(draft.amount);
      check();
      paint();
      p.changed();
    }
    const less = h('button.sw-step', { type: 'button', 'aria-label': `Less, by ${wholeCash(step(), currency)}`, onclick: () => nudge(-1) }, MINUS());
    const more = h('button.sw-step', { type: 'button', 'aria-label': `More, by ${wholeCash(step(), currency)}`, onclick: () => nudge(1) }, icons.plus());
    const figure = h('button.sw-followed', { type: 'button' });
    figure.addEventListener('click', () => {
      byHand();
      p.changed();
      amount.focus();
      amount.select();
    });
    const amountRow = h('.sw-amount', less, typed, figure, more);

    // The figure takes the size that its room and its length allow.
    function size() {
      mirror.textContent = amount.value || '0';
      const text = draft.matched ? figure.textContent : `${symbol || ''}${amount.value || '0'}`;
      const width = amountRow.clientWidth || Math.min(app.clientWidth, 420) - 48;
      const free = width - (draft.matched ? 30 : 124);
      vars(amountRow, { '--size': `${Math.max(22, Math.min(76, free / (text.length * 0.6 + 0.12)))}px` });
    }
    new ResizeObserver(size).observe(amountRow);

    const toggle = h('input.switch', { type: 'checkbox', role: 'switch', id: 'matched', checked: draft.matched });
    toggle.addEventListener('change', () => {
      if (toggle.checked) draft.matched = true;
      else takeOver();
      paint();
      p.changed();
    });
    // Set by hand, the fields start from what was matched.
    function takeOver(pressed) {
      const shown = followed() || inUse();
      draft.matched = false;
      if ((pressed || draft.amount === null) && shown) Object.assign(draft, { amount: shown.amount, every: shown.every, day: shown.day });
      amount.value = written(draft.amount);
      check();
    }
    // Whatever is pressed on the blue is then the person's own, and the transfer is no longer followed. Only Save keeps it.
    function byHand() {
      if (!draft.matched) return;
      toggle.checked = false;
      takeOver(true);
      paint();
    }

    const EVERY = [
      ['day', 'Every day'],
      ['week', 'Every week'],
      ['month', 'Every month'],
    ];
    const often = segments('every', EVERY, draft.every, (every) => {
      byHand();
      draft.every = every;
      // A weekday's number means nothing in a month, nor a day of the month in a week.
      draft.day =
        every === 'day' ? 0 : every === entry?.every && entry.day && draft.first === entry.first ? entry.day : draft.first && !byWhen() ? dayOf(draft.first, every) : 1;
      paint();
      p.changed();
    }, 'How often', true);
    const cells = h('.sw-cells', { role: 'group', 'aria-label': 'Starts on' });
    cells.addEventListener('click', (e) => {
      const cell = e.target.closest('button');
      if (!cell) return;
      byHand();
      draft.day = +cell.value;
      paint();
      p.changed();
    });
    const starts = h('p.sw-starts', { 'aria-live': 'polite' });
    const noneYet = none && h('p.sw-note', 'No budget yet');
    const card = h(
      'header.deck-card',
      kit.sky(),
      h('.deck-in', noneYet, h('.field.sw-amountfield', amountRow, translated, unfit), often, cells, starts),
    );

    // ---- the paper: the transfer it follows, its first day, and all that goes with the budget of now

    const several = now.transfers.length > 1 || mustPick();
    const come = h('.sw-fold', h('div'));
    function paintSource() {
      const shown = followed();
      const said = shown
        ? shown.last && `Last came ${day(shown.last, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(shown.last, view.page.today) })}`
        : mustPick()
          ? 'Pick the one that is the budget'
          : now.looked
            ? 'No regular transfer has been found'
            : 'Still looking for a regular transfer';
      if (several) return ($('.sw-came', come).textContent = said || '');
      come.firstChild.replaceChildren(
        shown?.from
          ? h('.row.fact', h('span.t', h('b', 'From'), said && h('small', said)), h('span.val', shown.from))
          : h('p.hint', said || ''),
      );
    }
    if (several)
      come.firstChild.append(
        choices(
          'pick',
          now.transfers.map((one) => ({
            value: one.id,
            title: [`${shownCash(one.amount, currency)} ${rhythm(one)}`, bankCash(one.amount, currency)],
            hint: one.from ? `From ${one.from}` : one.own ? 'From one of your accounts' : 'From outside',
          })),
          draft.pick,
        ),
        h('p.hint.sw-came'),
      );
    form.addEventListener('change', (e) => {
      if (e.target.name !== 'pick') return;
      draft.pick = e.target.value;
      paint();
      p.changed();
    });

    let drawn = '';
    function paint() {
      const shown = draft.matched ? followed() : draft;
      const { every, day: on } = shown || { every: '', day: 0 };
      amountRow.classList.toggle('follows', draft.matched);
      typed.hidden = draft.matched;
      figure.hidden = !draft.matched;
      less.disabled = !draft.matched && !(draft.amount > step());
      // Of an earlier budget it is what it was then.
      const had = draft.matched && shown && entry?.phase === 'earlier' && shown.phase === 'earlier';
      const said = !draft.matched ? '' : shown ? (had ? earlierCash(entry) : shownCash(shown.amount, currency)) : none ? 'No budget yet' : mustPick() ? 'Pick one' : now.looked ? 'None yet' : 'Looking';
      figure.replaceChildren(said);
      // Said once: where there is no amount, in its place.
      if (noneYet) noneYet.hidden = draft.matched && !shown;
      figure.setAttribute('aria-label', shown ? `Set ${said} by hand` : 'Set by hand');
      if (draft.matched) {
        const bank = shown && (had ? past && bankFigure(past.amount, past.currency, past.rate) : bankCash(shown.amount, currency));
        translated.replaceChildren(...(bank ? [...bank.childNodes] : []));
      }
      size();
      vars(often, { '--i': Math.max(0, EVERY.findIndex(([value]) => value === every)) });
      often.classList.toggle('unset', !every);
      for (const radio of $$('input', often)) radio.checked = radio.value === every;
      if (drawn !== every) {
        drawn = every;
        cells.className = `sw-cells by-${every}`;
        const names = every === 'week' ? WEEKDAYS : every === 'month' ? Array.from({ length: 31 }, (_, i) => ordinal(i + 1)) : [];
        cells.replaceChildren(...names.map((name, i) => h('button', { type: 'button', value: i + 1, 'aria-label': name }, every === 'week' ? name.slice(0, 2) : i + 1)));
        if (card.isConnected && !kit.calm())
          [...cells.children].forEach((cell, i) => move(cell, [{ opacity: 0, transform: 'scale(.7)' }, { opacity: 1, transform: 'none' }], { duration: 320, delay: i * (every === 'week' ? 24 : 7) }));
      }
      [...cells.children].forEach((cell) => cell.setAttribute('aria-pressed', String(+cell.value === on)));
      starts.textContent =
        every === 'week'
          ? `Starts on ${WEEKDAYS[on - 1]}`
          : every === 'month'
            ? `Starts on the ${ordinal(on)}${on > 28 ? ', or the month’s last day' : ''}`
            : every === 'day'
              ? 'Starts each morning'
              : '';
      come.classList.toggle('open', draft.matched);
      come.inert = !draft.matched;
      paintSource();
    }

    const remove = !isNew && entries.length > 1 && h(
      'button.quiet.leave',
      { type: 'button', name: 'remove', onclick: () => removeBudget(entry, remove) },
      'Remove this budget',
    );
    form.append(
      card,
      h(
        '.deck-body',
        h(
          '.facts',
          h('label.row.fact', { for: 'matched' }, h('span.t', h('b', 'Follow a transfer')), toggle),
          come,
          // With no budget in force, a start at the beginning would read against it.
          h('.row.fact.sw-first', { hidden: !!none && !draft.first }, h('label.t', { for: 'first' }, h('b', isNew || none || entry.phase === 'later' ? 'Starts' : 'Since')), input),
          entry?.last && h('.row.fact', h('span.t', h('b', 'Until')), h('span.val', longDay(entry.last))),
        ),
        isMain && isCurrent && aroundIt(entry),
        remove,
      ),
      foot,
    );
    check();
    paint();
    if (isNew || isChanged()) p.changed();
    else if (whenSeg) whenSeg.hidden = !byWhen();
    return h('.in.deck.sw.sw-budget', bar(isNew ? 'New budget' : 'Budget'), form);
  }
  const MINUS = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4.5 10h11"></path></svg>',
  );

  function removeBudget(entry, button) {
    if (house().budgets.entries.length < 2) return beside(button, REFUSED['only-budget'][1]);
    const before = house().budgets.entries.filter((one) => one.first < entry.first).length > 0;
    budget.ask({
      heading: `Remove ${entryTitle(entry)}?`,
      body: `${before ? 'The budget before it carries on over its days.' : 'Its days have no budget after this.'} The periods it covers are worked out again.`,
      yes: 'Remove budget',
      no: 'Keep it',
      act: async () => {
        try {
          await api('DELETE', `/api/budgets/${keyOfBudget(entry)}`);
        } catch (failure) {
          if (failure.code !== 'only-budget') throw failure;
          return beside(button, REFUSED['only-budget'][1]);
        }
        await readAgain();
        setTimeout(pop, 420);
      },
    });
  }

  budget.budgetWords = { shownCash, bankCash, budgetTitle, entryTitle, lapsed };
  // Home opens budgets where none is set yet.
  Object.assign(budget.views, { budgets: budgetPage, budget: budgetPage, tracking: trackingPage });
}
