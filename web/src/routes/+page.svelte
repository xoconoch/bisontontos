<script>
  import { run, preventDefault, createBubbler } from 'svelte/legacy';

  const bubble = createBubbler();
  import { onMount, onDestroy, tick } from 'svelte';
  import { api, fmtAvg } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import AddProfessorSheet from '$lib/AddProfessorSheet.svelte';
  import PullToRefresh from '$lib/PullToRefresh.svelte';
  import { haptic, toast } from '$lib/ui.svelte.js';
  import {
    getRecentSearches,
    addRecentSearch,
    clearRecentSearches,
    getDirectoryPrefs,
    saveDirectoryPrefs,
    directoryMemory
  } from '$lib/prefs.js';

  const limit = 24;
  const sortLabels = {
    resenas: 'Más reseñados',
    promedio: 'Mejor promedio',
    nombre: 'Nombre (A-Z)',
    recientes: 'Agregados recientemente'
  };
  const sortOptions = [
    ['resenas', 'Más reseñados', 'Ordenados por número de reseñas'],
    ['promedio', 'Mejor promedio', 'Primero los mejor calificados'],
    ['nombre', 'Nombre (A-Z)', 'Orden alfabético'],
    ['recientes', 'Agregados recientemente', 'Primero los más nuevos']
  ];

  let q = $state('');
  let sort = $state('resenas');
  let verified = $state('');
  let loadedPages = 1;
  let total = $state(0);
  let items = $state([]);
  let loading = $state(false);
  let loadingMore = $state(false);
  let error = $state('');
  let moreError = $state('');
  let searchTimer = null;
  let abortCtrl = null;
  let requestSeq = 0;
  let firstLoadDone = $state(false);

  let searchFocused = $state(false);
  let recentSearches = $state([]);
  let blurTimer = null;

  let filterOpen = $state(false);
  let draftSort = $state('resenas');
  let draftVerified = $state('');
  let addOpen = $state(false);

  let sentinel = $state(null);
  let observer = null;
  let scrollRestoreTimer = null;
  let leavingViaCard = false;

  // Al tocar un enlace al directorio estando ya en Inicio, limpiamos la búsqueda activa
  // sin perder el orden/filtros recordados.
  function onDocumentClick(event) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const anchor = event.target && event.target.closest ? event.target.closest('a[href="/"]') : null;
    if (!anchor) return;
    if (window.location.pathname !== '/') return;
    setTimeout(() => {
      readFiltersFromSearch('');
      firstLoadDone = false;
      search(true);
      window.scrollTo(0, 0);
    }, 0);
  }

  function buildSearchParams() {
    const params = new URLSearchParams();
    if (q.trim()) params.set('buscar', q.trim());
    if (sort && sort !== 'resenas') params.set('orden', sort);
    if (verified) params.set('verificado', verified);
    return params;
  }

  function searchKey() {
    const s = buildSearchParams().toString();
    return s ? `?${s}` : '';
  }

  function saveMemory(withScroll = false) {
    directoryMemory.loaded = items.length > 0 || firstLoadDone;
    directoryMemory.search = searchKey();
    directoryMemory.items = items;
    directoryMemory.total = total;
    directoryMemory.page = loadedPages;
    directoryMemory.loadedPages = loadedPages;
    directoryMemory.scrollY = withScroll ? window.scrollY : directoryMemory.scrollY;
    directoryMemory.q = q;
    directoryMemory.sort = sort;
    directoryMemory.verified = verified;
  }

  function syncUrl() {
    const key = searchKey();
    const next = key || window.location.pathname;
    try {
      history.replaceState(history.state, '', next);
    } catch {
      // Sin historial disponible.
    }
  }

  function readFiltersFromSearch(searchStr) {
    const sp = new URLSearchParams(searchStr || '');
    const hasAnyParam = ['buscar', 'orden', 'verificado'].some((key) => sp.has(key));
    const prefs = getDirectoryPrefs();

    q = sp.get('buscar') || '';
    if (hasAnyParam) {
      const urlSort = sp.get('orden') || 'resenas';
      sort = ['resenas', 'promedio', 'nombre', 'recientes'].includes(urlSort) ? urlSort : 'resenas';
      const urlVerified = sp.get('verificado');
      verified = urlVerified === 'si' || urlVerified === 'no' ? urlVerified : '';
    } else {
      sort = prefs.sort;
      verified = prefs.verified;
    }
  }

  async function search(reset = true, options = {}) {
    clearTimeout(searchTimer);
    if (abortCtrl) abortCtrl.abort();
    abortCtrl = new AbortController();
    const seq = ++requestSeq;

    if (reset) {
      loadedPages = 1;
      loading = true;
      moreError = '';
      if (!options.pull) error = '';
    } else {
      loadingMore = true;
      moreError = '';
    }

    const targetPage = reset ? 1 : loadedPages + 1;
    const params = buildSearchParams();
    params.set('limite', String(limit));
    params.set('pagina', String(targetPage));

    try {
      const data = await api('/profesores?' + params.toString(), { signal: abortCtrl.signal });
      if (seq !== requestSeq) return;
      const incoming = data.elementos || [];
      if (reset) {
        items = incoming;
        window.scrollTo({ top: 0, behavior: options.smooth ? 'smooth' : 'auto' });
      } else {
        const seen = new Set(items.map((p) => p.slug));
        items = [...items, ...incoming.filter((p) => !seen.has(p.slug))];
      }
      total = data.total || 0;
      loadedPages = targetPage;
      firstLoadDone = true;
      error = '';
      if (reset) {
        syncUrl();
        saveDirectoryPrefs({ sort, verified });
      }
      saveMemory(false);
      if (reset && options.pull) toast('Directorio actualizado', { type: 'success', duration: 2200 });
    } catch (e) {
      if (e && e.name === 'AbortError') return;
      if (seq !== requestSeq) return;
      if (reset) {
        error = e.message || 'Error de conexión';
        firstLoadDone = true;
      } else {
        moreError = e.message || 'No se pudieron cargar más resultados';
      }
    } finally {
      if (seq === requestSeq) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  async function refreshFromPull() {
    try {
      await search(true, { pull: true });
    } catch {
      // search ya muestra el error.
    }
  }

  function onQueryInput() {
    firstLoadDone = false;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => search(true), 250);
  }

  function commitRecent() {
    if (q.trim().length >= 2) {
      addRecentSearch(q);
      recentSearches = getRecentSearches();
    }
  }

  function submitSearch() {
    clearTimeout(searchTimer);
    commitRecent();
    searchFocused = false;
    search(true);
    if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
  }

  function clearQuery() {
    clearTimeout(searchTimer);
    q = '';
    firstLoadDone = false;
    search(true);
  }

  function selectRecent(term) {
    clearTimeout(searchTimer);
    q = term;
    addRecentSearch(term);
    recentSearches = getRecentSearches();
    searchFocused = false;
    search(true);
  }

  function clearRecent() {
    clearRecentSearches();
    recentSearches = [];
  }

  function onSearchFocus() {
    clearTimeout(blurTimer);
    searchFocused = true;
  }

  function onSearchBlur() {
    clearTimeout(blurTimer);
    blurTimer = setTimeout(() => (searchFocused = false), 140);
  }

  function openFilters() {
    draftSort = sort;
    draftVerified = verified;
    filterOpen = true;
  }

  function resetDraftFilters() {
    draftSort = 'resenas';
    draftVerified = '';
  }

  function applyFilters() {
    const changed = draftSort !== sort || draftVerified !== verified;
    sort = draftSort;
    verified = draftVerified;
    filterOpen = false;
    if (changed) {
      haptic(8);
      firstLoadDone = false;
      search(true);
    }
  }

  function clearChip(key) {
    if (key === 'orden') sort = 'resenas';
    if (key === 'verificado') verified = '';
    haptic(6);
    firstLoadDone = false;
    search(true);
  }

  function clearAllFilters() {
    if (!filterCount) return;
    sort = 'resenas';
    verified = '';
    haptic(6);
    firstLoadDone = false;
    search(true);
  }

  function loadMore() {
    if (!canLoadMore) return;
    search(false);
  }

  function attachObserver() {
    if (observer || !sentinel) return;
    observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) loadMore();
      },
      { rootMargin: '320px 0px' }
    );
    observer.observe(sentinel);
  }

  function detachObserver() {
    if (observer) {
      observer.disconnect();
      observer = null;
    }
  }

  function onCardClick() {
    leavingViaCard = true;
    commitRecent();
    saveMemory(true);
  }

  function retry() {
    if (items.length) {
      moreError = '';
      search(false);
    } else {
      search(true);
    }
  }

  onMount(async () => {
    recentSearches = getRecentSearches();
    document.addEventListener('click', onDocumentClick, true);
    readFiltersFromSearch(window.location.search);

    if (directoryMemory.loaded && directoryMemory.search === searchKey() && directoryMemory.items.length) {
      items = directoryMemory.items;
      total = directoryMemory.total;
      loadedPages = directoryMemory.loadedPages || 1;
      firstLoadDone = true;
      const scrollTarget = directoryMemory.scrollY || 0;
      await tick();
      if (scrollTarget > 0) requestAnimationFrame(() => window.scrollTo(0, scrollTarget));
      // SvelteKit puede aplicar su propia restauración de scroll justo después del montaje.
      if (scrollTarget > 0) scrollRestoreTimer = setTimeout(() => window.scrollTo(0, scrollTarget), 180);
      saveMemory(false);
    } else {
      await search(true);
    }
  });

  onDestroy(() => {
    document.removeEventListener('click', onDocumentClick, true);
    clearTimeout(searchTimer);
    clearTimeout(blurTimer);
    clearTimeout(scrollRestoreTimer);
    detachObserver();
    if (abortCtrl) abortCtrl.abort();
    if (typeof window !== 'undefined') {
      if (leavingViaCard) saveMemory(false);
      else saveMemory(true);
    }
  });
  let filterCount = $derived((sort !== 'resenas' ? 1 : 0) + (verified ? 1 : 0));
  let activeChips = $derived([
    ...(sort !== 'resenas' ? [{ key: 'orden', label: sortLabels[sort] || sort }] : []),
    ...(verified ? [{ key: 'verificado', label: verified === 'si' ? 'Verificados' : 'No verificados' }] : [])
  ]);
  let canLoadMore = $derived(firstLoadDone && !loading && !loadingMore && items.length < total && !moreError && !error);
  let resultLabel = $derived(loading && !items.length ? 'Buscando…' : `${total} ${total === 1 ? 'profesor' : 'profesores'}`);
  let showRecent = $derived(searchFocused && !q.trim() && recentSearches.length > 0);
  run(() => {
    if (typeof window !== 'undefined') {
      if (canLoadMore && sentinel) attachObserver();
      else detachObserver();
    }
  });
