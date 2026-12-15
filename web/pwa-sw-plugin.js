import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));
const templatePath = path.join(root, 'src/sw-template.js');

const CORE_PRECACHE = [
  '/',
  '/manifest.webmanifest',
  '/favicon.svg',
  '/favicon.ico',
  '/favicon-16x16.png',
  '/favicon-32x32.png',
  '/favicon-192.png',
  '/favicon-512.png',
  '/maskable-192.png',
  '/maskable-512.png',
  '/apple-touch-icon.png',
  '/fonts/silkscreen-400-latin.woff2',
  '/fonts/silkscreen-400-latin-ext.woff2',
  '/fonts/silkscreen-700-latin.woff2',
  '/fonts/silkscreen-700-latin-ext.woff2',
  '/fonts/space-grotesk-latin.woff2',
  '/fonts/space-grotesk-latin-ext.woff2'
];

export default function bisontontosServiceWorker() {
  return {
    name: 'bisontontos-service-worker',
    apply: 'build',
    generateBundle(_options, bundle) {
      const names = Object.keys(bundle).filter((name) => name.startsWith('_app/immutable/'));
      if (names.length === 0) return;

      const template = fs.readFileSync(templatePath, 'utf8');
      const precache = [...CORE_PRECACHE, ...names.map((name) => '/' + name).sort()];
      const version = `${Date.now().toString(36)}-${names.length}`;
      const source = template
        .replace("'__BT_SW_VERSION__'", JSON.stringify(version))
        .replace('__BT_SW_PRECACHE__', JSON.stringify(precache, null, 2));

      this.emitFile({ type: 'asset', fileName: 'sw.js', source });
    }
  };
}
