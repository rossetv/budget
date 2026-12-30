// Turning the weather on, and where it is from. The device and what it says it may do are stood in for, and every
// place is made up, in open sea.

// The device: localStorage.at_ is where it says it is ("lost" for nowhere, "waits" until answer_ is called),
// localStorage.said_ what it says about the permission ("none" where it cannot say at all, "refuses" where it is
// still to ask and the person will say no). Kept there so that they hold over a reload.
const DEVICE = `{
  window.asked_ = 0;
  window.sent_ = [];
  const said = () => localStorage.said_ || 'prompt';
  Object.defineProperty(navigator, 'permissions', {
    configurable: true,
    get: () => (said() === 'none' ? undefined : { query: async () => ({ state: said() === 'refuses' ? 'prompt' : said() }) }),
  });
  Object.defineProperty(navigator, 'geolocation', {
    configurable: true,
    value: {
      getCurrentPosition(yes, no) {
        window.asked_++;
        const at = JSON.parse(localStorage.at_ || '[50.04321,-34.98765]');
        if (at === 'waits') return void (window.answer_ = () => yes({ coords: { latitude: 50.04321, longitude: -34.98765 } }));
        setTimeout(() => {
          if (said() === 'denied' || said() === 'refuses') no({ code: 1 });
          else if (at === 'lost') no({ code: 3 });
          else yes({ coords: { latitude: at[0], longitude: at[1] } });
        }, 20);
      },
    },
  });
  const ask = window.fetch;
  window.fetch = (url, options) => {
    if (String(url) !== '/api/weather') return ask(url, options);
    window.sent_.push(options.body);
    if (window.answers_ === 'never') return new Promise(() => {});
    if (window.answers_) return Promise.resolve(new Response('{"code":"' + window.answers_[1] + '","message":""}', { status: window.answers_[0] }));
    return ask(url, options);
  };
}`;

// Weather switched off before the first opening, and only then.
const OFF = `if (!sessionStorage.seen_) { sessionStorage.seen_ = 1; localStorage.weather = 'off'; }`;

// The pretend service has sun at 50.0, -35.0, which the device's place rounds to.
const EXACT = [50.04321, -34.98765];
const ROUNDED = '{"latitude":50,"longitude":-35}';

