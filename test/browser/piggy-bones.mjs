// The piggy as a skeleton, whole and in pieces.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  xylophone: (p) => p.xylophone(),
  chatter: (p) => p.chatter(),
  draught: (p) => p.draught(),
  rattles: (p) => (p.bony ? p.rattles() : []),
  breaks: (p) => ((p.h = 40), p.thrown(700, 0, { walls: [-150, 150], floor: (x, h) => (h <= 0 ? 0 : null), then: () => [] })),
};

export default async function piggyBones() {}
