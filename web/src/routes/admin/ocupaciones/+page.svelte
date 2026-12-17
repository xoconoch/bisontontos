<script>
  import { onMount } from 'svelte';
  import { listarOcupaciones, crearOcupacion, actualizarOcupacion, eliminarOcupacion } from '$lib/api/admin/academico.js';
  import { confirmSheet } from '$lib/ui.svelte.js';
  import { ok, fail, camposDe } from '$lib/admin/feedback.svelte.js';

  let ocupaciones = $state([]);
  let ediciones = $state({});
  let form = $state({ semestre: '', aula: '', dia: 1, inicio_min: 420, fin_min: 480, nota: '' });
  let errores = $state({});
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarOcupaciones();
      ocupaciones = data.elementos || [];
      const next = {};
      for (const o of ocupaciones) {
        next[o.id] = { aula: o.aula, dia: o.dia, inicio_min: o.inicio_min, fin_min: o.fin_min, nota: o.nota };
      }
      ediciones = next;
    } catch (e) { fail(e); } finally { loading = false; }
  }
  onMount(load);

  async function crear() {
    errores = {};
    try {
      await crearOcupacion({
        semestre: form.semestre,
        aula: form.aula,
        dia: Number(form.dia),
        inicio_min: Number(form.inicio_min),
        fin_min: Number(form.fin_min),
        nota: form.nota
      });
      form = { ...form, aula: '', nota: '' };
      ok('Ocupación creada');
      await load();
    } catch (e) {
      errores = camposDe(e);
      fail(e);
    }
  }

  async function guardar(o) {
    const edit = ediciones[o.id];
    try {
      await actualizarOcupacion(o.id, {
        aula: edit.aula,
        dia: Number(edit.dia),
        inicio_min: Number(edit.inicio_min),
        fin_min: Number(edit.fin_min),
        nota: edit.nota
      });
      ok('Ocupación actualizada');
      await load();
    } catch (e) { fail(e); }
  }

  async function remove(o) {
    const sure = await confirmSheet({ title: '¿Eliminar ocupación?', confirmLabel: 'Eliminar', danger: true });
    if (!sure) return;
    try {
      await eliminarOcupacion(o.id);
      ok('Ocupación eliminada');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Nueva ocupación manual</h2>
  <form class="admin-row" onsubmit={(e) => { e.preventDefault(); crear(); }}>
    <label class="admin-field">Semestre<input bind:value={form.semestre} placeholder="Vacío = activo" /></label>
    <label class="admin-field">Aula<input bind:value={form.aula} required />
      {#if errores.aula}<span class="admin-error">{errores.aula}</span>{/if}
    </label>
    <label class="admin-field">Día<input type="number" min="1" max="7" bind:value={form.dia} /></label>
    <label class="admin-field">Inicio (min)<input type="number" bind:value={form.inicio_min} /></label>
    <label class="admin-field">Fin (min)<input type="number" bind:value={form.fin_min} /></label>
    <label class="admin-field" style="flex: 1;">Nota<input bind:value={form.nota} /></label>
    <button class="admin-btn" type="submit">Crear</button>
  </form>
</div>

<div class="admin-card">
  <h2>Ocupaciones manuales</h2>
  {#if loading}<p class="admin-muted">Cargando…</p>
  {:else if !ocupaciones.length}<p class="admin-muted">Sin ocupaciones.</p>
  {:else}
    <div class="admin-list">
      {#each ocupaciones as o (o.id)}
        <div class="admin-item">
          <strong>#{o.id} · {o.semestre}{o.id_reporte ? ` · reporte #${o.id_reporte}` : ''}</strong>
          <div class="admin-row" style="margin-top: 8px;">
            <label class="admin-field">Aula<input bind:value={ediciones[o.id].aula} /></label>
            <label class="admin-field">Día<input type="number" bind:value={ediciones[o.id].dia} /></label>
            <label class="admin-field">Inicio<input type="number" bind:value={ediciones[o.id].inicio_min} /></label>
            <label class="admin-field">Fin<input type="number" bind:value={ediciones[o.id].fin_min} /></label>
            <label class="admin-field" style="flex: 1;">Nota<input bind:value={ediciones[o.id].nota} /></label>
          </div>
          <div class="admin-actions" style="margin-top: 8px;">
            <button class="admin-btn small" type="button" onclick={() => guardar(o)}>Guardar</button>
            <button class="admin-btn danger small" type="button" onclick={() => remove(o)}>Eliminar</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
