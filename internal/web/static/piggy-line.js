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

  // to: the side it is said on, where it matters which.
  function say(words, seconds, to) {
    hush();
    const foot = document.querySelector('.foot');
    const side = to || (pet.x > foot.clientWidth / 2 ? 'left' : 'right');
    bubble = h(`p.petline.${side}`, h('span', words));
    const bar = foot.querySelector('.bar');
    bubble.style.setProperty('--x', `${side === 'left' ? foot.clientWidth - pet.x + 34 : pet.x + 34}px`);
    // Never past the edge of the phone, and no wider than its words are once they are broken.
    bubble.style.maxWidth = `${Math.min(176, (side === 'left' ? pet.x : foot.clientWidth - pet.x) - 34 + 14)}px`;
    bubble.style.setProperty('--y', `${bar.offsetTop - 8}px`);
    foot.append(bubble);
    bubble.style.width = `${Math.ceil(bubble.firstChild.getBoundingClientRect().width) + 25}px`;
    move(bubble, [{ opacity: 0, transform: 'scale(.5)' }, { opacity: 1, transform: 'none' }], { duration: 380, easing: POP });
    timer = setTimeout(hush, seconds * 1000);
  }
  addEventListener('pointerdown', hush, true);

  budget.piggy.line = { say, hush };
}
