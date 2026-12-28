// What the piggy does about a purchase, and the line it says.

// Cut short at every size by piggy.mjs, whose head says how.
export const acts = {
  approve: (p) => p.approve(() => 0),
  heave: (p) => p.heave(),
  reckon: (p) => p.reckon([0.9, 0.3], () => 0),
  nears: (p) => p.nears('cup'),
  fouls: (p) => p.fouls('cup', () => 0),
  takesBack: (p) => p.takesBack('cup'),
  counts: (p) => p.counts(4, 'cup'),
  ticks: (p) => p.ticks(),
  flexes: (p) => p.flexes(3),
  lifts: (p) => p.lifts(() => 0),
};

// A piggy of its own, stepped by hand: bony where it is a skeleton, and what it holds in view.
const PIG = `
  const box = document.body.appendChild(document.createElement('div'));
  const made = (bony) => {
    const p = new Piggy(box);
    Object.defineProperty(p, 'broke', { writable: true, value: bony });
    p.paint();
    p.fidget = 1e9;
    return p;
  };
  const things = (p) => [...p.has.arms, ...p.has.halves, ...p.has.tokens, p.has.card, p.has.list, p.has.pen, p.has.cup, ...Object.values(p.kit_)];
  const shown = (p) => things(p).filter((el) => el.style.display !== 'none').length;
  const run = (p, frames = 1800) => { for (let i = 0; i < frames && p.busy; i++) p.tick(1 / 60); };
  const ready = (p) => { for (let i = 0; i < 600 && !p.coaching?.ready; i++) p.tick(1 / 60); };
  const coached = { nears: (p) => p.nears('cup'), fouls: (p) => p.fouls('cup', () => 0), takesBack: (p) => p.takesBack('cup'),
    counts: (p) => p.counts(4, 'cup'), ticks: (p) => p.ticks(), flexes: (p) => p.flexes(3), lifts: (p) => p.lifts(() => 0) };
`;

