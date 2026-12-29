'use strict';
// The first page of Settings.
{
  const { $, h, vars, icons, both, lookBacks } = kit;
  const { face, api, ordinal, WEEKDAYS } = kit;
  const { KINDS } = kit;
  const { push, getHouse: house } = budget;
  const { plainPage, section } = budget;
  const { plus, fact, length, shortDay, connectTitle, allAccounts } = budget.pageWords;
  const { daysLeft, leftSaid, room } = budget.bankWords;
  const { shownCash, bankCash, budgetTitle, entryTitle, lapsed } = budget.budgetWords;

  // ---- Settings

  const KEY_HINTS = {
    none: 'No key',
    working: 'Working',
    refused: 'Key refused',
    untried: 'Not tried yet',
    'used-up': 'Until tomorrow',
  };

  // How many limits, rules and regular payments there are, read as Settings opens and as it is come back to.
  const TALLIES = {
    limits: ['/api/limits', (answer) => answer.rows.length],
    rules: ['/api/rules', (answer) => answer.rules.length],
    regular: ['/api/regular', (answer) => answer.coming.length + answer.later.length + answer.stopped.length],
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
    const { current, next } = house().budgets;
    const wanted = current || house().budget;
    const counting = allAccounts().filter((account) => account.counts).map((account) => account.name || KINDS[account.kind] || 'an account');
    const { every, day: on, amount } = wanted;
    const starts = every === 'week' ? `On ${WEEKDAYS[on - 1]}s` : every === 'month' ? `On the ${ordinal(on)}` : 'Each morning';
    const into = counting.length ? `, into ${counting.length > 2 ? `${counting.length} accounts` : both(counting)}` : '';
    // An amount the home no longer goes by is not said.
    const none = lapsed();
    return h(
      'button.row.sw-grand',
      { type: 'button', 'data-go': 'budget/current', onclick: () => push('budget', 'current') },
      h(
        'span.t',
        none
          ? h('b.sw-words', 'No budget yet')
          : amount !== null
          ? h('b', shownCash(amount, wanted.currency), ' ', h('u', EACH[every]))
          : h('b.sw-words', budgetTitle()),
        h('small', none ? 'Set a budget' : amount !== null ? `${starts}${into}` : wanted.matched ? 'It follows a transfer' : 'Choose how much, and how often'),
        !none && amount !== null && bankCash(amount, wanted.currency),
        next && h('small', `${entryTitle(next)} from ${shortDay(next.first)}`),
      ),
      icons.arrow(),
    );
  }

  function settings(p) {
    const { banks, people, priceKey } = house();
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
        fact('categories', null, 'Categories', house().categories.length),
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

  Object.assign(budget.views, { settings });
}
