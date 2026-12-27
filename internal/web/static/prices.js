'use strict';
// The page where the admin gives the key that share prices are looked up with. The key is only ever sent,
// never received, so the field starts empty every time.
{
  const { h, vars, api, words, day, yearOf, toast, explain, Failure } = kit;
  const { view, register } = budget;

  const PATH = '/api/price-key';
  const ABOUT =
    'Prices for shares and funds come from Alpha Vantage, once a day, with a free key of your own from alphavantage.co. It learns which ones you hold, never how many.';

  // What each state of the key is called and what it means. looked says when a price last came.
  const STATES = {
    working: ['Working', (looked) => looked || 'No price has come yet. They are looked up once a day.'],
    refused: ['Refused', () => 'Alpha Vantage no longer takes this key, so prices aren’t updated. Paste another one.'],
    untried: ['Not tried yet', () => 'The key is saved, but Alpha Vantage couldn’t be asked. The app tries it with the next prices.'],
    'used-up': ['No more lookups today', () => 'Alpha Vantage gives no more prices until tomorrow.'],
  };
  const REFUSED = {
    'key-refused': 'Alpha Vantage refused that key, so it wasn’t saved. Check it and paste it again.',
    'bad-request': 'That doesn’t look like a key. A key is letters and numbers.',
  };

  function sharePrices(p) {
    const body = h('div');
    let status = null;
    // Set once the form is drawn; a later answer only changes its words, so that nothing typed is lost.
    let show = null;

    async function load() {
      try {
        status = await api('GET', PATH);
      } catch (failure) {
        // A page already drawn keeps what it shows.
        if (show) return;
        body.replaceChildren(
          h(
            '.none',
            h('h3', 'This didn’t load'),
            words(failure),
            h('button.btn', { onclick: () => (bones(), load()) }, h('span', 'Try again')),
          ),
        );
        return;
      }
      if (show) return show();
      kit.swap(() => [...body.children], () => {
        show = draw();
        show();
      });
    }

    function bones() {
      body.replaceChildren(
        ...[55, 80].map((width) =>
          h('.bones', h('span', vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` }))),
        ),
      );
    }

    function draw() {
      const title = h('b', { tabindex: '-1' });
      const about = h('span.hint');
      const dot = h('i.dot');
      const state = h('.pk-state', { role: 'status' }, dot, h('span.t', title, about));
      const input = h('input', {
        type: 'password',
        name: 'key',
        id: 'price-key',
        placeholder: 'Paste it here',
        // Anything less, and a browser puts a saved password here.
        autocomplete: 'new-password',
        autocapitalize: 'off',
        spellcheck: 'false',
        maxlength: 128,
      });
      const label = h('b');
      const hint = h('span.hint', { id: 'price-key-hint' });
      input.setAttribute('aria-describedby', 'price-key-hint');
      const said = h('span', 'Save and try it');
      const go = h('button.btn.main.wide', { type: 'submit', disabled: true }, said);
      const remove = h('button.quiet.leave', { type: 'button', onclick: ask }, 'Remove the key');
      const form = h(
        'form.pk-form',
        { novalidate: true },
        h('.field.tall', h('label', { for: 'price-key' }, label), input, hint),
        go,
      );
      const typed = () => {
        const any = !!input.value.trim();
        go.disabled = !any;
        form.toggleAttribute('data-changed', any);
      };
      input.addEventListener('input', typed);
      form.addEventListener('submit', async (e) => {
        e.preventDefault();
        const key = input.value.trim();
        if (!key || go.disabled) return;
        go.disabled = true;
        input.readOnly = true;
        said.textContent = 'Trying it…';
        p.isSaving = Date.now();
        try {
          status = await api('PUT', PATH, { key });
          p.isSaving = false;
          budget.saveDone();
          input.value = '';
          changed();
          title.focus({ preventScroll: true });
        } catch (failure) {
          p.isSaving = false;
          budget.saveFailed();
          explain(new Failure(failure.code, 'key', REFUSED[failure.code] || words(failure)), form);
        }
        input.readOnly = false;
        said.textContent = 'Save and try it';
        typed();
      });
      body.replaceChildren(state, form, remove);

      return () => {
        const has = status.state !== 'none';
        state.hidden = remove.hidden = !has;
        if (has) {
          const [name, means] = STATES[status.state];
          const looked = status.looked_up;
          title.textContent = name;
          about.textContent = means(
            looked &&
              `Prices were last looked up on ${day(looked, { weekday: 'long', day: 'numeric', month: 'long', ...yearOf(looked, view.page.today) })}.`,
          );
          dot.classList.toggle('off', status.state !== 'working');
        }
        label.textContent = has ? 'Change the key' : 'Your key';
        hint.textContent = has ? 'The saved key is never shown again.' : 'Without one, everybody types their prices by hand.';
      };
    }

    // Settings and the pages that offer a ticker depend on whether there is a key.
    function changed() {
      show();
      budget.forgetHouse();
      budget.askHouse().catch(() => {});
      budget.reread();
    }

    function ask() {
      budget.ask({
        heading: 'Remove the key?',
        body: 'No more prices are looked up. What you hold keeps the price it has.',
        yes: 'Remove the key',
        no: 'Keep it',
        act: async () => {
          await api('DELETE', PATH);
          status = { state: 'none', looked_up: null };
          changed();
          toast('The key is removed.');
          p.el.querySelector('#price-key').focus({ preventScroll: true });
        },
      });
    }

    bones();
    load();
    p.again = load;
    return budget.page('Share prices', [h('p.hint.under', ABOUT), body]);
  }

  register('share-prices', sharePrices);
}
