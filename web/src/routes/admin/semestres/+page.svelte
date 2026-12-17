<script>
  import { onMount } from 'svelte';
  import { listarSemestres, activarSemestre } from '$lib/api/admin/academico.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let semestres = $state([]);
  let busy = $state('');

  async function load() {
    try {
      const data = await listarSemestres();
      semestres = data.elementos || [];
    } catch (e) { fail(e); }
  }
  onMount(load);

  async function activar(s) {
    busy = s.nombre;
    try {
      await activarSemestre(s.nombre);
      ok(`Semestre ${s.nombre} activado`);
      await load();
    } catch (e) { fail(e); } finally { busy = ''; }
  }
</script>

<div class="admin-card">
  <h2>Semestres</h2>
  <p class="admin-muted">Los semestres se crean y actualizan al importar horarios.</p>
  <div class="admin-table-wrap">
    <table class="admin-table">
      <thead><tr><th>Nombre</th><th>Estado</th><th>Sesiones</th><th>Aulas</th><th>Importado</th><th>Acciones</th></tr></thead>
      <tbody>
        {#each semestres as s (s.nombre)}
          <tr>
            <td>{s.nombre}</td>
            <td><span class="admin-badge" class:ok={s.activo}>{s.activo ? 'Activo' : 'Inactivo'}</span></td>
            <td>{s.sesiones}</td>
            <td>{s.aulas}</td>
            <td>{s.importado_en || '—'}</td>
            <td>
              {#if !s.activo}
                <button class="admin-btn small" type="button" disabled={busy === s.nombre} onclick={() => activar(s)}>Activar</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
