// The piggy as a skeleton, whole and in pieces.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  xylophone: (p) => p.xylophone(),
  chatter: (p) => p.chatter(),
  draught: (p) => p.draught(),
  rattles: (p) => (p.bony ? p.rattles() : []),
  breaks: (p) => ((p.h = 40), p.thrown(700, 0, { walls: [-150, 150], floor: (x, h) => (h <= 0 ? 0 : null), then: () => [] })),
};

// In the page: a skeleton of its own in a box, a throw of it from a height, and whether every bone is where it belongs.
const BONES = `
  const box = document.body.appendChild(document.createElement('div'));
  const skeleton = () => {
    const p = new Piggy(box);
    Object.defineProperty(p, 'broke', { value: true });
    p.paint();
    p.fidget = 1e9;
    return p;
  };
  const floor = (x, h) => (h <= 0 ? 0 : null);
  const thrown = (p, h, vx) => ((p.h = h), p.thrown(vx, 0, { walls: [-150, 150], floor, then: () => [] }));
  const astray = (p) => Object.entries(p.pieces)
    .filter(([, { el, off, from }]) => off || el.style.display !== 'none' || from?.style.visibility)
    .map(([name]) => name);
  const run = (p, seconds) => {
    let broke = false;
    for (let t = 0; t < seconds; t += 1 / 60) {
      p.tick(1 / 60);
      broke ||= Object.values(p.pieces).filter((piece) => piece.off).length > 1;
    }
    return broke;
  };`;

