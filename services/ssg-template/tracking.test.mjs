// The documentation site must not track before it is allowed to (#477): no
// request to Tag Manager without analytics consent, none from a local build
// or the *.pages.dev copy, and that copy must tell crawlers not to index it.
// A page that carries its own live loader, or brings back the <noscript>
// iframe, undoes this without any visible sign.
// Run with: node --test tracking.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');

function htmlFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return htmlFiles(path);
    return name.endsWith('.html') ? [path] : [];
  });
}

const templates = htmlFiles(here);
const base = readFileSync(join(here, 'base.html'), 'utf8');
const tracking = base.slice(base.indexOf('{{define "tracking"}}'), base.indexOf('{{define "head_meta"}}'));
const config = readFileSync(join(root, '.ssg.yaml'), 'utf8');

test('Tag Manager is named in one place only, the tracking template', () => {
  for (const file of templates) {
    const html = readFileSync(file, 'utf8');
    const hits = html.split('googletagmanager.com').length - 1;
    assert.equal(hits, file.endsWith('base.html') ? 1 : 0, `${file} names googletagmanager.com ${hits} time(s)`);
  }
  assert.ok(tracking.includes('googletagmanager.com'), 'the loader is outside the tracking template');
});

test('the loader waits for analytics consent', () => {
  const scripts = [...tracking.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
  const loader = scripts.find(([, , body]) => body.includes('googletagmanager.com'));
  assert.ok(loader, 'no loader script');
  assert.match(loader[1], /type="text\/plain"/);
  assert.match(loader[1], /data-consent-category="analytics"/);
});

test('the loader runs on the production hostname only', () => {
  assert.match(tracking, /if \(location\.hostname === 'mddb\.tradik\.com'\) \{\s*\(function \(w, d, s, l, i\)/);
});

test('Consent Mode v2 denies every storage type before the loader', () => {
  const defaults = tracking.indexOf("gtag('consent', 'default'");
  assert.ok(defaults > 0 && defaults < tracking.indexOf('googletagmanager.com'), 'defaults must come first');
  for (const key of ['analytics_storage', 'ad_storage', 'ad_user_data', 'ad_personalization']) {
    assert.ok(tracking.includes(`${key}: 'denied'`), `${key} is not denied by default`);
  }
});

test('no template ships the <noscript> container iframe', () => {
  for (const file of templates) {
    assert.ok(!readFileSync(file, 'utf8').includes('gtm_noscript'), `${file} still uses gtm_noscript`);
  }
});

test('every page head includes the tracking template', () => {
  assert.ok(base.slice(base.indexOf('{{define "head_meta"}}')).includes('{{template "tracking" .}}'));
  assert.ok(readFileSync(join(here, 'index.html'), 'utf8').includes('{{template "tracking" .}}'));
});

test('the banner is configured and its files are in the theme', () => {
  assert.match(config, /^ {2}cookie_consent:\n(?: {4}.*\n)*? {4}policyUrl: \/cookie-policy\/$/m);
  assert.ok(tracking.includes('href="/css/cookie-consent.css"') && tracking.includes('src="/js/cookie-consent.js" defer'));
  assert.ok(statSync(join(here, 'css', 'cookie-consent.css')).size > 0);
  assert.ok(statSync(join(here, 'js', 'cookie-consent.js')).size > 0);
  assert.ok(readFileSync(join(root, 'docs', 'COOKIE-POLICY.md'), 'utf8').includes('slug: "cookie-policy"'));
});

test('the pages.dev copy of the site is not indexable', () => {
  assert.match(config, /^headers:\n {2}"https:\/\/:project\.pages\.dev\/\*":\n {4}X-Robots-Tag: noindex$/m);
});
