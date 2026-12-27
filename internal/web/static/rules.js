'use strict';
// Category rules: a form with a live preview of past purchases, and the ordered list of rules.
{
  const { h, icons, api, words, cash, wholeCash, parseAmount, day, yearOf, toast, Failure } = kit;

  const MESSAGES = {
    contains: 'Type part of a shop’s name.',
    band: 'Choose any amount, under an amount or an amount or more.',
    amount: 'Enter an amount above zero.',
    category: 'Choose a category.',
  };

  budget.register('rules', (p) => {
    let page = null;
    const formHost = h('.rl-form', h('p.fine', 'Loading…'));
    const body = h('.rl', h('p.hint', 'Loading…'));

    const money = (amount) => wholeCash(amount, page.currency);
    const categoryName = (id) => page.categories.find((c) => c.id === id)?.name || 'Another category';
    const bandWords = (rule) =>
      rule.band === 'under'
        ? `under ${money(rule.amount)}`
        : rule.band === 'over'
          ? `${money(rule.amount)} or more`
          : '';

    // ---- the new rule

    const state = { contains: '', band: 'any', amount: '', category: 0, past: true };
    let preview = null;
    let drafted = 0;
    let timer;
    const previewHost = h('section.rl-preview', { hidden: true });
    let summary;
    let list;

    const draft = () => {
      const out = { contains: state.contains.trim(), band: state.band, amount: null, category: state.category, past: state.past };
      if (state.band !== 'any') {
        const amount = parseAmount(state.amount, page.currency.decimals);
        out.amount = amount > 0 ? amount : null;
      }
      return out;
    };
    const ready = (d) => d.contains && (d.band === 'any' || d.amount) && d.category;

    function tell(failure, form) {
      const name = failure.field;
      const holder = name && form.querySelector(`[data-field="${name}"]`);
      if (!holder) return toast(`Not saved. ${words(failure)}`);
      holder.querySelector('.wrong')?.remove();
      const note = h('small.wrong', { role: 'alert' }, MESSAGES[name] || words(failure));
      holder.append(note);
      // On a computer the form scrolls inside the card, so the message can sit out of view.
      note.scrollIntoView({ block: 'nearest' });
      const input = holder.querySelector('input');
      if (input) kit.shake(input);
    }

    const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
    // A member's rule reaches only the past purchases they can see.
    const seen = () => (page.limited ? ' within what you can see' : '');
    function describe() {
      const d = draft();
      if (!d.contains) return 'Type part of a shop’s name.';
      if (state.band !== 'any' && !d.amount) return 'Enter an amount to see what it matches.';
      if (!preview) return 'Looking at past purchases…';
      if (!preview.matches) return 'Nothing so far matches. It will still apply to new purchases.';
      if (!state.past) {
        const one = preview.matches === 1;
        return `${plural(preview.matches, 'past purchase', 'past purchases')} ${one ? 'matches' : 'match'}${seen()}. ${one ? 'It stays' : 'They stay'} as ${one ? 'it is' : 'they are'}; new ones will follow this rule.`;
      }
      let text = `Matches ${plural(preview.matches, 'past purchase', 'past purchases')}${seen()}; ${preview.change} would change.`;
      if (preview.kept) text += ` ${plural(preview.kept, 'keeps', 'keep')} its category.`;
      if (preview.same) text += ` ${preview.same} already ${preview.same === 1 ? 'has' : 'have'} it.`;
      return text;
    }

    function drawPreview() {
      summary.textContent = describe();
      const shown = preview && ready(draft()) ? preview : null;
      const rows = shown
        ? [...shown.changes.map((c) => ({ ...c, why: 'change' })), ...(shown.stays || [])].sort(
            (a, b) => (b.purchase.date + (b.purchase.time || '')).localeCompare(a.purchase.date + (a.purchase.time || '')),
          )
        : [];
      const outcome = (c) => {
        const now = c.from ? categoryName(c.from) : 'No category';
        if (c.why === 'change' && !state.past) return now;
        if (c.why === 'same') return `already ${now}`;
        if (c.why === 'hand') return `${now}, picked for this purchase: kept`;
        if (c.why === 'rule') return `${now}, set by an earlier rule: kept`;
        return [now, ' → ', h('b', categoryName(state.category))];
      };
      previewHost.hidden = !rows.length;
      previewHost.replaceChildren(
        h('h2.sec', state.past ? 'Would change' : 'Would match, left as they are'),
        h(
          'ul.rl-list',
          rows.map((c) => {
            const p = c.purchase;
            const when = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(p.date, new Date().toISOString().slice(0, 10)) });
            const charged = p.paid != null ? p.paid : p.amount;
            return h(
              'li.rl-hit',
              h(
                '.t',
                h('b', p.name || p.merchant),
                h('small', `${when}${p.time ? ` ${p.time}` : ''} · ${cash(charged, page.currency)}`),
              ),
              h('span.go', outcome(c)),
            );
          }),
        ),
        ...(shown && shown.matches > rows.length ? [h('p.hint', `and ${shown.matches - rows.length} more`)] : []),
      );
    }

    function ask() {
      clearTimeout(timer);
      const d = draft();
      preview = null;
      drawPreview();
      if (!ready(d)) return;
      timer = setTimeout(async () => {
        const mine = ++drafted;
        try {
          const answer = await api('POST', '/api/rules/preview', d);
          if (mine !== drafted) return;
          preview = answer;
        } catch (failure) {
          if (mine !== drafted) return;
          summary.textContent = words(failure);
          previewHost.hidden = true;
          return;
        }
        drawPreview();
      }, 250);
    }

    function buildForm() {
      const spending = page.categories.filter((c) => !c.income);
      state.category = spending[0]?.id || 0;
      const symbol = kit.currencySymbol(page.currency.code);

      const contains = h('input', {
        type: 'text',
        id: 'rule-contains',
        autocomplete: 'off',
        autocapitalize: 'off',
        spellcheck: 'false',
        placeholder: 'e.g. cafe',
        'aria-label': 'The name contains',
        oninput: (e) => {
          state.contains = e.target.value;
          ask();
        },
      });
      const amount = h('input', {
        type: 'text',
        id: 'rule-amount',
        inputmode: 'decimal',
        autocomplete: 'off',
        placeholder: '0',
        oninput: (e) => {
          state.amount = e.target.value;
          drawBands();
          ask();
        },
      });
      const amountField = h('.rl-field', { 'data-field': 'amount', hidden: true }, h('label', { for: 'rule-amount' }, `Amount in ${symbol || page.currency.code}`), amount);

      const bandButtons = ['any', 'under', 'over'].map((band) =>
        h('button.rl-pill', {
          type: 'button',
          onclick: () => {
            state.band = band;
            drawBands();
            amountField.hidden = band === 'any';
            if (band !== 'any') amount.focus();
            ask();
          },
        }),
      );
      function drawBands() {
        const typed = parseAmount(state.amount, page.currency.decimals);
        const figure = typed > 0 ? money(typed) : '';
        const labels = { any: 'Any amount', under: figure ? `Under ${figure}` : 'Under…', over: figure ? `${figure} or more` : '…or more' };
        bandButtons.forEach((button, i) => {
          const band = ['any', 'under', 'over'][i];
          button.textContent = labels[band];
          button.setAttribute('aria-pressed', String(state.band === band));
        });
      }
      drawBands();

      const categoryButtons = spending.map((c) =>
        h('button.rl-pill', {
          type: 'button',
          onclick: () => {
            state.category = c.id;
            categoryButtons.forEach((b, i) => b.setAttribute('aria-pressed', String(spending[i].id === c.id)));
            form.querySelector('[data-field="category"] .wrong')?.remove();
            ask();
          },
        }, c.name),
      );
      categoryButtons.forEach((b, i) => b.setAttribute('aria-pressed', String(spending[i].id === state.category)));

      const past = h('input.switch', {
        type: 'checkbox',
        role: 'switch',
        checked: true,
        onchange: (e) => {
          state.past = e.target.checked;
          drawPreview();
        },
      });
      summary = h('p.rl-sum', { role: 'status', 'aria-live': 'polite' });
      const save = h('button.btn.white.wide', { type: 'submit' }, h('span', 'Save rule'), icons.tick());

      const form = h(
        'form.rl-new',
        { novalidate: true },
        h('.rl-field', { 'data-field': 'contains' }, h('label', { for: 'rule-contains' }, 'When the name contains'), contains),
        h('.rl-field', { 'data-field': 'band', role: 'group', 'aria-label': 'and the amount is' }, h('p', 'and the amount is'), h('.rl-pills', bandButtons)),
        amountField,
        h('.rl-field', { 'data-field': 'category', role: 'group', 'aria-label': 'put it in' }, h('p', 'put it in'), h('.rl-pills', categoryButtons)),
        h('label.rl-past', h('span.t', h('b', 'Past purchases too'), h('small', 'Never one someone picked by hand')), past),
        h('.rl-foot', summary, save),
      );
      form.addEventListener('input', () => (form.dataset.changed = ''));
      form.addEventListener('submit', async (e) => {
        e.preventDefault();
        if (save.disabled) return;
        form.querySelectorAll('.wrong').forEach((w) => w.remove());
        const d = draft();
        const missing = !d.contains ? 'contains' : !d.category ? 'category' : state.band !== 'any' && !d.amount ? 'amount' : '';
        if (missing) return tell(new Failure('bad-request', missing), form);
        save.disabled = true;
        p.isSaving = Date.now();
        try {
          const made = await api('POST', '/api/rules', d);
          delete form.dataset.changed;
          p.isSaving = false;
          budget.saveDone();
          page.rules = made.rules;
          clearTimeout(timer);
          drafted++;
          state.contains = '';
          state.amount = '';
          contains.value = '';
          amount.value = '';
          preview = null;
          drawBands();
          drawPreview();
          drawRules();
          toast(made.rule.past && made.preview.change
            ? `Rule saved. ${plural(made.preview.change, 'past purchase', 'past purchases')}${seen()} changed.`
            : 'Rule saved.', true);
        } catch (failure) {
          p.isSaving = false;
          budget.saveFailed();
          tell(failure, form);
          // The rule may have been saved before applying it failed: show the list as it is.
          await reload();
        } finally {
          save.disabled = false;
        }
      });
      formHost.replaceChildren(form);
      drawPreview();
    }

    // ---- the rules, in the order they are tried

    function drawRules(focus) {
      const rules = page.rules;
      list.replaceChildren(
        ...rules.map((rule, i) => {
          const band = bandWords(rule);
          const mover = (by, label, shape) =>
            h('button.rl-btn', {
              type: 'button',
              'aria-label': `${label}: ${rule.contains}`,
              'data-move': `${rule.id}/${by}`,
              disabled: i + by < 0 || i + by >= rules.length,
              onclick: () => move(i, i + by, rule.id, by),
            }, shape);
          return h(
            'li.rl-rule',
            h('span.n', i + 1),
            h(
              '.t',
              h('p', 'Name contains ', h('b', `“${rule.contains}”`), band && `, ${band}`),
              h('small.rl-tags', h('span.rl-cat', categoryName(rule.category)), rule.past && h('span', 'Past purchases too')),
            ),
            h(
              '.rl-acts',
              mover(-1, 'Move up', up()),
              mover(1, 'Move down', icons.down()),
              h('button.rl-btn.rm', {
                type: 'button',
                'aria-label': `Delete the rule for ${rule.contains}`,
                onclick: () => remove(rule),
              }, icons.cross()),
            ),
          );
        }),
      );
      empty.hidden = rules.length > 0;
      listHead.hidden = !rules.length;
      if (focus) list.querySelector(`[data-move="${focus}"]`)?.focus({ preventScroll: true });
    }
    const up = () => {
      const arrow = icons.down();
      arrow.style.transform = 'rotate(180deg)';
      return arrow;
    };

    async function move(from, to, id, by) {
      const ids = page.rules.map((r) => r.id);
      [ids[from], ids[to]] = [ids[to], ids[from]];
      try {
        page = { ...page, ...(await api('PUT', '/api/rules/order', { ids })) };
        const place = page.rules.findIndex((r) => r.id === id) + 1;
        drawRules(`${id}/${by}`);
        toast(`Now number ${place} of ${page.rules.length}.`, true);
      } catch (failure) {
        toast(words(failure));
        await reload();
      }
    }

    // reload redraws the rules from the server, for when the list on screen may be out of date.
    async function reload() {
      try {
        page = { ...page, ...(await api('GET', '/api/rules')) };
        drawRules();
        ask();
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
          page = { ...page, ...(await api('DELETE', `/api/rules/${rule.id}`)) };
          drawRules();
          ask();
        },
      });
    }

    const listHead = h('h2.sec', { hidden: true }, 'Rules, first match wins');
    list = h('ul.rl-list');
    const empty = h('p.hint', 'No rules yet. The first one you save will show here.');

    async function load() {
      try {
        page = await api('GET', '/api/rules');
      } catch (failure) {
        formHost.replaceChildren();
        body.replaceChildren(
          h('.none', h('h3', 'This didn’t load'), words(failure), h('button.btn', { onclick: load }, h('span', 'Try again'))),
        );
        return;
      }
      // Only what takes the place of the waiting words comes in moving; the card's heading stays as it was.
      kit.swap(() => [body.parentElement, ...body.children, ...formHost.children], () => {
        buildForm();
        body.replaceChildren(previewHost, h('section.rl-rules', listHead, list, empty));
        drawRules();
      }, formHost.closest('.deck-card'));
    }
    load();

    return budget.screen({
      title: 'Category rules',
      card: [
        h('.deck-head', h('b', 'New rule'), h('small', 'Picks a category for you, before anyone has to')),
        formHost,
      ],
      body,
    });
  });
}
