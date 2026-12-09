const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(path.join(__dirname, 'background.js'), 'utf8');
const SIDEBERY = 'sidebery-vaultadd@jaycee1285';

function event() {
  const listeners = [];
  return {
    addListener(listener) { listeners.push(listener); },
    removeListener(listener) {
      const index = listeners.indexOf(listener);
      if (index !== -1) listeners.splice(index, 1);
    },
    emit(...args) { return listeners.map(listener => listener(...args)); },
    listeners,
  };
}

function palette(name = 'Test') {
  return {
    version: 1, name, mode: 'light', sideberyCSS: '#root.Sidebar { --frame-bg: #fafafa; }',
    theme: { colors: { frame: '#fafafa', tab_line: '#9e1d40' } },
    privateTheme: { colors: { frame: '#1c1b22', tab_line: '#ffffff' } },
  };
}

function harness(options = {}) {
  const ports = [], calls = [], messages = [], timers = new Map(), errors = [];
  const wins = [...(options.windows || [{ id: 1, incognito: false }, { id: 2, incognito: true }])];
  let timerID = 0, unload;
  const created = event(), external = event();
  const browser = {
    runtime: {
      connectNative(name) {
        assert.equal(name, 'base16accent');
        if (options.connect) options.connect(ports.length);
        const port = { onMessage: event(), onDisconnect: event(), disconnected: false,
          disconnect() { this.disconnected = true; this.onDisconnect.emit(); } };
        ports.push(port);
        return port;
      },
      async sendMessage(id, message) { messages.push({ id, message }); },
      onMessageExternal: external,
    },
    windows: {
      async getAll() { return [...wins]; },
      async get(id) {
        const win = wins.find(win => win.id === id);
        if (!win) throw new Error(`Invalid window ID: ${id}`);
        return win;
      },
      onCreated: created,
    },
    theme: {
      async update(id, theme) {
        calls.push({ id, theme });
        if (options.update) await options.update(id, theme, { wins, calls });
      },
    },
  };
  const context = vm.createContext({ browser,
    window: { addEventListener(type, callback) { if (type === 'unload') unload = callback; } },
    console: { error(...args) { errors.push(args); }, warn() {} },
    setTimeout(callback, delay) { const id = ++timerID; timers.set(id, { callback, delay }); return id; },
    clearTimeout(id) { timers.delete(id); },
  });
  vm.runInContext(source, context, { filename: 'background.js' });
  return { ports, calls, messages, timers, errors, wins,
    send(payload) { ports.at(-1).onMessage.emit(payload); },
    create(win) { wins.push(win); created.emit(win); },
    request(sender = SIDEBERY, type = 'BASE16_GET_PALETTE') {
      return external.listeners[0]({ type }, { id: sender });
    },
    unload() { unload(); },
    runTimer() {
      const item = timers.entries().next().value;
      assert.ok(item, 'expected a scheduled retry');
      timers.delete(item[0]);
      item[1].callback();
      return item[1].delay;
    },
  };
}

async function settle() {
  // Allow both VM and host promise continuations to finish without wall-clock sleeps.
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
}

test('initial native palette updates existing normal/private windows before announcing to Sidebery', async () => {
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  const h = harness({ update: async id => { if (id === 1) await gate; } });
  const payload = palette();
  h.send(payload);
  await settle();
  assert.equal(h.messages.length, 0, 'Sidebery must wait for browser theme updates');
  release();
  await settle();
  assert.deepEqual(h.calls.map(call => [call.id, call.theme.colors.frame]), [[1, '#fafafa'], [2, '#1c1b22']]);
  assert.equal(h.messages.length, 1);
  assert.equal(h.messages[0].id, SIDEBERY);
  assert.equal(h.messages[0].message.type, 'BASE16_PALETTE');
  assert.equal(h.messages[0].message.sideberyCSS, payload.sideberyCSS);
  h.unload();
});

test('new normal/private windows receive cached palette and Sidebery can pull its initial snapshot', async () => {
  const h = harness();
  assert.equal(await h.request(), null);
  h.send(palette('First palette'));
  await settle();
  h.create({ id: 3, incognito: false });
  h.create({ id: 4, incognito: true });
  await settle();
  assert.deepEqual(h.calls.slice(-2).map(call => [call.id, call.theme.colors.frame]), [[3, '#fafafa'], [4, '#1c1b22']]);
  const current = await h.request();
  assert.equal(current.name, 'First palette');
  assert.equal(current.type, 'BASE16_PALETTE');
  assert.equal(h.request('untrusted-extension'), undefined);
  assert.equal(h.request(SIDEBERY, 'OTHER_MESSAGE'), undefined);
  h.unload();
});

test('disconnect reconnects with backoff and unload cancels retries and closes native connection', async () => {
  const h = harness();
  h.ports[0].onDisconnect.emit();
  assert.equal(h.runTimer(), 500);
  assert.equal(h.ports.length, 2);
  h.ports[1].onDisconnect.emit();
  assert.equal(h.runTimer(), 1000);
  assert.equal(h.ports.length, 3);
  h.send(palette());
  await settle();
  h.ports[2].onDisconnect.emit();
  assert.equal(h.runTimer(), 500, 'valid applied payload resets reconnect delay');
  h.unload();
  assert.equal(h.ports.at(-1).disconnected, true);
  assert.equal(h.timers.size, 0);
});

test('synchronous native connection failure is retried', () => {
  let attempts = 0;
  const h = harness({ connect() { if (attempts++ === 0) throw new Error('host unavailable'); } });
  assert.equal(h.ports.length, 0);
  assert.equal(h.runTimer(), 500);
  assert.equal(h.ports.length, 1);
  h.unload();
  assert.equal(h.timers.size, 0);
});

test('a window closed after enumeration does not block remaining windows or Sidebery', async () => {
  const h = harness({ update: async (id, _theme, state) => {
    if (id === 1) {
      state.wins.splice(state.wins.findIndex(win => win.id === id), 1);
      throw new Error('Invalid window ID: 1');
    }
  } });
  h.send(palette('Still applies'));
  await settle();
  assert.ok(h.calls.some(call => call.id === 2), 'private window must still update after normal window closes');
  assert.equal(h.messages.at(-1)?.message.name, 'Still applies');
  assert.equal((await h.request()).name, 'Still applies');
  h.unload();
});

test('a transient theme API rejection is retried without requiring another file change', async () => {
  let fail = true;
  const h = harness({ windows: [{ id: 1, incognito: false }], update: async () => {
    if (fail) { fail = false; throw new Error('temporary theme failure'); }
  } });
  h.send(palette('Retry palette'));
  await settle();
  // A failed browser window must not prevent Sidebery from taking the current
  // palette, but that still-open window must be retried without another write.
  assert.equal(h.messages.at(-1)?.message.name, 'Retry palette');
  h.runTimer();
  await settle();
  assert.equal(h.calls.length, 2);
  assert.equal(h.messages.at(-1)?.message.name, 'Retry palette');
  h.unload();
});

test('unload during an in-flight new-window apply cannot leave a retry timer behind', async () => {
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  const h = harness({ update: async id => {
    if (id === 3) { await gate; throw new Error('temporary new-window failure'); }
  } });
  h.send(palette());
  await settle();
  h.create({ id: 3, incognito: false });
  await settle();
  h.unload();
  release();
  await settle();
  assert.equal(h.timers.size, 0, 'an in-flight apply scheduled a timer after background shutdown');
});
