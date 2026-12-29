'use strict';
// Opens the page on the made-up answers in this folder, with no server: open index.html from disk and
// choose a state. The address can name one too: index.html?state=fast&as=member, and a step of
// setup for /api/setup: index.html?setup=budget-several
// Changes are kept in memory until the page is loaded again.
// This folder is for looking at the page by hand: the app itself never serves it.
{
  const STATES = [
    'pace',
    'fast',
    'extra',
    'gone',
    'monday',
    'hours',
    'limit',
    'soon',
    'purchases',
    'slow',
    'disconnected-admin',
    'disconnected-member',
    'disconnected-unread-admin',
    'disconnected-unread-member',
    'new-admin',
    'new-member',
    'month',
    'day',
    'by-hand',
    'no-budget',
    'two-accounts',
    'two-banks-refused',
    'reconnect-admin',
    'booked',
    'yen',
    'tenge',
    'tenge-long',
    'tenge-earlier',
    'no-rate',
    'short',
    'plain',
    'pending',
    'many-cards',
  ];
  const address = new URLSearchParams(location.search);
  const state = STATES.includes(address.get('state')) ? address.get('state') : 'pace';
  const isAdmin = address.get('as') !== 'member';
  const me = isAdmin ? 1 : 2;

  const panel = document.querySelector('#states');
  const folder = panel.querySelector('[type=file]');
  const [chosen, as] = panel.querySelectorAll('select');
  chosen.append(...STATES.map((name) => new Option(name, name, false, name === state)));
  as.value = isAdmin ? 'admin' : 'member';
  for (const select of [chosen, as]) {
    select.addEventListener('change', () => {
      address.set(select.name, select.value);
      location.search = address;
    });
  }

  // A browser lets a page from disk read other files only once someone has chosen them. They are kept for
  // the tab; after a change to a file, choose the folder again.
  const serverFetch = window.fetch.bind(window);
  let files = JSON.parse(sessionStorage.getItem('states'));
  const picked = new Promise((done) => {
    folder.addEventListener('change', async () => {
      const list = [...folder.files].filter((file) => file.name.endsWith('.json'));
      const texts = await Promise.all(list.map(async (file) => [file.name, await file.text()]));
      files = Object.fromEntries(texts);
      sessionStorage.setItem('states', JSON.stringify(files));
      done();
    });
  });
  function askForFolder() {
    panel.open = true;
    folder.parentNode.hidden = false;
    return picked;
  }
  // The first read finds out whether this browser needs the folder; the others wait for it.
  let ready = null;
  async function read(name) {
    if (files) folder.parentNode.hidden = false;
    else await (ready ??= serverFetch('pace.json').then(() => {}, askForFolder));
    return files ? JSON.parse(files[`${name}.json`]) : (await serverFetch(`${name}.json`)).json();
  }

  // ---- the answers, with what has been changed since

  const changes = { people: {}, removed: [], added: [], owners: {}, disconnected: [] };
  // Where the cards are many, the period is the usual one.
  const pageOf = { 'many-cards': 'pace' };
  let refreshes = 0;

  const patched = (people) =>
    [...people, ...changes.added]
      .filter((person) => !changes.removed.includes(person.id))
      .map((person) => ({ ...person, ...changes.people[person.id] }));
  const face = ({ id, name, admin, colour, picture }) => ({ id, name, admin, colour, picture });
  const owner = (way, id) => {
    const now = changes.owners[`${way.kind}/${way.last4}`] ?? id;
    return changes.removed.includes(now) ? 1 : now;
  };

  async function period(ago, isRefresh) {
    const earlier = { month: 'earlier-month', 'tenge-earlier': `tenge-earlier-${ago}` }[state];
    let name = ago ? earlier || `earlier-${ago}` : pageOf[state] || state;
    if (!ago && refreshes && state === 'hours') name = 'pace';
    if (!ago && refreshes > 1 && state === 'slow') name = 'pace';
    const page = await read(name);
    page.me = me;
    page.people = patched(page.people).map(face);
    if (!isAdmin) {
      page.access = page.access.filter((bank) => bank.ended && bank.counts);
      page.unusable = [];
    }
    if (isRefresh && page.state === 'live' && !page.nextTry) [page.ageSeconds, page.due] = [0, false];
    for (const day of page.period?.days || []) {
      for (const purchase of day.purchases) {
        purchase.by = owner(purchase.way, purchase.by);
        purchase.note = notes[purchase.id] || '';
        purchase.receipts = receipts[purchase.id] ??= (purchase.receipts || []).map(drawn);
        if (names[purchase.merchant]) purchase.name = names[purchase.merchant];
        sorted(purchase, page.categories || []);
      }
    }
    return page;
  }

  async function settings() {
    const all = await read({ 'by-hand': 'settings-by-hand', 'many-cards': 'settings-many' }[state] || 'settings');
    all.people = patched(all.people);
    const ways = all.ways.map((way) => ({ ...way, person: owner(way, way.person) }));
    const known = new Set(ways.map((way) => `${way.kind}/${way.last4}`));
    for (const [key, person] of Object.entries(changes.owners)) {
      const [kind, last4] = key.split('/');
      if (!known.has(key)) ways.unshift({ kind, last4, network: '', lastUsed: '', person });
    }
    all.ways = ways;
    all.banks = all.banks.filter((bank) => !changes.disconnected.includes(bank.id));
    for (const account of all.banks.flatMap((bank) => bank.accounts)) {
      if (changes.counted) account.counts = changes.counted.includes(account.id);
    }
    if (state === 'yen') {
      all.budget.currency = { code: 'JPY', decimals: 0 };
      for (const account of all.banks.flatMap((bank) => bank.accounts)) account.currency = 'JPY';
    }
    if ('trackFrom' in changes) all.trackFrom = changes.trackFrom;
    changes.budgets ??= all.budgets.entries;
    all.budgets = listed(changes.budgets, (await period(0)).today);
    return all;
  }

  // ---- categories: a purchase's own choice, else its merchant's default

  const names = {};
  const notes = { a3917b72549398ecf972a71a14b236ce: 'Anniversary dinner' };
  const receipts = {};
  // Past every number the samples use.
  let lastReceipt = 100;
  // A sample has no file behind its address, so a photo is shown as a blank slip.
  const SLIP = 'data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="300" height="450"><rect width="300" height="450" fill="%23f4f0e4"/></svg>';
  const drawn = (r) => (r.kind === 'photo' ? { ...r, address: SLIP } : r);
  const own = { a5323e5fdb153b15e5444e662285b64d: 1 };
  const merchantDefault = { 'Quick Courier': 2, 'Corner Coffee': 2, 'Noodle House': 2, 'City Trams': 3 };
  function sorted(purchase, categories) {
    const mine = own[purchase.id];
    purchase.categoryId = mine ?? (merchantDefault[purchase.merchant] || 0);
    purchase.category = categories.find((c) => c.id === purchase.categoryId)?.name || '';
  }
  async function category(id, { merchant, categoryId }) {
    const page = await period(0);
    const find = () => page.period.days.flatMap((d) => d.purchases).find((one) => one.id === id);
    const purchase = find();
    // The pick is this purchase's, and the merchant's for purchases still to come: the ones already
    // here that followed the merchant keep the category they have now.
    for (const one of page.period.days.flatMap((d) => d.purchases)) {
      if (one.merchant === purchase.merchant && own[one.id] === undefined) own[one.id] = one.categoryId;
    }
    own[id] = categoryId;
    if (categoryId) merchantDefault[purchase.merchant] = categoryId;
    else delete merchantDefault[purchase.merchant];
    sorted(purchase, page.categories);
    return purchase;
  }

  // A refusal, as the page reads one.
  class Refusal {
    constructor(status, code, field = '') {
      Object.assign(this, { status, body: { code, field, message: code } });
    }
  }

  // The budgets as the page lists them, newest first, with the phase of each against today.
  function listed(items, today) {
    const newestFirst = [...items].sort((a, b) => (a.first < b.first ? 1 : -1));
    const entries = newestFirst.map((item, i) => {
      const later = newestFirst[i - 1];
      const phase = item.first > today ? 'later' : !later || later.first > today ? 'now' : 'earlier';
      return { ...item, last: later ? dayBefore(later.first) : '', phase };
    });
    return {
      entries,
      current: entries.find((e) => e.phase === 'now') || null,
      next: entries.findLast((e) => e.phase === 'later') || null,
    };
  }
  function dayBefore(day) {
    const date = new Date(`${day}T00:00:00Z`);
    date.setUTCDate(date.getUTCDate() - 1);
    return date.toISOString().slice(0, 10);
  }
  // A budget as the page sends it, as an entry of the list. A day of the weekday or the month comes from the first day.
  function budgetEntry(input, was) {
    const entry = { first: input.first, matched: input.matched, pick: input.pick, source: was?.source || '', periods: was?.periods || 0 };
    const currency = { code: 'EUR', decimals: 2 };
    if (input.matched) return { ...entry, amount: was?.amount ?? 45000, currency, every: 'week', day: 1 };
    const on = input.first && input.every !== 'day' ? new Date(`${input.first}T00:00:00Z`) : null;
    const day = !on ? input.day : input.every === 'week' ? on.getUTCDay() || 7 : on.getUTCDate();
    return { ...entry, amount: input.amount, currency, every: input.every, day };
  }
  async function budgets(method, path, body) {
    await settings();
    const list = changes.budgets;
    const key = decodeURIComponent(path.split('/')[3] || '');
    const was = list.find((item) => item.first === (key === 'beginning' ? '' : key));
    const input = body && JSON.parse(body);
    if (path.endsWith('/preview')) {
      const entry = budgetEntry(input, was);
      const others = list.filter((item) => item !== was);
      const before = others.findLast((item) => item.first < input.first);
      const after = others.find((item) => item.first > input.first);
      return {
        every: entry.every,
        day: entry.day,
        before: before && input.first ? dayBefore(input.first) : '',
        until: after ? dayBefore(after.first) : '',
        opens: '',
        changes: 0,
        span: null,
      };
    }
    if (method === 'DELETE') {
      if (list.length === 1) return new Refusal(409, 'only-budget');
      list.splice(list.indexOf(was), 1);
      return;
    }
    if (list.some((item) => item !== was && item.first === input.first)) return new Refusal(409, 'same-day', 'first');
    if (method === 'PUT') list.splice(list.indexOf(was), 1);
    list.push(budgetEntry(input, was));
    list.sort((a, b) => (a.first < b.first ? -1 : 1));
  }

  async function answer(method, path, body, headers) {
    const id = +path.split('/')[3];
    if (path.startsWith('/api/purchases/') && path.endsWith('/note')) {
      notes[decodeURIComponent(path.split('/')[3])] = JSON.parse(body).note;
      return;
    }
    if (path.startsWith('/api/purchases/') && path.split('/')[4] === 'receipts') {
      const [, , , purchase, , receipt] = path.split('/').map(decodeURIComponent);
      const list = (receipts[purchase] ??= []);
      if (method === 'DELETE') return void (receipts[purchase] = list.filter((one) => one.id !== +receipt));
      if (list.length >= 10) return new Refusal(409, 'receipts-full');
      const added = {
        id: ++lastReceipt,
        name: decodeURIComponent(headers['X-Receipt-Name']),
        kind: body.type === 'application/pdf' ? 'pdf' : 'photo',
        size: body.size,
        day: new Date().toISOString().slice(0, 10),
        by: 'you',
        address: URL.createObjectURL(body),
      };
      list.push(added);
      return { receipt: added, already: false };
    }
    if (path === '/api/merchants') {
      const { merchant, name } = JSON.parse(body);
      if (name) names[merchant] = name;
      else delete names[merchant];
      return;
    }
    if (path.startsWith('/api/purchases/') && path.endsWith('/category'))
      return category(decodeURIComponent(path.split('/')[3]), JSON.parse(body));
    if (path.startsWith('/api/period')) return period(+path.split('=')[1]);
    if (path === '/api/refresh') {
      refreshes++;
      await new Promise((done) => setTimeout(done, 1300));
      return period(0, true);
    }
    if (path.startsWith('/api/setup')) {
      const named = address.get('setup') || 'done';
      // Once the accounts are ticked, the question about where to count from comes next, until it is answered.
      const asked = named === 'accounts' && changes.counted && !changes.tracked;
      return read(asked ? 'setup-tracking' : `setup-${named}`);
    }
    if (path === '/api/tracking') {
      changes.tracked = true;
      return void (changes.trackFrom = JSON.parse(body).from);
    }
    if (path === '/api/tracking/preview') {
      const { from } = JSON.parse(body);
      const days = (await period(0)).period?.days || [];
      return { hidden: from ? days.flatMap((day) => day.purchases).filter((one) => one.date < from).length : 0 };
    }
    if (path.startsWith('/api/budgets')) return budgets(method, path, body);
    if (path.startsWith('/api/accounts') && method === 'PUT' && JSON.parse(body).check) return { loses: false };
    if (path === '/api/accounts') return void (changes.counted = JSON.parse(body).accounts);
    if (path.startsWith('/api/banks?')) return read('banks');
    if (path.startsWith('/api/banks/')) return void changes.disconnected.push(id);
    if (path === '/api/settings' && method === 'GET') return settings();
    if (path === '/api/profile') {
      const { people, ways } = await settings();
      const person = people.find((one) => one.id === me);
      const accountCurrency = (await settings()).budget.currency;
      return {
        person,
        people: people.map(face),
        ways: ways.filter((way) => isAdmin || way.person === me),
        accountCurrency,
        rate: person.currency ? rateLine(accountCurrency, person.currency) : null,
      };
    }
    if (path === '/api/connect') {
      // Back from the bank, setup goes on to the accounts to tick; another bank, after setup, comes back
      // with its accounts still to tick on its own page.
      const setup = address.get('setup') && 'accounts';
      const result = !setup && !JSON.parse(body).connection ? 'added' : 'done';
      return { url: `?state=${state}&as=admin${setup ? `&setup=${setup}` : ''}&connect=${result}` };
    }
    if (path.endsWith('/picture')) {
      changes.people[id] = {
        ...changes.people[id],
        picture: method === 'PUT' ? URL.createObjectURL(body) : '',
      };
      return;
    }
    if (method === 'DELETE') return void changes.removed.push(id);
    if (method === 'PATCH') {
      const { pays = [], ...rest } = JSON.parse(body);
      for (const way of pays) changes.owners[`${way.kind}/${way.last4}`] = way.person;
      changes.people[id] = { ...changes.people[id], ...rest };
      return;
    }
    const { last4, ...person } = JSON.parse(body);
    const next = 3 + changes.added.length;
    changes.added.push({ ...person, id: next, admin: false, colour: next - 1, picture: '' });
    if (last4) changes.owners[`card/${last4}`] = next;
  }

  const RATES = { USD: [1.08, 2], GBP: [0.84, 2], KZT: [503.1, 0], EUR: [1, 2] };
  const rateLine = (from, to) => ({
    from,
    to: { code: to, decimals: RATES[to][1] },
    rate: RATES[to][0],
    day: '',
    why: '',
  });

  window.fetch = async (path, { method = 'GET', body, headers } = {}) => {
    const given = await answer(method, path, body, headers);
    if (given instanceof Refusal) return new Response(JSON.stringify(given.body), { status: given.status });
    return new Response(given ? JSON.stringify(given) : null, { status: given ? 200 : 204 });
  };
}
