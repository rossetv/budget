// How the piggy moves by its size.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  pant: (p) => p.pant(1),
  spent: (p) => p.spent(1),
  fails: (p) => p.fails(1),
  sigh: (p) => p.sigh(),
  tremble: (p) => p.tremble(),
  kick: (p) => p.kick(),
  pat: (p) => p.pat(),
  preen: (p) => p.preen(),
  tickled: (p) => p.tickled(),
  party: (p) => p.party(),
};

export default async function piggySize() {}
