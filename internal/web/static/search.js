'use strict';
// Search: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h } = kit;

  budget.register('search', () =>
    budget.screen({
      title: 'Search',
      card: [
        h('.deck-head', h('b', 'Search'), h('small', 'Every purchase since tracking started')),
        h('.deck-fig', h('span.fig', '€0')),
      ],
      body: [
        h(
          '.chips',
          ['Everyone', 'Eating out', 'Groceries', '€20 or more'].map((name, i) =>
            h('button.chip', { 'aria-pressed': String(!i) }, name),
          ),
        ),
        h('p', 'This screen is on its way.'),
      ],
    }),
  );
}
