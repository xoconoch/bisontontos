<script>
  import { run, preventDefault } from 'svelte/legacy';

  import { onMount, tick } from 'svelte';
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import ExerciseCard from '$lib/ejercicios/ExerciseCard.svelte';
  import { haptic } from '$lib/ui.svelte.js';

  const PAGE_SIZE = 20;
  const MAX_INPUT = 500;

  const FILTER_KEYS = [
    'dominio', 'tema', 'subtema', 'nivel', 'tipo', 'competencia', 'palabra_clave', 'etiqueta',
    'autor', 'titulo', 'editorial', 'licencia', 'idioma', 'anio',
    'ejercicio', 'seccion', 'capitulo', 'orden'
  ];
  const FILTER_ALIASES = {
    dominio: 'dominio', dominios: 'dominio',
    tema: 'tema', temas: 'tema',
    subtema: 'subtema', subtemas: 'subtema',
    nivel: 'nivel', niveles: 'nivel',
    tipo: 'tipo', tipos: 'tipo',
    competencia: 'competencia', competencias: 'competencia',
    palabra_clave: 'palabra_clave', palabras_clave: 'palabra_clave',
    'palabra-clave': 'palabra_clave', 'palabras-clave': 'palabra_clave',
    'palabra clave': 'palabra_clave', 'palabras clave': 'palabra_clave',
    etiqueta: 'etiqueta', etiquetas: 'etiqueta',
    autor: 'autor', autores: 'autor',
    titulo: 'titulo', titulos: 'titulo',
    editorial: 'editorial',
    licencia: 'licencia',
    idioma: 'idioma', idiomas: 'idioma',
    anio: 'anio', ano: 'anio', año: 'anio', años: 'anio', anos: 'anio',
    ejercicio: 'ejercicio', ejercicios: 'ejercicio',
    seccion: 'seccion', sección: 'seccion', secciones: 'seccion',
    capitulo: 'capitulo', capítulo: 'capitulo', capitulos: 'capitulo', capítulos: 'capitulo',
    orden: 'orden', ordenar: 'orden'
  };
  const FILTER_KEY_PATTERN = new RegExp(
    `(?:^|\\s)(${Object.keys(FILTER_ALIASES)
      .sort((a, b) => b.length - a.length)
      .map((k) => k.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
      .join('|')})\\s*:`,
    'giu'
  );

  const emptyFilters = () => Object.fromEntries(FILTER_KEYS.map((key) => [key, '']));
  const hasOwn = (obj, key) => Object.prototype.hasOwnProperty.call(obj, key);

  function normalizeKey(raw) {
    return raw
      .toLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/\s+/g, ' ')
      .trim();
  }

  function parseSearchSyntax(raw) {
    const text = String(raw || '');
    const filters = emptyFilters();
    const matches = [];
    FILTER_KEY_PATTERN.lastIndex = 0;
    let match;
    while ((match = FILTER_KEY_PATTERN.exec(text)) !== null) {
      const key = FILTER_ALIASES[normalizeKey(match[1])];
      const keyStart = match.index + match[0].indexOf(match[1]);
      matches.push({
        key,
        keyStart,
        valueStart: match.index + match[0].length
      });
    }
    if (!matches.length) return { texto: text.trim(), filters };

    const freeParts = [text.slice(0, matches[0].keyStart)];
    for (let i = 0; i < matches.length; i++) {
      const end = i + 1 < matches.length ? matches[i + 1].keyStart : text.length;
      let value = text.slice(matches[i].valueStart, end).trim();
      if (!value) continue;
      const quote = value[0];
      if (quote === '"' || quote === "'") {
        const close = value.indexOf(quote, 1);
        if (close > 0) {
          const rest = value.slice(close + 1).trim();
          if (rest) freeParts.push(rest);
          value = value.slice(1, close).trim();
        }
      }
      value = value.replace(/\s+/g, ' ').trim();
      if (!value) continue;
      const key = matches[i].key;
      if (key === 'orden') value = normalizeKey(value);
      filters[key] = filters[key] ? `${filters[key]}, ${value}` : value;
    }
    return { texto: freeParts.join(' ').replace(/\s+/g, ' ').trim(), filters };
  }

  function highlightSegments(raw) {
    const text = String(raw || '');
    if (!text) return [];
    const matches = [];
    FILTER_KEY_PATTERN.lastIndex = 0;
    let match;
    while ((match = FILTER_KEY_PATTERN.exec(text)) !== null) {
      const keyStart = match.index + match[0].indexOf(match[1]);
      matches.push({
        keyStart,
        keyEnd: match.index + match[0].length
      });
    }
    if (!matches.length) return [{ text, kind: 'text' }];
    const segments = [];
    if (matches[0].keyStart > 0) {
      segments.push({ text: text.slice(0, matches[0].keyStart), kind: 'text' });
    }
    for (let i = 0; i < matches.length; i++) {
      const end = i + 1 < matches.length ? matches[i + 1].keyStart : text.length;
      const keyEnd = matches[i].keyEnd;
      segments.push({ text: text.slice(matches[i].keyStart, keyEnd), kind: 'key' });
      if (end <= keyEnd) continue;
      const rawValue = text.slice(keyEnd, end);
      const trimmed = rawValue.trim();
      if (!trimmed) {
        segments.push({ text: rawValue, kind: 'empty' });
        continue;
      }
      let valueEnd = rawValue.length;
      let rest = '';
      const quote = trimmed[0];
      if (quote === '"' || quote === "'") {
        const close = trimmed.indexOf(quote, 1);
        if (close > 0) {
          const leadLen = rawValue.length - rawValue.trimStart().length;
          valueEnd = leadLen + close + 1;
          rest = rawValue.slice(valueEnd);
          if (!rest.trim()) {
            valueEnd = rawValue.length;
            rest = '';
          }
        }
      }
      segments.push({ text: rawValue.slice(0, valueEnd), kind: 'value' });
      if (rest) segments.push({ text: rest, kind: 'text' });
    }
    return segments;
  }

  function syncSearchScroll() {
    if (highlightEl && searchInput) highlightEl.scrollLeft = searchInput.scrollLeft;
  }

  function filtersToSyntax(texto, filters) {
    const parts = [];
    if (texto) parts.push(texto);
    for (const key of FILTER_KEYS) {
      const value = (filters[key] || '').trim();
      if (!value) continue;
      const rendered = /[\s]/.test(value) ? `"${value}"` : value;
      parts.push(`${key}: ${rendered}`);
    }
    return parts.join(' ');
  }

  function sameState(parsed, texto, filters) {
    return parsed.texto === texto && FILTER_KEYS.every((key) => (parsed.filters[key] || '') === (filters[key] || ''));
  }

  let mounted = $state(false);
  let lastUrlKey = $state('');
  let searchText = $state('');
  let activeQuery = $state('');
  let activeSimilar = $state('');
  let selectedFilters = $state(emptyFilters());
  let items = $state([]);
  let hasMore = $state(false);
  let loading = $state(false);
  let loadingMore = $state(false);
  let error = $state('');
  let pendingEmbedding = $state(false);
  let degraded = $state(false);
  let seed = $state(null);
  let totalEjercicios = $state(null);
  let searchInput = $state(null);
  let highlightEl = $state(null);
  let helpEl = $state(null);
  let debounceTimer = $state(null);
  let randomSeed = $state('');
  let requestSeq = 0;

  function makeRandomSeed() {
    return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
  }


  function onDocumentPointerDown(event) {
    if (helpEl && helpEl.open && !helpEl.contains(event.target)) {
      helpEl.open = false;
    }
  }

  async function loadExerciseTotal() {
    try {
      const data = await api('/ejercicios/estadisticas');
      const total = Number(data?.ejercicios);
      if (Number.isFinite(total) && total >= 0) totalEjercicios = total;
    } catch {
      // Si falla la consulta, la leyenda simplemente no se muestra.
    }
  }

  onMount(() => {
    mounted = true;
    syncFromURL();
    loadExerciseTotal();
    document.addEventListener('pointerdown', onDocumentPointerDown);
    return () => {
      clearTimeout(debounceTimer);
      document.removeEventListener('pointerdown', onDocumentPointerDown);
    };
  });


  function syncFromURL() {
    const params = $page.url.searchParams;
    const texto = (params.get('texto') || '').trim();
    const similar = (params.get('similar') || '').trim();
    const nextFilters = emptyFilters();
    for (const key of FILTER_KEYS) {
      nextFilters[key] = (params.get(key) || '').trim();
    }
    if (nextFilters.orden) nextFilters.orden = normalizeKey(nextFilters.orden);
    activeQuery = texto;
    activeSimilar = similar;
    selectedFilters = nextFilters;
    if (!sameState(parseSearchSyntax(searchText), texto, nextFilters)) {
      searchText = filtersToSyntax(texto, nextFilters);
    }
    if (!similar && nextFilters.orden === 'aleatorio') {
      if (!randomSeed) randomSeed = makeRandomSeed();
    } else {
      randomSeed = '';
    }
    if (similar) {
      seed = null;
      loadSeed(similar);
    } else {
      seed = null;
    }
    runSearch(Boolean(similar), false);
  }

  async function loadSeed(id) {
    try {
      const data = await api(`/ejercicios/${encodeURIComponent(id)}`);
      if (activeSimilar === id) seed = data;
    } catch {
      // El encabezado usa el id como respaldo.
    }
  }

  function errorMessage(err) {
    if (typeof navigator !== 'undefined' && !navigator.onLine) {
      return 'Sin conexión. Revisa tu red e inténtalo de nuevo.';
    }
    return (err && err.message) || 'No se pudo completar la búsqueda.';
  }

  function filterParams() {
    const params = new URLSearchParams();
    if (activeQuery) params.set('buscar', activeQuery);
    for (const key of FILTER_KEYS) {
      if (selectedFilters[key]) params.set(key, selectedFilters[key]);
    }
    return params;
  }

  async function runSearch(similarMode, append) {
    const seq = ++requestSeq;
    if (append) {
      loadingMore = true;
    } else {
      loading = true;
      error = '';
      pendingEmbedding = false;
      if (!similarMode) hasMore = false;
    }
    try {
      const nextPage = Math.floor((append ? items.length : 0) / PAGE_SIZE) + 1;
      const params = new URLSearchParams();
      params.set('limite', String(PAGE_SIZE));
      params.set('pagina', String(nextPage));
      let data;
      if (similarMode && activeSimilar) {
        data = await api(`/ejercicios/${encodeURIComponent(activeSimilar)}/similares?${params}`);
      } else {
        const listParams = filterParams();
        if (randomMode && randomSeed) {
          listParams.set('semilla', randomSeed);
        }
        listParams.set('limite', String(PAGE_SIZE));
        listParams.set('pagina', String(nextPage));
        data = await api(`/ejercicios?${listParams}`);
      }
      if (seq !== requestSeq) return;
      const incoming = Array.isArray(data.elementos) ? data.elementos : [];
      items = append ? [...items, ...incoming] : incoming;
      hasMore = items.length < Number(data.total || 0);
      degraded = Boolean(data.degradado);
      pendingEmbedding = Boolean(similarMode) && data.embebido === false;
      error = '';
    } catch (err) {
      if (seq !== requestSeq) return;
      if (!append) {
        items = [];
        hasMore = false;
        pendingEmbedding = false;
        degraded = false;
      }
      error = errorMessage(err);
    } finally {
      if (seq === requestSeq) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  function navigateWith(over = {}) {
    const texto = hasOwn(over, 'texto') ? over.texto : activeQuery;
    const similar = hasOwn(over, 'similar') ? over.similar : '';
    const filters = hasOwn(over, 'filters') ? over.filters : selectedFilters;
    const params = new URLSearchParams();
    if (similar) {
      params.set('similar', similar);
    } else {
      if (texto) params.set('texto', texto);
      for (const key of FILTER_KEYS) {
        if (filters[key]) params.set(key, filters[key]);
      }
    }
    const query = params.toString();
    goto(query ? `/ejercicios?${query}` : '/ejercicios', {
      replaceState: false,
      noScroll: true,
      keepFocus: true
    });
  }

  function onInput(event) {
    searchText = event.currentTarget.value;
    tick().then(syncSearchScroll);
    clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => submitSearch(false), 400);
  }

  function submitSearch(immediate = true) {
    clearTimeout(debounceTimer);
    const parsed = parseSearchSyntax(searchText.trim().slice(0, MAX_INPUT));
    haptic(4);
    if (sameState(parsed, activeQuery, selectedFilters) && !activeSimilar) {
      if (immediate) runSearch(false, false);
      return;
    }
    navigateWith({ texto: parsed.texto, filters: parsed.filters });
  }

  function clearSearch() {
    searchText = '';
    clearTimeout(debounceTimer);
    haptic(6);
    navigateWith({ texto: '', filters: emptyFilters() });
  }

  function showSimilar(id) {
    haptic(6);
    navigateWith({ similar: id });
    tick().then(() => window.scrollTo({ top: 0, behavior: 'auto' }));
  }

  function backToSearch() {
    haptic(4);
    navigateWith({ similar: '' });
  }

  function shuffleRandom() {
    haptic(6);
    clearTimeout(debounceTimer);
    const nextSeed = makeRandomSeed();
    if (randomMode) {
      randomSeed = nextSeed;
      runSearch(false, false);
    } else {
      randomSeed = nextSeed;
      navigateWith({ similar: '', filters: { ...selectedFilters, orden: 'aleatorio' } });
    }
    tick().then(() => window.scrollTo({ top: 0, behavior: 'auto' }));
  }

  function loadMore() {
    if (loadingMore) return;
    haptic(4);
    runSearch(Boolean(activeSimilar), true);
  }
  let seedRef = $derived(seed
    ? [seed.metadatos?.titulo, seed.metadatos?.ubicacion].filter(Boolean).join(' · ')
    : activeSimilar);
  let totalEjerciciosTexto = $derived(
    totalEjercicios === null ? '' : Number(totalEjercicios).toLocaleString('es-MX')
  );
  let hasFilters = $derived(FILTER_KEYS.some((key) => key !== 'orden' && Boolean(selectedFilters[key])));
  let effectiveOrder = $derived(normalizeKey(selectedFilters.orden || 'similitud'));
  let randomMode = $derived(!activeSimilar && effectiveOrder === 'aleatorio');
  let hasNonDefaultOrder = $derived(!activeSimilar && effectiveOrder !== 'similitud');
  run(() => {
    if (mounted) {
      const key = $page.url.search;
      if (key !== lastUrlKey) {
        lastUrlKey = key;
        clearTimeout(debounceTimer);
        syncFromURL();
      }
    }
  });
</script>

<svelte:head>
  <title>Ejercicios | Bisontontos</title>
</svelte:head>

<div class="ex-page">
  <h1 class="sr-only">Ejercicios</h1>

  {#if totalEjercicios !== null}
    <p class="search-legend">¡Busca entre {totalEjerciciosTexto} ejercicios!</p>
  {/if}

  <form class="search-panel" class:has-filters={hasFilters || hasNonDefaultOrder} role="search" onsubmit={preventDefault(() => submitSearch(true))}>
    <label class="sr-only" for="exercise-search">Buscar ejercicios</label>
    <span class="search-icon" aria-hidden="true"><Icon name="search" size={18} strokeWidth={2.2} /></span>
    <div class="search-field">
      <div class="search-highlight" aria-hidden="true" bind:this={highlightEl}>
        {#each highlightSegments(searchText) as segment}
          {#if segment.kind === 'key'}
            <span class="hl-key">{segment.text}</span>
          {:else if segment.kind === 'value'}
            <span class="hl-value">{segment.text}</span>
          {:else if segment.kind === 'empty'}
            <span class="hl-empty">{segment.text}</span>
          {:else}{segment.text}{/if}
        {/each}
      </div>
      <input
        id="exercise-search"
        class="search-input"
        type="search"
        placeholder="Integral por partes trigonométrica..."
        autocomplete="off"
        maxlength={MAX_INPUT}
        bind:this={searchInput}
        bind:value={searchText}
        oninput={onInput}
        onscroll={syncSearchScroll}
      />
    </div>
    {#if searchText}
      <button class="search-clear" type="button" aria-label="Limpiar búsqueda" onclick={clearSearch}>
        <Icon name="close" size={16} strokeWidth={2.4} />
      </button>
    {/if}
    <button
      class="search-dice"
      class:active={randomMode}
      type="button"
      onclick={shuffleRandom}
      aria-label={randomMode ? 'Mezclar problemas al azar' : 'Mostrar problemas al azar'}
      title="Problemas al azar"
    >
      <Icon name="dice" size={18} strokeWidth={2.1} />
    </button>
    <details class="search-help" bind:this={helpEl}>
      <summary class="search-help-toggle" aria-label="Ver filtros de búsqueda disponibles">
        <span aria-hidden="true">?</span>
      </summary>
      <div class="search-cheatsheet">
        <p class="cheatsheet-title">Filtros de búsqueda</p>
        <p>Combina texto libre con <code>clave: valor</code>. Para valores con espacios usa comillas: <code>tema: "Ecuaciones cuadráticas"</code>.</p>
        <ul class="cheatsheet-list">
          <li><code>dominio:</code> Cálculo</li>
          <li><code>tema:</code> Integrales definidas</li>
          <li><code>subtema:</code> Regla de la cadena</li>
          <li><code>nivel:</code> avanzado</li>
          <li><code>tipo:</code> problema verbal</li>
          <li><code>competencia:</code> derivar</li>
          <li><code>palabra_clave:</code> antiderivada</li>
          <li><code>etiqueta:</code> usar calculadora</li>
          <li><code>autor:</code> OpenStax</li>
          <li><code>titulo:</code> College Algebra</li>
          <li><code>editorial:</code> OpenStax</li>
          <li><code>licencia:</code> CC BY 4.0</li>
          <li><code>idioma:</code> en</li>
          <li><code>anio:</code> 2021</li>
          <li><code>ejercicio:</code> 384</li>
          <li><code>seccion:</code> 6.9</li>
          <li><code>capitulo:</code> 6</li>
          <li><code>orden:</code> similitud · canonico · aleatorio</li>
        </ul>
      </div>
    </details>
  </form>

  {#if activeSimilar}
    <div class="similar-banner">
      <p class="similar-label">
        <span class="similar-kicker">Similares a</span>
        <strong>{seedRef}</strong>
      </p>
      <button class="back-btn" type="button" onclick={backToSearch}>
        <Icon name="back" size={14} strokeWidth={2.2} /> Volver
      </button>
    </div>
  {/if}

  {#if degraded && !activeSimilar}
    <p class="degraded-note">La búsqueda semántica no está disponible; mostrando coincidencias por texto.</p>
  {/if}

  {#if loading}
    <div class="state-panel" role="status" aria-live="polite">
      <span class="loading-dots" aria-hidden="true"><i></i><i></i><i></i></span>
      <p>Buscando ejercicios…</p>
    </div>
  {:else if error && items.length === 0}
    <div class="state-panel" role="alert">
      <span class="state-icon"><Icon name="alert" size={24} /></span>
      <strong>No se pudo completar la consulta</strong>
      <p>{error}</p>
      <button class="btn dark small" type="button" onclick={() => runSearch(Boolean(activeSimilar), false)}>
        <Icon name="refresh" size={16} /> Reintentar
      </button>
    </div>
  {:else if items.length === 0}
    <div class="state-panel">
      <span class="state-icon"><Icon name="search" size={24} /></span>
      <strong>Sin resultados</strong>
      <p>
        {#if pendingEmbedding}
          Este ejercicio todavía no tiene un vector de búsqueda asignado. Intenta de nuevo más tarde.
        {:else if activeQuery || activeSimilar}
          No encontramos ejercicios parecidos a tu búsqueda. Prueba con otras palabras.
        {:else if hasFilters}
          No hay ejercicios con esos filtros. Prueba a quitar alguno.
        {:else}
          Todavía no hay ejercicios publicados.
        {/if}
      </p>
    </div>
  {:else}
    <p class="result-summary" id="result-summary" tabindex="-1" aria-live="polite">
      {#if randomMode}
        {items.length === 1 ? '1 problema al azar' : `Mostrando ${items.length} problemas al azar`}
      {:else}
        {items.length === 1 ? '1 resultado' : `Mostrando ${items.length} resultados`}
      {/if}
    </p>

    <div class="exercise-list">
      {#each items as exercise (exercise.id)}
        <ExerciseCard {exercise} onSimilar={showSimilar} />
      {/each}
    </div>

    {#if error}
      <div class="state-panel compact" role="alert">
        <p>{error}</p>
        <button class="btn dark small" type="button" onclick={loadMore}>
          <Icon name="refresh" size={16} /> Reintentar
        </button>
      </div>
    {:else if hasMore}
      <div class="more-wrap">
        <button class="btn aqua" type="button" disabled={loadingMore} onclick={loadMore}>
          {loadingMore ? 'Cargando…' : 'Cargar más'}
        </button>
      </div>
    {/if}

    <p class="ex-footnote">
      Los enunciados se traducen al español para fines de estudio. Cada tarjeta enlaza a la fuente original y su licencia.
    </p>
  {/if}
</div>

<style>
  .ex-page {
    display: flex;
    flex-direction: column;
    gap: 16px;
    min-width: 0;
  }

  .search-legend {
    margin: 0 0 -8px;
    color: #5a1038;
    font-family: var(--font-display);
    font-size: clamp(1.15rem, 2vw, 1.45rem);
    font-weight: 700;
    line-height: 1.25;
    letter-spacing: 0.01em;
  }

  .search-panel {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px;
    border: 1.5px solid rgba(60, 32, 42, 0.35);
    border-radius: 14px;
    background: rgba(255, 255, 255, 0.34);
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.65);
    transition: border-color 0.12s ease, background 0.12s ease, box-shadow 0.12s ease;
  }

  .search-panel.has-filters {
    border-color: #7a1046;
    background: rgba(255, 225, 239, 0.5);
    box-shadow: 0 0 0 2px rgba(122, 16, 70, 0.12), inset 0 1px 0 rgba(255, 255, 255, 0.65);
  }

  .search-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    color: #5a1038;
  }

  .search-panel.has-filters .search-icon {
    color: #7a1046;
  }

  .search-field {
    position: relative;
    flex: 1 1 auto;
    min-width: 0;
    height: 44px;
  }

  .search-highlight,
  .search-panel input.search-input[type="search"] {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 44px;
    min-height: 0;
    margin: 0;
    padding: 0 6px;
    font-family: var(--font-base);
    font-size: 0.95rem;
    font-weight: 500;
    line-height: 44px;
  }

  .search-highlight {
    overflow: hidden;
    white-space: pre;
    pointer-events: none;
    color: #2a1820;
  }

  .hl-key {
    color: #7a1046;
    font-weight: 700;
  }

  .hl-value {
    background: rgba(122, 16, 70, 0.11);
    color: #23171c;
    border-radius: 3px;
  }

  .hl-empty {
    color: #b07a90;
  }

  .search-panel input.search-input[type="search"] {
    z-index: 1;
    border: 0;
    border-radius: 0;
    background: transparent;
    box-shadow: none;
    color: transparent;
    caret-color: #2a1820;
    -webkit-appearance: none;
    appearance: none;
    -webkit-text-fill-color: transparent;
    outline: none;
  }

  .search-panel input.search-input[type="search"]:focus {
    outline: none;
  }

  .search-panel input.search-input[type="search"]::placeholder {
    color: #7a5f69;
    font-weight: 400;
    -webkit-text-fill-color: #7a5f69;
  }

  .search-panel input.search-input[type="search"]::selection {
    background: rgba(122, 16, 70, 0.22);
  }

  .search-panel input.search-input[type="search"]::-webkit-search-cancel-button {
    display: none;
  }

  .search-dice {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    width: 36px;
    height: 36px;
    border: 1px solid rgba(35, 23, 28, 0.25);
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.55);
    color: #5a1038;
    cursor: pointer;
    transition: background 0.12s ease, border-color 0.12s ease, transform 0.12s ease;
  }

  .search-dice:hover {
    background: #fff;
  }

  .search-dice:active {
    transform: rotate(-12deg) scale(0.96);
  }

  .search-dice.active {
    border-color: #7a1046;
    background: #ffe1ef;
    color: #4b0e2f;
  }

  .search-help {
    position: relative;
    flex: 0 0 auto;
  }

  .search-help-toggle {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border: 1px solid rgba(35, 23, 28, 0.25);
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.55);
    color: #5a1038;
    font-family: var(--font-base);
    font-size: 0.95rem;
    font-weight: 700;
    cursor: pointer;
    list-style: none;
  }

  .search-help-toggle::-webkit-details-marker {
    display: none;
  }

  .search-help-toggle:hover {
    background: #fff;
  }

  .search-help[open] .search-help-toggle {
    border-color: #7a1046;
    background: #ffe1ef;
    color: #4b0e2f;
  }

  .search-cheatsheet {
    position: absolute;
    top: calc(100% + 10px);
    right: 0;
    z-index: 30;
    width: min(340px, calc(100vw - 32px));
    padding: 14px;
    border: 1.5px solid rgba(35, 23, 28, 0.32);
    border-radius: 12px;
    background: #fffaf6;
    box-shadow: 4px 4px 0 rgba(35, 23, 28, 0.16);
    color: #3b242c;
    font-size: 0.78rem;
    line-height: 1.45;
  }

  .cheatsheet-title {
    margin: 0 0 6px;
    color: #5a1038;
    font-family: var(--font-display);
    font-size: 0.64rem;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }

  .search-cheatsheet p {
    margin: 0 0 9px;
  }

  .cheatsheet-list {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 4px 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .search-cheatsheet code {
    padding: 1px 4px;
    border-radius: 4px;
    background: rgba(122, 16, 70, 0.09);
    color: #5a1038;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.7rem;
  }

  .search-clear {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    width: 36px;
    height: 36px;
    border: 1px solid rgba(35, 23, 28, 0.25);
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.55);
    color: #4b2e36;
    cursor: pointer;
  }

  .search-clear:hover {
    background: #fff;
  }

  .similar-banner {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 11px 14px;
    border: 1.5px solid rgba(90, 16, 56, 0.35);
    border-radius: 12px;
    background: rgba(255, 225, 239, 0.45);
  }

  .similar-label {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    min-width: 0;
    color: #3b242c;
    font-size: 0.86rem;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }

  .similar-kicker {
    color: #7a1046;
    font-family: var(--font-display);
    font-size: 0.56rem;
    letter-spacing: 0.07em;
    text-transform: uppercase;
  }

  .back-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    flex: 0 0 auto;
    min-height: 38px;
    padding: 0 11px;
    border: 1px solid rgba(35, 23, 28, 0.38);
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.6);
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.78rem;
    font-weight: 600;
    cursor: pointer;
  }

  .back-btn:hover {
    background: #fff;
  }

  .result-summary {
    margin: -2px 2px 0;
    color: #4b2e36;
    font-size: 0.78rem;
    font-weight: 600;
    line-height: 1.4;
  }

  .result-summary:focus {
    outline: none;
  }

  .exercise-list {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .state-panel {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 7px;
    padding: 26px 18px;
    border: 2px dashed rgba(60, 32, 42, 0.45);
    border-radius: 14px;
    background: rgba(255, 255, 255, 0.32);
    color: #3b242c;
    text-align: center;
  }

  .state-panel.compact {
    padding: 16px;
  }

  .state-panel p {
    max-width: 46ch;
    margin: 0;
    font-size: 0.9rem;
    line-height: 1.5;
  }

  .state-panel strong {
    color: #23171c;
    font-size: 1rem;
  }

  .state-panel .btn {
    margin-top: 6px;
  }

  .state-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 42px;
    height: 42px;
    border: 1.5px solid #23171c;
    border-radius: 12px;
    background: #fff7f2;
    color: #7a1046;
    box-shadow: 3px 3px 0 rgba(35, 23, 28, 0.2);
  }

  .loading-dots {
    display: inline-flex;
    gap: 5px;
  }

  .loading-dots i {
    display: block;
    width: 8px;
    height: 8px;
    border-radius: 2px;
    background: #7a1046;
    animation: ex-blink 1.1s infinite ease-in-out;
  }

  .loading-dots i:nth-child(2) {
    animation-delay: 0.16s;
  }

  .loading-dots i:nth-child(3) {
    animation-delay: 0.32s;
  }

  @keyframes ex-blink {
    0%,
    80%,
    100% {
      opacity: 0.28;
      transform: translateY(0);
    }
    40% {
      opacity: 1;
      transform: translateY(-2px);
    }
  }

  .more-wrap {
    display: flex;
    justify-content: center;
    margin-top: 2px;
  }

  .more-wrap .btn:disabled {
    opacity: 0.65;
    cursor: wait;
  }

  .ex-footnote {
    margin: 0 2px;
    color: #4b2e36;
    font-size: 0.76rem;
    line-height: 1.5;
  }

  @media (max-width: 520px) {
    .search-panel {
      padding: 8px 10px;
    }

    .search-highlight,
    .search-panel input.search-input[type="search"] {
      font-size: 1rem;
    }

    .cheatsheet-list {
      grid-template-columns: 1fr;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .loading-dots i {
      animation: none;
      opacity: 0.7;
    }
  }

  .degraded-note {
    margin: 0 2px;
    color: #6b4a56;
    font-size: 0.76rem;
    line-height: 1.4;
  }

</style>
