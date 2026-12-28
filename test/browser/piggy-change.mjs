// The piggy changing from one size to another, and played with at each.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  wane: (p) => ((p.keeps = true), p.bony ? [] : p.wane()),
  revive: (p) => ((p.keeps = true), p.bony ? p.revive(3, (i, landed) => landed()) : []),
  'grows thinner': (p) => p.resizes(1, 0.6),
  starves: (p) => p.resizes(-0.5, -1),
  'fills out': (p) => p.resizes(-1, -0.5),
  bursts: (p) => p.resizes(0.6, 1),
  laughs: (p) => p.laughs(3),
  hugs: (p) => p.hugs([10, -20]),
  listens: (p) => p.listens(4),
  skullSpins: (p) => (p.bony ? p.skullSpins(1, 2.5) : []),
  hopsAfter: (p) => ((p.range = [-60, 200]), [p.do(() => p.pluck('fr', () => [60, 40]) && p.unhand(200, 200))]),
  // From where the hand has it, and then let go.
  dangle: (p) => {
    const hand = () => [Math.sin(p.t * 5) * 60, 80 + Math.sin(p.t * 7) * 20];
    Object.assign(p, { x: -4, h: 60 });
    const how = { walls: [-150, 150], floor: (x, h) => (h <= 0 ? 0 : null), then: () => [] };
    return [{ ...p.dangle(hand, [4, -20])[0], d: 1.2 }, p.do(() => p.next(...p.thrown(200, 100, how)))];
  },
};

export default async function piggyChange() {}
