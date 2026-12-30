'use strict';
// The piggy away from the budget: it goes along from view to view, and each place has one thing of its own that it
// does there. It has no opinion of what it sees: it neither cheers a gain nor minds a loss or a debt.
(() => {
  // Where there is no piggy there is nothing to take along.
  if (!budget.piggy) return;
  const { $, calm, vars } = kit;
  const { app, deck } = budget;
  const { pet, hands, play, coins } = budget.piggy;
  const clamp = Piggy.clamp;

  // Seconds after which it lies down where the savings are, and how long until it puts in another coin.
  const NAP = 11;
  const COIN = 6 * 60_000;
  let nap = 0;
  let lastCoin = -COIN;

  // The pages it goes along to. Any other page leaves it as it is on the view underneath.
  const PAGES = ['account', 'asset', 'accounts'];
  const visiting = () => deck.away || budget.stack.some((p) => PAGES.includes(p.name));
  Object.defineProperty(budget.piggy, 'visiting', { get: visiting });

  // Away from the budget it has its ordinary size and nothing of the budget's about it, only the weather's: that is the
  // same everywhere. What the figures made of it is kept underneath, and is there again on the budget.
  const PLAIN = { build: 0, full: 0.6, flesh: 1, broke: false, heap: '', kissed: false, stand: null };
  for (const [name, plain] of Object.entries(PLAIN)) {
    let from = pet;
    while (from && !Object.hasOwn(from, name)) from = Object.getPrototypeOf(from);
    const own = from && Object.getOwnPropertyDescriptor(from, name);
    let kept = own?.value;
    const read = own?.get ? () => own.get.call(pet) : () => kept;
    Object.defineProperty(pet, name, {
      configurable: true,
      get: () => (visiting() ? plain : read()),
      set: own?.set ? (value) => own.set.call(pet, value) : (value) => (kept = value),
    });
  }

  // Pages and views come and go in many ways, so it is before a drawing that it is looked at whether it is still dressed
  // for where it is: bones drawn in the clothes of the other place would fail.
  let fitted = visiting();
  const { wear, paint } = pet;
  pet.wear = (name) => {
    wear.call(pet, name);
    fitted = visiting();
  };
  pet.paint = () => {
    if (fitted !== visiting()) {
      // The money may have come or gone meanwhile.
      pet.look_();
      hands.dress();
    }
    paint.call(pet);
  };

  // Leaving the budget, what it was in the middle of there ends.
  deck.onTurn = (id) => {
    if (id !== 'budget') {
      pet.now();
      pet.rest();
      pet.up = 0;
    }
  };

  // The wind of the swipe in its ears, and in what it wears.
  let was = 0;
  deck.onMove = (p) => {
    const by = clamp((p - was) * 260, -34, 34);
    was = p;
    if (!by || calm()) return;
    pet.EV.v -= by;
    pet.W.v -= by * 1.2;
  };
  deck.onStir = () => clearTimeout(nap);

  // A coin of its own, thrown up and into the bar, which gives a little.
  function pays() {
    const { bar, parts } = deck.whole();
    const outer = app.getBoundingClientRect();
    const box = bar.getBoundingClientRect();
    const side = pet.x > 90 ? -1 : 1;
    const x = box.left - outer.left + pet.x + side * 54;
    const into = parts.find((part) => part.row && part.el.getBoundingClientRect().right - outer.left > x)?.el;
    coins.toss('slot', [x, box.top - outer.top + 26], { up: 40, stare: true }).then(() => {
      into?.animate([{ scale: '1 1' }, { scale: '1 .9' }, { scale: '1 1.04' }, { scale: '1 1' }], { duration: 420, easing: 'ease-out' });
    });
  }

  const LIFE = {
    worth: () => [pet.wait(0.5, 'wow', [-3, 3]), pet.wait(0.5, 'wow', [3, 3]), pet.wait(0.1, null, [0, 0])],
    savings() {
      const acts = [];
      if (performance.now() - lastCoin > COIN) {
        lastCoin = performance.now();
        acts.push(pet.wait(0.25), ...pet.hiccup(), pet.do(pays), pet.wait(1.1), pet.wait(0.9, 'happy', [0, 0]), pet.wait(0.1, null));
      }
      return acts;
    },
    investments: () => [pet.wait(0.7, null, [-3.5, 3]), pet.wait(0.7, null, [3.5, 3]), pet.wait(0.1, null, [0, 0])],
  };

  let last = 'budget';
  deck.onRest = (id) => {
    clearTimeout(nap);
    const turned = id !== last;
    last = id;
    if (calm() || !turned || id === 'budget') return;
    // Arrived, it hops once onto its place, and then does what it does there.
    play(() => (deck.id === id ? [...pet.go(budget.piggy.x), ...pet.leap(0, 8), ...LIFE[id]()] : []));
    rests();
  };
  // ---- on the page of one account or holding

  // On a holding it stands on the line itself, at its end or where a finger reads it; on an account, on the bars of the
  // month on show; else on the edge of the paper.
  let seen = null; // the page it was last looked for on
  deck.pageSpot = (p) => {
    if (!['account', 'asset', 'accounts'].includes(p.name)) return undefined;
    const page = p.el;
    if (seen !== p) {
      seen = p;
      rests();
    }
    if (p.chart?.drawn) {
      const { plot, end, far, reading } = p.chart;
      if (!plot.clientWidth || !end) return undefined;
      listen(p);
      const x = clamp(reading ?? end, 20, end);
      return { name: 'line', host: plot, page, x, y: p.chart.lineAt(plot.contains($('.pet', plot)) ? clamp(pet.x, 2, far) : x) };
    }
    const bars = $('.am-bars', page);
    const month = bars && $('[aria-pressed=true]', bars);
    if (month?.offsetWidth) {
      const outer = bars.getBoundingClientRect();
      const [one, two] = month.querySelectorAll('i');
      const [a, b] = [one, two].map((el) => el.getBoundingClientRect());
      return { name: 'months', host: bars, page, x: (a.left + b.right) / 2 - outer.left, y: Math.min(a.top, b.top) - outer.top };
    }
    // Until the page has been read there is nothing to stand on.
    if ($('.bones', page)) return null;
    // On a computer the card's own lines are at its foot, and it stands on the rule over them.
    const lines = budget.wide() && $('.acc-all .deck-foot', page);
    if (lines) return { name: 'edge', host: lines, page, x: lines.clientWidth - 34, y: 0 };
    const body = budget.wide() ? $('.deck-card', page) : $('.deck-body', page);
    if (!body?.clientWidth) return undefined;
    return { name: 'edge', host: body, page, x: body.clientWidth - 56, y: budget.wide() ? body.clientHeight - 26 : 0 };
  };

  // It runs along the line after the finger, and hops where something was bought or sold.
  function listen(p) {
    if (p.chart.onread) return;
    let last = 0;
    p.chart.onread = (x, stop) => {
      if (calm() || budget.piggy.at !== 'line' || hands.free) return void budget.piggy.moved();
      const to = clamp(x ?? p.chart.end, 20, p.chart.end);
      const now = performance.now();
      if (Math.abs(to - pet.x) > 3 && (now - last > 140 || x === null)) {
        last = now;
        const far = Math.abs(to - pet.x);
        pet.now(...pet.go(to, x === null ? 0 : Math.max(120, far * 3.2)), ...(stop?.moves ? [...pet.leap(0, 7)] : []));
      }
      budget.piggy.moved();
    };
  }

  // ---- asleep, it breathes a while and then draws nothing at all

  const PLACES = ['line', 'months', 'edge'];
  function doze() {
    clearTimeout(nap);
    const { at } = budget.piggy;
    const here = (at === 'bar' && deck.id === 'savings') || PLACES.includes(at);
    if (!here || calm() || pet.mood !== 'fine') return;
    const rested = !pet.busy && !hands.free && !deck.moving && budget.sheet.hidden;
    if (!rested) return rests();
    pet.now(
      ...pet.yawn(),
      pet.do(() => {
        Object.assign(pet, { face: null, mood: 'sleep' });
        pet.wake();
      }),
    );
  }
  // It lies down after so long untouched; sooner where the savings are.
  function rests(seconds = budget.stack.length ? 26 : NAP) {
    clearTimeout(nap);
    if (budget.stack.length || deck.id === 'savings') nap = setTimeout(doze, seconds * 1000);
  }
  addEventListener('pointerdown', () => rests(), true);
  addEventListener('keydown', () => rests(), true);
})();
