'use strict';
// Alerts: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h } = kit;

  budget.register('alerts', () =>
    budget.screen({
      title: 'Alerts',
      card: [
        h('.deck-head', h('b', 'Alerts'), h('small', 'What this phone is told')),
        h('.deck-fig', h('span.fig', '€0')),
      ],
      body: h('p', 'This screen is on its way.'),
    }),
  );
}
