<script>
  import { onMount } from 'svelte';
  import { listarMaterias, crearMateria, fusionarMateria } from '$lib/api/admin/academico.js';
  import { confirmSheet } from '$lib/ui.svelte.js';
  import { ok, fail, camposDe } from '$lib/admin/feedback.svelte.js';

  let materias = $state([]);
  let nombre = $state('');
  let alias = $state('');
  let errores = $state({});
  let nuevaBusy = $state(false);
  let fusionOrigen = $state(null);
  let fusionDestino = $state('');

  async function load() {
    try {
      const data = await listarMaterias();
      materias = data.elementos || [];
    } catch (e) { fail(e); }
  }
  onMount(load);

  async function crear() {
    errores = {};
    nuevaBusy = true;
    try {
      const lista = alias.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean);
      await crearMateria({ nombre, alias: lista });
      nombre = '';
      alias = '';
      ok('Materia creada');
      await load();
    } catch (e) {
      errores = camposDe(e);
      fail(e);
    } finally { nuevaBusy = false; }
  }

  function abrirFusion(m) {
    fusionOrigen = m;
    fusionDestino = '';
  }

  async function fusionar() {
    if (!fusionDestino) return;
    const sure = await confirmSheet({
      title: '¿Fusionar materias?',
      message: `«${fusionOrigen.nombre}» (#${fusionOrigen.id}) se fusionará en la materia #${fusionDestino}.`,
      confirmLabel: 'Fusionar', danger: true
    });
    if (!sure) return;
    try {
      await fusionarMateria(fusionOrigen.id, Number(fusionDestino));
      ok('Materias fusionadas');
      fusionOrigen = null;
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Nueva materia</h2>
  <form class="admin-row" onsubmit={(e) => { e.preventDefault(); crear(); }}>
    <label class="admin-field">Nombre
      <input bind:value={nombre} required />
      {#if errores.nombre}<span class="admin-error">{errores.nombre}</span>{/if}
    </label>
    <label class="admin-field" style="flex: 1;">Variantes (separadas por coma o línea)
      <input bind:value={alias} />
    </label>
    <button class="admin-btn" type="submit" disabled={nuevaBusy}>{nuevaBusy ? 'Creando…' : 'Crear'}</button>
  </form>
</div>

{#if fusionOrigen}
  <div class="admin-card">
    <h3>Fusionar «{fusionOrigen.nombre}» (#{fusionOrigen.id}) en…</h3>
    <div class="admin-row">
      <label class="admin-field">ID destino
        <input type="number" min="1" bind:value={fusionDestino} />
      </label>
      <button class="admin-btn danger" type="button" onclick={fusionar}>Fusionar</button>
      <button class="admin-btn secondary" type="button" onclick={() => (fusionOrigen = null)}>Cancelar</button>
    </div>
  </div>
{/if}

<div class="admin-card">
  <h2>Materias</h2>
  <div class="admin-table-wrap">
    <table class="admin-table">
      <thead><tr><th>ID</th><th>Nombre</th><th>Variantes</th><th>Profesores</th><th>Cursos</th><th>Acciones</th></tr></thead>
      <tbody>
        {#each materias as m (m.id)}
          <tr>
            <td>{m.id}</td>
            <td>{m.nombre}</td>
            <td>{m.alias.join(', ') || '—'}</td>
            <td>{m.profesores}</td>
            <td>{m.cursos}</td>
            <td><button class="admin-btn secondary small" type="button" onclick={() => abrirFusion(m)}>Fusionar</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
