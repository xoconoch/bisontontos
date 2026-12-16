import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import katex from 'katex';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const webDir = path.resolve(scriptDir, '..');
const contentDir = path.join(webDir, 'content', 'ejercicios');
const dataOutDir = path.join(webDir, 'static', 'ejercicios', 'data');
const katexOutDir = path.join(webDir, 'static', 'katex');
const requireTypst = process.argv.includes('--validate-typst');

const SLUG = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const MAX_TYPST_BUFFER = 1024 * 1024 * 8;

function fail(message) {
  throw new Error(message);
}

function assert(condition, message) {
  if (!condition) fail(message);
}

function readJson(filePath, label) {
  let raw;
  try {
    raw = fs.readFileSync(filePath, 'utf8');
  } catch {
    fail(`No se pudo leer ${label}: ${path.relative(webDir, filePath)}`);
  }
  try {
    return JSON.parse(raw);
  } catch (error) {
    fail(`${label} no es JSON válido (${path.relative(webDir, filePath)}): ${error.message}`);
  }
}

function isHttpUrl(value) {
  try {
    const url = new URL(value);
    return url.protocol === 'https:' || url.protocol === 'http:';
  } catch {
    return false;
  }
}

function nonEmptyString(value) {
  return typeof value === 'string' && value.trim().length > 0;
}

function syncKatexAssets() {
  const distDir = path.join(webDir, 'node_modules', 'katex', 'dist');
  const cssFile = path.join(distDir, 'katex.min.css');
  const fontsDir = path.join(distDir, 'fonts');
  assert(fs.existsSync(cssFile) && fs.existsSync(fontsDir), 'No se encontró KaTeX en node_modules. Ejecuta npm install.');

  fs.rmSync(katexOutDir, { recursive: true, force: true });
  fs.mkdirSync(katexOutDir, { recursive: true });
  fs.copyFileSync(cssFile, path.join(katexOutDir, 'katex.min.css'));
  fs.cpSync(fontsDir, path.join(katexOutDir, 'fonts'), { recursive: true });
}

function typstAvailable() {
  const result = spawnSync('typst', ['--version'], { encoding: 'utf8' });
  return !result.error && result.status === 0;
}

function splitLatex(source, label) {
  const math = [];
  let text = '';
  let i = 0;

  while (i < source.length) {
    if (source.startsWith('\\(', i) || source.startsWith('\\[', i)) {
      const display = source[i + 1] === '[';
      const open = display ? '\\[' : '\\(';
      const close = display ? '\\]' : '\\)';
      const end = source.indexOf(close, i + 2);
      assert(end !== -1, `${label}: delimitador ${open} sin cerrar en LaTeX`);
      const expr = source.slice(i + 2, end);
      assert(expr.trim().length > 0, `${label}: bloque matemático vacío en LaTeX`);
      math.push({ expr, display });
      i = end + 2;
      continue;
    }

    if (source[i] === '\\') {
      fail(`${label}: comando o delimitador de LaTeX fuera de matemáticas: ${source.slice(i, i + 16)}`);
    }

    text += source[i];
    i += 1;
  }

  return { math, text };
}

function validateKatexStatement(statement, label) {
  const { math } = splitLatex(statement, label);
  for (const segment of math) {
    try {
      katex.renderToString(segment.expr, {
        displayMode: segment.display,
        throwOnError: true,
        strict: 'ignore'
      });
    } catch (error) {
      fail(`${label}: KaTeX no pudo renderizar «${segment.expr}»: ${error.message}`);
    }
  }
}

