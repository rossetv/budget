// Pages pushed in from the side: the profile, Settings and what they lead to.
{
  ('use strict');
  const { $, $$, h, vars, icons, wait, move, spring, POP, day, both, capital, periodOf, lookBacks } = kit;
  const { colour, face, shrink, api, words, choices, shake, explain, toast, rhythm, ordinal, WEEKDAYS } = kit;
  const { view, app, home, pill, sheet, me, when } = budget;

  const stack = [];
  const top = () => stack.at(-1);

  // ---- people, ways of paying and the rest of Settings, read ahead so that a page opens at once

  let house = null;
  let asked = null;
  function forgetHouse() {
    asked = null;
  }
  // A member gets the same shape, holding only themself.
  function askHouse() {
    if (asked) return asked;
    const mine = (asked = me().admin
      ? api('GET', '/api/settings')
      : api('GET', '/api/profile').then(({ person, ways }) => ({ people: [person], ways })));
    mine.then(
      (answer) => {
        if (asked !== mine) return;
        house = answer;
        freshen();
      },
      () => {
        if (asked === mine) asked = null;
      },
    );
    return mine;
  }

  // ---- the stack

  function place(p, x) {
    const f = 1 - x / app.clientWidth;
    p.el.style.transform = `translate3d(${x}px,0,0)`;
    p.under.style.transform = `translate3d(${-26 * f}%,0,0)`;
    p.veil.style.opacity = 0.34 * f;
    p.x = x;
  }

  function push(name, id) {
    budget.menu(false);
    const el = h('.screen.over', { tabindex: '-1' });
    const veil = h('.veil');
    const p = { name, id, el, veil, under: top()?.el || home, back: document.activeElement };
    if (p.back?.closest('.menu')) p.back = $('.me', p.back.closest('.acct'));
    sheet.before(veil, el);
    p.under.inert = true;
    pill.inert = true;
    stack.push(p);
    fill(p);
    place(p, app.clientWidth);
    p.stop = spring(p.x, 0, 0, (x) => place(p, x), null, 230);
    arrive(p);
    el.focus({ preventScroll: true });
  }
  function arrive(p) {
    $$('.in>*', p.el)
      .slice(1)
      .forEach((e, i) =>
        move(
          e,
          [
            { opacity: 0, translate: '26px 0' },
            { opacity: 1, translate: '0 0' },
          ],
          {
            duration: 620,
            delay: 70 + i * 28,
          },
        ),
      );
  }

  function pop(v = 0) {
    const p = stack.pop();
    if (!p) return;
    p.stop?.();
    p.el.inert = true;
    p.under.inert = false;
    if (!stack.length) pill.inert = false;
    const end = () => {
      p.el.remove();
      p.veil.remove();
      p.under.style.transform = '';
      // The button it was opened from may have been drawn again since.
      const back = p.back?.isConnected ? p.back : $(`[data-go="${p.name}/${p.id ?? ''}"]`, p.under);
      (back || p.under).focus({ preventScroll: true });
      dropPicture(p);
    };
    spring(p.x, app.clientWidth, v, (x) => place(p, x), end, 230);
  }

  // ---- what a page holds

  const page = (title, parts, action, back = 'Back') =>
    h(
      '.in',
      h('.lead', h('button.backto', { onclick: () => pop() }, icons.arrow(), back), action),
      h('h1', title),
      parts,
    );
  // The pages that Settings leads to say where they lead back to.
  const backTo = () => (stack.at(-2)?.name === 'settings' ? 'Settings' : 'Back');
  const saveButton = () =>
    h('button.btn.main.save', { form: 'save', disabled: true }, h('span', 'Save'), icons.tick());

  function fill(p) {
    if (!house) {
      const bones = [70, 52, 64].map((width) =>
        h(
          '.bones',
          vars(h('i.bone'), { width: '42px', height: '42px', 'border-radius': '50%' }),
          h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })),
        ),
      );
      p.el.replaceChildren(page(p.name === 'profile' ? 'Your profile' : 'Settings', bones));
      askHouse().catch((failure) => {
        const again = () => {
          fill(p);
          arrive(p);
        };
        const body = h(
          '.none',
          h('h3', 'This didn’t load'),
          words(failure),
          h('button.btn', { onclick: again }, h('span', 'Try again')),
        );
        p.el.replaceChildren(page(p.name === 'profile' ? 'Your profile' : 'Settings', body));
      });
      p.waits = true;
      return;
    }
    p.waits = false;
    p.el.replaceChildren(VIEWS[p.name](p));
  }

  // A newer answer is drawn where nobody is typing or choosing.
  function freshen() {
    for (const p of stack) {
      if (p.waits) {
        fill(p);
        arrive(p);
      } else if (p.name === 'settings') {
        const { scrollTop } = p.el;
        const focused = p.el.contains(document.activeElement) && document.activeElement.dataset.go;
        fill(p);
        p.el.scrollTop = scrollTop;
        if (focused) $(`[data-go="${focused}"]`, p.el)?.focus({ preventScroll: true });
      }
    }
  }

  // ---- ways of paying

  const isCard = (way) => way.kind === 'card';
  const keyOf = (way) => `${way.kind}/${way.last4}`;
  const ownedBy = (id) => house.ways.filter((way) => way.person === id);
  function nameOf(way) {
    if (way.kind === 'debit') return 'Direct debits';
    if (way.kind === 'transfer') return 'Bank transfers';
    if (way.kind === 'other') return 'Everything else';
    return `${way.network ? capital(way.network) : 'Card'} ${way.last4}`;
  }

  function waysOf(id) {
    const ways = ownedBy(id);
    const cards = ways.filter(isCard).map((way) => way.last4);
    const others = ways.filter((way) => !isCard(way)).map((way) => nameOf(way).toLowerCase());
    const list = !cards.length
      ? others
      : [
          cards.length > 2
            ? `${cards.length} cards`
            : `${cards.length > 1 ? 'Cards' : 'Card'} ending ${both(cards)}`,
          ...others,
        ];
    return capital(both(list)) || 'No cards yet';
  }

  // A small drawing of the card, in its owner's colour.
  function mini(way, person, isLarge) {
    const mark = () => {
      if (way.kind === 'debit') return icons.calendar();
      if (way.kind === 'transfer') return icons.exchange();
      if (way.kind === 'other') return icons.more();
      if (isLarge) return icons.chip();
      if (way.network === 'mastercard') return icons.mastercard();
      return way.network === 'visa' ? h('em', 'VISA') : icons.chip();
    };
    return h(
      `span.mini.${colour(person)}${isLarge ? '.large' : ''}`,
      { 'aria-hidden': 'true' },
      mark(),
      isLarge && h('b', way.last4),
    );
  }

  // Each way of paying has one owner. A tick gives it to this person; taking the tick away gives it back,
  // or to the admin, or from the admin to the only other person.
  function picker(p, who) {
    const { draft } = p;
    const admin = house.people.find((person) => person.admin);
    const members = house.people.filter((person) => !person.admin);
    const person = (id) => house.people.find((one) => one.id === id) || admin;
    const instead = (way) =>
      way.person !== who.id
        ? person(way.person)
        : !who.admin
          ? admin
          : members.length === 1
            ? members[0]
            : null;

    const usual = who.admin ? (members.length === 1 ? members[0] : null) : admin;
    const about = usual
      ? `What ${who.admin || members.length === 1 ? 'isn’t' : 'nobody has'} ticked is ${usual.name}’s. `
      : members.length
        ? 'To give one away, tick it on that person’s page. '
        : '';

    function row(way) {
      const other = instead(way);
      const key = keyOf(way);
      const isOn = draft.owners.get(key) === who.id;
      const input = h('input', { type: 'checkbox', checked: isOn, disabled: !other });
      const card = h('span.holder', mini(way, isOn ? who : other));
      input.addEventListener('change', () => {
        const owner = input.checked ? who : other;
        draft.owners.set(key, owner.id);
        card.replaceChildren(mini(way, owner));
        move(
          card,
          [
            { transform: 'none' },
            { transform: 'scale(1.08) rotate(-2deg)', offset: 0.3 },
            { transform: 'none' },
          ],
          {
            duration: 450,
          },
        );
        p.changed();
      });
      return h(
        `label.way${other ? '' : '.off'}`,
        { 'data-way': key },
        input,
        card,
        h(
          'span.t',
          h('b', nameOf(way)),
          h('span.hint', way.lastUsed ? `Last used ${shortDay(way.lastUsed)}` : 'Not used yet'),
        ),
        h('span.pickme', other && face(other), h('i', icons.tick())),
      );
    }

    for (const way of house.ways) draft.owners.set(keyOf(way), way.person);
    const ways = [...house.ways].sort(
      (a, b) => isCard(b) - isCard(a) || (b.person === who.id) - (a.person === who.id),
    );
    const list = h('.ways', ways.map(row));
    if (!who.admin) list.append(newCard());

    // A card can be given before it has ever been used.
    function newCard() {
      const digits = h('input.digits', {
        type: 'text',
        inputmode: 'numeric',
        maxlength: 4,
        autocomplete: 'off',
        placeholder: '0000',
        'aria-label': 'Last four digits of a card to add',
      });
      const last = h(
        '.way.new',
        mini({ kind: 'card' }, who),
        h('span.t', h('b', 'Add a card'), h('span.hint', 'By its last four digits')),
        digits,
      );
      digits.addEventListener('input', () => {
        digits.value = digits.value.replace(/\D/g, '');
        if (digits.value.length < 4) return;
        const way = { kind: 'card', last4: digits.value, network: '', lastUsed: '', person: admin.id };
        digits.value = '';
        let there = $(`[data-way="${keyOf(way)}"]`, list);
        if (!there) {
          draft.owners.set(keyOf(way), way.person);
          draft.added.push(way);
          there = row(way);
          last.before(there);
          move(
            there,
            [
              { opacity: 0, transform: 'scale(.92)' },
              { opacity: 1, transform: 'none' },
            ],
            { duration: 500 },
          );
        }
        const input = $('input', there);
        if (!input.checked) input.click();
      });
      // Enter in this field means the digits, not the whole page.
      digits.addEventListener('keydown', (e) => e.key === 'Enter' && e.preventDefault());
      return last;
    }

    return h(
      '.field',
      h('b', 'Pays with'),
      h('span.hint', `${about}A new card shows up here after its first purchase.`),
      list,
    );
  }

  // What a member sees of their own.
  function ownWays(who) {
    const ways = ownedBy(who.id);
    const cards = ways.filter(isCard);
    return [
      h(
        '.row',
        h(
          'span.t',
          h('b', cards.length > 1 ? 'Cards' : 'Card'),
          h('span.hint', cards.length ? `Ending ${both(cards.map((way) => way.last4))}` : 'No cards yet'),
        ),
        cards.length > 0 &&
          h(
            `span.hand${cards.length > 1 ? '.many' : ''}`,
            cards.map((way) => mini(way, who, true)),
          ),
      ),
      ways
        .filter((way) => !isCard(way))
        .map((way) => h('.row', h('span.t', h('b', nameOf(way))), mini(way, who))),
    ];
  }

  // ---- one person

  // One of a few, as a list, or in a row with across.
  function segments(name, options, chosen, onpick, label, across) {
    const box = h(
      `.seg${across ? '' : '.col'}`,
      { role: 'radiogroup', 'aria-label': label },
      options.map(([value, label], i) =>
        h(
          'label',
          h('input', {
            type: 'radio',
            name,
            value,
            checked: value === chosen,
            onchange: () => {
              vars(box, { '--i': i });
              onpick(value);
            },
          }),
          h('span', label),
          !across && icons.tick(),
        ),
      ),
    );
    return vars(box, { '--n': options.length, '--i': options.findIndex(([value]) => value === chosen) });
  }

  function faceParts(p, who) {
    const { draft } = p;
    const picture = draft.picture === undefined ? who.picture : draft.picture?.address;
    const file = h('input', {
      type: 'file',
      accept: 'image/*',
      hidden: true,
      onchange: (e) => pick(p, who, e.target),
    });
    return [
      h(
        'button.face',
        {
          type: 'button',
          'aria-label': picture ? 'Change picture' : 'Add a picture',
          onclick: () => file.click(),
        },
        face(who, 'huge', picture),
        h('span.halo'),
        h('span.cam', icons.camera()),
      ),
      picture &&
        h('button.quiet', { type: 'button', onclick: () => newFace(p, who, null) }, 'Remove picture'),
      file,
    ];
  }

  async function pick(p, who, input) {
    const [file] = input.files;
    if (!file) return;
    try {
      const blob = await shrink(file);
      newFace(p, who, { blob, address: URL.createObjectURL(blob) });
    } catch (failure) {
      toast(words(failure));
    } finally {
      input.value = '';
    }
  }

  function dropPicture(p) {
    if (p.draft?.picture) URL.revokeObjectURL(p.draft.picture.address);
  }

  function newFace(p, who, picture) {
    const box = $('.pic', p.el);
    const hadFocus = box.contains(document.activeElement);
    const was = $('.av', box);
    dropPicture(p);
    // Removing a picture that was never saved leaves things as they were.
    p.draft.picture = picture || (who.picture ? null : undefined);
    box.replaceChildren(...faceParts(p, who).filter(Boolean));
    const button = $('.face', box);
    const now = $('.av', button);
    vars(was, { position: 'absolute', inset: 0 });
    button.prepend(was);
    move(was, [{ opacity: 1 }, { opacity: 0 }], { duration: 260, fill: 'both' }).onfinish = () =>
      was.remove();
    move(
      now,
      [
        { transform: 'scale(.7)', opacity: 0 },
        { transform: 'none', opacity: 1 },
      ],
      { duration: 700, easing: POP },
    );
    if (picture) {
      move(
        $('.halo', box),
        [
          { opacity: 0.9, transform: 'scale(1)' },
          { opacity: 0, transform: 'scale(1.45)' },
        ],
        {
          duration: 800,
          easing: 'ease-out',
          delay: 120,
        },
      );
    }
    if (hadFocus) button.focus({ preventScroll: true });
    p.changed();
  }

  // self: the profile of the person signed in. Otherwise the admin's page about someone, from Settings.
  function person(p, who, self) {
    const isAdmin = me().admin;
    const canMove = !self && !who.admin;
    p.draft = { picture: undefined, owners: new Map(), added: [] };
    const name = h('input', {
      type: 'text',
      id: 'name',
      name: 'name',
      maxlength: 30,
      autocomplete: 'off',
      value: who.name,
    });
    const email = h('input', {
      type: 'email',
      name: 'email',
      value: who.email,
      autocomplete: 'off',
      autocapitalize: 'off',
      spellcheck: 'false',
    });

    // Only what differs from what the server has.
    const change = () => {
      const all = {};
      if (name.value.trim() !== who.name) all.name = name.value.trim();
      if (canMove && email.value.trim().toLowerCase() !== who.email) all.email = email.value.trim();
      const lookBack = form.elements.lookBack?.value;
      if (lookBack && lookBack !== who.lookBack) all.lookBack = lookBack;
      const pays = [...house.ways, ...p.draft.added]
        .filter((way) => p.draft.owners.has(keyOf(way)) && p.draft.owners.get(keyOf(way)) !== way.person)
        .map((way) => ({ kind: way.kind, last4: way.last4, person: p.draft.owners.get(keyOf(way)) }));
      if (pays.length) all.pays = pays;
      return all;
    };
    const act = saveButton();
    p.changed = () => marks(form, act, p.draft.picture !== undefined || Object.keys(change()).length > 0);

    const form = saving(p, act, {
      check: () => {
        if (!name.value.trim()) shake(name);
        return !!name.value.trim();
      },
      save: async () => {
        const all = change();
        if (Object.keys(all).length) {
          await api('PATCH', `/api/people/${who.id}`, all);
          // If the picture fails now, only the picture is left to save.
          for (const way of all.pays || []) {
            const known = [...house.ways, ...p.draft.added].find((one) => keyOf(one) === keyOf(way));
            known.person = way.person;
          }
          delete all.pays;
          Object.assign(who, all, all.email && { email: all.email.toLowerCase() });
        }
        const { picture } = p.draft;
        const path = `/api/people/${who.id}/picture`;
        if (picture) await api('PUT', path, picture.blob);
        else if (picture === null) await api('DELETE', path);
      },
    });
    form.append(
      ...[
        h('.row', h('label.t', { for: 'name' }, h('b', 'Name')), name),
        canMove &&
          kit.field('Email address', email, 'A new address must be allowed in Cloudflare Access too'),
        !self && who.admin && h('.row', h('span.t', h('b', 'Email address'), h('span.hint.any', who.email))),
        isAdmin ? picker(p, who) : ownWays(who),
        !self &&
          h(
            '.field',
            h('b', 'Can look back'),
            h('span.hint', periodOf(length()).hidden),
            segments('lookBack', lookBacks(length()), who.lookBack, p.changed, 'Can look back'),
          ),
      ]
        .flat(2)
        .filter(Boolean),
    );
    return page(
      self ? 'Your profile' : who.name,
      [
        h('.pic', faceParts(p, who)),
        form,
        canMove && h('button.quiet.leave', { onclick: () => remove(who) }, `Remove ${who.name}`),
      ],
      act,
    );
  }

  function remove(who) {
    budget.ask({
      heading: `Remove ${who.name}?`,
      body: `${who.name} can’t open this page any more, and what they paid with becomes yours.`,
      yes: `Remove ${who.name}`,
      no: `Keep ${who.name}`,
      act: async () => {
        await api('DELETE', `/api/people/${who.id}`);
        await readAgain();
        setTimeout(pop, 420);
      },
    });
  }

  // ---- saving

  function marks(form, button, isChanged) {
    button.disabled = !isChanged;
    form.toggleAttribute('data-changed', isChanged);
  }

  // After a change the page reads again what it shows, under the page that is about to leave.
  function readAgain() {
    forgetHouse();
    const all = Promise.allSettled([budget.reread(), askHouse()]);
    return Promise.race([all, wait(1500)]);
  }

  // The form behind a Save button at the top. What was typed stays until the server has it.
  function saving(p, button, { check = () => true, save }) {
    const form = h('form', { id: 'save', novalidate: true, oninput: () => p.changed() });
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (button.disabled || !check()) return;
      const focused = document.activeElement;
      button.disabled = true;
      p.el.firstElementChild.inert = true;
      try {
        await save();
      } catch (failure) {
        p.el.firstElementChild.inert = false;
        p.changed();
        focused?.focus({ preventScroll: true });
        explain(failure, form);
        return;
      }
      form.removeAttribute('data-changed');
      button.classList.add('done');
      await Promise.all([readAgain(), wait(620)]);
      if (top() === p) pop();
    });
    return form;
  }

  // ---- Settings

  // The length of the budget's period, which the words for looking back follow.
  const length = () => house.budget?.every || view.page.period?.every || 'week';

  const yearOf = (date) => (date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' });
  const shortDay = (date) => day(date, { day: 'numeric', month: 'short', ...yearOf(date) });
  const longDay = (date) => day(date, { day: 'numeric', month: 'long', ...yearOf(date) });

  function canSee(lookBack) {
    if (lookBack === 'all') return 'Can look back at everything';
    if (lookBack === 'period') return periodOf(length()).seesOnly;
    return `Can look back ${lookBacks(length()).find(([value]) => value === lookBack)?.[1] || ''}`;
  }

  function goRow(name, id, start, title, hints) {
    return h(
      'button.row',
      { 'data-go': `${name}/${id ?? ''}`, onclick: () => push(name, id) },
      start,
      h(
        'span.t',
        h('b', title),
        hints.length > 0 &&
          h(
            'span.hint',
            hints.map((hint, i) => [i > 0 && h('br'), hint]),
          ),
      ),
      icons.arrow(),
    );
  }

  // An amount of the budget, without decimals when it has none.
  function sum(amount, currency = house.budget.currency) {
    if (!currency.code) return (amount / 10 ** currency.decimals).toLocaleString('en-IE');
    return kit.cash(amount, currency, amount % 10 ** currency.decimals === 0);
  }
  const inUse = () => house.budget.transfers.find((one) => one.inUse);
  // Every payment found comes from outside, so nothing is the budget until the admin picks one.
  const mustPick = () => house.budget.transfers.length > 0 && !house.budget.transfers.some((one) => one.own);

  function budgetTitle() {
    const { matched, amount, looked } = house.budget;
    if (amount !== null) return `${sum(amount)} ${rhythm(house.budget)}`;
    if (!matched) return 'Not set';
    if (mustPick()) return 'Not chosen yet';
    return looked ? 'No regular transfer found yet' : 'Looking for a regular transfer';
  }

  const tile = (name) =>
    h('span.tile', { 'aria-hidden': 'true' }, ([...name.trim()][0] || '?').toUpperCase());

  function bankHints({ connected, accessEnds, accounts }) {
    const n = accounts.filter((account) => account.counts).length;
    const counting = n ? `${n} ${n === 1 ? 'account counts' : 'accounts count'}` : 'No account counts';
    if (!connected) return [counting, accessEnds ? 'Needs reconnecting' : 'Not approved yet'];
    return [counting, `Access until ${longDay(accessEnds)}`];
  }

  function settings() {
    const { banks, people, timeZone, budget: wanted } = house;
    const add = goRow('add', null, h('span.av.plus', icons.plus()), 'Add a person', []);
    add.classList.add('add');
    const another = goRow('connect', null, h('span.av.plus', icons.plus()), 'Connect another bank', []);
    another.classList.add('add');
    return page('Settings', [
      h('h2.sec.one', 'Budget'),
      h(
        'div',
        goRow('budget', null, null, budgetTitle(), [
          wanted.matched ? 'Matched automatically' : 'Set by hand',
        ]),
      ),
      h('h2.sec', 'People'),
      h(
        'div',
        people.map((who) =>
          goRow('person', who.id, face(who), who.name, [waysOf(who.id), canSee(who.lookBack)]),
        ),
        add,
      ),
      h('h2.sec', 'Banks'),
      h(
        'div',
        banks.map((bank) => goRow('bank', bank.id, tile(bank.name), bank.name, bankHints(bank))),
        another,
      ),
      h('h2.sec', 'Time'),
      h('div', goRow('zone', null, null, 'Time zone', [place_(timeZone)])),
    ]);
  }

  const place_ = (zone) => zone.replaceAll('_', ' ');

  // A page with one list to pick from.
  function pickPage(p, { title, hint, name, items, chosen, above }) {
    const act = saveButton();
    const form = saving(p, act, {
      save: () => api('PATCH', '/api/settings', { [name]: form.elements[name].value }),
    });
    p.changed = () => marks(form, act, form.elements[name].value !== chosen);
    form.append(...[above, choices(name, items, chosen)].filter(Boolean));
    return page(title, [h('p.hint.under', hint), form], act);
  }

  // ---- the budget: matched with a regular transfer, or set by hand

  function budgetPage(p) {
    const now = house.budget;
    const { currency } = now;
    // The transfer in use, or the one the app would follow once matching is on again.
    const usual = (inUse() || now.transfers.find((one) => one.choice))?.id || '';
    const draft = {
      matched: now.matched,
      pick: usual,
      amount: now.amount,
      every: now.every,
      day: now.day,
    };
    const act = saveButton();
    const change = () => ({
      matched: draft.matched,
      pick: draft.matched ? pickOf(draft.pick) : '',
      amount: draft.matched ? 0 : draft.amount || 0,
      every: draft.every,
      day: draft.every === 'day' ? 0 : draft.day,
    });
    // Accepting the app's own choice is no pick: it goes on following that transfer.
    const pickOf = (id) => (now.transfers.find((one) => one.id === id)?.choice ? '' : id);
    const isChanged = () =>
      draft.matched !== now.matched ||
      (draft.matched
        ? draft.pick !== usual
        : draft.amount !== now.amount || draft.every !== now.every || draft.day !== now.day);

    const form = saving(p, act, {
      check: () => {
        if (draft.matched || draft.amount > 0) return true;
        explain(new kit.Failure('bad-request', 'amount'), form);
        return false;
      },
      save: () => api('PUT', '/api/budget', change()),
    });
    const note = h('.note', { hidden: true, 'aria-live': 'polite' });
    p.changed = () => {
      marks(form, act, isChanged());
      preview();
    };

    // What the change would do, from the server, as it alone works out the period that holds today.
    let asked = 0;
    let timer;
    function preview() {
      clearTimeout(timer);
      const mine = ++asked;
      if (!isChanged() || (!draft.matched && !(draft.amount > 0))) {
        note.hidden = true;
        return;
      }
      timer = setTimeout(async () => {
        try {
          const { from } = await api('POST', '/api/budget/preview', change());
          if (mine !== asked) return;
          const before = `The ${periodOf(view.page.period?.every).units} before`;
          note.textContent = from
            ? `Counts from ${longDay(from)}. ${before} keep the budget they had.`
            : 'Counts for everything stored so far.';
          if (note.hidden) {
            note.hidden = false;
            move(note, [
              { opacity: 0, transform: 'translateY(8px)' },
              { opacity: 1, transform: 'none' },
            ]);
          }
        } catch {
          if (mine === asked) note.hidden = true;
        }
      }, 250);
    }

    const toggle = h('input.switch', {
      type: 'checkbox',
      role: 'switch',
      id: 'matched',
      checked: draft.matched,
    });
    toggle.addEventListener('change', () => {
      draft.matched = toggle.checked;
      // Set by hand, the fields start from what was matched.
      if (!draft.matched && draft.amount === null) draft.amount = inUse()?.amount ?? null;
      swap();
      p.changed();
    });
    const part = h('div');
    function swap(still) {
      part.replaceChildren(...(draft.matched ? matchedParts() : handParts()));
      if (still) return;
      [...part.children].forEach((el, i) =>
        move(
          el,
          [
            { opacity: 0, translate: '0 14px' },
            { opacity: 1, translate: '0 0' },
          ],
          { duration: 520, delay: i * 45 },
        ),
      );
    }

    // The transfer that is the budget, or would be once saved.
    function found() {
      const shown = now.transfers.find((one) => one.id === draft.pick);
      return shown
        ? h(
            '.found',
            h('b', sum(shown.amount, currency)),
            h('span', [rhythm(shown), shown.from && `, from ${shown.from}`]),
            h(
              'small',
              `Last arrived on ${day(shown.last, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(shown.last) })}`,
            ),
          )
        : mustPick()
          ? h(
              '.found',
              h('b', 'Pick one'),
              h('span', 'Only payments from outside come regularly'),
              h(
                'small',
                'Nothing is the budget until you pick the one that is. You can also set it by hand.',
              ),
            )
          : h(
              '.found',
              h('b', now.looked ? 'None yet' : 'Looking'),
              h(
                'span',
                now.looked ? 'No regular transfer has been found' : 'The accounts are still being read',
              ),
              h(
                'small',
                'Until one is found, the whole balance is Extra. You can also set the budget by hand.',
              ),
            );
    }

    function matchedParts() {
      const several = now.transfers.length > 1 || mustPick();
      return [
        found(),
        several && h('h2.sec', 'Regular transfers found'),
        several &&
          choices(
            'pick',
            now.transfers.map((one) => ({
              value: one.id,
              title: `${sum(one.amount, currency)} ${rhythm(one)}`,
              hint: `${one.from ? `From ${one.from}` : one.own ? 'From one of your accounts' : 'From outside'}${one.choice ? ', the app’s choice' : ''}`,
            })),
            draft.pick,
          ),
        several && h('p.hint.after', 'If its amount changes, the budget follows.'),
        note,
      ];
    }

    function handParts() {
      const symbol =
        currency.code &&
        new Intl.NumberFormat('en-IE', {
          style: 'currency',
          currency: currency.code,
          currencyDisplay: 'narrowSymbol',
        })
          .formatToParts(0)
          .find((part) => part.type === 'currency')?.value;
      const amount = h('input', {
        type: 'text',
        name: 'amount',
        inputmode: currency.decimals ? 'decimal' : 'numeric',
        autocomplete: 'off',
        'aria-label': 'Amount',
        value: draft.amount ? (draft.amount / 10 ** currency.decimals).toLocaleString('en-IE') : '',
      });
      amount.addEventListener('input', () => {
        const typed = amount.value.replace(/[\s,]/g, '');
        const digits = currency.decimals ? `(\\.\\d{0,${currency.decimals}})?` : '';
        draft.amount = new RegExp(`^\\d+${digits}$`).test(typed)
          ? Math.round(parseFloat(typed) * 10 ** currency.decimals)
          : 0;
      });
      const starts = h('div');
      const startsOn = () => {
        if (draft.every === 'day') return starts.replaceChildren();
        const isMonth = draft.every === 'month';
        const days = isMonth
          ? Array.from({ length: 31 }, (_, i) => [String(i + 1), `The ${ordinal(i + 1)}`])
          : WEEKDAYS.map((name, i) => [String(i + 1), name]);
        const control = kit.select(
          {
            name: 'day',
            onchange: (e) => {
              draft.day = +e.target.value;
              p.changed();
            },
          },
          days,
          String(draft.day),
        );
        starts.replaceChildren(
          kit.field('Starts on', control, isMonth && 'In a shorter month, its last day'),
        );
      };
      startsOn();
      const often = segments(
        'every',
        [
          ['day', 'Daily'],
          ['week', 'Weekly'],
          ['month', 'Monthly'],
        ],
        draft.every,
        (every) => {
          draft.every = every;
          if (every === 'day') draft.day = 0;
          else if (!draft.day || (every === 'week' && draft.day > 7)) draft.day = 1;
          startsOn();
          move(starts, [{ opacity: 0 }, { opacity: 1 }], { duration: 300 });
          p.changed();
        },
        'How often',
        true,
      );
      return [
        kit.field(
          'Amount',
          vars(h('span.money', symbol && h('span.unit', { 'aria-hidden': 'true' }, symbol), amount), {
            '--unit': symbol ? symbol.length : 0,
          }),
        ),
        h('.field', h('b', 'How often'), often),
        starts,
        note,
      ];
    }

    form.addEventListener('change', (e) => {
      if (e.target.name !== 'pick') return;
      draft.pick = e.target.value;
      const card = found();
      $('.found', part).replaceWith(card);
      move(
        card,
        [
          { opacity: 0.4, scale: 0.97 },
          { opacity: 1, scale: 1 },
        ],
        { duration: 420, easing: POP },
      );
      p.changed();
    });
    form.append(
      h(
        '.row',
        h(
          'label.t',
          { for: 'matched' },
          h('b', 'Match automatically'),
          h('span.hint', 'Finds the regular transfer into the accounts that count'),
        ),
        toggle,
      ),
      part,
    );
    swap(true);
    return page('Budget', form, act, backTo());
  }

  // ---- one bank: which of its accounts count, its access, and disconnecting it

  const KINDS = { current: 'Current account', savings: 'Savings' };

  function bankPage(p) {
    const bank = house.banks.find((one) => one.id === p.id);
    if (!bank) return page('Bank', h('.none', h('h3', 'This bank is no longer connected')));
    // What counts at the other banks stays as it is.
    const elsewhere = house.banks
      .filter((one) => one !== bank)
      .flatMap((one) => one.accounts)
      .filter((account) => account.counts);
    const theirs = elsewhere[0]?.currency;
    const act = saveButton();
    const ticked = () => $$('input[name=account]:checked', form).map((input) => input.value);
    const was = bank.accounts.filter((account) => account.counts).map((account) => account.id);
    const form = saving(p, act, {
      save: () => api('PUT', '/api/accounts', { accounts: [...elsewhere.map((one) => one.id), ...ticked()] }),
    });
    p.changed = () => marks(form, act, ticked().sort().join() !== [...was].sort().join());

    function why(account) {
      if (!account.currency) return 'In several currencies, so it can’t count';
      if (account.state !== 'open') return 'Can’t be read';
      if (theirs && account.currency !== theirs)
        return `In ${account.currency}, and the others count in ${theirs}`;
      return '';
    }
    const rows = bank.accounts.map((account) => {
      const reason = why(account);
      const kind = KINDS[account.kind] || 'Account';
      const off = !!reason && !account.counts;
      return h(
        `label.way.plain${off ? '.off' : ''}`,
        h('input', {
          type: 'checkbox',
          name: 'account',
          value: account.id,
          checked: account.counts,
          disabled: off,
        }),
        h(
          'span.t',
          h('b', account.name || kind),
          h('span.hint', reason || (account.ending ? `${kind} ending ${account.ending}` : kind)),
        ),
        h('span.tickbox.square', icons.tick()),
      );
    });
    form.append(h('.ways', rows));

    const access = bank.connected
      ? `Access lasts until ${longDay(bank.accessEnds)}, then you approve it again`
      : bank.accessEnds
        ? 'Access has run out'
        : 'Not approved yet';
    return page(
      bank.name,
      [
        h(
          'p.hint.under',
          'Ticked accounts count together, as one balance and one list of purchases. The others are never shown.',
        ),
        form,
        h('h2.sec', 'Access'),
        h(
          '.row',
          h(`i.dot${bank.connected ? '' : '.off'}`),
          h(
            'span.t',
            h('b', bank.connected ? 'Connected' : 'Not connected'),
            h('span.hint', bank.updated ? [`Last update ${when(bank.updated)}`, h('br'), access] : access),
          ),
          h(
            'button.btn',
            { onclick: (e) => budget.connect(e.currentTarget, { connection: bank.id }) },
            h('span', bank.accessEnds ? 'Reconnect' : 'Connect'),
          ),
        ),
        h('button.quiet.leave', { onclick: () => disconnect(bank) }, `Disconnect ${bank.name}`),
      ],
      act,
      backTo(),
    );
  }

  function disconnect(bank) {
    const periods = periodOf(view.page.period?.every).units;
    budget.ask({
      heading: `Disconnect ${bank.name}?`,
      body: `The app stops reading ${bank.name} and deletes what it stored from its accounts. Their purchases leave earlier ${periods} too, so what those show as spent falls. What was recognised as your own transfers or top-ups stays so. ${bank.name} may not give older entries again, and the copies on the server keep them for about two weeks.`,
      yes: `Disconnect ${bank.name}`,
      no: 'Keep it',
      act: async () => {
        await api('DELETE', `/api/banks/${bank.id}`);
        await readAgain();
        setTimeout(pop, 420);
      },
    });
  }

  // ---- another bank, chosen from Enable Banking's list for a country

  function connectPage() {
    const known = house.banks.at(-1)?.country || new Intl.Locale(navigator.language).maximize().region || '';
    const countries = h('span');
    const search = h('input.search', {
      type: 'text',
      placeholder: 'Search banks',
      autocomplete: 'off',
      'aria-label': 'Search banks',
      oninput: () => {
        const wanted = search.value.trim().toLowerCase();
        for (const row of $$('.way', list)) row.hidden = !row.textContent.toLowerCase().includes(wanted);
      },
      onkeydown: (e) => e.key === 'Enter' && e.preventDefault(),
    });
    const list = h('div');
    const go = h('button.btn.main.wide', { type: 'submit', disabled: true }, h('span', 'Choose a bank'));
    const form = h('form', { novalidate: true }, countries, search, list, go);
    const named = new Intl.DisplayNames(['en-IE'], { type: 'region' });
    let country = known;

    async function load(wanted) {
      country = wanted;
      go.disabled = true;
      go.firstChild.textContent = 'Choose a bank';
      list.replaceChildren(
        ...[60, 44, 52].map((width) =>
          h(
            '.bones',
            vars(h('i.bone'), { width: '42px', height: '42px', 'border-radius': '12px' }),
            h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })),
          ),
        ),
      );
      try {
        const answer = await api('GET', `/api/banks?country=${encodeURIComponent(wanted)}`);
        if (wanted !== country) return;
        if (!answer.countries.includes(wanted) && answer.countries.length) return load(answer.countries[0]);
        countries.replaceChildren(
          kit.field(
            'Country',
            kit.select(
              { name: 'country', onchange: (e) => load(e.target.value) },
              answer.countries.map((code) => [code, named.of(code)]).sort((a, b) => a[1].localeCompare(b[1])),
              wanted,
            ),
          ),
        );
        list.replaceChildren(
          answer.banks.length
            ? choices(
                'bank',
                answer.banks.map((one) => ({
                  value: one.name,
                  title: one.name,
                  hint: `Access lasts up to ${one.days} days`,
                  lead: tile(one.name),
                })),
              )
            : h('.none', h('h3', 'No banks here'), 'Enable Banking lists none for this country.'),
        );
        $$('.way', list).forEach((row, i) =>
          move(
            row,
            [
              { opacity: 0, translate: '0 10px' },
              { opacity: 1, translate: '0 0' },
            ],
            {
              duration: 460,
              delay: i * 30,
            },
          ),
        );
      } catch (failure) {
        if (wanted !== country) return;
        list.replaceChildren(
          h(
            '.none',
            h('h3', 'The banks didn’t load'),
            words(failure),
            h('button.btn', { type: 'button', onclick: () => load(country) }, h('span', 'Try again')),
          ),
        );
      }
    }
    form.addEventListener('change', (e) => {
      if (e.target.name !== 'bank') return;
      go.disabled = false;
      go.firstChild.textContent = `Go to ${e.target.value}`;
    });
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      const name = form.elements.bank?.value;
      if (name) budget.connect(go, { country, name });
    });
    load(known);
    return page(
      house.banks.length ? 'Connect another bank' : 'Connect a bank',
      [h('p.hint.under', 'The app can read it. It can never move money.'), form],
      null,
      backTo(),
    );
  }

  function zone(p) {
    const now = house.timeZone;
    const zones = [now, ...kit.timeZones(now).filter((one) => one !== now)];
    const search = h('input.search', {
      type: 'text',
      placeholder: 'Search cities',
      autocomplete: 'off',
      'aria-label': 'Search cities',
      oninput: (e) => {
        e.stopPropagation();
        const wanted = search.value.trim().toLowerCase();
        for (const row of $$('.way', p.el)) row.hidden = !row.textContent.toLowerCase().includes(wanted);
      },
      onkeydown: (e) => e.key === 'Enter' && e.preventDefault(),
    });
    return pickPage(p, {
      title: 'Time zone',
      hint: periodOf(length()).begins,
      name: 'timeZone',
      chosen: now,
      items: zones.map((one) => ({ value: one, title: place_(one) })),
      above: search,
    });
  }

  function add(p) {
    const form = kit.personForm(async (body) => {
      await api('POST', '/api/people', body);
      Promise.all([readAgain(), wait(700)]).then(() => top() === p && pop());
    }, length());
    return page('Add a person', form);
  }

  const VIEWS = {
    profile: (p) =>
      person(
        p,
        house.people.find((one) => one.id === view.page.me),
        true,
      ),
    person: (p) =>
      person(
        p,
        house.people.find((one) => one.id === p.id),
      ),
    settings,
    budget: budgetPage,
    bank: bankPage,
    connect: connectPage,
    zone,
    add,
  };

  Object.assign(budget, { stack, push, pop, place, askHouse, forgetHouse });
}
