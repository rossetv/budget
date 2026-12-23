// What becomes of a goal's save when its answers and its requests go astray: the page's own rules for it, walked through
// every order of what a person, the network and the server can do. Plain Node, no browser.
//
//   node test/goals-tries.mjs            the walk as the checks run it
//   node test/goals-tries.mjs 12         every walk that many steps deep, however long it takes
import { deepStrictEqual as deepEqual } from 'node:assert';
import { readFileSync } from 'node:fs';

const at = (path) => new URL(path, import.meta.url);
const budget = {};
new Function('budget', readFileSync(at('../internal/web/static/goals-tries.js'), 'utf8'))(budget);

// ---- the server's rules for tokens, over a world that says what it takes. The table in goal-tries.json holds this
// one and the real one to the same answers.

function serve(world) {
  const said = (row, more) => ({ state: row.stored ? 'held' : 'void', ...(row.stored && { stored: row.stored }), ...more });
  return {
    save(tokens, token, ask) {
      const asked = JSON.stringify(ask);
      const row = tokens[token];
      if (row?.stored) return row.asked === asked ? said(row, { status: 200, replay: true }) : said(row, { status: 409, code: 'used' });
      if (row) return said(row, { status: 409, code: 'void' });
      const { stored, status, code } = world(ask);
      tokens[token] = stored ? { asked, stored } : {};
      return stored ? said(tokens[token], { status: 200, replay: false }) : said(tokens[token], { status, code });
    },
    settle(tokens, token) {
      tokens[token] ??= {};
      return said(tokens[token], { status: 200 });
    },
  };
}

// ---- one state of everything, and what can happen in it

// The sheets. One that keeps shows what was typed again until it is saved or started over; an amount is shown again only
// while its try is open, and the page cuts it to what there is. The last two say what they were made from: a change of
// the saving, 0 pausing it, whose sheet stays open, and the question before a removal, which closing answers with Keep.
// The buttons of one goal are a sheet too, its amounts standing for them: two owners and Pause, none of which takes the
// place of another.
const SHEETS = {
  goal: { amounts: [10, 30], keeps: true },
  amount: { amounts: [10, 30], cut: true },
  change: { amounts: [0, 30], guarded: true, stays: true },
  removal: { amounts: [0], guarded: true, question: true },
  buttons: { amounts: [1, 2, 4], guarded: true, stays: true, parts: { 1: ['owner', 'one'], 2: ['owner', 'two'], 4: ['pause', ''] } },
};
const partOf = (sheet, amount) => SHEETS[sheet].parts?.[amount] || [sheet, ''];
// Whether the one pressed later stands for the other too.
const replaces = (later, one) => later.key === one.key && later.kind === one.kind && later.what === one.what;
const LOW = 15; // what Extra holds once it went elsewhere
const newTab = () => ({ page: { open: null, next: null, said: [], gone: false }, up: null, drafts: {} });
const start = (tabs) => ({
  tabs: Array.from({ length: tabs }, newTab),
  forms: {}, // every form drawn and still able to be told something
  kept: [],
  tokens: {},
  old: {}, // the tokens whose requests have had their time
  press: {}, // by id: what was asked, how often it is stored, what the person was told of it last
  of: {}, // the press each token is of
  bag: [], // requests on their way
  back: [], // answers on their way
  low: false,
  put: 0,
  saving: 10,
  owners: 0,
  paused: false,
  gone: false,
  ids: 0,
});

class Broken extends Error {}
const must = (is, what) => {
  if (!is) throw new Broken(what);
};
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const FINAL = ['saved', 'not saved', 'replaced', 'same', 'kept'];
const named = ({ kind, what, amount }) =>
  `a press of ${{ removal: 'Remove', change: `a change to ${amount}`, owner: `owner ${what}`, pause: 'Pause' }[kind] || amount}`;

