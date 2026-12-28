'use strict';
// Pages pushed in from the side: the profile, Settings and what they lead to.
{
  const { $, $$, h, vars, icons, wait, move, spring, POP, day, both, capital, periodOf, lookBacks } = kit;
  const { colour, face, shrink, api, words, choices, shake, explain, toast, rhythm, ordinal, WEEKDAYS } = kit;
  const { yearOf, wholeCash, tile, KINDS, cardMark, addDays, currencySymbol } = kit;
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
      ? Promise.all([
          api('GET', '/api/settings'),
          // The row for share prices says nothing about the key when this cannot be read.
          api('GET', '/api/price-key').catch(() => null),
        ]).then(([settings, priceKey]) => ({ ...settings, priceKey }))
      : api('GET', '/api/profile').then(({ person, ways, accountCurrency, rate, categories }) => ({
          people: [person],
          ways,
          accountCurrency,
          rate,
          categories: categories || [],
        })));
    mine.then(
      (answer) => {
        if (asked !== mine || unsaved) return;
        house = answer;
        freshen();
      },
      () => {
        if (asked === mine) asked = null;
      },
    );
    return mine;
  }

  // Settings as the server has it now. It is taken from the request itself: figures arriving first let go of
  // what was asked, and `house` would stay as it was.
  async function readHouse() {
    forgetHouse();
    house = await askHouse();
  }

  // ---- the stack

  function place(p, x) {
    const f = 1 - x / app.clientWidth;
    p.el.style.transform = `translate3d(${x}px,0,0)`;
    p.under.style.transform = `translate3d(${-26 * f}%,0,0)`;
    p.veil.style.opacity = 0.34 * f;
    p.x = x;
  }

  // atOnce shows the page where it ends up, without its way in.
  function push(name, id, atOnce) {
    budget.menu(false);
    const el = h('.screen.over', { tabindex: '-1' });
    const veil = h('.veil');
    const p = { name, id, el, veil, under: top()?.el || home, back: atOnce ? null : document.activeElement };
    if (p.back?.closest('.menu')) p.back = $('.me', p.back.closest('.acct'));
    sheet.before(veil, el);
    p.under.inert = true;
    pill.inert = true;
    stack.push(p);
    fill(p);
    if (atOnce) place(p, 0);
    else {
      place(p, app.clientWidth);
      p.stop = spring(p.x, 0, 0, (x) => place(p, x), null, 230);
      arrive(p);
    }
    el.focus({ preventScroll: true });
    budget.piggy?.moved();
    budget.follow();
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

  function pop(v = 0, atOnce = false) {
    const p = stack.pop();
    if (!p) return;
    p.stop?.();
    p.el.inert = true;
    p.under.inert = false;
    if (!stack.length) pill.inert = false;
    budget.piggy?.moved();
    budget.follow();
    const end = () => {
      p.el.remove();
      p.veil.remove();
      p.under.style.transform = '';
      // The button it was opened from may have been drawn again since.
      const back = p.back?.isConnected ? p.back : $(`[data-go="${p.name}/${CSS.escape(p.id ?? '')}"]`, p.under);
      (back || p.under).focus({ preventScroll: true });
      dropPicture(p);
    };
    if (atOnce) end();
    else spring(p.x, app.clientWidth, v, (x) => place(p, x), end, 230);
  }
  // Going back from a page with changes not saved asks first, so a key or a swipe loses nothing by itself.
  function leave(v = 0, atOnce = false) {
    const p = top();
    if (!p) return;
    const stay = () => (p.stop = spring(p.x, 0, 0, (x) => place(p, x), null, 260));
    // What is being saved is no longer there to discard: the page goes by itself once the server has it. A save
    // with no answer must not hold the person here, so after a while the usual question comes.
    if (p.isSaving && Date.now() - p.isSaving < 15000) return stay();
    const ask = () => {
      budget.ask({
        heading: 'Discard your changes?',
        yes: 'Discard changes',
        no: 'Keep editing',
        act: () => {
          if (top() !== p) return;
          kit.dropNames(p.el);
          pop();
        },
      });
      p.asked = $('#sheet-title');
    };
    // A name still in its field is saved first. One that cannot be keeps the page open, and if it had
    // failed before, it can be left behind: with no connection it would hold the page for ever.
    if ($('.titleedit', p.el)) {
      stay();
      const failed = $('.titleedit[data-unsaved]', p.el);
      const focused = document.activeElement;
      // Nothing more is typed or tapped on a page that is waiting to close.
      const busy = (on) => {
        p.el.firstElementChild.inert = on;
        for (const button of $$('.backto, .foot .btn', p.el)) button.disabled = on;
      };
      busy(true);
      return kit.saveNames(p.el).then((saved) => {
        busy(false);
        if (top() !== p) return;
        if (saved) return leave(v, atOnce);
        // A field given the focus back would save again as the question takes it.
        if (!failed || !focused.matches('.titleedit')) focused.focus({ preventScroll: true });
        if (failed) ask();
      });
    }
    if (p.isSent || !$('form[data-changed]', p.el)) return pop(v, atOnce);
    stay();
    ask();
  }

  // ---- what a page holds

  // The bar over every page: at the left the way back, which names where it goes, the title in the middle and
  // what the page saves with, if anything, at the right. It stays while the page scrolls.
  function bar(title, action, back = backTo()) {
    if (drawing) drawing.title = title;
    return h(
      '.lead',
      h('button.backto', { onclick: () => leave() }, icons.arrow(), h('span', back)),
      h('h1', title),
      h('.lead-end', action),
    );
  }
  const page = (title, parts, action, back) => h('.in', bar(title, action, back), parts);
  // It reads the page being drawn, which may not be the one on top: a form can be open above it.
  let drawing = null;
  function backTo() {
    const under = stack[(drawing ? stack.indexOf(drawing) : stack.length - 1) - 1];
    // One account's page keeps what it shows in who, as its title is drawn once that is read.
    return under ? under.who?.name || under.title || 'Back' : 'Home';
  }
  // A screen of its own: the blue card (the figure it is about) over its body, which on a computer
  // stand side by side as the home screen does. card and body are nodes or lists of nodes.
  function screen({ title, card, body }) {
    return h('.in.deck', bar(title), h('header.deck-card', kit.sky(), h('.deck-in', card)), h('.deck-body', body));
  }
  // Puts a screen at a name that push() opens; build(p) returns screen({ title, card, body }).
  function register(name, build) {
    VIEWS[name] = build;
    own.add(name);
  }
  const saveButton = (label = 'Save', formId = 'save') =>
    h('button.btn.main.save', { form: formId, disabled: true }, h('span', label), icons.tick());

  // A screen that holds no part of Settings is drawn at once, without waiting for it to be read.
  const own = new Set();
  const NAMED = { profile: 'Your profile', cards: 'Your cards' };
  function fill(p) {
    if (!house && !own.has(p.name)) {
      const bones = [70, 52, 64].map((width) =>
        h(
          '.bones',
          vars(h('i.bone'), { width: '42px', height: '42px', 'border-radius': '50%' }),
          h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })),
        ),
      );
      drawing = p;
      p.el.replaceChildren(page(NAMED[p.name] || 'Settings', bones));
      drawing = null;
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
        drawing = p;
        p.el.replaceChildren(page(NAMED[p.name] || 'Settings', body));
        drawing = null;
      });
      p.waits = true;
      return;
    }
    p.waits = false;
    // A page that cannot be drawn says so and can still be left, never leaving the one under it shut.
    drawing = p;
    try {
      p.el.replaceChildren(VIEWS[p.name](p));
    } catch (failure) {
      console.error(failure);
      p.el.replaceChildren(page('Settings', h('.none', h('h3', 'This didn’t open'), 'Go back and try again.')));
    } finally {
      drawing = null;
    }
  }

  // A newer answer is drawn where nobody is typing or choosing. The page that chooses cards ticks them in the
  // draft of the one under it, which stays as it is till then.
  function freshen() {
    for (const [i, p] of stack.entries()) {
      if (p.waits) {
        fill(p);
        arrive(p);
      } else if (
        ['settings', 'budgets'].includes(p.name) ||
        // One's own cards stay where they are while they are being ticked.
        (p.name === 'cards' && (p !== top() || !me().admin)) ||
        (['person', 'profile'].includes(p.name) && !$('.titleedit', p.el))
      )
        redraw(p);
    }
  }
  // Draws a page again where it stands: scrolled as it was, with the focus on the same control.
  function redraw(p) {
    const { scrollTop } = p.el;
    const focused = p.el.contains(document.activeElement) && document.activeElement.dataset.go;
    fill(p);
    p.el.scrollTop = scrollTop;
    if (focused) $(`[data-go="${focused}"]`, p.el)?.focus({ preventScroll: true });
  }

  // ---- ways of paying

  const isCard = (way) => way.kind === 'card';
  // An older one has no kind.
  const isCardLike = (way) => !way.kind || isCard(way);
  const keyOf = (way) => `${way.kind}/${way.last4}`;
  const ownedBy = (id) => house.ways.filter((way) => way.person === id);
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

  function waysOf(id) {
    const ways = ownedBy(id);
    const cards = ways.filter(isCard);
    const others = ways.filter((way) => !isCard(way)).map((way) => nameOf(way).toLowerCase());
    const list = !cards.length
      ? others
      : [cardsSaid(cards, (n) => (n > 1 ? 'Cards ending' : 'Card ending')), ...others];
    return capital(both(list)) || 'No cards yet';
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

  const personOf = (id) => house.people.find((one) => one.id === Number(id));
  let unsaved = 0; // the saves not answered yet
  let line = Promise.resolve();
  // Quick changes are saved in turn, and the pages read again after the last. One that fails says so, unless
  // told to be quiet or it is a card to ask about, and is thrown on, so that what it changed is put back.
  function save(send, quiet) {
    unsaved++;
    const saved = line.then(send);
    line = saved.then(
      () => settle(),
      (failure) => {
        if (!quiet && failure.code !== 'card-taken') toast(`Not saved. ${words(failure)}`);
        settle();
      },
    );
    return saved;
  }
  function settle() {
    if (!--unsaved) readAgain();
  }
  const saveOf = (who, change) =>
    save(() => api('PATCH', `/api/people/${who.id}`, change)).then(() => {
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
    const members = house.people.filter((person) => !person.admin);
    if (!who.admin) return house.people.find((person) => person.admin);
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
    if (!mine.length) return page('Your cards', h('.none', h('h3', 'No cards yet')));
    return page(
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
    const others = house.people.filter((one) => one !== who && !one.admin);
    p.was = new Map(house.ways.map((way) => [keyOf(way), way.person]));
    p.added = [];
    // A card just added is kept here too, until Settings read again holds it.
    const ways = () => [...house.ways, ...p.added.filter((one) => !house.ways.some((way) => keyOf(way) === keyOf(one)))];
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
                for (const one of [way, ...ways(), ...(house.olderWays || [])])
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
      const entries = () => [way, ...house.ways, ...p.added].filter((one) => keyOf(one) === key);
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
          set({ kept: house.people.find((one) => one.name === holder)?.id ?? way.kept });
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
        const before = house.olderWays?.find((one) => one.last4 === digits.value);
        const way = {
          kind: 'card',
          last4: digits.value,
          network: before?.network || '',
          name: before?.name,
          lastUsed: '',
          lastShop: '',
          shops: [],
          person: before?.person || house.people.find((one) => one.admin).id,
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
    const older = house.olderWays?.length || 0;
    return page(whoseCards(who), [
      h('.searchbox', search, SEARCH()),
      list,
      !who.admin && newCard(),
      older > 0 &&
        house.trackFrom &&
        h('p.hint.after', `${older} older ${older === 1 ? 'card' : 'cards'}, unused since ${longDay(house.trackFrom)}, ${older === 1 ? 'is' : 'are'} not listed.`),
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
    if (house) show();
    askHouse().then(show, () => {});
    return line;
  };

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
            'data-go': `${name}/${value}`,
          }),
          h('span', label),
          !across && icons.tick(),
        ),
      ),
    );
    return vars(box, { '--n': options.length, '--i': options.findIndex(([value]) => value === chosen) });
  }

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
      save(() => api('PUT', `/api/people/${who.id}/picture`, blob)).then(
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
        await save(() => api('DELETE', `/api/people/${who.id}/picture`), true);
        p.keptPicture = null;
        newFace(p, who, null);
      },
    });

  function dropPicture(p) {
    if (p.picture) URL.revokeObjectURL(p.picture.address);
  }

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

  const accountCode = () => house.accountCurrency?.code || house.budget?.currency.code || '';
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
      const line = who.id === view.page.me ? house.rate || view.page.rate : null;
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

  // One line of a person that is changed where it stands. what is what the keyboard is for; check gives what is
  // wrong with what was typed, or nothing.
  function editRow({ title, value, label, what, check, aside, save: send }) {
    const holder = h('span.hint.value', value);
    const pencil = h(
      'button.pencil',
      {
        type: 'button',
        'data-go': `edit/${title}`,
        'aria-label': label,
        onclick: () => {
          // The field takes this text's place and gives it back, so a new value is written into it.
          const text = holder.firstChild;
          kit.editInPlace({
            holder,
            value: text.textContent,
            own: '',
            label: title,
            what,
            check,
            aside,
            save: async (typed) => {
              const head = holder.previousElementSibling;
              head.textContent = 'Saving…';
              try {
                text.textContent = await send(typed);
              } finally {
                head.textContent = title;
              }
            },
            back: () => $(`[data-go="edit/${title}"]`, top()?.el),
          });
        },
      },
      icons.pencil(),
    );
    return h('.row.edit', h('span.t', h('b', title), holder), pencil);
  }
  // At least one character that can be seen.
  const seen = (text) => /[\p{L}\p{N}\p{P}\p{S}]/u.test(text);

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

  // self: the profile of the person signed in. Otherwise the admin's page about someone, from Settings.
  function person(p, who, self) {
    if (!who) return page('Settings', h('.none', h('h3', 'They are no longer here')));
    const canMove = !self && !who.admin;
    const mine = ownedBy(who.id).sort(recent);
    const keep = (field, read = (typed) => typed) => async (typed) => {
      const value = read(typed);
      await saveOf(who, { [field]: value });
      await kit.released();
      // Drawn again for the new value, unless another line is being typed in, which would be lost.
      if ($$('.titleedit', p.el).length < 2) redraw(p);
      return value;
    };
    const cards = goRow('cards', who.id, null, 'Cards', [cardsHint(mine)]);
    cards.lastChild.before(pile(mine, who));
    const rows = [
      editRow({
        title: 'Name',
        value: who.name,
        label: self ? 'Change your name' : `Change ${who.name}’s name`,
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
      !self && who.admin && h('.row', h('span.t', h('b', 'Email address'), h('span.hint.any', who.email))),
      !self && cards,
      goRow('zone', who.id, null, 'Time zone', [zoneHint(who)]),
      self && claudeRow(),
    ];
    const looks = lookBacks(length());
    const lookBack =
      !self &&
      segments(
        'lookBack',
        looks,
        who.lookBack,
        (value) => {
          const last = newest(`lookBack/${who.id}`);
          saveOf(who, { lookBack: value }).catch(() => {
            if (!last()) return;
            const at = looks.findIndex(([key]) => key === (personOf(who.id) || who).lookBack);
            $$('input', lookBack)[at].checked = true;
            vars(lookBack, { '--i': at });
          });
        },
        'Can look back',
      );
    // Kept over a redraw, as it asks the browser how things stand.
    if (self) p.weather ??= budget.weather?.();
    if (self) p.alerts ??= budget.alerts?.();
    return page(self ? 'Your profile' : who.name, [
      h('.pic', faceParts(p, who)),
      h('div', rows),
      lookBack && h('.field.plain', h('h2.sec', 'Can look back'), lookBack),
      currencyField(who, (code, show) => pickCurrency(who, code, show)),
      self && p.weather,
      self && p.alerts,
      canMove && h('button.quiet.leave', { onclick: () => remove(who) }, `Remove ${who.name}`),
    ]);
  }

  // Only what goes with this person: their cards and accounts are known here, and what is private to them is not.
  function remove(who) {
    const ways = ownedBy(who.id);
    const older = (house.olderWays || []).filter((way) => way.person === who.id);
    const cards = [...ways.filter(isCard).sort(recent), ...older];
    const held = [
      cards.length > 0 && cardsSaid(cards, (n) => (n > 1 ? 'Cards' : 'Card')),
      ...ways.filter((way) => !isCard(way)).map((way) => nameOf(way).toLowerCase()),
    ].filter(Boolean);
    const one = held.length === 1 && (cards.length === 1 || held[0] === 'everything else');
    // One that a renewal left out loses what was written on it, as one that does not count.
    const accounts = house.banks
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
  // unsure(shown) is asked when no answer came to save: true where it was kept all the same, false where it was not,
  // and null where no answer to that came either. named() says which thing it was, once the form has gone.
  function saving(p, button, { check = () => true, save, unsure, named, id = 'save' }) {
    const form = h('form', { id, novalidate: true, oninput: () => p.changed() });
    let note;
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (button.disabled || form.hasAttribute('data-unsure') || !check()) return;
      const focused = document.activeElement;
      // The way back stays live, so a save with no answer does not hold the person here.
      const shutOff = (on) => {
        p.el.firstElementChild.toggleAttribute('data-saving', on);
        for (const part of p.el.firstElementChild.children) part.inert = on && !part.matches('.lead');
      };
      button.disabled = true;
      shutOff(true);
      p.isSaving = Date.now();
      note?.remove();
      try {
        await save();
      } catch (failure) {
        p.isSaving = false;
        budget.saveFailed();
        shutOff(false);
        const lost = unsure && kit.unanswered(failure);
        // Off until the list has been read, which shows whether it was saved after all.
        form.toggleAttribute('data-unsure', !!lost);
        p.changed();
        focused?.focus({ preventScroll: true });
        // The question about leaving would have the message lie over its answers.
        if (p.asked?.isConnected) budget.shut();
        if (!lost) {
          refuse(failure, form);
          // What the page was drawn from is no longer so.
          if (failure.code === 'changed') {
            budget.reread();
            // Unread, the page keeps its ticks, and saving again is refused and reads again.
            await readHouse().then(
              () => fill(p),
              () => {},
            );
          }
          return;
        }
        note = h('p.wrong', { role: 'alert' }, 'Not confirmed');
        button.before(note);
        const shown = () => budget.stack.includes(p);
        let kept;
        try {
          kept = await unsure(shown);
        } catch (refusal) {
          // Still not known, so the button stays off.
          return toast(shown() ? words(refusal) : `${named()}: not confirmed`);
        }
        if (kept === null) return toast(`${named()}: not confirmed`);
        if (!kept) {
          if (!shown()) return toast(`${named()} was not added.`);
          note.textContent = 'Not saved';
          form.addEventListener('input', () => note.remove(), { once: true });
          form.removeAttribute('data-unsure');
          p.changed();
          if (document.activeElement === document.body) button.focus({ preventScroll: true });
          return;
        }
        note.remove();
      }
      p.isSaving = false;
      form.removeAttribute('data-changed');
      button.classList.add('done');
      // Nothing is left to discard.
      if (p.asked?.isConnected) budget.shut();
      await Promise.all([readAgain(), wait(620)]);
      if (top() === p) pop();
    });
    return form;
  }

  // ---- Settings

  // The length of the budget's period, which the words for looking back follow.
  const length = () => house.budget?.every || view.page.period?.every || 'week';

  const shortDay = (date) => day(date, { day: 'numeric', month: 'short', ...yearOf(date, view.page.today) });
  const longDay = (date) => day(date, { day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });

  function canSee(lookBack) {
    if (lookBack === 'all') return 'Can look back at everything';
    if (lookBack === 'period') return periodOf(length()).seesOnly;
    return `Can look back ${lookBacks(length()).find(([value]) => value === lookBack)?.[1] || ''}`;
  }

  function goRow(name, id, start, title, hints) {
    return h(
      'button.row',
      { type: 'button', 'data-go': `${name}/${id ?? ''}`, onclick: () => push(name, id) },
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

  const inUse = () => house.budget.transfers.find((one) => one.inUse);
  // Every payment found comes from outside, so nothing is the budget until the admin picks one.
  const mustPick = () => house.budget.transfers.length > 0 && !house.budget.transfers.some((one) => one.own);

  // A budget's amount in the currency this person chose, translated to the last digit as the server does it, or
  // null where they see it as the bank has it.
  function inOwn(amount, currency, line = house.rate) {
    if (!line?.rate || line.why || line.from.code !== currency.code) return null;
    const [digits, exponent = 0] = String(line.rate).split('e');
    const [whole, part = ''] = digits.split('.');
    const tens = Number(exponent) - part.length + line.to.decimals - line.from.decimals;
    const num = BigInt(whole + part) * 10n ** BigInt(Math.max(0, tens)) * BigInt(amount);
    const den = 10n ** BigInt(Math.max(0, -tens));
    return wholeCash(Number((2n * num + den) / (2n * den)), line.to);
  }
  const shownCash = (amount, currency) => inOwn(amount, currency) ?? wholeCash(amount, currency);
  // The server names the rate's day only where it is an old one.
  const rateDay = (line = house.rate) => (line?.day ? `, rate of ${shortDay(line.day)}` : '');
  // The bank's own amount, to stand small beside one that is translated.
  const bankFigure = (amount, currency, line) => h('small.bankfig', wholeCash(amount, currency), rateDay(line));
  const bankCash = (amount, currency) =>
    amount !== null && inOwn(amount, currency) !== null && bankFigure(amount, currency);

  function budgetTitle() {
    const { matched, amount, looked } = house.budget;
    if (amount !== null) return `${shownCash(amount, house.budget.currency)} ${rhythm(house.budget)}`;
    if (!matched) return 'Not set';
    if (mustPick()) return 'Not chosen yet';
    return looked ? 'No regular transfer found yet' : 'Looking for a regular transfer';
  }

  function bankHints({ connected, accessEnds, accounts }) {
    const n = accounts.filter((account) => account.counts).length;
    const counting = n ? `${n} ${n === 1 ? 'account counts' : 'accounts count'}` : 'No account counts';
    if (!connected) return [counting, accessEnds ? 'Needs reconnecting' : 'Not approved yet'];
    return [counting, `Access until ${longDay(accessEnds)}`];
  }

  const KEY_HINTS = {
    none: 'No key: prices are typed by hand',
    working: 'Working',
    refused: 'The key is refused',
    untried: 'Not tried yet',
    'used-up': 'No more lookups today',
  };
  const keyHints = () => (house.priceKey ? [KEY_HINTS[house.priceKey.state]] : []);

  const connectTitle = () => (house.banks.length ? 'Connect another bank' : 'Connect a bank');

  function settings() {
    const { banks, people, budget: wanted } = house;
    const { current, next } = house.budgets;
    const add = goRow('add', null, h('span.av.plus', icons.plus()), 'Add a person', []);
    add.classList.add('add');
    const another = goRow('connect', null, h('span.av.plus', icons.plus()), connectTitle(), []);
    another.classList.add('add');
    return page('Settings', [
      h('h2.sec', 'Budget'),
      h(
        'div',
        goRow('budgets', null, null, current ? titled(current) : budgetTitle(), [
          current
            ? `${current.matched ? 'Matched automatically' : 'Set by hand'}${current.first ? `, since ${longDay(current.first)}` : ''}`
            : wanted.matched
              ? 'Matched automatically'
              : 'Set by hand',
          next && `Next: ${entryTitle(next)} from ${longDay(next.first)}`,
        ].filter(Boolean)),
        goRow(
          'tracking',
          null,
          null,
          house.trackFrom ? `Tracking from ${longDay(house.trackFrom)}` : 'Tracking everything',
          [house.trackFrom ? 'Older weeks are hidden' : 'Choose a day to leave older purchases out'],
        ),
      ),
      h('h2.sec', 'People'),
      h(
        'div',
        people.map((who) =>
          goRow('person', who.id, face(who), who.name, [
            who.admin && people.length > 1 ? 'Every other card' : waysOf(who.id),
            canSee(who.lookBack),
          ]),
        ),
        add,
      ),
      h('h2.sec', 'Banks'),
      h(
        'div',
        banks.map((bank) => goRow('bank', bank.id, tile(bank.name), bank.name, bankHints(bank))),
        another,
      ),
      h('h2.sec', 'Share prices'),
      h('div', goRow('share-prices', null, null, 'Alpha Vantage', keyHints())),
    ]);
  }

  const place_ = (zone) => zone.replaceAll('_', ' ');
  const zoneHint = (who) => (who.timeZone ? place_(who.timeZone) : `Automatic (${place_(kit.browserZone())})`);

  // ---- when tracking starts

  function trackingPage(p) {
    const was = house.trackFrom;
    const today = view.page.today;
    const input = kit.dateField({
      name: 'from',
      id: 'from',
      label: 'First day',
      value: was,
      say: weekdayDay,
      empty: 'Choose a day',
      about: () => ({ today, max: today }),
    });
    input.setAttribute('aria-describedby', 'tracking-note');
    const note = h('.note', { id: 'tracking-note', 'aria-live': 'polite', hidden: true });
    const all = h(
      'button.quiet.go',
      { type: 'button', onclick: () => (input.set(''), p.changed(), input.focus()) },
      'Track everything instead',
    );
    const act = saveButton();
    const form = saving(p, act, { save: () => api('PUT', '/api/tracking', { from: input.value }) });
    let asked = 0;
    p.changed = () => {
      marks(form, act, input.value !== was);
      all.hidden = !input.value;
      preview();
    };
    // How many purchases the day would hide, from the server, which is the one that knows.
    async function preview() {
      const mine = ++asked;
      // What the note says is of the day before.
      note.hidden = true;
      // The day that is saved hides what it hides already.
      if (input.value === was) return;
      try {
        const { hidden } = await api('POST', '/api/tracking/preview', { from: input.value });
        if (mine !== asked) return;
        note.replaceChildren(
          ...(!input.value
            ? [h('b', 'Everything will be shown.'), ' Whatever was hidden comes back as it was.']
            : hidden
              ? [
                  h('b', `${hidden.toLocaleString('en-IE')} older ${hidden === 1 ? 'purchase' : 'purchases'} will be hidden.`),
                  ' Still kept.',
                ]
              : [h('b', 'Nothing will be hidden.'), ' No purchase is older than this day.']),
        );
        if (note.hidden) {
          note.hidden = false;
          move(note, [
            { opacity: 0, transform: 'translateY(8px)' },
            { opacity: 1, transform: 'none' },
          ]);
        }
      } catch (failure) {
        if (mine !== asked) return;
        note.hidden = failure.code === 'future';
        if (failure.code === 'future') refuse(failure, form);
        else note.replaceChildren(UNCHECKED);
      }
    }
    form.append(kit.field('First day', input), note, h('div', all));
    p.changed();
    return page('Tracking from', form, act);
  }

  const MOST_BUDGET = 1e12; // the most the server takes, in the currency's smallest unit
  const UNCHECKED = 'Couldn’t check what this changes.';

  const weekdayDay = (date) =>
    day(date, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });

  // What a server refusal says, beside the field it is about.
  const REFUSED = {
    future: ['from', 'Choose today or an earlier day.'],
    'same-day': ['first', 'Another budget already begins on this day. Choose another day.'],
    'only-budget': ['remove', 'This is the only budget, so it can’t be removed.'],
    'name-taken': ['name', 'Another category already has that name.'],
  };
  function beside(input, text) {
    const holder = input.closest('.field') || input.closest('.row') || input.parentNode;
    $('.wrong', holder)?.remove();
    holder.append(h('small.wrong', { role: 'alert' }, text));
    shake(input);
  }
  function refuse(failure, form) {
    const [name, text] = REFUSED[failure.code] || [];
    const input = name && form.elements[name];
    if (input) beside(input, text);
    else explain(failure, form);
  }

  // ---- budgets over time

  const BEGINNING = 'beginning';
  const keyOfBudget = (entry) => entry.first || BEGINNING;
  // An earlier budget comes translated at the rate of its own time, one of several it had: so it is only about that.
  const earlierCash = (entry) =>
    entry.translated === null ? wholeCash(entry.amount, entry.currency) : `~${wholeCash(entry.translated, entry.rate.to)}`;
  const entryTitle = (entry) => {
    if (entry.amount !== null) {
      const cash = entry.phase === 'earlier' ? earlierCash(entry) : shownCash(entry.amount, entry.currency);
      return `${cash} ${entry.matched ? rhythm(entry) : `a ${entry.every}`}`;
    }
    if (entry.phase === 'now') return budgetTitle();
    return entry.phase === 'earlier' ? 'No budget' : 'No regular transfer yet';
  };
  const titled = (entry) => [
    entryTitle(entry),
    entry.phase === 'earlier'
      ? entry.translated !== null && bankFigure(entry.amount, entry.currency, entry.rate)
      : bankCash(entry.amount, entry.currency),
  ];
  // The transfer's name up to its first comma; the whole of it only where two budgets would read the same.
  const entryKind = (entry, all = []) => {
    // A name its owner gave an account is never cut; the bank's label is.
    const cut = (source) =>
      house.banks.some((bank) => bank.accounts.some((account) => account.bank_name && account.name === source))
        ? source
        : source?.split(', ')[0];
    const short = cut(entry.source);
    const alike = all.some((one) => one !== entry && cut(one.source) === short);
    return entry.matched ? `Matched automatically${short ? `, from ${alike ? entry.source : short}` : ''}` : 'Set by hand';
  };
  function entryDays(entry) {
    const { first, last, phase } = entry;
    if (phase === 'later') return `From ${weekdayDay(first)}`;
    if (phase === 'now') return first ? `Since ${longDay(first)}` : 'From the beginning';
    return `${first ? longDay(first) : 'The beginning'} to ${longDay(last)}`;
  }

  function budgetsPage() {
    const { entries } = house.budgets;
    const row = (entry) =>
      goRow('budget', keyOfBudget(entry), null, titled(entry), [entryDays(entry), entryKind(entry, entries)]);
    const group = (title, phase) => {
      const them = entries.filter((entry) => entry.phase === phase);
      return (
        them.length > 0 && [
          h('h2.lab', title),
          them.map((entry) => {
            const one = row(entry);
            if (phase === 'now') one.classList.add('current');
            return one;
          }),
        ]
      );
    };
    const add = goRow('budget', 'new', h('span.av.plus', icons.plus()), 'Add a budget', []);
    add.classList.add('add');
    return page(
      'Budgets',
      [
        !entries.length && h('p.hint.under', 'No budget has been set yet.'),
        group('Later', 'later'),
        group('Now', 'now'),
        group('Earlier', 'earlier'),
        h('.adds', add),
      ],
      null,
    );
  }

  // The weekday of a day, 1 for Monday, or its day of the month.
  const dayOf = (date, every) =>
    every === 'month' ? +date.slice(8) : ((new Date(`${date}T00:00:00Z`).getUTCDay() + 6) % 7) + 1;

  // Whether a period of this rhythm begins on the date. A month's last day stands for a later day it lacks.
  const beginsOn = (date, every, on) =>
    every === 'day' ||
    dayOf(date, every) === on ||
    (every === 'month' && dayOf(date, every) < on && dayOf(addDays(date, 1), every) === 1);
  // The first such date from this one, going on (1) or back (-1).
  function nearest(date, every, on, step) {
    while (!beginsOn(date, every, on)) date = addDays(date, step);
    return date;
  }

  // One budget, to add or to change.
  function budgetPage(p) {
    const isNew = p.id === 'new';
    const { entries } = house.budgets;
    const entry = isNew ? null : entries.find((one) => keyOfBudget(one) === p.id);
    if (!isNew && !entry) {
      return page(
        'Budget',
        h('.none', h('h3', 'This budget is no longer here')),
        null,
      );
    }
    const now = house.budget;
    const currency = entry?.currency.code ? entry.currency : now.currency;
    // The transfer in use, or the one the app would follow once matching is on again.
    const usual = (inUse() || now.transfers.find((one) => one.choice))?.id || '';
    const draft = {
      first: entry ? entry.first : view.page.today,
      matched: entry?.matched ?? false,
      pick: entry?.pick || usual,
      amount: entry && !entry.matched ? entry.amount : null,
      // Set by hand, an automatic budget starts from its weeks, as the days it was frozen in were never its own.
      every: entry && !entry.matched ? entry.every : entry?.every === 'month' ? 'month' : 'week',
      day: entry?.day || 1,
    };
    // Only the budget that has no first day may go without one.
    const mayBlank = entry?.first === '';
    const transfer = () => now.transfers.find((one) => one.id === draft.pick);
    const pickOf = (id) => (now.transfers.find((one) => one.id === id)?.choice ? '' : id);
    const dayFor = () => {
      if (draft.matched && transfer()) return transfer().day;
      return draft.every === 'day' ? 0 : draft.first ? dayOf(draft.first, draft.every) : draft.day;
    };
    const change = () => ({
      first: draft.first,
      matched: draft.matched,
      pick: draft.matched ? pickOf(draft.pick) : '',
      amount: draft.matched ? 0 : draft.amount || 0,
      every: draft.matched && transfer() ? transfer().every : draft.every,
      day: dayFor(),
    });
    const complete = () => (draft.first || mayBlank) && (draft.matched || draft.amount > 0);
    const isChanged = () =>
      isNew
        ? complete()
        : draft.first !== entry.first ||
          draft.matched !== entry.matched ||
          (draft.matched
            ? draft.pick !== (entry.pick || usual) ||
              // Days frozen before its transfer was known have another rhythm than the transfer's.
              (entry.matched && !!transfer() && transfer().every !== entry.every)
            : draft.amount !== entry.amount || draft.every !== entry.every || draft.day !== entry.day);

    const act = saveButton(isNew ? 'Add' : 'Save');
    // The budget of today, changed where it stands, is the budget of the past periods it covers too, so those
    // are asked about: 'now' starts a budget of its own with this period, 'all' changes this one.
    let choice = null;
    let deciding = false;
    const reachesBack = () => entry?.phase === 'now' && isChanged();
    // With none before it, a budget moved later leaves the weeks it had with none. The list is newest first.
    const movesFirst = () => !isNew && entries.at(-1) === entry && draft.first > entry.first;
    // The day there is a budget again: the one picked, or the next budget's where the pick is past its start.
    const budgetAgain = () => (entry.last && draft.first > entry.last ? addDays(entry.last, 1) : draft.first);
    // Unless no week that can be seen would be left without a budget.
    const leavesWithout = (o) => movesFirst() && budgetAgain() > view.page.trackFrom && o.span?.from < budgetAgain();
    // The first day of the present period, which the figures give cut where tracking began inside it.
    function periodStart() {
      const { first: start } = view.page.period;
      if (start !== view.page.trackFrom) return start;
      const uncut = nearest(start, entry.every, entry.day, -1);
      return uncut > entry.first ? uncut : entry.first;
    }
    // The budget from now on: the draft, begun on the first day of its rhythm from this period's start, or
    // from the later day it was given.
    function fromNow() {
      const start = periodStart();
      const base = draft.first > start ? draft.first : start;
      if (draft.matched) {
        // A week begun before the transfer's day would have its amount, and the next one would have it again.
        const t = !(draft.first > start) && transfer();
        return { ...change(), first: t ? nearest(base, t.every, t.day, 1) : base };
      }
      // A day left alone stays as stored: the 31st is not the 28th its first day happens to be.
      const kept = draft.first === entry.first && draft.every === entry.every && (draft.first || draft.day === entry.day);
      const on = draft.every === 'day' ? 0 : kept ? entry.day : dayFor();
      return { ...change(), first: nearest(base, draft.every, on, 1), day: on };
    }
    // The budget that stays on for the earlier weeks hands over on its transfer's day, or one would count twice.
    function afterKeeping() {
      const t = draft.matched && transfer();
      return { ...change(), ...(t && { first: nearest(draft.first, t.every, t.day, 1) }) };
    }
    // Whether the budget kept from that day is this one over again.
    function isTwin() {
      const kept = afterKeeping();
      return (
        draft.matched === entry.matched &&
        kept.every === entry.every &&
        (draft.matched ? draft.pick === (entry.pick || usual) : draft.amount === entry.amount && kept.day === entry.day)
      );
    }
    function askEarlier(go) {
      const heading = `What about earlier ${entry.every}s?`;
      const none = `No budget before ${shortDay(budgetAgain())}`;
      // Past the next budget's start, there are no weeks left for this one to be kept before.
      if (budgetAgain() < draft.first) {
        return budget.ask({ heading, yes: none, no: 'Keep editing', act: async () => go('all') });
      }
      const twin = isTwin();
      const { first: begins } = afterKeeping();
      budget.ask({
        heading,
        yes:
          twin || begins === draft.first
            ? `Keep it for earlier ${entry.every}s`
            : `Start on ${shortDay(begins)}, keep earlier ${entry.every}s`,
        no: none,
        plain: true,
        // A second budget like this one would change nothing, so there is nothing to save.
        act: async () => {
          if (twin) return void setTimeout(() => top() === p && pop(), 420);
          if (!cutsNext(afterKeeping().first)) go('keep');
        },
        other: () => go('all'),
      });
    }
    // Begun after the next budget does, it would cut that one short and leave this one as it is.
    function cutsNext(begins) {
      if (!entry.last || begins <= entry.last) return false;
      const next = day(addDays(entry.last, 1), { weekday: 'short', day: 'numeric', month: 'short' });
      beside(form.elements.day || first, `The next budget begins first, on ${next}.`);
      return true;
    }
    async function decide() {
      if (deciding) return;
      deciding = true;
      // Read at the press: the note can arrive while this waits for its own answer.
      const read = heard === told;
      const asked = JSON.stringify(change());
      const answered = () => (known?.values === asked ? known.outlook : undefined);
      let outlook;
      try {
        // An answer for these very values serves, however late it came.
        outlook = await (answered() ||
          Promise.race([api('POST', `/api/budgets/${p.id}/preview`, change()).then((o) => learn(asked, o)), wait(8000)]));
        outlook ||= answered();
      } catch (failure) {
        return refuse(failure, form);
      } finally {
        deciding = false;
      }
      if (top() !== p || JSON.stringify(change()) !== asked) return;
      // No answer: say so, and let the next press ask again.
      if (!outlook) return unchecked();
      const go = (chosen) => {
        choice = chosen;
        form.requestSubmit();
      };
      if (leavesWithout(outlook)) return askEarlier(go);
      // Saved with no question, it is the note that says what changes.
      // A note that came only since the press is left up to be read, and the next press saves.
      const quietly = (chosen) => {
        if (heard !== told) return hold();
        if (read || note.hidden) return go(chosen);
        note.scrollIntoView({ block: 'nearest', behavior: kit.calm() ? 'auto' : 'smooth' });
      };
      if (!reachesBack()) return quietly('all');
      const current = view.page.period;
      if (!current || !outlook.span || outlook.span.from >= periodStart()) return quietly('all');
      // A new start that “From …” could not keep, being before this period or the only change, is saved as
      // written, as the note above Save says.
      const dateAlone =
        draft.matched === entry.matched &&
        (draft.matched
          ? draft.pick === (entry.pick || usual)
          : draft.amount === entry.amount &&
            draft.every === entry.every &&
            (draft.every === 'day' || draft.day === entry.day));
      if (draft.first !== entry.first && (dateAlone || draft.first < periodStart())) return quietly('all');
      const { first: begins } = fromNow();
      if (cutsNext(begins)) return;
      const seen = outlook.changes - outlook.hidden;
      // Every earlier week it would change is hidden, so they are left as they are.
      if (outlook.hidden && seen <= 1 && !(outlook.span.to < periodStart())) return quietly('now');
      const from =
        begins === periodStart()
          ? `From ${current.every === 'day' ? 'today' : `this ${current.every}`}`
          : `From ${day(begins, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(begins, view.page.today) })}`;
      budget.ask({
        heading: `Change earlier ${current.every}s too?`,
        yes: from,
        no: `All ${seen} ${outlook.length || 'period'}s too`,
        plain: true,
        act: async () => go('now'),
        other: () => go('all'),
      });
    }
    const form = saving(p, act, {
      check: () => {
        if (!draft.first && !mayBlank) {
          beside(first, 'Choose the day it starts on.');
          return false;
        }
        if (!draft.matched && !(draft.amount > 0)) {
          explain(new kit.Failure('bad-request', 'amount'), form);
          return false;
        }
        if (choice) return true;
        if (!reachesBack() && !movesFirst()) return heard === told || hold();
        decide();
        return false;
      },
      save: () => {
        const chosen = choice;
        choice = null;
        // A preview still to come would be of the budgets as they were.
        clearTimeout(timer);
        asked++;
        if (isNew) return api('POST', '/api/budgets', change());
        if (chosen === 'keep') return api('POST', '/api/budgets', afterKeeping());
        if (chosen !== 'now') return api('PUT', `/api/budgets/${p.id}`, change());
        const added = fromNow();
        // Where this budget began on that very day, it is the one to change.
        return added.first === entry.first
          ? api('PUT', `/api/budgets/${p.id}`, added)
          : api('POST', '/api/budgets', added);
      },
    });
    const note = h('.note', { hidden: true, 'aria-live': 'polite' });
    p.changed = () => {
      marks(form, act, isChanged());
      preview();
    };

    // What the change would do, from the server, as it alone works out the days.
    let asked = 0;
    let timer;
    let told = '';
    // The values the note has answered, and those a press of Save is waiting for it to answer.
    let heard = '';
    let waiting = '';
    // The last answer about a change, and the values it was about.
    let known;
    const learn = (values, outlook) => (known = { values, outlook }).outlook;
    function hold() {
      const mine = asked;
      const values = told;
      waiting = values;
      // A preview with no answer must not keep the budget from being saved.
      setTimeout(() => {
        if (mine === asked && waiting === values) unchecked();
      }, 8000);
      return false;
    }
    function unchecked() {
      heard = told;
      waiting = '';
      note.replaceChildren(UNCHECKED);
      note.hidden = false;
    }
    function preview() {
      clearTimeout(timer);
      const mine = ++asked;
      // What the note says is of other values.
      const values = JSON.stringify(change());
      if (values !== told) {
        note.hidden = true;
        heard = waiting = '';
      }
      told = values;
      if (!complete() || (!isNew && !isChanged())) {
        note.hidden = true;
        return;
      }
      timer = setTimeout(async () => {
        try {
          const path = isNew ? '/api/budgets/preview' : `/api/budgets/${p.id}/preview`;
          const outlook = learn(values, await api('POST', path, change()));
          if (mine !== asked) return;
          $('.wrong', first.closest('.field'))?.remove();
          const words = outlookWords(outlook);
          const was = note.hidden;
          note.hidden = !words.length;
          note.replaceChildren(...words);
          if (was && !note.hidden) {
            move(note, [
              { opacity: 0, transform: 'translateY(8px)' },
              { opacity: 1, transform: 'none' },
            ]);
          }
          const pressed = waiting === values;
          heard = values;
          waiting = '';
          if (!pressed || top() !== p) return;
          if (note.hidden) form.requestSubmit();
          else note.scrollIntoView({ block: 'nearest', behavior: kit.calm() ? 'auto' : 'smooth' });
        } catch (failure) {
          if (mine !== asked) return;
          heard = values;
          waiting = '';
          note.hidden = failure.code === 'same-day';
          if (failure.code === 'same-day') refuse(failure, form);
          else note.replaceChildren(UNCHECKED);
        }
      }, 250);
    }

    // The budget before this one, which ends the day before it begins.
    const earlier = () =>
      entries
        .filter((one) => one !== entry && one.first < draft.first)
        .sort((a, b) => a.first.localeCompare(b.first))
        .at(-1);
    function outlookWords(o) {
      const words = [];
      // Where one of two answers is still to be chosen, what changes is not yet known.
      const either = leavesWithout(o) && budgetAgain() === draft.first;
      if (o.changes && !either) {
        const unit = o.length || 'period';
        const today = view.page.today;
        const present = o.changes === 1 && o.span && o.span.from <= today && !(o.span.to < today);
        words.push(
          o.changes === 1 ? 'Changes ' : 'Changes the ',
          h(
            'b',
            present ? (unit === 'day' ? 'today' : `this ${unit}`) : `${o.changes} ${o.changes === 1 ? unit : `${unit}s`}`,
          ),
          o.span ? ` from ${longDay(o.span.from)}${o.span.to ? ` to ${longDay(o.span.to)}` : ''}. ` : '. ',
        );
        if (o.hidden) {
          const some = o.hidden === o.changes ? (o.changes === 1 ? 'It is' : 'All of them are') : `${o.hidden} of them ${o.hidden === 1 ? 'is' : 'are'}`;
          words.push(`${some} before the tracking start, so not shown now. `);
        }
      }
      // Where the budget begins matters when it is new or when its periods would begin on other days.
      const same =
        !isNew &&
        draft.first === entry.first &&
        draft.matched === entry.matched &&
        o.every === entry.every &&
        o.day === entry.day;
      if (same) return words;
      if (o.every === 'day') words.push('Every day is a period of its own. ');
      else if (o.every === 'week') {
        words.push('A new week starts every ', h('b', WEEKDAYS[o.day - 1]));
        words.push(draft.matched ? ', the day its transfer comes. ' : ', the day you picked. ');
      } else {
        words.push('A new month starts on the ', h('b', ordinal(o.day)));
        words.push(
          draft.matched
            ? ', the day its transfer comes. '
            : ', the day you picked. In a shorter month, it starts on its last day. ',
        );
      }
      const was = earlier();
      if (o.before && !(was && was.amount === null)) {
        words.push(`${was && was.amount !== null ? entryTitle(was) : 'The budget before it'} ends on ${weekdayDay(o.before)}. `);
      }
      // Only one of two answers may open with a short period.
      if (o.opens && !either) {
        words.push(
          `It opens with a short period until ${weekdayDay(addDays(o.opens, -1))}, and its first whole one begins on ${weekdayDay(o.opens)}. `,
        );
      }
      words.push(o.until ? `This one runs until ${weekdayDay(o.until)}.` : 'This one runs until you add another.');
      return words;
    }

    const input = kit.dateField({
      name: 'first',
      id: 'first',
      label: 'Starts from',
      value: draft.first,
      say: weekdayDay,
      empty: mayBlank ? 'From the beginning' : 'Choose a day',
      about: () => ({ today: view.page.today, clear: mayBlank && !!input.value }),
    });
    input.setAttribute('aria-describedby', 'budget-note');
    note.id = 'budget-note';
    const first = input;
    input.addEventListener('input', () => {
      draft.first = input.value;
      startsOn();
      p.changed();
    });

    const toggle = h('input.switch', {
      type: 'checkbox',
      role: 'switch',
      id: 'matched',
      checked: draft.matched,
    });
    toggle.addEventListener('change', () => {
      draft.matched = toggle.checked;
      // Set by hand, the fields start from what was matched.
      if (!draft.matched && draft.amount === null) draft.amount = transfer()?.amount ?? inUse()?.amount ?? null;
      swap();
      p.changed();
    });
    const part = h('div');
    function swap(still) {
      part.replaceChildren(...(draft.matched ? matchedParts() : handParts()).filter(Boolean));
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

    // Set for an earlier budget that is translated, whose own rate this page goes by.
    const past = entry && entry.translated !== null ? entry : null;

    // The transfer that is the budget, or would be once saved.
    function found() {
      const kept = entry?.matched && entry.amount !== null && draft.pick === (entry.pick || usual) && { ...entry, from: entry.source, last: '' };
      // An earlier budget had its own amount, not what the transfer brings now, and reads as it does in the list.
      const had = entry?.phase === 'earlier' && kept;
      const shown = had || transfer() || kept;
      return shown
        ? h(
            '.found',
            h(
              'b',
              h(
                'button',
                { type: 'button', 'aria-label': `Set ${had ? earlierCash(entry) : shownCash(shown.amount, currency)} by hand`, onclick: () => setByHand(shown) },
                had ? earlierCash(entry) : shownCash(shown.amount, currency),
                had ? past && bankFigure(past.amount, past.currency, past.rate) : bankCash(shown.amount, currency),
                icons.pencil(),
              ),
            ),
            h('span', [rhythm(shown), shown.from && `, from ${shown.from}`]),
            shown.last &&
              h(
                'small',
                `Last arrived on ${day(shown.last, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(shown.last, view.page.today) })}`,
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

    // The pressed amount opens what the switch opens, ready to type over; only Save keeps it.
    function setByHand({ amount, every, day: on }) {
      Object.assign(draft, { amount, every, day: on });
      toggle.click();
      $('input[name=amount]', part)?.focus();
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
              title: [`${shownCash(one.amount, currency)} ${rhythm(one)}`, bankCash(one.amount, currency)],
              hint: `${one.from ? `From ${one.from}` : one.own ? 'From one of your accounts' : 'From outside'}${one.choice ? ', the app’s choice' : ''}`,
            })),
            draft.pick,
          ),
        several && h('p.hint.after', 'If its amount changes, the budget follows.'),
      ];
    }

    // Only a budget from the beginning has no first day to take its weekday or day of the month from.
    const starts = h('div');
    function startsOn() {
      if (draft.first || draft.matched || draft.every === 'day') return starts.replaceChildren();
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
      starts.replaceChildren(kit.field('Starts on', control, isMonth && 'In a shorter month, its last day'));
    }

    function handParts() {
      const symbol = currencySymbol(currency.code);
      const amount = h('input', {
        type: 'text',
        name: 'amount',
        inputmode: currency.decimals ? 'decimal' : 'numeric',
        autocomplete: 'off',
        'aria-label': 'Amount',
        value: draft.amount
          ? kit.writeNumber(draft.amount / 10 ** currency.decimals, currency.decimals, { least: 0, grouped: true })
          : '',
      });
      const translated = h('small.bankfig', { 'aria-hidden': 'true' });
      // Not a .wrong, which typing takes away from a field.
      const unfit = h('small.unfit', { id: 'amount-unfit', role: 'alert', hidden: true });
      amount.setAttribute('aria-describedby', unfit.id);
      const check = () => {
        const typed = amount.value.trim();
        const value = kit.parseAmount(typed, currency.decimals);
        // A number past what a browser counts exactly is not read at all.
        const over = value > MOST_BUDGET || (value === null && /^\d{14,}([.,]\d*)?$/.test(typed.replace(/[\s,]/g, '')));
        const said = over
          ? 'That amount is too large.'
          : !typed || value > 0
            ? ''
            : value === 0 || typed.startsWith('-')
              ? 'Type an amount above 0.'
              : 'Type a plain number, such as 300.';
        unfit.textContent = said;
        unfit.hidden = !said;
        // An earlier budget with no saved rate has none: today’s is not its own.
        const line = entry?.phase === 'earlier' ? (past?.rate ?? null) : house.rate;
        const shown = !over && value > 0 && inOwn(value, currency, line);
        translated.textContent = shown ? `${past ? '~' : ''}${shown}${rateDay(line)}` : '';
      };
      amount.addEventListener('input', () => {
        const value = kit.parseAmount(amount.value, currency.decimals) ?? 0;
        draft.amount = value > MOST_BUDGET ? 0 : value;
        check();
      });
      check();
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
          // A weekday's number means nothing in a month, nor a day of the month in a week.
          draft.day = every === 'day' ? 0 : every === entry?.every ? entry.day : 1;
          startsOn();
          move(starts, [{ opacity: 0 }, { opacity: 1 }], { duration: 300 });
          p.changed();
        },
        'How often',
        true,
      );
      const sum = kit.field(
        ['Amount', translated],
        vars(h('span.money', symbol && h('span.unit', { 'aria-hidden': 'true' }, symbol), amount), {
          '--unit': symbol ? symbol.length : 0,
        }),
      );
      sum.append(unfit);
      return [
        sum,
        h('.field', h('b', 'How often'), often),
        starts,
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
    const remove = h(
      'button.quiet.leave',
      { type: 'button', name: 'remove', onclick: () => removeBudget(entry, remove) },
      'Remove this budget',
    );
    form.append(
      kit.field('Starts from', input),
      h(
        '.row',
        h(
          'label.t',
          { for: 'matched' },
          h('b', 'Match automatically'),
        ),
        toggle,
      ),
      part,
      note,
    );
    swap(true);
    if (isNew || isChanged()) p.changed();
    return page(isNew ? 'New budget' : 'Budget', [form, !isNew && h('div', remove)], act);
  }

  function removeBudget(entry, button) {
    if (house.budgets.entries.length < 2) return beside(button, REFUSED['only-budget'][1]);
    const before = house.budgets.entries.filter((one) => one.first < entry.first).length > 0;
    budget.ask({
      heading: `Remove ${entryTitle(entry)}?`,
      body: `${before ? 'The budget before it carries on over its days.' : 'Its days have no budget after this.'} The periods it covers are worked out again.`,
      yes: 'Remove budget',
      no: 'Keep it',
      act: async () => {
        try {
          await api('DELETE', `/api/budgets/${keyOfBudget(entry)}`);
        } catch (failure) {
          if (failure.code !== 'only-budget') throw failure;
          return beside(button, REFUSED['only-budget'][1]);
        }
        await readAgain();
        setTimeout(pop, 420);
      },
    });
  }

  // ---- one bank: which of its accounts count, its access, and disconnecting it

  function bankPage(p) {
    const bank = house.banks.find((one) => one.id === p.id);
    if (!bank) return page('Bank', h('.none', h('h3', 'This bank is no longer connected')));
    // What counts at the other banks stays as it is.
    const elsewhere = house.banks
      .filter((one) => one !== bank)
      .flatMap((one) => one.accounts)
      .filter((account) => account.counts);
    const theirs = elsewhere.find((account) => account.currency)?.currency;
    const act = saveButton();
    const ticked = () => $$('input[name=account]:checked', form).map((input) => input.value);
    const was = bank.accounts.filter((account) => account.counts).map((account) => account.id);
    // The accounts the admin may see, by id, once read; until then every one of theirs counts as private.
    // null until the accounts are read.
    let seen = null;
    let agreed = [];
    const toShare = () =>
      bank.accounts.filter(
        (account) =>
          !account.owner &&
          !account.counts &&
          ticked().includes(account.id) &&
          !sharedWithAll(seen?.get(account.id)),
      );
    const sharedWithAll = (row) =>
      house.people.every((one) => one.id === view.page.me || row?.viewers?.includes(one.id));
    const form = saving(p, act, {
      check: () => {
        const ask = toShare().filter((account) => !agreed.includes(account.id));
        if (!ask.length) return true;
        askToShare(ask.map(nameOfAccount), () => {
          agreed = toShare().map((account) => account.id);
          form.requestSubmit();
        });
        return false;
      },
      save: () =>
        api('PUT', '/api/accounts', {
          accounts: [...elsewhere.map((one) => one.id), ...ticked()],
          was: [...elsewhere.map((one) => one.id), ...was],
          confirm: toShare().map((account) => account.id),
        }),
    });
    p.changed = () => {
      agreed = [];
      sayWhoSees();
      marks(form, act, ticked().sort().join() !== [...was].sort().join());
    };

    function why(account) {
      if (!account.currency) return 'In several currencies, so it can’t count';
      if (account.state !== 'open') return 'Can’t be read';
      if (theirs && account.currency !== theirs)
        return `In ${account.currency}, and the others count in ${theirs}`;
      return '';
    }
    // The row ends in the account's number, so its name needs it only beside a reason.
    const nameOfAccount = (account) => toldApart(account, bank.accounts) || KINDS[account.kind] || 'Account';
    const inputs = new Map();
    const rows = bank.accounts.map((account) => {
      const kind = KINDS[account.kind] || 'Account';
      // Of someone else's account only its name and whose it is are known here.
      const reason = account.owner ? whose(account) : why(account);
      const off = !account.counts && !!reason;
      const hint = h('span.hint', reason || (account.ending ? `${kind} ending ${account.ending}` : kind));
      const input = h('input', {
        type: 'checkbox',
        name: 'account',
        value: account.id,
        checked: account.counts,
        disabled: off,
      });
      const row = h(
        `label.way.plain${off ? '.off' : ''}`,
        input,
        h(
          'span.t',
          h('b', reason ? nameOfAccount(account) : account.name || kind),
          hint,
        ),
        h('span.tickbox.square', icons.tick()),
      );
      inputs.set(account.id, { input, row, hint, said: hint.textContent });
      return row;
    });
    form.append(h('.ways', rows));
    // Which of your own only you see. One that never counted may be shown to some by name.
    function sayWhoSees() {
      if (!seen) return;
      for (const account of bank.accounts) {
        const { input, hint, said } = inputs.get(account.id);
        if (account.owner) continue;
        const named = !account.counts && budget.seenWords(seen.get(account.id)?.viewers || []);
        hint.textContent = input.checked ? said : `${said} · ${named || 'Only you'}`;
      }
    }
    // What was ticked and not saved when the page was drawn again, put back where it can still be ticked.
    const { kept } = p;
    delete p.kept;
    function retick(id) {
      const input = inputs.get(id)?.input;
      if (!input || input.disabled || !kept?.has(id)) return;
      input.checked = kept.get(id);
      p.changed();
    }
    kept?.forEach((on, id) => retick(id));

    api('GET', '/api/accounts').then(
      ({ accounts }) => {
        seen = new Map(accounts.map((account) => [account.id, account]));
        // One of another's that the admin may see can be ticked; the server refuses it unless everyone does.
        for (const account of bank.accounts) {
          if (!account.owner || !seen.has(account.id)) continue;
          const { input, row } = inputs.get(account.id);
          input.disabled = false;
          row.classList.remove('off');
          retick(account.id);
        }
        sayWhoSees();
      },
      // Without it, nothing of another's can be ticked and each of the admin's own is asked about.
      () => {},
    );

    function whose(account) {
      const name = house.people.find((one) => one.id === account.owner)?.name || 'Someone';
      return `${name}’s account${account.counts ? '' : '. It can count once everyone sees it.'}`;
    }
    const access = bank.connected
      ? `Until ${longDay(bank.accessEnds)}`
      : bank.accessEnds
        ? 'Access has run out'
        : 'Not approved yet';
    return page(
      bank.name,
      [
        bank.accounts.length > 0 && h('h2.sec', 'Shared by everyone'),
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
        h('button.quiet.leave', { onclick: (e) => disconnect(p, e.currentTarget) }, `Disconnect ${bank.name}`),
      ],
      act,
    );
  }

  function askToShare(names, share) {
    budget.ask({
      heading: names.length === 1 ? `Share ${names[0]} with everyone?` : 'Share these accounts with everyone?',
      body: `Everyone in the household will see the balance and transactions of ${both(names)}, people added later too.`,
      yes: 'Share and save',
      no: names.length === 1 ? 'Keep it private' : 'Keep them private',
      act: async () => share(),
    });
  }

  // Two the bank labels alike are told apart by their endings. Another's name holds its own.
  const toldApart = (account, all) =>
    account.ending && all.some((one) => one !== account && one.name === account.name)
      ? `${account.name} ending ${account.ending}`
      : account.name;

  // What disconnecting takes with it that is someone else's: of those accounts only the name and whose it is.
  function othersAt(bank) {
    const theirs = [...bank.accounts.filter((account) => account.owner), ...(bank.gone || [])].map(
      (account) => `${account.name}, which is ${house.people.find((one) => one.id === account.owner)?.name || 'someone'}’s,`,
    );
    if (!theirs.length) return '';
    return ` ${both(theirs)} ${theirs.length === 1 ? 'goes' : 'go'} too.`;
  }

  // Settings is read again first, as an account may have been given away on another device.
  async function disconnect(p, button) {
    button.disabled = true;
    let bank;
    let plan;
    try {
      // Without the plan read, the question keeps its words about it.
      [, plan] = await Promise.all([readHouse(), api('GET', '/api/plan').catch(() => null)]);
      bank = house.banks.find((one) => one.id === p.id);
    } catch (failure) {
      return toast(words(failure));
    } finally {
      button.disabled = false;
      button.focus({ preventScroll: true });
    }
    if (top() !== p) return;
    if (!bank) return fill(p);
    // The page behind the question shows what was just read.
    p.kept = new Map(
      $$('input[name=account]', p.el)
        .filter((input) => input.checked !== input.defaultChecked)
        .map((input) => [input.value, input.checked]),
    );
    const { scrollTop } = p.el;
    fill(p);
    p.el.scrollTop = scrollTop;
    $('.leave', p.el).focus({ preventScroll: true });
    const planned = !plan || plan.lines.some((line) => bank.accounts.some((one) => one.id === line.account?.id));
    const counts = (one) => one.accounts.some((account) => account.counts);
    // The budget's setting is kept, but shows nothing while no account counts.
    const stops = counts(bank) && !house.banks.some((one) => one !== bank && counts(one)) && house.budgets.current;
    budget.ask({
      heading: `Disconnect ${bank.name}?`,
      body: `Its purchases are deleted, with their notes, receipts and categories, yours included.${othersAt(bank)}${stops ? ' The budget stops until another account counts.' : ''} ${bank.name} may not give older entries again.${planned ? ` If your plan has lines paid through ${bank.name}, they are then ticked off by hand.` : ''}`,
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
    const countries = h('span');
    const search = h('input.search', {
      type: 'text',
      placeholder: 'Search banks',
      autocomplete: 'off',
      'aria-label': 'Search banks',
      oninput: () => filter(),
      onkeydown: (e) => e.key === 'Enter' && e.preventDefault(),
    });
    const list = h('div');
    const none = h('p.hint.empty', { hidden: true }, 'No bank by that name');
    // The chosen bank stays in sight whatever is searched for, as the button names it.
    function filter() {
      const wanted = search.value.trim().toLowerCase();
      const rows = $$('.way', list);
      let found = false;
      for (const row of rows) {
        const match = row.querySelector('b').textContent.toLowerCase().includes(wanted);
        found ||= match;
        row.hidden = !match && !row.querySelector('input').checked;
      }
      none.hidden = found || !rows.length;
    }
    const go = h('button.btn.main.wide', { type: 'submit', disabled: true }, h('span', 'Choose a bank'));
    const searching = kit.field('Bank', search);
    const foot = h('.foot', go);
    const form = h('form', { novalidate: true }, countries, searching, list, none, foot);
    const named = new Intl.DisplayNames(['en-IE'], { type: 'region' });
    let country = '';

    async function load(wanted) {
      country = wanted;
      none.hidden = true;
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
        const better = kit.bankCountry(answer.countries, wanted);
        if (better !== wanted) return load(better);
        const first = !countries.firstChild;
        const fill = () => {
          countries.replaceChildren(
            kit.field(
              'Country',
              kit.select(
                { name: 'country', onchange: (e) => load(e.target.value) },
                [
                  ...(wanted ? [] : [['', 'Choose a country']]),
                  ...answer.countries
                    .map((code) => [code, named.of(code)])
                    .sort((a, b) => a[1].localeCompare(b[1])),
                ],
                wanted,
              ),
            ),
          );
          if (!wanted) return list.replaceChildren();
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
        };
        // The first answer puts the country's field above the search, which glides down with the button.
        if (first) kit.swap(() => [...countries.children, searching, foot], fill);
        else fill();
        filter();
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
    load(house.banks.at(-1)?.country || '');
    return page(
      connectTitle(),
      [h('p.hint.under', 'Read only'), form],
      null,
    );
  }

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
    return page('Time zone', [h('p.hint.under', periodOf(length()).begins), search, list]);
  }

  function add(p) {
    let agreed = '';
    const form = kit.personForm(async (body) => {
      const way = [...house.ways, ...(house.olderWays || [])].find((one) => isCardLike(one) && one.last4 === body.last4);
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
    return page('Add a person', form);
  }

  const VIEWS = {
    profile: (p) =>
      person(p, personOf(view.page.me), true),
    person: (p) =>
      person(p, personOf(p.id)),
    settings,
    budgets: budgetsPage,
    budget: budgetPage,
    tracking: trackingPage,
    cards: cardsPage,
    bank: bankPage,
    connect: connectPage,
    zone,
    add,
  };

  Object.assign(budget, { stack, push, pop, leave, place, askHouse, forgetHouse, screen, register, views: VIEWS });
  Object.assign(budget, { bar, page, saveButton, marks, saving, goRow, segments });
}
