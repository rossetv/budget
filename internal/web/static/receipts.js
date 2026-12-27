'use strict';
// The receipts part of a purchase's sheet, and one receipt shown over the whole app window.
{
  const { $, $$, h, icons, catIcon, fold, calm, move, day, yearOf, localDay } = kit;
  const MOST = 10;

  const size = (bytes) =>
    bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  // A receipt called "Photo" needs no second word for what it is.
  const about = (r) =>
    r.name === 'Photo' && r.kind !== 'pdf' ? size(r.size) : `${r.kind === 'pdf' ? 'PDF' : 'Photo'} · ${size(r.size)}`;
  function added({ by, day: date }) {
    const when = date && day(date, { day: 'numeric', month: 'short', ...yearOf(date, localDay(Date.now())) });
    if (!by) return when ? `Added ${when}` : '';
    return `Added by ${by}${when ? `, ${when}` : ''}`;
  }

  // Why a file was turned away, where the page's usual words would not do.
  function why(failure) {
    if (failure.code === 'receipts-full') return `This purchase is full: it takes ${MOST} receipts at most.`;
    if (failure.code === 'too-costly') return 'Opening this picture would take too much memory. Add a smaller copy.';
    // A proxy in front of the app may refuse a large file with no code.
    if (failure.code === 'too-large' || failure.status === 413) return 'That file is too large. A receipt can be 3 MB at most.';
    if (failure.code === 'not-a-picture') return 'That file isn’t a photo or PDF we can use.';
    return '';
  }

  // refused says why a change did not happen, as the rest of the sheet does.
  // followed takes the id an answer carries, which a purchase booked since it was opened has changed.
  budget.receiptsPart = (p, refused, followed) => {
    // Asked each time, as the id can change under an open sheet.
    const address = () => `/api/purchases/${encodeURIComponent(p.id)}/receipts`;
    let list = [...(p.receipts || [])];
    let unfolded = false;
    let adding = false;
    let redraw = null; // brings the open viewer up to date with the list
    const file = h('input', { type: 'file', accept: 'image/*,application/pdf', hidden: true });
    const box = h('.receipts');
    const row = (id) => $(`[data-receipt="${id}"]`, box);
    const addRow = () => $('.rx-add', box);

    function paint(fresh) {
      const pick = () => !adding && file.click();
      const busy = { type: 'button', 'aria-busy': adding && 'true', onclick: pick };
      const add =
        list.length >= MOST
          ? h('p.rx-full', `A purchase holds at most ${MOST}.`)
          : list.length
            ? h(
                'button.rx-slip.new.rx-add',
                busy,
                h('span.rx-mini', { 'aria-hidden': 'true' }, icons.plus()),
                h('span.t', h('b', adding ? 'Adding…' : 'Add another receipt')),
              )
            : h(
                'button.catbtn.rx-add',
                busy,
                h('span.caticon', icons.camera()),
                h(
                  'span.t',
                  h('b', adding ? 'Adding…' : 'Add a receipt'),
                  h('small', 'Take a photo, or choose a photo or PDF'),
                ),
              );
      if (!list.length) return box.replaceChildren(add, file);
      const rows = h(
        '.rx-slips',
        list.map((r) =>
          h(
            `button.rx-slip${r.id === fresh ? '.rx-fresh' : ''}`,
            { type: 'button', 'data-receipt': r.id, 'aria-haspopup': 'dialog', onclick: () => see(r.id) },
            h(
              'span.rx-mini',
              { 'aria-hidden': 'true' },
              r.kind === 'pdf' ? 'PDF' : h('img', { loading: 'lazy', src: r.address, alt: '' }),
            ),
            h('span.t', h('b', r.name), h('small', about(r))),
            icons.down(),
          ),
        ),
        add,
      );
      if (list.length === 1) return box.replaceChildren(rows, file);
      rows.hidden = !unfolded;
      // A name dropped as a repeat would make the row read as fewer receipts than it counts, so photos are counted.
      const photo = (r) => r.name === 'Photo' && r.kind !== 'pdf';
      const photos = list.filter(photo);
      const names = list
        .filter((r) => !photo(r) || r === photos[0])
        .map((r) => (photo(r) && photos.length > 1 ? `${photos.length} photos` : r.name));
      const head = h(
        'button.catbtn',
        {
          type: 'button',
          'aria-expanded': String(unfolded),
          onclick: () => {
            unfolded = !unfolded;
            head.setAttribute('aria-expanded', String(unfolded));
            fold(rows, unfolded);
          },
        },
        h('span.caticon', catIcon('receipt')),
        h('span.t', h('b', `${list.length} receipts`), h('small.rx-names', names.join(', '))),
        icons.down(),
      );
      box.replaceChildren(head, rows, file);
    }

    // Draws the part again. Focus that was in it, or lost, goes to what target names.
    function repaint(target, fresh) {
      const ours = box.contains(document.activeElement) || document.activeElement === document.body;
      paint(fresh);
      if (ours) target()?.focus();
    }

    // It was filled from elsewhere, so the list here is old.
    async function refill() {
      try {
        const { purchases } = await kit.api('GET', `/api/purchases/${encodeURIComponent(p.id)}`);
        followed(purchases[0].id);
        list = [...(purchases[0].receipts || [])];
      } catch {
        return; // why the file was not added has been said, and is what matters
      }
      unfolded = true;
      repaint(() => addRow() || $('button', box));
      redraw?.();
      budget.reread();
    }

    file.addEventListener('change', async () => {
      const picked = file.files[0];
      file.value = '';
      if (!picked || adding) return;
      adding = true;
      repaint(addRow);
      try {
        // A PDF goes as it is. The server refuses what a phone photo is straight from the camera, so a photo is shrunk first.
        // Some devices give a PDF an empty or generic type, so its name decides then.
        const isPDF = picked.type === 'application/pdf' || (/^(|application\/octet-stream)$/.test(picked.type) && /\.pdf$/i.test(picked.name));
        const body = isPDF ? new Blob([picked], { type: 'application/pdf' }) : await kit.shrink(picked, 'long');
        // In a header, as an address is written to logs.
        const name = encodeURIComponent(isPDF ? picked.name.replace(/\.pdf$/i, '') : 'Photo');
        const { receipt, already } = await kit.api('POST', address(), body, { 'X-Receipt-Name': name });
        if (!list.some((r) => r.id === receipt.id)) list.push(receipt);
        adding = false;
        unfolded = true;
        repaint(() => row(receipt.id), already ? undefined : receipt.id);
        redraw?.();
        if (already) kit.toast('That receipt is already here.');
        budget.reread();
      } catch (failure) {
        adding = false;
        repaint(addRow);
        const words = why(failure);
        if (words) kit.toast(`Not added. ${words}`);
        else refused(failure, 'Not added.');
        if (failure.code === 'receipts-full') await refill();
      }
    });

    function see(opened) {
      const sheet = budget.sheet;
      const panel = $('.panel', sheet);
      let at = list.findIndex((r) => r.id === opened);
      let removing = false;
      let current;
      const sized = () => {
        // A sheet shut from elsewhere takes the viewer with it, and close is never called.
        if (!view.isConnected) return visualViewport.removeEventListener('resize', sized);
        view.classList.toggle('enlarged', visualViewport.scale > 1.01);
      };
      const close = () => {
        visualViewport.removeEventListener('resize', sized);
        // On its way out it takes no tap or key, and Escape no longer finds it.
        view.inert = true;
        $('.rx-close', view).classList.remove('rx-close');
        name.removeAttribute('id');
        panel.inert = false;
        redraw = null;
        (row(opened) || $('button', box))?.focus();
        if (calm()) return view.remove();
        const shade = [{ opacity: getComputedStyle(view).opacity }, { opacity: 0 }];
        move(view, shade, { duration: 220, easing: 'ease', fill: 'forwards' }).finished.then(() => view.remove());
      };
      const go = (by) =>
        reel.scrollTo({ left: (at + by) * reel.clientWidth, behavior: calm() ? 'auto' : 'smooth' });

      // Chrome lets Tab into a box that scrolls, which the app's own Tab round does not count.
      const reel = h('.rx-reel', { tabindex: '-1' });
      const name = h('b', { id: 'rx-name' });
      const sub = h('small');
      const who = h('small.rx-who');
      const count = h('span.rx-count');
      const arrow = (side, label, by) =>
        h(`button.rx-round.turn.${side}`, { type: 'button', 'aria-label': label, onclick: () => go(by) }, icons.arrow());
      const prev = arrow('prev', 'Previous receipt', -1);
      const next = arrow('next', 'Next receipt', 1);
      const dots = h('.rx-dots', { 'aria-hidden': 'true' });
      const foot = h('.viewer-foot');
      const download = h('a.btn.white', { download: '' }, h('span', 'Download'));
      const remove = h('button.btn.clear', { type: 'button', onclick: () => sure() }, h('span', 'Remove'));
      const acts = () => foot.replaceChildren(h('.viewer-acts', download, remove));

      function show() {
        const r = (current = list[at]);
        name.textContent = r.name;
        sub.textContent = about(r);
        who.textContent = added(r);
        count.textContent = list.length > 1 ? `${at + 1} of ${list.length}` : '';
        download.setAttribute('href', `${r.address}${r.address.includes('?') ? '&' : '?'}download`);
        const held = document.activeElement;
        prev.disabled = at === 0;
        next.disabled = at === list.length - 1;
        prev.hidden = next.hidden = dots.hidden = list.length < 2;
        if ((held === prev || held === next) && (held.disabled || held.hidden)) {
          (held === prev && !next.disabled ? next : !prev.disabled ? prev : view).focus();
        }
        dots.replaceChildren(...list.map((_, i) => h(`i${i === at ? '.on' : ''}`)));
        $$('.rx-leaf', reel).forEach((leaf, i) => (leaf.inert = i !== at));
        reel.classList.toggle('first', at === 0);
        reel.classList.toggle('last', at === list.length - 1);
      }

      // A question asked about one receipt must not stand over another.
      function unask() {
        if (foot.contains(download)) return;
        const held = foot.contains(document.activeElement);
        acts();
        if (held) remove.focus();
      }

      function sure() {
        const r = list[at];
        const keep = h(
          'button.btn.clear',
          {
            type: 'button',
            'aria-describedby': 'rx-ask',
            onclick: () => {
              acts();
              remove.focus();
            },
          },
          h('span', 'Keep it'),
        );
        foot.replaceChildren(
          h('p', { id: 'rx-ask' }, 'Remove ', h('b', r.name), '? You can’t get it back.'),
          h(
            '.viewer-acts',
            keep,
            h('button.btn.danger', { type: 'button', 'aria-describedby': 'rx-ask', onclick: () => drop(r) }, h('span', 'Remove')),
          ),
        );
        keep.focus();
      }

      async function drop(gone) {
        if (removing) return;
        removing = true;
        try {
          await kit.api('DELETE', `${address()}/${gone.id}`);
        } catch (failure) {
          // Somebody else may have removed it first, which leaves nothing to keep on show.
          if (failure.code !== 'not-found') {
            removing = false;
            refused(failure, 'Not removed.');
            return;
          }
          kit.toast('That receipt is no longer here.');
        }
        removing = false;
        list = list.filter((r) => r.id !== gone.id);
        repaint(() => row(opened) || $('button', box));
        budget.reread();
        // Another viewer may be open by now.
        redraw?.();
        if (view.isConnected) download.focus();
      }

      function renew() {
        if (!list.length) return close();
        const i = list.findIndex((r) => r.id === current.id);
        at = i < 0 ? Math.min(at, list.length - 1) : i;
        fill();
        if (i < 0) unask();
      }

      function fill() {
        reel.replaceChildren(
          ...list.map((r) =>
            h(
              '.rx-leaf',
              r.kind === 'pdf'
                ? // A PDF can carry script, so the app never shows what is in one.
                  h(
                    '.sheetpaper',
                    h('span.rx-kind', 'PDF'),
                    h('strong', r.name),
                    h('p', size(r.size)),
                    h('.rx-rules', { 'aria-hidden': 'true' }, h('i'), h('i'), h('i')),
                  )
                : h('img', { src: r.address, alt: r.name, draggable: 'false' }),
            ),
          ),
        );
        show();
        reel.scrollLeft = at * reel.clientWidth;
      }

      reel.addEventListener('scroll', () => {
        const i = Math.round(reel.scrollLeft / reel.clientWidth);
        if (i === at || !list[i]) return;
        at = i;
        show();
        unask();
      });
      const view = h(
        '.viewer',
        {
          role: 'dialog',
          'aria-modal': 'true',
          'aria-labelledby': 'rx-name',
          tabindex: '-1',
          onkeydown: (e) => {
            const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
            if (e.key !== 'Escape' && (!by || e.altKey || e.metaKey || e.ctrlKey)) return;
            // The page has its own Escape and arrows, which these must not reach.
            e.preventDefault();
            e.stopPropagation();
            if (by) go(by);
            else close();
          },
        },
        h(
          '.viewer-top',
          h('button.rx-round.rx-close', { type: 'button', 'aria-label': 'Close', onclick: close }, icons.cross()),
          h('span', { 'aria-live': 'polite' }, name, sub, who, count),
        ),
        h('.stage', reel, prev, next),
        dots,
        foot,
      );
      // One still fading away goes now.
      $('.viewer', sheet)?.remove();
      sheet.append(view);
      panel.inert = true;
      acts();
      fill();
      redraw = renew;
      view.focus();
      visualViewport.addEventListener('resize', sized);
      sized();
    }

    paint();
    return box;
  };
}
