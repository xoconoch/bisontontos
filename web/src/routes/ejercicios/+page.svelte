<script>
  import { afterUpdate, onMount, tick } from 'svelte';
  import { page } from '$app/stores';
  import { goto } from '$app/navigation';
  import Icon from '$lib/Icon.svelte';
  import ExerciseCard from '$lib/ejercicios/ExerciseCard.svelte';
  import { haptic } from '$lib/ui.js';

  const PAGE_SIZE = 12;
  const DATA_BASE = '/ejercicios/data';

  let index = null;
  let indexState = 'loading';
  let subjectState = {};
  let activeSubject = 'all';
  let activeType = 'all';
  let visibleCount = PAGE_SIZE;
  let lastHash = '';

  $: urlSubject = $page.url.searchParams.get('materia') || 'all';
  $: urlType = $page.url.searchParams.get('tipo') || 'all';

  $: if (urlSubject !== activeSubject || urlType !== activeType) {
    activeSubject = urlSubject;
    activeType = urlType;
    visibleCount = PAGE_SIZE;
  }

  $: neededSubjectIds = index
    ? activeSubject === 'all'
      ? index.subjects.map((subject) => subject.id)
      : index.subjects.some((subject) => subject.id === activeSubject)
        ? [activeSubject]
        : []
    : [];

  $: if (index) {
    for (const id of neededSubjectIds) {
      if (!subjectState[id]) loadSubject(id);
    }
  }

  $: loadingNeeded =
    indexState === 'ready' &&
    neededSubjectIds.some((id) => !subjectState[id] || subjectState[id].status === 'loading');
  $: failedNeeded = neededSubjectIds.find((id) => subjectState[id]?.status === 'error') || null;
  $: isLoading = indexState === 'loading' || loadingNeeded;

  $: subjectIndex = index
    ? Object.fromEntries(index.subjects.map((subject, order) => [subject.id, { ...subject, order }]))
    : {};
  $: typeIndex = index
    ? Object.fromEntries(index.types.map((type, order) => [type.id, { ...type, order }]))
    : {};

  $: loadedExercises = index
    ? index.subjects.flatMap((subject) => {
        const state = subjectState[subject.id];
        if (!state || state.status !== 'ready') return [];
        return state.exercises.map((exercise) => ({
          ...exercise,
          subjectId: subject.id,
          _subjectOrder: subjectIndex[subject.id].order
        }));
      })
    : [];

  $: filtered = loadedExercises
    .filter((exercise) => activeSubject === 'all' || exercise.subjectId === activeSubject)
    .filter((exercise) => activeType === 'all' || exercise.type === activeType)
    .sort((a, b) => a._subjectOrder - b._subjectOrder || a.number - b.number);

  $: visibleExercises = filtered.slice(0, visibleCount);
  $: hasMore = visibleCount < filtered.length;

  $: countAllSubjects = index
    ? activeType === 'all'
      ? index.total
      : index.types.find((type) => type.id === activeType)?.count ?? 0
    : 0;
  $: countAllTypes = index
    ? activeSubject === 'all'
      ? index.total
      : index.subjects.find((subject) => subject.id === activeSubject)?.count ?? 0
    : 0;
  $: subjectOptions = index
    ? index.subjects.map((subject) => ({
        ...subject,
        count: activeType === 'all' ? subject.count : index.counts?.[subject.id]?.[activeType] ?? 0
      }))
    : [];
  $: typeOptions = index
    ? index.types.map((type) => ({
        ...type,
        count: activeSubject === 'all' ? type.count : index.counts?.[activeSubject]?.[type.id] ?? 0
      }))
    : [];
  $: hasActiveFilters = activeSubject !== 'all' || activeType !== 'all';
  $: unknownSubject =
    index && activeSubject !== 'all' && !index.subjects.some((subject) => subject.id === activeSubject);
  $: unknownType =
    index && activeType !== 'all' && !index.types.some((type) => type.id === activeType);

  afterUpdate(() => {
    scrollToHash();
  });

  onMount(() => {
    loadIndex();
    window.addEventListener('hashchange', handleHashChange);
    return () => window.removeEventListener('hashchange', handleHashChange);
  });

  async function loadIndex() {
    indexState = 'loading';
    try {
      const response = await fetch(`${DATA_BASE}/index.json`);
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = await response.json();
      if (!data || !Array.isArray(data.subjects) || !Array.isArray(data.types)) {
        throw new Error('Formato de catálogo inválido');
      }
      index = data;
      indexState = 'ready';
    } catch {
      indexState = 'error';
    }
  }

  async function loadSubject(id) {
    subjectState = { ...subjectState, [id]: { status: 'loading', exercises: [] } };
    try {
      const response = await fetch(`${DATA_BASE}/${encodeURIComponent(id)}.json`);
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = await response.json();
      if (!data || !Array.isArray(data.exercises)) throw new Error('Formato de materia inválido');
      subjectState = { ...subjectState, [id]: { status: 'ready', exercises: data.exercises } };
    } catch {
      subjectState = { ...subjectState, [id]: { status: 'error', exercises: [] } };
    }
  }

  function retryLoad() {
    if (indexState === 'error' || !index) {
      loadIndex();
      return;
    }
    const next = { ...subjectState };
    for (const id of neededSubjectIds) {
      if (next[id]?.status === 'error') delete next[id];
    }
    subjectState = next;
    haptic(6);
  }

  function setFilter(name, value) {
    const current = name === 'materia' ? activeSubject : activeType;
    if (current === value) return;
    const params = new URLSearchParams($page.url.searchParams);
    if (value === 'all') params.delete(name);
    else params.set(name, value);
    const query = params.toString();
    haptic(6);
    goto(query ? `/ejercicios?${query}` : '/ejercicios', {
      replaceState: true,
      noScroll: true,
      keepFocus: true
    });
  }

  function clearFilters() {
    if (activeSubject === 'all' && activeType === 'all') return;
    haptic(6);
    goto('/ejercicios', { replaceState: true, noScroll: true, keepFocus: true });
  }

  function loadMore() {
    visibleCount = Math.min(filtered.length, visibleCount + PAGE_SIZE);
    haptic(4);
    tick().then(() => {
      if (!hasMore) document.getElementById('result-summary')?.focus({ preventScroll: true });
    });
  }

  function scrollToHash() {
    if (typeof window === 'undefined') return;
    const raw = window.location.hash.slice(1);
    if (!raw) return;
    let hash;
    try {
      hash = decodeURIComponent(raw);
    } catch {
      hash = raw;
    }
    if (!hash || hash === lastHash) return;

    const position = filtered.findIndex((exercise) => exercise.id === hash);
    if (position === -1) return;

    // Si el ejercicio está más allá del bloque visible, ampliamos la página
    // hasta incluirlo antes de intentar desplazarnos a su ancla.
    if (position >= visibleCount) {
      visibleCount = Math.max(visibleCount, Math.ceil((position + 1) / PAGE_SIZE) * PAGE_SIZE);
      return;
    }

    tick().then(() => {
      const target = document.getElementById(hash);
      if (!target) return;
      lastHash = hash;
      const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      target.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' });
    });
  }

  function handleHashChange() {
    lastHash = '';
    scrollToHash();
  }
