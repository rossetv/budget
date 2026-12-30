'use strict';
// The sky on the pages over the home, on "nothing to show" and on the panels that fill the window. Each is one more
// window onto the weather there is, so that nothing starts again as a page slides in or is dragged back. It takes no
// touch, and is drawn only while in sight.
{
  const { $, $$, h, calm } = kit;
  const { air, app, home, skyArt } = budget;
  const LIP = 28; // how far the paper is drawn up over a sky
  const ABOVE = 24; // the edge's drawing begins so far above the paper
  const HIGH = 60; // and is so high, as the drift along a foot is
  const BAR = 60; // of a phone's bar, which hides what goes under it once the page is scrolled
  const STILL = 250; // milliseconds that what a page shows stays put before it is cut to anew
  // Fields, controls, charts and pictures are kept clear as words are, whole.
  const KEEP = 'svg, img, input, select, textarea, .seg, .segment, .am-bars, .sh-plot, .bar, .me, .av';
  // What changes at every step, and the weather's own: none of it is a reason to cut anew.
  const BUSY = '.pet, .sh-plot, .am-bars, .wx';

  const spots = new Set();
  const computer = () => app.clientWidth >= 760 && app.clientHeight >= 560;
  // Only the weather's own drawings go in and out, or something changes within what changes all the time.
  const own = (node) => node.nodeType === 1 && node.matches('.wx');
  const tells = ({ target, addedNodes, removedNodes, type, attributeName }, el) => {
    const at = target.nodeType === 1 ? target : target.parentElement;
    if (at.closest(BUSY)) return false;
    // The page's own class only says how far it is scrolled.
    if (type === 'attributes') return attributeName === 'hidden' || at !== el;
    return type !== 'childList' || ![...addedNodes, ...removedNodes].every(own);
  };

  // Where the sky goes on what is shown now: in a card, or in the bar of a page with none, or over all of a panel.
  function hostOf({ el, page, panel }) {
    if (panel) return { sort: 'full', host: $(':scope > .slab', el) };
    if (!page) return home.classList.contains('new') && { sort: 'full', host: el };
    const card = $$('.deck-card', el).find((one) => one.offsetHeight);
    if (!card) {
      const host = $('.lead-sky', el);
      return host && { sort: 'band', host, paper: $('.lead-lip', host) };
    }
    const body = $('.deck-body', el);
    const over = body && parseFloat(getComputedStyle(body).marginTop) < 0;
    return { sort: over ? 'card' : 'inset', host: card, paper: over && body };
  }

  // What is folded away has its place all the same.
  const visible = (el) => getComputedStyle(el).visibility === 'visible';
  // Adds what is kept clear under root, from the corner of a sky that stands at left and top in the window.
  function keep(all, root, left, top) {
    const rects = skyArt.words(root, '*', visible);
    for (const one of $$(KEEP, root)) {
      if (one.closest('.pet, .wx')) continue;
      const r = one.getBoundingClientRect();
      if (r.width < 2 || r.height < 6 || !visible(one)) continue;
      // In slices, or the soft edge of a tall box would be cut as deep as that of a large figure.
      for (let y = 0; y < r.height; y += 40) rects.push({ left: r.left, top: r.top + y, width: r.width, height: Math.min(40, r.height - y) });
    }
    for (const r of rects) all.push({ left: r.left - left, top: r.top - top, right: r.left - left + r.width, width: r.width, height: r.height });
    return all;
  }

  function boxes({ el, page, panel }, { sort, host }, outer) {
    const lead = $('.lead', el);
    const all = [];
    const full = panel ? ':scope > :not(.slab)' : ':scope > .full, :scope > .acct';
    if (sort === 'full') for (const root of $$(full, el)) keep(all, root, outer.left, outer.top);
    else if (sort === 'band') keep(all, lead, outer.left, outer.top);
    else {
      keep(all, host, outer.left, outer.top);
      // The bar lies over a phone's card and stays at the top as that scrolls: it is cut where it stands at the start.
      const over = lead && lead.getBoundingClientRect();
      if (page && over && over.bottom > outer.top && over.right > outer.left && over.left < outer.right) {
        keep(all, lead, outer.left, el.getBoundingClientRect().top + skyArt.at(host).y + el.scrollTop);
      }
    }
    return all;
  }

  // The upper edges of the figures. They are one run of text each, and the edges are taken sign by sign, so each sign
  // is set again over itself, unseen, for as long as that takes.
  function topsOf(figs, host) {
    const outer = host.getBoundingClientRect();
    const range = document.createRange();
    const signs = [];
    for (const fig of figs) {
      const walk = document.createTreeWalker(fig, NodeFilter.SHOW_TEXT);
      while (walk.nextNode()) {
        const text = walk.currentNode;
        const { fontFamily, fontSize, fontWeight, fontVariantNumeric, letterSpacing } = getComputedStyle(text.parentElement);
        for (let i = 0; i < text.length; i++) {
          if (!/[\d€$£]/.test(text.data[i])) continue;
          range.setStart(text, i);
          range.setEnd(text, i + 1);
          const r = range.getBoundingClientRect();
          const sign = document.createElement('span');
          sign.className = 'wx wx-sign';
          sign.textContent = text.data[i];
          Object.assign(sign.style, { fontFamily, fontSize, fontWeight, fontVariantNumeric, letterSpacing, left: `${r.left - outer.left}px`, top: `${r.top - outer.top}px`, lineHeight: `${r.height}px`, height: `${r.height}px` });
          signs.push(sign);
        }
      }
    }
    host.append(...signs);
    const tops = skyArt.tops(signs, outer);
    for (const sign of signs) sign.remove();
    return tops;
  }

  const rgb = (colour) => colour.match(/[\d.]+/g).slice(0, 3).map(Number);
  // One whose words are dark is a pale one.
  function isPale(el) {
    const [r, g, b] = rgb(getComputedStyle(el).color);
    return 0.2126 * r + 0.7152 * g + 0.0722 * b < 128;
  }

  const bright = ([r, g, b]) => {
    const lin = (c) => (c <= 10.31 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4);
    return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  };
  // How much of the words' own colour may lie on a card so that they still read, at 4.7 to 1, where the card is `white`
  // of the way to white.
  function most(deep, own, white) {
    const reads = (a) => (bright(own.map((v, i) => (v + (255 - v) * white) * (1 - a) + deep[i] * a)) + 0.05) / (bright(deep) + 0.05) >= 4.7;
    let a = 0.4;
    while (a > 0.02 && !reads(a)) a -= 0.01;
    return a;
  }
  // The colours a pale card's sky is drawn in: a person's two. Read anew each time, as the theme may have changed.
  function tintOf(el) {
    if (!el.closest('.sw-person')) return null;
    const probe = h('i.wx', { hidden: true });
    el.append(probe);
    const read = (name) => {
      probe.style.color = `var(${name})`;
      return rgb(getComputedStyle(probe).color);
    };
    const [deep, card] = [read('--say'), read('--floor')];
    probe.remove();
    // Half way down the card is whiter than at its foot, by what is laid over its floor.
    return { deep, card, most: [most(deep, card, 0.5), most(deep, card, 0.24)] };
  }

  // Any colour the page gives, as a canvas paints it: the bar's own is a mix of two.
  function painted(colour) {
    const ctx = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
    ctx.fillStyle = colour;
    ctx.fillRect(0, 0, 1, 1);
    return [...ctx.getImageData(0, 0, 1, 1).data.slice(0, 3)];
  }

  function fitCanvas(canvas, w, hh) {
    if (canvas.style.width !== `${w}px` || canvas.style.height !== `${hh}px`) skyArt.size(canvas, w, hh);
  }

  // A panel that fills the window covers all else, so only the receipt photo covers it.
  const covered = (spot) => (spot.panel ? !!$('.viewer:not([inert])', budget.sheet) : budget.covered(spot.page ? spot.el : home));
  const atRest = (spot) => !spot.page || spot.page.x === 0;
  // The large ones, each page's own. An amount that is typed is a field: the unseen copy that sizes it is measured.
  const FIGURES = '.fig, .sw-followed, .sw-typed:not(:has(input:placeholder-shown)), .sw-figure b:not(.sw-words)';
  const figures = (host) => $$(FIGURES, host).filter((fig) => fig.offsetHeight);
  const wording = (host) => figures(host).map((fig) => fig.textContent).join();
  // Snow lies on a figure where paper is drawn up under its card, and on a computer on the cards of pages in colour and
  // of Search too. The cards of Plan, Trends and Goals stay bare.
  const capped = ({ sort }, el) => sort === 'full' || sort === 'card' || (sort === 'inset' && computer() && !!$(':scope > :is(.sw, .srch)', el));

  // What has settled, which is as deep as the weather.
  function lie(spot) {
    const { sky, edge, foot, caps } = spot;
    const { W, H } = sky;
    if (edge.isConnected) {
      const ctx = edge.getContext('2d');
      ctx.clearRect(0, 0, W, HIGH);
      ctx.save();
      ctx.translate(0, ABOVE);
      skyArt.edge(ctx, W, { dark: spot.dark });
      ctx.restore();
    }
    if (foot.isConnected) {
      const ctx = foot.getContext('2d');
      ctx.clearRect(0, 0, W, HIGH);
      ctx.save();
      ctx.translate(0, HIGH);
      skyArt.foot(ctx, W, H);
      ctx.restore();
    }
    if (caps.isConnected) skyArt.caps(caps.getContext('2d'), W, H, spot.tops, spot.face);
  }
  // Once the page has come to rest: what lies on the figures has to be measured sign by sign.
  function settleFigures(spot) {
    spot.due = false;
    const host = spot.sky.still.parentNode;
    if (!host) return;
    spot.tops = atEnd(spot, () => topsOf(figures(host), host));
    lie(spot);
  }

  function clear(spot) {
    const { sky, edge, foot, caps, bar } = spot;
    for (const canvas of [sky.still, sky.moving, edge, foot, caps]) canvas.remove();
    for (const canvas of bar ? [bar.sky.still, bar.sky.moving] : []) canvas.remove();
  }

  // Sizing empties a canvas, which would be seen, so only a sky that has changed is sized.
  function place(sky, host, to) {
    const at = { ...skyArt.at(host), ...to };
    if (at.W === sky.W && at.H === sky.H && at.barY === sky.barY) Object.assign(sky, at);
    else sky.size(at);
  }

  // The bar that stands over a phone's card once that is scrolled has a sky of its own, so that the weather stays.
  // It ends straight, and nothing lies on it.
  function barOf(spot) {
    const sky = budget.skyIn({ name: `${spot.place.name}-bar`, sort: 'band' });
    sky.still.classList.add('wx-bar');
    sky.moving.classList.add('wx-bar');
    const bar = {
      name: sky.name,
      sky,
      seen() {
        const lead = sky.still.parentNode;
        if (!air.kind || !lead?.isConnected || !spot.el.classList.contains('tight') || computer() || covered(spot)) return null;
        Object.assign(sky, skyArt.at(lead));
        return [0, sky.H];
      },
      step() {},
      draw: (seen) => sky.draw(seen),
    };
    air.places.add(bar);
    return bar;
  }

  function draw(spot) {
    const seen = spot.place.seen();
    if (seen) spot.sky.draw(seen);
  }

  // Made only once the card has been scrolled, so that a page does not open the slower for it.
  function fitBar(spot) {
    const { lead } = spot;
    if (!lead || !(spot.bar || spot.tight)) {
      spot.bar?.sky.still.remove();
      spot.bar?.sky.moving.remove();
      return;
    }
    const room = lead.getBoundingClientRect();
    const [W, H] = [lead.offsetWidth, lead.offsetHeight];
    const lines = keep([], lead, room.left, room.top);
    // Only a card's bar can be pale: the one of Goals, Plan and Trends is blue, though its words may still be on their
    // way from dark to white.
    const pale = spot.sky.sort === 'card' && isPale(lead);
    const tint = pale ? tintOf(lead) : null;
    // The bar is paler than its card, and flat: what may lie on it is by its own colour, with the hills, which are as
    // high as its words, already on it.
    if (tint) {
      const under = painted(getComputedStyle(lead, '::before').backgroundColor).map((v, i) => v * 0.87 + tint.deep[i] * 0.13);
      tint.most = Array(2).fill(most(tint.deep, under, 0));
    }
    spot.bar ||= barOf(spot);
    const { sky } = spot.bar;
    Object.assign(sky, { pale, tint });
    place(sky, lead, { W, H, barY: H });
    if (sky.still.parentNode !== lead) lead.append(sky.still, sky.moving);
    sky.cut(lines);
    sky.paint();
  }

  // What makes a card's height travel to where it ends up, as when what a page read takes the place of its bones.
  const travels = (host) => host.getAnimations().find((one) => one.effect.getKeyframes().some((frame) => 'height' in frame));
  // Gives what read() finds with all of the page where it ends up. What a script moves stands there as soon as its motion
  // has let go of it, and is back on its way before anything is drawn. No mark is left that would be taken for news.
  function atEnd({ el }, read) {
    const moving = el.getAnimations({ subtree: true }).filter((one) => one.constructor === Animation && one.effect.target);
    const targets = moving.map((one) => one.effect.target);
    for (const one of moving) one.effect.target = null;
    el.classList.add('wx-measures');
    const found = read();
    el.classList.remove('wx-measures');
    moving.forEach((one, i) => (one.effect.target = targets[i]));
    return found;
  }

  // The card is of another height than its sky. The browser tells before it draws the frame, so the sky ends where the
  // card does on each; the words are taken to be as far on their way as its edge is.
  function follow(spot) {
    const { sky, glide } = spot;
    const host = sky.still.parentNode;
    if (!host) return;
    const [W, H] = [host.offsetWidth, host.offsetHeight];
    if (W === sky.W && H === sky.H) return;
    if (covered(spot)) return void (spot.stale = true);
    // What unfolds with it is there to be read from the first frame on.
    const to = !glide && hostOf(spot);
    const lines = to?.host === host ? atEnd(spot, () => boxes(spot, to, host.getBoundingClientRect())) : sky.lines;
    sky.size({ ...skyArt.at(host), W, H, barY: H - (sky.H - sky.barY) });
    sky.cut(glide ? glide.lines((H - glide.from) / (glide.to - glide.from)) : lines);
    sky.paint();
    draw(spot);
    if (!glide) later(spot);
    else if (H === glide.to) {
      spot.glide = null;
      if (spot.due && atRest(spot)) settleFigures(spot);
    }
  }
  // Between where the lines are and where they end up. Where they are not the same ones, they count as there already.
  const between = (now, end) => (far) =>
    now.length !== end.length ? end : end.map((line, i) => ({ ...line, left: line.left + (now[i].left - line.left) * (1 - far), top: line.top + (now[i].top - line.top) * (1 - far) }));

  // Puts the sky where it goes on what is shown now, and cuts it to where the words of that come to rest, so that it
  // can be done at any moment of their way. Only while the card's height travels is it cut to where they are by then.
  // All is read before anything is written.
  function fit(spot) {
    clearTimeout(spot.timer);
    spot.stale = false;
    spot.tight = spot.el.classList.contains('tight');
    const to = air.kind && hostOf(spot);
    if (!to) return clear(spot);
    const { sky, el, edge, foot, caps } = spot;
    const { sort, host, paper } = to;
    const [W, H] = [host.offsetWidth, host.offsetHeight];
    const barY = sort === 'card' || sort === 'band' ? H - LIP : H;
    const end = atEnd(spot, () => {
      const outer = host.getBoundingClientRect();
      const me = sort === 'full' && !spot.panel && $('.me', el)?.getBoundingClientRect();
      const shut = spot.panel && $(':scope > .shut', el)?.getBoundingClientRect();
      return {
        tall: host.offsetHeight,
        lines: boxes(spot, to, outer),
        face: me ? { x: me.left - outer.left + me.width / 2, y: me.top - outer.top + me.height / 2, r: me.width / 2 } : null,
        close: shut ? { x: shut.left - outer.left, y: shut.top - outer.top + shut.height / 2 } : null,
      };
    });
    spot.face = end.face;
    const lines = end.tall === H ? end.lines : boxes(spot, to, host.getBoundingClientRect());
    spot.glide = end.tall === H ? null : { motion: travels(host), from: H, to: end.tall, lines: between(lines, end.lines) };
    const pale = (sort === 'card' || sort === 'inset') && isPale(host);
    const tint = pale ? tintOf(host) : null;
    // Where a card goes under the bar, as on a phone, the bar takes the card's colour there.
    spot.lead = sort === 'card' || (sort === 'inset' && !computer()) ? $('.lead', el) : null;
    spot.dark = !!paper && getComputedStyle(paper).backgroundColor !== 'rgb(255, 255, 255)';
    spot.words = wording(host);
    spot.key = key();

    Object.assign(sky, { sort, pale, tint, close: end.close });
    place(sky, host, { W, H, barY });
    if (sky.still.parentNode !== host) {
      const blue = $(':scope > .sky', host);
      if (blue) blue.after(sky.still, sky.moving);
      else host.prepend(sky.still, sky.moving);
      spot.sizes.disconnect();
      spot.sizes.observe(host);
    }
    // Along the edge of the paper drawn up over it, or else along its own foot, behind the words.
    const onPaper = sort === 'card' || sort === 'band';
    if (onPaper) {
      fitCanvas(edge, W, HIGH);
      if (edge.parentNode !== host) host.append(edge);
      foot.remove();
    } else {
      // Nothing lies along a panel that scrolls: its words go down to the foot.
      if (spot.panel && $(':scope > .sheet-body.scrolls', el)) foot.remove();
      else {
        fitCanvas(foot, W, HIGH);
        if (foot.parentNode !== host) sky.moving.after(foot);
      }
      edge.remove();
    }
    // Nothing lies on what a panel shows: its figure flies in and its piggy dances there.
    if (capped(to, el) && !spot.panel) {
      fitCanvas(caps, W, H);
      if (caps.parentNode !== host) host.append(caps);
    } else caps.remove();
    sky.cut(lines);
    sky.paint();
    fitBar(spot);
    spot.tops = [];
    if (caps.isConnected && atRest(spot) && !spot.glide) settleFigures(spot);
    else {
      spot.due = caps.isConnected;
      lie(spot);
    }
    draw(spot);
    if (spot.bar) drawBar(spot);
    // With less motion it is painted as it stands, and nothing is booked.
    if (!calm()) air.go();
  }

  const key = () => `${air.kind} ${air.night} ${air.begun} ${air.lying()}`;
  // Once it has come to rest; and not while nobody can see it.
  function later(spot) {
    clearTimeout(spot.timer);
    spot.timer = setTimeout(() => {
      if (!atRest(spot) || covered(spot)) spot.stale = true;
      else fit(spot);
    }, STILL);
  }

  function drawBar({ bar }) {
    const seen = bar.seen();
    if (seen) bar.sky.draw(seen);
  }

  function changed(spot, records) {
    // As the bar comes and goes, both are drawn at once, or one would be bare until the next frame.
    const tight = spot.el.classList.contains('tight');
    if (tight !== spot.tight) {
      spot.tight = tight;
      if (tight && !spot.bar && air.kind) {
        fitBar(spot);
        if (!calm()) air.go();
      }
      draw(spot);
      if (spot.bar) drawBar(spot);
    }
    if (!records.some((record) => tells(record, spot.el)) || !air.kind) return;
    // What was drawn again threw the sky out with it: it is put back before the next frame.
    const to = hostOf(spot);
    if ((to?.host ?? null) !== spot.sky.still.parentNode) return fit(spot);
    if (!to) return;
    // Snow does not stay where a figure no longer is.
    if (spot.words !== wording(to.host) && spot.caps.isConnected) {
      spot.tops = [];
      lie(spot);
    }
    // While the page slides, or where its card is or gets another height, words would be crossed until then.
    const motion = travels(to.host);
    const now = motion ? motion !== spot.glide?.motion : !atRest(spot) || to.host.offsetHeight !== spot.sky.H;
    if (now && !covered(spot)) fit(spot);
    else later(spot);
  }

  function add(name, el, page, panel = false) {
    const sky = budget.skyIn({ name, sort: page ? 'card' : 'full' });
    // Nothing lands on a page: it falls on behind the paper, and is there still when that sinks.
    if (page) sky.floor = () => Infinity;
    const [edge, foot, caps] = ['edge', 'foot', 'caps'].map(skyArt.layer);
    edge.classList.add('wx-page');
    const spot = { el, page, panel, sky, edge, foot, caps, tops: [], face: null, key: '', tight: false, glide: null };
    spot.place = {
      name,
      sky,
      seen() {
        const host = sky.still.parentNode;
        if (!air.kind || !host?.isConnected || covered(spot) || (!page && !panel && !home.classList.contains('new'))) return null;
        const at = skyArt.at(host);
        Object.assign(sky, at);
        const hidden = page && !computer() && sky.sort !== 'band' && el.classList.contains('tight') ? BAR : 0;
        const [from, to] = [Math.max(0, hidden - at.y), Math.min(sky.H, app.clientHeight - at.y)];
        return to > from ? [from, to] : null;
      },
      step() {},
      draw: (seen) => sky.draw(seen),
    };
    spot.sizes = new ResizeObserver(() => follow(spot));
    spot.watch = new MutationObserver((records) => changed(spot, records));
    spot.watch.observe(el, { subtree: true, childList: true, characterData: true, attributeFilter: ['hidden', 'class'] });
    spots.add(spot);
    air.places.add(spot.place);
    return spot;
  }

  budget.pageMoves.on((what, p) => {
    if (what === 'opened') fit(add(`page-${p.name}`, p.el, p));
    if (what !== 'slid') air.opens();
    catchUp();
  });
  // What was put off while a page slid, or while nobody could see it, is made up for once it rests in sight.
  function catchUp() {
    for (const spot of spots) {
      if (!atRest(spot) || covered(spot)) continue;
      if (spot.stale) fit(spot);
      else if (spot.due && !spot.glide) settleFigures(spot);
    }
  }
  // The receipt photo, and a sheet that fills the window, cover a page with no page moving.
  new MutationObserver(catchUp).observe(budget.sheet, { subtree: true, childList: true, attributeFilter: ['inert'] });
  // A page or a panel that has gone takes its place with it.
  function gone() {
    for (const spot of spots) {
      if (!(spot.page || spot.panel) || spot.el.isConnected) continue;
      clearTimeout(spot.timer);
      spot.watch.disconnect();
      spot.sizes.disconnect();
      spots.delete(spot);
      air.places.delete(spot.place);
      if (spot.bar) air.places.delete(spot.bar);
      // What a panel covered comes back as a page does, unless a sheet has taken its place.
      if (spot.panel && !$(':scope > .panel', budget.sheet)) air.opens();
    }
  }
  new MutationObserver(gone).observe(app, { childList: true });
  // The recap and a reached goal fill the window in the blue of the bar, and have the sky of "nothing to show".
  function hang(panel) {
    if (!panel.isConnected || panel.inert || [...spots].some((spot) => spot.el === panel)) return;
    const spot = add('panel', panel, null, true);
    // Its words are cut round anew once they have been scrolled.
    $(':scope > .sheet-body', panel).addEventListener('scroll', () => later(spot), { passive: true });
    fit(spot);
    air.opens();
  }
  new MutationObserver(() => {
    gone();
    const panel = $(':scope > .panel:is(.recap, .gl-done)', budget.sheet);
    // Once its first frame is out, so that painting does not hold up the way it comes in.
    if (panel) requestAnimationFrame(() => setTimeout(hang, 0, panel));
  }).observe(budget.sheet, { childList: true });

  // "Nothing to show", which is the home itself.
  const alone = add('first', $('.first', home), null);
  new MutationObserver(() => (home.classList.contains('new') ? later(alone) : clear(alone))).observe(home, { attributeFilter: ['class'] });

  air.hears(() => {
    for (const spot of spots) {
      if (!air.kind) clear(spot);
      else if (covered(spot)) spot.stale = true;
      else if (calm() || spot.key !== key() || !spot.sky.still.isConnected) fit(spot);
      else lie(spot);
    }
  });
  const again = () => spots.forEach(later);
  addEventListener('resize', again);
  document.fonts.addEventListener('loadingdone', again);
  // A pale card is another in the dark.
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => spots.forEach(fit));
}
