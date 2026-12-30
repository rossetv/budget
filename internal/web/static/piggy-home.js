'use strict';
// Where the piggy lives: the one place it is in, how it comes there, its moods, and the coins that fly to and
// from it. What it does under a hand is in piggy-touch.js.
{
  const { $, $$, h, calm, drawing, vars } = kit;
  const { view, app, cap, wide } = budget;

  // Seconds a scene waits for the piggy to be somewhere it can play it; a first entrance takes about four.
  const PATIENCE = 6;
  // Half its width, which keeps it on the bar it stands on.
  const HALF = 21;
  // Seconds untouched before it yawns and sleeps.
  const DOZE = 28;
  const coinArt = drawing(`<svg viewBox="-6 -6 12 12" width="17" height="17">${Piggy.COIN}</svg>`);

  // In a shadow tree, so that what it throws about is no change to the sheet or page it stands in.
  const holder = h('.pet', { 'aria-hidden': 'true' });
  const box = document.createElement('div');
  holder.attachShadow({ mode: 'open' }).append(box);
  const pet = new Piggy(box);
  // On the reconnect card it is cut off at the card's edge, to come round it.
  const room = h('.pet-room');

  let here = null; // the place it is in
  let ready = false; // the page's own entrance comes first
  let waited = 0;
  let entering = false;
  let met = false; // whether it has come in once
  let greeted = false; // whether it has come onto the card that asks to reconnect, for as long as that is asked
  let playing = 0; // the scene under way
  let turns = 0;
  let pending = null; // a scene that waits for it to have come in
  let waiting = 0; // for how many seconds
  let felt = 'fine'; // the mood the figures last gave it
  let idle = 0;
  let due = 0; // seconds until the next look at the page
  let looking = 0; // the frame asked for, while it looks every frame
  let until = 0;
  let still = 0; // since when its place has not moved
  let resting = ''; // where a page that slides in had it
  let ducking = 0; // until when it is on its way down
  let watched = null; // the coin it follows with its eyes
  let free = null; // out of its place and loose on the whole app: what it stands on there
  let costume = null; // what it is dressed up as, and until when
  let lasting = null; // an outfit it keeps for as long as something lasts
  let pulled = false; // whether the page is being pulled down over its head

  // Puts another scene, or none, in the place of the one that waits, and tells that one it will not be played.
  function unwait(next = null) {
    const gone = pending;
    pending = next;
    if (gone !== next) gone?.dropped?.();
  }

  const safe = (work) => {
    try {
      work();
    } catch (error) {
      console.error(error);
    }
  };

  // ---- the places

  // The share of the bar that is filled, which is where what is left ends, or what was spent.
  function filled() {
    const ends = $$('.foot .bar i', budget.home).map((part) => {
      const size = parseFloat(part.style.getPropertyValue('--v')) || 0;
      return size > 0 ? (parseFloat(part.style.getPropertyValue('--l')) || 0) + size : 0;
    });
    return Math.min(100, Math.max(0, ...ends)) / 100;
  }

  const clamp = (value, low, high) => Math.max(low, Math.min(high, value));

  let had = 0; // the size the figures last gave it

  // How it is built: -1 when next to nothing of the budget is left for the days still to come, and 1 with a season's
  // budget of Extra to spare. Always against the household's own budget, never by an amount.
  function fed() {
    const { budget: planned, first, last, now } = view.page.period;
    // Money that is late leaves no budget to judge by, so it stays as it was.
    if (now?.expected) return had;
    return (had = size(planned, first, last, now));
  }

  function size(planned, first, last, now) {
    const days = kit.daysBetween(first, last) + 1;
    if (!now || !(planned > 0) || !(days > 0)) return 0;
    const day = planned / days;
    const left = Math.max(1, kit.daysBetween(view.page.today, last) + 1);
    const enough = now.budgetLeft / (day * left);
    // With nothing left it is a skeleton, which is drawn thin, whatever is said to come.
    if (now.budgetLeft <= 0) return -1;
    // Where the pace says that some will be left, it does not slim. With no pace (a daily budget, or a bank no longer
    // connected) there is no forecast to go by, so only a little.
    const worst = now.pace ? (now.pace.kind === 'left' ? 0 : 1) : 0.35;
    const slim = Math.min(worst, clamp((0.9 - enough) / 0.6, 0, 1));
    if (slim > 0) return -slim;
    return clamp(Math.log2(1 + Math.max(0, now.extra || 0) / day / 7) / Math.log2(1 + 90 / 7), 0, 1);
  }
  const textRight = (el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return range.getBoundingClientRect().right;
  };

  function sheetSpot() {
    const panel = !budget.sheet.hidden && $('.panel:not([data-leaving])', budget.sheet);
    if (!panel) return null;
    const sun = panel.classList.contains('gl-done') && $('.gl-sun', panel);
    if (sun) {
      const ground = $('.ground', sun);
      if (!ground) return null;
      const outer = sun.getBoundingClientRect();
      return { name: 'sun', host: sun, x: sun.clientWidth / 2, y: ground.getBoundingClientRect().top - outer.top };
    }
    // Only a purchase has fields to change.
    return $('.edits', panel) ? { name: 'sheet', host: panel, x: 58, y: 1 } : null;
  }

  function pageSpot(page) {
    const total = $('.gl-figures .gl-total', page);
    if (total) {
      const host = total.parentElement;
      const outer = host.getBoundingClientRect();
      const bar = total.getBoundingClientRect();
      const end = $('i', total).getBoundingClientRect().right - bar.left;
      const x = bar.left - outer.left + clamp(end - 12, HALF, bar.width - HALF);
      return { name: 'goals', host, page, x, y: bar.top - outer.top };
    }
    const bars = $('.ip-bars', page);
    const column = bars && $('.ip-current', bars);
    if (!column) return undefined;
    const outer = bars.getBoundingClientRect();
    const part = $$('i', column).find((el) => el.offsetHeight > 1);
    const top = part ? part.getBoundingClientRect().top : column.getBoundingClientRect().bottom;
    const across = column.getBoundingClientRect();
    return { name: 'trends', host: bars, page, x: across.left + across.width / 2 - outer.left, y: top - outer.top };
  }

  // Where it belongs now: what it stands in, the middle of its feet and the height of the ground. null: nowhere;
  // undefined: it stays where it is.
  function spot() {
    const sheet = sheetSpot();
    if (sheet) return sheet;
    if (budget.stack.length) return budget.deck?.pageSpot?.(budget.stack.at(-1)) ?? pageSpot(budget.stack.at(-1).el);
    const foot = $('.foot', budget.home);
    const away = !!budget.deck?.away; // on a view of the home other than the budget's
    if (!view.page?.period || (foot.hidden && !away)) return null;
    // An earlier period is drawn with nothing spent until its answer is here.
    if (view.ago && !away && !budget.periodAt(view.ago)) return undefined;
    if (cap.classList.contains('tight') && !wide()) {
      const outer = cap.getBoundingClientRect();
      const words = Math.max(...(budget.deck?.heads ?? [$('h1', cap), $('.big', cap)]).map(textRight)) - outer.left;
      const low = words + 30;
      const high = $('.acct', cap).getBoundingClientRect().left - outer.left - 36;
      if (low > high) return null;
      return { name: 'cap', host: cap, x: clamp(cap.clientWidth / 2 + 26, low, high), y: 67 };
    }
    const card = !away && view.page.state === 'disconnected' && !view.ago && $('.notice > div:not([inert]) > .warn:not(.lean)', budget.home);
    const wrap = card?.parentElement;
    if (wrap && !wrap.hidden) {
      // A card still opening is waited for.
      if (wrap.classList.contains('folding')) return undefined;
      const area = [card.offsetLeft, card.offsetTop, card.offsetWidth, card.offsetHeight];
      return { name: 'notice', host: wrap, area, x: card.offsetWidth - 52, y: 74 };
    }
    const bar = $('.bar', foot);
    const width = bar.clientWidth;
    if (!width) return null;
    const x = clamp(width * filled() - 11, HALF, width - HALF);
    return { name: 'bar', host: foot, x: budget.deck?.stand(x, width) ?? x, y: bar.offsetTop };
  }

  function put(at) {
    holder.dataset.at = at.name;
    // Only on the bar at home is there nothing about it that a bigger play would be in the way of.
    pet.roomy = at.name === 'bar';
    pet.range = pet.roomy ? [HALF, at.host.clientWidth - HALF] : null;
    vars(holder, { '--y': `${at.y}px` });
    let into = at.host;
    if (at.area) {
      const [left, top, width, height] = at.area;
      vars(room, { '--l': `${left}px`, '--t': `${top}px`, '--w': `${width}px`, '--h': `${height}px` });
      if (room.parentNode !== at.host) at.host.append(room);
      into = room;
    }
    if (holder.parentNode !== into) into.append(holder);
    if (!at.area) room.remove();
  }

  function leave() {
    if (!here) return;
    holder.remove();
    room.remove();
    here = free = null;
    entering = false;
    playing = 0;
    // What was still to be done there is dropped with it.
    pet.now();
  }

  // Whether a page or a sheet hides where it stands. A page fills the app; a sheet only what is under its panel.
  function covered() {
    if (free || !holder.isConnected || budget.sheet.contains(holder)) return false;
    const page = budget.stack.at(-1)?.el;
    if (page && !page.contains(holder)) return true;
    const panel = !budget.sheet.hidden && $('.panel:not([data-leaving])', budget.sheet);
    if (!panel) return false;
    const over = panel.getBoundingClientRect();
    const its = box.getBoundingClientRect();
    return over.left <= its.left && over.right >= its.right && over.top <= its.top && over.bottom >= its.bottom;
  }

  // ---- loose on the app, once a hand has taken it out of its place

  const topOf = (el) => el.getBoundingClientRect().top - app.getBoundingClientRect().top;

  // Out of its place and onto the whole app, over everything and seen just where it was.
  function loosen() {
    if (!free) {
      const outer = app.getBoundingClientRect();
      const own = holder.getBoundingClientRect();
      pet.shift(own.left - outer.left, 0);
      vars(holder, { '--y': `${own.top - outer.top}px` });
      holder.dataset.at = 'loose';
      app.append(holder);
      room.remove();
    }
    free = { ground: parseFloat(holder.style.getPropertyValue('--y')), page: budget.stack.at(-1)?.el };
    idle = 0;
  }

  // Another ground under it, while it stays where it is seen.
  function reground(y) {
    pet.shift(0, y - free.ground);
    free.ground = y;
    vars(holder, { '--y': `${y}px` });
  }

  // It has come down on something, and moves with it.
  function standOn(el, y) {
    reground(y);
    free.on = el;
    free.top = el ? topOf(el) : 0;
  }

  // Where it belongs, in the whole app: its very spot there, how far to either side it can come down, the ground, and
  // what that moves with. null: nowhere; undefined: not known yet.
  function aim() {
    const at = spot();
    if (!at) return at;
    const outer = app.getBoundingClientRect();
    const host = at.host.getBoundingClientRect();
    const left = host.left - outer.left;
    const across = at.name === 'bar' ? [left + HALF, left + host.width - HALF] : [left + at.x - 24, left + at.x + 24];
    return { at, left, x: left + at.x, y: host.top - outer.top + at.y, across, host: at.host };
  }

  // It is standing there again, and belongs to that place.
  function arrive({ at, left }) {
    free = null;
    put(at);
    here = at;
    pet.shift(-left, 0);
    chase();
    pet.next(...pet.go(at.x), pet.do(settle));
  }

  // While it is loose: it goes along with what it stands on, until the page under it is another one. True while it
  // is still loose after that.
  function roam() {
    const sheet = !budget.sheet.hidden && $('.panel:not([data-leaving])', budget.sheet);
    // Nor is it waited for where there is something it is needed for.
    const wanted = pending && waiting > 2.5 && !('held' in holder.dataset);
    if (calm() || sheet || wanted || budget.stack.at(-1)?.el !== free.page) {
      leave();
      return false;
    }
    if (free.on?.isConnected) {
      const moved = topOf(free.on) - free.top;
      if (moved) {
        free.ground += moved;
        free.top += moved;
        vars(holder, { '--y': `${free.ground}px` });
      }
    }
    return true;
  }

  // The large figure of the view on show.
  const figure = () => budget.deck?.figure ?? $('.big', cap);

  // ---- its weight

  // The ground gives under a heavy one, and swings back: the bar, and all that stands or lies on it. Steps in quick
  // succession add up.
  pet.trod = (deep, time) => {
    // Out of its place, only one that stands on the bar is heavy on it.
    if (calm() || here?.name !== 'bar' || (free && !free.on?.matches('.foot .bar'))) return;
    const frames = [0, 1, -0.38, 0.14, 0].map((u) => ({ translate: `0 ${(u * deep).toFixed(2)}px` }));
    [0, 0.22, 0.52, 0.78, 1].forEach((at, i) => (frames[i].offset = at));
    for (const el of $$('.foot .bar, .foot .pet, .foot .petheap, .foot .wx-ground')) {
      el.animate(frames, { duration: time, easing: 'ease-out', composite: 'add' });
    }
  };
  // Dropped hard when it is very fat, the balance hops.
  pet.quake = (fell) => {
    const much = pet.fat * Math.min(1, fell / 90);
    if (calm() || much <= 0.35) return;
    const frames = [{ translate: '0 0' }];
    for (let i = 0; i < 4; i++) frames.push({ translate: `0 ${(-4 * much * (i % 2 ? -0.62 : 1) * (1 - i / 4)).toFixed(2)}px` });
    figure().animate([...frames, { translate: '0 0' }], { duration: 440, easing: 'ease-out' });
  };
  pet.onBalance = () => {
    const [own, sum] = [box.getBoundingClientRect(), figure().getBoundingClientRect()];
    return own.bottom < sum.bottom && own.bottom > sum.top - 30 && own.left < sum.right;
  };

  // ---- clothes

  // The hat or glasses of one outfit over all the rest of another, as an outfit of its own.
  function over(under, top) {
    const { OUTFITS } = PiggyClothes;
    const { hat, specs } = OUTFITS[top];
    const name = `${under} ${top}`;
    OUTFITS[name] = { ...OUTFITS[under], ...(hat && { hat }), ...(specs && { specs }) };
    return name;
  }
  // What it should have on. First come what it was dressed up as, a feast, bed, then what something that lasts puts on
  // it at home, and last the weather and the day. last: what would be the one that lasts.
  function dressed(last = lasting) {
    if (costume && performance.now() > costume.until) costume = null;
    const now = new Date();
    const kept = last && atHome() && !budget.piggy.visiting && !PiggyClothes.isLate(now) && !PiggyClothes.feastOn(now) && last;
    const usual = PiggyClothes.outfitFor(now, here?.name);
    // Bones wear nothing but what the snow asks for, whatever else is meant for it; dressed in that, they would
    // change over and over.
    if (pet.bony) return usual === 'w-bones' ? usual : 'bare';
    if (costume) return costume.name;
    // In the weather it stays dressed for it, under the hat or glasses of what lasts.
    return kept && usual.startsWith('w-') ? over(usual, kept) : kept || usual;
  }
  function dressUp(name, seconds) {
    costume = { name, until: performance.now() + seconds * 1000 };
  }
  // An outfit it keeps until told otherwise, or none with null.
  function wears(name) {
    lasting = name;
    redress();
  }
  // At once, with no changing of clothes to be seen.
  function dress() {
    pet.wear(dressed());
  }
  // Night falls, or the fun is over: it changes, unseen if it is asleep.
  function redress() {
    // About to nod off, it changes for bed by itself.
    if (!here || free || playing || entering || pet.busy || pending || idle > DOZE) return;
    const name = dressed();
    if (name === pet.outfit) return;
    if (calm() || pet.mood === 'sleep' || pet.covered || here.name === 'sheet') pet.wear(name);
    else pet.now(...pet.change(name), pet.do(settle));
  }

  // ---- moods

  // Where its eyes rest: hanging over a sheet's edge, down at what is on it.
  const gazeAtRest = () => (here?.name === 'sheet' ? [1, 4] : [0, 0]);

  const late = () => {
    const hour = new Date().getHours();
    return hour >= 22 || hour < 7;
  };
  const atHome = () => here && ['bar', 'cap', 'notice'].includes(here.name);

  function moodOf() {
    if (!atHome() || view.ago || budget.deck?.away) return 'fine';
    if (view.page.state === 'disconnected') return 'sleep';
    return { spent: 'flat', 'runs-out': 'worry' }[view.page.period?.now?.pace?.kind] || 'fine';
  }

  function settle() {
    const mood = moodOf();
    Object.assign(pet, { face: null, night: false, lookAt: gazeAtRest() });
    // Before it worries, it shakes itself to hear what is left.
    if (mood === 'worry' && felt !== 'worry' && !calm()) {
      felt = mood;
      pet.mood = 'fine';
      pet.next(...pet.rattle(), pet.do(settle));
      return;
    }
    felt = mood;
    pet.mood = mood;
    pet.night = mood === 'sleep' && late();
    pet.wake();
  }

  function nod() {
    Object.assign(pet, { face: null, mood: 'sleep', night: late() });
    pet.wake();
  }

  const rouse = () => {
    Object.assign(pet, { night: false, mood: 'fine' });
    return [...pet.leap(0, 6), pet.wait(0.35, 'wow'), pet.wait(0.05, null), pet.do(settle)];
  };

  // ---- coming in

  function arrived(wave) {
    entering = false;
    settle();
    if (pending) take();
    else if (wave && pet.mood === 'fine') pet.next(...pet.wave());
  }

  function enter(at) {
    const from = here?.name;
    put(at);
    here = at;
    // A hat it lost on the way here is on again.
    Object.assign(pet, { lost: false, hatH: 0, hatV: 0 });
    pet.wear(dressed());
    // Coming in, it is as thin or fat as it is; only seen standing there does it grow or shrink.
    pet.build = Math.min(view.page?.period && !view.ago ? fed() : pet.build, at.name === 'bar' ? 1 : 0.35);
    Object.assign(pet.B, { x: pet.build, v: 0 });
    // What it threw about where it was does not come with it.
    pet.bits.splice(0).forEach((bit) => bit.el.remove());
    idle = 0;
    playing = 0;
    Object.assign(pet, { x: at.x, h: 0, vh: 0, perch: false, clip: false, mood: 'fine', night: false, face: null });
    entering = !calm();
    const first = !met;
    met = true;
    if (calm()) {
      pet.now();
      settle();
      if (at.name === 'sheet') Object.assign(pet, { clip: true, perch: true, h: pet.peek });
      unwait();
      pet.paint();
      return;
    }
    if (at.name === 'notice') {
      // Seen there once, it is simply there again, asleep.
      if (greeted) {
        entering = false;
        pet.now();
        settle();
        pet.hold();
        return;
      }
      greeted = true;
    }
    const done = pet.do(() => arrived(false));
    const comeIn = (...acts) => {
      pet.now(...acts);
      // The first act only puts it where it starts from: done at once, so that it is never seen standing there first.
      acts[0].on();
    };
    if (at.name === 'sheet') {
      comeIn(...pet.hang(), pet.wait(0.35, null, [0, 0]), pet.wait(0.1, null, gazeAtRest()), done);
    } else if (at.name === 'notice') {
      comeIn(...pet.lean(at.area[2], 1, at.x), pet.wait(0.5, null, [0, 0]), ...pet.yawn(), done);
    } else if (at.name === 'bar' && first) {
      const foot = at.host.getBoundingClientRect();
      const edge = at.host.closest('.hero').getBoundingClientRect().right - foot.left;
      const walk = pet.do(() => pet.next(...pet.go(here.x), pet.do(() => arrived(true))));
      comeIn(...pet.lean(edge, 1, $('.bar', at.host).clientWidth - HALF), walk);
    } else if (at.name === 'bar' || at.name === 'cap') {
      // From a page that has gone, it is here as if it had stayed.
      if (from === 'goals' || from === 'trends') {
        pet.now();
        arrived(false);
      } else comeIn(...pet.rise(false), done);
    } else comeIn(...pet.rise(true), done);
    pet.paint();
  }

  // Looks every frame until the place has been still for a while.
  function chase() {
    until = performance.now() + 300;
    looking ||= requestAnimationFrame(look);
  }
  function look() {
    looking = 0;
    safe(take);
    // Looking may have booked the next frame already.
    if (performance.now() < until) looking ||= requestAnimationFrame(look);
  }

  // Brings it to where it belongs. True once it is there.
  function follow() {
    if (!ready) return false;
    const time = performance.now();
    const looked = [pet.full, pet.build].join();
    if (view.page?.period && !view.ago) {
      pet.full = filled();
      // Anywhere but on the bar there is little room beside it.
      pet.build = Math.min(fed(), here && here.name !== 'bar' ? 0.35 : 1);
    }
    const hidden = covered();
    if (pet.covered && !hidden) pet.wake();
    // What it does for its own amusement is over once nobody can see it.
    if (hidden && pet.idling && pet.busy) pet.hold();
    pet.covered = hidden;
    if (view.page && view.page.state !== 'disconnected') greeted = false;
    if (free && roam()) return false;
    // The header it stood in is growing again, so there is nothing to duck behind: it is gone at once.
    if (here?.name === 'cap' && (wide() || !cap.classList.contains('tight'))) leave();
    if (time < ducking) {
      chase();
      return false;
    }
    const at = spot();
    if (at === null) {
      unwait();
      leave();
      return false;
    }
    if (!at) {
      if (!holder.isConnected) leave();
      // It stays where it is, which is no longer the place once a page has come over it.
      return !!here && here.page === budget.stack.at(-1)?.el;
    }
    // A host drawn anew is still the same place: it is put back there, whatever it was doing.
    const same = here?.host && here.name === at.name && here.page === at.page && (at.host === here.host || !here.host.isConnected);
    at.width = at.host.clientWidth;
    if (same) {
      const moved = Math.abs(at.x - here.x) > 0.5 || Math.abs(at.y - here.y) > 0.5 || String(at.area) !== String(here.area);
      // A place of another width, as after a turn of the phone, is not walked across: the old spot can be off the screen.
      let turned = here.width !== undefined && here.width !== at.width;
      // A scene is over first; its way in is not, as that too can be off the screen.
      if (turned && playing) {
        at.width = here.width;
        turned = false;
      } else if (turned) entering = false;
      if (moved || turned || at.host !== here.host || !holder.isConnected) put(at);
      if (moved) {
        still = time;
        chase();
      }
      here = at;
      if (turned && Math.abs(pet.x - at.x) > 1.5) {
        if (pet.busy) {
          // What is cut short may have had the mood still to set.
          pet.now();
          settle();
        }
        pet.x = at.x;
        pet.wake();
      }
      if (calm()) {
        if (moved || pet.x !== at.x || [pet.full, pet.build].join() !== looked) {
          pet.x = at.x;
          pet.wake();
        }
      } else if (!playing && !entering && !pet.busy && Math.abs(pet.x - at.x) > 1.5) {
        // The bar says where it will end up, so one walk does; elsewhere it is waited for.
        if (at.name !== 'bar' && time - still <= 100) chase();
        else if (pet.mood === 'sleep' && moodOf() !== 'sleep') {
          // Dozing, it wakes before it goes anywhere.
          idle = 0;
          pet.now(...rouse(), ...pet.go(at.x));
        } else pet.now(...pet.go(at.x));
      }
      if (!playing && !entering && moodOf() !== felt) settle();
      return true;
    }
    // A page slides over, and it comes out there only once the page has come to rest.
    if (at.page) {
      const now = JSON.stringify([at.page.getBoundingClientRect().left, Math.round(at.x), Math.round(at.y)]);
      if (now !== resting) {
        resting = now;
        still = time;
      }
      if (time - still < 130) {
        chase();
        return false;
      }
    }
    // In sight on the home screen, it goes down behind the bar before it turns up elsewhere.
    const seen = here?.host && holder.isConnected && !at.page && ['bar', 'cap'].includes(here.name) && at.name !== 'cap';
    if (seen && !calm()) {
      ducking = time + 150;
      entering = false;
      playing = 0;
      pet.now(...pet.duck());
      here = { ...here, host: null };
      chase();
      return false;
    }
    enter(at);
    chase();
    return true;
  }

  // Plays the waiting scene, if the piggy is where it belongs and has come in.
  function take() {
    if (follow() && pending && !entering) run();
  }

  // Pulled down for fresh figures, the page takes it along, and it is drawn out long and looks up.
  function tugged() {
    const y = budget.pulled();
    const able = here?.name === 'bar' && !free && !pet.busy && !playing && !entering && pet.mood === 'fine' && !calm();
    if (y > 4 && able) {
      pulled = true;
      idle = 0;
      Object.assign(pet, { face: budget.farPulled() ? 'star' : 'wow', lookAt: [0, -4] });
      pet.pose.sq = Math.min(0.2, y / 420);
      pet.wake();
    } else if (pulled) {
      pulled = false;
      // Let go, it springs back, unless it has something to do already.
      if (!able) return;
      pet.rest();
      Object.assign(pet, { face: null, lookAt: [0, 0] });
      pet.wake();
    }
  }

  // ---- time

  function each(dt) {
    safe(() => {
      if (!ready) {
        if (view.page?.period) ready = (waited += dt) >= 0.9;
        return;
      }
      // An act that failed takes with it the ones that would have said the scene or the entrance was over.
      if (!pet.busy && entering) arrived(false);
      else if (!pet.busy && playing) {
        playing = 0;
        settle();
      }
      if (pending && (waiting += dt) > PATIENCE) {
        unwait();
        // The one it was to take over from is done with too: some play on until another does.
        if (playing) {
          playing = 0;
          pet.now();
          settle();
          chase();
        }
      }
      idle += dt;
      due -= dt;
      tugged();
      // A redraw that throws it out is put right before the next drawing.
      if (due <= 0 || free || (here && !holder.isConnected)) {
        due = 0.25;
        take();
        redress();
      }
      if (watched) {
        const a = watched.getBoundingClientRect();
        const b = box.getBoundingClientRect();
        const dx = a.left - b.left - 32;
        const dy = a.top - b.top - 32;
        const far = Math.hypot(dx, dy) || 1;
        pet.lookAt = [(dx / far) * 3.5, (dy / far) * 4];
      }
      if (idle > DOZE && pet.mood === 'fine' && (!pet.busy || pet.idling) && !playing && !entering && (here?.name === 'bar' || here?.name === 'cap')) {
        const name = dressed();
        if (calm()) nod();
        else pet.now(...pet.yawn(), ...(name === pet.outfit ? [] : pet.change(name)), pet.do(nod));
      }
    });
  }

  // ---- scenes and tricks

  function run() {
    const scene = pending;
    pending = null;
    if (calm()) {
      scene.dropped?.();
      return settle();
    }
    const turn = (playing = ++turns);
    idle = 0;
    const over = pet.do(() => {
      if (playing !== turn) return;
      playing = 0;
      settle();
      chase();
    });
    safe(() => pet.now(...scene(pet), over));
  }

  // Plays a scene, given as what makes its acts, once the piggy has come in. Its dropped(), if it has one, is
  // called should it never be played.
  function play(scene) {
    unwait(scene);
    waiting = 0;
    safe(take);
  }

  // With motion turned down nothing else wakes it: a touch or a key does, with no leap.
  function stir() {
    idle = 0;
    // Long asleep it lies quite still, and a touch sets it breathing again.
    pet.wake();
    if (calm() && here && pet.mood === 'sleep' && moodOf() !== 'sleep') settle();
  }

  // Any touch wakes it, and it glances at where the page was touched.
  addEventListener(
    'pointerdown',
    (e) => {
      safe(() => {
        stir();
        if (holder.contains(e.target) || playing || entering || pet.busy || !here || here.name === 'sheet' || calm()) return;
        if (pet.mood === 'sleep') {
          if (moodOf() !== 'sleep') pet.now(...rouse());
          return;
        }
        const b = box.getBoundingClientRect();
        const dx = e.clientX - b.left - 32;
        const dy = e.clientY - b.top - 30;
        const far = Math.hypot(dx, dy) || 1;
        pet.then(pet.wait(0.7, null, [(dx / far) * 3.5, (dy / far) * 3.5]), pet.wait(0.1, null, [0, 0]));
      });
    },
    true,
  );
  addEventListener('keydown', () => safe(stir), true);

  // ---- coins

  // Its slot, or a point, or the middle of an element, all measured in the app.
  function point(of) {
    if (Array.isArray(of)) return of;
    const outer = app.getBoundingClientRect();
    const inner = (of === 'slot' ? box : of).getBoundingClientRect();
    if (of === 'slot') return [inner.left - outer.left + 32, inner.top - outer.top + 17];
    return [inner.left - outer.left + inner.width / 2, inner.top - outer.top + inner.height / 2];
  }

  // Whether it has a place for coins to fly to and from. A redraw may just have thrown it out of it.
  function placed() {
    if (here && !holder.isConnected) safe(follow);
    return !!here && holder.isConnected;
  }

  // One coin thrown from one thing to another, turning, under gravity. With stare, the piggy watches it.
  function toss(from, to, { up = 70, stare = false } = {}) {
    if (calm() || !placed()) return Promise.resolve();
    const [x0, y0] = point(from);
    let [x1, y1] = point(to);
    // What it flies to comes back up as a page pulled down for fresh figures is let go.
    if (!Array.isArray(to)) y1 -= budget.pulled();
    const dy = y1 - y0;
    const g = 1500;
    const rise = Math.max(up, up - dy);
    const time = Math.sqrt((2 * rise) / g) + Math.sqrt((2 * (rise + dy)) / g);
    const speed = Math.sqrt(2 * g * rise);
    const coin = h('i.petcoin', { 'aria-hidden': 'true' }, coinArt());
    app.append(coin);
    if (stare) watched = coin;
    const frames = Array.from({ length: 29 }, (_, i) => {
      const t = (i / 28) * time;
      const x = x0 + ((x1 - x0) * i) / 28 - 8.5;
      const y = y0 - speed * t + (g * t * t) / 2 - 8.5;
      return { transform: `translate(${x}px,${y}px) scaleX(${Math.max(0.14, Math.abs(Math.cos(t * 13))).toFixed(3)})` };
    });
    const gone = () => {
      coin.remove();
      if (watched !== coin) return;
      watched = null;
      pet.lookAt = gazeAtRest();
      pet.wake();
    };
    return coin.animate(frames, { duration: time * 1000, fill: 'both' }).finished.then(gone, gone);
  }

  // The coin it gives up lands on the purchase in the list.
  function spit(row) {
    if (calm() || !placed()) return Promise.resolve();
    return toss('slot', $('.sum', row) || row, { up: 34, stare: true }).then(() => {
      row.animate([{ background: 'var(--tint)' }, { background: 'transparent' }], { duration: 1100 });
    });
  }

  budget.piggy = {
    pet,
    play,
    // Something under it may have moved.
    moved: () =>
      safe(() => {
        if (!ready) return;
        chase();
        pet.wake();
      }),
    // Where it is now: nothing while it is on its way somewhere else.
    get at() {
      let there = false;
      safe(() => (there = follow()));
      return there ? here?.name : undefined;
    },
    // Still on its way in, when a scene has to wait for it.
    get entering() {
      return entering;
    },
    // Where it belongs in that place, which new figures move.
    get x() {
      return here?.x;
    },
    coins: { toss, spit },
    // While a thing is in the hand, nothing begins to lead the piggy about.
    carrying: false,
    // Told of new figures before they are drawn, of one tap on the blue, and of weather that has come to stand there.
    figures() {},
    blue() {},
    weathered() {},
    // For the hands: the piggy's own element, what may be done with it now, and the ways out of its place and back.
    hands: {
      holder,
      figure,
      get place() {
        return budget.piggy.carrying ? undefined : this.under;
      },
      // The place it is in, also while a thing is in the hand.
      get under() {
        return here && holder.isConnected && !playing && !entering ? here.name : undefined;
      },
      get free() {
        return !!free;
      },
      settle,
      rouse,
      stir,
      gazeAtRest,
      moodOf,
      loosen,
      standOn,
      aim,
      arrive,
      leave,
      dressUp,
      wears,
      dress,
      dressed,
      get ground() {
        return free ? free.ground : holder.getBoundingClientRect().top - app.getBoundingClientRect().top;
      },
    },
  };
  pet.start(each);
}
