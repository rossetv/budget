'use strict';
// Regular payments: what comes round again, what is still to come this period, and what the household
// leaves out of the count.
{
  const { h, icons, api, words, toast, ordinal, day, cash, daysBetween, yearOf } = kit;

  const WEEK = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

  const when = (p) => {
    const on = p.cadence === 'weekly' ? WEEK[p.day] : `the ${ordinal(p.day)}`;
    const how = p.cadence === 'weekly' ? 'Weekly' : 'Monthly';
    return `${how} · ${p.flag === 'stopped' ? 'usually ' : ''}${on}${p.directDebit ? ', direct debit' : ''}`;
  };

  // How many times a weekly payment falls from its next day to the period's last, each counted in what is
  // still to come.
  const times = (p, last) => (p.cadence === 'weekly' && p.next ? Math.floor(daysBetween(p.next, last) / 7) + 1 : 1);

  // A member has no amount for a payment from before their look-back: it is shown as nothing, not as 0.00.
  const known = (p) => p.amount !== 0;

  function flagOf(p, money, today) {
    if (p.flag === 'stopped') {
      const since = p.lastSeen && day(p.lastSeen, { month: 'long', ...yearOf(p.lastSeen, today) });
      return ['stopped', since ? `Not seen since ${since}: stopped?` : 'Not seen lately: stopped?'];
    }
    if (p.flag === 'up') return ['up', p.previous == null ? 'Costs more' : `Up from ${money(p.previous)}`];
    if (p.flag === 'down') return ['down', p.previous == null ? 'Costs less' : `Down from ${money(p.previous)}`];
    return null;
  }

  budget.register('regular', () => {
    let page = null;
    const figure = h('.deck-fig');
    const track = h('.reg-bar', { 'aria-hidden': 'true' }, h('i'), h('i.due'));
    const legend = h('.reg-legend');
    const wide = h('.reg-wide', track, legend);

    // The bar is the budget: what is free, what is still to come, and what is spent is the rest of it.
    function paintWide() {
      const left = Math.max(0, page.left);
      const period = budget.view.page.period;
      const spent = period?.spent || 0;
      const whole = Math.max(period?.budget || 0, left);
      const owed = Math.min(page.comingSum, left);
      const share = (amount) => `${whole ? (amount / whole) * 100 : 0}%`;
      track.firstChild.style.width = share(left - owed);
      track.lastChild.style.width = share(owed);
      const line = (swatch, label, amount) =>
        h('div', h(`i${swatch}`), h('span', label), h('b', money(amount)));
      legend.replaceChildren(
        page.free < 0 ? line('.free', 'Short by', -page.free) : line('.free', 'Free to spend', page.free),
        line('.due', 'Still to come', page.comingSum),
        ...(spent > 0 ? [line('.spent', 'Spent', spent)] : []),
      );
      wide.hidden = false;
    }
    const body = h('.regular', { 'aria-live': 'polite' });
    const money = (amount) => cash(amount, page.currency);

    function row(p, count) {
      const today = budget.view.page.today;
      const flag = flagOf(p, money, today);
      // A payment late but within its allowance is expected still, not due again.
      const date = p.next && day(p.next, { weekday: 'short', day: 'numeric', month: 'short' });
      const next = !p.next ? '' : p.next < today ? `Due ${date}` : `Next ${date}`;
      const n = count && !p.leftOut ? times(p, page.last) : 1;
      return h(
        'button.reg',
        {
          type: 'button',
          'aria-pressed': String(p.leftOut),
          'data-stream': p.stream,
          onclick: (event) => toggle(p, event.currentTarget),
        },
        h('span.reg-icon', icons.regular()),
        h(
          'span.reg-text',
          h('span.reg-name', p.name),
          h('small', when(p)),
          flag && h(`small.flag.${flag[0]}`, flag[1]),
        ),
        h(
          'span.reg-end',
          known(p) && h('b', money(p.amount), n > 1 && h('span.reg-times', ` ×${n}`)),
          h('small', p.leftOut ? 'Left out' : next),
        ),
      );
    }

    function group(title, list, total, count) {
      if (!list.length) return null;
      return h(
        'section',
        h('.reg-head', h('h2', title), total != null && h('span', money(total))),
        list.map((p) => row(p, count)),
      );
    }

    function draw(next, focus) {
      const first = !page;
      page = next;
      const coming = page.comingSum;
      const by = budget.beforeDay(page.last);
      // No budget is a missing free figure; an older answer says it with no left, and a free of nothing.
      const none = page.free == null || page.left == null;
      const counted = page.coming.filter((p) => !p.leftOut).length;
      const of = none ? '' : `of ${money(page.left)} left, `;
      const phone =
        coming > 0
          ? `${of}after ${money(coming)} still to come ${by}`
          : `${of}nothing else is due ${by}`;
      const promise =
        coming > 0
          ? `Of the ${money(page.left)} left, ${money(coming)} is already promised to ${counted} regular ${counted === 1 ? 'payment' : 'payments'} ${by}.`
          : `Of the ${money(page.left)} left, nothing else is promised ${by}.`;
      const fill = () => {
        if (none) {
          figure.replaceChildren(
            h('p', `There is no budget for this period${coming > 0 ? `, and ${money(coming)} is still to come ${by}` : ''}.`),
          );
          wide.hidden = true;
        } else {
          figure.replaceChildren(
            h('span.fig', money(page.free)),
            h('p', h('span.reg-phone', phone), h('span.reg-wide-text', promise)),
          );
          paintWide();
        }
        const any = page.coming.length || page.later.length || page.stopped.length;
        body.replaceChildren(
          h('p.reg-note', 'Found by the same payment to the same place three times. Tap one that isn’t regular to leave it out.'),
          ...(any
            ? [
                group('Still to come this period', page.coming, page.comingSum, true),
                // A payment that looks stopped is not counted, so it sits with the later ones and says so.
                group('Later', [...page.later, ...page.stopped], page.laterSum),
              ].filter(Boolean)
            : [h('.none', h('h3', 'No regular payments yet'), 'They show up once a payment has come three times.')]),
        );
      };
      // Only what takes the place of the note comes in moving; the card's heading stays as it was.
      if (first) kit.swap(() => [body.parentElement, ...body.children, ...figure.children, wide, ...legend.children], fill, figure.closest('.deck-card'));
      else fill();
      if (focus) body.querySelector(`[data-stream="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
    }

    let inflight = 0;

    // Each tap keeps its own button busy until its own answer; the page is redrawn from a fresh read only once
    // none is in flight, so no answer is dropped and none can leave an older change out.
    async function toggle(p, button) {
      if (button.disabled) return;
      button.disabled = true;
      inflight++;
      try {
        await api(p.leftOut ? 'DELETE' : 'PUT', `/api/regular/${encodeURIComponent(p.stream)}/out`);
        budget.reread();
      } catch (failure) {
        toast(words(failure));
      } finally {
        button.disabled = false;
        inflight--;
      }
      if (inflight) return;
      try {
        draw(await api('GET', '/api/regular'), p.stream);
      } catch (failure) {
        toast(words(failure));
      }
    }

    async function load() {
      body.replaceChildren(h('p.reg-note', 'Looking for regular payments…'));
      try {
        draw(await api('GET', '/api/regular'));
      } catch (failure) {
        body.replaceChildren(
          h('.none', h('h3', 'This didn’t load'), words(failure), h('button.btn', { onclick: load }, h('span', 'Try again'))),
        );
      }
    }
    load();

    return budget.screen({
      title: 'Regular payments',
      card: [h('.deck-head', h('b', 'Free to spend'), figure), wide],
      body,
    });
  });
}
