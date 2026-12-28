'use strict';
// Shows the pile of a category that is over: it comes with its line, lies there, goes, or is swept away with the week.
// Which pile, how high and when is decided elsewhere.
{
  const { calm, move } = kit;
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

  let what = '';
  let step = 0;
  let later = [];

  // Where it stands among its things, and how it is while nothing is happening.
  const side = () => (budget.piggy.x > Heap.width / 2 ? 1 : -1);

  function clean() {
    later.splice(0).forEach(clearTimeout);
    line.hush();
    pet.heap = '';
    pet.hurry = false;
    pet.undress();
  }

  // Lays the things there, and puts on it what it wears among them, with no scene.
  function rest() {
    Heap.make(what, step, true);
    pet.heap = what;
    const worn = { beauty: step > 2 && 'spa', shopping: step !== 2 && 'bag' }[what];
    if (worn) hands.wears(worn);
    if (what === 'entertainment' && step > 2) pet.puts({ specs: 'threed' });
    if (what === 'transport' && step === 2) pet.puts({ hat: 'cone' });
    pet.kissed = what === 'beauty' && step < 3;
    pet.side = side();
    pet.wake();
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
    const say = () => says && line.say(LINES[next][much - 1], 2.2);
    if (calm()) {
      later = [setTimeout(say, 450), setTimeout(rest, 2900)];
      return;
    }
    const scene = () => {
      pet.hand = side();
      return [
        ...pet.go(budget.piggy.x),
        // First what it has to say, then what it is about comes tumbling: neither lies over the other.
        pet.do(() => {
          pet.face = 'open';
          say();
        }),
        pet.wait(2.4, 'open', [0, 0]),
        pet.do(() => Heap.make(next, much)),
        pet.wait(0.35, 'wow', [-3, 1]),
        pet.wait(0.35, 'wow', [3, 1]),
        pet.wait(0.5, much > 2 ? 'dizzy' : 'star', [0, 0]),
        pet.do(() => (pet.heap = next)),
        ...pet.revel(next, much),
        pet.do(() => hands.wears(pet.outfit === 'bare' ? null : pet.outfit)),
      ];
    };
    scene.dropped = rest;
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
    const layers = Object.values(Heap.layers);
    const fades = layers.map((layer) => move(layer, [{ opacity: 1 }, { opacity: 0 }], { duration: 160, fill: 'forwards' }));
    Promise.all(fades.map((fade) => fade.finished)).then(() => {
      Heap.clear();
      fades.forEach((fade) => fade.cancel());
    });
  }

  function sweeps() {
    if (!what) return;
    clean();
    [what, step] = ['', 0];
    if (calm()) return Heap.clear();
    const scene = () => [...pet.sweeps(), pet.do(() => pet.next(...pet.go(budget.piggy.x)))];
    scene.dropped = () => Heap.clear();
    play(scene);
  }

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
