'use strict';
// The categories, as a page of Settings: each opens where it stands to be named, given a picture or deleted. The
// forms are those of categories.js, which a purchase's list of categories has too.
{
  const { $, h, icons, api, words, toast, unfold, shake, catIcon } = kit;

  budget.views.categories = (p) => {
    const { categories } = budget.getHouse();
    let open = null; // what is unfolded: { row, box, back }

    // The page is not drawn again under what is being changed on it.
    function shut() {
      const was = open;
      open = null;
      p.editing = false;
      if (!was) return Promise.resolve();
      was.row.classList.remove('open');
      was.button?.setAttribute('aria-expanded', 'false');
      return unfold(was.box, false).then((whole) => whole && was.box.remove());
    }
    function unfoldIn(row, box, button, back) {
      shut();
      box.hidden = true;
      row.append(box);
      row.classList.add('open');
      button?.setAttribute('aria-expanded', 'true');
      open = { row, box, button, back };
      p.editing = true;
      unfold(box, true, row);
    }
    // Read again before it is drawn, so that what is on show is what is kept.
    async function saved(said) {
      await Promise.all([budget.readHouse(), shut()]);
      budget.reread();
      if (said) toast(said, true);
    }
    const refused = (failure) => toast(`Not saved. ${words(failure)}`);

    function edit(category, row, button) {
      if (open?.row === row) return shut();
      const name = h('input.catname', {
        type: 'text',
        maxlength: 30,
        autocomplete: 'off',
        enterkeyhint: 'done',
        value: category.name,
        'aria-label': 'Name',
        onkeydown: (e) => {
          // What was typed is dropped, and the key goes on to fold the row.
          if (e.key === 'Escape') return void (name.value = category.name);
          if (e.key !== 'Enter') return;
          e.preventDefault();
          name.blur();
        },
      });
      // Saved as the field is left, and an empty one goes back to what it was.
      const rename = async () => {
        const typed = name.value.trim();
        if (!typed) return (name.value = category.name);
        if (typed === category.name) return;
        const was = category.name;
        category.name = typed;
        called(typed);
        try {
          await api('PATCH', `/api/categories/${category.id}`, { name: typed, icon: category.icon });
          $('b', button).textContent = typed;
          budget.forgetHouse();
          budget.reread();
        } catch (failure) {
          category.name = was;
          called(was);
          if (failure.code === 'name-taken') shake(name);
          refused(failure);
        }
      };
      // The form under the name was made with the old one. Its words change where they stand, as a press may be
      // on its way to the button.
      const called = (now) => {
        $('.catdel', made.form).firstChild.data = `Delete ${now}`;
        const sure = $('.catsure', made.form);
        $('b', sure).textContent = `Delete ${now}?`;
        sure.setAttribute('aria-label', `Delete ${now}?`);
        made.form.setAttribute('aria-label', `Edit ${now}`);
      };
      name.addEventListener('blur', rename);
      const show = (icon) => $('.caticon', button).replaceChildren(catIcon(icon));
      const made = budget.pictureForm({
        category,
        passed: show,
        refused: (failure) => {
          show(category.icon);
          refused(failure);
        },
        repicture: async (icon) => {
          await api('PATCH', `/api/categories/${category.id}`, { name: category.name, icon });
          category.icon = icon;
          show(icon);
        },
        cancelled: () => {
          shut();
          button.focus({ preventScroll: true });
        },
        saved: () => saved(),
        removed: () => saved(`${category.name} is deleted`),
      });
      unfoldIn(row, h('.sw-cat-fold', h('label.sw-cat-name', name), made.form), button, made.back);
    }

    function add(row, income) {
      if (open?.row === row) return shut();
      const made = budget.addForm({
        typed: '',
        income,
        changed: () => {},
        pressed: () => {},
        cancelled: shut,
        refused,
        saved: ({ name }) => saved(`${name} is added`),
      });
      unfoldIn(row, h('.sw-cat-fold', made.form), null, made.back);
      made.focus();
    }

    const line = (category) => {
      const button = h(
        'button.row.fact',
        { type: 'button', 'data-go': `category/${category.id}`, 'aria-expanded': 'false', onclick: () => edit(category, row, button) },
        h('span.caticon.sw-caticon', catIcon(category.icon)),
        h('span.t', h('b', category.name)),
        icons.down(),
      );
      const row = h('li.sw-cat', button);
      return row;
    };
    const group = (title, income) => {
      const fresh = h('.sw-cat.new');
      const plus = h('button.sw-plus', { type: 'button', 'aria-label': `Add a category to ${title}`, onclick: () => add(fresh, income) }, icons.plus());
      return [
        budget.section(title, plus),
        fresh,
        h('ul.facts', categories.filter((one) => !!one.income === income).map(line)),
      ];
    };
    const page = budget.plainPage('Categories', [group('Spending', false), group('Money in', true)]);
    page.classList.add('sw-cats');
    page.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape' || !open) return;
      e.preventDefault();
      e.stopPropagation();
      open.back();
    });
    return page;
  };
}
