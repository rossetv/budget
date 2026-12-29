'use strict';
// Pages pushed in from the side: the stack they are on, what every one of them is made of, and saving.
{
  const { $, $$, h, vars, icons, wait, move, spring, day } = kit;
  const { api, words, shake, explain, toast } = kit;
  const { yearOf } = kit;
  const { view, app, home, pill, sheet, me } = budget;

  // By name, what push() opens. Each file of pages adds its own.
  const VIEWS = {};

  const stack = [];
  const top = () => stack.at(-1);

  // Who hears of a page: 'opened' once it is filled, 'slid' each time it moves, 'left' as it starts to go.
  const heard = [];
  const tell = (what, p) => heard.forEach((fn) => fn(what, p));
  budget.pageMoves = { on: (fn) => heard.push(fn) };

  // A sheet's panel may fill the window. Not while it comes or goes: the screen shows beside it then.
  function filled() {
    const slab = $(':scope > .panel:not([inert]) > .slab', sheet);
    if (!slab) return false;
    const [a, b] = [slab, sheet].map((el) => el.getBoundingClientRect());
    return a.top < b.top + 1 && a.left < b.left + 1 && a.right > b.right - 1 && a.bottom > b.bottom - 1;
  }

  // Whether something stands still over el, the home or a page. A page on its way out is no longer in the stack.
  budget.covered = (el) => {
    if ($('.viewer:not([inert])', sheet) || filled()) return true;
    const at = stack.findIndex((p) => p.el === el);
    return (at >= 0 || el === home) && stack.slice(at + 1).some((p) => p.x === 0);
  };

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

  // How far a page scrolls before something is under its bar. The white bar of Goals, Plan and Trends stays white
  // until their card gets there. It is measured once, and again in a window of another size.
  function reach(el) {
    const card = $(':scope > .deck:not(.sw, .banded) > .deck-card', el);
    return card ? Math.max(0, card.offsetTop - $(':scope > .deck > .lead', el).offsetHeight) : 6;
  }
  addEventListener('resize', () => stack.forEach((p) => (p.reach = undefined)));

  function place(p, x) {
    const f = 1 - x / app.clientWidth;
    p.el.style.transform = `translate3d(${x}px,0,0)`;
    p.under.style.transform = `translate3d(${-26 * f}%,0,0)`;
    p.veil.style.opacity = 0.34 * f;
    p.x = x;
    tell('slid', p);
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
    el.addEventListener('scroll', () => el.classList.toggle('tight', el.scrollTop > (p.reach ??= reach(el))), { passive: true });
    p.under.inert = true;
    pill.inert = true;
    stack.push(p);
    fill(p);
    tell('opened', p);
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
    tell('left', p);
    const end = () => {
      p.el.remove();
      p.veil.remove();
      p.under.style.transform = '';
      // The button it was opened from may have been drawn again since; a list that is away has one like it.
      const back = p.back?.isConnected
        ? p.back
        : $$(`[data-go="${p.name}/${CSS.escape(p.id ?? '')}"]`, p.under).find((el) => !el.closest('[inert], [hidden]'));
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
  function bar(title, action, back) {
    if (drawing) drawing.title = title;
    const home = back === undefined && !below();
    return h(
      '.lead',
      h('button.backto', { onclick: () => leave(), 'data-home': home }, icons.arrow(), h('span', back ?? backTo())),
      h('h1', title),
      h('.lead-end', action),
    );
  }
  // A page with no card has a blue bar of its own, the paper drawn up under it.
  function band(el, on = true) {
    el.classList.toggle('banded', on);
    const lead = $(':scope > .lead', el);
    const sky = $(':scope > .lead-sky', lead);
    if (on && !sky) lead.prepend(h('.lead-sky', kit.sky(), h('i.lead-lip')));
    else if (!on) sky?.remove();
  }
  function page(title, parts, action, back) {
    const el = h('.in', bar(title, action, back), parts);
    band(el);
    return el;
  }
  // It reads the page being drawn, which may not be the one on top: a form can be open above it.
  let drawing = null;
  const below = () => stack[(drawing ? stack.indexOf(drawing) : stack.length - 1) - 1];
  // The home by the view it shows, where it has more than the budget's.
  const homeWord = () => (budget.deck?.on ? budget.deck.name : 'Home');
  function backTo() {
    const under = below();
    // One account's page keeps what it shows in who, as its title is drawn once that is read.
    return under ? under.who?.name || under.title || 'Back' : homeWord();
  }
  // A page opened before the views were read names the home again once they are.
  function nameHome() {
    for (const el of $$('.backto[data-home] > span', app)) el.textContent = homeWord();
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
    p.reach = undefined;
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

  function dropPicture(p) {
    if (p.picture) URL.revokeObjectURL(p.picture.address);
  }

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

  // ---- days, and what several pages share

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

  const connectTitle = () => (house.banks.length ? 'Connect another bank' : 'Connect a bank');

  const allAccounts = () => house.banks.flatMap((bank) => bank.accounts);
  // The accounts the person may see, with what is in them and who sees them. Read once for each reading of Settings.
  let seeing = null;
  const readAccounts = () =>
    (seeing ??= api('GET', '/api/accounts').catch((failure) => {
      seeing = null;
      throw failure;
    }));

  Object.assign(budget, { stack, push, pop, leave, place, askHouse, forgetHouse, screen, register, views: VIEWS });
  Object.assign(budget, { bar, band, nameHome, page, plainPage, section, readHouse, readAgain, getHouse: () => house, saveButton, marks, saving, goRow, segments });
  budget.pageWords = { top, fill, redraw, plus, fact, editRow, seen, save, length, shortDay, longDay, connectTitle, allAccounts, readAccounts, beside, refuse, REFUSED };
}
