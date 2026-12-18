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

  const changes = { people: {}, removed: [], added: [], owners: {}, settings: {}, disconnected: [] };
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
    let name = ago ? earlier || `earlier-${ago}` : state;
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
      for (const purchase of day.purchases) purchase.by = owner(purchase.way, purchase.by);
    }
    return page;
  }

  async function settings() {
    const all = await read(state === 'by-hand' ? 'settings-by-hand' : 'settings');
    all.people = patched(all.people);
    const ways = all.ways.map((way) => ({ ...way, person: owner(way, way.person) }));
    const known = new Set(ways.map((way) => `${way.kind}/${way.last4}`));
    for (const [key, person] of Object.entries(changes.owners)) {
      const [kind, last4] = key.split('/');
      if (!known.has(key)) ways.unshift({ kind, last4, network: '', lastUsed: '', person });
    }
    all.ways = ways;
    all.timeZone = changes.settings.timeZone || all.timeZone;
    all.banks = all.banks.filter((bank) => !changes.disconnected.includes(bank.id));
    for (const account of all.banks.flatMap((bank) => bank.accounts)) {
      if (changes.counted) account.counts = changes.counted.includes(account.id);
    }
    if (state === 'yen') {
      all.budget.currency = { code: 'JPY', decimals: 0 };
      for (const account of all.banks.flatMap((bank) => bank.accounts)) account.currency = 'JPY';
    }
    if (changes.budget) Object.assign(all.budget, changes.budget);
    return all;
  }

  async function answer(method, path, body) {
    const id = +path.split('/')[3];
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
    if (path === '/api/tracking') return void (changes.tracked = true);
    if (path === '/api/accounts') return void (changes.counted = JSON.parse(body).accounts);
    if (path === '/api/budget/preview') return { from: (await period(0)).period?.first || '' };
    if (path === '/api/budget') return void (changes.budget = JSON.parse(body));
    if (path.startsWith('/api/banks?')) return read('banks');
    if (path.startsWith('/api/banks/')) return void changes.disconnected.push(id);
    if (path === '/api/settings' && method === 'GET') return settings();
    if (path === '/api/settings') return void Object.assign(changes.settings, JSON.parse(body));
    if (path === '/api/profile') {
      const { people, ways } = await settings();
      const person = people.find((one) => one.id === me);
      return { person, people: people.map(face), ways: ways.filter((way) => isAdmin || way.person === me) };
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

  window.fetch = async (path, { method = 'GET', body } = {}) => {
    const given = await answer(method, path, body);
    return new Response(given ? JSON.stringify(given) : null, { status: given ? 200 : 204 });
  };
}
