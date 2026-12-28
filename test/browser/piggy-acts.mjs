// What the piggy does about a purchase, and the line it says.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  approve: (p) => p.approve(() => 0),
  heave: (p) => p.heave(),
  foul: (p) => p.foul('cup', () => 0),
  reckon: (p) => p.reckon([0.9, 0.3], () => 0),
  nears: (p) => p.nears('cup'),
  fouls: (p) => p.fouls('cup', () => 0),
  takesBack: (p) => p.takesBack('cup'),
  counts: (p) => p.counts(4, 'cup'),
  ticks: (p) => p.ticks(),
  flexes: (p) => p.flexes(3),
  lifts: (p) => p.lifts(() => 0),
};

export default async function piggyActs() {}