function validateTypstStatement(statement, label) {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'bt-ejercicio-'));
  const input = path.join(tmpDir, 'ejercicio.typ');
  const output = path.join(tmpDir, 'ejercicio.pdf');
  const document = `#set page(width: auto, height: auto, margin: 1cm)\n${statement}\n`;
  fs.writeFileSync(input, document, 'utf8');

  try {
    const result = spawnSync('typst', ['compile', input, output], {
      encoding: 'utf8',
      maxBuffer: MAX_TYPST_BUFFER
    });
    if (result.error) fail(`${label}: no se pudo ejecutar Typst: ${result.error.message}`);
    if (result.status !== 0) {
      fail(`${label}: Typst no compila el enunciado:\n${(result.stderr || '').trim()}`);
    }
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

function validateSource(source, key) {
  const label = `Fuente «${key}»`;
  assert(source && typeof source === 'object', `${label}: debe ser un objeto`);
  assert(nonEmptyString(source.authors), `${label}: falta authors`);
  assert(nonEmptyString(source.title), `${label}: falta title`);
  assert(Number.isInteger(source.year) && source.year > 1000, `${label}: year debe ser un entero válido`);
  if (source.edition !== undefined) assert(nonEmptyString(source.edition), `${label}: edition debe ser texto no vacío`);
  if (source.publisher !== undefined) assert(nonEmptyString(source.publisher), `${label}: publisher debe ser texto no vacío`);
  assert(nonEmptyString(source.license), `${label}: falta license`);
  assert(isHttpUrl(source.url), `${label}: url debe ser http(s)`);
  assert(isHttpUrl(source.licenseUrl), `${label}: licenseUrl debe ser http(s)`);
}

function writeIfChanged(filePath, contents) {
  if (fs.existsSync(filePath)) {
    const current = fs.readFileSync(filePath, 'utf8');
    if (current === contents) return false;
  }
  fs.writeFileSync(filePath, contents, 'utf8');
  return true;
}

function run() {
  const catalogPath = path.join(contentDir, 'catalog.json');
  const catalog = readJson(catalogPath, 'catálogo de ejercicios');

  assert(Array.isArray(catalog.subjects) && catalog.subjects.length > 0, 'catalog.json: subjects debe ser una lista no vacía');
  assert(Array.isArray(catalog.types) && catalog.types.length > 0, 'catalog.json: types debe ser una lista no vacía');
  assert(catalog.sources && typeof catalog.sources === 'object', 'catalog.json: falta sources');

  const subjectIds = new Set();
  const subjectFiles = new Set();
  for (const [index, subject] of catalog.subjects.entries()) {
    const label = `Materia #${index + 1}`;
    assert(subject && typeof subject === 'object', `${label}: debe ser un objeto`);
    assert(nonEmptyString(subject.id) && SLUG.test(subject.id), `${label}: id inválido`);
    assert(nonEmptyString(subject.name), `${label} (${subject.id}): falta name`);
    assert(nonEmptyString(subject.file) && subject.file.endsWith('.json'), `${label} (${subject.id}): file debe terminar en .json`);
    assert(path.basename(subject.file) === subject.file, `${label} (${subject.id}): file no puede incluir directorios`);
    assert(!subjectIds.has(subject.id), `Materia duplicada: ${subject.id}`);
    assert(!subjectFiles.has(subject.file), `Archivo de materia duplicado: ${subject.file}`);
    subjectIds.add(subject.id);
    subjectFiles.add(subject.file);
  }

  const typeIds = new Set();
  for (const [index, type] of catalog.types.entries()) {
    const label = `Tipo #${index + 1}`;
    assert(type && typeof type === 'object', `${label}: debe ser un objeto`);
    assert(nonEmptyString(type.id) && SLUG.test(type.id), `${label}: id inválido`);
    assert(nonEmptyString(type.name), `${label} (${type.id}): falta name`);
    assert(!typeIds.has(type.id), `Tipo duplicado: ${type.id}`);
    typeIds.add(type.id);
  }

  for (const [key, source] of Object.entries(catalog.sources)) {
    validateSource(source, key);
  }

  const typstReady = typstAvailable();
  if (requireTypst) assert(typstReady, 'Typst no está instalado; es necesario para --validate-typst.');

  const counts = {};
  for (const id of subjectIds) {
    counts[id] = {};
    for (const type of typeIds) counts[id][type] = 0;
  }

  const generatedSubjects = new Map();
  let total = 0;
  let typstChecked = 0;
  let katexChecked = 0;

  for (const subject of catalog.subjects) {
    const filePath = path.join(contentDir, subject.file);
    const doc = readJson(filePath, `materia ${subject.id}`);
    assert(doc && Array.isArray(doc.exercises), `${subject.file}: exercises debe ser una lista`);

    const exercises = [];
    for (const [index, exercise] of doc.exercises.entries()) {
      const label = `${subject.id} · ejercicio #${index + 1}`;
      assert(exercise && typeof exercise === 'object', `${label}: debe ser un objeto`);
      assert(
        Number.isInteger(exercise.number) && exercise.number === index + 1,
        `${label}: "number" debe ser ${index + 1}; cada materia numera sus ejercicios de forma consecutiva desde 1`
      );
      assert(typeIds.has(exercise.type), `${label}: tipo desconocido «${exercise.type}»`);
      assert(Number.isInteger(exercise.level) && exercise.level >= 1, `${label}: level debe ser un entero ≥ 1`);
      assert(nonEmptyString(exercise.topic), `${label}: falta topic`);
      assert(exercise.statement && typeof exercise.statement === 'object', `${label}: falta statement`);
      assert(nonEmptyString(exercise.statement.latex), `${label}: falta statement.latex`);
      assert(nonEmptyString(exercise.statement.typst), `${label}: falta statement.typst`);
      assert(nonEmptyString(exercise.sourceId) && catalog.sources[exercise.sourceId], `${label}: sourceId desconocido`);
      assert(nonEmptyString(exercise.locator), `${label}: falta locator`);
      assert(isHttpUrl(exercise.url), `${label}: url debe ser http(s)`);

      validateKatexStatement(exercise.statement.latex, label);
      katexChecked += 1;

      if (typstReady) {
        validateTypstStatement(exercise.statement.typst, label);
        typstChecked += 1;
      }

      counts[subject.id][exercise.type] += 1;
      total += 1;

      const { sourceId, locator, url, ...rest } = exercise;
      exercises.push({
        id: `${subject.id}-${exercise.number}`,
        ...rest,
        source: {
          ...catalog.sources[sourceId],
          locator,
          url
        }
      });
    }

    generatedSubjects.set(subject.id, { id: subject.id, exercises });
  }

  const index = {
    subjects: catalog.subjects
      .map((subject) => ({
        id: subject.id,
        name: subject.name,
        count: Object.values(counts[subject.id]).reduce((sum, value) => sum + value, 0)
      }))
      .filter((subject) => subject.count > 0),
    types: catalog.types
      .map((type) => ({
        id: type.id,
        name: type.name,
        count: catalog.subjects.reduce((sum, subject) => sum + counts[subject.id][type.id], 0)
      }))
      .filter((type) => type.count > 0),
    counts: Object.fromEntries(
      catalog.subjects
        .filter((subject) => Object.values(counts[subject.id]).some((value) => value > 0))
        .map((subject) => [
          subject.id,
          Object.fromEntries(catalog.types.map((type) => [type.id, counts[subject.id][type.id]]))
        ])
    ),
    total
  };

  fs.mkdirSync(dataOutDir, { recursive: true });
  const expectedFiles = new Set(['index.json', ...catalog.subjects.filter((s) => index.counts[s.id]).map((s) => s.file)]);
  for (const file of fs.readdirSync(dataOutDir)) {
    if (file.endsWith('.json') && !expectedFiles.has(file)) {
      fs.rmSync(path.join(dataOutDir, file), { force: true });
    }
  }

  writeIfChanged(path.join(dataOutDir, 'index.json'), `${JSON.stringify(index, null, 2)}\n`);
  for (const subject of catalog.subjects) {
    if (!generatedSubjects.has(subject.id) || !index.counts[subject.id]) continue;
    const data = generatedSubjects.get(subject.id);
    const contents = `${JSON.stringify(data, null, 2)}\n`;
    writeIfChanged(path.join(dataOutDir, subject.file), contents);
  }

  syncKatexAssets();

  const typstSummary = typstReady ? `${typstChecked} enunciados Typst compilados` : 'Typst no disponible, compilación omitida';
  console.log(`Ejercicios: ${total} en ${index.subjects.length} materias y ${index.types.length} tipos; ${katexChecked} enunciados LaTeX validados con KaTeX; ${typstSummary}.`);
}

try {
  run();
} catch (error) {
  console.error(`\nError en ejercicios: ${error.message}\n`);
  process.exit(1);
}
