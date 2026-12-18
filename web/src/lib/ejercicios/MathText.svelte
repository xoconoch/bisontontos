<script>
  import { run } from 'svelte/legacy';

  import renderMathInElement from 'katex/contrib/auto-render';
  import 'katex/dist/katex.min.css';

  /**
   * @typedef {Object} Props
   * @property {string} [source]
   * @property {any} [references]
   * @property {any} [figures]
   */

  /** @type {Props} */
  let { source = '', references = [], figures = [] } = $props();

  let el = $state();
  let renderedKey = $state(null);

  const options = {
    delimiters: [
      { left: '\\(', right: '\\)', display: false },
      { left: '\\[', right: '\\]', display: true }
    ],
    throwOnError: false,
    strict: 'ignore'
  };

  function codeUnitIndexFromRune(str, runeIndex) {
    if (runeIndex <= 0) return 0;
    let cu = 0;
    let r = 0;
    while (cu < str.length && r < runeIndex) {
      const cp = str.codePointAt(cu);
      cu += cp > 0xffff ? 2 : 1;
      r++;
    }
    return cu;
  }

  function referenceHref(ref) {
    const params = new URLSearchParams();
    const nums = Array.isArray(ref.destino_numeros_ejercicio) ? ref.destino_numeros_ejercicio : [];
    if (nums.length) params.set('ejercicio', nums.join(','));
    if (ref.destino_seccion) params.set('seccion', ref.destino_seccion);
    if (ref.destino_titulo) params.set('titulo', ref.destino_titulo);
    const query = params.toString();
    return query ? `/ejercicios?${query}` : '/ejercicios';
  }

  function figureURL(fig) {
    if (fig.url) return fig.url;
    if (fig.figura_id) return `/api/figuras/${encodeURIComponent(fig.figura_id)}`;
    return '';
  }

  function createFigureElement(fig) {
    const figure = document.createElement('figure');
    figure.className = 'math-figure';
    const img = document.createElement('img');
    img.src = figureURL(fig);
    img.alt = fig.alt || '';
    img.loading = 'lazy';
    img.decoding = 'async';
    figure.appendChild(img);
    if (fig.leyenda) {
      const caption = document.createElement('figcaption');
      caption.textContent = fig.leyenda;
      figure.appendChild(caption);
    }
    return figure;
  }

  function renderSource() {
    if (!el) return;
    const text = String(source || '');
    const figureList = Array.isArray(figures) ? figures.filter(Boolean) : [];
    const figureByID = new Map(figureList.map((fig) => [String(fig.id || ''), fig]));
    const usedFigureIDs = new Set();

    const events = [];
    const refs = (Array.isArray(references) ? references : [])
      .filter((ref) => ref && Number.isFinite(Number(ref.inicio)) && Number.isFinite(Number(ref.fin)))
      .slice()
      .sort((a, b) => Number(a.inicio) - Number(b.inicio));
    for (const ref of refs) {
      const start = codeUnitIndexFromRune(text, Number(ref.inicio));
      const end = codeUnitIndexFromRune(text, Number(ref.fin));
      if (end > start) events.push({ kind: 'ref', start, end, ref });
    }
    const figureRE = /\{\{figura:([A-Za-z0-9_-]+)\}\}/g;
    let match;
    while ((match = figureRE.exec(text)) !== null) {
      events.push({
        kind: 'figure',
        start: match.index,
        end: match.index + match[0].length,
        figureID: match[1]
      });
    }
    events.sort((a, b) => a.start - b.start || a.end - b.end);

    el.replaceChildren();

    // Cada línea lógica se renderiza en su propio bloque para conservar los
    // saltos de línea e indentar los incisos (a., b., c., ...).
    let currentLine = document.createElement('div');
    currentLine.className = 'math-line';
    let firstText = '';
    el.appendChild(currentLine);

    const finalizeLine = (lineEl, firstLineText) => {
      if (/^\s*[a-h]\.\s/.test(firstLineText)) lineEl.classList.add('inciso');
      if (!lineEl.childNodes.length) lineEl.classList.add('blank');
    };

    const startNewLine = () => {
      finalizeLine(currentLine, firstText);
      currentLine = document.createElement('div');
      currentLine.className = 'math-line';
      firstText = '';
      el.appendChild(currentLine);
    };

    const appendText = (segment) => {
      if (!segment) return;
      let buf = '';
      let delimiter = null; // '[' o '(' cuando estamos dentro de \(...\) o \[...\]

      const flush = () => {
        if (!buf) return;
        if (!firstText && /\S/.test(buf)) firstText = buf;
        currentLine.appendChild(document.createTextNode(buf));
        buf = '';
      };

      for (let i = 0; i < segment.length; i++) {
        const ch = segment[i];
        if (ch === '\\' && i + 1 < segment.length) {
          const next = segment[i + 1];
          if (next === '\\') {
            buf += ch + next;
            i++;
            continue;
          }
          if (!delimiter && (next === '[' || next === '(')) {
            delimiter = next;
          } else if (
            (delimiter === '[' && next === ']') ||
            (delimiter === '(' && next === ')')
          ) {
            delimiter = null;
          }
          if (next === '[' || next === ']' || next === '(' || next === ')') {
            buf += ch + next;
            i++;
            continue;
          }
        }
        if (ch === '\n' && !delimiter) {
          flush();
          startNewLine();
          continue;
        }
        // Los saltos dentro de una fórmula no son saltos de línea visuales.
        buf += ch === '\n' ? ' ' : ch;
      }
      flush();
    };

    let cursor = 0;
    for (const event of events) {
      if (event.start < cursor) continue;
      if (event.start > cursor) appendText(text.slice(cursor, event.start));
      if (event.kind === 'ref') {
        const link = document.createElement('a');
        link.className = 'math-ref-link';
        link.href = referenceHref(event.ref);
        link.textContent = text.slice(event.start, event.end);
        currentLine.appendChild(link);
        if (!firstText) firstText = link.textContent;
      } else {
        const fig = figureByID.get(event.figureID);
        if (fig) {
          usedFigureIDs.add(String(fig.id));
          currentLine.appendChild(createFigureElement(fig));
        } else {
          const literal = text.slice(event.start, event.end);
          currentLine.appendChild(document.createTextNode(literal));
          if (!firstText) firstText = literal;
        }
      }
      cursor = event.end;
    }
    if (cursor < text.length) appendText(text.slice(cursor));
    finalizeLine(currentLine, firstText);
    if (currentLine.classList.contains('blank') && el.children.length > 1) {
      currentLine.remove();
    }
    for (const fig of figureList) {
      if (usedFigureIDs.has(String(fig.id || ''))) continue;
      const figLine = document.createElement('div');
      figLine.className = 'math-line';
      figLine.appendChild(createFigureElement(fig));
      el.appendChild(figLine);
    }
    renderMathInElement(el, options);
  }

  let renderKey = $derived(`${source || ''}\u0000${JSON.stringify(references || [])}\u0000${JSON.stringify(figures || [])}`);
  run(() => {
    if (el && renderKey !== renderedKey) {
      renderedKey = renderKey;
      renderSource();
    }
  });
