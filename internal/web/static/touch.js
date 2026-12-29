'use strict';
// Fingers, mice, wheels and keys, and then the start of the page.
{
  const { $, $$, spring } = kit;
  const { view, app, home, pager, wide, stack, sheet } = budget;
  const top = () => stack.at(-1);

  // ---- one gesture at a time: it starts as a press and becomes one thing after a few pixels

  let press = null;
  let swallow = false; // the click that ends a drag

  function speed({ seen }) {
    const last = seen.at(-1);
    const from = seen.find((s) => last.t - s.t < 90) || last;
    const time = Math.max(8, last.t - from.t);
    return [((last.x - from.x) / time) * 1000, ((last.y - from.y) / time) * 1000];
  }

  app.addEventListener('pointerdown', (e) => {
    // Another finger beside the first changes nothing: what is under way goes on.
    if (!e.isPrimary) return;
    // A mouse beside a finger is a press of its own, and calls off what the finger was doing.
    finish(true);
    swallow = false;
    // A receipt on show swipes by itself, and must drag neither the sheet nor the page behind.
    if (e.button || e.target.closest('.viewer')) return;
    // What dims the page behind a sheet must not drag it either.
    if (e.target.closest('.dim')) return;
    // A slider takes the whole of its drag, however far it drifts.
    if (e.target.closest('input[type=range]')) return;
    // The piggy and the things about it are picked up, not what they stand on; over a sheet's edge it is part of the sheet.
    // While it comes in or plays a scene the piggy takes no hand, and the finger is the page's.
    const isPiggys = e.target.closest('.pet') ? budget.piggy.hands.taken : budget.piggy?.thingAt?.(e);
    if (isPiggys && !e.target.closest('.panel')) return;
    // The calendar lies over the sheet it was opened from.
    if (e.target.closest('.cal')) return;
    const isMouse = e.pointerType === 'mouse';
    const on = (selector) => e.target.closest(selector);
    let kind = null;
    let canDrag = false;
    let scroller = null;
    if (on('.panel')) {
      // A touch inside a scrollable part of the body pans the content, and drags the sheet only from its top.
      if (!isMouse) {
        for (let at = e.target; at && at !== sheet; at = at.parentElement) {
          const style = getComputedStyle(at);
          if (/(auto|scroll)/.test(style.overflowY) && at.scrollHeight > at.clientHeight + 1) {
            scroller = at;
            break;
          }
        }
      }
      if (!wide() && !(isMouse && on('.id'))) kind = 'sheet';
    } else if (top()) {
      // A chart reads its own drag, from its first pixel.
      if (e.clientX - app.getBoundingClientRect().left < 34 && !wide() && !on('.sh-chart')) kind = 'back';
    } else if (on('.week') && !on('.acct') && (budget.deck?.takes(e.target) || !(isMouse && wide()))) {
      kind = 'home';
      canDrag = isMouse && !wide() && on('.hero,.cap') && budget.canPull();
    }
    if (!kind) return;
    press = {
      kind,
      canDrag,
      deck: kind === 'home' && !!budget.deck?.takes(e.target),
      x: e.clientX,
      y: e.clientY,
      id: e.pointerId,
      scroller,
      seen: [{ x: e.clientX, y: e.clientY, t: e.timeStamp }],
    };
  });

  // Gives what the press has become, or null when it is none of ours, such as scrolling.
  function decide(dx, dy) {
    const isSideways = Math.abs(dx) > Math.abs(dy) * 1.2;
    if (press.kind === 'sheet') {
      const down = dy > 0 && !isSideways && !press.scroller?.scrollTop;
      return down || !press.scroller ? 'sheet' : null;
    }
    if (press.kind === 'back') {
      if (!isSideways || dx < 0) return null;
      top().stop?.();
      return 'back';
    }
    if (isSideways && press.deck) {
      budget.deck.start();
      return 'deck';
    }
    if (isSideways && view.page?.period && !budget.deck?.away) {
      view.settle?.();
      return 'period';
    }
    if (press.canDrag && dy > 0) {
      budget.stopPull();
      return 'pull';
    }
    return null;
  }

  function dragPeriod(dx) {
    const dir = dx > 0 ? 1 : -1;
    const to = view.ago + dir;
    press.dx = dx;
    if (to >= 0 && to <= view.page.oldest) {
      budget.bring(dir);
      return budget.shift(dx);
    }
    budget.dropSlide();
    press.dx = dir * 46 * (1 - Math.exp(-Math.abs(dx) / 120));
    pager.firstElementChild.style.transform = `translate3d(${press.dx}px,0,0)`;
  }

  addEventListener('pointermove', (e) => {
    if (!press || e.pointerId !== press.id) return;
    // A finger the piggy runs after leads it, and moves nothing else; a drag already under way is seen to its end.
    if (budget.piggy?.led && !press.now) return (press = null);
    const dx = e.clientX - press.x;
    const dy = e.clientY - press.y;
    press.seen.push({ x: e.clientX, y: e.clientY, t: e.timeStamp });
    if (press.seen.length > 12) press.seen.shift();
    if (!press.now) {
      if (Math.hypot(dx, dy) < 7) return;
      press.now = decide(dx, dy);
      if (!press.now) return (press = null);
      swallow = view.held = true;
      try {
        app.setPointerCapture(press.id);
      } catch {
        // The finger has already gone.
      }
    }
    if (press.now === 'sheet') budget.drag(dy);
    else if (press.now === 'back') budget.place(top(), Math.max(0, dx));
    else if (press.now === 'pull') budget.pullTo(dy);
    else if (press.now === 'deck') budget.deck.drag(dx);
    else dragPeriod(dx);
  });

  // Sees the press to its end, from where the pointer was last. One called off goes to where it rests, and is not
  // taken as let go.
  function finish(isOff) {
    const was = press;
    press = null;
    if (!was?.now) return;
    const [vx, vy] = speed(was);
    const last = was.seen.at(-1);
    const dx = last.x - was.x;
    const dy = last.y - was.y;
    view.held = false;
    if (was.now === 'sheet') budget.drop(dy, vy, isOff);
    else if (was.now === 'back') {
      if (!isOff && (dx > app.clientWidth * 0.36 || vx > 500)) budget.leave(Math.max(0, vx));
      else {
        const page = top();
        page.stop = spring(page.x, 0, vx, (x) => budget.place(page, x), null, 260);
      }
    } else if (was.now === 'pull') isOff ? budget.pullBack() : budget.letGo();
    else if (was.now === 'deck') budget.deck.drop(isOff ? 0 : vx);
    else if (view.slide) {
      const { dir } = view.slide;
      if (!isOff && (was.dx * dir > pager.clientWidth * 0.32 || vx * dir > 420))
        budget.turn(view.ago + dir, was.dx, vx);
      else budget.unslide(was.dx, vx);
    } else {
      const list = pager.firstElementChild;
      spring(was.dx, 0, 0, (x) => (list.style.transform = x ? `translate3d(${x}px,0,0)` : ''));
    }
    budget.stillAgain();
  }
  for (const name of ['pointerup', 'pointercancel']) addEventListener(name, (e) => e.pointerId === press?.id && finish(name === 'pointercancel'));
  app.addEventListener(
    'click',
    (e) => {
      if (!swallow) return;
      swallow = false;
      e.stopPropagation();
      e.preventDefault();
    },
    true,
  );

  // A finger pulling a sheet down from the top of its scrolling part must not scroll it as well.
  sheet.addEventListener(
    'touchmove',
    (e) => {
      if (press?.kind !== 'sheet' || !press.scroller || press.scroller.scrollTop || !e.cancelable) return;
      if (e.touches[0].clientY - press.y > 0) e.preventDefault();
    },
    { passive: false },
  );

  // ---- a finger pulling down from the top has to stop the page's own scrolling, which only touch events can

  let startY = null;
  let startX = 0;
  let isPulling = false;
  home.addEventListener(
    'touchstart',
    (e) => {
      // A second finger leaves a pull under way as it is, and starts none.
      if (e.touches.length > 1) {
        if (!isPulling) startY = null;
        return;
      }
      startY = budget.canPull() && !e.target.closest('.pet, .thing') ? e.touches[0].clientY : null;
      startX = e.touches[0].clientX;
      isPulling = false;
    },
    { passive: true },
  );
  home.addEventListener(
    'touchmove',
    (e) => {
      if (budget.piggy?.led && e.cancelable) e.preventDefault();
      if (budget.piggy?.led) startY = null;
      if (startY === null) return;
      const down = e.touches[0].clientY - startY;
      const aside = Math.abs(e.touches[0].clientX - startX);
      if (!isPulling) {
        if (Math.max(Math.abs(down), aside) < 5) return;
        if (down <= 0 || aside > down || ['period', 'deck'].includes(press?.now)) return (startY = null);
        isPulling = view.held = true;
        budget.stopPull();
      }
      if (e.cancelable) e.preventDefault();
      budget.pullTo(down - 5);
    },
    { passive: false },
  );
  for (const name of ['touchend', 'touchcancel']) {
    home.addEventListener(name, () => {
      startY = null;
      if (!isPulling) return;
      isPulling = view.held = false;
      if (name === 'touchend') budget.letGo();
      else budget.pullBack();
      budget.stillAgain();
    });
  }

  let wheelAt = 0;
  let wheel = null;
  let wheelEnd;
  home.addEventListener(
    'wheel',
    (e) => {
      if (e.timeStamp - wheelAt > 220) wheel = budget.canPull() ? 0 : null;
      wheelAt = e.timeStamp;
      if (wheel === null || e.deltaY > 0 || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      wheel -= e.deltaY;
      budget.pullTo(wheel * 0.8);
      const end = () => {
        if (wheel === null) return;
        wheel = null;
        budget.letGo();
      };
      clearTimeout(wheelEnd);
      if (budget.farPulled()) end();
      else wheelEnd = setTimeout(end, 160);
    },
    { passive: true },
  );

  // ---- the menu closes when the attention goes elsewhere

  addEventListener('pointerdown', (e) => {
    if (!e.target.closest('.acct')) budget.menu(false);
  });
  app.addEventListener('focusout', (e) => {
    if (e.target.closest('.menu') && e.relatedTarget && !e.relatedTarget.closest('.acct')) budget.menu(false);
  });

  // ---- keys

  const canFocus =
    'button:not(:disabled),input:not(:disabled):not([type=hidden]),textarea:not(:disabled),select,a[href],area[href],[tabindex]:not([tabindex="-1"])';

  // Only what a keyboard can really reach: not hidden, not inert, not collapsed to nothing, not invisible.
  const reachable = (el) =>
    !el.disabled &&
    !el.closest('[hidden], [inert]') &&
    el.getClientRects().length > 0 &&
    getComputedStyle(el).visibility !== 'hidden';

  addEventListener('keydown', (e) => {
    const menu = budget.openMenu();
    // A sheet on its way out leaves the keys to the page.
    const up = !!$('.panel:not([data-leaving])', sheet);
    if (e.key === 'Escape') {
      if (up) {
        // A receipt on show, then an open category list fold away before the sheet does; the
        // title and note fields end their own edit and stop the key before it gets here.
        const full = $('.viewer .rx-close', sheet);
        const picker = $('.catpick', sheet);
        const button = $('.catbtn', sheet);
        if (full) {
          full.click();
        } else if (picker && button.getAttribute('aria-expanded') === 'true') {
          button.click();
          button.focus();
        } else {
          budget.shut();
        }
      } else if (menu) {
        budget.menu(false);
        menu.previousSibling.focus();
      } else if (stack.length) budget.leave();
    } else if (menu && ['ArrowUp', 'ArrowDown'].includes(e.key)) {
      e.preventDefault();
      const items = $$('button', menu);
      const at = items.indexOf(document.activeElement);
      const by = e.key === 'ArrowDown' ? 1 : at < 0 ? 0 : -1;
      items.at((at + by) % items.length).focus();
    } else if (['ArrowLeft', 'ArrowRight'].includes(e.key)) {
      if (stack.length || up || menu || e.altKey || e.metaKey || e.ctrlKey) return;
      if (budget.deck?.key(e)) return;
      budget.turn(view.ago + (e.key === 'ArrowLeft' ? 1 : -1));
    } else if (e.key === 'Tab' && up) {
      // The focus goes round inside the sheet, over the controls that are really there.
      const items = $$(canFocus, sheet).filter(reachable);
      const at = items.indexOf(document.activeElement);
      const to = at + (e.shiftKey ? -1 : 1);
      if (items.length && at >= 0 && to >= 0 && to < items.length) return;
      e.preventDefault();
      (items.at(e.shiftKey ? -1 : 0) || $('.panel', sheet))?.focus();
    }
  });

  budget.start();
}
