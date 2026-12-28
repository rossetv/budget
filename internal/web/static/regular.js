'use strict';
// Regular payments: what comes round again, what is still to come this period, and what the household
// leaves out of the count.
{
  const { h, icons, api, words, toast, ordinal, day, cash, daysBetween, yearOf } = kit;

  const WEEK = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

  const when = (p) => {
    const how = p.cadence === 'weekly' ? 'Weekly' : 'Monthly';
    const on = p.cadence === 'weekly' ? WEEK[p.day] : `the ${ordinal(p.day)}`;
    return `${how} · ${on}${p.directDebit ? ', direct debit' : ''}`;
  };

  // How many times a weekly payment falls from its next day to the period's last, each counted in what is
  // still to come.
  const times = (p, last) => (p.cadence === 'weekly' && p.next ? Math.floor(daysBetween(p.next, last) / 7) + 1 : 1);

  // A member has no amount for a payment from before their look-back: it is shown as nothing, not as 0.00.
  const known = (p) => p.amount !== 0;

  function flagOf(p, money) {
    if (p.flag === 'up') return ['up', p.previous == null ? 'Costs more' : `Up from ${money(p.previous)}`];
    if (p.flag === 'down') return ['down', p.previous == null ? 'Costs less' : `Down from ${money(p.previous)}`];
    return null;
  }

  budget.register('regular', (p) => {
    let page = null;
    const figure = h('.deck-fig.regular-fig');
    const heading = h('b');
    const track = h('.bar.reg-bar', { 'aria-hidden': 'true' }, h('i'), h('i'), h('i.due'));
    const legend = h('.reg-legend');
    const wide = h('.reg-wide', track);

    // The large figure stays on one line: where the card is narrower than it, it takes the size that fits.
    function fit() {
      const fig = figure.querySelector('.fig');
      if (!fig) return;
      kit.vars(fig, { 'font-size': '' });
      const room = figure.clientWidth;
      if (room > 0 && fig.scrollWidth > room) {
        kit.vars(fig, { 'font-size': `${Math.floor((parseFloat(getComputedStyle(fig).fontSize) * room) / fig.scrollWidth)}px` });
      }
    }
    new ResizeObserver(fit).observe(figure);

    // What is free after the bills, and the sum it comes from: Home's own rows, less what is still to come. A sum
    // of one part is no sum, and is not written out.
    function paintCard(period, s, any) {
      // The sum needs no "of the whole", only that the budget is gone or gone over.
      const line = ({ name, label, amount, of }) =>
        h('div', { 'data-key': name }, h(`i.${name}`), h('span', label), h('b', amount, name === 'budget.drained' && h('span.reg-of', ` ${of}`)));
      const by = budget.byDay(page.last);
      const rows = budget.partsOf(period, s).filter(({ name, label }) => name !== 'saved' && name !== 'pending' && label !== 'Outside goals');
      heading.textContent = s.short > 0 ? 'Short by' : 'Free to spend';
      figure.closest('.deck-card').dataset.tone = s.short > 0 ? 'fast' : 'ok';
      figure.replaceChildren(h('span.fig', money(s.short || s.free)), s.coming > 0 || !any ? '' : h('p', `Nothing else is due ${by}`));
      if (s.coming > 0) rows.push({ name: 'due', label: `Still to come ${by}`, amount: `−${money(s.coming)}` });
      legend.replaceChildren(...rows.map(line));
      legend.classList.toggle('tight', budget.isTight(rows, 32));
      fit();
      wide.hidden = period.budget === null && !period.now.expected;
      budget.fillBar(track, budget.shares(period, s));
    }
    const body = h('.regular', { 'aria-live': 'polite' });
    const money = (amount) => cash(amount, page.currency);

    function row(p, count) {
      const today = budget.view.page.today;
      const flag = flagOf(p, money);
      const stopped = p.flag === 'stopped';
      const date = p.next && day(p.next, { weekday: 'short', day: 'numeric', month: 'short' });
      const last = p.lastSeen && day(p.lastSeen, { month: 'long', ...yearOf(p.lastSeen, today) });
      // A payment late but within its allowance is expected still, not due again.
      const at = stopped ? (last ? `Last in ${last}` : '') : p.next && p.next < today ? `Was due ${date}` : date || '';
      const n = count && !p.leftOut ? times(p, page.last) : 1;
      // A payment that stopped is in no sum, so there is nothing to tick.
      const out = p.leftOut && !stopped;
      return h(
        `.reg${out ? '.out' : ''}`,
        { 'data-key': p.stream },
        !stopped && h(
          'button.reg-tick',
          {
            type: 'button',
            role: 'checkbox',
            'aria-checked': String(!p.leftOut),
            'aria-label': `Count ${p.name}`,
            'data-stream': p.stream,
            onclick: (event) => toggle(p, event.currentTarget),
          },
          h('span.tickbox', icons.tick()),
        ),
        h(
          'span.reg-text',
          h('span.reg-name', p.name),
          h('small', when(p)),
          flag && h(`small.flag.${flag[0]}`, flag[1]),
        ),
        h(
          'span.reg-end',
          known(p) && h('b', money(p.amount), n > 1 && h('span.reg-times', ` ×${n}`)),
          h('small', out ? 'Not counted' : at),
        ),
      );
    }

    function group(title, list, total, count) {
      if (!list.length) return null;
      return h(
        'section',
        h('.reg-head', { 'data-key': title }, h('h2', title), total != null && h('span', money(total))),
        list.map((p) => row(p, count)),
      );
    }

    // In place of saying there are none, where the plan has payments that repeat to offer, or some like its lines.
    function offer({ n, likes }) {
      const go = { type: 'button', 'data-go': 'plan-found/', 'data-key': 'plan-found/', onclick: () => budget.push('plan-found') };
      if (n)
        return h(
          '.acc-picked',
          h('span.t', h('b', `${n} repeating ${n === 1 ? 'payment' : 'payments'} not in your plan`)),
          h('button.btn', go, h('span', 'Look')),
        );
      return h(
        'button.row.add',
        go,
        h('span.av.plus.onward', icons.arrow()),
        h('span.t', h('b', likes === 1 ? '1 payment like one in your plan' : `${likes} payments like ones in your plan`)),
        icons.arrow(),
      );
    }

    function draw(next, offered, focus) {
      const first = !page;
      page = next;
      const { period } = budget.view.page;
      const said = kit.periodOf(period?.every);
      const any = page.coming.length || page.later.length || page.stopped.length;
      const fill = () => {
        if (period?.now) {
          // The Extra is the one this answer was worked out with: the main page's may be older.
          const extra = page.free == null ? period.now.extra : page.free - (page.left ?? 0) + page.comingSum;
          paintCard(period, budget.spending(period, page.comingSum, page.left ?? 0, extra), any);
        } else {
          // No balance yet, so nothing to take it from.
          heading.textContent = said.coming;
          figure.replaceChildren(h('span.fig', money(page.comingSum)));
          fit();
          wide.hidden = true;
        }
        body.replaceChildren(
          ...(any
            ? [
                group(said.coming, page.coming, page.comingSum, true),
                group('Later', page.later, page.laterSum),
                // In no sum, since nothing says it comes again.
                group('Not seen lately', page.stopped),
              ].filter(Boolean)
            : [offered ? offer(offered) : h('.none', h('h3', 'No regular payments yet'))]),
        );
      };
      const moving = () => [body.parentElement, ...body.querySelectorAll('.reg-head, .reg, .none, .acc-picked, .row'), ...figure.children, wide, ...legend.children];
      if (first) kit.swap(moving, fill, figure.closest('.deck-card'));
      else fill();
      if (focus) body.querySelector(`[data-stream="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
    }

    let inflight = 0;
    let asked = 0;

    // Draws a fresh read, unless a later one has been asked for meanwhile or a tick is still being saved.
    async function read(focus) {
      const mine = ++asked;
      const answer = await api('GET', '/api/regular');
      let offered = null;
      if (!answer.coming.length && !answer.later.length && !answer.stopped.length) {
        // Counted as the plan's banner counts them. Unread, there is nothing to lead to.
        const repeats = await api('GET', '/api/plan/repeats').catch(() => []);
        const n = repeats.filter((r) => !r.own && !r.like).length;
        const likes = repeats.filter((r) => r.like).length;
        if (n || likes) offered = { n, likes };
      }
      if (mine === asked && !inflight) draw(answer, offered, focus);
    }

    // Each tap keeps its own button busy until its own answer; the page is redrawn from a fresh read only once
    // none is in flight, so no answer is dropped and none can leave an older change out.
    async function toggle(payment, button) {
      if (button.ariaBusy === 'true') return;
      button.ariaBusy = 'true';
      const tick = (on) => {
        button.setAttribute('aria-checked', String(on));
        button.parentElement.classList.toggle('out', !on);
      };
      tick(payment.leftOut);
      inflight++;
      try {
        await api(payment.leftOut ? 'DELETE' : 'PUT', `/api/regular/${encodeURIComponent(payment.stream)}/out`);
        budget.reread();
      } catch (failure) {
        tick(!payment.leftOut);
        toast(words(failure));
      } finally {
        button.ariaBusy = 'false';
        inflight--;
      }
      if (inflight) return;
      try {
        await read(payment.stream);
      } catch (failure) {
        toast(words(failure));
      }
    }

    async function load() {
      heading.textContent = 'Free to spend';
      body.replaceChildren(
        ...[52, 64, 44].map((width) =>
          h('.bones', kit.vars(h('i.bone'), { width: '26px', height: '26px', 'border-radius': '50%' }), h('span', kit.vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` })), kit.vars(h('i.bone'), { width: '58px', height: '17px' })),
        ),
      );
      try {
        await read();
      } catch (failure) {
        body.replaceChildren(
          h('.none', h('h3', 'This didn’t load'), words(failure), h('button.btn', { onclick: load }, h('span', 'Try again'))),
        );
      }
    }
    load();
    // What changes elsewhere, or while the app was away, is read again.
    p.again = () => page && !inflight && read(body.querySelector(':focus')?.dataset.stream).catch(() => {});

    return budget.screen({
      title: 'Regular payments',
      look: '.sw',
      card: [h('.deck-head', heading), figure, h('.deck-foot.reg-sum', wide, legend)],
      body,
    });
  });
}
