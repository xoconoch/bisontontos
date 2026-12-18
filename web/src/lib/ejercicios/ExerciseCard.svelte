<script>
  import Icon from '$lib/Icon.svelte';
  import CopyMenu from './CopyMenu.svelte';
  import MathText from './MathText.svelte';

  /**
   * @typedef {Object} Props
   * @property {any} exercise
   * @property {any} [onSimilar]
   */

  /** @type {Props} */
  let { exercise, onSimilar = null } = $props();

  let source = $derived(exercise.metadatos || {});
  let shortRef = $derived([source.titulo, source.ubicacion].filter(Boolean).join(' · '));
  let ped = $derived(exercise.pedagogico || {});
  let tags = $derived([ped.dominio, ped.nivel, ped.tipo].filter(Boolean));
  let extraTags = $derived(
    (Array.isArray(ped.etiquetas) ? ped.etiquetas : [])
      .map((tag) => String(tag || '').trim())
      .filter(Boolean)
  );
  let related = $derived(exercise.relacionados || []);
  let figures = $derived(exercise.figuras || []);

  function relatedHref(item) {
    const params = new URLSearchParams();
    const nums = Array.isArray(item.numeros_ejercicio) ? item.numeros_ejercicio : [];
    if (nums.length) params.set('ejercicio', nums.join(','));
    if (item.seccion) params.set('seccion', item.seccion);
    if (item.titulo) params.set('titulo', item.titulo);
    return `/ejercicios?${params.toString()}`;
  }

  function formatNumbers(nums) {
    const arr = (Array.isArray(nums) ? nums : []).map(String).filter(Boolean);
    if (!arr.length) return '';
    if (arr.length === 1) return arr[0];
    const ints = arr.map(Number);
    if (ints.every(Number.isInteger) && ints.every((v, i) => i === 0 || v === ints[i - 1] + 1)) {
      return `${arr[0]}–${arr[arr.length - 1]}`;
    }
    return arr.join(', ');
  }
</script>

<article class="ex-card" id={exercise.id} aria-label={`Ejercicio: ${shortRef}`}>
  <header class="ex-top">
    <div class="ex-meta">
      <h2 class="ex-ref">{shortRef}</h2>
      {#if tags.length || extraTags.length}
        <div class="ex-tags">
          {#each tags as tag}<span class="ex-tag">{tag}</span>{/each}
          {#each extraTags as tag}
            {@const calculator = tag.toLocaleLowerCase('es') === 'usar calculadora'}
            {@const star = tag === '*'}
            <span
              class="ex-tag"
              class:calculator-tag={calculator}
              class:star-tag={star}
              title={star ? 'Ejercicio particularmente difícil' : undefined}
              aria-label={star ? 'Ejercicio particularmente difícil' : undefined}
            >
              {#if calculator}<Icon name="calculator" size={11} strokeWidth={2.2} />{/if}
              {tag}
            </span>
          {/each}
        </div>
      {/if}
    </div>
    <div class="ex-actions">
      {#if onSimilar}
        <button class="similar-btn" type="button" onclick={() => onSimilar(exercise.id)} aria-label={`Buscar ejercicios similares a ${shortRef}`}>
          <Icon name="search" size={15} strokeWidth={2.2} />
          <span>Similares</span>
        </button>
      {/if}
      <CopyMenu latex={exercise.katex} typst={exercise.typst} label={`el ejercicio de ${source.titulo}`} />
    </div>
  </header>

  <div class="ex-body">
    <MathText source={exercise.katex} references={exercise.referencias || []} {figures} />
  </div>

  {#if related.length}
    <div class="ex-related">
      <p class="related-title">Ejercicios relacionados</p>
      <ul class="related-list">
        {#each related as item (item.id)}
          <li>
            <a href={relatedHref(item)}>
              {item.titulo}
              {#if item.seccion}· §{item.seccion}{/if}
              {#if item.numeros_ejercicio?.length}
                {#if item.numeros_ejercicio.length > 1}, ejercicios {formatNumbers(item.numeros_ejercicio)}{:else}, ejercicio {item.numeros_ejercicio[0]}{/if}
              {/if}
            </a>
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  <footer class="ex-source" aria-label="Referencia bibliográfica">
    <p class="citation">
      <span class="source-word">Fuente:</span>
      {source.autores}. <em>{source.titulo}</em>{#if source.edicion}, {source.edicion}{/if}{#if source.editorial}, {source.editorial}{/if}, {source.anio}. {source.ubicacion}.
      {#if source.url}
        <a class="source-link" href={source.url} target="_blank" rel="noopener noreferrer">
          Ver en la fuente <Icon name="external" size={12} strokeWidth={2.2} />
        </a>
      {/if}
    </p>
    <p class="license">
      <span class="license-word">Licencia:</span>
      <a href={source.url_licencia} target="_blank" rel="noopener noreferrer">{source.licencia}</a>
      {#if source.atribucion}
        <span class="license-sep" aria-hidden="true">·</span>
        {source.atribucion}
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

  .ex-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-top: 4px;
  }

  .ex-tag {
    padding: 1px 6px;
    border: 1px solid rgba(90, 16, 56, 0.25);
    border-radius: 999px;
    background: rgba(255, 225, 239, 0.45);
    font-size: 0.66rem;
    font-weight: 600;
    color: #5a1038;
  }

  .ex-tag.calculator-tag {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 1px 7px;
    border-color: rgba(146, 86, 10, 0.38);
    background: #fff1c7;
    color: #6b4300;
    font-weight: 700;
  }

  .ex-tag.star-tag {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 1.45em;
    padding: 1px 7px;
    border-color: rgba(120, 35, 70, 0.45);
    background: #fbe3ee;
    color: #6d123d;
    font-size: 0.78rem;
    font-weight: 800;
    line-height: 1.1;
    cursor: help;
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

  .ex-related {
    margin-top: 12px;
    padding: 10px 12px;
    border: 1px solid rgba(60, 32, 42, 0.14);
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.42);
    font-size: 0.78rem;
  }

  .related-title {
    margin: 0 0 5px;
    color: #5a1038;
    font-weight: 700;
  }

  .related-list {
    margin: 0;
    padding-left: 18px;
    color: #4b2e36;
    line-height: 1.55;
  }

  .related-list a {
    color: #6b3450;
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 2px;
  }

  .related-list a:hover {
    color: #8d1b56;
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
