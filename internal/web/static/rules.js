'use strict';
// Category rules: a form that shows the past purchases it matches as it is filled in, and the rules in the
// order they are tried, each changed where it stands.
{
  const { h, vars, icons, api, words, wholeCash, parseAmount, writeNumber, currencySymbol, day, yearOf, toast, swap, fold, unfold, Failure } = kit;

  const MESSAGES = {
    contains: 'Type part of a shop’s name.',
    band: 'Choose any amount, under an amount, or an amount or more.',
    amount: 'Enter an amount above zero.',
    category: 'Choose a category.',
  };
  const SHOWN = 5; // matches shown before "Show all"

  budget.register('rules', (p) => {
    let page = null;
    let open = null; // the rule being edited: { id, li, row, box }
    const formHost = h('.rl-host', h('p.fine', 'Loading…'));
    const body = h('.rl');
    const hits = h('section.rl-hits', { 'data-key': 'hits', hidden: true });
    const list = h('ul.rl-list');
    const rulesHead = h('h2.sec', 'Rules, first match wins');
    const rules = h('section.rl-rules', { 'data-key': 'rules' }, rulesHead, list);
    // With no rules yet, the shops paid most often stand where they will be, to start one from.
    const shopList = h('ul.rl-list');
    const shopsPart = h('section.rl-shops', { 'data-key': 'shops', hidden: true }, h('h2.sec', 'Frequent shops'), shopList);
    let shops = null;
    const typed = new Map(); // rule id -> { code, state } changed and not saved, kept while the page is open
    // Leaving asks first while a form on the page is marked. A rule's fields go when it closes, so the mark is
    // on a form of its own.
    const unsaved = h('form', { hidden: true });
    const mark = () => unsaved.toggleAttribute('data-changed', typed.size > 0);
    const forget = (id) => {
      typed.delete(id);
      mark();
    };
    // The requests that answer with rules, numbered as they are sent.
    let sent = 0;
    let latest = 0;
    let saving = 0; // the saves that are out
    const out = new Map(); // rule id -> the fields of a save that is out

    // Escape closes what is open under a row, and not the page.
    list.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || !open) return;
      e.preventDefault();
      e.stopPropagation();
      // Cancelling would forget what a save that is out may still give back.
      if (!out.has(open.id)) open.box.querySelector('.cancel').click();
    });

    const money = (amount) => wholeCash(amount, page.currency);
    const nameOf = (id) => page.categories.find((c) => c.id === id)?.name || 'Another category';
    const bandWords = (rule) =>
      rule.band === 'under' ? `under ${money(rule.amount)}` : rule.band === 'over' ? `${money(rule.amount)} or more` : '';
    const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
    // A member's rule reaches only the past purchases they can see.
    const seen = () => (page.limited ? ' you can see' : '');

    // ---- the form, for a new rule on the card and for one being changed in its row

    // shown is where the matches go. saved(answer) is told of a good save. kept is what had been typed, when the
    // fields are drawn again after the page changed under them.
    function ruleForm({ rule, shown, saved, extra, kept }) {
      const id = (part) => `rule-${rule?.id || 'new'}-${part}`;
      const state = { contains: '', band: 'any', amount: '', category: 0, past: true };
      if (rule) {
        const { contains, band, category, past } = rule;
        const amount = rule.amount ? writeNumber(rule.amount / 10 ** page.currency.decimals, page.currency.decimals, { grouped: true }) : '';
        Object.assign(state, { contains, band, category, amount, past });
      }
      const was = JSON.stringify(state);
      if (kept) Object.assign(state, kept);
      const spending = page.categories.filter((c) => !c.income);
      let preview = null;
      let refused = ''; // why the rule as it stands would not be taken
      let asked = 0;
      let timer;
      let all = false;

      const draft = () => {
        const amount = state.band === 'any' ? null : parseAmount(state.amount, page.currency.decimals);
        return {
          ...(rule && { id: rule.id }),
          contains: state.contains.trim(),
          band: state.band,
          amount: amount > 0 ? amount : null,
          currency: page.currency.code,
          category: state.category,
          past: state.past,
        };
      };
      const ready = (d) => d.contains && (d.band === 'any' || d.amount);

      function say() {
        if (!ready(draft()) || !preview || refused) return '';
        const n = preview.matches;
        if (!n) return 'No past purchase matches yet.';
        if (!state.category || !state.past)
          return `${plural(n, 'past purchase', 'past purchases')}${seen()} ${n === 1 ? 'matches' : 'match'}${state.category ? `, left as ${n === 1 ? 'it is' : 'they are'}` : ''}.`;
        return `${preview.change} of ${plural(n, 'past purchase', 'past purchases')}${seen()} will change.`;
      }
      function outcome(c) {
        const now = c.from ? nameOf(c.from) : 'No category';
        if (c.why === 'hand') return `${now}, picked by hand`;
        if (c.why === 'rule') return `${now}, earlier rule`;
        if (c.why === 'same' || !state.category || !state.past) return now;
        return [`${now} → `, h('b', nameOf(state.category))];
      }
      function draw() {
        summary.textContent = say();
        const rows =
          preview && ready(draft()) && !refused
            ? [...preview.changes.map((c) => ({ ...c, why: 'change' })), ...preview.stays].sort((a, b) =>
                (b.purchase.date + (b.purchase.time || '')).localeCompare(a.purchase.date + (a.purchase.time || '')),
              )
            : [];
        const fill = () => {
          shown.hidden = !rows.length;
          const more = preview && preview.matches - rows.length;
          shown.replaceChildren(
            h('h2.sec', 'Past purchases that match'),
            h(
              'ul.rl-list',
              rows.slice(0, all ? rows.length : SHOWN).map((c) => {
                const p = c.purchase;
                // With no rate for them, the amounts come in the account's own currency and say so.
                const shownIn = p.paid == null && p.rate ? p.rate.from : page.currency;
                const when = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(p.date, new Date().toISOString().slice(0, 10)) });
                return h(
                  'li.rl-hit',
                  h('span.t', h('b', p.name || p.merchant), h('small.go', `${when}${p.time ? ` ${p.time}` : ''} · `, outcome(c))),
                  h('span.sum', h('b', wholeCash(p.amount, shownIn)), p.paid != null && h('small', wholeCash(p.paid, p.rate?.from || page.currency))),
                );
              }),
            ),
            ...(rows.length > SHOWN && !all
              ? [h('button.rl-all', { type: 'button', onclick: () => ((all = true), fill()) }, more ? `Show ${rows.length - SHOWN} more` : `Show all ${rows.length}`)]
              : more > 0 && rows.length
                ? [h('p.hint', `and ${more} more`)]
                : []),
          );
        };
        // Only their coming and going moves the rules under them; while someone types they change in place.
        if (!rule && shown.hidden === !!rows.length)
          swap(() => [shown, rules, shopsPart].filter((el) => !el.hidden), () => {
            fill();
            placeShops();
          });
        else {
          // The past purchases of an open rule unfold below its fields, which may still be unfolding.
          const box = rule && shown.hidden && rows.length && shown.closest('.rl-fold:not([inert])');
          const tall = box?.offsetHeight;
          fill();
          if (box) fold(box, true, tall);
        }
      }

      // What was found stays on show until the next answer is here.
      function ask() {
        clearTimeout(timer);
        const mine = ++asked;
        const d = draft();
        if (!ready(d)) {
          preview = null;
          refuse('');
          return draw();
        }
        draw();
        timer = setTimeout(async () => {
          try {
            // The purchases a name matches are the same whatever the category, which may not be chosen yet.
            const answer = await api('POST', '/api/rules/preview', { ...d, category: d.category || spending[0]?.id });
            if (mine !== asked) return;
            preview = answer;
            refuse('');
            draw();
          } catch (failure) {
            if (mine !== asked) return;
            preview = null;
            refuse(failure.code === 'rule-exists' || (d.category && failure.field === 'contains') ? words(failure) : '');
            draw();
            if (!refused && d.category) summary.textContent = words(failure);
          }
        }, 250);
      }
      function refuse(why) {
        refused = why;
        note('contains', why);
      }
      function note(name, message) {
        const holder = form.querySelector(`[data-field="${name}"]`);
        const was = holder.querySelector('.wrong');
        if (was?.textContent === message) return;
        was?.remove();
        if (message) holder.append(h('small.wrong', { role: 'alert' }, message));
      }
      function tell(failure) {
        const holder = failure.field && form.querySelector(`[data-field="${failure.field}"]`);
        const why = failure.message_ || (holder && MESSAGES[failure.field]) || words(failure);
        // A row that has been closed has nowhere to say it.
        if (!holder || !form.isConnected || form.closest('.rl-rule:not(.open)')) return toast(`Not saved. ${why}`);
        note(failure.field, why);
        holder.scrollIntoView({ block: 'nearest' });
        const control = holder.querySelector('input, select');
        if (control) kit.shake(control);
      }

      const symbol = currencySymbol(page.currency.code) || page.currency.code;
      const contains = h('input', {
        type: 'text',
        id: id('contains'),
        autocomplete: 'off',
        autocapitalize: 'off',
        spellcheck: 'false',
        enterkeyhint: 'done',
        placeholder: 'e.g. cafe',
        oninput: (e) => {
          state.contains = e.target.value;
          ask();
        },
      });
      contains.value = state.contains;
      const category = kit.select(
        {
          id: id('category'),
          onchange: (e) => {
            state.category = Number(e.target.value);
            note('category', '');
            ask();
          },
        },
        [['', 'Choose'], ...spending.map((c) => [String(c.id), c.name])],
        state.category ? String(state.category) : '',
      );
      if (!state.category) category.querySelector('option').disabled = true;
      const amount = h('input', {
        type: 'text',
        inputmode: page.currency.decimals ? 'decimal' : 'numeric',
        autocomplete: 'off',
        enterkeyhint: 'done',
        placeholder: '0',
        'aria-label': `Amount in ${kit.currencyName(page.currency.code)}`,
        oninput: (e) => {
          state.amount = e.target.value;
          note('amount', '');
          ask();
        },
      });
      amount.value = state.amount;
      const amountBox = vars(h('span.money', { hidden: state.band === 'any' }, h('span.unit', symbol), amount), { '--unit': symbol.length });
      const band = kit.select(
        {
          id: id('band'),
          onchange: (e) => {
            state.band = e.target.value;
            amountBox.hidden = state.band === 'any';
            note('amount', '');
            if (state.band !== 'any') amount.focus();
            ask();
          },
        },
        [['any', 'Any'], ['under', 'Under'], ['over', 'From']],
        state.band,
      );
      const past = h('input.switch', {
        type: 'checkbox',
        role: 'switch',
        checked: state.past,
        onchange: (e) => {
          state.past = e.target.checked;
          draw();
        },
      });
      const summary = h('p.rl-sum', { role: 'status' });
      const label = h('span', rule ? 'Save' : 'Save rule');
      const save = h(rule ? 'button.btn.main' : 'button.btn.white.wide', { type: 'submit' }, label, icons.tick());

      const form = h(
        'form.rl-form',
        { novalidate: true },
        h('.rl-field', { 'data-field': 'contains' }, h('label', { for: id('contains') }, 'Name contains'), contains),
        // On a phone the rest of a new rule waits until its name is typed.
        h(
          '.rl-more',
          h(
            'div',
            h('.rl-line', { 'data-field': 'category' }, h('label', { for: id('category') }, 'Category'), category),
            h('.rl-line', { 'data-field': 'amount' }, h('label', { for: id('band') }, 'Amount'), h('span.rl-band', band, amountBox)),
            h('label.rl-line', 'Past purchases too', past),
            h('.rl-foot', summary, extra ? h('.catacts', extra, save) : save),
          ),
        ),
      );
      function touched() {
        if (!rule) return (form.dataset.changed = '');
        const changed = JSON.stringify(state) !== was;
        form.toggleAttribute('data-changed', changed);
        if (changed) typed.set(rule.id, { code: page.currency.code, state: { ...state } });
        else typed.delete(rule.id);
        mark();
      }
      // A list or a switch has its new value only once "change" has run.
      form.addEventListener('input', touched);
      form.addEventListener('change', touched);
      form.addEventListener('submit', async (e) => {
        e.preventDefault();
        if (save.disabled) return;
        const d = draft();
        const missing = !d.contains ? 'contains' : !d.category ? 'category' : state.band !== 'any' && !d.amount ? 'amount' : '';
        if (missing) return tell(new Failure('bad-request', missing));
        if (refused) return kit.shake(contains);
        const had = form.contains(document.activeElement) && document.activeElement;
        save.disabled = true;
        form.inert = true;
        label.textContent = 'Saving…';
        // A preview still waiting would be asked after the save, and judge the rule against itself.
        clearTimeout(timer);
        saving++;
        p.isSaving = Date.now();
        if (rule) out.set(rule.id, form.parentElement);
        const settled = () => {
          if (rule) out.delete(rule.id);
          if (!--saving) p.isSaving = false;
        };
        const mine = ++sent;
        try {
          const { id: _, ...draftSent } = d;
          const made = await (rule ? api('PUT', `/api/rules/${rule.id}`, draftSent) : api('POST', '/api/rules', draftSent));
          delete form.dataset.changed;
          settled();
          if (!saving) budget.saveDone();
          asked++;
          if (rule) forget(rule.id);
          take(mine, { rules: made.rules });
          saved();
          toast(
            d.past && made.preview.change
              ? `Rule saved. ${plural(made.preview.change, 'past purchase', 'past purchases')} changed.`
              : 'Rule saved.',
            true,
          );
        } catch (failure) {
          settled();
          budget.saveFailed();
          form.inert = false;
          save.disabled = false;
          label.textContent = rule ? 'Save' : 'Save rule';
          if (had && document.activeElement === document.body) had.focus({ preventScroll: true });
          tell(failure);
          if (failure.code === 'changed') {
            await reload();
            redo(rule, { ...state });
          } else if (!rule) {
            // The rule may have been saved before applying it failed: show the list as it is.
            await reload();
          }
          if (failure.code !== 'changed') ask();
        }
      });
      if (kept) form.dataset.changed = '';
      if (rule || kept) ask();
      return form;
    }

    // Draws the fields again with what was typed, once the figures around them have changed.
    function redo(rule, kept) {
      if (!rule) return newForm(kept);
      const now = page.rules.find((r) => r.id === rule.id);
      if (!now) return;
      // The person has gone on to another rule, which opening this one again would close.
      if (open && open.id !== rule.id) return;
      if (open) toggle(now, open.li);
      toggle(now, list.querySelector(`[data-go="rules-row/${rule.id}"]`).closest('li'), kept);
    }

    // The form for a new rule, empty again after each save.
    function newForm(kept) {
      formHost.replaceChildren(
        ruleForm({
          kept,
          shown: hits,
          saved: () =>
            glide(() => {
              hits.hidden = true;
              newForm();
              drawRules();
            }),
        }),
      );
    }

    // ---- the rules, in the order they are tried

    function drawRules() {
      const was = open;
      // Taking the fields out to put them under the new row drops their focus.
      const held = was?.box.contains(document.activeElement) && document.activeElement;
      open = null;
      const all = page.rules;
      for (const id of typed.keys()) if (!all.some((r) => r.id === id)) forget(id);
      if (!all.length) findShops();
      list.replaceChildren(
        ...all.map((rule, i) => {
          const band = bandWords(rule);
          const mover = (by, label, shape) =>
            h('button.rl-btn', {
              type: 'button',
              'aria-label': `${label}: ${rule.contains}`,
              'data-go': `rules-move/${rule.id}/${by}`,
              disabled: i + by < 0 || i + by >= all.length,
              onclick: () => move(rule.id, by),
            }, shape);
          const li = h(
            'li.rl-rule',
            { 'data-key': `rule-${rule.id}` },
            h(
              '.rl-row',
              h(
                'button.rl-open',
                { type: 'button', 'data-go': `rules-row/${rule.id}`, 'aria-expanded': 'false', onclick: () => toggle(rule, li) },
                h('span.n', i + 1),
                h('span.t', h('b', `“${rule.contains}”`), h('small', h('span.to', nameOf(rule.category)), [band, rule.past && 'past too'].filter(Boolean).map((said) => ` · ${said}`))),
              ),
              all.length > 1 && h('.rl-acts', mover(-1, 'Move up', up()), mover(1, 'Move down', icons.down())),
            ),
          );
          return li;
        }),
      );
      rules.hidden = !all.length;
      placeShops();
      // A rule being changed stays open, with what was typed, while the others move about it.
      const row = was && list.querySelector(`[data-go="rules-row/${was.id}"]`);
      if (row) {
        const li = row.closest('li');
        li.append(was.box);
        li.classList.add('open');
        row.setAttribute('aria-expanded', 'true');
        open = { id: was.id, li, row, box: was.box };
        if (held) held.focus({ preventScroll: true });
      }
    }
    const up = () => {
      const arrow = icons.down();
      arrow.style.transform = 'rotate(180deg)';
      return arrow;
    };
    // Redraws what is under the card: what stays glides to its place and what is new fades in. With a rule open the
    // others would slide across its fields, so then they change places at once.
    function glide(change, focus) {
      budget.keepFocus([list], () => list.querySelector(`[data-go="${focus}"]:enabled`) || list.querySelector('.rl-open') || formHost.querySelector('input'), () =>
        open ? change() : swap(() => [hits, rules, shopsPart, ...list.children].filter((el) => !el.hidden), change, formHost.closest('.deck-card'), list),
      );
    }

    // ---- the shops to start a first rule from

    async function findShops() {
      if (shops) return;
      shops = [];
      let rows;
      try {
        ({ rows } = await api('GET', '/api/search'));
      } catch {
        return; // only a short cut: the form does without
      }
      const times = new Map();
      for (const p of rows) {
        if (p.as !== 'spending' || p.excluded || p.kind || p.amount <= 0) continue;
        const name = p.name || p.merchant;
        const seenAt = times.get(name) || times.set(name, { name, category: p.category, n: 0 }).get(name);
        seenAt.n++;
      }
      shops = [...times.values()].sort((a, b) => b.n - a.n).slice(0, SHOWN);
      shopList.replaceChildren(
        ...shops.map((shop) =>
          h(
            'li.rl-shop',
            h(
              'button.rl-open',
              { type: 'button', onclick: () => startFrom(shop.name) },
              h('span.t', h('b', shop.name), shop.category && h('small', shop.category)),
            ),
          ),
        ),
      );
      swap(() => [shopsPart].filter((el) => !el.hidden), placeShops);
    }
    // The matches of what is being typed take their place.
    function placeShops() {
      shopsPart.hidden = !!page.rules.length || !shops?.length || !hits.hidden;
    }
    function startFrom(name) {
      const contains = formHost.querySelector('input');
      contains.value = name;
      contains.dispatchEvent(new Event('input', { bubbles: true }));
      contains.closest('[data-field]').scrollIntoView({ block: 'nearest' });
      formHost.querySelector('select').focus({ preventScroll: true });
    }

    // Folds the open rule shut, and settles once its fields are gone.
    function shut() {
      const was = open;
      open = null;
      was.row.setAttribute('aria-expanded', 'false');
      was.li.classList.remove('open');
      return unfold(was.box, false).then((whole) => whole && was.box.remove());
    }
    // Before the rules move about it.
    const shutOf = (id) => (open?.id === id ? shut() : Promise.resolve());

    // The fields of a rule in its row, with the past purchases they match.
    function fieldsOf(rule, kept) {
      const found = h('.rl-hits', { hidden: true });
      const close = () => {
        forget(rule.id);
        const { li: at, row: button } = open;
        toggle(rule, at);
        button.focus({ preventScroll: true });
      };
      // An amount typed in one currency is another amount in the next.
      if (typed.has(rule.id) && typed.get(rule.id).code !== page.currency.code) forget(rule.id);
      const form = ruleForm({
        rule,
        kept: kept || typed.get(rule.id)?.state,
        shown: found,
        saved: () =>
          shutOf(rule.id).then(() =>
            glide(() => {
              if (open?.id === rule.id) open = null;
              drawRules();
            }, `rules-row/${rule.id}`),
          ),
        extra: [
          h('button.quiet.catdel', { type: 'button', onclick: () => remove(rule) }, 'Delete'),
          h('button.quiet.cancel', { type: 'button', onclick: close }, 'Cancel'),
        ],
      });
      return h('.rl-fold', { hidden: true }, form, found);
    }

    function toggle(rule, li, kept) {
      if (open) {
        const same = open.id === rule.id;
        shut();
        if (same) return;
      }
      const row = li.querySelector('.rl-open');
      li.querySelector('.rl-fold')?.remove();
      // While its save is out a row opens as it was left, so that the answer lands on what is on show.
      const box = out.get(rule.id) || fieldsOf(rule, kept);
      li.append(box);
      li.classList.add('open');
      row.setAttribute('aria-expanded', 'true');
      open = { id: rule.id, li, row, box };
      unfold(box, true, li);
    }

    // Puts the answer to request number mine on the page. One overtaken by a later request's may lack its change, or
    // undo it, so the list is read again instead.
    function take(mine, answer) {
      if (mine < latest) return reload();
      latest = mine;
      page = { ...page, ...answer };
    }

    async function move(id, by) {
      const ids = page.rules.map((r) => r.id);
      const from = ids.indexOf(id);
      const to = from + by;
      if (from < 0 || !ids[to]) return;
      [ids[from], ids[to]] = [ids[to], ids[from]];
      const mine = ++sent;
      try {
        take(mine, await api('PUT', '/api/rules/order', { ids }));
        glide(() => {
          drawRules();
          // The rule pressed passes over the one it changes places with.
          list.querySelector(`[data-go="rules-row/${id}"]`)?.closest('li').classList.add('moved');
        }, `rules-row/${id}`);
      } catch (failure) {
        toast(words(failure));
        await reload();
      }
    }

    // reload redraws the rules from the server, for when the list on screen may be out of date.
    async function reload() {
      const mine = ++sent;
      try {
        take(mine, await api('GET', '/api/rules'));
        glide(drawRules);
      } catch {
        // The failure already shown stands.
      }
    }

    function remove(rule) {
      budget.ask({
        heading: `Delete the rule for “${rule.contains}”?`,
        body: 'Purchases it has already sorted keep their categories. New ones won’t be sorted by it.',
        yes: 'Delete rule',
        no: 'Keep it',
        act: async () => {
          const mine = ++sent;
          take(mine, await api('DELETE', `/api/rules/${rule.id}`));
          shutOf(rule.id).then(() => glide(drawRules));
        },
      });
    }

    async function load() {
      try {
        page = await api('GET', '/api/rules');
      } catch (failure) {
        formHost.replaceChildren();
        body.replaceChildren(kit.didNotLoad(failure, load));
        return;
      }
      // Only what takes the place of the waiting words comes in moving; the card's heading stays as it was.
      swap(() => [...body.children, ...formHost.children], () => {
        newForm();
        body.replaceChildren(hits, rules, shopsPart);
        drawRules();
      }, formHost.closest('.deck-card'));
    }
    load();

    return budget.screen({ title: 'Category rules', look: '.sw', card: [h('.deck-head', h('b', 'New rule')), formHost], body: [body, unsaved] });
  });
}
