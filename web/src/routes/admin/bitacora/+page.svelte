<script>
  import { onMount } from 'svelte';
  import { obtenerBitacora } from '$lib/api/admin/sesion.js';
  import { fail } from '$lib/admin/feedback.svelte.js';

  let items = $state([]);
  let loading = $state(true);
  onMount(async () => {
    try {
      const data = await obtenerBitacora();
      items = data.elementos || [];
    } catch (e) { fail(e); } finally { loading = false; }
  });
</script>

<div class="admin-card">
  <h2>Bitácora de acciones</h2>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !items.length}<p class="admin-muted">Sin registros.</p>
  {:else}
    <div class="admin-table-wrap">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Tipo</th><th>Resumen</th><th>Fecha</th></tr></thead>
        <tbody>
          {#each items as it (it.id)}
            <tr><td>{it.id}</td><td><span class="admin-badge">{it.tipo}</span></td><td>{it.resumen}</td><td>{it.creado_en}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
