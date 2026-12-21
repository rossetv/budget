'use strict';
// Regular payments: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h } = kit;

  budget.register('regular', () =>
    budget.screen({
      title: 'Regular payments',
      card: [
        h('.deck-head', h('b', 'Regular payments'), h('small', 'What comes round again')),
        h('.deck-fig', h('span.fig', '€0')),
      ],
      body: h('p', 'This screen is on its way.'),
    }),
  );
}
