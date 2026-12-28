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

// In the page: a piggy of its own, stepped by hand, its flesh going by `broke` as the figures would have it.
const PIG = `
  const sized = (size, broke = false) => {
    const p = new Piggy(document.body.appendChild(document.createElement('div')));
    Object.defineProperty(p, 'broke', { writable: true, value: broke });
    p.build = p.B.x = size;
    p.fidget = 1e9;
    p.paint();
    return p;
  };
  const step = (p, frames) => { for (let i = 0; i < frames && p.busy; i++) p.tick(1 / 60); };
  // What is wrong with what is left once it has done: empty where nothing is.
  const left = async (p) => {
    step(p, 2000);
    // A skin that has slipped off flies on by itself.
    for (let i = 0; i < 200; i++) p.tick(1 / 60);
    // The empty skin is taken away a moment after it has popped.
    await new Promise((done) => setTimeout(done, 250));
    const wrong = [];
    if (p.busy) wrong.push('never ends');
    if (p.band_.style.display !== 'none') wrong.push('its belt is on');
    if (document.querySelector('.petskin')) wrong.push('a skin is left');
    if (p.leg_ || Object.values(p.pieces).some((piece) => piece.off)) wrong.push('a leg is off');
    return wrong;
  };`;

// From, to, and the act that shows it.
const CHANGES = [[0, -0.5, 'tightens'], [-0.5, -1, 'countsRibs'], [1, -1, 'countsRibs'], [-1, -0.5, 'plumps'], [0, 0.6, 'bursts']];

export default async function piggyChange(helpers) {
  const { withState, check, open, finished, phone, expect } = helpers;

  await withState('usual', '', async (dev) => {
    const run = async (script) => {
      const page = await open(dev.address, phone);
      const result = await page.run(`(async () => { ${PIG} ${script} })()`);
      await finished(page);
      return result;
    };

    await check('piggy changes size by the act for it, in five seconds at most, and then goes by the figures', async () => {
      const results = await run(`
        const results = [];
        for (const [from, to, name] of ${JSON.stringify(CHANGES)}) {
          const p = sized(to);
          let shown = '';
          for (const act of ['tightens', 'countsRibs', 'plumps', 'bursts']) {
            const own = p[act].bind(p);
            p[act] = (size) => ((shown += act), own(size));
          }
          p.now(...p.resizes(from, to));
          let frames = 0;
          for (; p.busy && frames < 2000; frames++) p.tick(1 / 60);
          results.push({ change: from + ' to ' + to, name, shown, seconds: frames / 60, held: p.asked !== undefined, wrong: await left(p) });
        }
        return results;`);
      for (const { change, name, shown, seconds, held, wrong } of results) {
        expect(shown === name, `${change} shows ${shown}, not ${name}`);
        expect(seconds <= 5, `${change} takes ${seconds} s`);
        expect(!held && !wrong.length, `${change}: ${held ? 'the size stays held; ' : ''}${wrong}`);
      }
    });

    await check('piggy cut short in a change of size is the size of the figures, with nothing left behind', async () => {
      const wrong = await run(`
        const wrong = [];
        for (const [from, to] of ${JSON.stringify(CHANGES)}) {
          for (const at of [0, 20, 50, 90, 'failed']) {
            const p = sized(to);
            p.now(...p.resizes(from, to));
            step(p, at === 'failed' ? 20 : at);
            if (at === 'failed') p.drop();
            else p.now(...p.go(30));
            const found = await left(p);
            if (p.asked !== undefined) found.push('the size stays held at ' + p.asked);
            if (found.length) wrong.push(from + ' to ' + to + ' cut at ' + at + ': ' + found);
          }
        }
        return wrong;`);
      expect(!wrong.length, wrong.join('\n'));
    });

    await check('piggy bursting its belt shakes the ground under it and the balance over it', async () => {
      const [grounds, hops] = await run(`
        const p = sized(1);
        const grounds = [], hops = [];
        p.trod = (deep) => grounds.push(deep);
        p.quake = (fell) => hops.push(fell);
        p.now(...p.resizes(0.6, 1));
        step(p, 2000);
        return [grounds, hops];`);
      expect(grounds.length === 1 && grounds[0] > 1, `the ground gives ${grounds}`);
      expect(hops.length === 1 && hops[0] > 0, `the balance hops ${hops}`);
    });

    await check('piggy whose skin is off stays a skeleton, and new money makes it whole, however either is cut', async () => {
      const wrong = await run(`
        const wrong = [];
        const said = async (what, p, flesh) => {
          const found = await left(p);
          if (p.flesh !== flesh || p.filling || p.reviving) found.push('flesh ' + p.flesh + (p.filling || p.reviving ? ', still filling' : ''));
          if (found.length) wrong.push(what + ': ' + found);
        };
        // From the gulp of air on, while its skin is still coming off, and while it flies.
        for (const at of [30, 60, 100, 200, 2000]) {
          const p = sized(-1);
          p.keeps = true;
          p.now(...p.wane());
          step(p, at);
          p.broke = true;
          p.keeps = false;
          if (at < 2000) p.now(...p.go(30));
          await said('the skin off, cut at ' + at, p, 0);
        }
        // Every other coin never lands.
        for (const at of [20, 90, 200, 2000]) {
          const p = sized(-1, true);
          // As the figures that bring the money leave it: not broke, and held in its bones until the coins fill it.
          Object.assign(p, { reviving: true, sent: 0, broke: false });
          p.now(...p.revive(6, (i, landed) => i % 2 || landed()));
          step(p, at);
          if (at < 2000) p.now(...p.go(30));
          await said('new money, cut at ' + at, p, 1);
        }
        return wrong;`);
      expect(!wrong.length, wrong.join('\n'));
    });

    await check('piggy takes back a leg that is out of its hand when something else begins', async () => {
      const wrong = await run(`
        const p = sized(-1, true);
        p.range = [-150, 150];
        const off = p.pluck('fr', () => [60, 40]);
        step(p, 40);
        p.now(...p.go(30));
        return [...(off ? [] : ['no leg came off']), ...(await left(p))];`);
      expect(!wrong.length, wrong.join('\n'));
    });
  });
}