const cap = (w) => Math.max(0, (w.low ? LOW : 40) - w.put);
const world = (w) => (ask) => {
  const { kind, amount, was } = ask;
  const no = (code) => ({ status: code === 'not-found' ? 404 : 409, code });
  if (kind === 'goal') return w.low && amount > LOW ? no('conflict') : { stored: { kind, amount } };
  if (w.gone) return no('not-found');
  if (kind === 'amount') {
    if (amount > cap(w)) return no('conflict');
    w.put += amount;
  } else if (kind === 'change') {
    if (w.saving !== was && w.saving !== amount) return no('changed');
    w.saving = amount;
  } else if (kind === 'owner') {
    if (![was, was | amount].includes(w.owners)) return no('changed');
    w.owners = was | amount;
  } else if (kind === 'pause') w.paused = true;
  else {
    if (w.put !== was) return no('changed');
    w.gone = true;
  }
  return { stored: { kind, amount } };
};
const figure = (w, kind) => ({ change: w.saving, removal: w.put, buttons: w.owners })[kind] ?? null;

function drive(rules) {
  // The presses a page still holds.
  const held = (w, { page: { open, next } }) => [open, open?.passed, next].filter(Boolean).map(({ token, press }) => press || w.of[token]);

  // Does work with a tab's page, and finds what became of the presses it let go of without a word.
  function at(w, t, work) {
    const tab = w.tabs[t];
    const before = held(w, tab);
    let stored = null; // what was asked by one now said to be held
    const page = rules.page(
      {
        newToken() {
          const token = `t${++w.ids}`;
          w.of[token] = tab.pressing;
          return token;
        },
        pressing: () => tab.pressing,
        kept: {
          read: () => w.kept,
          add: (slot) => w.kept.some(({ token }) => token === slot.token) || w.kept.push(slot),
          drop: (token) => (w.kept = w.kept.filter((one) => one.token !== token)),
          back: (all) => (w.kept = [...all, ...w.kept]),
        },
        young: (token) => !w.old[token],
        wait() {},
        send(token, ask, press = w.of[token]) {
          const one = w.press[press];
          must(one.told !== 'kept', `${named(one)} went out though it was answered with Keep`);
          must(!w.kept.some((other) => other.token !== token && w.press[w.of[other.token]]?.sent), `${named(one)} went out beside another not known of yet`);
          one.sent = true;
          w.bag.push({ token, ask, press, t });
        },
        settle(token) {
          must(rules.open || w.old[token] || tab.page.open.known, 'a page has settled a try that may still be on its way');
          w.bag.push({ token, t });
        },
        tell(key, told) {
          // Nobody reads a page that is going.
          if (tab.going) return;
          if (told.state === 'held') stored = w.press[told.press || w.of[told.token]];
          if (!key) return know(w, told);
          const form = w.forms[key];
          const own = told.state === 'held' && (form.sheet.busy || form.asked === form.sent) && same(told.ask, form.sheet.last?.ask);
          const sheet = sheetOf(w, t, key, page);
          sheet.tell(told);
          const { busy, saved } = sheet.state;
          must(told.state !== 'held' || busy || saved || sheet.takes(true), 'Enter does nothing though nothing has failed');
          must(!own || !w.forms[key] || SHEETS[form.kind].stays, 'a sheet stays open though what it sent is stored');
        },
      },
      tab.page,
    );
    work(page, tab);
    const after = held(w, tab);
    for (const id of before) {
      const one = w.press[id];
      if (!one || after.includes(id) || FINAL.includes(one.told)) continue;
      // Pressed again otherwise since, it is that press the person is told of.
      if ([...before, ...after].some((other) => w.press[other] && replaces(w.press[other], one) && Number(other.slice(1)) > Number(id.slice(1)))) one.told = 'replaced';
      // The same pressed twice is one, told of with the one that stays.
      else if ([stored, ...after.map((other) => w.press[other])].some((other) => other?.key === one.key && same(other.ask, one.ask))) one.told = 'same';
    }
  }

  // What the person then knows of a press.
  function know(w, told, press = w.press[told.press || w.of[told.token]]) {
    if (told.state === 'held') {
      must(told.stored.amount === press.amount && press.stored === 1, `said to have stored ${told.stored.amount} for ${named(press)} stored ${press.stored} times`);
      press.told = 'saved';
    } else if (told.state !== 'unsure') press.told = 'not saved';
    else if (!FINAL.includes(press.told)) press.told = 'unsure';
  }

  function sheetOf(w, t, key, page) {
    const form = w.forms[key];
    const tab = w.tabs[t];
    const { cut, stays, guarded } = SHEETS[form.kind];
    return rules.sheet(
      {
        content: () => form.typed,
        typed: () => form.asked,
        press: (kind, ask) => page.press(key, kind, ask, { guarded: !!guarded, what: partOf(form.kind, ask.amount)[1] }),
        drop: () => page.drop(key),
        show(told) {
          const last = w.press[form.last];
          if (told.as === 'saved') {
            must(told.stored.amount === last.amount, `the sheet closed as saved for ${named(last)}, which was not`);
            know(w, told);
            if (stays) return Object.assign(form, { sheet: { last: null, busy: false, mark: '', saved: false }, was: figure(w, form.kind) });
            delete w.forms[key];
            if (tab.drafts[form.kind] === key) delete tab.drafts[form.kind];
            if (tab.up === key) tab.up = null;
            return;
          }
          know(w, told);
          // The mark on a sheet is of what was pressed in it last, which one of another kind says nothing of.
          const stands = told.state === 'unsure' || replaces(last, w.press[told.press || w.of[told.token]]);
          if (told.as === 'failed' && !FINAL.includes(last.told) && stands) know(w, told, last);
          if (!form.sheet.busy) form.was = figure(w, form.kind);
          if (cut) form.typed = Math.min(form.asked, cap(w));
        },
      },
      form.sheet,
    );
  }

  function draw(w, tab, kind) {
    const key = `f${++w.ids}`;
    const asked = Math.min(SHEETS[kind].amounts[0], kind === 'amount' ? cap(w) : 99);
    w.forms[key] = { kind, asked, typed: asked, was: figure(w, kind), sheet: { last: null, busy: false, mark: '', saved: false }, last: '' };
    tab.drafts[kind] = tab.up = key;
  }

  // The server takes a request, as often as it comes.
  function take(w, i, keep) {
    const { token, ask, press, t } = w.bag[i];
    if (!keep) w.bag.splice(i, 1);
    else w.bag[i] = { ...w.bag[i], twice: true };
    const fresh = !w.tokens[token]?.stored;
    const server = rules.server(world(w));
    const answer = ask ? server.save(w.tokens, token, ask) : server.settle(w.tokens, token);
    if (ask && fresh && w.tokens[token]?.stored) {
      const one = w.press[press];
      must(++one.stored === 1, `${named(one)} was stored twice`);
      must(one.told !== 'not saved', `${named(one)} landed after it was said not to be saved`);
      must(!['replaced', 'same'].includes(one.told), `${named(one)} landed after another took its place`);
    }
    if (t !== null) w.back.push({ t, answer: { token, ...answer } });
  }

  const actions = {
    type(w, t, amount) {
      const form = w.forms[w.tabs[t].up];
      form.asked = form.typed = amount;
    },
    press(w, t) {
      at(w, t, (page, tab) => {
        const key = tab.up;
        const form = w.forms[key];
        const { typed: amount, was } = form;
        const [kind, what] = partOf(form.kind, amount);
        const sheet = sheetOf(w, t, key, page);
        const ask = sheet.again() || { kind, amount, ...(SHEETS[form.kind].guarded && { was }) };
        const pressed = { key, kind, what, ask, amount: ask.amount, stored: 0, sent: false };
        // One the page has let go of, still in doubt, is replaced by this one.
        const last = w.press[form.last];
        if (last?.told === 'unsure' && !held(w, tab).includes(form.last) && replaces(pressed, last)) last.told = 'replaced';
        form.last = tab.pressing = `p${++w.ids}`;
        form.sent = form.asked;
        w.press[form.last] = pressed;
        sheet.press(kind, ask);
        delete tab.pressing;
      });
    },
    close(w, t) {
      at(w, t, (page, tab) => {
        const key = tab.up;
        tab.up = null;
        if (!SHEETS[w.forms[key].kind].question) return;
        const { open, next } = tab.page;
        for (const one of [next, open?.passed]) if (one?.key === key) w.press[w.of[one.token]].told = 'kept';
        sheetOf(w, t, key, page).leave();
      });
    },
    open(w, t, kind) {
      at(w, t, (page, tab) => {
        const key = tab.drafts[kind];
        const { open, next } = tab.page;
        if (w.forms[key] && (SHEETS[kind].keeps || (kind === 'amount' && [open?.key, next?.key].includes(key)))) tab.up = key;
        else draw(w, tab, kind);
        page.check();
      });
    },
    over: (w, t) => draw(w, w.tabs[t], w.forms[w.tabs[t].up].kind),
    read: (w, t) => at(w, t, (page) => page.check()),
    // The time given to an answer is up.
    late(w, t) {
      const { token } = w.tabs[t].page.open;
      w.old[token] = true;
      at(w, t, (page) => page.silent(token));
    },
    // The time has passed in which one of another page's can still be on its way.
    ages(w, t) {
      w.old[w.tabs[t].page.open.token] = true;
      at(w, t, (page) => page.check());
    },
    answer(w, i) {
      const [{ t, answer }] = w.back.splice(i, 1);
      at(w, t, (page) => page.answered(answer, answer.code));
    },
    take: (w, i) => take(w, i, false),
    twice: (w, i) => take(w, i, true),
    // The page draws an amount again by what there now is, though its save is out.
    elsewhere(w) {
      w.low = !w.low;
      for (const form of Object.values(w.forms)) if (SHEETS[form.kind].cut) form.typed = Math.min(form.asked, cap(w));
    },
    reload(w, t) {
      const tab = w.tabs[t];
      const asked = asks(tab) && tab.page.open.token;
      // What the last step told goes with the page, and what is still asked fails there.
      for (const { token } of tab.page.said || []) if (w.press[w.of[token]]) w.press[w.of[token]].told = '';
      tab.going = true;
      at(w, t, (page) => {
        page.leave?.();
        if (asked) page.silent(asked);
      });
      const gone = Object.keys(w.forms).filter((key) => Object.values(tab.drafts).includes(key) || [tab.up, tab.page.open?.key, tab.page.next?.key].includes(key));
      // The same pressed again while in doubt is one with the open try, which is kept, or was told of by another page.
      const { open } = tab.page;
      const first = open && w.press[w.of[open.token]];
      const known = first && (w.kept.some(({ token }) => token === open.token) || FINAL.includes(first.told));
      for (const id of held(w, tab)) {
        const one = w.press[id];
        if (one !== first && !w.kept.some(({ token }) => w.of[token] === id) && !FINAL.includes(one.told) && known && first.key === one.key && same(first.ask, one.ask)) one.told = 'same';
      }
      for (const key of gone) delete w.forms[key];
      w.back = w.back.filter((one) => one.t !== t);
      w.bag = w.bag.map((one) => (one.t === t ? { ...one, t: null } : one));
      w.tabs[t] = newTab();
      at(w, t, (page) => page.check());
    },
  };

  const phase = (tab) => tab.page.open?.phase;
  const asks = (tab) => ['out', 'settling'].includes(phase(tab));
  const waits = (tab) => asks(tab) || phase(tab) === 'theirs';

  function possible(w) {
    const list = [];
    w.tabs.forEach((tab, t) => {
      const form = w.forms[tab.up];
      if (form) {
        const { amounts, cut, keeps } = SHEETS[form.kind];
        if (!form.sheet.busy) {
          for (const amount of new Set(amounts.map((one) => (cut ? Math.min(one, cap(w)) : one)))) if (amount !== form.typed) list.push(['type', t, amount]);
          if (form.typed > 0 || SHEETS[form.kind].guarded) list.push(['press', t]);
          if (form.sheet.mark && keeps) list.push(['over', t]);
        }
        list.push(['close', t]);
      } else {
        for (const kind of rules.sheets) if (kind === 'goal' || (!w.gone && (kind !== 'amount' || cap(w)))) list.push(['open', t, kind]);
      }
      if (['unsure', 'theirs'].includes(phase(tab))) list.push(['read', t]);
      if (phase(tab) === 'theirs' && !w.old[tab.page.open.token]) list.push(['ages', t]);
      if (asks(tab)) list.push(['late', t]);
      if (tab.page.open || w.kept.length) list.push(['reload', t]);
    });
    w.back.forEach((_, i) => list.push(['answer', i]));
    w.bag.forEach((one, i) => {
      list.push(['take', i]);
      if (one.ask && !one.twice && !rules.once) list.push(['twice', i]);
    });
    list.push(['elsewhere']);
    return list;
  }

  function step(w, [name, ...of]) {
    const next = structuredClone(w);
    if (name !== 'reload') for (const { page } of next.tabs) page.said = [];
    actions[name](next, ...of);
    // A form that waits is waiting for something that ends.
    for (const form of Object.values(next.forms)) must(!form.sheet.busy || next.tabs.some(waits), 'a sheet waits for nothing');
    const behind = ({ page: { open, next } }) => open?.phase === 'theirs' && next && next.token !== open.token && [open.token, next.token];
    const [one, two] = next.tabs.map(behind);
    must(!one || !two || one[0] !== two[1] || two[0] !== one[1], 'two pages wait for each other');
    return next;
  }

  // Everything still under way ends: what is on its way arrives, or none of it does, and then the server can be
  // asked again. Whatever was pressed is then in once and said to be, or is not and said not to be.
  function ended(w, arrives) {
    w = structuredClone(w);
    if (!arrives) Object.assign(w, { bag: [], back: [] });
    for (let i = 0; i < 60; i++) {
      if (w.bag.length) take(w, 0, false);
      else if (w.back.length) actions.answer(w, 0);
      else {
        const t = w.tabs.findIndex((tab) => tab.page.open);
        if (t >= 0) actions[asks(w.tabs[t]) ? 'late' : phase(w.tabs[t]) === 'theirs' ? 'ages' : 'read'](w, t);
        else if (w.kept.length) actions.read(w, 0);
        else break;
      }
    }
    must(!w.tabs.some((tab) => tab.page.open || tab.page.next) && !w.kept.length, 'a try is never settled');
    for (const form of Object.values(w.forms)) must(!form.sheet.busy, 'a sheet is left waiting');
    for (const one of Object.values(w.press)) {
      must(FINAL.includes(one.told) && (one.told === 'saved') === (one.stored === 1), `${named(one)} stored ${one.stored} times ended as ${one.told || 'nothing said'}`);
    }
  }
  return { step, possible, ended };
}

