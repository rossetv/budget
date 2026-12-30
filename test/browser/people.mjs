// Your profile, a person's page, the cards and the adding of a person: what is saved as it is changed, what is
// asked first, and what each person is shown.
import { canExpire, expire, later, toldThenSignsIn } from './expired.mjs';

export default async function people(helpers) {
  await pagesAndCards(helpers);
  await profile(helpers);
  await signedOutOrUnsaved(helpers);
  await removing(helpers);
}

async function pagesAndCards({
  withState, check, open, finished, reload, phone, expect, tap, type, pause, quoted, backWord, inProfile, inSettings, fromMenu, ask, asJson,
}) {
  const ways = async (page) => Object.fromEntries((await asJson(page, '/api/settings')).ways.map((w) => [w.last4 || w.kind, w.person]));
  const idOf = async (page, name) => (await asJson(page, '/api/settings')).people.find((p) => p.name === name).id;
  const server = async (page, what, found) => {
    let last;
    for (let i = 0; i < 100; i++) {
      last = await found();
      if (last) return;
      await pause(50);
    }
    throw new Error(`the server never ${what}`);
  };
  const sheet = (page) => page.run(`document.querySelector('#sheet:not([hidden])')?.innerText || ''`);
  const press = (page, text) => tap(page, '#sheet button', text, 'document');
  const box = (last4) => `top_().querySelector('[data-way="card/${last4}"] input')`;
  const ticked = (page, last4) => page.run(`${box(last4)}.checked`);
  const person = async (page, name) => {
    await inSettings(page);
    await tap(page, 'button.row', name);
    await page.until(`heading_() === ${quoted(name)}`, name);
  };
  const cardsOf = async (page, name) => {
    await person(page, name);
    await tap(page, 'button.row', 'Cards');
    await page.until(`heading_() === ${quoted(`${name}’s cards`)} && !!${box('2222')}`, `${name}’s cards`);
  };
  // Keeps what was sent in sent_, and holds or refuses the saves as told.
  const watch = (page) =>
    page.run(`(() => {
      window.sent_ = [];
      const send = window.fetch;
      window.fetch = async (url, options) => {
        if (!options || options.method === 'GET') return send(url, options);
        sent_.push({ method: options.method, url: String(url), body: typeof options.body === 'string' ? options.body : '' });
        if (window.hold_) await window.hold_;
        if (window.refuse_ > 0) {
          window.refuse_--;
          throw new TypeError('gone');
        }
        return send(url, options);
      };
    })()`);
  // The promise is not handed back, as running it would wait for it.
  const hold = (page) => page.run(`void (window.hold_ = new Promise((go) => (window.letGo_ = () => ((window.hold_ = null), go()))))`);
  const sent = (page) => page.run(`sent_.map((one) => [one.method, one.body])`);
  const rename = async (page, label, value) => {
    await page.run(`top_().querySelector('[aria-label=${quoted(label)}]').click()`);
    await page.run(`(() => {
      const field = top_().querySelector('input.titleedit');
      field.value = ${quoted(value)};
      field.dispatchEvent(new Event('input', { bubbles: true }));
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    })()`);
  };

  await withState('usual', '', async (dev) => {
    await check('people a tick is saved at once, both ways, and nothing is asked of the admin’s own card', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      const [sam, alex] = [await idOf(page, 'Sam'), await idOf(page, 'Alex')];
      await page.run(`${box('1111')}.click()`);
      await server(page, 'gave 1111 to Sam', async () => (await ways(page))['1111'] === sam);
      expect((await sheet(page)) === '', 'the admin’s card was asked about');
      await page.run(`${box('1111')}.click()`);
      await server(page, 'gave 1111 back', async () => (await ways(page))['1111'] === alex);
      await finished(page);
    });

    await check('people another member’s card is asked about, and nothing is sent on a no', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Jamie');
      await watch(page);
      await page.run(`${box('2222')}.click()`);
      await page.until(`!!document.querySelector('#sheet:not([hidden]) h2')`, 'the question');
      expect((await sheet(page)).includes('Move 2222 to Jamie?'), `the question reads ${await sheet(page)}`);
      await press(page, 'Keep it Sam’s');
      await page.settled();
      expect(!(await ticked(page, '2222')) && !(await sent(page)).length, 'a card was ticked or sent on a no');
      expect((await ways(page))['2222'] === (await idOf(page, 'Sam')), 'the card moved');
      await page.run(`${box('2222')}.click()`);
      await press(page, 'Move it');
      const jamie = await idOf(page, 'Jamie');
      await server(page, 'gave 2222 to Jamie', async () => (await ways(page))['2222'] === jamie);
      expect(/"move":true/.test((await sent(page))[0][1]), 'the move was not said to be meant');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people unticking the admin’s own card, with one member to get it, asks first', async () => {
      const first = await open(dev.address, phone);
      const jamie = await idOf(first, 'Jamie');
      expect((await ask(first, 'DELETE', `/api/people/${jamie}`))[0] === 204, 'Jamie was not removed');
      const page = await open(dev.address, phone);
      const [sam, alex] = [await idOf(page, 'Sam'), await idOf(page, 'Alex')];
      await fromMenu(page, 'Accounts', 'Accounts');
      await tap(page, 'button.reg', 'Your cards');
      await page.until(`heading_() === 'Your cards' && !!${box('1111')}`, 'the cards');
      await watch(page);
      await page.run(`${box('1111')}.click()`);
      await page.until(`!!document.querySelector('#sheet:not([hidden]) h2')`, 'the question');
      expect((await sheet(page)).includes('Move 1111 to Sam?'), `the question reads ${await sheet(page)}`);
      await press(page, 'Keep it yours');
      await page.settled();
      expect((await ticked(page, '1111')) && !(await sent(page)).length, 'the card was unticked or sent on a no');
      expect((await ways(page))['1111'] === alex, 'the card moved');
      await page.run(`${box('1111')}.click()`);
      await press(page, 'Move it');
      await server(page, 'gave 1111 to Sam', async () => (await ways(page))['1111'] === sam);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people the group over a page’s own cards keeps its name when one is unticked', async () => {
      // With one member to get it, the admin's own card can be unticked on their page.
      const first = await open(dev.address, phone);
      const jamie = await idOf(first, 'Jamie');
      expect((await ask(first, 'DELETE', `/api/people/${jamie}`))[0] === 204, 'Jamie was not removed');
      await finished(first);
      const page = await open(dev.address, phone);
      const heading = () => page.run(`top_().querySelector('h2.lab').textContent`);
      await cardsOf(page, 'Sam');
      expect((await heading()) === 'Sam’s', `over Sam’s cards it reads ${await heading()}`);
      await finished(page);
      const own = await open(dev.address, phone);
      await fromMenu(own, 'Accounts', 'Accounts');
      await tap(own, 'button.reg', 'Your cards');
      await own.until(`heading_() === 'Your cards' && !!${box('1111')}`, 'your cards');
      const mine = () => own.run(`top_().querySelector('h2.lab').textContent`);
      expect((await mine()) === 'Yours', `over your own it reads ${await mine()}`);
      await own.run(`${box('1111')}.click()`);
      await press(own, 'Move it');
      const sam = await idOf(own, 'Sam');
      await server(own, 'gave 1111 to Sam', async () => (await ways(own))['1111'] === sam);
      expect((await mine()) === 'Yours', `with one unticked it reads ${await mine()}`);
      await finished(own);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a card taken since the page was read is asked about, naming who holds it', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Jamie');
      const [sam, jamie] = [await idOf(page, 'Sam'), await idOf(page, 'Jamie')];
      const [status] = await ask(page, 'PATCH', `/api/people/${sam}`, { pays: [{ kind: 'card', last4: '1111', person: sam }] });
      expect(status === 204, `giving 1111 to Sam answered ${status}`);
      await page.run(`${box('1111')}.click()`);
      await page.until(`document.querySelector('#sheet:not([hidden]) h2')?.textContent === 'Move 1111 to Jamie?'`, 'the question');
      expect((await sheet(page)).includes('Keep it Sam’s'), `the question reads ${await sheet(page)}`);
      expect(!(await ticked(page, '1111')), 'the card stayed ticked before the answer');
      await press(page, 'Move it');
      await server(page, 'gave 1111 to Jamie', async () => (await ways(page))['1111'] === jamie);
      expect(await ticked(page, '1111'), 'the card is not ticked');
      await finished(page, ['409 (Conflict)', '409 ']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people leaving while a tick is being saved loses nothing and asks nothing', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      await watch(page);
      await hold(page);
      await page.run(`${box('1111')}.click()`);
      await tap(page, 'button.backto', 'Sam');
      await page.until(`heading_() === 'Sam'`, 'Sam’s page');
      expect((await sheet(page)) === '', 'leaving asked something');
      await page.run(`letGo_()`);
      const sam = await idOf(page, 'Sam');
      await server(page, 'gave 1111 to Sam', async () => (await ways(page))['1111'] === sam);
      await page.until(`top_().innerText.includes('1111')`, 'the card on Sam’s page');
      await finished(page);
    });

    await check('people a tick that is not saved is taken off again, and the next one stays', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      await watch(page);
      await page.run(`window.refuse_ = 1; ${box('3333')}.click()`);
      await page.until(`!${box('3333')}.checked`, 'the tick to be taken off');
      expect((await ways(page))['3333'] !== (await idOf(page, 'Sam')), 'the server took it');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a card just added is listed once', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      await page.run(`(() => { const i = top_().querySelector('input.digits'); i.value = '4444'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const sam = await idOf(page, 'Sam');
      await server(page, 'gave 4444 to Sam', async () => (await ways(page))['4444'] === sam);
      await page.settled();
      await page.run(`(() => { const s = top_().querySelector('input.search'); s.value = '4444'; s.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      const rows = await page.run(`top_().querySelectorAll('[data-way="card/4444"]').length`);
      expect(rows === 1, `4444 is listed ${rows} times`);
      await finished(page);
    });
  });

  const find = (page, text) =>
    page.run(`(() => { const s = top_().querySelector('input.search'); s.value = ${quoted(text)}; s.dispatchEvent(new Event('input', { bubbles: true })); })()`);

  await withState('usual', '', async (dev) => {
    await check('people a list drawn again while a tick is saved shows what became of it', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      await watch(page);
      await hold(page);
      await page.run(`window.refuse_ = 1; ${box('3333')}.click()`);
      await find(page, '3333');
      await page.run(`letGo_()`);
      await page.until(`!${box('3333')}.checked`, 'the tick to be taken off the row drawn again');

      await find(page, '');
      const jamie = await idOf(page, 'Jamie');
      expect((await ask(page, 'PATCH', `/api/people/${jamie}`, { pays: [{ kind: 'card', last4: '1111', person: jamie }] }))[0] === 204, 'Jamie did not get 1111');
      await hold(page);
      await page.run(`${box('1111')}.click()`);
      await find(page, '1111');
      await page.run(`letGo_()`);
      await page.until(`!!document.querySelector('#sheet:not([hidden]) h2')`, 'the question');
      await press(page, 'Keep it Jamie’s');
      await page.settled();
      expect(!(await ticked(page, '1111')), 'Jamie’s card stayed ticked after a no');
      await finished(page, ['409 (Conflict)', '409 ']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people direct debits refused after the page was left are named', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Jamie');
      const sam = await idOf(page, 'Sam');
      expect((await ask(page, 'PATCH', `/api/people/${sam}`, { pays: [{ kind: 'debit', last4: '', person: sam }] }))[0] === 204, 'Sam did not get them');
      await watch(page);
      await hold(page);
      await page.run(`top_().querySelector('[data-way="debit/"] input').click()`);
      await tap(page, 'button.backto', 'Jamie');
      await page.run(`letGo_()`);
      await page.until(`document.body.innerText.includes('Not saved. Direct debits are Sam’s.')`, 'what was refused');
      await finished(page, ['409 (Conflict)', '409 ']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a list drawn again after Settings was read again keeps the newest tick', async () => {
      const page = await open(dev.address, phone);
      await cardsOf(page, 'Sam');
      await watch(page);
      const sam = await idOf(page, 'Sam');
      await page.run(`${box('1111')}.click()`);
      await server(page, 'gave 1111 to Sam', async () => (await ways(page))['1111'] === sam);
      await page.settled();
      await hold(page);
      await page.run(`${box('3333')}.click()`);
      await find(page, '3333');
      expect(await ticked(page, '3333'), '3333 is drawn unticked');
      await page.run(`letGo_()`);
      await server(page, 'gave 3333 to Sam', async () => (await ways(page))['3333'] === sam);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a quick second pick is not undone by the first one failing', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`!!top_().querySelector('input[value=KZT]')`, 'the currencies');
      await watch(page);
      await page.run(`window.refuse_ = 1; ['KZT', 'GBP'].forEach((code) => top_().querySelector('input[value=' + code + ']').click())`);
      await server(page, 'took pounds', async () => (await asJson(page, '/api/profile')).person.currency === 'GBP');
      await page.settled();
      expect(await page.run(`top_().querySelector('input[value=GBP]').checked`), 'pounds are not ticked');
      await finished(page);
    });

    await check('people an empty name says why, and a name is saved by Enter', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`!!top_().querySelector('[aria-label="Change your name"]')`, 'the pencil');
      await rename(page, 'Change your name', '  \u200b ');
      expect((await page.run(`top_().innerText`)).includes('Enter a name of 1 to 30 characters.'), 'nothing says why');
      expect(await page.run(`!!top_().querySelector('input.titleedit')`), 'the field closed');
      await page.run(`top_().querySelector('input.titleedit').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
      await rename(page, 'Change your name', 'Alexandra');
      await server(page, 'took the name', async () => (await asJson(page, '/api/profile')).person.name === 'Alexandra');
      await page.until(`top_().innerText.includes('Alexandra')`, 'the new name');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people each way back names the page it goes to', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      expect((await backWord(page)) === 'Budget', `Settings leads back to ${await backWord(page)}`);
      await tap(page, 'button.row', 'Sam');
      await page.until(`heading_() === 'Sam'`, 'Sam');
      expect((await backWord(page)) === 'Settings', `Sam leads back to ${await backWord(page)}`);
      await tap(page, 'button.row', 'Cards');
      await page.until(`heading_() === 'Sam’s cards'`, 'the cards');
      expect((await backWord(page)) === 'Sam', `the cards lead back to ${await backWord(page)}`);
      await finished(page);
    });

    await check('people a line being typed in stays while another line’s save is answered', async () => {
      const page = await open(dev.address, phone);
      await person(page, 'Sam');
      await watch(page);
      await hold(page);
      await rename(page, 'Change Sam’s name', 'Samuel');
      await page.run(`top_().querySelector('[aria-label="Change Sam’s email address"]').click()`);
      await page.run(`[...top_().querySelectorAll('input.titleedit')].at(-1).value = 'typed@example.com'`);
      await page.run(`letGo_()`);
      await server(page, 'took the name', async () => (await asJson(page, '/api/settings')).people.some((p) => p.name === 'Samuel'));
      await pause(500);
      const held = await page.run(`[...top_().querySelectorAll('input.titleedit')].map((i) => i.value)`);
      expect(held.includes('typed@example.com'), `the fields hold ${held}`);
      await finished(page);
    });

    await check('people the address for Claude is copied from the profile, or marked where the browser refuses', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      const wanted = `${new URL(dev.address).origin}/mcp`;
      const button = `top_().querySelector('[aria-label="Copy the address for Claude"]')`;
      const copy = `${button}.click()`;
      await page.until(`!!${button}`, 'the Copy button');
      await page.run(`navigator.clipboard.writeText = async (text) => void (window.copied_ = text)`);
      await page.run(copy);
      await page.until(`document.getElementById('toast').textContent.includes('Address copied')`, 'the word that it is copied');
      expect((await page.run(`copied_`)) === wanted, `copied ${await page.run(`copied_`)}`);
      await page.run(`navigator.clipboard.writeText = async () => { throw new DOMException('no', 'NotAllowedError'); }`);
      await page.run(copy);
      await page.until(`String(getSelection()) === ${quoted(wanted)}`, 'the address to be marked');
      await finished(page);
    });

    await check('people a time zone is saved when picked, and the page it came from shows it', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await tap(page, 'button.row', 'Time zone');
      await page.until(`heading_() === 'Time zone'`, 'the zones');
      expect((await backWord(page)) === 'Your profile', `the zones lead back to ${await backWord(page)}`);
      await page.run(`top_().querySelector('input[value="Asia/Tokyo"]').click()`);
      await server(page, 'took Tokyo', async () => (await asJson(page, '/api/profile')).person.timeZone === 'Asia/Tokyo');
      await tap(page, 'button.backto', 'Your profile');
      await page.until(`heading_() === 'Your profile' && top_().innerText.includes('Asia/Tokyo')`, 'Tokyo on the profile');
      expect((await backWord(page)) === 'Budget', `the profile leads back to ${await backWord(page)}`);
      await finished(page);
    });
  });

  await withState('usual', 'sam', async (dev) => {
    await check('people a member is shown their own cards, with nothing to press, and nothing of the admin’s', async () => {
      const page = await open(dev.address, phone);
      await fromMenu(page, 'Accounts', 'Accounts');
      await tap(page, 'button.reg', 'Your cards');
      await page.until(`heading_() === 'Your cards' && !!top_().querySelector('.ways .row')`, 'the cards');
      const text = await page.run(`top_().innerText`);
      expect(text.includes('2222') && !/1111|3333/.test(text), `the cards page reads ${text}`);
      expect(await page.run(`!top_().querySelector('input, .ways button')`), 'there is something to press');
      expect((await ask(page, 'GET', '/api/settings'))[0] === 403, 'a member reads Settings');
      await finished(page, ['403 (Forbidden)', '403 ']);
    });

    await check('people a member’s card with no use within their look-back says nothing of when it was used', async () => {
      const page = await open(dev.address, phone);
      // Cookies are not kept apart by port, so it is taken off again for the checks that follow.
      const signIn = (cookie) => page.run(`document.cookie = 'dev-as=${cookie}; path=/'`);
      await signIn('alex@example.com');
      const sam = await idOf(page, 'Sam');
      const [status] = await ask(page, 'PATCH', `/api/people/${sam}`, { pays: [{ kind: 'card', last4: '4444', person: sam }] });
      expect(status === 204, `giving 4444 to Sam answered ${status}`);
      await signIn('; max-age=0');
      await fromMenu(page, 'Accounts', 'Accounts');
      await tap(page, 'button.reg', 'Your cards');
      await page.until(`heading_() === 'Your cards' && top_().innerText.includes('4444')`, 'the cards');
      const text = await page.run(`top_().innerText`);
      expect(!text.includes('Not used yet'), `the cards page reads ${text}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people removing someone lists only what goes with them', async () => {
      const page = await open(dev.address, phone);
      await person(page, 'Sam');
      await tap(page, 'button.leave', 'Remove Sam');
      await page.until(`!!document.querySelector('#sheet:not([hidden]) .losses')`, 'the list');
      const text = await sheet(page);
      expect(/Card 2222 becomes yours/.test(text), `the question reads ${text}`);
      expect(text.includes('Goals that are only theirs become yours'), `the question reads ${text}`);
      expect(!/account/i.test(text), `an account is named though Sam owns none: ${text}`);
      await finished(page);
    });

    // Sam gets another name here, so the checks after it have a household of their own.
    await check('people removing someone names every way of paying that comes back', async () => {
      const page = await open(dev.address, phone);
      const sam = await idOf(page, 'Sam');
      const pays = ['debit', 'transfer'].map((kind) => ({ kind, last4: '', person: sam }));
      expect((await ask(page, 'PATCH', `/api/people/${sam}`, { pays }))[0] === 204, 'Sam did not get them');
      await person(page, 'Sam');
      // No card here was last used before tracking began, so one is added to what Settings answers.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (!String(url).endsWith('/api/settings')) return answer;
          const settings = await answer.json();
          settings.olderWays = [{ last4: '9999', network: 'visa', person: ${sam} }];
          return new Response(JSON.stringify(settings), { status: answer.status, headers: answer.headers });
        };
      })()`);
      await rename(page, 'Change Sam’s name', 'Samuel');
      await page.settled();
      await tap(page, 'button.leave', 'Remove Samuel');
      await page.until(`!!document.querySelector('#sheet:not([hidden]) .losses')`, 'the list');
      const text = await sheet(page);
      expect(text.includes('Cards 2222 and 9999, direct debits and bank transfers become yours'), `the question reads ${text}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a tick draws itself for a press, and not when the page is drawn', async () => {
      const page = await open(dev.address, phone);
      const drawing = (mark) => `top_().querySelector(${quoted(mark)}).getAnimations().length`;
      await cardsOf(page, 'Sam');
      const card = `${box('1111')}`;
      const cardTick = `${card}.closest('label').querySelector('.tickbox path').getAnimations().length`;
      const ticked = `top_().querySelector('.way :checked ~ .tickbox path').getAnimations().length`;
      expect((await page.run(ticked)) === 0, 'a card’s tick drew itself as the page came');
      await page.run(`${card}.click()`);
      expect((await page.run(cardTick)) === 1, 'a card’s tick did not draw itself when pressed');

      await person(page, 'Sam');
      await page.until(`!!top_().querySelector('.sw-tick')`, 'the list of what Sam sees');
      const look = '.sw-tick input:not(:disabled):checked ~ .tickbox path';
      const unticked = '.sw-tick input:not(:checked)';
      expect((await page.run(`top_().querySelectorAll(${quoted(look)}).length`)) === 0, 'somebody is ticked before the press');
      await page.run(`top_().querySelector(${quoted(unticked)}).click()`);
      expect((await page.run(drawing(look))) === 1, 'the tick did not draw itself when pressed');
      await page.settled();
      await page.until(`${drawing(look)} === 0`, 'the tick to be drawn');
      await rename(page, 'Change Sam’s name', 'Samuel');
      await page.settled();
      await page.until(`!top_().querySelector('input.titleedit')`, 'the field to go');
      expect((await page.run(drawing(look))) === 0, 'the tick drew itself again after the rename');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people a name being saved says so in its row', async () => {
      const page = await open(dev.address, phone);
      await person(page, 'Sam');
      await watch(page);
      const row = `top_().querySelector('[data-go="edit/Name"]').closest('.row').innerText`;
      await hold(page);
      await rename(page, 'Change Sam’s name', 'Samuel');
      await page.until(`sent_.length === 1`, 'the save');
      expect((await page.run(`top_().querySelector('.row.edit').innerText`)).includes('Saving…'), 'nothing says it is saving');
      await page.run(`window.letGo_()`);
      await page.until(`!top_().querySelector('input.titleedit')`, 'the field to go');
      const after = await page.run(row);
      expect(after.includes('Name') && after.includes('Samuel') && !after.includes('Saving'), `the row reads ${after}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people removing someone names an account a bank renewal left out', async () => {
      const page = await open(dev.address, phone);
      const sam = await idOf(page, 'Sam');
      await person(page, 'Sam');
      // No account here was left out by a renewal, so one is added to what Settings answers.
      await page.run(`(() => {
        const send = window.fetch;
        window.fetch = async (url, options) => {
          const answer = await send(url, options);
          if (!String(url).endsWith('/api/settings')) return answer;
          const settings = await answer.json();
          settings.banks[0].gone = [{ id: 'gone', name: 'Old Pot', owner: ${sam} }];
          return new Response(JSON.stringify(settings), { status: answer.status, headers: answer.headers });
        };
      })()`);
      await rename(page, 'Change Sam’s name', 'Sammy');
      await page.settled();
      await tap(page, 'button.leave', 'Remove Sammy');
      await page.until(`!!document.querySelector('#sheet:not([hidden]) .losses')`, 'the list');
      const text = await sheet(page);
      expect(/without its notes, receipts and categories\s+Old Pot/.test(text), `the question reads ${text}`);
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people adding someone with a card that is another’s asks first, and sends nothing on a no', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      await page.run(`top_().querySelector('[data-go="add/"]').click()`);
      await page.until(`heading_() === 'Add a person'`, 'the form');
      await watch(page);
      await type(page, 'input[name=name]', 'Kim');
      await type(page, 'input[name=email]', 'kim@example.com');
      await type(page, 'input[name=last4]', '2222');
      await page.run(`top_().querySelector('form').requestSubmit()`);
      await page.until(`document.querySelector('#sheet:not([hidden]) h2')?.textContent === 'Move 2222 to Kim?'`, 'the question');
      await press(page, 'Keep it Sam’s');
      await page.settled();
      expect(!(await sent(page)).length, 'something was sent on a no');
      await page.run(`top_().querySelector('form').requestSubmit()`);
      await press(page, 'Move it');
      await server(page, 'added Kim', async () => (await asJson(page, '/api/settings')).people.some((p) => p.name === 'Kim'));
      expect((await ways(page))['2222'] === (await idOf(page, 'Kim')), 'the card did not move');
      await finished(page);
    });
  });

  await withState('setup-people', '', async (dev) => {
    await check('people setup asks before a card moves to someone new', async () => {
      const page = await open(dev.address, phone);
      await tap(page, 'button.row', 'Add a person', 'document');
      await page.until(`!!document.querySelector('input[name=last4]')`, 'the form');
      await watch(page);
      const fill = (name, value) => page.run(`(() => { const i = [...document.querySelectorAll('input[name=${name}]')].at(-1); i.value = ${quoted(value)}; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await fill('name', 'Kim');
      await fill('email', 'kim@example.com');
      await fill('last4', '2222');
      const submit = `[...document.querySelectorAll('form')].at(-1).requestSubmit()`;
      await page.run(submit);
      await page.until(`[...document.querySelectorAll('.note.sure')].some((n) => n.textContent.includes('Move 2222 to Kim?'))`, 'the question');
      expect(!(await sent(page)).length, 'something was sent before the answer');
      await page.run(`[...document.querySelectorAll('.note.sure button')].find((b) => b.textContent === 'Move it').click()`);
      await server(page, 'added Kim', async () => (await asJson(page, '/api/setup')).settings.people.some((p) => p.name === 'Kim'));
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('people the page of one with another currency opens, and theirs is picked there', async () => {
      const page = await open(dev.address, phone);
      const sam = await idOf(page, 'Sam');
      expect((await ask(page, 'PATCH', `/api/people/${sam}`, { currency: 'KZT' }))[0] === 204, 'Sam did not get tenge');
      // Set behind the page’s back, so the page is loaded anew.
      await reload(page);
      const theirs = async () => (await asJson(page, '/api/settings')).people.find((p) => p.id === sam).currency || '';
      const coin = (code) => `top_().querySelector('input[name=currency][value=${code}]')`;
      const opened = async (name, code) => {
        await person(page, name);
        expect(await page.run(`!!${coin(code)}?.checked`), `${code} is not picked for ${name}`);
        expect(await page.run(`!top_().querySelector('.rate').offsetParent`), `${name}’s page says a rate`);
      };

      await opened('Jamie', 'EUR');
      await tap(page, 'button.backto', 'Settings');
      await page.until(`heading_() === 'Settings'`, 'Settings again');

      await opened('Sam', 'KZT');
      await page.run(`${coin('EUR')}.click()`);
      await server(page, 'took euros', async () => (await theirs()) === '');
      await page.settled();
      await page.run(`${coin('KZT')}.click()`);
      await server(page, 'took tenge back', async () => (await theirs()) === 'KZT');
      await page.settled();

      await watch(page);
      await page.run(`window.refuse_ = 1; ${coin('EUR')}.click()`);
      await page.until(`${coin('KZT')}.checked`, 'tenge to be picked again after the failed save');
      expect((await theirs()) === 'KZT', 'the refused pick was saved');
      await finished(page);
    });
  });

  await withState('setup-people', '', async (dev) => {
    await check('people setup leaves a card that has moved since with whoever has it', async () => {
      const page = await open(dev.address, phone);
      await tap(page, 'button.row', 'Sam', 'document');
      await page.until(`!!document.querySelector('input[name=last4]')?.value`, 'Sam’s card');
      const [status] = await ask(page, 'POST', '/api/people', { name: 'Kim', email: 'kim@example.com', lookBack: 'period', last4: '2222', move: true });
      expect(status === 204, `adding Kim answered ${status}`);
      await page.run(`(() => { const i = document.querySelector('input[name=last4]'); i.value = ''; i.dispatchEvent(new Event('input', { bubbles: true })); i.form.requestSubmit(); })()`);
      await page.until(`!document.querySelector('input[name=last4]')`, 'the form to be saved');
      const { people, ways } = (await asJson(page, '/api/setup')).settings;
      const kim = people.find((one) => one.name === 'Kim').id;
      expect(ways.find((way) => way.last4 === '2222').person === kim, 'the card left Kim');
      await finished(page, ['409 (Conflict)', '409 ']);
    });
  });

  await withState('several-accounts', '', async (dev) => {
    const seen = `[...top_().querySelectorAll('.sw-sees-list .sw-tick')]`;
    const tickOf = (name) => `${seen}.find((row) => row.querySelector('b').textContent === ${quoted(name)}).querySelector('input')`;
    const samsPage = async (page) => {
      await inSettings(page);
      // By the person's own row: a bank's name can hold theirs.
      await tap(page, '[data-go^="person/"]', 'Sam');
      await page.until(`${seen}.length > 3`, 'what Sam sees');
    };
    const viewersOf = async (page, name) => {
      const { accounts, assets } = await asJson(page, '/api/accounts');
      return [...accounts, ...(assets || [])].find((one) => one.name === name).viewers;
    };

    await check('people what Sam sees is one list, accounts first, and a tick is saved at once', async () => {
      const page = await open(dev.address, phone);
      await samsPage(page);
      const lists = await page.run(`top_().querySelectorAll('.sw-sees-list .facts, .sw-sees-list h3').length`);
      expect(lists === 1, `the list is in ${lists} parts`);
      const { accounts, assets } = await asJson(page, '/api/accounts');
      const ticked = await page.run(`${seen}.map((row) => row.querySelector('input').value)`);
      const listed = [...accounts, ...assets].filter((one) => one.mine).map((one) => one.id);
      expect(String([...ticked].sort()) === String(listed.sort()), `the ticks are for ${ticked}`);
      const byHand = ticked.map((id) => assets.some((one) => one.id === id));
      expect(byHand.includes(true) && String(byHand) === String([...byHand].sort()), `things kept by hand stand among the accounts: ${ticked}`);
      const text = await page.run(`top_().querySelector('.sw-sees-list').innerText`);
      expect(/Sam’s own/.test(text), `Sam’s own account is not there: ${text}`);
      expect(!/[€$£₸]\s?\d/.test(text), `the list gives an amount: ${text}`);
      const sam = await idOf(page, 'Sam');
      await page.run(`${tickOf('Savings')}.click()`);
      await server(page, 'gave Sam the savings', async () => (await viewersOf(page, 'Savings')).includes(sam));
      await page.run(`${tickOf('Savings')}.click()`);
      await server(page, 'took the savings back', async () => !(await viewersOf(page, 'Savings')).includes(sam));
      await finished(page);
    });

    await check('people a tick on a list that changed elsewhere goes back, says so, and works on the next press', async () => {
      const page = await open(dev.address, phone);
      await samsPage(page);
      const sam = await idOf(page, 'Sam');
      const { accounts } = await asJson(page, '/api/accounts');
      const current = accounts.find((one) => one.name === 'Current account');
      const path = `/api/accounts/${encodeURIComponent(current.id)}/viewers`;
      const [status] = await ask(page, 'PUT', path, { people: [sam], was: [], counted: false, counts: false });
      expect(status === 204, `the change behind the page answered ${status}`);
      await page.run(`${tickOf('Current account')}.click()`);
      await page.until(`document.body.innerText.includes('Not saved.')`, 'the refusal');
      await page.until(`${tickOf('Current account')}.checked`, 'the list to show what the server has');
      await page.run(`${tickOf('Current account')}.click()`);
      await server(page, 'took Sam off', async () => !(await viewersOf(page, 'Current account')).includes(sam));
      await finished(page, ['409 (Conflict)', '409 ']);
    });

    await check('people a tick on what Sam sees that is not saved goes back', async () => {
      const page = await open(dev.address, phone);
      await samsPage(page);
      await watch(page);
      const before = await page.run(`${tickOf('Savings')}.checked`);
      await page.run(`window.refuse_ = 1; ${tickOf('Savings')}.click()`);
      await page.until(`document.body.innerText.includes('Not saved.')`, 'the refusal');
      await page.until(`${tickOf('Savings')}.checked === ${before}`, 'the tick to go back');
      await finished(page);
    });

    // Changes made while an earlier one is still being saved: the page ends as the server has it.
    for (const [what, renamed, refusal] of [
      ['a name, a tick and a look-back', true, ''],
      ['a name, a tick that is not saved and a look-back', true, `throw new TypeError('gone')`],
      // The list is read again after this one, with the look-back still on its way.
      ['a tick on a list that changed elsewhere and a look-back', false, `return new Response('{"code":"changed"}', { status: 409 })`],
    ])
      await check(`people ${what}, pressed one on another, are shown as the server has them`, async () => {
        const page = await open(dev.address, phone);
        await samsPage(page);
        await page.run(`(() => {
          const send = window.fetch;
          window.fetch = async (url, options) => {
            if (!options?.method || options.method === 'GET') return send(url, options);
            await new Promise((go) => setTimeout(go, 400));
            if (String(url).endsWith('/viewers')) { ${refusal} }
            return send(url, options);
          };
        })()`);
        const stored = async () => (await asJson(page, '/api/settings')).people.find((one) => !one.admin);
        const old = await stored();
        const sam = old.id;
        const look = old.lookBack === '3m' ? '12m' : '3m';
        const name = renamed ? `${old.name}a` : old.name;
        const had = (await viewersOf(page, 'Savings')).includes(sam);
        if (renamed) await rename(page, `Change ${old.name}’s name`, name);
        await page.run(`${tickOf('Savings')}.click(); top_().querySelector('input[name=lookBack][value="${look}"]').click()`);
        await server(page, 'took the changes', async () => {
          const now = await stored();
          return now.name === name && now.lookBack === look;
        });
        await page.settled();
        await pause(500);
        const has = (await viewersOf(page, 'Savings')).includes(sam);
        expect(has === (refusal ? had : !had), `the server ${has ? 'shares' : 'does not share'} the savings`);
        expect((await page.run(`${tickOf('Savings')}.checked`)) === has, `the tick says ${!has}, the server ${has}`);
        expect((await page.run('heading_()')) === name, `the page is headed ${await page.run('heading_()')}`);
        const shown = await page.run(`top_().querySelector('input[name=lookBack]:checked').value`);
        expect(shown === look, `the look-back shown is ${shown}, the one saved ${look}`);
        // Put back for the next one.
        await ask(page, 'PATCH', `/api/people/${sam}`, { name: old.name, lookBack: old.lookBack });
        if (!refusal) {
          await page.run(`${tickOf('Savings')}.click()`);
          await server(page, 'had the tick undone', async () => (await viewersOf(page, 'Savings')).includes(sam) === had);
        }
        await finished(page, refusal.includes('409') ? ['409 (Conflict)', '409 '] : []);
      });

    await check('people how far back somebody sees is chosen by the arrow keys', async () => {
      const page = await open(dev.address, phone);
      await samsPage(page);
      const look = async () => (await asJson(page, '/api/settings')).people.find((one) => one.name === 'Sam').lookBack;
      await page.run(`top_().querySelector('input[name=lookBack][value="1m"]').focus()`);
      for (const type of ['keyDown', 'keyUp'])
        await page.send('Input.dispatchKeyEvent', { type, key: 'ArrowLeft', code: 'ArrowLeft', windowsVirtualKeyCode: 37 });
      await server(page, 'took three months', async () => (await look()) === '3m');
      expect((await page.run(`top_().querySelector('.sw-reach-said').textContent`)).includes('3 months'), 'the words did not follow');
      await finished(page);
    });
  });

  await withState('several-accounts', 'sam', async (dev) => {
    await check('people a member’s profile has no slider and nothing of the admin’s', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.weather') && !!top_().querySelector('.sw-about')`, 'the profile');
      expect(!(await page.run(`!!top_().querySelector('.sw-reach, .sw-sees-list, button.leave')`)), 'a member got the admin’s controls');
      await finished(page);
    });
  });

  await withState('no-rate', '', async (dev) => {
    await check('people with no rate the profile says amounts stay as they are', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`/No rate for .+ yet, so amounts stay in euros/.test(top_().innerText)`, 'the note');
      await finished(page);
    });
  });
}

