// The receipts of a purchase: their list in its sheet, and one of them over the whole window.
export default async function receipts(helpers) {
  const {
    withState, check, open, finished, phone, computer, fits, expect, snap, quoted, asJson, pressKey, touchDrag, settleSheet,
    openNewestPurchaseSheet, sheetOpen, holdsOpen, purchasesOf, toastText, fromMenu,
  } = helpers;

  const small = { width: 360, height: 640 };
  const rows = `[...document.querySelectorAll('#sheet .rx-slip[data-receipt]')]`;
  const named = (page) => page.run(`${rows}.map((r) => r.querySelector('b').textContent)`);
  const addRow = `document.querySelector('#sheet .rx-add')`;
  const head = `document.querySelector('#sheet .receipts > .catbtn[aria-expanded]')`;
  const viewer = `document.querySelector('#sheet .viewer')`;
  const onShow = (page) => page.run(`document.getElementById('rx-name').textContent`);
  const shows = (page, name) => page.until(`document.getElementById('rx-name').textContent === ${quoted(name)}`, `${name} on show`);
  // The name changes halfway through a slide, so the next gesture waits for the slide to end.
  const rests = (page, at) =>
    page.until(`(() => { const reel = document.querySelector('#sheet .rx-reel'); return Math.abs(reel.scrollLeft - ${at} * reel.clientWidth) < 1; })()`, `receipt ${at + 1} to arrive`);
  const says = (page, words) => page.until(`document.getElementById('toast').textContent.includes(${quoted(words)})`, `“${words}”`);

  async function sheetOf(dev, merchant, size = phone, dark = false) {
    const page = await open(dev.address, size, dark);
    await page.settled();
    await openNewestPurchaseSheet(page, merchant);
    return page;
  }
  async function unfold(page) {
    await page.run(`${head}.click()`);
    await page.until(`!document.querySelector('#sheet .rx-slips').hidden`, 'the list to open');
    await settleSheet(page);
  }
  async function see(page, name) {
    await page.run(`${rows}.find((r) => r.querySelector('b').textContent === ${quoted(name)}).click()`);
    await page.until(`!!${viewer}`, 'the receipt over the window');
    await shows(page, name);
  }
  const close = async (page) => {
    await pressKey(page, 'Escape');
    await page.until(`!${viewer}`, 'the receipt to close');
  };
  const press = (page, label) => page.run(`byText_('#sheet .viewer-foot .btn', ${quoted(label)}, document).click()`);
  // Picks a file as a phone's picker would: a PDF of the words given, or a small picture drawn here.
  const pick = (page, name, type, words) =>
    page.run(`(async () => {
      let data = ${quoted(words || '')};
      if (!data) {
        const canvas = Object.assign(document.createElement('canvas'), { width: 40, height: 60 });
        canvas.getContext('2d').fillRect(6, 8, 28, 4);
        data = await new Promise((done) => canvas.toBlob(done, 'image/png'));
      }
      const files = new DataTransfer();
      files.items.add(new File([data], ${quoted(name)}, { type: ${quoted(type)} }));
      const input = document.querySelector('#sheet input[type=file]');
      input.files = files.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
    })()`);
  const pdf = (words) => `%PDF-1.4\n% ${words}\n%%EOF\n`;
  const mark = (merchant) =>
    `[...document.querySelectorAll('.list button.buy')].find((b) => b.textContent.includes(${quoted(merchant)})).querySelector('.memo svg')`;
  const marked = (page, merchant) => page.run(`!!${mark(merchant)}`);

  // The list catches up once the sheet is out of its way.
  async function closeSheet(page) {
    await page.run(`document.querySelector('#sheet button.shut').click()`);
    await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
  }

  await withState('receipts', '', async (dev) => {
    await check('receipts a purchase shows none, one, a folded list, an open list and ten as they are', async () => {
      for (const dark of [false, true]) {
        let page = await sheetOf(dev, 'Quickdish.example', phone, dark);
        expect(await page.run(`${addRow}.textContent.includes('Add a receipt')`), 'no “Add a receipt”');
        expect((await named(page)).length === 0 && !(await marked(page, 'Quickdish.example')), 'a purchase with none has a row or a mark');
        await finished(page);

        page = await sheetOf(dev, 'Pantry Lane', phone, dark);
        expect(quoted(await named(page)) === quoted(['Photo']) && !(await page.run(`!!${head}`)), `one reads ${await named(page)}`);
        expect(await page.run(`${addRow}.textContent.includes('Add another receipt')`), 'no “Add another receipt”');
        expect(await marked(page, 'Pantry Lane'), 'no mark on the list');
        await snap(page, 'one');
        await finished(page);

        for (const [merchant, count, shot] of [['Copper Kettle Inn', 2, 'two'], ['Corner Grocer', 10, 'ten']]) {
          page = await sheetOf(dev, merchant, phone, dark);
          expect(await page.run(`${head}.textContent.includes('${count} receipts') && ${head}.getAttribute('aria-expanded') === 'false'`), `${merchant} is not ${count} folded`);
          expect(await page.run(`document.querySelector('#sheet .rx-slips').hidden`), 'a folded list shows its rows');
          await snap(page, `${shot}-folded`);
          await unfold(page);
          expect((await named(page)).length === count, `${merchant} opens to ${await named(page)}`);
          const last = await page.run(`document.querySelector('#sheet .rx-slips').lastElementChild.textContent`);
          expect(count === 10 ? last === 'A purchase holds at most 10.' : last.includes('Add another receipt'), `the list ends “${last}”`);
          await snap(page, `${shot}-open`);
          await fits(page);
          await finished(page);
        }
      }
    });

    await check('receipts the viewer says who added one and when, and leaves out what is not known', async () => {
      for (const [merchant, name, wanted] of [
        ['Pantry Lane', 'Photo', /^Added by you, \d+ \w+$/],
        ['City Trams', 'Ticket', /^Added by Sam, \d+ \w+$/],
        ['Copper Kettle Inn', 'Delivery and fees', /^Added by Claude, \d+ \w+$/],
        ['Harbour Cafe', 'Receipt', /^$/],
      ]) {
        const page = await sheetOf(dev, merchant);
        if (await page.run(`!!${head}`)) await unfold(page);
        await see(page, name);
        const who = await page.run(`document.querySelector('#sheet .rx-who').textContent`);
        expect(wanted.test(who), `${name} at ${merchant} says “${who}”`);
        if (merchant === 'Copper Kettle Inn') await snap(page, 'viewer-phone');
        await finished(page);
      }
    });

    await check('receipts a download is named after the receipt, with the type of its file', async () => {
      const page = await sheetOf(dev, 'City Trams');
      await unfold(page);
      for (const [name, file, type] of [['Ticket', 'Ticket.pdf', 'application/pdf'], ['Photo', 'Photo.jpg', 'image/jpeg']]) {
        await see(page, name);
        const served = await page.run(`(async () => {
          const r = await fetch(document.querySelector('#sheet .viewer a[download]').getAttribute('href'));
          return [r.headers.get('content-type'), r.headers.get('content-disposition')];
        })()`);
        const [got, disposition] = served;
        expect(got === type && disposition?.startsWith('attachment') && disposition.includes(file), `${name} is served as ${served}`);
        await close(page);
      }
      await finished(page);
    });

    await check('receipts the next one comes by the arrow keys and by a swipe, and the list ends at both ends', async () => {
      const page = await sheetOf(dev, 'City Trams');
      await unfold(page);
      await see(page, 'Ticket');
      for (const [move, name, at] of [
        [() => pressKey(page, 'ArrowRight'), 'Photo', 1],
        [() => pressKey(page, 'ArrowLeft'), 'Ticket', 0],
        [() => touchDrag(page, 320, 400, -260, 0), 'Photo', 1],
        [() => touchDrag(page, 70, 400, 260, 0), 'Ticket', 0],
      ]) {
        await move();
        await shows(page, name);
        await rests(page, at);
        expect(await page.run(`[...document.querySelectorAll('#sheet .rx-dots i')].findIndex((dot) => dot.classList.contains('on')) === ${at}`), 'the dots did not move');
      }
      await finished(page);
    });

    await check('receipts a mouse has arrows in a window of any size, and a finger has none', async () => {
      for (const [size, mouse] of [[computer, true], [{ width: 620, height: 480 }, true], [phone, false]]) {
        const page = await sheetOf(dev, 'City Trams', size);
        await unfold(page);
        await see(page, 'Photo');
        const arrows = () =>
          page.run(`[...document.querySelectorAll('#sheet .turn')].filter((b) => b.getBoundingClientRect().width > 1).map((b) => b.getAttribute('aria-label'))`);
        expect((await arrows()).length === (mouse ? 2 : 0), `at ${size.width}x${size.height} the arrows are ${await arrows()}`);
        // Out of sight on a phone, and still there for a screen reader.
        const there = await page.run(`[...document.querySelectorAll('#sheet .turn')].filter((b) => b.checkVisibility()).length`);
        expect(there === 2, `at ${size.width}x${size.height} a screen reader has ${there} arrows`);
        if (mouse) {
          const clear = await page.run(`(() => {
            const photo = document.querySelectorAll('#sheet .rx-leaf')[1].firstElementChild.getBoundingClientRect();
            const [prev, next] = [...document.querySelectorAll('#sheet .turn')].map((b) => b.getBoundingClientRect());
            return prev.right <= photo.left && next.left >= photo.right;
          })()`);
          expect(clear, `at ${size.width}x${size.height} an arrow lies on the photo`);
          await page.run(`document.querySelector('#sheet .turn.next').click()`);
          await shows(page, 'Seat booking');
          await page.run(`document.querySelector('#sheet .turn.prev').click()`);
          await shows(page, 'Photo');
          if (size === computer) await snap(page, 'viewer-computer');
          await fits(page);
        }
        await finished(page);
      }
    });

    await check('receipts Tab goes round every button over a receipt and its question, both ways', async () => {
      // With a mouse, on the middle one of three, so that both arrows show too.
      const page = await sheetOf(dev, 'City Trams', computer);
      await unfold(page);
      await see(page, 'Photo');
      const focused = () => page.run(`document.activeElement.getAttribute('aria-label') || document.activeElement.textContent`);
      const tabs = async (times, shift) => {
        const met = [];
        for (let i = 0; i < times; i++) {
          await pressKey(page, 'Tab', { shift });
          met.push(await focused());
        }
        return quoted(met);
      };
      const round = ['Close', 'Previous receipt', 'Next receipt', 'Download', 'Remove'];
      let met = await tabs(6, false);
      expect(met === quoted([...round, 'Close']), `Tab went ${met}`);
      met = await tabs(5, true);
      expect(met === quoted([...round].reverse()), `Shift+Tab went ${met}`);
      await press(page, 'Remove');
      expect((await focused()) === 'Keep it', 'the question did not take the focus');
      const asked = ['Close', 'Previous receipt', 'Next receipt', 'Keep it', 'Remove'];
      met = await tabs(5, false);
      expect(met === quoted(['Remove', ...asked.slice(0, 4)]), `on the question, Tab went ${met}`);
      met = await tabs(5, true);
      expect(met === quoted([...asked.slice(0, 3).reverse(), 'Remove', 'Keep it']), `on the question, Shift+Tab went ${met}`);
      await finished(page);
    });

    await check('receipts focus goes into the viewer, stays there and comes back, and Escape closes the viewer before the sheet', async () => {
      const page = await sheetOf(dev, 'Copper Kettle Inn');
      const listOpen = `document.querySelector('#sheet .catbtn').getAttribute('aria-expanded') === 'true'`;
      await page.run(`document.querySelector('#sheet .catbtn').click()`);
      await unfold(page);
      await see(page, 'Delivery and fees');
      expect(await page.run(`${viewer}.contains(document.activeElement)`), 'focus did not go into the viewer');
      await close(page);
      expect(await holdsOpen(page), 'Escape closed the sheet with the viewer');
      const back = await page.run(`[document.activeElement.querySelector('b')?.textContent, document.querySelector('#sheet .rx-slips').hidden, document.querySelector('#sheet .panel').inert]`);
      expect(quoted(back) === quoted(['Delivery and fees', false, false]), `the sheet came back as ${quoted(back)}`);
      // Then the open category list, and only then the sheet.
      expect(await page.run(listOpen), 'Escape on the viewer also folded the category list');
      await pressKey(page, 'Escape');
      expect(!(await page.run(listOpen)), 'Escape did not fold the category list');
      await pressKey(page, 'Escape');
      await page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');
      await finished(page);
    });

    await check('receipts a swipe in a sheet over an account’s page does not drag that page', async () => {
      const page = await open(dev.address, phone);
      await page.settled();
      await fromMenu(page, 'Accounts', 'Accounts');
      await page.until(`heading_() === 'Accounts' && !!top_().querySelector('.acc-list button.sw-line')`, 'Accounts');
      await page.settled();
      await page.run(`byText_('.acc-list button.sw-line', 'Current').click()`);
      await page.until(`!!byText_('button.buy', 'City Trams', top_())`, 'the account’s purchases');
      await page.settled();
      // The newest of that merchant's, which is the one with receipts.
      await page.run(`[...top_().querySelectorAll('button.buy')].find((b) => b.textContent.includes('City Trams')).click()`);
      await page.until(`!!${head}`, 'the purchase over the account');
      await settleSheet(page);
      await unfold(page);
      await see(page, 'Ticket');
      const resting = await page.run(`top_().style.transform`);
      // From the left edge rightwards, which on the page itself is the way back.
      await page.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: 10, y: 400, id: 1 }] });
      for (let x = 40; x <= 310; x += 45) await page.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: 400, id: 1 }] });
      const dragged = await page.run(`top_().style.transform`);
      await page.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      expect(dragged === resting, `the page under the sheet was dragged: ${dragged}`);
      // A page that was left or loaded again has lost the helpers, so it is told by its address.
      const at = await page.run(`typeof heading_ === 'function' ? heading_() : location.href`);
      expect(at === 'Current' && (await onShow(page)) === 'Ticket', `the swipe left the account for ${at}`);
      // Nor does one on what dims that page. Going back takes a moment to show, and nothing tells it will not come.
      await close(page);
      await touchDrag(page, 10, 30, 260, 0);
      await new Promise((done) => setTimeout(done, 500));
      const under = await page.run('heading_()');
      expect(under === 'Current', `a swipe on the dimmed part took the page under the sheet back to ${under}`);
      await finished(page);
    });

    // Chrome on Linux takes a sideways drag that is left to it as the way back, here to the blank page the tab
    // began on. It does so for the first drag of a page only, so each place has its own.
    await check('receipts a swipe to the right beside a receipt does not leave the app', async () => {
      for (const [where, shown, x, y] of [['on the bar over a receipt', true, 100, 25], ['on the dimmed part over the sheet', false, 10, 30]]) {
        const page = await sheetOf(dev, 'City Trams');
        if (shown) {
          await unfold(page);
          await see(page, 'Ticket');
        }
        await touchDrag(page, x, y, 300, 0);
        // Leaving takes a moment to show, and nothing tells that it will not come.
        await new Promise((done) => setTimeout(done, 500));
        const at = await page.run('location.protocol');
        expect(at === 'http:', `a swipe ${where} left the app`);
        await finished(page);
      }
    });

    await check('receipts one finger slides an enlarged receipt sideways', async () => {
      // Enlarged before the receipt is opened, and after.
      for (const early of [true, false]) {
        const page = await sheetOf(dev, 'Pantry Lane');
        const enlarge = () => page.send('Emulation.setPageScaleFactor', { pageScaleFactor: 2.5 });
        if (early) await enlarge();
        await see(page, 'Photo');
        if (!early) await enlarge();
        // The page hears of its new scale, and the browser of what that changes, a frame or two on.
        await page.run(`new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(done, 100))))`);
        await touchDrag(page, 320, 400, -260, 0);
        await page.until(`visualViewport.offsetLeft > 0`, `a receipt enlarged ${early ? 'before' : 'after'} it was opened to slide`);
        await finished(page);
      }
    });

    await check('receipts with reduced motion nothing moves by degrees', async () => {
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] }),
      );
      await page.settled();
      await openNewestPurchaseSheet(page, 'City Trams');
      await unfold(page);
      await see(page, 'Ticket');
      expect(await page.run(`${viewer}.getAnimations({ subtree: true }).length === 0`), 'the viewer is animated');
      const jumped = await page.run(`(() => {
        ${viewer}.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
        const reel = document.querySelector('#sheet .rx-reel');
        return reel.scrollLeft === reel.clientWidth;
      })()`);
      expect(jumped, 'the next receipt slides in');
      await finished(page);
    });

    await check('receipts ten, the viewer and the question fit a 360x640 phone', async () => {
      const page = await sheetOf(dev, 'Corner Grocer', small);
      await unfold(page);
      await fits(page);
      await see(page, 'Returns label');
      await press(page, 'Remove');
      const outside = await page.run(`[...document.querySelectorAll('#sheet .viewer :is(button, a, b, p)')].filter((e) => {
        const r = e.getBoundingClientRect();
        return r.width && !e.closest('.rx-leaf') && (r.left < 0 || r.right > innerWidth || r.bottom > innerHeight);
      }).map((e) => e.textContent)`);
      expect(!outside.length, `off the screen: ${quoted(outside)}`);
      await snap(page, 'remove-question-phone');
      await fits(page);
      await finished(page);
    });

    await check('receipts Remove asks first and names it, removes only that one and shows the next, then the sheet', async () => {
      const page = await sheetOf(dev, 'City Trams');
      await unfold(page);
      await see(page, 'Photo');
      await press(page, 'Remove');
      const asked = await page.run(`document.querySelector('#sheet .viewer-foot p').textContent`);
      expect(asked.startsWith('Remove Photo?'), `the question reads “${asked}”`);
      await press(page, 'Keep it');
      const kept = async () => (await purchasesOf(page, 'City Trams'))[0].receipts.map((r) => r.name);
      expect((await kept()).length === 3, 'Keep it removed something');

      for (const [next, left] of [['Seat booking', ['Ticket', 'Seat booking']], ['Ticket', ['Ticket']]]) {
        await press(page, 'Remove');
        await press(page, 'Remove');
        await shows(page, next);
        expect(quoted(await kept()) === quoted(left), `left on the purchase: ${await kept()}`);
      }
      // The toast has to be seen over the viewer.
      const above = await page.run(`(() => {
        kit.toast('Over the receipt');
        const toast = document.getElementById('toast');
        toast.style.pointerEvents = 'auto';
        for (const motion of toast.getAnimations({ subtree: true })) motion.finish();
        const r = toast.getBoundingClientRect();
        return toast.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
      })()`);
      expect(above, 'the viewer covers the toast');
      await press(page, 'Remove');
      await press(page, 'Remove');
      await page.until(`!${viewer}`, 'the sheet again');
      expect(await sheetOpen(page), 'the sheet closed too');
      await page.until(`${addRow}.textContent.includes('Add a receipt')`, '“Add a receipt”');
      expect(await page.run(`document.querySelector('#sheet .receipts').contains(document.activeElement)`), 'focus did not come back');
      await closeSheet(page);
      await page.until(`!${mark('City Trams')}`, 'the mark to leave the list');
      await finished(page);
    });

    await check('receipts adding says so, keeps a PDF’s name, calls a picture Photo, opens the list and knows a file it has', async () => {
      const page = await sheetOf(dev, 'Quickdish.example');
      await page.run(`(() => {
        const send = window.fetch;
        const held = new Promise((done) => (window.release_ = done));
        window.fetch = async (url, options) => {
          if (options?.method === 'POST') await held;
          return send(url, options);
        };
      })()`);
      // Some phones give a PDF no type at all.
      await pick(page, 'Return note.PDF', '', pdf('return'));
      await page.until(`${addRow}.textContent.includes('Adding') && ${addRow}.getAttribute('aria-busy') === 'true'`, 'the Adding state');
      await page.run('release_()');
      await page.until(`${rows}.length === 1`, 'the first receipt');
      await pick(page, 'IMG_0001.png', 'image/png');
      await page.until(`${rows}.length === 2`, 'the second receipt');
      expect(quoted(await named(page)) === quoted(['Return note', 'Photo']), `they are called ${await named(page)}`);
      expect(await page.run(`!document.querySelector('#sheet .rx-slips').hidden`), 'the list is folded after adding');
      await pick(page, 'Return note.pdf', 'application/pdf', pdf('return'));
      await says(page, 'already');
      expect(!/not added/i.test(await toastText(page)), `a file that is there is told as “${await toastText(page)}”`);
      const [bought] = await purchasesOf(page, 'Quickdish.example');
      expect(bought.receipts.length === 2, `the server holds ${bought.receipts.length}`);
      await closeSheet(page);
      await page.until(`!!${mark('Quickdish.example')}`, 'the mark on the list');
      await finished(page);
    });

    await check('receipts a removal that lands after another receipt was opened takes it out of that viewer', async () => {
      const page = await sheetOf(dev, 'Corner Grocer');
      await unfold(page);
      const before = (await named(page)).length;
      // Each removal waits to be let through.
      await page.run(`(() => {
        const send = window.fetch;
        window.hold_ = () => (window.held_ = new Promise((done) => (window.release_ = done)));
        window.hold_();
        window.fetch = async (url, options) => {
          if (options?.method === 'DELETE') await window.held_;
          return send(url, options);
        };
      })()`);
      // First with another receipt opened meanwhile, then with the one being removed, its question asked again.
      for (const [gone, opened, left] of [['Invoice', 'Returns label', 'Returns label'], ['Delivery note', 'Delivery note', 'Card slip']]) {
        await see(page, gone);
        await press(page, 'Remove');
        await press(page, 'Remove');
        await close(page);
        await see(page, opened);
        if (gone === opened) await press(page, 'Remove');
        await page.run('release_()');
        await shows(page, left);
        const count = before - (gone === 'Invoice' ? 1 : 2);
        await page.until(`document.querySelectorAll('#sheet .rx-dots i').length === ${count}`, `${count} dots`);
        const seen = await page.run(`[document.querySelectorAll('#sheet .rx-leaf').length, document.querySelector('#sheet .rx-count').textContent.split(' of ')[1],
          !!document.querySelector('#sheet .viewer-foot p')]`);
        expect(quoted(seen) === quoted([count, `${count}`, false]), `after ${gone} the viewer holds ${quoted(seen)}`);
        await close(page);
        await page.run('void hold_()');
      }
      await finished(page);
    });

    await check('receipts a folded list asks for none of its photos', async () => {
      const page = await sheetOf(dev, 'Corner Grocer');
      const asked = `performance.getEntriesByType('resource').filter((e) => e.name.includes('/receipts/')).length`;
      await page.settled();
      expect((await page.run(asked)) === 0, 'a folded list loaded a receipt');
      await unfold(page);
      await page.until(`${asked} > 0`, 'the photo of the open list');
      await finished(page);
    });

    await check('receipts a folded list counts the photos and calls a PDF named Photo a PDF', async () => {
      let page = await sheetOf(dev, 'Copper Kettle Inn');
      const [bought] = await purchasesOf(page, 'Copper Kettle Inn');
      const statuses = await page.run(`(async () => {
        const got = [];
        const add = async (body) => got.push((await fetch('/api/purchases/${bought.id}/receipts', { method: 'POST', headers: { 'Content-Type': body.type, 'X-Receipt-Name': 'Photo' }, body })).status);
        for (const width of [10, 20]) {
          const canvas = Object.assign(document.createElement('canvas'), { width: 40, height: 60 });
          const draw = canvas.getContext('2d');
          draw.fillStyle = '#fff';
          draw.fillRect(6, 8, width, 4);
          await add(await new Promise((done) => canvas.toBlob(done, 'image/jpeg')));
        }
        await add(new Blob([${quoted(pdf('named'))}], { type: 'application/pdf' }));
        return got;
      })()`);
      expect(statuses.every((s) => s === 200), `adding them answered ${statuses}`);
      await finished(page);

      page = await sheetOf(dev, 'Copper Kettle Inn');
      const names = await page.run(`document.querySelector('#sheet .rx-names').textContent`);
      expect(names === 'Order confirmation, Delivery and fees, 2 photos, Photo', `the folded row reads “${names}”`);
      await unfold(page);
      const about = await page.run(`${rows}.at(-1).querySelector('small').textContent`);
      expect(about.startsWith('PDF'), `the PDF is told as “${about}”`);
      await finished(page);
    });

    await check('receipts a wrong file and one too many are refused in words', async () => {
      const page = await sheetOf(dev, 'Harbour Cafe');
      await pick(page, 'letter.pdf', 'application/pdf', 'Dear you');
      await says(page, 'isn’t a photo or PDF');
      expect(await page.run(`!document.querySelector('#sheet .receipts .unsaved, #app > form[hidden][data-changed]')`), 'a refused file is kept');
      // Another device fills the purchase while this sheet still offers to add.
      const statuses = await page.run(`(async () => {
        const [bought] = (await (await fetch('/api/period?ago=0')).json()).period.days.flatMap((d) => d.purchases).filter((p) => p.merchant === 'Harbour Cafe');
        const got = [];
        for (let i = 0; i < 9; i++) {
          const r = await fetch('/api/purchases/' + bought.id + '/receipts', { method: 'POST', headers: { 'Content-Type': 'application/pdf' }, body: '%PDF-1.4\\n' + i + '\\n%%EOF\\n' });
          got.push(r.status);
        }
        return got;
      })()`);
      expect(statuses.every((s) => s === 200), `filling it answered ${statuses}`);
      await pick(page, 'one more.pdf', 'application/pdf', pdf('eleventh'));
      await says(page, 'takes 10 receipts at most');
      await page.until(`${rows}.length === 10 && !${addRow}`, 'the list as it is now, with no offer to add');
      expect((await toastText(page)).includes('Not added'), `the message became “${await toastText(page)}”`);
      // The wrong file and the eleventh are answered as refusals, which the browser writes down.
      await finished(page, ['400', '409', '415']);
    });

    await check('receipts a Remove that finds nothing does not say who removed what', async () => {
      const page = await sheetOf(dev, 'Corner Grocer');
      await unfold(page);
      await see(page, 'Card slip');
      // The server answers the same when it is the purchase that is gone.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) =>
          options?.method === 'DELETE' ? new Response('{"code":"not-found"}', { status: 404 }) : send(url, options);
      })()`);
      await press(page, 'Remove');
      await press(page, 'Remove');
      await says(page, 'no longer here');
      expect(!/already/i.test(await toastText(page)), `it reads “${await toastText(page)}”`);
      await finished(page);
    });

    const line = `document.querySelector('#sheet .receipts .unsaved')`;
    const lineSays = (page, words) => page.until(`!!${line} && ${line}.textContent.includes(${quoted(words)})`, `a line saying “${words}”`);
    const inLine = (page, words) => page.run(`[...${line}.querySelectorAll('button')].find((b) => b.textContent === ${quoted(words)}).click()`);
    const held = `!!document.querySelector('#app > form[hidden][data-changed]')`;
    const back = (page) => page.run(`void window.dispatchEvent(new Event('online'))`);
    const pantry = async (page) => (await purchasesOf(page, 'Pantry Lane'))[0].receipts.length;
    const stored = (page, count) => page.until(`${rows}.length === ${count} && !${line} && !(${held})`, `${count} receipts and none waiting`);
    // What waits on the device, without the files. Changed by patch where one is given.
    const onDevice = (patch) => `new Promise((done, fail) => {
      const opening = indexedDB.open('budget-receipts');
      opening.onerror = () => fail(opening.error);
      opening.onsuccess = () => {
        const db = opening.result;
        if (!db.objectStoreNames.contains('files')) return done([]);
        const change = db.transaction('files', 'readwrite');
        const files = change.objectStore('files');
        const asked = files.getAll();
        const patch = ${JSON.stringify(patch || null)};
        asked.onsuccess = () => patch && asked.result.forEach((record) => files.put({ ...record, ...patch }));
        change.oncomplete = () => {
          db.close();
          done(asked.result.map(({ file, ...record }) => record));
        };
      };
    })`;
    const waitsOnDevice = (page, count) => page.until(`${onDevice()}.then((all) => all.length === ${count})`, `${count} files on the device`);
    // Stands between the page and the server for what is added: net_ says what becomes of the next ones.
    async function wired(net) {
      let page = await sheetOf(dev, 'Pantry Lane');
      // These checks add to one purchase, which holds ten: room is made again before it fills.
      const [bought] = await purchasesOf(page, 'Pantry Lane');
      if (bought.receipts.length > 5) {
        await page.run(`Promise.all(${JSON.stringify(bought.receipts.slice(1).map((r) => r.address))}.map((a) => fetch(a, { method: 'DELETE' })))`);
        await finished(page);
        page = await sheetOf(dev, 'Pantry Lane');
      }
      await page.run(`(() => {
        const send = window.fetch;
        let release;
        let wait = new Promise((done) => (release = done));
        window.release_ = () => {
          release();
          wait = new Promise((done) => (release = done));
        };
        window.net_ = ${quoted(net)};
        window.posts_ = 0;
        window.fetch = async (url, options) => {
          if (options?.method !== 'POST') return send(url, options);
          posts_++;
          window.person_ = options.headers['X-Receipt-Person'];
          const net = net_;
          if (net.startsWith('held')) await wait;
          if (net.endsWith('offline')) throw new TypeError('offline');
          if (net === 'signed-out') return new Response('', { status: 403 });
          if (net === 'broken') return new Response('', { status: 500 });
          if (net === 'gone') return new Response('{"code":"not-found"}', { status: 404 });
          if (net === 'full') return new Response('{"code":"receipts-full"}', { status: 409 });
          if (net === 'another') return new Response('{"code":"another-person"}', { status: 409 });
          const answer = await send(url, options);
          if (net === 'lost') throw new TypeError('lost');
          return answer;
        };
      })()`);
      return { page, before: await pantry(page) };
    }
    async function reopen(page) {
      await openNewestPurchaseSheet(page, 'Pantry Lane');
      await settleSheet(page);
    }

    await check('receipts a file with no network stays, is sent once by itself, and by Try again or not at all', async () => {
      const { page, before } = await wired('offline');
      await pick(page, 'a.pdf', 'application/pdf', pdf('no network'));
      await lineSays(page, 'Not added');
      await page.until(`!(${held})`, 'the page to be let go once the file is stored');
      expect(await page.run(`${addRow}.getAttribute('aria-busy') !== 'true'`), 'it still says it is adding');
      await waitsOnDevice(page, 1);
      await snap(page, 'not-added');
      await fits(page);
      await back(page);
      await page.until(`posts_ === 2`, 'it to be sent again');
      await lineSays(page, 'Not added');
      // A try that got no answer uses nothing up: the next return sends it again.
      await back(page);
      await page.until(`posts_ === 3`, 'it to be sent once more');
      await lineSays(page, 'Not added');
      await page.run(`net_ = 'broken'`);
      await back(page);
      await page.until(`posts_ === 4`, 'the try that is answered');
      await lineSays(page, 'Not added');
      await back(page);
      expect((await page.run('posts_')) === 4, 'it was sent by itself after an answered try');
      await page.run(`net_ = ''`);
      await inLine(page, 'Try again');
      await stored(page, before + 1);
      await page.run(`net_ = 'offline'`);
      await pick(page, 'b.pdf', 'application/pdf', pdf('let go'));
      await lineSays(page, 'Not added');
      await inLine(page, 'Discard');
      expect(await page.run(`!${line}`), 'a discarded file is still there');
      await waitsOnDevice(page, 0);
      expect((await pantry(page)) === before + 1, 'a discarded file was stored');
      await finished(page);
    });

    await check('receipts a failure after the sheet closed names the purchase, and the file waits there', async () => {
      const { page, before } = await wired('held-offline');
      await pick(page, 'c.pdf', 'application/pdf', pdf('closed meanwhile'));
      await page.until('posts_ === 1', 'it to be on its way');
      await closeSheet(page);
      await page.run('release_()');
      await says(page, 'The receipt for Pantry Lane is not added');
      await reopen(page);
      await lineSays(page, 'Not added');
      await page.run(`net_ = ''`);
      await page.run(`void document.dispatchEvent(new Event('visibilitychange'))`);
      await stored(page, before + 1);
      await finished(page);
    });

    await check('receipts a sheet reopened during an upload says Adding, and then shows the receipt', async () => {
      const { page, before } = await wired('held');
      await pick(page, 'd.pdf', 'application/pdf', pdf('reopened during'));
      await page.until('posts_ === 1', 'it to be on its way');
      await closeSheet(page);
      await reopen(page);
      expect(await page.run(`${addRow}.textContent.includes('Adding') && ${addRow}.checkVisibility()`), 'the reopened sheet does not say Adding…');
      await page.run('release_()');
      await stored(page, before + 1);
      await finished(page);
    });

    await check('receipts a sheet reopened after its upload landed shows the receipt', async () => {
      const { page, before } = await wired('held');
      await pick(page, 'e.pdf', 'application/pdf', pdf('reopened after'));
      await page.until('posts_ === 1', 'it to be on its way');
      await closeSheet(page);
      await page.run('release_()');
      await page.until(`!(${held})`, 'it to land');
      await page.settled();
      await reopen(page);
      await stored(page, before + 1);
      await finished(page);
    });

    await check('receipts a file whose answer was lost is sent again and kept once', async () => {
      const { page, before } = await wired('lost');
      await pick(page, 'f.pdf', 'application/pdf', pdf('lost answer'));
      await lineSays(page, 'Not added');
      await page.run(`net_ = ''`);
      await back(page);
      await stored(page, before + 1);
      expect((await pantry(page)) === before + 1, 'it was stored twice');
      expect(!(await toastText(page)).includes('already'), 'a resend says the receipt is already there');
      await finished(page);
    });

    // A file left waiting, and the app closed.
    async function left(words, patch) {
      const { page, before } = await wired('offline');
      await pick(page, `${words}.pdf`, 'application/pdf', pdf(words));
      await lineSays(page, 'Not added');
      await waitsOnDevice(page, 1);
      if (patch) await page.run(onDevice(patch));
      await finished(page);
      return before;
    }
    async function opened() {
      const page = await open(dev.address, phone);
      await page.settled();
      return page;
    }

    await check('receipts a file that failed is sent once when the app is opened again, and leaves the device', async () => {
      const before = await left('app closed');
      const page = await opened();
      await waitsOnDevice(page, 0);
      await reopen(page);
      await stored(page, before + 1);
      await finished(page);
    });

    await check('receipts a file of another person is not shown, sent or deleted until it is 14 days old', async () => {
      const before = await left('another person', { person: 999999 });
      let page = await opened();
      await reopen(page);
      expect(await page.run(`!${line}`), 'another person’s file is shown');
      expect((await pantry(page)) === before, 'another person’s file was sent');
      await waitsOnDevice(page, 1);
      await page.run(onDevice({ at: Date.now() - 15 * 24 * 60 * 60 * 1000 }));
      await finished(page);
      page = await opened();
      await waitsOnDevice(page, 0);
      expect((await pantry(page)) === before, 'a file too old was sent');
      await finished(page);
    });

    // A purchase the server does not know: removed, or booked from pending since before it restarted.
    const unknown = { purchase: '0'.repeat(32), pending: true };
    const offer = `document.querySelector('#sheet [role=alertdialog]')`;
    const offered = (page) => page.until(`!!${offer} && ${offer}.textContent.includes('Not added') && ${offer}.textContent.includes('Pantry Lane')`, 'the file to be offered');
    const answer = (page, words) => page.run(`byText_('#sheet [role=alertdialog] button', ${quoted(words)}, document).click()`);
    const shut = (page) => page.until(`document.getElementById('sheet').hidden`, 'the sheet to close');

    await check('receipts a file whose purchase is not found stays, and is offered once each time the app opens', async () => {
      await left('not found', unknown);
      let page = await open(dev.address, phone);
      await offered(page);
      await waitsOnDevice(page, 1);
      await snap(page, 'not-found');
      await fits(page);
      await closeSheet(page);
      await back(page);
      await page.run(`void document.dispatchEvent(new Event('visibilitychange'))`);
      await page.settled();
      expect(await page.run(`document.getElementById('sheet').hidden`), 'it is offered again while the app is open');
      await finished(page, ['404']);

      page = await open(dev.address, phone);
      await offered(page);
      // A share sheet that is dismissed takes nothing.
      await page.run(`navigator.canShare = () => true;
        navigator.share = () => Promise.reject(new DOMException('dismissed', 'AbortError'))`);
      await answer(page, 'Save the PDF');
      await page.settled();
      await offered(page);
      await waitsOnDevice(page, 1);
      await page.run(`navigator.share = async ({ files }) => void (window.shared_ = files[0].name)`);
      await answer(page, 'Save the PDF');
      await shut(page);
      await waitsOnDevice(page, 0);
      expect((await page.run('shared_')) === 'not found.pdf', 'another file was shared');
      await finished(page, ['404']);
    });

    await check('receipts an offer closes once its file is downloaded, and does not come back', async () => {
      await left('downloaded', unknown);
      let page = await open(dev.address, phone);
      await offered(page);
      await page.run(`navigator.canShare = undefined;
        window.saved_ = '';
        HTMLAnchorElement.prototype.click = function () { saved_ = this.download; }`);
      await answer(page, 'Save the PDF');
      await shut(page);
      expect((await page.run('saved_')) === 'downloaded.pdf', `it downloaded “${await page.run('saved_')}”`);
      await waitsOnDevice(page, 0);
      await finished(page, ['404']);
      page = await opened();
      expect(await page.run(`!${offer}`), 'it is offered again');
      await finished(page);
    });

    await check('receipts a file not added shows which it is, in its row and in the offer', async () => {
      const { page } = await wired('offline');
      const shown = (at) => `(() => {
        const picture = ${at}.querySelector('img');
        return picture ? picture.complete && picture.naturalWidth > 0 : ${at}.textContent.includes('which one');
      })()`;
      for (const [name, type] of [['which one.pdf', 'application/pdf'], ['IMG_2.png', 'image/png']]) {
        await pick(page, name, type, type === 'application/pdf' && pdf('which'));
        await lineSays(page, 'Not added');
        await page.until(shown(line), `the row to show ${name}`);
        await snap(page, `which-${type.split('/')[1]}`);
        await page.run(`net_ = 'gone'`);
        await inLine(page, 'Try again');
        await page.until(`!${line}`, 'the line to go');
        await page.run(`document.querySelector('#sheet button.shut').click()`);
        await offered(page);
        await page.until(shown(offer), `the offer to show ${name}`);
        await snap(page, `offer-${type.split('/')[1]}`);
        await answer(page, 'Discard');
        await shut(page);
        await reopen(page);
        await page.run(`net_ = 'offline'`);
      }
      await finished(page);
    });

    // The app opened where every upload is refused, counting how often the page is loaded.
    const refusing = (status, body = '') =>
      open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `{
            sessionStorage.loads = (Number(sessionStorage.loads) || 0) + 1;
            const real = window.fetch;
            window.fetch = async (url, options) =>
              options?.method === 'POST' ? new Response('${body}', { status: ${status} }) : real(url, options);
          }`,
        }),
      );
    await check('receipts a file of a purchase no longer in sight stays, and is offered by the shop’s name', async () => {
      await left('out of sight');
      const page = await refusing(403, '{"code":"out-of-reach"}');
      await offered(page);
      await waitsOnDevice(page, 1);
      await answer(page, 'Discard');
      await shut(page);
      await waitsOnDevice(page, 0);
      await finished(page);
    });

    await check('receipts a file of a pending purchase that booked meanwhile shows on the booked one', async () => {
      const old = 'f'.repeat(32);
      let page = await opened();
      const [{ id }] = await purchasesOf(page, 'Pantry Lane');
      await finished(page);
      const before = await left('booked', { purchase: old, pending: true });
      // The server answers for the old id with the booked purchase. Nothing is added under it here.
      page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `const real = window.fetch;
            window.fetch = async (url, options) => {
              if (!String(url).includes('${old}')) return real(url, options);
              if (options?.method === 'POST') throw new TypeError('offline');
              return real(String(url).replace('${old}', '${id}'), options);
            };`,
        }),
      );
      await page.settled();
      await reopen(page);
      await lineSays(page, 'Not added');
      await inLine(page, 'Try again');
      await waitsOnDevice(page, 0);
      expect((await pantry(page)) === before + 1, 'it was not added to the booked purchase');
      await finished(page);
    });

    await check('receipts a sign-in that ran out leaves the file on the device, and the page may load again', async () => {
      const { page, before } = await wired('signed-out');
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => ((options?.method || 'GET') === 'GET' ? new Response('', { status: 403 }) : send(url, options));
      })()`);
      await pick(page, 'g.pdf', 'application/pdf', pdf('signed out'));
      await lineSays(page, 'Not added');
      await waitsOnDevice(page, 1);
      // A press answers it. Loaded again, the page has lost what stood in the way, and sends the file.
      await inLine(page, 'Try again');
      await page.until(`window.net_ === undefined && document.readyState === 'complete'`, 'the page to load again');
      await waitsOnDevice(page, 0);
      expect((await pantry(page)) === before + 1, 'the file was not sent after signing in');
      // Left open, it would take up the files of the checks that follow.
      await finished(page);
    });

    const longAgo = () => ({ at: Date.now() - 15 * 24 * 60 * 60 * 1000 });
    // What the server says of who is in, turned to another person while other_ is set.
    const whoIsIn = (page) =>
      page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await real(url, options);
          if (!window.other_ || !String(url).startsWith('/api/period')) return answer;
          const read = await answer.json();
          return new Response(JSON.stringify({ ...read, me: read.people.find((one) => one.id !== read.me).id }));
        };
      })()`);

    await check('receipts a file is on the device while it is sent, so an app closed then loses nothing', async () => {
      const { page, before } = await wired('held');
      await pick(page, 'i.pdf', 'application/pdf', pdf('closed while sending'));
      await page.until('posts_ === 1', 'it to be on its way');
      await waitsOnDevice(page, 1);
      await finished(page);
      const again = await opened();
      await waitsOnDevice(again, 0);
      expect((await pantry(again)) === before + 1, 'it was not sent when the app was opened again');
      await finished(again);
    });

    await check('receipts an upload alone refused as signed out does not load the page again and again', async () => {
      await left('refused alone');
      const page = await refusing(403);
      await new Promise((done) => setTimeout(done, 3000));
      const loads = await page.run('Number(sessionStorage.loads)');
      expect(loads === 1, `the page was loaded ${loads} times`);
      await waitsOnDevice(page, 1);
      await finished(page);
      const again = await opened();
      await waitsOnDevice(again, 0);
      await finished(again);
    });

    await check('receipts a file that waited and is now refused is offered, not deleted', async () => {
      await left('full by now');
      const page = await refusing(409, '{"code":"receipts-full"}');
      await offered(page);
      await waitsOnDevice(page, 1);
      await answer(page, 'Discard');
      await shut(page);
      await finished(page);
      // Tried again by hand, over its purchase: offered once that has closed.
      const { page: open_ } = await wired('offline');
      await pick(open_, 'j.pdf', 'application/pdf', pdf('too large by then'));
      await lineSays(open_, 'Not added');
      await open_.run(`net_ = 'full'`);
      await inLine(open_, 'Try again');
      await open_.until(`!${line}`, 'the line to go');
      // The offer may be up again before the sheet is seen to have gone.
      await open_.run(`document.querySelector('#sheet button.shut').click()`);
      await offered(open_);
      await waitsOnDevice(open_, 1);
      await answer(open_, 'Discard');
      await shut(open_);
      await finished(open_);
    });

    await check('receipts a file let go in another tab is not sent', async () => {
      const { page, before } = await wired('offline');
      await pick(page, 'r.pdf', 'application/pdf', pdf('let go elsewhere'));
      await lineSays(page, 'Not added');
      await waitsOnDevice(page, 1);
      // As Discard does in another tab, which shares the device's store.
      await page.run(`new Promise((done) => {
        indexedDB.open('budget-receipts').onsuccess = (e) => {
          const change = e.target.result.transaction('files', 'readwrite');
          change.objectStore('files').clear();
          change.oncomplete = () => (e.target.result.close(), done());
        };
      })`);
      await page.run(`net_ = ''`);
      await back(page);
      await page.until(`!${line}`, 'the line to go');
      expect((await page.run('posts_')) === 1 && (await pantry(page)) === before, 'a file let go was sent');
      await finished(page);
    });

    await check('receipts Discard on a sheet left open deletes nothing once someone else has signed in', async () => {
      const { page } = await wired('broken');
      await pick(page, 's.pdf', 'application/pdf', pdf('left open'));
      await lineSays(page, 'Not added');
      await waitsOnDevice(page, 1);
      await whoIsIn(page);
      await page.run(`window.other_ = true`);
      await inLine(page, 'Discard');
      expect(await page.run(`!${line}`), 'the line is still there');
      // Kept is only known once who is in has been asked.
      await page.settled();
      await waitsOnDevice(page, 1);
      await page.run(`new Promise((done) => (indexedDB.deleteDatabase('budget-receipts').onsuccess = () => done()))`);
      await finished(page);
    });

    await check('receipts an offer left open closes, keeping the file, when the app is back under someone else', async () => {
      await left('offer left open', unknown);
      const page = await open(dev.address, phone);
      await offered(page);
      await whoIsIn(page);
      await page.run(`window.other_ = true`);
      await page.run(`void document.dispatchEvent(new Event('visibilitychange'))`);
      await shut(page);
      await waitsOnDevice(page, 1);
      await page.run(`new Promise((done) => (indexedDB.deleteDatabase('budget-receipts').onsuccess = () => done()))`);
      await finished(page, ['404']);
    });

    await check('receipts a file refused before the page is first read is offered at once', async () => {
      await left('early', unknown);
      const page = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `{
            const real = window.fetch;
            let reads = 0;
            window.fetch = async (url, options) => {
              if (String(url).startsWith('/api/period') && !reads++) await new Promise((done) => setTimeout(done, 3000));
              return real(url, options);
            };
          }`,
        }),
      );
      await offered(page);
      await answer(page, 'Discard');
      await shut(page);
      await finished(page, ['404']);
    });

    // From here on nothing the server is asked is answered.
    const hang = (page) =>
      page.run(`(() => {
        const real = window.fetch;
        window.fetch = (url, options) => (String(url).startsWith('/api/') ? new Promise(() => {}) : real(url, options));
      })()`);

    await check('receipts Try again and Discard answer the press while the server hangs', async () => {
      const { page } = await wired('offline');
      await pick(page, 't.pdf', 'application/pdf', pdf('server hangs'));
      await lineSays(page, 'Not added');
      await waitsOnDevice(page, 1);
      await hang(page);
      // The limit on an upload, gone by at once.
      await page.run(`{ const wait = window.setTimeout; window.setTimeout = (act, ms, ...rest) => wait(act, ms === 180000 ? 300 : ms, ...rest); }`);
      await inLine(page, 'Try again');
      expect(await page.run(`!${line} && ${addRow}.textContent.includes('Adding')`), 'Try again shows nothing');
      await lineSays(page, 'Not added');
      await inLine(page, 'Discard');
      expect(await page.run(`!${line}`), 'a discarded file is still there');
      await waitsOnDevice(page, 0);
      await finished(page);
    });

    await check('receipts Discard in the offer closes it at once while the server hangs', async () => {
      await left('offered while hanging', unknown);
      const page = await open(dev.address, phone);
      await offered(page);
      await hang(page);
      await answer(page, 'Discard');
      expect(await page.run(`!${offer} || !!${offer}.closest('[data-leaving]')`), 'the offer stays up');
      await waitsOnDevice(page, 0);
      await finished(page, ['404']);
    });

    await check('receipts a message is taken down before the offer comes up over it', async () => {
      const { page } = await wired('gone');
      await pick(page, 'q.pdf', 'application/pdf', pdf('message up'));
      await says(page, 'not added');
      await page.run(`document.querySelector('#sheet button.shut').click()`);
      await offered(page);
      expect(await page.run(`!document.getElementById('toast').classList.contains('on')`), 'the message lies over the offer');
      await answer(page, 'Discard');
      await shut(page);
      await finished(page);
    });

    await check('receipts two files turned away together are both offered', async () => {
      const { page } = await wired('offline');
      for (const [n, words] of ['first of two', 'second of two'].entries()) {
        await pick(page, `${words}.pdf`, 'application/pdf', pdf(words));
        await waitsOnDevice(page, n + 1);
        await lineSays(page, 'Not added');
      }
      await finished(page);
      // The first is refused after the second, while the page is still asking who is in.
      const both = await open(dev.address, phone, false, (p) =>
        p.send('Page.addScriptToEvaluateOnNewDocument', {
          source: `{
            const real = window.fetch;
            const later = (ms) => new Promise((done) => setTimeout(done, ms));
            let posts = 0;
            window.fetch = async (url, options) => {
              if (options?.method === 'POST') {
                await later(posts++ ? 0 : 500);
                return new Response('{"code":"not-found"}', { status: 404 });
              }
              if (posts && String(url).startsWith('/api/period')) await later(1500);
              return real(url, options);
            };
          }`,
        }),
      );
      for (const left of [1, 0]) {
        await both.until(`!!${offer} && !${offer}.dataset.answered`, 'a file to be offered');
        await both.run(`${offer}.dataset.answered = '1'`);
        await answer(both, 'Discard');
        await waitsOnDevice(both, left);
      }
      await shut(both);
      await finished(both);
    });

    await check('receipts a person’s own file older than 14 days is sent once more, and offered if that fails', async () => {
      const before = await left('late', longAgo());
      let page = await opened();
      await waitsOnDevice(page, 0);
      expect((await pantry(page)) === before + 1, 'it was not sent');
      await finished(page);
      await left('later', longAgo());
      page = await refusing(500);
      await offered(page);
      await waitsOnDevice(page, 1);
      await answer(page, 'Discard');
      await shut(page);
      await finished(page);
    });

    await check('receipts a file goes only as the person who picked it', async () => {
      const { page } = await wired('offline');
      await pick(page, 'k.pdf', 'application/pdf', pdf('whose'));
      await lineSays(page, 'Not added');
      const [{ person }] = await page.run(onDevice());
      expect((await page.run('person_')) === String(person), 'it is not sent as the person who picked it');
      // Someone else has signed in since.
      await whoIsIn(page);
      await page.run(`window.other_ = true`);
      await page.run(`net_ = 'another'`);
      await back(page);
      await page.until(`!${line}`, 'it to go out of sight');
      await back(page);
      await page.settled();
      expect((await page.run('posts_')) === 1, 'it was sent under another');
      expect(await page.run(`!${offer}`), 'it was offered to another');
      await waitsOnDevice(page, 1);
      await page.run(onDevice(longAgo()));
      await finished(page);
    });

    await check('receipts a file not found is not offered once someone else has signed in', async () => {
      const { page } = await wired('gone');
      await pick(page, 'l.pdf', 'application/pdf', pdf('not theirs'));
      await waitsOnDevice(page, 1);
      await page.until(`!${line} && posts_ === 1`, 'the answer');
      await page.settled();
      // The server now says another person is in.
      await page.run(`(() => {
        const real = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await real(url, options);
          if (!String(url).startsWith('/api/period')) return answer;
          const read = await answer.json();
          return new Response(JSON.stringify({ ...read, me: read.people.find((one) => one.id !== read.me).id }));
        };
      })()`);
      await closeSheet(page);
      await new Promise((done) => setTimeout(done, 800));
      expect(await page.run(`document.getElementById('sheet').hidden`), 'it was offered to another');
      await waitsOnDevice(page, 1);
      await page.run(`new Promise((done) => (indexedDB.deleteDatabase('budget-receipts').onsuccess = () => done()))`);
      await finished(page);
    });

    await check('receipts a waiting file shows to nobody but its own person, and again once they are back', async () => {
      const { page } = await wired('broken');
      await pick(page, 'm.pdf', 'application/pdf', pdf('mine alone'));
      await lineSays(page, 'Not added');
      // The one try made by itself is answered, so nothing sends the file again.
      await back(page);
      await page.until(`posts_ === 2`, 'it to be sent again');
      await lineSays(page, 'Not added');
      await whoIsIn(page);
      const own = await page.run('budget.view.page.me');
      const signIn = async (other) => {
        await closeSheet(page);
        await page.run(`window.other_ = ${other}; void budget.reread()`);
        await page.until(`(budget.view.page.me !== ${own}) === ${other}`, 'the page to be read again');
        await reopen(page);
      };
      await signIn(true);
      expect(await page.run(`!${line}`), 'another person is shown the file, to retry or discard');
      await waitsOnDevice(page, 1);
      await signIn(false);
      await lineSays(page, 'Not added');
      // Refused as another's while the page still had its own person, it comes back with them too.
      await page.run(`net_ = 'another'`);
      await inLine(page, 'Try again');
      await page.until(`posts_ === 3 && !${line}`, 'it to go out of sight');
      await signIn(true);
      await page.run(`net_ = 'broken'`);
      await signIn(false);
      await back(page);
      await lineSays(page, 'Not added');
      await inLine(page, 'Discard');
      await waitsOnDevice(page, 0);
      await finished(page);
    });

    await check('receipts where the device refuses to store a file, the page holds on to it', async () => {
      const { page } = await wired('signed-out');
      await page.run(`IDBObjectStore.prototype.put = () => { throw new DOMException('full', 'QuotaExceededError'); }`);
      await pick(page, 'h.pdf', 'application/pdf', pdf('no room'));
      await lineSays(page, 'sign-in has run out');
      expect((await page.run(`window.posts_`)) === 1 && (await page.run(held)), 'the page was loaded again, or holds nothing');
      await waitsOnDevice(page, 0);
      await inLine(page, 'Discard');
      await finished(page);
    });

    await check('receipts an upload that hangs ends in “Not added”, with the file kept and Try again', async () => {
      const { page, before } = await wired('held');
      // The limit on an upload, gone by at once.
      await page.run(`{ const wait = window.wait_ = window.setTimeout; window.setTimeout = (act, ms, ...rest) => wait(act, ms === 180000 ? 300 : ms, ...rest); }`);
      await pick(page, 'n.pdf', 'application/pdf', pdf('hangs'));
      await lineSays(page, 'Not added');
      expect(await page.run(`${addRow}.getAttribute('aria-busy') !== 'true' && ${line}.textContent.includes('Discard')`), 'it still says it is adding');
      await waitsOnDevice(page, 1);
      // The next one has the whole limit.
      await page.run(`net_ = ''; window.setTimeout = window.wait_`);
      await inLine(page, 'Try again');
      await stored(page, before + 1);
      await finished(page);
    });

    await check('receipts a device that never answers holds up neither the upload nor what is said of it', async () => {
      const silent = `IDBFactory.prototype.open = () => ({})`;
      const { page, before } = await wired('');
      await page.run(silent);
      await pick(page, 'o.pdf', 'application/pdf', pdf('silent store'));
      await stored(page, before + 1);
      await page.run(`net_ = 'offline'`);
      await pick(page, 'p.pdf', 'application/pdf', pdf('silent and offline'));
      await lineSays(page, 'Not added');
      await inLine(page, 'Discard');
      await page.until(`!${line} && !(${held})`, 'the file to be let go');
      await finished(page);
    });
  });
}
