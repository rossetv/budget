// Category rules: what a rule keeps, what is kept of a change not saved, and what a slow or late answer may do.
export default async function rulesChecks({ withState, check, open, finished, expect, pause, quoted, type, fromMenu, ask, asJson, tap }) {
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
