'use strict';
// Weather on this phone: one switch in Your profile (budget.weather), above Alerts. It is on until switched
// off or refused; weather-place.js asks for the location as the app first opens, and a tap here asks again.
{
  const { h, toast } = kit;
  // The one line of alerts.js, which keeps it to itself.
  const apple = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

  budget.weather = () => {
    const phone = apple || matchMedia('(pointer: coarse)').matches ? 'phone' : 'computer';
    const holder = h('.field.plain.weather');
    const now = () => {
      const { kept, off, finding, lost } = budget.whereabouts;
      return kept() ? 'on' : off() ? 'off' : finding ? 'asking' : lost ? 'lost' : 'off';
    };
    let state = now(); // off, asking, on, refused or lost
    let opening = state === 'asking'; // asked as the app opened, not by a tap here
    const box = h('input.switch', { type: 'checkbox', role: 'switch', onchange: () => (box.checked ? ask() : stop()) });
    const detail = h('small');
    const row = h('label.alerts-row', h('span.alerts-text', h('span', 'Show it on the home screen'), detail), box);
    const DETAILS = {
      off: `Asks for this ${phone}’s location`,
      asking: `Asking for this ${phone}’s location…`,
      on: `For about where this ${phone} is`,
      lost: `This ${phone} could not say where it is`,
    };
    // Also called as each look ends; only the line is written, so that the switch keeps the focus.
    function tell() {
      detail.textContent = state === 'on' && budget.whereabouts.failed ? 'The weather can’t be reached right now' : DETAILS[state] || '';
    }
    budget.whereabouts.ended = () => {
      const next = now();
      const tapped = state === 'asking' && !opening;
      if (tapped || next === state || !(opening || state === 'on' || next === 'on' || next === 'asking')) return tell();
      state = next;
      opening = next === 'asking';
      draw();
    };

    function draw() {
      box.checked = state === 'on' || state === 'asking';
      // A question nobody answers can still be called off.
      row.inert = state === 'asking' && !opening;
      row.setAttribute('aria-busy', String(state === 'asking'));
      tell();
      holder.replaceChildren(
        h('h2.sec', `Weather on this ${phone}`),
        state === 'refused'
          ? h('.alerts-guide', h('b', 'Location is blocked'), h('p', `Allow it for budget in this ${phone}’s settings, then come back here.`))
          : h('.alerts-rows', row),
        h('p.hint', 'Weather by ', h('a', { href: 'https://open-meteo.com/', target: '_blank', rel: 'noreferrer' }, 'Open-Meteo'), ' (', h('a', { href: 'https://creativecommons.org/licenses/by/4.0/', target: '_blank', rel: 'noreferrer' }, 'CC BY 4.0'), ', simplified), which is told a place rounded to about 10 km.'),
      );
    }
    function ask() {
      state = 'asking';
      draw();
      budget.whereabouts.find().then(
        (place) => {
          budget.whereabouts.keep(place);
          state = 'on';
          draw();
          box.focus({ preventScroll: true });
          budget.whereabouts.look();
        },
        ({ code }) => {
          if (code === 1) budget.whereabouts.turnOff();
          forget();
          state = code === 1 ? 'refused' : 'lost';
          draw();
        },
      );
    }
    // The place goes, and the weather with it. A no is kept.
    function forget() {
      budget.whereabouts.keep(null);
      budget.whereabouts.look();
    }
    function stop() {
      opening = false;
      budget.whereabouts.turnOff();
      forget();
      state = 'off';
      draw();
      toast(`Weather is off on this ${phone}`, true);
    }
    navigator.permissions?.query({ name: 'geolocation' }).then(({ state: said }) => {
      if (said !== 'denied') return;
      forget();
      state = 'refused';
      draw();
    }, () => {});
    draw();
    return holder;
  };
}
