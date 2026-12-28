// The cookie banner is built from the page's JSON config. Configured text must
// reach the page as text, never as HTML, and the policy link must stay a web
// link. The script runs whole against the smallest fake DOM it touches.
// Run with: node --test cookie-consent.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const source = readFileSync(join(here, 'js', 'cookie-consent.js'), 'utf8');

/** A fake element that records its tree and refuses to parse HTML. */
class FakeElement {
  constructor(tag) {
    this.tag = tag;
    this.attrs = {};
    this.children = [];
    this.listeners = {};
  }
  set className(value) { this.attrs.class = value; }
  set innerHTML(value) { throw new Error(`innerHTML used: ${value}`); }
  setAttribute(name, value) { this.attrs[name] = String(value); }
  getAttribute(name) { return this.attrs[name] ?? null; }
  appendChild(child) { child.parentNode = this; this.children.push(child); return child; }
  removeChild(child) { this.children = this.children.filter((c) => c !== child); }
  addEventListener(type, fn) { this.listeners[type] = fn; }
  focus() {}
  all(tag) {
    return this.children.flatMap((c) => (c instanceof FakeElement ? [...(c.tag === tag ? [c] : []), ...c.all(tag)] : []));
  }
  querySelector(selector) { return this.all(selector)[0] ?? null; }
  querySelectorAll(selector) {
    assert.match(selector, /^input\[data-cat\](:checked)?$/);
    return this.all('input').filter((i) => !selector.endsWith(':checked') || 'checked' in i.attrs);
  }
  get text() { return this.children.map((c) => c.text).join(''); }
}

/** Boots the script with `config` and returns the open dialog and the page. */
function boot(config) {
  const body = new FakeElement('body');
  const events = [];
  const document = {
    readyState: 'complete',
    cookie: '',
    body,
    activeElement: body,
    documentElement: { getAttribute: () => 'en' },
    getElementById: () => ({ textContent: JSON.stringify(config) }),
    querySelector: () => null,
    querySelectorAll: () => [],
    createElement: (tag) => new FakeElement(tag),
    createTextNode: (text) => ({ text }),
    addEventListener() {},
    removeEventListener() {},
    dispatchEvent: (e) => events.push(e.detail.granted),
  };
  const window = {};
  vm.runInNewContext(source, {
    document,
    window,
    location: { protocol: 'https:', href: 'https://mddb.tradik.com/docs/' },
    URL,
    console,
    CustomEvent: class { constructor(type, init) { Object.assign(this, { type }, init); } },
  });
  return { dialog: body.children[0], body, document, events };
}

const categories = [{ id: 'necessary', required: true }, { id: 'analytics' }];
const policyHref = (policyUrl) => boot({ categories, policyUrl }).dialog.all('a')[0].attrs.href;

test('the banner offers the text, the categories and three equal choices', () => {
  const { dialog } = boot({ categories });
  assert.equal(dialog.attrs.class, 'ssg-cc ssg-cc--bottom');
  assert.equal(dialog.all('h2')[0].attrs.id, dialog.attrs['aria-labelledby']);
  assert.match(dialog.all('p')[0].text, /choose per category\. Cookie policy\.$/);
  assert.deepEqual(dialog.all('strong').map((s) => s.text), ['Strictly necessary', 'Analytics']);
  assert.deepEqual(dialog.all('button').map((b) => [b.attrs['data-act'], b.attrs.class, b.text]), [
    ['reject', 'ssg-cc-btn ssg-cc-secondary', 'Reject all'],
    ['save', 'ssg-cc-btn ssg-cc-secondary', 'Save choices'],
    ['accept', 'ssg-cc-btn ssg-cc-primary', 'Accept all'],
  ]);
});

test('only the required category starts ticked, and it is locked', () => {
  const [necessary, analytics] = boot({ categories }).dialog.all('input');
  assert.deepEqual(necessary.attrs, { type: 'checkbox', 'data-cat': 'necessary', checked: '', disabled: '' });
  assert.deepEqual(analytics.attrs, { type: 'checkbox', 'data-cat': 'analytics' });
});

test('markup in the configuration is shown as text', () => {
  const markup = '<img src=x onerror=alert(1)>';
  const { dialog } = boot({
    categories: [{ id: markup }],
    i18n: { en: { title: markup, body: markup, policy: markup, acceptAll: markup } },
  });
  assert.equal(dialog.all('img').length, 0);
  assert.equal(dialog.all('h2')[0].text, markup);
  assert.equal(dialog.all('strong')[0].text, markup);
  assert.equal(dialog.all('small')[0].text, '');
  assert.equal(dialog.all('input')[0].attrs['data-cat'], markup);
});

test('the policy link accepts web addresses only', () => {
  assert.equal(policyHref('/privacy/'), '/privacy/');
  assert.equal(policyHref('https://example.com/p'), 'https://example.com/p');
  assert.equal(policyHref('javascript:alert(1)'), '/cookie-policy/');
  assert.equal(policyHref('https://'), '/cookie-policy/');
});

test('each button stores its choice and closes the banner', () => {
  const expected = { reject: ['necessary'], save: ['necessary'], accept: ['necessary', 'analytics'] };
  for (const [act, granted] of Object.entries(expected)) {
    const { dialog, body, document, events } = boot({ categories });
    const button = dialog.all('button').find((b) => b.attrs['data-act'] === act);
    dialog.listeners.click({ target: button });
    assert.deepEqual([...events[0]], granted, act);
    assert.match(document.cookie, /^ssg_consent=/);
    assert.equal(body.children.length, 0, `${act} left the banner open`);
  }
});
