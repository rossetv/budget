'use strict';
// Category rules: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h } = kit;

  budget.register('rules', () =>
    budget.screen({
      title: 'Category rules',
      card: [
        h('.deck-head', h('b', 'Category rules'), h('small', 'Which category a purchase gets')),
        h('.deck-fig', h('span.fig', '€0')),
      ],
      body: h('p', 'This screen is on its way.'),
    }),
  );
}
