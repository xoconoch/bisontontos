<script>
  import { onMount } from 'svelte';
  import { listarReportesAula, actualizarReporteAula } from '$lib/api/admin/academico.js';
  import { ok, fail } from '$lib/admin/feedback.svelte.js';

  let estado = $state('pendiente');
  let reportes = $state([]);
  let ediciones = $state({});
  let loading = $state(false);

  async function load() {
    loading = true;
    try {
      const data = await listarReportesAula(estado);
      reportes = data.elementos || [];
      const next = {};
      for (const r of reportes) {
        next[r.id] = { aula: r.aula, dia: r.dia, inicio_min: r.inicio_min, fin_min: r.fin_min, nota: r.nota };
      }
      ediciones = next;
    } catch (e) { fail(e); } finally { loading = false; }
  }
  onMount(load);

  async function decidir(r, nuevoEstado) {
    try {
      const edit = ediciones[r.id] || {};
      const body = { estado: nuevoEstado };
      if (nuevoEstado === 'aprobado') {
        body.aula = edit.aula;
        body.dia = Number(edit.dia);
        body.inicio_min = Number(edit.inicio_min);
        body.fin_min = Number(edit.fin_min);
        body.nota = edit.nota;
      }
      await actualizarReporteAula(r.id, body);
      ok(nuevoEstado === 'aprobado' ? 'Reporte aprobado' : 'Reporte rechazado');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Reportes de aula</h2>
  <div class="admin-row">
    <label class="admin-field">Estado
      <select bind:value={estado} onchange={load}>
        <option value="pendiente">Pendientes</option>
        <option value="aprobado">Aprobados</option>
        <option value="rechazado">Rechazados</option>
        <option value="todos">Todos</option>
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
            <strong>#{r.id} · {r.semestre}</strong>
            <span class="admin-badge" class:warn={r.estado === 'pendiente'} class:ok={r.estado === 'aprobado'}>{r.estado}</span>
          </div>
          {#if r.advertencia_traslape}<p class="admin-error">{r.advertencia_traslape}</p>{/if}
          {#if r.estado === 'pendiente' && ediciones[r.id]}
            <div class="admin-row" style="margin-top: 8px;">
              <label class="admin-field">Aula<input bind:value={ediciones[r.id].aula} /></label>
              <label class="admin-field">Día<input type="number" bind:value={ediciones[r.id].dia} /></label>
              <label class="admin-field">Inicio (min)<input type="number" bind:value={ediciones[r.id].inicio_min} /></label>
              <label class="admin-field">Fin (min)<input type="number" bind:value={ediciones[r.id].fin_min} /></label>
              <label class="admin-field" style="flex: 1;">Nota<input bind:value={ediciones[r.id].nota} /></label>
            </div>
            <div class="admin-actions" style="margin-top: 8px;">
              <button class="admin-btn small" type="button" onclick={() => decidir(r, 'aprobado')}>Aprobar</button>
              <button class="admin-btn danger small" type="button" onclick={() => decidir(r, 'rechazado')}>Rechazar</button>
            </div>
          {:else}
            <p class="admin-muted">{r.aula} · día {r.dia} · {r.inicio_min}–{r.fin_min} · {r.nota || 'Sin nota'}</p>
            <p class="admin-muted">{r.creado_en}</p>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
