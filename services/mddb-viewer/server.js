// Serves the built app and passes /v1/* to mddbd, so the browser sees one
// address and mddbd needs no port of its own to the outside.
import express from 'express';
import { createProxyMiddleware } from 'http-proxy-middleware';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { CONFIG_PATH, viewerConfig } from './viewer-config.js';

const distDir = join(dirname(fileURLToPath(import.meta.url)), 'dist');

const PORT = process.env.PORT || 3200;
const MDDB_SERVER = process.env.MDDB_SERVER || 'http://localhost:11023';

const app = express();
app.disable('x-powered-by');

app.use(createProxyMiddleware({
  target: MDDB_SERVER,
  changeOrigin: true,
  pathFilter: '/v1/**',
  on: {
    error: (err, _req, res) => {
      console.error(`Proxy error: ${err.message}`);
      if (!res.headersSent) {
        res.status(502).json({ error: 'backend unavailable' });
      }
    },
  },
}));

// No other site may show the app in a frame, over or under its own content.
app.use((_req, res, next) => {
  res.set({
    'Content-Security-Policy': "frame-ancestors 'none'",
    'Referrer-Policy': 'no-referrer',
    'X-Content-Type-Options': 'nosniff',
  });
  next();
});

app.get(CONFIG_PATH, (_req, res) => {
  res.set('Cache-Control', 'no-store').json(viewerConfig(process.env));
});

app.use(express.static(distDir));

// Every other address is the app. The page is read once at start and sent from
// memory, so these requests never reach the file system. Rate limits belong to
// the reverse proxy in front, which sees the address of the client.
const page = readFileSync(join(distDir, 'index.html'));
app.get('/{*path}', (_req, res) => {
  res.type('html').send(page);
});

app.listen(PORT, '0.0.0.0', () => {
  console.log(`mddb-viewer listening on :${PORT}`);
  console.log(`  proxy: /v1/* -> ${MDDB_SERVER}`);
});