export default async function piggyBones({ withState, check, open, phone, finished, expect, quoted }) {
  // A page with the piggy standing on the bar.
  async function standing(dev, size = phone) {
    const page = await open(dev.address, size);
    await page.settled();
    await page.until(
      `(() => {
        const { piggy } = window.budget;
        for (let i = 0; i < 300 && piggy.pet.busy; i++) piggy.pet.tick(0.034);
        return piggy.at === 'bar' && !piggy.entering && !piggy.pet.busy;
      })()`,
      'it to stand on the bar',
    );
    return page;
  }

  await withState('usual', '', async (dev) => {
    await check('piggy-bones a fall or a hard throw breaks it, and put down gently it never does', async () => {
      const page = await standing(dev);
      const broke = await page.run(`(() => {
        ${BONES}
        return [[0, 0], [20, 0], [70, 100], [0, 400], [100, 0], [300, 0], [0, 500], [20, -900]].map(([h, vx]) => {
          const p = skeleton();
          p.seize(...thrown(p, h, vx));
          return [h, vx, run(p, 9), p.busy, astray(p)];
        });
      })()`);
      const want = [false, false, false, false, true, true, true, true];
      broke.forEach(([h, vx, apart, busy, left], i) => {
        const how = `from ${h} at ${vx}`;
        expect(apart === want[i], `${how} it ${apart ? 'broke' : 'held'}`);
        expect(!busy && !left.length, `${how} it is not whole 9 seconds on: ${quoted(left)}`);
      });
      // At an end of the bar no bone of the heap lies past the wall, or the half width of the pig beyond it.
      const past = await page.run(`(() => {
        ${BONES}
        return [1, -1].map((dir) => {
          const p = skeleton();
          p.x = dir * 100;
          p.seize(...p.thrown(dir * 900, 0, { walls: [-100, 100], floor, then: () => [] }));
          let out = 0;
          for (let t = 0; t < 3; t += 1 / 60) {
            p.tick(1 / 60);
            // Only as they lie: in the air they fly wider.
            if (!p.apart || p.pose.spin !== -13) continue;
            // Read from where its drawing stands, which is where it is.
            const middle = new DOMPoint(0, 0).matrixTransform(p.bones.svg.getScreenCTM()).x;
            for (const { el, off } of Object.values(p.pieces)) {
              const r = el.getBoundingClientRect();
              if (off && r.width) out = Math.max(out, dir * (p.x + (dir > 0 ? r.right : r.left) - middle) - 121);
            }
          }
          return out;
        });
      })()`);
      expect(past.every((out) => out <= 0), `its bones lie past the walls by ${past}`);
      await finished(page);
    });

    await check('piggy-bones a skeleton and the thinnest piggy hop high enough to reach a finger 75 above the bar', async () => {
      const page = await standing(dev);
      const caught = await page.run(`(() => {
        ${BONES}
        const thin = new Piggy(box);
        thin.build = thin.B.x = -1;
        thin.paint();
        thin.fidget = 1e9;
        return [skeleton(), thin].map((p) => {
          let got = 0;
          p.h = 0;
          p.now(...p.pursue(() => [p.x, 75], [-100, 100], { reach: 66, got: () => got++ }));
          run(p, 4);
          return got;
        });
      })()`);
      expect(caught.every((got) => got > 0), `of a skeleton and a thin one it was reached ${caught} times`);
      await finished(page);
    });

    await check('piggy-bones it is whole again from any moment of its fall apart, whatever cuts it short', async () => {
      const page = await standing(dev);
      const wrong = await page.run(`(() => {
        ${BONES}
        const wrong = [];
        const cuts = {
          money: (p) => p.now(p.wait(0.5)),
          hand: (p) => p.seize(p.wait(0.5)),
          gone: (p) => p.drop(),
          stilled: (p) => p.hold(),
        };
        const random = Math.random;
        // Each of the three ways it gets itself wrong.
        for (const way of [0.1, 0.5, 0.9]) {
          for (let at = 0.1; at < 5.5; at += 0.3) {
            for (const [name, cut] of Object.entries(cuts)) {
              Math.random = () => way;
              const p = skeleton();
              p.seize(...thrown(p, 200, 0));
              if (!run(p, at) && at > 1) wrong.push('not in pieces after ' + at.toFixed(1) + ' s');
              cut(p);
              run(p, 1);
              if (p.apart || astray(p).length) wrong.push(name + ' after ' + at.toFixed(1) + ' s: ' + astray(p));
              p.svg.parentNode.querySelectorAll('svg').forEach((svg) => svg.remove());
            }
          }
        }
        Math.random = random;
        return wrong;
      })()`);
      expect(!wrong.length, wrong.join('\n'));
      await finished(page);
    });

    await check('piggy-bones its loose limbs come to hang still, and then no more frames are asked for', async () => {
      const page = await standing(dev);
      const [swung, moving, left] = await page.run(`(() => {
        ${BONES}
        const p = skeleton();
        p.seize(...p.dangle(() => [0, 60], [0, -30]));
        run(p, 0.2);
        p.vx = 400;
        run(p, 0.1);
        p.vx = 0;
        const limbs = () => Math.max(...Object.values(p.loose).flat().map((s) => Math.abs(s.x)));
        const swung = limbs();
        // Put down with them still swinging.
        p.now();
        run(p, 3);
        return [swung, p.moved, limbs()];
      })()`);
      expect(swung > 1, `knocked, its limbs swing by only ${swung}`);
      expect(!moving && left === 0, `${left} from their places, and frames asked for: ${moving}`);
      await finished(page);
    });
  });

  await withState('gone', '', async (dev) => {
    for (const width of [320, 390]) {
      await check(`piggy-bones at ${width} wide its moth stays under the words, however high it starts`, async () => {
        const page = await standing(dev, { width, height: phone.height });
        const [words, moth, flown] = await page.run(`(() => {
          const { pet } = budget.piggy;
          const bar = document.querySelector('.foot .bar').getBoundingClientRect().top;
          const words = Math.max(...[...document.querySelectorAll('.hero *')]
            .filter((el) => !el.closest('.foot') && [...el.childNodes].some((n) => n.nodeType === 3 && n.data.trim()))
            .map((el) => el.getBoundingClientRect())
            .filter((r) => r.height && r.bottom <= bar)
            .map((r) => r.bottom));
          const random = Math.random;
          let moth = Infinity, flown = 0;
          for (const side of [0.1, 0.9]) {
            for (const h of [0, 20, 46]) {
              pet.hold();
              pet.bits.splice(0).forEach((bit) => bit.el.remove());
              Math.random = () => side;
              pet.h = h;
              pet.moth();
              Math.random = random;
              pet.h = 0;
              const [bit] = pet.bits;
              while (pet.bits.includes(bit)) {
                pet.tick(1 / 60);
                const box = bit.el.getBoundingClientRect();
                if (box.height) (moth = Math.min(moth, box.top)), flown++;
              }
            }
          }
          return [words, moth, flown];
        })()`);
        expect(flown > 600, `the moth was followed for ${flown} steps only`);
        expect(moth >= words, `the moth reaches ${moth}, and the words reach down to ${words}`);
        await finished(page);
      });
    }

    await check('piggy-bones held as it was, it stays so for as long as it is held, with motion turned down too', async () => {
      const page = await standing(dev);
      // The figures say bones, and it is held as the pig it was, seen and idle for a long while.
      const held = () =>
        page.run(`(() => {
          const { pet } = budget.piggy;
          const real = performance.now.bind(performance);
          let time = real();
          performance.now = () => time;
          pet.fidget = 1e9;
          Object.assign(pet, { keeps: true, flesh: 1 });
          for (let t = 0; t < 60; t += 0.077) {
            time += 77;
            pet.tick(0.077);
          }
          pet.paint();
          performance.now = real;
          return pet.bony;
        })()`);
      expect(!(await held()), 'it let go by itself');
      await page.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
      expect(!(await held()), 'with motion turned down it is not held');
      await finished(page);
    });
  });
}
