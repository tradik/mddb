// The production server against a stand-in for mddbd: what it passes on and
// what it serves. It needs no build: a temporary dist holds the page.
import { afterAll, beforeAll, expect, test } from 'vitest';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { cpSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { join } from 'node:path';

const here = import.meta.dirname;
let root;
let backend;
let app;
let origin;

const listen = async (server) => {
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  return server.address().port;
};

beforeAll(async () => {
  // Beside the sources, where express can be found; .gitignore leaves it out.
  mkdirSync(join(here, 'node_modules/.tmp'), { recursive: true });
  root = mkdtempSync(join(here, 'node_modules/.tmp/server-'));
  for (const file of ['server.js', 'viewer-config.js']) cpSync(join(here, file), join(root, file));
  writeFileSync(join(root, 'package.json'), '{"type":"module"}');
  symlinkSync(join(here, 'node_modules'), join(root, 'node_modules'));
  mkdirSync(join(root, 'dist'));
  writeFileSync(join(root, 'dist/index.html'), '<title>viewer</title>');

  backend = createServer((req, res) => res.end(`backend ${req.url} ${req.headers.authorization}`));
  const backendPort = await listen(backend);
  const spare = createServer();
  const port = await listen(spare);
  spare.close();
  origin = `http://127.0.0.1:${port}`;
  app = spawn(process.execPath, ['server.js'], { cwd: root, env: { ...process.env, PORT: port, MDDB_SERVER: `http://127.0.0.1:${backendPort}`, VIEWER_REFERENCE_COLLECTION: ' normal ' } });
  await once(app.stdout, 'data');
});

afterAll(() => {
  app?.kill();
  backend?.close();
  rmSync(root, { recursive: true, force: true });
});

test('passes /v1 to mddbd with the token', async () => {
  const answer = await fetch(`${origin}/v1/dicom/timeline?collection=c`, { headers: { Authorization: 'Bearer t' } });
  expect(await answer.text()).toBe('backend /v1/dicom/timeline?collection=c Bearer t');
});

test.each(['/', '/any/address'])('%s is the app, which no other site can frame', async (path) => {
  const answer = await fetch(origin + path);
  expect(await answer.text()).toBe('<title>viewer</title>');
  expect(answer.headers.get('content-security-policy')).toBe("frame-ancestors 'none'");
  expect(answer.headers.get('referrer-policy')).toBe('no-referrer');
  expect(answer.headers.get('x-powered-by')).toBeNull();
});

test('gives the browser the settings of the operator', async () => {
  const answer = await fetch(`${origin}/viewer-config.json`);
  expect(await answer.json()).toEqual({ referenceCollection: 'normal' });
  expect(answer.headers.get('cache-control')).toBe('no-store');
});

test('says so when mddbd cannot be reached', async () => {
  backend.closeAllConnections();
  backend.close();
  const answer = await fetch(`${origin}/v1/config`);
  expect([answer.status, await answer.json()]).toEqual([502, { error: 'backend unavailable' }]);
});
