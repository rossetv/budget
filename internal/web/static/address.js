'use strict';
// The address of the page on show, and the browser's own Back, Forward and reload.
// The stack of pages is the one truth. The browser's history holds an entry for Home, one for each page over it
// and one for a sheet, and is brought into step whenever the stack or the sheet changes. An address, such as
// #/accounts/account:4f2a, holds the names of pages and the ids the server knows things by, never what someone typed.
{
  const { $, api } = kit;
  const { app, view, stack, sheet, views } = budget;

  const top = () => stack.at(-1);
  const sheetUp = () => !!$('.panel:not([data-leaving])', sheet);
  const depth = () => stack.length + (sheetUp() ? 1 : 0);

  // ---- an address and the pages it names

  // An id of digits alone is a number to the app, so a text that looks like one is marked.
  const written = (id) => encodeURIComponent(typeof id === 'string' && /^(~|\d+$)/.test(id) ? `~${id}` : id);
  const addressOf = (path) =>
    location.pathname +
    location.search +
    (path.length ? `#/${path.map(({ name, id }) => (id === undefined ? name : `${name}:${written(id)}`)).join('/')}` : '');
  function read(hash) {
    if (!hash.startsWith('#/')) return [];
    try {
      return hash.slice(2).split('/').filter(Boolean).map((part) => {
        const [name, id] = part.split(':').map(decodeURIComponent);
        if (id === undefined) return { name };
        return { name, id: /^\d+$/.test(id) ? Number(id) : id.replace(/^~/, '') };
      });
    } catch {
      return [];
    }
  }
  const pathOf = (pages) => pages.map(({ name, id }) => (id == null ? { name } : { name, id }));

  // ---- which pages an address may open: those that are there, for this person

  const has = (list, id) => list.some((one) => one.id === id);
  const inHouse = (is) => async (id) => is(await budget.askHouse(), id);
  const forAdmin = (is) => async (id) => !!budget.me().admin && is(await budget.askHouse(), id);
  const always = () => true;
  const CHECKS = {
    profile: inHouse(always),
    zone: inHouse(({ people }, id) => has(people, id)),
    settings: forAdmin(always),
    budgets: forAdmin(always),
    tracking: forAdmin(always),
    connect: forAdmin(always),
    add: forAdmin(always),
    'share-prices': forAdmin(always),
    person: forAdmin(({ people }, id) => has(people, id)),
    // One's own may go by no id or by one's own; anyone else's are the admin's to choose.
    cards: async (id) => id === undefined || id === view.page.me || CHECKS.person(id),
    bank: forAdmin(({ banks }, id) => has(banks, id)),
    budget: forAdmin(({ budgets }, id) => id === 'new' || id === 'current' || budgets.entries.some((one) => (one.first || 'beginning') === id)),
    account: async (id) => !!(await api('GET', `/api/accounts/${encodeURIComponent(id)}`)),
    asset: async (id) => has((await api('GET', '/api/accounts')).assets, id),
    plan: async (id) => id === undefined || id === view.page.me || (await api('GET', '/api/plan')).shared.includes(id),
    'plan-line': async (id) => id === undefined || has((await api('GET', '/api/plan')).lines, id),
  };
  // These work on what the page under them holds, so they open by their row there, once it is drawn.
  const FROM_PARENT = ['sees', 'whose'];

  async function mayOpen({ name, id }, i) {
    if (!Object.hasOwn(views, name) || (!i && FROM_PARENT.includes(name))) return false;
    try {
      return !Object.hasOwn(CHECKS, name) || (await CHECKS[name](id));
    } catch (failure) {
      // Not known, as with no connection: the page opens, and says so itself.
      return !['not-found', 'out-of-reach', 'forbidden', 'bad-request'].includes(failure.code);
    }
  }

  function openFrom(p, { name, id }) {
    const press = () => {
      if (top() !== p || sheetUp()) return watch.disconnect();
      const row = $(`[data-go="${name}/${CSS.escape(id ?? '')}"]`, p.el);
      if (!row) return;
      watch.disconnect();
      row.click();
    };
    const watch = new MutationObserver(press);
    watch.observe(p.el, { childList: true, subtree: true });
    press();
  }

  // ---- the browser's history, kept in step

  let isOn = false;
  let at = 0; // the entry the browser is on: how many pages and sheets it stands for
  let aim = null; // the entry it has been sent to and has not reached yet
  let late;
  let isQueued = false;
  let visits = 0; // the latest wins, and anything opened or closed meanwhile ends it
  let held = null; // a visit that waits for the answer to a question, or for a save

  function write(how, n) {
    const path = pathOf(stack.slice(0, n));
    const state = { n, path };
    const address = addressOf(path);
    const isSame = JSON.stringify(history.state) === JSON.stringify(state);
    if (how === 'replaceState' && isSame && address === location.pathname + location.search + location.hash) return;
    history[how](state, '', address);
  }

  // from is the entry a Back was pressed on. Where the app stayed, the browser is sent there again: a browser may
  // pass over an entry that was added without a tap.
  function settle(from = at) {
    if (aim !== null) return;
    const to = depth();
    if (to < at || (to > at && from > at)) {
      aim = Math.min(to, Math.max(from, at));
      history.go(aim - at);
      late = setTimeout(() => {
        aim = null;
        at = history.state?.n ?? at;
        settle();
      }, 1000);
      return;
    }
    write('replaceState', at);
    while (at < to) write('pushState', ++at);
  }

  // Told of every page and sheet that opens or closes. Several at once make one change.
  function follow() {
    if (!isOn) return;
    visits++;
    if (isQueued) return;
    isQueued = true;
    queueMicrotask(() => {
      isQueued = false;
      settle();
      if (!held) return;
      held.asked ||= sheetUp();
      if (stack.length < held.over) visit(held.path);
      else if (held.asked && !sheetUp()) held = null;
    });
  }

  // The way out of a calendar or a receipt's picture, which lie over the pages without being one of them.
  const cover = () =>
    ($('[aria-haspopup=dialog][aria-expanded=true]', app) && $('.cal .cal-shut', app)) || $('.viewer .rx-close', sheet);

  // One step back, as the app itself takes it. at once is for a page the browser has already slid away, and whole
  // for a sheet that is to go whatever its steps lead back to.
  function back(atOnce, whole) {
    const over = cover();
    if (over) over.click();
    else if (sheetUp()) budget.shut({ atOnce, whole });
    else budget.leave(0, atOnce);
  }
  // Steps back to a depth; false where the app stays, having asked first or waiting for a save.
  function backTo(to, atOnce, whole) {
    while (depth() > to) {
      const before = depth();
      back(atOnce, whole);
      if (depth() >= before) return false;
    }
    return true;
  }

  // A visit that waited for a save goes with it when it fails; one that has asked waits for its answer.
  function saveFailed() {
    if (!held?.asked) held = null;
  }

  // For a page that stays once its save is through: a visit that waited for the save goes on.
  function saveDone() {
    if (held && !held.asked) visit(held.path);
  }

  // Goes to the pages of an address, keeping those that are open already. otherwise is where to go when one of
  // them is not there for this person; without it, nothing opens.
  async function visit(path, { atOnce = false, otherwise = [] } = {}) {
    const turn = ++visits;
    const may = await Promise.all(path.map(mayOpen));
    if (turn !== visits) return;
    held = null;
    if (!may.every(Boolean)) {
      if (!otherwise) return settle();
      path = otherwise;
    }
    const isOpen = (page, i) => stack[i]?.name === page.name && (stack[i].id ?? undefined) === page.id;
    const other = path.findIndex((page, i) => !isOpen(page, i));
    const kept = other < 0 ? path.length : other;
    // What lies over the pages is closed on the way to another, and is not a step back of its own.
    if (kept < path.length || kept < depth()) cover()?.click();
    if (!backTo(kept, true, true)) {
      held = { path, over: stack.length, asked: false };
      return settle();
    }
    for (let i = kept; i < path.length; i++) {
      if (FROM_PARENT.includes(path[i].name)) {
        openFrom(top(), path[i]);
        break;
      }
      budget.push(path[i].name, path[i].id, atOnce || i < path.length - 1);
    }
    settle();
  }

  // A finger from the edge that the browser took over: its own swipe, which has slid the page away by the end.
  let isAtEdge = false;
  let isSwiped = false;
  addEventListener(
    'pointerdown',
    (e) => {
      isSwiped = false;
      isAtEdge = e.pointerType === 'touch' && Math.min(e.clientX, innerWidth - e.clientX) < 34;
    },
    true,
  );
  addEventListener('pointercancel', () => (isSwiped = isAtEdge), true);

  addEventListener('popstate', (e) => {
    if (!isOn) return;
    const atOnce = e.hasUAVisualTransition || (e.hasUAVisualTransition === undefined && isSwiped);
    isSwiped = false;
    const from = at;
    const n = e.state?.n;
    const isOurs = aim !== null && n === aim;
    clearTimeout(late);
    aim = null;
    // An address typed over this one is an entry of its own.
    at = n ?? at + 1;
    if (n === undefined) visit(read(location.hash));
    else if (isOurs || n === depth()) settle();
    else if (n < depth()) {
      backTo(n, atOnce);
      settle(from);
    } else visit(e.state.path, { atOnce, otherwise: null });
  });

  // ---- arriving

  let wanted = null; // an address asked for before the page was ready
  // Opens the pages of the address the app was opened at, once it knows who is here.
  function arrive() {
    const path = wanted ?? read(location.hash);
    wanted = null;
    at = history.state?.n ?? 0;
    isOn = true;
    return visit(path, { atOnce: true });
  }
  // A tapped alert, while the app is open.
  navigator.serviceWorker?.addEventListener('message', (e) => {
    if (typeof e.data?.open !== 'string') return;
    const path = read(new URL(e.data.open, location.href).hash);
    if (isOn) visit(path);
    else wanted = path;
  });

  // ---- closing the app, or loading it again, over something not saved

  let typing = null; // a name or a note saves as it is left
  app.addEventListener('input', (e) => (typing = e.target.matches('.titleedit, .notefield') ? e.target : null));
  app.addEventListener('focusout', () => (typing = null));
  addEventListener('beforeunload', (e) => {
    if ($('form[data-changed]', app) || typing?.isConnected) e.preventDefault();
  });

  Object.assign(budget, { follow, arrive, saveDone, saveFailed });
}
