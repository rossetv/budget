'use strict';
// The insights page: how the week or the month stands against the budget, ring by ring and bar by bar,
// and where the money went. The sheets that list more open from here.
{
  const { h, vars, drawing, icons, catIcon, calm, move, cash, face, api, day, toast } = kit;

  const sheet = (name, ...args) => budget.insightsSheets?.[name]?.(...args);
  // Not a button until the page says there is something to open. A button's content is presentational, so
  // its name carries the content too.
  const pressable = (el, press) => {
    el.addEventListener('click', press);
    el.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      press();
    });
  };

  // ---- figures. An exact amount is written as the week writes it. One that is not exact is shown in whole
  // units, after a grey ~.

  const whole = (amount, currency) =>
    currency.code
      ? cash(amount, currency, true)
      : Math.round(amount / 10 ** currency.decimals).toLocaleString('en-IE');
  const text = (a, currency) => (a.exact ? kit.wholeCash(a.amount, currency) : '~' + whole(a.amount, currency));
  const figure = (a, currency) =>
    a.exact ? [kit.wholeCash(a.amount, currency)] : [h('span.ip-about', '~'), whole(a.amount, currency)];
  const cents = (amount, exact) => ({ amount, exact });

  // The hero's figure: dollars big and cents small, as the week's balance is.
  function bigFigure(a, currency) {
    if (!a.exact || !currency.decimals || !currency.code) return figure(a, currency);
    const full = cash(a.amount, currency);
    const cut = full.length - currency.decimals - 1;
    return [full.slice(0, cut), h('small', full.slice(cut))];
  }

  const ringShape = kit.drawing(
    '<svg class="ip-ring" viewBox="0 0 32 32" role="img"><circle cx="16" cy="16" r="12"></circle><path d="m10.5 16.5 3.8 3.8 7.4-8"></path></svg>',
  );

  // ---- the page

  function page() {
    const caches = {};
    let range = 'week';
    let data = null;
    let top = null;
    let armed = false;
    let dropped = false;

    const person = (() => {
      try {
        return budget.me();
      } catch {
        return null;
      }
    })();

    const title = h('h1');
    const sub = h('.ip-sub');
    const big = h('.ip-big');
    const rings = h('.ip-rings');
    const lines = h('dl.ip-lines');
    const back = h(
      'button.ins-back',
      { 'aria-label': 'Back to the week' },
      icons.arrow(),
    );
    const me = h(
      '.ip-me',
      person ? h('button.me', { 'aria-label': 'Your profile', onclick: () => budget.push('profile') }, face(person)) : null,
    );
    // The panel sits where the week's does, so that the page seems to step in place.
    const paper = document.querySelector('.week .paper');
    const lead = paper && paper.getBoundingClientRect().top - document.querySelector('.week').getBoundingClientRect().top;
    const hero = h('header.ins-hero', kit.sky(), h('.ip-title', title, sub), back, me, big, rings, lines);

    if (lead > 0) vars(hero, { '--lead': lead + 'px' });

    const pick = (name) =>
      h('button', { 'aria-pressed': String(name === range), onclick: () => choose(name) }, name === 'week' ? 'This week' : 'This month');
    const weekButton = pick('week');
    const monthButton = pick('month');
    const choice = h('.ip-range', { role: 'group', 'aria-label': 'Range' }, weekButton, monthButton);

    const eachName = h('h3');
    const eachNote = h('span');
    const budgetLine = h('i.ip-budget');
    const columns = h('.ip-cols');
    const labels = h('.ip-labels');
    const barsBox = h('.ip-bars', budgetLine, columns);
    const barsSection = h('section', h('.ip-hd', eachName, eachNote), barsBox, labels);

    const total = h('span');
    const catList = h('.ip-list');
    const placeList = h('.ip-list');
    const allCats = h('button.ip-all', { onclick: () => sheet('categories', range) }, 'All categories');
    const allPlaces = h('button.ip-all', { onclick: () => sheet('places', range) }, 'All places');
    const where = h(
      'section.ip-where',
      h('.ip-hd', h('h3', 'Where it went'), total),
      h(
        '.ip-two',
        h('div', h('.ip-sort', 'Categories'), catList, allCats),
        h('div', h('.ip-sort', 'Places'), placeList, allPlaces),
      ),
    );

    const panel = h('main.ins-panel', choice, barsSection, where);
    const root = h('.insights', hero, panel);

    function fit() {
      vars(big, { '--fs': '' });
      const room = hero.clientWidth - 2 * parseFloat(getComputedStyle(big).left);
      const size = parseFloat(getComputedStyle(big).fontSize);
      if (room > 0 && big.offsetWidth > room) vars(big, { '--fs': Math.floor(((size * room) / big.offsetWidth) * 10) / 10 + 'px' });
    }
    // The figure is measured again when the hero changes size and when its own size changes, as it does when
    // the font arrives.
    const sizes = new ResizeObserver(fit);
    sizes.observe(hero);
    sizes.observe(big);

    // ---- drawing a range

    let recap = null;
    for (const el of [rings, lines]) pressable(el, () => recap && sheet('recap', recap));
    const name = (el) =>
      el === rings
        ? ['Recap', ...[...rings.children].map((r) => r.getAttribute('aria-label'))].join('. ')
        : ['Recap', ...[...lines.children].map((r) => [...r.children].map((c) => c.textContent).join(' '))].join('. ');
    const arm = () => {
      for (const el of [rings, lines]) {
        el.classList.toggle('open', !!recap);
        if (recap) {
          el.setAttribute('role', 'button');
          el.tabIndex = 0;
          el.setAttribute('aria-label', name(el));
        } else {
          el.removeAttribute('role');
          el.removeAttribute('tabindex');
          el.removeAttribute('aria-label');
        }
      }
    };

    function drawHero(d) {
      const { hero: figures, currency } = d;
      const hidden = figures.hidden || !figures.leftOver;
      title.textContent = hidden ? 'Spent' : 'Left over';
      sub.textContent = d.range === 'week' ? 'This week' : day(d.period.first, { month: 'long' });
      const shown = hidden ? figures.spent : figures.leftOver;
      big.replaceChildren(...bigFigure(shown, currency));
      big.setAttribute('role', 'img');
      big.setAttribute('aria-label', big.textContent);
      fit();

      const row = (name, value) => h('div', h('dt', name), h('dd', value));
      const first =
        d.range === 'week' && d.streak
          ? row('In a row under budget', `${d.streak.weeks}${d.streak.edge ? '+' : ''} week${d.streak.weeks === 1 ? '' : 's'}`)
          : row('Spent so far', figure(figures.spent, currency));
      const average = figures.average
        ? [
            figure(figures.average, currency),
            d.line ? h('span.ip-of', [' of ', figure(d.line, currency)]) : null,
          ]
        : '–';
      lines.replaceChildren(first, row(d.range === 'week' ? 'Average day' : 'Average week', average));

      recap = d.recap ? d : null;
      arm();
    }

    const ringWords = {
      under: 'Under budget, spent',
      over: 'Over budget, spent',
      current: 'So far, spent',
      done: 'Spent',
      future: 'Not yet',
      hidden: 'Not shown',
    };
    function drawRings(d) {
      rings.replaceChildren(
        ...d.buckets.map((b) => {
          const svg = ringShape();
          svg.classList.add('ip-' + b.state);
          svg.setAttribute(
            'aria-label',
            ringWords[b.state] + (b.spent && b.state !== 'future' ? ' ' + text(b.spent, d.currency) : ''),
          );
          return svg;
        }),
      );
      vars(rings, { '--n': d.buckets.length });
      rings.classList.toggle('ip-wait', !armed);
      arm();
      if (armed && !dropped) drop();
    }

    function drawBars(d) {
      const { currency, buckets } = d;
      eachName.textContent = d.unit === 'week' ? 'Each week' : 'Each day';
      eachNote.replaceChildren(...(d.line ? [...figure(d.line, currency), ` a ${d.unit}`] : []));
      const scale = d.line
        ? d.line.amount
        : Math.max(1, ...buckets.map((b) => b.spent?.amount ?? 0));
      const px = (v) => Math.round((Math.max(v, 0) / scale) * 96);
      budgetLine.hidden = !d.line;
      vars(columns, { '--n': buckets.length });
      vars(labels, { '--n': buckets.length });
      columns.replaceChildren(
        ...buckets.map((b, i) => {
          const spent = b.spent?.amount ?? 0;
          const empty = b.state === 'future' || b.state === 'hidden';
          // Whatever the state, a bar stays in its box: up to the budget line, and a little above it.
          const full = b.state === 'over' || spent > scale;
          const over = empty ? 0 : Math.min(px(spent - scale), 36);
          const base = empty ? 4 : Math.max(4, px(full ? scale : spent));
          const opens = d.range === 'week' && !empty;
          const bar = h(opens ? 'button.ip-bar' : '.ip-bar', h('i.top'), h('i.base'));
          bar.classList.add('ip-' + b.state);
          if (over) bar.classList.add('capped');
          if (opens) {
            bar.classList.add('open');
            bar.addEventListener('click', () => sheet('purchases', { day: b.first }));
            bar.setAttribute('aria-label', `${day(b.first, { weekday: 'long' })}, ${text(b.spent ?? cents(0, true), currency)}`);
          }
          vars(bar, { '--b': base + 'px', '--o': over + 'px' });
          if (!calm()) {
            move(bar, [{ transform: 'scaleY(0)' }, { transform: 'none' }], {
              duration: 800,
              delay: i * 50,
            });
          }
          return bar;
        }),
      );
      labels.replaceChildren(
        ...buckets.map((b) =>
          h('span', d.range === 'week' ? day(b.first, { weekday: 'narrow' }) : String(Number(b.first.slice(8)))),
        ),
      );
    }

    function drawTop(t) {
      total.replaceChildren(...figure(cents(t.total, t.exact), t.currency));
      const quiet = () => h('.ip-empty', 'Nothing spent');
      catList.replaceChildren(
        ...(t.categories.length
          ? t.categories.map((c) => {
              const hot = c.change != null && c.change >= 10;
              const change =
                c.change == null ? null : h(hot ? 'b.hot' : 'b', `${c.change > 0 ? '↑' : c.change < 0 ? '↓' : ''}${Math.abs(c.change)}%`);
              return h(
                'button.ip-row',
                { onclick: () => sheet('purchases', { range, category: c.id }) },
                h('span.ip-tile', catIcon(c.icon)),
                h(
                  'span.ip-what',
                  h('span.ip-name', c.name),
                  h('span.ip-sum', h('span.ip-amt', figure(cents(c.amount, t.exact), t.currency)), ' ', change),
                ),
              );
            })
          : [quiet()]),
      );
      placeList.replaceChildren(
        ...(t.places.length
          ? t.places.map((p) =>
              h(
                'button.ip-row',
                { onclick: () => sheet('purchases', { range, place: p.key }) },
                h('span.ip-tile.initial', p.initial),
                h(
                  'span.ip-what',
                  h('span.ip-name', p.name),
                  h('span.ip-sum', h('span.ip-amt', figure(cents(p.amount, t.exact), t.currency)), ` ${p.visits}×`),
                ),
              ),
            )
          : [quiet()]),
      );
    }

    function draw() {
      if (!data || !top) return;
      drawHero(data);
      drawRings(data);
      drawBars(data);
      drawTop(top);
    }

    // The range on show changes once its figures are in; until then, and if they never come, the buttons
    // still say what is on the page.
    let want = range;
    async function choose(name) {
      want = name;
      const got = (caches[name] ??= Promise.all([
        api('GET', `/api/insights?range=${name}`),
        api('GET', `/api/insights/top?range=${name}`),
      ]));
      try {
        const [d, t] = await got;
        if (want !== name) return;
        [range, data, top] = [name, d, t];
        weekButton.setAttribute('aria-pressed', String(name === 'week'));
        monthButton.setAttribute('aria-pressed', String(name === 'month'));
        draw();
      } catch {
        delete caches[name];
        if (want !== name) return;
        want = range;
        if (!data) {
          title.textContent = 'Spent';
          sub.textContent = name === 'week' ? 'This week' : 'This month';
          big.removeAttribute('role');
          big.removeAttribute('aria-label');
          big.textContent = '–';
        }
        toast('Could not load the figures');
      }
    }

    function drop() {
      dropped = true;
      rings.classList.remove('ip-wait');
      [...rings.children].forEach((ring, i) =>
        move(
          ring,
          [
            { opacity: 0, transform: 'translateY(-56px)', easing: 'cubic-bezier(.5,0,.9,.5)' },
            { opacity: 1, transform: 'translateY(0)', offset: 0.55, easing: 'cubic-bezier(.2,.6,.4,1)' },
            { opacity: 1, transform: 'translateY(-5px)', offset: 0.78, easing: 'cubic-bezier(.6,0,.8,.4)' },
            { opacity: 1, transform: 'translateY(0)' },
          ],
          { duration: 600, delay: i * 60, easing: 'linear' },
        ),
      );
    }
    root.dropIn = () => {
      armed = true;
      if (data && !dropped) drop();
    };
    choose('week');
    // With nobody to call dropIn, the rings still come in.
    setTimeout(root.dropIn, 1500);
    return root;
  }

  budget.insights = {
    page,
    // The rings of the page on show come in one by one, once the panel has landed.
    dropIn: () => document.querySelector('.insights')?.dropIn?.(),
  };
}
