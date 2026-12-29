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
  const OPENS = 4;
  const EASE = 1.6;
  // What falls stays, and heaps up. How much there is of it, 0 to 1, goes by how long the weather has lasted as the page
  // opens; each time it plays, there is a little more.
  const GROWS = 0.009; // a second
  const MELTS = 8; // seconds, for all of it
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
  const falling = () => air.left > 0 && air.power > 0.3;

  // ---- what falls

  // It falls over the whole of the app's box, and as thick as it does above the home's bar, which is `over` wide and deep.
  let box = { W: 390, H: 844 };
  let over = { W: 390, H: 320 };
  function measure() {
    box = { W: app.clientWidth, H: app.clientHeight };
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
      const { x, y, W, barY } = skies[Math.floor(Math.random() * skies.length)];
      const tree = barY > 150 && Math.random() < 0.45;
      const z = Math.random();
      const { side } = air;
      return {
        t: 'leaf', x: x + (tree ? W - rand(20, 100) : side > 0 ? -12 : W + 12), y: y + (tree ? rand(96, 150) : rand(Math.min(40, barY / 4), Math.max(barY - 40, barY / 2))), z, vx: side * (tree ? rand(-30, 50) : rand(80, 190)), vy: rand(4, 40),
        k: 0.6 + z * 0.45, r: rand(0, 6), vr: rand(-4, 4), p: rand(0, TAU), s: Math.floor(rand(0, 15)), a: 1,
      };
    },
  };
  MAKES.thunder = MAKES.rain;
  // How many a second, and how many there may be, over a box as wide and deep as the home's sky.
  const RATE = { snow: 24, rain: 95, leaves: 7, thunder: 120 };
  const MOST = 220;
  const wider = () => {
    if (rainy()) return (box.W + SLANT * (box.H + 20) + 10) / (over.W + 80);
    return air.kind === 'leaves' ? 1 : (box.W + 40) / (over.W + 40);
  };
  const deeper = () => Math.max(1, box.H / over.H);

  // One that is gone for good has a wind of its own, does not come down again, and thins out on its way.
  function flutter(b, dt) {
    const wind = b.gone ?? (b.kicked ? 0 : 95 * air.side * air.power * (0.7 + 0.5 * Math.sin(air.time * 1.7 + b.z * 3)));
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
      const pace = dt * air.power;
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

  // ---- its clock: it runs while something moves in a place in sight, and then stops altogether

  let owed = 0;
  let thaw = 0; // how far down it is going
  let told = 0; // the level those who listen know
  const ears = [];
  function tell() {
    told = air.level;
    for (const fn of ears) fn();
  }

  // It lies deeper by the second, or, in the sun, less so.
  function deepen(dt) {
    const { kind, wet, power } = air;
    if (kind === 'sun') {
      if (air.night || !wet || air.level <= thaw || !(power > 0)) return;
      air.level = Math.max(thaw, air.level - (dt * power * Math.max(0.3, wet.level)) / MELTS);
      if (air.level < 0.03) air.level = 0;
      // It stays out for as long as that takes.
      air.left = Math.max(air.left, 1.5);
    } else if (kind === 'fog' ? power > 0 : MAKES[kind] && falling()) air.level = Math.min(1, air.level + dt * GROWS * power);
    if (Math.abs(air.level - told) > 0.004) tell();
  }

  function step(dt) {
    air.time += dt;
    air.left = Math.max(0, air.left - dt);
    air.power = clamp(air.power + (air.left > 0 ? dt / 0.35 : -dt / EASE), 0, 1);
    air.turned += dt * 0.16 * air.power;
    if (air.kind === 'fog') air.drift += dt * air.power;
    if (air.flash !== null && (air.flash += dt) > SWELLS + SINKS) air.flash = null;
    if (air.shot !== null && (air.shot += dt) > 1.1) air.shot = null;
    const make = MAKES[air.kind];
    if (make && air.left > (rainy() ? 0.6 : 0)) {
      owed += dt * RATE[air.kind] * air.power * wider();
      for (; owed > 1; owed--) if (air.falls.length < MOST * wider() * deeper()) air.falls.push(make());
    }
    air.falls = air.falls.filter((b) => move(b, dt));
    deepen(dt);
  }

  let frame = 0;
  let last = null;
  let held = false;
  const inSight = () => [...air.places].map((place) => [place, place.seen()]).filter(([, seen]) => seen);
  const alive = (shown = inSight()) => air.left > 0 || air.power > 0 || air.flash !== null || air.shot !== null || shown.some(([place]) => place.sky.falling || place.alive());
  const book = () => (frame = held ? -1 : requestAnimationFrame(tick));
  function go() {
    if (frame || document.hidden || !inSight().length) return;
    last = null;
    book();
  }
  function take(dt) {
    const shown = inSight();
    const moves = !calm();
    if (moves) step(dt);
    air.frames++;
    for (const [place, seen] of shown) {
      if (moves) place.step(dt);
      place.draw(seen);
      place.draws = (place.draws || 0) + 1;
    }
    if (moves && shown.length && alive(shown)) book();
    else rest();
  }
  function tick(now) {
    frame = 0;
    const dt = last === null ? 1 / 60 : (now - last) / 1000;
    // On a screen that is faster than most, every other frame.
    if (last !== null && dt < 0.0125) return void book();
    last = now;
    take(Math.min(dt, 0.04));
  }
  function rest() {
    air.left = air.power = 0;
    air.flash = air.shot = null;
    air.falls = air.falls.filter((b) => b.t === 'flake');
    for (const place of air.places) place.rest?.();
  }
  document.addEventListener('visibilitychange', () => alive() && go());
  addEventListener('resize', measure);
  // What a page uncovers as it slides may have stood still.
  budget.pageMoves?.on((what) => what !== 'opened' && go());

  // By hand, for the checks: no frame comes by itself, and those of some seconds are taken at once.
  function hold(on = true) {
    held = on;
    if (!frame) return;
    cancelAnimationFrame(frame);
    last = null;
    book();
  }
  // How often each place drew in that time.
  function run(seconds) {
    const before = [...air.places].map((place) => [place, place.draws || 0]);
    for (let n = Math.round(seconds * 60); n > 0 && frame; n--) {
      frame = 0;
      take(1 / 60);
    }
    return Object.fromEntries(before.map(([place, draws]) => [place.name, (place.draws || 0) - draws]));
  }

  function start(seconds) {
    if (calm()) return;
    air.left = Math.max(air.left, seconds);
    go();
  }

  // Lightning is never quick, never bright, and never twice within three seconds, whoever asks for it.
  let flashed = -1e9;
  function flicker() {
    if (calm() || air.kind !== 'thunder' || performance.now() - flashed < APART) return false;
    [air.flash, flashed] = [0, performance.now()];
    go();
    return true;
  }

  // The weather there is, or none. begin: it is to play soon, and lies there until then as it does at the start of that.
  function set(next, begin = false) {
    const [first, was, lay] = [!air.kind, air.kind, lying()];
    air.scene = next || {};
    const { weather: kind = '', wet, level = 0 } = air.scene;
    // A dry sky finds what the last weather left.
    if (wet !== undefined || first) air.wet = wet || null;
    else if (kind !== was) air.wet = (lay === 'snow' || lay === 'rain') && air.level > 0 ? { kind: lay, level: air.level } : null;
    Object.assign(air, { kind, level, falls: [] });
    if (!kind) air.wet = null;
    [owed, thaw] = [0, 0];
    if (dry()) {
      air.level = air.wet?.level || 0;
      thaw = air.level * (kind === 'sun' && !air.night ? (air.scene.thaw ?? 0) : 1);
      // Seen standing still, it has melted already.
      if (calm() || !begin) air.level = thaw < 0.03 ? 0 : thaw;
    }
    measure();
    // Flakes that already hang in the air as it begins.
    if (kind === 'snow') {
      const r = seeded(21);
      for (let n = Math.round(120 * wider() * deeper()); n > 0; n--) air.falls.push(MAKES.snow(r() * box.H));
    }
    rest();
    if (!kind && frame) {
      cancelAnimationFrame(frame);
      frame = 0;
    }
    air.begun++;
    tell();
  }

  const air = (budget.air = {
    kind: '',
    scene: {}, // what `set` was last given
    get night() {
      return !!air.scene.night;
    },
    side: 1, // the end of the home's bar where leaves are heaped, and so where the wind goes
    level: 0,
    wet: null, // what lay there before the sun came out: { kind, level }
    falls: [],
    places: new Set(),
    time: 0,
    left: 0, // seconds still to play
    power: 0, // 1 while it plays, easing to nothing
    turned: 0,
    drift: 0,
    flash: null, // seconds since a light began
    shot: null, // and since a star began to fall
    frames: 0,
    begun: 0, // how often `set` was called
    get moving() {
      return !!frame;
    },
    PLAYS, SWELLS, SINKS, SLANT, GROWS,
    rainy, dry, windy, lying, thick, falling, flutter,
    set, start, go, rest, flicker, hold, run,
    hears: (fn) => ears.push(fn),
    opens: () => start(OPENS),
  });
}
