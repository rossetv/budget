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

// A sheet is one drawn form: key is that form, last its last press. The first kind keeps what was typed until it is
// saved or started over, as a new goal does; the second is shown again only while its try is open, as an amount is.
const KEEPS = [true, false];
const AMOUNTS = [10, 30];
const LOW = 15; // what Extra holds once it went elsewhere
const newTab = () => ({ page: { open: null, next: null }, up: null, drafts: [null, null] });
const start = (tabs) => ({
  tabs: Array.from({ length: tabs }, newTab),
  forms: {}, // every form drawn and still able to be told something
  kept: null,
  tokens: {},
  press: {}, // by id: amount, how often stored, what the person was told of it last
  of: {}, // the press each token was sent for
  bag: [], // requests on their way
  back: [], // answers on their way
  low: false,
  ids: 0,
});

class Broken extends Error {}
const must = (is, what) => {
  if (!is) throw new Broken(what);
};

const world = (w) => (ask) => (w.low && ask.amount > LOW ? { status: 409, code: 'conflict' } : { stored: { amount: ask.amount } });

function drive(rules) {
  const pageOf = (w, t) => {
    const tab = w.tabs[t];
    let now; // the token an answer is about
    const page = rules.page(
      {
        newToken: () => `t${++w.ids}`,
        kept: { read: () => w.kept, write: (slot) => (w.kept = slot), clear: (token) => w.kept?.token === token && (w.kept = null) },
        send(token, ask) {
          w.of[token] ??= tab.waits;
          w.press[tab.waits].by = token;
          w.bag.push({ token, ask, press: tab.waits, t });
        },
        settle: (token) => w.bag.push({ token, t }),
        tell: (key, told) => tell(w, tab, key, told, now),
      },
      tab.page,
    );
    const answered = (a, why) => {
      now = a.token;
      const { open, next } = tab.page;
      // Its own sheet has asked for something else since, which the person is told of instead.
      if (a.state === 'void' && a.token === open?.token && next && next.key === open.key && tab.waits !== w.of[a.token]) w.press[w.of[a.token]].told = 'replaced';
      page.answered(a, why);
    };
    return { ...page, answered, silent: (token) => ((now = token), page.silent(token)) };
  };

  // What a form does with what it is told, and what the person then knows.
  function tell(w, tab, key, told, token) {
    const form = w.forms[key];
    if (told.state === 'unsent') {
      const press = w.press[form.last];
      Object.assign(press, { told: 'not saved' });
      Object.assign(form, { busy: false, mark: 'unsent' });
      return;
    }
    const id = w.of[token];
    const press = w.press[id];
    if (told.state === 'held') {
      if (told.stored) must(told.stored.amount === press.amount && press.stored === 1, `said to have put in ${told.stored.amount} for a press of ${press.amount} stored ${press.stored} times`);
      press.told = 'saved';
      if (!form) return;
      const mine = form.sent === (told.ask?.amount ?? form.sent) && !(form.edited && form.typed !== form.sent);
      form.busy = false;
      form.mark = '';
      if (!mine) return;
      must(form.last === id, `the sheet closed as saved for a press of ${w.press[form.last].amount}, which was not`);
      done(w, tab, key);
      return;
    }
    const all = [press, form && w.press[form.last]].filter(Boolean);
    for (const one of all) {
      // Of an older try than its last, it says nothing new.
      if (one === press && one.by !== token) continue;
      // Pressed again in another tab, it is that try's to tell; should that tab only be in doubt, this has been said.
      if (told.state === 'void' && w.tabs.some((other) => other.page.next && w.press[other.waits] === one)) one.heard = true;
      else if (told.state === 'void' || one.heard) one.told = 'not saved';
      else one.told ||= 'unsure';
    }
    if (form && !(told.again && !form.busy)) Object.assign(form, { busy: false, mark: told.state });
  }
  function done(w, tab, key) {
    delete w.forms[key];
    tab.drafts = tab.drafts.map((one) => (one === key ? null : one));
    if (tab.up === key) tab.up = null;
  }

  function draw(w, tab, kind) {
    const key = `f${++w.ids}`;
    w.forms[key] = { kind, typed: AMOUNTS[0], sent: 0, edited: false, busy: false, mark: '', last: '' };
    tab.drafts[kind] = tab.up = key;
  }

  // The server takes a request, as often as it comes.
  function take(w, i, keep) {
    const { token, ask, press, t } = w.bag[i];
    if (!keep) w.bag.splice(i, 1);
    else w.bag[i] = { ...w.bag[i], twice: true };
    const fresh = !w.tokens[token]?.stored;
    const answer = ask ? rules.server(world(w)).save(w.tokens, token, ask) : rules.server(world(w)).settle(w.tokens, token);
    if (ask && fresh && w.tokens[token]?.stored) {
      const one = w.press[press];
      must(++one.stored === 1, `a press of ${one.amount} was stored twice`);
      must(one.told !== 'not saved', `a press of ${one.amount} landed after it was said not to be saved`);
      must(one.told !== 'replaced', `a press of ${one.amount} landed after another took its place`);
    }
    if (t !== null) w.back.push({ t, answer: { token, ...answer } });
  }

  const actions = {
    type(w, t, amount) {
      const form = w.forms[w.tabs[t].up];
      Object.assign(form, { typed: amount, edited: !!form.sent });
    },
    press(w, t) {
      const tab = w.tabs[t];
      const form = w.forms[tab.up];
      // Pressed again as it was, it is the same wish; anything else is another.
      const { open } = tab.page;
      const doubted = open?.key === tab.up && open.ask.amount === form.typed;
      const again = form.mark && form.typed === form.sent;
      if (doubted || !again) {
        // One before it that was never sent goes with it.
        if (w.press[form.last]?.told === 'unsure' && w.of[open?.token] !== form.last) w.press[form.last].told = 'replaced';
        form.last = doubted ? w.of[open.token] : `p${++w.ids}`;
        w.press[form.last] ||= { amount: form.typed, stored: 0 };
      }
      // Said to be saved in another tab already, it stays so.
      const press = w.press[form.last];
      press.heard = doubted && press.told === 'not saved';
      if (press.told !== 'saved') delete press.told;
      Object.assign(form, { sent: form.typed, edited: false, busy: true, mark: '' });
      const page = pageOf(w, t);
      if (!tab.page.next) tab.waits = form.last;
      page.press(tab.up, form.kind, { kind: form.kind, amount: form.typed });
    },
    close: (w, t) => (w.tabs[t].up = null),
    open(w, t, kind) {
      const tab = w.tabs[t];
      const key = tab.drafts[kind];
      const form = key && w.forms[key];
      if (form && (KEEPS[kind] || tab.page.open?.key === key || form.busy)) tab.up = key;
      else draw(w, tab, kind);
      pageOf(w, t).check();
    },
    over: (w, t) => draw(w, w.tabs[t], w.forms[w.tabs[t].up].kind),
    read: (w, t) => pageOf(w, t).check(),
    late: (w, t) => pageOf(w, t).silent(w.tabs[t].page.open.token),
    answer(w, i) {
      const [{ t, answer }] = w.back.splice(i, 1);
      pageOf(w, t).answered(answer, answer.code);
    },
    take: (w, i) => take(w, i, false),
    twice: (w, i) => take(w, i, true),
    elsewhere: (w) => (w.low = !w.low),
    reload(w, t) {
      const tab = w.tabs[t];
      // A press that was still waiting was never sent, and the page that knew of it is gone.
      // Unless another try of the same press is still open, or was found held in another tab.
      const { open, next } = tab.page;
      if (next && (tab.waits !== w.of[open.token] || (w.kept?.token !== open.token && !w.tokens[open.token]?.stored))) w.press[tab.waits].told = 'gone with the page';
      const passed = open?.passed && w.forms[open.key]?.last;
      if (passed && passed !== w.of[open.token]) w.press[passed].told = 'gone with the page';
      for (const key of Object.keys(w.forms)) if (tab.drafts.includes(key) || tab.page.open?.key === key) delete w.forms[key];
      w.back = w.back.filter((one) => one.t !== t);
      w.bag = w.bag.map((one) => (one.t === t ? { ...one, t: null } : one));
      w.tabs[t] = newTab();
      pageOf(w, t).check();
    },
  };

  const waits = (tab) => ['out', 'settling'].includes(tab.page.open?.phase);

  function possible(w) {
    const list = [];
    w.tabs.forEach((tab, t) => {
      const form = w.forms[tab.up];
      if (form) {
        if (!form.busy) {
          for (const amount of AMOUNTS) if (amount !== form.typed) list.push(['type', t, amount]);
          list.push(['press', t]);
          if (form.mark && KEEPS[form.kind]) list.push(['over', t]);
        }
        list.push(['close', t]);
      } else for (const kind of rules.sheets) list.push(['open', t, kind]);
      if (tab.page.open?.phase === 'unsure') list.push(['read', t]);
      if (waits(tab)) list.push(['late', t]);
      if (tab.page.open || w.kept) list.push(['reload', t]);
    });
    w.back.forEach((_, i) => list.push(['answer', i]));
    w.bag.forEach((one, i) => {
      list.push(['take', i]);
      if (one.ask && !one.twice && !rules.once) list.push(['twice', i]);
    });
    list.push(['elsewhere']);
    return list;
  }

  function settled(w) {
    // A form that waits is waiting for something that ends.
    for (const form of Object.values(w.forms)) must(!form.busy || w.tabs.some(waits), 'a sheet waits for nothing');
    return w;
  }
  function step(w, [name, ...of]) {
    const next = structuredClone(w);
    actions[name](next, ...of);
    return settled(next);
  }

  // Everything still under way ends: what is on its way arrives, or none of it does, and then the server can be
  // asked again. Whatever was pressed is then in once and said to be, or is not and said not to be.
  function ended(w, arrives) {
    w = structuredClone(w);
    if (!arrives) Object.assign(w, { bag: [], back: [] });
    for (let i = 0; i < 40; i++) {
      if (w.bag.length) take(w, 0, false);
      else if (w.back.length) actions.answer(w, 0);
      else {
        const t = w.tabs.findIndex((tab) => tab.page.open);
        if (t < 0) break;
        if (waits(w.tabs[t])) actions.late(w, t);
        else actions.read(w, t);
      }
    }
    must(!w.tabs.some((tab) => tab.page.open || tab.page.next) && !w.kept, 'a try is never settled');
    for (const form of Object.values(w.forms)) must(!form.busy, 'a sheet is left waiting');
    for (const one of Object.values(w.press)) {
      if (one.told === 'replaced' || one.told === 'gone with the page') must(!one.stored, `a press of ${one.amount} went in unsaid`);
      else must(one.told === (one.stored ? 'saved' : 'not saved'), `a press of ${one.amount} stored ${one.stored} times ended as ${one.told}`);
    }
  }
  return { step, possible, ended };
}