</script>

<svelte:head><title>Bisontontos | FCFM UANL</title></svelte:head>

<PullToRefresh onRefresh={refreshFromPull}>
  <h1 class="sr-only">Bisontontos — Herramientas y recursos para la comunidad estudiantil de la FCFM UANL</h1>

  <div class="search-area">
    <form class="search-toolbar" onsubmit={preventDefault(submitSearch)} role="search">
      <div class="search-row">
        <div class="search-field-wrap">
          <div class="search-field">
            <span class="search-icon" aria-hidden="true"><Icon name="search" size={20} /></span>
            <input
              type="search"
              bind:value={q}
              oninput={onQueryInput}
              onfocus={onSearchFocus}
              onblur={onSearchBlur}
              placeholder="Buscar profesor o materia"
              aria-label="Buscar profesor o materia"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              enterkeyhint="search"
              inputmode="search"
            />
            {#if q}
              <button class="clear-btn" type="button" onclick={clearQuery} aria-label="Limpiar búsqueda">
                <Icon name="close" size={18} />
              </button>
            {/if}
          </div>

          {#if showRecent}
            <div class="recent-panel" role="listbox" aria-label="Búsquedas recientes">
              <div class="recent-head">
                <span>Búsquedas recientes</span>
                <button class="link-btn" type="button" onmousedown={preventDefault(bubble('mousedown'))} onclick={clearRecent}>Borrar</button>
              </div>
              {#each recentSearches as term}
                <button class="recent-item" type="button" role="option" aria-selected="false" onmousedown={preventDefault(bubble('mousedown'))} onclick={() => selectRecent(term)}>
                  <Icon name="clock" size={17} />
                  <span>{term}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <button class="filter-btn" type="button" onclick={openFilters} aria-label="Ordenar y filtrar profesores">
          <Icon name="sliders" size={20} />
          <span>Filtros</span>
          {#if filterCount > 0}<span class="filter-count">{filterCount}</span>{/if}
        </button>
      </div>

      <div class="search-meta">
        <span class="result-count" aria-live="polite">{resultLabel}</span>
      </div>
    </form>

    {#if activeChips.length}
      <div class="active-chips" aria-label="Filtros activos">
        {#each activeChips as chip (chip.key)}
          <button class="filter-chip" type="button" onclick={() => clearChip(chip.key)} aria-label={`Quitar filtro ${chip.label}`}>
            <span>{chip.label}</span>
            <Icon name="close" size={14} strokeWidth={2.6} />
          </button>
        {/each}
        {#if activeChips.length > 1}
          <button class="link-btn clear-filters" type="button" onclick={clearAllFilters}>Limpiar todo</button>
        {/if}
      </div>
    {/if}
  </div>

  {#if error}
    <div class="error-box inline-error">
      <span>{error}</span>
      <button class="btn dark small" type="button" onclick={retry}>Reintentar</button>
    </div>
  {/if}

  {#if loading && items.length === 0}
    <div class="skeleton-list" aria-label="Cargando profesores" aria-busy="true">
      {#each Array(5) as _}
        <div class="prof-card skeleton-card">
          <div class="skeleton-lines">
            <span class="skeleton sk-title"></span>
            <span class="skeleton sk-meta"></span>
          </div>
          <span class="skeleton sk-score"></span>
        </div>
      {/each}
    </div>
  {:else}
    <div class:dimmed={loading && items.length > 0}>
      {#if !loading && items.length === 0 && !error}
        <div class="lead-box empty-state">
          <strong>No hay resultados con esa búsqueda.</strong>
          <p>Prueba con otro nombre, limpia los filtros o <button class="inline-add" type="button" onclick={() => (addOpen = true)}>agrega al profesor</button> si no existe todavía.</p>
          {#if filterCount > 0}
            <button class="btn dark small" type="button" onclick={clearAllFilters}>Limpiar filtros</button>
          {/if}
        </div>
      {/if}

      {#each items as p (p.slug)}
        <a class="prof-card" href={`/profesor/${p.slug}`} onclick={onCardClick}>
          <div>
            <div class="prof-name">
              {p.nombre}
              {#if p.verificado}<span class="badge ok">Verificado</span>{/if}
            </div>
            <div class="prof-meta">
              {#if p.materias && p.materias.length}
                Materias: {p.materias.slice(0, 4).map((s) => s.nombre).join(', ')}{#if p.materias.length > 4} y {p.materias.length - 4} más{/if}
              {:else}
                Sin materias registradas
              {/if}
            </div>
          </div>
          <div class="score">
            {fmtAvg(p.promedio)}
            <small>{p.total_resenas} {p.total_resenas === 1 ? 'reseña' : 'reseñas'}</small>
          </div>
        </a>
      {/each}
    </div>

    {#if items.length > 0 && items.length < total}
      <div class="load-more-zone" bind:this={sentinel}>
        {#if loadingMore}
          <div class="load-more-loading" role="status">
            <span class="spinner" aria-hidden="true"></span>
            Cargando más…
          </div>
        {:else if moreError}
          <div class="error-box inline-error">
            <span>{moreError}</span>
            <button class="btn dark small" type="button" onclick={retry}>Reintentar</button>
          </div>
        {:else}
          <button class="btn dark load-more-btn" type="button" onclick={loadMore}>
            Cargar más · {items.length} de {total}
          </button>
        {/if}
      </div>
    {:else if items.length > 0 && items.length >= total && total > limit}
      <p class="list-end">Has visto los {total} profesores.</p>
    {/if}
  {/if}
  <div class="cta-spacer" aria-hidden="true"></div>
</PullToRefresh>

<div class="add-cta">
  <button class="btn cta-add" type="button" onclick={() => (addOpen = true)}>
    <Icon name="plus" size={19} strokeWidth={2.4} />
    Agregar profesor
  </button>
</div>

<AddProfessorSheet open={addOpen} on:close={() => (addOpen = false)} on:created={() => search(true)} />

<Sheet open={filterOpen} title="Ordenar y filtrar" on:close={() => (filterOpen = false)}>
  <div class="filter-sheet">
    <fieldset class="filter-group">
      <legend>Ordenar por</legend>
      {#each sortOptions as [value, label, hint]}
        <label class="choice-row" class:selected={draftSort === value}>
          <input type="radio" name="orden" value={value} bind:group={draftSort} />
          <span class="choice-radio" aria-hidden="true"></span>
          <span class="choice-copy">
            <strong>{label}</strong>
            <small>{hint}</small>
          </span>
        </label>
      {/each}
    </fieldset>

    <fieldset class="filter-group">
      <legend>Verificación</legend>
      <div class="segmented" role="group" aria-label="Filtrar por verificación">
        <button class="segment" class:active={draftVerified === ''} type="button" onclick={() => (draftVerified = '')}>Todos</button>
        <button class="segment" class:active={draftVerified === 'si'} type="button" onclick={() => (draftVerified = 'si')}>Verificados</button>
        <button class="segment" class:active={draftVerified === 'no'} type="button" onclick={() => (draftVerified = 'no')}>No verificados</button>
      </div>
    </fieldset>

    <div class="filter-actions">
      <button class="btn dark filter-btn-secondary" type="button" onclick={resetDraftFilters}>Restablecer</button>
      <button class="btn filter-btn-primary" type="button" onclick={applyFilters}>Aplicar filtros</button>
    </div>
  </div>
</Sheet>

<style>
  .search-area {
    position: relative;
    margin-bottom: 16px;
  }

  .search-toolbar {
    display: block;
    margin: 0;
  }

  .search-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
  }

  .search-field-wrap {
    position: relative;
    min-width: 0;
  }

  .search-field {
    position: relative;
  }

  .search-icon {
    position: absolute;
    left: 13px;
    top: 50%;
    transform: translateY(-50%);
    color: #5a3d47;
    pointer-events: none;
    display: inline-flex;
  }

  .search-field input {
    padding-left: 42px;
    padding-right: 46px;
    min-height: 48px;
    border-radius: 13px;
    font-size: 1rem;
  }

  .clear-btn {
    position: absolute;
    right: 3px;
    top: 50%;
    transform: translateY(-50%);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: #4b2e36;
    cursor: pointer;
  }
  .clear-btn:hover { background: rgba(70, 30, 45, 0.12); }

  .filter-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    min-height: 48px;
    padding: 0 14px;
    border-radius: 13px;
    border: 2px solid #2b1a20;
    background: linear-gradient(180deg, #ffffff, #efe6e1);
    color: #2b1a20;
    font-weight: 700;
    font-size: 0.88rem;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(43, 26, 32, 0.3);
    white-space: nowrap;
  }
  .filter-btn:active { transform: translateY(1px); box-shadow: none; }

  .filter-count {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 21px;
    height: 21px;
    padding: 0 5px;
    border-radius: 999px;
    background: #ff3f9a;
    color: #fff;
    font-size: 0.7rem;
    line-height: 1;
  }

  .add-cta {
    position: fixed;
    left: 0;
    right: 0;
    bottom: calc(var(--tabbar-h) + env(safe-area-inset-bottom, 0px));
    z-index: 40;
    display: flex;
    justify-content: center;
    padding: 9px 14px;
    background: linear-gradient(180deg, rgba(226, 169, 180, 0) 0%, rgba(216, 148, 163, 0.92) 35%, #d48d9b 100%);
    pointer-events: none;
  }

  .cta-add {
    pointer-events: auto;
    width: 100%;
    min-height: 50px;
    gap: 8px;
    font-size: 0.96rem;
    border-radius: 14px;
    background: linear-gradient(180deg, #d8fbf7 0%, #91d4cf 55%, #559b96 100%);
    color: #0f2e2b;
    text-shadow: none;
    border-color: #173d39;
    box-shadow: inset 0 1px 0 rgba(255,255,255,0.8), 0 3px 0 #173d39;
  }

  .cta-spacer { height: 66px; }

  .search-meta {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: 7px;
    padding: 0 3px;
  }

  .result-count {
    font-size: 0.8rem;
    font-weight: 600;
    color: #4f3038;
    text-align: left;
  }

  .recent-panel {
    position: absolute;
    top: calc(100% + 6px);
    left: 0;
    right: 0;
    z-index: 35;
    background: #fbf5f1;
    border: 1.5px solid #3b242c;
    border-radius: 14px;
    box-shadow: 0 14px 32px rgba(35, 12, 22, 0.3);
    padding: 6px;
  }

  .recent-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 6px 8px 4px 10px;
    font-size: 0.72rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    color: #6b4a55;
  }

  .recent-item {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 44px;
    padding: 6px 10px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: #2a1b20;
    font-size: 0.92rem;
    text-align: left;
    cursor: pointer;
  }
  .recent-item:hover,
  .recent-item:active { background: rgba(255, 63, 154, 0.12); }
  .recent-item span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .active-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 7px;
    margin-top: 4px;
  }

  .filter-chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 44px;
    padding: 5px 9px 5px 12px;
    border-radius: 999px;
    border: 1.5px solid #3b242c;
    background: rgba(255, 255, 255, 0.58);
    color: #2a1b20;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .filter-chip:active { transform: scale(0.97); }

  .clear-filters {
    min-height: 44px;
    padding: 0 6px;
    font-size: 0.8rem;
  }

  .inline-error {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }

  .empty-state p { margin-bottom: 10px; }

  .inline-add {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 700;
    text-decoration: underline;
    cursor: pointer;
  }

  .prof-name .badge { margin-left: 5px; vertical-align: 1px; }

  .load-more-zone {
    display: flex;
    justify-content: center;
    padding: 10px 0 4px;
    min-height: 52px;
  }

  .load-more-btn { min-height: 46px; min-width: 220px; }

  .load-more-loading {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 46px;
    font-size: 0.86rem;
    font-weight: 600;
    color: #4f3038;
  }

  .spinner {
    width: 18px;
    height: 18px;
    border-radius: 50%;
    border: 2.5px solid rgba(79, 48, 56, 0.25);
    border-top-color: #7a1046;
    animation: spin 0.75s linear infinite;
  }

  .list-end {
    text-align: center;
    font-size: 0.8rem;
    color: #5d3c46;
    margin: 14px 0 2px;
  }

  .skeleton-list { pointer-events: none; }
  .skeleton-card { align-items: center; min-height: 76px; }
  .skeleton-lines { display: flex; flex-direction: column; gap: 9px; flex: 1; }
  .skeleton {
    display: block;
    border-radius: 7px;
    background: linear-gradient(90deg, rgba(255,255,255,0.28) 25%, rgba(255,255,255,0.62) 50%, rgba(255,255,255,0.28) 75%);
    background-size: 220% 100%;
    animation: shimmer 1.25s ease-in-out infinite;
  }
  .sk-title { width: 58%; height: 16px; }
  .sk-meta { width: 82%; height: 11px; }
  .sk-score { width: 54px; height: 32px; border-radius: 10px; }

  .filter-sheet { display: flex; flex-direction: column; gap: 16px; }

  .filter-group {
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }

  .filter-group legend {
    font-weight: 700;
    font-size: 0.84rem;
    margin-bottom: 7px;
    padding: 0;
  }

  .choice-row {
    display: flex;
    align-items: center;
    gap: 11px;
    min-height: 52px;
    padding: 8px 12px;
    margin-bottom: 6px;
    border: 1.5px solid rgba(59, 36, 44, 0.3);
    border-radius: 12px;
    background: rgba(255, 255, 255, 0.55);
    cursor: pointer;
  }
  .choice-row.selected {
    border-color: #7a1046;
    background: rgba(255, 63, 154, 0.11);
    box-shadow: inset 0 0 0 1px rgba(122, 16, 70, 0.25);
  }
  .choice-row input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .choice-radio {
    flex: 0 0 auto;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 2px solid #3b242c;
    background: #fff;
    position: relative;
  }
  .choice-row.selected .choice-radio { border-color: #7a1046; }
  .choice-row.selected .choice-radio::after {
    content: '';
    position: absolute;
    inset: 3px;
    border-radius: 50%;
    background: #d62a7c;
  }
  .choice-row input:focus-visible + .choice-radio { outline: 2px solid #ffe45c; outline-offset: 2px; }
  .choice-copy { display: flex; flex-direction: column; line-height: 1.25; }
  .choice-copy strong { font-size: 0.93rem; }
  .choice-copy small { font-size: 0.76rem; color: #5f444d; margin-top: 2px; }

  .segmented {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
    padding: 4px;
    border-radius: 13px;
    background: rgba(59, 36, 44, 0.1);
  }

  .segment {
    min-height: 44px;
    padding: 6px 4px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: #3a222a;
    font-weight: 600;
    font-size: 0.8rem;
    cursor: pointer;
  }
  .segment.active {
    background: linear-gradient(180deg, #ff8cc6 0%, #ff3f9a 55%, #d62a7c 100%);
    color: #fff;
    box-shadow: inset 0 1px 0 rgba(255,255,255,0.65), 0 1px 2px rgba(0,0,0,0.25);
  }

  .filter-actions {
    display: grid;
    grid-template-columns: 1fr 1.35fr;
    gap: 10px;
    padding-top: 2px;
  }
  .filter-actions .btn { min-height: 48px; }

  @keyframes spin { to { transform: rotate(360deg); } }
  @keyframes shimmer {
    0% { background-position: 200% 0; }
    100% { background-position: -200% 0; }
  }

  @media (min-width: 861px) {
    .add-cta {
      left: auto;
      right: max(20px, calc((100vw - 940px) / 2 + 24px));
      bottom: 22px;
      padding: 0;
      background: none;
    }
    .cta-add {
      width: auto;
      min-height: 46px;
      padding: 0 18px;
      border-radius: 12px;
    }
    .cta-spacer { height: 0; }
  }

  @media (max-width: 860px) {
    .filter-btn { padding: 0 12px; }
  }

  @media (max-width: 480px) {
    .filter-btn { min-width: 48px; padding: 0 10px; gap: 5px; }
    .filter-btn > span:not(.filter-count) { display: none; }
  }

  @media (prefers-reduced-motion: reduce) {
    .spinner { animation-duration: 2s; }
    .skeleton { animation: none; }
  }
</style>
