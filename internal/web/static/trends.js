'use strict';
// Trends: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h } = kit;

  budget.register('trends', () =>
    budget.screen({
      title: 'Trends',
      card: [
        h('.deck-head', h('b', 'Trends'), h('small', 'Spending, period by period')),
        h('.deck-fig', h('span.fig', '€0')),
      ],
      body: h('p', 'This screen is on its way.'),
    }),
  );
}
