// A sign-in that has run out, as the page meets it: an empty 403. 'writes' or 'all' are refused, as kept in
// the session, so that the page loaded again is refused as well.
const STUB = `(() => {
  const send = window.fetch;
  window.fetch = (url, options) => {
    const dead = sessionStorage.getItem('dead_');
    const write = (options?.method || 'GET') !== 'GET';
    return dead === 'all' || (dead === 'writes' && write) ? Promise.resolve(new Response('', { status: 403 })) : send(url, options);
  };
})()`;

export const expire = (page, what) => page.run(`sessionStorage.setItem('dead_', '${what}')`);

// Past the time a message is given to be read, without waiting for it.
export const later = (page) => page.run(`{ const now = Date.now; Date.now = () => now() + 9000; }`);

// What was just done is told as not saved and the page stays; a read refused at once leaves it there to be
// read; some seconds on, a read leads to the sign-in, and once only.
export async function toldThenSignsIn(page, { expect, pause, said }) {
  const loads = page.loads;
  await page.until(`[...document.querySelectorAll(${JSON.stringify(said)})].some((e) => e.getClientRects().length && e.textContent.includes('Your sign-in has run out'))`, 'it to say the sign-in has run out');
  await pause(500);
  expect(page.loads === loads, 'the write loaded the page again');
  await expire(page, 'all');
  // Not waited for: a read that loads the page never settles.
  await page.run('void budget.reread()');
  await pause(700);
  expect(page.loads === loads, 'a read loaded the page over the message');
  await later(page);
  await page.run('void budget.reread()');
  await page.until(() => page.loads > loads, 'a read to lead to the sign-in');
  await pause(1500);
  expect(page.loads === loads + 1, `the page loaded ${page.loads - loads} times`);
}

export async function canExpire(page) {
  await page.send('Page.addScriptToEvaluateOnNewDocument', { source: STUB });
  await page.run(STUB);
}