// Your profile and the time zone.
async function profile({
  withState, check, open, finished, phone, fits, expect, tap, snap, inProfile, asJson,
}) {
  await withState('usual', '', async (dev) => {
    await check('the profile opens from the menu', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
      await page.until(`heading_() === 'Your profile' && !!byText_('.row.edit', 'Alex', top_())`, 'the profile');
      await page.until(`!!byText_('button.row', 'Time zone', top_())`, 'the time zone row');
      await fits(page);
      await finished(page);
    });
  });

  await withState('usual', 'sam', async (dev) => {
    await check('the profile of a member does not hold the categories', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await snap(page, 'member-profile');
      expect(!(await page.run(`!!byText_('button.row', 'Categories')`)), 'the profile still leads to the categories');
      await finished(page);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('a person chooses their time zone from their profile', async () => {
      const page = await open(dev.address, phone);
      await page.until(`!!document.querySelector('button.me')`, 'the page');
      await page.run(`document.querySelector('button.me').click()`);
      await page.until(`!!byText_('[role=menuitem]', 'Your profile')`, 'the menu');
      await page.run(`byText_('[role=menuitem]', 'Your profile').click()`);
      await page.until(`heading_() === 'Your profile'`, 'the profile');
      await tap(page, 'button.row', 'Time zone');
      await page.until(`heading_() === 'Time zone'`, 'the time zone picker');
      expect(/Automatic/.test(await page.run(`top_().innerText`)), 'the picker does not offer automatic');
      await tap(page, 'label.way', 'Asia/Tokyo');
      await fits(page);
      await tap(page, 'button.backto', 'Your profile');
      await page.until(`heading_() === 'Your profile' && /Asia\\/Tokyo/.test(top_().innerText)`, 'the chosen zone on the profile');
      const profile = await asJson(page, '/api/profile');
      expect(profile.person.timeZone === 'Asia/Tokyo', `the profile saved ${profile.person.timeZone}`);
      await tap(page, 'button.row', 'Time zone');
      await page.until(`heading_() === 'Time zone'`, 'the time zone picker');
      await tap(page, 'label.way', 'Automatic');
      await tap(page, 'button.backto', 'Your profile');
      await page.until(`heading_() === 'Your profile' && /Automatic/.test(top_().innerText)`, 'automatic again');
      const cleared = await asJson(page, '/api/profile');
      expect(cleared.person.timeZone === '', `the profile kept ${cleared.person.timeZone}`);
      await fits(page);
      await finished(page);
    });
  });
}

