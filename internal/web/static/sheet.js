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
  let keepsTyped = null; // says whether the open purchase holds a note not stored, and sends it
  let shown = null; // the purchase the sheet shows
  let behind = null; // draws what a step was opened from, where closing the step leads
  let nearBack = false; // whether a tap outside or a pull down leads there too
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

  // Where a sheet that grows out of a row starts: its slab over the row, and its picture, name and amount where
  // the row has them.
  function overRow(row, panel) {
    const start = row.getBoundingClientRect();
    const end = panel.getBoundingClientRect();
    const frames = new Map();
    frames.set($('.slab', panel), {
      inset: `${start.top - end.top}px ${end.right - start.right}px ${end.bottom - start.bottom}px ${start.left - end.left}px`,
      borderRadius: '16px',
      boxShadow: '0 0 0 rgb(5 8 25/0)',
    });
    const size = (e) => parseFloat(getComputedStyle(e).fontSize);
    for (const [selector, source, sized] of [['.who .av', '.av'], ['h2', 'b', true], ['.paid', 'em', true]]) {
      const el = $(selector, panel);
      const mark = $(source, row);
      if (!el || !mark) continue;
      const to = el.getBoundingClientRect();
      const at = mark.getBoundingClientRect();
      const x = at.left - to.left;
      const y = at.top + at.height / 2 - to.top - to.height / 2;
      const scale = sized ? size(mark) / size(el) : 1;
      frames.set(el, { transformOrigin: '0 50%', transform: `translate(${x}px,${y}px) scale(${scale})` });
    }
    return frames;
  }

  // Opens the sheet with these parts. Parts after the first two slide in one by one. With a row, the sheet
  // grows out of it, and its picture, name and amount fly to their new places. cls holds classes for the panel.
  // step says that it takes over the sheet that is up: 1 leads on, -1 leads back. The sheet then stays where it is
  // and only what is in it changes. back draws what a step came from, and Close or Escape leads there. A tap outside
  // the sheet or a pull down closes it whole, unless near says that they lead there too.
  function raise(parts, { row = null, role = 'dialog', cls = '', step = 0, back = null, near = false } = {}) {
    // A sheet still leaving is finished off first, so that nothing of it is left on the page.
    closing?.();
    // A message still up would lie over a question's answers.
    if (role === 'alertdialog') $('#toast').classList.remove('on');
    // Opened over an open sheet, it takes that one's place and leaves the shade and the page behind as they are.
    const swap = !sheet.hidden && !row;
    const still = swap && step;
    const was = still && $('.panel', sheet).getBoundingClientRect();
    behind = back;
    nearBack = near;
    // The fields about to leave the page may fire no blur, so what they hold is saved now.
    pending?.();
    pending = null;
    shown = null;
    const grip = h('.grip');
    // Where an arrow beside it goes back a step, the cross closes the whole sheet.
    const close = h('button.shut', { 'aria-label': 'Close', onclick: () => shut({ whole: !!$('.sx-back', panel) }) }, icons.cross());
    const dim = swap ? $('.dim', sheet) : h('.dim', { onclick: () => shut({ whole: !nearBack }) });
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
    if (swap) {
      $('.viewer', sheet)?.remove();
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
    sheet.style.pointerEvents = '';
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
    const low = parseFloat(getComputedStyle(slab).bottom); // how far below the panel its slab reaches
    const origin = row && overRow(row, panel);
    const open = (motion) => {
      motions.push(motion);
      return motion;
    };
    const once = (motion) => shared.add(open(motion));
    if (!swap) once(move(dim, [{ opacity: 0 }, { opacity: 1 }], { ...base, easing: 'ease-out', duration: 380 }));
    open(
      move(
        slab,
        origin
          ? [origin.get(slab), {}]
          : still
            ? isWide
              ? [{ top: `${was.top - end.top}px`, bottom: `${low + end.bottom - was.bottom}px` }, { top: '0px', bottom: `${low}px` }]
              : // Moved whole, as what is in it is, so that the two never part. It reaches further down than is seen.
                [`translateY(${was.top - end.top}px)`, 'none'].map((transform) => ({ transform, bottom: `${low - Math.max(0, end.top - was.top)}px` }))
            : [{ transform: 'translateY(100%)' }, { transform: 'none' }],
        // A step's holds nothing once it is over: a calendar that lifts the sheet has its slab reach further down.
        { ...base, fill: still ? 'backwards' : 'both', duration: still ? 420 : isWide ? 460 : 500 },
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
      for (const [el, first] of origin) {
        if (el !== slab) motions.push(move(el, [first, { transformOrigin: '0 50%', transform: 'none' }], base));
      }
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
    // The handle and Close go with the sheet's edge, and what is in it comes in from the side it leads to.
    if (still) {
      const by = was.top - end.top;
      for (const el of [grip, close]) motions.push(move(el, [{ transform: `translateY(${by}px)` }, { transform: 'none' }], { ...base, duration: 420 }));
      for (const el of [$('.sheet-head', panel), body]) {
        const from = { opacity: 0, transform: `translate(${step * 22}px, ${by}px)` };
        motions.push(move(el, [from, { opacity: 1, transform: 'none' }], { ...base, duration: 420 }));
      }
      // On a computer the slab grows by degrees, and the body, drawn whole at once, must not show below it.
      const below = by + end.bottom - was.bottom;
      if (isWide && below > 0) {
        const cut = [{ clipPath: `inset(0 0 ${below}px)` }, { clipPath: 'inset(0)' }];
        motions.push(move(body, cut, { ...base, duration: 420, fill: 'backwards' }));
      }
    }
    const follows = still ? [] : row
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
    budget.piggy?.moved();
    budget.follow();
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
    // Cancelled only now that all are read: two motions of one property are drawn by the page's own thread.
    for (const [motion] of returning) motion.cancel();
    // Measured again, with nothing moved: a change of the sheet's height has moved it off the row.
    const anew = grown && onScreen(from) ? overRow(from, panel) : null;
    const leaving = returning.map(([, el, now, opened]) => {
      const first = anew?.get(el) || opened;
      // What fades out inside the sheet goes sooner, or it shows over the list while the sheet shrinks.
      return move(el, [now, first], panel.contains(el) && first.opacity === '0' ? { ...base, duration: 140 } : base);
    });
    leaving.push(move(panel, [{ transform: `translateY(${y}px)` }, { transform: `translateY(${away}px)` }], base));
    motions.push(...leaving);
    return leaving;
  }

  // whole closes the sheet itself, from a step too. atOnce is for a sheet the browser has already slid away.
  function shut({ whole = false, atOnce = false } = {}) {
    if (sheet.hidden || closing) return;
    if (behind && !whole) {
      const back = behind;
      behind = null;
      const panel = $('.panel', sheet);
      const going = back();
      // What it leads back to is still being read: until that is up, Close and Escape have nothing more to do.
      if (going?.then && $('.panel', sheet) === panel) {
        const wait = () => void (behind = wait);
        behind = wait;
        going.finally(() => behind === wait && (behind = null));
      }
      return;
    }
    behind = null;
    closes++;
    shown = null;
    // A field removed from the page may fire no blur, so what it holds is saved now.
    pending?.();
    pending = null;
    $('.viewer', sheet)?.remove();
    const back = from;
    const panel = $('.panel', sheet);
    // Keys pressed while it leaves are for the page.
    if (panel.contains(document.activeElement)) document.activeElement.blur();
    // Still on the page while it leaves, where nothing put on it will be seen.
    panel.dataset.leaving = '';
    panel.inert = true;
    const leaving = leave(panel);
    // The page answers at once; the sheet on its way out takes no tap.
    sheet.style.pointerEvents = 'none';
    hold(false);
    budget.piggy?.moved();
    budget.follow();
    // The row the sheet goes back into is still not seen, but can be tapped.
    if (back?.classList.contains('lifted')) Object.assign(back.style, { visibility: 'visible', opacity: '0' });
    const end = () => {
      // The time limit of an earlier close must not end a later one.
      if (closing !== end) return;
      closing = null;
      unwatch();
      sheet.hidden = true;
      sheet.replaceChildren();
      holdPage();
      motions.forEach((motion) => motion.cancel());
      motions = [];
      $$('.sunk').forEach((el) => el.classList.remove('sunk'));
      if (back?.classList.contains('lifted')) {
        back.classList.remove('lifted');
        back.style.visibility = back.style.opacity = '';
        $$('small', back).forEach((e) =>
          move(e, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, easing: 'ease-out' }),
        );
      }
      // The row may have been drawn again while the sheet was open, hidden or removed: then a button near where
      // it was.
      const go = back?.dataset.go;
      const again = back?.isConnected ? back : go && under().querySelector(`[data-go="${go}"]`);
      // Focus moved elsewhere meanwhile stays there.
      if (document.activeElement === document.body) (shows(again) ? again : nearby())?.focus({ preventScroll: true });
      // Later, so that a sheet which ended this one is up first and the row it grows from is not drawn again.
      queueMicrotask(() => budget.stillAgain());
    };
    closing = end;
    if (atOnce) return end();
    Promise.allSettled(leaving.map((motion) => motion.finished)).then(end);
    setTimeout(end, 700);
  }

  // A window made wide shows the page behind a sheet in its full size.
  addEventListener('resize', () => {
    if (!wide() || !$('.sunk')) return;
    $$('.sunk').forEach((el) => el.classList.remove('sunk'));
    const isBehind = (motion) => shared.has(motion) && !motion.effect.target.matches('.dim');
    motions.filter(isBehind).forEach((motion) => motion.cancel());
    motions = motions.filter((motion) => !isBehind(motion));
  });

  // The second press of a double one on Close or the shade must not reach what lies under the leaving sheet.
  addEventListener(
    'click',
    (e) => {
      if (!closing || e.detail < 2) return;
      e.stopPropagation();
      e.preventDefault();
    },
    true,
  );

  // What is hidden takes no focus.
  const shows = (el) => !!el?.getClientRects().length;
  function onScreen(el) {
    if (!shows(el)) return false;
    const { top, bottom } = el.getBoundingClientRect();
    return bottom > 0 && top < innerHeight;
  }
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

  // A UUID, or one long run of letters and digits: the bank's own key, which tells a person nothing.
  const isBareId = (s) => /^([0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|(?=[a-z]*\d)[a-z0-9]{16,})$/i.test(s);

  // With several accounts that count, or for one that does not, the line names the one it was paid from or back to.
  function aboutPayment(p) {
    const several = (p.private || view.page.accounts.length > 1) && p.account;
    const back = isRefund(p) && (several ? `refund to ${p.account}` : 'refund');
    const isIn = p.as === 'income' && 'money in';
    const isSent = p.way.kind === 'transfer' && !back && !isIn && p.account;
    const from = isSent ? `sent from ${p.account}` : !back && !isIn && several && `from ${p.account}`;
    const kind = budget.rowKind(p);
    const line = capital([kind || back || isIn, from, !kind && p.pending && 'pending'].filter(Boolean).join(', '));
    return struck(p) ? capital([line, 'excluded'].filter(Boolean).join(' · ')) : line;
  }
  // An account outside the budget is in no total to be excluded from: money that left it is crossed out only
  // where a person left it out, or where none moved.
  const struck = (p) => p.excluded && (!p.private || p.excludedBy === 'person' || ['cancelled', 'declined', 'scheduled', 'check', 'other'].includes(p.kind));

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

  // A line that comes, goes or wraps takes its room by degrees.
  function grow(el, change) {
    const from = el.offsetHeight;
    change();
    const to = el.offsetHeight;
    if (!el.isConnected || from === to) return;
    move(el, [{ height: `${from}px`, overflow: 'hidden' }, { height: `${to}px`, overflow: 'hidden' }], { duration: 280, easing: EASE });
  }

  // ---- what was typed and is not stored, kept for as long as the app is open

  // By field and the person typing: note:<purchase id>, shop:<bank name>, category:<id>, new:<purchase id>. text is what was typed, was
  // what it was typed over, on the purchase it was typed on, and problem why it is not stored: 'failed', 'changed'
  // to theirs elsewhere, or 'moved' when a pending purchase has booked under another entry.
  const drafts = new Map();
  // What one person typed is not shown to, sent as or forgotten by another who signs in while the app is open.
  const keyOf = (kind, id, person = view.page.me) => `${kind}:${id}:${person}`;
  const mine = (d) => d.person === view.page.me;
  const whoIsIn = async () => (await kit.api('GET', '/api/period?ago=0')).me;
  // Passes for a form with changes, so that a sign-in run out does not reload the page over what is kept.
  const holding = app.appendChild(h('form', { hidden: true }));
  // A note or a name counts from its first letter, before leaving its field makes a draft of it.
  let typing = null;
  const holdPage = () => holding.toggleAttribute('data-changed', drafts.size > 0 || !!typing?.isConnected);
  sheet.addEventListener('input', (e) => {
    if (!e.target.matches('.notefield, .titleedit, .catrename')) return;
    typing = e.target;
    holdPage();
  });
  sheet.addEventListener('focusout', (e) => {
    if (e.target !== typing) return;
    typing = null;
    holdPage();
  });
  const isOpen = (el) => el.isConnected && !el.closest('[data-leaving]');

  function draft(key, about) {
    const d = { key, problem: '', person: view.page?.me, ...about };
    drafts.set(key, d);
    holdPage();
    return d;
  }
  function forget(d) {
    if (drafts.get(d.key) === d) drafts.delete(d.key);
    holdPage();
  }
  // The old text is back in the field. After a lost answer the server may hold the unwanted one, so it is sent again;
  // where it was changed elsewhere the server holds that one, and there is nothing to send.
  function takeBack(d) {
    if (d.sending) return;
    if (d.unanswered?.size && d.failure?.code === 'offline' && !['changed', 'moved'].includes(d.problem)) send(d);
    else forget(d);
  }

  // Writes of one field go one after another, in the order they were made.
  const turns = new Map();
  function inTurn(key, write) {
    const next = (turns.get(key) || Promise.resolve()).catch(() => {}).then(write);
    turns.set(key, next);
    return next;
  }

  // A text sent whose answer never came may be what is stored: it is the person's own, to be typed over.
  function own(d, stored) {
    if (!d.unanswered?.delete(stored)) return false;
    d.was = stored;
    return true;
  }

  // Stores a draft, with whatever is typed while it goes. Says whether it is stored.
  function send(d) {
    d.problem = '';
    d.sending ||= (async () => {
      // Started a turn late, so that what shows the draft sees it on its way.
      await null;
      let text;
      try {
        // One that has waited goes only while its own person is still the one signed in, as the page may not have heard.
        if (d.failure && (await whoIsIn()) !== d.person) throw Object.assign(new Error(), { code: 'another-person' });
        // After a lost answer even the text there was is sent: what is stored is not known.
        while (d.text !== d.was || d.unanswered?.size) {
          text = d.text;
          await inTurn(d.key, () => d.put(text, d.was));
          d.unanswered = null;
          d.was = text;
          d.wrote = true;
          d.stored(text);
        }
      } catch (failure) {
        d.sending = null;
        if (failure.code === 'another-person') budget.reread();
        else if (failure.code !== 'changed') (d.unanswered ||= new Set()).add(text);
        return (await unstored(d, failure)) === true;
      }
      d.sending = null;
      forget(d);
      d.show?.();
      return true;
    })();
    d.show?.();
    return d.sending;
  }

  async function unstored(d, failure) {
    d.failure = failure;
    d.problem = failure.code === 'not-found' && d.pending ? 'moved' : 'failed';
    if (failure.code === 'changed') {
      try {
        d.theirs = await d.other(failure);
        d.problem = 'changed';
      } catch {}
    }
    // Taken back meanwhile.
    if (drafts.get(d.key) !== d) return;
    if (d.problem === 'changed' && own(d, d.theirs)) return send(d);
    // A category since deleted has no field left to show its name in.
    if (failure.code === 'not-found' && d.key.startsWith('category:')) {
      forget(d);
      d.problem = '';
      d.show?.();
      return tell(d);
    }
    if (!d.show?.()) {
      if (d.problem === 'moved' && (sheet.hidden || closing)) handOver(d);
      else {
        tell(d);
        // The sheet that is up now, as the list the purchase was opened from, is left alone.
        if (d.problem === 'moved') handOverOnClose(d);
      }
    } else if (d.problem === 'failed' && goneCodes.includes(failure.code)) refused(failure);
  }

  // Never over a field being typed in.
  function tell(d) {
    const at = document.activeElement;
    if (at?.matches('#sheet :is(input[type=text], textarea)')) at.addEventListener('blur', () => tell(d), { once: true });
    else kit.toast(`${d.what} is not saved`);
  }

  // The purchase can't be opened any more, so what was typed into it comes up by itself, to be copied.
  function handOver(d) {
    const copy = h('textarea.keptcopy', { readonly: true, rows: 3, 'aria-label': 'Your note' });
    copy.value = d.text;
    const done = () => {
      forget(d);
      shut();
    };
    raise(
      [
        h('h2', { id: 'sheet-title' }, 'Not saved'),
        h('p.ask', d.about),
        copy,
        h(
          'button.btn.wide.main',
          {
            onclick: () => Promise.resolve(navigator.clipboard?.writeText(d.text)).then(done, () => copy.select()),
          },
          h('span', 'Copy'),
        ),
        h('button.btn.wide.keep', { onclick: done }, h('span', 'Discard')),
      ],
      { role: 'alertdialog' },
    );
  }

  function handOverOnClose(d) {
    const wait = new MutationObserver(() => {
      if (!sheet.hidden) return;
      wait.disconnect();
      if (drafts.get(d.key) === d) handOver(d);
    });
    wait.observe(sheet, { attributes: true, attributeFilter: ['hidden'] });
  }

  // Once, when the app is next online or back in view, and only over what it was typed over.
  function catchUp() {
    if (document.visibilityState !== 'visible') return;
    for (const d of drafts.values()) {
      if (!mine(d)) continue;
      if (d.problem === 'failed' && d.put && !d.retried) {
        d.retried = true;
        send(d);
      } else if (d.problem === 'moved' && sheet.hidden) handOver(d);
    }
  }
  addEventListener('online', catchUp);
  document.addEventListener('visibilitychange', catchUp);

  // ---- notes carried over a sign-in, which loads the page again

  const CARRIED = 'notes-to-send';
  const noteWrites = (d) => ({
    put: (text, was) => kit.api('PUT', `/api/purchases/${encodeURIComponent(d.id)}/note`, { note: text, was }),
    other: (failure) => failure.answer.note,
  });
  let leaving = false; // a press has let the page go, to sign in

  // Whether a press can take what was typed over the sign-in: only where notes are all that holds the page, as
  // whatever else is typed would be lost, and where the tab takes them. A note's field still open is a note too.
  function canCarry() {
    if (typing?.isConnected && !typing.matches('.notefield')) return false;
    if (![...drafts.values()].every((d) => mine(d) && d.key.startsWith('note:') && d.problem === 'failed')) return false;
    if ($$('form[data-changed], .titleedit[data-unsaved]').some((el) => el !== holding)) return false;
    try {
      sessionStorage.setItem(`${CARRIED}-probe`, '');
      sessionStorage.removeItem(`${CARRIED}-probe`);
      return true;
    } catch {
      return false;
    }
  }

  // Lets the page go, for a press that loads it: false where that would lose something. A note still being typed
  // in, or on its way, is waited for, so that one press is enough, but not for ever.
  async function carry() {
    if (typing?.matches('.notefield')) typing.blur();
    await Promise.race([Promise.all([...drafts.values()].map((d) => d.sending)), kit.wait(5000)]);
    if (typing?.isConnected || !canCarry()) return false;
    // Stays so: the old page runs on for as long as the new one takes to come, and may not let go of a note meanwhile.
    leaving = true;
    holding.removeAttribute('data-changed');
    return true;
  }
  kit.carryNotes = carry;

  // Says whether it goes.
  async function signIn() {
    if (!(await carry())) return false;
    kit.readNow();
    // Never answered where it loads the page, however long that takes; where the page stays it holds again.
    kit.api('GET', '/api/period?ago=0').then(holdPage, holdPage);
    return true;
  }
  // Written only as the page goes, so that nothing old is left behind where it stays.
  addEventListener('pagehide', () => {
    const notes = [...drafts.values()]
      .filter((d) => mine(d) && d.key.startsWith('note:'))
      .map(({ id, was, text, about, pending }) => ({ id, was, text, about, pending }));
    if (!leaving || !notes.length) return;
    try {
      sessionStorage.setItem(CARRIED, JSON.stringify({ person: view.page.me, notes }));
    } catch {}
  });

  // Sent once the page is back, for the person who typed them alone.
  async function sendCarried() {
    const left = JSON.parse(sessionStorage.getItem(CARRIED));
    if (!left) return;
    const me = await whoIsIn();
    sessionStorage.removeItem(CARRIED);
    if (me !== left.person) return;
    for (const { id, ...note } of left.notes) {
      const d = draft(keyOf('note', id, me), { ...note, person: me, id, on: id, what: 'Your note', stored: () => budget.reread() });
      send(Object.assign(d, noteWrites(d)));
    }
  }

  // A press answers the message, so a note refused for the sign-in leads to it.
  async function tryAgain(d) {
    if (!d.put) return d.again();
    if (!(await send(d)) && d.failure?.code === 'signed-out' && d.key.startsWith('note:')) signIn();
  }

  // The line under a field whose text is not stored, which folds away when there is nothing to say.
  const unsavedLine = () => h('.unsaved', { hidden: true, role: 'status' });
  function paintLine(el, d, theirs) {
    if (!d?.problem) {
      if (!el.hidden && el.isConnected) fold(el, false);
      else el.hidden = true;
      return;
    }
    // Pressing leaves the field its focus: its blur would save, and fold the line away from under the press.
    const act = (words, onclick) => h('button.quiet', { type: 'button', onclick, onmousedown: words === 'Try again' && ((e) => e.preventDefault()) }, words);
    // Reloading, which signs in again, would lose what is kept, but for a note a press can carry.
    const why =
      d.failure?.code === 'signed-out'
        ? `. Your sign-in has run out.${d.key.startsWith('note:') && canCarry() ? '' : ' Copy what you typed, then reload.'}`
        : ['name-taken', 'bad-request'].includes(d.failure?.code)
          ? `. ${kit.words(d.failure)}`
          : '';
    const parts = {
      moved: () => [`Not saved · ${d.about}`],
      failed: () => [h('span', `Not saved${why}`), act('Try again', () => tryAgain(d))],
      changed: () => [
        h('span', theirs(d.theirs)),
        act('Keep mine', () => {
          d.was = d.theirs;
          send(d);
        }),
        act('Use that one', () => {
          d.text = d.was = d.theirs;
          d.problem = '';
          d.stored(d.theirs);
          forget(d);
          d.take(d.theirs);
          d.show();
        }),
      ],
    }[d.problem]();
    el.replaceChildren(h('p', ...parts));
    if (!el.isConnected) el.hidden = false;
    else if (el.hidden || el.inert) fold(el, true);
  }

  // The id a pending purchase had leads the server to the booked one, which has its own.
  function renamedTo(p, id) {
    if (!id || id === p.id) return;
    for (const kind of ['note', 'new']) {
      const d = drafts.get(keyOf(kind, p.id));
      if (!d) continue;
      drafts.delete(d.key);
      drafts.set(Object.assign(d, { key: keyOf(kind, id), id }).key, d);
    }
    for (const kept of drafts.values()) if (kept.on === p.id) kept.on = id;
    p.id = id;
  }

  // Without a row it may take the place of an open sheet; a second tap on a row does nothing.
  // at is raise's own step and back, for a purchase that a list leads on to.
  function details(p, row, currency, at) {
    if (row && !sheet.hidden && !closing) return;
    const person = buyer(p.by);
    const year = p.date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const date = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...year });
    const income = p.as === 'income';
    const back = income || isRefund(p);
    let { big, small } = budget.amounts(p, currency);
    // A row in another currency has no figure of its own in the account's, only its original.
    if (p.kind === 'foreign' && p.amount === 0 && small) [big, small] = [small, null];
    const amount = [big].flat().filter(Boolean).map((part) => part.textContent ?? part).join('');
    // Led by its worth, a statement's row shows neither figure in the currency a third one was paid in.
    const paidIn = p.original?.currency;
    const third = p.into && p.worth != null && paidIn && paidIn !== p.into.code && paidIn !== (p.currency || currency).code;
    const also = third && budget.amounts({ ...p, into: null }, currency).small;
    // What the sheet shows of the merchant name and the category, changed as the server takes each change.
    const state = {
      name: p.name,
      merchant: p.merchant || (p.moveName ? '' : p.name),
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
        !isBareId(p.reference || '') && p.reference,
      ].filter(Boolean);
      idBlock.replaceChildren(...lines.flatMap((line, i) => (i > 0 ? [h('br'), line] : [line])));
      idBlock.hidden = lines.length === 0;
    }
    paintId();

    // ---- the merchant's own name: tap the title to change it, the bank's name shown under it

    // Whether a pick here is what the shop's next purchases start with.
    let shopToo = false;
    let already = false; // the category was changed elsewhere, under this sheet
    // A transfer's or a payer's name stands on money both ways.
    const bothWays = p.way.kind === 'transfer' || p.kind === 'move' || p.as === 'income' || p.topUp;

    const bankName = h('small.bankname', { role: 'status' });
    function paintName() {
      nameText.textContent = state.name;
      // Editing moved the text out of the button; put it back before the button is shown again.
      nameText.hidden = false;
      titleBtn.replaceChildren(nameText);
      // A shop's name is everyone's, so it is not changed from an account the others may not see.
      title.replaceChildren(state.merchant && !p.private ? titleBtn : nameText);
      paintBank();
    }
    // Under the title: while it is edited, what the name reaches; else the bank's own, where another shows.
    function paintBank() {
      const reach = bothWays
        ? `${state.merchant} · in and out`
        : `${nameInput.value.trim() ? state.merchant : 'Bank’s name'} · all payments`;
      grow(bankName, () => {
        bankName.textContent = editing ? reach : state.name !== state.merchant ? state.merchant : '';
        bankName.hidden = !bankName.textContent;
      });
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
    const nameLine = unsavedLine();
    const shopKey = keyOf('shop', state.merchant);
    // The name the server holds for the shop: empty for the bank's own.
    // A move's name from its other account is not the shop's: the field starts from the bank's own, as for any shop.
    const customName = () => (state.name === state.merchant || state.name === p.moveName ? '' : state.name);
    const nameOf = (custom) => custom || p.moveName || state.merchant;
    const fieldOf = (custom) => custom || state.merchant;
    function editName() {
      nameInput.value = fieldOf(customName());
      showField();
      nameInput.select();
    }
    // The name text stays in the heading, hidden, so the dialog keeps its name while editing.
    function showField() {
      editing = true;
      nameText.hidden = true;
      // A field already shown stays put: moving it would blur it, and the blur would save again.
      if (nameInput.parentNode !== title) title.replaceChildren(nameInput, nameText);
      if (title.contains(document.activeElement)) nameInput.focus();
      paintBank();
    }
    function stopEditing() {
      editing = false;
      paintName();
      holdPage();
    }
    function watchName(d) {
      return Object.assign(d, {
        on: p.id,
        put: (name, was) => kit.api('PATCH', '/api/merchants', { merchant: state.merchant, name, was }),
        other: async () => {
          const [now] = (await kit.api('GET', `/api/purchases/${encodeURIComponent(p.id)}`)).purchases;
          return now.name === now.merchant || now.name === now.moveName ? '' : now.name;
        },
        stored: (custom) => {
          state.name = p.name = nameOf(custom);
          budget.reread();
          // A move goes back to its account's name, which a row read under the household's own does not carry.
          if (!custom && p.kind === 'move' && !p.moveName)
            kit.api('GET', `/api/purchases/${encodeURIComponent(p.id)}`).then(({ purchases: [now] }) => {
              p.moveName = now.moveName;
              state.name = p.name = now.name;
              if (!editing && isOpen(title)) paintName();
            }, () => {}); // The bank's words stand until the next read.
        },
        take: (custom) => {
          nameInput.value = fieldOf(custom);
        },
        show: () => {
          if (!isOpen(title)) return false;
          if (d.problem) {
            if (!editing) nameInput.value = fieldOf(d.text);
            showField();
          } else if (!d.sending) {
            // More typed since stays in the field.
            const typed = nameInput.value.trim();
            if (document.activeElement !== nameInput || fieldOf(typed) === fieldOf(d.was)) stopEditing();
            paintButton();
          }
          paintLine(nameLine, d, (custom) => `Now: ${nameOf(custom)}`);
          return true;
        },
      });
    }
    // Saved on Enter or on leaving the field; empty puts the bank's name back.
    function saveName() {
      if (!editing) return;
      const typed = nameInput.value.trim();
      const custom = typed === state.merchant ? '' : typed;
      let d = drafts.get(shopKey);
      if (!d && custom === customName()) return stopEditing();
      // Left as it failed: Try again, closing and coming back send it.
      if (d && custom === d.text && d.problem) return;
      d ||= draft(shopKey, { what: 'The new name', was: customName() });
      d.text = custom;
      d.retried = false;
      watchName(d);
      if (d.problem !== 'changed') return send(d);
    }
    nameInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        Promise.resolve(saveName()).then(() => {
          if (!editing) titleBtn.focus();
        });
      } else if (e.key === 'Escape') {
        // Escape cancels the edit, and does not reach the sheet's own Escape.
        e.stopPropagation();
        const d = drafts.get(shopKey);
        if (d) {
          d.text = d.problem === 'changed' ? d.theirs : d.was;
          if (!d.sending) state.name = nameOf(d.text);
          takeBack(d);
          paintLine(nameLine);
        }
        stopEditing();
        titleBtn.focus();
      }
    });
    nameInput.addEventListener('blur', () => saveName());
    nameInput.addEventListener('input', paintBank);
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
      oninput: () => {
        if (!search.value.trim()) dropNew();
        glide(draw);
      },
      // Picks the exact match or the only one, and adds only where nothing matches.
      onkeydown: (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        const wanted = search.value.trim().toLowerCase();
        const found = wanted ? matching(wanted) : [];
        const pick = found.find((c) => c.name.toLowerCase() === wanted) || (found.length === 1 && found[0]);
        if (pick) choose(pick.id);
        else if (!found.length && !editor) $('.catadd', list)?.click();
      },
    });
    // The categories this purchase may be given whose names hold the words searched for.
    const matching = (wanted) =>
      [...categoriesOf().filter((c) => !!c.income === income), { id: 0, name: 'Uncategorised' }].filter((c) =>
        c.name.toLowerCase().includes(wanted),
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
    // Only the row in use adds its picture to the Tab order.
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
    // edit opens the form of a category that can be changed, from its picture.
    function option(value, icon, name, chosen, wanted, edit) {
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
      return h(
        'label.way.plain',
        input,
        edit
          ? h(
              'button.caticon.catedits.catpic',
              { type: 'button', tabindex: '-1', 'aria-label': `Edit ${name}`, onclick: edit },
              icon,
              h('i.pen', icons.pencil()),
            )
          : h('span.caticon', icon),
        h('span.t', h('b', marked(name, wanted))),
        h('span.tickbox', icons.tick()),
      );
    }

    let opened = []; // the rows that can be edited, as last drawn
    function categoryRow(c, wanted) {
      const line = h('.catline');
      const row = h('.catrow', line);
      const at = { row, line, category: c, fill };
      function fill(found) {
        const { id, icon, name } = at.category;
        line.replaceChildren(
          option(id, kit.catIcon(icon), name, state.categoryId === id, found, () => editCategory(at)),
        );
      }
      fill(wanted);
      opened.push(at);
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

    const newKey = () => keyOf('new', p.id);
    // Given up on before it was tried, a new category's name is not kept.
    function dropNew() {
      const d = drafts.get(newKey());
      if (d && !d.tried) forget(d);
    }
    function addHere(row, line, quiet) {
      if (busy) return;
      const why = unsavedLine();
      const kept = drafts.get(newKey());
      const problem = kept?.problem;
      const paint = () => {
        const d = drafts.get(newKey());
        if (!why.isConnected || !isOpen(why)) return false;
        paintLine(why, d);
        if (d?.problem) follow(row);
        return true;
      };
      const note = (name, icon) => {
        const d = drafts.get(newKey());
        if (!name) {
          if (d) forget(d);
        } else {
          Object.assign(d || draft(newKey(), { on: p.id, what: 'Your new category', income }), { text: name, icon, problem: '' });
          Object.assign(drafts.get(newKey()), { show: paint, again: () => made.save() });
        }
        paint();
      };
      const drop = () => {
        const d = drafts.get(newKey());
        if (d) forget(d);
      };
      const made = budget.addForm({
        typed: kept?.text ?? search.value.trim(),
        icon: kept?.icon,
        income,
        refused: (failure) => {
          const d = drafts.get(newKey());
          if (!d) return refused(failure);
          Object.assign(d, { problem: 'failed', failure, tried: true, adding: false });
          if (!paint()) tell(d);
        },
        changed: note,
        // Tried from here on, so folding the list while it is saved keeps the name.
        pressed: () => {
          const d = drafts.get(newKey());
          if (d) d.tried = d.adding = true;
        },
        cancelled: () => {
          drop();
          close();
          search.focus({ preventScroll: true });
        },
        saved: async (now) => {
          drop();
          const known = new Set(categoriesOf().map((c) => c.id));
          // It is added: a list that can't be read now says nothing against that.
          await readCategories().catch(() => {});
          const added = categoriesOf().find((c) => !known.has(c.id) && c.name === now.name);
          if (!added) return draw();
          showPicker(false);
          catBtn.focus();
          return choose(added.id);
        },
      });
      const { form, focus, back } = made;
      const away = unfold(row, form);
      row.append(why);
      const close = () => {
        editor = null;
        why.remove();
        fold(line, true);
        away();
      };
      editor = { close, back };
      fold(line, false);
      note(form.querySelector('.catname').value.trim(), kept?.icon || 'tag');
      if (kept) {
        drafts.get(newKey()).problem = problem;
        paint();
      }
      if (!quiet) focus();
    }

    // What was stored shows in the row, if it is still there, and in the purchase when it is its category.
    async function changed(at, now) {
      at.category = { ...at.category, ...now };
      Object.assign(categoryOf(at.category.id) || {}, now);
      await readCategories();
      if (state.categoryId === at.category.id) state.category = at.category.name;
      paintButton();
      // An open form holds the line's field, which a redraw would take away.
      if (editor?.at === at) {
        $('input[name=cat]', at.line).setAttribute('aria-label', at.category.name);
        $('.catpic', at.line).setAttribute('aria-label', `Edit ${at.category.name}`);
        return;
      }
      if (at.line.isConnected) at.fill();
      else if (open && !editor) draw();
    }

    // The name in the row becomes a field, with the pictures and Delete under it.
    function editCategory(at, quiet) {
      if (busy) return;
      const mine = editor?.at === at;
      editor?.close();
      if (mine) return;
      const { category, row, line } = at;
      const { id } = category;
      const button = () => $('.catpic', line);
      const show = (icon) => button().firstChild.replaceWith(kit.catIcon(icon));
      const stored = () => categoryOf(id) || at.category;
      const field = h('input.catrename', {
        type: 'text',
        maxlength: 30,
        autocomplete: 'off',
        enterkeyhint: 'done',
        'aria-label': 'Name',
        value: category.name,
      });
      const key = keyOf('category', id);
      const why = unsavedLine();
      let open = true;
      let seen = category.name; // what the field was filled with: what is typed over it, and only that, is sent
      // A field not typed in takes a name that another device has given since.
      const catchName = () => {
        if (field.value.trim() === seen && !drafts.has(key)) field.value = seen = stored().name;
      };
      function watch(d) {
        return Object.assign(d, {
          on: p.id,
          // The server compares no name, so it is compared here.
          put: async (name, was) => {
            await readCategories();
            const now = categoryOf(id)?.name;
            if (now === undefined) throw Object.assign(new Error(), { code: 'not-found' });
            if (now !== was && now !== name) throw Object.assign(new Error(), { code: 'changed', now });
            await kit.api('PATCH', `/api/categories/${id}`, { name, icon: stored().icon });
          },
          other: (failure) => failure.now,
          stored: (name) => {
            seen = name;
            changed(at, { name }).catch(() => {});
          },
          take: (name) => (field.value = seen = name),
          show: () => {
            if (!open || !isOpen(row)) return false;
            if (d.problem && d.failure?.code === 'name-taken') kit.shake(field);
            paintLine(why, d, (name) => `Now: ${name}`);
            if (d.problem) follow(row);
            return true;
          },
        });
      }
      // Saved on Enter or on leaving the field; an empty name leaves it as it was.
      const save = () => {
        const name = field.value.trim();
        let d = drafts.get(key);
        // Emptied: what was kept is given up.
        if (!name && d) {
          d.text = d.problem === 'changed' ? d.theirs : d.was;
          field.value = seen = d.text;
          if (!d.sending) {
            takeBack(d);
            paintLine(why);
          }
          return Promise.resolve(true);
        }
        if (!name) field.value = stored().name;
        if (!d && name === seen) catchName();
        if (!name || (!d && (name === seen || name === stored().name))) return Promise.resolve(true);
        if (d && name === d.text && d.problem) return Promise.resolve(false);
        d ||= draft(key, { what: 'The category’s name', was: seen });
        d.text = name;
        d.retried = false;
        watch(d);
        return d.problem === 'changed' ? Promise.resolve(false) : send(d);
      };
      const { form, focus, back } = budget.pictureForm({
        category,
        refused,
        passed: show,
        // The name goes back with the picture, so it is read first: another device may have changed it.
        repicture: (icon) =>
          inTurn(key, async () => {
            await readCategories();
            catchName();
            await kit.api('PATCH', `/api/categories/${id}`, { name: stored().name, icon });
          }),
        cancelled: () => {
          const d = drafts.get(key);
          if (d) {
            d.text = d.problem === 'changed' ? d.theirs : d.was;
            field.value = d.text;
            takeBack(d);
          } else field.value = stored().name;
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
          if (state.categoryId === id) Object.assign(state, { category: '', categoryId: 0 });
          paintButton();
          editor = null;
          catBtn.focus({ preventScroll: true });
          await fold(row, false);
          if (!editor) glide(draw);
        },
      });
      $('.t b', line).replaceWith(field);
      row.append(why);
      const away = unfold(row, form);
      const close = () => {
        editor = null;
        save();
        open = false;
        why.remove();
        if (row.isConnected) at.fill();
        away();
      };
      field.addEventListener('blur', save);
      field.addEventListener('keydown', async (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        if (!(await save()) || editor?.at !== at) return;
        close();
        button()?.focus({ preventScroll: true });
      });
      button().setAttribute('aria-expanded', 'true');
      editor = { at, close, back, save };
      const d = drafts.get(key);
      if (d) {
        if (!d.sending && !d.unanswered?.size && d.text === stored().name) forget(d);
        else {
          if (!d.sending && d.was !== stored().name && !own(d, stored().name)) Object.assign(d, { problem: 'changed', theirs: stored().name });
          field.value = d.text;
          watch(d).show();
        }
      }
      if (!quiet) focus();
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
      opened = [];
      const typed = search.value.trim();
      const wanted = typed.toLowerCase();
      const rows = matching(wanted).map((c) =>
        c.id ? categoryRow(c, wanted) : h('.catrow', option(0, icons.uncat(), c.name, !state.categoryId, wanted)),
      );
      const adding = drafts.get(newKey());
      const same = categoriesOf().find((c) => c.name.toLowerCase() === wanted);
      if (same && !!same.income !== income) {
        rows.push(h('p.catempty', `“${same.name}” is ${income ? 'a spending' : 'an income'} category.`));
      } else if (wanted && !same && wanted !== 'uncategorised' && !adding) rows.push(addRow(typed));
      const again = adding && adding.income === income && addRow(adding.text);
      if (again) rows.push(again);
      list.replaceChildren(...rows);
      // A name not stored comes back in its form.
      if (again) addHere(again, again.firstChild, true);
      else {
        const at = opened.find((at) => drafts.has(keyOf('category', at.category.id)));
        if (at) editCategory(at, true);
      }
    }

    picker.append(
      h(
        '.catbody',
        p.private && h('p.onlyone', { id: 'category-only' }, 'Only this one'),
        h('.searchbox', search, SEARCH()),
        list,
      ),
    );

    function paintButton() {
      const chosen = categoryOf(state.categoryId);
      catIconBox.replaceChildren(state.categoryId && chosen ? kit.catIcon(chosen.icon) : icons.uncat());
      catIconBox.classList.toggle('unset', !state.categoryId);
      const name = state.categoryId ? state.category || chosen?.name || '' : 'Uncategorised';
      const next = shopToo && !already ? [' ', h('span.tag', 'Next time too')] : [];
      grow(catName, () => catName.replaceChildren(already ? `Now: ${name}` : name, ...next));
    }

    // A category rule that takes the shop goes before what was last picked there.
    async function ruleTakes() {
      if (income) return false;
      const { rules } = await kit.api('GET', '/api/rules');
      const shop = state.name.toLowerCase().split(/\s+/).filter(Boolean).join(' ');
      // As the server compares them: in the account's currency, "over" taking the amount itself too.
      const size = p.paid ?? p.amount;
      return rules.some(
        (rule) => shop.includes(rule.key) && (rule.band === 'any' || (size < (rule.own ?? rule.amount)) === (rule.band === 'under')),
      );
    }

    async function choose(categoryId) {
      if (busy) return;
      dropNew();
      // The search is folded away with the list, so focus there goes back to the button too.
      const inList = picker.contains(document.activeElement);
      busy = true;
      list.setAttribute('aria-busy', 'true');
      $$('input', list).forEach((i) => (i.disabled = true));
      try {
        // The answer is the purchase as it now stands.
        const address = `/api/purchases/${encodeURIComponent(p.id)}/category`;
        const updated = await kit.api('PUT', address, { categoryId, was: state.categoryId });
        renamedTo(p, updated.id);
        state.category = p.category = updated.category || '';
        state.categoryId = p.categoryId = updated.categoryId || 0;
        already = false;
        // A private purchase changes alone, and a top-up takes the allowance's category whatever was picked.
        shopToo = false;
        if (!p.private && !p.topUp && state.merchant) {
          ruleTakes().then(
            (taken) => {
              shopToo = !taken;
              paintButton();
            },
            () => {},
          );
        }
        budget.reread();
        // The tick shows for a moment before the list folds away.
        clearTimeout(settle);
        settle = setTimeout(() => showPicker(false), 380);
      } catch (failure) {
        // Deleted since the list was read: reading it again takes it off.
        if (failure.code === 'bad-request' && failure.field === 'categoryId') {
          const gone = await readCategories().then(() => !categoryOf(categoryId), () => false);
          if (gone) return kit.toast('Not saved. That category is gone.');
        }
        if (failure.code !== 'changed') return refused(failure);
        const now = failure.answer.categoryId || 0;
        if (now && !categoryOf(now)) await readCategories().catch(() => {});
        state.categoryId = p.categoryId = now;
        state.category = p.category = categoryOf(now)?.name || '';
        already = true;
        shopToo = false;
        budget.reread();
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
      if (!show) dropNew();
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
      // With nothing chosen the list opens at its top, though Uncategorised, at its end, is ticked.
      const on = state.categoryId && $('label:has(:checked)', list);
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
    const excludeBox = h('input.switch', {
      type: 'checkbox',
      role: 'switch',
      id: 'exclude-switch',
      checked: !!p.excluded,
    });
    const excludeRow = h(
      '.excluderow',
      h('span.caticon', CHART()),
      h('label.t', { for: 'exclude-switch' }, h('b', 'Exclude from analytics')),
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
    const noteLine = unsavedLine();
    const noteKey = () => keyOf('note', p.id);
    function watchNote(d) {
      return Object.assign(d, noteWrites(d), {
        on: p.id,
        stored: (text) => {
          p.note = text;
          budget.reread();
        },
        take: (text) => {
          note.value = text;
          fit();
        },
        show: () => {
          if (!isOpen(note)) return false;
          savedNote = d.problem === 'changed' ? d.theirs : d.was;
          paintLine(noteLine, d, (text) => `Theirs: ${text || 'empty'}`);
          if (d.problem && document.activeElement === note) follow(noteLine);
          return true;
        },
      });
    }
    function saveNote() {
      const text = note.value.trim();
      let d = drafts.get(noteKey());
      if (!d && text === savedNote) return;
      if (d && text === d.text && d.problem) return;
      const about = `${state.name} · ${amount}`;
      d ||= draft(noteKey(), { id: p.id, what: 'Your note', was: savedNote, pending: p.pending, about });
      d.text = text;
      d.retried = false;
      watchNote(d);
      if (d.problem !== 'changed' && d.problem !== 'moved') send(d);
    }
    // Puts what is kept for this purchase back in the field.
    function showKept() {
      const d = drafts.get(noteKey());
      if (!d) return;
      if (!d.sending && !d.unanswered?.size && d.text === savedNote) return forget(d);
      if (!d.sending && d.problem !== 'moved' && d.was !== savedNote && !own(d, savedNote)) {
        Object.assign(d, { problem: 'changed', theirs: savedNote });
      }
      note.value = d.text;
      fit();
      watchNote(d).show();
    }
    note.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        note.blur();
      } else if (e.key === 'Escape') {
        e.stopPropagation();
        const d = drafts.get(noteKey());
        if (d) {
          d.text = d.problem === 'changed' ? d.theirs : d.was;
          if (!d.sending) savedNote = d.text;
          takeBack(d);
          paintLine(noteLine);
        }
        note.value = d ? d.text : savedNote;
        fit();
        note.blur();
      }
    });
    note.addEventListener('blur', saveNote);
    const noteRow = h('label.noterow', h('span.caticon', NOTE()), note);
    requestAnimationFrame(fit);

    const receiptBox = budget.receiptsPart(p, refused, (id) => renamedTo(p, id));

    raise(
      [
        h('.titlebox', title, bankName, nameLine),
        h(`.paid${back && !struck(p) ? '.back' : ''}${struck(p) ? '.off' : ''}`, back && p.amount !== 0 && '+', big),
        small && h('p.orig', small),
        also && h('p.orig', also),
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
        h('.edits', h('.catbox', catBtn, picker), !p.private && !p.locked && excludeRow, noteRow, noteLine, receiptBox),
        idBlock,
      ],
      { row, ...at },
    );
    shown = p;
    keepsTyped = () => {
      saveNote();
      return drafts.has(noteKey());
    };
    pending = () => {
      editor?.save?.();
      saveName();
      saveNote();
      for (const d of drafts.values()) {
        if (d.on !== p.id || !mine(d)) continue;
        if (!d.put) {
          // A new category never sent has not failed, and one on its way has not yet.
          if (d.tried && !d.adding) {
            d.problem = 'failed';
            tell(d);
          }
        } else if (d.problem === 'failed' && !goneCodes.includes(d.failure?.code)) send(d);
        else if (d.problem === 'moved') handOverOnClose(d);
        else if (d.problem) tell(d);
      }
    };

    showKept();
    const shop = drafts.get(shopKey);
    if (shop && !p.private) {
      if (!shop.sending && !shop.unanswered?.size && shop.text === customName()) forget(shop);
      else {
        if (!shop.sending && shop.was !== customName() && !own(shop, customName())) Object.assign(shop, { problem: 'changed', theirs: customName() });
        editing = true;
        nameInput.value = fieldOf(shop.text);
        watchName(shop);
        showField();
        shop.show();
      }
    }
    for (const d of drafts.values()) {
      const [kind, id] = d.key.split(':');
      if (kind === 'category' && !d.sending && !categoryOf(Number(id))) forget(d);
    }
    if ([...drafts.values()].some((d) => d.on === p.id && mine(d) && /^(category|new):/.test(d.key))) showPicker(true);
    // One typed while this was pending may have booked as this one.
    for (const d of drafts.values()) {
      if (!d.pending || d.on === p.id || !mine(d)) continue;
      kit.api('GET', `/api/purchases/${encodeURIComponent(d.id)}`).then(
        ({ purchases }) => {
          if (purchases[0].id !== p.id || drafts.has(noteKey()) || shown !== p) return;
          renamedTo({ id: d.on }, p.id);
          Object.assign(d, { pending: p.pending, problem: 'failed' });
          showKept();
        },
        () => {},
      );
    }
  }

  let asked = 0; // the latest tap wins, and an earlier request that stalls holds no other up
  // Asked as something is tapped; says, once its data is here, whether it may still open: nothing was tapped
  // since, and the sheet and the screen under it are those it was tapped on.
  function latestTap() {
    const turn = ++asked;
    // A panel on its way out counts as none, as it will be by the time the answer comes.
    const up = () => $('.panel:not([data-leaving])', sheet);
    const [panel, screen, shuts] = [up(), budget.stack.at(-1), closes];
    return () => turn === asked && closes === shuts && up() === panel && budget.stack.at(-1) === screen;
  }

  // For a list that knows only the purchase's id. Says whether it opened.
  async function openPurchase(id, at) {
    const still = latestTap();
    try {
      const { purchases, currency } = await kit.api('GET', `/api/purchases/${encodeURIComponent(id)}`);
      if (!still()) return;
      details(purchases[0], null, currency, at);
      return true;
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
      const { purchases } = await kit.api('GET', `/api/purchases/${encodeURIComponent(p.id)}`);
      if (shown === p) renamedTo(p, purchases?.[0]?.id);
    } catch (failure) {
      if (shown !== p || !goneCodes.includes(failure.code)) return;
      // The sheet stays where it holds a note for a pending purchase that may have booked under another entry.
      if (failure.code === 'not-found' && p.pending && keepsTyped()) return;
      shut();
    }
  }
  const reread = budget.reread;
  budget.reread = (...args) => {
    closeIfGone();
    return reread(...args);
  };

  // ---- a question, before something that cannot be taken back

  // act returns a promise; the sheet stays open, and says why, when that fails. doing is what the button says
  // meanwhile, when neither answer can be pressed. other makes the second button a choice of its own rather than
  // a way out, and plain is for a yes that takes nothing away. step, back and near are raise's own: with them, not
  // doing it leads back to what the question was asked from.
  function ask({ heading, body, yes, no, act, doing, other, plain, step, back, near }) {
    const label = h('span', yes);
    const go = h(`button.btn.wide.${plain ? 'main' : 'danger'}`, label);
    const keep = h('button.btn.wide.keep', { onclick: () => (shut(), other?.()) }, h('span', no));
    const why = h('p.wrong', { role: 'alert', hidden: true });
    // It may have been closed meanwhile, and another sheet opened.
    const isOpen = () => go.isConnected && !go.closest('[data-leaving]');
    go.addEventListener('click', async () => {
      go.disabled = why.hidden = true;
      if (doing) {
        label.textContent = doing;
        keep.disabled = true;
      }
      try {
        await act();
        if (isOpen()) shut({ whole: true });
      } catch (failure) {
        go.disabled = keep.disabled = false;
        label.textContent = yes;
        if (!isOpen()) return kit.toast(kit.words(failure));
        why.textContent = kit.words(failure);
        why.hidden = false;
      }
    });
    raise(
      [
        h('h2', { id: 'sheet-title' }, heading),
        body && (body.nodeType ? body : h('p.ask', body)),
        why,
        go,
        keep,
      ],
      { role: 'alertdialog', step, back, near },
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
      return shut({ whole: !nearBack });
    }
    spring(drag(dy), 0, 0, (v) => {
      if (panel.isConnected) panel.style.transform = v ? `translateY(${v}px)` : '';
    });
  }

  Object.assign(budget, { sheet, raise, details, openPurchase, latestTap, ask, shut, drag, drop, signIn });
  // Without an answer they stay where they are, for the next load.
  sendCarried().catch(() => {});
}
