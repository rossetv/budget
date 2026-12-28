// First setup: the code, the admin, the other people, the bank, the accounts that count and the budget.
// Each step is worked out by the server from what is stored, so setup can be left and picked up again.
{
  ('use strict');
  const { $, $$, h, drawing, icons, calm, wait, move, spring, POP, day, both, WEEKDAYS, ordinal, rhythm } =
    kit;
  const { lookBacks, periodOf, face, api, words, field, select, choices, shake, explain } = kit;
  const { personForm, toast, wholeCash, parseAmount, writeNumber, currencySymbol, KINDS, tile, sky, bankCountry } = kit;

  const app = $('#app');
  const toastBox = $('#toast');
  let setup = null;
  const house = () => setup.settings;
  const admin = () => house().people.find((person) => person.admin);
  const budget = () => house().budget;
  const reread = async () => (setup = await api('GET', '/api/setup'));
  // A save that worked is never called unsaved: where only the reading after it fails, it says that nothing loaded.
  const fresh = () =>
    reread().then(
      () => true,
      (failure) => (didNotLoad(failure), false),
    );

  // Ticks not yet saved are kept, ids alone, for the trip to another bank and back.
  const TICKS = 'setup-ticks';
  const keptTicks = () => {
    try {
      return JSON.parse(sessionStorage.getItem(TICKS));
    } catch {
      return null;
    }
  };
  const keepTicks = (ids) => {
    try {
      if (ids) sessionStorage.setItem(TICKS, JSON.stringify(ids));
      else sessionStorage.removeItem(TICKS);
    } catch {}
  };

  // ---- words

  const SAY = {
    'wrong-code': 'That code isn’t right. Check it in the app’s log and try again.',
    'code-locked': 'Too many wrong codes. Start the app again on the server, then enter the code it writes.',
    claimed: 'This site already has an admin.',
  };
  const say = (failure) => SAY[failure.code] || words(failure);
  // The same, for where it stands on the page with a Sign in button.
  const said = (failure) => SAY[failure.code] || kit.wordsByButton(failure);
  const signInButton = () => h('button.quiet', { type: 'button', onclick: kit.signIn }, 'Sign in');

  const regions = new Intl.DisplayNames(['en-IE'], { type: 'region' });
  const country = (code) => {
    try {
      return regions.of(code) || code;
    } catch {
      return code;
    }
  };
  const STATES = {
    closed: 'Closed',
    blocked: 'Blocked by the bank',
    unreadable: 'The bank doesn’t let the app read it',
    'not-approved': 'Left out of the last approval',
  };

  // ---- drawings

  const lock = drawing(
    '<svg class="lock" viewBox="0 0 150 150" fill="none" aria-hidden="true"><path class="shackle" d="M47 62V44a28 28 0 0 1 56 0v18" stroke="#ffd166" stroke-width="13" stroke-linecap="round"></path><rect x="25" y="62" width="100" height="78" rx="22" fill="#fff"></rect><circle cx="75" cy="95" r="9" fill="#1d3fd1"></circle><path d="M75 98v15" stroke="#1d3fd1" stroke-width="8" stroke-linecap="round"></path></svg>',
  );
  const ready = drawing(
    '<svg class="ready" viewBox="0 0 150 150" fill="none" aria-hidden="true"><circle cx="75" cy="75" r="58" fill="#fff"></circle><path class="draw" pathLength="1" d="m49 77 18 18 36-39" stroke="#1d3fd1" stroke-width="13" stroke-linecap="round" stroke-linejoin="round"></path></svg>',
  );
  // The two halves of a link, and the piece that joins them once the bank has said yes.
  const link = drawing(
    '<svg class="link" viewBox="0 0 200 96" aria-hidden="true"><g class="l"><path d="M86 20H48a28 28 0 0 0 0 56h38M62 48h24"></path></g><g class="r"><path d="M114 20h38a28 28 0 0 1 0 56h-38M138 48h-24"></path></g><path class="m" pathLength="1" d="M84 48h32"></path></svg>',
  );
  const search = drawing(
    '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="6"></circle><path d="m20 20-4.5-4.5"></path></svg>',
  );
  const stroke = (width) => kit.vars(h('i.bone.linebone'), { width: `${width}%` });

  // ---- screens: each step is pushed in from the side, and back the other way

  let current = null;
  let settle = null;
  let colour = null;

  function place(top, under, veil, x) {
    const f = 1 - x / app.clientWidth;
    top.style.transform = `translate3d(${x}px,0,0)`;
    under.style.transform = `translate3d(${-26 * f}%,0,0)`;
    veil.style.opacity = 0.34 * f;
  }

  function show(el, dir = 1) {
    settle?.();
    const old = current;
    current = el;
    follow();
    el.tabIndex = -1;
    tint(el);
    if (!old || !old.isConnected) {
      app.insertBefore(el, toastBox);
      arrive(el, true);
      enter(el);
      return;
    }
    old.inert = true;
    const veil = h('.veil');
    if (!dir) {
      app.insertBefore(el, old);
      old.remove();
      arrive(el, true);
      enter(el);
      return;
    }
    if (dir > 0) {
      app.insertBefore(veil, toastBox);
      app.insertBefore(el, toastBox);
    } else {
      app.insertBefore(el, old);
      app.insertBefore(veil, old);
    }
    const [top, under] = dir > 0 ? [el, old] : [old, el];
    const width = app.clientWidth;
    const end = () => {
      settle = null;
      old.remove();
      veil.remove();
      el.style.transform = '';
    };
    place(top, under, veil, dir > 0 ? width : 0);
    const halt = spring(
      dir > 0 ? width : 0,
      dir > 0 ? 0 : width,
      0,
      (x) => place(top, under, veil, x),
      end,
      230,
    );
    settle = () => {
      halt();
      end();
    };
    if (dir > 0) arrive(el);
    enter(el);
  }

  // What is on a screen comes in a little after it, one part after the other. A part that is dim, such as
  // a button that cannot be used yet, comes in dim.
  function arrive(el, first) {
    const full = $('.full', el);
    const parts = full ? [...full.children] : $$('.in>*', el).slice(1);
    const [from, to] = full
      ? [{ transform: 'translateY(24px)' }, { transform: 'none' }]
      : [{ translate: '26px 0' }, { translate: '0 0' }];
    parts.forEach((part, i) =>
      move(
        part,
        [
          { opacity: 0, ...from },
          { opacity: getComputedStyle(part).opacity, ...to },
        ],
        {
          duration: full ? 700 : 620,
          delay: full ? 60 + i * 50 : 70 + i * 28,
        },
      ),
    );
    const dot = $$('.dots .y', el).at(-1);
    if (dot && !first) {
      move(dot, [{ transform: 'scaleX(0)' }, { transform: 'none' }], { duration: 600, delay: 180 });
    }
  }

  function enter(el) {
    const first = $('[data-first]', el);
    (first && !first.disabled ? first : el).focus({ preventScroll: true });
  }

  // The bar of the phone's browser takes the colour of the screen.
  function tint(el) {
    colour ??= document.querySelector('meta[name=theme-color]');
    const dark = matchMedia('(prefers-color-scheme: dark)').matches;
    colour.content = el.classList.contains('brand') ? '#1d3fd1' : dark ? '#12141a' : '#ffffff';
  }

  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || e.defaultPrevented || !current?.matches('.page')) return;
    $('.backto', current).click();
  });

  // ---- the browser's own Back, which does what the arrow at the top does

  // One entry is kept ahead of the first while the step has a way back, and used again: a browser may pass over
  // an entry added without a tap.
  let isAhead = !!history.state?.back;
  let isGoing = false;
  function follow() {
    const has = !!$('.backto', current);
    if (isGoing || has === !!history.state?.back) return;
    if (has && !isAhead) return history.pushState({ back: true }, '');
    isGoing = isAhead = true;
    if (has) history.forward();
    else history.back();
  }
  addEventListener('popstate', () => {
    if (isGoing) isGoing = false;
    else if (!history.state?.back) {
      isAhead = true;
      if (current) $('.backto', current)?.click();
    }
    if (current) follow();
  });

  // ---- the parts of a step

  // A form someone has typed in keeps the page from reloading when the sign-in runs out, so nothing is lost.
  const changed = (e) => (e.currentTarget.dataset.changed = '');
  const saved = (form) => delete form?.dataset.changed;

  const dots = (n) =>
    h(
      '.dots',
      { role: 'img', 'aria-label': `Step ${n} of 6` },
      [1, 2, 3, 4, 5, 6].map((i) => h(i <= n ? 'i.y' : 'i')),
    );
  const backButton = (onclick, text = '') =>
    h('button.backto', { type: 'button', onclick, 'aria-label': text ? null : 'Back' }, icons.arrow(), text);

  // A step: the dots with a way back, the heading, what it asks, and what leads on at the bottom.
  function step(n, { back, heading, intro, form }, ...parts) {
    const lead = h('.lead', back && backButton(back), dots(n));
    return h(
      '.screen.step',
      h(form ? 'form.in' : '.in', form ? { novalidate: true, onsubmit: form, oninput: changed } : {}, lead, [
        h('h1', heading),
        intro && h('p.intro', intro),
        ...parts,
      ]),
    );
  }
  // A page about one thing, over a step, which its way back names. Leaving it with changes not saved asks first.
  function page(from, back, heading, ...parts) {
    const question = h('.note.sure', { hidden: true });
    const keep = () => {
      question.hidden = true;
      $('input', el).focus();
    };
    const discard = () => {
      delete $('form', el).dataset.changed;
      back();
    };
    function leave() {
      if (!$('form[data-changed]', el)) return back();
      if (!question.hidden) return keep();
      // A message still up would lie over the question's answers.
      toastBox.classList.remove('on');
      question.hidden = false;
      question.replaceChildren(
        h('b', 'Discard your changes?'),
        h(
          '.pair',
          h('button.btn', { type: 'button', onclick: keep }, h('span', 'Keep editing')),
          h('button.btn.danger', { type: 'button', onclick: discard }, h('span', 'Discard changes')),
        ),
      );
      $('.btn', question).focus();
    }
    const el = h(
      '.screen.step.page',
      h(
        '.in',
        h('.lead', backButton(leave, h('span', from)), h('h1', heading), h('.lead-end')),
        question,
        ...parts,
      ),
    );
    return el;
  }

  const go = (text, attributes = {}) =>
    h('button.btn.main.wide', { type: 'submit', ...attributes }, h('span', text), icons.tick());
  const problem = () => h('p.wrong', { role: 'alert' });
  function tell(line, failure) {
    line.textContent = failure ? said(failure) : '';
    if (failure?.code === 'signed-out') line.append(' ', signInButton());
    if (failure)
      move(
        line,
        [
          { opacity: 0, transform: 'translateY(6px)' },
          { opacity: 1, transform: 'none' },
        ],
        { duration: 320 },
      );
  }
  async function busy(button, work) {
    button.disabled = true;
    try {
      await work();
    } finally {
      if (button.isConnected && !button.classList.contains('done')) button.disabled = false;
    }
  }

  // ---- the code

  function claim() {
    const input = h('input.typed', {
      type: 'text',
      name: 'code',
      autocomplete: 'one-time-code',
      autocapitalize: 'characters',
      spellcheck: 'false',
      enterkeyhint: 'go',
      'aria-label': 'Setup code, 8 characters',
      'data-first': true,
    });
    const boxes = Array.from({ length: 8 }, () => h('b'));
    const row = h('.code', { 'aria-hidden': 'true' }, boxes.slice(0, 4), h('i', '–'), boxes.slice(4));
    const button = h(
      'button.btn.white.wide',
      { type: 'submit', disabled: true },
      h('span', 'Continue'),
      icons.tick(),
    );
    const line = problem();
    const art = lock();
    let shown = '';

    function draw() {
      const code = input.value;
      boxes.forEach((box, i) => {
        box.textContent = code[i] || '';
        box.classList.toggle('now', document.activeElement === input && i === code.length);
        if (code[i] && code[i] !== shown[i]) {
          move(
            box,
            [
              { transform: 'scale(.6)', opacity: 0.3 },
              { transform: 'none', opacity: 1 },
            ],
            {
              duration: 420,
              easing: POP,
            },
          );
        }
      });
      shown = code;
      button.disabled = code.length < 8 || input.disabled;
    }
    // Case, spaces and dashes do not matter, so a code pasted from the log fits as it is.
    input.addEventListener('input', () => {
      input.value = input.value
        .toUpperCase()
        .replace(/[^A-Z0-9]/g, '')
        .slice(0, 8);
      row.classList.remove('bad');
      tell(line);
      draw();
    });
    // The box that shows the caret is always the next one. All of it selected is left to be typed or pasted over.
    const toEnd = () => {
      const all = input.value && input.selectionStart === 0 && input.selectionEnd === input.value.length;
      if (!all) input.setSelectionRange(input.value.length, input.value.length);
    };
    for (const event of ['focus', 'blur', 'click', 'keyup', 'select']) {
      input.addEventListener(event, () => {
        if (event !== 'blur') toEnd();
        draw();
      });
    }

    async function send(e) {
      e.preventDefault();
      if (button.disabled) return;
      await busy(button, async () => {
        try {
          await api('POST', '/api/setup/claim', { code: input.value });
          saved(e.target);
        } catch (failure) {
          // Another tab got there first: go on from where setup now stands, if this person may see it.
          if (failure.code === 'claimed' && (await reread().then(() => setup.step !== 'claim', () => false))) {
            saved(e.target);
            return route();
          }
          tell(line, failure);
          if (failure.code === 'wrong-code') input.value = '';
          if (['code-locked', 'claimed'].includes(failure.code)) input.disabled = true;
          row.classList.add('bad');
          shake(row);
          if (!input.disabled) input.focus();
          return;
        }
        button.classList.add('done');
        art.classList.add('open');
        input.disabled = true;
        const [read] = await Promise.all([fresh(), wait(calm() ? 0 : 900)]);
        if (read) route();
      });
      draw();
    }

    const full = h(
      'form.full',
      { novalidate: true, onsubmit: send, oninput: changed },
      h('.logo', h('img', { src: '/static/icon-192.png', alt: '' }), h('span', 'Budget')),
      h('.art', art),
      h('h1', 'Set up your budget'),
      h('p', 'Enter the setup code from the app’s log on your server.'),
      h('label.codes', input, row),
      line,
      button,
    );
    draw();
    return h('.screen.brand', sky(), full);
  }

  // ---- the admin

  function adminStep() {
    const me = admin();
    const name = h('input', {
      type: 'text',
      name: 'name',
      maxlength: 30,
      autocomplete: 'name',
      value: me.name,
      'data-first': true,
    });
    const button = go('Continue');

    async function send(e) {
      e.preventDefault();
      const form = e.currentTarget;
      const typed = name.value.trim();
      if (!typed || [...typed].length > 30) return explain(new kit.Failure('bad-request', 'name'), form);
      await busy(button, async () => {
        try {
          await api('POST', '/api/setup/admin', { name: typed });
          saved(form);
        } catch (failure) {
          return explain(failure, form);
        }
        if (await fresh()) show(peopleStep());
      });
    }

    return step(
      1,
      {
        heading: 'You’re the admin',
        intro: 'Only you can change settings, add people or connect a bank.',
        form: send,
      },
      h(
        '.grow',
        field('Your name', name),
        h('.field.tall', h('b', 'Signed in as'), h('.fixed', me.email)),
      ),
      button,
    );
  }

  // ---- the other people

  const cards = (person) =>
    house()
      .ways.filter((way) => way.kind === 'card' && way.last4 && way.person === person.id);

  function about(person) {
    const seen = person.lookBack === 'all' ? 'Can look back at everything' : looking(person.lookBack);
    const owned = cards(person).map((way) => (way.name ? `${way.name} ${way.last4}` : way.last4));
    const card = owned.length ? `, ${owned.length > 1 ? 'cards' : 'card'} ${both(owned)}` : '';
    return [person.email, h('br'), seen + card];
  }
  // Until a budget is known, so is not how long its period is, and the words do not name one.
  const known = () => budget().amount !== null;
  const looks = () =>
    lookBacks(budget().every).map(([key, words]) => [
      key,
      key === 'period' && !known() ? CURRENT.only : words,
    ]);
  const CURRENT = { only: 'Current budget only', seesOnly: 'Sees the current budget only' };

  function looking(value) {
    if (value === 'period') return (known() ? periodOf(budget().every) : CURRENT).seesOnly;
    const seen = looks().find(([key]) => key === value);
    return `Can look back ${(seen ? seen[1] : value).toLowerCase()}`;
  }

  let listing = null; // the list of people drawn last
  function peopleStep() {
    const others = house().people.filter((person) => !person.admin);
    const me = admin();
    return (listing = step(
      2,
      {
        back: () => show(adminStep(), -1),
        heading: 'Who else can see it?',
        intro: 'Each person signs in with their own email address. Add as many as you like, or none.',
      },
      h(
        '.grow.rows',
        h('.row', face(me), h('.t', h('b', me.name), h('span.hint', 'You, the admin'))),
        others.map((person) =>
          h(
            'button.row',
            { type: 'button', onclick: () => show(editPerson(person)), 'data-person': person.id },
            face(person),
            h('.t', h('b', person.name), h('span.hint', about(person))),
            icons.arrow(),
          ),
        ),
        h(
          'button.row.add',
          { type: 'button', onclick: () => show(addPerson()) },
          h('span.av.plus', { 'aria-hidden': 'true' }, icons.plus()),
          h('.t', h('b', 'Add a person')),
        ),
      ),
      h('button.btn.main.wide', { type: 'button', onclick: () => show(bankStep()) }, h('span', 'Continue')),
    ));
  }

  // The name of the member who holds a card, if it is not the person with this id who does.
  function holderOf(card, id) {
    const way = house().ways.find((one) => one.kind === 'card' && one.last4 === card && one.person !== id);
    const holder = way && house().people.find((one) => one.id === way.person);
    return holder && !holder.admin ? holder.name : '';
  }

  // A card another member holds is asked about first, in the form, as what it paid for goes with it.
  function askToMove(form, card, from, to, yes) {
    const button = $('button.btn.main.wide', form);
    // Already up.
    if (button.hidden) return;
    const shut = () => {
      asked.remove();
      button.hidden = false;
    };
    const asked = h(
      '.note.sure',
      h('b', `Move ${card} to ${to}?`),
      ' Its purchases move too.',
      h(
        '.pair',
        h('button.btn', { type: 'button', onclick: shut }, h('span', `Keep it ${from}’s`)),
        h('button.btn.main', { type: 'button', onclick: () => (shut(), yes()) }, h('span', 'Move it')),
      ),
    );
    button.hidden = true;
    button.before(asked);
    $('.btn.main', asked).focus();
    form.addEventListener('input', shut, { once: true });
  }

  function addPerson() {
    let agreed = '';
    const form = personForm(async (person) => {
      const ask = (holder) => {
        askToMove(form, person.last4, holder, person.name, () => {
          agreed = person.last4;
          form.requestSubmit();
        });
        throw Object.assign(new Error(), { quiet: true });
      };
      const move = agreed !== '' && agreed === person.last4;
      const holder = !move && holderOf(person.last4, 0);
      if (holder) ask(holder);
      try {
        await api('POST', '/api/people', { ...person, ...(move && { move }) });
      } catch (failure) {
        if (failure.code !== 'card-taken') throw failure;
        ask(failure.problem.holder);
      }
      saved(form);
      toast(`${person.name} added. Allow their address in Cloudflare Access too.`, true);
      if (!(await fresh())) return;
      await wait(calm() ? 0 : 700);
      if (current === screen) show(peopleStep(), -1);
      // Left already, for a list drawn before this person was read.
      else if (current === listing) show(peopleStep(), 0);
    }, budget().every);
    $('input', form).dataset.first = '';
    if (!known()) $('option[value=period]', form).textContent = CURRENT.only;
    const screen = page('People', () => show(peopleStep(), -1), 'Add a person', form);
    return screen;
  }

  function editPerson(person) {
    const owned = cards(person)[0]?.last4 || '';
    const text = (name, value, more = {}) =>
      h('input', { type: 'text', name, value, autocomplete: 'off', ...more });
    const name = text('name', person.name, { maxlength: 30, 'data-first': true });
    const email = text('email', person.email, {
      type: 'email',
      inputmode: 'email',
      autocapitalize: 'off',
      spellcheck: 'false',
    });
    const last4 = text('last4', owned, { inputmode: 'numeric', maxlength: 4, placeholder: 'Optional' });
    const chosen = person.lookBack;
    const button = go('Save');
    const sure = h('.note.sure', { hidden: true });
    const leave = h('button.quiet.leave', { type: 'button', onclick: ask }, `Remove ${person.name}`);

    function losses(now, goals) {
      const held = cards(person).length;
      const theirs = accounts().filter((account) => account.owner === person.id);
      // Only one that does not count comes back without what was written on it.
      const stripped = () => {
        const n = theirs.filter((account) => !account.counts).length;
        if (!n) return '';
        const some = n < theirs.length ? `${n} ` : '';
        return `, ${some}without ${n > 1 ? 'their' : 'its'} notes, receipts and categories`;
      };
      return [
        now.keeps && ' Their plan and what they keep by hand are deleted.',
        held > 0 && ` Their ${held > 1 ? 'cards become' : 'card becomes'} yours.`,
        goals.some((goal) => goal.owners.length === 1 && goal.owners[0] === person.id) &&
          ' Goals that are only theirs become yours.',
        theirs.length > 0 &&
          ` ${theirs.length > 1 ? `${theirs.length} accounts come` : 'An account comes'} back to you${stripped()}.`,
      ].filter(Boolean);
    }
    // They may have signed in and added something since the page was drawn, so it is read again first.
    async function ask() {
      await busy(leave, async () => {
        let goals;
        try {
          await reread();
          ({ goals } = await api('GET', '/api/goals'));
        } catch (failure) {
          return toast(say(failure));
        }
        if (current !== screen) return;
        const now = house().people.find((one) => one.id === person.id);
        if (!now) return show(peopleStep(), -1);
        sure.hidden = false;
        leave.hidden = true;
        sure.replaceChildren(
          h('b', `Remove ${person.name}?`),
          ...losses(now, goals),
          h(
            '.pair',
            h('button.btn', { type: 'button', onclick: keep }, h('span', 'Keep')),
            h('button.btn.danger', { type: 'button', onclick: remove }, h('span', 'Remove')),
          ),
        );
        $('.danger', sure).focus();
      });
    }
    function keep() {
      sure.hidden = true;
      leave.hidden = false;
      leave.focus();
    }
    async function remove(e) {
      await busy(e.currentTarget, async () => {
        try {
          await api('DELETE', `/api/people/${person.id}`);
        } catch (failure) {
          return toast(`Not removed. ${say(failure)}`);
        }
        if (await fresh()) show(peopleStep(), -1);
      });
    }

    let agreed = '';
    async function send(e) {
      e.preventDefault();
      const form = e.currentTarget;
      // Its question is already up.
      if (button.hidden) return;
      const change = {
        name: name.value.trim(),
        email: email.value.trim(),
        lookBack: form.elements.lookBack.value,
      };
      const card = last4.value.trim();
      if (!change.name) return explain(new kit.Failure('bad-request', 'name'), form);
      if (!/^\S+@\S+\.\S+$/.test(change.email)) return explain(new kit.Failure('bad-request', 'email'), form);
      if (card && !/^\d{4}$/.test(card)) return explain(new kit.Failure('bad-request', 'last4'), form);
      // A card taken from them goes back to the admin, as does every way nobody else has.
      const pays = [];
      if (card !== owned && card) pays.push({ kind: 'card', last4: card, person: person.id });
      if (card !== owned && owned) pays.push({ kind: 'card', last4: owned, person: admin().id });
      if (pays.length) change.pays = pays;
      const ask = (holder) =>
        askToMove(form, card, holder, change.name, () => {
          agreed = card;
          form.requestSubmit();
        });
      const taken = card !== owned && holderOf(card, person.id);
      if (taken && agreed !== card) return ask(taken);
      if (card && agreed === card) change.move = true;
      await busy(button, async () => {
        try {
          const send = () => api('PATCH', `/api/people/${person.id}`, change);
          await send().catch((failure) => {
            // The card they had has been moved since, so there is nothing of theirs to give back.
            if (failure.code !== 'card-taken' || failure.problem.last4 === card) throw failure;
            change.pays = pays.filter((pay) => pay.last4 === card);
            return send();
          });
          saved(form);
        } catch (failure) {
          return failure.code === 'card-taken' ? ask(failure.problem.holder) : explain(failure, form);
        }
        button.classList.add('done');
        if (!(await fresh())) return;
        await wait(calm() ? 0 : 600);
        if (current === screen) show(peopleStep(), -1);
      });
    }

    const form = h(
      'form.adding',
      { novalidate: true, onsubmit: send, oninput: changed },
      field('Name', name),
      field('Email address', email),
      h(
        '.two',
        field('Can look back', select({ name: 'lookBack' }, looks(), chosen)),
        field('Card ending', last4),
      ),
      h(
        '.note',
        h('b', 'Allowed in Cloudflare Access?'),
        ' A new address must be allowed there too, or they can’t sign in.',
      ),
      sure,
      leave,
      button,
    );
    const screen = page('People', () => show(peopleStep(), -1), person.name, form);
    return screen;
  }

  // ---- the bank

  // another is set when a bank is already connected and this one comes beside it.
  function bankStep(another) {
    const list = h('.ways.banks', { role: 'radiogroup', 'aria-label': 'Bank' });
    const countries = h('i.bone.pick');
    const find = h('input.search', {
      type: 'text',
      placeholder: 'Search banks',
      autocomplete: 'off',
      'aria-label': 'Search banks',
      oninput: filter,
      onkeydown: (e) => e.key === 'Enter' && e.preventDefault(),
    });
    const empty = h('p.hint.empty', { hidden: true });
    const label = h('span', 'Choose a bank');
    const button = h('button.btn.main.wide', { type: 'submit', disabled: true }, label, icons.tick());
    const line = problem();
    let chosen = another ? '' : setup.bank.name;
    let where = '';

    function filter() {
      const wanted = find.value.trim().toLowerCase();
      let any = false;
      for (const row of $$('.way', list)) {
        row.hidden = !row.dataset.name.toLowerCase().includes(wanted);
        any ||= !row.hidden;
      }
      empty.hidden = any || !list.children.length;
      empty.textContent = `No bank called “${find.value.trim()}” in ${country(where)}.`;
    }
    function pick(name) {
      chosen = name;
      label.textContent = name ? `Go to ${name}` : 'Choose a bank';
      button.disabled = !name;
      tell(line);
    }
    const bones = () =>
      [70, 52, 64].map((width) => h('.bones', h('i.bone.tilebone'), h('span', stroke(width))));

    async function load(code) {
      where = code;
      list.replaceChildren(...bones());
      pick(chosen && code === setup.bank.country ? chosen : '');
      let answer;
      try {
        answer = await api('GET', `/api/banks?country=${encodeURIComponent(code)}`);
      } catch (failure) {
        if (where !== code) return;
        list.replaceChildren(
          h(
            '.none',
            h('b', 'The list of banks didn’t load'),
            h('span.hint', said(failure)),
            failure.code === 'signed-out'
              ? h('button.btn', { type: 'button', onclick: kit.signIn }, h('span', 'Sign in'))
              : h('button.btn', { type: 'button', onclick: () => load(code) }, h('span', 'Try again')),
          ),
        );
        return;
      }
      if (where !== code) return;
      if (!code || !answer.countries.includes(code)) {
        const better = bankCountry(answer.countries, setup.bank.country);
        if (better && better !== code) return load(better);
      }
      const names = answer.countries
        .map((one) => [one, country(one)])
        .sort((a, b) => a[1].localeCompare(b[1]));
      countries.replaceWith(
        select(
          { name: 'country', 'aria-label': 'Country', onchange: (e) => load(e.currentTarget.value) },
          [...(code ? [] : [['', 'Choose a country']]), ...names],
          code,
        ),
      );
      list.replaceChildren(
        ...answer.banks.map((bank) =>
          h(
            'label.way.plain',
            { 'data-name': bank.name },
            h('input', {
              type: 'radio',
              name: 'bank',
              value: bank.name,
              checked: bank.name === chosen,
              onchange: () => pick(bank.name),
            }),
            tile(bank.name),
            h('span.t', h('b', bank.name), h('span.hint', `Access lasts up to ${bank.days} days`)),
            h('span.tickbox', icons.tick()),
          ),
        ),
      );
      if (!answer.banks.some((bank) => bank.name === chosen)) pick('');
      if (code && !answer.banks.length) {
        list.append(h('p.hint.empty', `There are no banks for ${country(code)} yet.`));
      }
      filter();
    }

    async function send(e) {
      e.preventDefault();
      if (!chosen) return;
      await busy(button, async () => {
        try {
          const { url } = await api('POST', '/api/connect', { connection: 0, country: where, name: chosen });
          button.classList.add('done');
          location.assign(url);
        } catch (failure) {
          tell(line, failure);
        }
      });
    }

    load(setup.bank.country || '');
    return step(
      3,
      {
        back: another ? () => show(accountsStep(), -1) : () => show(peopleStep(), -1),
        heading: another ? 'Connect another bank' : 'Where is the account?',
        intro: 'The app can read it. It can never move money.',
        form: send,
      },
      h(
        '.grow',
        h('.field.tall', h('b', 'Country'), countries),
        h('.field.tall.bank', h('b', 'Bank'), h('label.find', find, search()), list, empty),
      ),
      h('.stay', line, button),
    );
  }

  // Back from the bank's own page: the two halves of the link join.
  function connected(name, then) {
    if (calm()) {
      toast(`${name} connected`, true);
      return then();
    }
    const art = h('.art', link());
    const screen = h(
      '.screen.brand',
      sky(),
      h(
        '.full',
        art,
        h('h1', `${name} is connected`),
        h('p', 'The app can read it now, and never move money.'),
      ),
    );
    show(screen, 0);
    setTimeout(() => screen.classList.add('joined'), 650);
    setTimeout(() => current === screen && then(), 2000);
  }

  // ---- the accounts that count

  const accounts = () => house().banks.flatMap((bank) => bank.accounts);
  const usable = (account) => account.state === 'open' && account.currency;
  function accountsStep(failure) {
    const line = problem();
    const button = go('Continue');
    const rows = [];
    const sure = h('.note.sure', { hidden: true });
    let agreed = false;
    const kept = keptTicks();
    const ticks = () => rows.filter((row) => row.input.checked).map((row) => row.account.id);
    // Every account is still private here, so with anyone else in the household ticking one shares it.
    const toShare = () =>
      house().people.length > 1 ? rows.filter((row) => row.input.checked && !row.account.counts && !row.account.owner) : [];

    function update() {
      const ticked = rows.filter((row) => row.input.checked);
      const currency = ticked.find((row) => row.account.currency)?.account.currency;
      for (const { account, input, hint, base } of rows) {
        const other = usable(account) && currency && account.currency !== currency;
        input.disabled = !usable(account) || (other && !input.checked);
        input.closest('.way').classList.toggle('off', input.disabled);
        // Someone else's account that does not count yet says so itself.
        hint.textContent = input.checked
          ? account.owner && !account.counts ? base : `${base} · Shared`
          : other
            ? `In ${account.currency}. Those ticked are in ${currency}.`
            : base;
      }
      button.disabled = !ticked.length;
      agreed = false;
      sure.hidden = true;
      tell(line);
    }

    // Two the bank labels alike are told apart by their endings.
    const toldApart = (account) =>
      account.ending && accounts().some((one) => one !== account && one.name === account.name)
        ? `${account.name} ending ${account.ending}`
        : account.name;

    // One connected a second time has no accounts left to head.
    const banks = house().banks.filter((bank) => bank.accounts.length).map((bank) =>
      h(
        'section.bank',
        h('h2.bk', tile(bank.name), bank.name),
        h(
          '.ways',
          bank.accounts.map((account) => {
            const kind = KINDS[account.kind] || 'Account';
            // Of someone else's account only its name and whose it is are known here.
            const whose = account.owner && house().people.find((one) => one.id === account.owner)?.name;
            const base = whose
              ? `${whose}’s account${account.counts ? '' : '. It can count once everyone sees it.'}`
              : !account.currency
                ? 'Holds several currencies, so it can’t count'
                : STATES[account.state] || (account.ending ? `${kind} ending ${account.ending}` : kind);
            const input = h('input', {
              type: 'checkbox',
              value: account.id,
              checked: kept && usable(account) ? kept.includes(account.id) : account.counts,
              onchange: () => (keepTicks(ticks()), update()),
            });
            const hint = h('span.hint', base);
            rows.push({ account, input, hint, base });
            return h(
              'label.way.plain',
              input,
              // Where the hint below does not end in the number, the name has to.
              h('span.t', h('b', (base.endsWith(account.ending) ? account.name : toldApart(account)) || kind), hint),
              h('span.tickbox.square', icons.tick()),
            );
          }),
        ),
      ),
    );

    async function send(e) {
      e.preventDefault();
      const ticked = ticks();
      const was = rows.filter((row) => row.account.counts).map((row) => row.account.id);
      const share = toShare();
      if (share.length && !agreed) return ask(e.target, share);
      await busy(button, async () => {
        try {
          await api('PUT', '/api/accounts', { accounts: ticked, confirm: share.map((row) => row.account.id), was });
          saved(e.target);
          keepTicks(null);
        } catch (failure) {
          if (failure.code !== 'changed') return tell(line, failure);
          saved(e.target);
          keepTicks(null);
          await reread().catch(() => {});
          return show(accountsStep(failure), 0);
        }
        if (await fresh()) show(next());
      });
    }

    function ask(form, share) {
      const names = share.map((row) => toldApart(row.account) || KINDS[row.account.kind] || 'Account');
      const keep = () => {
        update();
        button.focus();
      };
      const yes = () => {
        update();
        agreed = true;
        form.requestSubmit();
      };
      sure.hidden = false;
      sure.replaceChildren(
        h('b', names.length === 1 ? `Share ${names[0]} with everyone?` : 'Share these accounts with everyone?'),
        ` Everyone in the household will see the balance and transactions of ${both(names)}, people added later too.`,
        h(
          '.pair',
          h('button.btn', { type: 'button', onclick: keep }, h('span', 'Not yet')),
          h('button.btn.danger', { type: 'button', onclick: yes }, h('span', 'Share')),
        ),
      );
      $('.danger', sure).focus();
    }

    const screen = step(
      4,
      { heading: 'Which accounts do you spend from?', form: send },
      h(
        '.grow',
        banks,
        h(
          'button.row.add',
          { type: 'button', onclick: () => (keepTicks(ticks()), show(bankStep(true))) },
          h('span.av.plus', { 'aria-hidden': 'true' }, icons.plus()),
          h('.t', h('b', 'Connect another bank')),
        ),
      ),
      sure,
      line,
      button,
    );
    update();
    if (failure) tell(line, failure);
    return screen;
  }

  // ---- where to count from

  // The step after the accounts: asked once, so ticking other accounts later goes straight to the budget.
  const next = () => (setup.step === 'tracking' ? trackingStep() : budgetStep());

  function trackingStep() {
    const today = setup.today || new Date().toISOString().slice(0, 10);
    const month = `${today.slice(0, 8)}01`;
    const long = (date) => day(date, { day: 'numeric', month: 'long', ...kit.yearOf(date, today) });
    const items = [
      { value: 'month', title: 'This month', hint: `From ${long(month)}` },
      {
        value: 'all',
        title: 'Everything the bank gives',
        hint: setup.earliest ? `Back to ${long(setup.earliest)}` : '',
      },
      { value: 'day', title: 'Another day' },
    ];
    // What was answered is picked again; with no answer yet, this month.
    const from = setup.step === 'tracking' ? month : setup.settings.trackFrom;
    const answered = !from ? 'all' : from === month ? 'month' : 'day';
    const list = choices('tracking', items, answered);
    list.setAttribute('aria-label', 'Track from');
    const date = kit.dateField({
      name: 'from',
      label: 'First day',
      value: answered === 'day' ? from : '',
      say: (of) => day(of, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }),
      empty: 'Choose a day',
      about: () => ({ today, max: today, clear: false }),
    });
    const other = h('.field.tall.other', { hidden: answered !== 'day' }, date);
    list.addEventListener('change', () => {
      other.hidden = $('[name=tracking]:checked', list).value !== 'day';
      if (!other.hidden) date.focus({ preventScroll: true });
      date.classList.remove('bad');
    });
    const line = problem();
    const button = go('Continue');

    async function send(e) {
      e.preventDefault();
      const chosen = $('[name=tracking]:checked', list).value;
      const from = chosen === 'month' ? month : chosen === 'day' ? date.value : '';
      if (chosen === 'day' && (!from || from > today)) {
        tell(line, null);
        return shake(date);
      }
      await busy(button, async () => {
        try {
          await api('PUT', '/api/tracking', { from });
          saved(e.target);
        } catch (failure) {
          return tell(line, failure);
        }
        if (await fresh()) show(budgetStep());
      });
    }

    const screen = step(
      5,
      {
        back: () => show(accountsStep(), -1),
        heading: 'Track from when?',
        intro: 'The app ignores everything before this day. You can change it later in Settings.',
        form: send,
      },
      h('.grow', list, other),
      line,
      button,
    );

    // The first day is known only once the first reading has landed: ask again, only to fill in its line.
    const fill = () => {
      if (!setup.earliest) return;
      const t = $('[value=all]', list).closest('label').querySelector('.t');
      const hint = $('.hint', t) || t.appendChild(h('span.hint'));
      hint.textContent = `Back to ${long(setup.earliest)}`;
    };
    const wait = () => {
      if (setup.earliest) return;
      setTimeout(async () => {
        if (current !== screen) return;
        try {
          await reread();
          fill();
        } catch {}
        wait();
      }, 4000);
    };
    wait();
    return screen;
  }

  // ---- the budget

  let reading = null;
  // unread is set once the app has waited long enough for its first read of the accounts.
  function budgetStep(unread) {
    const status = budget();
    if (!status.looked && !unread) return waiting();
    const transfers = status.transfers;
    const back = () => show(trackingStep(), -1);
    const myself = h(
      'button.quiet.ghost',
      { type: 'button', onclick: () => show(byHand()) },
      'Set it myself',
    );
    const line = problem();

    if (!transfers.length) {
      const later = h(
        'button.btn.main.wide',
        { type: 'button', onclick: (e) => finish(e.currentTarget, { matched: true, pick: '' }, line) },
        h('span', 'Find it later'),
        icons.tick(),
      );
      return step(
        6,
        {
          back,
          heading: 'No regular transfer yet',
          intro: unread
            ? 'The app is still reading the accounts for a transfer that arrives regularly, such as every Monday.'
            : 'The budget can come from a transfer that arrives regularly, such as every Monday. The app hasn’t seen one yet.',
        },
        h('.grow'),
        line,
        later,
        myself,
      );
    }

    const choice = transfers.find((one) => one.choice);
    const use = (one) => finish(button, { matched: true, pick: one.choice ? '' : one.id }, line);
    const button = h('button.btn.main.wide', { type: 'submit' }, h('span', 'Use this'), icons.tick());

    if (transfers.length === 1) {
      const [only] = transfers;
      return step(
        6,
        {
          back,
          heading: 'Is this your budget?',
          intro: 'It arrives regularly.',
          form: (e) => (e.preventDefault(), use(only)),
        },
        h(
          '.grow',
          h(
            '.found',
            h('b', wholeCash(only.amount, budget().currency)),
            h('span', rhythm(only) + (only.from ? `, from ${only.from}` : '')),
            only.last &&
              h(
                'small',
                `Last arrived on ${day(only.last, { weekday: 'long', day: 'numeric', month: 'long' })}`,
              ),
          ),
          h('p.hint.after', 'If its amount changes, the budget follows.'),
        ),
        line,
        button,
        myself,
      );
    }

    const picked = transfers.find((one) => one.inUse) || choice;
    const items = transfers.map((one) => ({
      value: one.id,
      title: `${wholeCash(one.amount, budget().currency)} ${rhythm(one)}`,
      hint: [one.from && `From ${one.from}`, one.choice && 'The app’s choice'].filter(Boolean).join(' · '),
    }));
    const list = choices('transfer', items, picked?.id);
    list.setAttribute('aria-label', 'Regular transfers');
    button.disabled = !picked;
    list.addEventListener('change', () => (button.disabled = false));
    return step(
      6,
      {
        back,
        heading: 'Which one is your budget?',
        intro: choice
          ? 'These arrive regularly. The app chose the one that brings the most from your own accounts.'
          : 'These arrive regularly, all from outside your own accounts, so the app hasn’t chosen one.',
        form: (e) => {
          e.preventDefault();
          const value = $('[name=transfer]:checked', e.currentTarget)?.value;
          const one = transfers.find((transfer) => transfer.id === value);
          if (one) use(one);
        },
      },
      h('.grow', list, h('p.hint.after', 'If its amount changes, the budget follows.')),
      line,
      button,
      myself,
    );
  }

  // The accounts were only just ticked: the app is still reading them for a regular transfer.
  function waiting() {
    const screen = step(
      6,
      {
        back: () => show(trackingStep(), -1),
        heading: 'Looking for your budget',
        intro: 'The app is reading the accounts for a transfer that arrives regularly. This takes a moment.',
      },
      h(
        '.grow',
        [64, 48, 56].map((width) => h('.bones', h('span', stroke(width)))),
      ),
    );
    const mine = (reading = {});
    (async () => {
      for (let tries = 0; tries < 15 && !budget().looked; tries++) {
        await wait(2000);
        if (reading !== mine || current !== screen) return;
        try {
          await reread();
        } catch {}
      }
      if (reading !== mine || current !== screen) return;
      // Still reading: the choice can be made without it, and changed in Settings later.
      const next = budgetStep(!budget().looked);
      show(next, 0);
    })();
    return screen;
  }

  function byHand() {
    const status = budget();
    const currency = status.currency;
    const unit = 10 ** currency.decimals;
    const amount = h('input', {
      type: 'text',
      name: 'amount',
      inputmode: currency.decimals ? 'decimal' : 'numeric',
      autocomplete: 'off',
      'data-first': true,
      value: status.amount ? writeNumber(status.amount / unit, currency.decimals, { least: 0 }) : '',
    });
    const symbol = currencySymbol(currency.code);
    const often = [
      ['day', 'Daily'],
      ['week', 'Weekly'],
      ['month', 'Monthly'],
    ];
    let every = status.every;
    let first = status.day;
    const seg = h(
      '.seg',
      { role: 'radiogroup', 'aria-label': 'How often' },
      often.map(([value, text]) =>
        h(
          'label',
          h('input', { type: 'radio', name: 'every', value, checked: value === every }),
          h('span', text),
        ),
      ),
    );
    const starts = h('.starts');
    const line = problem();
    const button = go('Use this budget');

    function days() {
      kit.vars(seg, { '--n': 3, '--i': often.findIndex(([value]) => value === every) });
      if (every === 'day') return starts.replaceChildren();
      const options =
        every === 'week'
          ? WEEKDAYS.map((name, i) => [String(i + 1), name])
          : Array.from({ length: 31 }, (_, i) => [String(i + 1), `The ${ordinal(i + 1)}`]);
      const most = every === 'week' ? 7 : 31;
      if (!(first >= 1 && first <= most)) first = 1;
      starts.replaceChildren(
        field(
          'Starts on',
          select(
            { name: 'day', onchange: (e) => (first = +e.currentTarget.value) },
            options,
            String(first),
          ),
          every === 'month' ? 'In a shorter month, its last day' : '',
        ),
      );
    }
    seg.addEventListener('change', (e) => {
      every = e.target.value;
      // A weekday's number means nothing in a month, nor a day of the month in a week.
      first = every === status.every ? status.day : 1;
      days();
    });

    const change = () => ({
      matched: false,
      pick: '',
      amount: parseAmount(amount.value, currency.decimals) || 0,
      every,
      day: every === 'day' ? 0 : first,
    });
    function send(e) {
      e.preventDefault();
      const wanted = change();
      // The server takes at most 1000000000000 of the smallest unit; far longer is past what can be read at all.
      const digits = amount.value.replace(/[\s'’.,]/g, '');
      const large = wanted.amount > 1e12 || (!wanted.amount && /^\D*\d{13,}\D*$/.test(digits));
      if (large || !wanted.amount) {
        const holder = amount.closest('.field');
        $('.wrong', holder)?.remove();
        const why = large
          ? 'That amount is too large.'
          : `Enter an amount above zero, such as ${wholeCash(150 * unit, currency)}.`;
        holder.append(h('small.wrong', { role: 'alert' }, why));
        return shake(amount);
      }
      finish(button, wanted, line);
    }

    days();
    return page(
      'Budget',
      () => show(budgetStep(), -1),
      'Set the budget',
      h(
        'form.adding',
        { novalidate: true, onsubmit: send, oninput: changed },
        field('Amount', h('span.money', symbol && h('span.unit', { 'aria-hidden': 'true' }, symbol), amount)),
        h('.field.tall', h('b', 'How often'), seg),
        starts,
        line,
        button,
      ),
    );
  }

  async function finish(button, change, line) {
    await busy(button, async () => {
      try {
        await api('POST', '/api/budgets', { first: '', ...change });
        await api('POST', '/api/setup/done');
        saved(button.form);
        await reread().catch(() => {});
      } catch (failure) {
        tell(line, failure);
        if (['amount', 'day', 'every'].includes(failure.field)) {
          line.textContent = 'Check the amount and the day, and try again.';
        }
        return;
      }
      button.classList.add('done');
      await wait(calm() ? 0 : 500);
      show(done(change));
    });
  }

  // ---- ready

  function done(change) {
    const status = budget();
    let what = 'The budget appears once the app has seen the same transfer arrive regularly.';
    if (!change.matched)
      what = `The budget is ${wholeCash(change.amount, budget().currency)} ${rhythm(change)}.`;
    else if (status.amount)
      what = `The budget is ${wholeCash(status.amount, budget().currency)} ${rhythm(status)}.`;
    return h(
      '.screen.brand.done',
      sky(),
      h(
        '.full',
        h('.art', ready()),
        h('h1', 'Everything is ready'),
        h('p', `${what} Everything here can be changed later in Settings.`),
        h(
          'button.btn.white.wide',
          { type: 'button', onclick: () => location.assign('/') },
          h('span', 'Open the budget'),
        ),
      ),
    );
  }

  // ---- where to start

  function returned() {
    const address = new URL(location);
    const result = address.searchParams.get('connect');
    if (!result) return '';
    address.searchParams.delete('connect');
    history.replaceState(history.state, '', address);
    if (result === 'cancelled') toast('Not approved. Nothing has changed.');
    else if (result === 'failed') toast('The approval didn’t go through. Try again.');
    else if (result === 'no-account')
      toast('No account was approved. Try again and include the one you spend from.');
    return result;
  }

  async function route(result = '') {
    const now = setup.step;
    if (now === 'done') return location.replace('/');
    if (now === 'claim') return show(claim());
    if (now === 'admin') return show(adminStep());
    if (now === 'people') return show(peopleStep());
    if (now === 'bank') return show(bankStep());
    const joined = ['done', 'added'].includes(result);
    // Ticks still kept mean the accounts were left unsaved, on the way to another bank.
    const open = () => show(now === 'accounts' || result === 'added' || keptTicks() ? accountsStep() : next());
    if (joined) return connected(setup.bank.name, open);
    open();
  }

  function didNotLoad(failure) {
    const out = failure.code === 'signed-out';
    const onclick = out ? kit.signIn : start;
    const again = h('button.btn.white.wide', { type: 'button', onclick }, h('span', out ? 'Sign in' : 'Try again'));
    show(
      h(
        '.screen.brand',
        sky(),
        h('.full', h('.art', link()), h('h1', 'This didn’t load'), h('p', said(failure)), again),
      ),
      0,
    );
  }

  async function start() {
    const result = returned();
    try {
      await reread();
    } catch (failure) {
      return didNotLoad(failure);
    }
    route(result);
  }
  start();
}