// ---- the walk

// Two states that differ only in names, or in what nothing can bring up again, are one.
function nameOf(w) {
  const names = new Map();
  const short = (id) => (id ? names.get(id) || (names.set(id, names.size + 1), names.size) : 0);
  const form = (key) => {
    const f = w.forms[key];
    return f ? [short(key), f.typed, f.sent, f.edited, f.busy, f.mark, f.last && press(f.last)] : short(key);
  };
  const press = (id) => {
    const p = w.press[id];
    return p ? [short(id), p.amount, p.stored, p.told, p.heard, short(p.by)] : 0;
  };
  const token = (id) => (id ? [short(id), w.tokens[id] && (w.tokens[id].stored?.amount ?? -1), press(w.of[id])] : 0);
  const waiting = (one) => one && [form(one.key), one.ask?.amount];
  const parts = [w.low, token(w.kept?.token)];
  for (const { page, up, drafts, waits } of w.tabs) {
    const { open, next } = page;
    parts.push(form(up), drafts.map(form), open && [token(open.token), form(open.key), open.ask?.amount, open.phase, open.told, waiting(open.passed)], waiting(next), next && press(waits), page.more);
  }
  // The order of what is under way tells nothing.
  const loose = (list, say) => list.map((one) => [say(one), one]).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
  const blank = (id) => names.get(id) || `?${w.tokens[id]?.stored?.amount ?? (w.tokens[id] ? -1 : '')}`;
  for (const [say, one] of loose(w.bag, (b) => `${b.t}${blank(b.token)}${b.ask?.amount}${b.twice}`)) parts.push(say, token(one.token));
  for (const [say, one] of loose(w.back, (b) => `${b.t}${blank(b.answer.token)}${b.answer.state}${b.answer.status}`)) parts.push(say, token(one.answer.token));
  return JSON.stringify(parts);
}

