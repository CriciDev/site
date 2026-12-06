const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

let nextID = 0;

function runAnalyticsScript(overrides = {}) {
  const calls = [];
  let currentNow = overrides.now ?? 1000;
  const listeners = Object.create(null);
  const storage = overrides.storage ?? new Map();

  const context = {
    fetch: async (url, options) => {
      const { body, ...request } = options;
      calls.push({ url, request, payload: JSON.parse(body) });
      return overrides.responses?.shift() ?? { ok: true, status: 202 };
    },
    navigator: overrides.navigator ?? {},
    document: {
      readyState: 'loading',
      referrer: 'https://example.test/?source=secret',
      visibilityState: 'visible',
      addEventListener(type, handler) { listeners[type] = handler; },
    },
    location: { pathname: overrides.pathname ?? '/', search: '?message=private' },
    sessionStorage: {
      getItem: (key) => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
    },
    addEventListener(type, handler) { listeners[type] = handler; },
    crypto: { randomUUID: () => `test-id-${++nextID}` },
    Date: class extends Date {
      static now() { return currentNow; }
    },
  };
  context.window = context;
  if (overrides.storageUnavailable) {
    Object.defineProperty(context, 'sessionStorage', { get() { throw new Error('blocked'); } });
  }

  const script = fs.readFileSync(path.join(__dirname, 'analytics.js'), 'utf8');
  vm.runInNewContext(script, context, { filename: 'analytics.js' });

  return {
    calls,
    listeners,
    storage,
    setNow(value) { currentNow = value; },
    visibility(value) {
      context.document.visibilityState = value;
      listeners.visibilitychange();
    },
  };
}

test('counts each page visit in the same tab and only measures foreground duration', () => {
  const first = runAnalyticsScript();
  first.listeners.DOMContentLoaded();
  const session = first.calls[0].payload.session_id;
  assert.deepEqual(first.calls.map(({ payload }) => payload.type), ['session_start', 'pageview']);
  first.setNow(5000);
  first.visibility('hidden');
  first.listeners.pagehide();
  assert.equal(first.calls.length, 3);
  assert.equal(first.calls[2].payload.duration_ms, 4000);

  const second = runAnalyticsScript({ storage: first.storage, now: 8000, pathname: '/eventos' });
  second.listeners.DOMContentLoaded();
  assert.deepEqual(second.calls.map(({ payload }) => payload.type), ['heartbeat', 'pageview']);
  assert.equal(second.calls[0].payload.session_id, session);
  assert.equal(second.calls[1].payload.sequence, 5);

  second.setNow(10_000);
  second.visibility('hidden');
  second.setNow(20_000);
  second.visibility('visible');
  second.setNow(21_000);
  second.listeners.pagehide();
  assert.deepEqual(second.calls.slice(2).map(({ payload }) => payload.type), ['session_end', 'heartbeat', 'session_end']);
  assert.equal(second.calls.at(-1).payload.duration_ms, 7000);

  first.setNow(21_500);
  first.visibility('visible');
  first.listeners.pageshow({ persisted: true });
  assert.equal(first.calls.at(-1).payload.session_id, session);
  assert.equal(first.calls.at(-1).payload.sequence, 10);
  assert.equal(first.calls.at(-1).payload.type, 'pageview');
});

test('minimizes page and click data and sends no referrer or cookies', () => {
  const env = runAnalyticsScript({ pathname: '/eventos/private-test-slug' });
  env.listeners.DOMContentLoaded();
  env.listeners.click({ target: { closest: () => ({
    hostname: 'chat.whatsapp.com',
    textContent: 'private test text',
    getAttribute: () => 'cta_join_hero',
  }) } });
  const click = env.calls.at(-1);
  assert.equal(click.payload.type, 'click');
  assert.equal(click.payload.target, 'whatsapp');
  assert.equal(click.payload.path, '/eventos/:evento');
  assert.equal(click.request.referrerPolicy, 'no-referrer');
  assert.equal(click.request.credentials, 'omit');
  assert.doesNotMatch(JSON.stringify(env.calls.map(({ payload }) => payload)), /secret|private|referrer"|label"/);
});

test('ignores private forms and privacy signals', () => {
  for (const options of [
    { pathname: '/admin/solicitacoes/123' }, { pathname: '/conduta/denunciar' },
    { pathname: '/eventos/palestrar' }, { pathname: '/galeria/enviar' },
    { navigator: { doNotTrack: '1' } }, { navigator: { globalPrivacyControl: true } },
  ]) {
    const env = runAnalyticsScript(options);
    assert.equal(env.listeners.DOMContentLoaded, undefined);
    assert.equal(env.calls.length, 0);
  }
});

test('recovers from unavailable storage and retries a transient error with the same event ID', async () => {
  const env = runAnalyticsScript({ storageUnavailable: true, responses: [{ ok: false, status: 503 }] });
  env.listeners.DOMContentLoaded();
  await new Promise(setImmediate);
  assert.equal(env.calls.length, 3);
  assert.equal(env.calls[0].payload.id, env.calls[2].payload.id);
  env.visibility('hidden');
  env.setNow(31 * 60 * 1000);
  env.visibility('visible');
  assert.notEqual(env.calls.at(-1).payload.session_id, env.calls[0].payload.session_id);
});