</script>

<div class="math-text" bind:this={el}></div>

<style>
  .math-text {
    color: var(--ink);
    font-size: 1.12rem;
    line-height: 1.72;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  .math-text :global(.math-line) {
    white-space: pre-wrap;
  }

  .math-text :global(.math-line.inciso) {
    padding-left: 1.5em;
  }

  .math-text :global(.math-line.blank) {
    height: 0.9em;
  }

  .math-text :global(.katex-display) {
    margin: 0.9em 0;
    overflow-x: auto;
    overflow-y: hidden;
    padding: 2px 0;
    text-align: center;
    -webkit-overflow-scrolling: touch;
  }

  .math-text :global(.katex) {
    font-size: 1.08em;
  }

  .math-text :global(.katex-display > .katex) {
    font-size: 1.2em;
    white-space: nowrap;
  }

  .math-text :global(.math-ref-link) {
    color: #7a1046;
    font-weight: 600;
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 2px;
  }

  .math-text :global(.math-ref-link:hover) {
    color: #a31a61;
  }

  .math-text :global(.math-figure) {
    margin: 14px 0;
    padding: 10px;
    border: 1px solid rgba(60, 32, 42, 0.18);
    border-radius: 10px;
    background: #fff;
    text-align: center;
  }

  .math-text :global(.math-figure img) {
    display: block;
    max-width: 100%;
    height: auto;
    margin: 0 auto;
    border-radius: 6px;
  }

  .math-text :global(.math-figure figcaption) {
    margin-top: 8px;
    color: #6b4a56;
    font-size: 0.78rem;
    line-height: 1.45;
  }

  @media (max-width: 520px) {
    .math-text {
      font-size: 1.06rem;
    }

    .math-text :global(.katex) {
      font-size: 1em;
    }
  }
</style>
