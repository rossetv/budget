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

// In the page: a piggy of a size that does nothing of its own accord.
const SIZED = `const sized = (size) => {
  const p = new Piggy(document.body.appendChild(document.createElement('div')));
  p.build = p.B.x = size;
  p.paint();
  p.fidget = p.blink = 1e9;
  return p;
};
const runs = (p, acts, each = () => {}) => {
  p.now(...acts);
  for (let i = 0; p.busy && i < 6000; i++) {
    p.tick(1 / 120);
    each();
  }
};`;

export default async function piggySize({ withState, check, open, finished, phone, expect }) {
  await withState('usual', '', async (dev) => {
    const inPage = async (script) => {
      const page = await open(dev.address, phone);
      const found = await page.run(`(() => { ${SIZED} ${script} })()`);
      await finished(page);
      return found;
    };

    await check('piggy, starving or fat, walks and runs on hooves that stay where they are put down', async () => {
      const slips = await inPage(`
        const slips = {};
        for (const size of [-1, 0.6, 1]) {
          const p = sized(size);
          for (const [name, to, pace] of [['walk', 200, 46], ['trot', 280, 0], ['run', 700, 0]]) {
            const what = name + ' at ' + size;
            let before = null, down = 0;
            runs(p, p.go(to, pace), () => {
              const { act } = p;
              const steady = act && act.t > act.act.d * 0.35 && act.t < act.act.d * 0.65;
              const now = p.pose.legs.map(([x, y]) => [p.x + x + p.pose.sway, y]);
              if (steady && before) now.forEach(([x, y], i) => {
                if (y !== 0 || before[i][1] !== 0) return;
                down++;
                slips[what] = Math.max(slips[what] || 0, Math.abs(x - before[i][0]));
              });
              before = now;
            });
            if (!down) slips['no hoof down in a ' + what] = 9;
          }
        }
        return slips;`);
      for (const [what, slip] of Object.entries(slips)) expect(slip < 0.15, `${what}: a hoof on the ground slips ${slip}`);
    });

    await check('piggy, the fattest, never leaves the ground at a run or after a thing, and news makes a heavy or weak one quicker', async () => {
      const [off, chasing, slow] = await inPage(`
        const fat = sized(1);
        let off = 0;
        runs(fat, fat.go(700), () => (off = Math.max(off, fat.h + fat.up)));
        let chasing = 0, left = 500;
        const after = sized(1);
        runs(after, after.pursue(() => (left-- > 0 ? [250, 0] : null), [-300, 300]), () => (chasing = Math.max(chasing, after.h + after.up)));
        const slow = [];
        for (const size of [-1, 1]) {
          const p = sized(size);
          const lasts = () => p.go(200).reduce((sum, act) => sum + act.d, 0);
          const own = lasts();
          p.hurry = true;
          if (!(lasts() < own * 0.8)) slow.push(size);
        }
        return [off, chasing, slow];`);
      expect(off < 0.5, `at a run it is ${off} off the ground`);
      expect(chasing < 0.5, `after a thing it is ${chasing} off the ground`);
      expect(slow.length === 0, `with news it is no quicker at ${slow}`);
    });

    await check('piggy, fat, makes the ground give at a walk, at a run and at the end of every jump; at its usual size never', async () => {
      const [fat, usual] = await inPage(`
        const ways = {
          walk: (p) => p.go(60, 46), run: (p) => p.go(700), jump: (p) => p.leap(0, 16), 'jump at something': (p) => p.bump(50, () => 0),
          'jump from below': (p) => p.leap(0, 10, -22),
          chase: (p) => { let left = 500; return p.pursue(() => (left-- > 0 ? [250, 0] : null), [-300, 300]); },
          'jump after': (p) => { let left = 300; return p.pursue(() => (left-- > 0 ? [0, 70] : null), [-300, 300]); },
        };
        return [1, 0].map((size) => Object.fromEntries(Object.entries(ways).map(([name, way]) => {
          const p = sized(size);
          let gave = 0;
          p.trod = () => gave++;
          runs(p, way(p));
          return [name, gave];
        })));`);
      for (const [name, times] of Object.entries(fat)) expect(times > 0, `fat, the ground does not give at a ${name}`);
      expect(fat.walk > 2 && fat.chase > 2, `the ground gives ${fat.walk} times in a walk and ${fat.chase} in a chase, not at each step`);
      for (const [name, times] of Object.entries(usual)) expect(times === 0, `at its usual size the ground gives at a ${name}`);
    });

    await check('piggy looks glum once it is starving, under 60% of what it needs, and not before', async () => {
      // 59% and 64% of what is needed, and nothing left at all.
      const eyes = await inPage(`
        return [-0.52, -0.44, -1].map((size) => sized(size).faces.find((el) => el.style.display !== 'none').dataset.f);`);
      expect(eyes.join() === 'glum,open,glum', `its eyes are ${eyes}`);
    });
  });
}
