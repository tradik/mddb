import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'

// The imaging interface has one source, the panel's: `@panel/…` is a file of
// services/mddb-panel/src. A checkout and the Docker build keep the two
// services side by side.
const panelSrc = path.resolve(import.meta.dirname, '../mddb-panel/src')

const proxy = {
  '/v1': {
    target: process.env.MDDB_SERVER || 'http://localhost:11023',
    changeOrigin: true,
  },
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: { '@panel': panelSrc },
    // The shared files take their packages from this app's node_modules. That
    // gives one copy of React, and a build without the panel's node_modules.
    // A package imported by a shared file for the first time is added here.
    dedupe: ['react', 'react-dom', 'lucide-react', 'zustand', 'tailwindcss'],
  },
  server: {
    port: 3200,
    fs: { allow: ['.', panelSrc] },
    proxy,
  },
  preview: { proxy },
  build: {
    outDir: 'dist',
    sourcemap: true,
  },
})
