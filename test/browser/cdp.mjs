// Drives an installed Chrome through the DevTools protocol, and starts the development program, with
// nothing but Node itself.
import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';

const WAIT = 15000;
// The program makes its whole state before it gives its address, which a busy machine can take long over.
const START = 60000;

// What was started and made here, so that none of it outlives the run, however the run ends.
const children = new Map(); // each with the signal it is sent if the run dies before ending it
const folders = new Set();

// tempFolder makes a folder that is removed with removeFolder, or else as the run ends. Its name says which
// process made it, so that a later run can tell one left behind. A new prefix joins LEFT_BEHIND.
export function tempFolder(prefix) {
  const folder = mkdtempSync(join(tmpdir(), `${prefix}${process.pid}-`));
  folders.add(folder);
  return folder;
}

// A process that is only just ending can still write into its folder, so the removal is tried again; a folder
// left behind is better than a run that dies here with its programs still running.
export function removeFolder(folder) {
  for (let tries = 1; ; tries++) {
    try {
      rmSync(folder, { recursive: true, force: true });
      folders.delete(folder);
      return;
    } catch (err) {
      if (tries === 30) return console.log(`could not remove ${folder}: ${err.message}`);
      // Waits without giving up the turn, as nothing else runs while the program is ending.
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 100);
    }
  }
}

// A run that is killed outright removes nothing, so each run removes what the dead ones left.
const LEFT_BEHIND = /^budget-(?:browser|chrome)-(\d+)-\w{6}$/;
for (const name of readdirSync(tmpdir())) {
  const owner = name.match(LEFT_BEHIND)?.[1];
  if (!owner || !gone(Number(owner))) continue;
  const folder = join(tmpdir(), name);
  // What a killed run started goes on running, and its Chrome would write the folder again.
  spawnSync('pkill', ['-KILL', '-f', '--', `--user-data-dir=${folder}`]);
  // Asked rather than killed, so that it removes its own folder.
  spawnSync('pkill', ['-INT', '-f', '--', `^${folder}/dev `]);
  removeFolder(folder);
}

// gone says that no process has this id. One that is another user's answers too, and is not gone.
function gone(pid) {
  try {
    process.kill(pid, 0);
    return false;
  } catch (err) {
    return err.code === 'ESRCH';
  }
}

function start(command, args, options, last) {
  const child = spawn(command, args, options);
  children.set(child, last);
  child.once('exit', () => children.delete(child));
  // Its pipes close only once everything it started, which holds them too, has gone.
  child.over = new Promise((resolve) => child.once('close', resolve));
  return child;
}

// end asks a process to stop, kills it if it will not, and is over once it has gone.
async function end(child, signal) {
  if (child.pid === undefined) return;
  child.kill(signal);
  const timers = [setTimeout(() => child.kill('SIGKILL'), 5000)];
  await Promise.race([child.over, new Promise((resolve) => timers.push(setTimeout(resolve, 10000)))]);
  timers.forEach(clearTimeout);
}

process.on('exit', () => {
  for (const [child, last] of children) child.kill(last);
  for (const folder of folders) removeFolder(folder);
});
for (const [signal, number] of [['SIGHUP', 1], ['SIGINT', 2], ['SIGTERM', 15]]) {
  process.once(signal, () => process.exit(128 + number));
}

export function findChrome() {
  if (process.env.CHROME) return process.env.CHROME;
  for (const path of [
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
  ]) {
    if (existsSync(path)) return path;
  }
  for (const name of ['google-chrome', 'google-chrome-stable', 'chromium', 'chromium-browser']) {
    const found = spawnSync('sh', ['-c', `command -v ${name}`], { encoding: 'utf8' });
    if (found.status === 0) return found.stdout.trim();
  }
  return '';
}

