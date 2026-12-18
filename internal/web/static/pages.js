// Pages pushed in from the side: the profile, Settings and what they lead to.
{
  ('use strict');
  const { $, $$, h, vars, icons, wait, move, spring, POP, day, both, capital } = kit;
  const { WEEK, LOOK_BACK, colour, face, shrink, api, words, choices, shake, explain, toast } = kit;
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

  const page = (title, parts, action) =>
    h(
      '.in',
      h('.lead', h('button.backto', { onclick: () => pop() }, icons.arrow(), 'Back'), action),
      h('h1', title),
      parts,
    );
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

  function segments(name, options, chosen, onpick) {
    const box = h(
      '.seg.col',
      { role: 'radiogroup', 'aria-label': 'Can look back' },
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
              onpick();
            },
          }),
          h('span', label),
          icons.tick(),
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
          kit.field('Google address', email, 'A new address must be allowed in Cloudflare Access too'),
        !self && who.admin && h('.row', h('span.t', h('b', 'Google address'), h('span.hint.any', who.email))),
        isAdmin ? picker(p, who) : ownWays(who),
        !self &&
          h(
            '.field',
            h('b', 'Can look back'),
            h('span.hint', WEEK.hidden),
            segments('lookBack', LOOK_BACK, who.lookBack, p.changed),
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

  function shortDay(date) {
    const year = date.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    return day(date, { day: 'numeric', month: 'short', ...year });
  }

  function canSee(lookBack) {
    if (lookBack === 'all') return 'Can look back at everything';
    if (lookBack === 'week') return WEEK.seesOnly;
    return `Can look back ${LOOK_BACK.find(([value]) => value === lookBack)[1]}`;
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

  function bankHint({ connected, accessEnds, updated }) {
    if (!connected) return accessEnds ? 'Access has run out' : 'Not approved yet';
    const year = accessEnds.slice(0, 4) === view.page.today.slice(0, 4) ? {} : { year: 'numeric' };
    const until = `Access lasts until ${day(accessEnds, { day: 'numeric', month: 'long', ...year })}, then you approve it again`;
    return updated ? `Last update ${when(updated)}. ${until}` : until;
  }

  const accountName = ({ name, ending }) => (ending ? `${name}, ending ${ending}` : name);

  function settings() {
    const { bank, accounts, people, timeZone } = house;
    const shown = accounts.find((account) => account.shown);
    const canChoose = accounts.length > 1;
    const add = goRow('add', null, h('span.av.plus', icons.plus()), 'Add a person', []);
    add.classList.add('add');
    return page('Settings', [
      h('h2.sec.one', 'People'),
      h(
        'div',
        people.map((who) =>
          goRow('person', who.id, face(who), who.name, [waysOf(who.id), canSee(who.lookBack)]),
        ),
        add,
      ),
      h('h2.sec', bank.name || 'The bank'),
      h(
        'div',
        h(
          '.row',
          h(`i.dot${bank.connected ? '' : '.off'}`),
          h('span.t', h('b', bank.connected ? 'Connected' : 'Not connected'), h('span.hint', bankHint(bank))),
          h('button.btn', { onclick: budget.connect }, h('span', bank.accessEnds ? 'Reconnect' : 'Connect')),
        ),
        canChoose
          ? goRow('account', null, null, 'Account shown', [shown ? accountName(shown) : 'None yet'])
          : shown && h('.row', h('span.t', h('b', 'Account shown'), h('span.hint', accountName(shown)))),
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

  function account(p) {
    return pickPage(p, {
      title: 'Account shown',
      hint: 'Its balance is the amount everyone sees',
      name: 'account',
      chosen: house.accounts.find((one) => one.shown)?.id ?? '',
      items: house.accounts.map((one) => ({
        value: one.id,
        title: one.name,
        off: one.currency !== 'EUR',
        hint:
          one.currency !== 'EUR'
            ? 'Only accounts in euro can be shown'
            : one.ending && `Ending ${one.ending}`,
      })),
    });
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
      hint: WEEK.begins,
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
    });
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
    account,
    zone,
    add,
  };

  Object.assign(budget, { stack, push, pop, place, askHouse, forgetHouse });
}
