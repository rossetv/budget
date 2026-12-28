'use strict';
// The sheets opened from the goals page: a new goal, one goal and all that can be done with it, and the card at its
// full price.
//
// budget.goalSheets
//   add()  open(id)  putIn(id)  takeOut(id)  bought(id)  celebrate(id, 'half' | 'done')  cheerOn()
// What a goal's own sheet leads to takes its place in the same sheet, and closing that leads back to the goal.
{
  const { $, $$, h, vars, icons, catIcon, drawing, wait, toast, shake, face, parseAmount, writeNumber, currencySymbol } = kit;
  const { day, daysBetween, field, choices, didNotLoad } = kit;
  const G = budget.goals;

  const ico = (shapes, width = 2) =>
    drawing(
      `<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round">${shapes}</svg>`,
    );
  const marks = {
    out: ico('<path d="M5.5 14.5 14.5 5.5M7.5 5.5h7v7"></path>'),
    pause: ico('<path d="M7.5 5v10M12.5 5v10"></path>', 2.2),
    resume: ico('<path d="M7 5.2v9.6l8-4.8z"></path>', 1.9),
    pen: ico('<path d="M4 15.5h3.2L16 6.7a2.3 2.3 0 0 0-3.2-3.2L4 12.3z"></path><path d="m11.6 4.7 3.2 3.2"></path>', 1.7),
  };

  const data = () => G.data();
  const { money } = G;

  // ---- figures as they are typed

  const decimals = () => data().currency.decimals;
  const unitAmount = () => 10 ** decimals();
  const symbol = () => currencySymbol(data().currency.code);
  // A figure as a field shows it. full keeps the decimals of a whole one.
  const written = (amount, full) => {
    const digits = decimals();
    return writeNumber(amount / 10 ** digits, digits, { least: full || amount % 10 ** digits ? digits : 0, grouped: true });
  };
  const read = (input) => parseAmount(input.value, decimals());

  // A field that holds no figure that can be saved is marked, and says why under it.
  function right(input) {
    input.removeAttribute('aria-invalid');
    const box = input.parentNode;
    box.classList.remove('gl-bad');
    if (box.nextSibling?.matches?.('.wrong, .gl-wrong')) box.nextSibling.remove();
  }
  function wrong(input, said) {
    right(input);
    input.setAttribute('aria-invalid', 'true');
    input.parentNode.classList.add('gl-bad');
    // In a .field the app takes .wrong away at the next input, the very one that marks it.
    input.parentNode.after(h(input.closest('.field') ? 'small.gl-wrong' : 'small.wrong', { role: 'alert' }, said));
  }
  const isWrong = (input) => input.hasAttribute('aria-invalid');
  // The same for a price of more than the app can hold.
  function checkPrice(input, price) {
    const most = G.priceOver(price);
    if (most) wrong(input, `Up to ${money(most)}`);
    return most ? 0 : price;
  }

  // Takes no letters or signs, and parts the thousands of a figure as it is typed, unless the person puts their own
  // marks in. Digits and marks that make no figure stay as typed, marked: cut back, they could read as a smaller one.
  function figure(input, onTyped) {
    let was = input.value;
    let own = false;
    input.addEventListener('beforeinput', () => (was = input.value));
    input.addEventListener('input', (e) => {
      if (!input.value) own = false;
      if (e.data?.includes(',') || /Paste|Drop|Replacement/.test(e.inputType)) own = true;
      const grouping = !own && writeNumber(1.5, 1).includes('.');
      const typed = grouping ? input.value.replaceAll(',', '') : input.value;
      if (typed.trim() && !/^[.,]$/.test(typed) && parseAmount(typed, decimals()) === null) {
        // Typed on after the most took its place, the digits are past it all the same, and are not taken.
        if (was === input.dataset.cut && input.value.startsWith(was)) input.value = was;
        else if (!/^[\d.,\s\p{Sc}]+$/u.test(typed)) input.value = was;
        else {
          const huge = typed.replace(/\D/g, '').length > 12;
          wrong(input, huge ? 'Enter a smaller amount' : `Enter a number, such as ${writeNumber(1234.5, decimals())}.`);
          onTyped(0);
        }
        return;
      }
      right(input);
      delete input.dataset.cut;
      if (grouping && /^\d*(\.\d*)?$/.test(typed)) group(input, typed);
      onTyped(read(input) || 0);
    });
  }
  // Writes the thousands apart, leaving the caret after the same digit.
  function group(input, plain) {
    const [whole, ...rest] = plain.split('.');
    const out =
      whole.replace(/^0+(?=\d)/, '').replace(/\B(?=(\d{3})+(?!\d))/g, ',') + (rest.length ? `.${rest.join('.')}` : '');
    if (out === input.value) return;
    const before = input.value.slice(0, input.selectionStart ?? input.value.length).replace(/[^\d.]/g, '').length;
    input.value = out;
    let seen = 0;
    let at = 0;
    while (at < out.length && seen < before) if (/[\d.]/.test(out[at++])) seen++;
    input.setSelectionRange(at, at);
  }
  const figureInput = (attributes) => h('input', { type: 'text', inputmode: 'decimal', autocomplete: 'off', ...attributes });
  // The press that gives the field the focus leaves what is there selected, to be typed over. WebKit would place the
  // cursor as the button comes up, so that is stopped for this press and no other.
  function selectOnFocus(input) {
    let first = false;
    input.addEventListener('mousedown', () => (first = document.activeElement !== input));
    input.addEventListener('mouseup', (e) => first && e.preventDefault());
    input.addEventListener('focus', () => input.select());
  }

  // The day a goal is wanted by. The server takes none that has passed.
  const targetField = (options) =>
    kit.dateField({
      name: 'target',
      label: 'Wanted by',
      empty: 'No date',
      say: G.fullDate,
      about: () => ({ today: data().today, min: data().today }),
      ...options,
    });

  // ---- saving

  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  // Closed, or on its way out: nothing drawn in it is seen, and the person is done with it.
  const away = (el) => !el.isConnected || !!el.closest('[data-leaving]');
  // A save that did not hold, or that nobody can say of yet, keeps what was typed, marked, with a way to try again.
  // Without retry, the mark's button submits the form it is in, and with null there is none. A refusal says why in the
  // server's words. A sign-in that has run out says so, with no Retry, which could not work. Nothing pops up over the
  // sheet's buttons.
  function notSaved(failure, before, retry, state) {
    const out = failure?.code === 'signed-out';
    const mark = h(
      'p.gl-failed',
      { role: 'alert' },
      h('span', { 'aria-hidden': 'true' }, '!'),
      h('span', G.mark(state), (out || ['conflict', 'changed'].includes(failure?.code)) && h('small', failure.message)),
      !out && retry !== null && h('button', retry ? { type: 'button', onclick: retry } : { type: 'submit' }, 'Retry'),
    );
    before.before(mark);
    if (adrift()) $('button', mark)?.focus();
    return mark;
  }
  // Retry only ever repeats what was tried: where the sheet would now send something else, its own button says what,
  // and Retry goes from the mark until it would not. same tells which. The focus goes with it to the sheet, where Enter
  // sends nothing, and so does any other the person has not touched since the try: it too would send what they never
  // asked for.
  function repeats(mark, same) {
    const retry = $('button', mark);
    return (touched) => {
      if (!retry || same() === mark.contains(retry)) return;
      if (same()) return void mark.append(retry);
      if (!touched || retry === document.activeElement) mark.closest('.panel')?.focus({ preventScroll: true });
      retry.remove();
    };
  }
  // Nothing in particular has the focus: what had it is gone or greyed out.
  const adrift = () => document.activeElement === document.body || !!document.activeElement?.matches('#sheet .panel');
  // A sheet just opened, where the focus can still be put in the first field.
  const untouched = (form) => adrift() && !$('.gl-failed', form);
  // A Retry that goes takes the focus with it, so it waits on the sheet meanwhile.
  function unmark(root) {
    const mark = $('.gl-failed', root);
    if (!mark) return;
    if (mark.contains(document.activeElement)) mark.closest('.panel').focus({ preventScroll: true });
    mark.remove();
  }
  // Says that the goal a sheet is about is here no more, and closes it.
  function gone() {
    G.say(kit.words(new kit.Failure('not-found')));
    budget.shut({ whole: true });
  }
  // A save refused because the page now shows another currency than the sheet was drawn in. What was typed there
  // would be read as something else, so the sheet is drawn afresh.
  const recast = (failure, code) => failure?.code === 'changed' && data().currency.code !== code;

  // The save of a form: one at a time, the form taking nothing while it is out, and only the sheet still there is closed
  // or marked. make gives the request, or nothing when what was typed will not do. content is all it would send as things
  // stand, whoever changed it. said gives what was asked for, to say when less was stored, usual what to say of a save
  // that was never in doubt, held what follows a save, and refused what follows another end. It gives back what is to be
  // called once the sheet has drawn something else to send, and tell, which stands for the form.
  function saves(form, button, kind, make, { content, said, usual, held = () => done(form), refused }) {
    let failed = null; // the check of the last try's Retry
    let touched = false; // whether the person has done anything since
    let entered = false; // whether what comes next is of Enter in a field
    let edits = 0; // how often the person has changed anything
    const tell = (told) => sheet.tell(told);
    const sheet = budget.goalSheet({
      content,
      typed: () => edits,
      press: (_, ask) => G.press(kind, ask, tell),
      show: (told) => (told.as === 'failed' ? fail(told) : hold(told)),
    });
    const drawn = () => failed?.(touched);
    const busy = (on) => {
      button.disabled = form.inert = on;
      if (on) form.setAttribute('aria-busy', 'true');
      else form.removeAttribute('aria-busy');
    };
    const clear = () => {
      unmark(form);
      failed = null;
    };
    // What is typed or chosen is not to be lost to the reload that renews a sign-in.
    const changed = () => {
      edits++;
      form.dataset.changed = '';
    };
    for (const type of ['input', 'click']) form.addEventListener(type, () => (touched = true), true);
    for (const type of ['input', 'change']) form.addEventListener(type, drawn);
    form.addEventListener('input', changed);
    form.addEventListener('click', (e) => e.target.closest('.gl-chip, .gl-person') && changed());
    // Any other press of a button is one, also by a screen reader, a voice or a script, which leave no other trace.
    form.addEventListener('keydown', (e) => (entered = e.key === 'Enter' && !e.target.closest('button')), true);
    for (const type of ['keyup', 'pointerdown']) form.addEventListener(type, () => (entered = false), true);
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      const byEnter = entered;
      entered = false;
      if (!sheet.takes(byEnter)) return;
      const bad = $$('[aria-invalid]', form).find((input) => !input.closest('[hidden]'));
      if (bad) return void shake(bad);
      const ask = sheet.again() || make();
      if (!ask) return;
      touched = false;
      clear();
      // Before the fields go out of use, or the focus would go to the page.
      if (form.contains(document.activeElement)) form.closest('.panel')?.focus({ preventScroll: true });
      busy(true);
      sheet.press(kind, ask);
    });

    // A save that never reached the server is not refused, so only the read says that its goal has gone.
    async function settled(why, loaded, state) {
      await refused(why, loaded, state);
      const about = Number(form.dataset.goal);
      if (!about || state === 'unsure' || !(await loaded) || G.goal(about)) return;
      if (!away(form) && !sheet.state.busy) gone();
    }

    function hold({ as, stored, answer, ask, plain, loaded }) {
      const words = G.storedSaid(stored, as === 'saved' ? said?.() : 0, ask[2].currency);
      // The sheet closing says enough of most saved at once; one that was in doubt, or closed before, is named.
      const toSay = plain && !away(form) ? usual?.(answer.after, words) : words;
      if (toSay) G.say(toSay, true);
      clear();
      // Something else is in the sheet by now: it stays, over figures that are true again.
      if (as === 'other') {
        busy(sheet.state.busy);
        return settled(null, loaded);
      }
      busy(true);
      delete form.dataset.changed;
      button.classList.add('done');
      held({ answer, loaded });
    }
    async function fail({ state, why, loaded }) {
      const about = Number(form.dataset.goal);
      if (about && why?.code === 'not-found' && (await loaded) && !G.goal(about) && form.isConnected) return gone();
      if (away(form)) G.say(G.unsaid(why, kind, state));
      busy(false);
      clear();
      failed = repeats(notSaved(why, button, undefined, state), sheet.repeats);
      drawn();
      const wrong = !away(form) && why?.field && form.elements.namedItem(why.field);
      if (wrong instanceof HTMLElement && wrong.type !== 'radio') shake(wrong);
      if (away(form)) return;
      await settled(why, loaded, state);
      drawn();
    }
    return { drawn, tell };
  }

  // The new goal not saved yet, and for each goal the amount whose save is in doubt, to be shown again.
  const drafts = new Map();

  // Closes the sheet the form is in, once its tick has shown, whatever it was opened from.
  async function done(form) {
    await wait(420);
    if (form.isConnected) budget.shut({ whole: true });
  }

  // Goes back from the form to the goal it has changed, once its tick has shown.
  async function reopen(form, id, answer, loaded) {
    const read = await loaded;
    await wait(420);
    if (!away(form)) open(id, read ? undefined : answer.after);
  }

  // Runs once no sheet covers the page.
  function afterSheet(run) {
    const sheet = budget.sheet;
    if (sheet.hidden) return run();
    const watch = new MutationObserver(() => {
      if (!sheet.hidden) return;
      watch.disconnect();
      run();
    });
    watch.observe(sheet, { attributes: true, attributeFilter: ['hidden'] });
  }

  // The second press of a double one lands on what the first drew there: a button that would undo it or send it again,
  // or the shade that closes the sheet. So it is passed over, on the goals page and on the sheets about goals.
  document.addEventListener(
    'click',
    (e) => {
      const hit = e.detail > 1 && e.target.closest('button, .dim');
      // The arrows of a calendar are pressed as fast as a finger goes.
      if (!hit || hit.closest('.cal') || !(hit.closest('.gl-panel') || $('.gl-sheet, .gl-ask', budget.sheet)?.parentNode.contains(hit))) return;
      e.stopPropagation();
      e.preventDefault();
    },
    true,
  );

  // A sheet raised over another has nothing on the page to give the focus back to, so what opened the first is kept.
  let openers = 0; // one that waited for an earlier sheet is out of date
  // of is the goal it is a step of, null for the goal itself: neither closes the sheet that is up to come again.
  const inGoal = () => !budget.sheet.hidden && !!$('.panel:not([data-leaving]) :is(.gl-detail, form[data-goal])', budget.sheet);
  const step = (of) => (inGoal() || $('.gl-ask:not([data-leaving])', budget.sheet) ? { step: of ? 1 : -1, back: of ? () => open(of) : null, near: true } : {});
  function raise(title, body, of) {
    G.settle();
    // A sheet on its way out covers the page no more.
    const opener = (budget.sheet.hidden || $('[data-leaving]', budget.sheet)) && document.activeElement?.dataset.key;
    budget.raise([title, body], { cls: 'gl-sheet', ...(of !== undefined && step(of)) });
    if (!opener) return;
    const turn = ++openers;
    afterSheet(() => {
      if (turn === openers && document.activeElement === document.body) {
        $(`[data-key="${opener}"]`, budget.stack.at(-1)?.el)?.focus({ preventScroll: true });
      }
    });
  }
  const heading = (text) => h('h2', { id: 'sheet-title' }, text);
  // A title with the goal it is about under it.
  const titleFor = (text, goal) =>
    h('.titlebox', heading(text), h('small.bankname.gl-for', G.catTile(goal), h('span', goal.name)));

  // ---- the planner: an amount each period or the day a goal is wanted by, two ways into one plan, and under them the
  // day it finishes, which only follows. The slider and the amounts to start from only fill the first.

  // The slider runs from half a unit to the most, finer at the low end, where most amounts are.
  const STEPS = [
    [20, 0.5],
    [100, 1],
    [500, 5],
    [2000, 10],
    [10000, 50],
    [100000, 500],
    [Infinity, 5000],
  ];
  const TOP = 1000;
  const stepAt = (amount) =>
    Math.max(1, Math.round(STEPS.find(([to]) => amount / unitAmount() < to)[1] * unitAmount()));
  const tidy = (amount) => Math.max(stepAt(amount), Math.round(amount / stepAt(amount)) * stepAt(amount));
  const yearsOff = (of) => daysBetween(data().today, of) / 365.25;
  const planDate = (of) => (yearsOff(of) > 5 ? G.far(of) : G.fullDate(of));
  const share = (part) => (part < 0.01 ? '<1%' : G.pct(part));
  const upTo = (amount) => `Up to ${money(amount)}`;
  const noRoom = () => h('small.gl-upto', `Each ${data().every} · ${upTo(0)}`);
  const KINDS = { easy: 'Easy', balanced: 'Balanced', fast: 'Fast' };

  // room is the most the goal can take each period. A null amount starts at the balanced one.
  // goal is the one planned for, none for a new one. kept is what it saves now, {amount, periods, date}: it is shown
  // as it is, above room too, until the person touches the planner. draft carries on from another planner's draft().
  function planner({ room, saved = 0, amount = null, target = '', goal, kept, draft, onPick }) {
    // A goal's row has its own amounts to start from; a new one is offered them for its price as it is typed.
    let presets = goal ? goal.presets : data().presets;
    const box = h('.gl-planner');
    let remaining = 0; // nothing until there is a price
    let chosen = draft ? draft.chosen : amount;
    if (draft?.dated) target = draft.target;
    // The amount follows the date until one is chosen.
    let byDate = draft ? draft.byDate : chosen === null && target >= data().today;
    let touched = !!draft;
    let dated = !!draft?.dated; // whether the target is the person's own, to be carried on
    const held = () => (touched ? null : kept);
    // Whether a save of this amount would keep what the goal keeps already. In another currency than the budget's
    // that can read back a digit off the amount, so it is told in the budget's.
    const keptAs = (amount) => {
      const of = goal && (goal.own || goal);
      return !!of && amount > 0 && G.keeps(goal, amount) === (of.saving || of.resume);
    };
    const most = () => (remaining ? Math.min(room, remaining) : room);
    const used = () =>
      held()?.amount ?? Math.min(most(), chosen ?? presets.find((p) => p.kind === 'balanced')?.amount ?? most());
    const low = () => Math.min(Math.max(1, Math.round(unitAmount() / 2)), most());
    // A saving the next period takes nothing for has no room to date it by, though it can be lowered.
    const dateless = !!goal && goal.room <= 0;
    const toPlace = (a) =>
      !remaining || a <= low() ? 0 : a >= most() ? TOP : (Math.log(a / low()) / Math.log(most() / low())) * TOP;
    const toAmount = (v) => (v >= TOP ? most() : Math.min(most(), tidy(low() * (most() / low()) ** (v / TOP))));

    const input = figureInput({ name: 'saving', placeholder: '0' });
    const part = h('small', { 'aria-live': 'polite' });
    const date = targetField({
      cls: '.gl-box.gl-by',
      about: () => ({ today: data().today, min: data().today, clear: !!target }),
    });
    const ends = h('b');
    const off = h('small');
    const finish = h('p.gl-fin', { 'aria-live': 'polite' }, h('span', 'Finish'), ends, off);
    const range = h('input.gl-range', { type: 'range', min: 0, max: TOP, step: 1 });
    const each = h('span.gl-lab');
    const chips = h('.gl-presets', { role: 'group', 'aria-label': 'Start from' });
    box.append(
      h(
        '.gl-pair',
        h('.gl-side', each, h('label.gl-box.gl-each', h('span.unit', symbol()), input), part),
        h('.gl-side', h('span.gl-lab', 'Wanted by'), date),
      ),
      range,
      chips,
      finish,
    );

    // Each is cut to what the goal can take, and two cut to the same amount show once. The buttons stay while their
    // amounts do, so that a press is not lost to a redraw.
    let offering = '';
    function paintChips(amount) {
      const offered = new Map();
      for (const preset of presets) {
        const cut = Math.min(preset.amount, most());
        if (cut > 0 && !offered.has(cut)) offered.set(cut, preset.kind);
      }
      const key = [...offered].join();
      if (key !== offering) {
        offering = key;
        chips.replaceChildren(
          ...[...offered].map(([cut, kind]) =>
            h(
              'button',
              { type: 'button', value: cut, onclick: () => pick(cut) },
              h('span', KINDS[kind]),
              // Worked out in the bank's cents, it can come back a digit off the price it stands beside.
              h('b', money(G.even(cut))),
            ),
          ),
        );
        chips.hidden = !offered.size;
      }
      for (const chip of chips.children) {
        const cut = Number(chip.value);
        chip.setAttribute('aria-pressed', String(cut === amount || (!!held() && keptAs(cut))));
      }
    }

    const follow = () => {
      if (byDate && remaining) chosen = Math.min(most(), G.amountFor(target, remaining, goal));
    };
    // The day it finishes, and how that stands to the day it is wanted by, or else how long it takes.
    function paintFinish(plan) {
      const text = target ? G.fullDate(target) : 'No date';
      date.set(target, text);
      date.classList.toggle('long', text.length > 8);
      ends.textContent = plan ? planDate(plan.date) : 'Not saving';
      // Paused, it keeps its amount and finishes on no day until it is resumed or another amount is chosen.
      if (held()?.paused) {
        ends.textContent = 'Paused';
        plan = null;
      }
      const late = plan && target ? G.lateBy(target, plan.date) : 0;
      off.textContent = !plan || yearsOff(plan.date) > 99 ? '' : late > 0 ? `${G.apart(late)} late` : late < 0 ? `${G.apart(-late)} early` : G.count(plan.periods);
      finish.classList.toggle('gl-behind', late > 0);
    }

    // from: the control being used, which is left as the person has it
    function paint(from) {
      const { every, budget: whole } = data();
      each.textContent = `Each ${every}`;
      for (const one of [input, range]) one.setAttribute('aria-label', each.textContent);
      const amount = used();
      // One figure for one amount, here, on the buttons above and as the goal reads once saved.
      const figured = G.even(amount);
      let plan = held() || (remaining > 0 && amount > 0 ? G.finishFor(amount, remaining, goal) : null);
      if (!plan?.periods) plan = null; // too little to count, or nothing saves it as things stand
      if (from !== input && !isWrong(input)) input.value = amount ? written(figured) : '';
      input.parentNode.classList.toggle('long', input.value.length > 7);
      if (from !== range) range.value = toPlace(amount);
      range.disabled = !remaining || !most();
      date.disabled = dateless;
      vars(range, { '--v': `${(range.value / TOP) * 100}%` });
      range.setAttribute('aria-valuetext', plan ? `${money(figured)}, ${planDate(plan.date)}` : '–');
      paintFinish(plan);
      // More was chosen than there is room for by now.
      const cut = chosen > room && amount === room;
      part.textContent = cut ? upTo(G.even(room)) : amount > 0 && whole ? `${share(amount / whole)} of budget` : '';
      paintChips(amount);
      // Without a date to show, an amount is still offered where it turns off or lowers what a goal saves.
      const offered = !held() && !isWrong(input) && (plan || (kept && (!amount || dateless)));
      onPick(offered ? { amount, target, date: plan?.date || '' } : null);
    }
    function pick(amount, from) {
      // What was picked takes the place of what could not be read.
      if (from !== input) right(input);
      touched = true;
      chosen = amount;
      byDate = false;
      // A chip, or the slider by key or a steep finger, fires none of its own.
      box.dispatchEvent(new Event('input', { bubbles: true }));
      paint(from);
    }
    figure(input, (typed) => {
      if (typed <= most()) return pick(typed, input);
      pick(most());
      input.dataset.cut = input.value;
      part.textContent = upTo(G.even(most())); // until the next change, or the field is left
    });
    selectOnFocus(input);
    input.addEventListener('blur', () => paint());
    range.addEventListener('input', () => pick(toAmount(+range.value), range));
    // The browser's own slider gives up on a finger that sets off more up and down than across, so a finger is followed
    // here too, by the middle of the thumb, which the sheet's style draws 28px wide.
    range.addEventListener('pointermove', (e) => {
      if (e.pointerType === 'mouse' || !e.buttons || range.disabled) return;
      const { left, width } = range.getBoundingClientRect();
      const to = Math.round(Math.min(1, Math.max(0, (e.clientX - left - 14) / (width - 28))) * TOP);
      if (to === +range.value) return;
      range.value = to;
      pick(toAmount(to), range);
    });
    range.addEventListener('keydown', (e) => {
      const way = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1 }[e.key];
      if (!way) return;
      e.preventDefault();
      pick(Math.max(low(), Math.min(most(), used() + way * stepAt(used()))));
    });
    date.addEventListener('input', () => {
      right(input);
      target = date.value;
      touched = dated = true;
      byDate = !!target;
      follow();
      paint();
    });

    box.update = (price) => {
      remaining = Math.max(0, (price || 0) - saved);
      follow();
      paint();
    };
    box.offer = (list) => (presets = list);
    box.draft = () => (touched ? { chosen, target, byDate, dated } : null);
    box.keptAs = keptAs;
    // Text put back after a redraw is no choice of the person's: a figure cut since then stays cut, and still says so.
    box.retype = (text) => {
      const shown = input.value;
      input.value = text;
      const typed = read(input);
      if (typed === null) return void input.dispatchEvent(new Event('input', { bubbles: true }));
      if (typed === used()) return;
      input.value = shown;
      if (byDate || typed < used()) return;
      input.dataset.cut = shown;
      part.textContent = upTo(most());
    };
    // Pressed to be saved, what is shown counts as chosen.
    box.press = () => {
      chosen = used();
      touched = true;
    };
    box.refresh = (to) => {
      room = to;
      follow();
      paint();
    };
    return box;
  }

  // No budget to save from, or the other goals take all of it: money can still go in from Extra, now. first is an
  // amount to start from, and unsaved says that a saving was asked for, which there is no room for any more.
  function fromExtra({ first = 0, unsaved, onPut }) {
    const extra = () => Math.max(0, data().extra);
    const input = figureInput({ name: 'first', placeholder: '0', 'aria-label': 'Put in' });
    const label = h('span.gl-lab', { 'aria-live': 'polite' }, 'Put in');
    const after = h('b');
    const box = h(
      '.gl-planner.gl-fromextra',
      h('.gl-side', label, h('label.gl-box.gl-each', h('span.unit', symbol()), input)),
      h('.gl-side', h('span.gl-lab', 'Extra'), h('.gl-rest', after)),
      h('small.gl-upto', G.whyNoRoom()),
      unsaved && noRoom(),
    );
    let price = 0;
    let asked = first; // as typed, which the cut to the most leaves alone
    let amount = 0;
    const most = () => Math.min(extra(), price || extra());
    const paint = () => {
      const has = data().extra;
      after.replaceChildren(money(has), ...(amount && amount <= has ? [h('span.approx', ' → '), money(has - amount)] : []));
      input.parentNode.classList.toggle('long', input.value.length > 7);
      onPut(amount);
    };
    // What was typed stands cut to the most, which the label says, and comes back once there is as much again.
    const cut = () => {
      amount = Math.min(asked, most());
      if (amount < asked) input.value = input.dataset.cut = written(amount);
      else if (input.dataset.cut !== undefined) {
        input.value = written(asked);
        delete input.dataset.cut;
      }
      label.textContent = amount < asked ? upTo(amount) : 'Put in';
    };
    if (first) input.value = written(first);
    selectOnFocus(input);
    figure(input, (typed) => {
      asked = typed;
      cut();
      paint();
    });
    box.update = (to) => {
      price = to || 0;
      input.disabled = !extra();
      cut();
      paint();
    };
    box.typed = () => asked;
    box.refresh = () => box.update(price);
    return box;
  }

  // ---- a new goal

  const spendingCategories = () => data().categories.filter((c) => !c.income);
  const categoryChoices = (chosen) =>
    spendingCategories().map((c) =>
      h(
        'label.ico',
        { title: c.name },
        h('input', { type: 'radio', name: 'category', value: c.id, checked: c.id === chosen, 'aria-label': c.name }),
        catIcon(c.icon),
      ),
    );
  const categoryGrid = (chosen) => h('.icongrid', { role: 'radiogroup', 'aria-label': 'Category' }, categoryChoices(chosen));
  // After a refused save has read them again: one removed meanwhile would be sent, and refused, for ever.
  const followCategories = (grid) =>
    grid.replaceChildren(...categoryChoices(Number($('input:checked', grid)?.value || 0)));

  // One sent and not yet saved is shown again until it is saved or started over.
  function add() {
    if (!data()) return;
    const draft = drafts.get('new');
    // What was typed in another currency would be read as something else in this one, so only the words stay.
    if (draft?.code === data().currency.code) return draft.show();
    const words = draft?.words() || {};
    const d = data();
    const canPlan = () => data().budget != null && data().room > 0;
    let planned = canPlan();
    const state = { pick: null, first: 0, price: 0, way: 'now', owners: [d.me] };

    const name = h('input.gl-name', {
      type: 'text',
      name: 'name',
      maxlength: 40,
      autocomplete: 'off',
      placeholder: 'Name',
      'aria-label': 'Name',
      value: words.name || false,
    });
    const price = figureInput({ name: 'price', placeholder: '0', 'aria-label': 'Price' });
    price.classList.add('gl-price');

    const cats = categoryGrid(0);
    cats.classList.add('gl-cats');
    cats.hidden = true;
    const chosen = () => Number($('input:checked', cats)?.value || 0);
    const tile = h('button.gl-cat', { type: 'button', 'aria-expanded': 'false', onclick: () => openCats(cats.hidden) });
    function paintTile() {
      const of = G.category(chosen());
      tile.replaceChildren(of ? catIcon(of.icon) : icons.uncat());
      tile.classList.toggle('unset', !of);
      tile.setAttribute('aria-label', of ? `Category: ${of.name}` : 'Category');
    }
    function openCats(open) {
      cats.hidden = !open;
      tile.setAttribute('aria-expanded', String(open));
    }
    let picked = 0; // the category a person has, whose place no guess takes
    cats.addEventListener('change', () => {
      picked = chosen();
      paintTile();
    });
    // A click or a tap picks and closes; arrow keys only move through them.
    cats.addEventListener('click', (e) => {
      if (e.target.matches('input')) picked = chosen();
      if (e.detail > 0) openCats(false);
    });
    cats.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter') return;
      e.preventDefault();
      openCats(false);
      tile.focus();
    });

    const note = h('input', { type: 'text', name: 'note', maxlength: 200, autocomplete: 'off', placeholder: 'Optional' });
    note.value = words.note || '';
    // The planner has its own date, so the day it is wanted by has a line only without one.
    let wanted = null;
    function dateLine(value) {
      wanted = targetField({ value });
      return h('.gl-line', h('span', 'Wanted by'), wanted);
    }

    const who = h('.gl-people', { role: 'group', 'aria-label': 'Owners' });
    function paintPeople() {
      const focused = [...who.children].indexOf(document.activeElement);
      who.replaceChildren(
        ...d.people.map((p) => {
          const on = state.owners.includes(p.id);
          return h(
            'button.gl-person',
            {
              type: 'button',
              'aria-pressed': String(on),
              'aria-label': p.name,
              onclick: () => {
                if (on && state.owners.length === 1) return toast('At least one owner');
                state.owners = on ? state.owners.filter((id) => id !== p.id) : [...state.owners, p.id];
                paintPeople();
              },
            },
            h('span.gl-pface', { 'aria-hidden': 'true' }, face(p, 'sm'), h('i', icons.tick())),
          );
        }),
      );
      who.children[focused]?.focus({ preventScroll: true });
    }

    // The category the server reads in the name, asked for after a rest in typing. A late answer is passed over, and
    // a failed one shows none: the server guesses again when the goal is added.
    const guessKey = () => `${name.value.trim()}|${read(price) || 0}`;
    let guessedFor = '';
    let guesses = 0;
    let guessing = 0;
    const dropGuess = () => {
      clearTimeout(guessing);
      guesses++;
    };
    function guess() {
      dropGuess();
      const mine = guesses;
      if (picked) return;
      guessing = setTimeout(async () => {
        const of = guessKey();
        let category = 0;
        if (name.value.trim()) {
          try {
            // Any price does until one is typed: only its rules go by it.
            const ask = { name: name.value.trim(), price: typedPrice() || 1000 * unitAmount() };
            ({ category } = await kit.api('POST', '/api/goals/plan', ask));
          } catch {}
        }
        if (mine !== guesses || picked || !form.isConnected) return;
        guessedFor = of;
        for (const input of $$('input', cats)) input.checked = Number(input.value) === category;
        paintTile();
      }, 350);
    }
    name.addEventListener('input', guess);

    const go = h('button.btn.main.wide', { type: 'submit' }, h('span', 'Add'), icons.tick());
    const paces =
      planned &&
      planner({
        room: d.room,
        onPick: (pick) => {
          state.pick = pick;
          paintGo();
        },
      });
    const putting = (from) =>
      fromExtra({
        ...from,
        onPut: (amount) => {
          state.first = amount;
          paintGo();
        },
      });
    let plan = paces || putting();
    // The room can go to other goals before this one is saved, and come back. It is then shown as a new one would be,
    // unless that would drop what was typed since.
    let carried = null; // what the planner's place was given
    function follow() {
      const to = !!paces && canPlan();
      if (to === planned) return;
      if (to && (plan.typed() !== carried.first || wanted.value !== carried.target)) return;
      const was = plan;
      if (to) {
        wanted.parentNode.remove();
        wanted = null;
        state.first = 0;
        plan = paces;
        plan.refresh(data().room);
      } else {
        const draft = paces.draft();
        carried = { first: buying() ? state.price : 0, target: draft?.dated ? draft.target : '' };
        plan = putting({ first: carried.first, unsaved: !buying() && (draft?.chosen > 0 || sent?.saving > 0) });
        state.pick = null;
        note.closest('label').after(dateLine(carried.target));
      }
      planned = to;
      was.replaceWith(plan);
      plan.update(state.price);
    }
    // When Extra covers the price there are two ways, one on show at a time.
    const ways = budget.segments(
      'way',
      [
        ['now', 'From Extra'],
        ['save', `Each ${d.every}`],
      ],
      'now',
      (way) => {
        state.way = way;
        paintWay();
      },
      'How',
      true,
    );
    ways.classList.add('gl-ways');
    const rest = h('.gl-extra.gl-extrarow');
    let sent; // whether the last try bought at once, and what to say when it holds
    const covered = () => data().extra > 0 && state.price <= data().extra;
    const canBuy = () => planned && state.price > 0 && covered();
    const buying = () => state.way === 'now' && canBuy();
    function paintWay() {
      follow();
      // Nothing is planned for a price that is not there yet.
      show(ways, canBuy());
      show(plan, state.price > 0 && !buying());
      show(rest, buying());
      if (buying()) {
        const left = data().extra - state.price;
        rest.replaceChildren(h('span', 'Extra'), h('b', money(data().extra), h('span.approx', ' → '), money(left)));
      }
      paintGo();
    }
    const showing = new Map();
    function show(el, on) {
      if (showing.get(el) === on) return;
      showing.set(el, on);
      if (!el.isConnected || kit.calm()) return void (el.hidden = !on);
      // Its margin opens and closes with it, so that nothing under it jumps.
      el.hidden = false;
      el.classList.add('folding');
      const { height, marginTop, paddingTop, paddingBottom } = getComputedStyle(el);
      const whole = { height, marginTop, paddingTop, paddingBottom, opacity: 1 };
      const none = { height: '0px', minHeight: '0px', marginTop: '0px', paddingTop: '0px', paddingBottom: '0px', opacity: 0 };
      kit.move(el, on ? [none, whole] : [whole, none], { duration: 340 }).onfinish = () => {
        if (showing.get(el) !== on) return;
        el.classList.remove('folding');
        el.hidden = !on;
      };
    }
    let drawn;
    function paintGo() {
      go.firstChild.textContent = buying()
        ? `Add, and put in ${money(state.price)}`
        : state.pick && state.price
          ? `Add, and save ${money(G.even(state.pick.amount))} a ${data().every}`
          : state.first
            ? `Add, and put in ${money(state.first)}`
            : 'Add';
      drawn?.();
    }

    const form = h(
      'form.gl-add',
      { novalidate: true },
      h('.gl-namerow', tile, name),
      cats,
      h('label.gl-pricerow', h('span.unit', symbol()), price),
      ways,
      rest,
      plan,
      h('label.gl-line', h('span', 'Note'), note),
      !planned && dateLine(),
      d.people.length > 1 && h('.gl-line.gl-for2', h('span', 'Owners'), who),
      go,
    );

    // The amounts to start from for a price, or null where they cannot be had in good time.
    async function offersFor(price) {
      try {
        // Only the price tells them.
        const ask = kit.api('POST', '/api/goals/plan', { name: 'New goal', price });
        return (await Promise.race([ask, wait(2000)]))?.options ?? null;
      } catch {
        return null;
      }
    }
    // A price waits for a short rest: 5 and 52 on the way to 520 would flash plans nobody asked for. What shows then
    // stands until the price's amounts are here, so that no figure is drawn twice.
    let timer = 0;
    let asked = 0;
    let waiting = false; // a submit that waits for them
    async function paintPrice() {
      clearTimeout(timer);
      const mine = ++asked;
      const price = typedPrice();
      const offers = planned && price ? await offersFor(price) : null;
      if (mine !== asked) return;
      state.price = price;
      if (offers) paces.offer(offers);
      plan.update(price);
      paintWay();
    }
    // Extra, the room and what they allow, drawn again as they now are.
    const repaint = () => {
      plan.refresh(data().room);
      paintWay();
      return paintPrice();
    };
    const typedPrice = () => (isWrong(price) ? 0 : read(price) || 0);
    figure(price, (typed) => {
      checkPrice(price, typed);
      price.parentNode.classList.toggle('long', price.value.length > 9);
      clearTimeout(timer);
      timer = setTimeout(paintPrice, 140);
      guess();
    });

    const startOver = h(
      'button.quiet.gl-over',
      {
        type: 'button',
        hidden: !draft,
        onclick: () => {
          drafts.delete('new');
          add();
        },
      },
      'Start over',
    );
    form.append(startOver);
    const mine = {
      code: d.currency.code,
      words: () => ({ name: name.value, note: note.value }),
      show() {
        startOver.hidden = !$('.gl-failed', form) && !name.value && !price.value;
        repaint();
        raise(heading('New goal'), form);
        setTimeout(() => $('.gl-failed button', form)?.focus(), 480);
      },
    };

    if (draft) drafts.set('new', mine);
    // Closed half filled in, it is there again the next time.
    form.addEventListener('input', () => drafts.set('new', mine));

    ({ drawn } = saves(
      form,
      go,
      'add',
      () => {
        if (!name.value.trim()) return void shake(name);
        if (!typedPrice()) return void shake(price);
        // Enter can come before the price's plan is drawn: what is saved is what has been shown.
        if (state.price !== typedPrice()) {
          if (!waiting) {
            waiting = true;
            const still = G.owe('add');
            // Asked for again while this one is still going, it would be passed over.
            Promise.all([paintPrice(), wait(0)]).then(() => {
              waiting = false;
              // Not by requestSubmit, which does nothing once the sheet is closed.
              if (still()) form.dispatchEvent(new SubmitEvent('submit', { cancelable: true }));
            });
          }
          return;
        }
        dropGuess();
        const buy = buying();
        const pick = buy ? null : state.pick;
        sent = { buy, saving: pick?.amount || 0, first: buy ? 0 : state.first };
        drafts.set('new', mine);
        return [
          'POST',
          '',
          {
            name: name.value.trim(),
            price: state.price,
            target: pick?.target || wanted?.value || '',
            category: picked || guessedFor === guessKey() ? chosen() : 0,
            note: note.value.trim(),
            owners: state.owners,
            saving: pick?.amount || 0,
            first: buy ? state.price : state.first,
            currency: d.currency.code,
          },
        ];
      },
      {
        content: () => {
          const draft = paces && paces.draft();
          return [
            [name.value.trim(), note.value.trim(), state.owners, picked, typedPrice()],
            [wanted?.value || (draft?.dated && draft.target), buying() || [state.pick?.amount, state.first]],
          ];
        },
        said: () => (sent.buy ? 0 : sent.saving || sent.first),
        usual: (goal, words) => (sent.buy ? '' : sent.saving ? G.savingSaid(goal, sent.saving) : words),
        held() {
          if (drafts.get('new') === mine) drafts.delete('new');
          return done(form);
        },
        async refused(failure, loaded) {
          await loaded;
          if (away(form)) return;
          if (recast(failure, d.currency.code)) {
            toast(G.unsaid(failure, 'add'));
            return add();
          }
          if (failure?.field === 'category') {
            followCategories(cats);
            paintTile();
          }
          return repaint();
        },
      },
    ));

    paintTile();
    paintPeople();
    paintPrice();
    raise(heading('New goal'), form);
    setTimeout(() => form.isConnected && untouched(form) && name.focus({ preventScroll: true }), 480);
  }

  // ---- one goal

  const detailsOf = (goal) => ({
    name: goal.name,
    price: goal.price,
    target: goal.target,
    category: goal.category,
    note: goal.note,
    owners: goal.owners,
  });
  // What a save of a goal's saving, or of its being bought, goes by: the row it was drawn from.
  const savingWas = (goal) => {
    const of = goal.own || goal;
    return { target: goal.target, saving: of.saving, resume: of.resume };
  };
  const boughtWas = (goal) => ({ state: goal.state, purchase: goal.purchase });
  const tookMark = () => h('small.gl-took', 'Changed');

  // Money in the goal's own currency, which is the person's unless the goal is dormant.
  const own = (goal, amount) => money(amount, false, goal.currency);
  // The figure that leads, its decimals smaller.
  function big(amount, currency) {
    const text = money(amount, false, currency);
    const at = currency.decimals ? text.lastIndexOf('.') : -1;
    return at < 0 ? text : [text.slice(0, at), h('small', text.slice(at))];
  }

  const MOVES = {
    // By the period it was saved from: the budget may since have gone from weeks to months.
    saved: [(entry) => `Each ${entry.every}`, icons.calendar],
    'put-in': [() => 'Put in', icons.plus],
    leftover: [() => 'Leftover', icons.in],
    'taken-out': [() => 'Taken out', marks.out],
    released: [() => 'Bought', icons.tick],
    returned: [() => 'Returned', marks.out],
  };
  function history(goal, entries) {
    if (!entries.length) return h('p.hint', '–');
    return h(
      'ul.gl-hist',
      { tabindex: '-1' },
      entries.map((entry) => {
        const [label, glyph] = MOVES[entry.kind];
        const who = entry.person && G.person(entry.person);
        const name = who?.name || entry.name;
        const out = entry.amount < 0;
        return h(
          'li.gl-hrow',
          h('span.gl-hico', glyph()),
          h('span.t', h('b', label(entry)), h('small', [G.date(entry.day), name].filter(Boolean).join(' · '))),
          who ? face(who, 'xs') : null,
          h(`em${out ? '' : '.back'}`, out ? '−' : '+', own(goal, G.even(Math.abs(entry.amount), goal.currency))),
        );
      }),
    );
  }

  const section = (title, ...body) => h('section.gl-dsec', { 'data-section': title }, h('h3', title), ...body);

  function open(id, stale) {
    const found = stale || G.goal(id);
    if (!found) return gone();
    const body = h('.gl-detail');
    let last = null; // the save last asked for, and where it is marked
    let turns = 0; // how often one has been told of
    let plan = null; // the planner now drawn
    let parked = null; // the draft of one that there is no room for, until there is
    let code; // the currency it is drawn in
    let drawn = found; // the row it is drawn from, which saves go by
    let seen = ''; // that row and Extra, as drawn
    let pacing = () => null; // the amount its button would save, null for no button
    let failed = null; // the check of a failed saving's Retry
    let all = null; // the whole history, once asked for
    let focused = ''; // which of its controls had the focus, to give it back after a redraw
    const title = heading(found.name);
    const noted = h('small.bankname');

    function note() {
      const at = document.activeElement;
      if (body.contains(at) && !at.closest('.gl-failed')) focused = at.closest('.gl-bpace') ? 'pace' : at.dataset.k || '';
    }
    // Focus left on nothing by what was drawn anew goes to what stands for it now. The pace's button goes with its
    // save, so the slider stands for it, which brings up no keyboard.
    function regain() {
      if (!adrift()) return;
      const at = $(`[data-k="${focused}"]:enabled`, body) || (focused === 'pace' && $('.gl-range:enabled', body));
      (at || body.closest('.panel'))?.focus({ preventScroll: true });
      if (at && at.matches(':focus-visible')) at.scrollIntoView({ block: 'nearest' });
    }

    // One save at a time. kind and what tell it from the sheet's others, after is where the mark of a failed one goes,
    // make gives what is sent, and paced is what pacing gives for the planner's, whose own button is its Retry.
    const tell = (told) => sheet.tell(told);
    const sheet = budget.goalSheet({
      // Once a read shows what a saving in doubt asked for, the planner has nothing to send, and it is asked for still.
      content: () => [last.kind, last.what, last.paced && (pacing() ?? (sheet.state.mark === 'unsure' ? last.paced : null))],
      press: (kind, ask) => G.press(kind, ask, tell, last.what),
      show: (told) => (told.as === 'failed' ? unsaved(told) : saved(told)),
    });
    const busy = (on) => (on ? body.setAttribute('aria-busy', 'true') : body.removeAttribute('aria-busy'));
    function save(kind, what, after, make, { said, paced = null } = {}) {
      if (!sheet.takes()) {
        // The same again is saved already. Anything else has to be pressed again.
        if (!same([kind, what, paced], [last.kind, last.what, last.paced])) G.refuse(kind);
        return;
      }
      note();
      unmark(body);
      failed = null;
      last = { kind, what, after, make, said, paced };
      const ask = sheet.again() || make();
      busy(true);
      sheet.press(kind, ask);
    }

    async function saved({ as, stored, answer, ask, plain, loaded }) {
      const turn = ++turns;
      const words = plain && !away(body) ? last.said?.(answer.after) : G.storedSaid(stored, ask[2].amount, ask[2].currency);
      // Said once the sheet takes a press again, or a press made on reading it would be refused.
      const say = () => words && G.say(words, true);
      unmark(body);
      failed = null;
      const read = await loaded;
      if (all) await fetchAll();
      // Another save of this sheet's is under way by now, or has been told of.
      if (turn !== turns || sheet.state.busy) return say();
      sheet.free();
      busy(false);
      say();
      if (away(body)) return;
      const goal = (!read && answer.after) || G.goal(id);
      // The page has the party.
      if (last.kind === 'put-in' && goal?.state === 'done') return budget.shut({ whole: true });
      // What was typed meanwhile, or not what is stored, is still to be saved.
      const paced = as === 'saved' && last.paced;
      const left = plan ? pacing() && !same(pacing(), paced) && plan.draft() : !paced && parked;
      if (goal) fill(goal, (data().currency.code === code && left) || null);
      else gone();
    }

    async function unsaved({ state, kind, why, loaded }) {
      const turn = ++turns;
      busy(false);
      if (away(body)) return G.say(G.unsaid(why, kind, state));
      // What is told may be of the save in doubt that the last one waits for.
      const { kind: tried, what, after, make, said, paced } = last;
      const mark = (at) => {
        // One in doubt is told of again, by when a redraw may have moved it.
        last.after = at;
        // While Retry stands, the planner's own button would save the same.
        const retry = () => (paced && pacing() ? $('.gl-keep', body).click() : save(tried, what, at, make, { said, paced }));
        failed = repeats(notSaved(why, at, retry, state), sheet.repeats);
        failed();
      };
      unmark(body);
      mark(after);
      await loaded;
      // Unless another try is under way by now, or this one is told of again, what no longer is so is drawn again.
      if (away(body) || turn !== turns || sheet.state.busy) return;
      const now = G.goal(id);
      // Whatever the failure: kept on the planner, what was typed would go again as the new currency.
      if (now && data().currency.code !== code) {
        toast(G.unsaid(why, kind, state));
        sheet.free();
        return fill(now);
      }
      if (!now) {
        if (why?.code !== 'not-found') G.say(G.unsaid(why, kind, state));
        return gone();
      }
      if (JSON.stringify([now, data().extra]) === seen) return;
      const marked = $('.gl-failed', body);
      const before = drawn;
      fill(now, plan ? plan.draft() : parked);
      if (why?.code === 'changed') markTaken(before, now);
      // Where the planner was may now be the Extra row, or nothing: the mark stays all the same.
      const at = $(`[data-after="${after.dataset.after}"]`, body) || $('.gl-only', body) || $('[data-after="acts"]', body);
      if (marked) mark(at || body.lastChild);
    }

    async function fetchAll() {
      try {
        ({ history: all } = await G.get(`/${id}/moves`));
      } catch (failure) {
        all = null;
        toast(failure.message);
      }
    }
    // The row cuts a long history short.
    function past(goal) {
      const list = history(goal, all || goal.history);
      if (!goal.moreHistory || all) return list;
      const more = h('button.btn.wide', { type: 'button', onclick: older }, h('span', 'More'));
      async function older() {
        const focused = document.activeElement === more;
        more.disabled = true;
        await fetchAll();
        if (!all) {
          more.disabled = false;
          if (focused) more.focus({ preventScroll: true });
          return;
        }
        if (!more.isConnected) return;
        const whole = history(goal, all);
        list.replaceWith(whole);
        more.remove();
        whole.focus({ preventScroll: true });
      }
      return [list, more];
    }

    // Marks what a redraw took from someone else's change.
    function markTaken(before, now) {
      const took = (...fields) => fields.some((field) => JSON.stringify(before[field]) !== JSON.stringify(now[field]));
      const at = (selector) => $(selector, body.closest('.panel'));
      const marked = [
        [took('name', 'note'), '.sheet-head .titlebox'],
        [took('price', 'saved', 'category'), '.gl-dfig'],
        [took('finish'), '.gl-fin'],
        [took('saving', 'resume'), '.gl-pair .gl-side:first-child .gl-lab'],
        [took('target'), '.gl-pair .gl-side:last-child .gl-lab, .gl-wanted'],
        [took('owners'), '[data-section="Owners"] h3'],
      ];
      for (const [is, selector] of marked) if (is) at(selector)?.append(tookMark());
    }

    function ownerPicker(goal) {
      return h(
        '.gl-people',
        { role: 'group', 'aria-label': 'Owners', 'data-after': 'owners' },
        data().people.map((p) => {
          const on = goal.owners.includes(p.id);
          return h(
            'button.gl-person',
            {
              type: 'button',
              'aria-pressed': String(on),
              'data-k': `owner ${p.id}`,
              onclick: (e) => {
                if (on && goal.owners.length === 1) return toast('At least one owner');
                // Made from the goal as it stands when sent, so that a second try goes by what it says by then.
                const make = () => {
                  const owners = drawn.owners.filter((o) => o !== p.id);
                  if (!on) owners.push(p.id);
                  return ['PUT', `/${id}`, { ...detailsOf(drawn), owners, was: detailsOf(drawn), currency: code }];
                };
                save('edit', `owner ${p.id} ${!on}`, e.currentTarget.parentNode, make);
              },
            },
            h('span.gl-pface', { 'aria-hidden': 'true' }, face(p), h('i', icons.tick())),
            h('span', p.name),
          );
        }),
      );
    }

    // The goal's saving, on the same planner as a new one, with a button once it differs from what is kept.
    function pace(goal, draft) {
      const d = data();
      // With no room, what a goal saves is still shown, to be lowered or turned off, and only that.
      if (goal.room <= 0 && !goal.saving) {
        return [draft?.chosen > 0 && noRoom(), h('p.hint.gl-only', G.whyNoRoom())];
      }
      const kept = goal.saving || goal.resume;
      const remaining = Math.max(0, goal.price - goal.saved);
      let pick = null;
      // The form's submit button, so that Enter in a field presses it.
      const keep = h('button.btn.main.wide.gl-keep', { type: 'submit', hidden: true, 'data-after': 'pace' }, h('span'));
      pacing = () => (keep.hidden ? null : [pick.amount, pick.target]);
      // Sends what the planner shows as it is pressed, for a second try too.
      keep.addEventListener('click', () => {
        if (keep.hidden) return; // Enter presses it all the same
        plan.press();
        const to = { amount: pick.amount, ...(pick.target !== goal.target && { target: pick.target }), currency: code };
        save('saving', 'pace', keep, () => ['PUT', `/${id}/saving`, { ...to, was: savingWas(drawn) }], {
          said: (now) => G.savingSaid(now, to.amount),
          paced: pacing(),
        });
      });
      plan = planner({
        room: goal.room > 0 ? goal.room : goal.saving,
        saved: goal.saved,
        amount: kept || 0,
        target: goal.target,
        goal,
        // Paused, the server dates nothing, so the date is the one resuming would give.
        kept: goal.saving
          ? { amount: goal.saving, periods: goal.periods, date: goal.finish }
          : goal.resume && { amount: goal.resume, ...G.finishFor(goal.resume, remaining, goal), paused: true },
        draft,
        onPick: (x) => {
          pick = x;
          const same = x?.target === goal.target && (x.amount === Math.min(kept, remaining) || plan.keptAs(x.amount));
          keep.hidden = !x || same || (!x.amount && !goal.saving);
          if (x) {
            keep.firstChild.textContent = x.amount
              ? `Save ${money(G.even(x.amount))} a ${d.every} from ${G.date(d.first)}`
              : `Stop saving from ${G.date(d.first)}`;
          }
          box.toggleAttribute('data-changed', !keep.hidden && !!plan.draft());
          failed?.(true);
        },
      });
      // A form, so that the sign-in reload sees a change in it. The button saves, and the form is never sent.
      const box = h('form.gl-bpace', { novalidate: true, onsubmit: (e) => e.preventDefault() }, plan, keep);
      plan.update(goal.price);
      return box;
    }

    function head(goal) {
      const bought = goal.state === 'bought';
      const part = bought ? 1 : Math.min(1, goal.saved / goal.price);
      return h(
        '.gl-dhead',
        h(
          '.gl-dfig',
          h('p.paid', big(G.even(bought ? goal.price : goal.saved, goal.currency), goal.currency)),
          h('p.orig', bought ? goal.bought && G.date(goal.bought) : `of ${own(goal, G.even(goal.price, goal.currency))}`),
        ),
        h('span.gl-dring', G.ring(`sheet-${id}`, part, { size: 64, width: 5 }), G.catTile(goal)),
      );
    }

    function actions(goal) {
      const d = data();
      const act = (key, label, glyph, onclick, off) =>
        h(
          'button.gl-act',
          { type: 'button', 'data-k': key, onclick, disabled: off },
          h('span.gl-actdot', glyph),
          h('span', label),
        );
      const full = goal.state === 'done';
      // A pause is asked for by its own name, so that the same press can be tried again.
      const pause = (paused, e) =>
        save(paused ? 'pause' : 'resume', '', e.currentTarget.parentNode, () => [
          'PUT',
          `/${id}/saving`,
          { paused, was: savingWas(drawn) },
        ]);
      const whole = goal.price - goal.saved;
      // All saved: what is left to do is to buy it.
      if (full) {
        return [
          h('button.btn.main.wide', { type: 'button', 'data-k': 'bought', onclick: () => bought(id) }, h('span', 'Bought it'), icons.tick()),
          h('.gl-acts', { 'data-after': 'acts' }, act('out', 'Take out', marks.out(), () => takeOut(id)), act('edit', 'Edit', marks.pen(), () => edit(id))),
        ];
      }
      const rest = goal.ready && h(
        'button.btn.wide.gl-rest-in',
        {
          type: 'button',
          'data-k': 'rest',
          onclick: (e) =>
            save('put-in', 'rest', e.currentTarget, () => ['POST', `/${id}/moves`, { kind: 'put-in', amount: whole, currency: code }]),
        },
        h('span', goal.saved ? `Put in the rest from Extra · ${money(G.even(whole))}` : `Put in ${money(G.even(whole))} from Extra`),
      );
      return [h(
        '.gl-acts',
        { 'data-after': 'acts' },
        act('put', 'Put in', icons.plus(), () => putIn(id), d.extra <= 0),
        act('out', 'Take out', marks.out(), () => takeOut(id), !goal.saved),
        goal.resume
          ? act('pause', 'Resume', marks.resume(), (e) => pause(false, e), goal.room <= 0)
          : act('pause', 'Pause', marks.pause(), (e) => pause(true, e), !goal.saving),
        act('edit', 'Edit', marks.pen(), () => edit(id), false),
        act('bought', 'Bought', icons.tick(), () => bought(id), false),
      ), rest].filter(Boolean);
    }

    // What a bought goal was bought as, and the way to pick or change it.
    function purchase(goal) {
      const box = h('.gl-bought');
      const pick = (label) =>
        h('button.btn', { type: 'button', 'data-k': 'purchase', onclick: () => bought(id) }, h('span', label));
      const none = () => box.replaceChildren(h('span.t', h('b', 'Purchase')), pick('Pick'));
      // One that is not this person's to see can be neither named nor changed.
      if (goal.purchaseHidden) {
        box.replaceChildren(h('span.t', h('b', 'Purchase'), h('small', '–')));
        return box;
      }
      async function load() {
        box.replaceChildren(h('span.t', h('small', { role: 'status' }, 'Looking…')));
        try {
          const list = await G.get(`/${id}/purchases`);
          const found = list.purchases.find((p) => p.id === goal.purchase);
          if (!found) return none();
          box.replaceChildren(
            G.catTile({ category: found.categoryId }),
            h('span.t', h('b', found.name), h('small', `${budget.amounts(found, list.currency).big} · ${G.date(found.date)}`)),
            pick('Change'),
          );
        } catch (failure) {
          box.replaceChildren(didNotLoad(failure, load));
        }
      }
      if (goal.purchase) load();
      else none();
      return box;
    }

    // It goes only while the question is open: closed with Keep or in any other way, a removal that still waits is
    // taken back, and one that was sent is told of on the page.
    function remove(goal) {
      const back = !goal.dormant && goal.saved;
      const was = { saved: (goal.own || goal).saved };
      let button;
      let over; // closes the question
      const tell = (told) => sheet.tell(told);
      const sheet = budget.goalSheet({
        content: () => '',
        press: (kind, ask) => G.press(kind, ask, tell),
        drop: () => G.drop(tell),
        show: (told) => (told.as === 'failed' ? stays(told) : over(told.plain && !away(button) ? '' : G.storedSaid(told.stored))),
      });
      async function stays({ state, kind, why, loaded }) {
        // Asked again, with what would go back by now.
        if (why?.code === 'changed' && (await loaded) && G.goal(id) && !away(button)) return remove(G.goal(id)).says(why, state);
        button.disabled = false;
        button.removeAttribute('aria-busy');
        // Gone already is what was asked for, so there is nothing to tell once the question is closed.
        if (away(button)) return why?.code === 'not-found' ? undefined : G.say(G.unsaid(why, kind, state));
        if (why?.code === 'not-found') return gone();
        unmark(budget.sheet);
        notSaved(why, button, () => button.click(), state);
        // Gone while this is in doubt, it may be this that removed it.
        if (state === 'unsure' || !(await loaded) || G.goal(id)) return;
        if (!away(button) && !sheet.state.busy) gone();
      }
      budget.ask({
        heading: `Remove ${goal.name}?`,
        body: back ? `${money(G.even(back))} goes back to Extra` : '',
        yes: 'Remove',
        no: 'Keep',
        ...step(id),
        act: () =>
          new Promise((close) => {
            over = (words) => {
              if (words) G.say(words, true);
              close();
            };
            unmark(budget.sheet);
            button.setAttribute('aria-busy', 'true');
            sheet.press('remove', sheet.again() || ['DELETE', `/${id}`, { was }]);
          }),
      });
      $('.panel', budget.sheet).classList.add('gl-ask');
      button = $('.btn.danger', budget.sheet);
      const watch = new MutationObserver(() => {
        if (!away(button)) return;
        watch.disconnect();
        sheet.leave();
      });
      watch.observe(budget.sheet, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-leaving'] });
      return { says: (why, state) => notSaved(why, button, null, state) };
    }

    function fill(goal, draft) {
      const typing = draft && document.activeElement?.closest('.gl-each input');
      const caret = typing && [typing.selectionStart, typing.selectionEnd];
      plan = null;
      pacing = () => null;
      failed = null;
      note();
      const d = data();
      code = d.currency.code;
      drawn = goal;
      seen = JSON.stringify([goal, d.extra]);
      title.textContent = goal.name;
      noted.textContent = goal.note;
      noted.hidden = !goal.note;
      $('.sheet-head .gl-took', body.closest('.panel') || body)?.remove();
      const live = goal.state !== 'bought' && !goal.dormant;
      const several = d.people.length > 1;
      const leave = h(
        'button.quiet.leave',
        { type: 'button', 'data-k': 'remove', onclick: () => remove(goal) },
        'Remove goal',
      );
      body.replaceChildren(
        ...[
          head(goal),
          G.pill(goal) && h('.gl-dstatus', G.pill(goal)),
          ...(live ? actions(goal) : []),
          // Where a plan stands, its own field says it.
          live && (goal.state === 'done' || (goal.room <= 0 && !goal.saving)) && goal.target && h('p.gl-dwanted', G.wanted(goal)),
          live && goal.state !== 'done' && d.extra <= 0 &&
            h('.gl-extra', h('span', 'Extra'), h('b', money(d.extra))),
          goal.state === 'bought' && !goal.dormant && purchase(goal),
          live && goal.state !== 'done' && section('Saving', pace(goal, draft)),
          live && several && section('Owners', ownerPicker(goal)),
          section('History', past(goal)),
          leave,
        ].filter(Boolean),
      );
      parked = plan ? null : draft;
      // Someone in the middle of an amount types on as if nothing had been drawn.
      const input = typing && $('.gl-bpace .gl-each input', body);
      if (!input) return regain();
      plan.retype(typing.value);
      input.focus({ preventScroll: true });
      input.setSelectionRange(...caret);
    }

    // Figures read while the sheet stands: a step closed before its save ended, or somebody else's change. A save of
    // its own, out or marked, is told of by itself.
    body.redraw = async () => {
      const busy = () => sheet.state.busy || sheet.state.saved || failed;
      if (busy()) return;
      if (all) await fetchAll();
      if (busy() || away(body)) return;
      const now = G.goal(id);
      if (!now) return gone();
      if (JSON.stringify([now, data().extra]) === seen) return;
      fill(now, data().currency.code !== code ? null : plan ? plan.draft() : parked);
    };

    fill(found);
    raise(h('.titlebox', title, noted), body, null);
  }
  G.on(() => {
    if (!budget.sheet.hidden) $('.panel:not([data-leaving]) .gl-detail', budget.sheet)?.redraw();
  });

  // ---- money in and out

  // cap gives the most as things stand now, which a refused save can have changed.
  function amountSheet({ goal, cap: exact, verb, kind, preview, again }) {
    const code = data().currency.code;
    // The most as it is shown, which the server takes for the same cents.
    const cap = () => G.even(exact());
    const place = `${kind} ${goal.id}`;
    const draft = drafts.get(place);
    if (draft?.code === code && G.trying(draft.tell)) return draft.show();
    const top = titleFor(verb, goal);
    let asked = 0; // as typed or picked, which the cut to the most leaves alone
    const input = figureInput({ name: 'amount', placeholder: '0', 'aria-label': 'Amount' });
    const typedAmount = () => (isWrong(input) ? 0 : read(input));
    input.classList.add('gl-amt');
    const button = h('button.btn.main.wide', { type: 'submit' }, h('span'), icons.tick());
    const most = h('small.gl-upto', { 'aria-live': 'polite' });
    // More than there is becomes the most there is, and says so, and comes back once there is as much again.
    const cut = () => {
      const max = cap();
      const over = asked > max;
      if (over) input.value = input.dataset.cut = written(max, true);
      else if (input.dataset.cut !== undefined) {
        input.value = written(asked, true);
        delete input.dataset.cut;
      }
      most.textContent = over ? upTo(max) : '';
    };
    const chips = h('.gl-chips');
    const prev = h('.gl-prev');
    let drawn;
    const paint = () => {
      const v = typedAmount();
      button.firstChild.textContent = v > 0 ? `${verb} ${money(v)}` : verb;
      // Off until there is an amount. One cut to nothing stays on, to say what it would move once there is money again.
      button.disabled = !(v > 0 || asked > 0);
      input.parentNode.classList.toggle('long', input.value.length > 8);
      prev.replaceChildren(...[preview(v > 0 && v <= cap() ? v : 0)].flat().filter(Boolean));
      drawn?.();
    };
    function offer() {
      const max = cap();
      const offered = [
        [0.25, '¼'],
        [0.5, '½'],
        [1, 'All'],
      ].map(([f, label]) => [label, f === 1 ? max : Math.floor((max * f) / unitAmount()) * unitAmount()]);
      chips.replaceChildren(
        ...offered
          .filter(([, v], i) => v > 0 && offered.findIndex(([, w]) => w === v) === i)
          .map(([label, v]) =>
            h(
              'button.gl-chip',
              {
                type: 'button',
                onclick: () => {
                  input.value = written((asked = v), true);
                  delete input.dataset.cut;
                  right(input);
                  cut();
                  paint();
                },
              },
              h('b', label),
              ' ',
              money(v),
            ),
          ),
      );
    }
    figure(input, (typed) => {
      asked = typed;
      cut();
      paint();
    });
    const form = h(
      'form.gl-amtform',
      { novalidate: true, 'data-goal': goal.id },
      h('label.gl-amtbox', h('span.unit', symbol()), input),
      most,
      chips,
      prev,
      button,
    );
    const mine = {
      code,
      show() {
        offer();
        paint();
        raise(top, form, goal.id);
        setTimeout(() => $('.gl-failed button', form)?.focus(), 480);
      },
    };
    const sending = saves(
      form,
      button,
      kind,
      () => {
        // The page may have read that it is gone since this opened.
        if (!G.goal(goal.id)) {
          G.refuse(kind, new kit.Failure('not-found'));
          return void budget.shut({ whole: true });
        }
        const v = read(input);
        if (v > 0 && v === Math.min(asked, cap())) {
          drafts.set(place, mine);
          // The most is sent as it is, or the round figure it reads as could leave a cent behind.
          return ['POST', `/${goal.id}/moves`, { kind, amount: v === cap() ? exact() : v, currency: code }];
        }
        // There is less by now than the button says, or as much again: it says what it would do before doing it.
        if (asked > 0) {
          cut();
          paint();
          if (cap() > 0) return;
        }
        shake(input);
      },
      {
        content: () => read(input),
        held({ answer, loaded }) {
          if (drafts.get(place) === mine) drafts.delete(place);
          // A goal that has just got its price is the page's to make a party of.
          return answer.after?.state === 'done' ? done(form) : reopen(form, goal.id, answer, loaded);
        },
        async refused(failure, loaded, state) {
          await loaded;
          // A goal that is gone has no most: cutting to it would lose an amount whose save is still in doubt.
          if (away(form) || (state === 'unsure' && !G.goal(goal.id))) return;
          if (recast(failure, code)) {
            toast(G.unsaid(failure, kind));
            return again();
          }
          offer();
          cut();
          paint();
        },
      },
    );
    drawn = sending.drawn;
    mine.tell = sending.tell;
    offer();
    paint();
    raise(top, form, goal.id);
    // At once, while the press still counts as the person's, or a phone brings up no keyboard.
    input.focus({ preventScroll: true });
  }

  function putIn(id) {
    const goal = G.goal(id);
    if (!goal) return gone();
    if (goal.state === 'bought' || goal.dormant) return;
    const cap = () => {
      const now = G.goal(id);
      return now ? Math.max(0, Math.min(data().extra, now.price - now.saved)) : 0;
    };
    if (!cap()) return open(id);
    amountSheet({
      goal,
      cap,
      verb: 'Put in',
      kind: 'put-in',
      again: () => putIn(id),
      preview: (v) => {
        const now = G.goal(id);
        if (!now) return [];
        const before = now.saved / now.price;
        const after = Math.min(1, (now.saved + v) / now.price);
        const meter = h(
          '.gl-meter.two',
          vars(h('i'), { '--v': before }),
          vars(h('i.add'), { '--l': `${before * 100}%`, '--v': after - before }),
        );
        return [meter, h('.gl-prevline', finishAfter(now, v, after)), flow('Extra', G.even(data().extra), -v, '.gl-dotted')];
      },
    });
  }

  // What there is, and what an amount makes of it.
  const flow = (label, amount, by, cls = '') =>
    h(`.gl-flow${cls}`, h('span', label), h('b', by ? [h('span.approx', `${money(amount)} → `), money(amount + by)] : money(amount)));

  // The date the finish moves to, where the page can tell.
  function finishAfter(goal, add, after) {
    if (after >= 1) return h('span.gl-pill.gl-good', icons.tick(), 'All saved');
    const then = add && G.finishWith(goal, add);
    if (!then?.date) return add ? h('b', G.pct(after)) : goal.finish ? [h('span', 'Finish'), h('b', planDate(goal.finish))] : null;
    const was = G.finishWith(goal, 0);
    const sooner = was.periods - then.periods;
    // Past a lifetime there are no weeks worth counting.
    if (!sooner || yearsOff(was.date) > 99) return [h('span', 'Finish'), h('b', planDate(then.date))];
    return [
      h('span', 'Finish'),
      h('s', planDate(was.date)),
      ' → ',
      h('b', planDate(then.date)),
      h('span.gl-pill.gl-good', `${G.count(sooner)} sooner`),
    ];
  }

  function takeOut(id) {
    const goal = G.goal(id);
    if (!goal) return gone();
    if (!goal.saved || goal.state === 'bought' || goal.dormant) return;
    amountSheet({
      goal,
      cap: () => G.goal(id)?.saved || 0,
      verb: 'Take out',
      kind: 'take-out',
      again: () => takeOut(id),
      preview: (v) => [flow('Saved', G.even(G.goal(id)?.saved || 0), -v), flow('Extra', data().extra, v, '.gl-dotted')],
    });
  }

  // ---- changing a goal

  function edit(id) {
    const goal = G.goal(id);
    if (!goal) return gone();
    const code = data().currency.code;
    let was = detailsOf(goal);
    const name = h('input', { type: 'text', name: 'name', maxlength: 40, autocomplete: 'off', value: was.name });
    const figured = (price) => written(G.even(price));
    const price = figureInput({ name: 'price', value: figured(was.price) });
    // Money saved past a lower price goes back to Extra, which is said before it is done.
    const surplus = h('p.gl-surplus', { hidden: true, 'aria-live': 'polite' });
    let told = goal; // the goal as it was when the sum was last said, which a save goes by
    // A price left as shown gives nothing back, and a bought goal keeps what it has.
    const over = () => {
      const to = isWrong(price) || price.value === figured(was.price) || told.state === 'bought' ? 0 : read(price);
      return to > 0 ? G.givenBack(told, to) : 0;
    };
    function sayOver() {
      told = G.goal(id) || told;
      surplus.hidden = !over();
      surplus.textContent = over() ? `${money(G.even(over()))} goes back to Extra` : '';
    }
    figure(price, (typed) => {
      checkPrice(price, typed);
      sayOver();
    });
    const target = targetField({ value: was.target });
    const note = h('input', { type: 'text', name: 'note', maxlength: 200, autocomplete: 'off', value: was.note });
    const grid = categoryGrid(was.category);
    const chosen = () => Number($('input:checked', grid)?.value || 0);
    const go = h('button.btn.main.wide', { type: 'submit' }, h('span', 'Save'), icons.tick());
    const priceBox = field('Price', vars(h('span.money', h('span.unit', symbol()), price), { '--unit': symbol().length }));
    const fields = {
      name: field('Name', name),
      price: priceBox,
      target: field('Wanted by', target),
      note: field('Note', note),
      category: h('.field', h('b', 'Category'), grid),
    };
    const form = h(
      'form.gl-edit',
      { novalidate: true, 'data-goal': id },
      fields.name,
      h('.two', fields.price, fields.target),
      surplus,
      fields.note,
      fields.category,
      go,
    );

    // Each field as its input holds it, and as a goal's details would fill it.
    const controls = {
      name: [() => name.value, (d) => d.name, (v) => (name.value = v), (d) => d.name],
      price: [
        () => price.value,
        (d) => figured(d.price),
        (v) => {
          price.value = v;
          right(price);
        },
        (d) => money(G.even(d.price)),
      ],
      target: [
        () => target.value,
        (d) => d.target,
        (v) => target.set(v),
        (d) => (d.target ? G.fullDate(d.target) : '–'),
      ],
      note: [() => note.value, (d) => d.note, (v) => (note.value = v), (d) => d.note || '–'],
      category: [
        chosen,
        (d) => d.category,
        (v) => $$('input', grid).forEach((input) => (input.checked = Number(input.value) === v)),
        (d) => G.category(d.category)?.name || '–',
      ],
    };

    // Someone else changed the goal: what was not typed over takes its new value and says what it was, and the rest
    // says what it is now.
    async function changed(failure, loaded) {
      await loaded;
      if (away(form)) return;
      const now = G.goal(id);
      if (!now) return gone();
      if (recast(failure, code)) {
        toast(G.unsaid(failure, 'edit'));
        return edit(id);
      }
      const next = detailsOf(now);
      followCategories(grid);
      $$('.gl-changed', form).forEach((el) => el.remove());
      for (const [key, [typed, filled, set, said]] of Object.entries(controls)) {
        const theirs = filled(next) !== filled(was);
        if (typed() === filled(was)) {
          set(filled(next));
          if (theirs) fields[key].append(h('p.gl-changed', `Was: ${said(was)}`));
        } else if (theirs && typed() !== filled(next)) {
          fields[key].append(h('p.gl-changed', `Now: ${said(next)}`));
        }
      }
      // Owners have no field here, and go back as they now are.
      if (String(next.owners) !== String(was.owners)) {
        const names = next.owners.map((one) => G.person(one)?.name).filter(Boolean);
        go.before(h('p.gl-changed', `Owners now: ${names.join(', ')}`));
      }
      was = next;
      $('.gl-for span:last-child', budget.sheet).textContent = next.name;
      sayOver();
    }

    saves(
      form,
      go,
      'edit',
      () => {
        if (!name.value.trim()) return void shake(name);
        // A price left as shown goes back as it came.
        const to = price.value === figured(was.price) ? was.price : read(price);
        if (!(to > 0)) return void shake(price);
        return [
          'PUT',
          `/${id}`,
          {
            // With any new price: where money goes back, the server refuses the save once what is saved is no longer this.
            ...(to !== was.price && { wasSaved: (told.own || told).saved }),
            name: name.value.trim(),
            price: to,
            target: target.value,
            category: chosen(),
            note: note.value.trim(),
            owners: was.owners,
            was,
            currency: code,
          },
        ];
      },
      {
        // What they changed: the rest follows what the goal now is.
        content: () => Object.values(controls).map(([typed, filled]) => typed() !== filled(was) && typed()),
        usual: (now, words) => words,
        held: ({ answer, loaded }) => reopen(form, id, answer, loaded),
        refused(failure, loaded) {
          if (!failure || failure.code === 'changed' || failure.field === 'category') return changed(failure, loaded);
        },
      },
    );
    raise(titleFor('Edit', goal), form, id);
  }

  // ---- bought

  const PAGE = 40;

  function bought(id) {
    let goal = G.goal(id);
    if (!goal) return gone();
    if (goal.dormant || goal.purchaseHidden) return;
    const fromGoal = inGoal();
    let already = goal.state === 'bought';
    let chosen = goal.purchase;
    // "No purchase" pressed: a goal can show none and still be tied to a pending one the bank has dropped.
    let none = false;
    let list = null;
    let shown = PAGE;
    const box = h('.gl-pick');
    const go = h('button.btn.main.wide', { type: 'submit' }, h('span', already ? 'Save' : 'Bought'), icons.tick());
    let week = null; // the period now running, which says what a purchase gives back to the budget
    // What Extra becomes: what was saved is freed, and a purchase of this period, which leaves its spending, takes
    // from that what the budget gets back.
    const released = () => {
      if (!week?.now) return h('.gl-flow', { hidden: true });
      const { now, budget: whole, spent, first, last } = week;
      const counted = (of) => {
        const p = list.purchases.find((one) => one.id === of);
        return p && p.date >= first && p.date <= last ? p.amount : 0;
      };
      const free = now.extra + now.budgetLeft + (already ? 0 : goal.saved);
      const left = whole == null ? 0 : Math.max(0, Math.min(whole - spent + counted(chosen) - counted(goal.purchase), free));
      const by = free - left - now.extra;
      const line = flow('Extra', now.extra, by, '.gl-dotted');
      line.hidden = !by && (already || !goal.saved);
      return line;
    };
    let back = released();
    const repaint = () => {
      const next = released();
      back.replaceWith(next);
      back = next;
    };
    const form = h('form.gl-buy', { novalidate: true, 'data-goal': id }, box, back, go);
    form.addEventListener('change', (e) => {
      chosen = e.target.value;
      repaint();
    });
    // Pressing the choice already made is no change.
    form.addEventListener('click', (e) => e.target.name === 'purchase' && (none = !e.target.value));

    function draw() {
      // The one it has comes first, then the newest.
      const all = [...list.purchases].sort(
        (a, b) => (b.id === goal.purchase) - (a.id === goal.purchase) || `${b.date} ${b.time}`.localeCompare(`${a.date} ${a.time}`),
      );
      const item = (p) => ({
        value: p.id,
        title: p.name,
        hint: `${budget.amounts(p, list.currency).big} · ${G.date(p.date)}`,
        lead: G.catTile({ category: p.categoryId }),
      });
      // Those of about the goal's price come first, the closest of them on top.
      const apart = (p) => Math.abs(Math.abs(p.amount) - goal.price) / goal.price;
      const like = all.filter((p) => !p.currency && p.id !== goal.purchase && apart(p) <= 0.3).sort((a, b) => apart(a) - apart(b)).slice(0, 5);
      const others = all.filter((p) => !like.includes(p));
      const later = { value: '', title: 'Later', lead: h('span.caticon.unset', icons.calendar()) };
      const group = (title, items) => {
        const picks = choices('purchase', items, chosen);
        picks.setAttribute('aria-label', title);
        // Alone it would only say the heading above it again.
        return [like.length > 0 && h('h3', title), picks];
      };
      const picks = [
        ...(like.length ? group(`About ${money(G.even(goal.price))}`, like.map(item)) : []),
        ...group(like.length ? 'Others' : 'Purchases', [later, ...others.slice(0, shown).map(item)]),
      ];
      const more =
        others.length > shown &&
        h(
          'button.btn.wide',
          {
            type: 'button',
            onclick: () => {
              const at = shown + 1;
              shown += PAGE;
              draw();
              $$('input', box)[at + like.length]?.focus();
            },
          },
          h('span', 'More'),
        );
      box.replaceChildren(...[h('p.gl-ask-which', h('b', 'Which purchase?')), ...picks, more].filter(Boolean));
    }
    async function load() {
      box.replaceChildren(h('p.hint', { role: 'status' }, 'Looking…'));
      try {
        // Without the week only the line on Extra is missing.
        [list, week] = await Promise.all([G.get(`/${id}/purchases`), G.week().catch(() => null)]);
        draw();
        repaint();
      } catch (failure) {
        if (failure.code === 'not-found' && (await G.load()) && !G.goal(id) && box.isConnected) return gone();
        box.replaceChildren(didNotLoad(failure, load));
      }
    }

    // Someone else marked it bought or picked for it: it is drawn again from how it now is. A choice of the
    // person's own stays.
    async function changed(loaded) {
      await loaded;
      if (away(form)) return;
      const now = G.goal(id);
      if (!now) return gone();
      if (now.purchaseHidden) return open(id);
      if (chosen === goal.purchase && !none) chosen = now.purchase;
      goal = now;
      already = goal.state === 'bought';
      go.firstChild.textContent = already ? 'Save' : 'Bought';
      $('#sheet-title', budget.sheet).textContent = already ? 'Purchase' : 'Bought';
      repaint();
      await load();
      box.prepend(h('p.gl-changed', 'Changed'));
    }

    saves(
      form,
      go,
      'bought',
      () => {
        // Nothing is said of a purchase before the list is here to say it from.
        if (already && (!list || (chosen === goal.purchase && !none))) return void (fromGoal ? open(id) : budget.shut({ whole: true }));
        return ['PUT', `/${id}/bought`, { purchase: chosen || null, was: boughtWas(goal) }];
      },
      {
        content: () => [already, chosen],
        usual: () => !already && 'Bought',
        held: ({ answer, loaded }) => (fromGoal ? reopen(form, id, answer, loaded) : done(form)),
        // The goal may have changed, and the purchase may have gone or be another goal's by now.
        refused(failure, loaded) {
          if (!failure || failure.code === 'changed') return changed(loaded);
          if (['conflict', 'not-found'].includes(failure.code)) load();
        },
      },
    );
    raise(titleFor(already ? 'Purchase' : 'Bought', goal), form, id);
    load();
  }

  // ---- half and the full price

  // How long it took from the first money in to today, '' where there is nothing to say: all of it put in today, or
  // part of its history not this person's to see.
  async function savedIn(goal) {
    let { history: entries } = goal;
    if (goal.moreHistory) {
      try {
        ({ history: entries } = await G.get(`/${goal.id}/moves`));
      } catch {
        return '';
      }
    }
    // What is shown adds up to what is saved, give or take a translated digit, unless some of it is left out.
    const sum = entries.reduce((total, entry) => total + entry.amount, 0);
    if (!entries.length || Math.abs(sum - goal.saved) > entries.length) return '';
    const days = daysBetween(entries.at(-1).day, data().today);
    const each = { day: 1, week: 7, month: 30.44 }[data().every];
    if (days >= each) return G.count(Math.round(days / each));
    return days ? `${days} ${days === 1 ? 'day' : 'days'}` : '';
  }

  function fullPrice(goal) {
    const price = own(goal, G.even(goal.price, goal.currency));
    const total = (label, value) => h('div', h('dt', label), h('dd', value));
    const took = h('dd');
    const time = h('div', { hidden: true }, h('dt', 'Saved in'), took);
    savedIn(goal).then((said) => {
      took.textContent = said;
      time.hidden = !said;
    });
    const body = h(
      '.gl-win',
      h('.gl-sun', icons.sun()),
      vars(h('p.gl-wbig', price), { '--size': `${Math.min(84, Math.floor(560 / price.length))}px` }),
      h('p.gl-wname', goal.name),
      h(
        'dl.gl-totals',
        time,
        data().people.length > 1 && total('Owners', G.owners(goal, 'sm')),
      ),
      h('button.btn.white.wide', { type: 'button', onclick: () => bought(goal.id) }, h('span', 'Bought it')),
      h('button.btn.clear.wide', { type: 'button', onclick: () => budget.shut() }, h('span', 'Later')),
    );
    raise(h('div', heading('All saved'), h('p', day(data().today, { day: 'numeric', month: 'long' }))), body);
    $('.panel', budget.sheet).classList.add('gl-done');
  }

  // Scrolls a goal's card clear of where a message comes to stand, and is over once it is there.
  async function clearOfToast(card) {
    const boxes = ['.gl-panel', '.screen'].map((one) => card.closest(one));
    const from = boxes.map((box) => box.scrollTop);
    card.classList.add('gl-clear');
    card.scrollIntoView({ block: 'nearest', behavior: 'instant' });
    card.classList.remove('gl-clear');
    const at = boxes.findIndex((box, i) => box.scrollTop !== from[i]);
    if (at < 0 || kit.calm()) return;
    // Tried at once, it is known to move and how far, so that the message waits for no scroll that never comes.
    const box = boxes[at];
    const top = box.scrollTop;
    box.scrollTop = from[at];
    box.scrollTo({ top, behavior: 'smooth' });
    // The person can stop it on its way.
    const until = performance.now() + 800;
    while (Math.abs(box.scrollTop - top) >= 1 && performance.now() < until) await wait(30);
  }

  function halfway(id) {
    const goal = G.goal(id);
    const cards = $$(`.gl-card[data-goal="${id}"]`);
    if (!goal || !cards.length) return;
    toast(`Halfway · ${goal.name}`, true);
    for (const el of cards) {
      el.classList.remove('gl-shine');
      el.offsetWidth;
      el.classList.add('gl-shine');
    }
  }

  // ---- the piggy, for a goal reached
  // A scene can be run later than asked for, after the piggy has moved, so each looks at where it is first.

  // Coins into its slot and a somersault on the goals bar, before the full price opens. Returns a wait for the end
  // of them, or nothing where there is no piggy there to do them.
  function cheerOn() {
    if (budget.piggy?.at !== 'goals' || document.hidden) return;
    const page = budget.stack.at(-1).el;
    const source = () => $('.gl-pour', page) || $('.gl-figures', page) || 'slot';
    const there = () => budget.piggy.at === 'goals';
    const confetti = (pet) => there() && pet.confetti();
    // A coin still in the air when the page is left ends there, not over the next one.
    const keepTo = (thrown) => {
      if (!thrown?.isConnected) return;
      if (budget.stack.at(-1)?.el === page) requestAnimationFrame(() => keepTo(thrown));
      else thrown.getAnimations()[0]?.finish();
    };
    // One at a time, so that none is thrown once the page is left.
    const coin = (pet, i) =>
      pet.do(() => {
        if (!there()) return;
        budget.piggy.coins.toss(source(), 'slot', { up: 60, stare: i === 0 }).then(() => {
          if (!there()) return;
          pet.gulp();
          pet.face = 'star';
        });
        keepTo($$('.petcoin', budget.app).at(-1));
      });
    let over;
    budget.piggy.play((pet) => {
      if (budget.piggy.at !== 'goals') return [];
      let end;
      over = new Promise((done) => (end = done));
      return [
        pet.wait(0.2, 'wow', [2, 3]),
        ...[0, 1, 2].flatMap((i) => [coin(pet, i), pet.wait(0.135)]),
        pet.wait(0.845),
        // At the top of the somersault.
        pet.do(() => setTimeout(confetti, 330, pet)),
        ...pet.flip(),
        pet.do(end),
      ];
    });
    // Never held up by more than a second, whatever becomes of the piggy.
    return () => over && Promise.race([over, wait(1000)]);
  }

  // Its dance under the sun: the piggy waits with it until it has climbed up there.
  function dance() {
    budget.piggy?.play((pet) => {
      if (budget.piggy.at !== 'sun') return [];
      const confetti = pet.do(() => {
        pet.confetti();
        pet.face = 'happy';
      });
      return [confetti, ...pet.dance(), confetti, ...pet.cheer(2, 16), ...pet.love()];
    });
  }

  function celebrate(id, kind) {
    afterSheet(async () => {
      const goal = G.goal(id);
      if (!goal) return;
      if (kind !== 'half') {
        fullPrice(goal);
        dance();
        return;
      }
      const card = $(`.gl-card[data-goal="${id}"]`);
      if (card) await clearOfToast(card);
      // Another sheet can have been opened meanwhile.
      afterSheet(() => halfway(id));
    });
  }

  budget.goalSheets = { add, open, putIn, takeOut, bought, celebrate, cheerOn };
}
