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
    seeing = null;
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
        // A page whose own change was just saved shows it already, and is not drawn again under the finger.
        const same = JSON.stringify(house) === JSON.stringify(answer);
        house = answer;
        freshen(same);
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
    // A page that opens in colour has its bar clear until something goes under it.
    el.addEventListener('scroll', () => el.classList.toggle('tight', el.scrollTop > 6), { passive: true });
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
    // On a page in colour it is what stands on the colour that comes in, not the colour.
    const parts = $('.in.sw', p.el) ? $$('.deck-in>*, .deck-body>*', p.el) : $$('.in>*', p.el).slice(1);
    parts
      .forEach((e, i) =>
        move(
          e,
          [
            { opacity: 0, translate: '26px 0' },
            { opacity: 1, translate: '0 0' },
          ],
          {
            duration: 620,
            delay: 70 + Math.min(i, 14) * 28,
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
    top()?.shown?.();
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
  // look adds classes: .sw is the colour from edge to edge with the paper drawn up over it, which every page of
  // Settings has.
  function screen({ title, card, body, look = '' }) {
    return h(`.in.deck${look}`, bar(title), h('header.deck-card', kit.sky(), h('.deck-in', card)), h('.deck-body', body));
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
  function freshen(same) {
    for (const [i, p] of stack.entries()) {
      if (same && !p.waits && p === top() && p.name !== 'profile') continue;
      if (p.waits) {
        fill(p);
        arrive(p);
      } else if (
        p.name === 'settings' ||
        (p.name === 'categories' && !p.editing) ||
        // What is being changed there stays.
        (['budgets', 'budget', 'bank'].includes(p.name) && !p.isSaving && !p.leaving && !$('form[data-changed]', p.el)) ||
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
    return plainPage(whoseCards(who), [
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

  // What this person sees of what is the admin's: a tick for each account and each thing kept by hand.
  function seesList(who) {
    const box = h('.facts');
    const holder = h('.sw-sees-list', section(`What ${who.name} sees`), box);
    const theirs = allAccounts().filter((account) => account.owner === who.id);
    const own = theirs.map((account) => {
      const [name, rest] = nameApart(account);
      return h('.row.fact', h('span.t', h('b', name), rest && h('small', rest)), h('span.val', `${who.name}’s own`));
    });
    box.append(...[68, 52, 60].map((width) => h('.bones', h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })))));
    readAccounts().then(
      ({ accounts, assets }) => {
        const mine = [
          ...accounts.map((one) => ({ one, path: 'accounts' })),
          ...(assets || []).map((one) => ({ one, path: 'assets' })),
        ].filter(({ one }) => one.mine);
        // What everyone sees comes first, then in the order the pages have.
        mine.sort((a, b) => !!b.one.counts - !!a.one.counts);
        box.replaceChildren(...mine.map(({ one, path }) => tick(one, path)), ...own);
        holder.hidden = !box.childElementCount;
      },
      (failure) => box.replaceChildren(h('p.hint', words(failure)), ...own),
    );
    function tick(one, path) {
      const input = h('input', { type: 'checkbox', name: 'sees', value: one.id, checked: one.counts || one.viewers.includes(who.id), disabled: !!one.counts });
      input.addEventListener('change', async () => {
        const last = newest(`sees/${one.id}/${who.id}`);
        const on = input.checked;
        try {
          await save(async () => {
            const was = one.viewers;
            const people = on ? [...new Set([...was, who.id])] : was.filter((id) => id !== who.id);
            const counted = path === 'accounts' && { counted: false, counts: false };
            await api('PUT', `/api/${path}/${encodeURIComponent(one.id)}/viewers`, { people, was, ...counted });
            one.viewers = people;
          });
        } catch {
          if (last()) input.checked = one.viewers.includes(who.id);
        }
      });
      return h(
        'label.row.fact.sw-tick',
        input,
        h('span.t', h('b', one.name || KINDS[one.kind] || 'Account')),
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
        canMove && seesList(who),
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
  function saving(p, button, { check = () => true, save, unsure, named, done, id = 'save' }) {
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
      // It shows its tick until it goes, and is not drawn again.
      p.leaving = true;
      form.removeAttribute('data-changed');
      button.classList.add('done');
      // Nothing is left to discard.
      if (p.asked?.isConnected) budget.shut();
      await Promise.all([readAgain(), done?.(), wait(620)]);
      if (top() === p) pop();
    });
    return form;
  }

  // ---- Settings

  // The length of the budget's period, which the words for looking back follow.
  const length = () => house.budget?.every || view.page.period?.every || 'week';

  const shortDay = (date) => day(date, { day: 'numeric', month: 'short', ...yearOf(date, view.page.today) });
  const longDay = (date) => day(date, { day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });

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

  // ---- the pieces of a page: a heading with what adds to it, and a line that says what is set and leads to it

  const section = (title, end) => h('.sw-sec', h('h2', title), end);
  const plus = (label, name, id) =>
    h('button.sw-plus', { type: 'button', 'aria-label': label, 'data-go': `${name}/${id ?? ''}`, onclick: () => push(name, id) }, icons.plus());
  function fact(name, id, title, value) {
    return h(
      'button.row.fact',
      { type: 'button', 'data-go': `${name}/${id ?? ''}`, onclick: () => push(name, id) },
      h('span.t', h('b', title)),
      h('span.val', value ?? ''),
      icons.arrow(),
    );
  }
  // A page with no colour of its own.
  function plainPage(...of) {
    const el = page(...of);
    el.classList.add('sw-plain');
    return el;
  }

  const KEY_HINTS = {
    none: 'No key',
    working: 'Working',
    refused: 'Key refused',
    untried: 'Not tried yet',
    'used-up': 'Until tomorrow',
  };

  const connectTitle = () => (house.banks.length ? 'Connect another bank' : 'Connect a bank');

  // How many limits, rules and regular payments there are, read as Settings opens and as it is come back to.
  const TALLIES = {
    limits: ['/api/limits', (answer) => answer.rows.length],
    rules: ['/api/rules', (answer) => answer.rules.length],
    regular: ['/api/regular', (answer) => answer.coming.length + answer.later.length],
  };
  const tally = {};
  function count(p) {
    for (const [name, [path, many]] of Object.entries(TALLIES))
      api('GET', path).then(
        (answer) => {
          tally[name] = many(answer);
          const holder = $(`[data-go="${name}/"] .val`, p.el);
          if (holder) holder.textContent = tally[name];
        },
        () => {},
      );
  }

  const EACH = { day: 'every day', week: 'every week', month: 'every month' };
  // The budget as one large line, and under it when it starts and which accounts it is about.
  function budgetLine() {
    const { current, next } = house.budgets;
    const wanted = current || house.budget;
    const counting = allAccounts().filter((account) => account.counts).map((account) => account.name || KINDS[account.kind] || 'an account');
    const { every, day: on, amount } = wanted;
    const starts = every === 'week' ? `On ${WEEKDAYS[on - 1]}s` : every === 'month' ? `On the ${ordinal(on)}` : 'Each morning';
    const into = counting.length ? `, into ${counting.length > 2 ? `${counting.length} accounts` : both(counting)}` : '';
    return h(
      'button.row.sw-grand',
      { type: 'button', 'data-go': 'budget/current', onclick: () => push('budget', 'current') },
      h(
        'span.t',
        amount !== null
          ? h('b', shownCash(amount, wanted.currency), ' ', h('u', EACH[every]))
          : h('b.sw-words', budgetTitle()),
        h('small', amount !== null ? `${starts}${into}` : wanted.matched ? 'It follows a transfer' : 'Choose how much, and how often'),
        amount !== null && bankCash(amount, wanted.currency),
        next && h('small', `${entryTitle(next)} from ${shortDay(next.first)}`),
      ),
      icons.arrow(),
    );
  }

  function settings(p) {
    const { banks, people, priceKey } = house;
    p.shown = () => count(p);
    if (!p.counted) {
      p.counted = true;
      count(p);
    }
    const bankRow = (bank) => {
      const days = daysLeft(bank);
      return h(
        'button.row.sw-bank',
        { type: 'button', 'data-go': `bank/${bank.id}`, onclick: () => push('bank', bank.id) },
        h(
          'span.t',
          h('b', bank.name),
          bank.connected ? h('small', leftSaid(days)) : h('small.problem', bank.accessEnds ? 'Needs reconnecting' : 'Not approved yet'),
        ),
        vars(h('span.sw-runs', { 'aria-hidden': 'true' }, h('i')), { '--v': `${(days / room(days)) * 100}%` }),
        icons.arrow(),
      );
    };
    const looks = lookBacks(length());
    return plainPage('Settings', [
      budgetLine(),
      section('People', plus('Add a person', 'add')),
      h(
        '.sw-folk',
        people.map((who) =>
          h(
            'button.row.sw-one',
            { type: 'button', 'data-go': `person/${who.id}`, onclick: () => push('person', who.id) },
            face(who, 'large'),
            h('span.t', h('b', who.name), h('small', looks.find(([value]) => value === who.lookBack)?.[1])),
          ),
        ),
      ),
      section('Banks', plus(connectTitle(), 'connect')),
      banks.length > 0 ? h('.facts', banks.map(bankRow)) : h('p.hint', 'None connected'),
      section('Spending'),
      h(
        '.facts',
        fact('categories', null, 'Categories', house.categories.length),
        fact('limits', null, 'Limits', tally.limits),
        fact('rules', null, 'Category rules', tally.rules),
        fact('regular', null, 'Regular payments', tally.regular),
      ),
      section('Share prices'),
      h(
        '.facts',
        fact('share-prices', null, 'Alpha Vantage', priceKey && [priceKey.state !== 'none' && h(`i.sw-dot${priceKey.state === 'working' ? '' : '.off'}`), KEY_HINTS[priceKey.state]]),
      ),
    ]);
  }

  const place_ = (zone) => zone.replaceAll('_', ' ');
  const zoneHint = (who) => (who.timeZone ? place_(who.timeZone) : `Automatic (${place_(kit.browserZone())})`);

  // ---- the day purchases are shown from

  function trackingPage(p) {
    const was = house.trackFrom;
    const today = view.page.today;
    const input = kit.dateField({
      name: 'from',
      id: 'from',
      label: 'Purchases since',
      value: was,
      say: longDay,
      empty: 'The beginning',
      cls: '.date.sw-bigdate',
      about: () => ({ today, max: today }),
    });
    input.setAttribute('aria-describedby', 'tracking-note');
    const note = h('.note', { id: 'tracking-note', 'aria-live': 'polite', hidden: true });
    const all = h(
      'button.btn.clear.wide',
      { type: 'button', onclick: () => (input.set(''), p.changed(), input.focus()) },
      h('span', 'Show everything'),
    );
    const act = saveButton();
    const form = saving(p, act, { save: () => api('PUT', '/api/tracking', { from: input.value }) });
    const foot = saveBar(note, act);
    let asked = 0;
    p.changed = () => {
      const isChanged = input.value !== was;
      marks(form, act, isChanged);
      foot.show(isChanged);
      // Out of sight it still takes its room, so that nothing jumps.
      all.classList.toggle('away', !input.value);
      all.inert = !input.value;
      preview();
    };
    // How many purchases the day would hide, from the server, which is the one that knows.
    async function preview() {
      const mine = ++asked;
      // The day that is saved hides what it hides already.
      if (input.value === was) return;
      try {
        const { hidden } = await api('POST', '/api/tracking/preview', { from: input.value });
        if (mine !== asked) return;
        note.replaceChildren(
          ...(!input.value
            ? [h('b', 'Everything'), ' comes back']
            : hidden
              ? ['Hides ', h('b', `${hidden.toLocaleString('en-IE')} older ${hidden === 1 ? 'purchase' : 'purchases'}`), ', none is deleted']
              : [h('b', 'Nothing'), ' is older than this day']),
        );
        note.hidden = false;
      } catch (failure) {
        if (mine !== asked) return;
        note.hidden = failure.code === 'future';
        if (failure.code === 'future') refuse(failure, form);
        else note.replaceChildren(UNCHECKED);
      }
    }
    form.classList.add('sw-form');
    form.append(
      h('header.deck-card', kit.sky(), h('.deck-in', h('p.sw-note', 'Purchases since'), h('.field.sw-amountfield', input), all)),
      h('.deck-body', h('p.hint', 'Older ones are hidden from every page, and kept.')),
      foot,
    );
    p.changed();
    return h('.in.deck.sw.sw-tracking', bar('Purchases'), form);
  }

  // The bar that comes up from the bottom once something is changed: what it does, and Save.
  function saveBar(...parts) {
    const foot = h('.sw-savebar', { inert: true }, parts);
    // It is inside its form. Named by its id, it would be the form of the page under this one.
    $('.save', foot).removeAttribute('form');
    foot.show = (on) => {
      foot.classList.toggle('on', on);
      foot.inert = !on;
    };
    return foot;
  }

  // The piggy looks over the bar, jumps for it once and is gone. Nothing waits for it but the page's going.
  function cheer(foot) {
    if (kit.calm() || !window.Piggy) return null;
    const holder = h('.sw-pig', { 'aria-hidden': 'true' });
    const box = document.createElement('div');
    holder.attachShadow({ mode: 'open' }).append(box);
    foot.append(holder);
    const pet = new Piggy(box);
    pet.start(() => {});
    pet.now(...pet.rise(false), ...pet.cheer(1, 16), pet.wait(0.3, 'happy'));
    // It goes with the page it is on.
    setTimeout(() => pet.stop(), 2600);
    return wait(1250);
  }

  const MOST_BUDGET = 1e12; // the most the server takes, in the currency's smallest unit
  const UNCHECKED = 'Couldn’t check what this changes.';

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
  // The other budgets over time, the accounts that count and the first day shown, under the budget of now.
  function aroundIt(entry) {
    const { entries } = house.budgets;
    const others = entries.filter((one) => one !== entry);
    const until = (one) =>
      one.phase === 'later' ? `from ${shortDay(one.first)}` : one.phase === 'now' ? 'now' : `until ${shortDay(one.last)}`;
    return [
      house.banks.some((bank) => bank.accounts.length) && [section('Accounts in the budget'), h('.facts', countRows(house.banks))],
      section(others.length ? 'Other budgets' : 'Earlier or later', plus('Add a budget', 'budget', 'new')),
      others.length > 0 && h('.facts', others.map((one) => fact('budget', keyOfBudget(one), titled(one), until(one)))),
      h('.facts.apart', fact('tracking', null, 'Purchases since', house.trackFrom ? shortDay(house.trackFrom) : 'The beginning')),
    ];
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

  // One budget, to add or to change. The one of now, opened from Settings, has what goes with it underneath.
  function budgetPage(p) {
    const under = stack[stack.indexOf(p) - 1]?.name;
    const isMain = under !== 'budget' && under !== 'budgets';
    const { entries, current, next } = house.budgets;
    const isCurrent = p.name === 'budgets' || p.id === 'current';
    const wanted = isCurrent ? (current || next) && keyOfBudget(current || next) : p.id;
    const entry = entries.find((one) => keyOfBudget(one) === wanted);
    const isNew = p.id === 'new' || (isCurrent && !entry);
    if (!isNew && !entry) return plainPage('Budget', h('.none', h('h3', 'This budget is no longer here')));
    const key = entry && keyOfBudget(entry);
    const now = house.budget;
    const currency = entry?.currency.code ? entry.currency : now.currency;
    // The transfer in use, or the one the app would follow once matching is on again.
    const usual = (inUse() || now.transfers.find((one) => one.choice))?.id || '';
    const startEvery = entry && !entry.matched ? entry.every : entry?.every === 'month' ? 'month' : 'week';
    const draft = {
      first: entry ? entry.first : view.page.today,
      matched: entry?.matched ?? false,
      pick: entry?.pick || usual,
      amount: entry && !entry.matched ? entry.amount : null,
      // Set by hand, an automatic budget starts from its weeks, as the days it was frozen in were never its own.
      every: startEvery,
      day: entry?.day || (entry?.first === '' ? 1 : dayOf(entry?.first || view.page.today, startEvery)),
    };
    // Only the budget that has no first day may go without one.
    const mayBlank = entry?.first === '';
    const transfer = () => now.transfers.find((one) => one.id === draft.pick);
    const pickOf = (id) => (now.transfers.find((one) => one.id === id)?.choice ? '' : id);
    const dayFor = () => (draft.matched && transfer() ? transfer().day : draft.every === 'day' ? 0 : draft.day);
    // A first day gives a budget its weekday or day of the month, so one that has a first day moves to the nearest that
    // has the day chosen: back where no budget comes before it, so that no day is left without one.
    function firstOf() {
      if (!draft.first || draft.matched || draft.every === 'day') return draft.first;
      const kept = draft.first === entry?.first && draft.every === entry.every && draft.day === entry.day;
      return kept ? draft.first : nearest(draft.first, draft.every, draft.day, entry && entries.at(-1) === entry ? -1 : 1);
    }
    const change = () => ({
      first: firstOf(),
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

    // ---- from when: the budget of today is the budget of the past periods it covers too

    // 'now' starts a budget of its own with this period, 'next' with the one after, and 'all' changes this one.
    let from = 'now';
    let choice = null;
    let deciding = false;
    const isNow = entry?.phase === 'now';
    const present = view.page.period;
    // Where its first day is changed by hand, that day says from when.
    const byWhen = () => isNow && !!present?.last && draft.first === entry.first;
    const covers = entry?.periods > 1;
    const reachesBack = () => isNow && isChanged();
    // With none before it, a budget moved later leaves the weeks it had with none. The list is newest first.
    const movesFirst = () => !isNew && entries.at(-1) === entry && draft.first > entry.first;
    // The day there is a budget again: the one picked, or the next budget's where the pick is past its start.
    const budgetAgain = () => (entry.last && draft.first > entry.last ? addDays(entry.last, 1) : draft.first);
    // Unless no week that can be seen would be left without a budget.
    const leavesWithout = (o) => movesFirst() && budgetAgain() > view.page.trackFrom && o.span?.from < budgetAgain();
    // The first day of the present period, which the figures give cut where tracking began inside it.
    function periodStart() {
      const { first: start } = present;
      if (start !== view.page.trackFrom) return start;
      const uncut = nearest(start, entry.every, entry.day, -1);
      return uncut > entry.first ? uncut : entry.first;
    }
    // The budget from now on: the draft, begun on the first day of its rhythm from the start of this period or of the
    // next, or from the later day it was given.
    function fromNow(which = 'now') {
      const start = which === 'next' ? addDays(present.last, 1) : periodStart();
      const base = draft.first > start ? draft.first : start;
      if (draft.matched) {
        // A week begun before the transfer's day would have its amount, and the next one would have it again.
        const t = !(draft.first > start) && transfer();
        return { ...change(), first: t ? nearest(base, t.every, t.day, 1) : base };
      }
      // A day left alone stays as stored: the 31st is not the 28th its first day happens to be.
      const kept = draft.first === entry.first && draft.every === entry.every && draft.day === entry.day;
      const on = draft.every === 'day' ? 0 : kept ? entry.day : dayFor();
      return { ...change(), first: nearest(base, draft.every, on, 1), day: on };
    }
    // What a save sends, which is also what is asked about before it.
    function target(chosen = byWhen() ? from : 'all') {
      if (isNew) return ['POST', '', change()];
      if (chosen === 'keep') return ['POST', '', afterKeeping()];
      if (chosen === 'all' || (chosen === 'now' && byWhen() && !covers)) return ['PUT', `/${key}`, change()];
      const added = fromNow(chosen);
      // Where this budget began on that very day, it is the one to change.
      return added.first === entry.first ? ['PUT', `/${key}`, added] : ['POST', '', added];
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
      beside(first, `The next budget begins first, on ${next}.`);
      return true;
    }
    // Only for a budget whose first day was changed by hand.
    async function decide() {
      if (deciding) return;
      deciding = true;
      // Read at the press: the note can arrive while this waits for its own answer.
      const read = heard === told;
      const values = JSON.stringify(target('all'));
      const answered = () => (known?.values === values ? known.outlook : undefined);
      let outlook;
      try {
        // An answer for these very values serves, however late it came.
        outlook = await (answered() ||
          Promise.race([api('POST', `/api/budgets/${key}/preview`, change()).then((o) => learn(values, o)), wait(8000)]));
        outlook ||= answered();
      } catch (failure) {
        return refuse(failure, form);
      } finally {
        deciding = false;
      }
      if (top() !== p || JSON.stringify(target('all')) !== values) return;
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
      };
      if (!reachesBack()) return quietly('all');
      if (!present || !outlook.span || outlook.span.from >= periodStart()) return quietly('all');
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
      const start =
        begins === periodStart()
          ? `From ${present.every === 'day' ? 'today' : `this ${present.every}`}`
          : `From ${day(begins, { weekday: 'short', day: 'numeric', month: 'short', ...yearOf(begins, view.page.today) })}`;
      budget.ask({
        heading: `Change earlier ${present.every}s too?`,
        yes: start,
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
        if (byWhen()) {
          if (from !== 'all' && cutsNext(fromNow(from).first)) return false;
          return heard === told || hold();
        }
        if (!reachesBack() && !movesFirst()) return heard === told || hold();
        decide();
        return false;
      },
      save: async () => {
        const [method, path, body] = choice ? target(choice) : target();
        choice = null;
        // A preview still to come would be of the budgets as they were.
        clearTimeout(timer);
        asked++;
        await api(method, `/api/budgets${path}`, body);
      },
      done: () => cheer(foot),
    });
    form.classList.add('sw-form');
    const note = h('.note', { id: 'budget-note', hidden: true, 'aria-live': 'polite' });
    const unit = present?.every || 'week';
    const whens = [
      ['now', unit === 'day' ? 'Today' : `This ${unit}`],
      ['next', unit === 'day' ? 'Tomorrow' : `Next ${unit}`],
      ...(covers ? [['all', 'Earlier too']] : []),
    ];
    const whenSeg = isNow && segments('from', whens, from, (value) => {
      from = value;
      p.changed();
    }, 'From when', true);
    const foot = saveBar(whenSeg, note, act);
    p.changed = () => {
      const changed = isChanged();
      marks(form, act, changed && !!complete());
      form.toggleAttribute('data-changed', changed || (!isNew && draft.amount === 0));
      foot.show(changed && !!complete());
      if (whenSeg) whenSeg.hidden = !byWhen();
      preview();
    };

    // ---- what the change would do, from the server, as it alone works out the days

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
      if (!complete() || (!isNew && !isChanged())) {
        told = heard = waiting = '';
        note.hidden = true;
        return;
      }
      const [method, path, body] = target();
      // What the note says is of other values.
      const values = JSON.stringify([method, path, body]);
      if (values !== told) {
        note.classList.add('old');
        heard = waiting = '';
      }
      told = values;
      timer = setTimeout(async () => {
        try {
          const outlook = learn(values, await api('POST', `/api/budgets${path}/preview`, body));
          if (mine !== asked) return;
          $('.wrong', first.closest('.row'))?.remove();
          const said = byWhen() ? shortly(outlook, body) : outlookWords(outlook);
          note.hidden = !said.length;
          note.classList.remove('old');
          note.replaceChildren(...said);
          const pressed = waiting === values;
          heard = values;
          waiting = '';
          // What Save would do besides what its page already says is read first, and saved with the next press.
          const more = byWhen() ? from === 'all' || outlook.opens || outlook.until : !said.plain;
          if (pressed && !more && top() === p) form.requestSubmit();
        } catch (failure) {
          if (mine !== asked) return;
          heard = values;
          waiting = '';
          note.classList.remove('old');
          note.hidden = failure.code === 'same-day';
          if (failure.code === 'same-day') refuse(failure, form);
          else note.replaceChildren(UNCHECKED);
        }
      }, 200);
    }

    const weekdayShort = (date) => day(date, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(date, view.page.today) });
    // For the budget of now, the one thing that matters about when: what is left, the day it begins, or how much of the
    // past it changes.
    function shortly(o, body) {
      const words = [];
      const same = o.every === entry.every && o.day === entry.day;
      if (from === 'all') {
        words.push('Changes ', h('b', `${o.changes || 'no'} ${o.changes === 1 ? unit : `${unit}s`}`), o.span ? `, since ${shortDay(o.span.from)}` : '');
        if (o.hidden) words.push(`, ${o.hidden} of them hidden`);
      } else if (from === 'now' && same && !draft.matched && !entry.matched && !house.rate && present.budget != null) {
        const left = present.budget - present.spent - (present.now?.saved || 0) + draft.amount - entry.amount;
        words.push(h('b', wholeCash(Math.abs(left), currency)), left < 0 ? ' over' : ' left', unit === 'day' ? ' today' : ` this ${unit}`);
      } else words.push('From ', h('b', weekdayShort(body.first || present.first)));
      if (o.opens) words.push(`, with a short ${unit} until ${shortDay(addDays(o.opens, -1))}`);
      if (o.until) words.push(`, until ${shortDay(o.until)}`);
      return words;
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
        const each = o.length || 'period';
        words.push('Changes ', h('b', `${o.changes} ${o.changes === 1 ? each : `${each}s`}`), o.span ? ` from ${shortDay(o.span.from)}. ` : '. ');
        if (o.hidden) words.push(`${o.hidden === o.changes ? 'All' : o.hidden} of them hidden. `);
      }
      const was = earlier();
      if (o.before && !(was && was.amount === null)) {
        words.push(`${was && was.amount !== null ? entryTitle(was) : 'The budget before it'} ends on ${shortDay(o.before)}. `);
      }
      // Only one of two answers may open with a short period.
      if (o.opens && !either) words.push(`The first whole ${o.every} begins on ${shortDay(o.opens)}. `);
      if (o.until) words.push(`Runs until ${shortDay(o.until)}.`);
      if (!words.length) return Object.assign(['From ', h('b', draft.first ? weekdayShort(draft.first) : 'the beginning')], { plain: true });
      return words;
    }

    // ---- the blue: how much, how often and from which day

    const input = kit.dateField({
      name: 'first',
      id: 'first',
      label: 'Starts from',
      value: draft.first,
      say: longDay,
      empty: mayBlank ? 'The beginning' : 'Choose a day',
      about: () => ({ today: view.page.today, clear: mayBlank && !!input.value }),
    });
    input.setAttribute('aria-describedby', 'budget-note');
    const first = input;
    input.addEventListener('input', () => {
      draft.first = input.value;
      if (draft.first && draft.every !== 'day') draft.day = draft.first === entry?.first ? entry.day || dayOf(draft.first, draft.every) : dayOf(draft.first, draft.every);
      paint();
      p.changed();
    });

    // Set for an earlier budget that is translated, whose own rate this page goes by.
    const past = entry && entry.translated !== null ? entry : null;
    // The transfer that is the budget, or would be once saved, or nothing.
    function followed() {
      const kept = entry?.matched && entry.amount !== null && draft.pick === (entry.pick || usual) && { ...entry, from: entry.source, last: '' };
      // An earlier budget had its own amount, not what the transfer brings now, and reads as it does in the list.
      const had = entry?.phase === 'earlier' && kept;
      return had || transfer() || kept || null;
    }
    const symbol = currencySymbol(currency.code);
    const written = (value) =>
      value ? kit.writeNumber(value / 10 ** currency.decimals, currency.decimals, { least: 0, grouped: true }) : '';

    const amount = h('input', {
      type: 'text',
      name: 'amount',
      inputmode: currency.decimals ? 'decimal' : 'numeric',
      autocomplete: 'off',
      enterkeyhint: 'done',
      placeholder: '0',
      'aria-label': 'Amount',
      'aria-describedby': 'amount-unfit',
      value: written(draft.amount),
    });
    const mirror = h('span', { 'aria-hidden': 'true' });
    const typed = h('label.sw-typed', symbol && h('span.unit', { 'aria-hidden': 'true' }, symbol), h('span.sw-grow', mirror, amount));
    const translated = h('small.bankfig');
    // Not a .wrong, which typing takes away from a field.
    const unfit = h('small.unfit', { id: 'amount-unfit', role: 'alert', hidden: true });
    const check = () => {
      const text = amount.value.trim();
      const value = kit.parseAmount(text, currency.decimals);
      // A number past what a browser counts exactly is not read at all.
      const over = value > MOST_BUDGET || (value === null && /^\d{14,}([.,]\d*)?$/.test(text.replace(/[\s,]/g, '')));
      const said = over
        ? 'That amount is too large.'
        : !text || value > 0
          ? ''
          : value === 0 || text.startsWith('-')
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
      size();
      less.disabled = !(draft.amount > step());
    });
    // About a fiftieth of what the budget began as, in a round figure.
    const step = () => {
      const base = Math.max(1, ((entry?.amount || transfer()?.amount || 25000) / 10 ** currency.decimals) / 50);
      const grain = 10 ** Math.floor(Math.log10(base));
      const lead = base / grain;
      return (lead < 1.5 ? 1 : lead < 3.5 ? 2 : lead < 7.5 ? 5 : 10) * grain * 10 ** currency.decimals;
    };
    // Goes to the next whole step, so that an uneven amount becomes an even one.
    function nudge(by) {
      byHand();
      const at = (draft.amount || 0) / step();
      draft.amount = Math.max(step(), (by > 0 ? Math.floor(at + 1) : Math.ceil(at - 1)) * step());
      amount.value = written(draft.amount);
      check();
      paint();
      p.changed();
    }
    const less = h('button.sw-step', { type: 'button', 'aria-label': `Less, by ${wholeCash(step(), currency)}`, onclick: () => nudge(-1) }, MINUS());
    const more = h('button.sw-step', { type: 'button', 'aria-label': `More, by ${wholeCash(step(), currency)}`, onclick: () => nudge(1) }, icons.plus());
    const figure = h('button.sw-followed', { type: 'button' });
    figure.addEventListener('click', () => {
      byHand();
      p.changed();
      amount.focus();
      amount.select();
    });
    const amountRow = h('.sw-amount', less, typed, figure, more);

    // The figure takes the size that its room and its length allow.
    function size() {
      mirror.textContent = amount.value || '0';
      const text = draft.matched ? figure.textContent : `${symbol || ''}${amount.value || '0'}`;
      const width = amountRow.clientWidth || Math.min(app.clientWidth, 420) - 48;
      const free = width - (draft.matched ? 30 : 124);
      vars(amountRow, { '--size': `${Math.max(22, Math.min(76, free / (text.length * 0.6 + 0.12)))}px` });
    }
    new ResizeObserver(size).observe(amountRow);

    const toggle = h('input.switch', { type: 'checkbox', role: 'switch', id: 'matched', checked: draft.matched });
    toggle.addEventListener('change', () => {
      if (toggle.checked) draft.matched = true;
      else takeOver();
      paint();
      p.changed();
    });
    // Set by hand, the fields start from what was matched.
    function takeOver(pressed) {
      const shown = followed() || inUse();
      draft.matched = false;
      if ((pressed || draft.amount === null) && shown) Object.assign(draft, { amount: shown.amount, every: shown.every, day: shown.day });
      amount.value = written(draft.amount);
      check();
    }
    // Whatever is pressed on the blue is then the person's own, and the transfer is no longer followed. Only Save keeps it.
    function byHand() {
      if (!draft.matched) return;
      toggle.checked = false;
      takeOver(true);
      paint();
    }

    const EVERY = [
      ['day', 'Every day'],
      ['week', 'Every week'],
      ['month', 'Every month'],
    ];
    const often = segments('every', EVERY, draft.every, (every) => {
      byHand();
      draft.every = every;
      // A weekday's number means nothing in a month, nor a day of the month in a week.
      draft.day =
        every === 'day' ? 0 : every === entry?.every && entry.day ? entry.day : draft.first && !byWhen() ? dayOf(draft.first, every) : 1;
      paint();
      p.changed();
    }, 'How often', true);
    const cells = h('.sw-cells', { role: 'group', 'aria-label': 'Starts on' });
    cells.addEventListener('click', (e) => {
      const cell = e.target.closest('button');
      if (!cell) return;
      byHand();
      draft.day = +cell.value;
      // Its first day goes along, unless it is the budget of now, which begins as the bar at the bottom says.
      if (draft.first && !byWhen()) {
        draft.first = nearest(entry?.first || view.page.today, draft.every, draft.day, 1);
        input.set(draft.first);
      }
      paint();
      p.changed();
    });
    const starts = h('p.sw-starts', { 'aria-live': 'polite' });
    const card = h(
      'header.deck-card',
      kit.sky(),
      h('.deck-in', h('.field.sw-amountfield', amountRow, translated, unfit), often, cells, starts),
    );

    // ---- the paper: the transfer it follows, its first day, and all that goes with the budget of now

    const several = now.transfers.length > 1 || mustPick();
    const come = h('.sw-fold', h('div'));
    function paintSource() {
      const shown = followed();
      const said = shown
        ? shown.last && `Last came ${day(shown.last, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(shown.last, view.page.today) })}`
        : mustPick()
          ? 'Pick the one that is the budget'
          : now.looked
            ? 'No regular transfer has been found'
            : 'Still looking for a regular transfer';
      if (several) return ($('.sw-came', come).textContent = said || '');
      come.firstChild.replaceChildren(
        shown?.from
          ? h('.row.fact', h('span.t', h('b', 'From'), said && h('small', said)), h('span.val', shown.from))
          : h('p.hint', said || ''),
      );
    }
    if (several)
      come.firstChild.append(
        choices(
          'pick',
          now.transfers.map((one) => ({
            value: one.id,
            title: [`${shownCash(one.amount, currency)} ${rhythm(one)}`, bankCash(one.amount, currency)],
            hint: one.from ? `From ${one.from}` : one.own ? 'From one of your accounts' : 'From outside',
          })),
          draft.pick,
        ),
        h('p.hint.sw-came'),
      );
    form.addEventListener('change', (e) => {
      if (e.target.name !== 'pick') return;
      draft.pick = e.target.value;
      paint();
      p.changed();
    });

    let drawn = '';
    function paint() {
      const shown = draft.matched ? followed() : draft;
      const { every, day: on } = shown || { every: '', day: 0 };
      amountRow.classList.toggle('follows', draft.matched);
      typed.hidden = draft.matched;
      figure.hidden = !draft.matched;
      less.disabled = !draft.matched && !(draft.amount > step());
      // Of an earlier budget it is what it was then.
      const had = draft.matched && shown && entry?.phase === 'earlier' && shown.phase === 'earlier';
      const said = !draft.matched ? '' : shown ? (had ? earlierCash(entry) : shownCash(shown.amount, currency)) : mustPick() ? 'Pick one' : now.looked ? 'None yet' : 'Looking';
      figure.replaceChildren(said);
      figure.setAttribute('aria-label', shown ? `Set ${said} by hand` : 'Set by hand');
      if (draft.matched) {
        const bank = shown && (had ? past && bankFigure(past.amount, past.currency, past.rate) : bankCash(shown.amount, currency));
        translated.replaceChildren(...(bank ? [...bank.childNodes] : []));
      }
      size();
      vars(often, { '--i': Math.max(0, EVERY.findIndex(([value]) => value === every)) });
      often.classList.toggle('none', !every);
      for (const radio of $$('input', often)) radio.checked = radio.value === every;
      if (drawn !== every) {
        drawn = every;
        cells.className = `sw-cells by-${every}`;
        const names = every === 'week' ? WEEKDAYS : every === 'month' ? Array.from({ length: 31 }, (_, i) => ordinal(i + 1)) : [];
        cells.replaceChildren(...names.map((name, i) => h('button', { type: 'button', value: i + 1, 'aria-label': name }, every === 'week' ? name.slice(0, 2) : i + 1)));
        if (card.isConnected && !kit.calm())
          [...cells.children].forEach((cell, i) => move(cell, [{ opacity: 0, transform: 'scale(.7)' }, { opacity: 1, transform: 'none' }], { duration: 320, delay: i * (every === 'week' ? 24 : 7) }));
      }
      [...cells.children].forEach((cell) => cell.setAttribute('aria-pressed', String(+cell.value === on)));
      starts.textContent =
        every === 'week'
          ? `Starts on ${WEEKDAYS[on - 1]}`
          : every === 'month'
            ? `Starts on the ${ordinal(on)}${on > 28 ? ', or the month’s last day' : ''}`
            : every === 'day'
              ? 'Starts each morning'
              : '';
      come.classList.toggle('open', draft.matched);
      come.inert = !draft.matched;
      paintSource();
    }

    const remove = !isNew && entries.length > 1 && h(
      'button.quiet.leave',
      { type: 'button', name: 'remove', onclick: () => removeBudget(entry, remove) },
      'Remove this budget',
    );
    form.append(
      card,
      h(
        '.deck-body',
        h(
          '.facts',
          h('label.row.fact', { for: 'matched' }, h('span.t', h('b', 'Follow a transfer')), toggle),
          come,
          h('.row.fact.sw-first', h('label.t', { for: 'first' }, h('b', isNew || entry.phase === 'later' ? 'Starts' : 'Since')), input),
          entry?.last && h('.row.fact', h('span.t', h('b', 'Until')), h('span.val', longDay(entry.last))),
        ),
        isMain && isCurrent && aroundIt(entry),
        remove,
      ),
      foot,
    );
    check();
    paint();
    if (isNew || isChanged()) p.changed();
    else if (whenSeg) whenSeg.hidden = !byWhen();
    return h('.in.deck.sw.sw-budget', bar(isNew ? 'New budget' : 'Budget'), form);
  }
  const MINUS = kit.drawing(
    '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4.5 10h11"></path></svg>',
  );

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

  // ---- the accounts that count, on the budget's page and on their bank's: each a switch, asked about and saved at once

  const allAccounts = () => house.banks.flatMap((bank) => bank.accounts);
  // The accounts the person may see, with what is in them and who sees them. Read once for each reading of Settings.
  let seeing = null;
  const readAccounts = () =>
    (seeing ??= api('GET', '/api/accounts').catch((failure) => {
      seeing = null;
      throw failure;
    }));
  const sharedWithAll = (row) =>
    house.people.every((one) => one.id === view.page.me || row?.viewers?.includes(one.id));
  // The row ends in the account's number, so its name needs it only beside a reason.
  const nameOfAccount = (account, all) => toldApart(account, all) || KINDS[account.kind] || 'Account';

  // Someone else's account has its kind, currency and number in its name.
  function nameApart({ name, kind }) {
    const at = (name || '').indexOf(', ');
    return at < 0 ? [name || KINDS[kind] || 'Account'] : [name.slice(0, at), capital(name.slice(at + 2))];
  }

  // on is what the switch was moved to. Gives whether it was saved.
  async function countIt(account, on, confirm) {
    const was = allAccounts().filter((one) => one.counts).map((one) => one.id);
    await api('PUT', '/api/accounts', {
      accounts: on ? [...was, account.id] : was.filter((id) => id !== account.id),
      was,
      confirm: confirm ? [account.id] : [],
    });
    for (const one of allAccounts()) if (one.id === account.id) one.counts = on;
    toast(`${account.name || 'The account'} is ${on ? 'in' : 'out of'} the budget`, true);
    // The switch has slid across before the lines are drawn anew.
    readAgain();
    await wait(450);
    for (const p of stack) if (['bank', 'budget', 'budgets'].includes(p.name) && !$('form[data-changed]', p.el)) redraw(p);
  }

  // full is for the bank's own page: every account, with what is in it and who sees it.
  function countRows(banks, full) {
    let seen = null;
    const counting = () => allAccounts().filter((one) => one.counts);
    const rows = banks.flatMap((bank) => bank.accounts.map((account) => row(bank, account))).filter(Boolean);

    function why(account) {
      if (!account.currency) return 'In several currencies, so it can’t count';
      if (account.state !== 'open') return 'Can’t be read';
      const theirs = counting().find((one) => one !== account && one.currency)?.currency;
      if (theirs && account.currency !== theirs) return `In ${account.currency}, the budget is in ${theirs}`;
      return '';
    }
    function whose(account) {
      const name = house.people.find((one) => one.id === account.owner)?.name || 'Someone';
      return `${name}’s${account.counts ? '' : ', not seen by everyone'}`;
    }

    function row(bank, account) {
      const kind = KINDS[account.kind] || 'Account';
      // Of someone else's account only its name and whose it is are known here.
      const reason = account.owner ? whose(account) : why(account);
      const able = account.counts || !reason;
      if (!full && !able) return null;
      const ending = account.ending ? `Ending ${account.ending}` : kind;
      const [name] = account.owner ? nameApart(account) : [reason ? nameOfAccount(account, bank.accounts) : account.name || kind];
      const sees = full && !account.owner && h('span.sw-sees');
      const small = h('small', sees, reason || (full ? ending : `${bank.name}${account.ending ? ` ${account.ending}` : ''}`));
      const holds = full && h('span.val');
      const input = h('input.switch', {
        type: 'checkbox',
        role: 'switch',
        name: 'account',
        value: account.id,
        checked: account.counts,
        disabled: !able,
        'aria-label': `${name} in the budget`,
        onchange: () => turn(account, name, input),
      });
      const gap = h('i.sw-noswitch');
      const label = h('span.t', h('b', name), small);
      const line = full ? h('.row.fact.sw-acc', label, holds, able ? input : gap) : h('label.row.fact', label, input);
      return { account, line, label, sees, holds, input, gap };
    }

    async function turn(account, name, input) {
      const on = input.checked;
      const put = (confirm) =>
        countIt(account, on, confirm).catch((failure) => {
          input.checked = !on;
          if (failure.code === 'changed') readAgain();
          throw failure;
        });
      const isPrivate = on && !account.owner && !sharedWithAll(seen?.get(account.id));
      if (!on && counting().length < 2) {
        input.checked = true;
        return toast('The budget needs one account');
      }
      if (on && !isPrivate) return put().catch((failure) => toast(`Not saved. ${words(failure)}`));
      // It moves once the person has said yes.
      input.checked = !on;
      const yes = async () => {
        input.checked = on;
        await put(isPrivate);
      };
      if (isPrivate) return askToShare(name, yes);
      budget.ask({
        heading: `Take ${name} out of the budget?`,
        body: 'What is spent from it stops coming off what’s left.',
        yes: 'Take it out',
        no: 'Keep it in',
        act: yes,
      });
    }

    // One of another's that the admin may see can be put in; the server refuses it unless everyone does.
    readAccounts().then(
      ({ accounts }) => {
        seen = new Map(accounts.map((account) => [account.id, account]));
        for (const { account, line, label, sees, holds, input, gap } of rows) {
          const known = seen.get(account.id);
          if (!known) continue;
          if (account.owner && gap.isConnected) {
            input.disabled = false;
            gap.replaceWith(input);
          }
          if (!full) continue;
          if (known.balance != null) holds.textContent = kit.cash(known.balance, { code: known.currency, decimals: kit.decimalsOf(known.currency) });
          if (sees) sees.replaceChildren(...seenBy(known));
          // The name leads to the account's own page.
          const go = h('button.t', { type: 'button', 'data-go': `account/${account.id}`, onclick: () => budget.push('account', account.id) }, [...label.childNodes]);
          label.replaceWith(go);
          line.classList.add('leads');
        }
      },
      // Without it each of the admin's own is asked about.
      () => {},
    );
    return rows.map(({ line }) => line);
  }

  // Who else sees an account, as their small faces, or a lock where nobody does.
  function seenBy({ counts, viewers }) {
    const others = house.people.filter((one) => one.id !== view.page.me && (counts || viewers?.includes(one.id)));
    if (!others.length) return [house.people.length > 1 && LOCK(), house.people.length > 1 && h('span.sr', 'Only you see it. ')].filter(Boolean);
    return [...others.map((one) => face(one, 'tiny')), h('span.sr', `${both(others.map((one) => one.name))} ${others.length > 1 ? 'see' : 'sees'} it. `)];
  }
  const LOCK = kit.drawing(
    '<svg class="sw-lock" aria-hidden="true" width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="9" width="12" height="8" rx="2.4"></rect><path d="M6.7 9V6.6a3.3 3.3 0 0 1 6.6 0V9"></path></svg>',
  );

  function askToShare(name, share) {
    budget.ask({
      heading: `Share ${name} with everyone?`,
      body: `Everyone in the household will see its balance and transactions, people added later too.`,
      yes: 'Share it and put it in',
      no: 'Keep it private',
      plain: true,
      act: share,
    });
  }

  // ---- one bank: how long its access lasts, which of its accounts count, and disconnecting it

  const HALF_YEAR = 180;
  const daysLeft = (bank) => (bank.connected ? Math.max(0, kit.daysBetween(view.page.today, bank.accessEnds)) : 0);
  const leftSaid = (n) => (n ? `${n} ${n === 1 ? 'day' : 'days'} left` : 'Ends today');
  // The bar is the half year ahead, filled up to the day the access ends.
  const room = (days) => Math.max(HALF_YEAR, days);

  function bankPage(p) {
    const bank = house.banks.find((one) => one.id === p.id);
    if (!bank) return plainPage('Bank', h('.none', h('h3', 'This bank is no longer connected')));
    const days = daysLeft(bank);
    const { today } = view.page;
    const share = (n) => (n / room(days)) * 100;
    const months = [];
    for (let first = addDays(today.slice(0, 8) + '01', 32); ; first = addDays(first, 31)) {
      first = `${first.slice(0, 8)}01`;
      const at = share(kit.daysBetween(today, first));
      if (at > 97) break;
      if (at > 5) months.push(vars(h('span', day(first, { month: 'short' })), { '--at': `${at}%` }));
    }
    const wide = share(days) > 52;
    const renew = h(
      'button.btn.white.wide',
      { type: 'button', onclick: (e) => budget.connect(e.currentTarget, { connection: bank.id }) },
      h('span', bank.connected ? 'Renew' : bank.accessEnds ? 'Reconnect' : 'Connect'),
    );
    const card = [
      h('p.sw-note', bank.updated ? `Updated ${when(bank.updated)}` : 'Not read yet'),
      bank.connected
        ? h('p.sw-figure', days ? [h('b', days), days === 1 ? ' day left' : ' days left'] : h('b.sw-words', 'Ends today'))
        : h('p.sw-figure', h('b.sw-words', bank.accessEnds ? 'Access has run out' : 'Not approved yet')),
      bank.connected && [
        vars(h('.sw-ahead', h('i'), h(`b${wide ? '.inside' : ''}`, `Until ${longDay(bank.accessEnds)}`)), { '--v': `${share(days)}%` }),
        h('.sw-months', { 'aria-hidden': 'true' }, months),
      ],
      renew,
    ];
    const page = screen({
      title: bank.name,
      look: '.sw',
      card,
      body: [
        bank.accounts.length > 0 && section('In the budget'),
        bank.accounts.length > 0 && h('.facts', countRows([bank], true)),
        h('button.quiet.leave', { type: 'button', onclick: (e) => disconnect(p, e.currentTarget) }, 'Disconnect'),
      ],
    });
    if (!bank.connected) $('.deck-card', page).dataset.tone = 'fast';
    return page;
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
    return plainPage(connectTitle(), form);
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
    return plainPage('Time zone', [h('p.hint.under', periodOf(length()).begins), search, list]);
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
    return plainPage('Add a person', form);
  }

  const VIEWS = {
    profile: (p) =>
      person(p, personOf(view.page.me), true),
    person: (p) =>
      person(p, personOf(p.id)),
    settings,
    // Home opens it where no budget is set yet.
    budgets: budgetPage,
    budget: budgetPage,
    tracking: trackingPage,
    cards: cardsPage,
    bank: bankPage,
    connect: connectPage,
    zone,
    add,
  };

  Object.assign(budget, { stack, push, pop, leave, place, askHouse, forgetHouse, screen, register, views: VIEWS });
  Object.assign(budget, { bar, page, plainPage, section, readHouse, readAgain, getHouse: () => house, saveButton, marks, saving, goRow, segments });
}
