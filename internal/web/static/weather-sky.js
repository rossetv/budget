'use strict';
// A piece of sky, wherever one is shown, and the small drawings all of the weather is made of.
{
  const { h, calm } = kit;
  const { air } = budget;
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const smooth = (u) => u * u * (3 - 2 * u);
  // The same picture every time, for what stands still.
  const seeded = (seed) => () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;

  const layer = (name) => h(`canvas.wx.wx-${name}`, { 'aria-hidden': 'true' });
  function size(canvas, w, hh) {
    const scale = Math.min(2, devicePixelRatio || 1);
    canvas.width = Math.round(w * scale);
    canvas.height = Math.round(hh * scale);
    Object.assign(canvas.style, { width: `${w}px`, height: `${hh}px` });
    canvas.getContext('2d').setTransform(scale, 0, 0, scale, 0, 0);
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
  // On a pale card the clouds are white with a foot of its own colour, made once for each colour.
  const tinted = new Map();
  const mix = (a, b, t) => `rgb(${a.map((v, i) => Math.round(v + (b[i] - v) * t)).join(' ')})`;
  function paleCloud({ card, deep }, storm) {
    const key = `${card} ${deep} ${storm}`;
    const white = [255, 255, 255];
    if (!tinted.has(key)) tinted.set(key, cloudOf(150, 62, PUFFS, storm ? mix(card, white, 0.72) : '#ffffff', mix(card, deep, storm ? 0.34 : 0.08)));
    return tinted.get(key);
  }
  // Fog has no edge anywhere.
  const mistOf = (rgb) => sprite(240, 84, (c) => {
    c.scale(1, 84 / 240);
    const g = c.createRadialGradient(0, 0, 0, 0, 0, 120);
    [[0, 0.62], [0.35, 0.42], [0.7, 0.12], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(${rgb}/${a})`));
    c.fillStyle = g;
    c.fillRect(-120, -120, 240, 240);
  });
  const mist = mistOf('226 233 252');
  const paleMist = mistOf('255 255 255');
  // A waning moon, cut from its own round.
  const moon = sprite(40, 40, (m) => {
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

  // Where there are words, line by line. A figure's digits stand on reels: only the one in sight counts.
  // root is what they are in, which a selector of what counts. In the window, as the browser has them.
  function words(root, which) {
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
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
      if (el.closest('.sr, .was, [hidden]') || !el.closest(which)) continue;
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

  // ---- what has settled on top of the figures and the picture: along their upper edges, never over them

  // signs are the digits and what stands with them, outer the box they are measured from. It gives runs of an upper
  // edge, a pixel apart: { x, ys, big }.
  function tops(signs, outer) {
    const runs = [];
    const c = document.createElement('canvas');
    [c.width, c.height] = [150, 220];
    const ctx = c.getContext('2d', { willReadFrequently: true });
    const range = document.createRange();
    for (const s of signs) {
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
        if (!run) runs.push((run = { x: box.left - outer.left + x - 10, ys: [], big: size > 40 }));
        run.ys.push(top + y - 20);
      });
    }
    return runs.filter((run) => run.ys.length > 7);
  }

  // tint is that of a pale card, where a drop is of its own colour. One that hangs in a still picture, or falls from the
  // cloud, is as strong as it was made.
  function bit(ctx, b, x, y, tint) {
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
      // Gentle rain is as fast and fainter: slowed, it looks like slow motion.
      const strong = b.own || b.hung ? 1 : air.power * (1 - air.eased * (air.kind === 'thunder' ? 0.2 : 0.25));
      ctx.strokeStyle = tint ? `rgb(${tint.deep.join(' ')}/${b.a * 0.72 * strong})` : `rgb(222 236 255/${b.a * strong})`;
      ctx.lineWidth = 0.9 + b.z * 0.5;
      ctx.beginPath();
      ctx.moveTo(x, y);
      ctx.lineTo(x + b.l * (b.own ? 0 : 0.22), y - b.l);
      ctx.stroke();
    }
  }

  // ---- what has settled on the edge of the list

  // How far down the edge is there: its corners are round.
  const rim = (x, W) => {
    const near = Math.min(x, W - x);
    return near >= 28 ? 0 : 28 - Math.sqrt(Math.max(0, 28 * 28 - (28 - near) ** 2));
  };
  let onEdge = null; // the leaves there may be on it, the first of them first
  // Along the upper edge of a paper W wide, which stands at the y of 0. dark is a paper that is.
  function edge(ctx, W, { dark = false } = {}) {
    const lies = air.lying();
    ctx.save();
    if (lies === 'snow' && air.level > 0) {
      const high = (x) => air.level * (15 + Math.sin(x / 34 + 1) * 2.6 + Math.sin(x / 13) * 0.8) * clamp((Math.min(x, W - x) - 6) / 58, 0, 1) ** 0.8;
      ctx.beginPath();
      ctx.moveTo(4, rim(4, W) + 1);
      for (let x = 4; x <= W - 4; x += 2) ctx.lineTo(x, rim(x, W) - high(x));
      for (let x = W - 4; x >= 4; x -= 2) ctx.lineTo(x, rim(x, W) + 2);
      ctx.closePath();
      const g = ctx.createLinearGradient(0, -16 * air.level - 3, 0, 4);
      g.addColorStop(0, dark ? '#eef3ff' : '#fff');
      g.addColorStop(0.7, dark ? '#ccd8f5' : '#f1f5ff');
      g.addColorStop(1, dark ? '#a3b4dd' : '#cfdcf8');
      ctx.fillStyle = g;
      ctx.fill();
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
      for (const l of onEdge.slice(0, Math.round(5 + air.level * 115)).reverse()) stamp(ctx, leaves[l.s], l.x, rim(l.x, W) - l.up, { r: l.r, k: l.k });
    }
    ctx.restore();
  }

  // What lies on the upper edges `tops` gives, and on a round picture: { x, y, r }.
  function caps(ctx, W, H, tops, face) {
    ctx.clearRect(0, 0, W, H);
    const lies = air.lying();
    if (!(air.level > 0)) return;
    if (lies === 'snow') {
      ctx.fillStyle = '#eef3ff';
      for (const { x, ys: steps, big } of tops) {
        const ys = steps.map((_, i) => {
          const near = steps.slice(Math.max(0, i - 3), i + 4);
          return near.reduce((sum, y) => sum + y, 0) / near.length;
        });
        const top = Math.min(...ys);
        const g = ctx.createLinearGradient(0, top - air.level * 7.5 - 1, 0, top + 1);
        g.addColorStop(0, '#fff');
        g.addColorStop(1, '#b4c7f6');
        ctx.fillStyle = g;
        const high = air.level * (big ? 7.5 : 4) + 0.4;
        const over = (i) => high * clamp(Math.min(i, ys.length - 1 - i) / 6, 0, 1) ** 0.6 * (0.93 + 0.07 * Math.sin((x + i) / 4));
        ctx.beginPath();
        // A hair above the digit, so that its own edge stays to be seen.
        ys.forEach((y, i) => ctx.lineTo(x + i + 0.5, y - 0.8 - over(i)));
        for (let i = ys.length - 1; i >= 0; i--) ctx.lineTo(x + i + 0.5, ys[i] - 0.8);
        ctx.fill();
      }
      if (face) {
        const { x, y, r } = face;
        ctx.fillStyle = '#eef3ff';
        ctx.beginPath();
        for (let a = -1.15; a <= 1.16; a += 0.05) {
          const out = r + 0.5 + air.level * 9 * Math.cos((a / 1.15) * (TAU / 4)) ** 0.9 * (1 + 0.04 * Math.sin(a * 5 + 1));
          ctx.lineTo(x + Math.sin(a) * out, y - Math.cos(a) * out);
        }
        for (let a = 1.15; a >= -1.16; a -= 0.05) ctx.lineTo(x + Math.sin(a) * (r - 0.5), y - Math.cos(a) * (r - 0.5));
        ctx.fill();
      }
    }
    if (lies === 'leaves') {
      const r = seeded(17);
      const spots = tops.flatMap(({ x, ys, big }) => (ys.length > 12 ? [0.3, 0.72].map((u) => [x + ys.length * u, ys[Math.floor(ys.length * u)] - (big ? 2.4 : 2), big ? 0.72 : 0.58]) : []));
      const order = spots.map((spot) => [r(), spot]).sort((a, b) => a[0] - b[0]).map(([, spot]) => spot).slice(0, Math.round(air.level * Math.min(9, spots.length)));
      for (const [x, y, k] of order) stamp(ctx, leaves[Math.floor(r() * 15)], x, y, { r: 1.35 + r() * 0.45 + (r() > 0.5 ? Math.PI : 0), k });
      if (face) [-0.5, 0.12, 0.62, -0.18, 0.36].slice(0, Math.round(0.6 + air.level * 4.4)).forEach((a, i) => stamp(ctx, leaves[(i * 7 + 2) % 15], face.x + Math.sin(a) * (face.r + 1.5 + (i > 2 ? 3 : 0)), face.y - Math.cos(a) * (face.r + 1.5 + (i > 2 ? 3 : 0)), { r: a + 1.5, k: 0.75 }));
    }
  }

  // The drift, or the leaves, along the foot of a card that ends in itself, which stands at the drawing's own y of 0; H is
  // the card's height, and a low card has less snow.
  function foot(ctx, W, H) {
    if (air.lying() === 'leaves') {
      const r = seeded(8);
      for (let i = 0; i < Math.round((8 + air.level * 70) * Math.max(1, W / 390)); i++) {
        const x = i % 3 ? (i % 2 ? W - r() ** 1.5 * 110 : r() ** 1.5 * 110) : r() * W;
        stamp(ctx, leaves[Math.floor(r() * 15)], x, -4 - r() * 7, { r: 1.2 + r() * 0.8 + (r() > 0.5 ? Math.PI : 0), k: 0.75 + r() * 0.2 });
      }
    }
    if (air.lying() !== 'snow' || !(air.level > 0)) return;
    const g = ctx.createLinearGradient(0, -26, 0, 0);
    g.addColorStop(0, '#fff');
    g.addColorStop(1, '#b9c9f2');
    ctx.fillStyle = g;
    ctx.beginPath();
    ctx.moveTo(0, 0);
    for (let x = 0; x <= W; x += 3) ctx.lineTo(x, -air.level * (H < 500 ? 0.55 : 1) * (15 + 9 * (Math.abs(x / W - 0.5) * 2) ** 2.2 + Math.sin(x / 41 + 1) * 2.4 + Math.sin(x / 15) * 0.7));
    ctx.lineTo(W, 0);
    ctx.fill();
  }

  // Where every sky draws its bank of clouds, one after the other, each at its own size.
  const banked = document.createElement('canvas');

  // One piece of sky, as large as `size` has it, standing at x and y in the app's box. sort is `home`, `card` (paper is
  // drawn up over its lower edge), `inset` (it ends in itself), `band` (the low bar over a page) or `full`; pale, one
  // whose words are dark, and then `tint` says in what colours: { deep, card, most }.
  // Two rules keep the page under it as it is. Whatever is lighter or of another colour is wiped away behind every
  // word, by a soft mask cut to the words themselves; and what is laid over the whole of the colour only darkens it.
  budget.skyIn = ({ name, sort, pale = false }) => {
    const [still, moving] = ['still', 'moving'].map(layer);
    const [bright, shade, mask] = [0, 0, 0].map(() => document.createElement('canvas'));
    const M = moving.getContext('2d');
    let [W, H, barY] = [0, 0, 0];

    function measures(to) {
      Object.assign(sky, to);
      ({ W, H, barY } = to);
      for (const canvas of [still, moving, mask]) size(canvas, W, H);
    }

    // The colours of a pale card, or nothing where the sky is on blue.
    const tint = () => (sky.pale ? sky.tint : null);
    // A page's sky is cut to the room there is; the home's, and that of "nothing to show", are as on Budget.
    const paged = () => sky.sort !== 'home' && sky.sort !== 'full';
    const low = () => sky.sort === 'band';

    // Each line of words, a little larger than it is, and soft at its edge.
    const SOFT = 14;
    function cut(lines) {
      sky.lines = lines;
      if (sky.under) sink();
      const m = mask.getContext('2d');
      m.clearRect(0, 0, W, H);
      m.fillStyle = '#000';
      for (const { left: x, top: y, width, height } of lines) {
        // The figure's own line is taller than its digits.
        const inset = height * (height > 40 ? 0.16 : 0.08);
        for (let i = 0; i < SOFT; i++) {
          const out = 3 + ((SOFT - i) / SOFT) ** 1.5 * 24;
          m.globalAlpha = 0.24;
          m.beginPath();
          m.roundRect(x - out, y + inset - out * 0.8, width + out * 2, height - inset * 2 + out * 1.6, Math.min(out + 4, height / 2 + out * 0.7));
          m.fill();
        }
      }
    }
    function wipe(ctx, much = 1) {
      ctx.save();
      ctx.globalCompositeOperation = 'destination-out';
      ctx.globalAlpha = much;
      for (const { canvas, x } of sky.masks) ctx.drawImage(canvas, x, 0, W, H);
      ctx.restore();
    }

    // ---- the sky, which stands still

    // On a pale card it is its own colour that darkens, and it goes on to the foot, thinner.
    const dark = (ctx, top, mid) => {
      const colour = tint()?.deep.join(' ') || '6 9 34';
      const g = ctx.createLinearGradient(0, 0, 0, H);
      g.addColorStop(0, `rgb(${colour}/${top})`);
      g.addColorStop(0.62, `rgb(${colour}/${mid})`);
      g.addColorStop(1, `rgb(${colour}/${tint() ? mid * 0.6 : 0})`);
      ctx.fillStyle = g;
      ctx.fillRect(0, 0, W, H);
    };

    // Hills behind the bar, darker than the sky, so that words over them stand out more and never less.
    const crest = (x, i) => barY - 13 - i * 10 + Math.sin(x / 58 + 1.6 + i * 2.3) * (9 - i * 2) + Math.sin(x / 23 + i) * 1.8;
    function hills(ctx, white) {
      for (const i of [1, 0]) {
        const line = () => {
          ctx.beginPath();
          ctx.moveTo(-4, crest(-4, i));
          for (let x = 0; x <= W + 6; x += 6) ctx.lineTo(x, crest(x, i));
        };
        ctx.save();
        line();
        ctx.lineTo(W + 6, barY + 96);
        ctx.lineTo(-4, barY + 96);
        const g = ctx.createLinearGradient(0, barY - 30, 0, barY + 92);
        const pale = tint();
        const [r, a] = white
          ? [pale ? '255 255 255' : '236 243 255', (0.2 + i * -0.05) * (pale ? 2.4 : 1)]
          : [pale?.deep.join(' ') || '6 9 34', pale ? 0.13 : 0.17];
        g.addColorStop(0, `rgb(${r}/${a})`);
        g.addColorStop(white ? 0.42 : 1, `rgb(${r}/0)`);
        ctx.fillStyle = g;
        ctx.fill();
        ctx.restore();
      }
    }

    // Clouds one before the other, seen through as one.
    function bank(S, s, a, all) {
      if (banked.width !== still.width || banked.height !== still.height) [banked.width, banked.height] = [still.width, still.height];
      const ctx = banked.getContext('2d');
      ctx.resetTransform();
      ctx.clearRect(0, 0, banked.width, banked.height);
      ctx.setTransform(S.getTransform());
      for (const [x, y, k] of all) stamp(ctx, s, x, y, { k });
      S.save();
      S.globalAlpha = a;
      S.drawImage(banked, 0, 0, W, H);
      S.restore();
    }

    // After dark: the moon where nothing is written, and fewer stars the less of the sky there is to see.
    const STARS = { sun: 78, leaves: 60, snow: 46, cloud: 40, fog: 22, rain: 14, thunder: 10 };
    // The first place where no word or picture of somebody comes within 34 to the side of it or 26 above and below, and
    // none if there is none. `words` is what there is of them where that is more than this sky is cut to now.
    function moonAt() {
      const places = paged() ? [[W - 42, 34], [W - 42, 92], [W - 42, 140]] : [[W - 108, 42], [W - 42, 104], [W - 42, 132], [W - 42, 160]];
      const near = sky.words || sky.lines;
      return places.find(([x, y]) => y < barY - 24 && !near.some((r) => x > r.left - 34 && x < r.left + r.width + 34 && y > r.top - 26 && y < r.top + r.height + 26));
    }
    let glints = [];
    function heavens(S) {
      const r = seeded(31);
      const at = moonAt();
      const [mx, my] = at || [-99, -99];
      glints = [];
      for (let i = 0; i < STARS[air.kind]; i++) {
        const [x, y, z] = [r() * W, 6 + r() ** 1.3 * (barY - 36), r()];
        if (Math.hypot(x - mx, y - my) < 30) continue;
        if (z > 0.86) glints.push([x, y, 2 + r() * 1.6, r() * TAU]);
        S.fillStyle = `rgb(255 250 232/${0.35 + z * 0.55})`;
        S.beginPath();
        S.arc(x, y, 0.5 + z * 0.7, 0, TAU);
        S.fill();
      }
      for (const [x, y, k] of glints) sparkle(S, x, y, k, 0.9);
      if (!at) return;
      const veiled = air.rainy() ? 0.45 : air.kind === 'fog' ? 0.6 : 1;
      const g = S.createRadialGradient(mx, my, 10, mx, my, 78);
      [[0, 0.34], [0.4, 0.12], [1, 0]].forEach(([stop, a]) => g.addColorStop(stop, `rgb(255 244 214/${a * veiled})`));
      S.fillStyle = g;
      S.fillRect(0, 0, W, H);
      stamp(S, moon, mx, my, { a: veiled });
    }
    const RAINING = [[150, 0, 1.1], [30, -10, 0.9], [0, 22, 1.1, 128], [0, 144, 0.72, 6], [0, 98, 1.1, 34]];
    // Over a page they hang along the upper edge, so that their feet are above the words of its bar; a card has two more
    // at its side.
    const RAISED = [[84, -13, 0.78], [204, -17, 0.92], [0, 14, 0.72, 30]];
    const BESIDE = [[0, 144, 0.72, 6], [0, 98, 1.1, 34]];
    const placed = (list) => list.map(([x, y, k, off]) => [off === undefined ? x : W - off, y, k]);
    function rainClouds() {
      if (!paged()) return placed(RAINING);
      const all = placed(RAISED);
      for (let x = 420, i = 0; W > 610 && x < W - 190; x += 238, i++) all.push([x, [-12, -18, -8][i % 3], [1, 0.8, 0.9][i % 3]]);
      return low() ? all : [...all, ...placed(BESIDE)];
    }
    // Their colours, and how strongly they show.
    function cloudOfSky(day) {
      if (tint()) return [paleCloud(tint(), air.kind === 'thunder'), 0.92];
      return air.night ? [dusk, air.kind === 'cloud' ? 0.8 : 0.78] : [day, air.kind === 'cloud' ? 0.6 : 0.62];
    }
    const SCENES = {
      thunder(S) {
        SCENES.rain(S);
      },
      fog(S) {
        // Far off it lies along the hills, and does not move.
        const g = S.createLinearGradient(0, barY - (low() ? 30 : 76), 0, barY + 12);
        const pale = !!tint();
        [[0, 0], [0.62, 0.05], [0.82, 0.26], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(${pale ? '255 255 255' : '226 233 252'}/${a * air.thick() * (pale ? 2 : 1)})`));
        S.fillStyle = g;
        S.fillRect(0, 0, W, H);
      },
      snow(S) {
        hills(S, true);
      },
      rain(S) {
        bank(S, ...cloudOfSky(dull), rainClouds());
        // Rain further off, which stays when the near rain has passed.
        const r = seeded(11);
        const from = low() ? 14 : 60;
        const pale = tint()?.deep.join(' ');
        S.lineCap = 'round';
        for (let i = 0; i < (low() ? Math.round(W / 6) : 120); i++) {
          const [x, y, l] = [r() * (W + 40), from + r() * (barY - from + 20), 7 + r() * 9];
          S.strokeStyle = pale ? `rgb(${pale}/${0.14 + r() * 0.16})` : `rgb(214 230 255/${0.12 + r() * 0.16})`;
          S.lineWidth = 0.9;
          S.beginPath();
          S.moveTo(x, y);
          S.lineTo(x - l * 0.22, y + l);
          S.stroke();
        }
      },
      sun(S) {
        if (air.night) return;
        const [x, y, k] = SUN();
        if (y === undefined) return;
        const g = S.createRadialGradient(x, y, 40 * k, x, y, 160 * k);
        [[0, 0.55], [0.3, 0.24], [0.6, 0.07], [1, 0]].forEach(([at, a]) => g.addColorStop(at, `rgb(${tint() ? '255 214 120' : '255 246 226'}/${a})`));
        S.fillStyle = g;
        S.fillRect(0, 0, W, H);
      },
      cloud(S) {
        // Over a page they sway, and are drawn with what moves.
        if (paged()) return;
        bank(S, ...cloudOfSky(fair), [[70, -12, 0.9], [W - 140, 2, 0.95], [W + 4, 156, 0.72], [W - 26, 108, 1.05]]);
      },
      leaves(S) {
        // A branch that comes in at the side; in the low bar, a twig of it.
        const y = 106;
        S.save();
        if (low()) {
          S.translate(W, 20);
          S.scale(0.55, 0.55);
          S.translate(-W, -y);
        }
        Object.assign(S, { strokeStyle: '#2a1430', lineCap: 'round', lineJoin: 'round' });
        const limbs = [[5, `M${W + 8} ${y - 6}C${W - 26} ${y - 4} ${W - 40} ${y + 10} ${W - 62} ${y + 12}`], [2.800, `M${W - 60} ${y + 12}C${W - 78} ${y + 12} ${W - 86} ${y + 26} ${W - 104} ${y + 24}`],
          [2.500, `M${W - 34} ${y + 5}C${W - 48} ${y - 8} ${W - 60} ${y - 8} ${W - 74} ${y - 17}`], [2.400, `M${W - 46} ${y + 10}C${W - 54} ${y + 26} ${W - 48} ${y + 38} ${W - 62} ${y + 48}`], [2, `M${W - 14} ${y - 2}C${W - 16} ${y + 16} ${W - 26} ${y + 24} ${W - 24} ${y + 40}`]];
        for (const [w, d] of limbs) {
          S.lineWidth = w;
          S.stroke(new Path2D(d));
        }
        const r = seeded(5);
        for (const [x, dy] of [[104, 25], [92, 20], [83, 27], [70, 14], [75, -18], [62, -11], [50, -3], [62, 49], [53, 38], [54, 25], [24, 41], [27, 28], [17, 14], [30, 5], [40, 11]]) stamp(S, leaves[Math.floor(r() * 15)], W - x, y + dy, { r: r() * 5, k: 0.85 + r() * 0.35 });
        S.restore();
      },
    };
    const DARKER = { snow: [0.06, 0.1], rain: [0.42, 0.3], cloud: [0.2, 0.14], leaves: [0.14, 0.1], fog: [0.26, 0.2], thunder: [0.5, 0.4] };
    // How much darker the night is than the day.
    const DARK = [0.35, 0.27];
    // What is laid over a pale card, of its own colour, and never more than what its words can bear.
    const PALE = { snow: [0.1, 0.05], rain: [0.18, 0.1], thunder: [0.27, 0.16], fog: [0.12, 0.14], cloud: [0.08, 0.04], leaves: [0.04, 0.02], sun: [0, 0], night: [0.32, 0.22] };
    // Where the sun is, and of what size: smaller where there is less room.
    const SUN = () => (low() ? [W - 36, 28, 0.56] : paged() ? [W - 30, 32, 0.8] : [W - 32, sunY, 1]);
    // On a whole panel it goes straight down from the button in its corner, to where no word or picture is within 12 of
    // its rays. Where there is no such place there is no sun: sunY is then undefined.
    const RAYS = 82; // how far they reach from its middle
    let sunY = 34;
    function sink() {
      const x = W - 32;
      const near = (y) => sky.lines.some((r) => Math.hypot(Math.max(r.left - x, x - r.left - r.width, 0), Math.max(r.top - y, y - r.top - r.height, 0)) < RAYS + 12);
      sunY = sky.under + RAYS;
      while (sunY <= barY - RAYS && near(sunY)) sunY += 4;
      if (sunY > barY - RAYS) sunY = undefined;
    }

    // What is wiped behind the words, on S.
    function lights(S) {
      if (air.night) heavens(S);
      SCENES[air.kind]?.(S);
    }
    // And what only darkens, which is laid under it.
    function darks(ctx) {
      ctx.save();
      ctx.globalCompositeOperation = 'destination-over';
      if (['leaves', 'rain', 'thunder', 'sun', 'fog'].includes(air.kind) || (air.night && air.kind === 'cloud')) hills(ctx, false);
      const day = DARKER[air.kind] || [0, 0];
      const pale = tint();
      let most = air.night ? day.map((a, i) => 1 - (1 - a * 0.35) * (1 - DARK[i])) : day;
      if (pale) most = (air.night ? PALE.night : PALE[air.kind] || day).map((a, i) => Math.min(a, pale.most[i]));
      if (most[0]) dark(ctx, ...most);
      ctx.restore();
    }
    // Where words slide by, each view with a mask of its own, the two are kept as layers and put together about the
    // words where those are now. Any other sky is painted straight, as each layer costs a page time to open.
    const slides = () => !sky.masks.some(({ canvas }) => canvas === mask);
    function paint() {
      if (slides()) {
        for (const [canvas, draws] of [[bright, lights], [shade, darks]]) {
          if (canvas.width !== still.width || canvas.height !== still.height) size(canvas, W, H);
          const ctx = canvas.getContext('2d');
          ctx.clearRect(0, 0, W, H);
          draws(ctx);
        }
        return compose();
      }
      const P = still.getContext('2d');
      P.clearRect(0, 0, W, H);
      lights(P);
      wipe(P);
      darks(P);
    }
    function compose() {
      const P = still.getContext('2d');
      P.clearRect(0, 0, W, H);
      // Pixel for pixel, or it would lose its edge.
      const lay = (canvas) => {
        P.save();
        P.resetTransform();
        P.drawImage(canvas, 0, 0);
        P.restore();
      };
      lay(bright);
      wipe(P);
      P.globalCompositeOperation = 'destination-over';
      lay(shade);
      P.globalCompositeOperation = 'source-over';
    }

    function rays() {
      const [x, y, k] = SUN();
      if (y === undefined) return;
      M.save();
      M.translate(x, y);
      M.scale(k, k);
      M.save();
      const breath = 1 + 0.02 * Math.sin(air.time * 2.2);
      M.rotate(air.turned);
      const [from, to] = tint() ? ['rgb(255 196 74/.95)', 'rgb(255 186 60/.2)'] : ['rgb(255 226 150/.95)', 'rgb(255 214 122/.12)'];
      for (let i = 0; i < 16; i++) {
        M.rotate(TAU / 16);
        const long = i % 2 ? 98 : 84;
        const g = M.createLinearGradient(0, -52, 0, -long);
        g.addColorStop(0, from);
        g.addColorStop(1, to);
        M.fillStyle = g;
        M.beginPath();
        M.moveTo(-5.500, -53);
        M.quadraticCurveTo(0, -long * 1.08 * breath, 5.500, -53);
        M.fill();
      }
      M.restore();
      const g = M.createRadialGradient(-14, -16, 6, 0, 0, 48);
      g.addColorStop(0, '#fff6cf');
      g.addColorStop(0.7, '#ffdc78');
      g.addColorStop(1, '#ffc94a');
      M.fillStyle = g;
      M.beginPath();
      M.arc(0, 0, 47 * breath, 0, TAU);
      M.fill();
      M.restore();
    }

    // ---- fog, which goes by and closes again over what was wiped clear
    // How far it is above the bar, how wide and high, how fast it goes by, and how thick it is: next to nothing behind
    // the words, so that nothing need be cut out of it round them, and all the more under them.
    const BANKS = [[230, 1.7, 1.2, 9, 0.17], [150, 1.6, 1.1, -7, 0.13], [78, 1.7, 0.9, 11, 0.2], [24, 1.5, 0.62, -10, 0.75], [10, 1.4, 0.55, 15, 0.95]];
    const LOW = [[48, 1.5, 0.4, 9, 0.12], [12, 1.5, 0.4, -10, 0.6], [2, 1.4, 0.42, 15, 0.95]];
    // Where there is much sky above the bar, three more, very thin.
    const HIGH_UP = [[380, 1.7, 1.2, -8, 0.15], [530, 1.8, 1.2, 9, 0.13], [680, 1.7, 1.1, -7, 0.1]];
    function fog() {
      const banks = low() ? LOW : sky.sort !== 'home' && barY > 420 ? [...BANKS, ...HIGH_UP] : BANKS;
      const pale = !!tint();
      banks.forEach(([over, kx, k, speed, a], i) => {
        const round = W + 420;
        const many = Math.max(3, Math.round(round / 270));
        for (let n = 0; n < many; n++) {
          const x = (((n * round) / many + i * 97 + air.drift * speed) % round + round) % round - 210;
          stamp(M, pale ? paleMist : mist, x, barY - over, { k, kx, a: Math.min(1, a * air.thick() * (pale ? 1.7 : 1)) });
        }
      });
      clearings(M, 0, 0);
    }
    function clearings(ctx, left_, top) {
      ctx.save();
      ctx.globalCompositeOperation = 'destination-out';
      for (const { x, y, r, a } of sky.holes) stamp(ctx, dot, x - left_, y - top, { k: r / 5.5, a });
      ctx.restore();
    }

    function lightning() {
      // Gentle motion has it less bright.
      const e = (1 - 0.4 * air.eased) * (air.flash < air.SWELLS ? smooth(air.flash / air.SWELLS) : (1 - Math.min(1, (air.flash - air.SWELLS) / air.SINKS)) ** 2);
      const pale = tint();
      M.save();
      M.globalAlpha = (pale ? 0.85 : 0.42) * e;
      for (const [x, y, k] of rainClouds()) stamp(M, lit, x, y, { k });
      M.globalAlpha = 1;
      // The low bar has no height for a bolt, and its glow is nearer.
      const [gx, gy, gr] = low() ? [W - 60, 30, 130] : [W - 40, 120, 190];
      const g = M.createRadialGradient(gx, gy, 0, gx, gy, gr);
      const light = pale ? '255 255 255' : '196 208 255';
      g.addColorStop(0, `rgb(${light}/${(pale ? 0.55 : low() ? 0.3 : 0.22) * e})`);
      g.addColorStop(1, `rgb(${light}/0)`);
      M.fillStyle = g;
      M.fillRect(0, 0, W, paged() ? H : barY);
      Object.assign(M, { lineCap: 'round', lineJoin: 'round' });
      const bolt = new Path2D(`M${W - 30} 128L${W - 42} 152 ${W - 31} 158 ${W - 47} 184 ${W - 37} 189 ${W - 50} 214M${W - 47} 184L${W - 58} 196`);
      // On a pale card the bolt is white with an edge of the card's own colour.
      if (!low()) for (const [w, a] of [[9, 0.1], [4.5, pale ? 0.5 : 0.18], [1.7, pale ? 1 : 0.85]]) {
        M.strokeStyle = `rgb(${pale && w > 2 ? pale.deep.join(' ') : '238 241 255'}/${a * e})`;
        M.lineWidth = w;
        M.stroke(bolt);
      }
      M.restore();
    }

    // ---- a star that falls, on a clear night

    function shootingStar() {
      const u = air.shot / 1.1;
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

    // ---- what falls, as far as it falls here

    const down = new WeakSet(); // those that have come down here, and may fall on elsewhere
    let [seen, begun] = [-9, -1]; // the frame this was last drawn in, and which weather that was
    function drawFalls(from, to) {
      // What is under the floor already as this comes in sight has landed unseen; and as the weather begins none hangs
      // under what the sky ends on; but a page's may yet end lower, as its card grows.
      const [fresh, first] = [air.frames - seen > 1, air.begun !== begun];
      [seen, begun] = [air.frames, air.begun];
      sky.falling = 0;
      for (const b of air.falls) {
        if (down.has(b)) continue;
        const [x, y] = [b.x - sky.x, b.y - sky.y];
        const beside = x < -30 || (b.t !== 'rain' && x > W + 30);
        if (y > (first && !paged() ? barY : sky.floor(b))) {
          down.add(b);
          if (!fresh && !first && !beside) sky.lands(b);
          continue;
        }
        if (beside) continue;
        if (b.t !== 'flake') sky.falling++;
        if (x < W + 30 && y > from - 20 && y < to + 20) bit(M, b, x, y, tint());
      }
    }

    // Standing still, some of what falls hangs in the air, or rain would be a dark sky. The same picture every time.
    function hangs() {
      const many = air.rainy() ? Math.round((W * barY) / 4200) : air.kind === 'leaves' ? 7 : 0;
      const r = seeded(43);
      for (let i = 0; i < many; i++) {
        const [x, y, z] = [r() * W, 10 + r() * (barY - 16), r()];
        const b = air.rainy()
          ? { t: 'rain', hung: true, z: 0.3 + z * 0.7, l: 10 + r() * 9, a: 0.4 + r() * 0.3 }
          : { t: 'leaf', s: Math.floor(r() * 15), k: 0.6 + z * 0.45, r: r() * 6, p: r() * TAU, a: 1 };
        bit(M, b, x, y, tint());
      }
    }

    function draw([from, to] = [0, H]) {
      M.clearRect(0, 0, W, H);
      M.save();
      M.beginPath();
      M.rect(0, from, W, to - from);
      M.clip();
      if (air.kind === 'sun' && !air.night) rays();
      if (air.night) for (const [x, y, k, p] of glints) {
        const a = Math.max(0, Math.sin(air.glint * 2.1 + p)) * air.power * (1 - 0.6 * air.eased);
        if (a > 0.05) sparkle(M, x, y, k * (1 + a * 0.7), a);
      }
      if (air.shot !== null) shootingStar();
      if (air.kind === 'fog') fog();
      if (air.flash !== null) lightning();
      // Each sways 14 to either side, once in 20 seconds of full motion, not in step.
      if (air.kind === 'cloud' && paged()) {
        const [cloud, a] = cloudOfSky(fair);
        rainClouds().forEach(([x, y, k], i) => stamp(M, cloud, x + 14 * Math.sin((air.sway * TAU) / 20 + i * 1.7), y, { k, a }));
      }
      drawFalls(from, to);
      if (calm()) hangs();
      sky.also(M);
      // Fog closes about the words of a page, and is thinner there; on Budget it goes by untouched.
      if (air.kind !== 'fog') wipe(M);
      else if (sky.sort !== 'home') wipe(M, 0.6);
      M.restore();
    }

    const sky = {
      name, sort, pale, still, moving,
      x: 0, y: 0, W: 0, H: 0, barY: 0,
      tint: null,
      lines: [], // what it was last cut to
      under: 0, // how far down the sun has to stay clear of a button in its corner
      words: null, // or what the moon stays clear of, where that is more
      masks: [{ canvas: mask, x: 0 }],
      holes: [], // where the fog is wiped clear: { x, y, r, a }
      falling: 0, // how many drops and leaves are still on their way down here
      size: measures,
      cut, paint, compose, draw, clearings,
      // How far down one goes here, and what it does as it gets there. It falls on, since another sky may still show it.
      floor: () => barY,
      lands() {},
      // What a place draws of its own in the sky, behind the words.
      also() {},
    };
    return sky;
  };

  // Where something stands in the app's box, however far the screen it is on has slid.
  function at(el) {
    let [x, y] = [0, 0];
    for (let one = el; one && one !== budget.app; one = one.offsetParent) {
      x += one.offsetLeft - (one === el ? 0 : one.scrollLeft);
      y += one.offsetTop - (one === el ? 0 : one.scrollTop);
    }
    return { x, y };
  }

  budget.skyArt = { size, at, layer, stamp, sparkle, bit, words, tops, edge, caps, foot, sprites: { dot, crystal, leaves, fair, dull, dusk, lit, mist, moon, pigCloud } };
}
