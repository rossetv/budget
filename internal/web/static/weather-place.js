'use strict';
// The one place kept on this device and the weather there (budget.whereabouts). A place is rounded as soon as the
// device gives it, so that nothing else ever holds a finer one.
{
  const { api } = kit;
  const KEPT = 'weather'; // the place, or OFF; with neither, weather is on and has no place yet
  const OFF = 'off';
  const AWAY = 30 * 60000; // hidden this long, what stands may be out of date
  const REACH = 24 * 3600e3; // how far back an answer looks
  const LATE = 20 * 1000; // an answer that takes longer is no longer waited for

  // About 10 km each way, the longitude's step widening towards the poles. The server refuses anything finer.
  function rounded(latitude, longitude) {
    const lat = Math.round(latitude * 10);
    const step = Math.min(3600, Math.max(1, Math.ceil(0.9 / Math.cos((lat / 10) * (Math.PI / 180)))));
    let lon = Math.round((longitude * 10) / step) * step;
    if (Math.abs(lon) > 1800) lon = Math.sign(lon) * Math.floor(1800 / step) * step;
    return { latitude: lat / 10, longitude: lon / 10 };
  }

  function kept() {
    try {
      const { latitude, longitude } = JSON.parse(localStorage.getItem(KEPT));
      return Number.isFinite(latitude) && Number.isFinite(longitude) ? { latitude, longitude } : null;
    } catch {
      return null;
    }
  }
  function off() {
    try {
      return localStorage.getItem(KEPT) === OFF;
    } catch {
      return true; // a no could not be kept either, so it would be asked at every opening
    }
  }
  // No place given: the one there is goes, and a no stays a no.
  function keep(place) {
    try {
      if (place) localStorage.setItem(KEPT, JSON.stringify(place));
      else if (!off()) localStorage.removeItem(KEPT);
    } catch {}
  }
  function turnOff() {
    try {
      localStorage.setItem(KEPT, OFF);
    } catch {}
  }

  // Asks the device, which asks the person unless they have answered before.
  const find = () =>
    new Promise((done, failed) =>
      navigator.geolocation.getCurrentPosition(({ coords }) => done(rounded(coords.latitude, coords.longitude)), failed, {
        maximumAge: 36e5,
        timeout: 15000,
      }),
    );

  // The words of a scene are cut to the figures, so it waits for them. orNone: the screen that says there is nothing
  // to show will do as well, as it has weather too; the first question for a location waits for figures all the same.
  const figures = (orNone) =>
    new Promise((done) => {
      let tries = 600;
      const look = () => {
        const none = orNone && budget.home.classList.contains('new');
        if (budget.view?.page && (none || !document.querySelector('.week.blank'))) done();
        else if (tries--) setTimeout(look, 100);
      };
      look();
    });

  let shown = ''; // the scene on show, as text
  let shownOn = ''; // the day it was last known to stand
  const today = () => new Date(Date.now()).toDateString();
  // What a look that brought nothing puts there: today's weather stays, an earlier day's goes.
  const unanswered = () => (shownOn === today() ? undefined : null);
  let heard = 0; // when the latest answer came
  let since = 0; // and the first of those that leave no hour out between them
  let turn = 0; // what was asked before the latest look no longer counts
  let asking = false; // while it is, what is on show may be yesterday's, and is not to play
  let finding = false; // the device is being asked for its first place
  let lost = false; // it was asked for that and had none to give
  let late = 0;
  let failed = false; // the latest look that ended could not reach the weather

  function show(scene) {
    const text = scene ? JSON.stringify(scene) : '';
    if (text === shown) return;
    shown = text;
    budget.sky.set(scene, budget.piggy?.skyDue?.());
  }

  // What stands now is today's, the same as before or not. No scene given: what is on show stays.
  function ends(scene, missed = false) {
    clearTimeout(late);
    asking = false;
    failed = missed;
    budget.whereabouts.ended?.();
    if (scene) shownOn = today();
    if (scene !== undefined) show(scene);
    if (budget.sky.has) budget.piggy?.weathered?.();
  }

  // The weather for the kept place, or none where there is no place.
  async function look() {
    const mine = ++turn;
    const place = kept();
    if (!place) return ends(null);
    asking = true;
    clearTimeout(late);
    let missed = true; // until an answer comes
    late = setTimeout(() => ends(unanswered(), missed), LATE);
    let scene = null;
    try {
      scene = budget.sceneOf(await api('POST', '/api/weather', place), place.latitude);
      if (Date.now() - heard > REACH) since = Date.now();
      heard = Date.now();
      scene = { ...scene, run: `${place.latitude} ${place.longitude} ${since}` };
      missed = false;
    } catch (failure) {
      scene = unanswered();
      // Too many new places today: what is on show stays, however old.
      if (failure.code === 'weather-often') {
        scene = undefined;
        missed = false;
      }
    }
    await figures(true);
    if (mine === turn) ends(scene, missed);
  }

  // As the app opens the kept place is renewed, but only where that raises no question. With none kept the device is
  // asked, once the figures are there, unless weather was switched off or refused.
  async function open() {
    if (off()) return;
    const first = !kept();
    if (first) await figures();
    const mine = turn;
    let said;
    try {
      said = (await navigator.permissions.query({ name: 'geolocation' })).state;
    } catch {}
    if (mine !== turn || off()) return;
    if (said === 'denied') return keep(null);
    if (said === 'granted' || first) {
      let refused = false;
      finding = first;
      if (first) budget.whereabouts.ended?.();
      const place = await find().catch(({ code }) => void (refused = code === 1));
      finding = false;
      if (mine !== turn) return;
      // Another tab may have switched it off while the device was asked.
      if (place && !off()) keep(place);
      else if (first && refused) turnOff();
      lost = first && !place && !refused;
    }
    look();
  }

  let hidden = 0;
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) hidden = Date.now();
    else if (!finding && hidden && Date.now() - hidden >= AWAY) look();
  });

  budget.whereabouts = {
    kept, keep, off, turnOff, find, look,
    get finding() {
      return finding;
    },
    get lost() {
      return lost;
    },
    get asking() {
      return asking;
    },
    get failed() {
      return failed;
    },
  };
  open();
}
