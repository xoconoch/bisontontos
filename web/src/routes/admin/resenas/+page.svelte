<script>
  import { onMount } from 'svelte';
  import { listarResenas, actualizarResena, eliminarResena } from '$lib/api/admin/comunidad.js';
  import { confirmSheet } from '$lib/ui.svelte.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let estado = $state('');
  let resenas = $state([]);
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarResenas(estado);
      resenas = data.elementos || [];
    } catch (e) {
      fail(e);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function toggle(r) {
    const next = r.estado === 'visible' ? 'oculta' : 'visible';
    try {
      await actualizarResena(r.id, next);
      ok(`Reseña marcada como ${next}`);
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function remove(r) {
    const sure = await confirmSheet({ title: '¿Eliminar reseña?', message: 'Esta acción no se puede deshacer.', confirmLabel: 'Eliminar', danger: true });
    if (!sure) return;
    try {
      await eliminarResena(r.id);
      ok('Reseña eliminada');
      await load();
    } catch (e) {
      fail(e);
    }
  }
</script>

<div class="admin-card">
  <h2>Reseñas</h2>
  <div class="admin-row">
    <label class="admin-field">Estado
      <select bind:value={estado} onchange={load}>
        <option value="">Todas</option>
        <option value="visible">Visibles</option>
        <option value="oculta">Ocultas</option>
      </select>
    </label>
    <button class="admin-btn" type="button" onclick={load}>Actualizar</button>
  </div>
  {#if loading}
    <p class="admin-muted">Cargando…</p>
  {:else if !resenas.length}
    <p class="admin-muted">Sin reseñas.</p>
  {:else}
    <div class="admin-list" style="margin-top: 12px;">
      {#each resenas as r (r.id)}
        <div class="admin-item">
          <div class="admin-actions" style="justify-content: space-between;">
            <strong>#{r.id} · {r.nombre_profesor || r.id_profesor}</strong>
            <span class="admin-badge" class:ok={r.estado === 'visible'}>{r.estado}</span>
          </div>
          <p style="margin: 8px 0;">{r.comentario}</p>
          <p class="admin-muted">Calificación: {r.calificacion ?? '—'} · Materia: {r.materia || '—'} · {r.creado_en}</p>
          <div class="admin-actions">
            <button class="admin-btn secondary small" type="button" onclick={() => toggle(r)}>{r.estado === 'visible' ? 'Ocultar' : 'Mostrar'}</button>
            <button class="admin-btn danger small" type="button" onclick={() => remove(r)}>Eliminar</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
