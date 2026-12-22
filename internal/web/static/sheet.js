'use strict';
// The sheet that comes up from below: one purchase, opened from its row, or a question.
{
  const { $, $$, h, icons, move, fold, spring, EASE, day, capital, face, cardMark } = kit;
  const { view, app, home, pill, wide, buyer } = budget;

  const sheet = app.appendChild(h('div', { id: 'sheet', hidden: true }));
  app.append($('#toast'));
  let from = null; // the row the sheet grew out of
  let motions = [];
  let watchers = [];
  let closing = false;
  let pending = null; // saves what the open purchase's fields still hold
  let shown = null; // the purchase the sheet shows

  function unwatch() {
    for (const watcher of watchers) watcher.disconnect();
    watchers = [];
  }

  const under = () => budget.stack.at(-1)?.el || home;
  function hold(on) {
    under().inert = on;
    if (!budget.stack.length) pill.inert = on;
  }

  // Opens the sheet with these parts. Parts after the first two slide in one by one. With a row, the sheet
  // grows out of it, and its picture, name and amount fly to their new places.
  function raise(parts, { row = null, role = 'dialog' } = {}) {
    shown = null;
    const grip = h('.grip');
    const close = h('button.shut', { 'aria-label': 'Close', onclick: () => shut() }, icons.cross());
    const dim = h('.dim', { onclick: () => shut() });
    const slab = h('.slab');
    // The title stays above the scrolling body, so it and Close are always in reach.
    const [heading, ...rest] = parts;
    const body = h('.sheet-body', rest);
    const panel = h(
      '.panel',
      { role, 'aria-modal': 'true', 'aria-labelledby': 'sheet-title', tabindex: '-1' },
      slab,
      grip,
      close,
      h('.sheet-head', heading),
      body,
    );
    const spots = row && ['.av', 'b', 'em'].map((s) => $(s, row)?.getBoundingClientRect());
    const start = row?.getBoundingClientRect();
    from = row || document.activeElement;
    sheet.replaceChildren(dim, panel);
    sheet.hidden = false;
    hold(true);
    closing = false;
    unwatch();
    const syncBody = () => body.classList.toggle('scrolls', body.scrollHeight > body.clientHeight + 1);
    syncBody();
    const resizing = new ResizeObserver(syncBody);
    resizing.observe(panel);
    const changing = new MutationObserver(syncBody);
    changing.observe(panel, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: ['hidden', 'class'],
    });
    watchers = [resizing, changing];
    document.fonts?.ready.then(syncBody);

    const isWide = wide();
    const base = { fill: 'both', easing: EASE, duration: 520 };
    const end = panel.getBoundingClientRect();
    motions = [
      move(dim, [{ opacity: 0 }, { opacity: 1 }], { ...base, easing: 'ease-out', duration: 380 }),
      move(
        slab,
        start
          ? [
              {
                inset: `${start.top - end.top}px ${end.right - start.right}px ${end.bottom - start.bottom}px ${start.left - end.left}px`,
                borderRadius: '16px',
                boxShadow: '0 0 0 rgb(5 8 25/0)',
              },
              {},
            ]
          : [{ transform: 'translateY(100%)' }, { transform: 'none' }],
        { ...base, duration: isWide ? 460 : 500 },
      ),
    ];
    if (!isWide) {
      motions.push(
        move(
          under(),
          [
            { transform: 'none', borderRadius: '0px' },
            { transform: 'scale(.945) translateY(10px)', borderRadius: '30px' },
          ],
          base,
        ),
      );
      // What lies under a page must not show beside it once it is smaller.
      const veil = budget.stack.at(-1)?.veil;
      if (veil) motions.push(move(veil, [{ opacity: 0.34 }, { opacity: 1 }], { ...base, duration: 200 }));
    }
    if (row) {
      row.classList.add('lifted');
      [
        ['.who .av', null],
        ['h2', 'b'],
        ['.paid', 'em'],
      ].forEach(([selector, source], i) => {
        const el = $(selector, panel);
        if (!el || !spots[i]) return;
        const to = el.getBoundingClientRect();
        const at = spots[i];
        const size = (e) => parseFloat(getComputedStyle(e).fontSize);
        const scale = source ? size($(source, row)) / size(el) : 1;
        const x = at.left - to.left;
        const y = at.top + at.height / 2 - to.top - to.height / 2;
        motions.push(
          move(
            el,
            [
              { transformOrigin: '0 50%', transform: `translate(${x}px,${y}px) scale(${scale})` },
              { transformOrigin: '0 50%', transform: 'none' },
            ],
            base,
          ),
        );
      });
      motions.push(
        move(
          $('.who', panel),
          [{ borderColor: 'transparent' }, { borderColor: 'transparent', offset: 0.6 }, {}],
          {
            ...base,
            fill: 'backwards',
          },
        ),
      );
    }
    const follows = row
      ? [grip, close, $('.orig', panel), ...$$('.who>span:not(.av)', panel), $('.edits', panel), $('.id', panel)]
      : [grip, close, ...parts];
    follows.filter(Boolean).forEach((el, i) =>
      motions.push(
        move(
          el,
          [
            { opacity: 0, transform: 'translateY(16px)' },
            { opacity: 1, transform: 'none' },
          ],
          {
            ...base,
            duration: 420,
            delay: 110 + i * 25,
          },
        ),
      ),
    );
    panel.focus({ preventScroll: true });
  }

  // Plays the opening backwards, from where a finger has dragged the sheet to.
  function shut(dragged = 0) {
    if (sheet.hidden || closing) return;
    closing = true;
    shown = null;
    // A field removed from the page may fire no blur, so what it holds is saved now.
    pending?.();
    pending = null;
    const back = from;
    const panel = $('.panel', sheet);
    if (dragged) {
      move(panel, [{ transform: `translateY(${dragged}px)` }, { transform: 'none' }], {
        duration: 380,
        easing: EASE,
      });
    }
    panel.style.transform = '';
    for (const motion of motions) {
      motion.updatePlaybackRate(-1.3);
      motion.play();
    }
    const end = () => {
      if (!closing) return;
      closing = false;
      unwatch();
      sheet.hidden = true;
      sheet.replaceChildren();
      motions.forEach((motion) => motion.cancel());
      motions = [];
      hold(false);
      if (back?.classList.contains('lifted')) {
        back.classList.remove('lifted');
        $$('small', back).forEach((e) =>
          move(e, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: 'ease-out' }),
        );
      }
      // The row may have been drawn again while the sheet was open.
      const go = !back?.isConnected && back?.dataset.go;
      (go ? under().querySelector(`[data-go="${go}"]`) : back)?.focus({ preventScroll: true });
      budget.stillAgain();
    };
    Promise.allSettled(motions.map((motion) => motion.finished)).then(end);
    setTimeout(end, 700);
  }

  // ---- one purchase

  function paidWith(p) {
    if (p.way.kind === 'transfer') return 'Bank transfer';
    if (p.way.kind === 'debit') return 'Direct debit';
    return p.way.kind === 'card' ? [cardMark(p.network), p.way.last4] : null;
  }

  const isRefund = (p) => (p.as ? p.as === 'refund' : p.amount < 0);

  // With several accounts that count, or for one that does not, the line names the one it was paid from or back to.
  function aboutPayment(p) {
    const several = (p.private || view.page.accounts.length > 1) && p.account;
    const back = isRefund(p) && (several ? `refund to ${p.account}` : 'refund');
    const isIn = p.as === 'income' && 'money in';
    const isSent = p.way.kind === 'transfer' && !back && !isIn && p.account;
    const from = isSent ? `sent from ${p.account}` : !back && !isIn && several && `from ${p.account}`;
    const kind = budget.rowKind(p);
    const line = capital([kind || back || isIn, from, !kind && p.pending && 'pending'].filter(Boolean).join(', '));
    return p.excluded ? `${line} · excluded` : line;
  }

  const categoriesOf = () => view.page.categories || [];
  const SEARCH = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="9" cy="9" r="5.5"></circle><path d="m13.2 13.2 3.8 3.8"></path></svg>',
  );
  const PENCIL = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 15.5h3.2L16 6.7a2.3 2.3 0 0 0-3.2-3.2L4 12.3z"></path><path d="m11.6 4.7 3.2 3.2"></path></svg>',
  );
  // The text with the part that the search found marked.
  function marked(text, wanted) {
    const at = wanted ? text.toLowerCase().indexOf(wanted) : -1;
    if (at < 0) return text;
    return [text.slice(0, at), h('mark.hit', text.slice(at, at + wanted.length)), text.slice(at + wanted.length)];
  }
  const categoryOf = (id) => categoriesOf().find((c) => c.id === id);

  function details(p, row, currency) {
    if (!sheet.hidden) return;
    const person = buyer(p.by);
    const year = p.date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const date = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...year });
    const income = p.as === 'income';
    const back = income || isRefund(p);
    let { big, small } = budget.amounts(p, currency);
    // A row in another currency has no figure of its own in the account's, only its original.
    if (p.kind === 'foreign' && p.amount === 0 && small) [big, small] = [small, null];
    // What the sheet shows of the merchant name and the category, changed as the server takes each change.
    const state = {
      name: p.name,
      merchant: p.merchant || p.name,
      category: p.category || '',
      categoryId: p.categoryId || 0,
    };
    // The dialog is named by this text alone, not by the rename button's longer label.
    const nameText = h('span', { id: 'sheet-title' }, state.name);
    const title = h('h2', nameText);

    // The bank's own name stays here whenever the purchase shows a custom one.
    const idBlock = h('p.id');
    function paintId() {
      const lines = [
        p.bankText,
        p.iban.replace(/(.{4})(?=.)/g, '$1 '),
        p.reference,
      ].filter(Boolean);
      idBlock.replaceChildren(...lines.flatMap((line, i) => (i > 0 ? [h('br'), line] : [line])));
      idBlock.hidden = lines.length === 0;
    }
    paintId();

    // ---- the merchant's own name: tap the title to change it, the bank's name shown under it

    const bankName = h('small.bankname');
    function paintName() {
      nameText.textContent = state.name;
      // Editing moved the text out of the button; put it back before the button is shown again.
      nameText.hidden = false;
      titleBtn.replaceChildren(nameText);
      // A shop's name is everyone's, so it is not changed from an account the others may not see.
      title.replaceChildren(state.merchant && !p.private ? titleBtn : nameText);
      bankName.textContent = state.name !== state.merchant ? state.merchant : '';
      bankName.hidden = !bankName.textContent;
    }
    const titleBtn = h('button.titlebtn', {
      type: 'button',
      'aria-label': 'Rename merchant',
      onclick: () => editName(),
    }, nameText);
    const nameInput = h('input.titleedit', {
      type: 'text',
      maxlength: 30,
      autocomplete: 'off',
      enterkeyhint: 'done',
      'aria-label': 'Merchant name',
      placeholder: state.merchant,
    });
    let editing = false;
    function editName() {
      nameInput.value = state.name;
      showField();
      nameInput.select();
    }
    // The name text stays in the heading, hidden, so the dialog keeps its name while editing.
    function showField() {
      editing = true;
      nameText.hidden = true;
      // A field already shown stays put: moving it would blur it, and the blur would save again.
      if (nameInput.parentNode !== title) title.replaceChildren(nameInput, nameText);
      // A failed save on leaving the field must not pull focus back from where the person went.
      const at = document.activeElement;
      if (!at || at === document.body || title.contains(at)) nameInput.focus();
    }
    function stopEditing() {
      editing = false;
      paintName();
    }
    // Saved on Enter or on leaving the field; empty puts the bank's name back.
    async function saveName() {
      if (!editing) return;
      const typed = nameInput.value.trim();
      const send = typed === state.merchant ? '' : typed;
      const next = send || state.merchant;
      if (next === state.name) return stopEditing();
      editing = false;
      try {
        await kit.api('PATCH', '/api/merchants', { merchant: state.merchant, name: send });
        state.name = next;
        budget.reread();
      } catch (failure) {
        // What was typed stays in the field, to try again or to leave with Escape.
        kit.toast(`Not saved. ${kit.words(failure)}`);
        return showField();
      }
      paintName();
    }
    nameInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        saveName().then(() => {
          if (!editing) titleBtn.focus();
        });
      } else if (e.key === 'Escape') {
        // Escape cancels the edit, and does not reach the sheet's own Escape.
        e.stopPropagation();
        stopEditing();
        titleBtn.focus();
      }
    });
    nameInput.addEventListener('blur', () => saveName());
    paintName();

    // ---- the category: this purchase's, and the one the merchant's next purchases start with

    const catIconBox = h('span.caticon');
    const catName = h('small');
    const catBtn = h(
      'button.catbtn',
      {
        type: 'button',
        'aria-expanded': 'false',
        'aria-controls': 'category-picker',
        onclick: () => showPicker(!open),
      },
      catIconBox,
      h('span.t', h('b', 'Category'), catName),
      icons.down(),
    );
    const picker = h('.catpick', { id: 'category-picker', hidden: true });

    const search = h('input.search', {
      type: 'text',
      placeholder: 'Search or add',
      autocomplete: 'off',
      spellcheck: 'false',
      enterkeyhint: 'done',
      'aria-label': 'Search categories',
      oninput: () => draw(),
      onkeydown: (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        if (!editor) $('.catadd', list)?.click();
      },
    });
    // A mouse shows a row's pencil by pointing at it; a finger cannot, so a touch screen has this switch.
    const editSwitch = h(
      'button.quiet.catedit',
      { type: 'button', 'aria-pressed': 'false', onclick: () => showPencils(!picker.classList.contains('editing')) },
      'Edit',
    );
    const list = h('.ways.catlist', {
      role: 'radiogroup',
      'aria-label': 'Category',
      'aria-describedby': p.private && 'category-only',
    });
    let open = false;
    let busy = false;
    let settle = 0;
    let arrowed = false;
    let editor = null; // the open form, and the row it is in
    list.addEventListener('keydown', (e) => {
      arrowed = e.target.name === 'cat' && e.key.startsWith('Arrow');
    });
    // The pencils add one stop to the Tab order and not one for each row: the pencil of the row in use.
    list.addEventListener('focusin', (e) => {
      const row = e.target.closest('.catrow');
      $$('.catpen', list).forEach((pen) => (pen.tabIndex = row?.contains(pen) ? 0 : -1));
    });
    picker.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || !editor) return;
      e.preventDefault();
      e.stopPropagation();
      editor.back();
    });

    function showPencils(on) {
      picker.classList.toggle('editing', on);
      editSwitch.setAttribute('aria-pressed', String(on));
      editSwitch.textContent = on ? 'Done' : 'Edit';
      if (!on) editor?.close();
    }

    // A pick is a click or tap, or Enter or Space; arrow keys only move through the list.
    function option(value, picture, name, chosen, wanted) {
      const input = h('input', { type: 'radio', name: 'cat', checked: chosen, disabled: busy });
      input.addEventListener('keydown', (e) => {
        if (e.key !== 'Enter' && e.key !== ' ') return;
        e.preventDefault();
        choose(value);
      });
      // Every activation, a tap on the label included, ends as one click on the input. An arrow key
      // makes that click too, so it is the only one left out.
      input.addEventListener('click', () => {
        if (arrowed) arrowed = false;
        else choose(value);
      });
      return h(
        'label.way.plain',
        input,
        h('span.caticon', picture),
        h('span.t', h('b', marked(name, wanted))),
        h('span.tickbox', icons.tick()),
      );
    }

    function categoryRow(c, wanted) {
      const line = h('.catline');
      const row = h('.catrow', line);
      const fill = (now, found) =>
        line.replaceChildren(
          option(now.id, kit.catIcon(now.icon), now.name, state.categoryId === now.id, found),
          h(
            'button.catpen',
            { type: 'button', tabindex: '-1', 'aria-label': `Edit ${now.name}`, onclick: () => edit(row, line, now, fill) },
            PENCIL(),
          ),
        );
      fill(c, wanted);
      return row;
    }

    function addRow(typed) {
      const line = h('.catline');
      const row = h('.catrow', line);
      line.append(
        h(
          'button.catadd',
          { type: 'button', onclick: () => edit(row, line, null) },
          h('span.caticon', icons.plus()),
          h('b', `Add “${typed}”`),
        ),
      );
      return row;
    }

    // Opens the form in the place of a row's line; the row folds back when it is done.
    function edit(row, line, category, fill) {
      if (busy) return;
      editor?.close();
      const holder = h('.catform', { hidden: true });
      const close = () => {
        editor = null;
        fold(line, true);
        fold(holder, false).then((done) => done && holder.remove());
      };
      const form = budget.categoryForm({
        category,
        typed: search.value.trim(),
        income,
        refused,
        cancelled: () => {
          close();
          (category ? $('.catpen', line) : search).focus({ preventScroll: true });
        },
        saved: async (now) => {
          const known = new Set(categoriesOf().map((c) => c.id));
          await readCategories();
          if (!category) {
            const added = categoriesOf().find((c) => !known.has(c.id) && c.name === now.name);
            if (!added) return draw();
            showPicker(false);
            catBtn.focus();
            return choose(added.id);
          }
          if (state.categoryId === category.id) state.category = now.name;
          paintButton();
          fill({ ...category, ...now });
          close();
          $('.catpen', line).focus({ preventScroll: true });
        },
        removed: async () => {
          await readCategories();
          if (state.categoryId === category.id) Object.assign(state, { category: '', categoryId: 0 });
          paintButton();
          editor = null;
          catBtn.focus({ preventScroll: true });
          await fold(row, false);
          if (!editor) draw();
        },
      });
      editor = { close, back: form.back };
      holder.append(form.form);
      row.append(holder);
      fold(line, false);
      fold(holder, true);
      follow(holder);
      form.focus();
    }

    // Keeps a form in view while it grows and the list makes room for it.
    function follow(holder) {
      const end = performance.now() + 420;
      const step = () => {
        if (!holder.isConnected || holder.inert) return;
        holder.scrollIntoView({ block: 'nearest' });
        if (performance.now() < end) requestAnimationFrame(step);
      };
      step();
    }

    // The page under the sheet takes no news until the sheet closes, so the list takes its own.
    async function readCategories() {
      const { categories } = await kit.api('GET', '/api/period?ago=0');
      view.page.categories = categories;
      budget.reread();
    }

    function draw() {
      editor = null;
      const typed = search.value.trim();
      const wanted = typed.toLowerCase();
      const mine = categoriesOf().filter((c) => !!c.income === income);
      const rows = mine.filter((c) => c.name.toLowerCase().includes(wanted)).map((c) => categoryRow(c, wanted));
      if ('uncategorised'.includes(wanted)) {
        rows.push(h('.catrow', option(0, icons.uncat(), 'Uncategorised', !state.categoryId, wanted)));
      }
      const same = categoriesOf().find((c) => c.name.toLowerCase() === wanted);
      if (same && !!same.income !== income) {
        rows.push(h('p.catempty', `“${same.name}” is ${income ? 'a spending' : 'an income'} category.`));
      } else if (wanted && !same && wanted !== 'uncategorised') rows.push(addRow(typed));
      list.replaceChildren(...rows);
    }

    picker.append(
      h(
        '.catbody',
        p.private && h('p.onlyone', { id: 'category-only' }, 'This changes only this transaction.'),
        h('.cattop', h('.searchbox', search, SEARCH()), editSwitch),
        list,
      ),
    );

    function paintButton() {
      const chosen = categoryOf(state.categoryId);
      catIconBox.replaceChildren(state.categoryId && chosen ? kit.catIcon(chosen.icon) : icons.uncat());
      catIconBox.classList.toggle('unset', !state.categoryId);
      catName.textContent = state.categoryId ? state.category || chosen?.name || '' : 'Uncategorised';
    }

    async function choose(categoryId) {
      if (busy) return;
      const inList = list.contains(document.activeElement);
      busy = true;
      list.setAttribute('aria-busy', 'true');
      $$('input', list).forEach((i) => (i.disabled = true));
      try {
        // The answer is the purchase as it now stands.
        const updated = await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/category`, { categoryId });
        state.category = updated.category || '';
        state.categoryId = updated.categoryId || 0;
        budget.reread();
        // The tick shows for a moment before the list folds away.
        clearTimeout(settle);
        settle = setTimeout(() => showPicker(false), 380);
      } catch (failure) {
        refused(failure);
      } finally {
        busy = false;
        list.removeAttribute('aria-busy');
        paintButton();
        if (open) draw();
        if (inList) catBtn.focus();
      }
    }

    function showPicker(show) {
      clearTimeout(settle);
      if (show === open) return;
      open = show;
      catBtn.setAttribute('aria-expanded', String(open));
      if (open) {
        search.value = '';
        showPencils(false);
        draw();
      }
      fold(picker, open);
      if (open) reveal();
    }

    // Shows the chosen option in the list alone: scrollIntoView would also move the outer sheet body.
    function reveal() {
      const on = $('label:has(:checked)', list);
      list.scrollTop = 0;
      if (!on) return;
      const box = list.getBoundingClientRect();
      const row = on.getBoundingClientRect();
      if (row.bottom > box.bottom) list.scrollTop = row.top - box.top - box.height / 2 + row.height / 2;
    }

    paintButton();

    // ---- whether it counts in the totals

    const CHART = kit.drawing(
      '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 16V9m6 7V4m6 12v-5"></path></svg>',
    );
    const locked = p.locked === 'top-up' || p.locked === 'currency';
    const lockedLine = {
      'top-up': 'This sets the budget. Set the budget by hand to exclude it.',
      currency: 'In another currency, so it can’t be added to the totals.',
    }[p.locked];
    const excludeBox = h('input.switch', {
      type: 'checkbox',
      role: 'switch',
      id: 'exclude-switch',
      checked: p.locked ? p.locked === 'currency' : !!p.excluded,
      disabled: locked,
    });
    const excludeRow = h(
      '.excluderow',
      h('span.caticon', CHART()),
      h(
        'label.t',
        { for: 'exclude-switch' },
        h('b', 'Exclude from analytics'),
        h('span.hint', lockedLine || 'Not counted in any total, the budget or Claude’s figures'),
      ),
      excludeBox,
    );
    excludeBox.addEventListener('change', async () => {
      const wanted = excludeBox.checked;
      excludeBox.disabled = true;
      try {
        await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/excluded`, { excluded: wanted });
        p.excluded = wanted;
        $('.paid', sheet)?.classList.toggle('off', wanted);
        $('.paid', sheet)?.classList.toggle('back', back && !wanted);
        $('.kindline', sheet)?.replaceChildren(aboutPayment(p));
        budget.reread();
      } catch (failure) {
        excludeBox.checked = !wanted;
        refused(failure);
      } finally {
        excludeBox.disabled = false;
      }
    });

    // ---- a note of its own, and a picture of the receipt

    let savedNote = p.note || '';
    const note = h('textarea.notefield', {
      rows: 1,
      maxlength: 200,
      placeholder: 'Add a note',
      'aria-label': 'Note',
      enterkeyhint: 'done',
    });
    note.value = savedNote;
    // The field grows with what is written in it.
    const fit = () => {
      note.style.height = 'auto';
      note.style.height = `${note.scrollHeight}px`;
    };
    note.addEventListener('input', fit);
    note.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        note.blur();
      } else if (e.key === 'Escape') {
        e.stopPropagation();
        note.value = savedNote;
        fit();
        note.blur();
      }
    });
    async function saveNote() {
      const text = note.value.trim();
      if (text === savedNote) return;
      const before = savedNote;
      savedNote = text; // so a blur and a close together send it once
      try {
        await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/note`, { note: text });
        budget.reread();
      } catch (failure) {
        savedNote = before;
        refused(failure);
      }
    }
    note.addEventListener('blur', saveNote);
    pending = () => {
      saveName();
      saveNote();
    };
    const noteRow = h('label.noterow', h('span.caticon', PENCIL()), note);
    requestAnimationFrame(fit);

    let receipt = p.receipt || '';
    let receiptKind = p.receiptKind || '';
    const file = h('input', { type: 'file', accept: 'image/*,application/pdf', hidden: true });
    const receiptBox = h('.receiptbox');
    function paintReceipt() {
      receiptBox.replaceChildren(
        receipt
          ? h(
              '.receiptrow',
              receiptKind === 'pdf'
                ? h(
                    'a.receiptview',
                    { href: receipt, 'aria-label': 'Open the PDF receipt' },
                    h('span.pdftile', 'PDF'),
                    h('span.t', h('b', 'Receipt'), h('small', 'PDF · tap to open it')),
                  )
                : h(
                    'button.receiptview',
                    { type: 'button', 'aria-label': 'Show the receipt', onclick: () => showReceipt() },
                    h('img', { src: receipt, alt: '' }),
                    h('span.t', h('b', 'Receipt'), h('small', 'Tap to see it')),
                  ),
              h('button.receiptoff', { type: 'button', 'aria-label': 'Remove the receipt', onclick: () => dropReceipt() }, icons.cross()),
            )
          : h(
              'button.catbtn',
              { type: 'button', onclick: () => file.click() },
              h('span.caticon', icons.camera()),
              h('span.t', h('b', 'Add a receipt'), h('small', 'Take a photo, or choose a photo or PDF')),
            ),
        file,
      );
    }
    // One receipt change at a time: a second pick or a removal waits for the first.
    let receiptBusy = false;
    file.addEventListener('change', async () => {
      const picked = file.files[0];
      file.value = '';
      if (!picked || receiptBusy) return;
      receiptBusy = true;
      receiptBox.inert = true;
      try {
        // A PDF goes as it is. The server refuses what a phone photo is straight from the camera, so a photo is shrunk first.
        // Some devices give a PDF an empty or generic type, so its name decides then.
        const isPDF = picked.type === 'application/pdf' || (/^(|application\/octet-stream)$/.test(picked.type) && /\.pdf$/i.test(picked.name));
        const body = isPDF ? new Blob([picked], { type: 'application/pdf' }) : await kit.shrink(picked, 'long');
        const answer = await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/receipt`, body);
        receipt = answer.receipt;
        receiptKind = isPDF ? 'pdf' : 'photo';
        paintReceipt();
        budget.reread();
      } catch (failure) {
        refused(failure);
      } finally {
        receiptBusy = false;
        receiptBox.inert = false;
      }
    });
    async function dropReceipt() {
      if (receiptBusy) return;
      receiptBusy = true;
      receiptBox.inert = true;
      try {
        await kit.api('DELETE', `/api/purchases/${encodeURIComponent(p.id)}/receipt`);
        receipt = '';
        receiptKind = '';
        paintReceipt();
        budget.reread();
      } catch (failure) {
        refused(failure, 'Not removed.');
      } finally {
        receiptBusy = false;
        receiptBox.inert = false;
      }
    }
    // The picture over the whole sheet; a tap or Escape puts it away.
    function showReceipt() {
      const panel = $('.panel', sheet);
      const shut = () => {
        panel.inert = false;
        view.remove();
        $('.receiptview', receiptBox)?.focus();
      };
      const view = h(
        'button.receiptfull',
        {
          type: 'button',
          'aria-label': 'Close the receipt',
          onclick: shut,
          onkeydown: (e) => {
            if (e.key !== 'Escape') return;
            e.stopPropagation();
            shut();
          },
        },
        h('img', { src: receipt, alt: 'Receipt' }),
      );
      sheet.append(view);
      panel.inert = true;
      view.focus();
    }
    paintReceipt();

    raise(
      [
        h('.titlebox', title, bankName),
        h(`.paid${back && !p.excluded ? '.back' : ''}${p.excluded ? '.off' : ''}`, back && p.amount !== 0 && '+', big),
        small && h('p.orig', small),
        h('p.orig.kindline', aboutPayment(p)),
        h(
          '.who',
          income ? h('span.inmark', icons.in()) : face(person),
          h(
            'span',
            h('b', income ? `Into ${p.account || 'your account'}` : person.name),
            h('small', [date, p.time].filter(Boolean).join(', ')),
          ),
          h('span.how', paidWith(p)),
        ),
        h('.edits', h('.catbox', catBtn, picker), !p.private && excludeRow, noteRow, receiptBox),
        idBlock,
      ],
      { row },
    );
    shown = p;
  }

  const goneCodes = ['not-found', 'out-of-reach'];
  // A change to a purchase that has left this person's sight reads the pages again, which closes it.
  function refused(failure, lead = 'Not saved.') {
    const gone = goneCodes.includes(failure.code);
    if (gone) budget.reread();
    kit.toast(`${lead} ${gone ? 'It was removed, or isn’t shared with you any more.' : kit.words(failure)}`);
  }

  // A purchase that is no longer this person's to see leaves the screen. Any other failure closes nothing.
  async function closeIfGone() {
    const p = shown;
    if (!p) return;
    try {
      await kit.api('GET', `/api/purchases/${encodeURIComponent(p.id)}`);
    } catch (failure) {
      if (shown !== p || !goneCodes.includes(failure.code)) return;
      pending = null;
      shut();
    }
  }
  const reread = budget.reread;
  budget.reread = (...args) => {
    closeIfGone();
    return reread(...args);
  };

  // ---- a question, before something that cannot be taken back

  // act returns a promise; the sheet stays open, and says why, when that fails.
  function ask({ heading, body, yes, no, act }) {
    const go = h('button.btn.wide.danger', h('span', yes));
    go.addEventListener('click', async () => {
      go.disabled = true;
      try {
        await act();
        shut();
      } catch (failure) {
        go.disabled = false;
        kit.toast(kit.words(failure));
      }
    });
    raise(
      [
        h('h2', { id: 'sheet-title' }, heading),
        h('p.ask', body),
        go,
        h('button.btn.wide.keep', { onclick: () => shut() }, h('span', no)),
      ],
      { role: 'alertdialog' },
    );
  }

  // ---- dragging it down

  function drag(dy) {
    const y = dy > 0 ? dy : -18 * (1 - Math.exp(dy / 60));
    $('.panel', sheet).style.transform = `translateY(${y}px)`;
    return y;
  }
  function drop(dy, speed, off) {
    const panel = $('.panel', sheet);
    if (!panel) return;
    const y = Math.max(0, dy);
    if (!off && (y > 110 || (speed > 550 && y > 12))) return shut(y);
    spring(drag(dy), 0, 0, (v) => {
      if (panel.isConnected) panel.style.transform = v ? `translateY(${v}px)` : '';
    });
  }

  Object.assign(budget, { sheet, details, ask, shut, drag, drop });
}
