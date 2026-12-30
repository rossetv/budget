// Category rules: what a rule keeps, what is kept of a change not saved, and what a slow or late answer may do.

export default async function rules(helpers) {
  await savingAndWaiting(helpers);
  await listAndPreview(helpers);
}

async function savingAndWaiting({
  withState, check, open, finished, expect, tap, type, pause, quoted, fromMenu, ask, asJson,
}) {
  const narrow = { width: 360, height: 640 };
  const rules = async (page) => (await asJson(page, '/api/rules')).rules;
  const shown = `[...top_().querySelectorAll('.rl-rules .rl-open .t > b')].map((b) => b.textContent).join()`;
  const press = (page, selector) => page.run(`top_().querySelector(${quoted(selector)}).click()`);
  const nameField = '.rl-rule.open input[type=text]';
  const value = (page, selector) => page.run(`top_().querySelector(${quoted(selector)}).value`);

  async function onRules(dev, count = 3, size = narrow) {
    const page = await open(dev.address, size);
    await fromMenu(page, 'Category rules', 'Category rules');
    await page.until(`!!top_().querySelector('.rl-host .rl-form') && top_().querySelectorAll('.rl-rule').length === ${count}`, 'the rules');
    await page.settled();
    return page;
  }
  async function openRule(page, at) {
    await page.run(`top_().querySelectorAll('.rl-open')[${at}].click()`);
    await page.until(`!!top_().querySelectorAll('.rl-rule')[${at}].querySelector('input') && !top_().querySelector('.rl-fold.folding')`, 'the rule to open');
  }
  const save = (page) => press(page, '.rl-rule.open button[type=submit]');
  const shut = (page) => page.until(`!top_().querySelector('.rl-rule.open') && !top_().querySelector('.rl-fold')`, 'the row to shut');

  // Holds the first answer to this method and address until release() lets it through, as a slow connection would.
  const hold = (page, method, path) =>
    page.run(`(() => {
      const real = window.fetch;
      let held = false;
      window.fetch = async (url, init) => {
        const answer = await real(url, init);
        if (!held && init?.method === ${quoted(method)} && String(url).replace(/\\d+$/, '') === ${quoted(path)}) {
          held = true;
          await new Promise((go) => (window.release_ = go));
        }
        return answer;
      };
    })()`);
  const held = (page) => page.until(`!!window.release_`, 'the answer to be held');
  const release = (page) => page.run(`window.release_()`);

  // Holds the next save and then fails it, with nothing reaching the server.
  const failing = (page, method) =>
    page.run(`(() => {
      const real = window.fetch;
      window.fetch = async (url, init) => {
        if (init?.method !== ${quoted(method)} || String(url).endsWith('preview')) return real(url, init);
        await new Promise((go) => (window.release_ = go));
        return new Response('{}', { status: 500 });
      };
    })()`);
  const notSaved = (page) => page.until(`/^Not saved/.test(document.getElementById('toast').textContent)`, 'the word that it was not saved');

  await withState('rules', 'alex', async (dev) => {
    await check('rules leave the focus where the person has gone when a save fails', async () => {
      const page = await onRules(dev);
      await failing(page, 'POST');
      await type(page, '.rl-host input[type=text]', 'pier');
      await page.run(`(() => {
        const list = top_().querySelector('.rl-host select');
        list.value = list.options[1].value;
        list.dispatchEvent(new Event('change', { bubbles: true }));
        const button = top_().querySelector('.rl-host button[type=submit]');
        button.focus();
        button.click();
      })()`);
      await held(page);
      await openRule(page, 0);
      await page.run(`top_().querySelector(${quoted(nameField)}).focus()`);
      await release(page);
      await notSaved(page);
      expect(await page.run(`document.activeElement === top_().querySelector(${quoted(nameField)})`), 'the focus was taken from the field being typed in');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules give the focus back to the field a failed save was sent from', async () => {
      const page = await onRules(dev);
      await failing(page, 'PUT');
      await openRule(page, 0);
      // As Enter in the field sends it.
      await page.run(`(() => {
        const input = top_().querySelector(${quoted(nameField)});
        input.focus();
        input.form.requestSubmit();
      })()`);
      await held(page);
      await page.until(`document.activeElement === document.body`, 'the form to give up the focus');
      await release(page);
      await notSaved(page);
      expect(await page.run(`document.activeElement === top_().querySelector(${quoted(nameField)})`), 'the focus did not come back to the name');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules that take past purchases are not changed by being saved as they stand', async () => {
      const page = await onRules(dev);
      const [first] = await rules(page);
      const { contains, band, amount, category } = first;
      expect((await ask(page, 'PUT', `/api/rules/${first.id}`, { contains, band, amount, currency: 'EUR', category, past: true }))[0] === 200, 'the rule was not set up');
      const before = JSON.stringify(await rules(page));
      const again = await onRules(dev);
      await openRule(again, 0);
      await save(again);
      await shut(again);
      expect(JSON.stringify(await rules(again)) === before, `the rules went from ${before} to ${JSON.stringify(await rules(again))}`);
      await finished(again);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules take no more typing while one is being saved, and say it is', async () => {
      const page = await onRules(dev);
      await hold(page, 'PUT', '/api/rules/');
      await openRule(page, 0);
      await type(page, nameField, 'cafes');
      await save(page);
      await held(page);
      const [inert, label] = await page.run(`[top_().querySelector('.rl-rule.open form').inert, top_().querySelector('.rl-rule.open button[type=submit]').textContent.trim()]`);
      expect(inert && label === 'Saving…', `the form is ${inert ? '' : 'not '}inert and its button reads ${label}`);
      await release(page);
      await shut(page);
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules with two saves out stay until both are answered', async () => {
      const page = await onRules(dev);
      await page.run(`(() => {
        const real = window.fetch;
        window.held_ = [];
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          if (init?.method === 'PUT') await new Promise((go) => window.held_.push(go));
          return answer;
        };
      })()`);
      for (const [at, name] of [[0, 'cafes'], [1, 'fuels']]) {
        await openRule(page, at);
        await type(page, nameField, name);
        await save(page);
        await page.until(`window.held_.length === ${at + 1}`, 'the answer to be held');
      }
      await page.run(`window.held_[0]()`);
      await page.until(`document.getElementById('toast').textContent.includes('Rule saved')`, 'the first save');
      await press(page, 'button.backto');
      await pause(600);
      expect(!(await page.run(`!!byText_('button', 'Keep editing', document)`)), 'asked to discard what was being saved');
      expect((await page.run(`heading_()`)) === 'Category rules', 'the page closed with a save out');
      await page.run(`window.held_[1]()`);
      await shut(page);
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules opened again during their save take no typing until the answer', async () => {
      const page = await onRules(dev);
      await hold(page, 'PUT', '/api/rules/');
      await openRule(page, 0);
      await type(page, nameField, 'cafes');
      await save(page);
      await held(page);
      await press(page, '.rl-rule:first-child .rl-open');
      await shut(page);
      await openRule(page, 0);
      const [inert, label, name] = await page.run(`[top_().querySelector('.rl-rule.open form').inert, top_().querySelector('.rl-rule.open button[type=submit]').textContent.trim(), top_().querySelector(${quoted(nameField)}).value]`);
      expect(inert && label === 'Saving…' && name === 'cafes', `the form is ${inert ? '' : 'not '}inert, its button reads ${label} and its name ${name}`);
      await release(page);
      await shut(page);
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules keep what was typed when Escape is pressed during a save that then fails', async () => {
      const page = await onRules(dev);
      await failing(page, 'PUT');
      await openRule(page, 0);
      await type(page, nameField, 'cafes');
      await save(page);
      await page.until(`!!window.release_`, 'the answer to be held');
      await page.run(`top_().querySelector('.rl-rule.open .rl-open').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))`);
      await release(page);
      await notSaved(page).catch(() => {});
      await page.until(`top_().querySelector('.rl-rule.open form')?.inert === false`, 'the fields to be given back');
      expect((await value(page, nameField)) === 'cafes', `the name reads ${await value(page, nameField)}`);
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules keep what was typed in one while another is open, and ask before leaving it', async () => {
      const page = await onRules(dev);
      const asked = () => page.run(`!!byText_('button', 'Keep editing', document)`);
      await openRule(page, 0);
      await type(page, nameField, 'cafes');
      await openRule(page, 1);
      await press(page, 'button.backto');
      await page.settled();
      expect(await asked(), 'the page closed, and what was typed went with it');
      await tap(page, 'button', 'Keep editing', 'document');
      await openRule(page, 0);
      expect((await value(page, nameField)) === 'cafes', `the name reads ${await value(page, nameField)}`);
      await press(page, '.rl-rule.open .cancel');
      await shut(page);
      await press(page, 'button.backto');
      await page.until(`heading_() !== 'Category rules'`, 'the page to close with nothing to lose');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules say that a save was refused though its row has been closed', async () => {
      const page = await onRules(dev);
      await hold(page, 'PUT', '/api/rules/');
      await openRule(page, 2);
      // Saved before the preview can refuse it, so that the refusal is the save's.
      await page.run(`(() => {
        const input = top_().querySelector(${quoted(nameField)});
        input.value = 'cafe';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        top_().querySelector('.rl-rule.open button[type=submit]').click();
      })()`);
      await held(page);
      await openRule(page, 0);
      await release(page);
      await page.until(`/^Not saved\\..*already takes/.test(document.getElementById('toast').textContent)`, 'the word that it was not saved');
      await finished(page, ['status of 400']);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules move without a glide while one is open', async () => {
      const page = await onRules(dev);
      await openRule(page, 0);
      // Its past purchases are asked for a moment after it opens, and their unfolding would count as a glide.
      await page.until(`!!top_().querySelector('.rl-fold .rl-hit') && !top_().querySelector('.rl-fold.folding')`, 'its past purchases');
      await page.run(`(() => {
        window.glided_ = 0;
        const real = Element.prototype.animate;
        Element.prototype.animate = function (...args) {
          if (this.closest('.rl')) window.glided_++;
          return real.apply(this, args);
        };
      })()`);
      await press(page, '.rl-rule:nth-child(2) [data-go^="rules-move"][data-go$="/1"]');
      await page.until(`${shown} === '“cafe”,“deli”,“fuel”'`, 'the rule moved');
      await pause(100);
      expect((await page.run(`window.glided_`)) === 0, 'the rows glided past the open rule');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules keep the focus on a rule moved by keyboard to an end', async () => {
      const page = await onRules(dev);
      for (const [from, by, then] of [[1, -1, '“fuel”,“cafe”,“deli”'], [1, 1, '“fuel”,“deli”,“cafe”']]) {
        const go = await page.run(`(() => {
          const row = top_().querySelectorAll('.rl-rule')[${from}];
          const button = row.querySelector('[data-go^="rules-move"][data-go$="/${by}"]');
          button.focus();
          button.click();
          return row.querySelector('.rl-open').dataset.go;
        })()`);
        await page.until(`${shown} === ${quoted(then)}`, 'the rule moved');
        const has = await page.run(`document.activeElement.dataset.go || document.activeElement.tagName`);
        expect(has === go, `the focus is on ${has}, not on ${go}`);
      }
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules do not let an older answer draw over a newer one', async () => {
      const page = await onRules(dev);
      await hold(page, 'PUT', '/api/rules/order');
      await press(page, '.rl-rule:nth-child(3) [data-go$="/-1"]');
      await held(page);
      await press(page, '.rl-rule:nth-child(1) [data-go^="rules-move"][data-go$="/1"]');
      await page.until(`${shown} === '“fuel”,“cafe”,“deli”'`, 'the second move');
      await release(page);
      await page.settled();
      await pause(300);
      expect((await rules(page)).map((r) => r.contains).join() === 'fuel,cafe,deli', 'the server has another order');
      expect((await page.run(shown)) === '“fuel”,“cafe”,“deli”', `the older answer was drawn: ${await page.run(shown)}`);
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules with none show the shops paid most often, which fill the form when pressed', async () => {
      const first = await onRules(dev);
      for (const rule of await rules(first)) await ask(first, 'DELETE', `/api/rules/${rule.id}`);
      const page = await onRules(dev, 0);
      await page.until(`!!top_().querySelector('.rl-shop button')`, 'the shops');
      const shop = await page.run(`top_().querySelector('.rl-shop .t > b').textContent`);
      // A shop pressed from further down the page, where the form is out of sight.
      await page.run(`top_().scrollTop = top_().scrollHeight`);
      await press(page, '.rl-shop button');
      expect((await value(page, '.rl-host input[type=text]')) === shop, `the name reads ${await value(page, '.rl-host input[type=text]')}, not ${shop}`);
      const [top, under] = await page.run(`[top_().querySelector('.rl-host input').getBoundingClientRect().top, top_().querySelector('.lead').getBoundingClientRect().bottom]`);
      expect(top >= under, `the name stands at ${top}, under the header that ends at ${under}`);
      await page.until(`top_().querySelectorAll('.rl > .rl-hits .rl-hit').length > 0`, 'the purchases it matches');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('rules unfold the past purchases that arrive late, and keep the row where it was pressed', async () => {
      for (const midway of [true, false]) {
        const page = await onRules(dev, 3, { width: 390, height: 844 });
        await hold(page, 'POST', '/api/rules/preview');
        // Ten times slower, so that a frame's step is small however busy the machine is.
        await page.send('Animation.enable');
        await page.send('Animation.setPlaybackRate', { playbackRate: 0.1 });
        await page.run(`(() => {
          const screen = top_();
          const row = screen.querySelectorAll('.rl-open')[1];
          screen.scrollTop += row.getBoundingClientRect().top - 620;
          const seen = (window.seen_ = []);
          const look = () => {
            seen.push([row.getBoundingClientRect().top, row.closest('li').querySelector('.rl-fold')?.getBoundingClientRect().height || 0]);
            requestAnimationFrame(look);
          };
          row.click();
          look();
        })()`);
        await held(page);
        // Midway the fields are half open, and otherwise as far open as they go.
        await page.until(
          midway ? `window.seen_.at(-1)[1] > 150` : `!top_().querySelector('.rl-fold.folding')`,
          'the fields to open',
        );
        const stood = await page.run(`window.seen_.length`);
        await release(page);
        await page.until(`top_().querySelectorAll('.rl-fold .rl-hit').length > 0 && !top_().querySelector('.rl-fold.folding')`, 'the purchases');
        await pause(100);
        const seen = await page.run(`window.seen_`);
        const step = Math.max(...seen.slice(1).map(([, height], i) => height - seen[i][1]));
        expect(step < 100, `the row grew ${step}px in one frame`);
        const end = seen.at(-1)[0];
        expect(end > 300, `the row was taken from where it was pressed to ${end}`);
        if (!midway) expect(Math.abs(end - seen[stood - 1][0]) < 2, `the row moved from ${seen[stood - 1][0]} to ${end}`);
        await finished(page);
      }
    });
  });
}

// The list, the preview of a draft, and what a row does while another is saved.
async function listAndPreview({
  withState, everyLook, check, open, finished, fits, expect, tap, type, snap, pause, quoted, fromMenu, ask, asJson, toastText, printsMissing, zeroMoney, small,
}) {
  const narrow = { width: 360, height: 640 };

  const press = (page, selector) => page.run(`top_().querySelector(${quoted(selector)}).click()`);

  // Every request that would change something is counted, so that "nothing was saved" is not read off the server alone.
  const counting = (page) =>
    page.run(`(() => {
      window.writes_ = [];
      const real = window.fetch;
      window.fetch = (url, init) => {
        if (init?.method && init.method !== 'GET' && !String(url).includes('preview')) window.writes_.push(init.method + ' ' + url);
        return real(url, init);
      };
    })()`);
  const writes = (page) => page.run('window.writes_.join()');

  // ---- category rules

  const hit = `top_().querySelectorAll('.rl > .rl-hits .rl-hit')`;

  const rules = async (page) => (await asJson(page, '/api/rules')).rules;
  const names = (page) => page.run(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join()`);
  async function onRules(page, count = 3) {
    await fromMenu(page, 'Category rules', 'Category rules');
    await page.until(`top_().querySelectorAll('.rl-rule').length === ${count}`, 'the rules');
    await page.settled();
    return page;
  }
  // chooses an option of a list by what it says, as picking it would
  const choose = (page, selector, label) =>
    page.run(`(() => {
      const list = top_().querySelector(${quoted(selector)});
      list.value = [...list.options].find((o) => o.textContent === ${quoted(label)}).value;
      list.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
  async function fill(page, contains, category, band = '', amount = '', within = '.rl-host') {
    await type(page, `${within} input[type=text]`, contains);
    if (category) await choose(page, `${within} select`, category);
    if (band) {
      await choose(page, `${within} .rl-band select`, band);
      await type(page, `${within} .rl-band input`, amount);
    }
  }
  // every matching purchase the page lists, once "show" is pressed where there is more than it first shows
  async function hasRows(page, pattern) {
    await page.until(`(() => {
      top_().querySelector('.rl > .rl-hits .rl-all')?.click();
      return [...${hit}].some((r) => ${pattern}.test(r.innerText));
    })()`, `a row like ${pattern}`);
  }
  const save = (page, within = '.rl-host') => page.run(`top_().querySelector('${within} button[type=submit]').click()`);
  const preview = (page, d) => ask(page, 'POST', '/api/rules/preview', d).then(([, text]) => JSON.parse(text));

  await everyLook('limits rules are listed, a draft shows its matches, and a rule is saved, changed, moved and deleted', 'rules', '', async (dev, size, dark) => {
    const page = await onRules(await open(dev.address, size, dark));
    const text = await page.run(`top_().innerText`);
    for (const word of ['New rule', 'Name contains', 'Rules, first match wins', '“cafe”', 'under €10', '€40 or more', 'Eating out', 'Transport']) {
      expect(text.includes(word), `Category rules lacks “${word}”: ${text.slice(0, 300)}`);
    }
    // On a phone what else a rule has comes once there is a name to match; a computer has room for it from the start.
    expect(/Save rule|Past purchases too/.test(text) === size.width >= 760, `an empty draft at ${size.width} offers: ${text.slice(0, 300)}`);
    expect((await names(page)) === '“cafe”,“fuel”,“deli”', `the rules read in the order ${await names(page)}`);
    expect(await page.run(`top_().querySelector('.rl-rule [data-go$="/-1"]').disabled`), 'the first rule can move up');
    expect(await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/1"]').disabled`), 'the last rule can move down');
    await fits(page);
    expect(!(await small(page)).length, `targets under 44px: ${await small(page)}`);
    await snap(page, 'rules');

    // the matches show before a category is chosen, and no category is chosen for the person
    expect(await page.run(`top_().querySelector('.rl-host select').value === ''`), 'a category is chosen on arrival');
    await counting(page);
    await fill(page, 'afe');
    await page.until(`/past purchases match\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the matches');
    await page.until(`['Category', 'Amount', 'Past purchases too', 'Save rule'].every((word) => top_().innerText.includes(word))`, 'the rest of the draft');
    await save(page);
    await page.until(`!!top_().querySelector('.rl-host [data-field=category] .wrong')`, 'a word on the category');
    await pause(500);
    expect((await writes(page)) === '' && (await rules(page)).length === 3, `saved with no category: ${await writes(page)}`);

    // the preview follows what is typed: one purchase changes, a hand pick is kept
    await choose(page, '.rl-host select', 'Eating out');
    await page.until(`/^\\d+ of \\d+ past purchases will change\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
    await hasRows(page, /Entertainment → Eating out/);
    await hasRows(page, /Groceries, picked by hand/);
    await hasRows(page, /Eating out, earlier rule/);
    expect(!printsMissing.test(await page.run(`top_().querySelector('.rl > .rl-hits').innerText`)), 'the preview prints a missing value');
    await fits(page);
    await snap(page, 'rules-preview');
    await choose(page, '.rl-host .rl-band select', 'Under');
    await type(page, '.rl-host .rl-band input', '10');
    const under = await preview(page, { contains: 'afe', band: 'under', amount: 1000, category: 2, past: true });
    await page.until(`top_().querySelector('.rl-host .rl-sum').textContent === '${under.change} of ${under.matches} past purchases will change.'`, 'the preview of the band');
    await choose(page, '.rl-host .rl-band select', 'Any');
    // once a merchant's category has been picked, its other purchases are already in it
    const deli = (await asJson(page, '/api/search?q=Harbour%20Deli')).rows[0];
    expect((await ask(page, 'PUT', `/api/purchases/${deli.id}/category`, { categoryId: 1 }))[0] === 200, 'the pick was not saved');
    await fill(page, 'harbour deli', 'Groceries');
    await hasRows(page, /· Groceries$/m);
    await hasRows(page, /Groceries, picked by hand/);
    await choose(page, '.rl-host select', 'Transport');
    await hasRows(page, /Groceries → Transport/);
    // with past purchases off, the same rows stay as they are
    await page.run(`top_().querySelector('.rl-host .switch').click()`);
    await page.until(`/^\\d+ past purchases? match(?:es)?, left as (?:they are|it is)\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the rows of a rule for later purchases only');
    expect(!(await page.run(`top_().querySelector('.rl > .rl-hits').innerText`)).includes('→'), 'a row of a rule that leaves past purchases alone shows a change');
    await page.run(`top_().querySelector('.rl-host .switch').click()`);

    // a broad draft counts all and lists the newest 50
    await fill(page, 'a', 'Transport');
    const all = await preview(page, { contains: 'a', band: 'any', category: 3, past: true });
    expect(all.matches > 50 && all.changes.length + all.stays.length === 50, `the server counts ${all.matches}, lists ${all.changes.length + all.stays.length}`);
    await page.until(`top_().querySelector('.rl-host .rl-sum').textContent === '${all.change} of ${all.matches} past purchases will change.'`, 'the broad preview');
    await page.run(`top_().querySelector('.rl > .rl-hits .rl-all')?.click()`);
    expect((await page.run(`${hit}.length`)) === 50, 'fifty rows are not listed');
    await page.until(`/and ${all.matches - 50} more/.test(top_().innerText)`, `“and ${all.matches - 50} more”`);
    await fits(page);

    // saving: the rule joins the list, past purchases take it, and the form is empty again
    await fill(page, 'pier', 'Transport');
    await page.until(`/Entertainment → Transport/.test(top_().querySelector('.rl > .rl-hits').innerText)`, 'the preview');
    await save(page);
    await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the new rule in the list');
    expect(await page.run(`top_().querySelector('.rl-host input[type=text]').value === '' && top_().querySelector('.rl-host select').value === ''`), 'the form keeps what was saved');
    expect(/Rule saved\./.test(await toastText(page)), 'no word that it was saved');
    const saved = await rules(page);
    expect(saved.length === 4 && saved[3].contains === 'pier' && saved[3].category === 3 && saved[3].past, `the rules are ${JSON.stringify(saved)}`);

    // a rule is changed where it stands
    await page.run(`top_().querySelectorAll('.rl-open')[1].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open input') && !top_().querySelector('.rl-fold.folding')`, 'the rule to open');
    await fill(page, 'fuel', '', 'From', '45', '.rl-rule.open');
    await save(page, '.rl-rule.open');
    await page.until(`!top_().querySelector('.rl-rule.open') && /€45 or more/.test(top_().querySelector('.rl-rules').innerText)`, 'the change');
    const changed = await rules(page);
    expect(changed[1].contains === 'fuel' && changed[1].id === saved[1].id && changed[1].amount === 4500, `the rules are ${JSON.stringify(changed)}`);

    // a doubled rule is refused in words, and not saved
    await fill(page, 'cafe', 'Groceries');
    await page.until(`/already takes these/.test(top_().querySelector('.rl-host [data-field=contains] .wrong')?.textContent || '')`, 'the refusal');
    await save(page);
    await pause(500);
    expect((await rules(page)).length === 4, 'a doubled rule was saved');
    await fill(page, '', '');

    // moving it up puts it third
    await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/-1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the rule moved up');
    expect((await rules(page)).map((r) => r.contains).join() === 'cafe,fuel,pier,deli', 'the server kept the old order');
    await page.run(`top_().querySelector('.rl-rule:nth-child(3) [data-go$="/1"]').click()`);
    await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“deli”,“pier”'`, 'the rule moved down');
    await snap(page, 'rules-saved');
    // deleting asks first
    await page.run(`top_().querySelectorAll('.rl-open')[3].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open .catdel')`, 'the rule to open');
    await page.run(`top_().querySelector('.rl-rule.open .catdel').click()`);
    await tap(page, 'button', 'Keep it', 'document');
    await page.settled();
    expect((await rules(page)).length === 4, 'a rule went without being confirmed');
    await page.run(`top_().querySelector('.rl-rule.open .catdel').click()`);
    await snap(page, 'rules-delete');
    await tap(page, 'button', 'Delete rule', 'document');
    await page.until(`top_().querySelectorAll('.rl-rule').length === 3`, 'the rule gone');
    expect((await rules(page)).length === 3, 'the server kept the deleted rule');
    await fits(page);
    await finished(page, ['status of 400']);
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules need a name and an amount, and the form says what is missing at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await onRules(await open(dev.address, narrow, dark));
        await save(page);
        await page.until(`!!top_().querySelector('.rl-host [data-field=contains] .wrong')`, 'a word on the name');
        await fill(page, 'zzz', 'Groceries');
        await choose(page, '.rl-host .rl-band select', 'Under');
        await save(page);
        await page.until(`!!top_().querySelector('.rl-host [data-field=amount] .wrong')`, 'a word on the amount');
        await snap(page, 'rules-missing');
        await fits(page);
        expect(!(await small(page)).length, `targets under 44px: ${await small(page)}`);
        expect((await rules(page)).length === 3, 'a rule was saved without its amount');
        await finished(page);
      }
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules have the word on a missing amount in view inside the card on a computer', async () => {
      const page = await onRules(await open(dev.address, { width: 1280, height: 720 }));
      await fill(page, 'zzz', 'Groceries');
      await choose(page, '.rl-host .rl-band select', 'Under');
      await page.run(`top_().querySelector('.deck-in').scrollTop = 1e6`);
      await save(page);
      await page.until(`!!top_().querySelector('.rl-host [data-field=amount] .wrong')`, 'a word on the amount');
      await page.settled();
      const seen = await page.run(`(() => {
        const note = top_().querySelector('.rl-host [data-field=amount] .wrong').getBoundingClientRect();
        const card = top_().querySelector('.deck-in').getBoundingClientRect();
        const foot = top_().querySelector('.rl-foot').getBoundingClientRect();
        return note.height > 0 && note.top >= card.top && note.bottom <= card.bottom && note.bottom <= foot.top + 1;
      })()`);
      expect(seen, 'the word on the amount is out of view');
      await finished(page);
    });
  });

  // the server keeps the change, but its answer is lost on the way: the list is read again, not left as it was
  await withState('rules', 'alex', async (dev) => {
    await check('limits rules saved or moved whose answer failed show the list as the server has it', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          const lost = (init?.method === 'POST' && String(url).endsWith('/api/rules')) || (init?.method === 'PUT' && String(url).endsWith('/api/rules/order'));
          return lost ? new Response('{}', { status: 500 }) : answer;
        };
      })()`);
      await fill(page, 'pier', 'Transport');
      await save(page);
      await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'the rule the server kept');
      expect((await page.run(`top_().querySelector('.rl-host input[type=text]').value`)) === 'pier', 'what was typed went with the failure');
      await page.run(`top_().querySelector('.rl-rule:last-child [data-go$="/-1"]').click()`);
      await page.until(`[...top_().querySelectorAll('.rl-rules .rl-rule .t > b')].map((b) => b.textContent).join() === '“cafe”,“fuel”,“pier”,“deli”'`, 'the order the server kept');
      await fits(page);
      // the draft now matches the rule the server kept, so its preview is refused
      await finished(page, ['500', 'status of 400']);
    });
  });

  await withState('rules', 'sam', async (dev) => {
    await check('limits rules are seen by a member, with no amount of 0.00, and one is written, at 360 wide', async () => {
      for (const dark of [false, true]) {
        const page = await onRules(await open(dev.address, narrow, dark));
        await fill(page, 'afe', 'Eating out');
        await page.until(`/past purchases? you can see will change\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
        await page.settled();
        expect(!zeroMoney.test(await page.run(`top_().innerText`)), 'a figure shows as 0.00');
        await page.run(`top_().querySelector('.rl-host .switch').click()`);
        await page.until(`/past purchases? you can see match(?:es)?, left as (?:they are|it is)\\.$/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview of a rule for later purchases only');
        await page.run(`top_().querySelector('.rl-host .switch').click()`);
        await fits(page);
        await snap(page, 'rules-member');
        await fill(page, 'sam only', 'Groceries');
        await save(page);
        await page.until(`top_().querySelectorAll('.rl-rule').length === 4`, 'a member’s rule');
        // so that the second look starts with the three rules
        await ask(page, 'DELETE', `/api/rules/${(await rules(page)).at(-1).id}`);
        await finished(page);
      }
    });
  });

  // on a computer the blue card keeps its height, with the line under the form and Save in reach
  await withState('rules', 'alex', async (dev) => {
    await check('limits rules keep the preview line and Save in reach of a mouse on a computer, with every amount band', async () => {
      for (const size of [{ width: 1280, height: 800 }, { width: 1280, height: 720 }]) {
        const page = await onRules(await open(dev.address, size, true));
        const reach = (selector) => page.run(`(() => {
          const e = top_().querySelector(${quoted(selector)});
          const r = e.getBoundingClientRect();
          const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
          return !!at && e.contains(at) && r.top >= 0 && r.bottom <= innerHeight;
        })()`);
        for (const [band, amount] of [['', ''], ['Under', '10'], ['From', '40']]) {
          await fill(page, 'afe', 'Eating out', band, amount);
          await page.until(`/match|change/.test(top_().querySelector('.rl-host .rl-sum').textContent)`, 'the preview');
          await page.settled();
          expect(await reach('.rl-host button[type=submit]'), `Save cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          expect(await reach('.rl-host .rl-sum'), `the preview line cannot be reached at ${size.width}x${size.height}, ${band || 'any amount'}`);
          await snap(page, `rules-reach-${size.height}`);
          if (band) await choose(page, '.rl-host .rl-band select', 'Any');
        }
        await fits(page);
        await finished(page);
      }
    });
  });

  const currency = async (page, code) => expect((await ask(page, 'PATCH', '/api/people/1', { currency: code }))[0] === 204, 'the currency was not chosen');

  // Holds each answer to a save until release() lets it through, as a slow connection would.
  const slow = (page) =>
    page.run(`(() => {
      const real = window.fetch;
      window.fetch = async (url, init) => {
        const answer = await real(url, init);
        if (['PUT', 'POST'].includes(init?.method) && !/preview|people/.test(String(url))) await new Promise((go) => (window.release_ = go));
        return answer;
      };
    })()`);
  const release = async (page) => {
    await page.until(`!!window.release_`, 'the answer to be held');
    await page.run(`window.release_()`);
  };
  const focusedIn = (page, selector) => page.run(`document.activeElement === top_().querySelector(${quoted(selector)})`);

  const opened = async (page, n) => {
    await page.run(`top_().querySelectorAll('.rl-open')[${n}].click()`);
    await page.until(`!!top_().querySelector('.rl-rule.open input') && !top_().querySelector('.rl-fold.folding')`, 'the rule to open');
  };
  const openName = '.rl-rule.open input[type=text]';
  const openValue = (page) => page.run(`top_().querySelector(${quoted(openName)})?.value ?? 'closed'`);

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules leave the next rule open, with what is typed and the focus, when the last save is answered', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await slow(page);
      await opened(page, 0);
      await type(page, openName, 'coffee');
      await save(page, '.rl-rule.open');
      await opened(page, 1);
      await type(page, openName, 'petrol');
      await page.run(`top_().querySelector(${quoted(openName)}).focus()`);
      await release(page);
      await page.until(`top_().querySelector('.rl-rules').innerText.includes('coffee')`, 'the answer');
      await page.settled();
      expect((await openValue(page)) === 'petrol', `the next rule reads ${await openValue(page)}`);
      expect(await focusedIn(page, openName), 'the focus was taken from the field being typed in');
      await finished(page);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules leave the next rule open when the last save is refused as out of date', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await slow(page);
      // the second rule has an amount, which is what the currency is checked for
      await opened(page, 1);
      await type(page, openName, 'coffee');
      await currency(page, 'KZT');
      await save(page, '.rl-rule.open');
      await opened(page, 0);
      await type(page, openName, 'petrol');
      await release(page);
      await page.until(`/had changed/.test(document.getElementById('toast').textContent)`, 'the word that it had changed');
      await pause(900);
      expect((await openValue(page)) === 'petrol', `the next rule reads ${await openValue(page)}`);
      await currency(page, 'EUR');
      await finished(page, ['status of 409']);
    });
  });

  await withState('rules', 'alex', async (dev) => {
    await check('limits rules fold the open row shut before the list moves, on saving and on deleting', async () => {
      const page = await onRules(await open(dev.address, narrow));
      await page.run(`(() => {
        window.folds_ = 0;
        const animate = Element.prototype.animate;
        Element.prototype.animate = function (frames, options) {
          if (this.classList.contains('rl-fold') && frames.at(-1).height === '0px') window.folds_++;
          return animate.call(this, frames, options);
        };
      })()`);
      await opened(page, 0);
      await type(page, openName, 'coffee');
      await save(page, '.rl-rule.open');
      await page.until(`top_().querySelector('.rl-rules').innerText.includes('coffee')`, 'the change');
      expect((await page.run('window.folds_')) === 1, 'the saved rule’s fields went at once');
      await page.settled();
      // An opened rule asks for its preview a moment later, which finds no rule once it is deleted.
      await page.run(`(() => {
        window.previewed_ = false;
        const real = window.fetch;
        window.fetch = async (url, init) => {
          const answer = await real(url, init);
          if (String(url).includes('/api/rules/preview')) window.previewed_ = true;
          return answer;
        };
      })()`);
      await opened(page, 0);
      await page.until(`window.previewed_`, 'the preview of the reopened rule');
      await press(page, '.rl-rule.open .catdel');
      await tap(page, 'button', 'Delete rule', 'document');
      await page.until(`top_().querySelectorAll('.rl-rule').length === 2`, 'the rule gone');
      expect((await page.run('window.folds_')) === 2, 'the deleted rule’s fields went at once');
      await finished(page);
    });
  });
}
