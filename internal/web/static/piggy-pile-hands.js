'use strict';
// The heap under a hand: a thing in it is picked up as the piggy is, put to it, let fall, or flicked away. What a finger
// does today is as it was: a thing is only taken once the finger has moved, so that held still or tapped twice there, it
// is the bar that is touched.
{
  const { calm } = kit;
  const { app } = budget;
  const { pet, hands } = budget.piggy;
  const { Heap, FOOD, DRINKS } = PiggyPiles;
  const clamp = Piggy.clamp;
  const AWAY = 650; // pixels a second: faster than that, it is flicked away
  const HARDEST = 1700;
  let hand = null;
  let frame = 0;

  const able = () => hands.under === 'bar' && !hands.free && pet.mood !== 'sleep';
  // While a thing is in the hand, nothing else begins to lead the piggy about.
  function letGo() {
    hand = null;
    budget.piggy.carrying = false;
  }

  function press(e) {
    const thing = e.target.closest?.('.thing')?.thing;
    if (!thing || e.button || !e.isPrimary || hand || calm() || thing.slot !== undefined || thing.flung) return;
    hand = { id: e.pointerId, thing, x: e.clientX, y: e.clientY, x0: e.clientX, y0: e.clientY, touch: e.pointerType === 'touch', seen: [], vx: 0 };
    note(e);
  }
  function note(e) {
    hand.seen.push({ x: e.clientX, y: e.clientY, t: e.timeStamp });
    if (hand.seen.length > 12) hand.seen.shift();
  }

  function take() {
    const { thing } = hand;
    Heap.mount();
    hand.on = true;
    budget.piggy.carrying = true;
    thing.held = true;
    thing.awake = false;
    Object.assign(thing, { front: 0, vx: 0, vy: 0, va: 0 });
    Heap.unprop(thing);
    Heap.into(thing, 'loose');
    thing.el.dataset.held = '';
    // Moved to another layer, it would lose the finger that moves it.
    try {
      app.setPointerCapture(hand.id);
    } catch {
      // That finger has already gone.
    }
    hands.stir();
    frame ||= requestAnimationFrame(carry);
  }

  function drag(e) {
    if (e.pointerId !== hand?.id) return;
    // The finger was held still first: it leads the piggy, and takes nothing.
    if (!hand.on && budget.piggy.led) return void letGo();
    Object.assign(hand, { x: e.clientX, y: e.clientY });
    note(e);
    if (!hand.on && Math.hypot(hand.x - hand.x0, hand.y - hand.y0) > 6) take();
  }

  // It hangs after the hand a little, and leans as it is moved.
  function carry() {
    frame = 0;
    if (!hand?.on) return;
    const { thing, touch } = hand;
    const [x, y] = Heap.at(hand.x, hand.y);
    const goal = [x, y + (touch ? 24 : 0)];
    const dx = goal[0] - thing.x;
    thing.x += dx * 0.55;
    thing.y += (goal[1] - thing.y) * 0.55;
    hand.vx += (dx - hand.vx) * 0.3;
    thing.a += (clamp(hand.vx * 2.4, -42, 42) + Math.round(thing.a / 360) * 360 - thing.a) * 0.25;
    thing.size += (1.22 - thing.size) * 0.25;
    Heap.draw(thing);
    if (able()) watch(thing);
    frame = requestAnimationFrame(carry);
  }

  // How far a thing is from its snout.
  function near(thing) {
    const [x, y] = Heap.where(pet);
    return [thing.x - x, thing.y - y - 4];
  }

  function watch(thing) {
    const [dx, dy] = near(thing);
    const far = Math.hypot(dx, dy);
    if (Math.abs(dx) < 19 && dy < 28 && dy > -22 && Math.hypot(...speed(performance.now())) < 620) return give(thing);
    if (pet.busy && !pet.idling) return;
    if (pet.idling && far < 120) pet.now(pet.plain());
    const much = Math.min(1, 14 / (far || 1)) * 0.27;
    pet.lookAt = [clamp(dx * much, -3.8, 3.8), clamp(-dy * much, -4, 3.5)];
    pet.fidget = Math.max(pet.fidget, 2);
    const wants = thing.name in FOOD || thing.name in DRINKS;
    // The nearer it comes, the wider it opens, up on its toes.
    const eager = clamp((95 - far) / 60, 0, 1);
    pet.face = eager > 0 && pet.loll < 0.5 ? (wants ? (eager > 0.55 ? 'star' : 'happy') : eager > 0.55 ? 'wow' : 'open') : null;
    pet.pose.sq = 0.07 * eager;
    pet.pose.nod = -3 * eager * clamp(dy / 20, -0.4, 1);
    pet.pose.roll = clamp(dx / 10, -6, 6) * eager;
    pet.wake();
  }

  function calmDown() {
    if (pet.busy) return;
    pet.rest();
    pet.face = null;
    pet.lookAt = [0, 0];
    pet.wake();
  }

  // Put to it, it is its own.
  function give(thing) {
    const { name } = thing;
    delete thing.el.dataset.held;
    letGo();
    Heap.lose(thing);
    pet.hand = pet.x > Heap.width / 2 ? 1 : -1;
    pet.now(...pet.gets(name), pet.do(hands.settle));
  }

  function speed(now) {
    const end = hand.seen.at(-1);
    if (now - end.t > 90) return [0, 0];
    const start = hand.seen.find((one) => end.t - one.t < 90) || end;
    const time = Math.max(12, end.t - start.t) / 1000;
    const [vx, vy] = [(end.x - start.x) / time, (start.y - end.y) / time];
    const much = Math.min(1, HARDEST / (Math.hypot(vx, vy) || 1));
    return [vx * much, vy * much];
  }

  function release(e) {
    if (e.pointerId !== hand?.id) return;
    const { thing, on } = hand;
    if (!on) return void letGo();
    const [vx, vy] = e.type === 'pointercancel' ? [0, 0] : speed(e.timeStamp);
    const fast = Math.hypot(vx, vy);
    letGo();
    delete thing.el.dataset.held;
    thing.held = false;
    thing.size = 1;
    const fun = able();
    const plays = ['ball', 'biscuit', 'mouse', 'yarn'].includes(thing.name);
    if (fast > AWAY && !plays) {
      Object.assign(thing, { flung: true });
      Heap.stir(thing, vx, vy, vx * 1.3);
      Object.assign(thing, { vx, vy });
      if (fun) looksAfter(thing);
      return;
    }
    // Let go under the bar, it hops back up onto it, clear of the piggy.
    const low = Math.min(0, thing.y - thing.h);
    const hop = low < 0 ? Math.sqrt(2 * 1750 * (34 - low)) : 0;
    Heap.stir(thing);
    Object.assign(thing, { vx: clamp(vx, -640, 640) * (plays ? 0.8 : 0.6), vy: hop || clamp(vy, -400, 540), va: clamp(vx * 1.2, -700, 700) });
    if (!fun) return;
    if (plays && fast > 190) pet.now(...pet.fetches(thing), pet.do(hands.settle));
    else calmDown();
  }

  // Off it goes, and it looks where. Something to eat is mourned; the last of the heap is waved off.
  function looksAfter(thing) {
    const eats = thing.name in FOOD;
    const way = Math.sign(thing.vx) || 1;
    const looks = pet.act_(0.55, 'wow', () => {
      if (!thing.gone) pet.lookAt = [clamp((thing.x - pet.x) / 14, -3.8, 3.8), clamp(-(thing.y - 24) / 14, -4, 3.5)];
      pet.head = way * 0.7;
    });
    const last = Heap.things.length < 2;
    pet.now(looks, ...(last ? [...pet.cheer(2, 12), pet.wait(0.5, 'happy')] : eats ? [pet.wait(0.75, 'plead', [way * 2, 0])] : [pet.wait(0.4, 'happy', [0, 0])]), pet.do(hands.settle));
  }

  const safe = (work) => (e) => {
    try {
      work(e);
    } catch (error) {
      console.error(error);
    }
  };
  app.addEventListener('pointerdown', safe(press));
  addEventListener('pointermove', safe(drag));
  // Nor does the page scroll with a finger that came down on a thing, which only touch events can stop.
  app.addEventListener('touchmove', (e) => hand && e.cancelable && e.preventDefault(), { passive: false });
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, safe(release));
}