// From an answer to a scene: what is said, and what is seen. A sky is given by what differs from a mild, still,
// dry day in May.
const SCENE = `(() => {
  const of = ({ code = 3, month = 4, day = 1, temp = 9, wind = 8, gusts = 12, lat = 50, hours = {} } = {}) => {
    const all = (v) => Array(24).fill(v);
    const hourly = { weather_code: all(3), rain: all(0), showers: all(0), snowfall: all(0), snow_depth: all(0), wind_speed_10m: all(8) };
    for (const [name, [n, v]] of Object.entries(hours)) hourly[name].fill(v, 24 - n);
    const time = Date.UTC(2027, month, 15, 12) / 1000;
    return budget.sceneOf({ current: { time, weather_code: code, is_day: day, temperature_2m: temp, wind_speed_10m: wind, wind_gusts_10m: gusts }, hourly }, lat);
  };
  const near = (a, b) => Math.abs(a - b) < 1e-9;
  const wrong = [];
  const is = (name, got, want) => {
    for (const [key, v] of Object.entries(want)) {
      const at = key.split('.').reduce((o, k) => o?.[k], got);
      if (typeof v === 'number' ? !near(at, v) : at !== v) wrong.push(name + ': ' + key + ' is ' + at + ', not ' + v);
    }
  };
  for (const code of [95, 96, 97, 99]) is('thunder ' + code, of({ code, hours: { rain: [12, 0.5] } }), { weather: 'thunder', level: 0.5 });
  for (const code of [71, 73, 75, 77, 85, 86]) is('snow ' + code, of({ code, hours: { snowfall: [5, 1] } }), { weather: 'snow', level: 0.5 });
  is('snow lying counts too', of({ code: 71, hours: { snowfall: [1, 1], snow_depth: [1, 0.15] } }), { level: 0.75 });
  is('snow just started', of({ code: 71 }), { level: 0.04 });
  is('snow all day', of({ code: 75, hours: { snowfall: [24, 2] } }), { level: 0.95 });
  for (const code of [51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 80, 81, 82]) is('rain ' + code, of({ code, hours: { rain: [12, 0.25], showers: [12, 0.25] } }), { weather: 'rain', level: 0.5 });
  is('rain counts twelve hours', of({ code: 61, hours: { rain: [24, 0.5] } }), { level: 0.5 });
  for (const code of [45, 48]) is('fog ' + code, of({ code, hours: { weather_code: [2, code] } }), { weather: 'fog', level: 0.25 });
  is('wind in autumn', of({ month: 9, wind: 20, hours: { wind_speed_10m: [6, 25] } }), { weather: 'leaves', level: 0.5 });
  is('gusts in autumn', of({ month: 9, gusts: 40 }), { weather: 'leaves' });
  is('autumn south of the equator', of({ month: 3, lat: -50, wind: 28 }), { weather: 'leaves' });
  is('autumn begins at 0 degrees as in the north', of({ month: 8, lat: 0, wind: 28 }), { weather: 'leaves' });
  is('May at 0 degrees', of({ month: 4, lat: 0, wind: 28 }), { weather: 'cloud', windy: true });
  is('April in the north', of({ month: 3, wind: 28 }), { weather: 'cloud', windy: true });
  is('wind in May', of({ code: 1, wind: 28 }), { weather: 'sun', windy: true });
  is('gusts in May', of({ gusts: 40 }), { windy: true });
  is('still in May', of({ wind: 19, gusts: 39 }), { weather: 'cloud', windy: false });
  is('sun', of({ code: 0 }), { weather: 'sun', night: '', wet: null, thaw: 0.15 });
  is('night', of({ code: 0, day: 0 }), { weather: 'sun', night: '1' });
  is('snow left by the sun', of({ code: 0, temp: 3, hours: { snow_depth: [24, 0.1] } }), { 'wet.kind': 'snow', 'wet.level': 0.5, thaw: 0.15 });
  is('frost keeps it', of({ code: 2, temp: 0, hours: { snowfall: [24, 0.25] } }), { weather: 'cloud', 'wet.level': 0.6, thaw: 1 });
  is('puddle left', of({ hours: { rain: [6, 1] } }), { 'wet.kind': 'rain', 'wet.level': 0.5 });
  is('a trace is nothing', of({ hours: { rain: [1, 0.4] } }), { wet: null });
  return wrong;
})()`;

// The step of the longitude by latitude, in tenths of a degree.
const STEPS = [[0, 1], [25, 1], [26, 2], [53, 2], [60, 2], [63, 2], [64, 3], [80, 6], [90, 3600]];

// For the day's first show: a kept place, and what is called for, by the seconds it is asked to play or by name.
// sessionStorage.due_ has it still to play today at the next load, and holds_ keeps the weather back until letIn_.
const SHOWS = `{
  if (!sessionStorage.seen_) { sessionStorage.seen_ = 1; localStorage.weather = '{"latitude":50,"longitude":-35}'; }
  if (sessionStorage.due_) {
    localStorage.setItem('piggy-visit', JSON.stringify({ ...JSON.parse(localStorage.getItem('piggy-visit')), weather: '' }));
    delete sessionStorage.due_;
  }
  if (sessionStorage.holds_) {
    const ask = window.fetch;
    window.fetch = (url, options) =>
      String(url) === '/api/weather' ? new Promise((done) => (window.letIn_ = () => done(ask(url, options)))) : ask(url, options);
  }
  window.shows_ = [];
  addEventListener('DOMContentLoaded', () => {
    if (!window.budget?.air) return;
    const { air, sky } = budget;
    const { start } = air;
    air.start = (seconds) => (shows_.push(seconds), start(seconds));
    const { plays, show } = sky;
    sky.plays = (...args) => (shows_.push('plays'), plays(...args));
    sky.show = () => (shows_.push('show'), show?.());
  });
}`;