</script>

<svelte:head>
  <title>Ejercicios | Bisontontos</title>
  <link rel="stylesheet" href="/katex/katex.min.css" />
</svelte:head>

<div class="ex-page">
  <h1 class="sr-only">Ejercicios</h1>

  {#if index}
    <section class="filter-panel" aria-label="Filtros de ejercicios">
      <label class="filter-field" for="filter-materia">
        <span class="filter-label">Materia</span>
        <select
          id="filter-materia"
          class="filter-select"
          value={activeSubject}
          on:change={(event) => setFilter('materia', event.currentTarget.value)}
        >
          <option value="all">Todas las materias ({countAllSubjects})</option>
          {#if unknownSubject}
            <option value={activeSubject}>Selección no disponible</option>
          {/if}
          {#each subjectOptions as subject (subject.id)}
            <option value={subject.id}>{subject.name} ({subject.count})</option>
          {/each}
        </select>
      </label>

      <label class="filter-field" for="filter-tipo">
        <span class="filter-label">Tipo</span>
        <select
          id="filter-tipo"
          class="filter-select"
          value={activeType}
          on:change={(event) => setFilter('tipo', event.currentTarget.value)}
        >
          <option value="all">Todos los tipos ({countAllTypes})</option>
          {#if unknownType}
            <option value={activeType}>Selección no disponible</option>
          {/if}
          {#each typeOptions as type (type.id)}
            <option value={type.id}>{type.name} ({type.count})</option>
          {/each}
        </select>
      </label>

      {#if hasActiveFilters}
        <button class="clear-filters" type="button" on:click={clearFilters}>
          <Icon name="close" size={14} strokeWidth={2.4} /> Limpiar filtros
        </button>
      {/if}
    </section>
  {/if}

  {#if indexState === 'loading'}
    <div class="state-panel" role="status" aria-live="polite">
      <span class="loading-dots" aria-hidden="true"><i></i><i></i><i></i></span>
      <p>Cargando ejercicios…</p>
    </div>
  {:else if indexState === 'error'}
    <div class="state-panel" role="alert">
      <span class="state-icon"><Icon name="alert" size={24} /></span>
      <strong>No se pudo cargar el catálogo</strong>
      <p>Revisa tu conexión e inténtalo de nuevo.</p>
      <button class="btn dark small" type="button" on:click={retryLoad}>
        <Icon name="refresh" size={16} /> Reintentar
      </button>
    </div>
  {:else if failedNeeded}
    <div class="state-panel" role="alert">
      <span class="state-icon"><Icon name="alert" size={24} /></span>
      <strong>No se pudieron cargar los ejercicios</strong>
      <p>Puede que no tengas conexión o que el archivo aún no esté disponible.</p>
      <button class="btn dark small" type="button" on:click={retryLoad}>
        <Icon name="refresh" size={16} /> Reintentar
      </button>
    </div>
  {:else if isLoading}
    <div class="state-panel" role="status" aria-live="polite">
      <span class="loading-dots" aria-hidden="true"><i></i><i></i><i></i></span>
      <p>Cargando ejercicios…</p>
    </div>
  {:else if filtered.length === 0}
    <div class="state-panel">
      <span class="state-icon"><Icon name="search" size={24} /></span>
      <strong>Sin resultados</strong>
      <p>No hay ejercicios con esa combinación de filtros.</p>
      <button class="btn small" type="button" on:click={clearFilters}>Limpiar filtros</button>
    </div>
  {:else}
    <p class="result-summary" id="result-summary" tabindex="-1" aria-live="polite">
      {#if filtered.length <= PAGE_SIZE}
        {filtered.length} {filtered.length === 1 ? 'ejercicio' : 'ejercicios'}
      {:else}
        Mostrando {visibleExercises.length} de {filtered.length} ejercicios
      {/if}
    </p>

    <div class="exercise-list">
      {#each visibleExercises as exercise (exercise.id)}
        <ExerciseCard
          exercise={exercise}
          number={exercise.number}
          subjectName={subjectIndex[exercise.subjectId]?.name || ''}
          typeName={typeIndex[exercise.type]?.name || ''}
        />
      {/each}
    </div>

    {#if hasMore}
      <div class="more-wrap">
        <button class="btn aqua" type="button" on:click={loadMore}>Cargar más</button>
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

  .filter-panel {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
    align-items: end;
    gap: 12px;
    padding: 14px 16px;
    border: 1.5px solid rgba(60, 32, 42, 0.35);
    border-radius: 14px;
    background: rgba(255, 255, 255, 0.34);
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.65);
  }

  .filter-field {
    display: flex;
    flex-direction: column;
    gap: 5px;
    min-width: 0;
  }

  .filter-label {
    color: #5a1038;
    font-family: var(--font-display);
    font-size: 0.58rem;
    letter-spacing: 0.07em;
    line-height: 1.2;
    text-transform: uppercase;
  }

  .filter-select {
    width: 100%;
    min-width: 0;
    min-height: 44px;
    padding: 9px 36px 9px 12px;
    border: 1.5px solid #2a1820;
    border-radius: 10px;
    background-color: #fff8f4;
    color: #2a1820;
    font-family: var(--font-base);
    font-size: 0.92rem;
    font-weight: 600;
    line-height: 1.25;
    text-overflow: ellipsis;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(42, 24, 32, 0.45);
    transition: background-color 0.12s ease;
  }

  .filter-select:hover {
    background-color: #fff;
  }

  .clear-filters {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    min-height: 44px;
    padding: 0 12px;
    border: 1px solid rgba(35, 23, 28, 0.38);
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.5);
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.8rem;
    font-weight: 600;
    white-space: nowrap;
    cursor: pointer;
    transition: background 0.12s ease, transform 0.1s ease;
  }

  .clear-filters:hover {
    background: #fff;
  }

  .clear-filters:active {
    transform: translateY(1px);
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

  .ex-footnote {
    margin: 0 2px;
    color: #4b2e36;
    font-size: 0.76rem;
    line-height: 1.5;
  }

  @media (max-width: 700px) {
    .filter-panel {
      grid-template-columns: 1fr;
      align-items: stretch;
      gap: 10px;
    }

    .filter-select {
      font-size: 1rem;
    }

    .clear-filters {
      justify-self: start;
    }
  }

  @media (max-width: 520px) {
    .filter-panel {
      padding: 12px;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .filter-select,
    .clear-filters {
      transition: none;
    }

    .loading-dots i {
      animation: none;
      opacity: 0.7;
    }
  }
</style>
