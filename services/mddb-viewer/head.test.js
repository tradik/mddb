// The page's head: meta tags for this app, a dark page before the first paint,
// and a tag manager that loads nothing until somebody sets VITE_GTM_ID.
import { expect, test } from 'vitest';
import { readFileSync } from 'node:fs';

const html = readFileSync(new URL('./index.html', import.meta.url), 'utf8');
const gtm = html.match(/<script>\s*(\(function \(w, d, s, l, i\)[\s\S]*?)<\/script>/)[1];

/** Runs the tag manager snippet and returns the scripts it created. */
function runGtm(snippet) {
  const created = [];
  const document = {
    getElementsByTagName: () => [{ parentNode: { insertBefore: () => {} } }],
    createElement: () => created[created.push({}) - 1],
  };
  new Function('window', 'document', snippet)({}, document);
  return created;
}

test('describes the viewer, not the panel', () => {
  expect(html).toContain('<title>MDDB Imaging Viewer</title>');
  expect(html).toMatch(/<meta\s+name="description"\s+content="[^"]{40,}"/);
  for (const name of ['og:type', 'og:title', 'og:description', 'twitter:card', 'twitter:title', 'twitter:description']) expect(html).toContain(`"${name}"`);
  expect(html).not.toMatch(/admin/i);
});

test('stays out of search indexes and sends no referrer', () => {
  expect(html).toContain('<meta name="robots" content="noindex, nofollow" />');
  expect(html).toContain('<meta name="referrer" content="no-referrer" />');
});

test('the tag manager loads only with an ID', () => {
  expect(runGtm(gtm)).toEqual([]);
  expect(runGtm(gtm.replace('%VITE_GTM_ID%', 'GTM-REAL123'))[0].src).toBe('https://www.googletagmanager.com/gtm.js?id=GTM-REAL123');
});

test('the page is dark before the app and its styles are loaded', () => {
  expect(html).toContain('<meta name="color-scheme" content="dark" />');
  expect(html.indexOf('html { background: #000; }')).toBeLessThan(html.indexOf('/src/main.jsx'));
});
