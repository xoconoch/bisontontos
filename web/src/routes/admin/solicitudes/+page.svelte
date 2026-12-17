<script>
  import { onMount } from 'svelte';
  import { listarSolicitudes, actualizarSolicitud } from '$lib/api/admin/comunidad.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let solicitudes = $state([]);
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarSolicitudes();
      solicitudes = data.elementos || [];
    } catch (e) { fail(e); } finally { loading = false; }
  }
  onMount(load);

  async function resolve(s) {
    try {
      await actualizarSolicitud(s.id, 'resuelta');
      ok('Solicitud resuelta');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Solicitudes</h2>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !solicitudes.length}<p class="admin-muted">Sin solicitudes.</p>
  {:else}
    <div class="admin-list">
      {#each solicitudes as s (s.id)}
        <div class="admin-item">
          <div class="admin-actions" style="justify-content: space-between;">
            <strong>#{s.id} · {s.nombre} &lt;{s.correo}&gt;</strong>
            <span class="admin-badge" class:ok={s.estado === 'resuelta'}>{s.estado}</span>
          </div>
          <p style="margin: 6px 0;">{s.mensaje}</p>
          <p class="admin-muted">{s.creado_en}{s.id_profesor ? ` · profesor #${s.id_profesor}` : ''}</p>
          {#if s.estado === 'abierta'}
            <button class="admin-btn small" type="button" onclick={() => resolve(s)}>Marcar resuelta</button>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
