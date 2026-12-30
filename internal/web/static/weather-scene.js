'use strict';
// From an answer of Open-Meteo to a scene.
{
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
  const sum = (list) => list.reduce((all, one) => all + (one || 0), 0);
  // How deep it lies as the page opens, 0.04 to 0.95: never nothing where it falls, and never quite all there can be.
  const deep = (much, all) => clamp(much / all, 0.04, 0.95);
  const FULL = { snow: 10, depth: 20, rain: 12, fog: 8, leaves: 12 }; // cm in a day, cm lying, mm in 12 hours, hours, hours
  const FOGGY = [45, 48];
  const SNOWY = [71, 73, 75, 77, 85, 86];
  const THUNDERY = [95, 96, 97, 99];
  const RAINY = [51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 80, 81, 82];
  const WINDY = 20; // km/h, or gusts of twice that: a wind that takes leaves along

  // current and hourly are what the server passes on; lat tells the half of the year.
  function sceneOf({ current, hourly }, lat) {
    const code = current.weather_code;
    const month = new Date(current.time * 1000).getUTCMonth();
    const autumn = lat >= 0 ? month >= 8 && month <= 10 : month >= 2 && month <= 4;
    const windy = (wind, gusts) => wind >= WINDY || gusts >= WINDY * 2;
    const last = (name, hours) => hourly[name].slice(-hours);
    // How many of the last hours in a row were like this one.
    const run = (is) => {
      const back = [...hourly.weather_code.keys()].reverse();
      const end = back.findIndex((i) => !is(i));
      return end < 0 ? back.length : end;
    };

    // The hour in which some of it last fell, counted from 1970, or 0 for none in all these hours.
    const fell = (...names) => {
      const { length } = hourly.weather_code;
      const i = hourly.weather_code.findLastIndex((_, i) => names.some((name) => hourly[name][i] > 0));
      return i < 0 ? 0 : Math.floor(current.time / 3600) - length + i;
    };

    const snow = Math.max(sum(last('snowfall', 24)) / FULL.snow, ((hourly.snow_depth.at(-1) || 0) * 100) / FULL.depth);
    const rain = (sum(last('rain', 12)) + sum(last('showers', 12))) / FULL.rain;
    const night = current.is_day ? '' : '1';

    if (THUNDERY.includes(code)) return { weather: 'thunder', night, level: deep(rain, 1) };
    if (SNOWY.includes(code)) return { weather: 'snow', night, level: deep(snow, 1) };
    if (RAINY.includes(code)) return { weather: 'rain', night, level: deep(rain, 1) };
    if (FOGGY.includes(code)) return { weather: 'fog', night, level: deep(run((i) => FOGGY.includes(hourly.weather_code[i])), FULL.fog) };
    if (autumn && windy(current.wind_speed_10m, current.wind_gusts_10m)) {
      return { weather: 'leaves', night, level: deep(run((i) => windy(hourly.wind_speed_10m[i], 0)), FULL.leaves) };
    }
    // Dry: what fell before still lies there, and the sun takes it away if it does not freeze.
    const wet = snow > 0.04 ? { kind: 'snow', level: deep(snow, 1), fell: fell('snowfall') } : rain > 0.04 ? { kind: 'rain', level: deep(rain, 1), fell: fell('rain', 'showers') } : null;
    const warm = current.temperature_2m > 0;
    // Outside autumn a wind takes no leaves: it shows in the clouds, the ears and the hat.
    return { weather: code <= 1 ? 'sun' : 'cloud', night, wet, thaw: warm ? 0.15 : 1, windy: windy(current.wind_speed_10m, current.wind_gusts_10m) };
  }
  budget.sceneOf = sceneOf;
}