export default async function weatherPlace(helpers) {
  const { withState, check, open, reload, finished, expect, quoted, inProfile, pause } = helpers;
  const narrow = { width: 390, height: 844 };

  const device = async (dev, setup = OFF) => {
    const page = await open(dev.address, narrow, false, (p) => p.send('Page.addScriptToEvaluateOnNewDocument', { source: setup + DEVICE }));
    await page.until(`!!document.querySelector('.week:not(.blank)')`, 'the figures');
    return page;
  };
  const again = async (page) => {
    await reload(page);
    await page.until(`!!document.querySelector('.week:not(.blank)')`, 'the figures');
  };
  const profile = async (page) => {
    await inProfile(page);
    await page.until(`!!top_()?.querySelector('.weather input')`, 'the switch');
  };
  const flip = (page) => page.run(`top_().querySelector('.weather input').click()`);
  const section = (page) => page.run(`top_().querySelector('.weather').innerText`);
  const on = (page) => page.run(`top_().querySelector('.weather input')?.checked`);
  const state = (page) => page.run(`[localStorage.getItem('weather'), window.sent_, window.asked_, budget.sky.kind]`);
  const shows = (page) => page.until(`budget.sky.kind === 'sun'`, 'the sun on the home screen');

  await withState('usual', '', async (dev) => {
    await check('weather answers make the scenes of the table, by the season and the wind', async () => {
      const page = await device(dev);
      const wrong = await page.run(SCENE);
      expect(!wrong.length, wrong.join('\n'));
      await finished(page);
    });

    await check('weather places are rounded on the device by latitude, to the ends of the longitude', async () => {
      const page = await device(dev);
      const wrong = [];
      for (const [degrees, step] of STEPS) {
        for (const latitude of [degrees, -degrees]) {
          for (const longitude of [0, -0.04, 12.3456, -31.4321, 179.99, -180]) {
            const near = latitude ? latitude - Math.sign(latitude) * 0.04 : latitude;
            await page.run(`localStorage.at_ = ${quoted(JSON.stringify([near, longitude]))}`);
            const got = await page.run(`budget.whereabouts.find()`);
            const [lat, lon] = [got.latitude * 10, got.longitude * 10].map(Math.round);
            const exact = longitude * 10;
            const ok =
              Math.abs(lat - latitude * 10) < 1e-9 && got.latitude === lat / 10 && got.longitude === lon / 10 &&
              lon % step === 0 && Math.abs(lon) <= 1800 &&
              (Math.abs(lon - exact) <= step / 2 || Math.abs(exact) > Math.floor(1800 / step) * step);
            if (!ok) wrong.push(`${near}, ${longitude} gave ${got.latitude}, ${got.longitude}`);
          }
        }
      }
      expect(!wrong.length, wrong.join('\n'));
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather switched off asks nothing until tapped, then only the rounded place is kept and sent, and home shows it', async () => {
      const page = await device(dev);
      expect(quoted(await state(page)) === quoted(['off', [], 0, '']), `before the tap: ${quoted(await state(page))}`);
      await profile(page);
      expect((await on(page)) === false, 'the switch is on');
      expect((await section(page)).includes('Asks for this phone’s location'), await section(page));
      expect((await state(page))[2] === 0, 'opening the profile asked the device');
      await flip(page);
      await shows(page);
      const [kept, sent, asked] = await state(page);
      expect(kept === ROUNDED, `kept ${kept}`);
      expect(quoted(sent) === quoted([ROUNDED]), `sent ${quoted(sent)}`);
      expect(asked === 1, `the device was asked ${asked} times`);
      expect((await on(page)) && (await section(page)).includes('For about where this phone is'), await section(page));
      await finished(page);
    });

    await check('weather is on from the first opening, with only the rounded place kept and sent', async () => {
      const page = await device(dev, `if (!sessionStorage.seen_) { sessionStorage.seen_ = 1; localStorage.removeItem('weather'); localStorage.at_ = '"waits"'; }`);
      await page.until('!!window.answer_', 'the device to be asked');
      await profile(page);
      expect((await section(page)).includes('Asking for this phone’s location'), await section(page));
      await page.run('answer_()');
      await shows(page);
      expect(quoted(await state(page)) === quoted([ROUNDED, [ROUNDED], 1, 'sun']), quoted(await state(page)));
      expect((await on(page)) && (await section(page)).includes('For about where this phone is'), await section(page));
      await finished(page);
    });

    await check('weather at an opening uses the kept place and asks the device only where that raises no question', async () => {
      const page = await device(dev, `localStorage.weather = ${quoted(ROUNDED)};`);
      for (const said of ['prompt', 'none', 'granted']) {
        await page.run(`localStorage.said_ = ${quoted(said)}; localStorage.at_ = '[50.04321,-33.01]'; localStorage.weather = ${quoted(ROUNDED)}`);
        await again(page);
        await page.until(`window.sent_.length === 1`, `the ask with ${said}`);
        const [, sent, asked] = await state(page);
        const want = said === 'granted' ? '{"latitude":50,"longitude":-33}' : ROUNDED;
        expect(asked === (said === 'granted' ? 1 : 0), `with ${said} the device was asked ${asked} times`);
        expect(sent[0] === want, `with ${said} sent ${sent[0]}`);
      }
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    const first = (said, at) => `if (!sessionStorage.seen_) { sessionStorage.seen_ = 1; localStorage.removeItem('weather'); localStorage.said_ = '${said}'; localStorage.at_ = '${at}'; }`;
    const HERE = '[50.04321,-34.98765]';

    await check('weather refused at the first opening is off and not asked for again', async () => {
      const page = await device(dev, first('refuses', HERE));
      await page.until(`localStorage.weather === 'off'`, 'the no to be kept');
      expect(quoted(await state(page)) === quoted(['off', [], 1, '']), quoted(await state(page)));
      await again(page);
      await page.settled();
      expect(quoted(await state(page)) === quoted(['off', [], 0, '']), `after a reload: ${quoted(await state(page))}`);
      await finished(page);
    });

    await check('weather blocked by the browser comes on by itself once allowed', async () => {
      const page = await device(dev, first('denied', HERE));
      await page.settled();
      expect(quoted(await state(page)) === quoted([null, [], 0, '']), quoted(await state(page)));
      await page.run(`localStorage.said_ = 'granted'`);
      await profile(page);
      expect((await on(page)) === false && (await section(page)).includes('Asks for this phone’s location'), await section(page));
      await again(page);
      await shows(page);
      await finished(page);
    });

    await check('weather can be switched off while the first question stands, and a late answer changes nothing', async () => {
      const page = await device(dev, first('prompt', '"waits"'));
      await page.until('!!window.answer_', 'the device to be asked');
      await profile(page);
      expect((await on(page)) === true, 'the switch is off');
      expect(!(await page.run(`!!top_().querySelector('.weather [inert]')`)), 'the switch cannot be used');
      await flip(page);
      await page.run('answer_()');
      await page.settled();
      expect(quoted(await state(page)) === quoted(['off', [], 1, '']), quoted(await state(page)));
      expect((await on(page)) === false, 'the switch is on');
      await finished(page);
    });

    await check('weather switched off in another tab goes from this one after half an hour away', async () => {
      const page = await device(dev, first('prompt', HERE));
      await shows(page);
      await profile(page);
      await page.run(`(() => {
        localStorage.weather = 'off';
        const now = Date.now;
        let hidden = true;
        Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
        document.dispatchEvent(new Event('visibilitychange'));
        Date.now = () => now() + 31 * 60000;
        hidden = false;
        document.dispatchEvent(new Event('visibilitychange'));
        Date.now = now;
      })()`);
      await page.until('!budget.sky.kind', 'the scene to go');
      expect((await on(page)) === false, 'the switch stayed on');
      await finished(page);
    });

    await check('weather with no position at the first opening is asked for at the next', async () => {
      const page = await device(dev, first('prompt', '"lost"'));
      await page.until('window.asked_ === 1 && !budget.whereabouts.finding', 'the device to give up');
      expect(quoted(await state(page)) === quoted([null, [], 1, '']), quoted(await state(page)));
      await profile(page);
      expect((await section(page)).includes('could not say where it is'), await section(page));
      await page.run(`localStorage.at_ = '${HERE}'`);
      await again(page);
      await shows(page);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather switched off forgets the place and the scene, and stays off', async () => {
      const page = await device(dev);
      await profile(page);
      await flip(page);
      await shows(page);
      await flip(page);
      await page.until(`!budget.sky.kind`, 'the scene to go');
      expect((await state(page))[0] === 'off', 'the place is still kept');
      expect((await section(page)).includes('Asks for this phone’s location'), await section(page));
      await page.until(`/^Weather is off on this phone/.test(document.getElementById('toast').textContent)`, 'the word');
      await again(page);
      await page.settled();
      expect(quoted(await state(page)) === quoted(['off', [], 0, '']), `after a reload: ${quoted(await state(page))}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather refused says how to allow it, keeps nothing and is never asked again', async () => {
      const page = await device(dev);
      await page.run(`localStorage.said_ = 'denied'`);
      // Refused at the tap, with a browser that cannot say so beforehand.
      await page.run(`Object.defineProperty(navigator, 'permissions', { configurable: true, value: undefined })`);
      await profile(page);
      await flip(page);
      await page.until(`!!top_().querySelector('.weather .alerts-guide')`, 'the guide');
      expect((await section(page)).includes('Location is blocked') && !(await page.run(`!!top_().querySelector('.weather input')`)), await section(page));
      expect((await state(page))[0] === 'off', 'a place is kept');
      await again(page);
      await page.settled();
      expect(quoted(await state(page)) === quoted(['off', [], 0, '']), `after a reload: ${quoted(await state(page))}`);
      await inProfile(page);
      await page.until(`!!top_()?.querySelector('.weather .alerts-guide')`, 'the guide, as refused before');
      expect((await state(page))[2] === 0, 'the device was asked again');
      await finished(page);
    });

    await check('weather that was refused since forgets the kept place at the next opening', async () => {
      const page = await device(dev);
      await page.run(`localStorage.said_ = 'denied'; localStorage.weather = ${quoted(ROUNDED)}`);
      await again(page);
      await page.until(`!localStorage.weather`, 'the place to be forgotten');
      expect(quoted((await state(page)).slice(1)) === quoted([[], 0, '']), quoted(await state(page)));
      await finished(page);
    });

    await check('weather where no position comes says so and stays off', async () => {
      const page = await device(dev);
      await page.run(`localStorage.said_ = 'prompt'; localStorage.at_ = '"lost"'`);
      await profile(page);
      await flip(page);
      await page.until(`/could not say/.test(top_().querySelector('.weather').innerText)`, 'the word');
      expect((await on(page)) === false, 'the switch stayed on');
      expect(quoted((await state(page)).slice(0, 2)) === quoted(['off', []]), quoted(await state(page)));
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather is asked again after half an hour away, stays on too many places, and on a failure until the day is over', async () => {
      const page = await device(dev);
      await profile(page);
      await flip(page);
      await shows(page);
      const away = async (minutes, answer) => {
        await page.run(`(() => {
          window.answers_ = ${JSON.stringify(answer || null)};
          const now = Date.now;
          let hidden = true;
          Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
          document.dispatchEvent(new Event('visibilitychange'));
          Date.now = () => now() + ${minutes} * 60000;
          hidden = false;
          document.dispatchEvent(new Event('visibilitychange'));
          Date.now = now;
        })()`);
        await pause(300);
        return [(await state(page))[1].length, await page.run('budget.sky.kind')];
      };
      expect(quoted(await away(29)) === quoted([1, 'sun']), 'asked after less than half an hour');
      expect(quoted(await away(31, [429, 'weather-often'])) === quoted([2, 'sun']), 'too many places took the weather away');
      expect(quoted(await away(31, [502, 'weather-source'])) === quoted([3, 'sun']), 'a failure took away the weather of today');
      await page.run(`{ const now = Date.now; Date.now = () => now() + 24 * 3600e3; }`);
      expect(quoted(await away(31, [502, 'weather-source'])) === quoted([4, '']), 'the weather of yesterday stayed');
      expect((await on(page)) === true, 'the switch went off');
      await finished(page, ['429', '502']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('weather that cannot be reached is said under the switch, which stays on with its place', async () => {
      // Nothing answers, and the wait for it is cut short.
      const page = await device(
        dev,
        `localStorage.weather = ${quoted(ROUNDED)}; window.answers_ = [502, 'weather-source'];
        const wait = window.setTimeout;
        window.setTimeout = (run, ms, ...args) => wait(run, ms === 20 * 1000 ? 50 : ms, ...args);`,
      );
      const says = (words) => page.until(`top_().querySelector('.weather small').textContent === ${quoted(words)}`, words);
      const unreached = 'The weather can’t be reached right now';
      await profile(page);
      await says(unreached);
      expect((await on(page)) === true && (await state(page))[0] === ROUNDED, quoted(await state(page)));
      for (const [answer, words] of [
        [[429, 'weather-often'], 'For about where this phone is'],
        [[502, 'weather-source'], unreached],
        ['never', unreached],
      ]) {
        await flip(page);
        await says('Asks for this phone’s location');
        await page.run(`window.answers_ = ${JSON.stringify(answer)}`);
        await flip(page);
        await says(words);
      }
      await finished(page, ['429', '502']);
    });
  });

  // The full show of the sunny day there is, however it was called for.
  const full = (page) => page.run(`shows_.filter((x) => x === budget.air.PLAYS.sun || x === 'show' || x === 'plays')`);
  const there = (page) => page.until(`budget.air.kind === 'sun' && !budget.whereabouts.asking`, 'the weather');
  // Opened again at an address, with the day's show still to come.
  const due = async (page, hash, more = '') => {
    await page.until(`!!localStorage.getItem('piggy-visit')`, 'the record');
    await page.run(`sessionStorage.due_ = 1; ${more} history.replaceState(null, '', location.pathname + ${quoted(hash)})`);
    await reload(page);
  };

  await withState('usual', '', async (dev) => {
    await check('weather asked for at another place or more than a day later, lies as deep as the answer says, whatever the sun had taken', async () => {
      const page = await open(dev.address, narrow, false, async (p) => {
        await p.send('Page.addScriptToEvaluateOnNewDocument', { source: OFF + DEVICE });
        // No show, and it has melted at once.
        await p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      });
      await page.until(`!!document.querySelector('.week:not(.blank)')`, 'the figures');
      const lies = (longitude, weather, { level = 0.6, thaw = 0.25, days = 0 } = {}) =>
        page.run(`(async () => {
          localStorage.weather = JSON.stringify({ latitude: 50, longitude: ${longitude} });
          budget.sceneOf = () => ({ weather: '${weather}', night: '', wet: { kind: 'snow', level: ${level}, fell: 9 }, thaw: ${thaw} });
          const now = Date.now;
          Date.now = () => now() + ${days} * 24 * 3600e3;
          await budget.whereabouts.look();
          Date.now = now;
          return budget.air.level;
        })()`);
      const melted = await lies(-35, 'sun');
      const here = await lies(-35, 'cloud');
      expect(melted < 0.2 && here === melted, `of ${melted} there is ${here} at the same place`);
      const there = await lies(-33, 'cloud');
      expect(there === 0.6, `at another place there is ${there}`);
      await lies(-33, 'sun');
      const soon = await lies(-33, 'cloud', { days: 0.9 });
      expect(soon === melted, `of ${melted} there is ${soon} within the day`);
      const later = await lies(-33, 'cloud', { days: 2 });
      expect(later === 0.6, `more than a day later there is ${later}`);
      // In motion it melts by the second, but only what lay at that place.
      await page.send('Emulation.setEmulatedMedia', { features: [] });
      await page.run('budget.air.hold(), budget.piggy.skyDue = () => false, void (budget.sky.plays = () => {})');
      const frosty = await lies(-35, 'sun', { level: 0.9, thaw: 1, days: 2 });
      const warm = await lies(-33, 'sun', { level: 0.6, thaw: 0.1, days: 2 });
      expect(frosty === 0.9 && warm < 0.1, `from ${frosty} under the sun of one place there is ${warm} under that of another`);
      await finished(page);
    });

    await check('weather plays its first show of the day on the page the app opened at, and not again on the budget', async () => {
      const page = await device(dev, SHOWS);
      await due(page, '#/settings');
      await there(page);
      expect(quoted(await full(page)) === quoted([6]), `on the page: ${quoted(await full(page))}`);
      expect(!(await page.run('budget.piggy.skyDue()')), 'it is still to play');
      await finished(page);
    });

    await check('weather once its first show plays on a page, the home lies as after it, however soon it is gone back to', async () => {
      const page = await device(dev, SHOWS);
      await due(page, '#/settings', 'sessionStorage.holds_ = 1;');
      await page.until(`!!window.letIn_ && !document.querySelector('.week.blank')`, 'the figures, and no weather yet');
      await page.run(`budget.sceneOf = () => ({ weather: 'cloud', night: '', level: 0.6 }), budget.whereabouts.look(), letIn_()`);
      await page.until(`budget.air.kind === 'cloud' && !budget.whereabouts.asking && !budget.piggy.skyDue()`, 'the show on the page');
      await page.run('history.back()');
      await page.until(`!budget.stack.length && budget.sky.state.places.find(({ name }) => name === 'home').seen`, 'the home');
      await page.run('budget.air.hold(), budget.air.run(12)');
      const x = await page.run('budget.sky.cloud()[0]');
      expect(x > 200, `the cloud stands at ${x}`);
      await finished(page);
    });

    await check('weather that comes after the person left the budget waits for them there', async () => {
      const page = await device(dev, SHOWS);
      await due(page, '', 'sessionStorage.holds_ = 1;');
      await page.until(`!!window.letIn_ && !document.querySelector('.week.blank')`, 'the figures, and no weather yet');
      await page.run(`void budget.push('settings')`);
      await page.run('letIn_()');
      await there(page);
      expect(quoted(await full(page)) === quoted([]), `over the budget: ${quoted(await full(page))}`);
      await page.run('history.back()');
      await page.until(`shows_.includes('plays')`, 'the show on the budget, with the piggy');
      expect(!(await page.run(`shows_.includes('show')`)), 'played without the piggy');
      await finished(page);
    });

    await check('weather with less motion plays no show as the app opens on a page', async () => {
      const page = await open(dev.address, narrow, false, async (p) => {
        await p.send('Page.addScriptToEvaluateOnNewDocument', { source: SHOWS + DEVICE });
        await p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      });
      await due(page, '#/settings');
      await there(page);
      expect(quoted(await full(page)) === quoted([]), quoted(await full(page)));
      await finished(page);
    });
  });

  await withState('goals-usual', '', async (dev) => {
    await check('weather plays on the view the app is come back to after a night', async () => {
      const page = await device(dev, SHOWS);
      await there(page);
      await page.until(`shows_.includes('plays') && budget.deck.on`, 'the first day, and the views');
      await page.run(`(() => {
        budget.deck.to(1);
        shows_.length = 0;
        const Real = Date;
        let on = 0;
        window.Date = class extends Real {
          constructor(...args) {
            super(...(args.length ? args : [Real.now() + on]));
          }
          static now() {
            return Real.now() + on;
          }
        };
        Object.defineProperty(document, 'hidden', { configurable: true, get: () => true });
        document.dispatchEvent(new Event('visibilitychange', { bubbles: true }));
        on = 24 * 3600e3;
        delete document.hidden;
        document.dispatchEvent(new Event('visibilitychange', { bubbles: true }));
      })()`);
      await page.until(`shows_.includes('show')`, 'the show on the view');
      expect(!(await page.run('budget.piggy.skyDue()')), 'it is still to play');
      await finished(page);
    });
  });

  await withState('new-admin', '', async (dev) => {
    await check('weather comes to the screen with nothing to show from a kept place, and asks for none without one', async () => {
      const page = await open(dev.address, narrow, false, (p) => p.send('Page.addScriptToEvaluateOnNewDocument', { source: SHOWS + DEVICE }));
      await there(page);
      expect(quoted(await full(page)) === quoted([6]), `with nothing to show: ${quoted(await full(page))}`);
      expect((await page.run('asked_')) === 0, 'the device was asked');
      await page.run(`localStorage.removeItem('weather')`);
      await reload(page);
      await page.until(`!!document.querySelector('#home.new .first')`, 'the screen');
      await page.settled();
      expect(quoted(await page.run('[asked_, sent_, budget.air.kind || ""]')) === quoted([0, [], '']), 'asked for a location with no figures');
      await finished(page);
    });
  });
}
