<script>
  import { onMount } from 'svelte';
  import { api, fmtAvg } from '$lib/api.js';
  import { siteConfig, stats, loadStats } from '$lib/stores.js';

  let q = '';
  let verified = '';
  let department = '';
  let sort = 'name';
  let page = 1;
  let limit = 24;
  let total = 0;
  let items = [];
  let loading = false;
  let error = '';

  const sortLabels = {
    name: 'Nombre (A-Z)',
    rating: 'Mejor promedio',
    reviews: 'Más reseñados',
    recent: 'Agregados recientemente'
  };

  async function search(resetPage = true) {
    if (resetPage) page = 1;
    loading = true;
    error = '';
    try {
      const params = new URLSearchParams();
      if (q.trim()) params.set('q', q.trim());
      if (verified) params.set('verified', verified);
      if (department) params.set('department', department);
      if (sort) params.set('sort', sort);
      params.set('page', String(page));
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

  onMount(() => {
    const sp = new URLSearchParams(window.location.search);
    q = sp.get('q') || '';
    verified = sp.get('verified') || '';
    department = sp.get('department') || '';
    sort = sp.get('sort') || 'name';
    page = Number(sp.get('page') || 1) || 1;
    loadStats();
    search(false);
  });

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

  function clearFilters() {
    q = '';
    verified = '';
    department = '';
    sort = 'name';
    search(true);
  }
</script>

<svelte:head><title>Bisontontos | Reseñas de profesores FCFM UANL</title></svelte:head>

<h1>Bienvenido al mundo de Bisontontos.</h1>

<div class="lead-box">
  <p style="margin-top:0">
    <span class="highlight-bar">Con Bisontontos puedes leer y escribir reseñas anónimas de los profesores de la Facultad de Ciencias Físico Matemáticas de la UANL. Sin cuentas, sin anuncios y sin vueltas.</span>
  </p>
  <p style="margin-bottom:0">Busca por nombre, materia o departamento, o agrega a un profesor que falte en la lista.</p>
</div>

{#if $stats}
  <div class="rating-grid">
    <div class="stat-box"><b>{$stats.professors}</b><span>Profesores</span></div>
    <div class="stat-box"><b>{$stats.reviews}</b><span>Reseñas visibles</span></div>
    <div class="stat-box"><b>{$stats.verified}</b><span>Verificados</span></div>
    <div class="stat-box"><b>{$stats.imported_reviews}</b><span>Importadas</span></div>
  </div>
{/if}

<form class="search-grid" on:submit|preventDefault={() => search(true)}>
  <input type="search" bind:value={q} placeholder="Buscar profesor, materia o departamento..." aria-label="Buscar" />
  <select bind:value={verified} aria-label="Estado de verificación">
    <option value="">Todos</option>
    <option value="verified">Verificados</option>
    <option value="unverified">No verificados</option>
  </select>
  <select bind:value={sort} aria-label="Ordenar">
    {#each Object.entries(sortLabels) as [value, label]}
      <option value={value}>{label}</option>
    {/each}
  </select>
  <div style="grid-column: 1 / -1; display:flex; gap:8px; flex-wrap:wrap;">
    <button class="btn" type="submit">Buscar</button>
    <button class="btn dark" type="button" on:click={search}>Aplicar filtros</button>
    <button class="btn dark" type="button" on:click={clearFilters}>Limpiar</button>
    <a class="btn aqua" href="/agregar" style="margin-left:auto">+ Agregar profesor</a>
  </div>
</form>

{#if error}
  <div class="error-box">{error}</div>
{/if}

<div style="display:flex; justify-content:space-between; align-items:center; gap:10px; flex-wrap:wrap; margin: 16px 0 10px;">
  <strong style="font-family:var(--font-ui)">{loading ? 'Buscando...' : `${total} profesores encontrados`}</strong>
  <span class="hint">Página {page} de {totalPages}</span>
</div>

{#if !loading && items.length === 0}
  <div class="lead-box">
    <strong>No hay resultados con esos filtros.</strong>
    <p style="margin-bottom:0">Prueba con otro nombre o <a href="/agregar">agrega al profesor</a> si no existe todavía.</p>
  </div>
{/if}

{#each items as p}
  <a class="prof-card" href={`/profesor/${p.slug}`}>
    <div>
      <div class="prof-name">
        {p.name}
        {#if p.verified}
          <span class="badge ok">Verificado</span>
        {:else}
          <span class="badge unverified">No verificado</span>
        {/if}
      </div>
      <div class="prof-meta">
        {p.department || 'Sin departamento'}
        {#if p.courses && p.courses.length}
          · {p.courses.length} materia(s) en el semestre
        {/if}
      </div>
    </div>
    <div class="score">
      {fmtAvg(p.average)}
      <small>{p.review_count} reseña(s) · {p.imported_count} imp. · {p.local_count} nuevas</small>
    </div>
  </a>
{/each}

{#if totalPages > 1}
  <div class="pagination">
    <button class="btn dark small" disabled={page <= 1} on:click={() => goPage(page - 1)}>Anterior</button>
    <span class="hint">Página {page} de {totalPages}</span>
    <button class="btn dark small" disabled={page >= totalPages} on:click={() => goPage(page + 1)}>Siguiente</button>
  </div>
{/if}
