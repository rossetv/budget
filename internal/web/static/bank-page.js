'use strict';
// The accounts that count, one bank's page, and connecting another.
{
  const { $, $$, h, vars, wait, move, day, both, capital } = kit;
  const { face, api, words, choices, toast } = kit;
  const { tile, KINDS, addDays } = kit;
  const { view, when } = budget;
  const { stack, pop, screen, readHouse, readAgain, getHouse: house } = budget;
  const { plainPage, section } = budget;
  const { top, fill, redraw, longDay, connectTitle, allAccounts, readAccounts } = budget.pageWords;

  // ---- the accounts that count, on the budget's page and on their bank's: each a switch, asked about and saved at once

  const sharedWithAll = (row) =>
    house().people.every((one) => one.id === view.page.me || row?.viewers?.includes(one.id));
  // The row ends in the account's number, so its name needs it only beside a reason.
  const nameOfAccount = (account, all) => toldApart(account, all) || KINDS[account.kind] || 'Account';

  // Someone else's account has its kind, currency and number in its name.
  function nameApart({ name, kind }) {
    const at = (name || '').indexOf(', ');
    return at < 0 ? [name || KINDS[kind] || 'Account'] : [name.slice(0, at), capital(name.slice(at + 2))];
  }

  // The switches pressed and not saved yet, by account, so that a page drawn meanwhile shows them as pressed.
  const pending = new Map();
  const isIn = (account) => (pending.has(account.id) ? pending.get(account.id).on : account.counts);

  // Saves are made in turn, as each sends the whole list: the second starts from what the first one saved.
  let turns = Promise.resolve();
  const changed = new Set();
  let refused = false; // its words stay up until the next press
  function send(account, on, more) {
    const was = allAccounts().filter((one) => one.counts).map((one) => one.id);
    return api('PUT', '/api/accounts', { accounts: on ? [...was, account.id] : was.filter((id) => id !== account.id), was, confirm: [], ...more });
  }
  // Whether the switch would take from the budget the transfer it follows, asked once those before it are saved.
  const losesTransfer = (account, on) => turns.then(() => send(account, on, { check: true })).then(({ loses }) => loses);

  function countIt(account, on, confirm, agreed) {
    const press = { on };
    pending.set(account.id, press);
    refused = false;
    const saved = turns.then(async () => {
      await send(account, on, { confirm: confirm ? [account.id] : [], agreed });
      for (const one of allAccounts()) if (one.id === account.id) one.counts = on;
      changed.add(account.id);
      if (!refused) toast(`${account.name || 'The account'} is ${on ? 'in' : 'out of'} the budget`, true);
    });
    const settled = (failure) => {
      if (pending.get(account.id) === press) pending.delete(account.id);
      // One that waits for a yes changed nothing, so there is nothing to read again.
      if (!pending.size && (failure?.code !== 'loses-transfer' || changed.size)) follow();
    };
    turns = saved.then(settled, settled);
    return saved;
  }

  // The bank is read again after a change, and the figures here and at home follow once that read is over. A
  // bank with no account left in the budget is not waited for, so its accounts are asked about a few times.
  let follows = 0;
  async function follow() {
    const mine = ++follows;
    const newer = () => mine !== follows || pending.size > 0;
    readAgain();
    // The switch has slid across before the lines are drawn anew.
    await wait(450);
    if (newer()) return;
    drawSwitches();
    for (let tries = 0; tries < 5 && changed.size; tries++) {
      if (tries) await wait(2000);
      let accounts;
      try {
        await api('POST', '/api/refresh');
        if (newer()) return;
        await readAgain();
        ({ accounts } = await readAccounts());
      } catch {
        return; // What is not read says so where it stands.
      }
      if (newer()) return;
      drawSwitches();
      if (!accounts.some((one) => changed.has(one.id) && one.why === 'not-read' && one.trouble !== 'ended')) break;
    }
    changed.clear();
  }

  // Draws the pages with switches again, keeping the focus on the one it was on.
  function drawSwitches() {
    for (const p of stack) {
      if (!['bank', 'budget', 'budgets'].includes(p.name)) continue;
      // What is typed stays, and its page only says what became of the budget.
      if ($('form[data-changed]', p.el)) {
        p.changed?.();
        continue;
      }
      const on = p.el.contains(document.activeElement) && document.activeElement.name === 'account' && document.activeElement.value;
      redraw(p);
      if (on) $(`input[name=account][value="${CSS.escape(on)}"]`, p.el)?.focus({ preventScroll: true });
    }
  }

  // full is for the bank's own page: every account, with what is in it and who sees it.
  function countRows(banks, full) {
    let seen = null;
    let asking = false; // a question is on its way
    const counting = () => allAccounts().filter(isIn);
    const rows = banks.flatMap((bank) => bank.accounts.map((account) => row(bank, account))).filter(Boolean);

    function why(account) {
      if (!account.currency) return 'In several currencies, so it can’t count';
      if (account.state !== 'open') return 'Can’t be read';
      const theirs = counting().find((one) => one !== account && one.currency)?.currency;
      if (theirs && account.currency !== theirs) return `In ${account.currency}, the budget is in ${theirs}`;
      return '';
    }
    function owners(account) {
      return `${house().people.find((one) => one.id === account.owner)?.name || 'Someone'}’s`;
    }
    function whose(account) {
      return `${owners(account)}${isIn(account) ? '' : ', not seen by everyone'}`;
    }

    function row(bank, account) {
      const kind = KINDS[account.kind] || 'Account';
      // Of someone else's account only its name and whose it is are known here.
      const reason = account.owner ? whose(account) : why(account);
      const able = isIn(account) || !reason;
      // Another’s has its row only once the read names it.
      if (!full && !able && !account.owner) return null;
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
        checked: isIn(account),
        disabled: !able,
        'aria-label': `${name} in the budget`,
        onchange: () => turn(account, name, input),
      });
      const gap = h('i.sw-noswitch');
      const label = h('span.t', h('b', name), small);
      const line = full ? h('.row.fact.sw-acc', label, holds, able ? input : gap) : h('label.row.fact', label, input);
      line.hidden = !full && !able;
      return { account, line, label, small, sees, holds, input, gap };
    }

    async function turn(account, name, input) {
      const on = input.checked;
      const known = seen?.get(account.id);
      // Without the answer about who sees it, it counts as private.
      const share = on && !account.owner && !(known && sharedWithAll(known));
      const put = (agreed) =>
        countIt(account, on, share, agreed).then(
          () => {
            // Counted or taken out, it is shared with nobody by name any more.
            if (known) known.viewers = [];
          },
          (failure) => {
            input.checked = !on;
            throw failure;
          },
        );
      if (!on && counting().length < 2) {
        input.checked = true;
        return toast('The budget needs one account');
      }
      const failed = (failure) => {
        refused = true;
        toast(`Not saved. ${words(failure)}`);
      };
      let loses = false;
      if (on && !share) {
        // Nothing is asked but where the budget would lose its transfer, which the save itself says.
        try {
          return await put(false);
        } catch (failure) {
          if (failure.code !== 'loses-transfer') return failed(failure);
          loses = true;
        }
      } else {
        // It moves once the person has said yes.
        input.checked = !on;
        if (asking) return;
        asking = true;
        try {
          loses = await losesTransfer(account, on);
        } catch (failure) {
          // What the page shows can be out of date.
          follow();
          return failed(failure);
        } finally {
          asking = false;
        }
      }
      const yes = () => {
        input.checked = on;
        return put(loses);
      };
      const more = loses ? budget.accountWords.LOSES : '';
      if (share) return askToShare(name, yes, more);
      if (on) {
        return budget.ask({ heading: `Put ${name} in the budget?`, body: more, yes: 'Put it in', no: 'Keep it out', plain: true, act: yes });
      }
      const owner = account.owner ? house().people.find((one) => one.id === account.owner)?.name || 'its owner' : 'you';
      budget.ask({
        heading: `Take ${name} out of the budget?`,
        body: `What is spent from it stops coming off what’s left. Only ${owner} will see it then. ${more}`.trim(),
        yes: 'Take it out',
        no: 'Keep it in',
        act: yes,
      });
    }

    // One of another's that the admin may see can be put in; the server refuses it unless everyone does.
    readAccounts().then(
      ({ accounts }) => {
        seen = new Map(accounts.map((account) => [account.id, account]));
        for (const { account, line, label, small, sees, holds, input, gap } of rows) {
          const known = seen.get(account.id);
          if (!known) continue;
          if (account.owner && gap.isConnected) {
            input.disabled = false;
            gap.replaceWith(input);
          }
          // Named, it is no longer one that not everyone sees.
          if (account.owner) {
            small.textContent = owners(account);
            input.disabled = false;
            line.hidden = false;
          }
          if (!full) continue;
          holds.replaceChildren(...held(known));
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

  // What is in an account, with its day where that is old. What is owed is shown as a minus, and what a card
  // holds in the person's favour as a plus, whichever sign the bank gave it.
  function held(known) {
    const { noFigure, warnings } = budget.accountWords;
    const { balance, currency, owes } = known;
    if (balance == null) return [h('small', noFigure(known))];
    const signed = owes == null ? balance : owes ? 0 - Math.abs(balance) : Math.abs(balance);
    const old = warnings({ ...known, rate_day: null });
    const figure = !budget.worth.bare(known) && kit.cash(signed, { code: currency, decimals: kit.decimalsOf(currency) });
    return [figure, ...old.map((day) => h('small', day))].filter(Boolean);
  }

  // Who else sees an account, as their small faces, or a lock where nobody does.
  function seenBy({ counts, viewers }) {
    const others = house().people.filter((one) => one.id !== view.page.me && (counts || viewers?.includes(one.id)));
    if (!others.length) return [house().people.length > 1 && LOCK(), house().people.length > 1 && h('span.sr', 'Only you see it. ')].filter(Boolean);
    return [...others.map((one) => face(one, 'tiny')), h('span.sr', `${both(others.map((one) => one.name))} ${others.length > 1 ? 'see' : 'sees'} it. `)];
  }
  const LOCK = kit.drawing(
    '<svg class="sw-lock" aria-hidden="true" width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="9" width="12" height="8" rx="2.4"></rect><path d="M6.7 9V6.6a3.3 3.3 0 0 1 6.6 0V9"></path></svg>',
  );

  function askToShare(name, share, more) {
    budget.ask({
      heading: `Share ${name} with everyone?`,
      body: `Everyone in the household will see its balance and transactions, people added later too. ${more}`.trim(),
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
    const bank = house().banks.find((one) => one.id === p.id);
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
    // The bar fills as the page arrives, not each time it is drawn again.
    const again = p.drawn;
    p.drawn = true;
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
      // A bank can end access early: the day it was due to end is then still to come.
      !bank.connected && bank.accessEnds && bank.accessEnds <= today && h('p.sw-since', `Since ${longDay(bank.accessEnds)}`),
      bank.connected && [
        vars(h('.sw-ahead', h(`i${again ? '.still' : ''}`), h(`b${wide ? '.inside' : ''}`, `Until ${longDay(bank.accessEnds)}`)), { '--v': `${share(days)}%` }),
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
      (account) => `${account.name}, which is ${house().people.find((one) => one.id === account.owner)?.name || 'someone'}’s,`,
    );
    if (!theirs.length) return '';
    return ` ${both(theirs)} ${theirs.length === 1 ? 'goes' : 'go'} too.`;
  }

  // Settings is read again first, as an account may have been given away on another device.
  async function disconnect(p, button) {
    button.disabled = true;
    let bank;
    let plan;
    let loses;
    try {
      // Without the plan read, the question keeps its words about it.
      [, plan, { loses }] = await Promise.all([
        readHouse(),
        api('GET', '/api/plan').catch(() => null),
        api('DELETE', `/api/banks/${p.id}`, { check: true }),
      ]);
      bank = house().banks.find((one) => one.id === p.id);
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
    const stops = counts(bank) && !house().banks.some((one) => one !== bank && counts(one)) && house().budgets.current;
    budget.ask({
      heading: `Disconnect ${bank.name}?`,
      body: `Its purchases are deleted, with their notes, receipts and categories, yours included.${othersAt(bank)}${stops ? ' The budget stops until another account counts.' : ''} ${bank.name} may not give older entries again.${planned ? ` If your plan has lines paid through ${bank.name}, they are then ticked off by hand.` : ''}${loses ? ` ${budget.accountWords.LOSES}` : ''}`,
      yes: `Disconnect ${bank.name}`,
      no: 'Keep it',
      act: async () => {
        await api('DELETE', `/api/banks/${bank.id}`, { agreed: loses });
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
    load(house().banks.at(-1)?.country || '');
    return plainPage(connectTitle(), form);
  }

  budget.bankWords = { countRows, nameApart, daysLeft, leftSaid, room };
  Object.assign(budget.views, { bank: bankPage, connect: connectPage });
}
