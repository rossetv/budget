'use strict';
// People: their cards, a person and one's own profile, their time zone, and adding one.
{
  const { $, $$, h, vars, icons, wait, move, POP, both, capital, periodOf, lookBacks } = kit;
  const { colour, face, shrink, api, words, choices, toast } = kit;
  const { KINDS, cardMark, addDays, currencySymbol } = kit;
  const { view, me } = budget;
  const { pop, screen, askHouse, readAgain, getHouse: house } = budget;
  const { plainPage, section, goRow } = budget;
  const { top, redraw, editRow, seen, save, length, longDay, allAccounts, readAccounts } = budget.pageWords;
  const { nameApart } = budget.bankWords;

  // ---- ways of paying

  const isCard = (way) => way.kind === 'card';
  // An older one has no kind.
  const isCardLike = (way) => !way.kind || isCard(way);
  const keyOf = (way) => `${way.kind}/${way.last4}`;
  const ownedBy = (id) => house().ways.filter((way) => way.person === id);
  function nameOf(way) {
    if (way.kind === 'debit') return 'Direct debits';
    if (way.kind === 'transfer') return 'Bank transfers';
    if (way.kind === 'other') return 'Everything else';
    return way.name || bankNameOf(way);
  }
  const bankNameOf = (way) => `${way.network ? capital(way.network) : 'Card'} ${way.last4}`;
  // Which cards they are, in a few words; a named one keeps its digits beside its name.
  function cardsSaid(cards, ending) {
    if (cards.length > 2) return `${cards.length} cards`;
    if (cards.some((way) => way.name))
      return both(cards.map((way) => (way.name ? `${way.name} (${way.last4})` : `card ${way.last4}`)));
    return `${ending(cards.length)} ${both(cards.map((way) => way.last4))}`;
  }

  // A small drawing of the card, in its owner's colour.
  function mini(way, person) {
    const mark = () => {
      if (way.kind === 'debit') return icons.calendar();
      if (way.kind === 'transfer') return icons.between();
      if (way.kind === 'other') return icons.more();
      return cardMark(way.network);
    };
    return h(
      `span.mini.${colour(person)}`,
      { 'aria-hidden': 'true' },
      mark(),
    );
  }

  // ---- cards: the ones ticked for a person on their page, and the page of their own that ticks them

  // The day a card was last used, as it is said in a sentence.
  function lastDay(date) {
    if (date === view.page.today) return 'today';
    return date === addDays(view.page.today, -1) ? 'yesterday' : longDay(date);
  }
  const lastUsed = (way) => `Last used ${lastDay(way.lastUsed)}${way.lastShop ? ` at ${way.lastShop}` : ''}`;
  const recent = (a, b) => isCard(b) - isCard(a) || (b.lastUsed || '').localeCompare(a.lastUsed || '');

  // ---- one thing about a person, saved as it is changed

  const personOf = (id) => house().people.find((one) => one.id === Number(id));

  // This page's saves not answered yet. One shows only once it is answered, so nothing is drawn again before all are.
  let waiting = 0;
  function send(what, quiet) {
    waiting++;
    const done = save(what, quiet);
    const answered = () => waiting--;
    done.then(answered, answered);
    return done;
  }
  // Saves go in turn, so an empty one is over once those before it are.
  async function allSaved() {
    while (waiting) await save(() => {});
  }

  const saveOf = (who, change) =>
    send(() => api('PATCH', `/api/people/${who.id}`, change)).then(() => {
      const { pays, move, ...own } = change;
      for (const one of [who, personOf(who.id)]) if (one) Object.assign(one, own);
    });
  // Of quick changes to one thing, only the last puts the page back if it fails: to what the server last took.
  const turns = new Map();
  function newest(key) {
    const turn = (turns.get(key) || 0) + 1;
    turns.set(key, turn);
    return () => turns.get(key) === turn;
  }

  // Each way of paying has one owner. A tick gives it to this person; taking the tick away gives it back to
  // whose it was, or to the admin, or from the admin to the only other person.
  function instead(p, way, who) {
    const was = p.was.get(keyOf(way)) ?? way.person;
    if (was !== who.id) return personOf(was);
    const members = house().people.filter((person) => !person.admin);
    if (!who.admin) return house().people.find((person) => person.admin);
    return members.length === 1 ? members[0] : null;
  }

  const SEARCH = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="9" cy="9" r="5.5"></circle><path d="m13.2 13.2 3.8 3.8"></path></svg>',
  );
  // How a search compares: a phone's keyboard curls an apostrophe in one field and may not in another.
  const plain = (text) => text.toLowerCase().replace(/[‘’]/g, "'");
  // The text with the part that the search found marked.
  function marked(text, wanted) {
    const at = wanted ? plain(text).indexOf(wanted) : -1;
    if (at < 0) return text;
    return [text.slice(0, at), h('mark.hit', text.slice(at, at + wanted.length)), text.slice(at + wanted.length)];
  }

  const whoseCards = (who) => (who.id === view.page.me ? 'Your cards' : `${who.name}’s cards`);

  // A member sees which cards are theirs; the admin chooses.
  function ownCards(who) {
    const mine = ownedBy(who.id).sort(recent);
    if (!mine.length) return plainPage('Your cards', h('.none', h('h3', 'No cards yet')));
    return plainPage(
      'Your cards',
      h(
        '.ways',
        mine.map((way) =>
          h(
            '.row',
            mini(way, who),
            h(
              'span.t',
              h('b', nameOf(way)),
              way.name && h('span.hint', bankNameOf(way)),
              way.lastUsed && h('span.hint', lastUsed(way)),
            ),
          ),
        ),
      ),
    );
  }

  // Many cards on a page of their own: ticked ones first, then the most recently used, with a search. A tick
  // is saved at once.
  function cardsPage(p) {
    const who = p.id ? personOf(p.id) : personOf(view.page.me);
    if (!me().admin) return ownCards(who);
    const others = house().people.filter((one) => one !== who && !one.admin);
    p.was = new Map(house().ways.map((way) => [keyOf(way), way.person]));
    p.added = [];
    // A card just added is kept here too, until Settings read again holds it.
    const ways = () => [...house().ways, ...p.added.filter((one) => !house().ways.some((way) => keyOf(way) === keyOf(one)))];
    const isTheirs = (way) => way.person === who.id;
    // Where a card stands is settled when the page opens, so that a tick does not make it jump.
    const first = new Set(ways().filter(isTheirs).map(keyOf));
    const search = h('input.search', {
      type: 'text',
      placeholder: 'Last four digits or a shop',
      autocomplete: 'off',
      autocapitalize: 'off',
      spellcheck: 'false',
      enterkeyhint: 'search',
      'aria-label': 'Search by the last four digits or a shop',
      oninput: () => draw(),
      onkeydown: (e) => e.key === 'Enter' && e.preventDefault(),
    });
    const list = h('div', { 'aria-live': 'polite' });

    // A card's own name, and the network and digits it is called without one.
    const labels = (way) => (isCard(way) ? [nameOf(way), bankNameOf(way)] : [nameOf(way)]);
    const called = (way, wanted) => labels(way).some((label) => plain(label).includes(wanted));

    // show writes the card's name wherever its row says it.
    function pencil(way, holder, show) {
      return h(
        'button.pencil',
        {
          type: 'button',
          onclick: () =>
            kit.editInPlace({
              holder,
              value: nameOf(way),
              own: bankNameOf(way),
              label: `Card name for ${bankNameOf(way)}`,
              save: async (typed) => {
                // The server takes this for no name too.
                const name = typed === `Card ${way.last4}` ? '' : typed;
                await api('PATCH', `/api/cards/${way.last4}`, { name });
                for (const one of [way, ...ways(), ...(house().olderWays || [])])
                  if (isCard(one) && one.last4 === way.last4) one.name = name;
                // The row may grow, and a press further down must not miss for it.
                await kit.released();
                show();
                readAgain();
              },
              back: () => $(`[data-way="${keyOf(way)}"] button.pencil`, list),
            }),
        },
        icons.pencil(),
      );
    }

    // A card that goes to or from a member is asked about first, as what it paid for goes with it.
    // whose: who keeps it on a no.
    function askToMove(way, whose, to, act) {
      const card = isCard(way);
      budget.ask({
        heading: `Move ${card ? way.last4 : nameOf(way).toLowerCase()} to ${to.id === view.page.me ? 'you' : to.name}?`,
        body: card ? 'Its purchases move too.' : 'What they paid for moves too.',
        yes: card ? 'Move it' : 'Move them',
        no: `Keep ${card ? 'it' : 'them'} ${whose}`,
        plain: true,
        act,
      });
    }

    function row(way, wanted) {
      const key = keyOf(way);
      const person = () => personOf(way.person);
      const other = isTheirs(way) ? instead(p, way, who) : person();
      // The row holds the pencil too, so the box says which part of it names it.
      const about = `way-${key}`;
      const input = other && h('input', { type: 'checkbox', checked: isTheirs(way), 'aria-labelledby': about });
      const card = h('span.holder', mini(way, person()));
      const found = wanted && way.shops?.find((shop) => plain(shop).includes(wanted));
      const used = way.lastUsed ? capital(lastDay(way.lastUsed)) : way.older ? 'Used before tracking began' : 'Not used yet';
      const detail = h('span.hint');
      const sayWhose = () => {
        const owner = person();
        const theirs = owner.id !== who.id && !owner.admin && `${owner.name}’s`;
        detail.replaceChildren(...[theirs && h('b.whose', theirs), way.lastShop ? [`${used}, `, marked(way.lastShop, wanted)] : used].flat().filter(Boolean));
      };
      sayWhose();
      // Settings may have been read again since the row was drawn, so what becomes of a way goes into every entry of it.
      const entries = () => [way, ...house().ways, ...p.added].filter((one) => keyOf(one) === key);
      const set = (what) => entries().forEach((one) => Object.assign(one, what));
      function put(id) {
        set({ person: id });
        // A row drawn over since is not the one on screen.
        if (!input.isConnected) return draw();
        input.checked = isTheirs(way);
        card.replaceChildren(mini(way, personOf(id)));
        sayWhose();
      }
      // agreed: the person has said yes to taking it from another member.
      async function give(owner, agreed) {
        set({ kept: entries().find((one) => one.kept !== undefined)?.kept ?? way.person });
        const last = newest(key);
        put(owner.id);
        move(
          card,
          [{ transform: 'none' }, { transform: 'scale(1.08) rotate(-2deg)', offset: 0.3 }, { transform: 'none' }],
          { duration: 450 },
        );
        try {
          await saveOf(who, { pays: [{ kind: way.kind, last4: way.last4, person: owner.id }], ...(agreed && { move: true }) });
          set({ kept: owner.id });
        } catch (failure) {
          if (!last()) return;
          if (failure.code !== 'card-taken') return put(way.kept);
          const { holder } = failure.problem;
          set({ kept: house().people.find((one) => one.name === holder)?.id ?? way.kept });
          put(way.kept);
          const named = isCard(way) ? words(failure) : `${nameOf(way)} ${way.kind === 'other' ? 'is' : 'are'} ${holder}’s.`;
          if (top() !== p) return toast(`Not saved. ${named}`);
          askToMove(way, `${holder}’s`, owner, async () => void give(owner, true));
        }
      }
      input?.addEventListener('change', () => {
        const owner = person();
        const to = input.checked ? who : instead(p, way, who);
        // Taking from the admin, and giving back to the admin, asks nothing.
        if (input.checked ? owner.admin : to.admin) return give(to);
        input.checked = !input.checked;
        const whose = owner.id === view.page.me ? 'yours' : `${owner.name}’s`;
        // Only another member's needs the server told that the move is meant.
        askToMove(way, whose, to, async () => void give(to, !owner.admin));
      });
      const name = h('b');
      const bankName = h('span.hint');
      const rename = isCard(way) && pencil(way, name, show);
      function show() {
        const wanted = plain(search.value.trim());
        name.replaceChildren(...[marked(nameOf(way), wanted)].flat());
        if (!isCard(way)) return;
        rename.setAttribute('aria-label', `Rename ${nameOf(way)}`);
        if (!way.name) return bankName.remove();
        bankName.replaceChildren(...[marked(bankNameOf(way), wanted)].flat());
        name.after(bankName);
      }
      const text = h(
        'span.t',
        { id: about },
        name,
        detail,
        found && found !== way.lastShop && h('span.hint', ['Also used at ', marked(found, wanted)]),
      );
      show();
      // A press that began on the pencil or in the field and ended elsewhere on the row is no tick.
      let from = null;
      return h(
        `${input ? 'label' : 'div'}.way.plain${input ? '' : '.fixed'}`,
        {
          'data-way': key,
          onpointerdown: (e) => (from = e.target.closest('button.pencil, .titleedit')),
          // A click with no detail came from a key.
          onclick: (e) => from && e.detail && !from.contains(e.target) && e.preventDefault(),
        },
        input,
        card,
        text,
        rename,
        input && h('span.tickbox.square', icons.tick()),
      );
    }

    function draw() {
      const wanted = plain(search.value.trim());
      const all = ways().sort(recent);
      const shown = wanted
        ? all.filter(
            (way) =>
              way.last4.includes(wanted) ||
              called(way, wanted) ||
              way.shops?.some((shop) => plain(shop).includes(wanted)),
          )
        : all;
      // A row with a name half typed or not saved stays as it is, whatever is searched for.
      const editing = new Map(
        $$('.titleedit', list).map((field) => {
          const held = field.closest('.way');
          return [held.dataset.way, held];
        }),
      );
      const held = all.filter((way) => editing.has(keyOf(way)) && !shown.includes(way));
      const cards = shown.filter(isCard);
      const drawn = (way) => editing.get(keyOf(way)) || row(way, wanted);
      const group = (title, ways) =>
        ways.length > 0 && [title && h('h2.lab', title), h('.ways', ways.map(drawn))];
      const on = (way) => first.has(keyOf(way));
      const n = cards.length;
      const matching = () =>
        shown.length
          ? group(
              `${n} ${n === 1 ? 'card' : 'cards'} ${/^\d+$/.test(wanted) || cards.some((way) => called(way, wanted)) ? 'matching' : 'used at a shop like'} “${search.value.trim()}”`,
              [...cards.filter(on), ...cards.filter((way) => !on(way)), ...shown.filter((way) => !isCard(way))],
            )
          : h('.none', h('h3', 'Nothing matches'), `No card ends in or was used at “${search.value.trim()}”.`);
      list.replaceChildren(
        ...(wanted
          ? [matching(), group('', held)]
          : [
              group(who.id === view.page.me ? 'Yours' : `${who.name}’s`, [...cards.filter(on), ...shown.filter((way) => !isCard(way) && on(way))]),
              toGive(),
              group('Used most recently', cards.filter((way) => !on(way))),
              group('', shown.filter((way) => !isCard(way) && !on(way))),
            ]
        )
          .flat(2)
          .filter(Boolean),
      );
    }

    // What nobody has ticked is the admin's, so with several others it can only be taken on their pages.
    const toGive = () =>
      who.admin &&
      others.length > 1 &&
      others.map((one) => {
        const go = goRow('cards', one.id, face(one), `Give a card to ${one.name}`, []);
        go.classList.add('give');
        return go;
      });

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
      digits.addEventListener('input', () => {
        digits.value = digits.value.replace(/\D/g, '');
        if (digits.value.length < 4) return;
        const before = house().olderWays?.find((one) => one.last4 === digits.value);
        const way = {
          kind: 'card',
          last4: digits.value,
          network: before?.network || '',
          name: before?.name,
          lastUsed: '',
          lastShop: '',
          shops: [],
          person: before?.person || house().people.find((one) => one.admin).id,
          older: Boolean(before),
        };
        digits.value = '';
        let there = $(`[data-way="${keyOf(way)}"]`, list);
        if (!there) {
          if (!ways().some((one) => keyOf(one) === keyOf(way))) {
            p.was.set(keyOf(way), way.person);
            p.added.push(way);
          }
          // A search may hide it: the whole list shows, so that its tick can be seen.
          search.value = '';
          draw();
          there = $(`[data-way="${keyOf(way)}"]`, list);
        }
        const input = $('input', there || list);
        if (there && !input.checked) input.click();
        there?.scrollIntoView({ block: 'nearest', behavior: kit.calm() ? 'auto' : 'smooth' });
        if (there)
          move(there, [{ opacity: 0, transform: 'scale(.92)' }, { opacity: 1, transform: 'none' }], { duration: 500 });
      });
      digits.addEventListener('keydown', (e) => e.key === 'Enter' && e.preventDefault());
      return h(
        '.way.new',
        mini({ kind: 'card' }, who),
        h('span.t', h('b', 'Add a card'), h('span.hint', 'By its last four digits')),
        digits,
      );
    }

    draw();
    const older = house().olderWays?.length || 0;
    return plainPage(whoseCards(who), [
      h('.searchbox', search, SEARCH()),
      list,
      !who.admin && newCard(),
      older > 0 &&
        house().trackFrom &&
        h('p.hint.after', `${older} older ${older === 1 ? 'card' : 'cards'}, unused since ${longDay(house().trackFrom)}, ${older === 1 ? 'is' : 'are'} not listed.`),
    ]);
  }

  const cardsHint = (mine) => {
    const cards = mine.filter(isCard);
    const rest = mine.filter((way) => !isCard(way)).map((way) => nameOf(way).toLowerCase());
    return capital([cards.length && cardsSaid(cards, () => 'Ending'), ...rest].filter(Boolean).join(', ')) || 'No cards yet';
  };
  // The first two cards, one over the other.
  const pile = (mine, who) => {
    const cards = mine.filter(isCard);
    return h('span.cards-tile', (cards.length ? cards.slice(0, 2) : [{ kind: 'card' }]).map((way) => mini(way, who)));
  };

  // One's own cards, as the last line of Accounts.
  budget.cardsLine = () => {
    const name = h('small', '\u00a0');
    const line = h(
      'button.reg',
      { type: 'button', 'data-go': 'cards/', onclick: () => budget.push('cards') },
      h('span.cards-tile'),
      h('span.reg-text', h('span.reg-name', 'Your cards'), name),
    );
    const show = () => {
      const who = personOf(view.page.me);
      const mine = ownedBy(who.id).sort(recent);
      name.textContent = cardsHint(mine);
      line.firstChild.replaceWith(pile(mine, who));
    };
    if (house()) show();
    askHouse().then(show, () => {});
    return line;
  };

  // ---- one person

  // One of a few, as a list, or in a row with across.

  function faceParts(p, who) {
    const picture = p.picture === undefined ? who.picture : p.picture?.address;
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
      picture && h('button.quiet', { type: 'button', onclick: () => dropFace(p, who) }, 'Remove picture'),
      file,
    ];
  }

  async function pick(p, who, input) {
    const [file] = input.files;
    if (!file) return;
    try {
      const blob = await shrink(file);
      const picture = { address: URL.createObjectURL(blob) };
      newFace(p, who, picture);
      const last = newest(`picture/${who.id}`);
      send(() => api('PUT', `/api/people/${who.id}/picture`, blob)).then(
        () => (p.keptPicture = picture),
        () => last() && newFace(p, who, p.keptPicture),
      );
    } catch (failure) {
      toast(words(failure));
    } finally {
      input.value = '';
    }
  }
  const dropFace = (p, who) =>
    budget.ask({
      heading: who.id === view.page.me ? 'Remove your picture?' : `Remove ${who.name}’s picture?`,
      yes: 'Remove picture',
      no: 'Keep it',
      act: async () => {
        newest(`picture/${who.id}`);
        // The question says what went wrong itself.
        await send(() => api('DELETE', `/api/people/${who.id}/picture`), true);
        p.keptPicture = null;
        newFace(p, who, null);
      },
    });

  // The new picture over the old one, which fades. undefined is the one the server has.
  function newFace(p, who, picture) {
    const box = $('.pic', p.el);
    const hadFocus = box.contains(document.activeElement);
    const was = $('.av', box);
    p.picture = picture;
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
        { duration: 800, easing: 'ease-out', delay: 120 },
      );
    }
    if (hadFocus) button.focus({ preventScroll: true });
  }

  const accountCode = () => house().accountCurrency?.code || house().budget?.currency.code || '';
  const NAMES = { EUR: 'Euro', USD: 'US dollar', GBP: 'British pound', KZT: 'Kazakhstani tenge' };
  const OWN = ['EUR', 'USD', 'GBP', 'KZT'];

  // What a person sees amounts in. The account's own currency is first, and always there to go back to.
  function currencyField(who, onpick) {
    const account = accountCode();
    const codes = [...new Set([account, ...OWN])].filter(Boolean);
    const named = new Intl.DisplayNames(['en-IE'], { type: 'currency' });
    const chosen = who.currency || account;
    const list = h(
      '.strip',
      { role: 'radiogroup', 'aria-label': 'Show amounts in' },
      codes.map((code) => {
        const title = NAMES[code] || named.of(code);
        return h(
          'label.coin',
          h('input', {
            type: 'radio',
            name: 'currency',
            value: code,
            checked: code === chosen,
            'data-go': `currency/${code}`,
            'aria-label': code === account ? `${title}, as the bank has it` : title,
          }),
          h('span.sigil', { 'aria-hidden': 'true' }, currencySymbol(code)),
          h('span.t', h('b', code), code === account && h('span.hint', 'bank')),
        );
      }),
    );
    const note = h('p.hint.rate', { 'aria-live': 'polite' });
    const paint = () => {
      const chosen = list.querySelector(':checked')?.value;
      note.hidden = !account || !chosen || chosen === account;
      if (note.hidden) return;
      const line = who.id === view.page.me ? house().rate || view.page.rate : null;
      const known = line?.to.code === chosen && line;
      const rate = !known.why && known.rate;
      const many = (code) =>
        new Intl.NumberFormat('en-IE', { style: 'currency', currency: code, currencyDisplay: 'name' })
          .formatToParts(2)
          .find((part) => part.type === 'currency').value;
      const one = (code, n) =>
        new Intl.NumberFormat('en-IE', {
          style: 'currency',
          currency: code,
          currencyDisplay: 'narrowSymbol',
          maximumFractionDigits: n >= 100 ? 0 : 2,
          minimumFractionDigits: n >= 100 ? 0 : 2,
        }).format(n);
      note.textContent = known.why
        ? `No rate for ${many(chosen)} yet, so amounts stay in ${many(account)}`
        : rate
          ? `${one(account, 1).replace(/\.00$/, '')} is ${one(chosen, rate)} today`
          : '';
      note.hidden = !note.textContent;
    };
    const show = (code) => {
      for (const input of list.querySelectorAll('input')) input.checked = input.value === code;
      paint();
    };
    list.addEventListener('change', (e) => {
      paint();
      onpick(e.target.value, show);
    });
    paint();
    return h('.field.plain', h('h2.sec', 'Show amounts in'), list, note);
  }

  function pickCurrency(who, code, show) {
    const currency = code === accountCode() ? '' : code;
    const last = newest(`currency/${who.id}`);
    saveOf(who, { currency }).catch(() => last() && show((personOf(who.id) || who).currency || accountCode()));
  }

  // What to give Claude to connect it: each person connects their own.
  function claudeRow() {
    const address = h('span.hint.any.copyable', `${location.origin}/mcp`);
    const copy = async () => {
      try {
        await navigator.clipboard.writeText(address.textContent);
        toast('Address copied');
      } catch {
        // Refused by the browser: it is marked, to be copied by hand.
        getSelection().selectAllChildren(address);
      }
    };
    return h(
      '.row',
      h('span.t', h('b', 'Address for Claude'), address),
      h('button.quiet.copy', { type: 'button', 'aria-label': 'Copy the address for Claude', onclick: copy }, 'Copy'),
    );
  }

  // How far back a person sees: a bar that ends today and is pulled into the past. The names under it are the choice
  // itself, for a tap and for the keyboard.
  function reach(who) {
    const looks = lookBacks(length()).reverse();
    const indexOf = (value) => Math.max(0, looks.findIndex(([key]) => key === value));
    const stored = () => indexOf((personOf(who.id) || who).lookBack);
    const said = h('p.sw-reach-said', { 'aria-live': 'polite' });
    const track = h('.sw-reach', { 'aria-hidden': 'true' }, h('i'), h('b'));
    const inputs = looks.map(([value]) =>
      h('input', { type: 'radio', name: 'lookBack', value, 'data-go': `lookBack/${value}`, onchange: () => commit(indexOf(value)) }),
    );
    const isMe = who.id === view.page.me;
    let at = stored();
    let sent = at;
    function show(to) {
      at = to;
      vars(track, { '--at': at });
      inputs[at].checked = true;
      const [value, words] = looks[at];
      said.replaceChildren(
        ...(value === 'all' ? [isMe ? 'You see ' : 'Sees ', h('b', 'everything')] : value === 'period' ? [periodOf(length()).seesOnly] : [isMe ? 'You see back ' : 'Sees back ', h('b', words)]),
      );
    }
    function commit(to) {
      show(to);
      if (to === sent) return;
      sent = to;
      const last = newest(`lookBack/${who.id}`);
      saveOf(who, { lookBack: looks[to][0] }).catch(() => last() && show((sent = stored())));
    }
    const under = (e) => {
      const box = track.getBoundingClientRect();
      return Math.max(0, Math.min(looks.length - 1, Math.floor(((e.clientX - box.left) / box.width) * looks.length)));
    };
    track.addEventListener('pointerdown', (e) => {
      if (e.button) return;
      // The page itself is not dragged back by it.
      e.stopPropagation();
      track.setPointerCapture(e.pointerId);
      show(under(e));
    });
    track.addEventListener('pointermove', (e) => {
      if (!track.hasPointerCapture(e.pointerId)) return;
      const to = under(e);
      if (to !== at) show(to);
    });
    track.addEventListener('pointerup', () => commit(at));
    track.addEventListener('pointercancel', () => show(sent));
    show(at);
    return h(
      '.sw-reaches',
      said,
      track,
      h(
        '.sw-marks',
        { role: 'radiogroup', 'aria-label': 'Can look back' },
        looks.map(([value, words], i) => h('label', inputs[i], h('span', value === 'period' ? capital(length()) : words))),
      ),
    );
  }

  // What this person sees of what is the admin's: a tick for each account and each thing kept by hand, grouped as
  // on Net worth.
  function seesList(p, who) {
    const box = h('div');
    const holder = h('.sw-sees-list', section(`What ${who.name} sees`), box);
    const theirs = allAccounts().filter((account) => account.owner === who.id);
    const own = theirs.length > 0 && h(
      '.facts.sw-own',
      theirs.map((account) => {
        const [name, rest] = nameApart(account);
        return h('.row.fact', h('span.t', h('b', name), rest && h('small', rest)), h('span.val', `${who.name}’s own`));
      }),
    );
    const show = (...parts) => box.replaceChildren(...[...parts, own].filter(Boolean));
    show(h('.facts', [68, 52, 60].map((width) => h('.bones', h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` }))))));
    readAccounts().then(
      ({ accounts, assets }) => {
        const groups = budget.worth.groups({
          accounts: accounts.filter((one) => one.mine),
          assets: (assets || []).filter((one) => one.mine),
        });
        const names = groups.flatMap((group) => group.items.map(named));
        // Two of one name are told apart, so that the tick is not put on the wrong one.
        const twice = (name) => names.indexOf(name) !== names.lastIndexOf(name);
        show(...groups.flatMap((group) => [h('h3', group.name), h('.facts', group.items.map((row) => tick(row, twice(named(row)))))]));
        holder.hidden = !groups.length && !theirs.length;
      },
      (failure) => show(h('p.hint', words(failure))),
    );
    function named({ name, of }) {
      return name || KINDS[of.kind] || 'Account';
    }
    function tick(row, apart) {
      const { of: one, account } = row;
      const path = account ? 'accounts' : 'assets';
      const input = h('input', { type: 'checkbox', name: 'sees', value: one.id, 'data-go': `sees/${one.id}`, checked: one.counts || one.viewers.includes(who.id), disabled: !!one.counts });
      input.addEventListener('change', async () => {
        const last = newest(`sees/${one.id}/${who.id}`);
        const on = input.checked;
        try {
          await send(async () => {
            const was = one.viewers;
            const people = on ? [...new Set([...was, who.id])] : was.filter((id) => id !== who.id);
            const counted = account && { counted: false, counts: false };
            await api('PUT', `/api/${path}/${encodeURIComponent(one.id)}/viewers`, { people, was, ...counted });
            one.viewers = people;
          });
        } catch (failure) {
          if (!last()) return;
          input.checked = one.viewers.includes(who.id);
          // What is held is behind the server, so it is read again, or the next press would be refused too.
          if (!['changed', 'not-found'].includes(failure.code)) return;
          // What is read while a save waits is not taken.
          do {
            await allSaved();
            await readAgain();
          } while (waiting);
          if (!$('.titleedit', p.el)) redraw(p);
        }
      });
      const where = apart && [one.bank, one.ending].filter(Boolean).join('\u00a0');
      return h(
        'label.row.fact.sw-tick',
        input,
        h('span.t', h('b', named(row)), where && h('small', where)),
        one.counts && h('span.val', 'The budget'),
        h('span.tickbox', icons.tick()),
      );
    }
    return holder;
  }

  // self: the profile of the person signed in. Otherwise the admin's page about someone, from Settings, which for
  // the admin's own name is the same page with a little more.
  function person(p, who, self) {
    if (!who) return plainPage('Settings', h('.none', h('h3', 'They are no longer here')));
    const isMe = who.id === view.page.me;
    const canMove = !isMe && !who.admin;
    const mine = ownedBy(who.id).sort(recent);
    // Draws the new value once no save waits, unless another line is being typed in, which would be lost.
    async function drawSaved() {
      let own = 1; // the field just saved is still there
      while (waiting) {
        own = 0;
        await allSaved();
      }
      if ($$('.titleedit', p.el).length <= own) redraw(p);
    }
    const keep = (field, read = (typed) => typed) => async (typed) => {
      const value = read(typed);
      await saveOf(who, { [field]: value });
      await kit.released();
      drawSaved();
      return value;
    };
    const cards = goRow('cards', who.id, null, 'Cards', [cardsHint(mine)]);
    cards.lastChild.before(pile(mine, who));
    const rows = [
      cards,
      editRow({
        title: 'Name',
        value: who.name,
        label: isMe ? 'Change your name' : `Change ${who.name}’s name`,
        what: { maxlength: 30 },
        check: (typed) => !seen(typed) && words(new kit.Failure('bad-request', 'name')),
        save: keep('name'),
      }),
      canMove &&
        editRow({
          title: 'Email address',
          value: who.email,
          label: `Change ${who.name}’s email address`,
          what: { type: 'email', maxlength: 254, autocapitalize: 'off', spellcheck: 'false' },
          check: (typed) => !/^\S+@\S+\.\S+$/.test(typed) && words(new kit.Failure('bad-request', 'email')),
          aside: 'Allow it in Cloudflare Access too',
          save: keep('email', (typed) => typed.toLowerCase()),
        }),
      goRow('zone', who.id, null, 'Time zone', [zoneHint(who)]),
    ];
    // Kept over a redraw, as it asks the browser how things stand.
    if (isMe) p.weather ??= budget.weather?.();
    if (isMe) p.alerts ??= budget.alerts?.();
    return screen({
      title: self ? 'Your profile' : who.name,
      look: `.sw.sw-person.${colour(who)}`,
      card: [
        h('.pic', faceParts(p, who)),
        !canMove && who.email && h('p.sw-mail', who.email),
        me().admin && reach(who),
      ],
      body: [
        canMove && seesList(p, who),
        h('.facts.sw-about', rows),
        currencyField(who, (code, show) => pickCurrency(who, code, show)),
        isMe && p.weather,
        isMe && p.alerts,
        isMe && [section('Claude'), h('.facts', claudeRow())],
        canMove && h('button.quiet.leave', { onclick: () => remove(who) }, `Remove ${who.name}`),
      ],
    });
  }

  // Only what goes with this person: their cards and accounts are known here, and what is private to them is not.
  function remove(who) {
    const ways = ownedBy(who.id);
    const older = (house().olderWays || []).filter((way) => way.person === who.id);
    const cards = [...ways.filter(isCard).sort(recent), ...older];
    const held = [
      cards.length > 0 && cardsSaid(cards, (n) => (n > 1 ? 'Cards' : 'Card')),
      ...ways.filter((way) => !isCard(way)).map((way) => nameOf(way).toLowerCase()),
    ].filter(Boolean);
    const one = held.length === 1 && (cards.length === 1 || held[0] === 'everything else');
    // One that a renewal left out loses what was written on it, as one that does not count.
    const accounts = house().banks
      .flatMap((bank) => [...bank.accounts, ...(bank.gone || []).map((account) => ({ ...account, counts: false }))])
      .filter((account) => account.owner === who.id);
    const lines = [
      [icons.calendar(), 'Their plan and what they keep by hand are deleted'],
      held.length > 0 && [icons.check(), `${capital(both(held))} ${one ? 'becomes' : 'become'} yours`],
      [kit.accIcon('piggy'), 'Goals that are only theirs become yours'],
      ...[true, false].map((counts) => {
        const some = accounts.filter((account) => account.counts === counts);
        const [come, their] = some.length > 1 ? [`${some.length} accounts come`, 'their'] : ['An account comes', 'its'];
        return some.length > 0 && [
          icons.between(),
          `${come} back to you${counts ? '' : `, without ${their} notes, receipts and categories`}`,
          both(some.map((account) => account.name)),
        ];
      }),
    ];
    budget.ask({
      heading: `Remove ${who.name}?`,
      body: h('ul.losses', lines.filter(Boolean).map(([icon, text, names]) => h('li', icon, h('span', text, names && h('span.hint.any', names))))),
      yes: `Remove ${who.name}`,
      no: `Keep ${who.name}`,
      act: async () => {
        await api('DELETE', `/api/people/${who.id}`);
        await readAgain();
        setTimeout(pop, 420);
      },
    });
  }

  const place_ = (zone) => zone.replaceAll('_', ' ');
  const zoneHint = (who) => (who.timeZone ? place_(who.timeZone) : `Automatic (${place_(kit.browserZone())})`);

  function zone(p) {
    const who = personOf(p.id);
    const now = who.timeZone || '';
    const auto = kit.browserZone();
    const zones = kit.timeZones(now).filter(Boolean);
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
    const list = choices(
      'timeZone',
      [
        { value: '', title: `Automatic (${place_(auto)})`, hint: 'Follows the time zone of the device you use' },
        // The one chosen is at hand, not in the middle of four hundred.
        ...(now ? [now] : []),
        ...zones.filter((one) => one !== now),
      ].map((one) => (typeof one === 'string' ? { value: one, title: place_(one) } : one)),
      now,
    );
    list.addEventListener('change', (e) => {
      const last = newest(`timeZone/${who.id}`);
      saveOf(who, { timeZone: e.target.value }).catch(() => {
        if (!last()) return;
        const kept = (personOf(who.id) || who).timeZone || '';
        $$('input', list).find((input) => input.value === kept).checked = true;
      });
    });
    return plainPage('Time zone', [h('p.hint.under', periodOf(length()).begins), search, list]);
  }

  function add(p) {
    let agreed = '';
    const form = kit.personForm(async (body) => {
      const way = [...house().ways, ...(house().olderWays || [])].find((one) => isCardLike(one) && one.last4 === body.last4);
      const owner = way && personOf(way.person);
      const ask = (holder) => {
        budget.ask({
          heading: `Move ${body.last4} to ${body.name}?`,
          body: 'Its purchases move too.',
          yes: 'Move it',
          no: `Keep it ${holder}’s`,
          plain: true,
          act: async () => {
            agreed = body.last4;
            form.requestSubmit();
          },
        });
        throw Object.assign(new Error(), { quiet: true });
      };
      const move = agreed !== '' && agreed === body.last4;
      if (owner && !owner.admin && !move) ask(owner.name);
      p.isSaving = Date.now();
      try {
        await api('POST', '/api/people', { ...body, ...(move && { move }) });
      } catch (failure) {
        budget.saveFailed();
        if (failure.code !== 'card-taken') throw failure;
        ask(failure.problem.holder);
      } finally {
        p.isSaving = false;
      }
      Promise.all([readAgain(), wait(700)]).then(() => top() === p && pop());
    }, length());
    return plainPage('Add a person', form);
  }

  Object.assign(budget.views, {
    profile: (p) => person(p, personOf(view.page.me), true),
    person: (p) => person(p, personOf(p.id)),
    cards: cardsPage,
    zone,
    add,
  });
}
