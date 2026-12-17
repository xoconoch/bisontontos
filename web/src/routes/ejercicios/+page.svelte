<script>
  import { onMount, tick } from 'svelte';
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import { api } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import ExerciseCard from '$lib/ejercicios/ExerciseCard.svelte';
  import { haptic } from '$lib/ui.js';

  const PAGE_SIZE = 20;
  const MAX_INPUT = 500;

  const emptyFacets = () => ({ dominios: {}, temas: {}, niveles: {}, tipos: {}, idiomas: {} });

  let mounted = false;
  let lastUrlKey = '';
  let searchText = '';
  let activeQuery = '';
  let activeSimilar = '';
  let selectedDominio = '';
  let selectedNivel = '';
  let selectedTipo = '';
  let selectedTema = '';
  let items = [];
  let hasMore = false;
  let loading = false;
  let loadingMore = false;
  let error = '';
  let pendingEmbedding = false;
  let degraded = false;
  let seed = null;
  let facets = emptyFacets();
  let expandedFacets = {};
  let debounceTimer = null;
  let requestSeq = 0;

  $: seedRef = seed
    ? [seed.metadatos?.titulo, seed.metadatos?.ubicacion].filter(Boolean).join(' · ')
    : activeSimilar;
  $: activeFacets = [
    ...(selectedDominio ? [{ kind: 'dominio', value: selectedDominio, label: `Dominio: ${selectedDominio}` }] : []),
    ...(selectedNivel ? [{ kind: 'nivel', value: selectedNivel, label: `Nivel: ${selectedNivel}` }] : []),
    ...(selectedTipo ? [{ kind: 'tipo', value: selectedTipo, label: `Tipo: ${selectedTipo}` }] : []),
    ...(selectedTema ? [{ kind: 'tema', value: selectedTema, label: `Tema: ${selectedTema}` }] : [])
  ];
  $: hasFilters = Boolean(selectedDominio || selectedNivel || selectedTipo || selectedTema);
  $: facetGroups = [
    { kind: 'dominio', key: 'dominios', label: 'Dominio', entries: Object.entries(facets.dominios || {}) },
    { kind: 'nivel', key: 'niveles', label: 'Nivel', entries: Object.entries(facets.niveles || {}) },
    { kind: 'tipo', key: 'tipos', label: 'Tipo', entries: Object.entries(facets.tipos || {}) },
    { kind: 'tema', key: 'temas', label: 'Tema', entries: Object.entries(facets.temas || {}) }
  ]
    .filter((group) => group.entries.length > 0)
    .map((group) => {
      const expanded = Boolean(expandedFacets[group.key]);
      return {
        ...group,
        expanded,
        visible: expanded || group.entries.length <= 10 ? group.entries : group.entries.slice(0, 10)
      };
    });

  onMount(() => {
    mounted = true;
    syncFromURL();
    return () => clearTimeout(debounceTimer);
  });

  $: if (mounted) {
    const key = $page.url.search;
    if (key !== lastUrlKey) {
      lastUrlKey = key;
      clearTimeout(debounceTimer);
      syncFromURL();
    }
  }

  function syncFromURL() {
    const params = $page.url.searchParams;
    const texto = (params.get('texto') || '').trim();
    const similar = (params.get('similar') || '').trim();
    activeQuery = texto;
    activeSimilar = similar;
    selectedDominio = (params.get('dominio') || '').trim();
    selectedNivel = (params.get('nivel') || '').trim();
    selectedTipo = (params.get('tipo') || '').trim();
    selectedTema = (params.get('tema') || '').trim();
    if (texto && searchText !== texto) searchText = texto;
    if (!texto && searchText) searchText = '';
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
    if (activeQuery) params.set('texto', activeQuery);
    if (selectedDominio) params.set('dominio', selectedDominio);
    if (selectedNivel) params.set('nivel', selectedNivel);
    if (selectedTipo) params.set('tipo', selectedTipo);
    if (selectedTema) params.set('tema', selectedTema);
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
      const params = new URLSearchParams();
      params.set('limite', String(PAGE_SIZE));
      params.set('desplazamiento', String(append ? items.length : 0));
      let data;
      let facetData = null;
      if (similarMode && activeSimilar) {
        data = await api(`/ejercicios/${encodeURIComponent(activeSimilar)}/similares?${params}`);
      } else {
        const listParams = filterParams();
        listParams.set('limite', String(PAGE_SIZE));
        listParams.set('desplazamiento', String(append ? items.length : 0));
        const facetParams = filterParams();
        const requests = [api(`/ejercicios?${listParams}`)];
        if (!append) requests.push(api(`/ejercicios/facetas?${facetParams}`).catch(() => null));
        const [list, facetsRes] = await Promise.all(requests);
        data = list;
        facetData = facetsRes || null;
      }
      if (seq !== requestSeq) return;
      const incoming = Array.isArray(data.elementos) ? data.elementos : [];
      items = append ? [...items, ...incoming] : incoming;
      hasMore = Boolean(data.hay_mas);
      degraded = Boolean(data.degradado);
      pendingEmbedding = Boolean(similarMode) && data.embebido === false;
      if (facetData && facetData.facetas) {
        facets = { ...emptyFacets(), ...facetData.facetas };
      }
      error = '';
    } catch (err) {
      if (seq !== requestSeq) return;
      if (!append) {
        items = [];
        hasMore = false;
        pendingEmbedding = false;
        degraded = false;
        facets = emptyFacets();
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
    const texto = Object.prototype.hasOwnProperty.call(over, 'texto') ? over.texto : activeQuery;
    const similar = Object.prototype.hasOwnProperty.call(over, 'similar') ? over.similar : '';
    const dominio = Object.prototype.hasOwnProperty.call(over, 'dominio') ? over.dominio : selectedDominio;
    const nivel = Object.prototype.hasOwnProperty.call(over, 'nivel') ? over.nivel : selectedNivel;
    const tipo = Object.prototype.hasOwnProperty.call(over, 'tipo') ? over.tipo : selectedTipo;
    const tema = Object.prototype.hasOwnProperty.call(over, 'tema') ? over.tema : selectedTema;
    const params = new URLSearchParams();
    if (similar) {
      params.set('similar', similar);
    } else {
      if (texto) params.set('texto', texto);
      if (dominio) params.set('dominio', dominio);
      if (nivel) params.set('nivel', nivel);
      if (tipo) params.set('tipo', tipo);
      if (tema) params.set('tema', tema);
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
    clearTimeout(debounceTimer);
    debounceTimer = setTimeout(() => submitSearch(false), 400);
  }

  function submitSearch(immediate = true) {
    clearTimeout(debounceTimer);
    const q = searchText.trim().slice(0, MAX_INPUT);
    haptic(4);
    if (q === activeQuery && !activeSimilar) {
      if (immediate) runSearch(false, false);
      return;
    }
    navigateWith({ texto: q });
  }

  function clearSearch() {
    searchText = '';
    clearTimeout(debounceTimer);
    haptic(6);
    navigateWith({ texto: '' });
  }

  function toggleFacetExpand(key) {
    expandedFacets = { ...expandedFacets, [key]: !expandedFacets[key] };
  }

  function selectFacet(kind, value) {
    const current = kind === 'dominio' ? selectedDominio
      : kind === 'nivel' ? selectedNivel
      : kind === 'tipo' ? selectedTipo
      : selectedTema;
    const next = current === value ? '' : value;
    haptic(5);
    navigateWith({ [kind]: next });
  }

  function clearFacet(kind) {
    haptic(5);
    navigateWith({ [kind]: '' });
  }

  function clearAllFilters() {
    haptic(6);
    navigateWith({ dominio: '', nivel: '', tipo: '', tema: '' });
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

  function loadMore() {
    if (loadingMore) return;
    haptic(4);
    runSearch(Boolean(activeSimilar), true);
  }
</script>

<svelte:head>
  <title>Ejercicios | Bisontontos</title>
</svelte:head>

<div class="ex-page">
  <h1 class="sr-only">Ejercicios</h1>

  <form class="search-panel" role="search" on:submit|preventDefault={() => submitSearch(true)}>
    <label class="sr-only" for="exercise-search">Buscar ejercicios</label>
    <span class="search-icon" aria-hidden="true"><Icon name="search" size={18} strokeWidth={2.2} /></span>
    <input
      id="exercise-search"
      class="search-input"
      type="search"
      placeholder="Busca por tema o concepto, por ejemplo: ejercicios de inducción matemática"
      autocomplete="off"
      maxlength={MAX_INPUT}
      bind:value={searchText}
      on:input={onInput}
    />
    {#if searchText}
      <button class="search-clear" type="button" aria-label="Limpiar búsqueda" on:click={clearSearch}>
        <Icon name="close" size={16} strokeWidth={2.4} />
      </button>
    {/if}
  </form>

  {#if activeSimilar}
    <div class="similar-banner">
      <p class="similar-label">
        <span class="similar-kicker">Similares a</span>
        <strong>{seedRef}</strong>
      </p>
      <button class="back-btn" type="button" on:click={backToSearch}>
        <Icon name="back" size={14} strokeWidth={2.2} /> Volver
      </button>
    </div>
  {:else}
    <section class="facet-panel" aria-label="Filtrar ejercicios">
      {#each facetGroups as group (group.key)}
        <div class="facet-row">
          <span class="facet-label">{group.label}</span>
          <div class="facet-chips" role="group" aria-label={`Filtrar por ${group.label.toLowerCase()}`}>
            {#each group.visible as [value, count]}
              {@const selected = group.kind === 'dominio' ? selectedDominio === value : group.kind === 'nivel' ? selectedNivel === value : group.kind === 'tipo' ? selectedTipo === value : selectedTema === value}
              <button
                class="facet-chip"
                class:active={selected}
                type="button"
                aria-pressed={selected}
                on:click={() => selectFacet(group.kind, value)}
              >
                {value} <span class="facet-count">{count}</span>
              </button>
            {/each}
            {#if group.entries.length > 10}
              <button class="facet-more" type="button" on:click={() => toggleFacetExpand(group.key)}>
                {group.expanded ? 'Ver menos' : `Ver todos (${group.entries.length})`}
              </button>
            {/if}
          </div>
        </div>
      {/each}
      {#if activeFacets.length}
        <div class="active-filters">
          {#each activeFacets as chip (chip.kind)}
            <button class="filter-chip" type="button" on:click={() => clearFacet(chip.kind)} aria-label={`Quitar filtro ${chip.label}`}>
              <span>{chip.label}</span>
              <Icon name="close" size={13} strokeWidth={2.6} />
            </button>
          {/each}
          <button class="link-btn" type="button" on:click={clearAllFilters}>Limpiar filtros</button>
        </div>
      {/if}
    </section>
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
      <button class="btn dark small" type="button" on:click={() => runSearch(Boolean(activeSimilar), false)}>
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
      {items.length === 1 ? '1 resultado' : `Mostrando ${items.length} resultados`}
    </p>

    <div class="exercise-list">
      {#each items as exercise (exercise.id)}
        <ExerciseCard {exercise} onSimilar={showSimilar} />
      {/each}
    </div>

    {#if error}
      <div class="state-panel compact" role="alert">
        <p>{error}</p>
        <button class="btn dark small" type="button" on:click={loadMore}>
          <Icon name="refresh" size={16} /> Reintentar
        </button>
      </div>
    {:else if hasMore}
      <div class="more-wrap">
        <button class="btn aqua" type="button" disabled={loadingMore} on:click={loadMore}>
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
  }

  .search-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    color: #5a1038;
  }

  .search-input {
    flex: 1 1 auto;
    min-width: 0;
    min-height: 44px;
    padding: 8px 6px;
    border: 0;
    background: transparent;
    color: #2a1820;
    font-family: var(--font-base);
    font-size: 0.95rem;
    font-weight: 500;
    line-height: 1.3;
    outline: none;
  }

  .search-input::placeholder {
    color: #7a5f69;
    font-weight: 400;
  }

  .search-input::-webkit-search-cancel-button {
    display: none;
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

    .search-input {
      font-size: 1rem;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .loading-dots i {
      animation: none;
      opacity: 0.7;
    }
  }

  .facet-panel {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 11px 12px;
    border: 1.5px solid rgba(60, 32, 42, 0.25);
    border-radius: 13px;
    background: rgba(255, 255, 255, 0.24);
  }

  .facet-row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
  }

  .facet-label {
    flex: 0 0 64px;
    padding-top: 6px;
    color: #5a1038;
    font-size: 0.72rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .facet-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    min-width: 0;
  }

  .facet-chip,
  .filter-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    min-height: 30px;
    padding: 3px 10px;
    border: 1px solid rgba(35, 23, 28, 0.3);
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.55);
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.76rem;
    font-weight: 600;
    cursor: pointer;
  }

  .facet-chip.active,
  .filter-chip {
    border-color: #7a1046;
    background: #ffe1ef;
    color: #4b0e2f;
  }

  .facet-count {
    font-size: 0.68rem;
    font-weight: 500;
    opacity: 0.7;
  }

  .facet-more {
    min-height: 30px;
    padding: 3px 8px;
    border: 0;
    background: transparent;
    color: #7a1046;
    font-family: var(--font-base);
    font-size: 0.74rem;
    font-weight: 700;
    text-decoration: underline;
    cursor: pointer;
  }

  .active-filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding-top: 4px;
    border-top: 1px dashed rgba(60, 32, 42, 0.2);
  }

  .degraded-note {
    margin: 0 2px;
    color: #6b4a56;
    font-size: 0.76rem;
    line-height: 1.4;
  }

</style>
