<script>
  import { onMount } from 'svelte';
  import { obtenerEstadisticas } from '$lib/api/admin/sesion.js';
  import { listarSemestres } from '$lib/api/admin/academico.js';
  import { fail } from '$lib/admin/feedback.svelte.js';

  let stats = $state({});
  let semesters = $state([]);
  let loading = $state(true);

  onMount(async () => {
    try {
      const [st, sem] = await Promise.all([obtenerEstadisticas(), listarSemestres()]);
      stats = st;
      semesters = sem.elementos || [];
    } catch (e) {
      fail(e, 'No se pudieron cargar las estadísticas');
    } finally {
      loading = false;
    }
  });

  let active = $derived(semesters.find((s) => s.activo));
</script>

<div class="admin-card">
  <h2>Resumen</h2>
  {#if loading}
    <p class="admin-muted">Cargando…</p>
  {:else}
    <div class="admin-stats">
      <div class="admin-stat"><b>{stats.profesores ?? 0}</b><span>Profesores</span></div>
      <div class="admin-stat"><b>{stats.verificados ?? 0}</b><span>Verificados</span></div>
      <div class="admin-stat"><b>{stats.resenas ?? 0}</b><span>Reseñas visibles</span></div>
      <div class="admin-stat"><b>{stats.resenas_importadas ?? 0}</b><span>Reseñas importadas</span></div>
      <div class="admin-stat"><b>{stats.vinculos_pendientes ?? 0}</b><span>Vinculaciones pendientes</span></div>
      <div class="admin-stat"><b>{stats.reportes_abiertos ?? 0}</b><span>Reportes abiertos</span></div>
    </div>
    <p class="admin-muted" style="margin-top: 14px;">
      Semestre activo: <strong>{active ? active.nombre : 'ninguno'}</strong>
    </p>
  {/if}
</div>

<div class="admin-grid-two">
  <div class="admin-card">
    <h2>Accesos rápidos</h2>
    <div class="admin-list">
      <a class="admin-btn secondary" href="/admin/importaciones">Ir a importaciones</a>
      <a class="admin-btn secondary" href="/admin/ejercicios">Administrar ejercicios</a>
      <a class="admin-btn secondary" href="/admin/vinculaciones">Revisar vinculaciones</a>
    </div>
  </div>
  <div class="admin-card">
    <h2>Estado del sistema</h2>
    <p class="admin-muted">Los cambios administrativos quedan registrados en la bitácora y los eventos sensibles en eventos de seguridad.</p>
    <div class="admin-actions" style="margin-top: 12px;">
      <a class="admin-btn secondary small" href="/admin/bitacora">Ver bitácora</a>
      <a class="admin-btn secondary small" href="/admin/eventos-seguridad">Eventos de seguridad</a>
    </div>
  </div>
</div>
