'use strict';
// The forms inside the category list of a purchase: one adds a category, one changes a picture or removes.
{
  const { $, $$, h, api, fold, shake } = kit;

  const NAME_ROOM = 30;

  function lossWords({ purchases, limited, limit, rules }) {
    const seen = limited ? ' you can see' : '';
    const payments =
      purchases === 1
        ? `1 payment${seen} becomes uncategorised.`
        : purchases
          ? `${purchases} payments${seen} become uncategorised.`
          : limited
            ? 'No payment you can see is in it.'
            : 'No payment is in it.';
    const gone = [limit && 'limit', rules && `${rules} ${rules === 1 ? 'rule' : 'rules'}`].filter(Boolean);
    if (!gone.length) return payments;
    const are = gone.length > 1 || rules > 1 ? 'are' : 'is';
    return `${payments} Its ${gone.join(' and ')} ${are} deleted too.`;
  }

  // The pictures to choose from. picked is told of each one, and whether it was chosen or only passed by an
  // arrow key.
  function pictures(icon, picked) {
    let arrowed = false;
    const grid = h(
      '.icongrid',
      { role: 'radiogroup', 'aria-label': 'Picture' },
      kit.CATEGORY_ICONS.map((each) =>
        h(
          'label.ico',
          h('input', {
            type: 'radio',
            name: 'caticon',
            value: each,
            checked: each === icon,
            'aria-label': kit.catLabel(each),
            onclick: () => {
              picked(each, !arrowed);
              arrowed = false;
            },
          }),
          kit.catIcon(each),
        ),
      ),
    );
    grid.addEventListener('keydown', (e) => {
      arrowed = e.key.startsWith('Arrow');
      if (e.key !== 'Enter' && e.key !== ' ') return;
      e.preventDefault();
      picked(e.target.value, true);
    });
    return grid;
  }

  // One request at a time: a second press waits for the answer to the first.
  function oneAtATime(form, refused) {
    let busy = false;
    const hold = (on) => {
      busy = on;
      $$('button, input', form()).forEach((control) => (control.disabled = on));
    };
    return async (work) => {
      if (busy) return;
      hold(true);
      try {
        await work();
      } catch (failure) {
        refused(failure);
      } finally {
        hold(false);
      }
    };
  }

  function addForm({ typed, income, saved, cancelled, refused }) {
    let icon = 'tag';
    const preview = h('span.caticon', kit.catIcon(icon));
    const name = h('input.catname', {
      type: 'text',
      maxlength: NAME_ROOM,
      autocomplete: 'off',
      enterkeyhint: 'done',
      value: typed.slice(0, NAME_ROOM),
      'aria-label': 'Name',
      oninput: () => name.classList.remove('bad'),
      onkeydown: (e) => {
        if (e.key !== 'Enter') return;
        e.preventDefault();
        save();
      },
    });
    const form = h(
      '.cateditor',
      { role: 'group', tabindex: '-1', 'aria-label': 'New category' },
      h('.cathead', preview, name),
      pictures(icon, (each) => {
        icon = each;
        preview.replaceChildren(kit.catIcon(icon));
      }),
      h(
        '.catacts',
        h('button.quiet.catcancel', { type: 'button', onclick: () => cancelled() }, 'Cancel'),
        h('button.btn.catsave', { type: 'button', onclick: () => save() }, h('span', 'Add')),
      ),
    );
    const send = oneAtATime(() => form, refused);
    const save = () => {
      const body = { name: name.value.trim(), icon };
      if (!body.name) return shake(name);
      return send(async () => {
        await api('POST', '/api/categories', income ? { ...body, income: true } : body);
        await saved(body);
      });
    };
    return {
      form,
      // A phone's keyboard would cover the pictures, so there the form takes the focus and not its field.
      focus: () => (matchMedia('(hover: hover)').matches ? name : form).focus({ preventScroll: true }),
      back: cancelled,
    };
  }

  // A picture chosen is saved at once. passed is told of one an arrow key only moved over.
  function pictureForm({ category, passed, saved, removed, cancelled, refused }) {
    const grid = pictures(category.icon, (icon, chosen) => {
      if (!chosen) return passed(icon);
      if (icon === category.icon) return cancelled();
      return send(async () => {
        await api('PATCH', `/api/categories/${category.id}`, { name: category.name, icon });
        await saved({ icon });
      });
    });
    const removing = h('button.quiet.catdel', { type: 'button', onclick: () => ask() }, `Delete ${category.name}`);
    const fields = h('.catfields', grid, h('.catacts', removing));
    const losses = h('p');
    const keep = h('button.quiet.catkeep', { type: 'button', onclick: () => unask() }, 'Keep');
    const gone = h(
      'button.btn.danger.catgone',
      {
        type: 'button',
        onclick: () =>
          send(async () => {
            await api('DELETE', `/api/categories/${category.id}`);
            await removed();
          }),
      },
      h('span', 'Delete'),
    );
    const heading = `Delete ${category.name}?`;
    const question = h(
      '.catsure',
      { hidden: true, role: 'alertdialog', 'aria-label': heading },
      h('b', heading),
      losses,
      h('.catacts', keep, gone),
    );
    const form = h('.cateditor', { role: 'group', 'aria-label': `Picture of ${category.name}` }, fields, question);
    const send = oneAtATime(() => form, refused);
    let asking = false;

    async function ask() {
      await send(async () => {
        losses.textContent = lossWords(await api('GET', `/api/categories/${category.id}/uses`));
        asking = true;
        fold(fields, false);
        fold(question, true);
      });
      if (asking) keep.focus({ preventScroll: true });
    }
    function unask() {
      asking = false;
      fold(question, false);
      fold(fields, true);
      removing.focus({ preventScroll: true });
    }

    return {
      form,
      focus: () => $(':checked', grid).focus({ preventScroll: true }),
      // Escape leaves the question first, and then the form.
      back: () => (asking ? unask() : cancelled()),
    };
  }

  Object.assign(budget, { addForm, pictureForm });
}
