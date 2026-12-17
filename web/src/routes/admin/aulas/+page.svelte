<script>
  import { onMount } from 'svelte';
  import { obtenerMetaAulas } from '$lib/api/admin/academico.js';
  import { fail } from '$lib/admin/feedback.svelte.js';

  let metas = $state([]);
  onMount(async () => {
    try {
      const data = await obtenerMetaAulas();
      metas = data.elementos || [];
    } catch (e) { fail(e); }
  });
</script>

<div class="admin-card">
  <h2>Catálogo de aulas por semestre</h2>
  <p class="admin-muted">El catálogo proviene de la importación de horarios. Gestiona reportes y ocupaciones desde sus secciones.</p>
  <div class="admin-list">
    {#each metas as m (m.semestre)}
      <div class="admin-item">
        <strong>{m.semestre}</strong>
        <span class="admin-badge" class:ok={m.disponible}>{m.disponible ? 'Con horario' : 'Sin horario'}</span>
        {#if m.disponible}
          <p class="admin-muted">Aulas ({m.aulas.length}): {m.aulas.join(', ')}</p>
          <p class="admin-muted">Días: {m.dias.join(', ')} · Horario: {m.inicio_min}–{m.fin_min} min</p>
        {/if}
      </div>
    {/each}
  </div>
</div>
