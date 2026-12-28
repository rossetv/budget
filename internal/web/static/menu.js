'use strict';
// What the menu under the person's picture holds: who they are, the four pages looked at most as tiles, and the rest
// as lines. week.js opens and closes it.
{
  const { h, icons, face } = kit;

  // go(page) gives what a press does. A bare menu has only what works with no shared budget.
  kit.menuItems = (person, go, bare) => {
    const item = (page, name, icon, cls = '') =>
      h(`button.mn-line${cls}`, { role: 'menuitem', onclick: go(page) }, icon, h('span', name));
    const tile = (page, name, icon) =>
      h(`button.mn-tile.${page}`, { role: 'menuitem', onclick: go(page) }, h('span.mn-icon', icon), h('span', name));
    return [
      h(
        'button.mn-you',
        { role: 'menuitem', onclick: go('profile') },
        face(person),
        h('span.mn-name', h('b', person.name), h('small', 'Your profile')),
        icons.arrow(),
      ),
      h(
        '.mn-tiles',
        { role: 'none' },
        tile('plan', 'Plan', icons.calendar()),
        tile('goals', 'Goals', icons.flag()),
        !bare && [tile('limits', 'Limits', icons.limits()), tile('trends', 'Trends', icons.trends())],
      ),
      item('accounts', 'Accounts', icons.check()),
      !bare && [item('regular', 'Regular payments', icons.regular()), item('rules', 'Category rules', icons.rules())],
      person.admin && item('settings', 'Settings', icons.knobs(), '.mn-settings'),
    ];
  };
}