// A choice or a name that the server never got.
async function signedOutOrUnsaved({
  withState, check, open, finished, phone, expect, tap, type, pause, inProfile, inSettings, asJson,
}) {
  await withState('usual', '', async (dev) => {
    await check('settings a choice about a person after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inSettings(page);
      const who = (await asJson(page, '/api/settings')).people.find((one) => !one.admin);
      await page.run(`budget.push('person', ${who.id})`);
      await page.until(`!!top_().querySelector('input[name=lookBack]')`, 'the person');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('input[name=lookBack]:not(:checked)').click()`);
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });

    await check('settings a choice in the profile after the sign-in ran out is told, not lost', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('input[value=KZT]')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await tap(page, 'label', 'KZT');
      await toldThenSignsIn(page, { expect, pause, said: '#toast.on' });
      await finished(page, ['403']);
    });
  });

  await withState('usual', '', async (dev) => {
    await check('settings a name that could not be saved is still there on coming back', async () => {
      const page = await open(dev.address, phone);
      await inProfile(page);
      await page.until(`heading_() === 'Your profile' && !!top_().querySelector('.row.edit button')`, 'the profile');
      await canExpire(page);
      await expire(page, 'writes');
      await page.run(`top_().querySelector('.row.edit button').click()`);
      await type(page, 'input.titleedit', 'Robin');
      await page.run(`top_().querySelector('input.titleedit').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`);
      await page.until(`!!top_().querySelector('input.titleedit[data-unsaved]')`, 'the name kept in its field');
      const loads = page.loads;
      // The message has been read and has faded.
      await page.run(`document.getElementById('toast').classList.remove('on')`);
      await later(page);
      await expire(page, 'all');
      await page.run('void budget.reread()');
      await pause(1000);
      // Over a name in its field the browser asks before it loads the page, where one that asks nothing just does.
      const asked = await page.send('Page.handleJavaScriptDialog', { accept: false }).then(() => true, () => false);
      expect(!asked && page.loads === loads, 'coming back loaded the page over the typed name');
      expect((await page.run(`top_().querySelector('input.titleedit')?.value`)) === 'Robin', 'the typed name is gone');
      await finished(page, ['403']);
    });
  });
}

// Removing a person, and what goes with them.
async function removing({
  withState, check, open, finished, phone, expect, tap, quoted, inSettings, asJson,
}) {
  await withState('several-accounts', '', async (dev) => {
    await check('prices removing a person takes what was theirs alone and gives their accounts back', async () => {
      const sam = async (path, method = 'GET', body) => {
        const answer = await fetch(dev.site + path, {
          method,
          headers: { Cookie: 'dev-as=sam@example.com', 'Content-Type': 'application/json' },
          body: body && JSON.stringify(body),
        });
        const said = await answer.text();
        expect(answer.ok, `${method} ${path} answered ${answer.status}: ${said}`);
        return said && JSON.parse(said);
      };
      const page = await open(dev.address, phone);
      const before = await asJson(page, '/api/accounts');
      const dollars = before.accounts.find((a) => a.name === 'Dollar savings').id;
      const { people } = await asJson(page, `/api/accounts/${encodeURIComponent(dollars)}`);
      const alexID = people.find((one) => one.name === 'Alex').id;
      const own = (await sam('/api/accounts')).accounts.find((a) => a.name === 'Pocket money').id;
      const entries = `/api/accounts/${encodeURIComponent(own)}/entries`;
      const noted = (await sam(entries)).entries[0].id;
      await sam(`/api/purchases/${encodeURIComponent(noted)}/note`, 'PUT', { note: 'Only for me' });
      const thing = await sam('/api/assets', 'POST', { kind: 'cash', name: 'Coin jar', currency: 'EUR', amount: 1500 });
      await sam(`/api/assets/${encodeURIComponent(thing.id)}/viewers`, 'PUT', { people: [alexID], was: [] });
      await sam('/api/plan/viewers', 'PUT', { people: [alexID], was: [] });
      expect((await asJson(page, '/api/accounts')).assets.some((a) => a.name === 'Coin jar'), 'the thing is not shared');

      await inSettings(page);
      await tap(page, 'button[data-go^="person/"]', 'Sam');
      await tap(page, 'button.quiet', 'Remove Sam');
      await page.until(`/back to you, without (its|their) notes, receipts and categories/.test(document.querySelector('#sheet:not([hidden]) .losses')?.innerText)`, 'what is told');
      await tap(page, 'button', 'Remove Sam', 'document');
      await page.until(`heading_() === 'Settings' && !byText_('button[data-go^="person/"]', 'Sam', top_())`, 'Sam to be gone');

      const after = await asJson(page, '/api/accounts');
      expect(!after.assets.some((a) => a.name === 'Coin jar'), 'the thing they kept by hand is left');
      const back = after.accounts.find((a) => a.id === own);
      expect(back?.mine && !back.counts && !back.viewers?.length, `their account came back as ${quoted(back)}`);
      const left = (await asJson(page, entries)).entries.find((e) => e.id === noted);
      expect(left && !left.note, `its transaction holds ${quoted(left)}`);
      expect(!after.accounts.find((a) => a.id === dollars).viewers?.length, 'they are still ticked on an account');
      await finished(page, ['404']);
    });
  });
}
