<script>
  import { onMount } from 'svelte';
  import { listarReportes, actualizarReporte } from '$lib/api/admin/comunidad.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let estado = $state('');
  let reportes = $state([]);
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarReportes(estado);
      reportes = data.elementos || [];
    } catch (e) { fail(e); } finally { loading = false; }
  }
  onMount(load);

  async function resolve(r) {
    try {
      await actualizarReporte(r.id, 'resuelto');
      ok('Reporte resuelto');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Reportes de reseñas</h2>
  <div class="admin-row">
    <label class="admin-field">Estado
      <select bind:value={estado} onchange={load}>
        <option value="">Todos</option>
        <option value="abierto">Abiertos</option>
        <option value="resuelto">Resueltos</option>
      </select>
    </label>
    <button class="admin-btn" type="button" onclick={load}>Actualizar</button>
  </div>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !reportes.length}<p class="admin-muted">Sin reportes.</p>
  {:else}
    <div class="admin-list" style="margin-top: 12px;">
      {#each reportes as r (r.id)}
        <div class="admin-item">
          <div class="admin-actions" style="justify-content: space-between;">
            <strong>Reporte #{r.id} · reseña #{r.id_resena}</strong>
            <span class="admin-badge" class:warn={r.estado === 'abierto'}>{r.estado}</span>
          </div>
          <p style="margin: 6px 0;"><strong>{r.motivo}</strong> — {r.detalles || 'Sin detalles'}</p>
          <p class="admin-muted">{r.creado_en}</p>
          {#if r.estado === 'abierto'}
            <button class="admin-btn small" type="button" onclick={() => resolve(r)}>Marcar resuelto</button>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