// ---- the walk

// Two states that differ only in names, or in what nothing can bring up again, are one.
function nameOf(w) {
  const names = new Map();
  const short = (id) => (id ? names.get(id) || (names.set(id, names.size + 1), names.size) : 0);
  const press = (id) => {
    const p = w.press[id];
    return p ? [short(id), short(p.key), p.ask, p.stored, p.told, p.sent] : 0;
  };
  const form = (key) => {
    const f = w.forms[key];
    return f ? [short(key), f.kind, f.asked, f.sent, f.typed, f.was, f.sheet, press(f.last)] : short(key);
  };
  const token = (id) => (id ? [short(id), w.tokens[id] && (w.tokens[id].stored?.amount ?? -1), w.old[id], press(w.of[id])] : 0);
  const waiting = (one) => one && [token(one.token), form(one.key)];
  const parts = [w.low, w.put, w.saving, w.owners, w.paused, w.gone, w.kept.map((one) => [token(one.token), one.known])];
  for (const { page, up, drafts } of w.tabs) {
    const { open, next } = page;
    parts.push(form(up), Object.keys(drafts).sort().map((kind) => form(drafts[kind])), open && [waiting(open), open.phase, open.known, open.told, waiting(open.passed)], waiting(next), page.more, page.said?.map((one) => token(one.token)));
  }
  // The order of what is under way tells nothing.
  const loose = (list, say) => list.map((one) => [say(one), one]).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  const blank = (id) => names.get(id) || `?${w.tokens[id]?.stored?.amount ?? (w.tokens[id] ? -1 : '')}`;
  for (const [say, one] of loose(w.bag, (b) => `${b.t}${blank(b.token)}${b.ask?.kind}${b.ask?.amount}${b.twice}`)) parts.push(say, token(one.token));
  for (const [say, one] of loose(w.back, (b) => `${b.t}${blank(b.answer.token)}${b.answer.state}${b.answer.status}`)) parts.push(say, token(one.answer.token));
  // One that everything has let go of with nothing said is what the walk is after.
  parts.push(Object.entries(w.press).filter(([id, one]) => !names.has(id) && !FINAL.includes(one.told)).map(([, one]) => JSON.stringify([one.ask, one.stored, one.told])).sort());
  return JSON.stringify(parts);
}