// lineMatching reads a stream line by line until one matches, and gives the match.
function lineMatching(stream, pattern, what, limit = WAIT) {
  return new Promise((resolve, reject) => {
    const lines = createInterface({ input: stream });
    const timer = setTimeout(() => reject(new Error(`no ${what} within ${limit / 1000} seconds`)), limit);
    lines.on('line', (line) => {
      const m = line.match(pattern);
      if (m) {
        clearTimeout(timer);
        resolve(m);
      }
    });
    lines.on('close', () => reject(new Error(`ended before giving ${what}`)));
  });
}

export async function launchChrome(path) {
  const profile = tempFolder('budget-chrome-');
  const chrome = start(
    path,
    [
      '--headless=new',
      // On macOS Chrome copies itself at each start, and leaves the copy when it is ended from outside.
      '--disable-features=MacAppCodeSignClone',
      '--remote-debugging-port=0',
      `--user-data-dir=${profile}`,
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-gpu',
      '--disable-extensions',
      '--hide-scrollbars',
      // A machine with no mouse gives a headless Chrome no pointer at all. These give it a mouse; a page that
      // emulates touch is a finger's all the same.
      '--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4',
      'about:blank',
    ],
    { stdio: ['ignore', 'ignore', 'pipe'] },
    'SIGKILL',
  );
  // A busy machine can take far longer to start Chrome than anything Chrome does once it is up.
  const [, address] = await lineMatching(chrome.stderr, /DevTools listening on (ws:\/\/\S+)/, 'DevTools address', 60000);
  const browser = await Browser.connect(address);
  browser.close = async () => {
    // Ended by a signal, Chrome leaves a folder behind in the system's temporary one, so it is asked first.
    if (browser.socket.readyState === WebSocket.OPEN) {
      browser.send('Browser.close').catch(() => {});
      let timer;
      await Promise.race([chrome.over, new Promise((resolve) => (timer = setTimeout(resolve, 5000)))]);
      clearTimeout(timer);
    }
    browser.socket.close();
    await end(chrome, 'SIGTERM');
    removeFolder(profile);
  };
  return browser;
}

class Browser {
  static connect(address) {
    return new Promise((resolve, reject) => {
      const socket = new WebSocket(address);
      socket.onopen = () => resolve(new Browser(socket));
      socket.onerror = () => reject(new Error('cannot reach Chrome'));
    });
  }

  constructor(socket) {
    this.socket = socket;
    this.next = 1;
    this.waiting = new Map();
    this.listeners = new Set();
    socket.onmessage = ({ data }) => {
      const message = JSON.parse(data);
      if (message.id) {
        const w = this.waiting.get(message.id);
        this.waiting.delete(message.id);
        if (message.error) w.reject(new Error(`${w.method}: ${message.error.message}`));
        else w.resolve(message.result);
      } else {
        for (const listen of this.listeners) listen(message);
      }
    };
  }

  send(method, params = {}, sessionId) {
    const id = this.next++;
    this.socket.send(JSON.stringify({ id, method, params, sessionId }));
    return new Promise((resolve, reject) => this.waiting.set(id, { resolve, reject, method }));
  }

  async newPage({ width, height, dark }) {
    const { targetId } = await this.send('Target.createTarget', { url: 'about:blank' });
    const { sessionId } = await this.send('Target.attachToTarget', { targetId, flatten: true });
    const page = new Page(this, sessionId, targetId);
    await Promise.all(['Page.enable', 'Runtime.enable', 'Log.enable', 'Network.enable'].map((m) => page.send(m)));
    await page.send('Emulation.setDeviceMetricsOverride', {
      width,
      height,
      deviceScaleFactor: 1,
      mobile: width < 600,
    });
    if (width < 600) await page.send('Emulation.setTouchEmulationEnabled', { enabled: true });
    await page.send('Emulation.setEmulatedMedia', {
      features: [{ name: 'prefers-color-scheme', value: dark ? 'dark' : 'light' }],
    });
    return page;
  }
}

