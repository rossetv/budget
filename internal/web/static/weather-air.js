'use strict';
// The weather there is, which all places that show it share: its kind, how deep it lies, the one clock it moves by, and
// all that falls, by where it is in the app's box. A place is a window onto it, and draws what of it is in there.
{
  const { $, calm } = kit;
  const { app, home } = budget;
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const rand = (a, b) => a + Math.random() * (b - a);
  // The same picture every time, for what stands still.
  const seeded = (seed) => () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;

  // Seconds that it plays as the page opens.
  const PLAYS = { snow: 9, rain: 7, sun: 6, cloud: 8, leaves: 8, fog: 9, thunder: 12 };
  const OPENS = 4; // seconds of full motion as a screen opens
  const EASE = 2.5; // seconds from full motion to gentle
  const RISE = 0.35; // and back
  // What goes on for as long as it is seen: so many frames a second, that many made a second, and how fast it all goes,
  // of what it does in full. Rain keeps its speed, since slowed it looks like slow motion.
  const GENTLE = { frames: 30, rate: { snow: 5, rain: 48, thunder: 60, leaves: 1.6 }, snow: 0.6, wind: 0.5, turn: 0.4, drift: 0.45, glint: 0.4, sway: 0.5, light: [20, 35] };
  // Seconds between the lights of a storm in full motion, and to the first of them once it plays.
  const FULL_LIGHT = [4, 6];
  const FIRST_LIGHT = 1.5;
  const WAIT = 20; // milliseconds of rest before a gentle frame is asked for
  // What falls stays, and heaps up. How much there is of it, 0 to 1, goes by how long the weather has lasted as the page
  // opens; each time it plays, there is a little more.
  const GROWS = 0.009; // a second
  const MELTS = 8; // seconds, for all of it
  const PATIENCE = 60; // seconds that the sun leaves it be for a show still to come
  const SLANT = 0.22; // how far rain goes to the left for each pixel down
  // A light swells and sinks.
  const SWELLS = 0.5;
  const SINKS = 1.3;
  const APART = 3200; // milliseconds from the start of one to the start of the next

  const rainy = () => air.kind === 'rain' || air.kind === 'thunder';
  // Under a dry sky there lies what the last weather left.
  const dry = () => air.kind === 'sun' || air.kind === 'cloud';
  // A wind that would take leaves along, where there are none to take.
  const windy = () => dry() && !!air.scene.windy;
  const lying = () => (dry() ? air.wet?.kind : rainy() ? 'rain' : air.kind);
  const thick = () => 0.62 + 0.38 * air.level;
  const falling = () => air.power > 0.3;
  // A value of full motion, eased to that of gentle motion.
  const eased = (full, gentle) => full + (gentle - full) * air.eased;
  // What fills and sinks does so ten times more slowly in gentle motion.
  const slow = () => eased(1, 0.1);

  // ---- what falls

  // It falls over the whole of the app's box, and as thick as it does above the home's bar, which is `over` wide and deep.
  let box = { W: 390, H: 844 };
  let over = { W: 390, H: 320 };
  let angle;
  function measure() {
    const [was, stood] = [box, angle];
    box = { W: app.clientWidth, H: app.clientHeight };
    angle = screen.orientation?.angle;
    // On a screen that is turned, or quite another width, what is in the air is spread over all of it, or the new part
    // would be bare for as long as a flake takes to come down. A window that is dragged leaves it where it is.
    if (box.W && was.W && (angle !== stood || Math.max(box.W / was.W, was.W / box.W) > 1.25)) {
      for (const b of air.falls) {
        b.x *= box.W / was.W;
        b.y *= box.H / was.H;
      }
    }
    const [hero, bar] = [$('.hero', home), $('.foot .bar', home)];
    if (bar?.clientWidth) over = { W: hero.clientWidth, H: bar.getBoundingClientRect().top - hero.getBoundingClientRect().top };
  }

  const MAKES = {
    snow(high) {
      const z = Math.random() ** 1.5;
      return { t: 'flake', x: rand(-20, box.W + 20), y: high ?? -8, z, vy: 20 + z * 42, k: 0.28 + z * 0.62, a: 0.6 + z * 0.4, sway: rand(5, 15), p: rand(0, TAU), big: z > 0.62 && Math.random() < 0.6, r: rand(0, 6), vr: rand(-0.8, 0.8), px: 0 };
    },
    rain() {
      const z = Math.random();
      return { t: 'rain', x: rand(-10, box.W + SLANT * (box.H + 20)), y: -20, z, vy: 430 + z * 240, l: 9 + z * 11, a: 0.3 + z * 0.4 };
    },
    // Blown in at the side of a sky in sight, or off the tree that stands in it.
    leaves() {
      const skies = [...air.places].filter((place) => place.seen()).map((place) => place.sky);
      const { x, y, W, barY, sort } = skies[Math.floor(Math.random() * skies.length)];
      const tree = barY > 150 && Math.random() < 0.45;
      // In the low bar they start near its top.
      const [top, bottom] = sort === 'band' ? [4, 34] : [Math.min(40, barY / 4), Math.max(barY - 40, barY / 2)];
      const z = Math.random();
      const { side } = air;
      return {
        t: 'leaf', x: x + (tree ? W - rand(20, 100) : side > 0 ? -12 : W + 12), y: y + (tree ? rand(96, 150) : rand(top, bottom)), z, vx: side * (tree ? rand(-30, 50) : rand(80, 190)), vy: rand(4, 40),
        k: 0.6 + z * 0.45, r: rand(0, 6), vr: rand(-4, 4), p: rand(0, TAU), s: Math.floor(rand(0, 15)), a: 1,
      };
    },
  };
  MAKES.thunder = MAKES.rain;
  // How many a second, and how many there may be, over a box as wide and deep as the home's sky.
  const RATE = { snow: 24, rain: 95, leaves: 7, thunder: 120 };
  // Where nothing but low bars is in sight there is room for fewer: of those, what each of them shows.
  const IN_A_BAR = { snow: 14 / 24, rain: 57 / 95, thunder: 72 / 120, leaves: 4 / 7 };
  const MOST = 220;
  const wider = () => {
    if (rainy()) return (box.W + SLANT * (box.H + 20) + 10) / (over.W + 80);
    return air.kind === 'leaves' ? 1 : (box.W + 40) / (over.W + 40);
  };
  const deeper = () => Math.max(1, box.H / over.H);

  // One that is gone for good has a wind of its own, does not come down again, and thins out on its way.
  function flutter(b, dt) {
    const wind = b.gone ?? (b.kicked ? 0 : 95 * air.side * air.power * eased(1, GENTLE.wind) * (0.7 + 0.5 * Math.sin(air.time * 1.7 + b.z * 3)));
    if (b.gone) b.a -= dt * 0.6;
    b.vx += (wind - b.vx) * dt * (b.kicked ? 1.7 : 1.1);
    b.vy += ((b.gone ? -25 : 38) + 20 * Math.sin(b.p * 0.7) - b.vy) * dt * (b.vy < 0 ? 3.2 : 1.8);
    b.p += dt * 3.4;
    b.r += b.vr * dt * 0.5;
    b.x += b.vx * dt;
    b.y += b.vy * dt;
  }

  function move(b, dt) {
    if (b.t === 'flake') {
      const pace = dt * air.power * eased(1, GENTLE.snow);
      b.p += pace * 1.3;
      b.px *= 1 - Math.min(1, dt * 2);
      b.x += (Math.cos(b.p) * b.sway + 7 * Math.sin(air.time * 0.5) + b.px) * pace;
      b.y += b.vy * pace;
      b.r += b.vr * pace;
      return b.y < box.H + 8;
    }
    if (b.t === 'rain') {
      b.y += b.vy * dt;
      b.x -= b.vy * SLANT * dt;
      return b.y - b.l < box.H;
    }
    flutter(b, dt);
    return b.x > -30 && b.x < box.W + 30 && b.y < box.H + 12;
  }

  // ---- its clock: it runs for as long as some place is in sight, in full motion and then in gentle

  let owed = 0;
  let thaw = 0; // how far down it is going
  let told = 0; // the level those who listen know
  const ears = [];
  function tell() {
    told = air.level;
    for (const fn of ears) fn();
  }

  // It lies deeper by the second, up to what the weather there is gives, or, in the sun, less so.
  function deepen(dt) {
    const { kind, wet, power } = air;
    if (kind === 'sun') {
      if (air.night || !wet || air.level <= thaw || !(power > 0)) return;
      // Its show is to melt it. One that does not come, as with the piggy elsewhere, is not waited for without end.
      if (air.waits > 0) return void (air.waits = Math.max(0, air.waits - dt));
      air.level = Math.max(thaw, air.level - (dt * power * Math.max(0.3, wet.level)) / MELTS);
      if (air.level < 0.03) air.level = 0;
    } else if (kind === 'fog' ? power > 0 : MAKES[kind] && falling()) {
      const most = air.scene.level || 0;
      const by = dt * GROWS * power * slow();
      air.level = air.level < most ? Math.min(most, air.level + by) : Math.max(most, air.level - by);
    }
    if (Math.abs(air.level - told) > 0.004) tell();
  }

  let progress = 1; // of the way from full motion to gentle
  let light = 0; // seconds to the next one that comes by itself
  let fresh = false; // the storm has not had one yet
  function step(dt, shown) {
    const full = air.left > 0;
    air.time += dt;
    air.left = Math.max(0, air.left - dt);
    progress = clamp(progress + (air.left > 0 ? -dt / RISE : dt / EASE), 0, 1);
    air.eased = progress * progress * (3 - 2 * progress);
    if (full && !air.left) {
      for (const place of air.places) place.settles?.();
      light = rand(...GENTLE.light);
    }
    air.power = Math.min(1, air.power + dt / RISE);
    air.turned += dt * 0.16 * air.power * eased(1, GENTLE.turn);
    air.glint += dt * eased(1, GENTLE.glint);
    air.sway += dt * air.power * eased(1, GENTLE.sway);
    if (air.kind === 'fog') air.drift += dt * air.power * eased(1, GENTLE.drift);
    if (air.flash !== null && (air.flash += dt) > SWELLS + SINKS) air.flash = null;
    if (air.shot !== null && (air.shot += dt) > 1.1) air.shot = null;
    if (air.kind === 'thunder' && (light -= dt) <= 0) {
      flicker();
      fresh = false;
      light = rand(...(air.eased < 1 ? FULL_LIGHT : GENTLE.light));
    }
    const make = MAKES[air.kind];
    if (make) {
      const share = shown.every(([place]) => place.sky.sort === 'band') ? IN_A_BAR[air.kind] : 1;
      owed += dt * eased(RATE[air.kind], GENTLE.rate[air.kind]) * share * air.power * wider();
      for (; owed > 1; owed--) if (air.falls.length < MOST * wider() * deeper()) air.falls.push(make());
    }
    air.falls = air.falls.filter((b) => move(b, dt));
    deepen(dt);
  }

  let frame = 0;
  let timer = 0;
  let last = null;
  let held = false;
  let taking = false; // while one is taken, which books the next itself
  const inSight = () => [...air.places].map((place) => [place, place.seen()]).filter(([, seen]) => seen);
  const booked = () => !!(frame || timer);
  const gentle = () => !air.left && progress === 1;
  const ask = () => (frame = requestAnimationFrame(tick));
  // Asking for every frame and passing over half of them costs much even when nothing is drawn: a gentle one is waited for.
  function book() {
    if (held) frame = -1;
    else if (!gentle()) ask();
    else {
      timer = setTimeout(() => {
        timer = 0;
        ask();
      }, WAIT);
    }
  }
  function halt() {
    cancelAnimationFrame(frame);
    clearTimeout(timer);
    frame = timer = 0;
  }
  function go() {
    if (taking || booked() || document.hidden || !inSight().length) return;
    last = null;
    book();
  }
  function take(dt) {
    const shown = inSight();
    // What hangs in the air stays there, and goes on from there.
    if (!shown.length) return;
    taking = true;
    const moves = !calm();
    if (moves) step(dt, shown);
    air.frames++;
    for (const [place, seen] of shown) {
      if (moves) place.step(dt);
      place.draw(seen);
      place.draws = (place.draws || 0) + 1;
    }
    taking = false;
    if (!moves) rest();
    else if (air.kind) book();
  }
  function tick(now) {
    frame = 0;
    const dt = last === null ? 1 / 60 : (now - last) / 1000;
    // Not yet: on a screen that is faster than most, and before a gentle frame is due.
    if (last !== null && dt < (gentle() ? 0.03 : 0.0125)) return void ask();
    last = now;
    take(Math.min(dt, 0.05));
  }
  function rest() {
    air.left = air.power = 0;
    air.flash = air.shot = null;
    [progress, air.eased] = [1, 1];
    air.falls = air.falls.filter((b) => b.t === 'flake');
    for (const place of air.places) place.rest?.();
  }
  document.addEventListener('visibilitychange', () => (document.hidden ? halt() : go()));
  // A scroll may bring a place into sight, once those who listen to it have done their part.
  app.addEventListener('scroll', () => booked() || setTimeout(go), { capture: true, passive: true });
  // So may the receipt photo, as it closes.
  new MutationObserver(go).observe(budget.sheet, { subtree: true, childList: true, attributeFilter: ['inert'] });
  matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change', () => {
    if (calm()) air.waits = 0; // no show comes now
    go();
  });
  addEventListener('resize', measure);
  // What a page uncovers as it slides may have stood still.
  budget.pageMoves?.on((what) => what !== 'opened' && go());

  // By hand, for the checks: no frame comes by itself, and those of some seconds are taken at once.
  function hold(on = true) {
    held = on;
    if (!booked()) return;
    halt();
    last = null;
    book();
  }
  // How often each place drew in that time.
  function run(seconds) {
    const before = [...air.places].map((place) => [place, place.draws || 0]);
    for (let left = seconds; left > 1e-6 && booked(); ) {
      const dt = air.left > 0 || progress < 1 ? 1 / 60 : 1 / GENTLE.frames;
      frame = 0;
      take(dt);
      left -= dt;
    }
    return Object.fromEntries(before.map(([place, draws]) => [place.name, (place.draws || 0) - draws]));
  }

  function start(seconds) {
    if (calm()) return;
    if (!air.left) light = Math.min(light, fresh ? FIRST_LIGHT : rand(...FULL_LIGHT));
    air.left = Math.max(air.left, seconds);
    if (timer) {
      clearTimeout(timer);
      timer = 0;
      ask();
    }
    go();
  }

  // Lightning is never quick, never bright, and never twice within three seconds, whoever asks for it: by the clock on
  // the wall, and by the weather's own, which in real time never runs ahead of that.
  let [flashed, flashedAt] = [-1e9, -1e9];
  function flicker() {
    if (calm() || air.kind !== 'thunder' || (performance.now() - flashed < APART && air.time - flashedAt < APART / 1000)) return false;
    [air.flash, flashed, flashedAt] = [0, performance.now(), air.time];
    go();
    return true;
  }

  // The weather there is, or none. begin: it is to play soon, and lies there until then as it does at the start of that.
  // Told again, it keeps what falls and what lies, and how deep it is goes on from there.
  function set(next, begin = false) {
    // What the sun took says nothing of another place, nor of a day that no answer told of.
    const left = dry() && air.scene.run === next?.run ? air.wet : null;
    const [first, was, lay] = [!air.kind, air.kind, lying()];
    const again = !!was && next?.weather === was && (!begin || air.waits > 0);
    air.waits = begin ? (again && air.waits) || PATIENCE : 0;
    air.scene = next || {};
    const { weather: kind = '', wet, level = 0 } = air.scene;
    // A dry sky finds what the last weather left.
    if (wet !== undefined || first) air.wet = wet || null;
    else if (kind !== was) air.wet = (lay === 'snow' || lay === 'rain') && air.level > 0 ? { kind: lay, level: air.level } : null;
    air.kind = kind;
    if (!kind) air.wet = null;
    if (dry()) {
      const [there, lies] = [air.wet?.level || 0, air.level];
      const sunny = kind === 'sun' && !air.night;
      const melts = sunny && !calm(); // by the second
      thaw = there * (sunny ? (air.scene.thaw ?? 0) : 1);
      // Seen standing still, it has melted already.
      const melted = thaw < 0.03 ? 0 : thaw;
      air.level = melted;
      // The show of the sun melts it all over again.
      if (begin && melts) air.level = there;
      else if (left && left.kind === air.wet?.kind) {
        if (again && melts) air.level = Math.max(lies, melted);
        // What the sun took stays away until more falls.
        if (!(air.wet.fell > left.fell)) air.level = Math.min(air.level, lies);
      }
    } else {
      thaw = 0;
      // Standing still it is as deep as it gets. A show starts a little short of that, and gets there as it plays.
      if (calm() || (!again && !begin)) air.level = level;
      else if (!again) air.level = Math.max(0.6 * level, level - 0.08);
    }
    measure();
    if (!again) {
      [air.falls, owed] = [[], 0];
      // Flakes that already hang in the air as it begins.
      if (kind === 'snow') {
        const r = seeded(21);
        for (let n = Math.round(120 * wider() * deeper()); n > 0; n--) air.falls.push(MAKES.snow(r() * box.H));
      }
      rest();
      light = rand(...GENTLE.light);
      fresh = true;
      air.begun++;
    }
    tell();
    if (!kind) halt();
    else if (!calm()) go();
  }

  const air = (budget.air = {
    kind: '',
    scene: {}, // what `set` was last given
    get night() {
      return !!air.scene.night;
    },
    side: 1, // the end of the home's bar where leaves are heaped, and so where the wind goes
    level: 0,
    wet: null, // what lay there before the sun came out: { kind, level, fell }
    falls: [],
    places: new Set(),
    time: 0,
    left: 0, // seconds still to play
    waits: 0, // above 0 while it stands as its show begins, which is still to come: for how many seconds more
    power: 0, // 1 while it moves, from nothing as it sets off
    eased: 1, // how far full motion has eased to gentle, 0 to 1
    glint: 0, // the clock the stars glint by
    sway: 0, // and the one a cloud sways by
    turned: 0,
    drift: 0,
    flash: null, // seconds since a light began
    shot: null, // and since a star began to fall
    frames: 0,
    begun: 0, // how often `set` was called
    get moving() {
      return booked();
    },
    get pace() {
      if (!booked() || calm()) return 'still';
      return gentle() ? 'gentle' : 'full';
    },
    PLAYS, SWELLS, SINKS, SLANT, GROWS,
    rainy, dry, windy, lying, thick, falling, slow, flutter,
    set, start, go, rest, flicker, hold, run,
    hears: (fn) => ears.push(fn),
    opens: () => start(OPENS),
  });
}
