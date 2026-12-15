<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, fmtAvg } from '$lib/api.js';

  let q = '';
  let sort = 'reviews';
  let page = 1;
  let limit = 24;
  let total = 0;
  let items = [];
  let loading = false;
  let error = '';
  let searchTimer;

  const sortLabels = {
    reviews: 'Más reseñados',
    rating: 'Mejor promedio',
    name: 'Nombre (A-Z)',
    recent: 'Agregados recientemente'
  };

  async function search(resetPage = true) {
    if (resetPage) page = 1;
    loading = true;
    error = '';
    try {
      const params = new URLSearchParams();
      if (q.trim()) params.set('q', q.trim());
      if (sort && sort !== 'reviews') params.set('sort', sort);
      if (page > 1) params.set('page', String(page));
      params.set('limit', String(limit));
      const data = await api('/professors?' + params.toString());
      items = data.items || [];
      total = data.total || 0;
      const url = new URL(window.location.href);
      url.search = params.toString();
      history.replaceState({}, '', url);
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  function onQueryInput() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => search(true), 250);
  }

  function submitSearch() {
    clearTimeout(searchTimer);
    search(true);
  }

  function clearQuery() {
    clearTimeout(searchTimer);
    q = '';
    search(true);
  }

  function onSortChange() {
    clearTimeout(searchTimer);
    search(true);
  }

  onMount(() => {
    const sp = new URLSearchParams(window.location.search);
    q = sp.get('q') || '';
    sort = sp.get('sort') || 'reviews';
    page = Number(sp.get('page') || 1) || 1;
    search(false);
  });

  onDestroy(() => clearTimeout(searchTimer));

  $: totalPages = Math.max(1, Math.ceil(total / limit));
  $: if (typeof window !== 'undefined' && page > 1 && page > totalPages && !loading) {
    page = totalPages;
    search(false);
  }

  function goPage(p) {
    if (p < 1 || p > totalPages) return;
    page = p;
    search(false);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }
</script>

<svelte:head><title>Bisontontos | Reseñas de profesores FCFM UANL</title></svelte:head>

<h1 class="sr-only">Bisontontos — Reseñas anónimas de profesores de la FCFM UANL</h1>

<form class="search-toolbar" on:submit|preventDefault={submitSearch}>
  <div class="search-field">
    <input
      type="search"
      bind:value={q}
      on:input={onQueryInput}
      placeholder="Buscar profesor o materia..."
      aria-label="Buscar profesor o materia"
      autocomplete="off"
    />
    {#if q}
      <button class="clear-btn" type="button" on:click={clearQuery} aria-label="Limpiar búsqueda">×</button>
    {/if}
  </div>
  <div class="sort-wrap">
    <select bind:value={sort} on:change={onSortChange} aria-label="Ordenar">
      {#each Object.entries(sortLabels) as [value, label]}
        <option value={value}>{label}</option>
      {/each}
    </select>
    <span class="result-count" aria-live="polite">
      {loading ? 'Buscando…' : `${total} ${total === 1 ? 'profesor' : 'profesores'}`}
    </span>
  </div>
  <a class="btn aqua" href="/agregar">+ Agregar profesor</a>
</form>

{#if error}
  <div class="error-box">{error}</div>
{/if}

<div class:dimmed={loading}>
  {#if !loading && items.length === 0}
    <div class="lead-box">
      <strong>No hay resultados con esa búsqueda.</strong>
      <p style="margin-bottom:0">Prueba con otro nombre o <a href="/agregar">agrega al profesor</a> si no existe todavía.</p>
    </div>
  {/if}

  {#each items as p (p.slug)}
    <a class="prof-card" href={`/profesor/${p.slug}`}>
      <div>
        <div class="prof-name">{p.name}</div>
        <div class="prof-meta">
          {#if p.subjects && p.subjects.length}
            Materias: {p.subjects.slice(0, 4).map((s) => s.name).join(', ')}{#if p.subjects.length > 4} y {p.subjects.length - 4} más{/if}
          {:else}
            Sin materias registradas
          {/if}
        </div>
      </div>
      <div class="score">
        {fmtAvg(p.average)}
        <small>{p.review_count} {p.review_count === 1 ? 'reseña' : 'reseñas'}</small>
      </div>
    </a>
  {/each}
</div>

{#if totalPages > 1}
  <div class="pagination">
    <button class="btn dark small" disabled={page <= 1} on:click={() => goPage(page - 1)}>Anterior</button>
    <span class="hint">Página {page} de {totalPages}</span>
    <button class="btn dark small" disabled={page >= totalPages} on:click={() => goPage(page + 1)}>Siguiente</button>
  </div>
{/if}
