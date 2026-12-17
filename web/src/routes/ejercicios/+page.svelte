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

  let mounted = false;
  let lastUrlKey = '';
  let searchText = '';
  let activeQuery = '';
  let activeSimilar = '';
  let items = [];
  let hasMore = false;
  let loading = false;
  let loadingMore = false;
  let error = '';
  let pendingEmbedding = false;
  let seed = null;
  let debounceTimer = null;
  let requestSeq = 0;

  $: seedRef = seed
    ? [seed.metadata?.title, seed.metadata?.locator].filter(Boolean).join(' · ')
    : activeSimilar;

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
    const q = (params.get('q') || '').trim();
    const similar = (params.get('similar') || '').trim();
    activeQuery = q;
    activeSimilar = similar;
    if (q && searchText !== q) searchText = q;
    if (!q && !similar) searchText = '';
    if (similar) {
      seed = null;
      loadSeed(similar);
      runSearch('', similar, false);
    } else if (q) {
      seed = null;
      runSearch(q, '', false);
    } else {
      requestSeq++;
      seed = null;
      items = [];
      hasMore = false;
      loading = false;
      error = '';
      pendingEmbedding = false;
    }
  }

  async function loadSeed(id) {
    try {
      const data = await api(`/exercises/${encodeURIComponent(id)}`);
      if (activeSimilar === id) seed = data;
    } catch {
      // El encabezado usa el id como respaldo.
    }
  }

  function errorMessage(err) {
    if (err && err.status === 503) {
      return 'El servicio de búsqueda semántica no está disponible. Intenta de nuevo en unos minutos.';
    }
    if (typeof navigator !== 'undefined' && !navigator.onLine) {
      return 'Sin conexión. Revisa tu red e inténtalo de nuevo.';
    }
    return (err && err.message) || 'No se pudo completar la búsqueda.';
  }

  async function runSearch(q, similar, append) {
    const seq = ++requestSeq;
    if (append) {
      loadingMore = true;
    } else {
      loading = true;
      error = '';
      pendingEmbedding = false;
      if (!similar) hasMore = false;
    }
    try {
      const params = new URLSearchParams();
      params.set('limit', String(PAGE_SIZE));
      params.set('offset', String(append ? items.length : 0));
      let data;
      if (similar) {
        data = await api(`/exercises/${encodeURIComponent(similar)}/similar?${params}`);
      } else {
        params.set('q', q);
        data = await api(`/exercises/search?${params}`);
      }
      if (seq !== requestSeq) return;
      const incoming = Array.isArray(data.items) ? data.items : [];
      items = append ? [...items, ...incoming] : incoming;
      hasMore = Boolean(data.has_more);
      pendingEmbedding = Boolean(similar) && data.embedded === false;
      error = '';
    } catch (err) {
      if (seq !== requestSeq) return;
      if (!append) {
        items = [];
        hasMore = false;
        pendingEmbedding = false;
      }
      error = errorMessage(err);
    } finally {
      if (seq === requestSeq) {
        loading = false;
        loadingMore = false;
      }
    }
  }

  function navigate(params) {
    const query = params.toString();
    goto(query ? `/ejercicios?${query}` : '/ejercicios', {
      replaceState: true,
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
    if (!q) {
      navigate(new URLSearchParams());
      return;
    }
    if (q === activeQuery && !activeSimilar) {
      if (immediate) runSearch(q, '', false);
      return;
    }
    const params = new URLSearchParams();
    params.set('q', q);
    navigate(params);
  }

  function clearSearch() {
    searchText = '';
    clearTimeout(debounceTimer);
    haptic(6);
    navigate(new URLSearchParams());
  }

  function showSimilar(id) {
    haptic(6);
    const params = new URLSearchParams();
    params.set('similar', id);
    navigate(params);
    tick().then(() => window.scrollTo({ top: 0, behavior: 'auto' }));
  }

  function backToSearch() {
    haptic(4);
    navigate(new URLSearchParams());
  }

  function loadMore() {
    if (loadingMore) return;
    haptic(4);
    runSearch(activeQuery, activeSimilar, true);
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
  {/if}

  {#if loading}
    <div class="state-panel" role="status" aria-live="polite">
      <span class="loading-dots" aria-hidden="true"><i></i><i></i><i></i></span>
      <p>Buscando ejercicios…</p>
    </div>
  {:else if error && items.length === 0}
    <div class="state-panel" role="alert">
      <span class="state-icon"><Icon name="alert" size={24} /></span>
      <strong>No se pudo completar la búsqueda</strong>
      <p>{error}</p>
      <button class="btn dark small" type="button" on:click={() => runSearch(activeQuery, activeSimilar, false)}>
        <Icon name="refresh" size={16} /> Reintentar
      </button>
    </div>
  {:else if !activeQuery && !activeSimilar}
    <div class="state-panel">
      <span class="state-icon"><Icon name="search" size={24} /></span>
      <strong>Busca un ejercicio</strong>
      <p>Escribe un tema o concepto, por ejemplo: «ejercicios de inducción matemática».</p>
    </div>
  {:else if items.length === 0}
    <div class="state-panel">
      <span class="state-icon"><Icon name="search" size={24} /></span>
      <strong>Sin resultados</strong>
      <p>
        {#if pendingEmbedding}
          Este ejercicio todavía no tiene un vector de búsqueda asignado. Intenta de nuevo más tarde.
        {:else}
          No encontramos ejercicios parecidos a tu búsqueda. Prueba con otras palabras.
        {/if}
      </p>
    </div>
  {:else}
    <p class="result-summary" id="result-summary" tabindex="-1" aria-live="polite">
      {#if items.length === 1}
        1 resultado
      {:else}
        Mostrando {items.length} {hasMore ? 'resultados' : 'resultados'}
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
</style>
