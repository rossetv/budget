'use strict';
// The sheet that comes up from below: one purchase, opened from its row, or a question.
{
  const { $, $$, h, icons, move, spring, EASE, calm, day, capital, face, cardMark, vars } = kit;
  const { view, app, home, pill, wide, buyer, paidAs } = budget;

  const sheet = app.appendChild(h('div', { id: 'sheet', hidden: true }));
  app.append($('#toast'));
  let from = null; // the row the sheet grew out of
  let motions = [];
  let watchers = [];
  let closing = false;
  // The purchase sheet on screen, so a save that finishes after a close can bring it up to date.
  let open = null;
  // The newest successful save for each target: a merchant's name or default category, or a purchase's
  // category. A save only supersedes older saves for the same target, and only once it has succeeded.
  const saved = new Map();
  let saveToken = 0;
  const isStale = (key, token) => (saved.get(key) || 0) > token;
  // The server tells one merchant from the others by this key: names that differ only in case or spacing are one.
  // Lowercase one code point at a time and split on Go's whitespace set, so contextual sigma, dotted I and
  // U+0085/U+FEFF follow the server rather than a browser's own lowercasing and spacing.
  const isGoSpace = (cp) =>
    (cp >= 0x09 && cp <= 0x0d) ||
    cp === 0x20 ||
    cp === 0x85 ||
    cp === 0xa0 ||
    cp === 0x1680 ||
    (cp >= 0x2000 && cp <= 0x200a) ||
    cp === 0x2028 ||
    cp === 0x2029 ||
    cp === 0x202f ||
    cp === 0x205f ||
    cp === 0x3000;
  const lowerOne = (ch) => (ch === '\u0130' ? 'i' : ch.toLowerCase());
  const merchantKey = (name) => {
    let out = '';
    let gap = false;
    let started = false;
    for (const ch of String(name || '')) {
      if (isGoSpace(ch.codePointAt(0))) {
        if (started) gap = true;
        continue;
      }
      if (gap) {
        out += ' ';
        gap = false;
      }
      started = true;
      out += lowerOne(ch);
    }
    return out;
  };
  // Exposed so the browser checks can compare the key with the server's own rules.
  budget.merchantKey = merchantKey;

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
      const targets = [
        ['.facts .av', $('.av', row), false],
        ['#sheet-title', $('.buy-name', row) || $('b', row), true],
        ['.hero-amt', $('.buy-amt .amt', row) || $('em', row) || $('.amt', row), true],
      ];
      for (const [selector, source, byFont] of targets) {
        const el = $(selector, panel);
        if (!el || !source) continue;
        const to = el.getBoundingClientRect();
        if (!to.width || !to.height) continue;
        const at = source.getBoundingClientRect();
        const size = (e) => parseFloat(getComputedStyle(e).fontSize) || 16;
        const scale = byFont ? size(source) / size(el) : 1;
        const x = at.left - to.left;
        const y = at.top + at.height / 2 - to.top - to.height / 2;
        // No fill after the flight: the destination is the element's own place, and a held
        // transform would widen the sheet's scrollable content at wider sizes.
        motions.push(
          move(
            el,
            [
              { transformOrigin: '0 50%', transform: `translate(${x}px,${y}px) scale(${scale})` },
              { transformOrigin: '0 50%', transform: 'none' },
            ],
            { ...base, fill: 'backwards' },
          ),
        );
      }
    }
    const follows = row
      ? [grip, close, $('.pay-hero', panel), $('.block', panel), $('.facts', panel), $('.bank-block', panel)]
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
    return { panel, syncBody };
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
      open = null;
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

  // With several accounts that count, the line names the one it was paid from. Money back and pending
  // are shown as chips beside the amount, so they are left out here rather than cut from the line later.
  function aboutPayment(p) {
    const several = view.page.accounts.length > 1 && p.account;
    const paid = p.original && `paid ${p.original.amount ? 'as ' : ''}${paidAs(p.original)}`;
    const back = p.amount < 0;
    const isSent = p.way.kind === 'transfer' && !back && p.account;
    const from = isSent ? `sent from ${p.account}` : !back && several && `from ${p.account}`;
    return capital([from, paid].filter(Boolean).join(', '));
  }

  function details(p, row) {
    if (!sheet.hidden) return;
    const person = buyer(p.by);
    const year = kit.yearOf(p.date, view.page.today);
    const date = day(p.date, { weekday: 'long', day: 'numeric', month: 'long', ...year });
    const when = [date, p.time].filter(Boolean).join(' · ');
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
    const canRename = !!p.merchant;
    const merchant = merchantKey(state.merchant);
    const several = view.page.accounts.length > 1;
    const categories = () => view.page.categories || [];
    const categoryOf = (id) => categories().find((c) => c.id === id);
    const SOURCE_LABELS = {
      own: 'Your choice',
      ownNone: 'Your choice',
      merchant: 'Merchant default',
      bank: 'From the bank',
      none: 'Not set',
    };
    function sourceOf(st) {
      if (st.merchantCategoryId && st.categoryId === st.merchantCategoryId) return 'merchant';
      if (st.ownCategory) return st.categoryId ? 'own' : 'ownNone';
      if (st.categoryId) return 'bank';
      return 'none';
    }

    let panel = null;
    let syncBody = null;

    // ---- the title, which opens the rename field in place

    const titleText = h('h2', { id: 'sheet-title' }, state.name);
    const titleRow = h('.title-row');
    const bankline = h('.bankline', h('span', 'Bank name'), h('b', state.merchant));
    let titleButton = null;
    if (canRename) {
      titleButton = h(
        'button.title-edit',
        {
          type: 'button',
          title: 'Rename',
          'aria-label': `Rename merchant (currently ${state.name})`,
          'aria-expanded': 'false',
          'aria-controls': 'merchant-rename',
          onclick: () => openRename(),
        },
        titleText,
        h('span.title-pen', { 'aria-hidden': 'true' }, icons.pencil()),
      );
      titleRow.append(titleButton);
    } else {
      titleRow.append(titleText);
    }
    titleRow.append(bankline);

    let nameInput = null;
    let renameForm = null;
    let rfCount = null;
    let rfBadge = null;
    let rfName = null;
    let rfPname = null;
    let rfError = null;
    let rfCancel = null;
    let rfSave = null;
    let renameOpen = false;
    let savingRename = false;
    let renameMotions = [];
    let renameMotionToken = 0;

    if (canRename) {
      rfCount = h('span.rf-count', { id: 'rf-count', 'aria-hidden': 'true' }, '0/30');
      nameInput = h('input.rf-input', {
        id: 'rename-input',
        type: 'text',
        name: 'name',
        maxlength: '30',
        autocomplete: 'off',
        autocapitalize: 'off',
        spellcheck: 'false',
        placeholder: state.merchant,
        'aria-label': `Name for every ${state.merchant} purchase`,
        'aria-describedby': 'rf-preview rf-hint rename-error',
      });
      rfBadge = h('span.rf-badge', { id: 'rf-badge' }, 'Bank name');
      rfName = h('span', { id: 'rf-name', 'aria-live': 'polite' }, state.merchant);
      rfPname = h('.rf-pname.bank', { id: 'rf-pname' }, h('span.rf-arrow', { 'aria-hidden': 'true' }, '→'), rfName);
      const preview = h(
        '.rf-preview',
        { id: 'rf-preview' },
        h(
          '.rf-ptop',
          h('span.rf-pscope', { title: `Every ${state.merchant} purchase` }, 'Every ', h('b', state.merchant), ' purchase'),
          rfBadge,
        ),
        rfPname,
      );
      rfError = h('p.wrong', { id: 'rename-error', role: 'alert', hidden: true });
      rfCancel = h('button.btn.quiet.cancel', { type: 'button', onclick: () => cancelRename() }, h('span', 'Cancel'));
      rfSave = h('button.btn.main', { type: 'submit' }, h('span', 'Save'));
      renameForm = h(
        'form.rename',
        { id: 'merchant-rename', novalidate: true, hidden: true },
        h('.rf-head', h('label.rf-lab', { for: 'rename-input' }, 'Name'), rfCount),
        h('.rf-row', nameInput),
        preview,
        h('p.hint.rf-hint', { id: 'rf-hint' }, 'Empty uses the bank’s name.'),
        rfError,
        h('.rf-actions', rfCancel, rfSave),
      );
      nameInput.addEventListener('input', () => {
        paintPreview();
        if (!rfError.hidden) {
          showRenameError('');
          syncBody?.();
        }
      });
      renameForm.addEventListener('submit', (e) => {
        e.preventDefault();
        saveRename();
      });
    }

    const headBox = h('.head', titleRow, renameForm);

    function paintTitle() {
      titleText.textContent = state.name;
      if (titleButton) titleButton.setAttribute('aria-label', `Rename merchant (currently ${state.name})`);
      bankline.hidden = state.name === state.merchant;
      bankline.querySelector('b').textContent = state.merchant;
    }
    function paintPreview() {
      const value = nameInput.value;
      const typed = value.trim();
      const isBank = !typed || typed === state.merchant;
      rfCount.textContent = `${value.length}/30`;
      rfCount.classList.toggle('maxed', value.length >= 30);
      rfName.textContent = isBank ? state.merchant : typed;
      rfPname.classList.toggle('bank', isBank);
      rfBadge.textContent = isBank ? 'Bank name' : 'Custom';
      rfBadge.classList.toggle('custom', !isBank);
    }
    function showRenameError(message) {
      if (!rfError) return;
      rfError.textContent = message;
      rfError.hidden = !message;
      nameInput.classList.toggle('bad', !!message);
      if (message) nameInput.setAttribute('aria-invalid', 'true');
      else nameInput.removeAttribute('aria-invalid');
    }
    function stopRenameMotions() {
      renameMotionToken++;
      for (const motion of renameMotions) motion.cancel();
      renameMotions = [];
      renameForm.style.overflow = '';
    }
    // Folds the head between the title row and the rename form. The form takes its new height from
    // the height the sheet had a moment ago, so the panel keeps moving instead of jumping.
    function foldRename(from, to, formFrames, rowFrames, done) {
      if (calm()) {
        done?.();
        return;
      }
      const token = renameMotionToken;
      const timing = { duration: 300, easing: EASE, fill: 'both' };
      renameMotions = [move(renameForm, formFrames, timing)];
      if (rowFrames) renameMotions.push(move(titleRow, rowFrames, timing));
      if (Math.abs(to - from) >= 0.5) {
        renameForm.style.overflow = 'hidden';
        renameMotions.push(
          move(renameForm, [{ height: `${from}px` }, { height: `${to}px` }], {
            ...timing,
            duration: 420,
          }),
        );
      }
      Promise.allSettled(renameMotions.map((motion) => motion.finished)).then(() => {
        if (token !== renameMotionToken) return;
        done?.();
        const settled = renameMotions;
        renameMotions = [];
        renameForm.style.overflow = '';
        for (const motion of settled) motion.cancel();
      });
    }
    function restoreTitle() {
      const from = headBox.getBoundingClientRect().height;
      stopRenameMotions();
      renameForm.inert = true;
      renameForm.style.pointerEvents = 'none';
      if (titleButton) titleButton.prepend(titleText);
      else titleRow.prepend(titleText);
      titleText.classList.remove('sr');
      renameOpen = false;
      titleButton?.setAttribute('aria-expanded', 'false');
      titleRow.hidden = false;
      const to = titleRow.getBoundingClientRect().height;
      foldRename(
        from,
        to,
        [
          { opacity: 1, transform: 'none' },
          { opacity: 0, transform: 'translateY(-7px)' },
        ],
        [
          { opacity: 0, transform: 'translateY(-7px)' },
          { opacity: 1, transform: 'none' },
        ],
        () => {
          renameForm.hidden = true;
          renameForm.style.pointerEvents = '';
          syncBody?.();
        },
      );
      syncBody?.();
    }
    function openRename() {
      if (!canRename || renameOpen || savingRename || savingKey) return;
      if (expanded) collapseChooser({ focus: false, reset: true });
      const from = headBox.getBoundingClientRect().height;
      stopRenameMotions();
      renameOpen = true;
      showRenameError('');
      nameInput.value = state.name !== state.merchant ? state.name : '';
      paintPreview();
      renameForm.hidden = false;
      renameForm.inert = false;
      renameForm.style.pointerEvents = '';
      renameForm.prepend(titleText);
      titleText.classList.add('sr');
      titleRow.hidden = true;
      titleButton.setAttribute('aria-expanded', 'true');
      const to = renameForm.getBoundingClientRect().height;
      foldRename(
        from,
        to,
        [
          { opacity: 0, transform: 'translateY(-7px)' },
          { opacity: 1, transform: 'none' },
        ],
        null,
        () => syncBody?.(),
      );
      syncBody?.();
      nameInput.focus({ preventScroll: true });
      try {
        nameInput.setSelectionRange(nameInput.value.length, nameInput.value.length);
      } catch {}
    }
    function cancelRename() {
      if (savingRename || !renameOpen) return;
      showRenameError('');
      nameInput.value = '';
      restoreTitle();
      titleButton.focus({ preventScroll: true });
    }
    async function saveRename() {
      if (savingRename || !renameOpen || !canRename) return;
      const typed = nameInput.value.trim();
      if (typed.length > 30) return kit.shake(nameInput);
      const send = typed === state.merchant ? '' : typed;
      const next = send || state.merchant;
      if (next === state.name) {
        cancelRename();
        return;
      }
      const key = `merchant:${merchant}`;
      const token = ++saveToken;
      savingRename = true;
      showRenameError('');
      const keepValue = nameInput.value;
      nameInput.disabled = true;
      rfCancel.disabled = true;
      rfSave.disabled = true;
      rfSave.classList.add('saving');
      rfSave.replaceChildren(h('span', 'Saving'), h('span.mini-spin', { 'aria-hidden': 'true' }));
      renameForm.setAttribute('aria-busy', 'true');
      if (!panel?.contains(document.activeElement) || !document.activeElement || document.activeElement.disabled) {
        panel?.focus({ preventScroll: true });
      }
      let failure = null;
      try {
        await kit.api('PATCH', '/api/merchants', { merchant: state.merchant, name: send });
      } catch (e) {
        failure = e;
      }
      if (!panel?.isConnected || sheet.hidden || closing) {
        savingRename = false;
        const stale = isStale(key, token);
        if (failure) {
          if (!stale) kit.toast(`Not saved. ${kit.words(failure)}`);
          return;
        }
        if (!stale) saved.set(key, token);
        kit.toast(next === state.merchant ? 'Bank name restored' : `Renamed for every ${state.merchant} purchase`, true);
        budget.reread();
        if (!stale && open && open.merchant === merchant && open.panel.isConnected && !closing && !sheet.hidden) {
          open.rename(next);
        }
        return;
      }
      savingRename = false;
      nameInput.disabled = false;
      rfCancel.disabled = false;
      rfSave.disabled = false;
      rfSave.classList.remove('saving');
      rfSave.replaceChildren(h('span', 'Save'));
      renameForm.removeAttribute('aria-busy');
      if (failure) {
        nameInput.value = keepValue;
        showRenameError(`Not saved. ${kit.words(failure)}`);
        paintPreview();
        syncBody?.();
        nameInput.focus({ preventScroll: true });
        try {
          nameInput.setSelectionRange(keepValue.length, keepValue.length);
        } catch {}
        return;
      }
      if (!isStale(key, token)) saved.set(key, token);
      state.name = next;
      nameInput.value = send && send !== state.merchant ? send : '';
      showRenameError('');
      restoreTitle();
      paintTitle();
      titleButton.focus({ preventScroll: true });
      kit.toast(next === state.merchant ? 'Bank name restored' : `Renamed for every ${state.merchant} purchase`, true);
      budget.reread();
    }

    // ---- the category card and the chooser that opens in place

    const catIc = h('span.cat-ic');
    const catNameEl = h('span.cat-name');
    const catSrcText = h('span');
    const catSrcEl = h('span.cat-src', h('i'), catSrcText);
    const chev = icons.down();
    chev.classList.add('chev');
    const catCardBtn = h(
      'button.cat-card',
      {
        type: 'button',
        'aria-expanded': 'false',
        'aria-controls': 'cat-exp',
        onclick: () => toggleChooser(),
      },
      catIc,
      h('span.cat-txt', catNameEl, catSrcEl),
      chev,
    );

    function paintCard() {
      const chosen = state.categoryId ? categoryOf(state.categoryId) : null;
      catIc.replaceChildren(state.categoryId ? kit.catIcon(chosen?.icon) : icons.uncat());
      catIc.classList.toggle('unset', !state.categoryId);
      catNameEl.textContent = state.categoryId ? state.category || chosen?.name || '' : 'Uncategorised';
      catNameEl.classList.toggle('unset', !state.categoryId);
      const src = sourceOf(state);
      catSrcEl.dataset.src = src;
      catSrcText.textContent = SOURCE_LABELS[src];
    }

    let expanded = false;
    let scope = 'own';
    let savingKey = null;
    let scopeSeg = null;
    if (canRename) {
      const ownInput = h('input', { type: 'radio', name: 'scope', value: 'own', checked: true });
      const everyInput = h('input', { type: 'radio', name: 'scope', value: 'merchant' });
      scopeSeg = h(
        '.seg.scope-seg',
        { role: 'radiogroup', 'aria-label': 'Apply this category to' },
        h('label', { title: 'Only this purchase' }, ownInput, h('span', 'This purchase')),
        h('label', { title: `Every purchase from ${state.merchant}` }, everyInput, h('span', `Every ${state.merchant}`)),
      );
      vars(scopeSeg, { '--n': 2, '--i': 0 });
      scopeSeg.addEventListener('change', (e) => {
        if (e.target.name === 'scope') setScope(e.target.value);
      });
    }

    const searchIcon = icons.search();
    const searchClear = h(
      'button.search-clear',
      { type: 'button', 'aria-label': 'Clear search', hidden: true, onclick: () => clearSearch(true) },
      icons.clear(),
    );
    const searchInput = h('input', {
      id: 'cat-search',
      type: 'text',
      placeholder: 'Search categories',
      autocomplete: 'off',
      'aria-label': 'Search categories',
    });
    searchInput.addEventListener('input', () => {
      searchClear.hidden = !searchInput.value;
      filterGrid();
    });
    const searchBox = h('.searchbox', searchIcon, searchInput, searchClear);

    const catError = h('p.wrong.cat-error', { role: 'alert', tabindex: '-1', hidden: true });

    function spinner() {
      return h('span.spinner', { 'aria-hidden': 'true' });
    }
    const uncatSpin = spinner();
    const uncatPin = h(
      'button.pin-opt',
      {
        type: 'button',
        'data-key': 'uncat',
        'aria-pressed': 'false',
        onclick: () => pickCategory(0),
      },
      h('span.pin-pic', { 'aria-hidden': 'true' }, icons.uncat()),
      h('span.plbl', 'Uncategorised'),
      uncatSpin,
      h('span.pcheck', { 'aria-hidden': 'true' }, icons.tick()),
    );
    uncatPin._spin = uncatSpin;

    const resetLabel = h('span.plbl');
    const resetTrail = h('span.ptrail');
    const resetSpin = spinner();
    const resetPin = h(
      'button.pin-opt',
      { type: 'button', 'data-key': 'reset', 'aria-pressed': 'false', onclick: () => resetCategory() },
      h('span.pin-pic', { 'aria-hidden': 'true' }, icons.undo()),
      resetLabel,
      resetTrail,
      resetSpin,
    );
    resetPin._spin = resetSpin;

    const nodefSpin = spinner();
    const nodefPin = h(
      'button.pin-opt',
      {
        type: 'button',
        'data-key': 'nodef',
        'aria-pressed': 'false',
        'aria-label': `Remove the default for every ${state.merchant} purchase`,
        onclick: () => noDefault(),
      },
      h('span.pin-pic', { 'aria-hidden': 'true' }, icons.uncat()),
      h('span.plbl', 'No default'),
      nodefSpin,
    );
    nodefPin._spin = nodefSpin;

    const pinned = h('.pinned', { hidden: true }, uncatPin, resetPin, nodefPin);
    const pinEls = [uncatPin, resetPin, nodefPin];
    const PIN_DURATION = 320;
    let pinToken = 0;
    let pinMotions = [];
    let pinClips = [];
    function clearPinMotions() {
      pinToken++;
      for (const motion of pinMotions) motion.cancel();
      pinMotions = [];
      for (const el of pinClips) {
        el.style.overflow = '';
        el.style.removeProperty('transition');
      }
      pinClips = [];
    }
    function settlePinMotions() {
      clearPinMotions();
      for (const pin of pinEls) if (pin._target !== undefined) pin.hidden = !pin._target;
      pinned.hidden = !pinEls.some((pin) => pin._target);
    }

    const tiles = categories().map((c) => {
      const mark = h('span.mark', { 'aria-hidden': 'true' }, icons.tick());
      const spin = spinner();
      const btn = h(
        'button.cat-opt',
        {
          type: 'button',
          'aria-pressed': 'false',
          'data-cat': String(c.id),
          'data-search': c.name.toLowerCase(),
          onclick: () => pickCategory(c.id),
        },
        kit.catIcon(c.icon),
        h('span.lbl', c.name),
        mark,
        spin,
      );
      btn._cat = c;
      btn._spin = spin;
      btn._busyKey = `c:${c.id}`;
      return btn;
    });
    const noHit = h(
      '.no-hit',
      { hidden: true },
      h('span', 'No categories match'),
      h('button.no-hit-clear', { type: 'button', onclick: () => clearSearch(true) }, 'Clear search'),
    );
    const grid = h('.cat-grid', { id: 'cat-grid', role: 'group', 'aria-label': 'Category' }, tiles, noHit);
    grid.addEventListener('scroll', updateGridFade);
    const gridWrap = h('.grid-wrap', grid);

    const catPanel = h('.cat-panel', scopeSeg, catError, searchBox, pinned, gridWrap);
    const expIn = h('.cat-exp-in', { inert: true }, catPanel);
    const exp = h('.cat-exp', { id: 'cat-exp' }, expIn);
    const block = h('section.block', h('.block-lab', 'Category'), catCardBtn, exp);

    function fallbackCategory() {
      return state.merchantCategoryId ? categoryOf(state.merchantCategoryId) : null;
    }
    function paintScope() {
      if (!scopeSeg) return;
      scopeSeg.querySelector('input[value="own"]').checked = scope !== 'merchant';
      scopeSeg.querySelector('input[value="merchant"]').checked = scope === 'merchant';
      vars(scopeSeg, { '--i': scope === 'merchant' ? 1 : 0 });
    }
    function paintPinned({ instant = false } = {}) {
      const ownScope = scope !== 'merchant';
      const uncatOn = state.ownCategory && state.categoryId === 0;
      uncatPin.setAttribute('aria-pressed', String(uncatOn));
      uncatPin.classList.toggle('on', uncatOn);
      const sameAsDefault = !!state.merchantCategoryId && state.categoryId === state.merchantCategoryId;
      const resetShown = ownScope && state.ownCategory && !sameAsDefault;
      if (resetShown) {
        const fb = fallbackCategory();
        resetLabel.textContent = fb ? 'Automatic' : 'Use the bank’s category';
        resetTrail.textContent = fb ? fb.name : '';
        resetTrail.hidden = !fb;
        const aria = fb ? `Follow automatic — shows ${fb.name} for this purchase` : 'Use the bank’s category';
        resetPin.setAttribute('aria-label', aria);
        resetPin.setAttribute('title', aria);
      } else {
        resetLabel.textContent = '';
        resetTrail.textContent = '';
      }
      const nodefShown = !ownScope && state.merchantCategoryId !== 0;
      const want = { uncat: ownScope, reset: resetShown, nodef: nodefShown };
      const first = pinEls.some((pin) => pin._target === undefined);
      const changes = pinEls.filter((pin) => pin._target !== want[pin.dataset.key]);
      if (changes.length === 0) return;
      if (first || instant || !expanded || calm()) {
        clearPinMotions();
        for (const pin of pinEls) {
          pin._target = want[pin.dataset.key];
          pin.hidden = !pin._target;
        }
        pinned.hidden = !pinEls.some((pin) => pin._target);
        return;
      }
      // Measure the rows before and after the change so they can move between the two
      // layouts: a wrapped row changes the pinned height, and the grid below follows it.
      settlePinMotions();
      const beforeRect = new Map(pinEls.map((pin) => [pin, pin.getBoundingClientRect()]));
      const beforeTop = new Map(pinEls.map((pin) => [pin, pin.hidden ? null : pin.getBoundingClientRect().top]));
      const beforeH = pinned.getBoundingClientRect().height;
      pinned.hidden = false;
      for (const pin of pinEls) pin.hidden = !want[pin.dataset.key];
      const afterRect = new Map(pinEls.map((pin) => [pin, pin.getBoundingClientRect()]));
      const afterTop = new Map(pinEls.map((pin) => [pin, pin.hidden ? null : pin.getBoundingClientRect().top]));
      const afterH = pinned.getBoundingClientRect().height;
      for (const pin of pinEls) pin.hidden = !pin._target;
      pinned.hidden = false;

      const token = ++pinToken;
      const single = changes.length === 1;
      const sameLine = (tops, pin) =>
        pinEls.some((other) => other !== pin && tops.get(other) !== null && Math.abs(tops.get(other) - tops.get(pin)) <= 1);
      const rowMotion = (pin, frames) => {
        pin.style.overflow = 'hidden';
        // Let the row's own fade run without the busy-state opacity transition competing with it.
        pin.style.transition = 'background 0.2s, color 0.2s, scale 0.3s var(--ease)';
        pinClips.push(pin);
        pinMotions.push(move(pin, frames, { duration: PIN_DURATION, easing: EASE, fill: 'both' }));
      };
      for (const pin of changes) {
        const show = want[pin.dataset.key];
        pin._target = show;
        if (show) {
          pin.hidden = false;
          const cs = getComputedStyle(pin);
          const from = { height: '0px', minHeight: '0px', paddingTop: '0px', paddingBottom: '0px', opacity: 0 };
          const to = {
            height: `${afterRect.get(pin).height}px`,
            minHeight: cs.minHeight,
            paddingTop: cs.paddingTop,
            paddingBottom: cs.paddingBottom,
            opacity: 1,
          };
          if (single && sameLine(afterTop, pin)) {
            Object.assign(from, { flexGrow: 0, flexBasis: '0px', marginLeft: '-6px', paddingLeft: '0px', paddingRight: '0px' });
            Object.assign(to, {
              flexGrow: Number(cs.flexGrow),
              flexBasis: cs.flexBasis,
              marginLeft: cs.marginLeft,
              paddingLeft: cs.paddingLeft,
              paddingRight: cs.paddingRight,
            });
          }
          rowMotion(pin, [from, to]);
        } else {
          const cs = getComputedStyle(pin);
          const from = {
            height: `${beforeRect.get(pin).height}px`,
            minHeight: cs.minHeight,
            paddingTop: cs.paddingTop,
            paddingBottom: cs.paddingBottom,
            opacity: 1,
          };
          const to = { height: '0px', minHeight: '0px', paddingTop: '0px', paddingBottom: '0px', opacity: 0 };
          if (single && sameLine(beforeTop, pin)) {
            Object.assign(from, {
              flexGrow: Number(cs.flexGrow),
              flexBasis: cs.flexBasis,
              marginLeft: cs.marginLeft,
              paddingLeft: cs.paddingLeft,
              paddingRight: cs.paddingRight,
            });
            Object.assign(to, { flexGrow: 0, flexBasis: '0px', marginLeft: '-6px', paddingLeft: '0px', paddingRight: '0px' });
          }
          rowMotion(pin, [from, to]);
        }
      }
      if (Math.abs(afterH - beforeH) >= 0.5) {
        pinMotions.push(
          move(pinned, [{ height: `${beforeH}px` }, { height: `${afterH}px` }], {
            duration: PIN_DURATION,
            easing: EASE,
            fill: 'both',
          }),
        );
      }
      Promise.allSettled(pinMotions.map((motion) => motion.finished)).then(() => {
        if (token !== pinToken) return;
        clearPinMotions();
        for (const pin of pinEls) pin.hidden = !pin._target;
        pinned.hidden = !pinEls.some((pin) => pin._target);
      });
    }
    function paintTiles() {
      const merchantScope = scope === 'merchant';
      for (const btn of tiles) {
        const on = merchantScope ? state.merchantCategoryId === btn._cat.id : state.categoryId === btn._cat.id;
        btn.setAttribute('aria-pressed', String(on));
        btn.classList.toggle('on', on);
      }
    }
    function paintBusy() {
      const busy = !!savingKey;
      catPanel.classList.toggle('busy', busy);
      if (busy) catPanel.setAttribute('aria-busy', 'true');
      else catPanel.removeAttribute('aria-busy');
      for (const btn of tiles) btn.disabled = busy;
      for (const pin of [uncatPin, resetPin, nodefPin]) pin.disabled = busy;
      if (scopeSeg) for (const input of scopeSeg.querySelectorAll('input')) input.disabled = busy;
      searchInput.disabled = busy;
      searchClear.disabled = busy;
      for (const el of [uncatPin, resetPin, nodefPin, ...tiles]) {
        const mine = busy && el._busyKey === savingKey;
        el.classList.toggle('busy', mine);
        el._spin?.classList.toggle('blue', el.getAttribute('aria-pressed') !== 'true');
      }
    }
    function applyCategory(updated) {
      state.category = updated.category || '';
      state.categoryId = updated.categoryId || 0;
      state.ownCategory = !!updated.ownCategory;
      state.merchantCategoryId = updated.merchantCategoryId || 0;
      paintCard();
      paintPinned();
      paintTiles();
    }
    function clearCatError() {
      catError.hidden = true;
      catError.textContent = '';
    }
    function filterGrid() {
      const term = searchInput.value.trim().toLowerCase();
      let any = false;
      for (const btn of tiles) {
        const ok = !term || (btn.getAttribute('data-search') || '').indexOf(term) !== -1;
        btn.hidden = !ok;
        if (ok) any = true;
      }
      noHit.hidden = any;
      grid.scrollTop = 0;
      updateGridFade();
    }
    function clearSearch(focusInput) {
      searchInput.value = '';
      searchClear.hidden = true;
      filterGrid();
      if (focusInput) searchInput.focus({ preventScroll: true });
    }
    function updateGridFade() {
      const more = grid.scrollTop + grid.clientHeight < grid.scrollHeight - 4;
      gridWrap.classList.toggle('more', more);
      gridWrap.classList.toggle('up', grid.scrollTop > 4);
    }
    function scrollGridToActive() {
      const sel = grid.querySelector('.cat-opt[aria-pressed="true"]:not([hidden])');
      if (!sel) {
        grid.scrollTop = 0;
        return;
      }
      const target = sel.offsetTop - (grid.clientHeight - sel.offsetHeight) / 2;
      grid.scrollTop = Math.max(0, Math.min(target, grid.scrollHeight - grid.clientHeight));
    }
    function activeOption() {
      const pin = [uncatPin, resetPin, nodefPin].find(
        (b) => !b.hidden && b._target !== false && b.getAttribute('aria-pressed') === 'true',
      );
      if (pin) return pin;
      const tile = tiles.find((b) => !b.hidden && b.getAttribute('aria-pressed') === 'true');
      return tile || searchInput;
    }
    function focusChooser() {
      scrollGridToActive();
      activeOption().focus({ preventScroll: true });
      updateGridFade();
    }
    function collapseChooser({ focus = true, reset = true } = {}) {
      if (!expanded) return;
      if (focus) catCardBtn.focus({ preventScroll: true });
      expanded = false;
      exp.classList.remove('open');
      expIn.setAttribute('inert', '');
      catCardBtn.setAttribute('aria-expanded', 'false');
      if (reset) {
        searchInput.value = '';
        searchClear.hidden = true;
        scope = 'own';
        paintScope();
        clearCatError();
        noHit.hidden = true;
        for (const btn of tiles) btn.hidden = false;
      }
      syncBody?.();
    }
    function expandChooser() {
      if (renameOpen) {
        showRenameError('');
        renameOpen = false;
        nameInput.value = '';
        restoreTitle();
      }
      expanded = true;
      scope = 'own';
      searchInput.value = '';
      searchClear.hidden = true;
      clearCatError();
      paintScope();
      paintTiles();
      paintPinned({ instant: true });
      paintBusy();
      filterGrid();
      expIn.removeAttribute('inert');
      exp.classList.add('open');
      catCardBtn.setAttribute('aria-expanded', 'true');
      syncBody?.();
      focusChooser();
      requestAnimationFrame(() => {
        if (!expanded) return;
        scrollGridToActive();
        updateGridFade();
        syncBody?.();
      });
    }
    function toggleChooser() {
      if (savingKey || savingRename) return;
      if (expanded) collapseChooser({ focus: true, reset: true });
      else expandChooser();
    }
    function setScope(value) {
      if (!expanded || savingKey || savingRename) return;
      const next = canRename && value === 'merchant' ? 'merchant' : 'own';
      if (next === scope) return;
      scope = next;
      searchInput.value = '';
      searchClear.hidden = true;
      clearCatError();
      paintScope();
      paintPinned();
      paintTiles();
      paintBusy();
      filterGrid();
      syncBody?.();
      focusChooser();
      requestAnimationFrame(() => {
        if (!expanded) return;
        scrollGridToActive();
        updateGridFade();
        syncBody?.();
      });
    }
    function pickCategory(cid) {
      if (savingKey || !expanded || savingRename) return;
      if (scope === 'merchant' && canRename) {
        if (!cid) return;
        const tile = tiles.find((b) => b._cat.id === cid);
        catAction(`c:${cid}`, { merchant: true, categoryId: cid }, () => tile, 'Default saved');
        return;
      }
      catAction(
        cid === 0 ? 'uncat' : `c:${cid}`,
        { merchant: false, categoryId: cid },
        () => (cid === 0 ? uncatPin : tiles.find((b) => b._cat.id === cid)),
        'Saved',
      );
    }
    function resetCategory() {
      if (savingKey || !expanded || savingRename || scope === 'merchant') return;
      catAction('reset', { merchant: false, categoryId: null }, () => null, (st) => {
        const fb = st.merchantCategoryId ? categoryOf(st.merchantCategoryId) : null;
        return fb ? `Follows ${fb.name}` : 'Follows the bank’s category';
      });
    }
    function noDefault() {
      if (savingKey || !expanded || savingRename || scope !== 'merchant' || !canRename) return;
      catAction('nodef', { merchant: true, categoryId: null }, () => null, 'Default removed');
    }
    function focusAfter(prefer) {
      const shown = (el) => el && el.isConnected && !el.hidden && el._target !== false && el.offsetParent !== null && !el.disabled;
      let target = prefer ? prefer() : null;
      if (!shown(target)) {
        target =
          [uncatPin, resetPin, nodefPin].find((b) => shown(b) && b.getAttribute('aria-pressed') === 'true') ||
          tiles.find((b) => shown(b) && b.getAttribute('aria-pressed') === 'true') ||
          searchInput;
      }
      if (target !== searchInput) scrollGridToActive();
      target.focus({ preventScroll: true });
      updateGridFade();
      syncBody?.();
    }
    async function catAction(key, body, prefer, message) {
      if (savingKey || !expanded) return;
      // Both scopes change what this purchase shows, so a save on either supersedes older saves on this purchase.
      const targets = body.merchant ? [`merchant-category:${merchant}`, `purchase:${p.id}`] : [`purchase:${p.id}`];
      const token = ++saveToken;
      const isLate = () => targets.some((target) => isStale(target, token));
      savingKey = key;
      clearCatError();
      setBusyKey(key);
      paintBusy();
      if (!panel?.contains(document.activeElement) || !document.activeElement || document.activeElement.disabled) {
        panel?.focus({ preventScroll: true });
      }
      let updated = null;
      let failure = null;
      try {
        updated = await kit.api('PUT', `/api/purchases/${encodeURIComponent(p.id)}/category`, body);
      } catch (e) {
        failure = e;
      }
      if (!panel?.isConnected || sheet.hidden || closing) {
        savingKey = null;
        setBusyKey(null);
        const stale = isLate();
        if (failure) {
          if (!stale) kit.toast(`Not saved. ${kit.words(failure)}`);
          return;
        }
        for (const target of targets) if (!isStale(target, token)) saved.set(target, token);
        kit.toast(typeof message === 'function' ? message(updated) : message, true);
        budget.reread();
        if (!stale && open && open.id === p.id && open.panel.isConnected && !closing && !sheet.hidden) {
          open.categorise(updated);
        }
        return;
      }
      savingKey = null;
      setBusyKey(null);
      if (failure) {
        paintBusy();
        catError.textContent = `Not saved. ${kit.words(failure)}`;
        catError.hidden = false;
        syncBody?.();
        catError.focus({ preventScroll: true });
        catError.scrollIntoView({ block: 'nearest' });
        return;
      }
      for (const target of targets) if (!isStale(target, token)) saved.set(target, token);
      applyCategory(updated);
      paintBusy();
      focusAfter(prefer);
      kit.toast(typeof message === 'function' ? message(state) : message, true);
      budget.reread();
    }
    function setBusyKey(key) {
      for (const el of [uncatPin, resetPin, nodefPin, ...tiles]) {
        const mine = !!key && el._busyKey === key;
        el.classList.toggle('busy', mine);
      }
    }
    // mark the pinned rows' busy keys once, so the spinner shows on the one tapped
    uncatPin._busyKey = 'uncat';
    resetPin._busyKey = 'reset';
    nodefPin._busyKey = 'nodef';

    // ---- the amount, the facts and the bank's own lines

    const about = aboutPayment(p);
    const chips = [];
    if (back) chips.push(h('span.tag.refund', icons.undo(), 'Money back'));
    if (p.pending) chips.push(h('span.tag.pending', h('i', { 'aria-hidden': 'true' }), 'Pending'));
    const hero = h(
      '.pay-hero',
      h(`.hero-amt${back ? '.back' : ''}`, (back ? '+' : '') + budget.cashFor(p, Math.abs(p.amount))),
      h('.hero-chips', chips),
      taken &&
        h(
          'p.hero-sub.taken',
          back ? 'Back to the account: ' : 'Taken from the account: ',
          h('b', (back ? '+' : '') + kit.cash(Math.abs(p.paid), taken)),
        ),
      about && h('p.hero-sub.about', about),
    );

    function fact(key, value, cls) {
      return h('.fact', h('span.fk', key), h(`span.fv${cls ? '.' + cls : ''}`, value));
    }
    function wayRow() {
      if (!p.way || p.way.kind === 'other') return null;
      if (p.way.kind === 'card') {
        const network = p.network ? capital(p.network) : 'Card';
        const last4 = p.way.last4;
        const shown = last4 ? `${network} ···· ${last4}` : network;
        return h(
          '.way-row',
          h('span.way-ic', { 'aria-hidden': 'true' }, cardMark(p.network)),
          h('span', { 'aria-hidden': 'true' }, shown),
          h('span.sr', last4 ? `${network} ending ${last4}` : network),
        );
      }
      if (p.way.kind === 'debit') {
        return h('.way-row', h('span.way-ic', { 'aria-hidden': 'true' }, icons.bank()), h('span', 'Direct debit'));
      }
      return h('.way-row', h('span.way-ic', { 'aria-hidden': 'true' }, icons.transfer()), h('span', 'Bank transfer'));
    }
    const factRows = [fact('Paid by', h('.who-row', face(person, 'xs'), h('span', person.name))), fact('When', when)];
    const way = wayRow();
    if (way) factRows.push(fact('Paid with', way));
    if (several && p.account) factRows.push(fact('Account', p.account));
    const facts = h('.facts', factRows);

    const bankRows = [];
    if (p.bankText) bankRows.push(fact('Bank text', p.bankText, 'banktext'));
    if (p.iban) bankRows.push(fact('IBAN', p.iban.replace(/(.{4})(?=.)/g, '$1 '), 'mono'));
    if (p.reference) bankRows.push(fact('Reference', p.reference, 'ref-val'));
    const bankBlock = bankRows.length ? h('.bank-block', bankRows) : null;

    paintTitle();
    paintCard();
    paintScope();
    paintPinned();
    paintTiles();
    paintBusy();
    filterGrid();

    const mounted = raise([headBox, hero, block, facts, bankBlock].filter(Boolean), { row });
    panel = mounted.panel;
    syncBody = mounted.syncBody;
    open = {
      id: p.id,
      merchant,
      panel,
      rename(next) {
        state.name = next;
        paintTitle();
      },
      categorise: applyCategory,
    };
    panel.addEventListener('transitionend', (e) => {
      if (e.target === exp || e.target === expIn) syncBody?.();
    });
    syncBody();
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
