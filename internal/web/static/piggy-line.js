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

  // Whether what is in that box of the screen lies over any of the sentence above the bar.
  function covers(box) {
    const walk = document.createTreeWalker(document.querySelector('.foot').parentElement.querySelector('.say'), NodeFilter.SHOW_TEXT);
    const range = document.createRange();
    while (walk.nextNode()) {
      range.selectNodeContents(walk.currentNode);
      for (const word of range.getClientRects()) {
        if (word.left < box.right && word.right > box.left && Math.min(word.bottom, box.bottom) - Math.max(word.top, box.top) > 0.5) return true;
      }
    }
    return false;
  }

  // over: how far above the bar; beside: how far from its middle; past: how far into the margin of the page;
  // small: in type a size down.
  function lay(foot, side, over = 8, beside = 34, past = 14, small = false) {
    Object.assign(bubble.style, { fontSize: small ? '13px' : '', lineHeight: small ? '16px' : '', paddingInline: small ? '8px' : '' });
    bubble.className = `petline ${side}`;
    bubble.style.setProperty('--y', `${foot.querySelector('.bar').offsetTop - over}px`);
    bubble.style.setProperty('--x', `${side === 'left' ? foot.clientWidth - pet.x + beside : pet.x + beside}px`);
    // Never past the edge of the phone, and no wider than its words are once they are broken.
    bubble.style.maxWidth = `${Math.min(176, (side === 'left' ? pet.x : foot.clientWidth - pet.x) - beside + past)}px`;
    bubble.style.width = '';
    bubble.style.width = `${Math.ceil(bubble.firstChild.getBoundingClientRect().width) + (small ? 17 : 25)}px`;
  }

  // to: the side it is said on, where it matters which.
  function say(words, seconds, to) {
    hush();
    const foot = document.querySelector('.foot');
    const side = to || (pet.x > foot.clientWidth / 2 ? 'left' : 'right');
    bubble = h('p.petline', { 'aria-hidden': 'true' }, h('span', words));
    foot.append(bubble);
    // The sentence may stand close over the bar, and near the middle of a narrow phone there is little room beside the
    // piggy. So: lower, then on the other side, then closer to it and further into the margin, and last in smaller type.
    const sides = to ? [to] : [side, side === 'left' ? 'right' : 'left'];
    const ways = [[34, 14], [22, 22], [22, 22, true]].flatMap((room) => sides.flatMap((at) => [8, 3].map((over) => [at, over, ...room])));
    if (!ways.some((way) => (lay(foot, ...way), !covers(bubble.getBoundingClientRect())))) lay(foot, side);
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

  budget.piggy.line = { say, hush, covers };
}
