'use strict';
// The sheet that comes up from below: one purchase, opened from its row, or a question.
{
  const { $, $$, h, icons, move, spring, EASE, day, capital, face, cardMark } = kit;
  const { view, app, home, pill, wide, buyer, paidAs } = budget;

  const sheet = app.appendChild(h('div', { id: 'sheet', hidden: true }));
  app.append($('#toast'));
  let from = null; // the row the sheet grew out of
  let motions = [];
  let closing = false;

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
    const panel = h(
      '.panel',
      { role, 'aria-modal': 'true', 'aria-labelledby': 'sheet-title', tabindex: '-1' },
      slab,
      grip,
      close,
      parts,
    );
    const spots = row && ['.av', 'b', 'em'].map((s) => $(s, row).getBoundingClientRect());
    const start = row?.getBoundingClientRect();
    from = row || document.activeElement;
    sheet.replaceChildren(dim, panel);
    sheet.hidden = false;
    hold(true);
    closing = false;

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
      ? [grip, close, $('.orig', panel), ...$$('.who>span:not(.av)', panel), $('.id', panel)]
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

  function details(p, row) {
    if (!sheet.hidden) return;
    const person = buyer(p.by);
    const year = p.date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const date = day(p.date, { weekday: 'short', day: 'numeric', month: 'short', ...year });
    const back = p.amount < 0;
    // The account's own amount, in the currency of the period the purchase belongs to.
    const taken = p.paid != null && budget.rateFor(p)?.from;
    const small = [p.bankText, p.iban.replace(/(.{4})(?=.)/g, '$1 '), p.reference].filter(Boolean);
    raise(
      [
        h('h2', { id: 'sheet-title' }, p.name),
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
        small.length > 0 &&
          h(
            'p.id',
            small.map((line, i) => [i > 0 && h('br'), line]),
          ),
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