// Presses and tokens that nothing can bring up again are left out, once what became of them is known to be right.
function forget(w) {
  const pages = w.tabs.map((tab) => tab.page);
  const tries = pages.flatMap(({ open, next }) => [open, open?.passed, next]).filter(Boolean);
  const tokens = new Set([...w.kept, ...tries, ...pages.flatMap(({ said }) => said || []), ...w.bag, ...w.back.map((one) => one.answer)].map((one) => one.token));
  for (const { more = [] } of pages) for (const [, , token] of more) tokens.add(token);
  for (const all of [w.tokens, w.of, w.old]) for (const id of Object.keys(all)) if (!tokens.has(id)) delete all[id];
  const forms = new Set([...w.tabs.flatMap((tab) => [...Object.values(tab.drafts), tab.up]), ...tries.map((one) => one.key)]);
  for (const key of Object.keys(w.forms)) if (!forms.has(key)) delete w.forms[key];
  const live = new Set([...Object.values(w.of), ...tries.map((one) => one.press), ...w.bag.map((one) => one.press), ...Object.values(w.forms).map((form) => form.last)]);
  for (const [id, one] of Object.entries(w.press)) if (!live.has(id) && FINAL.includes(one.told)) delete w.press[id];
  return w;
}

// Every order of the actions, by the number of them, each state once. until says when what was found is enough.
function walk(rules, { depth, tabs = 1, until = (found) => found.length }) {
  const { step, possible, ended } = drive(rules);
  const began = performance.now();
  const seen = new Set();
  const found = [];
  let level = [{ w: start(tabs), way: null }];
  let steps = 0;
  let deep = 0;
  const wayTo = (way) => (way ? [...wayTo(way.before), way.action.join(' ')] : []);
  for (; deep < depth && level.length && !until(found); deep++) {
    const next = [];
    for (const { w, way } of level) {
      for (const action of possible(w)) {
        steps++;
        try {
          const to = forget(step(w, action));
          const name = nameOf(to);
          if (seen.has(name)) continue;
          seen.add(name);
          // A page that never settles a try leaves the person in doubt, which is not what it is walked for.
          if (!rules.open) for (const arrives of [true, false]) ended(to, arrives);
          next.push({ w: to, way: { before: way, action } });
        } catch (failure) {
          if (!(failure instanceof Broken)) throw failure;
          found.push({ what: failure.message, way: wayTo({ before: way, action }) });
        }
      }
      if (until(found)) break;
    }
    level = next;
  }
  return { found, states: seen.size, steps, depth: deep, whole: !level.length, seconds: (performance.now() - began) / 1000 };
}

