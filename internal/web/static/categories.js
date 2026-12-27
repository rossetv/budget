'use strict';
// The forms inside the category list of a purchase: one adds a category, one changes a picture or removes.
// The name of one that exists is edited in its row.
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

  // The category drawings as a grid of pictures.
  const catPictures = (chosen, picked) =>
    kit.pictures({
      names: kit.CATEGORY_ICONS,
      draw: kit.catIcon,
      label: kit.catLabel,
      radio: 'caticon',
      group: 'Picture',
      chosen,
      picked,
    });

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

  function addForm({ typed, icon = 'tag', income, changed, pressed, saved, cancelled, refused }) {
    const preview = h('span.caticon', kit.catIcon(icon));
    const name = h('input.catname', {
      type: 'text',
      maxlength: NAME_ROOM,
      autocomplete: 'off',
      enterkeyhint: 'done',
      value: typed.slice(0, NAME_ROOM),
      'aria-label': 'Name',
      oninput: () => {
        name.classList.remove('bad');
        changed(name.value.trim(), icon);
      },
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
      catPictures(icon, (each) => {
        icon = each;
        preview.replaceChildren(kit.catIcon(icon));
        changed(name.value.trim(), icon);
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
      pressed();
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
      save,
    };
  }

  // A picture chosen is saved at once. passed is told of one an arrow key only moved over.
  function pictureForm({ category, passed, repicture, saved, removed, cancelled, refused }) {
    const grid = catPictures(category.icon, (icon, chosen) => {
      if (!chosen) return passed(icon);
      if (icon === category.icon) return cancelled();
      return send(async () => {
        await repicture(icon);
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
    const form = h('.cateditor', { role: 'group', 'aria-label': `Edit ${category.name}` }, fields, question);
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
