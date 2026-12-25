'use strict';
// Alerts on this phone: signing the device up for Web Push and choosing which kinds it gets. The section
// sits in Your profile (budget.alerts); the service worker in sw.js shows what arrives.
{
  const { h, api, words, Failure } = kit;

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

  budget.alerts = () => {
    const holder = h('section.alerts');
    let now = { reg: null, sub: null, kinds: [] };
    let busy = false;
    let broken = '';

    const money = (amount) => budget.cash(amount, true);
    // A payment's price keeps its cents, as the alert itself does.
    const exact = (amount) => budget.cash(amount, amount % 100 === 0);

    function guide() {
      return h(
        '.alerts-guide',
        h('b', 'To get alerts on an iPhone, add budget to your Home Screen'),
        h(
          'ol',
          h('li', 'Tap Share in Safari’s toolbar.'),
          h('li', 'Tap Add to Home Screen.'),
          h('li', 'Open budget from its icon and sign in once.'),
        ),
        h('p', 'Then come back here to switch alerts on.'),
      );
    }

    function notice(title, text) {
      return h('.alerts-guide', h('b', title), h('p', text));
    }

    function row(kind, live) {
      const box = h('input.switch', {
        type: 'checkbox',
        role: 'switch',
        checked: now.kinds.includes(kind.id),
        disabled: !live || busy,
      });
      box.addEventListener('change', () => choose(kind.id, box));
      return h(
        'label.alerts-row',
        h('span.alerts-text', h('span', kind.label), h('small', kind.detail)),
        box,
      );
    }

    function preview(kind) {
      const title = typeof kind.title === 'function' ? kind.title(money) : kind.title;
      return h(
        '.alerts-push',
        h('img.alerts-icon', { src: '/static/icon-192.png', alt: '' }),
        h(
          '.alerts-note',
          h('.alerts-from', h('span', 'budget'), h('span', kind.when)),
          h('b', title),
          h('span', kind.body(money, exact)),
        ),
      );
    }

    function draw(mode) {
      const live = mode === 'on' || mode === 'off';
      const switchedOn = mode === 'on';
      holder.setAttribute('aria-busy', String(mode === 'checking'));
      const lead = {
        apple: guide(),
        unsupported: notice('This browser can’t show alerts', 'Try budget in Safari or Chrome on a phone, or in a recent Chrome, Edge or Firefox on a computer.'),
        denied: notice(
          'Alerts are blocked on this phone',
          'You said no when it asked, so it won’t ask again. To switch alerts on, allow notifications for budget in your phone’s or browser’s settings for this site, then come back here.',
        ),
      }[mode];
      const shown = KINDS.filter((kind) => now.kinds.includes(kind.id));
      const rows = h(
        'div',
        { class: switchedOn && !busy ? 'alerts-rows' : 'alerts-rows paused' },
        KINDS.map((kind) => row(kind, switchedOn)),
      );
      rows.inert = !live;
      // what is not there is left out, as h() leaves it out
      const parts = [
        h('h2.sec', 'Alerts on this phone'),
        lead,
        broken && h('p.wrong.alerts-wrong', { role: 'alert' }, broken),
        mode === 'off' &&
          h(
            'button.btn.main.alerts-on',
            { type: 'button', disabled: busy, onclick: enable },
            h('span', 'Switch alerts on'),
          ),
        rows,
        switchedOn &&
          h('button.quiet.alerts-stop', { type: 'button', disabled: busy, onclick: stop }, 'Stop alerts on this phone'),
        switchedOn && [
          h('h2.sec', 'What they look like'),
          shown.length ? shown.map(preview) : h('p.hint', 'Every alert is off.'),
        ],
        h('p.hint.alerts-private', 'Sent through Apple’s, Google’s, Microsoft’s or Mozilla’s notification service, encrypted so they cannot read it.'),
      ];
      holder.replaceChildren(...parts.flat(Infinity).filter(Boolean));
    }

    const mode = () => {
      if (apple && !installed()) return 'apple';
      if (!capable) return 'unsupported';
      if (Notification.permission === 'denied') return 'denied';
      return now.sub ? 'on' : 'off';
    };

    // One change at a time; a failure leaves the switches as the server has them.
    async function work(task, failure) {
      if (busy) return;
      busy = true;
      broken = '';
      draw(mode());
      try {
        await task();
      } catch (e) {
        broken = e instanceof Failure ? `${failure} ${words(e)}` : failure;
      } finally {
        busy = false;
        draw(mode());
      }
    }

    const enable = () =>
      work(async () => {
        const reg = await worker;
        if (!reg) throw new Error('no worker');
        // Asked here, from the tap, as iOS and Chrome only allow.
        if ((await Notification.requestPermission()) !== 'granted') return;
        now = { reg, sub: await subscribe(reg, DEFAULT), kinds: DEFAULT };
      }, 'Alerts could not be switched on.');

    const stop = () =>
      work(async () => {
        const { endpoint } = now.sub;
        await now.sub.unsubscribe();
        now = { ...now, sub: null, kinds: [] };
        remember([]);
        await api('DELETE', '/api/push', { endpoint }).catch(() => {});
      }, 'Alerts could not be stopped.');

    function choose(id, box) {
      const kinds = KINDS.map((k) => k.id).filter((k) => (k === id ? box.checked : now.kinds.includes(k)));
      if (!kinds.length) return stop();
      return work(async () => {
        await send(now.sub, kinds);
        now = { ...now, kinds };
      }, 'That was not saved.');
    }

    draw(capable && !(apple && !installed()) ? 'checking' : mode());
    if (capable && !(apple && !installed())) {
      current().then(
        (answer) => {
          now = answer;
          draw(mode());
        },
        () => {
          broken = 'Alerts could not be checked just now.';
          draw(mode());
        },
      );
    }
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