// ---- what the walk is run on

const RIGHT = { page: budget.goalTries, sheet: budget.goalSheet, server: serve, sheets: ['goal'] };

// Pages and servers with one rule wrong, each of which loses, doubles or misnames a save. A walk that finds nothing in
// one of them would prove nothing of the page.
// This page sends again by itself once and keeps its token: one for each amount typed, or one for the sheet until its
// save holds. A refusal ends the doubt about earlier copies.
const keepsTokens = ({ each }) => ({ send, newToken, pressing, tell }, state) => {
  state.more ||= [];
  const press = (key, kind, ask) => {
    const id = `${key} ${each ? ask.amount : ''}`;
    if (!state.more.some(([one]) => one === id)) state.more.push([id, 0, newToken()]);
    const [, , token] = state.more.find(([one]) => one === id);
    state.open = { token, press: pressing(), kind, key, ask, id, phase: 'out', tries: 1 };
    send(token, ask, state.open.press);
  };
  const answered = (answer, why) => {
    const was = state.open;
    if (answer.token !== was?.token) return;
    state.open = null;
    if (answer.state === 'held') state.more = state.more.filter(([one]) => one !== was.id);
    tell(was.key, { state: answer.state, press: was.press, ask: was.ask, stored: answer.stored, why });
  };
  const silent = () => {
    const was = state.open;
    if (was.tries++ === 1) return send(was.token, was.ask, was.press);
    state.open = null;
    tell(was.key, { state: 'unsure', press: was.press });
  };
  return { press, answered, silent, check: () => false, drop() {}, state };
};
const goes = (otherwise) => (...of) => otherwise(budget.goalTries(...of));
const lenient = (world) => ({
  save(tokens, token, ask) {
    const stored = tokens[token]?.stored || world(ask).stored;
    if (!stored) return { status: 409, code: 'conflict', state: 'void' };
    tokens[token] = { stored };
    return { status: 200, state: 'held', stored };
  },
});
const WRONG = [
  {
    name: 'a token for each amount typed',
    rules: { ...RIGHT, page: keepsTokens({ each: true }), server: lenient, open: true },
    finds: /landed after another/,
  },
  {
    name: 'one token for a sheet until it is saved: the next save, meant, is taken for the one whose answer was lost',
    rules: { ...RIGHT, page: keepsTokens({ each: false }), server: lenient, open: true },
    finds: /closed as saved for a press of/,
  },
  {
    name: 'a refusal taken as proof that no earlier copy can land',
    rules: { ...RIGHT, page: keepsTokens({ each: false }), server: lenient, open: true, once: true },
    finds: /landed after it was said not to be saved/,
  },
  {
    name: 'a server that marks nothing when it refuses',
    rules: {
      ...RIGHT,
      server: (world) => {
        const real = serve(world);
        const save = (tokens, token, ask) => {
          const known = !!tokens[token];
          const answer = real.save(tokens, token, ask);
          if (!known && answer.state === 'void') delete tokens[token];
          return answer;
        };
        return { ...real, save };
      },
    },
    finds: /landed after/,
  },
  {
    name: 'a server that only looks when it settles',
    rules: { ...RIGHT, server: (world) => ({ ...serve(world), settle: (tokens, token) => ({ status: 200, state: 'void', ...(tokens[token]?.stored && { state: 'held', stored: tokens[token].stored }) }) }) },
    finds: /landed after/,
  },
  {
    name: 'a page that drops what waits as its request fails because it goes',
    rules: { ...RIGHT, page: goes((page) => ({ ...page, leave() {} })) },
    finds: /ended as nothing said/,
  },
  {
    name: 'a page that takes what it says as it goes for read',
    rules: { ...RIGHT, page: goes((page) => ({ ...page, leave: () => (page.state.said.splice(0), page.leave()) })) },
    finds: /ended as nothing said/,
  },
  {
    name: 'a page that says nothing of a press that one of another kind takes the place of',
    rules: { ...RIGHT, sheets: ['buttons'], page: (ports, state) => budget.goalTries({ ...ports, tell: (key, told) => (key || told.state !== 'unsent') && ports.tell(key, told) }, state) },
    finds: /ended as/,
  },
];

