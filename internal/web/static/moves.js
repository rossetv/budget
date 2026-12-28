'use strict';
// The sheets where the owner of shares enters purchases and sales, and corrects the typed count.
{
  const { h, icons, api, words, toast, day, decimalsOf, writeNumber, parseAmount, shake } = kit;
  const { amountOf, priceOf, unitsOf } = budget.assetWords;

  // The most rows the server takes at once.
  const MOST = 500;

  const today = () => budget.view.page.today;
  const dayWords = (date) => day(date, { day: 'numeric', month: 'short', year: 'numeric' });
  // What a worth is worth at: an old or typed price is not today's.
  function worthAt({ asset }) {
    const { price_day: at, typed, old } = asset;
    if (!at || !(typed || old)) return 'now';
    return `at the price of ${day(at, { day: 'numeric', month: 'short', ...kit.yearOf(at, today()) })}`;
  }
  const purchases = (n) => `${n} ${n === 1 ? 'purchase' : 'purchases'}`;
  // A number of units, as unitsOf writes it, without the word.
  const bare = (units) => (units / 1e8).toLocaleString('en-IE', { maximumFractionDigits: 8 });
  // Of purchases partly sold: what is left, and what was paid for that, where it is known.
  const stillYours = (left, paid) => [`${unitsOf(left)} of them are still yours.`, paid === null ? '' : [' You paid ', paid, ' for those.']];
  const percent = (g) => `${g < 0 ? '−' : '+'}${(Math.abs(g) / 100).toFixed(1)}%`;
  const tone = (n) => (n < 0 ? 'mv-down' : 'mv-up');

  // What changed hands: units times price, rounded half up, with the fee paid on top or taken off. Whole numbers
  // throughout, so that no cent is lost to a float.
  function inAll({ kind, units, price, fee }, code) {
    const scale = 10n ** BigInt(14 - decimalsOf(code));
    const gross = Number((BigInt(units) * BigInt(price) + scale / 2n) / scale);
    return kind === 'buy' ? gross + fee : gross - fee;
  }

  // Money of one holding: in the person's currency where the server's answer gave it so, else in its own. A price,
  // and what was typed, are always in its own.
  function sums(holding, theirs) {
    const code = holding.asset.currency;
    const own = (cents) => amountOf(cents, code);
    const money = theirs ? (cents) => kit.cash(cents, theirs.currency) : own;
    const sign = (say, cents) => `${cents < 0 ? '−' : '+'}\u2060${say(Math.abs(cents))}`;
    const signed = (cents) => sign(money, cents);
    // An amount with the holding's own small beside it, where the two differ.
    const beside = (say) => (cents, typed) => (theirs ? [say(cents), ' ', h('small.mv-own', say === signed ? sign(own, typed) : own(typed))] : say(cents));
    return {
      decimals: decimalsOf(code),
      money,
      signed,
      both: beside(money),
      bothSigned: beside(signed),
      price: (micros) => priceOf(micros, code),
      inAll: (move) => inAll(move, code),
      name: kit.currencyName(code),
    };
  }

  // A change's figures as they are shown.
  const shown = (change) => (change.theirs ? { ...change, own: change.theirs.own, changed_sales: change.theirs.changed_sales } : change);
  // What a sale made is about where the purchases entered so far may not cover it whole.
  const about = (partial) => (partial ? '~' : '');

  // The last price known on or before a day, or null: a later price would make up what was paid.
  function knownPrice(holding, date) {
    const { asset, closes } = holding;
    const latest = asset.price === null || asset.price_day > date ? null : [asset.price_day, asset.price];
    const close = closes.findLast(([at]) => at <= date) || null;
    return latest && (!close || latest[0] > close[0]) ? latest : close;
  }

  function priceHint(holding, kind, date, known) {
    const { price } = sums(holding);
    const put = `Put in what you ${kind === 'buy' ? 'paid' : 'got'}.`;
    if (!known) {
      const coming = holding.history === 'coming' ? ' Older prices are not here yet.' : '';
      return `No price is known for that day.${coming} ${put}`;
    }
    const [at, value] = known;
    if (holding.asset.typed) return `The price you typed on ${dayWords(at)} is ${price(value)}. ${put}`;
    if (!holding.closes.length) return `The latest price known is ${price(value)}, of ${dayWords(at)}. ${put}`;
    return `It closed at ${price(value)} on ${dayWords(at)}. ${put}`;
  }

  // ---- typing

  const numberInput = (name, value, more) =>
    h('input', { type: 'text', name, inputmode: 'decimal', autocomplete: 'off', placeholder: '0', value, ...more });
  const writePrice = (micros) => writeNumber(micros / 1e6, 6, { least: 2 });
  const writeUnits = (units) => writeNumber(units / 1e8, 8);

  // A day that has come, picked in the calendar.
  const dayField = (label, value, more) =>
    kit.dateField({
      label,
      value,
      say: (of) => day(of, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' }),
      empty: 'Choose a day',
      about: () => ({ today: today(), max: today(), clear: false }),
      ...more,
    });

  // With nothing to say, the field is marked and the sentence is left to the box that sums up.
  function wrong(input, said) {
    const holder = input.closest('.field');
    holder.querySelector('.wrong')?.remove();
    if (said) holder.append(h('small.wrong', { role: 'alert' }, said));
    input.setAttribute('aria-invalid', 'true');
    shake(input);
  }

  // What the server and the form say of a field that will not do.
  const FIELDS = {
    day: 'Choose a day, today or earlier.',
    units: 'Enter how many, more than zero.',
    price: 'Enter the price of one.',
    fee: 'Enter the fee, or leave it empty.',
  };
  const notNumber = (input, decimals) => budget.assetWords.notNumber(input.value, decimals);

  // ---- what a sheet shares

  // A box that sums up what is typed. plan() gives { idle } when there is not enough to ask about, else
  // { ask, show }. An answer to an older question is thrown away.
  function preview(plan) {
    const box = h('.mv-sum', { role: 'status', 'aria-atomic': 'true' });
    let asked = 0;
    let timer;
    let question = '';
    const put = (parts) => {
      box.classList.remove('mv-stale');
      // The same words again are not read out again.
      if (parts.map((part) => part.textContent).join('') !== box.textContent) box.replaceChildren(...parts);
    };
    function touch() {
      const next = plan();
      const key = next.key || '';
      // Leaving a field fires change after input; the same question is not asked again.
      if (key && key === question) return;
      question = key;
      const mine = ++asked;
      clearTimeout(timer);
      if (next.idle) return put(next.idle);
      box.classList.add('mv-stale');
      timer = setTimeout(async () => {
        let parts;
        try {
          const answer = await next.ask();
          if (mine !== asked) return;
          parts = next.show(answer);
        } catch (failure) {
          if (mine !== asked) return;
          question = '';
          const head = {
            'short-sale': failure.problem?.sale?.id ? 'A sale would be left short' : 'That is more than you had',
            'too-large': 'Too large',
          }[failure.code];
          parts = [h('b', head || 'Couldn’t work it out just now'), h('span', words(failure))];
        }
        put(parts);
      }, 350);
    }
    // Figures from before the sheet was shut are asked for again.
    const again = () => {
      question = '';
      touch();
    };
    return { box, touch, again };
  }

  function raise(title, form) {
    budget.raise([h('h2', { id: 'sheet-title' }, title), form], { cls: 'mv' });
  }

  // Puts other parts into the open sheet: the heading and the sheet stay, the old parts go as the new ones come, and
  // the sheet's edge travels to its new height.
  function turn(...parts) {
    const panel = budget.sheet.querySelector('.panel');
    const body = panel.querySelector('.sheet-body');
    const old = body.cloneNode(true);
    old.inert = true;
    old.classList.add('mv-gone');
    for (const [side, value] of [['top', 'offsetTop'], ['left', 'offsetLeft'], ['width', 'offsetWidth'], ['height', 'offsetHeight']]) old.style[side] = `${body[value]}px`;
    const tall = panel.offsetHeight;
    body.replaceChildren(...parts);
    body.scrollTop = 0;
    if (!kit.calm()) {
      panel.append(old);
      kit.move(panel, [{ height: `${tall}px` }, { height: `${panel.offsetHeight}px` }], { duration: 340 });
      kit.move(old, [{ opacity: 1 }, { opacity: 0 }], { duration: 140, easing: 'ease-out', fill: 'both' }).finished.finally(() => old.remove());
      kit.move(body, [{ opacity: 0 }, { opacity: 0, offset: 0.2 }, { opacity: 1 }], { duration: 300, easing: 'linear' });
    }
    panel.focus({ preventScroll: true });
  }

  // Entries begun and not saved stay, so that shutting the sheet by mistake loses nothing.
  const drafts = new Map();
  function resume(key, title, holding, build) {
    let draft = drafts.get(key);
    const kept = draft?.form.hasAttribute('data-changed');
    if (!kept) {
      draft = build();
      drafts.set(key, draft);
    }
    draft.again.hidden = !kept;
    raise(title, draft.form);
    draft.show(holding);
  }
  const startAgain = (key, open) =>
    h(
      '.mv-again',
      { hidden: true },
      h('span.hint', 'This is what you had typed.'),
      h(
        'button.quiet.acc-link',
        {
          type: 'button',
          onclick: () => {
            drafts.delete(key);
            open();
          },
        },
        'Start again',
      ),
    );

  // A button loses the focus while it is disabled: it goes back, unless the person has gone elsewhere.
  function refocus(button) {
    if (document.activeElement === document.body) button.focus();
  }

  // Sends a form once at a time. A refusal stays on the form, with all that was typed: refused() gives the
  // field at fault and what to say of it, or words for the form, or nothing for the usual ones. unsure is as
  // saving's in pages.js, and so is named. resume on what comes back asks again, for a form opened again while still
  // not known.
  function submits(form, button, { send, done, refused, unsure, named }) {
    const said = h('p.wrong.mv-refused', { role: 'alert', hidden: true });
    button.before(said);
    const say = (text) => {
      said.textContent = text;
      said.hidden = !text;
    };
    // The failure of a save with no answer that is still to be settled, and whether that is being asked about now.
    let doubt = null;
    let asking = false;
    form.addEventListener('input', (e) => {
      form.dataset.changed = '';
      e.target.removeAttribute('aria-invalid');
      if (!doubt) say('');
    });
    const shown = () => form.isConnected && !form.closest('[data-leaving]');
    async function settle() {
      if (!doubt || asking) return;
      asking = true;
      let kept;
      try {
        kept = await unsure(shown);
      } catch (failure) {
        return toast(shown() ? words(failure) : `${named()}: not confirmed`);
      } finally {
        asking = false;
      }
      if (kept === null) return toast(`${named()}: not confirmed`);
      doubt = null;
      if (kept) return done(null, shown());
      say('Not saved');
      button.disabled = false;
      refocus(button);
      if (!shown()) toast(`${named()} was not added.`);
    }
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (button.disabled) return;
      say('');
      const body = send();
      if (!body) return;
      button.disabled = true;
      form.setAttribute('aria-busy', 'true');
      let answer;
      try {
        answer = await body();
      } catch (failure) {
        form.removeAttribute('aria-busy');
        if (unsure && kit.unanswered(failure)) {
          // The button stays off until it is known whether this was kept.
          doubt = failure;
          say('Not confirmed');
          return settle();
        }
        button.disabled = false;
        if (!form.isConnected) return toast(`Not saved. ${words(failure)}`);
        const at = refused(failure);
        if (Array.isArray(at)) wrong(...at);
        else say(at || `Not saved. ${words(failure)}`);
        refocus(button);
        return;
      }
      form.removeAttribute('data-changed');
      // Shut, or another sheet in its place, while it was being saved: that one is left alone.
      await done(answer, form.isConnected);
    });
    say.resume = settle;
    return say;
  }

  async function saved(open, said) {
    if (open) budget.shut();
    await budget.reread();
    toast(said, true);
  }

  // The line about the total, and one for each other sale whose result changes.
  function totalLine(change, id) {
    if (change.held !== change.was) {
      return `Your total goes from ${unitsOf(change.was)} to ${unitsOf(change.held)}.`;
    }
    const counted = change.in_count.includes(id) ? 'It is already in your count, so your' : 'Your';
    return `${counted} total stays ${unitsOf(change.held)}.`;
  }
  // A change can alter what other sales made.
  function changedLines(change, { signed }) {
    const view = shown(change);
    return view.changed_sales.map((sale) => {
      const after = view.own.moves.find((one) => one.id === sale.id);
      const made = (cents) => (cents === null ? 'not known' : about(view.own.provisional || after?.made_on < sale.units) + signed(cents));
      return `What your sale of ${unitsOf(sale.units)} on ${dayWords(sale.day)} made changes from ${made(sale.was)} to ${made(sale.made)}.`;
    });
  }
  const lines = (texts) => texts.map((text) => h('span', text));

  // ---- one purchase or sale, new or changed

  // Those a save from this page is known to have made: another, still not confirmed, is not to take one for its own.
  const claimed = new Set();
  const claim = (ids) => ids?.forEach((id) => claimed.add(id));

  // What the dating form says above its fields.
  const undatedLine = ({ undated }) => `${unitsOf(undated)} with no date`;

  // The count is part of the key, so that a draft never offers units that have their day by now.
  const dateKey = ({ asset, own }) => `date:${asset.id}:${own.undated}`;

  // dating is the purchase form opened to give units with no date a day: theirs to choose, so none is filled in.
  function oneForm(kind, holding, move, dating) {
    const buy = kind === 'buy';
    const key = dating ? dateKey(holding) : `${kind}:${holding.asset.id}`;
    const url = `/api/assets/${holding.asset.id}/moves`;
    const { decimals, name } = sums(holding);
    const date = dayField('Day', move?.day || (dating ? '' : today()), {
      name: 'day',
      // A later day would add new units, which is what "I bought" is for.
      ...(dating && { about: () => ({ today: today(), max: holding.own.count.day, clear: false }) }),
    });
    const units = numberInput('units', move ? writeUnits(move.units) : dating ? writeUnits(holding.own.undated) : '');
    const fee = numberInput('fee', move?.fee ? writeNumber(move.fee / 10 ** decimals, decimals, { least: decimals }) : '', {
      placeholder: 'Optional',
    });
    const price = numberInput('price', move ? writePrice(move.price) : '');
    const priceField = kit.field(`Price of one, in ${name}`, price, ' ');
    const hint = priceField.querySelector('.hint');
    hint.id = 'mv-price-hint';
    price.setAttribute('aria-describedby', hint.id);
    // The price is the person's once typed or cleared; only a change of day fills an emptied one again.
    let own = !!move;

    const fill = () => {
      const known = date.value ? knownPrice(holding, date.value) : null;
      if (!own) price.value = known ? writePrice(known[1]) : '';
      hint.textContent = date.value ? priceHint(holding, kind, date.value, known) : '';
    };

    // What is typed as a move, or the first field that will not do.
    function read() {
      const value = {
        kind,
        day: date.value,
        units: parseAmount(units.value, 8),
        price: parseAmount(price.value, 6),
        fee: fee.value.trim() ? parseAmount(fee.value, decimals) : 0,
      };
      if (!value.day || value.day > today()) return { bad: date, said: FIELDS.day };
      if (!value.units) return { bad: units, said: notNumber(units, 8) || FIELDS.units };
      if (value.price === null) return { bad: price, said: notNumber(price, 6) || FIELDS.price };
      if (value.fee === null) return { bad: fee, said: notNumber(fee, decimals) || FIELDS.fee };
      return { value };
    }

    const request = (value, dry) =>
      move
        ? api('PUT', `${url}/${move.id}`, { move: value, dry })
        : api('POST', url, { moves: [value], skip_known: false, dry });

    function sum(change, value) {
      const money = sums(holding, change.theirs);
      const view = shown(change);
      const id = move?.id || change.added[0];
      const after = view.own.moves.find((one) => one.id === id);
      // The same move in the holding's own currency.
      const typed = change.own.moves.find((one) => one.id === id);
      const paid = money.both(change.theirs ? after.in_all : money.inAll(value), money.inAll(value));
      const texts = [];
      const head = [buy ? 'You paid ' : 'You got ', paid];
      if (buy) {
        if (!after.left) texts.push('These units are all sold since.');
        else {
          if (after.left < after.units) texts.push(stillYours(after.left, after.paid === null ? null : money.both(after.paid, typed.paid)));
          texts.push(
            after.worth === null
              ? 'What it is worth now is not known.'
              : [
                  'Worth ',
                  money.both(after.worth, typed.worth),
                  ` ${worthAt(holding)}`,
                  // No gain is given across a jump in the price.
                  after.grown === null ? '' : [', ', money.bothSigned(after.grown, typed.grown)],
                  after.growth === null ? '' : ` (${percent(after.growth)})`,
                ],
          );
        }
      } else {
        if (after.made !== null) {
          head.push(', and made ', about(view.own.provisional || after.made_on < after.units), money.bothSigned(after.made, typed.made));
        }
        // With units whose cost is known, only a jump in the price since they were bought keeps it from being said.
        if (after.made === null && after.made_on) texts.push('What it made is not known: the price changed scale since those units were bought.');
        else if (after.made === null) texts.push('What it made is not known: no purchase with a date covers it.');
        else if (after.made_on < after.units) {
          texts.push(`That is for ${unitsOf(after.made_on)} only: the rest have no date.`);
        } else texts.push('It takes the units you bought first.');
      }
      return [h('b', head), ...lines([...texts, totalLine(change, id), ...changedLines(change, money)])];
    }

    // Those the box has been told of, which the holding the page was opened from may be too old to have.
    const seen = new Set();
    const tried = async (value) => {
      const change = await request(value, true);
      for (const one of change.own.moves) seen.add(one.id);
      return change;
    };

    const summed = preview(() => {
      const { value } = read();
      if (!value) {
        const huge = [notNumber(units, 8), notNumber(price, 6), notNumber(fee, decimals)].find(Boolean);
        return {
          idle: huge
            ? [h('b', 'Too large'), h('span', huge)]
            : [h('b', buy ? 'What you paid shows here' : 'What you got shows here'), h('span', date.value ? 'Units times price, and the fee.' : 'Choose the day first.')],
        };
      }
      return { key: JSON.stringify(value), ask: () => tried(value), show: (change) => sum(change, value) };
    });

    const button = h('button.btn.main.wide', { type: 'submit' }, h('span', move ? 'Save' : 'Add it'), icons.tick());
    const again = startAgain(key, () => (dating ? dateUndated(holding) : add(kind, holding)));
    const line = dating && h('p.ask');
    const form = h(
      'form.mv-form',
      { novalidate: true },
      again,
      line,
      kit.field('Day', date),
      h('.two', kit.field('How many', units), kit.field(`Fee, in ${name}`, fee)),
      priceField,
      summed.box,
      button,
    );
    price.addEventListener('input', () => (own = true));
    date.addEventListener('input', () => {
      if (!price.value) own = false;
    });
    const update = (e) => {
      if (e.target !== price) fill();
      summed.touch();
    };
    form.addEventListener('input', update);
    form.addEventListener('change', update);
    const inputs = { day: date, units, price, fee };
    let had;
    let sent;
    const sender = submits(form, button, {
      // Adding twice would make two purchases or sales.
      unsure: move
        ? null
        : async (shown) => {
            const now = await kit.readAnew(() => api('GET', `/api/assets/${holding.asset.id}`), shown);
            const same = (m) => m.kind === sent.kind && m.day === sent.day && m.units === sent.units;
            // The box may have failed to work it out while the server was silent.
            if (now) summed.again();
            if (!now) return null;
            const made = now.own.moves.find((m) => !had.has(m.id) && !claimed.has(m.id) && same(m));
            if (made) claim([made.id]);
            return !!made;
          },
      named: () => holding.asset.name,
      send() {
        const { value, bad, said } = read();
        if (bad) return wrong(bad, said);
        had = new Set([...seen, ...holding.own.moves.map((m) => m.id)]);
        sent = value;
        return () => request(value, false);
      },
      refused(failure) {
        // The box says the sentence already.
        if (failure.code === 'short-sale') return [units, ''];
        const field = failure.field?.split('.').at(-1);
        return failure.code === 'bad-request' && inputs[field] ? [inputs[field], FIELDS[field]] : null;
      },
      done(answer, stillOpen) {
        claim(answer?.added);
        // Started again while this one was not known, there is another draft by now.
        if (!move && drafts.get(key)?.form === form) drafts.delete(key);
        return saved(stillOpen, move ? 'Saved' : 'Added');
      },
    });
    const show = (next) => {
      holding = next;
      if (line) line.textContent = undatedLine(holding.own);
      fill();
      summed.again();
      sender.resume();
    };
    return { form, again, show };
  }

  const add = (kind, holding) =>
    resume(`${kind}:${holding.asset.id}`, kind === 'buy' ? 'What you bought' : 'What you sold', holding, () =>
      oneForm(kind, holding),
    );

  const dateUndated = (holding) =>
    resume(dateKey(holding), 'When you bought them', holding, () => oneForm('buy', holding, null, true));

  // ---- several purchases

  const commas = () => writeNumber(1.5, 1)[1] === ',';

  // The order this person writes a day in, and the names of the months as they and the app write them.
  function monthFirst() {
    const parts = new Intl.DateTimeFormat(navigator.language, { calendar: 'gregory', timeZone: 'UTC' })
      .formatToParts(Date.UTC(2006, 0, 2))
      .map((part) => part.type);
    return parts.indexOf('month') < parts.indexOf('day');
  }
  function monthNamed(word) {
    const want = word.toLowerCase().replace(/\.$/, '');
    for (const language of [navigator.language, 'en-GB', 'en-US']) {
      for (const month of ['short', 'long']) {
        const format = new Intl.DateTimeFormat(language, { month, calendar: 'gregory', timeZone: 'UTC' });
        for (let i = 0; i < 12; i++) {
          if (format.format(Date.UTC(2006, i, 1)).toLowerCase().replace(/\.$/, '') === want) return i + 1;
        }
      }
    }
    return 0;
  }

  // A day as written in a spreadsheet, or null. twoWays says the day and the month could have been the other
  // way about.
  function readDay(text) {
    let y;
    let m;
    let d;
    let twoWays = false;
    let found;
    if ((found = /^(\d{4})([-/.])(\d{1,2})\2(\d{1,2})$/.exec(text))) [, y, , m, d] = found;
    else if ((found = /^(\d{1,2})([-/.])(\d{1,2})\2(\d{4}|\d\d)$/.exec(text))) {
      const [, first, , second] = found;
      [d, m] = monthFirst() ? [second, first] : [first, second];
      y = found[4];
      twoWays = +first <= 12 && +second <= 12 && +first !== +second;
    } else if ((found = /^(\d{1,2})[- ](\p{L}+\.?)[- ](\d{4}|\d\d)$/u.exec(text))) {
      [, d, , y] = found;
      m = monthNamed(found[2]);
    } else if ((found = /^(\p{L}+\.?) (\d{1,2}),? (\d{4})$/u.exec(text))) {
      [, , d, y] = found;
      m = monthNamed(found[1]);
    } else return null;
    if (y.length === 2) y = `20${y}`;
    const at = new Date(Date.UTC(y, m - 1, d));
    if (at.getUTCFullYear() !== +y || at.getUTCMonth() !== m - 1 || at.getUTCDate() !== +d) return null;
    return { day: at.toISOString().slice(0, 10), twoWays };
  }

  // The cells of a copied row: parted by tabs or semicolons, else by commas where those cannot be decimal marks.
  function cellsOf(line) {
    let cells;
    if (line.includes('\t')) cells = line.split('\t');
    else if (line.includes(';')) cells = line.split(';');
    else if (commas()) cells = line.split(/,\s+/);
    // A comma inside quotes parts thousands.
    else cells = line.split(/,(?=(?:[^"]*"[^"]*")*[^"]*$)/);
    cells = cells.map((cell) => cell.trim().replace(/^"(.*)"$/, '$1'));
    while (cells.length && !cells.at(-1)) cells.pop();
    return cells;
  }

  // The same day a month on, or the last of that month, never past today.
  function monthOn(date) {
    const [y, m, d] = date.split('-').map(Number);
    const last = new Date(Date.UTC(y, m + 1, 0)).getUTCDate();
    const next = new Date(Date.UTC(y, m, Math.min(d, last))).toISOString().slice(0, 10);
    return next > today() ? today() : next;
  }

  function severalForm(holding) {
    const key = `several:${holding.asset.id}`;
    const url = `/api/assets/${holding.asset.id}/moves`;
    const rows = [];
    const list = h('.mv-rows');
    const dayOf = (row) => (row.date.type === 'text' ? readDay(row.date.value.trim())?.day || '' : row.date.value);

    // A price that was filled in says which day it is of.
    const fill = (row) => {
      let known = null;
      if (!row.own) {
        const date = dayOf(row);
        known = date ? knownPrice(holding, date) : null;
        row.price.value = known ? writePrice(known[1]) : '';
      }
      row.of.textContent = known ? `Price of ${dayWords(known[0])}` : '';
      row.of.hidden = !known;
    };
    // A row nobody has put anything in is left out.
    const blank = (row) => !row.pasted && !row.units.value.trim() && !(row.own && row.price.value.trim());

    function read(row) {
      const value = {
        kind: 'buy',
        day: dayOf(row),
        units: parseAmount(row.units.value, 8),
        price: parseAmount(row.price.value, 6),
        fee: 0,
      };
      if (!value.day) return { field: 'day', said: row.pasted ? 'This day can’t be read.' : FIELDS.day };
      if (value.day > today()) return { field: 'day', said: 'That day is still to come.' };
      if (!value.units) return { field: 'units', said: notNumber(row.units, 8) || FIELDS.units };
      if (value.price === null) return { field: 'price', said: notNumber(row.price, 6) || FIELDS.price };
      return { value };
    }

    const inputOf = (row, field) => ({ day: row.date, units: row.units, price: row.price })[field];
    function mark(row, field, said) {
      for (const input of [row.date, row.units, row.price]) {
        input.classList.remove('bad');
        input.removeAttribute('aria-invalid');
      }
      const input = field ? inputOf(row, field) : null;
      input?.classList.add('bad');
      input?.setAttribute('aria-invalid', 'true');
      row.wrong.textContent = said || '';
      row.wrong.hidden = !said;
    }
    // Pasted rows say at once what is wrong with them; typed ones once the field is left.
    const check = (row) => {
      const { value, field, said } = read(row);
      const typed = value || (!row.pasted && !inputOf(row, field).value.trim());
      mark(row, typed ? '' : field, typed ? '' : said);
    };

    function label() {
      rows.forEach((row, i) => {
        const { type, value } = row.date;
        const said = type === 'text' ? '' : `, ${value ? day(value, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }) : 'Choose a day'}`;
        row.date.setAttribute('aria-label', `Day, row ${i + 1}${said}`);
        row.units.setAttribute('aria-label', `How many, row ${i + 1}`);
        row.price.setAttribute('aria-label', `Price of one, row ${i + 1}`);
        row.out.setAttribute('aria-label', `Take out row ${i + 1}`);
        row.of.id = `mv-of-${i + 1}`;
        row.price.setAttribute('aria-describedby', row.of.id);
      });
    }

    // Once for all the pasted days that could be read the other way round.
    const dayNote = h('p.hint.mv-days', { role: 'status', hidden: true });
    function daysNote() {
      const found = rows.find((row) => row.twoWays)?.twoWays;
      dayNote.hidden = !found;
      if (!found) return;
      const order = monthFirst() ? 'month/day/year' : 'day/month/year';
      const said = day(found.day, { day: 'numeric', month: 'long', year: 'numeric' });
      dayNote.textContent = `Days were read as ${order}, so ${found.text} is ${said}. Check them.`;
    }

    function takeOut(row) {
      rows.splice(rows.indexOf(row), 1);
      row.el.remove();
      daysNote();
    }

    // { date } for a row of one's own; { cells, line } for a pasted one.
    function newRow({ date, cells, line }) {
      const row = { pasted: !!cells };
      let typedDay = '';
      let units = '';
      let price = '';
      if (cells) {
        // A row of any other shape stays whole, in its first field.
        const whole = cells.length < 2 || cells.length > 3;
        const text = whole ? line.trim() : cells[0];
        const read = readDay(text);
        date = read?.day || '';
        typedDay = read ? '' : text;
        if (!whole) [, units, price = ''] = cells;
        if (read?.twoWays) row.twoWays = { text, day: read.day };
      }
      row.date = typedDay ? h('input', { type: 'text', autocomplete: 'off', value: typedDay }) : picker(date);
      row.units = numberInput(false, units);
      row.price = numberInput(false, price);
      row.own = !!price;
      row.of = h('small.mv-of', { hidden: true });
      row.wrong = h('small.wrong', { role: 'alert', hidden: true });
      row.known = h('small.mv-known', { hidden: true }, 'Already here, so it is not added again');
      row.out = h(
        'button.mv-out',
        {
          type: 'button',
          onclick: () => {
            const at = rows.indexOf(row);
            takeOut(row);
            label();
            form.dataset.changed = '';
            (rows[at]?.units || another).focus();
            summed.touch();
          },
        },
        icons.cross(),
      );
      // Each box has its own name where there is no room for a line of them over the rows.
      const boxed = (name, control) => h('.mv-box', h('span', { 'aria-hidden': 'true' }, name), control);
      row.el = h('.mv-row', boxed('Day', row.date), boxed('How many', row.units), boxed('Price', row.price), row.out, row.of, row.wrong, row.known);
      row.price.addEventListener('input', () => {
        row.own = true;
        // A field's description is read out even where it is hidden.
        row.of.hidden = true;
        row.of.textContent = '';
      });
      const changed = () => {
        row.twoWays = null;
        daysNote();
        if (!row.price.value) row.own = false;
        fill(row);
      };
      function picker(value) {
        const field = dayField('Day', value);
        field.addEventListener('input', () => {
          changed();
          label();
        });
        return field;
      }
      if (typedDay) {
        const typed = row.date;
        typed.addEventListener('input', changed);
        typed.addEventListener('change', () => {
          changed();
          // A day that can now be read goes back to the calendar.
          const read = readDay(typed.value.trim());
          if (!read) return;
          const focused = document.activeElement === typed;
          row.date = picker(read.day);
          typed.replaceWith(row.date);
          label();
          if (focused) row.date.focus();
        });
      }
      row.el.addEventListener('change', () => check(row));
      row.el.addEventListener('input', (e) => {
        mark(row);
        row.known.hidden = true;
        // A pick in the calendar is no change event.
        if (e.target === row.date && e.target.type !== 'text') check(row);
      });
      rows.push(row);
      list.append(row.el);
      fill(row);
      if (cells) check(row);
      return row;
    }

    function ready() {
      const good = [];
      for (const row of rows) {
        const { value } = read(row);
        if (value && !blank(row)) good.push({ row, value });
      }
      return good;
    }

    const request = (moves, dry) => api('POST', url, { moves, skip_known: true, dry });

    function sum(change, good) {
      const money = sums(holding, change.theirs);
      const theirs = change.theirs?.added;
      for (const row of rows) row.known.hidden = !change.known.some((known) => good[known.row]?.row === row);
      const added = shown(change).own.moves.filter((move) => change.added.includes(move.id));
      const left = rows.filter((row) => !blank(row)).length - good.length;
      const incomplete = left ? [`${left === 1 ? '1 row is' : `${left} rows are`} not complete yet.`] : [];
      if (!added.length) return [h('b', 'Nothing new to add'), ...lines(['These are all here already.', ...incomplete])];
      const total = (list, of) => list.reduce((all, move) => all + of(move), 0);
      // What they come to in the holding's own currency, from what was typed.
      const typed = total(change.own.moves.filter((move) => change.added.includes(move.id)), money.inAll);
      // A purchase all sold since has no worth of its own.
      const kept = added.filter((move) => move.left);
      const texts = [];
      if (!kept.length) texts.push('These units are all sold since.');
      else if (added.some((move) => move.left < move.units)) {
        const paid = kept.some((move) => move.paid === null) ? null : money.money(theirs ? theirs.paid : total(kept, (move) => move.paid));
        texts.push(stillYours(total(kept, (move) => move.left), paid));
      }
      if (kept.some((move) => move.worth === null)) texts.push('What they are worth now is not known.');
      else if (kept.length) {
        const worth = theirs ? theirs.worth : total(kept, (move) => move.worth);
        const grown = theirs ? theirs.grown : kept.some((move) => move.grown === null) ? null : total(kept, (move) => move.grown);
        texts.push(`Worth ${money.money(worth)} ${worthAt(holding)}${grown === null ? '' : `, ${money.signed(grown)}`}`);
      }
      texts.push(
        totalLine(change),
        ...changedLines(change, money),
        ...incomplete,
      );
      return [h('b', `${purchases(added.length)}, `, money.both(theirs ? theirs.in_all : typed, typed)), ...lines(texts)];
    }

    const summed = preview(() => {
      const good = ready();
      if (!good.length) {
        return { idle: [h('b', 'Nothing to add yet'), h('span', 'Put in how many you bought each day.')] };
      }
      const moves = good.map(({ value }) => value);
      const typed = rows.filter((row) => !blank(row)).map((row) => [dayOf(row), row.units.value, row.price.value]);
      return { key: JSON.stringify(typed), ask: () => request(moves, true), show: (change) => sum(change, good) };
    });

    const tooMany = (n) => `That would make ${n} rows, and ${MOST} can be added at once. Add them in parts.`;
    const another = h(
      'button.quiet.acc-link.mv-another',
      {
        type: 'button',
        onclick: () => {
          if (rows.length >= MOST) return say(tooMany(rows.length + 1));
          const last = rows.at(-1) && dayOf(rows.at(-1));
          const row = newRow({ date: last ? monthOn(last) : today() });
          label();
          row.units.focus();
          summed.touch();
        },
      },
      'Another one',
    );

    function paste(e) {
      if (addCopied(e.clipboardData.getData('text'))) e.preventDefault();
    }

    // Whether the text was taken as rows.
    function addCopied(text) {
      const copied = text.split(/\r\n?|\n/).filter((line) => line.trim());
      // A header names the columns and holds no figure.
      if (copied.length > 1 && !/\d/.test(copied[0])) copied.shift();
      if (!copied.length) return false;
      const table = copied.length > 1 || /[\t;]/.test(copied[0]);
      const first = cellsOf(copied[0]);
      // Anything else is a paste into the one field.
      if (!table && !(first.length === 3 && readDay(first[0]))) return false;
      const used = rows.filter((row) => !blank(row));
      if (used.length + copied.length > MOST) {
        say(tooMany(used.length + copied.length));
        return true;
      }
      for (const row of rows.filter(blank)) takeOut(row);
      for (const line of copied) newRow({ cells: cellsOf(line), line });
      daysNote();
      label();
      say('');
      form.dataset.changed = '';
      summed.touch();
      return true;
    }

    const pasteRows = h(
      'button.quiet.acc-link',
      {
        type: 'button',
        onclick: async () => {
          let text;
          try {
            text = await navigator.clipboard.readText();
          } catch {
            return toast('Couldn’t read what you copied');
          }
          if (!addCopied(text)) toast('No rows copied');
        },
      },
      'Paste rows',
    );

    const button = h('button.btn.main.wide', { type: 'submit' }, h('span', 'Add them'), icons.tick());
    const again = startAgain(key, () => several(holding));
    const form = h(
      'form.mv-form',
      { novalidate: true },
      again,
      dayNote,
      h('.mv-row.mv-top', { 'aria-hidden': 'true' }, h('span', 'Day'), h('span', 'How many'), h('span', 'Price')),
      list,
      h('.mv-more', another, pasteRows),
      summed.box,
      h('.mv-foot', button),
    );
    form.addEventListener('input', summed.touch);
    form.addEventListener('change', summed.touch);

    let sent = [];
    const say = submits(form, button, {
      send() {
        sent = rows.filter((row) => !blank(row));
        if (!sent.length) {
          const row = rows[0] || newRow({ date: today() });
          label();
          mark(row, 'units', FIELDS.units);
          return shake(row.units);
        }
        const moves = [];
        let first;
        for (const row of sent) {
          const { value, field, said } = read(row);
          if (value) moves.push(value);
          else {
            mark(row, field, said);
            first ||= inputOf(row, field);
          }
        }
        if (first) return shake(first);
        return () => request(moves, false);
      },
      refused(failure) {
        const [, i, field] = /^moves\.(\d+)\.(\w+)$/.exec(failure.field) || [];
        const row = sent[i];
        if (row && inputOf(row, field)) {
          mark(row, field, FIELDS[field]);
          shake(inputOf(row, field));
          return 'Nothing was added. Put right the row marked.';
        }
        return failure.field === 'moves' ? 'That is more purchases and sales than one holding can have.' : null;
      },
      async done(change, stillOpen) {
        drafts.delete(key);
        claim(change.added);
        const n = change.added.length;
        if (!change.known.length) return saved(stillOpen, `${purchases(n)} added`);
        if (stillOpen) added(change);
        else toast(skippedToo(change), true);
        await budget.reread();
      },
    });
    const show = (next) => {
      holding = next;
      if (!rows.length) newRow({ date: today() });
      for (const row of rows) fill(row);
      label();
      budget.sheet.querySelector('.panel').addEventListener('paste', paste);
      summed.again();
    };
    return { form, again, show };
  }

  const knownWords = (known) => `${dayWords(known.day)}, ${unitsOf(known.units)}`;

  // The same in one line, for a sheet that was shut while it was being saved.
  function skippedToo({ added, known }) {
    const named = known.slice(0, 3).map(knownWords);
    if (known.length > named.length) named.push(`${known.length - named.length} more`);
    const done = added.length ? `${purchases(added.length)} added` : 'Nothing was added';
    return `${done}. Already here: ${named.join('; ')}.`;
  }

  // What came of several, when some were there already.
  function added(change) {
    const n = change.added.length;
    budget.raise(
      [
        h('h2', { id: 'sheet-title' }, n ? `${purchases(n)} added` : 'Nothing was added'),
        h('p.ask', 'Already here, so not added again:'),
        h(
          'ul.mv-there',
          change.known.map((known) => h('li', knownWords(known))),
        ),
        h('button.btn.wide', { type: 'button', onclick: () => budget.shut() }, h('span', 'Done')),
      ],
      { cls: 'mv' },
    );
  }

  const several = (holding) =>
    resume(`several:${holding.asset.id}`, 'Several you bought', holding, () => severalForm(holding));

  // ---- one move, opened

  // Asks before something is taken away, saying from a dry run what it does.
  async function askAfterTrying(button, refusal, { send, ask }) {
    button.disabled = true;
    refusal.hidden = true;
    let change;
    try {
      change = await send(true);
    } catch (failure) {
      button.disabled = false;
      refusal.textContent = words(failure);
      refusal.hidden = false;
      refocus(button);
      return;
    }
    button.disabled = false;
    // Shut while it was being tried.
    if (!button.isConnected) return;
    const { heading, body, yes, done } = ask(change);
    budget.ask({
      heading,
      body,
      yes,
      no: 'Keep it',
      async act() {
        await send(false);
        await budget.reread();
        toast(done, true);
      },
    });
  }

  function open(move, holding) {
    const money = sums(holding, holding.theirs);
    const figures = holding.theirs?.own ?? holding.own;
    // The move with its money as shown.
    const seen = figures.moves.find((one) => one.id === move.id);
    const buy = move.kind === 'buy';
    const fact = (name, value, cls) => h('div', h('dt', name), h(`dd${cls ? `.${cls}` : ''}`, value));
    const figure = (name, key, say, cls) => fact(name, seen[key] === null ? 'Not known' : say(seen[key], move[key]), seen[key] !== null && cls);
    const facts = [
      fact(buy ? 'You paid' : 'You got', money.both(holding.theirs ? seen.in_all : money.inAll(move), money.inAll(move))),
      fact('Units', bare(move.units)),
      fact('Price of one', money.price(move.price)),
      move.fee > 0 && fact('Fee', amountOf(move.fee, holding.asset.currency)),
    ];
    if (!buy) {
      const partial = figures.provisional || move.made_on < move.units;
      facts.push(
        figure('Made on it', 'made', (made, typed) => [about(partial), money.bothSigned(made, typed)], seen.made !== null && tone(seen.made)),
        seen.made !== null && move.made_on < move.units && fact('Known for', `${unitsOf(move.made_on)} only`),
      );
    } else if (!move.left) facts.push(fact('Still yours', 'None, all sold since'));
    else {
      const grown = (cents, typed) => [money.bothSigned(cents, typed), move.growth === null ? '' : `, ${percent(move.growth)}`];
      facts.push(
        move.left < move.units && fact('Still yours', unitsOf(move.left)),
        // "You paid" is for all of them, and the growth below for these only.
        move.left < move.units && figure('Paid for those', 'paid', money.both),
        figure(`Worth ${worthAt(holding)}`, 'worth', money.both),
        figure('Grown', 'grown', grown, seen.grown !== null && tone(seen.grown)),
        move.yearly !== null && fact('That is, a year', percent(move.yearly), tone(move.yearly)),
      );
    }
    const refusal = h('p.wrong', { role: 'alert', hidden: true });
    const url = `/api/assets/${holding.asset.id}/moves/${move.id}`;
    const title = `${buy ? 'Bought' : 'Sold'} ${dayWords(move.day)}`;
    const remove = h('button.acc-remove.mv-remove', { type: 'button' }, 'Remove it');
    remove.addEventListener('click', () =>
      askAfterTrying(remove, refusal, {
        send: (dry) => api('DELETE', url, { dry }),
        ask: (change) => ({
          heading: `Remove this ${buy ? 'purchase' : 'sale'}?`,
          body: [
            `${title}, ${unitsOf(move.units)}.`,
            totalLine(change),
            ...changedLines(change, sums(holding, change.theirs)),
          ].join(' '),
          yes: 'Remove it',
          done: 'Removed',
        }),
      }),
    );
    const change = () => {
      const { form, show } = oneForm(move.kind, holding, move);
      turn(form);
      show(holding);
    };
    budget.raise(
      [
        h('h2', { id: 'sheet-title' }, title),
        h('dl.mv-facts', facts),
        h('button.btn.wide', { type: 'button', onclick: change }, h('span', 'Change it')),
        refusal,
        remove,
      ],
      { cls: 'mv' },
    );
  }

  // ---- the typed count

  function count(holding) {
    const typed = holding.own.count;
    const moved = holding.own.moves.length > 0;
    const url = `/api/assets/${holding.asset.id}/count`;
    const date = dayField('On this day', typed?.day || today(), { name: 'day' });
    const units = numberInput('units', typed ? writeUnits(typed.units) : '');
    const none = moved ? 'Enter how many you had, or zero.' : 'Enter how many you had, more than zero.';

    function read() {
      const value = { units: parseAmount(units.value, 8), day: date.value };
      if (!value.day || value.day > today()) return { bad: date, said: FIELDS.day };
      if (value.units === null || (!value.units && !moved)) return { bad: units, said: notNumber(units, 8) || none };
      return { value };
    }

    function become(change) {
      const total =
        change.held === change.was
          ? `Your total stays ${unitsOf(change.held)}.`
          : `Your total goes from ${unitsOf(change.was)} to ${unitsOf(change.held)}.`;
      return [
        total,
        `${unitsOf(change.own.dated)} with a date still held, ${unitsOf(change.own.undated)} with none.`,
        ...changedLines(change, sums(holding, change.theirs)),
      ];
    }

    const summed = preview(() => {
      const { value } = read();
      if (!value) return { idle: [h('b', 'What it comes to shows here')] };
      return {
        key: JSON.stringify(value),
        ask: () => api('PUT', url, { ...value, dry: true }),
        show: (change) => {
          const [total, ...rest] = become(change);
          return [h('b', total), ...lines(rest)];
        },
      };
    });

    const button = h('button.btn.main.wide', { type: 'submit' }, h('span', 'Save'), icons.tick());
    const refusal = h('p.wrong', { role: 'alert', hidden: true });
    const clear = typed && moved && h('button.acc-remove.mv-remove', { type: 'button' }, 'Clear the count');
    if (clear) {
      clear.addEventListener('click', () =>
        askAfterTrying(clear, refusal, {
          send: (dry) => api('PUT', url, { clear: true, dry }),
          ask: (change) => ({
            heading: 'Clear the count?',
            body: [...become(change), 'You can set a count again later.'].join(' '),
            yes: 'Clear it',
            done: 'Count cleared',
          }),
        }),
      );
    }
    const form = h(
      'form.mv-form',
      { novalidate: true },
      kit.field('How many you had', units),
      kit.field('On this day', date),
      summed.box,
      button,
      refusal,
      clear,
    );
    form.addEventListener('input', summed.touch);
    form.addEventListener('change', summed.touch);
    const inputs = { units, day: date };
    submits(form, button, {
      send() {
        const { value, bad, said } = read();
        if (bad) return wrong(bad, said);
        return () => api('PUT', url, { ...value, dry: false });
      },
      refused(failure) {
        if (failure.code === 'short-sale') return [units, ''];
        const input = failure.code === 'bad-request' && inputs[failure.field];
        return input ? [input, failure.field === 'day' ? FIELDS.day : none] : null;
      },
      done: (_, stillOpen) => saved(stillOpen, 'Saved'),
    });
    raise('Units you had on a day', form);
    summed.touch();
  }

  budget.moves = { add, date: dateUndated, several, open, count, inAll };
}
