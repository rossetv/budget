'use strict';
// Shows the pile of a category that is over: it comes with its line, lies there, goes, or is swept away with the week.
// Which pile, how high and when is decided elsewhere.
{
  const { calm } = kit;
  const { view } = budget;
  const { pet, play, line, hands } = budget.piggy;
  const { Heap } = PiggyPiles;

  const LINES = {
    eating: ['The cooker would like a word.', 'The cooker has the week off.', 'Send help. And ketchup.'],
    beauty: ['A little gloss over the limit.', 'The limit has been powdered over.', 'Fully moisturised. Budget a bit dry.'],
    shopping: ['One bag over the line.', 'The boxes are multiplying.', 'I live in here now.'],
    coffee: ['One shot over the limit.', 'Sleep is cancelled.', 'I can hear colours.'],
    entertainment: ['Just one more episode.', 'The sofa has won.', 'Not getting up until the credits.'],
    travel: ['The limit went on holiday.', 'It nearly shuts.', 'Packed everything but a budget.'],
    transport: ['A small detour past the limit.', 'I think that was our stop.', 'No brakes on this one.'],
    pets: ['Somebody is very spoilt.', 'Who’s a good budget?', 'I am the pet now.'],
  };
  // The icons of the piles whose first line speaks of a limit.
  const SPEAKS_OF_LIMIT = { shopping: ['bag'], coffee: ['cup'], travel: ['plane'], transport: ['bus', 'car'] };

  let what = '';
  let step = 0;
  let later = [];
  // The scene of a pile that the piggy is playing: its first act, and what is left to do if something else takes over.
  let under = null;

  // Where it stands among its things, and how it is while nothing is happening.
  const side = (x = budget.piggy.x) => (x > Heap.width / 2 ? 1 : -1);

  // Whether the line would speak of a limit where the household set none.
  function unlimited(next, much) {
    if (much !== 1 || !SPEAKS_OF_LIMIT[next]) return false;
    const page = view.page;
    const over = page.coach?.lines.find((l) => l.step > 0 && l.spent && SPEAKS_OF_LIMIT[next].includes(page.categories.find((c) => c.id === l.category)?.icon));
    return !!over && !over.set;
  }

  // Hands the piggy a scene, and knows whether it is taken from it before it is over.
  function playing(cut, acts) {
    const mark = pet.do(() => {});
    under = { mark, cut };
    return [mark, ...acts, pet.do(() => (under = null))];
  }

  // What a hand, news of money or another scene sends it to do ends the scene of a pile.
  for (const name of ['now', 'seize']) {
    const own = pet[name];
    pet[name] = (...acts) => {
      const scene = under;
      if (scene && !acts.includes(scene.mark)) {
        under = null;
        pet.hurry = false;
        line.hush();
        scene.cut();
      }
      return own.apply(pet, acts);
    };
  }

  function clean() {
    later.splice(0).forEach(clearTimeout);
    // What it was still to do for the last pile is not done. What follows it, which settles it, is.
    if (under) {
      under = null;
      pet.now(...pet.queue.slice(-1));
    }
    line.hush();
    pet.hurry = false;
    if (!what) return;
    pet.heap = '';
    pet.undress();
  }

  // Among the things that lie there, as it is while nothing is happening.
  function settle() {
    pet.heap = what;
    const worn = { beauty: step > 2 && 'spa', shopping: step !== 2 && 'bag' }[what];
    if (worn) hands.wears(worn);
    if (what === 'entertainment' && step > 2) pet.puts({ specs: 'threed' }, false);
    if (what === 'transport' && step === 2) pet.puts({ hat: 'cone' }, false);
    pet.kissed = what === 'beauty' && step < 3;
    pet.side = side();
    pet.wake();
  }

  // Lays what is not there yet, with no scene, and settles it.
  function rest() {
    if (!what) return;
    if (Heap.what !== what || Heap.much < step) Heap.make(what, step, true);
    settle();
  }

  // A higher step of the pile that lies there only adds what is new.
  function set(next, much) {
    const grows = next === what && much > step;
    clean();
    if (!grows) Heap.clear();
    [what, step] = [next, much];
  }

  function comes(next, much, says) {
    set(next, much);
    const words = says && !unlimited(next, much) ? LINES[next][much - 1] : '';
    const say = () => words && line.say(words, 2.2);
    // It may have been taken away, or another have come, while it waited to be played.
    const gone = () => what !== next || step !== much;
    if (calm()) {
      if (!says) return rest();
      later = [setTimeout(say, 450), setTimeout(rest, 2900)];
      return;
    }
    const scene = () => {
      if (gone()) return [];
      const spot = Heap.mid(much);
      pet.hand = side(spot);
      const drop = () => {
        Heap.make(next, much);
        settle();
      };
      const walk = pet.go(spot);
      // Another big scene has been seen, or it is bones: the things drop in, and that is all.
      if (!says || pet.bony) return playing(rest, [...walk, pet.do(drop)]);
      return playing(rest, [
        ...walk,
        // First what it has to say, then what it is about comes tumbling: neither lies over the other.
        pet.do(() => {
          pet.face = 'open';
          say();
        }),
        pet.wait(2.4, 'open', [0, 0]),
        pet.do(() => pet.said?.()),
        pet.do(() => Heap.make(next, much)),
        pet.wait(0.35, 'wow', [-3, 1]),
        pet.wait(0.35, 'wow', [3, 1]),
        pet.wait(0.5, much > 2 ? 'dizzy' : 'star', [0, 0]),
        pet.do(() => (pet.heap = next)),
        ...pet.revel(next, much),
        pet.do(settle),
      ]);
    };
    scene.dropped = () => {
      if (!gone()) rest();
    };
    play(scene);
  }

  function lies(next, much) {
    set(next, much);
    rest();
  }

  function goes() {
    if (!what) return;
    clean();
    [what, step] = ['', 0];
    Heap.fade();
  }

  function sweeps() {
    if (!what) return;
    clean();
    [what, step] = ['', 0];
    if (calm()) return Heap.clear();
    // A pile that has come since is not the broom's to take.
    const scene = () => (what ? [] : playing(() => Heap.fade(), [...pet.sweeps(), pet.do(() => pet.next(...pet.go(budget.piggy.x)))]));
    scene.dropped = () => {
      if (!what) Heap.clear();
    };
    play(scene);
  }

  // ---- where it is seen

  let looking = 0;
  // Out of sight at an earlier week, on the card that asks to reconnect and under a page. And where new figures have
  // moved the piggy far from its heap, the heap comes to it.
  function place() {
    looking = 0;
    const at = budget.piggy.at;
    const hidden = view.ago > 0 || at === 'notice' || budget.stack.length > 0 || budget.deck?.away || budget.deck?.where > 0.1;
    for (const el of Object.values(Heap.layers)) el.style.visibility = hidden ? 'hidden' : '';
    // While the views move the piggy is carried along, which is no reason to move what lies there.
    if (hidden || budget.deck?.moving || !Heap.things.length) return;
    Heap.mount();
    if (at !== 'bar' || !what || under || budget.piggy.carrying || Heap.much !== step || Math.abs(Heap.mid(step) - Heap.spot) <= 27) return;
    Heap.fade();
    Heap.make(what, step, calm());
  }
  // Looked at in the next frame, when the page it is about has been drawn.
  const look = () => (looking ||= requestAnimationFrame(place));
  const { moved } = budget.piggy;
  budget.piggy.moved = () => {
    moved();
    look();
  };
  addEventListener('resize', look);

  budget.piggy.pile = {
    comes,
    lies,
    goes,
    sweeps,
    get what() {
      return what;
    },
    get step() {
      return step;
    },
  };
}
