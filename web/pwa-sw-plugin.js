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

function isExerciseModule(moduleId) {
  return (
    moduleId.includes('/src/routes/ejercicios/') ||
    moduleId.includes('/src/lib/ejercicios/') ||
    moduleId.includes('/node_modules/katex/')
  );
}

function isExerciseNamedAsset(fileName, output) {
  if (/katex/i.test(fileName)) return true;
  const names = [
    ...(Array.isArray(output.names) ? output.names : []),
    ...(Array.isArray(output.originalFileNames) ? output.originalFileNames : [])
  ];
  return names.some((name) => /(^|\/)(ejercicios|katex)/i.test(name));
}

export default function bisontontosServiceWorker() {
  return {
    name: 'bisontontos-service-worker',
    apply: 'build',
    generateBundle(_options, bundle) {
      // Los ejercicios se cachean solo cuando el usuario los descarga. El chunk de la
      // página, sus estilos y KaTeX quedan fuera del precache de instalación.
      const excluded = new Set();
      for (const [fileName, output] of Object.entries(bundle)) {
        if (!fileName.startsWith('_app/immutable/')) continue;

        if (output.type === 'chunk' && (output.moduleIds || []).some(isExerciseModule)) {
          excluded.add(fileName);
          const metadata = output.viteMetadata;
          if (metadata) {
            for (const css of metadata.importedCss || []) excluded.add(css);
            for (const asset of metadata.importedAssets || []) excluded.add(asset);
          }
        }

        if (isExerciseNamedAsset(fileName, output)) excluded.add(fileName);
      }

      const names = Object.keys(bundle).filter(
        (name) => name.startsWith('_app/immutable/') && !excluded.has(name)
      );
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
