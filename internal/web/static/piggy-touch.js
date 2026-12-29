'use strict';
// The piggy under a hand. Tapped, it answers by where and how often; stroked, it melts; held down, it stores up a
// jump; dragged, it is picked up, and let go it falls or flies, off the walls and onto whatever is under it. It runs
// after a finger held on the coloured part, and eats what is dropped there.
{
  const { $, $$, calm } = kit;
  const { app, home, cap, wide } = budget;
  const { pet, hands } = budget.piggy;
  const { holder } = hands;
  const { BITS } = PiggyArt;

  // Half its width, which keeps it on the bar and inside the app.
  const HALF = 21;
  // How far a finger may stray and still be touching it rather than taking it away.
  const STRAY = 20;
  // How far beside its body a finger is off it, and how far one that is still down may be before it has left.
  const BESIDE = 8;
  const ABOUT = 32;
  // How far a finger comes back on its way to have turned: more than one that trembles does.
  const BACK = 8;
  // Milliseconds: a press this long is a hold, a tap this soon after another is one more of the same.
  const HOLD = 260;
  const AGAIN = 700;
  // Pixels a second: a hand this quick means to take it away or to throw it, and no throw is harder than that.
  const QUICK = 500;
  const HARDEST = 2600;
  const clamp = Piggy.clamp;

  const safe = (work) => {
    try {
      work();
    } catch (error) {
      console.error(error);
    }
  };

  // Where a point of the screen is from the middle of its feet.
  function from(e) {
    const own = holder.getBoundingClientRect();
    return [e.clientX - own.left - pet.x, e.clientY - own.top + pet.h];
  }

  // ---- tapped

  const TRICKS = [
    'love', 'flip', 'peekaboo', 'dance', 'costume', 'scratch', 'twirl', 'sneeze', 'football', 'wave', 'party', 'juggle', 'oink', 'tap',
    'cool', 'gum', 'pirouette', 'sit', 'wiggle', 'sing', 'stroll', 'butterfly',
  ];
  // Those that need the room above the bar.
  const TALL = ['flip', 'twirl', 'juggle', 'cool', 'butterfly', 'sing', 'football', 'stroll', 'costume', 'party'];
  // Those that take it from where it was tapped, and would leave the third tap of a run nothing to find.
  const AWAY = ['flip', 'twirl', 'football', 'stroll', 'party'];
  let trick = 0;
  let streak = 0; // taps in quick succession
  let tapped = 0; // when the last one was
  let nosed = 0;
  let eared = 0;
  let peeks = 0;
  let hatted = 0;

  function nextTrick() {
    for (;;) {
      const name = TRICKS[trick++ % TRICKS.length];
      if (name === 'costume' && pet.roomy) return costume();
      // No party for bones, nor while it shows something of the coach's.
      if (name === 'party' && (pet.bony || pet.coaching)) continue;
      if (streak === 2 && AWAY.includes(name)) continue;
      if (pet.roomy || !TALL.includes(name)) return pet[name]();
    }
  }

  // What was touched, by where the point is on it.
  function partAt([x, y]) {
    if (y < -38 + pet.crest && pet.wears.hat && !pet.lost) return 'hat';
    if (y < -32) return Math.abs(x) < 8 ? 'slot' : 'ear';
    if (Math.abs(x) > pet.wide - 1) return 'tail';
    if (y > -9) return 'feet';
    return Math.abs(x - pet.T.x * 8) < 9.5 && y > -24 ? 'snout' : 'side';
  }

  function answer(part) {
    // Its hat; and the third time it is off with the whole outfit.
    if (part === 'hat') return hatted++ % 3 === 2 && pet.roomy ? costume() : pet.doff();
    if (part === 'snout') return nosed++ % 3 === 2 ? pet.sneeze() : pet.boop();
    if (part === 'ear') return eared++ % 2 ? pet.peekaboo() : [...pet.shakeOff(), ...pet.wink()];
    if (part === 'tail') return pet.chaseTail();
    if (part === 'feet') return pet.tap();
    if (part === 'slot') return [...pet.hiccup(), pet.do(() => pet.spill(1)), pet.wait(1.3, 'wow', [2, 1]), pet.plain()];
    return nextTrick();
  }

  function tap(e) {
    // A thing it holds up, or its cap or whistle: the coach's to answer, also while its scene plays.
    if (aimed?.coach && pet.coaching === aimed.coach && pet.touched(aimed.hit)) return;
    const place = under();
    if (!place || hands.free) return;
    if (place === 'sheet') {
      // On its way down or up, it has no hoof free.
      if (!pet.perch) return;
      const gaze = hands.gazeAtRest();
      // Now a heart, now it is gone and looks over the edge again.
      if (peeks++ % 2) pet.now(...pet.duck(), pet.wait(0.4), ...pet.hang(), pet.wait(0.35, 'happy', gaze), pet.wait(0.05, null));
      else {
        const pleased = () => {
          pet.face = 'happy';
          pet.heart(0);
        };
        pet.now(pet.do(pleased), pet.wait(0.8), pet.wait(0.05, null));
      }
      return;
    }
    if (pet.mood === 'sleep') return void pet.now(...hands.rouse());

    streak = e.timeStamp - tapped < AGAIN ? streak + 1 : 1;
    tapped = e.timeStamp;
    const settled = pet.do(hands.settle);
    pet.mood = hands.moodOf() === 'flat' ? 'flat' : 'fine';
    // A click from a key or a script has no place on it.
    const at = e.detail ? from(e) : null;
    // at some sizes it has an answer of its own to that same tap.
    const own = at && pet.answersTo(partAt(at), at, streak);
    if (own) pet.now(...own, settled);
    else if (streak === 11) {
      streak = 0;
      pet.now(...pet.faint(), settled);
    } else if (streak === 6) pet.now(...pet.huff(), settled);
    // It has turned its back: only a poke is felt until it has got over it.
    else if (streak > 6) return;
    else if (streak > 2) {
      // A run begins with a tickle, and far from its usual size every tap of it is one.
      const tickle = !pet.bony && !pet.coaching && (streak === 3 || Math.max(pet.thin, pet.fat) > 0.45);
      pet.now(...(tickle ? pet.tickled() : pet.giggle(streak - 2)), settled);
    }
    else pet.now(...(at ? answer(partAt(at)) : nextTrick()), pet.wait(0.15), settled);
  }

  // ---- held

  let hand = null; // the finger or mouse on it: where, since when, how far it has come, and what it is doing
  let spent = false; // the click that ends anything but a tap
  let aimed = null; // what the last press came down on, and what it was showing then

  const hitOf = (e) => e.composedPath().find((el) => el.dataset?.hit)?.dataset.hit;

  // The place where a hand may do something with it. With less motion none may; and while it shows somebody
  // something, a touch still reaches it.
  function under() {
    if (calm()) return undefined;
    return hands.place || (!budget.piggy.carrying && (pet.coaching || aimed?.coach) ? budget.piggy.at : undefined);
  }

  // Where the hand is: across the app, and above the ground. It hangs that far below it, and is not pulled through
  // the floor.
  const HANGS = 46;
  function grasp() {
    const outer = app.getBoundingClientRect();
    return [hand.x - outer.left, hands.ground - Math.min(hand.y - outer.top, outer.height - 4 - HANGS)];
  }

  function press(e) {
    spent = false;
    if (e.button || !e.isPrimary || hand) return;
    aimed = null;
    if (calm()) return;
    aimed = { coach: pet.coaching, hit: hitOf(e) };
    // Felt on the way down.
    if (aimed.coach && aimed.hit === 'prop') pet.C.v += (pet.hand || 1) * 110;
    const place = under();
    if (!place || place === 'sheet' || place === 'sun') return;
    const [x, y] = from(e);
    hand = { id: e.pointerId, x: e.clientX, y: e.clientY, x0: e.clientX, y0: e.clientY, at: e.timeStamp, does: 'touch', seen: [], grip: [x, y], farthest: [0, 0], last: [e.clientX, e.clientY], still: 0 };
    note(e);
    hands.stir();
    // On its back it stays where it lies until it is dragged.
    if (hands.free && pet.act?.act.back) return void (hand.does = 'lies');
    pet.touch = [x, y];
    hand.leg = !hands.free && pet.bony && partAt([x, y]) === 'feet' ? (x < 0 ? 'fl' : 'fr') : null;
    // Taken out of the air, it is in the hand at once.
    if (hands.free) return lift();
    if (pet.mood !== 'sleep') pet.poke(x, y);
    hand.timer = setTimeout(() => safe(rests), HOLD);
  }

  function note(e) {
    hand.seen.push({ x: e.clientX, y: e.clientY, t: e.timeStamp });
    while (e.timeStamp - hand.seen[0].t > 200) hand.seen.shift();
  }

  const handAt = () => from({ clientX: hand.x, clientY: hand.y });
  // How far a point is from its body, and 0 on it.
  const beside = ([x, y]) => Math.hypot(Math.max(0, Math.abs(x) - pet.wide), Math.max(0, y, pet.crest - 41 - y));
  // How far it is from where it was pressed.
  const far = () => Math.hypot(hand.x - hand.x0, hand.y - hand.y0);
  // Whether this may still be a short, quick stroke across the skull.
  const flicking = (now) => hand.does === 'touch' && pet.bony && hand.grip[1] < -14 && now - hand.at < 220 && far() <= 60;
  // Which way such a stroke goes, or 0 where it is none: let go now, it spins it.
  function swipes(now) {
    if (!flicking(now)) return 0;
    const [dx, dy] = [hand.x - hand.x0, hand.y - hand.y0];
    return Math.abs(dx) > 6 && Math.abs(dx) > Math.abs(dy) ? Math.sign(dx) : 0;
  }

  // Whether it has come back some way from the farthest it got, as a finger that rubs does and one that takes it away
  // does not.
  function turns() {
    const [dx, dy] = [hand.x - hand.x0, hand.y - hand.y0];
    const [fx, fy] = hand.farthest;
    const went = Math.hypot(fx, fy);
    if (went && went - (dx * fx + dy * fy) / went >= BACK) return true;
    if (far() >= went) hand.farthest = [dx, dy];
    return false;
  }

  // Whether the hand takes it away: it has left its body behind, and a hoof is pulled off from under it. Speed tells
  // nothing before the hand is let go, as a hard rub is as quick on its way out.
  function leaves() {
    if (far() <= STRAY) return false;
    const at = handAt();
    const off = beside(at);
    if (hand.leg) return off > 0 || at[1] > -14;
    return off > ABOUT;
  }

  // Looks now and then whether the finger has come to rest. On it, that stores up a jump; for a while beside it, it has
  // been taken away.
  function rests() {
    if (hand?.does !== 'touch' || !under()) return;
    if (leaves()) return hand.leg ? unleg() : lift();
    const [x, y] = hand.last;
    hand.still = Math.hypot(hand.x - x, hand.y - y) < 5 ? hand.still + 1 : 0;
    hand.last = [hand.x, hand.y];
    const off = far() > STRAY && beside(handAt()) > BESIDE;
    if (off && hand.still > 1) return lift();
    if (off || !hand.still || pet.mood === 'sleep') return void (hand.timer = setTimeout(() => safe(rests), HOLD));
    hand.does = 'store';
    pet.now(...pet.charge());
  }

  function stroke() {
    clearTimeout(hand.timer);
    Object.assign(hand, { does: 'stroke', leg: null });
    pet.now(...pet.love(), pet.do(hands.settle));
  }

  // Off its feet and into the hand.
  function lift() {
    clearTimeout(hand.timer);
    hand.does = 'hold';
    hands.loosen();
    pet.mood = 'fine';
    pet.night = false;
    holder.dataset.held = '';
    // By where the finger is by now, so that it comes to it and does not jump there.
    const [x, y] = handAt();
    pet.seize(...pet.dangle(() => (hand ? grasp() : last), [clamp(x, -60, 60), clamp(y, -80, 30)]));
  }
  // a skeleton held by a hoof leaves that leg in the hand.
  function unleg() {
    clearTimeout(hand.timer);
    const own = hand;
    const at = () => {
      const place = holder.getBoundingClientRect();
      return [own.x - place.left, place.top - own.y];
    };
    if (pet.pluck(hand.leg, at)) hand.does = 'leg';
    else lift();
  }
  let last = [0, 0]; // where the hand was as it let go

  function drag(e) {
    if (!hand || e.pointerId !== hand.id) return;
    Object.assign(hand, { x: e.clientX, y: e.clientY });
    note(e);
    if (hand.does === 'hold' || hand.does === 'leg') return;
    if (hand.does === 'lies') return void (leaves() && lift());
    // a stroke is leaned into, and played on its ribs.
    pet.touch = from(e);
    if (pet.bony && !hand.leg && !flicking(e.timeStamp)) pet.strums(...pet.touch);
    if (!under()) return release(e);
    if (leaves()) {
      if (!swipes(e.timeStamp)) hand.leg ? unleg() : lift();
    } else if (hand.does === 'stroke' ? !pet.busy : turns()) {
      // Asleep, it does not notice.
      if (pet.mood !== 'sleep') stroke();
    }
  }

  // How fast the hand is going, by its last tenth of a second.
  function speed(now) {
    const end = hand.seen.at(-1);
    // Held still before it let go, it only drops it.
    if (now - end.t > 90) return [0, 0];
    const start = hand.seen.find((s) => end.t - s.t < 90) || end;
    const time = Math.max(12, end.t - start.t) / 1000;
    const [vx, vy] = [(end.x - start.x) / time, (end.y - start.y) / time];
    const much = Math.min(1, HARDEST / (Math.hypot(vx, vy) || 1));
    return [vx * much, vy * much];
  }

  function release(e) {
    if (!hand || (e.pointerId !== undefined && e.pointerId !== hand.id)) return;
    clearTimeout(hand.timer);
    // Which way its skull is flicked is seen here, as a browser sends no click after a stroke of any length. What it holds
    // up is the coach's.
    const held = aimed?.coach && aimed.hit;
    const felt = e.type !== 'pointercancel' && under() && pet.mood !== 'sleep';
    const flick = felt && !held ? swipes(e.timeStamp) : 0;
    // It has come some way, and not back.
    const once = ['touch', 'store', 'lies'].includes(hand.does) && far() > STRAY && e.type !== 'pointercancel' && under() && !flick;
    // Let go beside it, or flung before it had left it: it was on its way with the hand.
    if (once && (beside(handAt()) > BESIDE || Math.hypot(...speed(e.timeStamp)) > QUICK)) lift();
    const { does } = hand;

    if (does === 'leg') {
      const [vx, vy] = speed(e.timeStamp);
      hand = null;
      spent = true;
      pet.unhand(vx, -vy);
      return;
    }
    if (does === 'lies') {
      hand = null;
      spent = true;
      // It rolls over now. One that got round by itself under the finger goes on home.
      if (pet.act?.act.back) pet.act.t = pet.act.act.d;
      else if (!pet.busy) homeward();
      return;
    }
    if (does === 'hold') {
      last = grasp();
      const [vx, vy] = speed(e.timeStamp);
      hand = null;
      spent = true;
      delete holder.dataset.held;
      // The page went from under it while it was held.
      if (hands.free) letFall(vx, -vy);
      return;
    }
    spent = does !== 'touch' || once || !!flick;
    hand = null;
    if (flick) pet.now(...pet.skullSpins(flick, 3.5), pet.do(hands.settle));
    // Stroked but one way.
    else if (once && felt && does === 'touch') pet.now(...pet.love(), pet.do(hands.settle));
    if (does === 'store' && under()) pet.now(...pet.release(pet.roomy ? 84 : 16), pet.do(hands.settle));
  }

  // ---- thrown

  // What it can come down on, as [the thing, its left, right and top]: figures, the bar, cards and rows, and last the
  // floor of the app. Only what is in sight, and nothing that lies under the small header.
  function ledges() {
    const outer = app.getBoundingClientRect();
    const page = budget.stack.at(-1)?.el || home;
    const under = page === home && !wide() && cap.classList.contains('tight') ? cap.getBoundingClientRect().bottom : outer.top;
    const found = [];
    const add = (el, inset = 0, down = 0) => {
      const { left, right, top, width } = el.getBoundingClientRect();
      if (!width || top + down < under + 24 || top + down > outer.bottom - 8) return;
      found.push([el, left - outer.left + inset, right - outer.left - inset, top - outer.top + down]);
    };
    if (page === home) {
      const figure = $('.num', hands.figure());
      // The digits are lower than the line they are on.
      if (figure) add(figure, 4, figure.getBoundingClientRect().height * 0.2);
      for (const el of $$('.foot:not([hidden]) .bar, .paper, .buy', home)) add(el, el.matches('.paper') ? 24 : 4);
    } else for (const el of $$('.gl-total, .gl-card, .ip-current, .sw-ledge', page)) add(el);
    found.push([null, 0, outer.width, outer.height - 4]);
    return found;
  }

  const stout = () => Math.max(0, pet.B.x);
  let stands = null; // the ledge it is on, while it is loose
  // Fat enough on the bar to sink it, as a step or a landing does.
  const heavy = () => pet.fat > 0.25 && !!stands[0]?.matches('.foot .bar');

  // In the hand it hangs well below the finger. Let go with a ledge across its body, it is drawn up onto that first and
  // does not fall through it; thrown, or below that, it goes as it goes.
  function letFall(vx, vy) {
    const high = Math.max(...ledges()
      .filter(([el, left, right]) => el && pet.x >= left && pet.x <= right)
      .map(([, , , top]) => hands.ground - top)
      .filter((top) => top > pet.h && top <= last[1] + 10));
    if (high === -Infinity || Math.hypot(vx, vy) > QUICK) return toss(vx, vy);
    const [h, up] = [pet.h, high + 3 - pet.h];
    const f = (u) => (pet.h = h + up * Math.sin((Math.PI / 2) * u));
    pet.seize({ d: 0.08 + up / 400, raw: true, f }, pet.do(() => toss(vx, Math.max(0, vy))));
  }

  function toss(vx, vy) {
    // The highest of what it has just come down through.
    const floor = (x, h, was) => {
      let best = null;
      for (const ledge of ledges()) {
        const [el, left, right, top] = ledge;
        const high = hands.ground - top;
        // Nothing falls through the floor of the app, wherever it was let go.
        if (high < h || (el && (x < left || x > right || high > was + 0.5))) continue;
        if (best === null || high > best) [best, stands] = [high, ledge];
      }
      return best;
    };
    // What it falls on gives way a little, by how hard it was hit.
    const hit = (fell) => {
      if (!hands.free || !heavy()) return give(stands[0], clamp(fell / 26, 1, 7) * (1 + stout() * 0.8));
      // It lies on the bar from here on, and sinks with it.
      hands.standOn(stands[0], stands[3]);
      pet.h = pet.under = 0;
      pet.trod(pet.fat * (2.5 + Math.min(4.5, fell * 0.05)), 480);
    };
    const then = (hard) => {
      if (!hands.free) return [];
      // A heavy one stood on the bar as it hit it: the height noted then is out of date once the bar moves.
      if (!heavy()) hands.standOn(stands[0], stands[3]);
      pet.h = pet.under = 0;
      const on = pet.do(homeward);
      // After a few bad falls it has learnt.
      if (hard > 0.9 && protect()) return [...pet.dazed(1), ...pet.change('helmet'), on];
      const hurt = pet.wears.hat === 'helmet' ? hard * 0.45 : hard;
      const well = hurt > 0.9 ? pet.dazed(Math.min(2, hurt)) : hurt > 0.45 ? pet.shakeOff() : [pet.wait(0.35, 'wow', [0, -2]), pet.plain()];
      return [...well, on];
    };
    pet.seize(...pet.thrown(vx, vy, { walls: [HALF + stout() * 9, app.clientWidth - HALF - stout() * 9], floor, hit, then }));
  }

  function give(el, deep) {
    el?.animate(
      [{ translate: '0 0' }, { translate: `0 ${deep}px`, offset: 0.25 }, { translate: `0 ${-deep * 0.3}px`, offset: 0.6 }, { translate: '0 0' }],
      { duration: 420, easing: 'ease-out' },
    );
  }

  // ---- and home again on its own feet: along what it stands on, down from its edge, or up from ledge to ledge

  // How far up it gets in one go, and how far it lets itself drop.
  const CLIMB = 132;
  const DROP = 250;

  // The next ledge on the way to a height: as far as it can get, or else the nearest that way.
  function nextLedge(y, goal) {
    const up = goal[3] < y;
    const between = [...ledges().filter(([, , , top]) => (up ? top < y - 2 && top > goal[3] + 2 : top > y + 2 && top < goal[3] - 2)), goal];
    const far = (ledge) => Math.abs(ledge[3] - y);
    // Two side by side: the one nearer to it.
    const beside = ([, left, right]) => Math.max(0, left - pet.x, pet.x - right);
    between.sort((a, b) => far(a) - far(b) || beside(b) - beside(a));
    return between.findLast((ledge) => far(ledge) <= (up ? CLIMB : DROP)) || between[0];
  }

  function homeward() {
    if (!hands.free || hand) return;
    const to = hands.aim();
    // What it belongs to is still being fetched.
    if (to === undefined) return void pet.next(pet.wait(0.3), pet.do(homeward));
    const y = hands.ground;
    // Nowhere to go, or scrolled out of sight: it turns up where it belongs.
    if (!to || y < 0 || y > app.clientHeight + 40) return hands.leave();
    const [near, far] = to.across;
    if (Math.abs(y - to.y) < 1.5 && pet.x > near - 12 && pet.x < far + 12) {
      hands.arrive(to);
      return pet.findHat();
    }

    const ledge = nextLedge(y, [to.host, near - HALF, far + HALF, to.y]);
    const [el, left, right, top] = ledge;
    const inside = (x, a, b, room) => (b - a < room * 2 ? (a + b) / 2 : clamp(x, a + room, b - room));
    const within = (x) => clamp(x, HALF, app.clientWidth - HALF);
    const [ownLeft, ownRight] = stands ? [stands[1], stands[2]] : [pet.x, pet.x];
    const goal = inside(to.x, left, right, 14);
    const dir = Math.sign(goal - pet.x) || 1;
    let off; // where it jumps from
    let x; // where it comes down
    if (top > y) {
      // Down, over the nearer edge of what it stands on, if that is not a long way off.
      const edge = pet.x - ownLeft < ownRight - pet.x ? ownLeft : ownRight;
      off = Math.abs(edge - pet.x) < 150 ? within(edge) : pet.x;
      x = inside(within(off + (edge === ownLeft ? -1 : 1) * 30), left, right, 14);
    } else {
      x = inside(within(pet.x + clamp(goal - pet.x, -64, 64)), left, right, 14);
      off = clamp(x - dir * 26, Math.min(ownLeft + 8, pet.x), Math.max(ownRight - 8, pet.x));
    }
    const offset = el ? top - topOf(el) : 0;
    const jump = () => {
      if (!hands.free) return;
      // It may have been scrolled along since.
      hands.standOn(el, el?.isConnected ? topOf(el) + offset : top);
      stands = ledge;
      const from = pet.h;
      const landed = pet.do(() => {
        pet.under = 0;
        if (el !== to.host) give(el, 3);
      });
      const leaps = from < -52 ? pet.clamber(x - pet.x, from) : pet.leap(x - pet.x, Math.max(from, 0) + 13, from);
      pet.next(...leaps, landed, pet.wait(0.1), pet.do(homeward));
    };
    pet.next(...pet.go(off), pet.wait(0.12, null, [dir * 2, top > y ? 3 : -4]), pet.do(jump));
  }
  const topOf = (el) => el.getBoundingClientRect().top - app.getBoundingClientRect().top;

  // ---- what it dresses up in

  let falls = []; // when it last fell badly

  // Whether this bad fall is one too many: from then on it wears a helmet for a while.
  function protect() {
    const now = performance.now();
    falls = [...falls.filter((t) => now - t < 45_000), now];
    if (falls.length < 3 || pet.wears.hat === 'helmet') return false;
    falls = [];
    hands.dressUp('helmet', 90);
    return true;
  }

  const { COSTUMES } = PiggyClothes;
  let worn = Math.floor(Math.random() * COSTUMES.length);
  function costume() {
    const name = COSTUMES[worn++ % COSTUMES.length];
    hands.dressUp(name, 75);
    return pet.change(name);
  }

  // Whether a finger or a mouse that came down on it is its own. With less motion any is, and moves nothing.
  Object.defineProperty(hands, 'taken', { get: () => !!hand || calm() });
  holder.addEventListener('pointerdown', (e) => safe(() => press(e)));
  addEventListener('pointermove', (e) => safe(() => drag(e)));
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, (e) => safe(() => release(e)));
  holder.addEventListener('click', (e) => {
    e.stopPropagation();
    hands.stir();
    if (spent) return void (spent = false);
    safe(() => tap(e));
    aimed = null;
  });
  // A long touch asks for a menu.
  holder.addEventListener('contextmenu', (e) => e.preventDefault());
  // A browser may lose the pointer of what is moved about the page, but not its touch.
  const asPointer = (e) => {
    const [one] = e.changedTouches;
    return { clientX: one.clientX, clientY: one.clientY, timeStamp: e.timeStamp, pointerId: hand?.id };
  };
  pet.box.addEventListener(
    'touchmove',
    (e) => {
      if (hand?.does !== 'hold') return;
      if (e.cancelable) e.preventDefault();
      safe(() => drag(asPointer(e)));
    },
    { passive: false },
  );
  for (const type of ['touchend', 'touchcancel']) {
    pet.box.addEventListener(type, (e) => hand?.does === 'hold' && safe(() => release(asPointer(e))));
  }

  // ---- led about: it runs along the bar after a finger held on the coloured part, or a mouse that lingers near it

  let lead = null; // where it is led to, on the screen, while something leads it
  let finger = null; // one that has come down there, and what it may become
  let lingers = 0;
  let bored = false; // the mouse stood still too long: it has to go away first

  // On the blue, and not on anything there that does something itself. A thing of a pile counts for a finger held
  // there, but not for a tap.
  const onBlue = (e) => e.target.closest?.('.hero, .cap') && !e.target.closest('button, a, input, .pet, .notice, .menu');

  // It stands on the bar and is awake: not in a hand, nor on its way home.
  const playful = () => !calm() && hands.place === 'bar' && !hands.free && pet.mood !== 'sleep';

  function follow(e, by) {
    if (!playful() || hand) return false;
    lead = { x: e.clientX, y: e.clientY, by, since: performance.now() };
    const goal = () => {
      if (!lead) return null;
      const own = holder.getBoundingClientRect();
      return [lead.x - own.left, own.top - lead.y];
    };
    let caught = 0;
    const got = () => {
      const side = caught++ % 2 ? 1 : -1;
      pet.heart(side * 9);
      if (caught % 3 === 1 && !pet.weary()) pet.burst(BITS.sparkle, 5, 62, { y: -40, life: 0.5 });
    };
    pet.now(
      pet.wait(0.16, 'wow'),
      ...pet.pursue(goal, pet.range, { reach: 66, got }),
      pet.do(() => pet.weary() || (pet.face = 'happy')),
      pet.wait(0.4, undefined, [0, 0]),
      pet.do(hands.settle),
    );
    return true;
  }

  // That finger leads it no more, however it came to an end.
  function unlead() {
    clearTimeout(finger?.timer);
    if (finger?.leads) {
      lead = null;
      budget.piggy.led = false;
    }
    finger = null;
  }

  home.addEventListener('pointerdown', (e) => {
    // Another finger beside the first changes nothing.
    if (!e.isPrimary) return;
    unlead();
    // On another view than the budget's the bar is the view's own to press.
    if (e.button || !onBlue(e) || (budget.deck?.away && e.target.closest('.bar'))) return;
    finger = { id: e.pointerId, x: e.clientX, y: e.clientY, t: e.timeStamp, onThing: !!budget.piggy.thingAt?.(e) };
    // With less motion it is tapped and fed, but not led about.
    if (calm()) return;
    finger.timer = setTimeout(() => safe(() => {
      if (finger && !finger.gone) budget.piggy.led = finger.leads = follow(finger.at || e, 'finger');
    }), 300);
  });
  addEventListener('pointermove', (e) => {
    if (finger?.id === e.pointerId) {
      if (finger.leads && lead) Object.assign(lead, { x: e.clientX, y: e.clientY });
      else if (Math.hypot(e.clientX - finger.x, e.clientY - finger.y) > 7) {
        finger.gone = true;
        clearTimeout(finger.timer);
      } else finger.at = e;
    }
    if (e.pointerType === 'mouse' && !e.buttons) safe(() => hover(e));
  });

  function hover(e) {
    const bar = hands.place === 'bar' && $('.foot .bar', home)?.getBoundingClientRect();
    const room = lead ? 40 : 0;
    const near =
      bar && e.clientX > bar.left - room && e.clientX < bar.right + room && e.clientY > bar.top - 80 - room && e.clientY < bar.bottom + 14 + room;
    clearTimeout(lingers);
    if (!near) {
      bored = false;
      if (lead?.by === 'mouse') lead = null;
      return;
    }
    if (lead?.by === 'mouse') {
      Object.assign(lead, { x: e.clientX, y: e.clientY });
      // A mouse left lying there is no fun for long.
      lingers = setTimeout(() => {
        lead = null;
        bored = true;
      }, 2600);
    } else if (!bored && !pet.busy && Math.abs(from(e)[0]) > 34) {
      lingers = setTimeout(() => safe(() => follow(e, 'mouse')), 420);
    }
  }

  let dropped = null; // the last tap on the blue: two of them drop something to eat
  let alone = 0; // until the first of them is known to be the only one
  function letGo(e) {
    if (finger?.id !== e.pointerId) return;
    const was = finger;
    unlead();
    if (was.leads || was.onThing) return;
    if (was.gone || e.type === 'pointercancel' || e.timeStamp - was.t > 300) return void (dropped = null);
    const twice = dropped && e.timeStamp - dropped.t < 340 && Math.hypot(e.clientX - dropped.x, e.clientY - dropped.y) < 40;
    dropped = twice ? null : { x: e.clientX, y: e.clientY, t: e.timeStamp };
    clearTimeout(alone);
    if (twice) feed(e);
    else if (figureAt(e)) knock(e);
    else alone = setTimeout(() => safe(() => budget.piggy.blue()), 340);
  }
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, (e) => safe(() => letGo(e)));

  // The balance, where that point is on it.
  function figureAt(e) {
    const figure = $('.num', hands.figure());
    const box = figure?.getBoundingClientRect();
    return box && e.clientX >= box.left - 8 && e.clientX <= box.right + 8 && e.clientY >= box.top && e.clientY <= box.bottom ? figure : null;
  }

  // The balance is tapped: it runs up under it and knocks it with its head, and something to eat falls out.
  function knock(e) {
    const figure = playful() && figureAt(e);
    if (!figure) return;
    const box = figure.getBoundingClientRect();
    const own = holder.getBoundingClientRect();
    const x = clamp(e.clientX - own.left, HALF, Math.max(HALF, box.right - own.left - 12));
    // From the top of its head to the foot of the digits.
    const high = own.top - (box.bottom - box.height * 0.2) - 44;
    const reaches = high > 4 && high < 90;
    const hit = () => {
      if (!reaches || !figure.isConnected) return;
      give(figure, -9);
      feedAt(pet.x + (pet.x > pet.range[1] - 60 ? -34 : 34), high + 44);
    };
    pet.now(pet.wait(0.22, 'wow', [0, -4]), ...pet.go(x), ...pet.bump(reaches ? high : 40, hit), pet.do(hands.settle));
  }

  // ---- fed

  let food = [];
  let eaten = 0; // in this one meal
  function feed(e) {
    if (calm()) return fedStill();
    const own = holder.getBoundingClientRect();
    feedAt(e.clientX - own.left, Math.max(30, own.top - e.clientY));
  }
  // With less motion nothing falls: the food is simply gone, and it looks fed for a while.
  let content = 0;
  function fedStill() {
    if (budget.piggy.at !== 'bar' || hands.free) return;
    hands.stir();
    clearTimeout(content);
    Object.assign(pet, { face: 'happy', meal: 0.24 });
    pet.wake();
    content = setTimeout(() => safe(() => {
      pet.meal = 0;
      hands.settle();
      pet.wake();
    }), 9000);
  }
  // Something falls from that height, by where it is along the bar.
  function feedAt(at, high) {
    // What it left behind as it went somewhere else is not there any more.
    food = food.filter(({ bit }) => bit.el.isConnected);
    if (hands.place !== 'bar' || hands.free || food.length > 5) return;
    const what = PiggyClothes.isEaster(new Date()) ? 'egg' : 'acorn';
    const bit = pet.bit(BITS[what], {
      x: clamp(at, ...pet.range) - pet.x, y: -high, ground: true, rest: -6, bounce: 0.42, g: 1500,
      r: 14, life: 14, pop: true, s0: 1.15, s1: 1.15, done: () => (food = food.filter((one) => one.bit !== bit)),
    });
    if (!bit) return;
    food.push({ bit, what });
    if (food.length === 1 || !eating()) eat();
  }

  let meal = null; // the act that ends it
  const eating = () => !!meal && (pet.act?.act === meal || pet.queue.includes(meal));
  function eat() {
    eaten = 0;
    const serve = () => {
      const [next] = food;
      if (!next) return;
      const { bit, what } = next;
      // The nearest side of it, where it is reached with its snout.
      pet.next(
        ...pet.rushes(bit.x), // rushes is go for all but a starving one
        pet.do(() => bit.gone || pet.end(bit)),
        ...pet.munch(what),
        ...(++eaten % 5 ? [] : pet.burp()),
        pet.do(serve),
      );
    };
    meal = pet.do(hands.settle);
    if (pet.mood === 'sleep') pet.now(...hands.rouse(), pet.do(serve), meal);
    else pet.now(pet.wait(0.32, 'star', [0, -4]), pet.wait(0.05, 'star', [0, 0]), pet.do(serve), meal);
  }

  // ---- keys: it knows a word and an old secret

  const SECRET = ['ArrowUp', 'ArrowUp', 'ArrowDown', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'ArrowLeft', 'ArrowRight', 'b', 'a'];
  let keys = [];
  addEventListener('keydown', (e) => safe(() => {
    if (e.repeat || e.ctrlKey || e.metaKey || e.altKey || !budget.sheet.hidden) return;
    if (budget.stack.length || e.target.closest?.('input, textarea, select, [contenteditable]')) return;
    keys = [...keys.slice(-9), e.key.length === 1 ? e.key.toLowerCase() : e.key];
    const typed = (word) => word.every((key, i) => key === keys[keys.length - word.length + i]);
    if (!playful()) return;
    if (typed(SECRET)) return void pet.now(...pet.rain(), pet.do(hands.settle));
    if (typed([...'oink'])) return void pet.now(...pet.oink(), pet.do(hands.settle));
  }));

  // ---- a mouse near it: it is watched, and stroked without being pressed

  let stroked = 0;
  let lastX = null;
  let gaze = 0;
  addEventListener('pointermove', (e) => {
    if (e.pointerType !== 'mouse' || e.buttons || lead || calm() || !hands.place || pet.mood !== 'fine') return;
    const [dx, y] = from(e);
    const dy = y + 24;
    const far = Math.hypot(dx, dy) || 1;
    if (far < 26) {
      stroked += Math.abs(e.clientX - (lastX ?? e.clientX));
      if (stroked > 90 && !pet.busy && hands.place !== 'sheet') {
        stroked = 0;
        hands.stir();
        pet.now(...pet.love(), pet.do(hands.settle));
      }
    } else stroked = 0;
    lastX = e.clientX;
    clearTimeout(gaze);
    if (pet.busy || hands.place === 'sheet') return;
    const turn = Math.min(3.5, far / 14) / far;
    pet.lookAt = far < 170 ? [dx * turn, dy * turn] : [0, 0];
    pet.wake();
    gaze = setTimeout(() => {
      if (!pet.busy) pet.lookAt = hands.gazeAtRest();
    }, 1500);
  });

  // ---- the page rushing by: a wind in its ears, which lifts its hat if it is strong

  let rushed = [0, 0]; // where the page was, and when
  home.addEventListener('scroll', (e) => {
    const [top, then] = rushed;
    rushed = [home.scrollTop, e.timeStamp];
    const wind = (home.scrollTop - top) / Math.max(16, e.timeStamp - then);
    // Slower than half a pixel a millisecond is no wind, and neither is a jump to another place.
    if (Math.abs(wind) < 0.5 || e.timeStamp - then > 120 || !hands.place || calm()) return;
    const blows = clamp(wind, -4, 4);
    pet.EV.v += blows * 26;
    pet.W.v += blows * 34;
    if (blows > 2.4) pet.tip(blows * 24);
    pet.wake();
  }, { passive: true });
}
