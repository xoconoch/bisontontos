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
    if (ref.destino_numero_ejercicio) params.set('ejercicio', ref.destino_numero_ejercicio);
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
    let cursor = 0;
    for (const event of events) {
      if (event.start < cursor) continue;
      if (event.start > cursor) el.appendChild(document.createTextNode(text.slice(cursor, event.start)));
      if (event.kind === 'ref') {
        const link = document.createElement('a');
        link.className = 'math-ref-link';
        link.href = referenceHref(event.ref);
        link.textContent = text.slice(event.start, event.end);
        el.appendChild(link);
      } else {
        const fig = figureByID.get(event.figureID);
        if (fig) {
          usedFigureIDs.add(String(fig.id));
          el.appendChild(createFigureElement(fig));
        } else {
          el.appendChild(document.createTextNode(text.slice(event.start, event.end)));
        }
      }
      cursor = event.end;
    }
    if (cursor < text.length) el.appendChild(document.createTextNode(text.slice(cursor)));
    for (const fig of figureList) {
      if (usedFigureIDs.has(String(fig.id || ''))) continue;
      el.appendChild(createFigureElement(fig));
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

  .math-text :global(.katex-display) {
    margin: 0.8em 0;
    overflow-x: auto;
    overflow-y: hidden;
    padding: 2px 0;
    -webkit-overflow-scrolling: touch;
  }

  .math-text :global(.katex) {
    font-size: 1.08em;
  }

  .math-text :global(.katex-display > .katex) {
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
