<script>
  import Icon from '$lib/Icon.svelte';
  import CopyMenu from './CopyMenu.svelte';
  import MathText from './MathText.svelte';

  export let exercise;
  export let number;
  export let subjectName;
  export let typeName;

  $: formattedNumber = String(number).padStart(2, '0');
  $: source = exercise.source;
  $: typeDot = exercise.type === 'macheteo' ? 'dot-pink' : 'dot-aqua';
</script>

<article class="ex-card" id={exercise.id} aria-label={`Ejercicio ${number} de ${subjectName}, ${typeName}`}>
  <header class="ex-top">
    <div class="ex-meta">
      <h2 class="ex-number">Ejercicio {formattedNumber}</h2>
      <span class="ex-meta-sep" aria-hidden="true">·</span>
      <span class="ex-subject">{subjectName}</span>
      <span class="ex-meta-sep" aria-hidden="true">·</span>
      <span class="ex-type"><i class="type-dot {typeDot}" aria-hidden="true"></i>{typeName}</span>
    </div>
    <CopyMenu latex={exercise.statement.latex} typst={exercise.statement.typst} label={`el ejercicio ${number} de ${subjectName}`} />
  </header>

  <div class="ex-body">
    <MathText source={exercise.statement.latex} />
  </div>

  <footer class="ex-source" aria-label="Referencia bibliográfica">
    <p class="citation">
      <span class="source-word">Fuente:</span>
      {source.authors}. <em>{source.title}</em>{#if source.edition}, {source.edition}{/if}{#if source.publisher}, {source.publisher}{/if}, {source.year}. {source.locator}.
      <a class="source-link" href={source.url} target="_blank" rel="noopener noreferrer">
        Ver en la fuente <Icon name="external" size={12} strokeWidth={2.2} />
      </a>
    </p>
    <p class="license">
      <span class="license-word">Licencia:</span>
      <a href={source.licenseUrl} target="_blank" rel="noopener noreferrer">{source.license}</a>
      <span class="license-sep" aria-hidden="true">·</span>
      Traducción propia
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
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    min-width: 0;
    color: #6b4a56;
    font-size: 0.75rem;
    line-height: 1.35;
  }

  .ex-number {
    margin: 0;
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.75rem;
    font-weight: 700;
    letter-spacing: 0;
    line-height: 1.35;
    text-transform: none;
  }

  .ex-meta-sep {
    color: rgba(75, 46, 54, 0.45);
  }

  .ex-subject,
  .ex-type {
    font-weight: 500;
  }

  .ex-type {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }

  .type-dot {
    display: inline-block;
    width: 7px;
    height: 7px;
    border: 1px solid rgba(35, 23, 28, 0.35);
    border-radius: 50%;
    flex: 0 0 auto;
  }

  .dot-aqua {
    background: #8fd8d2;
  }

  .dot-pink {
    background: #ff9bca;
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
</style>
