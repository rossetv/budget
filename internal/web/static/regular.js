'use strict';
// Regular payments: what comes round again, what is still to come this period, and what the household
// leaves out of the count.
{
  const { h, icons, api, words, toast, ordinal, day, cash } = kit;

  const WEEK = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

  const when = (p) => {
    const on = p.cadence === 'weekly' ? WEEK[p.day] : `the ${ordinal(p.day)}`;
    const how = p.cadence === 'weekly' ? 'Weekly' : 'Monthly';
    return `${how} · ${on}${p.directDebit ? ', direct debit' : ''}`;
  };

  // A member has no amount for a payment from before their look-back: it is shown as nothing, not as 0.00.
  const known = (p) => p.amount !== 0;

  function flagOf(p, money) {
    if (p.flag === 'stopped') return ['stopped', 'Not seen lately: stopped?'];
    if (p.flag === 'up') return ['up', p.previous == null ? 'Costs more' : `Up from ${money(p.previous)}`];
    if (p.flag === 'down') return ['down', p.previous == null ? 'Costs less' : `Down from ${money(p.previous)}`];
    return null;
  }

  budget.register('regular', () => {
    let page = null;
    const figure = h('.deck-fig');
    const body = h('.regular', { 'aria-live': 'polite' });
    const money = (amount) => cash(amount, page.currency);

    function row(p) {
      const flag = flagOf(p, money);
      const next = p.next ? `Next ${day(p.next, { weekday: 'short', day: 'numeric', month: 'short' })}` : '';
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
          known(p) && h('b', money(p.amount)),
          h('small', p.leftOut ? 'Left out' : next),
        ),
      );
    }

    function group(title, list, total) {
      if (!list.length) return null;
      return h(
        'section',
        h('.reg-head', h('h2', title), total != null && h('span', money(total))),
        list.map(row),
      );
    }

    function draw(next, focus) {
      page = next;
      const coming = page.comingSum;
      const before = day(page.last, { weekday: 'long' });
      const of = page.left == null ? '' : `of ${money(page.left)} left, `;
      figure.replaceChildren(
        h('span.fig', money(page.free)),
        h(
          'p',
          coming > 0
            ? `${of}after ${money(coming)} still to come before ${before}`
            : `${of}nothing else is due before ${before}`,
        ),
      );
      const any = page.coming.length || page.later.length || page.stopped.length;
      body.replaceChildren(
        h('p.reg-note', 'Found by the same payment to the same place three times. Tap one that isn’t regular to leave it out.'),
        ...(any
          ? [
              group('Still to come this period', page.coming, page.comingSum),
              group('Later', page.later, page.laterSum),
              group('Not seen lately', page.stopped),
            ]
          : [h('.none', h('h3', 'No regular payments yet'), 'They show up once a payment has come three times.')]),
      );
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
      card: h('.deck-head', h('b', 'Free to spend'), figure),
      body,
    });
  });
}
