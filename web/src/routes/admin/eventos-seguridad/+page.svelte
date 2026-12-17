<script>
  import { onMount } from 'svelte';
  import { obtenerEventosSeguridad } from '$lib/api/admin/sesion.js';
  import { fail } from '$lib/admin/feedback.svelte.js';

  let items = $state([]);
  let loading = $state(true);
  onMount(async () => {
    try {
      const data = await obtenerEventosSeguridad(200);
      items = data.elementos || [];
    } catch (e) { fail(e); } finally { loading = false; }
  });
</script>

<div class="admin-card">
  <h2>Eventos de seguridad</h2>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !items.length}<p class="admin-muted">Sin eventos.</p>
  {:else}
    <div class="admin-table-wrap">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Tipo</th><th>Actor</th><th>Detalle</th><th>IP hash</th><th>Fecha</th></tr></thead>
        <tbody>
          {#each items as ev (ev.id)}
            <tr><td>{ev.id}</td><td>{ev.tipo}</td><td>{ev.actor}</td><td>{ev.detalle}</td><td>{ev.ip_hash || '—'}</td><td>{ev.creado_en}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