class Page {
  constructor(browser, sessionId, targetId) {
    this.browser = browser;
    this.sessionId = sessionId;
    this.targetId = targetId;
    this.errors = [];
    this.loads = 0;
    this.inFlight = new Map(); // each request with the document that asked for it
    this.lastNetwork = Date.now();
    browser.listeners.add((m) => {
      if (m.sessionId !== sessionId) return;
      if (m.method === 'Runtime.exceptionThrown') {
        const d = m.params.exceptionDetails;
        this.errors.push(`uncaught: ${d.exception?.description || d.text}`);
      } else if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') {
        this.errors.push(`console: ${m.params.args.map((a) => a.value ?? a.description).join(' ')}`);
      } else if (m.method === 'Log.entryAdded' && m.params.entry.level === 'error') {
        this.errors.push(`log: ${m.params.entry.text} ${m.params.entry.url || ''}`);
      } else if (m.method === 'Page.loadEventFired') {
        this.loads++;
      } else if (m.method === 'Page.frameNavigated' && !m.params.frame.parentId) {
        // Chrome need not say how the requests of the document before ended.
        for (const [id, loader] of this.inFlight) if (loader !== m.params.frame.loaderId) this.inFlight.delete(id);
      } else if (m.method === 'Network.requestWillBeSent') {
        this.inFlight.set(m.params.requestId, m.params.loaderId);
        this.lastNetwork = Date.now();
      } else if (m.method === 'Network.loadingFinished' || m.method === 'Network.loadingFailed') {
        this.inFlight.delete(m.params.requestId);
        this.lastNetwork = Date.now();
      }
    });
  }

  send(method, params) {
    return this.browser.send(method, params, this.sessionId);
  }

  async open(address) {
    const before = this.loads;
    await this.send('Page.navigate', { url: address });
    await this.until(() => this.loads > before, `${address} to load`);
  }

  // run evaluates an expression in the page, awaiting a promise it gives.
  async run(expression) {
    const { result, exceptionDetails } = await this.send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
      userGesture: true,
    });
    if (exceptionDetails) throw new Error(`${expression}: ${exceptionDetails.exception?.description || exceptionDetails.text}`);
    return result.value;
  }

  // until waits for a check, a function or an expression in the page, to come true.
  async until(check, what) {
    const end = Date.now() + WAIT;
    for (;;) {
      const ok = typeof check === 'function' ? check() : await this.run(check).catch(() => false);
      if (ok) return ok;
      if (Date.now() > end) throw new Error(`waited in vain for ${what || check}`);
      await new Promise((r) => setTimeout(r, 50));
    }
  }

  // settled waits until the page has asked for nothing for half a second.
  settled() {
    return this.until(() => this.inFlight.size === 0 && Date.now() - this.lastNetwork > 500, 'the page to stop asking');
  }

  // shot saves a picture of the window as a PNG.
  async shot(path) {
    const { data } = await this.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(path, Buffer.from(data, 'base64'));
  }

  close() {
    return this.browser.send('Target.closeTarget', { targetId: this.targetId });
  }
}

// startDev runs the development program in a state, on a day of the year if one is given, and gives the
// address it opens and the setup code it logs, if any.
export async function startDev(binary, root, state, as, day) {
  const args = ['-state', state, '-port', '0'];
  if (as) args.push('-as', as);
  if (day) args.push('-day', day);
  // Asked rather than killed, so that it removes its own folder.
  // Its own folder goes beside the program, so that it goes with the run's even where the program dies unasked.
  const env = { ...process.env, TMPDIR: dirname(binary) };
  const dev = start(binary, args, { cwd: root, env, stdio: ['ignore', 'pipe', 'pipe'] }, 'SIGINT');
  let log = '';
  dev.stderr.on('data', (d) => (log += d));
  const [, address] = await lineMatching(dev.stdout, /^\s+(http:\/\/127\.0\.0\.1:\d+\S*)/, `the address of ${state}`, START).catch(
    async (err) => {
      await end(dev, 'SIGKILL');
      throw new Error(`${err.message}\n${log}`);
    },
  );
  return {
    address,
    site: new URL(address).origin,
    code: () => log.match(/code=([A-Z2-9]{8})/)?.[1],
    stop: () => end(dev, 'SIGINT'),
  };
}
