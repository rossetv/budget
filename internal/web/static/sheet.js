'use strict';
// The sheet that comes up from below: one purchase, opened from its row, or a question.
{
  const { $, $$, h, icons, move, spring, EASE, day, capital, face, cardMark } = kit;
  const { view, app, home, pill, wide, buyer, paidAs } = budget;

  const sheet = app.appendChild(h('div', { id: 'sheet', hidden: true }));
  app.append($('#toast'));
  let from = null; // the row the sheet grew out of
  let motions = [];
  let watchers = [];
  let closing = false;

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
    const spots = row && ['.av', 'b', 'em'].map((s) => $(s, row).getBoundingClientRect());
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
      back?.focus({ preventScroll: true });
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

  // With several accounts that count, the line names the one it was paid from or back to.
  function aboutPayment(p) {
    const several = view.page.accounts.length > 1 && p.account;
    const paid = p.original && `paid ${p.original.amount ? 'as ' : ''}${paidAs(p.original)}`;
    const back = p.amount < 0 && (several ? `money back to ${p.account}` : 'money back');
    const isSent = p.way.kind === 'transfer' && !back && p.account;
    const from = isSent ? `sent from ${p.account}` : !back && several && `from ${p.account}`;
    return capital([back, from, paid, p.pending && 'pending'].filter(Boolean).join(', '));
  }

  const categoriesOf = () => view.page.categories || [];
  const categoryOf = (id) => categoriesOf().find((c) => c.id === id);

  function details(p, row) {
    if (!sheet.hidden) return;
    const person = buyer(p.by);
    const year = p.date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const date = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...year });
    const back = p.amount < 0;
    // The account's own amount, in the currency of the period the purchase belongs to.
    const taken = p.paid != null && budget.rateFor(p)?.from;
    // What the sheet shows of the merchant name and the category, changed as the server takes each change.
    const state = {
      name: p.name,
      merchant: p.merchant || p.name,
      category: p.category || '',
      categoryId: p.categoryId || 0,
      ownCategory: !!p.ownCategory,
      merchantCategoryId: p.merchantCategoryId || 0,
    };
    const title = h('h2', { id: 'sheet-title' }, state.name);

    // The bank's own name stays here whenever the purchase shows a custom one.
    const idBlock = h('p.id');
    function paintId() {
      const lines = [
        state.name !== state.merchant && `Merchant: ${state.merchant}`,
        p.bankText,
        p.iban.replace(/(.{4})(?=.)/g, '$1 '),
        p.reference,
      ].filter(Boolean);
      idBlock.replaceChildren(...lines.flatMap((line, i) => (i > 0 ? [h('br'), line] : [line])));
      idBlock.hidden = lines.length === 0;
    }
    paintId();

    // ---- the merchant's own name

    let nameBox = null;
    if (state.merchant) {
      const nameInput = h('input', {
        type: 'text',
        name: 'name',
        maxlength: 30,
        autocomplete: 'off',
        placeholder: state.merchant,
        'aria-label': 'Merchant name',
        'aria-describedby': 'merchant-name-hint',
      });
      const nameNote = h(
        'span.hint',
        { id: 'merchant-name-hint' },
        `Shown instead of ${state.merchant} for every purchase from this merchant. Leave empty to use the bank’s name.`,
      );
      const nameSave = h('button.btn.small', { type: 'submit' }, h('span', 'Save'));
      const nameCancel = h('button.btn.small.cancel', { type: 'button', onclick: () => cancelRename() }, h('span', 'Cancel'));
      const nameForm = h(
        'form.rename',
        { id: 'merchant-rename', novalidate: true, hidden: true },
        nameInput,
        nameSave,
        nameCancel,
        nameNote,
      );
      function showRename(open) {
        nameForm.hidden = !open;
        nameToggle.setAttribute('aria-expanded', String(open));
        if (open) {
          nameInput.value = state.name !== state.merchant ? state.name : '';
          nameInput.focus();
        }
      }
      function cancelRename() {
        nameInput.value = '';
        showRename(false);
        nameToggle.focus();
      }
      const nameToggle = h(
        'button.editlink',
        {
          type: 'button',
          'aria-expanded': 'false',
          'aria-controls': 'merchant-rename',
          onclick: () => showRename(nameForm.hidden),
        },
        state.name !== state.merchant ? 'Change merchant name' : 'Rename merchant',
      );
      nameForm.addEventListener('submit', async (e) => {
        e.preventDefault();
        const typed = nameInput.value.trim();
        if (typed.length > 30) return kit.shake(nameInput);
        const send = typed === state.merchant ? '' : typed;
        const next = send || state.merchant;
        if (next === state.name) {
          showRename(false);
          return;
        }
        nameSave.disabled = true;
        try {
          await kit.api('PATCH', '/api/merchants', { merchant: state.merchant, name: send });
          state.name = next;
          title.textContent = state.name;
          nameToggle.firstChild.textContent = state.name !== state.merchant ? 'Change merchant name' : 'Rename merchant';
          nameInput.value = send && send !== state.merchant ? send : '';
          paintId();
          showRename(false);
          budget.reread();
        } catch (failure) {
          kit.toast(`Not saved. ${kit.words(failure)}`);
        } finally {
          nameSave.disabled = false;
        }
      });
      // Escape anywhere in the form cancels it, and does not reach the sheet's own Escape.
      nameForm.addEventListener('keydown', (e) => {
        if (e.key !== 'Escape') return;
        e.stopPropagation();
        cancelRename();
      });
      nameBox = h('.namebox', nameToggle, nameForm);
    }

    // ---- the category: this purchase's own, and the merchant's default

    const catIconBox = h('span.caticon');
    const catName = h('small');
    const catBtn = h(
      'button.catbtn',
      {
        type: 'button',
        'aria-expanded': 'false',
        'aria-controls': 'category-picker',
        onclick: () => togglePicker(),
      },
      catIconBox,
      h('span.t', h('b', 'Category'), catName),
      icons.down(),
    );
    const picker = h('.catpick', { id: 'category-picker', hidden: true });
    const resetLine = h('.resetline', { hidden: true });
    const reset = h('button.quiet.small', { type: 'button', onclick: () => choose(null, false) });
    resetLine.append(reset);
    const toggleBox = h('input', { type: 'checkbox' });
    const toggleText = h('span.t');
    const toggle = h('label.toggle', toggleBox, toggleText);
    toggleBox.addEventListener('change', () => {
      if (toggleBox.checked) choose(state.categoryId, true);
      else choose(null, true);
    });
    const options = categoriesOf().map((c) => ({ id: c.id, name: c.name, icon: c.icon }));
    const optionButtons = options.map((option) =>
      h(
        'button.cato',
        { type: 'button', 'aria-pressed': 'false', onclick: () => choose(option.id, false) },
        h('span.caticon', kit.catIcon(option.icon)),
        h('span', option.name),
      ),
    );
    const noneButton = h(
      'button.catnone',
      { type: 'button', 'aria-pressed': 'false', onclick: () => choose(0, false) },
      h('span.caticon', icons.uncat()),
      h('span', 'Uncategorised'),
    );
    const grid = h('.catgrid', { role: 'group', 'aria-label': 'Category' }, optionButtons);
    picker.append(grid, noneButton, resetLine, toggle);

    function paint() {
      const chosen = categoryOf(state.categoryId);
      catIconBox.replaceChildren(state.categoryId && chosen ? kit.catIcon(chosen.icon) : icons.uncat());
      catIconBox.classList.toggle('unset', !state.categoryId);
      catName.textContent = state.categoryId ? state.category || chosen?.name || '' : 'Uncategorised';
      optionButtons.forEach((b, i) => {
        const on = options[i].id === state.categoryId;
        b.setAttribute('aria-pressed', String(on));
        b.classList.toggle('on', on);
      });
      const none = state.categoryId === 0;
      noneButton.setAttribute('aria-pressed', String(none));
      noneButton.classList.toggle('on', none);
      resetLine.hidden = !state.ownCategory;
      if (state.ownCategory) {
        const fallback = categoryOf(state.merchantCategoryId);
        reset.textContent = fallback ? `Use the default for this merchant (${fallback.name})` : 'Use the bank’s category';
      }
      toggle.hidden = !state.merchant || !state.categoryId;
      if (!toggle.hidden) {
        toggleBox.checked = state.merchantCategoryId !== 0 && state.merchantCategoryId === state.categoryId;
        const current = categoryOf(state.categoryId);
        toggleText.replaceChildren(
          h('b', `Use for every purchase from ${state.merchant}`),
          h('small', `Makes “${current ? current.name : state.category}” this merchant’s default.`),
        );
      }
    }

    let busy = false;
    async function choose(categoryId, merchant) {
      if (busy) return;
      busy = true;
      try {
        // The answer is the purchase as it now stands, the bank's own category worked out.
        const updated = await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/category`, {
          merchant,
          categoryId,
        });
        state.category = updated.category || '';
        state.categoryId = updated.categoryId || 0;
        state.ownCategory = !!updated.ownCategory;
        state.merchantCategoryId = updated.merchantCategoryId || 0;
        paint();
        budget.reread();
      } catch (failure) {
        kit.toast(`Not saved. ${kit.words(failure)}`);
      } finally {
        busy = false;
        paint();
      }
    }

    function togglePicker() {
      picker.hidden = !picker.hidden;
      catBtn.setAttribute('aria-expanded', String(!picker.hidden));
      if (!picker.hidden) {
        const on = [...optionButtons, noneButton].find((b) => b.classList.contains('on'));
        // Reveal the chosen option in the grid alone: scrollIntoView would also move the outer
        // sheet body and slide the amount under the fixed title.
        if (on && grid.contains(on)) {
          const box = grid.getBoundingClientRect();
          const row = on.getBoundingClientRect();
          if (row.top < box.top) grid.scrollTop -= box.top - row.top;
          else if (row.bottom > box.bottom) grid.scrollTop += row.bottom - box.bottom;
        }
      }
    }

    paint();

    raise(
      [
        title,
        h(`.paid${back ? '.back' : ''}`, (back ? '+' : '') + budget.cashFor(p, Math.abs(p.amount))),
        h('p.orig', aboutPayment(p)),
        taken && h(
            'p.orig.taken',
            back ? 'Back to the account: ' : 'Taken from the account: ',
            h('b', (back ? '+' : '') + kit.cash(Math.abs(p.paid), taken)),
          ),
        h(
          '.who',
          face(person),
          h('span', h('b', person.name), h('small', [date, p.time].filter(Boolean).join(', '))),
          h('span.how', paidWith(p)),
        ),
        h('.edits', nameBox, h('.catbox', catBtn, picker)),
        idBlock,
      ],
      { row },
    );
  }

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