// The world of the table: one Extra, and goals that take no more than they need.
function told({ stories }) {
  for (const { name, steps, holds, saves } of stories) {
    let extra = 8500;
    const goals = {};
    const no = (status, code) => ({ status, code });
    const server = serve(({ do: kind, goal, amount = 0, name, price, first = 0, saving = 0, was }) => {
      if (kind === 'add') {
        if (!(price > 0)) return no(400, 'bad-request');
        if (first > Math.min(extra, price)) return no(409, 'conflict');
        goals[name] = { price, saved: first, saving, resume: 0 };
        extra -= first;
        return { stored: { kind, name, amount: first, saving } };
      }
      if (amount < 0) return no(400, 'bad-request');
      const of = goals[goal];
      if (!of) return no(404, 'not-found');
      if (was && Object.entries(was).some(([key, value]) => of[key] !== value)) return no(409, 'changed');
      let moved = 0;
      if (kind === 'remove') {
        moved = -of.saved;
        delete goals[goal];
      } else if (kind === 'pause') Object.assign(of, { saving: 0, resume: of.saving });
      else if (kind === 'resume') Object.assign(of, { saving: of.resume, resume: 0 });
      else if (kind === 'saving') Object.assign(of, { saving: amount, resume: 0 });
      else {
        if (amount > (kind === 'put-in' ? Math.min(extra, of.price - of.saved) : of.saved)) return no(409, 'conflict');
        moved = kind === 'put-in' ? amount : -amount;
      }
      of.saved += moved;
      extra -= moved;
      return { stored: { kind, name: goal, amount: Math.abs(moved), saving: ['resume', 'saving'].includes(kind) ? of.saving : 0 } };
    });
    const tokens = {};
    steps.forEach(({ do: kind, by = 'sam', goal, token, ask, says }, i) => {
      const id = `${by} ${token}`;
      const answer = kind === 'settle' ? server.settle(tokens, id) : server.save(tokens, id, { do: kind, goal, ...ask });
      deepEqual(answer, says, `${name}: step ${i + 1}`);
    });
    const each = (key) => Object.fromEntries(Object.entries(goals).map(([name, of]) => [name, of[key]]));
    deepEqual(each('saved'), holds, name);
    if (saves) deepEqual(each('saving'), saves, name);
  }
}

