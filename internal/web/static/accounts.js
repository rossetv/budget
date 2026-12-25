'use strict';
// The Accounts page, one account and who sees it.
{
  const { h, face, icons, api, words, toast, day, yearOf, daysBetween, both, cash, wholeCash, decimalsOf, currencyName, didNotLoad } = kit;

  const money = (amount, code) => cash(amount, { code, decimals: decimalsOf(code) });

  const today = () => budget.view.page.today;
  const people = () => budget.view.page.people || [];
  const nameOf = (id) => people().find((one) => one.id === id)?.name;
  const dateWords = (date) => day(date, { day: 'numeric', month: 'long', ...yearOf(date, today()) });

  const WHY = {
    card: 'It’s a card, so it isn’t in the total',
    loan: 'It’s a loan, so it isn’t in the total',
    currencies: 'It holds several currencies, so it isn’t in the total',
    // What one currency holds when there is none to add everything up in.
    'no-one-currency': 'There is no one currency to add it up in',
    'no-rate': 'No exchange rate, so it isn’t in the total',
    'no-balance': 'The bank gave no balance',
    'no-price': 'No price yet, so it isn’t in the total',
    'too-large': 'Too large to add up, so it isn’t in the total',
  };
  const trouble = (a) => {
    if (a.trouble === 'ended') return 'The bank’s access has ended, so this may be out of date';
    if (a.trouble === 'old') {
      const since = a.read ? ` since ${dateWords(kit.localDay(a.read))}` : ' for more than a day';
      return `Not read${since}, so this may be out of date`;
    }
    if (a.trouble === 'entries') return 'Its transactions could not be read, so they may be out of date';
    return '';
  };
  const rateNote = (a) => (a.rate_day ? `Converted at the rate of ${dateWords(a.rate_day)}` : '');
  const place = (a) =>
    [a.bank, a.kind === 'pocket' ? 'pocket' : a.ending && `ending ${a.ending}`].filter(Boolean).join(', ');
  const counted = (a) => a.why == null && a.worth != null;
  // In the person's currency, for one in no total too.
  const worthOf = (a) => (a.why == null ? a.worth : a.converted);
  const why = (a) => WHY[a.why === 'currencies' && a.currency ? 'no-one-currency' : a.why];
  // The large figure shrinks on a computer, so that a long amount is not broken over two lines.
  const figureClass = (text) => `span.fig${text.length > 11 ? '.acc-longer' : text.length > 8 ? '.acc-long' : ''}`;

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
    p.again = () => redrawOwn(p, p.what.read, p.what.heading, (thing) => seesPage(p, (p.what = p.what.of(thing))));
    return seesPage(p, p.what);
  });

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
    // One save at a time, each worked out from what the one before it left.
    what.change = (to, counts) => {
      waiting++;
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
          if (!--waiting) draw();
        }
      });
      p.saving = saved.catch(() => {});
      return saved;
    };
    const said = h('p.hint');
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
          what.change(to).catch(notSaved);
        });
        const el = h(
          `label.way.plain${fixed || locked ? '.off' : ''}`,
          input,
          face(person),
          h('span.t', h('b', person.name), hint),
          h('span.tickbox.square', icons.tick()),
        );
        return { el, person, input, hint };
      });
    function draw() {
      said.textContent = lead(ticked);
      for (const { person, input, hint } of rows) {
        input.checked = person.id === owner || ticked.includes(person.id);
        hint.textContent = note(person, input.checked);
      }
      const focused = under.contains(document.activeElement);
      under.replaceChildren(...[below?.(ticked)].flat().filter(Boolean));
      if (focused) under.querySelector('input')?.focus({ preventScroll: true });
    }
    draw();
    return budget.page(
      heading,
      [
        said,
        h('.ways', rows.map((row) => row.el)),
        people.length < 2 && h('p.hint', 'There is nobody else in the household to share it with yet.'),
        under,
      ],
      null,
      back,
    );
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
    const controls = () => [...p.el.querySelectorAll('button, input')];
    const at = controls().indexOf(document.activeElement);
    const key = at >= 0 && document.activeElement.dataset.key;
    if (a?.mine) p.el.replaceChildren(draw(a));
    else {
      // A question still open names it.
      budget.shut();
      p.el.replaceChildren(budget.page(heading, didNotLoad(new kit.Failure('not-found')), null, 'Back'));
    }
    const to = (key && p.el.querySelector(`[data-key="${key}"]`)) || controls()[at];
    to?.focus({ preventScroll: true });
  }

  // ---- a page that reads from the server, and reads again after a change

  // Draws the card and the body in place. Without an answer yet it shows bones, and after a failure says
  // so; one that fails while something is shown leaves it as it was.
  function live(p, screen, { read, draw, label, gone }) {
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
        card.replaceChildren(h('.deck-head', h('b', label)));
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
      else kit.swap(() => [body, ...body.children, ...[...card.children].slice(1)], fill, card.closest('.deck-card'));
      shown = true;
      p.el.scrollTop = scrollTop;
      if (focused) body.querySelector(`[data-go="${focused}"]`)?.focus({ preventScroll: true });
    }
    function wait() {
      card.replaceChildren(h('.deck-head', h('b', label)), h('.deck-fig', h('span.fig', '\u00a0')));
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

  // Who else sees an account: the people it is shared with, or the one who shares it with me.
  function sharedWith(a) {
    const others = people().filter((one) => one.id !== budget.me().id);
    if (!a.mine) return nameOf(a.owner) || 'everyone';
    const ids = a.counts ? others.map((one) => one.id) : a.viewers || [];
    return both(others.filter((one) => ids.includes(one.id)).map((one) => one.name));
  }

  function accountRow(a, currency) {
    const worth = worthOf(a);
    const converted = worth != null && a.currency !== currency.code && a.balance != null;
    const figure =
      worth != null
        ? cash(worth, currency)
        : a.balance != null && a.currency
          ? money(a.balance, a.currency)
          : '';
    const inside = [converted && money(a.balance, a.currency), a.why && why(a), rateNote(a)]
      .filter(Boolean)
      .join(', ');
    return h(
      'button.reg',
      { type: 'button', 'data-go': `account/${a.id}`, onclick: () => budget.push('account', a.id) },
      h('span.acc-tile', kit.accIcon(a.icon)),
      h(
        'span.reg-text',
        h('span.reg-name', a.name),
        h('small', place(a)),
        inside && h('small', inside),
        a.trouble && h('small.caution', trouble(a)),
      ),
      h(
        'span.reg-end',
        h('b', figure),
        a.rate_day && h('span.flag.down', 'Old rate'),
        a.counts && h('span.flag', 'Shared budget'),
        !a.mine && !a.counts && h('span.flag', `${nameOf(a.owner)} shares it`),
      ),
    );
  }

  function group(title, sum, rows) {
    return h('section', h('.reg-head', h('h2', title), h('span', sum)), rows);
  }

  function accountsPage(data) {
    const { currency, accounts, assets } = data;
    const amount = (value) => wholeCash(value, currency);
    const things = [...accounts, ...assets];
    // Past three, two are named and the rest counted, so that long names don't fill a phone's screen.
    const some = (names) => both(names.length > 3 ? [...names.slice(0, 2), `${names.length - 2} more`] : names);
    const gone = data.left_out.filter((one) => one.why === 'gone').map((one) => one.name);
    const groups = new Map();
    for (const a of accounts) {
      const names = sharedWith(a);
      const title = names ? `Shared with ${names}` : 'Only you';
      groups.set(title, [...(groups.get(title) || []), a]);
    }
    const ordered = [...groups].sort(([a], [b]) => (a === 'Only you') - (b === 'Only you'));
    const add = h(
      'button.row.add',
      { type: 'button', 'data-go': 'add-asset/', onclick: () => budget.push('add-asset') },
      h('span.av.plus', icons.plus()),
      h('span.t', h('b', 'Add something you own')),
      icons.arrow(),
    );
    // With no one currency, or nothing that could be added up, no total and no sums are shown.
    const summed = !!currency.code && (!things.length || things.some(counted));
    const figure = amount(data.total);
    const card = [
      h('.deck-head', h('b', 'Everything here'), h('small', { 'data-since': data.oldest }, updated(data.oldest))),
      summed
        ? h('.deck-fig', h(figureClass(figure), figure))
        : !currency.code && things.length > 0 && h('.deck-fig', h('p', 'What is here is in more than one currency, so there is no total.')),
      summed && h(
        '.deck-foot',
        h(
          '.acc-legend',
          h('div', h('i'), h('span', 'At your banks'), h('b', amount(data.banks))),
          h('div', h('i.left'), h('span', 'Kept by hand'), h('b', amount(data.kept))),
        ),
        gone.length > 0 && h('small.fine', `No longer given by the bank: ${some(gone)}.`),
      ),
    ];
    const body = [
      !accounts.length &&
        !assets.length &&
        h('.none', h('h3', 'Nothing here yet'), 'Bank accounts of yours or shared with you show here, and what you keep by hand.'),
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
      ),
    ];
    return [card, body];
  }

  budget.register('accounts', (p) => {
    const screen = budget.screen({ title: 'Accounts', card: [], body: [] });
    live(p, screen, { read: () => api('GET', '/api/accounts'), draw: accountsPage, label: 'Everything here' });
    // A page under another is inert, so losing that is being come back to: what may be seen can have changed.
    new MutationObserver(() => !p.el.inert && p.again()).observe(p.el, { attributeFilter: ['inert'] });
    return screen;
  });

  // The way to the page from one's own profile, with the total. p.again reads it again; p.dimTotal greys it
  // until the next read.
  budget.accountsRow = (p) => {
    const count = h('span.hint', '\u00a0');
    const sum = h('b.holds-sum');
    let asked = 0;
    const show = ({ accounts, assets, currency, total }) => {
      count.textContent = accounts.length ? `${accounts.length} ${accounts.length === 1 ? 'account' : 'accounts'}` : 'None yet';
      const figure = currency.code && [...accounts, ...assets].some(counted) ? wholeCash(total, currency) : '';
      if (figure && figure !== sum.textContent) {
        kit.move(sum, [{ opacity: 0, translate: '0 6px' }, { opacity: 1, translate: '0 0' }]);
      }
      sum.textContent = figure;
      sum.classList.remove('dim');
    };
    p.dimTotal = () => {
      asked++;
      sum.classList.add('dim');
    };
    p.again = async () => {
      const mine = ++asked;
      try {
        const answer = await api('GET', '/api/accounts');
        if (mine === asked) show((p.total = answer));
      } catch {
        // Greyed, it may be in a currency no longer chosen.
        if (mine === asked && sum.classList.contains('dim')) sum.textContent = '';
      }
    };
    if (p.total) {
      show(p.total);
      sum.getAnimations().forEach((one) => one.finish());
    }
    p.again();
    // What the pages opened from here change is read when they are left.
    p.watch ??= new MutationObserver(() => !p.el.inert && p.again());
    p.watch.observe(p.el, { attributeFilter: ['inert'] });
    return h(
      'button.row',
      { type: 'button', 'data-go': 'accounts/', onclick: () => budget.push('accounts') },
      h('span.acc-tile', icons.check()),
      h('span.t', h('b', 'Accounts'), count),
      sum,
      icons.arrow(),
    );
  };

  // ---- who sees an account

  // What the sentence at the top says about these ticks, for the people other than the owner.
  function tells(others, ticked) {
    if (!others.length) return 'Only you can see it.';
    const seen = others.filter((one) => ticked.includes(one.id)).map((one) => one.name);
    const unseen = others.filter((one) => !ticked.includes(one.id)).map((one) => one.name);
    if (!unseen.length) return 'They see its balance and every transaction in it.';
    const whose = unseen.length > 1 ? 'their' : `${unseen[0]}’s`;
    const hidden = `${both(unseen)} can’t tell it exists.`;
    if (!seen.length) return `${hidden} It isn’t in ${whose} lists, totals, search, alerts or Claude.`;
    return `${both(seen)} see${seen.length > 1 ? '' : 's'} its balance and every transaction in it. ${hidden}`;
  }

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
      owner: a.owner,
      people: a.people,
      ticked: counts ? ids : a.viewers || [],
      locked: counts && !admin,
      lead: (ticked) =>
        counts && !admin
          ? 'It counts in the shared budget, so everyone sees it. Only the admin can take it out.'
          : tells(others, ticked),
      note: (person, on) => (person.id === a.owner ? 'It’s your account' : on ? 'Sees everything in it' : 'Doesn’t see it'),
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
          if (!counts) return what.change((ids) => ids, true).catch(notSaved);
          e.preventDefault();
          takeOut(ticked, `What is spent from ${a.name} stops coming off what’s left. The people ticked still see it.`);
        });
        const hint = counts
          ? 'What is spent from it comes off what’s left.'
          : !admin
            ? 'Only the admin can make an account count.'
            : all
              ? 'What is spent from it comes off what’s left.'
              : 'Only an account everyone in the budget sees can count.';
        return [
          h('h2.sec', 'Budget'),
          h(
            `label.acc-switch${able ? '' : '.off'}`,
            h('span.t', h('b', 'Count it in the shared budget'), h('span.hint', hint)),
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
    p.again = () => redrawOwn(p, () => readAccount(p.a.id), 'Whose account it is', (a) => whosePage((p.a = a)));
    return whosePage(p.a);
  });

  function whosePage(a) {
    // One that counts stays in sight. Whether the plan has a line paid through it is not known here.
    const lost = a.counts ? '' : ' If your plan has lines paid through it, they are then ticked off by hand.';
    const give = (person) =>
      budget.ask({
        heading: `Give ${a.name} to ${person.name}?`,
        body: `${person.name} decides who sees it from now on, and you see it only if they tick you or while it counts in the shared budget.${lost} Its notes, receipts and categories go with it. The people you ticked are not kept.`,
        yes: `Give it to ${person.name}`,
        no: 'Keep it mine',
        act: async () => {
          try {
            await api('PUT', `/api/accounts/${encodeURIComponent(a.id)}/owner`, { person: person.id });
          } catch (failure) {
            if (failure.code !== 'not-found') throw failure;
            return changedUnder();
          }
          // An account that does not count is out of sight from now, so its pages go too.
          budget.pop();
          if (!a.counts) budget.pop();
          budget.reread();
        },
      });
    return budget.page(
      'Whose account it is',
      [
        h('p.hint', 'It is yours now. Give it to someone else, and they decide who sees it.'),
        h(
          'div',
          a.people
            .filter((one) => one.id !== a.owner)
            .map((one) =>
              h(
                'button.row',
                { type: 'button', onclick: () => give(one) },
                face(one),
                h('span.t', h('b', one.name)),
                icons.arrow(),
              ),
            ),
        ),
      ],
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
  function entryRow(entry, currency, severalCards) {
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
        ? `${entry.plan_line}, in your plan`
        : entry.as === 'income' && 'Money in';
    if (line) button.querySelector('.what small').textContent = line;
    button.querySelector('.sum em').classList.remove('back');
    // A move is in no sum of the budget, which is nothing to grey out or strike through here.
    if (moved) row.classList.remove('off');
    return row;
  }

  function days(entries, currency) {
    const severalCards = new Set(entries.filter((e) => e.way.kind === 'card' && e.by).map((e) => e.by)).size > 1;
    const byDay = new Map();
    for (const entry of entries) byDay.set(entry.date, [...(byDay.get(entry.date) || []), entry]);
    return [...byDay].map(([date, list]) =>
      h(
        'section',
        h('.day', h('h3', dayName(date))),
        h(
          'ul',
          list.map((entry) => entryRow(entry, currency, severalCards)),
        ),
      ),
    );
  }

  function figureOf(a) {
    if (a.balance != null && a.currency) return money(a.balance, a.currency);
    return a.why === 'currencies' ? 'Several' : 'No balance';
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

    function draw([a, { currency, entries: list, more }]) {
      p.who = { name: a.name, account: a };
      heading.draw(a);
      const others = (a.people || []).filter((one) => one.id !== a.owner);
      const card = [
        h('.deck-head', h('b', 'Balance'), h('small', place(a)), a.bank_name && h('small', `The bank calls it ${a.bank_name}`)),
        h(
          '.deck-fig',
          h(figureClass(figureOf(a)), figureOf(a)),
          h('p', a.counts ? 'Counts in the shared budget.' : 'Doesn’t count in the shared budget.'),
          worthOf(a) != null && a.currency !== a.worth_in.code && h('p', `Worth ${cash(worthOf(a), a.worth_in)} in ${currencyName(a.worth_in.code)}.`),
          a.why && h('p', `${why(a)}.`),
          a.trouble && h('p', `${trouble(a)}.`),
          rateNote(a) && h('p', `${rateNote(a)}.`),
        ),
      ];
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
          h('span.acc-faces', viewers.map((one) => face(one))),
          h(
            'span.t',
            h('b', 'Who sees this account'),
            h('span.hint', seen.length ? `You and ${both(seen.map((one) => one.name))}` : 'Only you'),
          ),
          icons.arrow(),
        );
      const whose =
        a.mine &&
        budget.me().admin &&
        others.length > 0 &&
        h(
          'button.row',
          { type: 'button', 'data-go': 'whose/', onclick: () => budget.push('whose') },
          h('span.acc-faces', face(a.people.find((one) => one.id === a.owner))),
          h('span.t', h('b', 'Whose account it is'), h('span.hint', 'Yours')),
          icons.arrow(),
        );
      const theirs =
        !a.mine &&
        h(
          'p.hint',
          a.counts
            ? 'It counts in the shared budget, so everyone sees it.'
            : `${nameOf(a.owner) || 'Its owner'} shares it with you, and decides who sees it.`,
        );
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
          h('div', sees, whose, theirs),
          list.length
            ? h('.list', days(list, currency))
            : h('.none', h('h3', 'Nothing yet'), 'The bank has given no transactions for it.'),
          older,
        ],
      ];
    }

    const redraw = live(p, screen, {
      read: () => Promise.all([api('GET', `/api/accounts/${id}`), entries()]),
      draw,
      label: 'Balance',
      // Nothing of an account this person may no longer see stays, its name included.
      gone: () => {
        heading.gone();
        p.who = null;
      },
    });
    p.saved = (account, change) => account === p.id && redraw(([a]) => Object.assign(a, change));
  }

  budget.register('account', (p) => {
    const screen = budget.screen({ title: 'Account', card: [], body: [] });
    screen.classList.add('acc-page');
    accountPage(p, screen);
    return screen;
  });
}
