// The first page of Settings.

export default async function settings(helpers) {
  await firstPage(helpers);
}

async function firstPage({
  withState, check, open, finished, phone, fits, expect, pause, quoted, inSettings,
}) {
  await withState('usual', '', async (dev) => {
    await check('settings a message stands clear of Add a person, and comes at the foot on a person’s page', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      // Where the message stands once it has come, against the button and the window.
      const stands = async () => {
        await page.run(`kit.toast('Not saved.')`);
        await pause(800);
        return page.run(`(() => {
          const toast = document.getElementById('toast').getBoundingClientRect();
          const add = top_().querySelector('.row.add')?.getBoundingClientRect();
          return { top: toast.top, bottom: toast.bottom, half: innerHeight / 2, covers: !!add && add.top < toast.bottom && add.bottom > toast.top };
        })()`);
      };
      await page.until(`!!top_().querySelector('.row.add')`, 'Settings');
      const settings = await stands();
      expect(!settings.covers && settings.bottom < settings.half, `on Settings it stands at ${quoted(settings)}`);
      await page.run(`top_().querySelector('button[data-go^="person/"]').click()`);
      await page.until(`heading_() !== 'Settings'`, 'a person');
      await page.settled();
      const person = await stands();
      expect(person.top > person.half, `on a person’s page it stands at ${quoted(person)}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('Settings shows the budget and the banks, and opens each', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Settings')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Settings').click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings');
      for (const section of ['Budget', 'People', 'Banks']) {
        await page.until(`!!byText_('h2.sec', ${JSON.stringify(section)})`, `${section} in Settings`);
      }
      expect(!(await page.run(`!!byText_('button.row', 'Categories')`)), 'Settings still leads to the categories');
      await page.run(`byText_('button.row', 'every').click()`);
      await page.until(`heading_() !== 'Settings'`, 'the budget');
      await fits(page);
      await page.run(`top_().querySelector('button.backto').click()`);
      await page.until(`heading_() === 'Settings'`, 'Settings again');
      await page.run(`byText_('button.row', 'Example Bank').click()`);
      await page.until(`heading_().includes('Example Bank')`, 'the bank');
      await fits(page);
      await finished(page);
    });
  });
}
