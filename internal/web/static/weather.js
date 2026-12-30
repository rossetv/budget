'use strict';
// The weather on the coloured part of the home screen: its own piece of sky, with what lies on the bar, on the edge of
// the list, and on top of the figures and the picture, and what the piggy and a hand do to it. It plays at full for
// a few seconds, and then gently for as long as it is seen.
{
  const { $, calm, vars } = kit;
  const { home, app, cap, air, skyArt } = budget;
  const { pet, play, hands } = budget.piggy;
  const { layer, size, stamp, bit } = skyArt;
  const { leaves, mist, pigCloud } = skyArt.sprites;
  const { PLAYS } = air;
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const smooth = (u) => u * u * (3 - 2 * u);
  const rand = (a, b) => a + Math.random() * (b - a);
  // The same picture every time, for what stands still.
  const seeded = (seed) => () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;

  // Seconds that it plays at a touch.
  const AGAIN = 4.5;
  // How far the drawing on the bar goes up from the top of it: to under the words, and no further.
  const UP = 54;
  const DOWN = 7;
  const MARGIN = 24;

  const sky = budget.skyIn({ name: 'home', sort: 'home' });
  // The blue of the small header of a scrolled screen is a low sky of its own: the big one is not seen then.
  const low = budget.skyIn({ name: 'cap', sort: 'band' });
  for (const one of [sky, low]) one.scratch = one.masks[0].canvas;
  const [ground, edge, caps, pictured] = ['ground', 'edge', 'caps', 'caps'].map(layer);
  // What lies on the picture stands still with it, and what lies on a figure goes with the figure.
  pictured.classList.add('wx-face');
  const layers = [sky.still, sky.moving, ground, edge, caps, pictured, low.still, low.moving];
  let others = []; // what lies on the figure of each view but the budget's: { canvas, tops }
  const week = $('.week', home);
  const hero = $('.hero', home);
  const foot = $('.foot', home);
  const bar = $('.bar', foot);
  const paper = $('.paper', home);
  const capbg = $('.capbg', cap);
  const [G, E, C, F] = [ground, edge, caps, pictured].map((c) => c.getContext('2d'));

  let [W, H, barY, barW] = [0, 0, 0, 0];
  let lastLine = 0; // how far the last line of words above the bar goes
  const stats = { frames: 0, total: 0 };

  let pending = null; // there are no figures to cut it to yet: whether it is to play when there are
  let drawn = ''; // what it was cut to
  let bits = []; // whatever falls or flies here and nowhere else, by where it is in this sky
  let begins = false; // whether it stands as its scene begins, which is still to play
  let dirty = false; // what lies on the bar has changed

  let face = null; // the picture: { x, y, r }
  // Of the budget's view, as last seen at rest there: the words and the upper edges of the digits.
  let own = null;
  // What is cut out of each sky: the names of the views, which stay, and the words of each view, which go by.
  let cuts = null;
  let lowCuts = null;
  let at = 0; // where the views were, as last drawn

  // ---- its measure

  const WORDS = '.cap h1, .sync, .big, .say, .split';
  const SHEETS = '.sw-names, .sw-face, .sw-say';
  // Sizing a canvas empties it, which would be seen.
  const fit = (canvas, w, hh) => (canvas.style.width === `${w}px` && canvas.style.height === `${hh}px`) || size(canvas, w, hh);
  // From the corner of what a sky is in.
  const from = (outer, boxes) => boxes.map(({ left, right, top, width, height }) => ({ left: left - outer.left, right: right - outer.left, top: top - outer.top, width, height }));
  // Words by the height that the bar has on their view.
  const above = (stands, boxes) => boxes.map((box) => ({ ...box, stands }));
  const budgetWords = () => skyArt.words(week, WORDS);
  const names = () => skyArt.words(cap, '.sw-names');
  const sheetWords = ({ name, face: title, say }) => [
    // Its name is only said in the small header.
    ...(+getComputedStyle(name).opacity ? skyArt.words(name, '*') : []),
    ...skyArt.words(title, '.sw-age, .sw-sum'),
    ...skyArt.words(say, '*'),
  ];
  const digits = (sheet) => (sheet ? sheet.sum : $('.big', cap)).querySelectorAll('.num s');
  const figures = () => [...cap.querySelectorAll('.big .num s, .sw-sum .num s')].map((s) => s.style.getPropertyValue('--n') + (s.matches('.d') ? '' : s.textContent)).join();

  // The other views stand aside or are hidden: each is measured where it will stand.
  function standing(work) {
    const before = watch.takeRecords();
    const sheets = budget.deck?.sheets || [];
    const moved = sheets.flatMap(({ face: title, say }) => [title, say]);
    const was = moved.map((el) => [el.hidden, el.style.translate]);
    for (const el of moved) [el.hidden, el.style.translate] = [false, ''];
    const found = work(sheets);
    moved.forEach((el, i) => ([el.hidden, el.style.translate] = was[i]));
    // The measuring itself is no change to listen to.
    watch.takeRecords();
    if (before.length) heard(before);
    return found;
  }

  // A mask of those boxes, on a canvas of its own, which is the one it had before.
  function mask(one, boxes, canvas = document.createElement('canvas')) {
    one.cut(boxes);
    [canvas.width, canvas.height] = [one.scratch.width, one.scratch.height];
    canvas.getContext('2d').drawImage(one.scratch, 0, 0);
    return canvas;
  }
  // The words of the views go by as their figures do: the sky opens about them wherever they are.
  function place(one, { names: stays, views }) {
    const p = budget.deck?.where || 0;
    one.masks = [{ canvas: stays, x: 0 }, ...views.flatMap((canvas, n) => (Math.abs(n - p) < 1 ? [{ canvas, x: (n - p) * one.W }] : []))];
  }
  function cutSky(words) {
    const outer = hero.getBoundingClientRect();
    cuts = standing((sheets) => {
      const stays = from(outer, names());
      const views = [words, ...sheets.map((sheet) => above(barY + budget.deck.sinks, from(outer, sheetWords(sheet))))];
      // All that is written on any view and the picture, for what stands still and must keep clear of all of it.
      const me = $('.me', cap);
      sky.words = [...stays, ...views.flat(), ...(me ? from(outer, [me.getBoundingClientRect()]) : [])];
      return { names: mask(sky, stays, cuts?.names), views: views.map((boxes, i) => mask(sky, boxes, cuts?.views[i])) };
    });
    place(sky, cuts);
    at = budget.deck?.where || 0;
  }

  function measure() {
    const outer = hero.getBoundingClientRect();
    const b = bar.getBoundingClientRect();
    [W, H, barY, barW] = [outer.width, outer.height, b.top - outer.top, b.width];
    const to = { ...skyArt.at(hero), W, H, barY };
    if (to.W === sky.W && to.H === sky.H && to.barY === sky.barY) Object.assign(sky, to);
    else sky.size(to);
    fit(ground, W, UP + DOWN);
    fit(edge, W, 60);
    fit(caps, W, H);
    fit(pictured, W, H);
    ground.style.top = `${bar.offsetTop - UP}px`;
    // While another view is on, the budget's own things are pushed about.
    if (!own || own.W !== W || (!budget.deck?.away && !budget.deck?.moving)) own = { W, lines: above(barY, from(outer, budgetWords())), tops: skyArt.tops(digits(), outer) };
    const me = $('.me', cap)?.getBoundingClientRect();
    face = me && { x: me.left - outer.left + me.width / 2, y: me.top - outer.top + me.height / 2, r: me.width / 2 };
    lastLine = 0;
    for (const { top, right, stands } of own.lines) if (top < stands && top > stands - 90) lastLine = right;
    cutSky(own.lines);
    makeRoom();
    const tops = standing((sheets) => sheets.map((sheet) => skyArt.tops(digits(sheet), outer)));
    for (const { canvas } of others.splice(tops.length)) canvas.remove();
    tops.forEach((found, i) => {
      others[i] = { canvas: others[i]?.canvas || layer('caps'), tops: found };
      fit(others[i].canvas, W, H);
      if (!others[i].canvas.isConnected) cap.append(others[i].canvas);
    });
    layCaps();
    shown = figures();
    other = false;
    drawn = shape();
  }

  // What lies on the figures goes with them.
  function layCaps() {
    const p = budget.deck?.where || 0;
    const heads = [$('.big', cap), ...(budget.deck?.sheets || []).map((sheet) => sheet.face)];
    [caps, ...others.map((one) => one.canvas)].forEach((canvas, n) => {
      const by = (n - p) * W;
      canvas.style.translate = by ? `${by.toFixed(1)}px 0` : '';
      vars(canvas, { '--fade': heads[n]?.style.opacity || 1 });
      canvas.style.visibility = Math.abs(n - p) < 1 ? '' : 'hidden';
    });
  }

  // All that the drawings are cut to: the room, the words and the digits, and the colour of the page under them.
  function shape() {
    const outer = hero.getBoundingClientRect();
    const b = bar.getBoundingClientRect();
    const words = [...budgetWords(), ...standing((sheets) => sheets.flatMap(sheetWords))];
    return [
      outer.width, outer.height, Math.round(b.top - outer.top), b.width, getComputedStyle(paper).backgroundColor, week.dataset.tone,
      ...words.map((r) => [r.left - outer.left, r.top - outer.top, r.width, r.height].map(Math.round)),
      figures(),
    ].join();
  }

  // ---- the small header

  function fitLow() {
    if (!air.kind || pending !== null || !cap.classList.contains('tight')) return;
    const outer = capbg.getBoundingClientRect();
    const [wide, high] = [capbg.offsetWidth, capbg.offsetHeight];
    const at = skyArt.at(home);
    const to = { x: at.x + cap.offsetLeft, y: at.y, W: wide, H: high, barY: high };
    if (to.W === low.W && to.H === low.H) Object.assign(low, to);
    else low.size(to);
    lowCuts = standing((sheets) => {
      const views = [[$('h1', cap), $('.big', cap)], ...sheets.map(({ name, sum }) => [name, sum])].map((heads) => from(outer, heads.flatMap((el) => skyArt.words(el, '*'))));
      const me = $('.me', cap);
      low.words = [...views.flat(), ...(me ? from(outer, [me.getBoundingClientRect()]) : [])];
      return { names: mask(low, [], lowCuts?.names), views: views.map((boxes, i) => mask(low, boxes, lowCuts?.views[i])) };
    });
    place(low, lowCuts);
    if (low.still.parentNode !== capbg) capbg.append(low.still, low.moving);
    low.paint();
    drawLow();
  }
  const lowSeen = () => (air.kind && low.still.isConnected && cap.classList.contains('tight') && !budget.covered?.(home) ? [0, low.H] : null);
  function drawLow(part = lowSeen()) {
    if (part) low.draw(part);
  }

  // A view slides to another: the sky and the ground stand still, and what is cut out and what lies on figures go by.
  function slides() {
    const p = budget.deck?.where || 0;
    // Come to rest with the bar at another height, the hills go over to there.
    if (cuts && !budget.deck?.moving && Math.abs(bar.getBoundingClientRect().top - hero.getBoundingClientRect().top - barY) >= 0.5) {
      if (!calm()) fades(sky.still);
      refit();
    }
    if (p === at) return;
    at = p;
    if (!air.kind || pending !== null || !cuts) return;
    layCaps();
    mask(sky, from(hero.getBoundingClientRect(), names()), cuts.names);
    place(sky, cuts);
    sky.compose();
    dirty = true;
    draw();
    if (!lowSeen() || !lowCuts) return;
    place(low, lowCuts);
    low.compose();
    drawLow();
  }

  // ---- what lies on the bar

  const DEEPEST = 24;
  const HIGHEST = 31; // of any heap
  let space = HIGHEST; // from the bar up to the lowest words over it, on whichever view they are
  let under = 0; // how far along the bar they are too low for the ball to lie there
  const most = () => clamp(space, 1, HIGHEST);
  const depth = () => Math.min(air.level * DEEPEST, most());
  const FILLS = 0.42; // how much higher snow lies after a second where some is missing
  let deep = 0; // the level that what lies here is at

  const STEP = 2;
  let snow = []; // how high it lies, every two pixels
  let puddle = null; // { x, w, h }, along the bar; its most is { mw, mh }
  let pile = []; // leaves at rest: { x, y, to, r, s, k }, y above the bar
  let blown = []; // those the wind is about to take to the other end
  let ball = null;
  let cloud = null; // the one that goes by: { x, y }, and where it goes

  const barEnd = (x) => clamp(Math.min(x, barW - x) / 9, 0, 1);
  // Beside the piggy, on the side where no words are close above it, and else where there is more room.
  function beside(room) {
    const at = spotOf();
    const words = lastLine - MARGIN + 34;
    const [near, far] = [clamp(at - 118, room, barW - room), clamp(at + 118, room, barW - room)];
    const good = (x) => (x > words ? 100 : 0) + Math.min(100, Math.abs(x - at));
    return good(near) > good(far) ? near : far;
  }
  // Where the piggy will stand: at the end of what is filled, as piggy-home.js has it.
  function spotOf() {
    const ends = [...bar.querySelectorAll('i')].map((i) => (parseFloat(i.style.getPropertyValue('--v')) || 0) > 0 ? (parseFloat(i.style.getPropertyValue('--l')) || 0) + parseFloat(i.style.getPropertyValue('--v')) : 0);
    return clamp((barW * Math.min(100, Math.max(0, ...ends))) / 100 - 11, 21, barW - 21);
  }

  // How deep the snow lies at a place on the bar when nobody has been there.
  const lain = (x) => Math.min(most(), depth() * (0.9 + Math.sin(x / 26) * 0.07 + Math.sin(x / 11 + 2) * 0.03 + (0.8 * (1 - air.level)) * Math.sin(x / 9) * 0.12) * Math.sqrt(1 - (1 - clamp(Math.min(x, barW - x) / 44, 0, 1)) ** 2.4));
  // Snow does not stand steeper than this: what is heaped higher slides.
  function slide(times) {
    for (let t = 0; t < times; t++) {
      for (let i = 1; i < snow.length; i++) {
        const over = snow[i] - snow[i - 1];
        if (Math.abs(over) < 2.6) continue;
        const goes = (Math.abs(over) - 2.6) * 0.45 * Math.sign(over);
        snow[i] -= goes;
        snow[i - 1] += goes;
      }
    }
    // Over the ends of the bar it falls off, and no heap reaches the words.
    snow.forEach((s, i) => (snow[i] = Math.min(s, most() * barEnd(i * STEP) ** 0.5)));
  }
  // Trodden down where the piggy is, a little wider than it is itself.
  function tread(x, low = 4 + air.level * 5) {
    const reach = (pet.wide || 22) + 1;
    let gone = 0;
    for (let i = Math.max(0, Math.round((x - reach) / STEP)); i <= (x + reach) / STEP && i < snow.length; i++) {
      const most = low + 7 * Math.abs((i * STEP - x) / reach) ** 6;
      if (snow[i] <= most) continue;
      gone += snow[i] - most;
      snow[i] = most;
    }
    return gone;
  }
  // A pile lies in the snow, never under it: about each of its things there is only as much as that rests in.
  function bed() {
    for (const thing of PiggyPiles.Heap.things) {
      if (thing.awake || thing.held) continue;
      const reach = PiggyPiles.Heap.reach(thing);
      snow.forEach((s, i) => (snow[i] = Math.min(s, 4 + Math.max(0, Math.abs(i * STEP - thing.x) - reach) * 1.2)));
    }
  }
  function print(x) {
    for (let i = Math.round((x - 3) / STEP); i <= (x + 3) / STEP; i++) if (snow[i] > 1) snow[i] = Math.max(1, Math.min(snow[i], snow[i] * 0.45));
  }

  const heapMid = () => (air.side > 0 ? barW - 40 : 40);
  // A place in the heap at the end of the bar: most of them right at the end.
  const inHeap = (r) => (air.side > 0 ? barW - 7 - r ** 1.4 * 92 : 7 + r ** 1.4 * 92);
  // Each leaf lies on those that are there already, and slides off where it is too steep.
  function restack(at_once) {
    const many = [];
    const there = (i) => (i < 0 || i > barW / 8 ? 99 : many[i] || 0);
    pile.sort((a, b) => a.y - b.y);
    for (const l of pile) {
      let i = Math.floor(clamp(l.x, 3, barW - 3) / 8);
      for (let n = 0; n < 6; n++) {
        const lower = there(i - 1) < there(i + 1) ? -1 : 1;
        if (there(i) - there(i + lower) < 4) break;
        i += lower;
        l.x += lower * 8;
      }
      // The upper half of it stands over where it lies.
      l.to = Math.min(HIGHEST - 2, Math.max(0, space - 10), 4 + there(i) * 1.45);
      many[i] = there(i) + 1;
      if (at_once) l.y = l.to;
    }
    dirty = true;
  }
  // One that has come down lies on top of the others, and goes there from where it is.
  function settle({ y, r, s, k }, x) {
    const l = { x, y: Infinity, r, s, k };
    pile.push(l);
    restack();
    l.y = barY - y;
  }
  const leaf = (x, r = Math.random) => ({ x, y: 40, r: r() * TAU, s: Math.floor(r() * 15), k: 0.8 + r() * 0.3 });

  // What lies there keeps its shape as the words over it come lower or go higher.
  function makeRoom() {
    // While it is scrolled they are not where they stand.
    if (cap.style.getPropertyValue('--p') > 0) return;
    const over = sky.words.filter(({ top, stands = barY }) => top < stands).map((r) => ({ up: (r.stands ?? barY) - r.top - r.height, right: r.right - MARGIN }));
    under = Math.max(0, ...over.filter(({ up }) => up < 24).map(({ right }) => right));
    if (ball) ball.x = Math.max(ball.x, ballFrom());
    const [now, was] = [Math.min(HIGHEST + 10, ...over.map(({ up }) => up)), depth()];
    if (Math.abs(now - space) < 0.5) return;
    space = now;
    if (was) snow = snow.map((s) => (s * depth()) / was);
    slide(0);
    restack(calm());
  }
  const ballFrom = () => clamp(under + 11, 11, barW - 11);
  const newBall = () => (air.kind === 'sun' && !air.night ? { x: Math.max(beside(30), ballFrom()), v: 0, up: 0, vu: 0, r: 0 } : null);

  // How many leaves lie on the bar at a depth, and the most that come to lie there.
  const leafCount = (level) => Math.round(8 + level * 165);
  function lay(full) {
    const r = seeded(3);
    [snow, pile, puddle, ball, cloud, blown, hand, sky.holes] = [[], [], null, null, null, [], null, []];
    const at = felt ? felt.x : (budget.deck?.stand(spotOf(), barW) ?? spotOf());
    const lies = air.lying();
    deep = air.level;
    if (lies === 'snow' && air.level > 0) {
      for (let x = 0; x <= barW; x += STEP) snow.push(lain(x));
      if (full || felt) tread(at);
      // It has been about before it came to rest.
      if (full) for (let x = at + 34; x < barW - 20; x += 13) print(x);
      slide(6);
    }
    if (lies === 'rain' && air.level > 0) {
      puddle = { x: beside(46), w: 0, h: 0 };
      fill();
    }
    ball = newBall();
    if (air.kind === 'cloud') cloud = { x: full ? W - 62 : -50, y: barY - 34, dx: 0 };
    if (air.kind === 'leaves') {
      const ends = spotOf() > barW - 100 ? -1 : 1;
      air.side = full ? ends : -ends;
      const count = leafCount(air.level);
      for (let i = 0; i < count; i++) {
        const by = i % 5 === 4 ? at - ends * (25 + r() * 26) : i % 9 === 3 ? 8 + r() * (barW - 16) : inHeap(r());
        pile.push({ ...leaf(by, r), y: i });
      }
      restack(true);
      pet.blown(ends);
    }
    pet.load = full && (air.kind === 'snow' || air.kind === 'leaves') ? air.level : 0;
    pet.wake();
    [drawnLevel, dirty] = [-1, true];
  }
  function fill() {
    Object.assign(puddle, { w: 24 + air.level * 128, h: 1.6 + air.level * 4.6 });
  }

  let near; // the fog before the bar, drawn apart
  function drawGround() {
    dirty = false;
    G.clearRect(0, 0, W, UP + DOWN);
    G.save();
    G.translate(MARGIN, UP);
    // The taller bar of the other views has round ends, and the snow follows them.
    const round = 10 * clamp(budget.deck?.where || 0, 0, 1);
    const corner = (x) => (Math.min(x, barW - x) >= round ? 0 : round - Math.sqrt(Math.max(0, round * round - (round - Math.min(x, barW - x)) ** 2)));
    // It stands in the snow, not on it.
    if (ball) drawBall();
    if (snow.length) {
      bed();
      G.beginPath();
      G.moveTo(3, 1.2);
      // Rounder than it is kept: a ridge of snow has no corners.
      const soft = (i) => {
        const at = (n) => snow[clamp(n, 0, snow.length - 1)];
        return (at(i - 2) + 2 * at(i - 1) + 3 * at(i) + 2 * at(i + 1) + at(i + 2)) / 9;
      };
      snow.forEach((s, i) => i > 1 && i < snow.length - 2 && G.lineTo(i * STEP, corner(i * STEP) + (s > 0.25 || soft(i) > 0.4 ? -soft(i) : 1.2)));
      G.lineTo(barW - 3, corner(barW - 3) + 1.2);
      for (let x = barW - 3; round && x > 3; x -= 3) G.lineTo(x, corner(x) + 1.2);
      G.closePath();
      const g = G.createLinearGradient(0, -Math.max(8, depth()), 0, 1.5);
      g.addColorStop(0, '#ffffff');
      g.addColorStop(0.55, '#f0f5ff');
      g.addColorStop(1, '#b9c9f2');
      G.fillStyle = g;
      G.fill();
    }
    if (puddle) {
      const { x, w, h: high } = puddle;
      // As far as the bar goes, and no further.
      const [a, b] = [Math.max(3, x - w), Math.min(barW - 3, x + w)];
      const pool = (inset, top, fill) => {
        G.beginPath();
        G.moveTo(a + inset, 1);
        G.bezierCurveTo(a + inset + 2, -top * 0.7, a + inset + 14, -top, a + inset + 40, -top);
        G.lineTo(b - inset - 40, -top);
        G.bezierCurveTo(b - inset - 14, -top, b - inset - 2, -top * 0.7, b - inset, 1);
        G.bezierCurveTo(b - inset - 14, 3, a + inset + 14, 3, a + inset, 1);
        G.fillStyle = fill;
        G.fill();
      };
      if (b - a > 30) {
        pool(0, high, 'rgb(122 158 226/.86)');
        pool(1.5, high - 1.1, 'rgb(170 201 248/.8)');
        G.strokeStyle = 'rgb(236 245 255/.8)';
        G.lineCap = 'round';
        G.lineWidth = 1.1;
        G.beginPath();
        for (const [from, to] of [[0.2, 0.46], [0.52, 0.58], [0.7, 0.8]]) {
          G.moveTo(a + (b - a) * from, -high + 1.2);
          G.lineTo(a + (b - a) * to, -high + 1.2);
        }
        G.stroke();
      }
      for (const ripple of ripples) {
        const u = ripple.age / 0.8;
        G.beginPath();
        G.ellipse(clamp(ripple.x, a + 22, b - 22), -high + 1.2, 2 + u * 10, 0.6 + u * 2, 0, 0, TAU);
        G.strokeStyle = `rgb(255 255 255/${(1 - u) * 0.95})`;
        G.lineWidth = 0.9;
        G.stroke();
      }
    }
    for (let i = pile.length - 1; i >= 0; i--) stamp(G, leaves[pile[i].s], pile[i].x, -pile[i].y, { r: pile[i].r, k: pile[i].k });
    // Fog lies before it as well, down to the bar and not over it.
    if (air.kind === 'fog') {
      // One canvas for all its drawings, of which there are many.
      near ||= document.createElement('canvas');
      if (near.width !== ground.width || near.height !== ground.height) [near.width, near.height] = [ground.width, ground.height];
      const n = near.getContext('2d');
      n.resetTransform();
      n.clearRect(0, 0, near.width, near.height);
      n.globalCompositeOperation = 'source-over';
      n.setTransform(G.getTransform());
      for (let i = 0; i < 5; i++) stamp(n, mist, ((i * 118 + air.drift * 13) % 590) - 110, -9 + Math.sin(i * 2.3) * 4, { k: 0.72, a: 0.85 * air.thick() });
      sky.clearings(n, MARGIN, barY);
      n.globalCompositeOperation = 'destination-out';
      const g = n.createLinearGradient(0, -5, 0, 0.5);
      g.addColorStop(0, 'rgb(0 0 0/0)');
      g.addColorStop(1, '#000');
      n.fillStyle = g;
      n.fillRect(-MARGIN, -5, W, 20);
      G.drawImage(near, -MARGIN, -UP, W, UP + DOWN);
    }
    // What flies in front of it, on this side of the bar.
    for (const b of bits) if (b.front) bit(G, b, b.x - MARGIN, b.y - barY);
    G.restore();
  }

  function drawBall() {
    const R = 11;
    const [x, y] = [ball.x, -R - ball.up];
    G.fillStyle = `rgb(6 9 34/${0.3 - ball.up * 0.005})`;
    G.beginPath();
    G.ellipse(x, 0.2, R * 0.85, 1.8, 0, 0, TAU);
    G.fill();
    G.save();
    G.translate(x, y);
    G.rotate(ball.r);
    ['#ff5f6d', '#fff', '#2fc4b2', '#fff', '#ffd23f', '#fff'].forEach((colour, i) => {
      G.beginPath();
      G.moveTo(0, 0);
      G.arc(0, 0, R, (i / 6) * TAU, ((i + 1) / 6) * TAU);
      G.fillStyle = colour;
      G.fill();
    });
    G.beginPath();
    G.arc(0, 0, 2.6, 0, TAU);
    G.fillStyle = '#fff';
    G.fill();
    G.restore();
    const g = G.createRadialGradient(x - 4, y - 5, 1, x, y, R);
    g.addColorStop(0, 'rgb(255 255 255/.6)');
    g.addColorStop(0.4, 'rgb(255 255 255/0)');
    g.addColorStop(1, 'rgb(40 10 60/.32)');
    G.beginPath();
    G.arc(x, y, R, 0, TAU);
    G.fillStyle = g;
    G.fill();
  }

  // ---- what has settled on the edge of the list, and on top of the figures and the picture

  const EDGE = 24;
  let drawnLevel = -1;
  function drawEdge() {
    E.clearRect(0, 0, W, 60);
    E.save();
    E.translate(0, EDGE);
    skyArt.edge(E, W, { dark: getComputedStyle(paper).backgroundColor !== 'rgb(255, 255, 255)' });
    E.restore();
  }
  function drawCaps() {
    skyArt.caps(C, W, H, own.tops, null);
    skyArt.caps(F, W, H, [], face);
    for (const { canvas, tops } of others) skyArt.caps(canvas.getContext('2d'), W, H, tops, null);
  }

  // ---- what moves

  let ripples = [];

  function ripple(x) {
    if (!calm()) ripples.push({ x, age: 0 });
  }

  // Thrown up at a place on the bar: drops, or snow.
  function throwUp(t, x, much, vx = 0) {
    if (calm()) return;
    for (let i = 0; i < much; i++) {
      const a = rand(0.12, 0.88) * Math.PI;
      const v = rand(50, 80 + Math.min(170, much * 6));
      bits.push({ t, x: x + MARGIN + rand(-6, 6), y: barY - 3, vx: Math.cos(a) * v * 0.9 + vx * rand(0.3, 1), vy: -Math.sin(a) * v, k: rand(0.8, t === 'spray' ? 2.6 : 2.4), age: 0, life: rand(0.35, 0.75), front: i % 2 === 0 });
    }
    air.go();
  }
  // Leaves out of the pile, up and about, that come down again where they will.
  function kickLeaves(x, reach, vx, many) {
    if (calm()) return;
    let some = 0;
    pile.forEach((l) => {
      if (some >= many || Math.abs(l.x - x) > reach) return;
      some++;
      l.off = true;
      bits.push({ t: 'leaf', x: l.x + MARGIN, y: barY - l.y, z: 1, vx: vx * rand(0.3, 0.9) + rand(-85, 85), vy: rand(-250, -90), k: l.k, r: l.r, vr: rand(-9, 9), p: rand(0, TAU), s: l.s, a: 1, kicked: true, front: some % 2 === 0 });
    });
    if (!some) return;
    pile = pile.filter((l) => !l.off);
    restack();
    air.go();
  }

  // How far the snow or the leaves are under what comes down there.
  const groundAt = (x) => (snow.length && x > 0 && x < barW ? snow[Math.round(x / STEP)] || 0 : 0);
  const overBar = (x) => x > 2 && x < barW - 2;
  // The top of the piggy's hat, where it is under that place; high is how far that is above its feet.
  const hatAt = (x, high) => (felt && Math.abs(x - felt.x) < 17 ? barY - felt.up - high : 0);

  // Where the bar, the snow on it and the hat stop what falls. The smallest flakes and drops fall behind the bar.
  sky.floor = (b) => {
    const x = b.x - sky.x - MARGIN;
    if (b.t === 'leaf') return b.vy > 0 ? barY - 3 : Infinity;
    if (b.t === 'flake') return b.z > 0.4 && overBar(x) ? barY - groundAt(x) : H - 20;
    return b.z > 0.35 ? hatAt(x, 47) || barY : barY + 88;
  };
  sky.lands = (b) => {
    const x = b.x - sky.x - MARGIN;
    if (b.t === 'leaf') bits.push({ ...b, x: b.x - sky.x, y: b.y - sky.y });
    else if (b.t === 'rain') {
      if (b.z > 0.35) splash(x, hatAt(x, 47));
    } else if (b.z > 0.4 && overBar(x)) {
      const i = Math.round(x / STEP);
      for (let n = -5; n <= 5; n++) if (snow[i + n] !== undefined && snow[i + n] < lain((i + n) * STEP) + 1.5) snow[i + n] = Math.min(most(), snow[i + n] + 0.4 * air.slow() * (1 - Math.abs(n) / 6));
      dirty = true;
    }
  };
  // A drop has come down on the bar, or on the hat, where it leaves nothing.
  function splash(x, hat) {
    if (!hat && overBar(x) && puddle && Math.abs(x - puddle.x) < puddle.w - 6) ripples.push({ x, age: 0 });
  }

  function move(b, dt) {
    b.age = (b.age || 0) + dt;
    const x = b.x - MARGIN;
    // Out of the cloud that is held over the piggy.
    if (b.t === 'rain') {
      b.y += b.vy * dt;
      const hat = hatAt(x, 30);
      if (b.y <= (hat || barY)) return true;
      splash(x, hat);
      return false;
    }
    // Taken by the wind from one heap to the other.
    if (b.t === 'gust') {
      const u = Math.min(1, b.age / b.takes);
      const on = u * u * (2 - u) * 0.6 + smooth(u) * 0.4;
      Object.assign(b, { x: b.x0 + (b.x1 - b.x0) * on + MARGIN, y: barY - (b.y0 + (8 - b.y0) * u + b.high * Math.sin(Math.PI * u) * (1 + 0.25 * Math.sin(u * 17 + b.p))) });
      b.r += dt * 7 * air.side;
      if (u < 1) return true;
      settle(b, b.x1);
      return false;
    }
    // Melted, it drips.
    if (b.t === 'drip') {
      b.vy += 420 * dt;
      b.y += b.vy * dt;
      return b.y < b.lands;
    }
    if (b.t === 'leaf') {
      air.flutter(b, dt);
      if (!b.gone && b.vy > 0 && b.y > barY - 3) {
        if (overBar(x) && pile.length < leafCount(air.scene.level || 0) && (b.kicked || Math.random() < 0.35)) {
          settle(b, x);
          return false;
        }
        b.z = 0;
      }
      if (b.y > barY + 6) b.a -= dt * 2.2;
      return b.a > 0 && b.x < W + 30 && b.x > -30;
    }
    b.vy += 520 * dt;
    b.x += b.vx * dt;
    b.y += b.vy * dt;
    return b.age < b.life && b.y < barY + 3;
  }

  function part(x, y, r) {
    const near = sky.holes.find((one) => Math.hypot(one.x - x, one.y - y) < r * 0.4);
    if (near) Object.assign(near, { a: 1, r: Math.max(near.r, r) });
    else sky.holes.push({ x, y, r, a: 1 });
    if (sky.holes.length > 40) sky.holes.shift();
    dirty = true;
  }

  sky.also = (ctx) => {
    if (cloud) stamp(ctx, pigCloud, cloud.x, cloud.y + Math.sin(air.time * 1.6) * 1.5, { a: 0.97, k: 1 - 0.2 * clamp((barY - 34 - cloud.y) / 20, 0, 1) });
    for (const b of bits) if (!b.front) bit(ctx, b, b.x, b.y);
  };
  // The part of the sky in sight, from its top down: none of it under a page, the receipt photo or the small header,
  // which has a sky of its own, nor where the paper has slid up over it.
  function seen() {
    if (!air.kind || pending !== null || budget.covered?.(home) || cap.classList.contains('tight')) return null;
    const [sheet, under] = [hero.getBoundingClientRect(), paper.getBoundingClientRect()];
    const from = Math.max(0, app.getBoundingClientRect().top - sheet.top);
    // On a computer the paper stands beside it. Elsewhere the sky shows in the notches of its round corners.
    const to = under.left < sheet.right && under.right > sheet.left ? Math.min(H, under.top - sheet.top + 28) : H;
    return sheet.width && to > from ? [from, to] : null;
  }
  function draw(part = seen()) {
    if (!part) return;
    stats.frames++;
    stats.total++;
    sky.draw(part);
    // What lies on the bar, only while the bar is in sight.
    if (part[1] > barY - UP && (dirty || bits.some((b) => b.front))) {
      drawGround();
      // Once more after the last of them has gone.
      if (bits.some((b) => b.front) || ripples.length) dirty = true;
    }
  }

  function step(dt) {
    if (air.kind === 'fog' && air.power > 0) {
      for (const one of sky.holes) one.a -= (dt * air.power) / 6;
      sky.holes = sky.holes.filter((one) => one.a > 0);
      dirty = true;
    }
    bits = bits.filter((b) => move(b, dt));
    for (const r of ripples) r.age += dt;
    if (ripples.length) dirty = true;
    ripples = ripples.filter((r) => r.age < 0.8);
    gather(dt);
    if (cloud && !cloud.held) {
      if (cloud.way) {
        cloud.way.t = Math.min(1, cloud.way.t + dt / (air.windy() ? 3.6 : 7.2));
        const u = cloud.way.t;
        cloud.x = cloud.way.from + (cloud.way.to - cloud.way.from) * (u * 0.45 + smooth(u) * 0.55);
        cloud.y += (barY - 34 - cloud.y) * dt * 1.5;
        if (u >= 1) cloud.way = null;
      }
    }
    if (shower > 0) {
      shower -= dt;
      if (cloud) for (let i = 0; i < 3; i++) bits.push({ t: 'rain', own: true, front: true, x: cloud.x + rand(-22, 22), y: cloud.y + 16, z: 1, vy: 300, l: 8, a: 1 });
    }
    if (ball) rollBall(dt);
  }

  // What lies here is brought to the level there is, which may have changed while this was out of sight.
  let owed = 0;
  function gather(dt) {
    const was = deep;
    deep = air.level;
    const falls = air.falling() && ['snow', 'rain', 'thunder', 'leaves'].includes(air.kind);
    if (deep < was) {
      // The sun takes it, and it drips.
      snow.forEach((s, i) => (snow[i] = (s * deep) / was < 0.3 ? 0 : (s * deep) / was));
      if (!deep) [snow, puddle] = [[], null];
      if (puddle) fill();
      dirty = true;
      if (air.kind === 'sun') owed += dt * 7;
      for (; owed > 1; owed--) drip();
    } else if (falls || deep > was) {
      // Under a dry sky there is only what came down since it was last told.
      const pace = falls ? dt * air.slow() : 0;
      const more = Math.max(pace, (deep - was) / air.GROWS) * FILLS;
      // What is heaped higher than the depth gives sinks as fast as what is missing fills.
      snow.forEach((s, i) => {
        const most = lain(i * STEP);
        const now = s < most ? Math.min(most, s + more) : Math.max(most, s - pace * FILLS);
        if (now === s) return;
        snow[i] = now;
        dirty = true;
      });
      if (puddle && deep !== was) {
        fill();
        dirty = true;
      }
      // On a piggy that stands still it comes to lie as well.
      if (falls && !air.rainy() && felt && Math.abs(felt.v) < 25 && felt.up < 2 && !hands.free && !budget.piggy.entering && pet.load < air.level) pet.load = Math.min(air.level, pet.load + (dt * air.slow() * (0.5 + air.level * 0.5)) / 8);
    }
    // The wind takes one heap to the other end, a few leaves at a time.
    if (blown.length) {
      gusts += dt * blown.many / 2.4;
      for (; gusts > 1 && blown.length; gusts--) {
        const l = blown.pop();
        const i = pile.indexOf(l);
        if (i < 0) continue;
        pile.splice(i, 1);
        // Some get no further than the piggy.
        const stops = felt && !hands.free && Math.random() < 0.22;
        const x1 = stops ? clamp(felt.x - air.side * rand((pet.wide || 22) + 3, 48), 6, barW - 6) : inHeap(Math.random());
        bits.push({ t: 'gust', x0: l.x, y0: l.y, x1, takes: rand(1, 1.9), high: rand(6, 30), p: rand(0, TAU), x: l.x + MARGIN, y: barY - l.y, r: l.r, s: l.s, k: l.k, age: 0, front: Math.random() < 0.6 });
      }
      restack();
    }
    for (const l of pile) if (Math.abs(l.to - l.y) > 0.2) {
      l.y += (l.to - l.y) * Math.min(1, dt * 9);
      dirty = true;
    }
    if (Math.abs(air.level - drawnLevel) > 0.004) {
      drawnLevel = air.level;
      drawEdge();
      drawCaps();
    }
  }
  let gusts = 0;
  function blow() {
    if (air.kind !== 'leaves') return;
    air.side = -air.side;
    pet.blown(air.side);
    blown = pile.filter((l) => (air.side > 0 ? l.x < barW * 0.75 : l.x > barW * 0.25)).sort((a, b) => a.y - b.y);
    blown.many = blown.length;
  }
  function drip() {
    const from = Math.random();
    if (from < 0.3 && face) bits.push({ t: 'drip', x: face.x + rand(-14, 14), y: face.y + face.r - 2, vy: 0, lands: face.y + face.r + rand(40, 90), age: 0 });
    else bits.push({ t: 'drip', x: MARGIN + rand(8, barW - 8), y: barY + 14, vy: 0, lands: H - 28, age: 0 });
  }
  // What the piggy shakes off lands beside it, on the bar.
  function shed(x, much) {
    // On a page, a sheet or the small header it is not over the bar.
    if (budget.stack.length || !budget.sheet.hidden || cap.classList.contains('tight')) return;
    if (air.kind === 'leaves') {
      for (let i = 0; i < 1 + much * 4; i++) bits.push({ t: 'leaf', x: x + MARGIN + rand(-16, 16), y: barY - rand(24, 44), z: 1, vx: (i % 2 ? 1 : -1) * rand(40, 110), vy: rand(-130, -60), k: 0.8, r: rand(0, 6), vr: rand(-9, 9), p: rand(0, TAU), s: Math.floor(rand(0, 15)), a: 1, kicked: true, front: i % 2 === 0 });
    } else if (snow.length) {
      const reach = pet.wide || 22;
      for (const way of [-1, 1]) for (let n = 0; n < 11; n++) {
        const i = Math.round((x + way * (reach - 3 + n * 2)) / STEP);
        if (snow[i] !== undefined) snow[i] += much * 4.5 * Math.sin(((n + 0.5) / 11) * Math.PI);
      }
      slide(4);
      for (let i = 0; i < 18 * much; i++) {
        const way = i % 2 ? 1 : -1;
        bits.push({ t: 'powder', x: x + MARGIN + way * rand(8, 20), y: barY - rand(18, 46), vx: way * rand(20, 70), vy: rand(-70, 0), k: rand(1, 2.5), age: 0, life: rand(0.4, 0.8), front: i % 3 === 0 });
      }
      dirty = true;
    }
    air.go();
  }

  function rollBall(dt) {
    if (ball.held || !(ball.v || ball.up || ball.vu)) return;
    ball.x += ball.v * dt;
    ball.r += (ball.v * dt) / 11;
    ball.v *= 1 - dt * 0.85;
    ball.vu -= 700 * dt;
    ball.up += ball.vu * dt;
    if (ball.up <= 0) {
      ball.up = 0;
      ball.vu = ball.vu < -60 ? -ball.vu * 0.55 : 0;
    }
    if (ball.up > 30) [ball.up, ball.vu] = [30, 0];
    if (ball.x < ballFrom() || ball.x > barW - 11) {
      ball.x = clamp(ball.x, ballFrom(), barW - 11);
      ball.v *= -0.75;
    }
    if (Math.abs(ball.v) < 5 && !ball.up && !ball.vu) ball.v = 0;
    dirty = true;
  }

  // ---- this place in the air

  // Its ears and scarf are blown less once full motion is over.
  const settles = () => (pet.wind = (air.kind === 'leaves' || air.windy()) && !calm() ? 0.25 : 0);
  air.places.add({
    name: 'home',
    sky, step, draw, seen, settles,
    rest() {
      ripples = [];
      bits = [];
      settles();
    },
  });

  air.places.add({ name: 'cap', sky: low, step() {}, draw: drawLow, seen: lowSeen });

  // ---- the piggy and it

  let felt = null; // where the piggy is on the bar, by its last drawing: { x, up, v }
  let lastFelt = 0;
  let trodden = null;
  function feel(p) {
    if (!air.kind || !barW) return;
    // On a page, or carried along by a swipe, it leaves what lies on the bar alone.
    if (budget.stack.length || budget.deck?.moving) return void (felt = null);
    let [x, up] = [p.x, p.h + p.up];
    if (hands.free) {
      const offset = foot.getBoundingClientRect().left - app.getBoundingClientRect().left;
      const line = bar.getBoundingClientRect().top - app.getBoundingClientRect().top;
      x -= offset;
      up += line - hands.ground;
    } else if (budget.piggy.pet.roomy === false) return void (felt = null);
    const now = performance.now();
    const was = felt || { x, up };
    const dt = Math.max(0.008, Math.min(0.1, (now - lastFelt) / 1000));
    lastFelt = now;
    const v = clamp((x - was.x) / dt, -900, 900);
    const landed = was.up > 3 && up <= 1.5 && up > -14;
    felt = { x, up, v };
    const held = 'held' in hands.holder.dataset;
    // In a hand it hangs with its feet anywhere down to its height below the bar, and still goes through what is there.
    if (held && up > -44 && up < 0) up = 0;
    if (calm() || x < -10 || x > barW + 10 || up < -14) return;
    const walks = Math.abs(v) > 12;
    // Whatever lay on it falls off as it goes.
    // Coming in, it brings along what lay on it.
    if ((Math.abs(v) > 45 || up > 4) && !held && !budget.piggy.entering) p.shed();
    if (snow.length && up < 2.5) {
      const gone = tread(x, landed ? 3 + air.level * 3 : undefined);
      const at = Math.round(x / 9);
      if (gone > 0.4 || at !== trodden) {
        // Two hooves to a step, and each of its own depth.
        if (at !== trodden) print(x + (at % 2 ? 7 : -7));
        trodden = at;
        // It is pushed along before it, as far as it will stand.
        if (walks) {
          const ahead = Math.round((x + Math.sign(v) * ((pet.wide || 22) + 7)) / STEP);
          for (let n = -3; n <= 3; n++) if (snow[ahead + n] !== undefined && snow[ahead + n] < depth() + 5) snow[ahead + n] += gone * 0.07;
        }
        slide(2);
        dirty = true;
        if (gone > 2) throwUp('powder', x + Math.sign(v) * 14, landed ? 14 : air.level > 0.6 ? 4 : 2, v * 0.4);
        air.go();
      }
    }
    if (puddle && Math.abs(x - puddle.x) < puddle.w - 4) {
      if (landed) {
        throwUp('spray', x, 46);
        ripples.push({ x, age: 0 });
      } else if (up < 6 && walks && Math.random() < 0.4) {
        throwUp('spray', x, Math.abs(v) > 160 ? 6 : 2, v * 0.4);
        ripple(x);
      }
    }
    // Coming in, it steps over what is there for later.
    if (budget.piggy.entering) return;
    if (pile.length && up < 16) {
      if (landed) kickLeaves(x, 40, 0, pet.idling ? 3 : 26);
      else if (walks && Math.random() < 0.35) kickLeaves(x + Math.sign(v) * 14, 16, v * 0.6, 3);
    }
    if (ball && !ball.held && up < 14 && walks && Math.abs(x - ball.x) < 27 && Math.sign(ball.x - x) === Math.sign(v)) {
      [ball.v, ball.vu] = [v * 1.25, 70];
      air.go();
    }
  }

  const free = () => hands.under === 'bar' && !hands.free;
  const SCENE = {
    snow: () => (pet.bony ? [...pet.chatter(), ...pet.chatter()] : [...pet.shiver(1.3), ...pet.catchFlake()]),
    rain: () => [pet.wait(0.5, 'wow', [1, -4]), ...(pet.bony ? pet.chatter() : pet.splash(puddle.x))],
    sun: () => (air.night ? pet.gaze() : pet.bony ? [pet.wait(2, 'happy', [3, -3])] : [...(air.windy() ? pet.holdHat(3.4) : pet.bask(3.4)), ...pet.kickBall()]),
    cloud: () => [...(air.windy() && !pet.bony ? pet.holdHat(3.4) : []), ...pet.watchCloud()],
    fog: () => (pet.bony ? pet.chatter() : pet.peer()),
    thunder: () => pet.shelter(),
    leaves: () => [...pet.holdHat(3.4), ...(pet.bony ? [] : pet.dive(heapMid()))],
  };

  let waits = 0;
  // Its part in it, once it has come in and changed.
  function perform() {
    clearInterval(waits);
    if (calm()) return;
    let tries = 0;
    waits = setInterval(() => {
      if (tries++ > 250) clearInterval(waits);
      const dressed = pet.outfit === hands.dressed();
      if (!free() || (pet.busy && !pet.idling) || !dressed) return;
      clearInterval(waits);
      // Its scene goes with the weather, however long it took to come in.
      start(PLAYS[air.kind], true);
      play(SCENE[air.kind]);
    }, 120);
  }

  function start(seconds, blows) {
    if (calm()) return;
    if (blows && !blown.length) blow();
    if (air.kind === 'leaves' || air.windy()) pet.wind = 0.55;
    if (cloud && !cloud.way && !cloud.held) {
      if (cloud.x > W / 2) cloud.x = -50;
      cloud.way = { from: cloud.x, to: W - 62, t: 0 };
    }
    air.start(seconds);
  }

  let came = false; // whether there has been weather since the app was opened
  // The weather there is, or none.
  // begin: it is to play soon, and lies there until then as it does at the start of that.
  function set(next, begin = false) {
    const [first, was, had] = [!air.kind, air.kind, air.lying()];
    const [dark, level, waits] = [air.night, air.level, begins];
    begins = begin && !calm();
    const again = !!was && next?.weather === was && (!begins || waits);
    air.set(next, begins && !again);
    if (!air.kind) return clear();
    mount();
    const opens = !came && !begins;
    came = true;
    if (!again) {
      show(false, first, had);
      // As a page does when it opens. A show that is to come is the opening itself.
      if (opens) air.opens();
      return;
    }
    if (pending !== null) return;
    // With less motion a new depth is there in one step.
    if (calm() && air.level !== level) {
      redraw();
      fitLow();
    } else {
      // The ball is out by day.
      if (air.night !== dark) ball = newBall();
      recut();
      // What lies there now is of another kind, or there was none. More of the same is added as it goes on.
      if (air.lying() !== had || (!level && air.level > 0)) lay(!begins);
      // The wind may have risen or dropped. Full motion has its own.
      if (!air.left) {
        settles();
        pet.wake();
      }
    }
    draw();
  }

  // Plays the weather there is: from its start, or, with seconds, on from how it stands.
  function plays(seconds) {
    if (!air.kind || calm()) return;
    if (pending !== null) {
      pending = true;
      air.set(air.scene, true);
    } else if (seconds === undefined && begins) {
      begins = false;
      start(PLAYS[air.kind]);
      perform();
    } else if (seconds === undefined) {
      air.set(air.scene, true);
      show(true);
    } else start(seconds, true);
  }

  // The full show, on whichever view is on, without the piggy's part.
  let owes = false; // to be played once there are figures
  function showAll() {
    if (!air.kind || calm()) return;
    if (pending !== null) return void (owes = true);
    begins = false;
    start(PLAYS[air.kind], true);
  }

  // The show that was still to come plays on a page over this: what lies here is as after it.
  function over() {
    if (!begins) return;
    begins = false;
    if (pending === null) lay(true);
  }

  // Takes all of it off the page.
  function clear() {
    pending = null;
    owes = false;
    clearInterval(waits);
    clearTimeout(later);
    clearTimeout(rolling);
    week.classList.remove('rolls');
    for (const canvas of [...layers, ...others.map((one) => one.canvas)]) canvas.remove();
    [others, own, cuts, lowCuts] = [[], null, null, null];
    [snow, pile, puddle, ball, cloud, blown, hand, sky.holes, deep, dirty] = [[], [], null, null, null, [], null, [], 0, false];
    Object.assign(pet, { wind: 0, load: 0, laden: '' });
    pet.wake();
  }

  function mount() {
    if (sky.still.isConnected) return;
    $('.sky', hero).append(sky.still, sky.moving);
    foot.append(ground);
    paper.append(edge);
    cap.append(caps, pictured);
  }

  // A copy of a picture as it is now, over the picture itself, which goes.
  function fades(canvas) {
    if (!canvas.width || !canvas.height) return;
    const old = canvas.cloneNode();
    old.getContext('2d').drawImage(canvas, 0, 0);
    canvas.after(old);
    const gone = () => old.remove();
    old.animate({ opacity: 0 }, { duration: 500, easing: 'ease-out', fill: 'forwards' }).finished.then(gone, gone);
  }

  // first: there was no weather before; was: what lay there till now.
  function show(playing, first = false, was = '') {
    // With no figures there is nothing to cut it to: it waits for them.
    if (!bar.clientWidth || week.classList.contains('blank')) {
      pending = playing;
      return soon();
    }
    pending = null;
    // Leaves that lie there as the sky turns dry are blown away, not merely gone.
    const off = was === 'leaves' && air.dry() && !calm() ? pile : [];
    [bits, ripples, owed, shower] = [[], [], 0, 0];
    pet.laden = '';
    // What stood there goes over into the new picture; without it, both would be gone for a moment.
    if (!first && !calm()) [...layers, ...others.map((one) => one.canvas)].forEach(fades);
    if (playing) begins = false;
    redraw(calm() || !(playing || begins));
    draw();
    fitLow();
    // Only now that it is laid out is it in sight, and goes on.
    if (!calm()) air.go();
    // What it measured may still be on its way into place.
    soon();
    if (!playing) {
      clearInterval(waits);
      if (owes) showAll();
      owes = false;
      return flyOff(off);
    }
    owes = false;
    start(PLAYS[air.kind]);
    perform();
    flyOff(off);
  }
  function flyOff(leaves) {
    for (const l of leaves) bits.push({ t: 'leaf', gone: air.side * rand(160, 330), x: l.x + MARGIN, y: barY - l.y, z: 1, vx: air.side * rand(0, 90), vy: rand(-170, -30), k: l.k, r: l.r, vr: rand(-9, 9), p: rand(0, TAU), s: l.s, a: 1, front: Math.random() < 0.5 });
    if (leaves.length) air.go();
  }
  function redraw(full = true) {
    measure();
    lay(full);
    sky.paint();
    drawEdge();
    drawCaps();
    dirty = true;
  }
  // Words have changed, or the width: the same scene, cut to them anew.
  function recut() {
    if (!air.kind || pending !== null) return;
    measure();
    sky.paint();
    drawEdge();
    drawCaps();
    dirty = true;
    draw();
    fitLow();
  }

  // Figures are about to roll in: what lies on the digits goes, and the words are measured again after.
  let rolling = 0;
  let rests = 0; // when the digits will have come to rest
  let shown = ''; // the figures as last seen
  let other = false; // whether they are others than it was cut to
  function rolls(takes = 1100) {
    week.classList.add('rolls');
    rests = Math.max(rests, performance.now() + takes);
    clearTimeout(rolling);
    rolling = setTimeout(() => {
      week.classList.remove('rolls');
      // Not yet laid anew at another size, as under a page, or while scrolled, it is as soon as it can be.
      if (other && !turned && home.scrollTop < 1) recut();
      else refit();
    }, rests - performance.now());
  }

  // Words, digits, width, colour and fonts change under it: once they have come to rest it is cut to them anew, if
  // they are other than what it was cut to. Never while the page is covered or pulled, when they are not where they will
  // be. While it is scrolled, the sky alone is cut to where the words have got to.
  let later = 0;
  let turned = false; // whether the window has another size than when this was last measured
  function soon(wait = 1150) {
    if (!air.kind) return;
    clearTimeout(later);
    later = setTimeout(refit, wait);
  }
  function refit() {
    if (!air.kind || budget.deck?.moving || budget.covered(home) || !budget.sheet.hidden || week.matches('.pulled, .blank') || !bar.clientWidth) return;
    turned = false;
    if (home.scrollTop >= 1) {
      fitLow();
      if (pending !== null) return;
      // Another size is taken here too, measured as it all stands unscrolled.
      const outer = hero.getBoundingClientRect();
      if (Math.abs(outer.width - sky.W) >= 0.5 || Math.abs(outer.height - sky.H) >= 0.5 || otherWidth()) {
        const p = cap.style.getPropertyValue('--p');
        vars(cap, { '--p': 0 });
        takeSize();
        vars(cap, { '--p': p });
      }
      if (!seen()) return;
      cutSky(from(hero.getBoundingClientRect(), budgetWords()));
      sky.paint();
      drawn = '';
      return draw();
    }
    if (pending !== null) return show(pending);
    if (shape() === drawn) return;
    takeSize();
  }
  const otherWidth = () => Math.abs(bar.getBoundingClientRect().width - barW) >= 0.5;
  // On another width what lies there is laid again.
  function takeSize() {
    if (!otherWidth()) return recut();
    redraw(!begins);
    draw();
  }
  const anew = () => {
    drawn = '';
    soon(200);
  };
  let small = false; // whether the small header stood, as last seen
  function heard(all) {
    // Back on the budget, or on this week.
    if (all.some(({ target }) => target === week)) air.go();
    // The header comes or goes: it has its sky at once, and the big one is drawn again as it shows.
    if (cap.classList.contains('tight') !== small) {
      small = !small;
      if (small) fitLow();
      else draw();
      air.go();
    }
    if (!air.kind) return;
    const elements = all.map(({ target, attributeName }) => [target.nodeType === 1 ? target : target.parentElement, attributeName]);
    // Whoever changed them.
    if (pending === null && elements.some(([el]) => el?.closest('.big, .sw-sum')) && figures() !== shown) {
      shown = figures();
      other = true;
      rolls();
    }
    // At another size it does not wait for words to rest, unless the first figures are still to roll in.
    if (elements.some(([el, name]) => name === 'inert' || el === week || el === budget.sheet || el?.closest(`${WORDS}, ${SHEETS}`))) soon(turned && pending === null ? 250 : undefined);
  }
  const watch = new MutationObserver(heard);
  watch.observe(app, { subtree: true, childList: true, characterData: true, attributeFilter: ['class', 'style', 'hidden', 'inert', 'data-tone'] });
  watch.observe(budget.sheet, { attributeFilter: ['hidden'] });
  addEventListener('resize', () => {
    turned = true;
    soon(250);
  });
  // Digits set in another size, as the window turns or the page is scrolled, move to their new places.
  cap.addEventListener('transitionrun', (e) => air.kind && e.propertyName === 'width' && rolls(600));
  // A phone turned while a page was open: the new size is there as soon as the page uncovers any of it.
  budget.pageMoves.on(() => turned && refit());
  home.addEventListener('scroll', () => soon(250), { passive: true });
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', anew);
  document.fonts.ready.then(anew);
  document.fonts.addEventListener('loadingdone', anew);

  // ---- by hand

  let hand = null;
  let shower = 0;
  function where(e) {
    const outer = hero.getBoundingClientRect();
    return [e.clientX - outer.left - MARGIN, barY - (e.clientY - outer.top)];
  }
  const able = () => air.kind && pending === null && home.scrollTop < 40 && !budget.stack.length && budget.sheet.hidden;

  function take(e) {
    if (!able() || !e.isPrimary || e.button || e.target.closest('.pet, .thing, button, a, input, .menu, .notice, .paper')) return;
    const [x, up] = where(e);
    // Only above the top of the bar: a touch on the bar itself opens it or swipes, as without weather.
    const over = up > -2;
    if (snow.length && over && up < Math.max(14, groundAt(x) + 8)) hand = { does: 'brush' };
    else if (ball && over && Math.hypot(x - ball.x, up - 11 - ball.up) < 26) hand = { does: 'ball' };
    else if (cloud && over && Math.hypot(x + MARGIN - cloud.x, (barY - up - cloud.y) * 1.4) < 46) hand = { does: 'cloud' };
    else if (puddle && over && up < 26 && Math.abs(x - puddle.x) < puddle.w + 6) hand = { does: 'puddle' };
    else if (over && pile.some((l) => Math.abs(l.x - x) < 14 && up < l.y + 12)) hand = { does: 'pile' };
    else if (air.kind === 'fog' && over && up < 52) hand = { does: 'fog' };
    else hand = { does: 'sky' };
    Object.assign(hand, { id: e.pointerId, x, up, x0: x, up0: up, t: e.timeStamp, v: 0, path: 0 });
    if (hand.does === 'sky') return;
    e.stopPropagation();
    // A mouse that lingers leads the piggy about; not while it has hold of something.
    if (e.pointerType === 'mouse') dispatchEvent(new PointerEvent('pointermove', { pointerType: 'mouse', clientX: -999, clientY: -999, pointerId: -1 }));
    if (hand.does === 'ball') Object.assign(ball, { held: true, v: 0, vu: 0 });
    if (hand.does === 'cloud') Object.assign(cloud, { held: true, way: null });
    if (hand.does === 'brush') brush(x, x, 0);
    if (hand.does === 'fog') part(x + MARGIN, barY - up, 26);
    if (hand.does === 'puddle') {
      throwUp('spray', x, 7);
      ripple(x);
    }
    air.go();
  }

  // Swept along: what is taken away is pushed on ahead, and some of it flies.
  function brush(from, to, v) {
    const [a, b] = [Math.min(from, to) - 8, Math.max(from, to) + 8];
    let taken = 0;
    for (let i = Math.max(0, Math.round(a / STEP)); i <= b / STEP && i < snow.length; i++) {
      taken += snow[i];
      snow[i] = 0;
    }
    if (taken < 0.5) return;
    const dir = Math.sign(v);
    if (dir) for (let n = 0; n < 7; n++) {
      const i = Math.round((to + dir * (10 + n * 2)) / STEP);
      if (snow[i] !== undefined) snow[i] += (taken * 0.9) / 7;
    }
    slide(14);
    throwUp('powder', to, Math.min(14, 2 + taken / 5), v * 0.35);
    dirty = true;
    if (felt && felt.up < 4 && Math.abs(to - felt.x) < 24 && !hand.powdered && dir && free() && !calm()) {
      hand.powdered = true;
      play(() => pet.powdered());
    }
  }

  // Leaves go where they are pushed, and heap up there; a quick hand throws some of them up.
  function pushLeaves(from, to, v) {
    const dir = Math.sign(to - from);
    if (!dir) return;
    const [a, b] = [Math.min(from, to) - 7, Math.max(from, to) + 7];
    let some = 0;
    for (const l of pile) if (l.x > a && l.x < b) {
      l.x = clamp(to + dir * rand(7, 17), 5, barW - 5);
      some++;
    }
    if (!some) return;
    restack(calm());
    if (Math.abs(v) > 260) kickLeaves(to + dir * 10, 12, v * 0.4, 2);
  }

  function drag(e) {
    if (!hand || hand.id !== e.pointerId) return;
    const [x, up] = where(e);
    const dt = Math.max(8, e.timeStamp - hand.t) / 1000;
    const v = (x - hand.x) / dt;
    hand.v += (clamp(v, -900, 900) - hand.v) * 0.5;
    hand.path += Math.hypot(x - hand.x, up - hand.up);
    if (hand.does === 'brush') brush(hand.x, x, hand.v);
    if (hand.does === 'ball') {
      ball.r += (clamp(x, ballFrom(), barW - 11) - ball.x) / 11;
      Object.assign(ball, { x: clamp(x, ballFrom(), barW - 11), up: clamp(up - 11, 0, 30) });
      dirty = true;
    }
    if (hand.does === 'cloud') Object.assign(cloud, { x: clamp(cloud.x + x - hand.x, 34, W - 34), y: clamp(cloud.y - (up - hand.up), barY - 54, barY - 30) });
    if (hand.does === 'puddle' && Math.abs(x - puddle.x) < puddle.w && Math.abs(up) < 22 && Math.abs(v) > 60) {
      throwUp('spray', x, 3, hand.v * 0.5);
      if (Math.random() < 0.4) ripple(x);
    }
    if (hand.does === 'fog') part(x + MARGIN, barY - up, 26);
    if (hand.does === 'pile') pushLeaves(hand.x, x, hand.v);
    // Through the open sky: what falls there is blown along.
    if (hand.does === 'sky' && air.falls.length + bits.length) {
      const blow = (b, left, top) => {
        if (Math.hypot(b.x - left - x - MARGIN, b.y - top - barY + up) >= 46) return;
        if (b.t === 'flake') b.px = clamp(b.px + hand.v * 0.5, -260, 260);
        if (b.t === 'leaf') b.vx += hand.v * 0.5;
      };
      for (const b of air.falls) blow(b, sky.x, sky.y);
      for (const b of bits) blow(b, 0, 0);
      if (hand.path > 24) start(2);
    }
    Object.assign(hand, { x, up, t: e.timeStamp });
    air.go();
  }

  function drop(e) {
    if (!hand || hand.id !== e.pointerId) return;
    const was = hand;
    hand = null;
    const tapped = was.path < 8 && e.type === 'pointerup';
    if (was.does === 'ball') {
      const way = ball.x > (felt?.x ?? 0) ? -1 : 1;
      if (calm()) {
        // In one step: it lies where it is let go, or a little further on.
        Object.assign(ball, { held: false, v: 0, vu: 0, up: 0, x: tapped ? clamp(ball.x + way * 60, ballFrom(), barW - 11) : ball.x });
        dirty = true;
      } else {
        Object.assign(ball, { held: false, v: e.timeStamp - was.t > 90 ? 0 : clamp(was.v, -520, 520), vu: 1 });
        if (tapped) [ball.v, ball.vu] = [way * 170, 150];
        if (free()) setTimeout(() => ball && !ball.held && free() && play(() => pet.kickBall()), 1100);
      }
    }
    if (was.does === 'cloud') {
      cloud.held = false;
      if (!calm() && felt && Math.abs(cloud.x - MARGIN - felt.x) < 42) {
        shower = 2.6;
        if (free()) play(() => pet.showered());
      } else if (!calm() && tapped) shower = 1.2;
    }
    if (free() && !pet.bony && !calm()) {
      if (was.does === 'puddle' && tapped) play(() => pet.splash(puddle.x, 1));
      if (was.does === 'pile' && tapped) play(() => pet.dive(clamp(was.x, 30, barW - 30)));
    }
    air.go();
  }
  // One tap on the blue: it plays again, with a star on a clear night and a light in a storm.
  budget.piggy.blue = () => {
    if (!able() || calm()) return;
    start(AGAIN, true);
    if (air.kind === 'sun' && air.night) air.shot ??= 0;
    if (air.kind === 'thunder') air.flicker() && free() && play(() => pet.shelter(true));
  };
  app.addEventListener('pointerdown', (e) => {
    // A second finger takes nothing from the first.
    if (!e.isPrimary) return;
    // Where the end of the last one never came, what it held is let go of.
    if (hand) drop({ pointerId: hand.id, type: 'pointercancel', timeStamp: e.timeStamp });
    take(e);
  }, true);
  addEventListener('pointermove', drag);
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, drop);
  // A finger that has hold of something neither turns the week nor pulls the page.
  for (const type of ['touchstart', 'touchmove']) app.addEventListener(type, (e) => {
    if (!hand || hand.does === 'sky') return;
    e.stopPropagation();
    if (type === 'touchmove' && e.cancelable) e.preventDefault();
  }, { capture: true, passive: false });

  // The weather there is, which the piggy goes by too.
  budget.sky = {
    set, plays, over, shed,
    show: showAll,
    slide: slides,
    flicker: air.flicker,
    get kind() {
      return air.kind;
    },
    get night() {
      return air.night;
    },
    // What it dresses for, which in a storm is rain; nobody wears sunglasses in the dark.
    get outfit() {
      return { thunder: 'rain', sun: air.night ? '' : 'sun' }[air.kind] ?? air.kind;
    },
    get has() {
      return !!air.kind;
    },
    get windy() {
      return air.windy();
    },
    // The fog about the piggy, blown away.
    part: (dx, up, r) => felt && (part(felt.x + MARGIN + dx, barY - up, r), air.go()),
    star() {
      if (!calm()) air.shot ??= 0;
      air.go();
    },
    // How deep the snow is that it stands in.
    get deep() {
      return snow.length && !budget.stack.length ? depth() : 0;
    },
    get level() {
      return air.level;
    },
    recut, stats, felt: feel, perform,
    // Something of a pile has come to lie there.
    rests() {
      if (!snow.length) return;
      dirty = true;
      air.go();
    },
    ball: () => ball?.x,
    kick(dir) {
      if (ball) Object.assign(ball, { v: dir * 230, vu: 150 });
      air.go();
    },
    cloud: () => cloud && [cloud.x - MARGIN, cloud.y],
    get state() {
      return {
        flash: air.flash,
        kind: air.kind,
        left: air.left,
        power: air.power,
        bits: air.falls.length + bits.length,
        moving: air.moving,
        pace: air.pace,
        lying: pile.length, // how many leaves are at rest on the bar
        places: [...air.places].map((place) => ({ name: place.name, seen: place.seen(), draws: place.draws || 0 })),
      };
    },
  };
}