// Presses and tokens that nothing can bring up again are left out, once what became of them is known to be right.
function forget(w) {
  const tokens = new Set([w.kept?.token, ...w.tabs.map((tab) => tab.page.open?.token), ...w.tabs.flatMap((tab) => tab.page.more?.map(([, , token]) => token) || []), ...w.bag.map((one) => one.token), ...w.back.map((one) => one.answer.token)]);
  for (const all of [w.tokens, w.of]) for (const id of Object.keys(all)) if (!tokens.has(id)) delete all[id];
  const forms = new Set(w.tabs.flatMap((tab) => [...tab.drafts, tab.up, tab.page.open?.key, tab.page.next?.key]));
  for (const key of Object.keys(w.forms)) if (!forms.has(key)) delete w.forms[key];
  const live = new Set([...Object.values(w.of), ...Object.values(w.forms).map((form) => form.last), ...w.tabs.map((tab) => tab.page.next && tab.waits)]);
  for (const [id, one] of Object.entries(w.press)) {
    if (!live.has(id) && one.told !== undefined && one.told !== 'unsure') delete w.press[id];
  }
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

const RIGHT = { page: budget.goalTries, server: serve, sheets: [0] };

// Pages and servers with one rule wrong, each of which loses, doubles or misnames a save. A walk that finds nothing in
// one of them would prove nothing of the page.
// This page sends again by itself once and keeps its token: one for each amount typed, or one for the sheet until its
// save holds. A refusal ends the doubt about earlier copies.
const keepsTokens = ({ each }) => ({ send, newToken, tell }, state) => {
  state.more ||= [];
  const of = (key, ask) => `${key} ${each ? ask.amount : ''}`;
  const press = (key, kind, ask) => {
    const id = of(key, ask);
    if (!state.more.some(([one]) => one === id)) state.more.push([id, 0, newToken()]);
    const [, , token] = state.more.find(([one]) => one === id);
    state.open = { token, kind, key, ask, id, phase: 'out', tries: 1 };
    send(token, ask);
  };
  const answered = (answer, why) => {
    const was = state.open;
    if (answer.token !== was?.token) return;
    state.open = null;
    if (answer.state === 'held') state.more = state.more.filter(([one]) => one !== was.id);
    tell(was.key, { state: answer.state, ask: was.ask, stored: answer.stored, why });
  };
  const silent = () => {
    const was = state.open;
    if (was.tries++ === 1) return send(was.token, was.ask);
    state.open = null;
    tell(was.key, { state: 'unsure' });
  };
  return { press, answered, silent, check: () => false, state };
};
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
];

