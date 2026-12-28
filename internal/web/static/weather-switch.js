'use strict';
// Weather on this phone: one switch in Your profile (budget.weather), above Alerts. Its tap is the only place where the
// phone's location is asked for. A no leaves the home screen as it always was.
{
  const { h, toast } = kit;
  const KEPT = 'weather';
  const read = () => {
    try {
      return JSON.parse(localStorage.getItem(KEPT));
    } catch {
      return null;
    }
  };
  const keep = (place) => {
    try {
      if (place) localStorage.setItem(KEPT, JSON.stringify(place));
      else localStorage.removeItem(KEPT);
    } catch {}
  };
  // A tenth of a degree is about ten kilometres: enough for the weather, and not where anybody lives.
  const rough = (degrees) => Math.round(degrees * 10) / 10;

  budget.weather = () => {
    const holder = h('.field.plain.weather');
    let state = read() ? 'on' : 'off'; // off, asking, on, refused or lost
    const box = h('input.switch', { type: 'checkbox', role: 'switch', onchange: () => (box.checked ? ask() : stop()) });
    const detail = h('small');
    const row = h('label.alerts-row', h('span.alerts-text', h('span', 'Show it on the home screen'), detail), box);
    const DETAILS = { off: 'Asks for this phone’s location', asking: 'Asking for this phone’s location…', on: 'For about where this phone is', lost: 'This phone could not say where it is' };

    function draw() {
      box.checked = state === 'on' || state === 'asking';
      row.inert = state === 'asking';
      row.setAttribute('aria-busy', String(state === 'asking'));
      detail.textContent = DETAILS[state] || '';
      holder.replaceChildren(
        h('h2.sec', 'Weather on this phone'),
        state === 'refused'
          ? h('.alerts-guide', h('b', 'Location is blocked'), h('p', 'Allow it for budget in this phone’s settings, then come back here.'))
          : h('.alerts-rows', row),
        h('p.hint', 'Weather by ', h('a', { href: 'https://open-meteo.com/', target: '_blank', rel: 'noreferrer' }, 'Open-Meteo'), ', which is told a place rounded to about 10 km.'),
      );
    }
    function ask() {
      state = 'asking';
      draw();
      navigator.geolocation.getCurrentPosition(
        ({ coords }) => {
          keep({ lat: rough(coords.latitude), lon: rough(coords.longitude) });
          state = 'on';
          draw();
          box.focus({ preventScroll: true });
        },
        ({ code }) => {
          keep(null);
          state = code === 1 ? 'refused' : 'lost';
          draw();
        },
        { maximumAge: 36e5, timeout: 15000 },
      );
    }
    function stop() {
      keep(null);
      state = 'off';
      draw();
      toast('Weather is off on this phone', true);
    }
    navigator.permissions?.query({ name: 'geolocation' }).then(({ state: said }) => {
      if (said !== 'denied') return;
      keep(null);
      state = 'refused';
      draw();
    }, () => {});
    draw();
    return holder;
  };
}
