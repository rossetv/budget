// The piggy in the weather.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  shiver: (p, under) => (under('snow'), p.shiver()),
  catchFlake: (p, under) => (under('snow'), p.catchFlake()),
  powdered: (p, under) => (under('snow'), p.powdered()),
  splash: (p, under) => (under('rain'), p.splash(60)),
  drip: (p, under) => (under('rain'), p.drip()),
  bask: (p, under) => (under('sun'), p.bask()),
  kickBall: (p, under) => (under('sun'), p.kickBall()),
  gaze: (p, under) => (under('sun'), p.gaze()),
  watchCloud: (p, under) => (under('cloud'), p.watchCloud()),
  showered: (p, under) => (under('cloud'), p.showered()),
  peer: (p, under) => (under('fog'), p.peer()),
  shelter: (p, under) => (under('thunder'), p.shelter()),
  holdHat: (p, under) => (under('leaves'), p.holdHat()),
  dive: (p, under) => (under('leaves'), p.dive(60)),
};

export default async function piggyWeather() {}
