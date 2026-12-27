'use strict';
// Things kept by hand.
{
  const { h, icons, decimalsOf, writeNumber, unitsOf } = kit;

  // An amount of a thing's own currency. The tenge's cents are left out where there are none.
  const amountOf = (amount, code) => {
    const digits = decimalsOf(code);
    const shown = code === 'KZT' && amount % 100 === 0 ? 0 : digits;
    return kit.money(code, (amount / 10 ** digits).toFixed(shown), code);
  };
  // The price of one, in millionths, with no more digits than it needs.
  const priceOf = (price, code) => {
    const [, fraction = ''] = String(price / 1e6).split('.');
    return kit.money(code, (price / 1e6).toFixed(Math.max(Math.min(decimalsOf(code), 2), fraction.length)), code);
  };
  const shortDay = (date) => kit.day(date, { day: 'numeric', month: 'short', ...kit.yearOf(date, budget.view.page.today) });
  const nameOf = (id) => budget.view.page.people.find((person) => person.id === id)?.name || 'Someone';

  const drawings = {
    shares: () => icons.trends(),
    cash: () => kit.catIcon('cash'),
    other: () => icons.uncat(),
  };

  // Why there is no worth, or why it is not in the total, where a row has no room for more.
  const WHY = { 'no-price': 'No price yet', 'no-rate': 'No exchange rate', currencies: 'Not added up', 'too-large': 'Too large to add' };

  function about(asset) {
    if (asset.kind === 'cash') return amountOf(asset.amount, asset.currency);
    if (asset.kind === 'other') return `Set ${asset.mine ? 'by you ' : ''}on ${shortDay(asset.set_on)}`;
    const count = unitsOf(asset.units);
    if (asset.price === null) return `${count}, no price yet`;
    const at = `${count} at ${priceOf(asset.price, asset.currency)}`;
    if (asset.typed) return `${at}, set on ${shortDay(asset.price_day)}`;
    return asset.old ? `${at} on ${shortDay(asset.price_day)}` : at;
  }

  function sharedWith(asset) {
    if (!asset.mine) return `${nameOf(asset.owner)} shares it`;
    const ticked = asset.viewers || [];
    if (!ticked.length) return '';
    return ticked.length === 1 ? `${nameOf(ticked[0])} sees it` : `${ticked.length} people see it`;
  }

  budget.assetWords = { amountOf, priceOf, unitsOf };

  // How much the dated units of shares have grown, which only their owner is told.
  function grown(asset) {
    if (!asset.mine || asset.growth == null) return null;
    const down = asset.growth < 0;
    return h(`span.flag.acc-${down ? 'bad' : 'good'}`, `${down ? '−' : '+'}${(Math.abs(asset.growth) / 100).toFixed(1)}%`);
  }

  // currency is the one the list adds up in, which asset.worth is in.
  function assetRow(asset, currency) {
    const shared = sharedWith(asset);
    return h(
      'button.reg',
      { type: 'button', 'data-go': `asset/${asset.id}`, onclick: () => budget.push('asset', asset.id) },
      h('span.acc-tile', { 'aria-hidden': 'true' }, drawings[asset.kind]()),
      h('span.reg-text', h('span.reg-name', asset.name), h('small', about(asset))),
      h(
        'span.reg-end',
        asset.worth === null ? h('small', WHY[asset.why] || 'No figure') : h('b', kit.cash(asset.worth, currency)),
        asset.old && h('span.flag.down', 'Old price'),
        asset.rate_day && h('span.flag.down', 'Old rate'),
        asset.worth !== null && asset.why && h('span.flag.down', 'Not in the total'),
        shared && h('span.flag', shared),
        grown(asset),
      ),
    );
  }

  budget.assetRow = assetRow;

  // ---- money, as words and as typed

  const PLURALS = { EUR: 'euros', USD: 'US dollars', GBP: 'pounds', KZT: 'tenge' };
  const inWords = (code) => PLURALS[code] || kit.currencyName(code);
  const optionName = (code) =>
    ({ EUR: 'Euros', USD: 'US dollars', GBP: 'Pounds', KZT: 'Tenge' })[code] ||
    new Intl.DisplayNames(['en-IE'], { type: 'currency' }).of(code);

  // A field for a number. value() is null while it holds none, which is said once the person has left it.
  function numberField(label, { name, digits, value, hint }) {
    const input = h('input', {
      type: 'text',
      name,
      inputmode: digits ? 'decimal' : 'numeric',
      autocomplete: 'off',
      placeholder: name === 'price' ? writeNumber(0, 2, { least: 2 }) : '0',
      value: value == null ? '' : writeNumber(value / 10 ** digits, digits),
    });
    const el = kit.field(label, input, hint);
    const read = () => kit.parseAmount(input.value, digits);
    input.addEventListener('change', () => {
      if (input.value.trim() && read() === null) wrong(input, `Enter a number, such as ${writeNumber(1234.5, 2)}.`);
    });
    return { el, input, value: read };
  }

  function wrong(input, said) {
    const holder = input.closest('.field');
    holder.querySelector('.wrong')?.remove();
    holder.append(h('small.wrong', { role: 'alert' }, said));
    input.classList.add('bad');
  }
  function right(input) {
    input.closest('.field').querySelector('.wrong')?.remove();
    input.classList.remove('bad');
  }
  const FIELDS = {
    name: 'Enter a name of up to 60 characters.',
    units: 'Enter how many you have, more than zero.',
    price: 'Enter a price more than zero.',
    amount: 'That amount can’t be kept. Check it.',
    currency: 'There’s no exchange rate for that currency yet. Choose another.',
  };
  // Says a refusal under the field at fault, else under the one that was being saved, else at the bottom.
  function refused(failure, within, at, again) {
    const said = (failure.code === 'bad-request' && FIELDS[failure.field]) || kit.words(failure);
    const named = failure.field && within.querySelector(`[name="${failure.field}"]`);
    const input = named || at;
    if (!input) return kit.toast(`Not saved. ${said}`);
    wrong(input, named ? said : `Not saved. ${said}`);
    // Pulled back each time it is left, a field could not be left at all while the connection is down.
    if (!again) kit.shake(input);
  }

  const keyHint = () =>
    budget.me().admin
      ? 'With a price key in Settings, the app does it each day.'
      : `${budget.admin().name} can add a price key, and the app then does it each day.`;
  const bones = () => [70, 52].map((width) => h('.bones', h('span', kit.vars(h('i.bone'), { display: 'block', height: '15px', width: `${width}%` }))));

  // ---- adding one

  // The part for a share found by its ticker.
  function tickerPart(changed, byHand) {
    let found = null;
    let quote = null;
    let asked = 0;
    let looking = false;
    const ticker = h('input', {
      type: 'text',
      name: 'symbol',
      autocomplete: 'off',
      autocapitalize: 'characters',
      spellcheck: 'false',
      enterkeyhint: 'search',
      placeholder: 'Ticker, such as EXBF',
    });
    const go = h('button.btn.wide', { type: 'button' }, h('span', 'Search'));
    const results = h('.acc-results', { 'aria-live': 'polite' });
    const ownPrice = () => h('button.quiet.acc-link', { type: 'button', onclick: byHand }, 'Not there? Type its price yourself');
    const which = kit.field('Which one', ticker);
    which.append(go);
    const search = h('div', which, results, ownPrice());
    const picked = h('div', { hidden: true });
    const count = numberField('How many you have', { name: 'units', digits: 8, hint: 'Parts of one are fine, such as ' + writeNumber(3.25, 2) + '.' });
    count.el.hidden = true;
    const el = h('div', search, picked, count.el);

    const what = (one) => `${one.symbol.split('.')[0]} · ${one.exchange}, in ${inWords(one.currency === 'GBX' ? 'GBP' : one.currency)}`;

    async function look() {
      const q = ticker.value.trim();
      if (!q) return ticker.focus();
      const mine = ++asked;
      go.disabled = true;
      results.replaceChildren(...bones());
      try {
        const listings = await kit.api('GET', `/api/tickers?q=${encodeURIComponent(q)}`);
        if (mine !== asked) return;
        results.replaceChildren(
          ...(listings.length
            ? listings.map((one) =>
                h('button.row', { type: 'button', onclick: () => pick(one) }, h('span.t', h('b', one.name), h('span.hint', what(one))), kit.icons.arrow()),
              )
            : [h('p.hint', 'Nothing was found by that ticker. Check it and search again.')]),
        );
      } catch (failure) {
        if (mine === asked) results.replaceChildren(h('p.hint', { role: 'alert' }, kit.words(failure)));
      }
      go.disabled = false;
    }
    go.addEventListener('click', look);
    ticker.addEventListener('keydown', (e) => {
      if (e.key !== 'Enter') return;
      e.preventDefault();
      look();
    });

    async function pick(one) {
      const mine = ++asked;
      found = one;
      quote = null;
      looking = true;
      const price = h('p.hint', { 'aria-live': 'polite' }, 'Looking up its price…');
      const change = h('button.btn', { type: 'button', onclick: unpick }, h('span', 'Change'));
      picked.replaceChildren(h('.acc-picked', h('span.t', h('b', one.name), h('span.hint', what(one))), change), price);
      search.hidden = true;
      picked.hidden = false;
      count.el.hidden = false;
      count.input.focus();
      try {
        const answer = await kit.api('GET', `/api/tickers/price?symbol=${encodeURIComponent(one.symbol)}`);
        if (mine !== asked) return;
        looking = false;
        quote = answer;
        price.textContent = `${priceOf(quote.price, quote.currency)} a unit at the close of ${shortDay(quote.day)}.`;
      } catch (failure) {
        if (mine !== asked) return;
        looking = false;
        // Without a price now it can still be kept, and the daily look prices it; not one the source does not know.
        if (failure.code === 'unknown-ticker') {
          found = null;
          count.el.hidden = true;
          price.textContent = 'There’s no price for this one. Choose another, or type its price yourself.';
          picked.append(ownPrice());
        } else price.textContent = `${kit.words(failure)} You can still add it: its price comes with a daily look.`;
      }
      changed();
    }
    function unpick() {
      asked++;
      found = quote = null;
      looking = false;
      picked.hidden = count.el.hidden = true;
      search.hidden = false;
      go.disabled = false;
      ticker.focus();
      changed();
    }

    return {
      el,
      // A pick with its price still on the way is not ready.
      body() {
        const units = count.value();
        if (!found || !units || looking) return null;
        return {
          kind: 'shares',
          name: [...found.name].slice(0, 60).join(''),
          symbol: found.symbol,
          exchange: [...found.exchange].slice(0, 100).join(''),
          currency: quote?.currency || (found.currency === 'GBX' ? 'GBP' : found.currency),
          units,
        };
      },
      worth() {
        const units = count.value();
        if (!quote || !units) return '';
        return `Worth ${amountOf(Math.round((units / 1e8) * (quote.price / 1e6) * 10 ** decimalsOf(quote.currency)), quote.currency)} at that price`;
      },
    };
  }

  const nameInput = (placeholder) => h('input', { type: 'text', name: 'name', maxlength: 60, autocomplete: 'off', placeholder });

  // The part for a share with a price the person types.
  function typedPart(currency, on, back) {
    const name = nameInput('A name you’ll know it by');
    const price = numberField(`Price of one, in ${inWords(currency)}`, {
      name: 'price',
      digits: 6,
      hint: on ? 'You update it yourself.' : `You update it yourself. ${keyHint()}`,
    });
    const count = numberField('How many you have', { name: 'units', digits: 8 });
    const el = h(
      'div',
      kit.field('Which one', name),
      price.el,
      count.el,
      on && h('button.quiet.acc-link', { type: 'button', onclick: back }, 'Search by ticker instead'),
    );
    return {
      el,
      body() {
        const [units, each] = [count.value(), price.value()];
        return name.value.trim() && units && each ? { kind: 'shares', name: name.value.trim(), currency, units, price: each } : null;
      },
      worth() {
        const [units, each] = [count.value(), price.value()];
        return units && each ? `Worth ${amountOf(Math.round((units / 1e8) * (each / 1e6) * 10 ** decimalsOf(currency)), currency)}` : '';
      },
    };
  }

  // rated is what the server says has a rate. The first four are offered even before any rate is kept.
  function cashPart(currency, rated, changed) {
    const codes = [...new Set([...Object.keys(PLURALS), ...rated])].filter((code) => /^[A-Z]{3}$/.test(code));
    const chosen = codes.includes(currency) ? currency : 'EUR';
    const list = kit.select({ name: 'currency' }, codes.map((code) => [code, optionName(code)]), chosen);
    const select = list.querySelector('select');
    const holder = h('div');
    let amount;
    const draw = () => {
      const typed = amount?.input.value || '';
      amount = numberField('How much', { name: 'amount', digits: decimalsOf(select.value) });
      amount.input.value = typed;
      holder.replaceChildren(amount.el);
      changed();
    };
    select.addEventListener('change', draw);
    draw();
    return {
      el: h('div', kit.field('Currency', list), holder),
      body() {
        const value = amount.value();
        return value ? { kind: 'cash', name: `Cash, ${inWords(select.value)}`, currency: select.value, amount: value } : null;
      },
      worth: () => '',
    };
  }

  function otherPart(currency) {
    const name = nameInput('A car, gold, a loan to a friend');
    const amount = numberField(`What it’s worth, in ${inWords(currency)}`, {
      name: 'amount',
      digits: decimalsOf(currency),
      hint: 'Nothing looks this up: it stays as you set it, with the day you did.',
    });
    return {
      el: h('div', kit.field('What it is', name), amount.el),
      body() {
        const value = amount.value();
        return name.value.trim() && value ? { kind: 'other', name: name.value.trim(), currency, amount: value } : null;
      },
      worth: () => '',
    };
  }

  budget.register('add-asset', (p) => {
    let kind = 'shares';
    let parts = null;
    let typed = false;
    let busy = false;
    const holder = h('div', bones());
    const total = h('p.acc-worth', { 'aria-live': 'polite' });
    const label = h('span', 'Add it');
    const act = h('button.btn.main.wide', { disabled: true }, label);
    const current = () => parts && (kind === 'shares' ? parts[typed ? 'typed' : 'ticker'] : parts[kind]);
    const say = () => {
      const part = current();
      total.textContent = part?.worth() || '';
      act.disabled = busy || !part?.body();
    };
    const draw = () => {
      if (!parts) return;
      holder.replaceChildren(current().el);
      say();
    };
    const seg = budget.segments(
      'asset-kind',
      [['shares', 'Shares'], ['cash', 'Cash'], ['other', 'Other']],
      kind,
      (value) => {
        kind = value;
        draw();
      },
      'What kind of thing',
      true,
    );
    seg.classList.add('acc-seg');
    const form = h('form', { novalidate: true }, seg, holder, total, act);
    form.addEventListener('input', () => {
      form.dataset.changed = '';
      say();
    });
    form.addEventListener('change', say);
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const body = current()?.body();
      if (!body || busy) return;
      busy = true;
      p.isSaving = Date.now();
      say();
      try {
        await kit.api('POST', '/api/assets', body);
      } catch (failure) {
        busy = p.isSaving = false;
        budget.saveFailed();
        say();
        return refused(failure, form);
      }
      p.isSaving = false;
      delete form.dataset.changed;
      budget.reread();
      if (budget.stack.at(-1) === p) budget.leave();
    });

    async function load() {
      let page;
      let rated;
      try {
        [page, rated] = await Promise.all([kit.api('GET', '/api/accounts'), kit.api('GET', '/api/currencies')]);
      } catch (failure) {
        holder.replaceChildren(kit.didNotLoad(failure, load));
        return;
      }
      const currency = page.currency.code || 'EUR';
      const on = page.prices === 'on';
      typed = !on;
      const swap = (value) => () => {
        typed = value;
        draw();
      };
      parts = {
        ticker: on ? tickerPart(say, swap(true)) : null,
        typed: typedPart(currency, on, swap(false)),
        cash: cashPart(currency, rated, say),
        other: otherPart(currency),
      };
      kit.swap(() => [...form.children, ...holder.children], draw);
    }
    load();
    return budget.page('Add something you own', form);
  });

  // ---- one of them

  // What the card says under the figure.
  function cardLine(asset, on) {
    const parts = [];
    if (asset.kind === 'shares') {
      const count = unitsOf(asset.units);
      if (asset.price === null) {
        parts.push(`${count}. No price yet`);
        parts.push(on ? 'it comes with a daily look' : 'nothing looks it up without a price key');
        return `${parts.join(': ')}.`;
      }
      const ago = kit.daysBetween(asset.price_day, budget.view.page.today);
      const when = asset.typed
        ? `${asset.mine ? 'your' : 'the'} price of ${shortDay(asset.price_day)}`
        : ago < 7
          ? `${kit.weekday(asset.price_day)}’s close`
          : `the close of ${shortDay(asset.price_day)}`;
      parts.push(`${count} at ${priceOf(asset.price, asset.currency)}, ${when}`);
      if (asset.old) parts.push('That price is old');
      if (!asset.typed && !on) parts.push('It isn’t looked up without a price key');
    } else if (asset.kind === 'cash') parts.push(amountOf(asset.amount, asset.currency));
    else parts.push(`The figure ${asset.mine ? 'you ' : ''}set on ${shortDay(asset.set_on)}`);
    if (asset.rate_day) parts.push(`Worked out at the rate of ${shortDay(asset.rate_day)}, which is old`);
    if (asset.why === 'no-rate') parts.push('There’s no exchange rate for it yet, so it isn’t in the total');
    if (asset.why === 'too-large') parts.push('It’s too large to add to the total');
    return parts.length > 1 ? `${parts.join('. ')}.` : parts[0];
  }

  budget.register('asset', (p) => {
    const title = h('span');
    const what = h('small', ' ');
    const figure = h('span.fig', ' ');
    const line = h('p', ' ');
    const body = h('div', bones());
    const holding = budget.holding(p);
    let asset = null;
    let currency = null;
    let on = false;
    let controls = null;
    let reading = 0;
    let saving = Promise.resolve();

    function card() {
      title.textContent = asset.name;
      what.textContent = asset.symbol
        ? `${asset.symbol.split('.')[0]} · ${asset.exchange || 'listed'}, in ${inWords(asset.currency)}`
        : 'Kept by hand';
      const worth = asset.worth === null ? WHY[asset.why] || 'No figure' : kit.cash(asset.worth, currency);
      figure.textContent = worth;
      figure.className = `fig${worth.length > 11 ? ' acc-longer' : worth.length > 8 ? ' acc-long' : ''}`;
      line.textContent = cardLine(asset, on);
    }

    const moved = () => asset?.kind === 'shares' && !!holding.own()?.moves.length;

    // What the server is sent for a change: the whole thing, with the field that changed.
    const input = (thing) => ({
      kind: thing.kind,
      name: thing.name,
      symbol: thing.symbol,
      exchange: thing.exchange,
      currency: thing.currency,
      // With purchases or sales, 0 keeps the count: the units held change through those.
      units: moved() ? 0 : thing.units,
      price: thing.typed ? thing.price : 0,
      amount: thing.amount,
    });

    // instead is what else changes when the field takes the place of a looked-up price.
    function changing(label, key, digits, hint, least, instead) {
      const typedIn = asset.currency;
      const field = numberField(label, { name: key, digits, value: instead ? null : asset[key], hint });
      // Built on the thing as it is now, as another device may have changed it since the page was drawn.
      async function send(value) {
        const now = (await kit.api('GET', '/api/accounts')).assets.find((one) => one.id === p.id);
        if (!now?.mine) throw new kit.Failure('not-found');
        // Money typed for another currency, or over a price that is now looked up, is not what was meant.
        if (now.currency !== typedIn || (key === 'price' && now.symbol && !instead)) throw new kit.Failure('changed');
        await kit.api('PUT', `/api/assets/${p.id}`, { ...input(now), ...instead, [key]: value });
      }
      let failed = false;
      function save() {
        const value = field.value();
        if (value === null) return wrong(field.input, `Enter a number, such as ${writeNumber(1234.5, 2)}.`);
        if (value < least) return wrong(field.input, FIELDS[key]);
        const again = failed;
        // Cleared before the send, so the blur that follows a change does not send it twice.
        failed = false;
        saving = saving.then(async () => {
          if (!instead && value === asset?.[key]) return right(field.input);
          try {
            await send(value);
          } catch (failure) {
            if (failure.code !== 'changed') {
              failed = true;
              return refused(failure, body, field.input, again);
            }
            // The page is drawn again, so nothing under the field would stay.
            kit.toast(`Not saved. ${kit.words(failure)}`);
            return budget.reread();
          }
          if (asset) asset[key] = value;
          right(field.input);
          kit.toast('Saved', true);
          await budget.reread().catch(() => {});
        });
      }
      field.input.addEventListener('change', save);
      // A field typed back to what it held fires no change, so leaving it tries a failed save again.
      field.input.addEventListener('blur', () => failed && save());
      // A newer figure is put in only where nobody is typing.
      field.refresh = () => {
        if (document.activeElement !== field.input && !field.input.classList.contains('bad'))
          field.input.value = writeNumber(asset[key] / 10 ** digits, digits);
      };
      return field;
    }

    const seenBy = () =>
      asset.viewers.length ? kit.both(['You', ...asset.viewers.map(nameOf)]) : 'Only you';

    function whoSees(thing) {
      const { me, people } = budget.view.page;
      return {
        heading: 'Who sees it',
        back: thing.name,
        owner: thing.owner,
        people,
        ticked: thing.viewers,
        read: async () => (await kit.api('GET', '/api/accounts')).assets.find((one) => one.id === thing.id),
        of: whoSees,
        lead: (ticked) =>
          ticked.length
            ? 'They see what it is and what it’s worth.'
            : people.length > 1
              ? 'Only you. Nobody else can tell it exists.'
              : 'Only you see it.',
        note: (person, ticked) => (person.id === me ? 'It’s yours' : ticked ? 'Sees what it’s worth' : 'Doesn’t see it'),
        below: () => null,
        save: async (ticked, was) => {
          await kit.api('PUT', `/api/assets/${thing.id}/viewers`, { people: ticked, was });
          if (asset) asset.viewers = ticked;
          budget.reread();
        },
      };
    }

    function remove() {
      budget.ask({
        heading: `Remove ${asset.name}?`,
        body: `It leaves your total, and the lists of anyone you share it with.${asset.kind === 'shares' ? ' Its purchases and sales go too.' : ''}`,
        yes: 'Remove it',
        no: 'Keep it',
        act: async () => {
          await kit.api('DELETE', `/api/assets/${asset.id}`);
          p.again = null;
          budget.reread();
          setTimeout(() => budget.stack.at(-1) === p && budget.leave(), 420);
        },
      });
    }

    // A looked-up price that does not come.
    const stuck = () => asset.kind === 'shares' && !asset.typed && (!on || asset.old || asset.price === null);
    // The fields are built anew only when one of these changes.
    const shape = () => [asset.mine, asset.kind, asset.typed, asset.currency, stuck()].join();

    function build() {
      const history = asset.kind === 'shares' ? holding.el : null;
      if (!asset.mine) {
        const owner = nameOf(asset.owner);
        controls = { shape: shape(), refresh: () => {} };
        body.replaceChildren(...[history, h('p.hint', `${owner} shares it with you. Only ${owner} can change it.`)].filter(Boolean));
        return;
      }
      const fields = [];
      const spend = 'Change it when you buy, sell or spend.';
      let byHand = null;
      if (asset.kind === 'shares') {
        const price = (instead) =>
          changing(`Price of one, in ${inWords(asset.currency)}`, 'price', 6, on ? 'You update it yourself.' : `You update it yourself. ${keyHint()}`, 1, instead);
        if (asset.typed) fields.push(price());
        else if (stuck()) {
          const take = () => {
            const field = price({ symbol: '' });
            byHand.replaceWith(field.el);
            field.input.focus();
          };
          const ask = () =>
            budget.ask({
              heading: 'Price it by hand?',
              body: 'Its price chart goes, and it can’t go back to its ticker.',
              yes: 'Price it by hand',
              no: 'Keep the ticker',
              // The sheet puts the focus back as it shuts, so the field takes it afterwards.
              act: async () => void setTimeout(take, 420),
            });
          const onclick = () => (moved() ? ask() : take());
          byHand = h('button.quiet.acc-link', { type: 'button', onclick }, 'Type its price yourself');
        }
      } else {
        const label = asset.kind === 'cash' ? `How much, in ${inWords(asset.currency)}` : `What it’s worth, in ${inWords(asset.currency)}`;
        fields.push(changing(label, 'amount', decimalsOf(asset.currency), spend, 0));
      }
      const kept = h('p.hint');
      const faces = h('span.acc-faces', { 'aria-hidden': 'true' });
      const hint = h('span.hint');
      const who = h(
        'button.row',
        { type: 'button', 'data-go': 'sees/', onclick: () => budget.whoSees(whoSees(asset)) },
        faces,
        h('span.t', h('b', 'Who sees it'), hint),
        kit.icons.arrow(),
      );
      controls = {
        shape: shape(),
        refresh() {
          for (const field of fields) field.refresh();
          kept.hidden = !moved();
          kept.textContent = `As it has purchases or sales, its ${asset.symbol ? 'ticker and currency' : 'currency'} can’t be changed.`;
          const people = budget.view.page.people;
          faces.replaceChildren(...[asset.owner, ...asset.viewers].map((id) => kit.face(people.find((one) => one.id === id) || { name: '?', colour: 0 })));
          hint.textContent = seenBy();
        },
      };
      const typing = [...fields.map((field) => field.el), ...(byHand ? [h('div', byHand)] : [])];
      body.replaceChildren(
        // A price typed by hand is what its owner comes to change, so it stays on top.
        ...(history && !asset.typed ? [history, ...typing] : [...typing, history].filter(Boolean)),
        ...(history ? [kept] : []),
        h('div', who),
        h('button.acc-remove', { type: 'button', onclick: remove }, 'Remove it'),
      );
    }

    async function load() {
      const mine = ++reading;
      let page;
      try {
        page = await kit.api('GET', '/api/accounts');
      } catch (failure) {
        // A page already drawn stays as it is.
        if (mine === reading && !asset) body.replaceChildren(kit.didNotLoad(failure, load));
        return;
      }
      if (mine !== reading) return;
      const found = page.assets.find((one) => one.id === p.id);
      // Read before anything is drawn, so that the page arrives in one piece.
      let history = null;
      let without = null;
      if (found?.kind === 'shares') {
        try {
          history = await kit.api('GET', `/api/assets/${p.id}`);
        } catch (failure) {
          without = failure;
        }
        if (mine !== reading) return;
      }
      const first = !asset;
      // With nothing to show a figure of, there is no card.
      screen.querySelector('.deck-card').hidden = !found;
      // Nor, on a computer, the column the card stands in.
      screen.style.gridTemplateColumns = found ? '' : '0 1fr';
      if (!found) {
        // A question still open names it too.
        if (asset) budget.shut();
        asset = controls = null;
        holding.foot.hidden = true;
        title.textContent = 'Kept by hand';
        figure.textContent = line.textContent = what.textContent = ' ';
        body.replaceChildren(h('.none', h('h3', 'This is no longer here'), 'It was removed, or isn’t shared with you any more.'));
        return;
      }
      const fill = () => {
        asset = found;
        currency = page.currency;
        on = page.prices === 'on';
        card();
        if (asset.kind === 'shares') screen.classList.add('sh');
        if (history) holding.draw(history);
        else if (without) holding.failed(without, load);
        if (controls?.shape !== shape()) build();
        controls.refresh();
      };
      if (!first) return fill();
      // The card's figures stand empty until now: left out of the first count, they fade in.
      const parts = () => [body.parentElement, ...body.children, ...holding.foot.children, ...(asset ? [what, figure, line] : [])];
      kit.swap(parts, fill, screen.querySelector('.deck-card'));
    }
    p.again = load;
    load();
    const screen = budget.screen({
      title,
      card: [h('.deck-head', h('b', 'Worth'), what), h('.deck-fig', figure, line), holding.foot],
      body,
    });
    // A long name is cut short in the heading, not let out of it.
    screen.classList.add('acc-page');
    return screen;
  });
}
