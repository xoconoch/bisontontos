<script>
  import renderMathInElement from 'katex/contrib/auto-render';
  import 'katex/dist/katex.min.css';

  export let source = '';

  let el;
  let renderedSource = null;

  const options = {
    delimiters: [
      { left: '\\(', right: '\\)', display: false },
      { left: '\\[', right: '\\]', display: true }
    ],
    throwOnError: false,
    strict: 'ignore'
  };

  $: if (el && source !== renderedSource) {
    renderedSource = source;
    el.textContent = source;
    renderMathInElement(el, options);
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

  @media (max-width: 520px) {
    .math-text {
      font-size: 1.06rem;
    }

    .math-text :global(.katex) {
      font-size: 1em;
    }
  }
</style>