export default async function piggyActs({ withState, check, open, finished, phone, expect, quoted }) {
  await withState('usual', '', async (dev) => {
    const narrow = { width: 320, height: phone.height };

    await check('coach: each thing it holds answers a tap, however often, and then the act ends by itself', async () => {
      const page = await open(dev.address, phone);
      const wrong = await page.run(`(() => {
        ${PIG}
        const wrong = [];
        for (const bony of [false, true]) for (const [name, act] of Object.entries(coached)) for (const what of ['cap', 'whistle', 'prop']) {
          // Torn and thrown away, its card is not there to be touched.
          if (name === 'takesBack' && what === 'prop') continue;
          const p = made(bony);
          const which = (bony ? 'bones ' : '') + name + ' ' + what;
          if (p.touched(what)) wrong.push(which + ': answered with nothing under way');
          p.now(...act(p));
          ready(p);
          for (let time = 0; time < 3; time++) {
            if (!p.touched(what)) wrong.push(which + ': no answer at tap ' + (time + 1));
            run(p, 20);
          }
          run(p);
          if (p.busy || p.coaching || p.outfit !== 'bare' || shown(p)) wrong.push(which + ': left ' + JSON.stringify({ busy: p.busy, outfit: p.outfit, shown: shown(p) }));
          box.replaceChildren();
        }
        box.remove();
        return wrong;
      })()`);
      expect(wrong.length === 0, wrong.join('\n'));
      await finished(page);
    });

    await check('coach: what takes it over lets go of all it held, and of its cap', async () => {
      const page = await open(dev.address, phone);
      const left = await page.run(`(() => {
        ${PIG}
        const left = [];
        for (const [name, act] of Object.entries(coached)) {
          const p = made(false);
          p.now(...act(p));
          ready(p);
          p.now(p.wait(0.6));
          // Not at once: a hoof or an arm cut short takes a moment to come down.
          run(p);
          if (shown(p) || p.outfit !== 'bare' || p.coaching) left.push(name + ': ' + shown(p) + ' ' + p.outfit);
          box.replaceChildren();
        }
        box.remove();
        return left;
      })()`);
      expect(left.length === 0, left.join('\n'));
      await finished(page);
    });

    await check('coach: a skeleton holds up what the piggy would, on arms of bone', async () => {
      const page = await open(dev.address, phone);
      const [bones, flesh] = await page.run(`(() => {
        ${PIG}
        const look = (bony) => {
          const p = made(bony);
          p.now(...p.fouls('cup', () => 0));
          ready(p);
          run(p, 30);
          const card = p.has.card.getBoundingClientRect();
          const seen = card.width > 8 && card.height > 8;
          p.now(...p.flexes(3));
          ready(p);
          run(p, 30);
          const arm = [...p.has.arms[0].querySelectorAll('[data-c=flesh], [data-c=bared]')].filter((el) => el.style.display !== 'none').map((el) => el.dataset.c);
          const own = p.has.arms[0].ownerSVGElement === (bony ? p.bones.svg : p.svg);
          box.replaceChildren();
          return [seen, arm.join(), own];
        };
        const found = [look(true), look(false)];
        box.remove();
        return found;
      })()`);
      expect(quoted(bones) === quoted([true, 'bared', true]), `a skeleton: ${quoted(bones)}`);
      expect(quoted(flesh) === quoted([true, 'flesh', true]), `the piggy: ${quoted(flesh)}`);
      await finished(page);
    });

    await check('coach: the back of a card is filled as far as its limit is used, up to the end of the tube', async () => {
      const page = await open(dev.address, phone);
      const tall = await page.run(`(() => {
        ${PIG}
        const tall = [];
        for (const share of [0.85, 1.1, 3, -1]) {
          const p = made(false);
          p.now(...p.fouls('cup', () => 0, share));
          ready(p);
          p.touched('prop');
          run(p, 50);
          tall.push(+p.has.card.querySelector('[data-c=level]').getAttribute('height'));
          box.replaceChildren();
        }
        box.remove();
        return tall;
      })()`);
      const wanted = [0.85, 1.1, 1.33, 0].map((share) => 12 * share);
      expect(tall.every((height, i) => Math.abs(height - wanted[i]) < 0.02), `${quoted(tall)}, not ${quoted(wanted)}`);
      await finished(page);
    });

    for (const size of [narrow, phone]) {
      await check(`coach: its line stays off the balance and the sentence at ${size.width} wide, wherever it stands`, async () => {
        const page = await open(dev.address, size);
        await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.entering`, 'it to stand there');
        const over = await page.run(`(() => {
          const { pet, line } = budget.piggy;
          pet.stop();
          const foot = document.querySelector('.foot');
          const words = [];
          const walk = document.createTreeWalker(foot.parentElement.querySelector('.say'), NodeFilter.SHOW_TEXT);
          while (walk.nextNode()) {
            const range = document.createRange();
            range.selectNodeContents(walk.currentNode);
            words.push(...range.getClientRects());
          }
          words.push(document.querySelector('.week .big').getBoundingClientRect());
          const over = [];
          for (const text of ['Eating out has eaten its limit.', 'Week won, with a little to spare.', 'Most of what was left, in one bite.', 'Down to the bones until Saturday.']) {
            for (let x = 21; x <= foot.clientWidth - 21; x += 5) {
              pet.x = x;
              line.say(text, 30);
              const bubble = foot.querySelector('.petline');
              for (const moving of bubble.getAnimations()) moving.finish();
              const box = bubble.getBoundingClientRect();
              if (box.left < 0 || box.right > innerWidth) over.push(text + ' at ' + x + ': off the screen');
              if (words.some((w) => w.left < box.right && w.right > box.left && Math.min(w.bottom, box.bottom) - Math.max(w.top, box.top) > 4)) over.push(text + ' at ' + x + ': over the words');
              bubble.remove();
              line.hush();
            }
          }
          return over;
        })()`);
        expect(over.length === 0, over.join('\n'));
        await finished(page);
      });
    }

    await check('coach: its line is for the eyes alone, and is gone at a touch and when the piggy is picked up', async () => {
      const page = await open(dev.address, phone);
      await page.until(`budget.piggy?.at === 'bar' && !budget.piggy.entering`, 'it to stand there');
      const hidden = await page.run(`(budget.piggy.line.say('Eating out has eaten its limit.', 30), document.querySelector('.petline').getAttribute('aria-hidden'))`);
      expect(hidden === 'true', `aria-hidden is ${hidden}`);
      await page.run(`document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`);
      await page.until(`!document.querySelector('.petline')`, 'the line to go at a touch');
      await page.run(`(budget.piggy.line.say('Eating out has eaten its limit.', 30), budget.piggy.pet.seize(budget.piggy.pet.wait(0.1)), 0)`);
      await page.until(`!document.querySelector('.petline')`, 'the line to go when it is picked up');
      await finished(page);
    });
  });
}
