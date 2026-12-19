<script>
  import { onMount, onDestroy } from 'svelte';
  import {
    listarImportaciones, previsualizarHorarios, importarHorarios,
    iniciarImportacionMisProfesores, estadoImportacionMisProfesores, subirDump
  } from '$lib/api/admin/sistema.js';
  import { ok, fail, camposDe } from '$lib/admin/feedback.svelte.js';

  let url = $state('https://www.fcfm.uanl.mx/avisos/horarios-de-clase-semestre-enero-junio-2027/');
  let semestre = $state('enero-junio-2027');
  let activar = $state(false);
  let archivo = $state(null);
  let preview = $state(null);
  let horBusy = $state(false);
  let errores = $state({});

  let mpLimite = $state(0);
  let mpSoloVerificados = $state(false);
  let job = $state({ en_curso: false, mensaje: '', hechos: 0, total: 0, error: '' });
  let mpBusy = $state(false);
  let timer = null;

  let historial = $state([]);
  let dumpBusy = $state(false);
  let dumpResult = $state(null);
  let dumpError = $state('');

  async function loadHistorial() {
    try {
      const data = await listarImportaciones();
      historial = data.elementos || [];
    } catch {}
  }
  onMount(async () => {
    await loadHistorial();
    try { job = await estadoImportacionMisProfesores(); } catch {}
    if (job.en_curso) startPolling();
  });
  onDestroy(() => { if (timer) clearInterval(timer); });

  async function horarios(aplicar) {
    horBusy = true;
    errores = {};
    try {
      let res;
      if (archivo) {
        const fd = new FormData();
        fd.append('archivo', archivo);
        fd.append('semestre', semestre);
        fd.append('aplicar', aplicar ? 'true' : 'false');
        fd.append('activar', activar ? 'true' : 'false');
        res = await previsualizarHorarios(fd);
      } else {
        res = await importarHorarios({ url, semestre, aplicar, activar });
      }
      preview = res;
      ok(aplicar ? 'Horarios importados' : 'Vista previa lista');
      if (aplicar) await loadHistorial();
    } catch (e) {
      errores = camposDe(e);
      fail(e);
    } finally { horBusy = false; }
  }

  function startPolling() {
    if (timer) clearInterval(timer);
    timer = setInterval(async () => {
      try {
        job = await estadoImportacionMisProfesores();
        if (!job.en_curso) {
          clearInterval(timer);
          timer = null;
          await loadHistorial();
        }
      } catch {}
    }, 2500);
  }

  async function subirDumpAhora() {
    dumpBusy = true;
    dumpError = '';
    try {
      dumpResult = await subirDump();
      ok('Dump público subido a GitHub');
    } catch (e) {
      dumpError = e?.message || 'No se pudo subir el dump';
      fail(e);
    } finally { dumpBusy = false; }
  }

  async function importarMP() {
    mpBusy = true;
    try {
      job = await iniciarImportacionMisProfesores({ limite: Number(mpLimite) || 0, solo_verificados: mpSoloVerificados });
      ok('Importación de MisProfesores iniciada');
      startPolling();
    } catch (e) { fail(e); } finally { mpBusy = false; }
  }
</script>

<div class="admin-card">
  <h2>Importar horarios</h2>
  <p class="admin-muted">Sube un PDF o indica la URL. Primero puedes previsualizar y después aplicar.</p>
  <div class="admin-grid-two">
    <label class="admin-field">URL del PDF<input bind:value={url} /></label>
    <label class="admin-field">Archivo PDF (opcional, reemplaza la URL)
      <input type="file" accept="application/pdf" onchange={(e) => (archivo = e.currentTarget.files?.[0] || null)} />
      {#if errores.archivo}<span class="admin-error">{errores.archivo}</span>{/if}
    </label>
    <label class="admin-field">Semestre<input bind:value={semestre} /></label>
    <label class="admin-field">Activar al aplicar
      <select bind:value={activar}><option value={false}>No</option><option value={true}>Sí</option></select>
    </label>
  </div>
  <div class="admin-actions" style="margin-top: 12px;">
    <button class="admin-btn secondary" type="button" disabled={horBusy} onclick={() => horarios(false)}>Previsualizar</button>
    <button class="admin-btn" type="button" disabled={horBusy} onclick={() => horarios(true)}>Aplicar importación</button>
  </div>
  {#if preview}
    <div class="admin-item" style="margin-top: 12px;">
      <strong>Semestre {preview.semestre}</strong> · {preview.filas} filas · {preview.cursos} cursos · {preview.sesiones} sesiones
      <p class="admin-muted">Profesores nuevos: {preview.profesores_nuevos.length} · vinculados: {preview.profesores_vinculados.length} · aulas: {preview.aulas.length}</p>
      {#if preview.advertencias.length}
        <ul>{#each preview.advertencias as w}<li class="admin-muted">{w}</li>{/each}</ul>
      {/if}
      <p class="admin-muted">Aplicado: {preview.aplicado ? 'sí' : 'no'} · Activado: {preview.activado ? 'sí' : 'no'}</p>
    </div>
  {/if}
</div>

<div class="admin-card">
  <h2>Importar MisProfesores</h2>
  <div class="admin-row">
    <label class="admin-field">Límite (0 = todos)<input type="number" min="0" bind:value={mpLimite} /></label>
    <label class="admin-field">Solo verificados
      <select bind:value={mpSoloVerificados}><option value={false}>No</option><option value={true}>Sí</option></select>
    </label>
    <button class="admin-btn" type="button" disabled={mpBusy || job.en_curso} onclick={importarMP}>
      {job.en_curso ? 'Importando…' : 'Iniciar importación'}
    </button>
  </div>
  <p class="admin-muted" style="margin-top: 10px;">
    {job.en_curso ? `En curso: ${job.hechos}/${job.total} — ${job.mensaje}` : (job.error ? `Error: ${job.error}` : (job.mensaje || 'Sin importación reciente'))}
  </p>
</div>

<div class="admin-card">
  <h2>Dump público</h2>
  <p class="admin-muted">Genera el dump de los datos públicamente accesibles y lo sube al repositorio de GitHub configurado.</p>
  <div class="admin-actions" style="margin-top: 12px;">
    <button class="admin-btn" type="button" disabled={dumpBusy} onclick={subirDumpAhora}>
      {dumpBusy ? 'Subiendo…' : 'Subir dump ahora'}
    </button>
  </div>
  {#if dumpError}
    <p class="admin-error" style="margin-top: 10px;">{dumpError}</p>
  {/if}
  {#if dumpResult}
    <div class="admin-item" style="margin-top: 12px;">
      <strong>Dump subido</strong>
      <p class="admin-muted">
        {dumpResult.archivos} archivos · {dumpResult.figuras} figuras · commit {dumpResult.commit}
      </p>
      <p class="admin-muted">
        <a href="https://github.com/{dumpResult.repo}" target="_blank" rel="noreferrer">{dumpResult.repo}</a>
      </p>
    </div>
  {/if}
</div>

<div class="admin-card">
  <h2>Historial de importaciones</h2>
  {#if !historial.length}
    <p class="admin-muted">Sin importaciones registradas.</p>
  {:else}
    <div class="admin-table-wrap">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Tipo</th><th>Resumen</th><th>Fecha</th></tr></thead>
        <tbody>
          {#each historial as h (h.id)}
            <tr><td>{h.id}</td><td>{h.tipo}</td><td>{h.resumen}</td><td>{h.creado_en}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>