const count = (n) => n.toLocaleString('en');
let failed = false;
function report(name, { found, states, steps, depth, whole, seconds }, right) {
  failed ||= !right;
  console.log(`${right ? 'ok  ' : 'FAIL'} ${name}: ${count(states)} states, ${count(steps)} steps, ${whole ? 'all there are, ' : ''}${depth} deep, ${seconds.toFixed(1)} s`);
  for (const { what, way } of found.slice(-1)) console.log(`     ${what}: ${way.join(', ')}`);
}

told(JSON.parse(readFileSync(at('../internal/web/testdata/goal-tries.json'))));
console.log('ok   the server walked against answers as the table says');
for (const { name, rules, finds } of WRONG) {
  const got = walk(rules, { depth: 14, until: (found) => found.some(({ what }) => finds.test(what)) });
  report(`finds ${name}`, got, got.found.some(({ what }) => finds.test(what)));
}
const deep = Number(process.argv[2]) || 0;
for (const [name, sheets, tabs, depth] of [
  ['one sheet', ['goal'], 1, 12],
  ['a new goal and an amount', ['goal', 'amount'], 1, 10],
  ['an amount and a change', ['amount', 'change'], 1, 10],
  ['an amount and a removal', ['amount', 'removal'], 1, 10],
  ['the buttons of a goal', ['buttons'], 1, 10],
  ['the buttons of a goal and a new one', ['buttons', 'goal'], 1, 9],
  ['two tabs', ['goal'], 2, 9],
]) {
  const got = walk({ ...RIGHT, sheets }, { depth: deep || depth, tabs });
  report(name, got, !got.found.length);
}
process.exitCode = failed ? 1 : 0;
