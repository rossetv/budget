'use strict';
// Alerts on this phone: signing the device up for Web Push and choosing which kinds it gets. The section
// sits in Your profile (budget.alerts); the service worker in sw.js shows what arrives.
{
  const { h, api, words, toast, Failure } = kit;

  const KINDS = [
    {
      id: 1,
      label: 'We’re on course to go over',
      detail: 'After each bank read, at most once a day',
      when: 'now',
      title: 'On course to go over',
      body: (c) => `About ${c(4000)} over by Sunday. ${c(2800)} a day keeps you on budget.`,
    },
    {
      id: 2,
      label: 'The budget top-up is late',
      detail: 'The morning after its usual day',
      when: 'Mon 09:10',
      title: 'The top-up is late',
      body: (c) => `The ${c(36500)} usually arrives on Monday.`,
    },
    {
      id: 3,
      label: 'A regular payment changes',
      detail: 'A new price, or one that stopped',
      when: 'Thu 18:02',
      title: 'StreamBox went up',
      body: (c, x) => `${x(1399)} a month, was ${x(1199)}.`,
    },
    {
      id: 4,
      label: 'A category nears its limit',
      detail: 'At 80%, and when it goes over',
      when: 'Fri 20:41',
      title: 'Eating out is at 80%',
      body: (c) => `${c(2400)} left of ${c(12000)} this month.`,
    },
    {
      id: 5,
      label: 'Each evening',
      detail: 'What is left, at 21:00',
      when: '21:00',
      title: (c) => `${c(14260)} left this week`,
      body: (c) => `${c(2800)} a day until Sunday.`,
    },
    {
      id: 6,
      label: 'Something in your plan is late',
      detail: 'Three working days after it was due',
      when: 'Thu 09:12',
      title: 'Something in your plan is late',
      body: () => 'Rent was due on Monday 1 February.',
    },
  ];
  const DEFAULT = [1, 2, 3, 4];

  // An iPhone only takes alerts for a page opened from its Home Screen icon.
  const apple =
    /iPhone|iPad|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const installed = () =>
    navigator.standalone === true || matchMedia('(display-mode: standalone)').matches;
  const capable = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

  // Registered at once, so that a push can be shown whether or not the page is open.
  const worker = capable
    ? navigator.serviceWorker
        .register('/sw.js')
        .then(() => navigator.serviceWorker.ready)
        .catch(() => null)
    : Promise.resolve(null);

  // What this person last chose here, to put the choice back if the server loses the device.
  const KEPT = 'alert-kinds';
  const person = () => budget.view.page?.me;
  function remembered() {
    try {
      const kept = JSON.parse(localStorage.getItem(KEPT));
      return kept && kept.person === person() && Array.isArray(kept.kinds) ? kept.kinds : [];
    } catch {
      return [];
    }
  }
  function remember(kinds) {
    try {
      if (kinds.length) localStorage.setItem(KEPT, JSON.stringify({ person: person(), kinds }));
      else localStorage.removeItem(KEPT);
    } catch {}
  }

  function keyBytes(text) {
    const raw = atob(text.replace(/-/g, '+').replace(/_/g, '/'));
    return Uint8Array.from(raw, (c) => c.charCodeAt(0));
  }

  async function send(sub, kinds) {
    const { endpoint, keys } = sub.toJSON();
    await api('PUT', '/api/push', { endpoint, keys, kinds });
    remember(kinds);
  }

  async function subscribe(reg, kinds, old) {
    const { pushKey } = await api('GET', '/api/profile');
    if (!pushKey) throw new Error('no key');
    if (old) await old.unsubscribe();
    const sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: keyBytes(pushKey),
    });
    try {
      await send(sub, kinds);
    } catch (failure) {
      await sub.unsubscribe().catch(() => {});
      throw failure;
    }
    return sub;
  }

  // The device's subscription and the kinds the server holds for it, made right when the server has lost it
  // or holds an old key.
  async function current() {
    const reg = await worker;
    if (!reg) throw new Error('no worker');
    const sub = await reg.pushManager.getSubscription();
    if (!sub) return { reg, sub: null, kinds: [] };
    const known = await api('POST', '/api/push/check', { endpoint: sub.endpoint });
    if (known.mine && known.keyMatches) return { reg, sub, kinds: known.kinds };
    const kinds = known.mine ? known.kinds : remembered();
    if (!kinds.length) {
      await sub.unsubscribe();
      return { reg, sub: null, kinds: [] };
    }
    return { reg, sub: await subscribe(reg, kinds, sub), kinds };
  }

  // The section is made once and moved into each new drawing of the profile, which this tells it of.
  customElements.define(
    'alerts-section',
    class extends HTMLElement {
      connectedCallback() {
        this.moved?.();
      }
    },
  );

  budget.alerts = () => {
    const phone = apple || matchMedia('(pointer: coarse)').matches ? 'phone' : 'computer';
    const holder = h('alerts-section.alerts');
    holder.style.display = 'block';
    let priced; // the rate the examples were last written at
    let now = { reg: null, sub: null, kinds: [] }; // as the server has it
    let want = []; // as the switches stand
    let busy = false;
    let checking = false;
    let broken = '';
    let unchecked = false; // nothing is known of what the server holds, so nothing may be changed

    // The examples are written as euro amounts: each is made the same size in the person's currency, to two
    // leading digits.
    const sized = (amount) => {
      const line = budget.view.page?.rate;
      if (!line?.rate) return amount;
      const there = amount * line.rate * 10 ** (line.to.decimals - line.from.decimals);
      const grain = 10 ** (Math.floor(Math.log10(there)) - 1);
      return Math.round(there / grain) * grain;
    };
    const money = (amount) => budget.cash(sized(amount), true);
    // A payment's price keeps its cents, as the alert itself does.
    const exact = (amount) => budget.cash(sized(amount), sized(amount) % 100 === 0);

    const notice = (title, ...text) => h('.alerts-guide', h('b', title), text);
    const blocks = {
      apple: () =>
        notice(
          'Add budget to your Home Screen first',
          h(
            'ol',
            h('li', 'Tap Share in Safari’s toolbar.'),
            h('li', 'Tap Add to Home Screen.'),
            h('li', 'Open budget from its icon and come back here.'),
          ),
        ),
      unsupported: () =>
        notice('This browser can’t show alerts', h('p', 'Safari and Chrome can on a phone; Chrome, Edge and Firefox on a computer.')),
      denied: () =>
        notice('Alerts are blocked', h('p', `Allow notifications for budget in this ${phone}’s settings, then come back here.`)),
    };
    const blocked = () => {
      if (apple && !installed()) return 'apple';
      if (!capable) return 'unsupported';
      return Notification.permission === 'denied' ? 'denied' : '';
    };

    function preview(kind) {
      const title = typeof kind.title === 'function' ? kind.title(money) : kind.title;
      return h(
        '.alerts-push',
        { 'data-key': `push-${kind.id}` },
        h('img.alerts-icon', { src: '/static/icon-192.png', alt: '' }),
        h(
          '.alerts-note',
          h('.alerts-from', h('span', 'budget'), h('span', kind.when)),
          h('b', title),
          h('span', kind.body(money, exact)),
        ),
      );
    }

    // The switches are made once, so that each slides from where it stood.
    const boxes = new Map(
      KINDS.map((kind) => [
        kind.id,
        h('input.switch', {
          type: 'checkbox',
          role: 'switch',
          onchange: (e) => choose(KINDS.map((k) => k.id).filter((id) => (id === kind.id ? e.target.checked : want.includes(id)))),
        }),
      ]),
    );
    const rows = h(
      '.alerts-rows',
      { 'data-key': 'rows' },
      KINDS.map((kind) => h('label.alerts-row', h('span.alerts-text', h('span', kind.label), h('small', kind.detail)), boxes.get(kind.id))),
    );
    const all = h('button.btn.main.alerts-on', { type: 'button', 'data-key': 'on', onclick: () => choose(DEFAULT) }, h('span', 'Switch alerts on'));
    const stop = h('button.quiet.alerts-stop', { type: 'button', 'data-key': 'stop', onclick: () => choose([]) }, `Stop alerts on this ${phone}`);
    const again = h('button.btn.alerts-again', { type: 'button', 'data-key': 'again', onclick: () => check(true) }, h('span', 'Try again'));
    const heading = h('h2.sec', `Alerts on this ${phone}`);
    const how = h('h2.sec', { 'data-key': 'how' }, 'What they look like');
    const privately = h('p.hint.alerts-private', { 'data-key': 'private' }, 'Sent through Apple’s, Google’s, Microsoft’s or Mozilla’s notification service, encrypted so they cannot read it.');

    const rate = () => JSON.stringify(budget.view.page?.rate);
    holder.moved = () => rate() !== priced && draw();

    function draw() {
      priced = rate();
      const block = blocked();
      holder.setAttribute('aria-busy', String(checking || busy));
      for (const [id, box] of boxes) box.checked = want.includes(id);
      rows.classList.toggle('paused', checking);
      rows.inert = checking;
      const on = want.length > 0;
      const parts = block
        ? [heading, blocks[block]()]
        : unchecked
          ? [heading, h('p.wrong.alerts-wrong', { role: 'alert' }, 'Alerts could not be checked just now.'), again]
          : [
              heading,
              broken && h('p.wrong.alerts-wrong', { role: 'alert' }, broken),
              !on && !checking && all,
              rows,
              on && stop,
              on && how,
              on && KINDS.filter((kind) => want.includes(kind.id)).map(preview),
              privately,
            ];
      const change = () => holder.replaceChildren(...parts.flat().filter(Boolean));
      const same = holder.contains(rows) && holder.contains(document.activeElement) && document.activeElement;
      if (holder.isConnected && holder.children.length) kit.swap(() => [...holder.children], change, null, holder);
      else change();
      // Drawing the rows again takes the focus from the switch just used.
      if (same) (same.isConnected ? same : boxes.get(KINDS[0].id)).focus({ preventScroll: true });
    }

    // Makes the server's side what the switches say, one change at a time. A switch pressed meanwhile is taken
    // after it; a failure puts the switches back as the server has them.
    async function choose(kinds) {
      want = kinds;
      if (busy) return draw();
      busy = true;
      broken = '';
      draw();
      let failed = '';
      try {
        while (want.join() !== now.kinds.join()) {
          const next = want;
          if (!next.length) {
            failed = 'Alerts could not be stopped.';
            const { endpoint } = now.sub;
            await now.sub.unsubscribe();
            now = { ...now, sub: null, kinds: [] };
            remember([]);
            await api('DELETE', '/api/push', { endpoint }).catch(() => {});
            if (!want.length) toast(`Alerts stopped on this ${phone}`, true);
          } else if (!now.sub) {
            failed = 'Alerts could not be switched on.';
            const reg = await worker;
            if (!reg) throw new Error('no worker');
            // Asked here, from the tap, as iOS and Chrome only allow.
            if ((await Notification.requestPermission()) !== 'granted') {
              want = now.kinds;
              break;
            }
            now = { reg, sub: await subscribe(reg, next), kinds: next };
          } else {
            failed = 'That was not saved.';
            await send(now.sub, next);
            now = { ...now, kinds: next };
          }
        }
      } catch (e) {
        broken = e instanceof Failure ? `${failed} ${words(e)}` : failed;
        want = now.kinds;
      } finally {
        busy = false;
        draw();
      }
    }

    // asked says the person pressed Try again: the focus stays with what takes that button's place.
    function check(asked) {
      checking = true;
      unchecked = false;
      draw();
      current()
        .then((answer) => {
          now = answer;
          want = now.kinds;
        })
        .catch(() => (unchecked = true))
        .then(() => {
          checking = false;
          draw();
          if (asked && document.activeElement === document.body) (unchecked ? again : boxes.get(KINDS[0].id)).focus({ preventScroll: true });
        });
    }
    if (blocked()) draw();
    else check();
    return holder;
  };

  // A changed key or a device the server lost is put right as the app opens, not only on this page.
  if (capable && Notification.permission === 'granted') {
    let tries = 0;
    const settle = () => {
      if (budget.view.page) current().catch(() => {});
      else if (++tries < 20) setTimeout(settle, 1000);
    };
    settle();
  }
}
