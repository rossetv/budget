// The alerts in Your profile: what this phone can be given, and which kinds are switched on.
export default async function alerts({
  withState, everyLook, check, open, finished, phone, computer, fits, expect, tap, snap, quoted, inProfile, ask, printsMissing, zeroMoney,
}) {
  const narrow = { width: 360, height: 640 };

  const press = (page, selector) => page.run(`top_().querySelector(${quoted(selector)}).click()`);

  const currency = async (page, code) => expect((await ask(page, 'PATCH', '/api/people/1', { currency: code }))[0] === 204, 'the currency was not chosen');

  // ---- alerts on this phone, in Your profile

  // A headless Chrome can neither be given a notification permission nor a subscription from a push service, so the
  // page is told it has them: what the page asks of the browser is answered here, and what it asks of the server is real.
  const SAMPLE_ENDPOINT = 'https://fcm.googleapis.com/fcm/send/dev-sample';
  const phoneWith = ({ permission = 'default', subscribed = false, push = true, standalone = false }) => `(() => {
    if (${standalone}) Object.defineProperty(navigator, 'standalone', { get: () => true, configurable: true });
    if (!${push}) { delete window.PushManager; return; }
    Object.defineProperty(Notification, 'permission', { get: () => ${quoted(permission)}, configurable: true });
    Notification.requestPermission = async () => ${quoted(permission === 'default' ? 'granted' : permission)};
    let held = null;
    const sample = {
      endpoint: ${quoted(SAMPLE_ENDPOINT)},
      options: {},
      toJSON: () => ({ endpoint: ${quoted(SAMPLE_ENDPOINT)}, keys: {
        p256dh: 'B'.repeat(87), auth: 'A'.repeat(22) } }),
      unsubscribe: async () => ((held = null), true),
    };
    if (${subscribed}) held = sample;
    PushManager.prototype.getSubscription = async () => held;
    PushManager.prototype.subscribe = async () => (held = sample);
  })()`;
  const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';
  // inAlerts opens Your profile on a page that has the phone given, and waits for the section to be settled.
  async function inAlerts(dev, size, dark, phoneLike, agent, script = '') {
    const page = await open(dev.address, size, dark, async (p) => {
      await p.send('Page.addScriptToEvaluateOnNewDocument', { source: phoneWith(phoneLike) + script });
      if (agent) await p.send('Emulation.setUserAgentOverride', { userAgent: agent });
    });
    await inProfile(page);
    await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.alerts') && top_().querySelector('.alerts').getAttribute('aria-busy') === 'false'`, 'the alerts section');
    await page.run(`top_().querySelector('.alerts').scrollIntoView()`);
    await page.settled();
    return page;
  }
  const sectionText = (page) => page.run(`top_().querySelector('.alerts').innerText`);
  const switches = (page) => page.run(`[...top_().querySelectorAll('.alerts .alerts-row input')].map((i) => i.checked)`);
  const kindsOnServer = (page) =>
    ask(page, 'POST', '/api/push/check', { endpoint: SAMPLE_ENDPOINT }).then(([, text]) => JSON.parse(text).kinds.join());
  const flip = (page, n) => page.run(`top_().querySelectorAll('.alerts .alerts-row input')[${n}].click()`);
  const idle = (page) => page.until(`top_().querySelector('.alerts').getAttribute('aria-busy') === 'false'`, 'the choice to be saved');
  async function sectionFits(page) {
    await fits(page);
    const tiny = await page.run(`[...top_().querySelector('.alerts').querySelectorAll('button, input')].filter((e) => e.offsetParent && (e.closest('label') || e).getBoundingClientRect().height < 44).map((e) => e.className || e.textContent)`);
    expect(!tiny.length, `targets under 44px in the alerts: ${tiny}`);
  }

  await withState('alerts', 'alex', async (dev) => {
    await check('limits alerts write their examples in a currency as soon as it is chosen', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      expect((await sectionText(page)).includes('€365'), `the examples are not in euros: ${await sectionText(page)}`);
      await press(page, 'input[name=currency][value=KZT]');
      await page.until(`/₸/.test(top_().querySelector('.alerts').innerText) && !top_().querySelector('.alerts').innerText.includes('€')`, 'the examples in tenge');
      await finished(page);
    });
  });

  await everyLook('limits alerts show the kinds, their previews, and a kind is switched on and off', 'alerts', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'granted', subscribed: true });
    const text = await sectionText(page);
    for (const word of ['Alerts on this', 'We’re on course to go over', 'The budget top-up is late', 'A regular payment changes', 'A category nears its limit', 'Each evening', 'Stop alerts on this', 'What they look like', 'On course to go over', 'The top-up is late', 'StreamBox went up', 'Eating out is at 80%', 'Apple’s, Google’s, Microsoft’s or Mozilla’s', 'The €365 usually arrives on Monday.', '€13.99 a month, was €11.99.']) {
      expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
    }
    expect(!printsMissing.test(text), 'the alerts print a missing value');
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)}`);
    expect(!/left this week/.test(text), 'the evening alert is previewed while it is off');
    expect((await page.run(`top_().querySelectorAll('.alerts-push').length`)) === 4, 'the previews are not one for each kind that is on');
    await sectionFits(page);
    await snap(page, 'alerts-on');
    // the evening summary on: the server keeps it and a preview appears
    await flip(page, 4);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 5 && /left this week/.test(top_().querySelector('.alerts').innerText)`, 'the evening preview');
    await idle(page);
    expect((await kindsOnServer(page)) === '1,2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await snap(page, 'alerts-evening');
    // a kind off goes from the previews too
    await flip(page, 0);
    await page.until(`top_().querySelectorAll('.alerts-push').length === 4 && !/On course to go over\\n/.test(top_().querySelector('.alerts-push').innerText)`, 'the first preview to go');
    await idle(page);
    expect((await kindsOnServer(page)) === '2,3,4,5', `the server holds ${await kindsOnServer(page)}`);
    await sectionFits(page);
    // stopping forgets the phone, and says so
    await tap(page, 'button', 'Stop alerts on this');
    await page.until(`!!byText_('button', 'Switch alerts on', top_())`, 'the section to offer switching on again');
    await page.until(`/^Alerts stopped on this/.test(document.getElementById('toast').textContent)`, 'the word that alerts stopped');
    expect((await kindsOnServer(page)) === '', 'the server still holds the phone');
    await finished(page);
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts, with their previews, fit a 360 wide phone in both colour schemes', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, narrow, dark, { permission: 'granted', subscribed: true });
        expect(await page.run(`top_().querySelectorAll('.alerts-push').length`) === 4, 'the previews are not shown');
        await sectionFits(page);
        await snap(page, 'alerts-on');
        await page.run(`top_().querySelector('.alerts-push').scrollIntoView({ block: 'start' })`);
        await snap(page, 'alerts-previews');
        await finished(page);
      }
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts show examples of a real size in the person’s currency', async () => {
      const setting = await open(dev.address, narrow);
      await currency(setting, 'KZT');
      await finished(setting);
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      const text = await sectionText(page);
      for (const [what, read] of [['the top-up', /The ₸([\d,]+) usually arrives/], ['the price', /₸([\d,]+) a month, was/]]) {
        const said = text.match(read)?.[1].replaceAll(',', '');
        // Tenge run to hundreds for each euro.
        expect(said && Number(said) > (what === 'the price' ? 1000 : 50000) && /^[1-9]\d?0*$/.test(said), `${what} reads ${said} in “${text.slice(0, 600)}”`);
      }
      const again = await open(dev.address, narrow);
      await currency(again, 'EUR');
      await finished(again);
      await finished(page);
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts that could not be checked draw no switches, and are checked again on asking', async () => {
      const lost = `;(() => {
        const real = window.fetch;
        window.fetch = (url, init) =>
          window.back_ || !String(url).endsWith('/api/push/check') ? real(url, init) : Promise.resolve(new Response('{}', { status: 500 }));
      })()`;
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true }, null, lost);
      expect((await sectionText(page)).includes('could not be checked'), `the alerts read “${await sectionText(page)}”`);
      const drawn = await page.run(`[...top_().querySelector('.alerts').querySelectorAll('input, button')].map((e) => e.textContent || e.type).join()`);
      expect(drawn === 'Try again', `the alerts offer ${drawn}`);
      await sectionFits(page);
      await snap(page, 'alerts-unchecked');
      await page.run(`window.back_ = true`);
      // focused first, as a press by the keyboard finds it
      await page.run(`(() => { const again = byText_('button', 'Try again', top_()); again.focus(); again.click(); })()`);
      await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'the switches back');
      expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)}`);
      expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
      expect(await page.run(`document.activeElement === top_().querySelector('.alerts .alerts-row input')`), 'the focus was lost with the button');
      await finished(page);
    });
  });

  await withState('alerts', '', async (dev) => {
    await check('limits alerts stopped at the foot of the page move nothing over what comes into view', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'granted', subscribed: true });
      const screen = `top_().querySelector('.alerts').closest('.screen')`;
      await page.run(`(() => {
        window.glides_ = 0;
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (frames, options) {
          if (this.closest('.alerts') && JSON.stringify(frames).includes('translateY(')) window.glides_++;
          return animate.call(this, frames, options);
        };
        ${screen}.scrollTop = 1e6;
      })()`);
      const was = await page.run(`${screen}.scrollTop`);
      await tap(page, 'button', 'Stop alerts on this');
      await page.until(`!!byText_('button', 'Switch alerts on', top_())`, 'alerts to be off');
      expect((await page.run(`${screen}.scrollTop`)) < was, 'the page did not get shorter than where it stood');
      expect((await page.run('window.glides_')) === 0, 'parts glide over what has just come into view');
      await idle(page);
      await finished(page);
    });
  });

  await everyLook('limits alerts are switched on from the browser with the evening summary off', 'usual', '', async (dev, size, dark) => {
    const page = await inAlerts(dev, size, dark, { permission: 'default' });
    expect(!(await page.run(`!!top_().querySelector('.alerts .alerts-guide')`)), 'a guide shows where alerts can be switched on');
    expect((await switches(page)).join() === 'false,false,false,false,false,false', `the switches read ${await switches(page)} before alerts are on`);
    await sectionFits(page);
    await snap(page, 'alerts-off');
    await tap(page, 'button', 'Switch alerts on');
    await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'alerts to be on');
    await idle(page);
    expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
    expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
    expect(!/left this week/.test(await sectionText(page)), 'the evening alert is previewed while it is off');
    await finished(page);
  });

  await withState('usual', '', async (dev) => {
    await check('limits alerts are switched on by one switch for that kind alone, and the last switch off says they stopped', async () => {
      const page = await inAlerts(dev, narrow, false, { permission: 'default' });
      await flip(page, 4);
      await page.until(`!!byText_('button', 'Stop alerts on this', top_())`, 'alerts to be on');
      await idle(page);
      expect((await kindsOnServer(page)) === '5', `the server holds ${await kindsOnServer(page)}`);
      await flip(page, 4);
      await page.until(`/^Alerts stopped on this/.test(document.getElementById('toast').textContent)`, 'the word that alerts stopped');
      expect((await kindsOnServer(page)) === '', 'the server still holds the phone');
      await finished(page);
    });
  });

  // The states with no switches: an iPhone not yet on the Home Screen, a browser with no push, and a refusal.
  const noSwitches = [
    ['iphone', 'limits alerts on an iPhone not on the Home Screen show the way to add it', {}, IPHONE, ['Add budget to your Home Screen first', 'Tap Share', 'Tap Add to Home Screen', 'Open budget from its icon and come back here']],
    ['nopush', 'limits alerts in a browser that cannot show them say so', { push: false }, null, ['This browser can’t show alerts']],
    ['denied', 'limits alerts the person refused say how to allow them', { permission: 'denied' }, null, ['Alerts are blocked', 'Allow notifications']],
  ];
  for (const [shot, what, phoneLike, agent, words] of noSwitches) {
    for (const size of [phone, narrow, computer]) {
      for (const dark of [false, true]) {
        const name = `${what} at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
        if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
        await withState('usual', '', (dev) => check(name, async () => {
          const page = await inAlerts(dev, size, dark, phoneLike, agent);
          const text = await sectionText(page);
          for (const word of words) expect(text.includes(word), `the alerts lack “${word}”: ${text.slice(0, 300)}`);
          expect(!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'a button to switch alerts on shows');
          expect(await page.run(`!top_().querySelector('.alerts .alerts-row')`), 'switches that do nothing are drawn');
          await sectionFits(page);
          await snap(page, `alerts-${shot}`);
          await finished(page);
        }));
      }
    }
  }

  // An iPhone with the page on its Home Screen can take alerts: no guide, and the switches work.
  for (const size of [phone, narrow]) {
    for (const dark of [false, true]) {
      const name = `limits alerts on an iPhone opened from its Home Screen are switched on from the page at ${size.width}x${size.height}, ${dark ? 'dark' : 'light'}`;
      if (process.env.ONLY && !new RegExp(process.env.ONLY).test(name)) continue;
      await withState('usual', '', (dev) => check(name, async () => {
        const page = await inAlerts(dev, size, dark, { permission: 'default', standalone: true }, IPHONE);
        const text = await sectionText(page);
        expect(!/Add to Home Screen|Add budget to your Home Screen/.test(text), `an iPhone on its Home Screen is told to add the page: ${text.slice(0, 200)}`);
        expect(text.includes('Alerts on this phone'), `an iPhone is not called a phone: ${text.slice(0, 200)}`);
        expect(await page.run(`!top_().querySelector('.alerts .alerts-rows').inert && !!byText_('button', 'Switch alerts on', top_())`), 'the way to switch alerts on is not offered');
        await sectionFits(page);
        await snap(page, 'alerts-iphone-home-screen');
        await tap(page, 'button', 'Switch alerts on');
        await page.until(`!!byText_('button', 'Stop alerts on this phone', top_())`, 'alerts to be on');
        await idle(page);
        expect((await switches(page)).join() === 'true,true,true,true,false,false', `the switches read ${await switches(page)} once on`);
        expect((await kindsOnServer(page)) === '1,2,3,4', `the server holds ${await kindsOnServer(page)}`);
        await sectionFits(page);
        await finished(page);
      }));
    }
  }

  await withState('alerts', 'sam', async (dev) => {
    await check('limits alerts a person switched on for their phone are not a member’s, and show no amount of 0.00, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await inAlerts(dev, narrow, dark, { permission: 'granted', subscribed: true });
        expect(!!(await page.run(`!!byText_('button', 'Switch alerts on', top_())`)), 'the member is shown Alex’s switches');
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a figure shows as 0.00');
        await sectionFits(page);
        await snap(page, 'alerts-member');
        await finished(page);
      }
    });
  });
}
