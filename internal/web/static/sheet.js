'use strict';
// The sheet that comes up from below: one purchase, opened from its row, or a question.
{
  const { $, $$, h, icons, move, fold, spring, EASE, day, capital, face, cardMark } = kit;
  const { view, app, home, pill, wide, buyer } = budget;

  const sheet = app.appendChild(h('div', { id: 'sheet', hidden: true }));
  app.append($('#toast'));
  let from = null; // the row the sheet grew out of
  let grown = false; // whether the sheet shown did, and not one it took the place of
  let around = []; // what held that row, nearest first
  let motions = [];
  let watchers = [];
  let frame = 0;
  let closing = null; // ends the close that is under way
  let closes = 0; // how many there have been
  let pending = null; // saves what the open purchase's fields still hold
  let shown = null; // the purchase the sheet shows
  let shared = new Set(); // the motions of the shade and the page behind, which a sheet opened over this one keeps

  function unwatch() {
    for (const watcher of watchers) watcher.disconnect();
    watchers = [];
    cancelAnimationFrame(frame);
  }

  const under = () => budget.stack.at(-1)?.el || home;
  function hold(on) {
    under().inert = on;
    if (!budget.stack.length) pill.inert = on;
  }

  // Opens the sheet with these parts. Parts after the first two slide in one by one. With a row, the sheet
  // grows out of it, and its picture, name and amount fly to their new places. cls holds classes for the panel.
  function raise(parts, { row = null, role = 'dialog', cls = '' } = {}) {
    // A sheet still leaving is finished off first, so that nothing of it is left on the page.
    closing?.();
    // Opened over an open sheet, it takes that one's place and leaves the shade and the page behind as they are.
    const swap = !sheet.hidden && !row;
    // The fields about to leave the page may fire no blur, so what they hold is saved now.
    pending?.();
    pending = null;
    shown = null;
    const grip = h('.grip');
    const close = h('button.shut', { 'aria-label': 'Close', onclick: () => shut() }, icons.cross());
    const dim = swap ? $('.dim', sheet) : h('.dim', { onclick: () => shut() });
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
    if (cls) panel.classList.add(...cls.split(' '));
    const spots = row && ['.av', 'b', 'em'].map((s) => $(s, row)?.getBoundingClientRect());
    const start = row?.getBoundingClientRect();
    if (swap) {
      $('.panel', sheet).replaceWith(panel);
      motions.filter((motion) => !shared.has(motion)).forEach((motion) => motion.cancel());
      motions = motions.filter((motion) => shared.has(motion));
    } else {
      from = row || document.activeElement;
      around = [];
      for (let el = from?.parentElement; el; el = el.parentElement) around.push(el);
      sheet.replaceChildren(dim, panel);
      motions.forEach((motion) => motion.cancel());
      motions = [];
      shared = new Set();
    }
    grown = !!row;
    sheet.hidden = false;
    hold(true);
    unwatch();
    const syncBody = () => body.classList.toggle('scrolls', body.scrollHeight > body.clientHeight + 1);
    syncBody();
    // The body's own box stays put when its content grows, so each child is watched too. Bars that grow by
    // a transform change no box at all: the body is measured again once the animations in it end.
    const resizing = new ResizeObserver(syncBody);
    const sizes = () => {
      for (const motion of panel.getAnimations({ subtree: true })) motion.finished.then(syncBody, () => {});
      resizing.disconnect();
      resizing.observe(panel);
      resizing.observe(body);
      for (const child of body.children) resizing.observe(child);
    };
    sizes();
    frame = requestAnimationFrame(sizes);
    const changing = new MutationObserver(() => {
      sizes();
      syncBody();
    });
    changing.observe(panel, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
      attributeFilter: ['hidden', 'class'],
    });
    watchers = [resizing, changing];
    document.fonts?.ready.then(syncBody);
    body.addEventListener('load', syncBody, true);

    const isWide = wide();
    const base = { fill: 'both', easing: EASE, duration: 520 };
    const end = panel.getBoundingClientRect();
    const open = (motion) => {
      motions.push(motion);
      return motion;
    };
    const once = (motion) => shared.add(open(motion));
    if (!swap) once(move(dim, [{ opacity: 0 }, { opacity: 1 }], { ...base, easing: 'ease-out', duration: 380 }));
    open(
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
    );
    if (!isWide && !swap) {
      // Round from the start: a radius that animates repaints the whole page on every frame.
      under().classList.add('sunk');
      once(move(under(), [{ transform: 'none' }, { transform: 'scale(.945) translateY(10px)' }], base));
      // What lies under a page must not show beside it once it is smaller.
      const veil = budget.stack.at(-1)?.veil;
      if (veil) once(move(veil, [{ opacity: 0.34 }, { opacity: 1 }], { ...base, duration: 200 }));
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

  // Takes everything from wherever it is now back to where it came from, fast at first: the opening played
  // backwards would start at its slow end and seem to stand still.
  function leave(panel) {
    const base = { fill: 'both', easing: EASE, duration: 340 };
    // A sheet that grew out of a row goes back into it; any other slides away in one piece.
    const y = new DOMMatrix(getComputedStyle(panel).transform).m42;
    const away = grown ? 0 : y + app.getBoundingClientRect().bottom - panel.getBoundingClientRect().top + 60;
    const returning = [];
    for (const motion of motions) {
      const el = motion.effect.target;
      if (!grown && panel.contains(el)) {
        motion.pause();
        continue;
      }
      const { offset, computedOffset, easing, composite, ...first } = motion.effect.getKeyframes()[0];
      const style = getComputedStyle(el);
      returning.push([motion, el, Object.fromEntries(Object.keys(first).map((name) => [name, style[name]])), first]);
    }
    panel.style.transform = '';
    const leaving = returning.map(([motion, el, now, first]) => {
      // Cancelled only now that all are read: two motions of one property are drawn by the page's own thread.
      motion.cancel();
      // What fades out inside the sheet goes sooner, or it shows over the list while the sheet shrinks.
      return move(el, [now, first], panel.contains(el) && first.opacity === '0' ? { ...base, duration: 140 } : base);
    });
    leaving.push(move(panel, [{ transform: `translateY(${y}px)` }, { transform: `translateY(${away}px)` }], base));
    motions.push(...leaving);
    return leaving;
  }

  function shut() {
    if (sheet.hidden || closing) return;
    closes++;
    shown = null;
    // A field removed from the page may fire no blur, so what it holds is saved now.
    pending?.();
    pending = null;
    const back = from;
    const panel = $('.panel', sheet);
    // Still on the page while it leaves, where nothing put on it will be seen.
    panel.dataset.leaving = '';
    const leaving = leave(panel);
    const end = () => {
      // The time limit of an earlier close must not end a later one.
      if (closing !== end) return;
      closing = null;
      unwatch();
      sheet.hidden = true;
      sheet.replaceChildren();
      motions.forEach((motion) => motion.cancel());
      motions = [];
      $$('.sunk').forEach((el) => el.classList.remove('sunk'));
      hold(false);
      if (back?.classList.contains('lifted')) {
        back.classList.remove('lifted');
        $$('small', back).forEach((e) =>
          move(e, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: 'ease-out' }),
        );
      }
      // The row may have been drawn again while the sheet was open, hidden or removed: then a button near where
      // it was.
      const go = back?.dataset.go;
      const again = back?.isConnected ? back : go && under().querySelector(`[data-go="${go}"]`);
      (shows(again) ? again : nearby())?.focus({ preventScroll: true });
      budget.stillAgain();
    };
    closing = end;
    Promise.allSettled(leaving.map((motion) => motion.finished)).then(end);
    setTimeout(end, 700);
  }

  // What is hidden takes no focus.
  const shows = (el) => !!el?.getClientRects().length;
  function nearby() {
    for (const el of around) {
      // A part that did not load names what stands in for it.
      if (shows(el.standIn)) return el.standIn;
      const button = el.isConnected && [...el.querySelectorAll('button')].find(shows);
      if (button) return button;
    }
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
  // The text with the part that the search found marked.
  function marked(text, wanted) {
    const at = wanted ? text.toLowerCase().indexOf(wanted) : -1;
    if (at < 0) return text;
    return [text.slice(0, at), h('mark.hit', text.slice(at, at + wanted.length)), text.slice(at + wanted.length)];
  }
  const categoryOf = (id) => categoriesOf().find((c) => c.id === id);

  // Without a row it may take the place of an open sheet; a second tap on a row does nothing.
  function details(p, row, currency) {
    if (!sheet.hidden && (row || closing)) return;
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
      oninput: () => glide(draw),
      onkeydown: (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        if (!editor) $('.catadd', list)?.click();
      },
    });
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
    // Only the row in use adds its picture and its name to the Tab order.
    list.addEventListener('focusin', (e) => {
      const row = e.target.closest('.catrow');
      $$('.catedits', list).forEach((button) => (button.tabIndex = row?.contains(button) ? 0 : -1));
    });
    picker.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || !editor) return;
      e.preventDefault();
      e.stopPropagation();
      editor.back();
    });

    // Lets the list take its new height by degrees when what it holds changes.
    let gliding = null;
    function glide(change) {
      const from = list.offsetHeight;
      gliding?.cancel();
      change();
      const to = list.offsetHeight;
      gliding = from === to ? null : move(list, [{ height: `${from}px` }, { height: `${to}px` }], { duration: 280, easing: EASE });
    }

    // A pick is a click or tap, or Enter or Space; arrow keys only move through the list.
    // edits holds what the picture and the letters of the name do, for a category that can be changed.
    function option(value, icon, name, chosen, wanted, edits) {
      const input = h('input', { type: 'radio', name: 'cat', checked: chosen, disabled: busy, 'aria-label': name });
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
      const part = (tag, label, onclick, ...inside) =>
        h(tag, { type: 'button', tabindex: '-1', 'aria-label': `${label} ${name}`, onclick }, ...inside);
      return h(
        'label.way.plain',
        input,
        edits
          ? part('button.caticon.catedits.catpic', 'Change the picture of', edits.picture, icon)
          : h('span.caticon', icon),
        h(
          'span.t',
          edits
            ? part('button.catedits.catword', 'Rename', edits.name, h('b', marked(name, wanted)))
            : h('b', marked(name, wanted)),
        ),
        h('span.tickbox', icons.tick()),
      );
    }

    function categoryRow(c, wanted) {
      const line = h('.catline');
      const row = h('.catrow', line);
      const at = { row, line, category: c, fill };
      function fill(found) {
        const { id, icon, name } = at.category;
        line.replaceChildren(
          option(id, kit.catIcon(icon), name, state.categoryId === id, found, {
            picture: () => editPicture(at),
            name: () => editWord(at),
          }),
        );
      }
      fill(wanted);
      return row;
    }

    function addRow(typed) {
      const line = h('.catline');
      const row = h('.catrow', line);
      line.append(
        h(
          'button.catadd',
          { type: 'button', onclick: () => addHere(row, line) },
          h('span.caticon', icons.plus()),
          h('b', `Add “${typed}”`),
        ),
      );
      return row;
    }

    // Opens a form under a row's line, and gives what folds it away again.
    function unfold(row, form) {
      const holder = h('.catform', { hidden: true }, form);
      row.append(holder);
      fold(holder, true);
      follow(row);
      return () => fold(holder, false).then((done) => done && holder.remove());
    }

    function addHere(row, line) {
      if (busy) return;
      const { form, focus, back } = budget.addForm({
        typed: search.value.trim(),
        income,
        refused,
        cancelled: () => {
          close();
          search.focus({ preventScroll: true });
        },
        saved: async (now) => {
          const known = new Set(categoriesOf().map((c) => c.id));
          await readCategories();
          const added = categoriesOf().find((c) => !known.has(c.id) && c.name === now.name);
          if (!added) return draw();
          showPicker(false);
          catBtn.focus();
          return choose(added.id);
        },
      });
      const away = unfold(row, form);
      const close = () => {
        editor = null;
        fold(line, true);
        away();
      };
      editor = { close, back };
      fold(line, false);
      focus();
    }

    // What was stored shows in the row, if it is still there, and in the purchase when it is its category.
    async function changed(at, now) {
      at.category = { ...at.category, ...now };
      await readCategories();
      if (state.categoryId === at.category.id) state.category = at.category.name;
      paintButton();
      if (at.line.isConnected) at.fill();
      else if (open && !editor) draw();
    }

    function editPicture(at) {
      if (busy) return;
      const mine = editor?.at === at && editor.picture;
      editor?.close();
      if (mine) return;
      const { category, row, line } = at;
      const button = () => $('.catpic', line);
      const show = (icon) => button().replaceChildren(kit.catIcon(icon));
      const { form, focus, back } = budget.pictureForm({
        category,
        refused,
        passed: show,
        cancelled: () => {
          close();
          button().focus({ preventScroll: true });
        },
        saved: async (now) => {
          await changed(at, now);
          close();
          button()?.focus({ preventScroll: true });
        },
        removed: async () => {
          await readCategories();
          if (state.categoryId === category.id) Object.assign(state, { category: '', categoryId: 0 });
          paintButton();
          editor = null;
          catBtn.focus({ preventScroll: true });
          await fold(row, false);
          if (!editor) glide(draw);
        },
      });
      const away = unfold(row, form);
      const close = () => {
        editor = null;
        button()?.setAttribute('aria-expanded', 'false');
        if (button()) show(at.category.icon);
        away();
      };
      button().setAttribute('aria-expanded', 'true');
      editor = { at, picture: true, close, back };
      focus();
    }

    // Saved on Enter or on leaving the field; an empty name leaves it as it was.
    function editWord(at) {
      if (busy) return;
      editor?.close();
      const { category, line } = at;
      const field = h('input.catrename', {
        type: 'text',
        maxlength: 30,
        autocomplete: 'off',
        enterkeyhint: 'done',
        'aria-label': 'Name',
        value: category.name,
      });
      let done = false;
      const close = () => {
        done = true;
        if (editor?.field === field) editor = null;
        at.fill();
      };
      const back = () => {
        close();
        $('.catword', line).focus({ preventScroll: true });
      };
      const save = async () => {
        if (done) return;
        const name = field.value.trim();
        if (!name || name === category.name) return close();
        done = true;
        try {
          await kit.api('PATCH', `/api/categories/${category.id}`, { name, icon: category.icon });
          if (editor?.field === field) editor = null;
          await changed(at, { name });
        } catch (failure) {
          // What was typed stays in the field, to try again or to leave with Escape.
          done = false;
          refused(failure);
          if (field.isConnected && failure.code === 'name-taken') kit.shake(field);
        }
      };
      field.addEventListener('blur', save);
      field.addEventListener('keydown', async (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        await save();
        if (done) $('.catword', line)?.focus({ preventScroll: true });
      });
      $('.catword', line).replaceWith(field);
      editor = { field, close: save, back };
      field.focus({ preventScroll: true });
      field.select();
      follow(at.row);
    }

    // Keeps a row in view while its form grows, or a phone's keyboard comes up, and the list makes room.
    function follow(row) {
      const end = performance.now() + 420;
      const step = () => {
        if (!row.isConnected) return;
        row.scrollIntoView({ block: 'nearest' });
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
        h('.searchbox', search, SEARCH()),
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

    const NOTE = kit.drawing(
      '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 15.5h3.2L16 6.7a2.3 2.3 0 0 0-3.2-3.2L4 12.3z"></path><path d="m11.6 4.7 3.2 3.2"></path></svg>',
    );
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
    const noteRow = h('label.noterow', h('span.caticon', NOTE()), note);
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
            // Beside the digits a long name would crowd out the date.
            p.way.name && h('small', p.way.name),
          ),
          h('span.how', paidWith(p)),
        ),
        h('.edits', h('.catbox', catBtn, picker), !p.private && excludeRow, noteRow, receiptBox),
        idBlock,
      ],
      { row },
    );
    shown = p;
    pending = () => {
      if (editor?.field) editor.close();
      saveName();
      saveNote();
    };
  }

  let asked = 0; // the latest tap wins, and an earlier request that stalls holds no other up
  // Asked as something is tapped; says, once its data is here, whether it may still open: nothing was tapped
  // since, and the sheet and the screen under it are those it was tapped on.
  function latestTap() {
    const turn = ++asked;
    const [panel, screen, shuts] = [$('.panel', sheet), budget.stack.at(-1), closes];
    return () => turn === asked && closes === shuts && $('.panel', sheet) === panel && budget.stack.at(-1) === screen;
  }

  // For a list that knows only the purchase's id.
  async function openPurchase(id) {
    const still = latestTap();
    try {
      const { purchases, currency } = await kit.api('GET', `/api/purchases/${encodeURIComponent(id)}`);
      if (still()) details(purchases[0], null, currency);
    } catch (failure) {
      if (!still()) return;
      refused(failure, 'Not opened.');
      // The list still shows a purchase that is no longer there.
      if (goneCodes.includes(failure.code)) shut();
    }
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
        // It may have been closed meanwhile, and another sheet opened.
        if (go.isConnected && !go.closest('[data-leaving]')) shut();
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
    if (!off && (y > 110 || (speed > 550 && y > 12))) {
      drag(dy);
      return shut();
    }
    spring(drag(dy), 0, 0, (v) => {
      if (panel.isConnected) panel.style.transform = v ? `translateY(${v}px)` : '';
    });
  }

  // ---- a key held down

  // A press that opens, closes or draws again puts the focus on something else, which the same press, still held, must
  // not press too: until it is let go it does nothing more. Only a field to write in takes it again and again.
  let spent = false;
  document.addEventListener(
    'keydown',
    (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      if (!e.repeat) spent = false;
      spent ||= !sheet.hidden || !!e.target.closest('.gl-frame');
      const writes = e.key === ' ' ? 'textarea, input:not([type=checkbox], [type=radio])' : 'textarea';
      if (!e.repeat || !spent || e.target.matches(writes)) return;
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    true,
  );

  Object.assign(budget, { sheet, raise, details, openPurchase, latestTap, ask, shut, drag, drop });
}
