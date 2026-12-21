'use strict';
// Limits: a placeholder, drawn in the shared screen, until the screen itself is built.
{
  const { h, vars } = kit;
  const tap = (label, text) => h('button', { 'aria-label': label }, text);

  budget.register('limits', () =>
    budget.screen({
      title: 'Limits',
      card: [
        h('.deck-head', h('b', 'Limits'), h('small', 'What each category may take')),
        h('.deck-fig', h('span.fig', '€0')),
        h(
          '.deck-foot',
          h(
            '.segment',
            h('button', { 'aria-pressed': 'false' }, 'Each week'),
            h('button', { 'aria-pressed': 'true' }, 'Each month'),
          ),
          h('.stepper', tap('Lower the limit', '−'), h('output', '€120'), tap('Raise the limit', '+')),
        ),
      ],
      body: [
        h('.meter.caution', vars(h('i'), { '--v': '82%' }), vars(h('b'), { '--at': '68%' })),
        h('p', h('span.flag.caution', '80% used'), ' This screen is on its way.'),
      ],
    }),
  );
}
