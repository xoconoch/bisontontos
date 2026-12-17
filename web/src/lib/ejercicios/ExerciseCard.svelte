<script>
  import Icon from '$lib/Icon.svelte';
  import CopyMenu from './CopyMenu.svelte';
  import MathText from './MathText.svelte';

  export let exercise;
  export let onSimilar = null;

  $: source = exercise.metadata;
  $: shortRef = [source.title, source.locator].filter(Boolean).join(' · ');
</script>

<article class="ex-card" id={exercise.id} aria-label={`Ejercicio: ${shortRef}`}>
  <header class="ex-top">
    <div class="ex-meta">
      <h2 class="ex-ref">{shortRef}</h2>
    </div>
    <div class="ex-actions">
      {#if onSimilar}
        <button class="similar-btn" type="button" on:click={() => onSimilar(exercise.id)} aria-label={`Buscar ejercicios similares a ${shortRef}`}>
          <Icon name="search" size={15} strokeWidth={2.2} />
          <span>Similares</span>
        </button>
      {/if}
      <CopyMenu latex={exercise.katex} typst={exercise.typst} label={`el ejercicio de ${source.title}`} />
    </div>
  </header>

  <div class="ex-body">
    <MathText source={exercise.katex} />
  </div>

  <footer class="ex-source" aria-label="Referencia bibliográfica">
    <p class="citation">
      <span class="source-word">Fuente:</span>
      {source.authors}. <em>{source.title}</em>{#if source.edition}, {source.edition}{/if}{#if source.publisher}, {source.publisher}{/if}, {source.year}. {source.locator}.
      {#if source.url}
        <a class="source-link" href={source.url} target="_blank" rel="noopener noreferrer">
          Ver en la fuente <Icon name="external" size={12} strokeWidth={2.2} />
        </a>
      {/if}
    </p>
    <p class="license">
      <span class="license-word">Licencia:</span>
      <a href={source.license_url} target="_blank" rel="noopener noreferrer">{source.license}</a>
      {#if source.attribution}
        <span class="license-sep" aria-hidden="true">·</span>
        {source.attribution}
      {/if}
    </p>
  </footer>
</article>

<style>
  .ex-card {
    position: relative;
    margin-bottom: 16px;
    padding: 16px 20px 15px;
    border: 1.5px solid rgba(35, 23, 28, 0.42);
    border-radius: 13px;
    background: linear-gradient(180deg, #fffdfa 0%, #fff8f3 100%);
    color: var(--ink);
    box-shadow: 3px 3px 0 rgba(35, 23, 28, 0.32);
    scroll-margin-top: 18px;
  }

  .ex-top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: start;
    gap: 8px 12px;
    margin-bottom: 12px;
  }

  .ex-meta {
    min-width: 0;
    color: #5a1038;
    font-size: 0.76rem;
    line-height: 1.35;
  }

  .ex-ref {
    margin: 0;
    color: #5a1038;
    font-family: var(--font-base);
    font-size: 0.78rem;
    font-weight: 700;
    letter-spacing: 0;
    line-height: 1.4;
    text-transform: none;
    overflow-wrap: anywhere;
  }

  .ex-actions {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .similar-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    min-height: 34px;
    padding: 5px 10px;
    border: 1px solid rgba(35, 23, 28, 0.38);
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.5);
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.76rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.12s ease, transform 0.1s ease;
  }

  .similar-btn:hover {
    background: #fff;
  }

  .similar-btn:active {
    transform: translateY(1px);
  }

  .ex-body {
    padding: 1px 0 2px;
  }

  .ex-source {
    margin-top: 14px;
    padding-top: 10px;
    border-top: 1px solid rgba(60, 32, 42, 0.16);
    color: #6b4a56;
    font-size: 0.74rem;
    line-height: 1.5;
  }

  .citation {
    margin: 0 0 2px;
    overflow-wrap: anywhere;
  }

  .source-word,
  .license-word {
    color: #5c3d48;
    font-weight: 600;
  }

  .citation em {
    color: #4b2e36;
  }

  .source-link {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    margin-left: 3px;
    color: #6b3450;
    font-weight: 500;
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 2px;
    white-space: nowrap;
  }

  .source-link:hover {
    color: #8d1b56;
  }

  .license {
    margin: 0;
    color: #7a5f69;
    font-size: 0.71rem;
  }

  .license a {
    color: #6b3450;
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 2px;
  }

  .license a:hover {
    color: #8d1b56;
  }

  .license-sep {
    margin: 0 4px;
    opacity: 0.6;
  }

  @media (max-width: 520px) {
    .ex-card {
      margin-bottom: 14px;
      padding: 14px 14px 13px;
      box-shadow: 2px 2px 0 rgba(35, 23, 28, 0.32);
    }

    .source-link {
      white-space: normal;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .similar-btn {
      transition: none;
    }
  }
</style>
