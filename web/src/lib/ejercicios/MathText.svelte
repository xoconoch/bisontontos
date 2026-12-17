<script>
  import renderMathInElement from 'katex/contrib/auto-render';
  import 'katex/dist/katex.min.css';

  export let source = '';
  export let references = [];

  let el;
  let renderedKey = null;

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

  function renderSource() {
    if (!el) return;
    const text = String(source || '');
    const refs = (Array.isArray(references) ? references : [])
      .filter((ref) => ref && Number.isFinite(Number(ref.inicio)) && Number.isFinite(Number(ref.fin)))
      .slice()
      .sort((a, b) => Number(a.inicio) - Number(b.inicio));
    el.replaceChildren();
    let cursor = 0;
    for (const ref of refs) {
      const start = codeUnitIndexFromRune(text, Number(ref.inicio));
      const end = codeUnitIndexFromRune(text, Number(ref.fin));
      if (start < cursor || end <= start) continue;
      if (start > cursor) el.appendChild(document.createTextNode(text.slice(cursor, start)));
      const link = document.createElement('a');
      link.className = 'math-ref-link';
      link.href = referenceHref(ref);
      link.textContent = text.slice(start, end);
      el.appendChild(link);
      cursor = end;
    }
    if (cursor < text.length) el.appendChild(document.createTextNode(text.slice(cursor)));
    renderMathInElement(el, options);
  }

  $: renderKey = `${source || ''}\u0000${JSON.stringify(references || [])}`;
  $: if (el && renderKey !== renderedKey) {
    renderedKey = renderKey;
    renderSource();
  }
</script>

<div class="math-text" bind:this={el}></div>

<style>
  .math-text {
    color: var(--ink);
    font-size: 1.12rem;
    line-height: 1.72;
    overflow-wrap: anywhere;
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

  @media (max-width: 520px) {
    .math-text {
      font-size: 1.06rem;
    }

    .math-text :global(.katex) {
      font-size: 1em;
    }
  }
</style>