// The world of the table: one Extra, and goals that take no more than they need.
function told({ stories }) {
  for (const { name, steps, holds } of stories) {
    let extra = 8500;
    const goals = {};
    const conflict = { status: 409, code: 'conflict' };
    const server = serve(({ do: kind, goal, amount = 0, name, price, first = 0, saving = 0 }) => {
      if (kind === 'add') {
        if (!(price > 0)) return { status: 400, code: 'bad-request' };
        if (first > Math.min(extra, price)) return conflict;
        goals[name] = { price, saved: first };
        extra -= first;
        return { stored: { kind, name, amount: first, saving } };
      }
      const of = goals[goal];
      if (!of) return { status: 404, code: 'not-found' };
      if (amount > (kind === 'put-in' ? Math.min(extra, of.price - of.saved) : of.saved)) return conflict;
      const into = kind === 'put-in' ? amount : -amount;
      of.saved += into;
      extra -= into;
      return { stored: { kind, name: goal, amount, saving: 0 } };
    });
    const tokens = {};
    steps.forEach(({ do: kind, by = 'sam', goal, token, ask, says }, i) => {
      const id = `${by} ${token}`;
      const answer = kind === 'settle' ? server.settle(tokens, id) : server.save(tokens, id, { do: kind, goal, ...ask });
      deepEqual(answer, says, `${name}: step ${i + 1}`);
    });
    deepEqual(Object.fromEntries(Object.entries(goals).map(([name, { saved }]) => [name, saved])), holds, name);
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
  ['one sheet', [0], 1, 12],
  ['a new goal and an amount', [0, 1], 1, 11],
  ['two tabs', [0], 2, 9],
]) {
  const got = walk({ ...RIGHT, sheets }, { depth: deep || depth, tabs });
  report(name, got, !got.found.length);
}
process.exitCode = failed ? 1 : 0;
