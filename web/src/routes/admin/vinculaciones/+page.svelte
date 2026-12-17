<script>
  import { onMount } from 'svelte';
  import { listarVinculaciones, actualizarVinculacion } from '$lib/api/admin/comunidad.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let items = $state([]);
  let targets = $state({});
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarVinculaciones();
      items = data.elementos || [];
    } catch (e) { fail(e); } finally { loading = false; }
  }
  onMount(load);

  async function accept(item) {
    const pid = Number(targets[item.id] || 0);
    if (pid <= 0) { fail(new Error('Escribe el ID del profesor destino')); return; }
    try {
      await actualizarVinculacion(item.id, { estado: 'aceptada', profesor_id: pid });
      ok('Vinculación aceptada');
      await load();
    } catch (e) { fail(e); }
  }

  async function dismiss(item) {
    try {
      await actualizarVinculacion(item.id, { estado: 'descartada' });
      ok('Vinculación descartada');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Vinculaciones pendientes</h2>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !items.length}<p class="admin-muted">Sin vinculaciones pendientes.</p>
  {:else}
    <div class="admin-list">
      {#each items as item (item.id)}
        <div class="admin-item">
          <strong>{item.candidato}</strong>
          <p class="admin-muted">MisProfesores: {item.id_misprofesores} · puntaje {item.puntaje} · {item.motivo}</p>
          <div class="admin-row">
            <label class="admin-field">ID profesor destino
              <input type="number" min="1" bind:value={targets[item.id]} />
            </label>
            <button class="admin-btn small" type="button" onclick={() => accept(item)}>Aceptar</button>
            <button class="admin-btn secondary small" type="button" onclick={() => dismiss(item)}>Descartar</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
