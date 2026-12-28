'use strict';
// One short line beside the piggy, at the big moments only: a category over its limit, a purchase huge for what is
// left, the budget used up. All else it says without a word.
{
  const { h, move, POP } = kit;
  const { pet } = budget.piggy;
  let bubble = null;
  let timer = 0;

  function hush() {
    clearTimeout(timer);
    const gone = bubble;
    bubble = null;
    if (gone) move(gone, [{ opacity: 1 }, { opacity: 0, transform: 'scale(.9)' }], { duration: 160, easing: 'ease-in', fill: 'both' }).onfinish = () => gone.remove();
  }

  // Whether the bubble, as laid, lies over the sentence above the bar. A few pixels of its line spacing may be covered.
  function covers(foot) {
    const box = bubble.getBoundingClientRect();
    const walk = document.createTreeWalker(foot.parentElement.querySelector('.say'), NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    while (walk.nextNode()) {
      range.selectNodeContents(walk.currentNode);
      for (const word of range.getClientRects()) {
        if (word.left < box.right && word.right > box.left && Math.min(word.bottom, box.bottom) - Math.max(word.top, box.top) > 4) return true;
      }
    }
    return false;
  }

  // beside: how far from its middle; past: how far into the margin of the page.
  function lay(foot, side, beside = 34, past = 14) {
    bubble.className = `petline ${side}`;
    bubble.style.setProperty('--x', `${side === 'left' ? foot.clientWidth - pet.x + beside : pet.x + beside}px`);
    // Never past the edge of the phone, and no wider than its words are once they are broken.
    bubble.style.maxWidth = `${Math.min(176, (side === 'left' ? pet.x : foot.clientWidth - pet.x) - beside + past)}px`;
    bubble.style.width = '';
    bubble.style.width = `${Math.ceil(bubble.firstChild.getBoundingClientRect().width) + 25}px`;
  }

  // to: the side it is said on, where it matters which.
  function say(words, seconds, to) {
    hush();
    const foot = document.querySelector('.foot');
    const side = to || (pet.x > foot.clientWidth / 2 ? 'left' : 'right');
    bubble = h('p.petline', { 'aria-hidden': 'true' }, h('span', words));
    bubble.style.setProperty('--y', `${foot.querySelector('.bar').offsetTop - 8}px`);
    foot.append(bubble);
    // Near the middle of a narrow phone there is little room beside it, and its words may stand high enough to reach
    // the sentence. Then the other side, and if neither is clear, closer to it and further into the margin.
    const sides = to ? [to] : [side, side === 'left' ? 'right' : 'left'];
    const ways = [...sides.map((at) => [at]), ...sides.map((at) => [at, 22, 22])];
    if (!ways.some((way) => (lay(foot, ...way), !covers(foot)))) lay(foot, side);
    move(bubble, [{ opacity: 0, transform: 'scale(.5)' }, { opacity: 1, transform: 'none' }], { duration: 380, easing: POP });
    timer = setTimeout(hush, seconds * 1000);
  }
  addEventListener('pointerdown', hush, true);
  // Its place on the page is worked out once, as it is said.
  for (const name of ['resize', 'popstate']) addEventListener(name, hush);
  const { seize } = pet;
  pet.seize = (...acts) => {
    hush();
    return seize.apply(pet, acts);
  };

  budget.piggy.line = { say, hush };
}
