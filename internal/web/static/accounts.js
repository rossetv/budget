'use strict';
// The Accounts page, one account and who sees it.
{
  const { h, face, icons, api, words, toast, day, yearOf, daysBetween, both, cash, wholeCash, decimalsOf, didNotLoad } = kit;

  const money = (amount, code) => cash(amount, { code, decimals: decimalsOf(code) });

  const today = () => budget.view.page.today;
  const people = () => budget.view.page.people || [];
  const nameOf = (id) => people().find((one) => one.id === id)?.name;
  const dateWords = (date) => day(date, { day: 'numeric', month: 'long', ...yearOf(date, today()) });

  const WHY = {
    card: 'What is owed on it comes off your net worth',
    loan: 'What is owed on it comes off your net worth',
    currencies: 'It holds several currencies, so it isn’t in the total',
    // What one currency holds when there is none to add everything up in.
    'no-one-currency': 'There is no one currency to add it up in',
    'no-rate': 'No exchange rate, so it isn’t in the total',
    'no-balance': 'The bank gave no balance',
    'not-read': 'Not read yet',
    'no-price': 'No price yet, so it isn’t in the total',
    'too-large': 'Too large to add up, so it isn’t in the total',
  };
  // The same in a row's few words.
  const MARK = {
    card: 'Card',
    loan: 'Loan',
    currencies: 'Not in the total',
    'no-rate': 'No exchange rate',
    'too-large': 'Too large to add up',
  };
  // Until when what is shown was read, where that was not today.
  const shortDay = (date) => day(date, { day: 'numeric', month: 'short', ...yearOf(date, today()) });
  const asOf = (a, say = dateWords) =>
    a.trouble && a.read && kit.localDay(a.read) !== today() ? `${a.trouble === 'entries' ? 'Transactions to' : 'As of'} ${say(kit.localDay(a.read))}` : '';
  const rateNote = (a) => (a.rate_day ? `Converted at the rate of ${dateWords(a.rate_day)}` : '');
  const place = (a) =>
    [a.bank, a.kind === 'pocket' ? 'pocket' : a.ending && `ending\u00a0${a.ending}`].filter(Boolean).join(', ');
  const counted = (a) => a.why == null && a.worth != null;
  // In the person's currency, for one in no total too.
  const worthOf = (a) => (a.why == null ? a.worth : a.converted);
  const why = (a) => WHY[a.why === 'currencies' && a.currency ? 'no-one-currency' : a.why];
  // What stands where a figure would.
  // One never read at a bank that has ended is not waiting to be read: nothing comes until it is renewed.
  const noFigure = (a) =>
    a.why === 'currencies' && !a.currency ? 'Several currencies' : a.why !== 'not-read' ? 'No balance' : a.trouble === 'ended' ? 'Access ended' : 'Not read yet';
  // The two amounts of anything here: the person's own currency first, then the bank's where it is another.
  function pairOf(a, currency) {
    const own = a.balance != null && a.currency ? money(a.balance, a.currency) : '';
    const worth = worthOf(a);
    if (worth == null) return [own, ''];
    return [cash(worth, currency), a.currency === currency.code ? '' : own];
  }
  // The large figure shrinks on a computer, where a long amount would not fit.
  const figureClass = (text) => `span.fig.acc-fit${text.length > 11 ? '.acc-longer' : text.length > 8 ? '.acc-long' : ''}`;
  // A figure never breaks: on a card still too narrow for it, it takes the size that fits. Again only for a new
  // width, as the new size changes the height, which would be observed once more.
  const widths = new WeakMap();
  const resized = new ResizeObserver((list) => {
    // In the next frame, or the browser reports a loop for the height changed inside its own report.
    for (const { target } of list) if (widths.get(target) !== target.clientWidth) requestAnimationFrame(() => budget.fitFigure(target));
  });
  budget.fitFigure = (el) => {
    el.style.fontSize = '';
    const room = el.clientWidth;
    widths.set(el, room);
    if (room && el.scrollWidth > room) el.style.fontSize = `${Math.floor(((parseFloat(getComputedStyle(el).fontSize) * room) / el.scrollWidth) * 10) / 10}px`;
    resized.observe(el);
  };
  // The sizes are worked out again once the figures' own letters are there.
  document.fonts.ready.then(() => document.querySelectorAll('.fig.acc-fit').forEach(budget.fitFigure));
  const figureOf = (text) => {
    const el = h(figureClass(text), text);
    resized.observe(el);
    return el;
  };

  // After a change, every page open reads again and redraws in place.
  const reread = budget.reread;
  const rereadPages = () => budget.stack.forEach((p) => p.again?.());
  budget.reread = async (...args) => {
    const answer = await reread(...args);
    rereadPages();
    return answer;
  };

  // ---- who sees: one page for an account, a thing kept by hand and the plan

  let opening = null;
  // lead, note and below say what the ticks mean. save(ticked, was) is a promise; a refusal, or a false
  // for "not after all", puts the tick back. locked shows the ticks without letting them change. read asks
  // the server for the thing again, and of(thing) gives the page of what it answered.
  budget.whoSees = (what) => {
    opening = what;
    budget.push('sees');
  };

  budget.register('sees', (p) => {
    p.what ??= opening;
    p.reads = 0;
    p.saving = Promise.resolve();
    p.again = () =>
      redrawOwn(p, p.what.read, p.what.heading, (thing) => {
        const next = p.what.of(thing);
        // Nothing is drawn again under a finger for an answer that says what is already there.
        if (stateOf(next, next.ticked) === p.state()) return null;
        return seesPage(p, (p.what = next));
      });
    return seesPage(p, p.what);
  });
  const stateOf = ({ back, owner, people, locked, counts }, ticked) =>
    JSON.stringify([back, owner, locked, counts, people.map((one) => [one.id, one.name, one.colour]), [...ticked].sort()]);

  // Who else sees a thing of mine, in a row's few words.
  budget.seenWords = (ids) => {
    const others = people().filter((one) => one.id !== budget.me().id);
    const seen = others.filter((one) => ids.includes(one.id));
    if (seen.length < 2) return seen.length ? `${seen[0].name} sees it` : '';
    return seen.length === others.length ? 'Everyone sees it' : `${seen.length} people see it`;
  };

  const notSaved = (failure) => toast(`Not saved. ${words(failure)}`);

  // Somebody to be ticked or given to may be gone from the household, or the thing itself.
  function changedUnder() {
    notSaved(new kit.Failure('changed'));
    // The pages do not wait for the main one, which gives the people there are now.
    rereadPages();
    budget.reread();
  }

  function seesPage(p, what) {
    const { heading, back, owner, people, lead, note, below, save, locked } = what;
    let ticked = what.ticked; // as the server last said, never what is hoped for
    let waiting = 0;
    p.state = () => stateOf(what, ticked);
    // One save at a time, each worked out from what the one before it left. row is the one it was asked on.
    what.change = (to, counts, row) => {
      waiting++;
      if (row) row.saves = (row.saves || 0) + 1;
      const saved = p.saving.then(async () => {
        const next = to(ticked);
        try {
          if ((await save(next, ticked, counts)) === false) return;
          ticked = next;
          // A read sent before a save can answer after it, with what the save replaced.
          p.reads++;
        } catch (failure) {
          if (!['changed', 'not-found'].includes(failure.code)) throw failure;
          changedUnder();
        } finally {
          if (row) row.saves--;
          if (!--waiting) draw();
          else if (row) drawRow(row);
        }
      });
      p.saving = saved.catch(() => {});
      return saved;
    };
    const said = lead && h('p.hint.acc-said');
    const under = h('div');
    const rows = [...people]
      .sort((a, b) => (b.id === owner) - (a.id === owner))
      .map((person) => {
        const fixed = person.id === owner;
        const input = h('input', { type: 'checkbox', disabled: fixed || locked, 'data-key': `sees/${person.id}` });
        const hint = h('span.hint');
        input.addEventListener('change', () => {
          const on = input.checked;
          const to = (ids) => [...ids.filter((id) => id !== person.id), ...(on ? [person.id] : [])];
          savingSoon(hint);
          what.change(to, undefined, row).catch(notSaved);
        });
        const el = h(
          `label.way.plain${fixed || locked ? '.off' : ''}`,
          input,
          face(person),
          h('span.t', h('b', person.name), hint),
          h('span.tickbox.square', icons.tick()),
        );
        const row = { el, person, input, hint };
        return row;
      });
    // A row whose tick is still on its way is left alone: it says so itself.
    function drawRow({ person, input, hint, saves }) {
      if (saves) return;
      input.checked = person.id === owner || ticked.includes(person.id);
      settle(hint, note(person, input.checked));
    }
    function draw() {
      if (said) said.textContent = lead(ticked);
      rows.forEach(drawRow);
      const focused = under.contains(document.activeElement);
      under.replaceChildren(...[below?.(ticked)].flat().filter(Boolean));
      if (focused) under.querySelector('input')?.focus({ preventScroll: true });
    }
    draw();
    return budget.page(
      heading,
      [
        // Under the people, so that no change of its words moves them.
        h('.ways', rows.map((row) => row.el)),
        said,
        people.length < 2 && h('p.hint', 'There is nobody else in the household to share it with yet.'),
        under,
      ],
      null,
      back,
    );
  }

  // The words under a name while what was just pressed is saved: the old ones go at once, as they are no longer
  // so, and "Saving…" comes only where the answer takes its time.
  const slow = new WeakMap();
  function savingSoon(hint) {
    clearTimeout(slow.get(hint));
    hint.classList.add('acc-wait');
    slow.set(
      hint,
      setTimeout(() => settle(hint, 'Saving…'), 350),
    );
  }
  function settle(hint, text) {
    clearTimeout(slow.get(hint));
    hint.textContent = text;
    hint.classList.remove('acc-wait');
  }

  const readAccount = (id) => api('GET', `/api/accounts/${encodeURIComponent(id)}`);

  // The pages that only an owner is given read what is theirs again, and hold nothing of it once it is not.
  // The focus stays where it was, and a save still out is waited for.
  async function redrawOwn(p, read, heading, draw) {
    let a = null;
    await p.saving;
    const mine = ++p.reads;
    try {
      a = await read();
    } catch (failure) {
      if (failure.code !== 'not-found') return;
    }
    await p.saving;
    if (mine !== p.reads) return;
    const next = a?.mine && draw(a);
    if (next === null) return;
    const controls = () => [...p.el.querySelectorAll('button, input')];
    const at = controls().indexOf(document.activeElement);
    const key = at >= 0 && document.activeElement.dataset.key;
    if (next) p.el.replaceChildren(next);
    else {
      // A question still open names it.
      budget.shut();
      p.el.replaceChildren(budget.page(heading, didNotLoad(new kit.Failure('not-found'))));
    }
    const to = (key && p.el.querySelector(`[data-key="${key}"]`)) || controls()[at];
    to?.focus({ preventScroll: true });
  }

  // ---- a page that reads from the server, and reads again after a change

  // Draws the card and the body in place. Without an answer yet it shows bones, and after a failure says
  // so; one that fails while something is shown leaves it as it was.
  // early is a card that can be drawn before the answer, from what the page before knew. It stays if none comes,
  // unless what it shows is gone.
  function live(p, screen, { read, draw, label, gone, early }) {
    const card = screen.querySelector('.deck-in');
    const body = screen.querySelector('.deck-body');
    let asked = 0;
    let shown = false;
    let last; // what is drawn
    let latest; // the newest read, for those an earlier one was asked by
    // Gives the failure that left what is drawn as it was, or nothing.
    async function load() {
      const mine = ++asked;
      let answer;
      try {
        answer = await read();
      } catch (failure) {
        if (mine !== asked) return latest;
        if (shown && failure.code !== 'not-found') return failure;
        shown = false;
        if (failure.code === 'not-found') gone?.();
        card.replaceChildren(...((failure.code !== 'not-found' && early) || [h('.deck-head', h('b', label))]).filter(Boolean));
        body.replaceChildren(didNotLoad(failure, () => (wait(), p.again())));
        return;
      }
      if (mine !== asked) return latest;
      last = answer;
      show();
    }
    function show() {
      const focused = screen.contains(document.activeElement) && document.activeElement.dataset.go;
      const { scrollTop } = p.el;
      const [top, rest] = draw(last);
      const fill = () => {
        card.replaceChildren(...top.filter(Boolean));
        body.replaceChildren(...rest.filter(Boolean));
      };
      // Only what takes the place of the bones comes in moving; the card's heading stays as it was.
      if (shown) fill();
      else kit.swap(() => [body, ...body.children, ...(early ? [] : [...card.children].slice(1))], fill, card.closest('.deck-card'));
      shown = true;
      p.el.scrollTop = scrollTop;
      if (focused) body.querySelector(`[data-go="${CSS.escape(focused)}"]`)?.focus({ preventScroll: true });
    }
    function wait() {
      card.replaceChildren(...(early || [h('.deck-head', h('b', label)), h('.deck-fig', h('span.fig', '\u00a0'))]));
      body.replaceChildren(
        ...[70, 52, 64].map((width) => {
          const bone = h('.bones', h('i.bone.acc-bone'), h('span', h('i.bone')));
          kit.vars(bone, { '--w': `${width}%` });
          return bone;
        }),
      );
    }
    const again = () => (latest = load());
    p.again = again;
    wait();
    again();
    // Puts what a save changed into what is drawn, and drops any read sent before it.
    return (change) => {
      if (!shown) return;
      asked++;
      latest = undefined; // the dropped read must not be handed itself as the newer one
      change(last);
      show();
    };
  }

  // ---- the Accounts page

  // Since when the oldest balance in the total was read, by the server's clock as the home page knows it.
  function updated(oldest) {
    if (!oldest) return '';
    const { updated: asOf } = budget.view.page;
    const now = asOf ? Date.parse(asOf) + budget.seconds() * 1000 : Date.now();
    const seconds = (now - Date.parse(oldest)) / 1000;
    const count = (n, unit) => `Updated ${n} ${unit}${n === 1 ? '' : 's'} ago`;
    if (seconds < 60) return 'Updated just now';
    if (seconds < 3600) return count(Math.floor(seconds / 60), 'minute');
    if (seconds < 86400) return count(Math.floor(seconds / 3600), 'hour');
    return `Updated on ${dateWords(kit.localDay(oldest))}`;
  }

  // Only the words change, and as often as the home page's, so that focus and scroll stay.
  setInterval(() => {
    for (const age of document.querySelectorAll('[data-since]')) {
      const now = updated(age.dataset.since);
      if (age.textContent !== now) age.textContent = now;
    }
  }, 5000);

  // What each row knew, so that the page it opens has its name and its figure at once.
  const known = new Map();

  // Banks whose access has ended, each once. The admin renews it here; a member is told whom to ask.
  function bankBoxes(accounts) {
    const { admin } = budget.me();
    const ended = (budget.view.page.access || []).filter((one) => one.ended);
    const names = [...new Set(accounts.filter((a) => a.trouble === 'ended').map((a) => a.bank))];
    return names.map((name) => {
      // With more than one ended under the name, there is no telling which this is: Settings lists each.
      const matches = ended.filter((one) => one.bank === name);
      const access = matches.length === 1 && matches[0];
      return h(
        '.warn.lean.acc-bank',
        h('div', h('b', `${kit.capital(name)} needs reconnecting`), !admin && h('p', `Ask ${budget.admin().name}`)),
        admin &&
          h(
            'button.btn.main',
            {
              type: 'button',
              'data-go': `reconnect/${name}`,
              onclick: (e) => (access ? budget.connect(e.currentTarget, { connection: access.connection }) : budget.push('settings')),
            },
            h('span', 'Reconnect'),
          ),
      );
    });
  }

  // The marks of a row stand under its words, so that the amounts keep a column of their own.
  budget.marks = (marks, warnings = [], more = null) =>
    (marks.length > 0 || warnings.length > 0 || more) &&
    h(
      'span.acc-marks',
      marks.map((text) => h('span.flag', text)),
      warnings.map((text) => h('span.flag.down', text)),
      more,
    );

  function accountRow(a, currency) {
    known.set(a.id, { ...a, worth_in: currency });
    const [figure, own] = pairOf(a, currency);
    const marks = [
      a.counts ? 'Shared budget' : a.mine && budget.seenWords(a.viewers || []),
      MARK[a.why],
    ].filter(Boolean);
    const warnings = [asOf(a, shortDay), a.rate_day && 'Old rate'].filter(Boolean);
    return h(
      'button.reg',
      { type: 'button', 'data-go': `account/${a.id}`, onclick: () => budget.push('account', a.id) },
      h('span.acc-tile', kit.accIcon(a.icon)),
      h(
        'span.reg-text',
        h('span.reg-name', a.name),
        h('small', place(a)),
        budget.marks(marks, warnings),
      ),
      h('span.reg-end', figure ? h('b', figure) : h('small', noFigure(a)), own && h('small', own)),
    );
  }

  // For the home's own lists, which open the same pages.
  budget.accountWords = {
    place,
    worthOf,
    pairOf,
    noFigure,
    updated,
    bankBoxes,
    MARK,
    warnings: (a) => [asOf(a, shortDay), a.rate_day && 'Old rate'].filter(Boolean),
    remember: (a, currency) => known.set(a.id, { ...a, worth_in: currency }),
  };

  function group(title, sum, rows) {
    return h('section', h('.reg-head', h('h2', title), h('span', sum)), rows);
  }

  function accountsPage(data) {
    const { currency, accounts, assets } = data;
    const amount = (value) => cash(value, currency);
    const things = [...accounts, ...assets];
    // Past three, two are named and the rest counted, so that long names don't fill a phone's screen.
    const some = (names) => both(names.length > 3 ? [...names.slice(0, 2), `${names.length - 2} more`] : names);
    const gone = data.left_out.filter((one) => one.why === 'gone').map((one) => one.name);
    // A card or a loan is not left out: what is owed on it comes off.
    const without = data.left_out.filter((one) => !['gone', 'card', 'loan'].includes(one.why)).map((one) => one.name);
    // Mine that others see, mine that nobody does, then those of each other person.
    const seen = (a) => a.viewers?.length > 0 || (a.counts && people().length > 1);
    const groups = new Map([['Shared by you', accounts.filter((a) => a.mine && seen(a))], ['Only you', accounts.filter((a) => a.mine && !seen(a))]]);
    for (const a of accounts.filter((one) => !one.mine)) {
      const title = nameOf(a.owner) ? `Shared by ${nameOf(a.owner)}` : 'Shared budget';
      groups.set(title, [...(groups.get(title) || []), a]);
    }
    const ordered = [...groups].filter(([, rows]) => rows.length);
    const add = h(
      'button.row.add',
      { type: 'button', 'data-go': 'add-asset/', onclick: () => budget.push('add-asset') },
      h('span.av.plus', icons.plus()),
      h('span.t', h('b', 'Add something you own')),
      icons.arrow(),
    );
    // With no one currency, or nothing that could be added up, no total and no sums are shown.
    const summed = !!currency.code && (!things.length || things.some(counted));
    // What is owed on cards and loans; an overdrawn account is already in what is at the banks.
    const owed = data.total - data.net;
    const figure = amount(data.net);
    const card = [
      h('.deck-head', h('b', owed ? 'Net worth' : 'Everything here'), h('small', { 'data-since': data.oldest }, updated(data.oldest))),
      summed
        ? h('.deck-fig', figureOf(figure))
        : h(
            '.deck-fig',
            !currency.code && things.length > 0
              ? h('p', 'What is here is in more than one currency, so there is no total.')
              : h('span.fig.acc-none', 'No balance yet'),
          ),
      summed && h(
        '.deck-foot',
        h(
          '.acc-legend',
          h('div', h('i'), h('span', 'At your banks'), h('b', amount(data.banks))),
          h('div', h('i.left'), h('span', 'Kept by hand'), h('b', amount(data.kept))),
          owed > 0 && h('div', h('i.acc-owed'), h('span', 'Owed'), h('b', `−${amount(owed)}`)),
        ),
        without.length > 0 && h('small.fine', `Without ${some(without)}.`),
        gone.length > 0 && h('small.fine', `No longer given by the bank: ${some(gone)}.`),
      ),
    ];
    const body = [
      !accounts.length &&
        !assets.length &&
        h('.none', h('h3', 'Nothing here yet'), 'Bank accounts of yours or shared with you show here, and what you keep by hand.'),
      ...bankBoxes(accounts),
      h(
        '.acc-list',
        ordered.map(([title, rows]) => {
          const inTotal = rows.filter(counted);
          const sum = inTotal.reduce((total, a) => total + a.worth, 0);
          return group(title, inTotal.length ? cash(sum, currency) : '', rows.map((a) => accountRow(a, currency)));
        }),
        h(
          'section',
          assets.length > 0 && h('.reg-head', h('h2', 'Kept by hand'), h('span', summed ? cash(data.kept, currency) : '')),
          budget.assetRow && assets.map((asset) => budget.assetRow(asset, currency)),
          add,
        ),
        h('section', budget.cardsLine()),
      ),
    ];
    return [card, body];
  }

  budget.register('accounts', (p) => {
    const screen = budget.screen({ title: 'Accounts', card: [], body: [], look: '.sw.acc-all' });
    live(p, screen, { read: () => api('GET', '/api/accounts'), draw: accountsPage, label: 'Everything here' });
    // A page under another is inert, so losing that is being come back to: what may be seen can have changed.
    new MutationObserver(() => !p.el.inert && p.again()).observe(p.el, { attributeFilter: ['inert'] });
    return screen;
  });

  // ---- who sees an account

  function whoSeesAccount(a, back) {
    const admin = budget.me().admin;
    const others = a.people.filter((one) => one.id !== a.owner);
    const ids = others.map((one) => one.id);
    let counts = a.counts;
    const put = async (ticked, was, next) => {
      try {
        await api('PUT', `/api/accounts/${encodeURIComponent(a.id)}/viewers`, { people: ticked, was, counted: counts, counts: next });
      } catch (failure) {
        if (failure.code !== 'none-counts') throw failure;
        const only = 'It’s the only account that counts, so it stays. Make another one count first.';
        throw new kit.Failure('conflict', '', only);
      }
      counts = next;
      // What the pages hold is brought up to the save, as the read after it can be slow or fail.
      const change = { counts: next, viewers: next ? [] : ticked };
      Object.assign(a, change);
      for (const p of budget.stack) p.saved?.(a.id, change);
      budget.reread();
    };
    // Taking it out of the shared budget is asked about first.
    const takeOut = (ticked, body) =>
      budget.ask({
        heading: 'Take it out of the shared budget?',
        body,
        yes: 'Take it out',
        no: 'Keep it counting',
        act: () => what.change(() => ticked, false),
      });
    const what = {
      heading: 'Who sees this account',
      read: () => readAccount(a.id),
      of: (now) => whoSeesAccount(now, now.name),
      back,
      account: a.id,
      get counts() {
        return counts;
      },
      owner: a.owner,
      people: a.people,
      ticked: counts ? ids : a.viewers || [],
      locked: counts && !admin,
      // One line each, so that no tick moves the people under it.
      note: (person, on) =>
        person.id === a.owner ? 'It’s yours' : on ? 'Sees everything in it' : 'Can’t tell it exists',
      save: async (ticked, was, next = counts) => {
        if (counts && next && ticked.length < ids.length) {
          const gone = others.filter((one) => !ticked.includes(one.id)).map((one) => one.name);
          takeOut(ticked, `${both(gone)} will stop seeing it, and what is spent from ${a.name} stops coming off what’s left.`);
          return false;
        }
        return put(ticked, was, next);
      },
      below: (ticked) => {
        const all = ticked.length === ids.length;
        const able = admin && (counts || all);
        const input = h('input.switch', { type: 'checkbox', role: 'switch', checked: counts, disabled: !able });
        input.addEventListener('click', (e) => {
          if (!counts) {
            savingSoon(hint);
            return what.change((ids) => ids, true).catch(notSaved);
          }
          e.preventDefault();
          takeOut(ticked, `What is spent from ${a.name} stops coming off what’s left. The people ticked still see it.`);
        });
        const hint = h('span.hint');
        settle(
          hint,
          counts && !admin
            ? `Everyone sees it while it counts. Only ${budget.admin().name} can take it out.`
            : counts || (admin && all)
              ? 'What is spent from it comes off what’s left.'
              : !admin
                ? `Only ${budget.admin().name} can make an account count.`
                : 'Only an account everyone sees can count.',
        );
        return [
          h('h2.sec', 'Budget'),
          h(
            `label.acc-switch${able ? '' : '.off'}`,
            h('span.t', h('b', 'Count it in the shared budget'), hint),
            input,
          ),
        ];
      },
    };
    return what;
  }

  // ---- whose account it is

  budget.register('whose', (p) => {
    p.a ??= budget.stack.at(-2)?.who?.account;
    p.reads = 0;
    p.again = () => redrawOwn(p, () => readAccount(p.a.id), 'Whose account it is', (a) => whosePage(p, (p.a = a)));
    return whosePage(p, p.a);
  });

  // The accounts on their way to somebody, and to whom.
  const giving = new Map();
  const isOf = (p, id) =>
    (p.name === 'account' && p.id === id) || (p.name === 'whose' && p.a?.id === id) || (p.name === 'sees' && p.what?.account === id);

  function whosePage(p, a) {
    const { admin } = budget.me();
    // The page may have been left and opened again while a give is on its way.
    const repaint = () => budget.stack.forEach((one) => one.name === 'whose' && one.paint?.());
    function give(person) {
      const to = person.name;
      const heading = `Give ${a.name} ${admin ? '' : 'back '}to ${to}?`;
      // The question may have been shut, and another asked, while this one's answer was on its way.
      const asking = () => budget.sheet.querySelector('.panel:not([data-leaving]) #sheet-title')?.textContent === heading;
      budget.ask({
        heading,
        body: `Its notes and receipts go too, and only ${to} can give it back.`,
        yes: `Give it ${admin ? '' : 'back '}to ${to}`,
        doing: `Giving it to ${to}…`,
        no: 'Keep it mine',
        act: async () => {
          giving.set(a.id, person.id);
          repaint();
          try {
            await api('PUT', `/api/accounts/${encodeURIComponent(a.id)}/owner`, { person: person.id });
          } catch (failure) {
            giving.delete(a.id);
            repaint();
            if (failure.code === 'not-found') return changedUnder();
            if (asking()) throw failure;
            return toast(`${a.name} was not given to ${to}. ${words(failure)}`);
          }
          known.delete(a.id);
          // One that does not count is out of sight from now, so its pages go too; whatever else has been opened
          // since stays.
          while (budget.stack.length && isOf(budget.stack.at(-1), a.id) && !(a.counts && budget.stack.at(-1).name === 'account')) budget.pop();
          // Freed only now, so that the page sliding away does not offer the give again.
          giving.delete(a.id);
          repaint();
          toast(`Given ${admin ? '' : 'back '}to ${to}`, true);
          budget.reread();
        },
      });
    }
    const owner = a.people.find((one) => one.id === a.owner);
    const rows = (a.give_to || []).map((one) => {
      const hint = h('span.hint');
      const el = h('button.row', { type: 'button', 'data-go': `give/${one.id}`, onclick: () => give(one) }, face(one), h('span.t', h('b', one.name), hint), icons.arrow());
      return { one, hint, el };
    });
    p.paint = () => {
      const to = giving.get(a.id);
      for (const { one, hint, el } of rows) {
        el.disabled = to !== undefined;
        hint.textContent = to === one.id ? 'Giving it…' : admin ? 'Give it away' : 'Give it back';
      }
    };
    p.paint();
    return budget.page(
      'Whose account it is',
      h('div', owner && h('.row', face(owner), h('span.t', h('b', owner.name), h('span.hint', 'It’s yours')), h('span.acc-is', icons.tick())), rows.map((row) => row.el)),
      null,
      a.name,
    );
  }

  // ---- one account

  const dayName = (date) => {
    const ago = daysBetween(date, today());
    if (ago === 0) return 'Today';
    if (ago === 1) return 'Yesterday';
    return day(date, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(date, today()) });
  };

  // A row of one account's page: what kind of row it is, not whose account, unless several people's cards are on it.
  // Rows of money that never changed hands.
  const NEVER = ['cancelled', 'declined', 'scheduled', 'check', 'other'];
  function entryRow(entry, currency, severalCards, { counts, worth_in: into }) {
    entry.into = into;
    const row = budget.row(entry, { currency });
    const button = row.querySelector('button');
    button.dataset.go = `entry/${entry.id}`;
    const moved = entry.kind === 'move';
    if (!(severalCards && entry.way.kind === 'card' && entry.by)) {
      const draw = moved ? icons.between : entry.signed > 0 ? icons.in : icons.check;
      button.firstChild.replaceWith(h('span.mark', draw()));
    }
    const line = moved
      ? entry.theirs ? 'Between accounts' : 'Between your accounts'
      : entry.plan_line
        ? entry.plan_line === entry.name ? 'In your plan' : `${entry.plan_line}, in your plan`
        : entry.as === 'income' && 'Money in';
    if (line) button.querySelector('.what small').textContent = line;
    button.querySelector('.sum em').classList.remove('back');
    // What is in no sum of the budget is nothing to grey out or strike through here, where money did move: a move,
    // and all of an account that does not count.
    if (moved || (!counts && !NEVER.includes(entry.kind))) row.classList.remove('off');
    return row;
  }

  function days(entries, currency, a) {
    const severalCards = new Set(entries.filter((e) => e.way.kind === 'card' && e.by).map((e) => e.by)).size > 1;
    const byDay = new Map();
    for (const entry of entries) byDay.set(entry.date, [...(byDay.get(entry.date) || []), entry]);
    return [...byDay].map(([date, list]) =>
      h(
        'section',
        h('.day', h('h3', dayName(date))),
        h(
          'ul',
          list.map((entry) => entryRow(entry, currency, severalCards, a)),
        ),
      ),
    );
  }

  // The card of one account.
  function balanceCard(a) {
    const [figure, own] = pairOf(a, a.worth_in);
    return [
      h('.deck-head', h('b', 'Balance'), h('small', place(a)), a.bank_name && h('small', `The bank calls it ${a.bank_name}`)),
      h(
        '.deck-fig',
        figure ? figureOf(figure) : h('span.fig.acc-none', noFigure(a)),
        own && h('p.what', own),
        h('p', a.counts ? 'Counts in the shared budget.' : 'Doesn’t count in the shared budget.'),
        a.why && !['no-balance', 'not-read'].includes(a.why) && h('p', `${why(a)}.`),
        asOf(a) && h('p', `${asOf(a)}.`),
        rateNote(a) && h('p', `${rateNote(a)}.`),
      ),
    ];
  }

  // What came in and went out by the month: the months read so far, whole ones only. Money that never moved is in none.
  function monthsOf(entries, more) {
    const by = new Map();
    for (const { date, kind, signed } of entries) {
      const key = date.slice(0, 7);
      const month = by.get(key) || { key, in: 0, out: 0 };
      if (!NEVER.includes(kind)) month[signed > 0 ? 'in' : 'out'] += Math.abs(signed);
      by.set(key, month);
    }
    const months = [];
    const first = [...by.keys()].at(-1);
    // A month with nothing in it still has its place between the others.
    for (let at = first && today().slice(0, 7); at >= first && months.length < 6; ) {
      months.unshift(by.get(at) || { key: at, in: 0, out: 0 });
      const [year, month] = at.split('-').map(Number);
      at = month > 1 ? `${year}-${String(month - 1).padStart(2, '0')}` : `${year - 1}-12`;
    }
    // The oldest page of rows may end in the middle of a month.
    if (more && months[0]?.key === first) months.shift();
    return months;
  }
  function monthBars(p, entries, more, code) {
    const months = code ? monthsOf(entries, more) : [];
    if (months.length < 2 || !months.some((month) => month.in || month.out)) return null;
    const most = Math.max(...months.flatMap((month) => [month.in, month.out]));
    const said = h('.am-said', { 'aria-live': 'polite' });
    const named = (key, how) => day(`${key}-01`, { month: how });
    const pick = (month) => {
      p.month = month.key;
      for (const button of bars.children) button.setAttribute('aria-pressed', String(button.dataset.month === month.key));
      said.replaceChildren(
        h('span', named(month.key, 'long')),
        h('span.am-in', h('small', 'In'), h('b', money(month.in, code))),
        h('span.am-out', h('small', 'Out'), h('b', money(month.out, code))),
      );
      budget.piggy?.moved();
    };
    const bars = h(
      '.am-bars',
      { role: 'group', 'aria-label': 'In and out by month' },
      months.map((month) =>
        h(
          'button',
          {
            type: 'button',
            'data-month': month.key,
            'data-go': `month/${month.key}`,
            'aria-label': `${named(month.key, 'long')}: in ${money(month.in, code)}, out ${money(month.out, code)}`,
            onclick: () => pick(month),
          },
          h('span.am-pair', kit.vars(h('i.in'), { '--v': `${(100 * month.in) / most}%` }), kit.vars(h('i.out'), { '--v': `${(100 * month.out) / most}%` })),
          h('small', named(month.key, 'short')),
        ),
      ),
    );
    pick(months.find((month) => month.key === p.month) || months.at(-1));
    return h('.am', said, bars);
  }

  // The icon and the name at the top of one account's page. Its owner changes either where it stands. The
  // controls are built once and repainted, so that a read that answers late leaves an open field alone.
  function accountTitle(p, screen) {
    const path = `/api/accounts/${encodeURIComponent(p.id)}`;
    const title = screen.querySelector('h1');
    let now; // the account as last drawn
    let saving = false;
    const expanded = () => tile.getAttribute('aria-expanded') === 'true';
    // A button whose content is replaced under a press gets no click, so it is written on a change alone.
    const show = (icon) => {
      if (tile.dataset.icon === icon) return;
      tile.dataset.icon = icon;
      tile.replaceChildren(kit.accIcon(icon));
    };
    const fixed = h('span.caticon.acc-pic');
    const tile = h('button.caticon.acc-pic', { type: 'button', 'aria-expanded': 'false', onclick: () => (expanded() ? close() : open()) });
    const word = h('span');
    const nameBox = h('span.acc-name');
    const nameButton = h('button.titlebtn', { type: 'button', onclick: () => rename() }, word);
    const grid = h('.accicons', { hidden: true });

    function open() {
      grid.replaceChildren(
        kit.pictures({
          names: kit.ACCOUNT_ICONS,
          draw: kit.accIcon,
          label: kit.accLabel,
          radio: `accicon-${p.id}`,
          group: 'Icon',
          chosen: now.icon,
          picked: pick,
        }),
      );
      tile.setAttribute('aria-expanded', 'true');
      kit.fold(grid, true);
      grid.querySelector(':checked')?.focus({ preventScroll: true });
    }

    function close() {
      const inside = grid.contains(document.activeElement);
      tile.setAttribute('aria-expanded', 'false');
      show(now.icon);
      kit.fold(grid, false);
      if (inside) tile.focus({ preventScroll: true });
    }

    // What was saved is drawn at once, and every page under this one reads again.
    function changed(change) {
      p.saved(p.id, change);
      budget.reread();
    }

    // An arrow key only passes over a picture, which the tile shows without saving it.
    async function pick(icon, chosen) {
      if (saving) return;
      if (!chosen) return show(icon);
      if (icon === now.icon) return close();
      saving = true;
      try {
        await api('PATCH', path, { icon });
        // What is drawn again must not move under a press.
        await kit.released();
        changed({ icon });
        close();
      } catch (failure) {
        notSaved(failure);
        show(now.icon);
        const old = grid.querySelector(`[value="${now.icon}"]`);
        if (old) old.checked = true;
      }
      saving = false;
    }

    function rename() {
      const own = now.bank_name || now.name;
      kit.editInPlace({
        holder: nameBox,
        value: now.name,
        own,
        label: 'Account name',
        save: async (name) => {
          await api('PATCH', path, { name });
          await kit.released();
          changed({ name: name || own, bank_name: name ? own : undefined });
        },
        back: () => nameButton,
      });
    }

    function onKey(e) {
      if (e.key !== 'Escape' || !expanded()) return;
      // The app has its own Escape, which leaves the page.
      e.preventDefault();
      e.stopPropagation();
      close();
      tile.focus({ preventScroll: true });
    }

    return {
      draw(a) {
        now = a;
        title.title = a.name;
        // Read out as the name alone, not as what the controls in it do.
        title.setAttribute('aria-label', a.name);
        word.textContent = a.name;
        nameButton.setAttribute('aria-label', `Rename ${a.name}`);
        tile.setAttribute('aria-label', `Change the icon of ${a.name}`);
        const picture = a.mine ? tile : fixed;
        if (!title.contains(picture)) {
          title.replaceChildren(picture, nameBox);
          title.after(grid);
          p.el.addEventListener('keydown', onKey);
        }
        const named = a.mine ? nameButton : word;
        // Shown on its own before, the word goes back into its button.
        if (a.mine && word.parentNode !== nameButton) nameButton.append(word);
        // Put in again, the button would lose the focus it may have.
        if (!(a.mine && nameBox.querySelector('.titleedit')) && nameBox.firstChild !== named) nameBox.replaceChildren(named);
        if (!a.mine) {
          tile.setAttribute('aria-expanded', 'false');
          grid.hidden = true;
        }
        fixed.replaceChildren(kit.accIcon(a.icon));
        if (!expanded()) show(a.icon);
      },
      gone() {
        title.textContent = 'Account';
        title.removeAttribute('title');
        title.removeAttribute('aria-label');
        tile.setAttribute('aria-expanded', 'false');
        grid.hidden = true;
      },
    };
  }

  function accountPage(p, screen) {
    const id = encodeURIComponent(p.id);
    const heading = accountTitle(p, screen);
    const before = known.get(p.id);
    // Its name and picture, which can be changed once the page has been read.
    if (before) heading.draw({ ...before, mine: false });
    let pages = 1; // of older transactions, read again together
    const entries = async () => {
      let all = [];
      let answer;
      for (let n = 0; n < pages; n++) {
        const before = n ? `?before=${all.at(-1).date}` : '';
        answer = await api('GET', `/api/accounts/${id}/entries${before}`);
        all = all.concat(answer.entries);
        if (!answer.more) break;
      }
      return { ...answer, entries: all };
    };

    function draw([a, { currency, entries: list, more, since }]) {
      p.who = { name: a.name, account: a };
      heading.draw(a);
      const others = (a.people || []).filter((one) => one.id !== a.owner);
      const card = [...balanceCard(a), monthBars(p, list, more, a.currency)];
      const seen = a.mine ? others.filter((one) => a.counts || a.viewers?.includes(one.id)) : [];
      const viewers = a.mine && [a.people.find((one) => one.id === a.owner), ...seen].filter(Boolean);
      const sees =
        a.mine &&
        h(
          'button.row',
          {
            type: 'button',
            'data-go': 'sees/',
            onclick: () => budget.whoSees(whoSeesAccount(a, a.name)),
          },
          h(
            'span.t',
            h('b', 'Who sees this account'),
            h('span.hint', seen.length ? both(['You', ...seen.map((one) => one.name)]) : 'Only you'),
          ),
          h('span.acc-faces', { 'aria-hidden': 'true' }, viewers.map((one) => face(one))),
          icons.arrow(),
        );
      const whose =
        a.mine &&
        a.give_to?.length > 0 &&
        h(
          'button.row',
          { type: 'button', 'data-go': 'whose/', onclick: () => budget.push('whose') },
          h('span.t', h('b', 'Whose account it is'), h('span.hint', 'Yours')),
          h('span.acc-faces', { 'aria-hidden': 'true' }, face(a.people.find((one) => one.id === a.owner))),
          icons.arrow(),
        );
      const holder = people().find((one) => one.id === a.owner);
      const theirs =
        !a.mine &&
        holder &&
        h('.row', face(holder), h('span.t', h('b', `${holder.name}’s account`), a.counts && h('span.hint', 'Everyone sees it')));
      const older =
        more &&
        h(
          'button.btn',
          {
            type: 'button',
            'data-go': 'older/',
            onclick: async (e) => {
              const button = e.currentTarget;
              button.disabled = true;
              pages++;
              const failure = await p.again();
              if (!failure) return;
              pages--;
              button.disabled = false;
              button.focus({ preventScroll: true });
              toast(words(failure));
            },
          },
          h('span', 'Show older'),
        );
      return [
        card,
        [
          ...bankBoxes([a]),
          h('.acc-who', sees, whose, theirs),
          list.length
            ? h('.list', days(list, currency, a))
            : h('.none', h('h3', since ? `Nothing since ${dateWords(since)}` : 'No transactions yet')),
          older,
          // Said whenever the person sees an account from a day on, whether or not it has older rows.
          !more && list.length > 0 && since && h('p.acc-from', `Shown from ${dateWords(since)}`),
        ],
      ];
    }

    const redraw = live(p, screen, {
      read: () => Promise.all([api('GET', `/api/accounts/${id}`), entries()]),
      draw,
      label: 'Balance',
      early: before && balanceCard(before),
      // Nothing of an account this person may no longer see stays, its name included.
      gone: () => {
        heading.gone();
        p.who = null;
      },
    });
    p.saved = (account, change) => account === p.id && redraw(([a]) => Object.assign(a, change));
  }

  budget.register('account', (p) => {
    const screen = budget.screen({ title: 'Account', card: [], body: [], look: '.sw' });
    screen.classList.add('acc-page');
    accountPage(p, screen);
    return screen;
  });
}
