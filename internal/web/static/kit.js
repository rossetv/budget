'use strict';
// What the week page and setup share: building elements, motion, drawings, people and the server.
// Scripts are plain ones, not modules, so that the page also opens straight from disk.
{
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

  // ---- elements. A string always becomes text, never HTML: names and bank text come from strangers.

  // h('span.what.big', { title: 'x', onclick: f }, 'text', element, [more], null)
  function h(tag, ...rest) {
    const [name, ...classes] = tag.split('.');
    const el = document.createElement(name || 'div');
    if (classes.length) el.className = classes.join(' ');
    const attributes = rest[0]?.constructor === Object ? rest.shift() : {};
    for (const [key, value] of Object.entries(attributes)) {
      if (typeof value === 'function') el.addEventListener(key.slice(2), value);
      else if (value === true) el.setAttribute(key, '');
      else if (value !== false && value != null) el.setAttribute(key, value);
    }
    el.append(...rest.flat(Infinity).filter((child) => child != null && child !== false && child !== ''));
    return el;
  }

  // The policy for styles forbids the attribute, so custom properties are set from here.
  function vars(el, values) {
    for (const [key, value] of Object.entries(values)) el.style.setProperty(key, value);
    return el;
  }

  // Only for the drawings written in these files.
  function drawing(markup) {
    const template = document.createElement('template');
    template.innerHTML = markup;
    return () => template.content.firstElementChild.cloneNode(true);
  }

  const icon = (shapes, size = 20, width = 2.2) =>
    drawing(
      `<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round">${shapes}</svg>`,
    );

  const icons = {
    arrow: icon('<path d="M12.5 4 6.5 10l6 6"></path>'),
    tick: icon('<path class="draw" pathLength="1" d="m4 10.5 4 4 8-9"></path>', 20, 2.6),
    cross: icon('<path d="m5.5 5.5 9 9m0-9-9 9"></path>', 18),
    // Nothing chosen yet: an empty dashed outline, not the close button's cross.
    uncat: icon('<rect x="4" y="4" width="12" height="12" rx="3.5" stroke-dasharray="2.5 2.5"></rect>', 20, 1.8),
    plus: icon('<path d="M10 4.5v11M4.5 10h11"></path>', 20, 2.4),
    down: icon('<path d="m5.5 8 4.5 4.5L14.5 8"></path>', 18, 1.8),
    face: icon(
      '<circle cx="10" cy="6.5" r="3.5"></circle><path d="M3.5 17c.6-3.3 3.2-5 6.5-5s5.9 1.7 6.5 5"></path>',
      20,
      1.9,
    ),
    knobs: icon(
      '<path d="M3 6h7m5 0h2M3 14h2m5 0h7"></path><circle cx="12.5" cy="6" r="2.3"></circle><circle cx="7.5" cy="14" r="2.3"></circle>',
      20,
      1.9,
    ),
    camera: icon(
      '<path d="M2.5 7.2c0-.9.7-1.6 1.6-1.6h1.7l1.3-1.9h5.8l1.3 1.9h1.7c.9 0 1.6.7 1.6 1.6v7.1c0 .9-.7 1.6-1.6 1.6H4.1c-.9 0-1.6-.7-1.6-1.6z"></path><circle cx="10" cy="10.5" r="2.8"></circle>',
      20,
      1.8,
    ),
    calendar: icon(
      '<path d="M3.5 8.2h13M6.5 2.8v3M13.5 2.8v3M4.8 4.3h10.4c.8 0 1.3.6 1.3 1.3v9.8c0 .8-.6 1.3-1.3 1.3H4.8c-.8 0-1.3-.6-1.3-1.3V5.6c0-.8.6-1.3 1.3-1.3zM7.5 12.3l1.8 1.7 3.2-3.5"></path>',
      20,
      1.7,
    ),
    // Two opposed arrows: between the person's own accounts.
    between: icon(
      '<path d="M3 7h13m-3.5-3.5L16 7l-3.5 3.5M17 13.5H4m3.5-3.2L4 13.5 7.5 17"></path>',
      20,
      1.7,
    ),
    // Money coming in.
    in: icon('<path d="M14.5 5.5 5.5 14.5M5.5 7.5v7h7"></path>', 20, 2),
    // Cycle arrows: a currency exchange.
    exchange: icon(
      '<path d="M16 9.5A6 6 0 0 0 5.2 6.4M4 10.5a6 6 0 0 0 10.8 3.1M5.5 3v3.8h3.8M14.5 17v-3.8h-3.8"></path>',
      20,
      1.7,
    ),
    // A card, for a check of it.
    check: icon('<rect x="2.5" y="4.5" width="15" height="11" rx="2.2"></rect><path d="M2.5 8.2h15M5.5 12.2h3"></path>', 20, 1.7),
    globe: icon(
      '<circle cx="10" cy="10" r="7.2"></circle><path d="M2.8 10h14.4M10 2.8c2 2 3 4.4 3 7.2s-1 5.2-3 7.2c-2-2-3-4.4-3-7.2s1-5.2 3-7.2z"></path>',
      20,
      1.6,
    ),
    pencil: icon('<path d="M12.6 4.2 15.8 7.4 7.2 16H4v-3.2zM10.8 6l3.2 3.2"></path>', 18, 1.7),
    more: icon(
      '<circle cx="4.5" cy="10" r=".9"></circle><circle cx="10" cy="10" r=".9"></circle><circle cx="15.5" cy="10" r=".9"></circle>',
      20,
      2.4,
    ),
    chip: drawing(
      '<svg viewBox="0 0 26 18" aria-hidden="true"><rect x="2" y="1" width="22" height="16" rx="4.5" fill="rgb(255 255 255/.8)"></rect><path d="M2 9h6.5m9 0H24M8.5 1v16M17.5 1v16" stroke="currentColor" stroke-opacity=".4" stroke-width="1.3"></path></svg>',
    ),
    mastercard: drawing(
      '<svg role="img" aria-label="Mastercard ending" width="29" height="18" viewBox="0 0 29 18"><circle cx="9" cy="9" r="9" fill="#eb001b"></circle><circle cx="20" cy="9" r="9" fill="#f79e1b"></circle><path d="M14.5 1.9a9 9 0 0 1 0 14.2 9 9 0 0 1 0-14.2z" fill="#ff5f00"></path></svg>',
    ),
    // The two halves of a link that has come apart.
    link: drawing(
      '<svg class="link" viewBox="0 0 200 96" aria-hidden="true"><g class="l"><path d="M86 20H48a28 28 0 0 0 0 56h38M62 48h24"></path></g><g class="r"><path d="M114 20h38a28 28 0 0 1 0 56h-38M138 48h-24"></path></g></svg>',
    ),
    sun: drawing(
      `<svg width="220" height="112" viewBox="0 0 220 112" aria-hidden="true"><defs><clipPath id="horizon"><path d="M0 0h220v96H0z"></path></clipPath></defs><g clip-path="url(#horizon)"><g class="rays" stroke="#ffd166" stroke-width="6" stroke-linecap="round">${[-75, -50, -25, 0, 25, 50, 75].map((turn) => `<path d="M110 40V26" transform="rotate(${turn} 110 96)"></path>`).join('')}</g><circle class="sun" cx="110" cy="96" r="40" fill="#ffd166"></circle></g><path class="ground" d="M22 99h176" stroke-width="4" stroke-linecap="round"></path></svg>`,
    ),
  };
  // A card's network, drawn the same wherever a card shows; a chip for one without a drawing.
  const cardMark = (network) =>
    network === 'mastercard' ? icons.mastercard() : network === 'visa' ? h('em', 'VISA') : icons.chip();

  // ---- category drawings: one for each of the names the server accepts

  const categoryShapes = {
    cart: '<path d="M2.5 4h1.6l1.8 8.3c.1.5.6.9 1.1.9h7.6c.5 0 1-.4 1.1-.9L17.2 6.6H5.1"></path><circle cx="7.4" cy="15.8" r="1.1"></circle><circle cx="14.6" cy="15.8" r="1.1"></circle>',
    fork: '<path d="M6.2 2.8v4a1.9 1.9 0 0 0 3.8 0v-4M8.1 2.8v4.4M8.1 10.4v6.8M14.6 17.2V2.8c1.5 1.2 2.3 2.9 2.3 5 0 1.5-.7 2.5-2.3 3"></path>',
    cup: '<path d="M4 6.8h10v5.2a4 4 0 0 1-4 4H8a4 4 0 0 1-4-4z"></path><path d="M14 8h1.5a2.2 2.2 0 0 1 0 4.4H14M6.6 3.2v1.8M9.6 2.8v2.2M12.6 3.2v1.8"></path>',
    bus: '<rect x="3.5" y="3" width="13" height="12" rx="2.4"></rect><path d="M3.5 10.5h13M6.8 15v2.2M13.2 15v2.2"></path><circle cx="6.9" cy="13" r=".8"></circle><circle cx="13.1" cy="13" r=".8"></circle>',
    car: '<path d="M3 11.2 4.5 7c.2-.6.8-1 1.4-1h8.2c.6 0 1.2.4 1.4 1L17 11.2v3.9c0 .5-.4.9-.9.9h-1.2c-.5 0-.9-.4-.9-.9v-.8H6v.8c0 .5-.4.9-.9.9H3.9c-.5 0-.9-.4-.9-.9z"></path><path d="M3 11.4h14M6.3 12.7h.01M13.7 12.7h.01"></path>',
    bag: '<path d="M4.6 6.6h10.8l.9 9.9c.1.5-.3 1-.8 1H4.5c-.5 0-.9-.5-.8-1z"></path><path d="M7.4 8.6V5.9a2.6 2.6 0 0 1 5.2 0v2.7"></path>',
    bolt: '<path d="M11.2 2.4 4.6 11h4.2l-1 6.6L14.6 9h-4.2z"></path>',
    play: '<circle cx="10" cy="10" r="7"></circle><path d="m8.4 6.9 4.6 3.1-4.6 3.1z"></path>',
    heart:
      '<path d="M10 16.6S3.5 12.8 3.5 8.3A3.5 3.5 0 0 1 10 6.1a3.5 3.5 0 0 1 6.5 2.2c0 4.5-6.5 8.3-6.5 8.3z"></path>',
    plane:
      '<path d="M10 2.4c.6 0 1 .5 1 1.1v3.2l6.2 3.5v1.5l-6.2-1.7v3.4l1.9 1.5v1.2l-2.9-.9-2.9.9v-1.2l1.9-1.5V10L3 11.7v-1.5l6-3.5V3.5c0-.6.4-1.1 1-1.1z"></path>',
    house:
      '<path d="M3.4 9.5 10 3.4l6.6 6.1"></path><path d="M5.4 8.4v7.2c0 .5.4.8.8.8h7.6c.4 0 .8-.3.8-.8V8.4M8.3 16.4v-4h3.4v4"></path>',
    cash: '<rect x="2.5" y="5.1" width="15" height="9.8" rx="2"></rect><circle cx="10" cy="10" r="2.2"></circle><path d="M5.6 10h.01M14.4 10h.01"></path>',
    receipt:
      '<path d="M5.5 3h9v14l-1.5-1-1.5 1-1.5-1-1.5 1-1.5-1-1.5 1z"></path><path d="M8 7h4M8 10h4"></path>',
    tag: '<path d="M3.5 9.2V4.5c0-.6.4-1 1-1h4.7c.3 0 .5.1.7.3l6.3 6.3c.4.4.4 1 0 1.4l-4.7 4.7c-.4.4-1 .4-1.4 0L3.8 9.9a1 1 0 0 1-.3-.7z"></path><circle cx="7" cy="7" r="1"></circle>',
    gift: '<rect x="3.6" y="8.4" width="12.8" height="8.2" rx="1.4"></rect><path d="M2.8 5.8h14.4v2.6H2.8zM10 5.8v10.8M10 5.8C8.6 3.2 5.4 3.4 5.4 5.2c0 .3.2.6.5.6M10 5.8c1.4-2.6 4.6-2.4 4.6-.6 0 .3-.2.6-.5.6"></path>',
    paw: '<circle cx="5.6" cy="8.2" r="1.4"></circle><circle cx="8.9" cy="5.7" r="1.4"></circle><circle cx="12.9" cy="6.2" r="1.4"></circle><circle cx="15.4" cy="9.5" r="1.3"></circle><path d="M10.2 10.2c2.2 0 4.2 1.9 4.2 4 0 1.6-1.2 2.7-2.8 2.7-.9 0-1.2-.4-1.4-.4s-.5.4-1.4.4c-1.6 0-2.8-1.1-2.8-2.7 0-2.1 2-4 4.2-4z"></path>',
    book: '<path d="M3.5 5.5c2.2-.8 4.4-.8 6.5.6 2.1-1.4 4.3-1.4 6.5-.6v10c-2.2-.8-4.4-.8-6.5.6-2.1-1.4-4.3-1.4-6.5-.6z"></path><path d="M10 6.1v10"></path>',
    music:
      '<path d="M8 14.6V4.6l8-1.7v9.5"></path><circle cx="5.8" cy="14.6" r="2.2"></circle><circle cx="13.8" cy="12.4" r="2.2"></circle>',
    phone: '<rect x="5.5" y="2.5" width="9" height="15" rx="2"></rect><path d="M9 15.4h2"></path>',
    drop: '<path d="M10 2.8c2.4 2.6 4.6 5.1 4.6 7.6a4.6 4.6 0 0 1-9.2 0c0-2.5 2.2-5 4.6-7.6z"></path>',
    star: '<path d="m10 3 2 4.2 4.6.6-3.4 3.2.9 4.6L10 13.4 5.9 15.6l.9-4.6L3.4 7.8 8 7.2z"></path>',
  };
  const CATEGORY_ICONS = Object.keys(categoryShapes);
  const categoryLabels = {
    cart: 'Shopping cart',
    fork: 'Fork and knife',
    cup: 'Cup',
    bus: 'Bus',
    car: 'Car',
    bag: 'Shopping bag',
    bolt: 'Bolt',
    play: 'Play',
    heart: 'Heart',
    plane: 'Plane',
    house: 'House',
    cash: 'Banknote',
    receipt: 'Receipt',
    tag: 'Tag',
    gift: 'Gift',
    paw: 'Paw',
    book: 'Book',
    music: 'Music',
    phone: 'Phone',
    drop: 'Drop',
    star: 'Star',
  };
  const categoryDrawings = Object.fromEntries(
    Object.entries(categoryShapes).map(([name, shapes]) => [name, icon(shapes, 20, 1.7)]),
  );
  const catIcon = (name) => (categoryDrawings[name] || categoryDrawings.tag)();
  const catLabel = (name) => categoryLabels[name] || 'Tag';

  // ---- account drawings: the names the server accepts, most of them category drawings too

  const ACCOUNT_ICONS = [
    'card', 'bank', 'piggy', 'wallet', 'cash', 'house', 'car', 'plane', 'cart', 'bag', 'bolt',
    'gift', 'heart', 'star', 'paw', 'fork', 'cup', 'bus', 'book', 'phone', 'music',
  ];
  const accountDrawings = {
    ...categoryDrawings,
    card: icons.check,
    bank: icon('<path d="M2.8 7.8 10 3.4l7.2 4.4zM4.8 8v6M8.3 8v6M11.7 8v6M15.2 8v6M3 16.6h14"></path>', 20, 1.7),
    piggy: icon(
      '<path d="M3 10.4c0-2.9 2.9-4.7 6.4-4.7 1 0 1.9.1 2.7.4l2.3-1.5v2.6c.8.6 1.4 1.4 1.7 2.3h1.4v3.2h-1.7a5.6 5.6 0 0 1-1.9 1.9v2h-2.4v-1.2a10 10 0 0 1-4 0v1.2H5.1v-2.2A5 5 0 0 1 3 10.4z"></path><path d="M7.8 8.4c1-.3 2-.3 3 0M13.4 9.7v.1"></path>',
      20,
      1.7,
    ),
    wallet: icon(
      '<path d="M15 6.2V4.7c0-.8-.7-1.4-1.5-1.2L4.2 5.2c-.9.2-1.5.7-1.5 1.6v7.6c0 1 .8 1.8 1.8 1.8h11c1 0 1.8-.8 1.8-1.8V8c0-1-.8-1.8-1.8-1.8H4.3"></path><path d="M13.8 11.2v.1"></path>',
      20,
      1.7,
    ),
  };
  const accountLabels = { card: 'Card', bank: 'Bank', piggy: 'Piggy bank', wallet: 'Wallet' };
  const accName = (name) => (ACCOUNT_ICONS.includes(name) ? name : 'card');
  const accIcon = (name) => accountDrawings[accName(name)]();
  const accLabel = (name) => accountLabels[accName(name)] || categoryLabels[accName(name)];

  // A grid of pictures to choose one from. picked is told of each one, and whether it was chosen or only
  // passed by an arrow key.
  function pictures({ names, draw, label, radio, group, chosen, picked }) {
    let arrowed = false;
    const grid = h(
      '.icongrid',
      { role: 'radiogroup', 'aria-label': group },
      names.map((each) =>
        h(
          'label.ico',
          h('input', {
            type: 'radio',
            name: radio,
            value: each,
            checked: each === chosen,
            'aria-label': label(each),
            onclick: () => {
              picked(each, !arrowed);
              arrowed = false;
            },
          }),
          draw(each),
        ),
      ),
    );
    grid.addEventListener('keydown', (e) => {
      arrowed = e.key.startsWith('Arrow');
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      picked(e.target.value, true);
    });
    return grid;
  }

  // ---- motion: one spring for things you hold, two curves for things that move by themselves

  const calm = () => matchMedia('(prefers-reduced-motion:reduce)').matches;
  const wait = (ms) => new Promise((done) => setTimeout(done, ms));

  function curve(f) {
    const points = [];
    for (let i = 0; i <= 40; i++) points.push(+(f(i / 40) / f(1)).toFixed(4));
    return `linear(${points})`;
  }
  const canCurve = CSS.supports('transition-timing-function', 'linear(0,1)');
  const SOFT = canCurve ? curve((t) => 1 - (1 + 8 * t) * Math.exp(-8 * t)) : 'cubic-bezier(.16,1,.3,1)';
  const POP = canCurve
    ? curve((t) => {
        const z = 0.66;
        const w = 12;
        const d = w * Math.sqrt(1 - z * z);
        return 1 - Math.exp(-z * w * t) * (Math.cos(d * t) + ((z * w) / d) * Math.sin(d * t));
      })
    : 'cubic-bezier(.3,1.4,.5,1)';
  const EASE = 'cubic-bezier(.32,.72,0,1)';
  vars(document.documentElement, { '--soft': SOFT, '--pop': POP });

  // A tick draws itself for the person's own change, which the mark says, and not each time it is shown.
  addEventListener('change', (e) => e.target.matches('input') && (e.target.dataset.ink = ''), true);
  addEventListener(
    'animationend',
    (e) => e.animationName === 'ink' && delete e.target.closest('label')?.querySelector('input')?.dataset.ink,
    true,
  );

  const move = (el, frames, options = {}) =>
    el.animate(frames, {
      duration: 500,
      easing: SOFT,
      fill: 'backwards',
      ...options,
      ...(calm() ? { duration: 1, delay: 0 } : {}),
    });

  // Opens or closes a part of the page by its height, from wherever it stands if it was already moving. A
  // closed part is hidden, and one that is closing can no longer be used. Padding goes on what is inside. from
  // is the height the part stood at before more was put in it.
  const folds = new WeakMap();
  function fold(el, open, from) {
    const height = from ?? (el.hidden ? 0 : el.offsetHeight);
    const opacity = el.hidden ? 0 : getComputedStyle(el).opacity;
    folds.get(el)?.motion.cancel();
    el.hidden = false;
    el.inert = !open;
    el.classList.add('folding');
    const motion = move(
      el,
      [
        { height: `${height}px`, opacity },
        { height: `${open ? el.offsetHeight : 0}px`, opacity: open ? 1 : 0 },
      ],
      { duration: 340, easing: EASE, fill: 'both' },
    );
    // A later fold of the same part cancels this one, and takes over from it. Opening taken over by opening is
    // done when the later one is.
    const done = motion.finished.then(
      () => {
        el.hidden = !open;
        el.classList.remove('folding');
        motion.cancel();
        return true;
      },
      () => {
        const next = folds.get(el);
        return open && next.open && next.done;
      },
    );
    folds.set(el, { motion, open, done });
    return done;
  }

  // fold for what opens under a row of a list. The row stays where it was pressed while another closes above it,
  // and the page scrolls no more than what opens needs to be seen.
  function unfold(el, open, row) {
    const done = fold(el, open);
    const scroller = open && row.closest('.screen');
    if (!scroller) return done;
    const top = row.getBoundingClientRect().top;
    const lead = $('.lead', scroller);
    // What arrives later opens below the rest, and the page does not follow it.
    const full = row.getBoundingClientRect().height - el.getBoundingClientRect().height + el.scrollHeight;
    let going = true;
    const keep = () => {
      // A row drawn over meanwhile measures nothing, and following it would take the page to the top.
      if (!row.isConnected) return;
      const now = row.getBoundingClientRect();
      const room = scroller.getBoundingClientRect().bottom - 16 - Math.min(now.height, full);
      scroller.scrollTop += now.top - Math.max(lead.getBoundingClientRect().bottom + 4, Math.min(top, room));
      if (going) requestAnimationFrame(keep);
    };
    keep();
    return done.then((whole) => {
      going = false;
      if (whole) keep();
      return whole;
    });
  }

  // Lets change redraw parts of a page: what stays glides from where it stood, and what is new fades in. parts()
  // gives them before and after; one drawn again is known by its data-key. A box that holds some of what changes,
  // such as a card, has its lower edge travel to where it ends up, and what follows it goes along.
  // Where a change that can shorten a page is given an element of it as within, nothing glides if the page's
  // scroll is pulled back: parts would travel over what has just come into view.
  const glides = new WeakMap();
  function swap(parts, change, box, within) {
    if (calm()) return change();
    const scroller = within?.closest('.screen');
    const scrolled = scroller?.scrollTop;
    const tall = box?.getBoundingClientRect().height;
    const known = (el) => el.dataset.key ?? el;
    const stood = new Map(parts().map((el) => [known(el), el.getBoundingClientRect().top]));
    change();
    if (scroller && scroller.scrollTop < scrolled - 1) return;
    const now = parts();
    for (const el of [box, ...now]) glides.get(el)?.cancel();
    const height = box?.getBoundingClientRect().height;
    // Before the parts are measured, so that they are measured where the box's old height holds them.
    if (Math.abs(height - tall) >= 1) glides.set(box, move(box, [{ height: `${tall}px` }, { height: `${height}px` }]));
    // All are measured before any is moved.
    const shifts = new Map(now.map((el) => [el, stood.get(known(el)) - el.getBoundingClientRect().top]));
    for (const [el, shift] of shifts) {
      if (!stood.has(known(el))) {
        // Late, so that the glide is mostly over before it shows and it is not seen across what grew.
        move(el, [{ opacity: 0 }, { opacity: 1 }], { duration: 260, delay: 120, easing: 'ease-out' });
        continue;
      }
      // A part inside another that glides is carried by it.
      const outer = now.find((one) => one !== el && one.contains(el) && shifts.get(one));
      const y = shift - (outer ? shifts.get(outer) : 0);
      if (Math.abs(y) >= 1) glides.set(el, move(el, [{ transform: `translateY(${y}px)` }, { transform: 'none' }]));
    }
  }

  // Moves x to its target, starting at velocity v, and gives a function that stops it.
  function spring(x, to, v, set, end, stiffness = 300) {
    if (calm()) {
      set(to);
      end?.();
      return () => {};
    }
    const damping = 2 * Math.sqrt(stiffness) * 0.92;
    let last;
    let frame;
    const step = (t) => {
      const dt = Math.min(0.034, last === undefined ? 0.016 : (t - last) / 1000) / 4;
      last = t;
      for (let i = 0; i < 4; i++) {
        v += (-stiffness * (x - to) - damping * v) * dt;
        x += v * dt;
      }
      if (Math.abs(x - to) < 0.4 && Math.abs(v) < 10) {
        set(to);
        end?.();
        return;
      }
      set(x);
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }

  // ---- words and figures

  const formats = new Map();
  function format(currency, digits, currencyDisplay = 'symbol') {
    const key = [currency, digits, currencyDisplay].join();
    if (!formats.has(key)) {
      formats.set(
        key,
        new Intl.NumberFormat('en-IE', {
          style: 'currency',
          currency,
          currencyDisplay,
          minimumFractionDigits: digits,
          maximumFractionDigits: digits,
        }),
      );
    }
    return formats.get(key);
  }
  // An amount in the smallest unit of a currency { code, decimals }, such as cents, or yen. whole leaves
  // the decimals out. Its own currency is the household's only one, so its plainest symbol is clear.
  // Intl writes a hyphen where the page has the minus sign.
  const minus = (text) => text.replace('-', '−');
  function cash(amount, { code, decimals }, whole = false) {
    const exact = amount / 10 ** decimals;
    // Or zero: a figure that is nothing once rounded has no minus sign.
    const value = (whole ? Math.round(exact) : exact) || 0;
    // With no currency to name, the figure stands alone: Intl refuses an empty code.
    if (!code) {
      const digits = whole ? 0 : decimals;
      return minus(value.toLocaleString('en-IE', { minimumFractionDigits: digits, maximumFractionDigits: digits }));
    }
    return minus(format(code, whole ? 0 : decimals, 'narrowSymbol').format(value));
  }
  // An amount without the digits after the point when they are all zero, as in "€450 every Monday".
  function wholeCash(amount, currency) {
    if (!currency.code) return minus((amount / 10 ** currency.decimals || 0).toLocaleString('en-IE'));
    return cash(amount, currency, amount % 10 ** currency.decimals === 0);
  }
  // An amount typed in the person's currency is kept in the bank's cents. Where a cent is worth more than the
  // smallest unit shown, as in tenge, 120,000 would come back as 120,002: the round figure is told where it is kept
  // as the same cents. rate is the page's RateLine, or null where nothing is translated.
  function even(amount, rate) {
    const cent = rate ? (rate.rate * 10 ** rate.to.decimals) / 10 ** rate.from.decimals : 1;
    const grain = cent > 1 ? 10 ** Math.ceil(Math.log10(cent)) : 1;
    const near = Math.round(amount / grain) * grain;
    return Math.round(near / cent) === Math.round(amount / cent) ? near : amount;
  }
  const currencySymbol = (code) =>
    code
      ? format(code, 0, 'narrowSymbol')
          .formatToParts(0)
          .find((part) => part.type === 'currency').value
      : '';
  // How many digits a currency's smallest unit has, as the server counts it.
  const decimalsOf = (code) =>
    /^(BIF|CLP|DJF|GNF|ISK|JPY|KMF|KRW|PYG|RWF|UGX|UYI|VND|VUV|XAF|XOF|XPF)$/.test(code)
      ? 0
      : /^(BHD|IQD|JOD|KWD|LYD|OMR|TND)$/.test(code)
        ? 3
        : /^(CLF|UYW)$/.test(code)
          ? 4
          : 2;
  // "euros", "US dollars": the plural name of a currency; empty for none, the code for one with no name.
  function currencyName(code) {
    if (!/^[A-Z]{3}$/.test(code)) return code || '';
    return format(code, 0, 'name')
      .formatToParts(2)
      .find((part) => part.type === 'currency').value;
  }
  // The person's decimal mark. Any that is not a comma counts as a point, which is all parseAmount reads.
  const decimalMark = () =>
    new Intl.NumberFormat(navigator.language, { numberingSystem: 'latn' }).format(1.5)[1] === ',' ? ',' : '.';
  // A number as a field shows it, so that parseAmount reads it back. least is the fewest decimals shown; grouped
  // parts thousands where the mark is a point, a point parting them not being read back in every amount.
  function writeNumber(value, digits, { least = value % 1 ? Math.min(2, digits) : 0, grouped = false } = {}) {
    const comma = decimalMark() === ',';
    return new Intl.NumberFormat(comma ? navigator.language : 'en-IE', {
      numberingSystem: 'latn',
      useGrouping: grouped && !comma,
      minimumFractionDigits: least,
      maximumFractionDigits: digits,
    }).format(value);
  }
  // What someone typed, such as "€1,250.50" or "12,50 €", in the smallest unit of 10^-decimals, or null when it
  // is no number. Only a currency's symbol or code may stand beside the digits, so "-5" is refused, not read as
  // 5. A comma or point with three digits after it can part thousands or begin the decimals. In an amount of two
  // decimals or fewer it is read as the page writes amounts, the comma parting thousands; where more are allowed,
  // as in a price or a count of units, as the person's language writes them.
  function parseAmount(typed, decimals) {
    // The nought a leading mark leaves out goes in first: after a symbol, as in "Rs.500", the point is not one.
    const plain = typed
      .replace(/[\s'’]/g, '')
      .replace(/^(?=[.,]\d)/, '0')
      .replace(/^[\p{Sc}\p{L}]+|(\p{Sc}|[A-Z]{3}|kr|zł|Ft|Kč|lei)$/gu, (mark, end) =>
        // A currency the browser does not know has only its code for a name.
        /^[A-Z]{3}$/.test(end) && currencyName(end) === end ? mark : '',
      );
    if (!/^\d+([.,]\d*)*$/.test(plain)) return null;
    let [whole, fraction] = [plain, ''];
    const last = Math.max(plain.lastIndexOf('.'), plain.lastIndexOf(','));
    if (last >= 0) {
      const mark = plain[last];
      const mixed = plain.includes(mark === '.' ? ',' : '.');
      const thousands =
        !mixed &&
        (plain.indexOf(mark) !== last ||
          (/^[1-9]\d{0,2}[.,]\d{3}$/.test(plain) && (decimals > 2 ? mark !== decimalMark() : mark === ',')));
      if (!thousands) [whole, fraction] = [plain.slice(0, last), plain.slice(last + 1)];
    }
    // Thousands are parted by one mark throughout, in threes, or in twos above the first three.
    if (!/^(\d+|[1-9]\d{0,2}([.,])(\d{2,3}\2)*\d{3})$/.test(whole) || fraction.length > decimals) return null;
    const value = Number(whole.replace(/\D/g, '') + fraction.padEnd(decimals, '0'));
    return Number.isSafeInteger(value) ? value : null;
  }
  // The amount is a decimal number as text; it keeps the digits it came with. Only the household's own
  // currency, own, gets its plainest symbol: another "$" could be any dollar, so it is written CA$ or US$.
  function money(currency, amount, own) {
    const digits = amount.split('.')[1]?.length || 0;
    const plain = format(currency, digits, currency === own ? 'narrowSymbol' : 'symbol');
    // A currency with no symbol of its own to the locale comes as its code. Its narrow symbol replaces the code
    // only where it is no letters and not "$", which could be any dollar; otherwise the code stays.
    const bare = plain.formatToParts(0).find((part) => part.type === 'currency').value === currency;
    const narrow = bare && format(currency, digits, 'narrowSymbol');
    const clear = narrow && /^[^\p{L}$]+$/u.test(narrow.formatToParts(0).find((part) => part.type === 'currency').value);
    return (clear ? narrow : plain).format(amount);
  }

  // A day is text such as 2006-01-02, and counted in UTC, where every day has 24 hours.
  const DAY = 864e5;
  const utc = (date) => Date.parse(`${date}T00:00:00Z`);
  const addDays = (date, n) => new Date(utc(date) + n * DAY).toISOString().slice(0, 10);
  const daysBetween = (from, to) => Math.round((utc(to) - utc(from)) / DAY);
  // A formatter is dear to make, and a long list asks for the same ones at every row.
  const dateFormats = new Map();
  function dates(locale, options) {
    const key = locale + JSON.stringify(options);
    if (!dateFormats.has(key)) dateFormats.set(key, new Intl.DateTimeFormat(locale, options));
    return dateFormats.get(key);
  }
  const day = (date, options) => dates('en-IE', { ...options, timeZone: 'UTC' }).format(utc(date)).replace(',', '');
  const weekday = (date) => day(date, { weekday: 'long' });
  // Options that add the year to a day of another year than today's.
  const yearOf = (date, today) => (date.slice(0, 4) === today.slice(0, 4) ? {} : { year: 'numeric' });
  // The browser's IANA zone is what a person follows until they choose one on their profile.
  function browserZone() {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
    } catch {
      return 'UTC';
    }
  }
  let shownZone = browserZone();
  const setZone = (zone) => (shownZone = zone || browserZone());
  // Instants arrive in UTC, and the page shows the clock in the person's time zone.
  const clock = (time) =>
    dates('en-IE', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: shownZone }).format(new Date(time));
  // The calendar day an instant falls on in the person's time zone, written 2006-01-02.
  const localDay = (time) => {
    const parts = Object.fromEntries(
      dates('en-GB', { year: 'numeric', month: '2-digit', day: '2-digit', timeZone: shownZone })
        .formatToParts(new Date(time))
        .map((part) => [part.type, part.value]),
    );
    return `${parts.year}-${parts.month}-${parts.day}`;
  };

  const both = (list) =>
    list.length < 2 ? list.join('') : `${list.slice(0, -1).join(', ')} and ${list.at(-1)}`;
  const capital = (text) => text.slice(0, 1).toUpperCase() + text.slice(1);

  // Every word that names the budget's period: a day, a week or a month.
  function periodWords(unit, now, only) {
    return {
      unit,
      units: `${unit}s`,
      now: capital(now),
      back: `Back to ${now}`,
      earlier: `Earlier ${unit}`,
      later: `Later ${unit}`,
      started: `The new ${unit} has started`,
      budget: `${capital(now)}’s budget`,
      spent: `Spent ${now}`,
      coming: `Still to come ${now}`,
      over: ` over ${now}’s budget`,
      pastBudget: `That ${unit}’s budget`,
      noTopUp: `There was no top-up that ${unit}`,
      noBudget: `There was no budget that ${unit}`,
      allSpent: `All of that ${unit}’s budget was spent`,
      overspent: ` more than the ${unit}’s budget`,
      noPurchases: `There were no purchases that ${unit}.`,
      soon: `Purchases show up here through the ${unit}.`,
      failed: `${capital(now)} didn’t load`,
      failedPast: `That ${unit} didn’t load`,
      only: `${capital(only)} only`,
      seesOnly: `Sees ${only} only`,
      hidden: `Older ${unit}s stay hidden`,
      begins: unit === 'day' ? 'Decides when a day begins' : `Decides when a day and a ${unit} begin`,
    };
  }
  const PERIODS = {
    day: periodWords('day', 'today', 'today'),
    week: periodWords('week', 'this week', 'this week'),
    month: periodWords('month', 'this month', 'this month'),
  };
  // Until a budget is known, a period is a week.
  const periodOf = (every) => PERIODS[every] || PERIODS.week;

  const WEEKDAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
  function ordinal(n) {
    const tens = n % 100;
    const end = tens > 10 && tens < 14 ? 'th' : { 1: 'st', 2: 'nd', 3: 'rd' }[n % 10] || 'th';
    return `${n}${end}`;
  }
  // When a budget comes: "every Monday", "on the 28th", "every day".
  function rhythm({ every, day }) {
    if (every === 'day') return 'every day';
    if (every === 'month') return `on the ${ordinal(day)}`;
    return `every ${WEEKDAYS[day - 1]}`;
  }

  // ---- people

  const lookBacks = (every) => [
    ['period', periodOf(every).only],
    ['1m', '1 month'],
    ['3m', '3 months'],
    ['12m', '1 year'],
    ['all', 'Everything'],
  ];
  // The style sheet has the first 14 colours; after those, the ones from 2 repeat.
  const colour = (person) => `c${person.colour < 14 ? person.colour : 2 + ((person.colour - 2) % 12)}`;

  function face(person, size = '', picture = person.picture) {
    const letter = () =>
      h(
        `span.av.${colour(person)}${size && '.' + size}`,
        { role: 'img', 'aria-label': person.name },
        ([...person.name.trim()][0] || '?').toUpperCase(),
      );
    if (!picture) return letter();
    return h(`img.av${size && '.' + size}`, {
      src: picture,
      alt: person.name,
      draggable: 'false',
      onerror: (e) => e.currentTarget.replaceWith(letter()),
    });
  }

  // Drawing the picture again also drops what is hidden in the file, such as where it was taken.
  // The default is a 512 px square for a portrait; fit 'long' keeps the whole picture, its longer
  // side at most 1600 px and never enlarged.
  async function shrink(file, fit) {
    const address = URL.createObjectURL(file);
    let picture;
    try {
      // Both ways of decoding turn a phone photo upright by its EXIF orientation.
      if (fit === 'long' && window.createImageBitmap) {
        picture = await createImageBitmap(file, { imageOrientation: 'from-image' });
      } else {
        picture = new Image();
        picture.src = address;
        await picture.decode();
      }
      const wide = picture.naturalWidth || picture.width;
      const high = picture.naturalHeight || picture.height;
      const canvas = document.createElement('canvas');
      const side = Math.min(wide, high);
      let [sx, sy, sw, sh] = [(wide - side) / 2, (high - side) / 2, side, side];
      if (fit === 'long') {
        const scale = Math.min(1, 1600 / Math.max(wide, high));
        [sx, sy, sw, sh] = [0, 0, wide, high];
        canvas.width = Math.max(1, Math.round(wide * scale));
        canvas.height = Math.max(1, Math.round(high * scale));
      } else canvas.width = canvas.height = 512;
      const pen = canvas.getContext('2d');
      pen.fillStyle = '#fff';
      pen.fillRect(0, 0, canvas.width, canvas.height);
      pen.imageSmoothingQuality = 'high';
      pen.drawImage(picture, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise((done) => canvas.toBlob(done, 'image/jpeg', fit === 'long' ? 0.85 : 0.86));
      if (!blob) throw new Failure('not-a-picture');
      return blob;
    } catch {
      throw new Failure('not-a-picture');
    } finally {
      URL.revokeObjectURL(address);
      picture?.close?.();
    }
  }

  // ---- banks

  const KINDS = { current: 'Current account', savings: 'Savings', pocket: 'Pocket', card: 'Credit card', loan: 'Loan' };
  const tile = (name) =>
    h('span.tile', { 'aria-hidden': 'true' }, ([...name.trim()][0] || '?').toUpperCase());
  const sky = () => h('.sky', { 'aria-hidden': 'true' }, h('i.glow.a'), h('i.glow.b'));
  // The country whose banks to list: the one known, else the first the device is set to, where the list
  // has it; '' when neither is, for the person to choose.
  function bankCountry(countries, known) {
    if (countries.includes(known)) return known;
    for (const language of navigator.languages || []) {
      const region = new Intl.Locale(language).region;
      if (countries.includes(region)) return region;
    }
    return '';
  }

  // ---- the server

  class Failure extends Error {
    constructor(code, field = '', message = '') {
      super(code);
      this.code = code;
      this.field = field;
      this.message_ = message;
    }
  }

  // Reloading leads through the sign-in again. Once only, or a sign-in that never works would loop.
  function signInAgain() {
    try {
      if (sessionStorage.getItem('signing-in')) return false;
      sessionStorage.setItem('signing-in', '1');
    } catch {
      return false;
    }
    location.reload();
    return true;
  }

  // How long a message saying a write was refused is left to be read before a read may load the page over it.
  const TIME_TO_READ = 8000;
  let refused = 0; // when a write was last refused as signed out
  let writing = 0; // the writes not answered yet
  // Goes up as a write is sent and again as it goes through, and back if it does not: what was asked for at
  // another count may lack what has been written.
  let written = 0;

  // What a load of the page would throw away.
  // A name or a note saves as it is left, so one with the focus counts.
  const held = () => $('form[data-changed], .titleedit[data-unsaved], :is(.titleedit, .notefield, .catrename):focus');

  // The button of a message that says the sign-in has run out. An app on the Home Screen has no other way to
  // load the page again. The browser's own question before leaving does not show there.
  async function signIn() {
    // Where notes are all that holds the page, they are taken along. A name being typed is not one.
    const naming = $(':is(.titleedit, .catrename):focus');
    if (!held() || (!naming && (await window.kit.carryNotes?.()))) return location.reload();
    const anyway = () => {
      // Asked already, so the browser does not ask again. Leaving a field can mark a form as changed, so that
      // comes first.
      document.activeElement?.blur();
      for (const form of $$('form[data-changed]')) form.removeAttribute('data-changed');
      location.reload();
    };
    toast('Signing in will lose what is not saved.', false, { label: 'Sign in', act: anyway });
  }

  // Gives the answer, or throws a Failure with the code the page has words for.
  async function api(method, path, body, headers) {
    if (method === 'GET') return request(method, path, body, headers);
    // Asking the bank for news writes nothing of anybody's.
    const counts = path === '/api/refresh' ? 0 : 1;
    writing++;
    written += counts;
    try {
      const answer = await request(method, path, body, headers);
      written += counts;
      return answer;
    } catch (failure) {
      written -= counts;
      throw failure;
    } finally {
      writing--;
    }
  }

  async function request(method, path, body, headers) {
    const isFile = body instanceof Blob;
    let response;
    try {
      response = await fetch(path, {
        method,
        redirect: 'manual',
        headers: {
          'X-Time-Zone': browserZone(),
          ...(body ? { 'Content-Type': isFile ? body.type : 'application/json' } : {}),
          ...headers,
        },
        body: body && !isFile ? JSON.stringify(body) : body,
      });
    } catch {
      throw new Failure('offline');
    }
    if (response.ok) {
      try {
        sessionStorage.removeItem('signing-in');
      } catch {}
      if (response.status === 204) return null;
      try {
        return await response.json();
      } catch {
        throw new Failure('offline');
      }
    }
    const said = (await response.text().catch(() => '')).trim();
    let problem = null;
    try {
      problem = JSON.parse(said);
    } catch {}
    // A refusal that says why in plain words (a locked switch) is shown as the server wrote it.
    if (!problem && response.status === 409 && said) throw new Failure('conflict', '', said);
    // A sign-in that has run out sends the request to another site; an empty 403 has no valid sign-in.
    if (response.type === 'opaqueredirect' || (!problem && [401, 403].includes(response.status))) {
      // Only a read loads the page: a write would be lost without a word, as would what someone has typed.
      const mayLoad = method === 'GET' && !writing && !held() && Date.now() - refused > TIME_TO_READ;
      if (mayLoad && signInAgain()) return new Promise(() => {});
      if (method !== 'GET') refused = Date.now();
      throw new Failure('signed-out');
    }
    const { status } = response;
    throw Object.assign(new Failure(problem?.code || 'internal', problem?.field, problem?.message), { status, problem, answer: problem });
  }

  const FIELDS = {
    name: 'Enter a name of 1 to 30 characters.',
    email: 'Enter a whole email address.',
    last4: 'Enter the card’s last four digits.',
    amount: 'Enter an amount more than zero.',
    day: 'Choose the day it starts on.',
    icon: 'Choose one of the pictures.',
  };
  const SIGNED_OUT = 'Your sign-in has run out.';
  // Left out where a button stands beside the words.
  const RELOAD = ' Reload the page to sign in again.';
  const WORDS = {
    offline: 'The site can’t be reached. Check your connection and try again.',
    'signed-out': SIGNED_OUT + RELOAD,
    forbidden: 'Only the admin can do that.',
    'not-found': 'That is no longer here. Go back and open it again.',
    'admin-fixed': 'The admin can’t be removed or given another address here.',
    'email-taken': 'Someone else here already has this address.',
    'name-taken': 'Another category already has that name.',
    'not-a-picture': 'That file isn’t a picture we can use.',
    'too-large': 'That picture is too large.',
    unavailable: 'The bank can’t be reached right now. Try again in a few minutes.',
    'bad-request': 'Something here can’t be used. Check it and try again.',
    'none-counts': 'The budget needs one account.',
    currencies: 'The accounts that count must all be in one currency.',
    unusable: 'The bank can’t read that account. Choose another one.',
    'not-shared': 'Not everyone sees that account yet. It has to be shown to everyone before it can count.',
    counts: 'This account counts in the shared budget, so everyone sees it. The admin can stop it counting first.',
    changed: 'This had changed since, so look at it again.',
    'loses-transfer': 'Things changed meanwhile: the budget would now lose the regular transfer it follows. Close this and try again.',
    'no-price-key': 'Share prices aren’t being looked up. The admin can set that up in Settings, under Share prices.',
    'key-refused': 'Alpha Vantage refused the key. Check it in Settings, under Share prices.',
    'no-lookups': 'No more prices can be looked up today. Try again tomorrow.',
    'too-soon': 'Too many prices were asked for at once. Try again in a minute.',
    'unknown-ticker': 'Alpha Vantage knows no share by that ticker. Check it and search again.',
    'price-source': 'Alpha Vantage can’t be reached right now. Try again in a few minutes.',
    'units-fixed': 'It has purchases and sales, so enter a purchase or a sale, or correct the count.',
    'ticker-fixed': 'It has purchases and sales, so its ticker and currency can’t be changed for others.',
    'short-sale': 'That would leave a sale without the units it sold.',
  };
  // Units of shares are kept in hundred-millionths.
  const unitsOf = (units) =>
    `${(units / 1e8).toLocaleString('en-IE', { maximumFractionDigits: 8 })} ${units === 1e8 ? 'unit' : 'units'}`;
  // The sale with no id is the one being entered.
  function shortSale({ sale, held }) {
    const on = day(sale.day, { day: 'numeric', month: 'short', year: 'numeric' });
    return sale.id
      ? `That would leave your sale of ${unitsOf(sale.units)} on ${on} short: there would be only ${unitsOf(held)} for it.`
      : `You had ${unitsOf(held)} on ${on}, so a sale of ${unitsOf(sale.units)} can’t be entered.`;
  }
  // No answer came to a write, from the server or through what stands before it, so it may have been kept.
  const unanswered = (failure) => failure.code === 'offline' || (failure.status >= 500 && !failure.problem);
  // Gives what read answers, asked again for as long as the server is silent: without end while shown() says the
  // form is there, and for a minute once it has gone, after which it gives nothing.
  async function readAnew(read, shown) {
    let gone;
    for (;;) {
      try {
        return await read();
      } catch (failure) {
        if (!unanswered(failure)) throw failure;
      }
      gone = shown() ? undefined : (gone ?? Date.now());
      if (Date.now() - gone > 60000) return null;
      await wait(3000);
    }
  }

  const words = (failure) =>
    failure.message_ ||
    (failure.code === 'short-sale' && failure.problem?.sale && shortSale(failure.problem)) ||
    (failure.code === 'card-taken' && `Card ${failure.problem.last4} is ${failure.problem.holder}’s.`) ||
    // A 413 is a picture too large to send; a 400, figures too large to add up.
    (failure.code === 'too-large' && failure.status === 400 && 'Those figures are too large to add up. Check them.') ||
    (failure.code === 'bad-request' && FIELDS[failure.field]) ||
    WORDS[failure.code] ||
    'Something went wrong on the server. Try again in a moment.';

  // The words for a failure that has a Sign in button by it when it is the sign-in's.
  const wordsByButton = (failure) => (failure.code === 'signed-out' ? SIGNED_OUT : words(failure));

  // ---- forms

  // What stands where a page or part of one did not load, with the way to try again where there is one.
  const didNotLoad = (failure, again) =>
    h(
      '.none',
      h('h3', 'This didn’t load'),
      wordsByButton(failure),
      failure.code === 'signed-out'
        ? h('button.btn', { type: 'button', onclick: signIn }, h('span', 'Sign in'))
        : again && h('button.btn', { type: 'button', onclick: again }, h('span', 'Try again')),
    );

  const field = (label, control, hint) =>
    h('.field.tall', h('label', h('b', label), control), hint && h('span.hint', hint));

  const select = (attributes, options, chosen) =>
    h(
      'span.select',
      h(
        'select',
        attributes,
        options.map(([value, label]) => h('option', { value, selected: value === chosen }, label)),
      ),
      icons.down(),
    );

  // A list to pick one from. Each item is { value, title, hint, off }, and lead, an element before it.
  const choices = (name, items, chosen) =>
    h(
      '.ways',
      { role: 'radiogroup' },
      items.map((item) =>
        item.off
          ? h(
              '.way.plain.off',
              item.lead,
              h('span.t', h('b', item.title), item.hint && h('span.hint', item.hint)),
            )
          : h(
              'label.way.plain',
              h('input', { type: 'radio', name, value: item.value, checked: item.value === chosen }),
              item.lead,
              h('span.t', h('b', item.title), item.hint && h('span.hint', item.hint)),
              h('span.tickbox', icons.tick()),
            ),
      ),
    );

  function timeZones(current) {
    const all = Intl.supportedValuesOf?.('timeZone') || [];
    return all.includes(current) || !current ? all : [current, ...all];
  }

  function shake(el) {
    el.classList.add('bad');
    el.focus();
    move(
      el,
      [0, -8, 7, -5, 3, 0].map((x) => ({ transform: `translateX(${x}px)` })),
      { duration: 420, easing: 'ease-out' },
    );
  }

  // Says what went wrong beside the field at fault, or at the bottom when it is none of them.
  function explain(failure, form) {
    if (failure.quiet) return;
    const name = failure.code === 'email-taken' ? 'email' : failure.field;
    const input = name && form.elements[name];
    if (!input?.closest) return toast(`Not saved. ${words(failure)}`);
    const holder = input.closest('.field') || input.closest('.row') || input.parentNode;
    $('.wrong', holder)?.remove();
    holder.append(h('small.wrong', { role: 'alert' }, words(failure)));
    shake(input);
  }
  addEventListener('input', (e) => {
    e.target.classList?.remove('bad');
    e.target.closest?.('.field, .row')?.querySelector('.wrong')?.remove();
  });

  // The form that adds a person. save gets a NewPerson and returns a promise; the form shows what it
  // throws, or a tick. every is the length of the budget's period, for the look-back's words.
  function personForm(save, every = 'week') {
    const label = h('span', 'Add');
    const button = h('button.btn.main.wide', label, icons.tick());
    const text = (name, attributes) => h('input', { type: 'text', name, autocomplete: 'off', ...attributes });
    const name = text('name', { maxlength: 30 });
    const email = text('email', {
      type: 'email',
      inputmode: 'email',
      autocapitalize: 'off',
      spellcheck: 'false',
    });
    const last4 = text('last4', { inputmode: 'numeric', maxlength: 4, placeholder: 'Optional' });
    const form = h(
      'form.adding',
      { novalidate: true },
      field('Name', name),
      field('Email address', email),
      h(
        '.two',
        field('Can look back', select({ name: 'lookBack' }, lookBacks(every), '1m')),
        field('Card ending', last4),
      ),
      h(
        '.note',
        h('b', 'One more step in Cloudflare.'),
        ' Allow this address in Cloudflare Access too, or they can’t sign in.',
      ),
      button,
    );
    form.addEventListener('input', () => {
      form.dataset.changed = '';
      label.textContent = name.value.trim() ? `Add ${name.value.trim()}` : 'Add';
    });
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (button.disabled) return;
      const person = {
        name: name.value.trim(),
        email: email.value.trim(),
        lookBack: form.elements.lookBack.value,
        last4: last4.value.trim(),
      };
      if (!person.name) return explain(new Failure('bad-request', 'name'), form);
      if (!/^\S+@\S+\.\S+$/.test(person.email)) return explain(new Failure('bad-request', 'email'), form);
      if (person.last4 && !/^\d{4}$/.test(person.last4)) {
        return explain(new Failure('bad-request', 'last4'), form);
      }
      button.disabled = true;
      try {
        await save(person);
        delete form.dataset.changed;
        document.activeElement?.blur();
        button.classList.add('done');
      } catch (failure) {
        button.disabled = false;
        explain(failure, form);
      }
    });
    return form;
  }

  // ---- a name changed where it stands

  // Nothing may move under a pointer that is down, or its click lands elsewhere or nowhere.
  let pressed = false;
  const waiting = [];
  addEventListener('pointerdown', () => (pressed = true), true);
  for (const end of ['pointerup', 'pointercancel', 'contextmenu'])
    addEventListener(
      end,
      // The click follows within the same task.
      () =>
        setTimeout(() => {
          pressed = false;
          waiting.splice(0).forEach((go) => go());
        }),
      true,
    );
  // Resolves once no press is under way, and never within the task that asked.
  const released = () => new Promise((go) => (pressed ? waiting.push(go) : setTimeout(go)));

  // Puts a text field where holder's content is. Enter or leaving it saves and Escape cancels. value is the
  // name shown and own the one it has when nobody has named it: save gets "" for that one, and returns a
  // promise. back gives the control that opened the field, which may have been drawn again since.
  // A good save puts what was there back, so save must show the new name in it or draw holder again.
  // A field the page itself takes out saves nothing.
  function editInPlace({ holder, value, own, label, save, back, what, check, aside }) {
    // A second field would take the first for what to put back.
    if (holder.querySelector('.titleedit')) return;
    const was = [...holder.childNodes];
    const input = h('input.titleedit', {
      type: 'text',
      maxlength: 30,
      autocomplete: 'off',
      enterkeyhint: 'done',
      'aria-label': label,
      placeholder: own,
      ...what,
    });
    input.value = value;
    const wrong = h('small.wrong', { role: 'alert' });
    input.addEventListener('input', () => wrong.remove());
    let open = true;
    let saving = null; // the save on its way
    // Focus that has gone somewhere else stays there.
    const stayed = () => {
      const at = document.activeElement;
      return !at || at === document.body || holder.contains(at);
    };
    const close = () => {
      open = false;
      // save may have drawn the holder again, with the new name.
      if (input.parentNode === holder) holder.replaceChildren(...was);
    };
    const giveBack = () => stayed() && back?.()?.focus();
    async function send(name) {
      input.readOnly = true;
      try {
        await save(name);
      } catch (failure) {
        input.readOnly = false;
        input.dataset.unsaved = '';
        toast(`Not saved. ${words(failure)}`);
        if (stayed()) input.focus();
        return false;
      }
      // Closing may move what a press begun during the save is on.
      await released();
      close();
      return true;
    }
    // Resolves to whether the field is done with.
    function commit() {
      if (!open) return Promise.resolve(true);
      if (saving) return saving;
      const typed = input.value.trim();
      const name = typed === own ? '' : typed;
      if ((name || own) === value) {
        close();
        return Promise.resolve(true);
      }
      const why = check?.(typed);
      if (why) {
        input.dataset.unsaved = '';
        wrong.textContent = why;
        input.after(wrong);
        shake(input);
        return Promise.resolve(false);
      }
      return (saving = send(name).finally(() => (saving = null)));
    }
    input.commit = commit;
    input.drop = close;
    input.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== 'Escape') return;
      // The page has its own Escape, which this one must not reach.
      e.preventDefault();
      e.stopPropagation();
      if (e.key === 'Enter') return commit().then((closed) => closed && giveBack());
      if (saving) return;
      close();
      giveBack();
    });
    input.addEventListener('blur', () => released().then(() => input.isConnected && commit()));
    holder.replaceChildren(input, ...(aside ? [h('small', aside)] : []));
    input.focus();
    input.select();
  }

  // Saves every name still in its field under el: false when one of them could not be saved.
  const saveNames = (el) =>
    Promise.all($$('input.titleedit', el).map((input) => input.commit())).then((all) => all.every(Boolean));
  // Closes them unsaved.
  const dropNames = (el) => $$('input.titleedit', el).forEach((input) => input.drop());

  // ---- a short message at the bottom of #app

  // It is there from the start, as a screen reader only announces what changes in a box it knows.
  const box = $('#app').appendChild(h('div', { id: 'toast', role: 'status' }));
  let toastTimer;
  // next is a button beside the message, { label, act }, such as Undo; the message then stays longer.
  function toast(message, good, next) {
    if (message.includes(RELOAD)) {
      message = message.replace(RELOAD, '');
      next = { label: 'Sign in', act: signIn };
    }
    box.classList.remove('on');
    box.offsetWidth;
    box.replaceChildren(...(good ? [icons.tick()] : []), h('span', message));
    if (next) {
      const press = () => {
        box.classList.remove('on');
        next.act();
      };
      // The focus stays where it is, so that a name still being typed is seen as one.
      box.append(h('button', { type: 'button', onclick: press, onmousedown: (e) => e.preventDefault() }, next.label));
    }
    box.classList.toggle('bare', !good);
    box.classList.toggle('up', !!$('.now.on'));
    box.classList.add('on');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => box.classList.remove('on'), Math.max(next ? 6000 : 2300, message.length * 75));
  }

  // ---- a key held down

  // Enter or Space held presses once, whatever has the focus by then. In a field to write in it goes on.
  document.addEventListener(
    'keydown',
    (e) => {
      if (!e.repeat || (e.key !== 'Enter' && e.key !== ' ')) return;
      if (!e.target.matches('a, button, input, select, summary, [role=button]')) return;
      if (e.key === ' ' && e.target.matches('input:not([type=checkbox], [type=radio])')) return;
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    true,
  );

  window.kit = {
    $,
    $$,
    h,
    vars,
    drawing,
    icons,
    cardMark,
    catIcon,
    catLabel,
    CATEGORY_ICONS,
    ACCOUNT_ICONS,
    accIcon,
    accLabel,
    pictures,
    editInPlace,
    released,
    unfold,
    saveNames,
    dropNames,
    calm,
    wait,
    move,
    fold,
    swap,
    spring,
    POP,
    EASE,
    cash,
    wholeCash,
    even,
    currencySymbol,
    decimalsOf,
    currencyName,
    parseAmount,
    writeNumber,
    money,
    unitsOf,
    addDays,
    daysBetween,
    day,
    weekday,
    yearOf,
    browserZone,
    setZone,
    clock,
    localDay,
    both,
    capital,
    periodOf,
    WEEKDAYS,
    ordinal,
    rhythm,
    lookBacks,
    colour,
    face,
    KINDS,
    tile,
    sky,
    bankCountry,
    shrink,
    Failure,
    api,
    written: () => written,
    // For a press that answers the message: the next read loads the page at once.
    readNow: () => (refused = 0),
    words,
    unanswered,
    readAnew,
    wordsByButton,
    signIn,
    held,
    didNotLoad,
    field,
    select,
    choices,
    timeZones,
    shake,
    explain,
    personForm,
    toast,
  };
}
