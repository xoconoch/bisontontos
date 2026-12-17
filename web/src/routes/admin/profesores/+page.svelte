<script>
  import { onMount } from 'svelte';
  import { listarProfesores, actualizarProfesor, eliminarProfesor, fusionarProfesor } from '$lib/api/admin/profesores.js';
  import { confirmSheet } from '$lib/ui.svelte.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let buscar = $state('');
  let verificado = $state('');
  let pagina = $state(1);
  let limite = 50;
  let profesores = $state([]);
  let total = $state(0);
  let loading = $state(false);
  let mergeOpen = $state(false);
  let mergeSource = $state(null);
  let mergeTarget = $state('');

  async function load() {
    loading = true;
    try {
      const data = await listarProfesores({ buscar, verificado, pagina, limite, orden: '-resenas' });
      profesores = data.elementos || [];
      total = data.total || 0;
    } catch (e) {
      fail(e, 'No se pudieron cargar los profesores');
    } finally {
      loading = false;
    }
  }

  onMount(load);

  function search() {
    pagina = 1;
    load();
  }

  async function toggleVerified(p) {
    try {
      await actualizarProfesor(p.id, { verificado: !p.verificado });
      ok(p.verificado ? 'Profesor marcado como no verificado' : 'Profesor verificado');
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function remove(p) {
    const sure = await confirmSheet({
      title: '¿Eliminar profesor?',
      message: `Se eliminará «${p.nombre}» junto con sus reseñas y cursos.`,
      confirmLabel: 'Eliminar', danger: true
    });
    if (!sure) return;
    try {
      await eliminarProfesor(p.id);
      ok('Profesor eliminado');
      await load();
    } catch (e) {
      fail(e);
    }
  }

  function openMerge(p) {
    mergeSource = p;
    mergeTarget = '';
    mergeOpen = true;
  }

  async function merge() {
    if (!mergeTarget) return;
    const sure = await confirmSheet({
      title: '¿Fusionar profesores?',
      message: `«${mergeSource.nombre}» se fusionará en el profesor #${mergeTarget} y se eliminará el original.`,
      confirmLabel: 'Fusionar', danger: true
    });
    if (!sure) return;
    try {
      await fusionarProfesor(mergeSource.id, Number(mergeTarget));
      ok('Profesores fusionados');
      mergeOpen = false;
      mergeSource = null;
      await load();
    } catch (e) {
      fail(e);
    }
  }

  let paginas = $derived(Math.max(1, Math.ceil(total / limite)));
</script>

<div class="admin-card">
  <h2>Profesores</h2>
  <form class="admin-row" onsubmit={(e) => { e.preventDefault(); search(); }}>
    <label class="admin-field">Buscar
      <input bind:value={buscar} placeholder="Nombre o materia" />
    </label>
    <label class="admin-field">Verificado
      <select bind:value={verificado} onchange={search}>
        <option value="">Todos</option>
        <option value="si">Sí</option>
        <option value="no">No</option>
      </select>
    </label>
    <button class="admin-btn" type="submit">Buscar</button>
  </form>
  {#if mergeOpen && mergeSource}
    <div class="admin-item" style="margin-top: 12px;">
      <h3>Fusionar «{mergeSource.nombre}» (#{mergeSource.id}) en…</h3>
      <div class="admin-row">
        <label class="admin-field">ID destino
          <input type="number" bind:value={mergeTarget} min="1" />
        </label>
        <button class="admin-btn danger" type="button" onclick={merge}>Fusionar</button>
        <button class="admin-btn secondary" type="button" onclick={() => (mergeOpen = false)}>Cancelar</button>
      </div>
    </div>
  {/if}
  {#if loading}
    <p class="admin-muted">Cargando…</p>
  {:else}
    <p class="admin-muted">{total} profesores</p>
    <div class="admin-table-wrap">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Nombre</th><th>Slug</th><th>Estado</th><th>Reseñas</th><th>Acciones</th></tr></thead>
        <tbody>
          {#each profesores as p (p.id)}
            <tr>
              <td>{p.id}</td>
              <td><a href={`/profesor/${p.slug}`} target="_blank" rel="noreferrer">{p.nombre}</a></td>
              <td>{p.slug}</td>
              <td><span class="admin-badge" class:ok={p.verificado}>{p.verificado ? 'Verificado' : 'No verificado'}</span></td>
              <td>{p.total_resenas}</td>
              <td>
                <div class="admin-actions">
                  <button class="admin-btn secondary small" type="button" onclick={() => toggleVerified(p)}>
                    {p.verificado ? 'Quitar verificación' : 'Verificar'}
                  </button>
                  <button class="admin-btn secondary small" type="button" onclick={() => openMerge(p)}>Fusionar</button>
                  <button class="admin-btn danger small" type="button" onclick={() => remove(p)}>Eliminar</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="admin-actions" style="margin-top: 12px;">
      <button class="admin-btn secondary small" type="button" disabled={pagina <= 1} onclick={() => { pagina--; load(); }}>Anterior</button>
      <span class="admin-muted">Página {pagina} de {paginas}</span>
      <button class="admin-btn secondary small" type="button" disabled={pagina >= paginas} onclick={() => { pagina++; load(); }}>Siguiente</button>
    </div>
  {/if}
</div>
