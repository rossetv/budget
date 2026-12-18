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
    exchange: icon(
      '<path d="M3 7h13m-3.5-3.5L16 7l-3.5 3.5M17 13.5H4m3.5-3.2L4 13.5 7.5 17"></path>',
      20,
      1.7,
    ),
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

  const move = (el, frames, options = {}) =>
    el.animate(frames, {
      duration: 500,
      easing: SOFT,
      fill: 'backwards',
      ...options,
      ...(calm() ? { duration: 1, delay: 0 } : {}),
    });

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
  function cash(amount, { code, decimals }, whole = false) {
    const value = amount / 10 ** decimals;
    return format(code, whole ? 0 : decimals, 'narrowSymbol').format(whole ? Math.round(value) : value);
  }
  // An amount without the digits after the point when they are all zero, as in "€450 every Monday".
  function wholeCash(amount, currency) {
    if (!currency.code) return (amount / 10 ** currency.decimals).toLocaleString('en-IE');
    return cash(amount, currency, amount % 10 ** currency.decimals === 0);
  }
  const currencySymbol = (code) =>
    code
      ? format(code, 0, 'narrowSymbol')
          .formatToParts(0)
          .find((part) => part.type === 'currency').value
      : '';
  // What someone typed, such as "€1,250.50", in the currency's smallest unit, or null when it is no amount.
  // Only a currency's symbol or code may come before the digits, so "-5" is refused, not read as 5.
  function parseAmount(typed, decimals) {
    const plain = typed.replace(/[\s,]/g, '').replace(/^[\p{Sc}\p{L}]+/u, '');
    const match = /^(\d+)(?:\.(\d*))?$/.exec(plain);
    if (!match || (match[2] || '').length > decimals) return null;
    const value = Number(match[1] + (match[2] || '').padEnd(decimals, '0'));
    return Number.isSafeInteger(value) ? value : null;
  }
  // The amount is a decimal number as text; it keeps the digits it came with. Only the household's own
  // currency, own, gets its plainest symbol: another "$" could be any dollar, so it is written CA$ or US$.
  function money(currency, amount, own) {
    const digits = amount.split('.')[1]?.length || 0;
    return format(currency, digits, currency === own ? 'narrowSymbol' : 'symbol').format(amount);
  }

  // The plural name of a currency, as in "euros" or "US dollars".
  const currencyName = (code) =>
    new Intl.NumberFormat('en-IE', { style: 'currency', currency: code, currencyDisplay: 'name' })
      .formatToParts(2)
      .find((part) => part.type === 'currency').value;
  // "€1 = ₸503": one unit of the account's currency and what it is worth in the person's. Long rates keep
  // their whole units, short ones three significant digits.
  function rateIs({ from, to, rate }) {
    const worth = new Intl.NumberFormat('en-IE', {
      style: 'currency',
      currency: to.code,
      currencyDisplay: 'narrowSymbol',
      ...(rate >= 100
        ? { minimumFractionDigits: 0, maximumFractionDigits: 0 }
        : { minimumSignificantDigits: 3, maximumSignificantDigits: 3 }),
    });
    return `${cash(1, { code: from.code, decimals: 0 })} = ${worth.format(rate)}`;
  }

  // A day is text such as 2006-01-02, and counted in UTC, where every day has 24 hours.
  const DAY = 864e5;
  const utc = (date) => Date.parse(`${date}T00:00:00Z`);
  const addDays = (date, n) => new Date(utc(date) + n * DAY).toISOString().slice(0, 10);
  const daysBetween = (from, to) => Math.round((utc(to) - utc(from)) / DAY);
  const day = (date, options) =>
    new Intl.DateTimeFormat('en-IE', { ...options, timeZone: 'UTC' }).format(utc(date)).replace(',', '');
  const weekday = (date) => day(date, { weekday: 'long' });
  // Options that add the year to a day of another year than today's.
  const yearOf = (date, today) => (date.slice(0, 4) === today.slice(0, 4) ? {} : { year: 'numeric' });
  // A server's time carries its own offset: the clock is shown as written.
  const clock = (time) => time.slice(11, 16);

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
      pastBudget: `That ${unit}’s budget`,
      noTopUp: `There was no top-up that ${unit}`,
      noBudget: `There was no budget that ${unit}`,
      allSpent: `All of that ${unit}’s budget was spent`,
      overspent: ` more than the ${unit}’s budget`,
      noPurchases: `There were no purchases that ${unit}.`,
      soon: `Purchases show up here through the ${unit}.`,
      failed: `${capital(now)} didn’t load`,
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
  async function shrink(file) {
    const address = URL.createObjectURL(file);
    try {
      const picture = new Image();
      picture.src = address;
      await picture.decode();
      const canvas = document.createElement('canvas');
      const side = Math.min(picture.naturalWidth, picture.naturalHeight);
      canvas.width = canvas.height = 512;
      const pen = canvas.getContext('2d');
      pen.fillStyle = '#fff';
      pen.fillRect(0, 0, 512, 512);
      pen.imageSmoothingQuality = 'high';
      pen.drawImage(
        picture,
        (picture.naturalWidth - side) / 2,
        (picture.naturalHeight - side) / 2,
        side,
        side,
        0,
        0,
        512,
        512,
      );
      const blob = await new Promise((done) => canvas.toBlob(done, 'image/jpeg', 0.86));
      if (!blob) throw new Failure('not-a-picture');
      return blob;
    } catch {
      throw new Failure('not-a-picture');
    } finally {
      URL.revokeObjectURL(address);
    }
  }

  // ---- banks

  const KINDS = { current: 'Current account', savings: 'Savings' };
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
    constructor(code, field = '') {
      super(code);
      this.code = code;
      this.field = field;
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

  // Gives the answer, or throws a Failure with the code the page has words for.
  async function api(method, path, body) {
    const isFile = body instanceof Blob;
    let response;
    try {
      response = await fetch(path, {
        method,
        redirect: 'manual',
        headers: body ? { 'Content-Type': isFile ? body.type : 'application/json' } : {},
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
    const problem = await response.json().catch(() => null);
    // A sign-in that has run out sends the request to another site; an empty 403 has no valid sign-in.
    if (response.type === 'opaqueredirect' || (!problem && [401, 403].includes(response.status))) {
      // What someone has typed would be lost, so then they are told instead.
      if (!$('form[data-changed]') && signInAgain()) return new Promise(() => {});
      throw new Failure('signed-out');
    }
    throw new Failure(problem?.code || 'internal', problem?.field);
  }

  const FIELDS = {
    name: 'Enter a name of 1 to 30 characters.',
    email: 'Enter a whole email address.',
    last4: 'Enter the card’s last four digits.',
    amount: 'Enter an amount more than zero.',
    day: 'Choose the day it starts on.',
  };
  const WORDS = {
    offline: 'The site can’t be reached. Check your connection and try again.',
    'signed-out': 'Your sign-in has run out. Reload the page to sign in again.',
    forbidden: 'Only the admin can do that.',
    'not-found': 'That is no longer here. Go back and open it again.',
    'admin-fixed': 'The admin can’t be removed or given another address here.',
    'email-taken': 'Someone else here already has this address.',
    'not-a-picture': 'That file isn’t a picture we can use.',
    'too-large': 'That picture is too large.',
    unavailable: 'The bank can’t be reached right now. Try again in a few minutes.',
    'bad-request': 'Something here can’t be used. Check it and try again.',
    'none-counts': 'Tick at least one account.',
    currencies: 'The accounts that count must all be in one currency.',
    unusable: 'The bank can’t read that account. Choose another one.',
  };
  const words = (failure) =>
    (failure.code === 'bad-request' && FIELDS[failure.field]) ||
    WORDS[failure.code] ||
    'Something went wrong on the server. Try again in a moment.';

  // ---- forms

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

  // ---- a short message at the bottom of #app

  // It is there from the start, as a screen reader only announces what changes in a box it knows.
  const box = $('#app').appendChild(h('div', { id: 'toast', role: 'status' }));
  let toastTimer;
  function toast(message, good) {
    box.classList.remove('on');
    box.offsetWidth;
    box.replaceChildren(...(good ? [icons.tick()] : []), h('span', message));
    box.classList.toggle('bare', !good);
    box.classList.toggle('up', !!$('.now.on'));
    box.classList.add('on');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => box.classList.remove('on'), Math.max(2300, message.length * 75));
  }

  window.kit = {
    $,
    $$,
    h,
    vars,
    drawing,
    icons,
    cardMark,
    calm,
    wait,
    move,
    spring,
    POP,
    EASE,
    cash,
    wholeCash,
    currencySymbol,
    parseAmount,
    money,
    currencyName,
    rateIs,
    addDays,
    daysBetween,
    day,
    weekday,
    yearOf,
    clock,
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
    words,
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
