'use strict';
// A piece of sky, wherever one is shown, and the small drawings all of the weather is made of.
{
  const TAU = Math.PI * 2;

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

  budget.skyArt = { stamp, sparkle, words, tops, sprites: { dot, crystal, leaves, fair, dull, dusk, lit, mist, pigCloud } };
}
