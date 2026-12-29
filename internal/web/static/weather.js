'use strict';
// The weather on the coloured part of the home screen. Five drawings: the sky behind the words, what moves in it, what
// lies on the bar, on the edge of the list, and on top of the figures and the picture. It is drawn while it plays, which
// is for a few seconds, and then not at all: what was drawn last stays.
//
// Two rules keep the page as it is. Whatever is lighter or of another colour is wiped away behind every word, by a
// soft mask cut to the words themselves; and what is laid over the whole of the colour only darkens it.
{
  const { $, h, calm } = kit;
  const { home, app, cap } = budget;
  const { pet, play, hands } = budget.piggy;
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const smooth = (u) => u * u * (3 - 2 * u);
  const rand = (a, b) => a + Math.random() * (b - a);
  // The same picture every time, for what stands still.
  const seeded = (seed) => () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;

  // Seconds that it plays as the page opens, and at a touch.
  const PLAYS = { snow: 9, rain: 7, sun: 6, cloud: 8, leaves: 8, fog: 9, thunder: 12 };
  const AGAIN = 4.5;
  const EASE = 1.6;
  // How far the drawing on the bar goes up from the top of it: to under the words, and no further.
  const UP = 54;
  const DOWN = 7;
  const MARGIN = 24;

  const layer = (name) => h(`canvas.wx.wx-${name}`, { 'aria-hidden': 'true' });
  const [still, moving, ground, edge, caps] = ['still', 'moving', 'ground', 'edge', 'caps'].map(layer);
  const week = $('.week', home);
  const hero = $('.hero', home);
  const foot = $('.foot', home);
  const bar = $('.bar', foot);
  const paper = $('.paper', home);
  const [S, M, G, E, C] = [still, moving, ground, edge, caps].map((c) => c.getContext('2d'));

  let [W, H, barY, barW] = [0, 0, 0, 0];
  let lastLine = 0; // how far the last line of words above the bar goes
  const mask = document.createElement('canvas');
  const stats = { frames: 0, total: 0 };

  let kind = '';
  const rainy = () => kind === 'rain' || kind === 'thunder';
  let scene = {}; // what `set` was last given
  const night = () => !!scene.night;
  // Under a dry sky there lies what the last weather left.
  const dry = () => kind === 'sun' || kind === 'cloud';
  // A wind that would take leaves along, where there are none to take.
  const windy = () => dry() && !!scene.windy;
  // The earlier weeks and months are not today's: nothing of the weather there.
  const past = () => week.dataset.tone === 'past' || !!budget.deck?.away;
  let pending = null; // there are no figures to cut it to yet: whether it is to play when there are
  let drawn = ''; // what it was cut to
  const lying = () => (dry() ? wet?.kind : rainy() ? 'rain' : kind);
  let left = 0; // seconds still to play
  let power = 0; // 1 while it plays, easing to nothing
  let time = 0;
  let frame = 0;
  let last = null;
  let bits = []; // whatever falls or flies
  let begins = false; // whether it stands as its scene begins, which is still to play
  let owed = 0;
  let dirty = false; // what lies on the bar has changed

  // ---- its measure

  function size(canvas, w, hh) {
    const scale = Math.min(2, devicePixelRatio || 1);
    canvas.width = Math.round(w * scale);
    canvas.height = Math.round(hh * scale);
    Object.assign(canvas.style, { width: `${w}px`, height: `${hh}px` });
    canvas.getContext('2d').setTransform(scale, 0, 0, scale, 0, 0);
  }

  // Where there are words, line by line. A figure's digits stand on reels: only the one in sight counts.
  const SOFT = 14;
  function words() {
    const walk = document.createTreeWalker(home.querySelector('.week'), NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    const lines = [];
    const add = (r) => {
      if (r.width < 2 || r.height < 6) return;
      const last = lines.at(-1);
      // Pieces of one line are one, or the mask would be darker where they meet.
      if (last && Math.abs(last.top - r.top) < 4 && r.left - last.right < 12 && r.left >= last.left - 2) {
        last.right = Math.max(last.right, r.right);
        last.width = last.right - last.left;
      } else lines.push({ left: r.left, right: r.right, top: r.top, width: r.width, height: r.height });
    };
    const reels = new Set();
    while (walk.nextNode()) {
      const el = walk.currentNode.parentElement;
      if (el.closest('.sr, .was, [hidden]') || !el.closest('.cap h1, .sw-names, .sync, .big, .say, .split')) continue;
      const reel = el.closest('s');
      if (reel) {
        if (!reels.has(reel)) add(reel.getBoundingClientRect());
        reels.add(reel);
        continue;
      }
      range.selectNodeContents(walk.currentNode);
      for (const r of range.getClientRects()) add(r);
    }
    return lines;
  }

  function measure() {
    const outer = hero.getBoundingClientRect();
    const b = bar.getBoundingClientRect();
    [W, H, barY, barW] = [outer.width, outer.height, b.top - outer.top, b.width];
    size(still, W, H);
    size(moving, W, H);
    size(ground, W, UP + DOWN);
    size(edge, W, 60);
    size(caps, W, H);
    size(mask, W, H);
    ground.style.top = `${bar.offsetTop - UP}px`;
    findTops();
    // Each line of words, a little larger than it is, and soft at its edge.
    const m = mask.getContext('2d');
    m.clearRect(0, 0, W, H);
    m.fillStyle = '#000';
    lastLine = 0;
    for (const r of words()) {
      if (r.top - outer.top < barY && r.top - outer.top > barY - 90) lastLine = r.right - outer.left;
      const [x, y] = [r.left - outer.left, r.top - outer.top];
      // The figure's own line is taller than its digits.
      const cut = r.height * (r.height > 40 ? 0.16 : 0.08);
      for (let i = 0; i < SOFT; i++) {
        const out = 3 + ((SOFT - i) / SOFT) ** 1.5 * 24;
        m.globalAlpha = 0.24;
        m.beginPath();
        m.roundRect(x - out, y + cut - out * 0.8, r.width + out * 2, r.height - cut * 2 + out * 1.6, Math.min(out + 4, r.height / 2 + out * 0.7));
        m.fill();
      }
    }
    drawn = shape();
  }

  // All that the drawings are cut to: the room, the words and the digits, and the colour of the page under them.
  function shape() {
    const outer = hero.getBoundingClientRect();
    const b = bar.getBoundingClientRect();
    return [
      outer.width, outer.height, Math.round(b.top - outer.top), b.width, getComputedStyle(paper).backgroundColor, week.dataset.tone,
      ...words().map((r) => [r.left - outer.left, r.top - outer.top, r.width, r.height].map(Math.round)),
      ...[...cap.querySelectorAll('.big .num s')].map((s) => s.style.getPropertyValue('--n') + (s.matches('.d') ? '' : s.textContent)),
    ].join();
  }
  function wipe(ctx) {
    ctx.save();
    ctx.globalCompositeOperation = 'destination-out';
    ctx.globalAlpha = 1;
    ctx.drawImage(mask, 0, 0, W, H);
    ctx.restore();
  }

  // ---- small drawings, made once

  function sprite(w, hh, draw) {
    const c = document.createElement('canvas');
    c.width = w * 3;
    c.height = hh * 3;
    const ctx = c.getContext('2d');
    ctx.scale(3, 3);
    ctx.translate(w / 2, hh / 2);
    draw(ctx);
    return { c, w, h: hh };
  }
  function stamp(ctx, s, x, y, { r = 0, k = 1, a = 1, kx = k } = {}) {
    ctx.save();
    ctx.globalAlpha *= a;
    ctx.translate(x, y);
    if (r) ctx.rotate(r);
    ctx.scale(kx, k);
    ctx.drawImage(s.c, -s.w / 2, -s.h / 2, s.w, s.h);
    ctx.restore();
  }

  const dot = sprite(12, 12, (c) => {
    const g = c.createRadialGradient(0, 0, 0, 0, 0, 5.5);
    [[0, 1], [0.45, 0.95], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(255 255 255/${a})`));
    c.fillStyle = g;
    c.fillRect(-6, -6, 12, 12);
  });
  const crystal = sprite(18, 18, (c) => {
    Object.assign(c, { strokeStyle: '#fff', lineWidth: 1.1, lineCap: 'round' });
    for (let i = 0; i < 6; i++) {
      c.beginPath();
      c.moveTo(0, 0);
      c.lineTo(0, -7.5);
      c.moveTo(-2, -6.300);
      c.lineTo(0, -4.300);
      c.lineTo(2, -6.300);
      c.stroke();
      c.rotate(TAU / 6);
    }
  });

  const { SHAPES, TONES, VEINS } = LEAF;
  const leaves = SHAPES.flatMap((d) => TONES.map(([fill, vein]) => sprite(18, 20, (c) => {
    c.fillStyle = fill;
    c.fill(new Path2D(d));
    Object.assign(c, { strokeStyle: vein, lineWidth: 0.9, lineCap: 'round' });
    c.stroke(new Path2D(VEINS));
  })));

  // A cloud of round puffs on a flat foot, lit from above.
  function cloudOf(w, hh, puffs, top, low) {
    return sprite(w + 8, hh + 8, (c) => {
      c.fillStyle = '#fff';
      for (const [x, y, r] of puffs) {
        c.beginPath();
        c.arc(x * w - w / 2, y * hh - hh / 2, r * hh, 0, TAU);
        c.fill();
      }
      c.globalCompositeOperation = 'source-atop';
      const g = c.createLinearGradient(0, -hh / 2, 0, hh / 2);
      g.addColorStop(0, top);
      g.addColorStop(1, low);
      c.fillStyle = g;
      c.fillRect(-w, -hh, w * 2, hh * 2);
    });
  }
  const PUFFS = [[0.14, 0.74, 0.24], [0.32, 0.5, 0.36], [0.55, 0.38, 0.38], [0.76, 0.58, 0.32], [0.9, 0.78, 0.2], [0.5, 0.74, 0.26], [0.3, 0.76, 0.24], [0.7, 0.76, 0.24]];
  const fair = cloudOf(150, 62, PUFFS, '#ffffff', '#8fa6ee');
  const dull = cloudOf(150, 62, PUFFS, '#aebbe0', '#4a5c9c');
  const dusk = cloudOf(150, 62, PUFFS, '#8796cc', '#2d3a78');
  const lit = cloudOf(150, 62, PUFFS, '#f2f4ff', '#b9c3f5');
  // Fog has no edge anywhere.
  const mist = sprite(240, 84, (c) => {
    c.scale(1, 84 / 240);
    const g = c.createRadialGradient(0, 0, 0, 0, 0, 120);
    [[0, 0.62], [0.35, 0.42], [0.7, 0.12], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(226 233 252/${a})`));
    c.fillStyle = g;
    c.fillRect(-120, -120, 240, 240);
  });
  // One that looks like somebody.
  const pigCloud = sprite(84, 50, (c) => {
    const puff = (x, y, rx, ry = rx, r = 0) => {
      c.beginPath();
      c.ellipse(x, y, rx, ry, r, 0, TAU);
      c.fill();
    };
    c.fillStyle = '#fff';
    puff(-3, 2, 19, 14);
    puff(-17, 4, 10);
    puff(12, 4, 12);
    puff(2, -5, 13);
    puff(20, -1, 11.5);
    puff(30, 2, 6, 5);
    puff(14.5, -12, 3.4, 6.500, -0.5);
    puff(23, -12, 3.4, 6.500, 0.35);
    for (const x of [-16, -8, 8, 16]) puff(x, 15, 4.6, 5.5);
    Object.assign(c, { strokeStyle: '#fff', lineWidth: 3.600, lineCap: 'round' });
    c.stroke(new Path2D('M-25 1C-31 2-35-2-32-6-29-8-27-4-31-2-34-1-37-3-37-6'));
    c.globalCompositeOperation = 'source-atop';
    const g = c.createLinearGradient(0, -20, 0, 21);
    g.addColorStop(0, '#ffffff');
    g.addColorStop(1, '#bccbf5');
    c.fillStyle = g;
    c.fillRect(-42, -25, 84, 50);
    c.globalCompositeOperation = 'source-over';
    c.fillStyle = '#5269b8';
    puff(20.5, -2.500, 1.300, 1.700);
    puff(29.5, 1.500, 0.8, 1.200);
    puff(32.200, 1.800, 0.8, 1.200);
  });

  // ---- the sky, which stands still

  const dark = (top, low) => {
    S.save();
    S.globalCompositeOperation = 'destination-over';
    const g = S.createLinearGradient(0, 0, 0, H);
    g.addColorStop(0, `rgb(6 9 34/${top})`);
    g.addColorStop(0.62, `rgb(6 9 34/${low})`);
    g.addColorStop(1, 'rgb(6 9 34/0)');
    S.fillStyle = g;
    S.fillRect(0, 0, W, H);
    S.restore();
  };

  // Hills behind the bar, darker than the sky, so that words over them stand out more and never less.
  const crest = (x, i) => barY - 13 - i * 10 + Math.sin(x / 58 + 1.6 + i * 2.3) * (9 - i * 2) + Math.sin(x / 23 + i) * 1.8;
  function hills(white) {
    for (const i of [1, 0]) {
      const line = () => {
        S.beginPath();
        S.moveTo(-4, crest(-4, i));
        for (let x = 0; x <= W + 6; x += 6) S.lineTo(x, crest(x, i));
      };
      S.save();
      line();
      S.lineTo(W + 6, barY + 96);
      S.lineTo(-4, barY + 96);
      const g = S.createLinearGradient(0, barY - 30, 0, barY + 92);
      const [r, a] = white ? ['236 243 255', 0.2 + i * -0.05] : ['6 9 34', 0.17];
      g.addColorStop(0, `rgb(${r}/${a})`);
      g.addColorStop(white ? 0.42 : 1, `rgb(${r}/0)`);
      S.fillStyle = g;
      S.fill();
      S.restore();
    }
  }

  // Clouds one before the other, seen through as one.
  function bank(s, a, all) {
    const c = document.createElement('canvas');
    [c.width, c.height] = [still.width, still.height];
    const ctx = c.getContext('2d');
    ctx.setTransform(S.getTransform());
    for (const [x, y, k] of all) stamp(ctx, s, x, y, { k });
    S.save();
    S.globalAlpha = a;
    S.drawImage(c, 0, 0, W, H);
    S.restore();
  }

  // After dark: the moon where nothing is written, and fewer stars the less of the sky there is to see.
  const STARS = { sun: 78, leaves: 60, snow: 46, cloud: 40, fog: 22, rain: 14, thunder: 10 };
  const MOON = () => [W - 108, 42];
  let glints = [];
  function heavens() {
    const r = seeded(31);
    const [mx, my] = MOON();
    glints = [];
    for (let i = 0; i < STARS[kind]; i++) {
      const [x, y, z] = [r() * W, 6 + r() ** 1.3 * (barY - 36), r()];
      if (Math.hypot(x - mx, y - my) < 30) continue;
      if (z > 0.86) glints.push([x, y, 2 + r() * 1.6, r() * TAU]);
      S.fillStyle = `rgb(255 250 232/${0.35 + z * 0.55})`;
      S.beginPath();
      S.arc(x, y, 0.5 + z * 0.7, 0, TAU);
      S.fill();
    }
    for (const [x, y, k] of glints) sparkle(S, x, y, k, 0.9);
    const veiled = rainy() ? 0.45 : kind === 'fog' ? 0.6 : 1;
    const g = S.createRadialGradient(mx, my, 10, mx, my, 78);
    [[0, 0.34], [0.4, 0.12], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(255 244 214/${a * veiled})`));
    S.fillStyle = g;
    S.fillRect(0, 0, W, H);
    // A waning moon, cut from its own round.
    const c = document.createElement('canvas');
    [c.width, c.height] = [120, 120];
    const m = c.getContext('2d');
    m.scale(3, 3);
    m.translate(20, 20);
    const lights = m.createLinearGradient(-14, -14, 12, 14);
    lights.addColorStop(0, '#fffbea');
    lights.addColorStop(1, '#f3dca0');
    m.fillStyle = lights;
    m.beginPath();
    m.arc(0, 0, 17, 0, TAU);
    m.fill();
    m.fillStyle = 'rgb(205 176 110/.42)';
    for (const [x, y, k] of [[-9, -5, 2.6], [-11, 4, 1.7], [-4, 10, 2.2], [-6, 1, 1.2]]) {
      m.beginPath();
      m.arc(x, y, k, 0, TAU);
      m.fill();
    }
    m.globalCompositeOperation = 'destination-out';
    m.beginPath();
    m.arc(9.5, -5, 14.5, 0, TAU);
    m.fill();
    S.save();
    S.globalAlpha = veiled;
    S.drawImage(c, mx - 20, my - 20, 40, 40);
    S.restore();
  }
  function sparkle(ctx, x, y, k, a) {
    ctx.fillStyle = `rgb(255 250 232/${a})`;
    ctx.beginPath();
    ctx.moveTo(x, y - k * 1.5);
    for (let i = 1; i < 9; i++) {
      const [turn, out] = [(i * TAU) / 8, i % 2 ? k * 0.32 : k * 1.5];
      ctx.lineTo(x + Math.sin(turn) * out, y - Math.cos(turn) * out);
    }
    ctx.fill();
  }

  const RAINING = [[150, 0, 1.1], [30, -10, 0.9], [0, 22, 1.1, 128], [0, 144, 0.72, 6], [0, 98, 1.1, 34]];
  const rainClouds = () => RAINING.map(([x, y, k, off]) => [off === undefined ? x : W - off, y, k]);
  const SCENES = {
    thunder() {
      SCENES.rain();
    },
    fog() {
      // Far off it lies along the hills, and does not move.
      const g = S.createLinearGradient(0, barY - 76, 0, barY + 12);
      [[0, 0], [0.62, 0.05], [0.82, 0.26], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(226 233 252/${a * thick()})`));
      S.fillStyle = g;
      S.fillRect(0, 0, W, H);
    },
    snow() {
      hills(true);
    },
    rain() {
      bank(night() ? dusk : dull, night() ? 0.78 : 0.62, rainClouds());
      // Rain further off, which stays when the near rain has passed.
      const r = seeded(11);
      S.lineCap = 'round';
      for (let i = 0; i < 120; i++) {
        const [x, y, l] = [r() * (W + 40), 60 + r() * (barY - 40), 7 + r() * 9];
        S.strokeStyle = `rgb(214 230 255/${0.12 + r() * 0.16})`;
        S.lineWidth = 0.9;
        S.beginPath();
        S.moveTo(x, y);
        S.lineTo(x - l * 0.22, y + l);
        S.stroke();
      }
    },
    sun() {
      if (night()) return;
      const [x, y] = SUN();
      const g = S.createRadialGradient(x, y, 40, x, y, 160);
      [[0, 0.55], [0.3, 0.24], [0.6, 0.07], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(255 246 226/${a})`));
      S.fillStyle = g;
      S.fillRect(0, 0, W, H);
    },
    cloud() {
      bank(night() ? dusk : fair, night() ? 0.8 : 0.6, [[70, -12, 0.9], [W - 140, 2, 0.95], [W + 4, 156, 0.72], [W - 26, 108, 1.05]]);
    },
    leaves() {
      // A branch that comes in at the side.
      const y = 106;
      Object.assign(S, { strokeStyle: '#2a1430', lineCap: 'round', lineJoin: 'round' });
      const limbs = [[5, `M${W + 8} ${y - 6}C${W - 26} ${y - 4} ${W - 40} ${y + 10} ${W - 62} ${y + 12}`], [2.800, `M${W - 60} ${y + 12}C${W - 78} ${y + 12} ${W - 86} ${y + 26} ${W - 104} ${y + 24}`],
        [2.500, `M${W - 34} ${y + 5}C${W - 48} ${y - 8} ${W - 60} ${y - 8} ${W - 74} ${y - 17}`], [2.400, `M${W - 46} ${y + 10}C${W - 54} ${y + 26} ${W - 48} ${y + 38} ${W - 62} ${y + 48}`], [2, `M${W - 14} ${y - 2}C${W - 16} ${y + 16} ${W - 26} ${y + 24} ${W - 24} ${y + 40}`]];
      for (const [w, d] of limbs) {
        S.lineWidth = w;
        S.stroke(new Path2D(d));
      }
      const r = seeded(5);
      for (const [x, dy] of [[104, 25], [92, 20], [83, 27], [70, 14], [75, -18], [62, -11], [50, -3], [62, 49], [53, 38], [54, 25], [24, 41], [27, 28], [17, 14], [30, 5], [40, 11]]) stamp(S, leaves[Math.floor(r() * 15)], W - x, y + dy, { r: r() * 5, k: 0.85 + r() * 0.35 });
    },
  };
  const DARKER = { snow: [0.06, 0.1], rain: [0.42, 0.3], cloud: [0.2, 0.14], leaves: [0.14, 0.1], fog: [0.26, 0.2], thunder: [0.5, 0.4] };
  // How much darker the night is than the day.
  const DARK = [0.35, 0.27];
  const SUN = () => [W - 32, 34];

  function sky() {
    S.clearRect(0, 0, W, H);
    if (night()) heavens();
    SCENES[kind]?.();
    wipe(S);
    if (['leaves', 'rain', 'thunder', 'sun', 'fog'].includes(kind) || (night() && kind === 'cloud')) {
      S.save();
      S.globalCompositeOperation = 'destination-over';
      hills(false);
      S.restore();
    }
    const day = DARKER[kind] || [0, 0];
    const most = night() ? day.map((a, i) => 1 - (1 - a * 0.35) * (1 - DARK[i])) : day;
    if (most[0]) dark(...most);
  }

  // ---- what lies on the bar

  // What falls stays, and heaps up. How much there is of it, 0 to 1, goes by how long the weather has lasted as the page
  // opens; each time it plays, there is a little more.
  const GROWS = 0.009; // a second
  const MELTS = 8; // seconds, for all of it
  const DEEPEST = 24;
  const HIGHEST = 31; // of any heap: under the words
  let level = 0;
  let wet = null; // what lay there before the sun came out: { kind, level }
  let thaw = 0; // how far down it is going

  const STEP = 2;
  let snow = []; // how high it lies, every two pixels
  let puddle = null; // { x, w, h }, along the bar; its most is { mw, mh }
  let pile = []; // leaves at rest: { x, y, to, r, s, k }, y above the bar
  let side = 1; // the end of the bar where they are heaped
  let blown = []; // those the wind is about to take to the other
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
  const lain = (x) => level * DEEPEST * (0.9 + Math.sin(x / 26) * 0.07 + Math.sin(x / 11 + 2) * 0.03 + (0.8 * (1 - level)) * Math.sin(x / 9) * 0.12) * Math.sqrt(1 - (1 - clamp(Math.min(x, barW - x) / 44, 0, 1)) ** 2.4);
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
    snow.forEach((s, i) => (snow[i] = Math.min(s, HIGHEST * barEnd(i * STEP) ** 0.5)));
  }
  // Trodden down where the piggy is, a little wider than it is itself.
  function tread(x, low = 4 + level * 5) {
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

  const heapMid = () => (side > 0 ? barW - 40 : 40);
  // A place in the heap at the end of the bar: most of them right at the end.
  const inHeap = (r) => (side > 0 ? barW - 7 - r ** 1.4 * 92 : 7 + r ** 1.4 * 92);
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
      l.to = Math.min(HIGHEST - 2, 4 + there(i) * 1.45);
      many[i] = there(i) + 1;
      if (at_once) l.y = l.to;
    }
    dirty = true;
  }
  const leaf = (x, r = Math.random) => ({ x, y: 40, r: r() * TAU, s: Math.floor(r() * 15), k: 0.8 + r() * 0.3 });

  function lay(full) {
    const r = seeded(3);
    [snow, pile, puddle, ball, cloud, blown, hand] = [[], [], null, null, null, [], null];
    const at = felt ? felt.x : spotOf();
    level = scene.level;
    const lies = lying();
    holes = [];
    if (dry()) {
      const melts = kind === 'sun' && !night();
      [level, thaw] = wet ? [wet.level, wet.level * (melts ? scene.thaw : 1)] : [0, 0];
      // Seen standing still, it has melted already.
      if (full) level = thaw < 0.03 ? 0 : thaw;
    }
    if (lies === 'snow' && level > 0) {
      for (let x = 0; x <= barW; x += STEP) snow.push(lain(x));
      if (full || felt) tread(at);
      // It has been about before it came to rest.
      if (full) for (let x = at + 34; x < barW - 20; x += 13) print(x);
      slide(6);
    }
    if (lies === 'rain' && level > 0) {
      puddle = { x: beside(46), w: 0, h: 0 };
      fill();
    }
    if (kind === 'sun' && !night()) ball = { x: beside(30), v: 0, up: 0, vu: 0, r: 0 };
    if (kind === 'cloud') cloud = { x: full ? W - 62 : -50, y: barY - 34, dx: 0 };
    if (kind === 'leaves') {
      const ends = spotOf() > barW - 100 ? -1 : 1;
      side = full ? ends : -ends;
      const count = Math.round(8 + level * 165);
      for (let i = 0; i < count; i++) {
        const by = i % 5 === 4 ? at - ends * (25 + r() * 26) : i % 9 === 3 ? 8 + r() * (barW - 16) : inHeap(r());
        pile.push({ ...leaf(by, r), y: i });
      }
      restack(true);
      pet.blown(ends);
    }
    pet.load = full && (kind === 'snow' || kind === 'leaves') ? level : 0;
    pet.wake();
    [drawnLevel, dirty] = [-1, true];
  }
  function fill() {
    Object.assign(puddle, { w: 24 + level * 128, h: 1.6 + level * 4.6 });
  }

  function drawGround() {
    dirty = false;
    G.clearRect(0, 0, W, UP + DOWN);
    G.save();
    G.translate(MARGIN, UP);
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
      snow.forEach((s, i) => i > 1 && i < snow.length - 2 && G.lineTo(i * STEP, s > 0.25 || soft(i) > 0.4 ? -soft(i) : 1.2));
      G.lineTo(barW - 3, 1.2);
      G.closePath();
      const g = G.createLinearGradient(0, -Math.max(8, level * 24), 0, 1.5);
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
    if (kind === 'fog') {
      const near = document.createElement('canvas');
      [near.width, near.height] = [ground.width, ground.height];
      const n = near.getContext('2d');
      n.setTransform(G.getTransform());
      for (let i = 0; i < 5; i++) stamp(n, mist, ((i * 118 + drift * 13) % 590) - 110, -9 + Math.sin(i * 2.3) * 4, { k: 0.72, a: 0.85 * thick() });
      clearings(n, MARGIN, barY);
      n.globalCompositeOperation = 'destination-out';
      const g = n.createLinearGradient(0, -5, 0, 0.5);
      g.addColorStop(0, 'rgb(0 0 0/0)');
      g.addColorStop(1, '#000');
      n.fillStyle = g;
      n.fillRect(-MARGIN, -5, W, 20);
      G.drawImage(near, -MARGIN, -UP, W, UP + DOWN);
    }
    // What flies in front of it, on this side of the bar.
    for (const b of bits) if (b.front) drawBit(G, b, b.x - MARGIN, b.y - barY);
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

  // ---- what has settled on the edge of the list

  // How far down the edge is there: its corners are round.
  const rim = (x) => {
    const near = Math.min(x, W - x);
    return near >= 28 ? 0 : 28 - Math.sqrt(Math.max(0, 28 * 28 - (28 - near) ** 2));
  };
  const EDGE = 24;
  let onEdge = null; // the leaves there may be on it, the first of them first
  let drawnLevel = -1;
  function drawEdge() {
    const night = getComputedStyle(paper).backgroundColor !== 'rgb(255, 255, 255)';
    const lies = lying();
    E.clearRect(0, 0, W, 60);
    E.save();
    E.translate(0, EDGE);
    if (lies === 'snow' && level > 0) {
      const high = (x) => level * (15 + Math.sin(x / 34 + 1) * 2.6 + Math.sin(x / 13) * 0.8) * clamp((Math.min(x, W - x) - 6) / 58, 0, 1) ** 0.8;
      E.beginPath();
      E.moveTo(4, rim(4) + 1);
      for (let x = 4; x <= W - 4; x += 2) E.lineTo(x, rim(x) - high(x));
      for (let x = W - 4; x >= 4; x -= 2) E.lineTo(x, rim(x) + 2);
      E.closePath();
      const g = E.createLinearGradient(0, -16 * level - 3, 0, 4);
      g.addColorStop(0, night ? '#eef3ff' : '#fff');
      g.addColorStop(0.7, night ? '#ccd8f5' : '#f1f5ff');
      g.addColorStop(1, night ? '#a3b4dd' : '#cfdcf8');
      E.fillStyle = g;
      E.fill();
    }
    if (lies === 'leaves') {
      if (!onEdge || onEdge.w !== W) {
        const r = seeded(8);
        const many = [];
        onEdge = Object.assign(Array.from({ length: 120 }, (_, i) => {
          // Two in three where the edge begins to fall away, the rest along it.
          const from = i % 3 ? (i % 2 ? 1 : 0) : 2;
          const x = from === 2 ? 14 + r() * (W - 28) : from ? W - 12 - r() ** 1.5 * 88 : 12 + r() ** 1.5 * 70;
          const bin = Math.floor(x / 11);
          many[bin] = (many[bin] || 0) + 1;
          return { x, up: 3 + Math.min(11, (many[bin] - 1) * 1.9), s: Math.floor(r() * 15), r: 1.2 + r() * 0.8 + (r() > 0.5 ? Math.PI : 0), k: 0.75 + r() * 0.2 };
        }), { w: W });
      }
      for (const l of onEdge.slice(0, Math.round(5 + level * 115)).reverse()) stamp(E, leaves[l.s], l.x, rim(l.x) - l.up, { r: l.r, k: l.k });
    }
    E.restore();
  }

  // ---- what has settled on top of the figures and the picture: along their upper edges, never over them

  let tops = []; // runs of the upper edge of a digit: { x, ys, big }, a pixel apart
  let face = null; // the picture: { x, y, r }
  function findTops() {
    tops = [];
    const outer = hero.getBoundingClientRect();
    const me = $('.me', cap)?.getBoundingClientRect();
    face = me && { x: me.left - outer.left + me.width / 2, y: me.top - outer.top + me.height / 2, r: me.width / 2 };
    const c = document.createElement('canvas');
    [c.width, c.height] = [150, 220];
    const ctx = c.getContext('2d', { willReadFrequently: true });
    const range = document.createRange();
    for (const s of cap.querySelectorAll('.big .num s')) {
      // The digit in sight on its reel, or the sign itself.
      const el = s.matches('.d') ? s.querySelectorAll('u')[parseInt(s.style.getPropertyValue('--n'), 10)] : s;
      if (!el || !/[\d€$£]/.test(el.textContent)) continue;
      range.selectNodeContents(el);
      const box = range.getBoundingClientRect();
      const slot = s.getBoundingClientRect();
      const font = getComputedStyle(el);
      ctx.clearRect(0, 0, 150, 220);
      ctx.font = `${font.fontWeight} ${font.fontSize} ${font.fontFamily}`;
      const { fontBoundingBoxAscent: up, fontBoundingBoxDescent: down } = ctx.measureText('0');
      ctx.fillText(el.textContent, 10, 20 + up);
      const { data } = ctx.getImageData(0, 0, 150, 220);
      const at = (x) => {
        for (let y = 0; y < 220; y++) if (data[(y * 150 + x) * 4 + 3] > 110) return y;
        return 999;
      };
      const all = Array.from({ length: 150 }, (_, x) => at(x));
      const peak = Math.min(...all);
      if (peak > 200) continue;
      const size = parseFloat(font.fontSize);
      // It stands in its reel, which may be a hair lower or higher than its slot.
      const top = slot.top + (slot.height - (up + down)) / 2 - outer.top;
      let run = null;
      all.forEach((y, x) => {
        if (y > peak + size * 0.13) return void (run = null);
        if (!run) tops.push((run = { x: box.left - outer.left + x - 10, ys: [], big: size > 40 }));
        run.ys.push(top + y - 20);
      });
    }
    tops = tops.filter((run) => run.ys.length > 7);
  }

  function drawCaps() {
    C.clearRect(0, 0, W, H);
    const lies = lying();
    if (!(level > 0)) return;
    if (lies === 'snow') {
      C.fillStyle = '#eef3ff';
      for (const { x, ys: steps, big } of tops) {
        const ys = steps.map((_, i) => {
          const near = steps.slice(Math.max(0, i - 3), i + 4);
          return near.reduce((sum, y) => sum + y, 0) / near.length;
        });
        const top = Math.min(...ys);
        const g = C.createLinearGradient(0, top - level * 7.5 - 1, 0, top + 1);
        g.addColorStop(0, '#fff');
        g.addColorStop(1, '#b4c7f6');
        C.fillStyle = g;
        const high = level * (big ? 7.5 : 4) + 0.4;
        const over = (i) => high * clamp(Math.min(i, ys.length - 1 - i) / 6, 0, 1) ** 0.6 * (0.93 + 0.07 * Math.sin((x + i) / 4));
        C.beginPath();
        // A hair above the digit, so that its own edge stays to be seen.
        ys.forEach((y, i) => C.lineTo(x + i + 0.5, y - 0.8 - over(i)));
        for (let i = ys.length - 1; i >= 0; i--) C.lineTo(x + i + 0.5, ys[i] - 0.8);
        C.fill();
      }
      if (face) {
        const { x, y, r } = face;
        C.fillStyle = '#eef3ff';
        C.beginPath();
        for (let a = -1.15; a <= 1.16; a += 0.05) {
          const out = r + 0.5 + level * 9 * Math.cos((a / 1.15) * (TAU / 4)) ** 0.9 * (1 + 0.04 * Math.sin(a * 5 + 1));
          C.lineTo(x + Math.sin(a) * out, y - Math.cos(a) * out);
        }
        for (let a = 1.15; a >= -1.16; a -= 0.05) C.lineTo(x + Math.sin(a) * (r - 0.5), y - Math.cos(a) * (r - 0.5));
        C.fill();
      }
    }
    if (lies === 'leaves') {
      const r = seeded(17);
      const spots = tops.flatMap(({ x, ys, big }) => (ys.length > 12 ? [0.3, 0.72].map((u) => [x + ys.length * u, ys[Math.floor(ys.length * u)] - (big ? 2.4 : 2), big ? 0.72 : 0.58]) : []));
      const order = spots.map((spot) => [r(), spot]).sort((a, b) => a[0] - b[0]).map(([, spot]) => spot).slice(0, Math.round(level * Math.min(9, spots.length)));
      for (const [x, y, k] of order) stamp(C, leaves[Math.floor(r() * 15)], x, y, { r: 1.35 + r() * 0.45 + (r() > 0.5 ? Math.PI : 0), k });
      if (face) [-0.5, 0.12, 0.62, -0.18, 0.36].slice(0, Math.round(0.6 + level * 4.4)).forEach((a, i) => stamp(C, leaves[(i * 7 + 2) % 15], face.x + Math.sin(a) * (face.r + 1.5 + (i > 2 ? 3 : 0)), face.y - Math.cos(a) * (face.r + 1.5 + (i > 2 ? 3 : 0)), { r: a + 1.5, k: 0.75 }));
    }
  }

  // ---- what moves

  let ripples = [];

  const MAKES = {
    snow(b, high) {
      const z = Math.random() ** 1.5;
      return Object.assign(b, { t: 'flake', x: rand(-20, W + 20), y: high ?? -8, z, vy: 20 + z * 42, k: 0.28 + z * 0.62, a: 0.6 + z * 0.4, sway: rand(5, 15), p: rand(0, TAU), big: z > 0.62 && Math.random() < 0.6, r: rand(0, 6), vr: rand(-0.8, 0.8), px: 0 });
    },
    rain(b) {
      const z = Math.random();
      return Object.assign(b, { t: 'rain', x: rand(-10, W + 70), y: -20, z, vy: 430 + z * 240, l: 9 + z * 11, a: 0.3 + z * 0.4, lands: z > 0.35 ? barY : barY + 88 });
    },
    leaves(b) {
      const tree = Math.random() < 0.45;
      const z = Math.random();
      return Object.assign(b, {
        t: 'leaf', x: tree ? W - rand(20, 100) : side > 0 ? -12 : W + 12, y: tree ? rand(96, 150) : rand(40, barY - 40), z, vx: side * (tree ? rand(-30, 50) : rand(80, 190)), vy: rand(4, 40),
        k: 0.6 + z * 0.45, r: rand(0, 6), vr: rand(-4, 4), p: rand(0, TAU), s: Math.floor(rand(0, 15)), a: 1,
      });
    },
  };
  MAKES.thunder = MAKES.rain;
  const RATE = { snow: 24, rain: 95, leaves: 7, thunder: 120 };

  function drawBit(ctx, b, x, y) {
    if (b.t === 'flake') stamp(ctx, b.big ? crystal : dot, x, y, { k: b.big ? 0.5 + b.z * 0.3 : b.k, r: b.big ? b.r : 0, a: b.a });
    else if (b.t === 'leaf') stamp(ctx, leaves[b.s], x, y, { r: b.r, k: b.k, kx: b.k * (0.35 + 0.65 * Math.abs(Math.cos(b.p))), a: b.a });
    else if (b.t === 'gust') stamp(ctx, leaves[b.s], x, y, { r: b.r, k: b.k });
    else if (b.t === 'drip') {
      ctx.fillStyle = '#d3e6ff';
      ctx.beginPath();
      ctx.ellipse(x, y, 1.4, 1.4 + Math.min(2.4, b.vy / 90), 0, 0, TAU);
      ctx.fill();
    } else if (b.t === 'powder' || b.t === 'spray') {
      ctx.globalAlpha = clamp((1 - b.age / b.life) * 1.6, 0, 1);
      ctx.fillStyle = b.t === 'spray' ? '#d3e6ff' : '#fff';
      ctx.beginPath();
      ctx.arc(x, y, b.k, 0, TAU);
      ctx.fill();
      ctx.globalAlpha = 1;
    } else if (b.t === 'rain') {
      ctx.strokeStyle = `rgb(222 236 255/${b.a * (b.own ? 1 : power)})`;
      ctx.lineWidth = 0.9 + b.z * 0.5;
      ctx.beginPath();
      ctx.moveTo(x, y);
      ctx.lineTo(x + b.l * (b.own ? 0 : 0.22), y - b.l);
      ctx.stroke();
    }
  }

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
    go();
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
    go();
  }

  // How far the snow or the leaves are under what comes down there.
  const groundAt = (x) => (snow.length && x > 0 && x < barW ? snow[Math.round(x / STEP)] || 0 : 0);
  const falling = () => left > 0 && power > 0.3;

  function move(b, dt) {
    b.age = (b.age || 0) + dt;
    const x = b.x - MARGIN;
    const over = x > 2 && x < barW - 2;
    if (b.t === 'flake') {
      const pace = dt * power;
      b.p += pace * 1.3;
      b.px *= 1 - Math.min(1, dt * 2);
      b.x += (Math.cos(b.p) * b.sway + 7 * Math.sin(time * 0.5) + b.px) * pace;
      b.y += b.vy * pace;
      b.r += b.vr * pace;
      if (b.z > 0.4 && over && b.y > barY - groundAt(x)) {
        const i = Math.round(x / STEP);
        for (let n = -5; n <= 5; n++) if (snow[i + n] !== undefined && snow[i + n] < lain((i + n) * STEP) + 1.5) snow[i + n] += 0.4 * (1 - Math.abs(n) / 6);
        dirty = true;
        return false;
      }
      return b.y < H - 20;
    }
    if (b.t === 'rain') {
      b.y += b.vy * dt;
      if (!b.own) b.x -= b.vy * 0.22 * dt;
      const hat = b.z > 0.35 && felt && Math.abs(x - felt.x) < 17 && barY - felt.up - (b.own ? 30 : 47);
      if (hat ? b.y > hat : b.y > b.lands) {
        if (b.z > 0.35 && over) {
          const inPuddle = !hat && puddle && Math.abs(x - puddle.x) < puddle.w - 6;
          if (inPuddle) ripples.push({ x, age: 0 });
          else for (const way of [-1, 1]) bits.push({ t: 'spray', x: b.x, y: hat || barY - 1, vx: way * rand(14, 44), vy: -rand(30, 72), k: rand(0.6, 1), age: 0, life: 0.26, front: false });
        }
        return false;
      }
      return true;
    }
    // Taken by the wind from one heap to the other.
    if (b.t === 'gust') {
      const u = Math.min(1, b.age / b.takes);
      const on = u * u * (2 - u) * 0.6 + smooth(u) * 0.4;
      Object.assign(b, { x: b.x0 + (b.x1 - b.x0) * on + MARGIN, y: barY - (b.y0 + (8 - b.y0) * u + b.high * Math.sin(Math.PI * u) * (1 + 0.25 * Math.sin(u * 17 + b.p))) });
      b.r += dt * 7 * side;
      if (u < 1) return true;
      pile.push({ x: b.x1, y: 60, r: b.r, s: b.s, k: b.k });
      restack();
      pile.at(-1).y = Math.min(pile.at(-1).y, 14);
      return false;
    }
    // Melted, it drips.
    if (b.t === 'drip') {
      b.vy += 420 * dt;
      b.y += b.vy * dt;
      return b.y < b.lands;
    }
    if (b.t === 'leaf') {
      // One that is gone for good has a wind of its own, does not come down again, and thins out on its way.
      const wind = b.gone ?? (b.kicked ? 0 : 95 * side * power * (0.7 + 0.5 * Math.sin(time * 1.7 + b.z * 3)));
      if (b.gone) b.a -= dt * 0.6;
      b.vx += (wind - b.vx) * dt * (b.kicked ? 1.7 : 1.1);
      b.vy += ((b.gone ? -25 : 38) + 20 * Math.sin(b.p * 0.7) - b.vy) * dt * (b.vy < 0 ? 3.2 : 1.8);
      b.p += dt * 3.4;
      b.r += b.vr * dt * 0.5;
      b.x += b.vx * dt;
      b.y += b.vy * dt;
      if (!b.gone && b.vy > 0 && b.y > barY - 3) {
        if (over && pile.length < 190 && (b.kicked || Math.random() < 0.35)) {
          pile.push({ x, y: 50, r: b.r, s: b.s, k: b.k });
          restack();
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

  function rays() {
    const [x, y] = SUN();
    M.save();
    M.translate(x, y);
    const breath = 1 + 0.02 * Math.sin(time * 2.2);
    M.rotate(turned);
    for (let i = 0; i < 16; i++) {
      M.rotate(TAU / 16);
      const long = i % 2 ? 98 : 84;
      const g = M.createLinearGradient(0, -52, 0, -long);
      g.addColorStop(0, 'rgb(255 226 150/.95)');
      g.addColorStop(1, 'rgb(255 214 122/.12)');
      M.fillStyle = g;
      M.beginPath();
      M.moveTo(-5.500, -53);
      M.quadraticCurveTo(0, -long * 1.08 * breath, 5.500, -53);
      M.fill();
    }
    M.restore();
    const g = M.createRadialGradient(x - 14, y - 16, 6, x, y, 48);
    g.addColorStop(0, '#fff6cf');
    g.addColorStop(0.7, '#ffdc78');
    g.addColorStop(1, '#ffc94a');
    M.fillStyle = g;
    M.beginPath();
    M.arc(x, y, 47 * breath, 0, TAU);
    M.fill();
  }
  let turned = 0;

  // ---- fog, which goes by and closes again over what was wiped clear

  let drift = 0;
  let holes = []; // { x, y, r, a }
  const thick = () => 0.62 + 0.38 * level;
  // How far it is above the bar, how wide and high, how fast it goes by, and how thick it is: next to nothing behind
  // the words, so that nothing need be cut out of it round them, and all the more under them.
  const BANKS = [[230, 1.7, 1.2, 9, 0.17], [150, 1.6, 1.1, -7, 0.13], [78, 1.7, 0.9, 11, 0.2], [24, 1.5, 0.62, -10, 0.75], [10, 1.4, 0.55, 15, 0.95]];
  function fog(ctx) {
    BANKS.forEach(([over, kx, k, speed, a], i) => {
      const round = W + 420;
      for (const n of [0, 1, 2]) {
        const x = (((n * round) / 3 + i * 97 + drift * speed) % round + round) % round - 210;
        stamp(ctx, mist, x, barY - over, { k, kx, a: a * thick() });
      }
    });
    clearings(ctx, 0, 0);
  }
  function clearings(ctx, left_, top) {
    ctx.save();
    ctx.globalCompositeOperation = 'destination-out';
    for (const { x, y, r, a } of holes) stamp(ctx, dot, x - left_, y - top, { k: r / 5.5, a });
    ctx.restore();
  }
  function part(x, y, r) {
    const near = holes.find((one) => Math.hypot(one.x - x, one.y - y) < r * 0.4);
    if (near) Object.assign(near, { a: 1, r: Math.max(near.r, r) });
    else holes.push({ x, y, r, a: 1 });
    if (holes.length > 40) holes.shift();
    dirty = true;
  }

  // ---- lightning, far off behind the clouds: a glow that swells and sinks. Never quick, never bright, and never twice
  // within three seconds, whoever asks for it.

  const SWELLS = 0.5;
  const SINKS = 1.3;
  const APART = 3200; // milliseconds from the start of one to the start of the next
  let flash = null; // seconds since it began
  let flashed = -1e9;
  function flicker() {
    if (calm() || kind !== 'thunder' || performance.now() - flashed < APART) return false;
    [flash, flashed] = [0, performance.now()];
    go();
    return true;
  }
  function lightning() {
    const e = flash < SWELLS ? smooth(flash / SWELLS) : (1 - Math.min(1, (flash - SWELLS) / SINKS)) ** 2;
    M.save();
    M.globalAlpha = 0.42 * e;
    for (const [x, y, k] of rainClouds()) stamp(M, lit, x, y, { k });
    M.globalAlpha = 1;
    const g = M.createRadialGradient(W - 40, 120, 0, W - 40, 120, 190);
    g.addColorStop(0, `rgb(196 208 255/${0.22 * e})`);
    g.addColorStop(1, 'rgb(196 208 255/0)');
    M.fillStyle = g;
    M.fillRect(0, 0, W, barY);
    Object.assign(M, { lineCap: 'round', lineJoin: 'round' });
    const bolt = new Path2D(`M${W - 30} 128L${W - 42} 152 ${W - 31} 158 ${W - 47} 184 ${W - 37} 189 ${W - 50} 214M${W - 47} 184L${W - 58} 196`);
    for (const [w, a] of [[9, 0.1], [4.5, 0.18], [1.7, 0.85]]) {
      M.strokeStyle = `rgb(238 241 255/${a * e})`;
      M.lineWidth = w;
      M.stroke(bolt);
    }
    M.restore();
  }

  // ---- a star that falls, on a clear night

  let shot = null;
  function shootingStar() {
    const u = shot / 1.1;
    const at = (v) => [W - 14 - 118 * v, 76 + 74 * v];
    const [[x, y], [x0, y0]] = [at(smooth(Math.min(1, u))), at(smooth(Math.max(0, u - 0.28)))];
    const a = Math.sin(Math.PI * Math.min(1, u));
    const g = M.createLinearGradient(x0, y0, x, y);
    g.addColorStop(0, 'rgb(255 250 232/0)');
    g.addColorStop(1, `rgb(255 250 232/${a})`);
    Object.assign(M, { strokeStyle: g, lineWidth: 2, lineCap: 'round' });
    M.beginPath();
    M.moveTo(x0, y0);
    M.lineTo(x, y);
    M.stroke();
    sparkle(M, x, y, 3.2, a);
  }

  function draw() {
    stats.frames++;
    stats.total++;
    M.clearRect(0, 0, W, H);
    if (kind === 'sun' && !night()) rays();
    if (night()) for (const [x, y, k, p] of glints) {
      const a = Math.max(0, Math.sin(time * 2.1 + p)) * power;
      if (a > 0.05) sparkle(M, x, y, k * (1 + a * 0.7), a);
    }
    if (shot !== null) shootingStar();
    if (kind === 'fog') fog(M, 0, 0);
    if (flash !== null) lightning();
    if (cloud) stamp(M, pigCloud, cloud.x, cloud.y + Math.sin(time * 1.6) * 1.5, { a: 0.97, k: 1 - 0.2 * clamp((barY - 34 - cloud.y) / 20, 0, 1) });
    for (const b of bits) if (!b.front) drawBit(M, b, b.x, b.y);
    if (kind !== 'fog') wipe(M);
    if (dirty || bits.some((b) => b.front)) {
      drawGround();
      // Once more after the last of them has gone.
      if (bits.some((b) => b.front) || ripples.length) dirty = true;
    }
  }

  function step(dt) {
    time += dt;
    left = Math.max(0, left - dt);
    power = clamp(power + (left > 0 ? dt / 0.35 : -dt / EASE), 0, 1);
    turned += dt * 0.16 * power;
    if (kind === 'fog' && power > 0) {
      drift += dt * power;
      for (const one of holes) one.a -= (dt * power) / 6;
      holes = holes.filter((one) => one.a > 0);
      if (level < 1) level = Math.min(1, level + dt * GROWS * power);
      dirty = true;
    }
    if (flash !== null && (flash += dt) > SWELLS + SINKS) flash = null;
    if (shot !== null && (shot += dt) > 1.1) shot = null;
    if (MAKES[kind] && left > (rainy() ? 0.6 : 0) && !document.hidden) {
      owed += dt * RATE[kind] * power;
      for (; owed > 1; owed--) if (bits.length < 220) bits.push(MAKES[kind]({}));
    }
    bits = bits.filter((b) => move(b, dt));
    for (const r of ripples) r.age += dt;
    if (ripples.length) dirty = true;
    ripples = ripples.filter((r) => r.age < 0.8);
    gather(dt);
    if (cloud && !cloud.held) {
      if (cloud.way) {
        cloud.way.t = Math.min(1, cloud.way.t + dt / (windy() ? 3.6 : 7.2));
        const u = cloud.way.t;
        cloud.x = cloud.way.from + (cloud.way.to - cloud.way.from) * (u * 0.45 + smooth(u) * 0.55);
        cloud.y += (barY - 34 - cloud.y) * dt * 1.5;
        if (u >= 1) cloud.way = null;
      }
    }
    if (shower > 0) {
      shower -= dt;
      if (cloud) for (let i = 0; i < 3; i++) bits.push({ t: 'rain', own: true, front: true, x: cloud.x + rand(-22, 22), y: cloud.y + 16, z: 1, vy: 300, l: 8, a: 1, lands: barY });
    }
    if (ball) rollBall(dt);
  }

  // It lies deeper by the second, or, in the sun, less so.
  function gather(dt) {
    if (kind === 'sun') {
      if (!night() && wet && level > thaw && power > 0) {
        const was = level;
        level = Math.max(thaw, level - (dt * power * Math.max(0.3, wet.level)) / MELTS);
        // It stays out for as long as that takes.
        left = Math.max(left, 1.5);
        const goes = level / was;
        snow.forEach((s, i) => (snow[i] = s * goes < 0.3 ? 0 : s * goes));
        if (level < 0.03) [level, snow, puddle] = [0, [], null];
        if (puddle) fill();
        dirty = true;
        owed += dt * 7;
        for (; owed > 1; owed--) drip();
      }
    } else if (falling() && (kind === 'snow' || rainy() || kind === 'leaves')) {
      const was = level;
      level = Math.min(1, level + dt * GROWS * power);
      if (kind === 'snow') snow.forEach((s, i) => {
        const most = lain(i * STEP);
        if (s < most) snow[i] = Math.min(most, s + dt * 0.42);
      });
      if (puddle) fill();
      if (kind === 'snow' || (puddle && level > was)) dirty = true;
      // On a piggy that stands still it comes to lie as well.
      if (!rainy() && felt && Math.abs(felt.v) < 25 && felt.up < 2 && !hands.free && !budget.piggy.entering) pet.load = Math.min(1, pet.load + (dt * (0.5 + level * 0.5)) / 8);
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
        const x1 = stops ? clamp(felt.x - side * rand((pet.wide || 22) + 3, 48), 6, barW - 6) : inHeap(Math.random());
        bits.push({ t: 'gust', x0: l.x, y0: l.y, x1, takes: rand(1, 1.9), high: rand(6, 30), p: rand(0, TAU), x: l.x + MARGIN, y: barY - l.y, r: l.r, s: l.s, k: l.k, age: 0, front: Math.random() < 0.6 });
      }
      restack();
    }
    for (const l of pile) if (Math.abs(l.to - l.y) > 0.2) {
      l.y += (l.to - l.y) * Math.min(1, dt * 9);
      dirty = true;
    }
    if (Math.abs(level - drawnLevel) > 0.004) {
      drawnLevel = level;
      drawEdge();
      drawCaps();
    }
  }
  let gusts = 0;
  function blow() {
    if (kind !== 'leaves') return;
    side = -side;
    pet.blown(side);
    blown = pile.filter((l) => (side > 0 ? l.x < barW * 0.75 : l.x > barW * 0.25)).sort((a, b) => a.y - b.y);
    blown.many = blown.length;
  }
  function drip() {
    const from = Math.random();
    if (from < 0.3 && face) bits.push({ t: 'drip', x: face.x + rand(-14, 14), y: face.y + face.r - 2, vy: 0, lands: face.y + face.r + rand(40, 90), age: 0 });
    else bits.push({ t: 'drip', x: MARGIN + rand(8, barW - 8), y: barY + 14, vy: 0, lands: H - 28, age: 0 });
  }
  // What the piggy shakes off lands beside it, on the bar.
  function shed(x, much) {
    if (kind === 'leaves') {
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
    go();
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
    if (ball.x < 11 || ball.x > barW - 11) {
      ball.x = clamp(ball.x, 11, barW - 11);
      ball.v *= -0.75;
    }
    if (Math.abs(ball.v) < 5 && !ball.up && !ball.vu) ball.v = 0;
    dirty = true;
  }

  // ---- its clock: it runs while something moves, and then stops altogether

  const alive = () => left > 0 || power > 0 || bits.some((b) => b.t !== 'flake') || pile.some((l) => Math.abs(l.to - l.y) > 0.2) || ripples.length || flash !== null || shot !== null || shower > 0 || blown.length || (ball && (ball.v || ball.up || ball.vu)) || cloud?.way || dirty;
  function go() {
    if (!frame && !document.hidden) {
      last = null;
      frame = requestAnimationFrame(tick);
    }
  }
  function tick(now) {
    frame = 0;
    const dt = last === null ? 1 / 60 : (now - last) / 1000;
    // On a screen that is faster than most, every other frame.
    if (last !== null && dt < 0.0125) return void (frame = requestAnimationFrame(tick));
    last = now;
    if (!calm()) step(Math.min(dt, 0.04));
    draw();
    if (alive() && !calm() && home.scrollTop < 240) frame = requestAnimationFrame(tick);
    else rest();
  }
  function rest() {
    left = power = 0;
    ripples = [];
    flash = shot = null;
    bits = bits.filter((b) => b.t === 'flake');
    pet.wind = (kind === 'leaves' || windy()) && !calm() ? 0.25 : 0;
  }
  document.addEventListener('visibilitychange', () => alive() && go());

  // ---- the piggy and it

  let felt = null; // where the piggy is on the bar, by its last drawing: { x, up, v }
  let lastFelt = 0;
  let trodden = null;
  function feel(p) {
    if (!kind || !barW) return;
    // Away from the budget, or carried there, it leaves what lies on the bar alone.
    if (budget.deck?.away || budget.deck?.moving || budget.piggy.visiting) return void (felt = null);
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
      const gone = tread(x, landed ? 3 + level * 3 : undefined);
      const at = Math.round(x / 9);
      if (gone > 0.4 || at !== trodden) {
        // Two hooves to a step, and each of its own depth.
        if (at !== trodden) print(x + (at % 2 ? 7 : -7));
        trodden = at;
        // It is pushed along before it, as far as it will stand.
        if (walks) {
          const ahead = Math.round((x + Math.sign(v) * ((pet.wide || 22) + 7)) / STEP);
          for (let n = -3; n <= 3; n++) if (snow[ahead + n] !== undefined && snow[ahead + n] < level * DEEPEST + 5) snow[ahead + n] += gone * 0.07;
        }
        slide(2);
        dirty = true;
        if (gone > 2) throwUp('powder', x + Math.sign(v) * 14, landed ? 14 : level > 0.6 ? 4 : 2, v * 0.4);
        go();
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
    // A fidget of its own leaves them lying: it would set them going while nothing happens.
    if (pile.length && up < 16 && !pet.idling) {
      if (landed) kickLeaves(x, 40, 0, 26);
      else if (walks && Math.random() < 0.35) kickLeaves(x + Math.sign(v) * 14, 16, v * 0.6, 3);
    }
    if (ball && !ball.held && up < 14 && walks && Math.abs(x - ball.x) < 27 && Math.sign(ball.x - x) === Math.sign(v)) {
      [ball.v, ball.vu] = [v * 1.25, 70];
      go();
    }
  }

  const free = () => hands.under === 'bar' && !hands.free && !past();
  const SCENE = {
    snow: () => (pet.bony ? [...pet.chatter(), ...pet.chatter()] : [...pet.shiver(1.3), ...pet.catchFlake()]),
    rain: () => [pet.wait(0.5, 'wow', [1, -4]), ...(pet.bony ? pet.chatter() : pet.splash(puddle.x))],
    sun: () => (night() ? pet.gaze() : pet.bony ? [pet.wait(2, 'happy', [3, -3])] : [...(windy() ? pet.holdHat(3.4) : pet.bask(3.4)), ...pet.kickBall()]),
    cloud: () => [...(windy() && !pet.bony ? pet.holdHat(3.4) : []), ...pet.watchCloud()],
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
      start(PLAYS[kind], true);
      play(SCENE[kind]);
    }, 120);
  }

  function start(seconds, blows) {
    if (calm()) return;
    if (blows && !blown.length) blow();
    left = Math.max(left, seconds);
    if (kind === 'leaves' || windy()) pet.wind = 0.55;
    if (cloud && !cloud.way && !cloud.held) {
      if (cloud.x > W / 2) cloud.x = -50;
      cloud.way = { from: cloud.x, to: W - 62, t: 0 };
    }
    go();
  }

  // The weather there is, or none. It stands there as it came to rest.
  // begin: it is to play soon, and lies there until then as it does at the start of that.
  function set(next, begin = false) {
    scene = next || {};
    begins = begin && !calm();
    if (!scene.weather) return clear();
    mount();
    show(scene.weather, false);
  }

  // Plays the weather there is: from its start, or, with seconds, on from how it stands.
  function plays(seconds) {
    if (!kind || calm()) return;
    if (pending !== null) pending = true;
    else if (seconds === undefined && begins) {
      begins = false;
      start(PLAYS[kind]);
      perform();
    } else if (seconds === undefined) show(kind, true);
    else start(seconds, true);
  }

  // Takes all of it off the page.
  function clear() {
    kind = '';
    pending = null;
    clearInterval(waits);
    clearTimeout(later);
    cancelAnimationFrame(frame);
    frame = 0;
    rest();
    for (const canvas of [still, moving, ground, edge, caps]) canvas.remove();
    [snow, pile, puddle, ball, cloud, blown, hand, holes, level, wet, dirty] = [[], [], null, null, null, [], null, [], 0, null, false];
    Object.assign(pet, { wind: 0, load: 0, laden: '' });
    pet.wake();
  }

  function mount() {
    if (still.isConnected) return;
    $('.sky', hero).append(still, moving);
    foot.append(ground);
    paper.append(edge);
    cap.append(caps);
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

  function show(name, playing) {
    const first = !kind;
    // A dry sky finds what the last weather left.
    const was = lying();
    if (scene.wet !== undefined || first) wet = scene.wet || null;
    else if (name !== kind) wet = (was === 'snow' || was === 'rain') && level > 0 ? { kind: was, level } : null;
    kind = name;
    // With no figures there is nothing to cut it to: it waits for them.
    if (!bar.clientWidth || week.classList.contains('blank')) {
      pending = playing;
      return soon();
    }
    pending = null;
    // Leaves that lie there as the sky turns dry are blown away, not merely gone.
    const off = was === 'leaves' && dry() && !calm() ? pile : [];
    [bits, ripples, owed, shower, flash, shot] = [[], [], 0, 0, null, null];
    pet.wind = 0;
    pet.laden = '';
    // What stood there goes over into the new picture; without it, both would be gone for a moment.
    if (!first && !calm()) [still, moving, ground, edge, caps].forEach(fades);
    if (playing) begins = false;
    redraw(calm() || !(playing || begins));
    // Flakes that already hang in the air as it begins.
    if (kind === 'snow') {
      const r = seeded(21);
      for (let i = 0; i < 120; i++) bits.push(MAKES.snow({}, r() * (barY - 12)));
    }
    dirty = true;
    draw();
    // What it measured may still be on its way into place.
    soon();
    if (!playing) {
      clearInterval(waits);
      rest();
      return flyOff(off);
    }
    start(PLAYS[kind]);
    perform();
    flyOff(off);
  }
  function flyOff(leaves) {
    for (const l of leaves) bits.push({ t: 'leaf', gone: side * rand(160, 330), x: l.x + MARGIN, y: barY - l.y, z: 1, vx: side * rand(0, 90), vy: rand(-170, -30), k: l.k, r: l.r, vr: rand(-9, 9), p: rand(0, TAU), s: l.s, a: 1, front: Math.random() < 0.5 });
    if (leaves.length) go();
  }
  function redraw(full = true) {
    measure();
    lay(full);
    sky();
    drawEdge();
    drawCaps();
    dirty = true;
  }
  // Words have changed, or the width: the same scene, cut to them anew.
  function recut() {
    if (!kind) return;
    measure();
    sky();
    drawEdge();
    drawCaps();
    dirty = true;
    go();
  }

  // Words, digits, width, colour and fonts change under it: once they have come to rest it is cut to them anew, if
  // they are other than what it was cut to. Never while the page is scrolled, covered or pulled, when they are not
  // where they will be.
  let later = 0;
  function soon(wait = 1150) {
    if (!kind) return;
    clearTimeout(later);
    later = setTimeout(refit, wait);
  }
  function refit() {
    if (!kind || past() || home.scrollTop >= 1 || budget.stack.length || !budget.sheet.hidden || week.matches('.pulled, .blank') || !bar.clientWidth) return;
    if (pending !== null) return show(kind, pending);
    if (shape() === drawn) return;
    // On another width what lies there is laid again.
    if (Math.abs(bar.getBoundingClientRect().width - barW) < 0.5) return recut();
    redraw(!begins);
    go();
  }
  const anew = () => {
    drawn = '';
    soon(200);
  };
  const WORDS = '.cap h1, .sync, .big, .say, .split';
  const watch = new MutationObserver((all) => {
    if (kind && all.some(({ target, attributeName }) => {
      const el = target.nodeType === 1 ? target : target.parentElement;
      return attributeName === 'inert' || el === week || el === budget.sheet || el?.closest(WORDS);
    })) soon();
  });
  watch.observe(app, { subtree: true, childList: true, characterData: true, attributeFilter: ['class', 'style', 'hidden', 'inert', 'data-tone'] });
  watch.observe(budget.sheet, { attributeFilter: ['hidden'] });
  addEventListener('resize', () => soon(250));
  home.addEventListener('scroll', () => home.scrollTop < 1 && soon(250), { passive: true });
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
  const able = () => kind && pending === null && !past() && home.scrollTop < 40 && !budget.stack.length && budget.sheet.hidden;

  function take(e) {
    if (!able() || !e.isPrimary || e.button || e.target.closest('.pet, .thing, button, a, input, .menu, .notice, .paper')) return;
    const [x, up] = where(e);
    const onBar = up < 26 && up > -24;
    if (snow.length && onBar) hand = { does: 'brush' };
    else if (ball && Math.hypot(x - ball.x, up - 11 - ball.up) < 26) hand = { does: 'ball' };
    else if (cloud && Math.hypot(x + MARGIN - cloud.x, (barY - up - cloud.y) * 1.4) < 46) hand = { does: 'cloud' };
    else if (puddle && onBar && Math.abs(x - puddle.x) < puddle.w + 6) hand = { does: 'puddle' };
    else if (up < 38 && up > -22 && pile.some((l) => Math.abs(l.x - x) < 14)) hand = { does: 'pile' };
    else if (kind === 'fog' && up < 52 && up > -20) hand = { does: 'fog' };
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
    go();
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
      ball.r += (clamp(x, 11, barW - 11) - ball.x) / 11;
      Object.assign(ball, { x: clamp(x, 11, barW - 11), up: clamp(up - 11, 0, 30) });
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
    if (hand.does === 'sky' && bits.length) {
      for (const b of bits) if (Math.hypot(b.x - x - MARGIN, b.y - barY + up) < 46) {
        if (b.t === 'flake') b.px = clamp(b.px + hand.v * 0.5, -260, 260);
        if (b.t === 'leaf') b.vx += hand.v * 0.5;
      }
      if (hand.path > 24) start(2);
    }
    Object.assign(hand, { x, up, t: e.timeStamp });
    go();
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
        Object.assign(ball, { held: false, v: 0, vu: 0, up: 0, x: tapped ? clamp(ball.x + way * 60, 11, barW - 11) : ball.x });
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
    go();
  }
  // One tap on the blue: it plays again, with a star on a clear night and a light in a storm.
  budget.piggy.blue = () => {
    if (!able() || calm()) return;
    start(AGAIN, true);
    if (kind === 'sun' && night()) shot ??= 0;
    if (kind === 'thunder') flicker() && free() && play(() => pet.shelter(true));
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

  // The weather there is, which the piggy goes by too, on the budget and nowhere else.
  budget.sky = {
    set, plays, shed, flicker,
    get kind() {
      return budget.piggy.visiting ? '' : kind;
    },
    get night() {
      return night();
    },
    // What it dresses for, which in a storm is rain; nobody wears sunglasses in the dark.
    get outfit() {
      return { thunder: 'rain', sun: night() ? '' : 'sun' }[kind] ?? kind;
    },
    get has() {
      return !!kind;
    },
    get windy() {
      return windy();
    },
    // New figures are about to roll in: what lies on the digits goes, and the words are measured again after.
    rolls() {
      const week = $('.week', home);
      week.classList.add('rolls');
      setTimeout(() => {
        week.classList.remove('rolls');
        recut();
      }, 1100);
    },
    // The fog about the piggy, blown away.
    part: (dx, up, r) => felt && (part(felt.x + MARGIN + dx, barY - up, r), go()),
    star() {
      if (!calm()) shot ??= 0;
      go();
    },
    // How deep the snow is that it stands in.
    get deep() {
      return snow.length && !budget.piggy.visiting ? level * DEEPEST : 0;
    },
    get level() {
      return level;
    },
    recut, stats, felt: feel, perform,
    // Something of a pile has come to lie there.
    rests() {
      if (!snow.length) return;
      dirty = true;
      go();
    },
    ball: () => ball?.x,
    kick(dir) {
      if (ball) Object.assign(ball, { v: dir * 230, vu: 150 });
      go();
    },
    cloud: () => cloud && [cloud.x - MARGIN, cloud.y],
    get state() {
      return { flash, kind, left, power, bits: bits.length, moving: !!frame };
    },
  };
}
