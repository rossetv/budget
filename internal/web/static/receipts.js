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

  // ---- the files not yet stored by the app, kept on this device over a closed app

  const store = (() => {
    const run = (mode, act) =>
      new Promise((done, fail) => {
        const opening = indexedDB.open('budget-receipts', 1);
        opening.onupgradeneeded = () => opening.result.createObjectStore('files', { keyPath: 'key' });
        opening.onerror = () => fail(opening.error);
        opening.onsuccess = () => {
          const db = opening.result;
          try {
            const change = db.transaction('files', mode);
            const asked = act(change.objectStore('files'));
            change.oncomplete = () => (db.close(), done(asked.result));
            change.onabort = () => (db.close(), fail(change.error));
          } catch (failure) {
            db.close();
            fail(failure);
          }
        };
      });
    return {
      all: () => run('readonly', (files) => files.getAll()),
      put: (record) => run('readwrite', (files) => files.put(record)),
      drop: (key) => run('readwrite', (files) => files.delete(key)),
      has: (key) => run('readonly', (files) => files.count(key)),
    };
  })();
  const tooOld = (u) => Date.now() - u.at > 14 * 24 * 60 * 60 * 1000;

  // Long enough for the largest receipt, 3 MB, to get through a poor phone connection.
  const LIMIT = 3 * 60 * 1000;
  function inTime(answer, limit = LIMIT) {
    let timer;
    const late = new Promise((_, fail) => (timer = setTimeout(() => fail({ code: 'offline' }), limit)));
    return Promise.race([answer, late]).finally(() => clearTimeout(timer));
  }

  // ---- the files picked and not stored

  // Each is {key, at, person, p, body, name, merchant, failure, saved}: on its way while failure is null, else not
  // added. tried once it has waited, lost once only the person can say what becomes of it, away while another is in.
  const uploads = new Set();
  // Passes for a form with changes, so that a sign-in run out does not reload the page over a file held nowhere else,
  // nor over one on its way: a refusal of the upload alone would load the page again and again.
  const holding = $('#app').appendChild(h('form', { hidden: true }));
  const holdPage = () => holding.toggleAttribute('data-changed', [...uploads].some((u) => !u.saved || !u.failure));
  // The page's own idea of who is signed in may be old.
  const signedIn = async () => (await kit.api('GET', '/api/period?ago=0')).me;
  // As the page last read it, where it has. A file shows for the person it was picked under alone.
  const theirs = (u) => !!budget.view.page && u.person !== budget.view.page.me;
  const addressOf = (p) => `/api/purchases/${encodeURIComponent(p.id)}/receipts`;
  let part = null; // the receipts of the latest purchase sheet
  const partFor = (u) => (part?.isOpen() && part.has(u) ? part : null);

  function drop(u) {
    uploads.delete(u);
    holdPage();
    if (u.url) URL.revokeObjectURL(u.url);
    // Asked for even where the file is still being stored: the store takes the two in turn.
    store.drop(u.key).catch(() => {});
  }

  // Asked just before a held file is sent, offered or dropped: another tab may have let it go, or someone else
  // signed in since. The page is held meanwhile, so that no reload takes the press with it.
  async function still(u) {
    let kept = true;
    let me = u.person;
    holding.setAttribute('data-changed', '');
    try {
      // A press waits on these, so a few seconds of nothing is no answer.
      if (u.saved) kept = !!(await inTime(store.has(u.key), 3000));
      me = await inTime(signedIn(), 3000);
    } catch {
      // No answer: the server checks whose a file is as it takes it.
    }
    holdPage();
    if (!kept) drop(u);
    u.away = me !== u.person;
    if (!kept || u.away) partFor(u)?.draw();
    return kept && !u.away;
  }

  // Says whether the device took it: private browsing or a full disk may not.
  async function save(u) {
    const record = { key: u.key, at: u.at, person: u.person, purchase: u.p.id, pending: u.p.pending };
    try {
      await store.put({ ...record, merchant: u.merchant, name: u.name, file: u.body });
      return true;
    } catch {
      return false;
    }
  }

  // Only the signed-in person's own come back. Another's wait unseen until they are too old.
  async function restore() {
    const held = (r) => [...uploads].some((u) => u.key === r.key);
    try {
      const records = (await store.all()).filter((r) => !held(r));
      if (!records.length) return;
      const me = await signedIn();
      for (const r of records) {
        if (r.person !== me) {
          if (tooOld(r)) await store.drop(r.key);
          continue;
        }
        // Another look may have taken it up meanwhile.
        if (held(r)) continue;
        const { key, at, person, name, merchant } = r;
        const p = { id: r.purchase, name: merchant, pending: r.pending };
        const u = { key, at, person, p, body: r.file, name, merchant, saved: true, tried: true };
        uploads.add(u);
        send(u);
      }
    } catch {
      // No store here, or no answer yet: they are looked for again when the app is next back.
    }
  }

  // Never over a field being typed in.
  function tell(words) {
    const at = document.activeElement;
    if (at?.matches('#sheet :is(input[type=text], textarea)')) at.addEventListener('blur', () => tell(words), { once: true });
    else kit.toast(words);
  }

  // The share sheet where there is one, else a download.
  async function give(u) {
    const ending = isPDF(u) ? 'pdf' : 'jpg';
    const copy = new File([u.body], `${decodeURIComponent(u.name)}.${ending}`, { type: u.body.type });
    if (navigator.canShare?.({ files: [copy] })) return navigator.share({ files: [copy] });
    const link = h('a', { href: URL.createObjectURL(copy), download: copy.name });
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 60000);
  }

  // Which file it is: the photo itself, or a PDF's name.
  const isPDF = (u) => u.body.type === 'application/pdf';
  const picture = (u) =>
    h('span.rx-mini', { 'aria-hidden': 'true' }, isPDF(u) ? 'PDF' : h('img', { src: (u.url ||= URL.createObjectURL(u.body)), alt: '' }));
  const called = (u) => isPDF(u) && h('b.rx-file', decodeURIComponent(u.name));

  // A file that cannot be added may be the only copy, so it is handed to the person. Never over a sheet that is up: it
  // comes once that has closed. And never to another than whose it is.
  let asking = false;
  let offered = null; // the file of the latest offer
  async function offer() {
    const next = () => [...uploads].find((u) => u.lost && !u.offered && !u.away && !theirs(u));
    const u = next();
    if (!u || asking || !budget.sheet.hidden) return;
    asking = true;
    const mine = await still(u);
    asking = false;
    // This one gone or another's, or another turned away while it was asked about: looked for again.
    if (!mine || next() !== u) return offer();
    if (!budget.sheet.hidden) return;
    u.offered = true;
    offered = u;
    const done = async () => {
      // Closed at once. Another sheet may be up by the time the share sheet is done with.
      if (save.isConnected && !save.closest('[data-leaving]')) budget.shut();
      if (await still(u)) drop(u);
      else u.offered = false;
    };
    const save = h(
      'button.btn.wide.main',
      // Shared straight from the press, as a share sheet asks. One dismissed takes nothing, and the offer stays.
      { onclick: () => give(u).then(done, () => {}) },
      h('span', isPDF(u) ? 'Save the PDF' : 'Save the photo'),
    );
    budget.raise(
      [
        h('h2', { id: 'sheet-title' }, 'Not added'),
        h('p.ask', `The receipt for ${u.merchant}.`),
        h('p.rx-which', picture(u), called(u)),
        save,
        h('button.btn.wide.keep', { onclick: done }, h('span', 'Discard')),
      ],
      { role: 'alertdialog' },
    );
  }

  // What another try would not change, so the file is let go.
  function turnedAway(u, failure) {
    drop(u);
    partFor(u)?.draw();
    kit.toast(`Not added. ${why(failure) || kit.words(failure)}`);
  }

  // auto is the one try made without being asked, which a send that got no answer does not use up.
  async function send(u, auto) {
    u.failure = null;
    holdPage();
    partFor(u)?.draw();
    try {
      const headers = { 'X-Receipt-Name': u.name, 'X-Receipt-Person': String(u.person) };
      const { receipt, already } = await inTime(kit.api('POST', addressOf(u.p), u.body, headers));
      drop(u);
      u.p.receipts = [...(u.p.receipts || []).filter((r) => r.id !== receipt.id), receipt];
      const shown = partFor(u);
      shown?.landed(receipt, already);
      // An earlier try may have stored it and lost the answer, so finding it there is no news after one.
      if (shown && already && !u.tried) kit.toast('That receipt is already here.');
      budget.reread();
    } catch (failure) {
      // Someone else has signed in: the file stays for its own person, out of this one's sight.
      if (failure.code === 'another-person') {
        Object.assign(u, { failure, away: true });
        holdPage();
        partFor(u)?.draw();
        if (!u.tried) kit.toast('Not added.');
        budget.reread();
        return;
      }
      const refused = why(failure);
      // Refused as soon as it was picked, it is still where the person took it from. One that has waited may not be.
      if (refused && !u.tried) {
        turnedAway(u, failure);
        if (failure.code === 'receipts-full') await partFor(u)?.refill();
        return;
      }
      // Out of reach is gone from sight, or a pending purchase booked before the server restarted and forgot its old id.
      const answered = !['offline', 'signed-out'].includes(failure.code);
      const lost = !!refused || ['not-found', 'out-of-reach'].includes(failure.code) || (answered && tooOld(u));
      u.failure = failure;
      u.lost = lost;
      u.tried ||= !lost;
      u.retried ||= !lost && auto && failure.code !== 'offline';
      holdPage();
      const shown = partFor(u);
      shown?.draw(lost ? undefined : u);
      if (lost) budget.reread();
      if (lost && budget.sheet.hidden) offer();
      else if ((lost || !shown) && !theirs(u)) tell(`The receipt for ${u.merchant} is not added`);
      if (lost && failure.code === 'receipts-full') await partFor(u)?.refill();
      // Waited for only now, as a device may never answer. With the file safe, a read may load the page again to sign in.
      if (!u.saved && (await u.saving)) {
        u.saved = true;
        holdPage();
        partFor(u)?.draw();
      }
      if (!lost && failure.code === 'signed-out' && u.saved) budget.reread();
    }
  }

  // One set aside because another was in comes back once the server says its own person is.
  async function comeBack() {
    if (![...uploads].some((u) => u.away)) return;
    const me = await inTime(signedIn(), 3000).catch(() => null);
    for (const u of [...uploads].filter((u) => u.away && u.person === me)) {
      u.away = false;
      partFor(u)?.draw();
    }
  }

  // A press answers the message: with the file safe, it leads to the sign-in, taking any unsaved note along.
  async function tryAgain(u) {
    const { failure } = u;
    if (!failure) return;
    // It says "Adding…" from the press; nothing goes until still() has answered.
    u.failure = null;
    partFor(u)?.draw();
    const mine = await still(u);
    u.failure = failure;
    if (!mine) return holdPage();
    await send(u);
    if (u.failure?.code !== 'signed-out' || !u.saved) return;
    if (!(await budget.signIn())) kit.toast(kit.words(u.failure));
  }

  // Once by itself, when the app is next online or back in view.
  async function catchUp() {
    if (document.visibilityState !== 'visible') return;
    await comeBack();
    // An offer left open would hand its file to whoever has signed in since: it closes instead.
    if (offered && uploads.has(offered) && $('.rx-which', budget.sheet) && !(await still(offered))) {
      offered.offered = false;
      budget.shut();
    }
    const due = [...uploads].filter((u) => u.failure && !u.retried && !u.lost && !u.away && !theirs(u));
    for (const u of due) if ((await still(u)) && u.failure) send(u, true);
    restore();
    offer();
  }
  addEventListener('online', catchUp);
  document.addEventListener('visibilitychange', catchUp);
  // The sheet is made by a script that runs after this one.
  addEventListener('DOMContentLoaded', () => {
    new MutationObserver(offer).observe(budget.sheet, { attributeFilter: ['hidden'] });
    restore();
  });

  // refused says why a change did not happen, as the rest of the sheet does.
  // followed takes the id an answer carries, which a purchase booked since it was opened has changed.
  budget.receiptsPart = (p, refused, followed) => {
    let list = [...(p.receipts || [])];
    // A pending purchase can book under an open sheet, which changes the id of this one object.
    const has = (u) => u.p === p || u.p.id === p.id;
    const waiting = () => [...uploads].filter((u) => has(u) && !u.lost && !u.away && !theirs(u));
    const isAdding = () => waiting().some((u) => !u.failure);
    // With several receipts "Adding…" is inside the list.
    let unfolded = isAdding();
    let redraw = null; // brings the open viewer up to date with the list
    const file = h('input', { type: 'file', accept: 'image/*,application/pdf', hidden: true });
    const box = h('.receipts');
    const row = (id) => $(`[data-receipt="${id}"]`, box);
    const addRow = () => $('.rx-add', box);

    function notAdded(u) {
      const act = (words, onclick) => h('button.quiet', { type: 'button', onclick }, words);
      // As a note's line does, it says why only where trying again will not be enough. One safe on the device needs no
      // reload by hand: the next request signs in again.
      const { code } = u.failure;
      const reason = code === 'bad-request' || (code === 'signed-out' && !u.saved) ? `. ${kit.words(u.failure)}` : '';
      const discard = async () => {
        // Out of sight from the press, where it stays if still() finds it is another's.
        u.away = true;
        repaint(() => addRow() || $('button', box));
        if (await still(u)) drop(u);
      };
      return h(
        '.unsaved',
        { role: 'status' },
        picture(u),
        h('div', called(u), h('p', h('span', `Not added${reason}`), act('Try again', () => tryAgain(u)), act('Discard', discard))),
      );
    }

    function paint(fresh, failed) {
      const adding = isAdding();
      const lines = waiting()
        .filter((u) => u.failure)
        .map((u) => {
          const line = notAdded(u);
          // It opens by degrees, once it is on the page.
          if (u === failed) line.hidden = true;
          if (u === failed) queueMicrotask(() => fold(line, true));
          return line;
        });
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
                h('span.t', h('b', adding ? 'Adding…' : 'Add a receipt')),
              );
      if (!list.length) return box.replaceChildren(add, ...lines, file);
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
      if (list.length === 1) return box.replaceChildren(rows, ...lines, file);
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
      box.replaceChildren(head, rows, ...lines, file);
    }

    // Draws the part again. Focus that was in it, or lost, goes to what target names.
    function repaint(target, fresh, failed) {
      const ours = box.contains(document.activeElement) || document.activeElement === document.body;
      paint(fresh, failed);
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

    part = {
      has,
      isOpen: () => box.isConnected && !box.closest('[data-leaving]'),
      draw: (failed) => repaint(addRow, undefined, failed),
      landed(receipt, already) {
        if (!list.some((r) => r.id === receipt.id)) list.push(receipt);
        unfolded = true;
        repaint(() => row(receipt.id), already ? undefined : receipt.id);
        redraw?.();
      },
      refill,
    };

    // A pending purchase booked while a file waited has a new id, which the server still gives for the old one.
    for (const u of uploads) {
      if (!u.p.pending || u.lost || theirs(u) || has(u)) continue;
      kit.api('GET', `/api/purchases/${encodeURIComponent(u.p.id)}`).then(
        async ({ purchases }) => {
          if (purchases[0].id !== p.id || !uploads.has(u)) return;
          u.p = p;
          if (u.saved && (await still(u))) save(u);
          partFor(u)?.draw();
        },
        () => {},
      );
    }

    file.addEventListener('change', async () => {
      const picked = file.files[0];
      file.value = '';
      if (!picked || isAdding()) return;
      // A PDF goes as it is. The server refuses what a phone photo is straight from the camera, so a photo is shrunk first.
      // Some devices give a PDF an empty or generic type, so its name decides then.
      const isPDF = picked.type === 'application/pdf' || (/^(|application\/octet-stream)$/.test(picked.type) && /\.pdf$/i.test(picked.name));
      // The name goes in a header, as an address is written to logs.
      const name = encodeURIComponent(isPDF ? picked.name.replace(/\.pdf$/i, '') : 'Photo');
      const person = budget.view.page.me;
      const u = { key: `${Date.now()}.${Math.random()}`, at: Date.now(), person, p, name, merchant: p.name || p.merchant, failure: null };
      uploads.add(u);
      holdPage();
      repaint(addRow);
      try {
        u.body = isPDF ? new Blob([picked], { type: 'application/pdf' }) : await kit.shrink(picked, 'long');
      } catch (failure) {
        return turnedAway(u, failure);
      }
      // Before it goes, as an app put away while it sends may never come back to hear the answer.
      u.saving = save(u).then((ok) => (u.saved = ok));
      send(u);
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
          await kit.api('DELETE', `${addressOf(p)}/${gone.id}`);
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
