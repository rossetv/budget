'use strict';
// The form that adds, changes or removes one category, drawn inside the category list of a purchase.
{
  const { $, $$, h, icons, api, fold, shake } = kit;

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

  // Without a category it adds one. saved is given what was stored; refused is told of a failure.
  function categoryForm({ category, typed = '', income = false, saved, removed, cancelled, refused }) {
    let icon = category?.icon || 'tag';
    let busy = false;
    const preview = h('span.caticon', kit.catIcon(icon));
    const name = h('input.catname', {
      type: 'text',
      maxlength: NAME_ROOM,
      autocomplete: 'off',
      enterkeyhint: 'done',
      value: category?.name || typed.slice(0, NAME_ROOM),
      'aria-label': 'Name',
      oninput: () => name.classList.remove('bad'),
    });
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
            onchange: () => {
              icon = each;
              preview.replaceChildren(kit.catIcon(icon));
            },
          }),
          kit.catIcon(each),
        ),
      ),
    );

    // One request at a time: a second press waits for the answer to the first.
    async function send(work) {
      if (busy) return;
      busy = true;
      $$('button', form).forEach((button) => (button.disabled = true));
      try {
        await work();
      } catch (failure) {
        refused(failure);
        if (failure.code === 'name-taken') shake(name);
      } finally {
        busy = false;
        $$('button', form).forEach((button) => (button.disabled = false));
      }
    }

    const save = () => {
      const body = { name: name.value.trim(), icon };
      if (!body.name) return shake(name);
      return send(async () => {
        if (category) await api('PATCH', `/api/categories/${category.id}`, body);
        else await api('POST', '/api/categories', income ? { ...body, income: true } : body);
        await saved(body);
      });
    };

    const removing = h('button.quiet.catdel', { type: 'button', onclick: () => ask() }, 'Delete');
    const fields = h(
      '.catfields',
      grid,
      h(
        '.catacts',
        category && removing,
        h('button.quiet.catcancel', { type: 'button', onclick: () => cancelled() }, 'Cancel'),
        h('button.btn.catsave', { type: 'button', onclick: save }, h('span', category ? 'Save' : 'Add')),
      ),
    );
    const losses = h('p');
    const keep = h('button.quiet.catkeep', { type: 'button', onclick: () => unask() }, 'Keep');
    const question = h(
      '.catsure',
      { hidden: true, role: 'alertdialog', 'aria-label': `Delete ${category?.name}?` },
      h('b', `Delete ${category?.name}?`),
      losses,
      h(
        '.catacts',
        keep,
        h(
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
        ),
      ),
    );

    const ask = () =>
      send(async () => {
        losses.textContent = lossWords(await api('GET', `/api/categories/${category.id}/uses`));
        fold(fields, false);
        fold(question, true);
        keep.disabled = false;
        keep.focus({ preventScroll: true });
      });
    function unask() {
      fold(question, false);
      fold(fields, true);
      removing.focus({ preventScroll: true });
    }

    const form = h(
      '.cateditor',
      { role: 'group', tabindex: '-1', 'aria-label': category ? `Edit ${category.name}` : 'New category' },
      h('.cathead', preview, name),
      fields,
      category && question,
    );
    form.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && e.target === name) {
        e.preventDefault();
        save();
      }
    });

    return {
      form,
      // A phone's keyboard would cover the pictures, so there the form takes the focus and not its field.
      focus: () => (matchMedia('(hover: hover)').matches ? name : form).focus({ preventScroll: true }),
      // Escape leaves the question first, and then the form.
      back: () => {
        if (busy) return;
        if (question.isConnected && !question.hidden && !question.inert) unask();
        else cancelled();
      },
    };
  }

  budget.categoryForm = categoryForm;
}
