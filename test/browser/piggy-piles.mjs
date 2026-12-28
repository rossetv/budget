// The piles about the piggy.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  ...Object.fromEntries(
    ['eating', 'beauty', 'shopping', 'coffee', 'entertainment', 'travel', 'transport', 'pets'].flatMap((what) =>
      [1, 2, 3].map((step) => [`${what} ${step}`, `(p) => p.revel('${what}', ${step})`]),
    ),
  ),
  stamps: (p) => p.stamps(),
  waits: (p) => p.waits(),
  snaps: (p) => p.snaps(),
  polish: (p) => p.gets('polish'),
  sweeps: (p) => p.sweeps(),
};

export default async function piggyPiles() {}
