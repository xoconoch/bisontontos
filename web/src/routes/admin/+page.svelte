<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, fmtDateTime, fmtAvg } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import { confirmSheet, haptic, toast } from '$lib/ui.js';

  let authed = false;
  let checking = true;
  let password = '';
  let loginError = '';
  let tab = 'resumen';

  let stats = {};
  let imports = [];
  let job = { running: false, message: '', done: 0, total: 0 };
  let message = '';
  let error = '';
  let polling = null;

  let horUrl = 'https://www.fcfm.uanl.mx/avisos/horarios-de-clase-semestre-enero-junio-2027/';
  let horSemester = 'enero-junio-2027';
  let horPreview = null;
  let horBusy = false;
  let horFile = null;

  let mpLimit = 0;
  let mpOnlyVerified = false;
  let mpBusy = false;

  let pending = [];
  let targetIds = {};
  let pendingTarget = '';

  let profQuery = '';
  let profVerified = '';
  let professors = [];
  let profTotal = 0;
  let mergeTarget = '';
  let mergeSource = '';

  let reviewStatus = '';
  let reviews = [];

  let reports = [];
  let requests = [];

  let actionSheet = null;

  const tabs = [
    ['resumen', 'Resumen'],
    ['pendientes', 'Vinculaciones'],
    ['profesores', 'Profesores'],
    ['reseñas', 'Reseñas'],
    ['reportes', 'Reportes'],
    ['solicitudes', 'Solicitudes']
  ];

  $: actionTitle =
    actionSheet && actionSheet.type === 'professor'
      ? 'Acciones del profesor'
      : actionSheet && actionSheet.type === 'review'
        ? 'Acciones de la reseña'
        : actionSheet && actionSheet.type === 'pending'
          ? 'Resolver vinculación'
          : actionSheet && actionSheet.type === 'report'
            ? 'Reporte'
            : actionSheet && actionSheet.type === 'request'
              ? 'Solicitud'
              : 'Acciones';

  function showOk(msg) {
    error = '';
    message = msg;
    toast(msg, { type: 'success', duration: 3600 });
  }

  function showError(msg) {
    message = '';
    error = msg || 'Ocurrió un error';
    toast(error, { type: 'error', duration: 6000 });
  }

  async function checkMe() {
    try {
      await api('/admin/me');
      authed = true;
      await loadTab();
      startPolling();
    } catch {
      authed = false;
    } finally {
      checking = false;
    }
  }

  onMount(checkMe);
  onDestroy(() => {
    if (polling) clearInterval(polling);
  });

  async function login() {
    loginError = '';
    try {
      await api('/admin/login', { method: 'POST', body: { password } });
      password = '';
      authed = true;
      await loadTab();
      startPolling();
    } catch (e) {
      loginError = e.message;
    }
  }

  async function logout() {
    await api('/admin/logout', { method: 'POST' }).catch(() => {});
    authed = false;
    actionSheet = null;
    if (polling) clearInterval(polling);
  }

  function startPolling() {
    if (polling) clearInterval(polling);
    polling = setInterval(async () => {
      if (!authed) return;
      try {
        const data = await api('/admin/stats');
        job = data.job || job;
        if (tab === 'resumen') stats = data.stats || stats;
      } catch {}
    }, 4000);
  }

  async function loadTab() {
    error = '';
    try {
      if (tab === 'resumen') {
        const data = await api('/admin/stats');
        stats = data.stats || {};
        job = data.job || job;
        const im = await api('/admin/imports');
        imports = im.items || [];
      } else if (tab === 'pendientes') {
        const data = await api('/admin/pending-links');
        pending = data.items || [];
      } else if (tab === 'profesores') {
        const params = new URLSearchParams({ limit: '50' });
        if (profQuery.trim()) params.set('q', profQuery.trim());
        if (profVerified) params.set('verified', profVerified);
        const data = await api('/admin/professors?' + params.toString());
        professors = data.items || [];
        profTotal = data.total || 0;
      } else if (tab === 'reseñas') {
        const data = await api('/admin/reviews' + (reviewStatus ? `?status=${reviewStatus}` : ''));
        reviews = data.items || [];
      } else if (tab === 'reportes') {
        const data = await api('/admin/reports');
        reports = data.items || [];
      } else if (tab === 'solicitudes') {
        const data = await api('/admin/requests');
        requests = data.items || [];
      }
    } catch (e) {
      error = e.message;
      toast(e.message || 'Error al cargar', { type: 'error', duration: 5000 });
      if (e.status === 401) authed = false;
    }
  }

  async function switchTab(t) {
    tab = t;
    message = '';
    error = '';
    actionSheet = null;
    haptic(6);
    await loadTab();
  }

  function openAction(type, item) {
    if (type === 'pending') pendingTarget = targetIds[item.id] != null ? String(targetIds[item.id]) : '';
    actionSheet = { type, item };
    haptic(6);
  }

  function closeAction() {
    actionSheet = null;
  }

  async function previewHorarios() {
    error = '';
    message = '';
    horBusy = true;
    try {
      if (horFile) {
        const fd = new FormData();
        fd.append('file', horFile);
        fd.append('semester', horSemester);
        fd.append('apply', '0');
        horPreview = await api('/admin/import/horarios', { method: 'POST', body: fd });
      } else {
        horPreview = await api('/admin/import/horarios', {
          method: 'POST',
          body: { url: horUrl, semester: horSemester, apply: false }
        });
      }
    } catch (e) {
      showError(e.message);
    } finally {
      horBusy = false;
    }
  }

  async function applyHorarios() {
    const confirmed = await confirmSheet({
      title: '¿Aplicar la importación?',
      message: 'Se agregarán profesores verificados y materias del PDF de horarios.',
      confirmLabel: 'Aplicar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    error = '';
    message = '';
    horBusy = true;
    try {
      let res;
      if (horFile) {
        const fd = new FormData();
        fd.append('file', horFile);
        fd.append('semester', horSemester);
        fd.append('apply', '1');
        res = await api('/admin/import/horarios', { method: 'POST', body: fd });
      } else {
        res = await api('/admin/import/horarios', {
          method: 'POST',
          body: { url: horUrl, semester: horSemester, apply: true }
        });
      }
      horPreview = res;
      showOk(`Importación aplicada: ${res.rows} clases, ${res.teachers.length} profesores, ${res.new_teachers.length} nuevos, ${res.linked_teachers.length} vinculados.`);
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      horBusy = false;
    }
  }

  async function startMisProfesores() {
    const confirmed = await confirmSheet({
      title: '¿Iniciar la importación?',
      message: 'Se copiarán las reseñas de MisProfesores en segundo plano. Puede tardar varios minutos; no cierres el servidor.',
      confirmLabel: 'Iniciar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    error = '';
    message = '';
    mpBusy = true;
    try {
      await api('/admin/import/misprofesores', { method: 'POST', body: { limit: Number(mpLimit) || 0, only_verified: mpOnlyVerified } });
      showOk('Importación de MisProfesores iniciada en segundo plano.');
      job = { running: true, message: 'iniciando...', done: 0, total: 0 };
    } catch (e) {
      showError(e.message);
    } finally {
      mpBusy = false;
    }
  }

  async function resolvePending(item, overrideId = null) {
    const raw = overrideId != null ? overrideId : targetIds[item.id];
    const pid = Number(raw);
    if (!pid) {
      showError('Escribe el ID del profesor oficial de destino');
      return;
    }
    try {
      await api(`/admin/pending-links/${item.id}/resolve`, { method: 'POST', body: { professor_id: pid } });
      actionSheet = null;
      haptic(8);
      showOk('Vinculación resuelta');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function dismissPending(id) {
    try {
      await api(`/admin/pending-links/${id}/dismiss`, { method: 'POST' });
      actionSheet = null;
      showOk('Vinculación descartada');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function searchProfessors() {
    await loadTab();
  }

  async function toggleVerified(p) {
    try {
      await api(`/admin/professors/${p.id}/update`, { method: 'POST', body: { verified: !p.verified } });
      actionSheet = null;
      haptic(8);
      showOk(p.verified ? 'Verificación retirada' : 'Profesor marcado como verificado');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function deleteProfessor(p) {
    const confirmed = await confirmSheet({
      title: '¿Eliminar profesor?',
      message: `Se eliminará a ${p.name} y todas sus reseñas. Esta acción no se puede deshacer.`,
      confirmLabel: 'Eliminar',
      cancelLabel: 'Cancelar',
      danger: true
    });
    if (!confirmed) return;
    try {
      await api(`/admin/professors/${p.id}`, { method: 'DELETE' });
      actionSheet = null;
      showOk('Profesor eliminado');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function mergeProfessors() {
    const target_id = Number(mergeTarget);
    const source_id = Number(mergeSource);
    if (!target_id || !source_id) {
      showError('Escribe ambos IDs');
      return;
    }
    const confirmed = await confirmSheet({
      title: '¿Fusionar profesores?',
      message: `Las reseñas de ${source_id} se moverán a ${target_id} y el perfil de origen se eliminará.`,
      confirmLabel: 'Fusionar',
      cancelLabel: 'Cancelar',
      danger: true
    });
    if (!confirmed) return;
    try {
      await api('/admin/professors/merge', { method: 'POST', body: { target_id, source_id } });
      mergeTarget = '';
      mergeSource = '';
      showOk('Profesores fusionados');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function setReviewStatus(r, status) {
    try {
      await api(`/admin/reviews/${r.id}/status`, { method: 'POST', body: { status } });
      actionSheet = null;
      haptic(8);
      showOk(status === 'hidden' ? 'Reseña ocultada' : 'Reseña visible de nuevo');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function deleteReview(r) {
    const confirmed = await confirmSheet({
      title: '¿Eliminar reseña?',
      message: 'La reseña se borrará definitivamente. Esta acción no se puede deshacer.',
      confirmLabel: 'Eliminar',
      cancelLabel: 'Cancelar',
      danger: true
    });
    if (!confirmed) return;
    try {
      await api(`/admin/reviews/${r.id}`, { method: 'DELETE' });
      actionSheet = null;
      showOk('Reseña eliminada');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function resolveReport(r) {
    try {
      await api(`/admin/reports/${r.id}/resolve`, { method: 'POST' });
      actionSheet = null;
      showOk('Reporte resuelto');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }

  async function resolveRequest(r) {
    try {
      await api(`/admin/requests/${r.id}/resolve`, { method: 'POST' });
      actionSheet = null;
      showOk('Solicitud resuelta');
      await loadTab();
    } catch (e) {
      showError(e.message);
    }
  }
</script>

<svelte:head><title>Admin | Bisontontos</title></svelte:head>

{#if checking}
  <p>Verificando sesión...</p>
{:else if !authed}
  <h1>Panel de administración</h1>
  <form on:submit|preventDefault={login} class="admin-login">
    <label class="field" for="pw">Contraseña de administrador</label>
    <input id="pw" type="password" bind:value={password} required autocomplete="current-password" enterkeyhint="go" />
    {#if loginError}<div class="error-box" role="alert">{loginError}</div>{/if}
    <div style="margin-top:12px"><button class="btn admin-login-btn" type="submit">Entrar</button></div>
  </form>
{:else}
  <div class="admin-head">
    <h1>Panel de administración</h1>
    <button class="btn dark small" type="button" on:click={logout}>Cerrar sesión</button>
  </div>

  <div class="tabs admin-tabs" role="tablist" aria-label="Secciones de administración">
    {#each tabs as [key, label]}
      <button class="tab-btn" class:active={tab === key} type="button" role="tab" aria-selected={tab === key} on:click={() => switchTab(key)}>{label}</button>
    {/each}
  </div>

  {#if tab === 'resumen'}
    <div class="rating-grid admin-stats">
      <div class="stat-box"><b>{stats.professors ?? 0}</b><span>Profesores</span></div>
      <div class="stat-box"><b>{stats.reviews ?? 0}</b><span>Reseñas visibles</span></div>
      <div class="stat-box"><b>{stats.pending_links ?? 0}</b><span>Pendientes</span></div>
      <div class="stat-box"><b>{stats.open_reports ?? 0}</b><span>Reportes abiertos</span></div>
    </div>

    <h2>Importar horarios oficiales (PDF)</h2>
    <p class="hint">Pega la URL del aviso de horarios o sube el PDF. Primero previsualiza y luego aplica.</p>
    <label class="field" for="horurl">URL del aviso o del PDF</label>
    <input id="horurl" type="url" bind:value={horUrl} inputmode="url" autocapitalize="none" spellcheck="false" />
    <label class="field" for="horsem">Semestre (etiqueta)</label>
    <input id="horsem" type="text" bind:value={horSemester} placeholder="enero-junio-2027" autocapitalize="none" />
    <label class="field" for="horfile">O sube el PDF directamente</label>
    <input id="horfile" class="file-input" type="file" accept="application/pdf" on:change={(e) => (horFile = e.currentTarget.files[0] || null)} />
    <div class="admin-btn-row">
      <button class="btn aqua" type="button" disabled={horBusy} on:click={previewHorarios}>{horBusy ? 'Procesando...' : 'Previsualizar PDF'}</button>
      <button class="btn" type="button" disabled={horBusy} on:click={applyHorarios}>Aplicar importación</button>
    </div>

    {#if horPreview}
      <div class="lead-box" style="margin-top:14px">
        <strong>Semestre {horPreview.semester}:</strong> {horPreview.rows} clases, {horPreview.teachers.length} profesores, {horPreview.new_teachers.length} nuevos, {horPreview.linked_teachers.length} vinculados.
        {#if horPreview.applied}<span class="badge ok">Aplicado</span>{/if}
        {#if horPreview.new_teachers.length}
          <details style="margin-top:8px">
            <summary>Ver profesores nuevos ({horPreview.new_teachers.length})</summary>
            <p class="hint">{horPreview.new_teachers.slice(0, 120).join(', ')}</p>
          </details>
        {/if}
      </div>
    {/if}

    <h2>Importar reseñas de MisProfesores</h2>
    <p class="hint">Copia las reseñas existentes de la escuela UANL-FCFM (ID 2263). Se ejecuta en segundo plano y se puede repetir sin duplicar reseñas.</p>
    <label class="field" for="mplimit">Límite de profesores (0 = todos)</label>
    <input id="mplimit" type="number" min="0" inputmode="numeric" bind:value={mpLimit} class="admin-short-input" />
    <label class="admin-check">
      <input type="checkbox" bind:checked={mpOnlyVerified} />
      <span>Importar solo profesores verificados (vinculados a horarios oficiales)</span>
    </label>
    <p class="hint">Omite profesores de MisProfesores que no coincidan con un profesor verificado y evita crear perfiles no verificados.</p>
    <div class="admin-btn-row">
      <button class="btn" type="button" disabled={mpBusy || job.running} on:click={startMisProfesores}>
        {job.running ? 'Importación en curso...' : 'Iniciar importación de MisProfesores'}
      </button>
    </div>
    {#if job.message || job.running}
      <div class="lead-box" style="margin-top:12px">
        <strong>{job.running ? 'En curso' : 'Último estado'}:</strong> {job.message}
        {#if job.total > 0}
          <div style="margin-top:6px">Progreso: {job.done} / {job.total}</div>
          <progress value={job.done} max={job.total} style="width:100%; height:16px"></progress>
        {/if}
      </div>
    {/if}

    <h2>Importaciones recientes</h2>
    {#if imports.length === 0}
      <p class="hint">Aún no hay importaciones registradas.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>Fecha</th><th>Tipo</th><th>Resumen</th></tr></thead>
          <tbody>
            {#each imports as im}
              <tr><td>{fmtDateTime(im.created_at)}</td><td>{im.kind}</td><td>{im.summary}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each imports as im}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{im.kind}</strong>
              <span class="admin-card-date">{fmtDateTime(im.created_at)}</span>
            </div>
            <p class="admin-card-text">{im.summary}</p>
          </article>
        {/each}
      </div>
    {/if}
  {:else if tab === 'pendientes'}
    <h2>Vinculaciones pendientes</h2>
    <p class="hint">Perfiles de MisProfesores con nombre ambiguo o parecido a un profesor oficial. Escribe el ID del profesor oficial de destino y vincula.</p>
    {#if pending.length === 0}
      <p>No hay vinculaciones pendientes.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>ID</th><th>Nombre en MisProfesores</th><th>Origen (placeholder)</th><th>Score</th><th>Motivo</th><th>Destino</th><th>Acciones</th></tr></thead>
          <tbody>
            {#each pending as p}
              <tr>
                <td>{p.id}</td>
                <td>{p.candidate_name}<br /><span class="hint">MP: {p.misprofesores_id}</span></td>
                <td>{p.professor_id ?? '-'}</td>
                <td>{(p.score * 100).toFixed(0)}%</td>
                <td>{p.reason}</td>
                <td><input type="number" inputmode="numeric" placeholder="ID profesor" bind:value={targetIds[p.id]} style="min-width:110px" /></td>
                <td style="display:flex; gap:6px; flex-wrap:wrap;">
                  <button class="btn small" type="button" on:click={() => resolvePending(p)}>Vincular</button>
                  <button class="btn dark small" type="button" on:click={() => dismissPending(p.id)}>Descartar</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each pending as p}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{p.candidate_name}</strong>
              <span class="badge">#{p.id}</span>
            </div>
            <p class="admin-card-meta">MP: {p.misprofesores_id} · Origen: {p.professor_id ?? '-'} · Coincidencia: {(p.score * 100).toFixed(0)}%</p>
            <p class="admin-card-text">{p.reason}</p>
            <button class="btn dark small admin-card-action" type="button" on:click={() => openAction('pending', p)}>
              Resolver vinculación <Icon name="chevron-right" size={16} />
            </button>
          </article>
        {/each}
      </div>
    {/if}
  {:else if tab === 'profesores'}
    <h2>Profesores</h2>
    <form class="search-grid two" on:submit|preventDefault={searchProfessors}>
      <input type="search" bind:value={profQuery} placeholder="Buscar por nombre o materia" autocomplete="off" enterkeyhint="search" />
      <select bind:value={profVerified} aria-label="Filtrar por verificación">
        <option value="">Todos</option>
        <option value="verified">Verificados</option>
        <option value="unverified">No verificados</option>
      </select>
      <div style="grid-column:1/-1"><button class="btn small admin-search-btn" type="submit">Buscar</button></div>
    </form>

    <div class="lead-box">
      <strong>Fusionar profesores:</strong> mueve las reseñas del origen al destino y elimina el origen.
      <div class="merge-row">
        <input type="number" inputmode="numeric" placeholder="ID destino" bind:value={mergeTarget} />
        <input type="number" inputmode="numeric" placeholder="ID origen" bind:value={mergeSource} />
        <button class="btn small" type="button" on:click={mergeProfessors}>Fusionar</button>
      </div>
    </div>

    <p class="hint">{profTotal} profesores. Mostrando hasta 50.</p>
    <div class="table-scroll desktop-table">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Nombre / Slug</th><th>Materias</th><th>Estado</th><th>Reseñas</th><th>Acciones</th></tr></thead>
        <tbody>
          {#each professors as p (p.id)}
            <tr>
              <td>{p.id}</td>
              <td><a href={`/profesor/${p.slug}`} target="_blank" rel="noopener noreferrer">{p.name}</a><br /><span class="hint">{p.slug} · {p.origin}</span></td>
              <td>
                {#if p.subjects && p.subjects.length}
                  {p.subjects.slice(0, 6).map((s) => s.name).join(', ')}{#if p.subjects.length > 6} y {p.subjects.length - 6} más{/if}
                {:else}
                  <span class="hint">Sin materias</span>
                {/if}
              </td>
              <td>
                {#if p.verified}<span class="badge ok">Verificado</span>{:else}<span class="badge unverified">No verificado</span>{/if}
              </td>
              <td>{p.review_count} ({p.imported_count} imp.)<br />Prom: {fmtAvg(p.average)}</td>
              <td>
                <div style="display:flex; gap:6px; flex-wrap:wrap;">
                  <button class="btn dark small" type="button" on:click={() => toggleVerified(p)}>{p.verified ? 'Quitar verificación' : 'Marcar verificado'}</button>
                  <button class="btn small" type="button" on:click={() => deleteProfessor(p)}>Eliminar</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="mobile-cards">
      {#each professors as p (p.id)}
        <article class="admin-card">
          <div class="admin-card-head">
            <strong><a href={`/profesor/${p.slug}`} target="_blank" rel="noopener noreferrer">{p.name}</a></strong>
            {#if p.verified}<span class="badge ok">Verificado</span>{:else}<span class="badge unverified">No verificado</span>{/if}
          </div>
          <p class="admin-card-meta">#{p.id} · {p.slug} · {p.origin}</p>
          <p class="admin-card-meta">{p.review_count} reseñas ({p.imported_count} imp.) · Promedio {fmtAvg(p.average)}</p>
          {#if p.subjects && p.subjects.length}
            <p class="admin-card-text">{p.subjects.slice(0, 5).map((s) => s.name).join(', ')}{#if p.subjects.length > 5} y {p.subjects.length - 5} más{/if}</p>
          {:else}
            <p class="admin-card-text">Sin materias registradas</p>
          {/if}
          <button class="btn dark small admin-card-action" type="button" on:click={() => openAction('professor', p)}>
            Acciones <Icon name="chevron-right" size={16} />
          </button>
        </article>
      {/each}
    </div>
  {:else if tab === 'reseñas'}
    <h2>Reseñas</h2>
    <div class="admin-filter-row">
      <select bind:value={reviewStatus} on:change={loadTab} aria-label="Filtrar reseñas por estado">
        <option value="">Todas</option>
        <option value="visible">Visibles</option>
        <option value="hidden">Ocultas</option>
      </select>
      <button class="btn dark small" type="button" on:click={loadTab}>Recargar</button>
    </div>
    <div class="table-scroll desktop-table">
      <table class="admin-table">
        <thead><tr><th>ID</th><th>Profesor</th><th>Origen</th><th>Reseña</th><th>Estado</th><th>Acciones</th></tr></thead>
        <tbody>
          {#each reviews as r (r.id)}
            <tr>
              <td>{r.id}</td>
              <td><a href={`/profesor/${r.professor_slug}`} target="_blank" rel="noopener noreferrer">{r.professor_name}</a></td>
              <td>{r.source}{#if r.source_id}<br /><span class="hint">{r.source_id}</span>{/if}</td>
              <td>
                <strong>{r.alias}</strong> · {fmtAvg(r.rating)}/10 · Dif {r.difficulty ?? '-'}
                {#if r.subject} · {r.subject}{/if}
                <p style="margin:4px 0 0">{r.comment.length > 220 ? r.comment.slice(0, 220) + '...' : r.comment}</p>
              </td>
              <td><span class:badge={true} class:ok={r.status === 'visible'} class:hidden={r.status !== 'visible'}>{r.status}</span></td>
              <td>
                <div style="display:flex; gap:6px; flex-wrap:wrap;">
                  <button class="btn dark small" type="button" on:click={() => setReviewStatus(r, r.status === 'visible' ? 'hidden' : 'visible')}>{r.status === 'visible' ? 'Ocultar' : 'Mostrar'}</button>
                  <button class="btn small" type="button" on:click={() => deleteReview(r)}>Eliminar</button>
                </div>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="mobile-cards">
      {#each reviews as r (r.id)}
        <article class="admin-card">
          <div class="admin-card-head">
            <strong>{r.alias}</strong>
            <span class:badge={true} class:ok={r.status === 'visible'} class:hidden={r.status !== 'visible'}>{r.status}</span>
          </div>
          <p class="admin-card-meta">#{r.id} · <a href={`/profesor/${r.professor_slug}`} target="_blank" rel="noopener noreferrer">{r.professor_name}</a> · {r.source}{#if r.source_id} ({r.source_id}){/if}</p>
          <p class="admin-card-meta">{fmtAvg(r.rating)}/10 · Dificultad {r.difficulty ?? '-'}{#if r.subject} · {r.subject}{/if}</p>
          <p class="admin-card-text">{r.comment.length > 240 ? r.comment.slice(0, 240) + '…' : r.comment}</p>
          <button class="btn dark small admin-card-action" type="button" on:click={() => openAction('review', r)}>
            Acciones <Icon name="chevron-right" size={16} />
          </button>
        </article>
      {/each}
    </div>
  {:else if tab === 'reportes'}
    <h2>Reportes de reseñas</h2>
    {#if reports.length === 0}
      <p>No hay reportes.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>ID</th><th>Reseña</th><th>Motivo</th><th>Detalles</th><th>Fecha</th><th>Estado</th><th></th></tr></thead>
          <tbody>
            {#each reports as r}
              <tr>
                <td>{r.id}</td>
                <td>{r.review_id}</td>
                <td>{r.reason}</td>
                <td>{r.details}</td>
                <td>{fmtDateTime(r.created_at)}</td>
                <td>{r.status}</td>
                <td>{#if r.status === 'open'}<button class="btn small" type="button" on:click={() => resolveReport(r)}>Resolver</button>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each reports as r}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>Reporte #{r.id} · Reseña {r.review_id}</strong>
              <span class="badge" class:ok={r.status !== 'open'}>{r.status}</span>
            </div>
            <p class="admin-card-meta">{fmtDateTime(r.created_at)}</p>
            <p class="admin-card-text"><strong>{r.reason}</strong>{#if r.details}<br />{r.details}{/if}</p>
            {#if r.status === 'open'}
              <button class="btn dark small admin-card-action" type="button" on:click={() => resolveReport(r)}>Resolver reporte</button>
            {/if}
          </article>
        {/each}
      </div>
    {/if}
  {:else if tab === 'solicitudes'}
    <h2>Solicitudes de contacto</h2>
    {#if requests.length === 0}
      <p>No hay solicitudes.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>ID</th><th>Nombre</th><th>Correo</th><th>Mensaje</th><th>Fecha</th><th>Estado</th><th></th></tr></thead>
          <tbody>
            {#each requests as r}
              <tr>
                <td>{r.id}</td>
                <td>{r.name}</td>
                <td><a href={`mailto:${r.email}`}>{r.email}</a></td>
                <td>{r.message}</td>
                <td>{fmtDateTime(r.created_at)}</td>
                <td>{r.status}</td>
                <td>{#if r.status === 'open'}<button class="btn small" type="button" on:click={() => resolveRequest(r)}>Resolver</button>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each requests as r}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{r.name}</strong>
              <span class="badge" class:ok={r.status !== 'open'}>{r.status}</span>
            </div>
            <p class="admin-card-meta">#{r.id} · {fmtDateTime(r.created_at)} · <a href={`mailto:${r.email}`}>{r.email}</a></p>
            <p class="admin-card-text">{r.message}</p>
            {#if r.status === 'open'}
              <div class="admin-card-buttons">
                <a class="btn dark small" href={`mailto:${r.email}`}>Responder</a>
                <button class="btn small" type="button" on:click={() => resolveRequest(r)}>Resolver</button>
              </div>
            {/if}
          </article>
        {/each}
      </div>
    {/if}
  {/if}
{/if}

<Sheet open={Boolean(actionSheet)} title={actionTitle} variant="confirm" on:close={closeAction}>
  {#if actionSheet}
    {@const item = actionSheet.item}
    {#if actionSheet.type === 'professor'}
      <div class="sheet-summary">
        <strong>{item.name}</strong>
        <span>#{item.id} · {item.slug}</span>
      </div>
      <div class="sheet-actions">
        <a class="btn dark sheet-action-btn" href={`/profesor/${item.slug}`} target="_blank" rel="noopener noreferrer">
          <Icon name="external" size={18} /> Abrir perfil
        </a>
        <button class="btn sheet-action-btn" type="button" on:click={() => toggleVerified(item)}>
          <Icon name={item.verified ? 'eye-off' : 'check'} size={18} />
          {item.verified ? 'Quitar verificación' : 'Marcar como verificado'}
        </button>
        <button class="btn danger sheet-action-btn" type="button" on:click={() => deleteProfessor(item)}>
          <Icon name="trash" size={18} /> Eliminar profesor
        </button>
      </div>
    {:else if actionSheet.type === 'review'}
      <div class="sheet-summary">
        <strong>{item.alias || 'Anónimo'} · {fmtAvg(item.rating)}/10</strong>
        <span>{item.professor_name} · {item.source}</span>
      </div>
      <p class="sheet-quote">{item.comment.length > 300 ? item.comment.slice(0, 300) + '…' : item.comment}</p>
      <div class="sheet-actions">
        <a class="btn dark sheet-action-btn" href={`/profesor/${item.professor_slug}`} target="_blank" rel="noopener noreferrer">
          <Icon name="external" size={18} /> Abrir perfil
        </a>
        <button class="btn sheet-action-btn" type="button" on:click={() => setReviewStatus(item, item.status === 'visible' ? 'hidden' : 'visible')}>
          <Icon name={item.status === 'visible' ? 'eye-off' : 'eye'} size={18} />
          {item.status === 'visible' ? 'Ocultar reseña' : 'Mostrar reseña'}
        </button>
        <button class="btn danger sheet-action-btn" type="button" on:click={() => deleteReview(item)}>
          <Icon name="trash" size={18} /> Eliminar reseña
        </button>
      </div>
    {:else if actionSheet.type === 'pending'}
      <div class="sheet-summary">
        <strong>{item.candidate_name}</strong>
        <span>MP: {item.misprofesores_id} · Coincidencia: {(item.score * 100).toFixed(0)}% · Origen: {item.professor_id ?? '-'}</span>
      </div>
      <p class="sheet-quote">{item.reason}</p>
      <label class="field" for="pending-target">ID del profesor oficial de destino</label>
      <input id="pending-target" type="number" inputmode="numeric" bind:value={pendingTarget} placeholder="Ej. 123" />
      <div class="sheet-actions two">
        <button class="btn dark sheet-action-btn" type="button" on:click={() => dismissPending(item.id)}>Descartar</button>
        <button class="btn sheet-action-btn" type="button" on:click={() => resolvePending(item, pendingTarget)}>Vincular</button>
      </div>
    {:else if actionSheet.type === 'report'}
      <div class="sheet-summary">
        <strong>Reporte #{item.id} · Reseña {item.review_id}</strong>
        <span>{item.status} · {fmtDateTime(item.created_at)}</span>
      </div>
      <p class="sheet-quote"><strong>{item.reason}</strong>{#if item.details}<br />{item.details}{/if}</p>
      {#if item.status === 'open'}
        <div class="sheet-actions">
          <button class="btn sheet-action-btn" type="button" on:click={() => resolveReport(item)}>Resolver reporte</button>
        </div>
      {/if}
    {:else if actionSheet.type === 'request'}
      <div class="sheet-summary">
        <strong>{item.name}</strong>
        <span>#{item.id} · {item.status} · {fmtDateTime(item.created_at)}</span>
      </div>
      <p class="sheet-quote"><a href={`mailto:${item.email}`}>{item.email}</a><br />{item.message}</p>
      <div class="sheet-actions">
        <a class="btn dark sheet-action-btn" href={`mailto:${item.email}`}><Icon name="mail" size={18} /> Responder por correo</a>
        {#if item.status === 'open'}
          <button class="btn sheet-action-btn" type="button" on:click={() => resolveRequest(item)}>Marcar como resuelta</button>
        {/if}
      </div>
    {/if}
  {/if}
</Sheet>

<style>
  .admin-login { max-width: 420px; }
  .admin-login-btn { min-height: 46px; }

  .admin-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .admin-head h1 { margin-bottom: 0; }

  .admin-tabs { margin-top: 16px; }

  .admin-stats { margin-top: 12px; }

  .admin-btn-row {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 12px;
  }

  .admin-check {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    margin-top: 12px;
    font-size: 0.87rem;
    line-height: 1.4;
  }
  .admin-check input {
    width: 22px;
    height: 22px;
    margin: 0;
    flex: 0 0 auto;
    accent-color: #d62a7c;
  }

  .admin-short-input { max-width: 180px; }

  .file-input {
    padding: 9px 10px;
    font-size: 0.9rem;
    background: #fbf6f0;
  }
  .file-input::file-selector-button {
    margin-right: 10px;
    padding: 8px 12px;
    border-radius: 8px;
    border: 1px solid #3b242c;
    background: #2f2f2f;
    color: #fff;
    font-family: var(--font-base);
    font-weight: 600;
    font-size: 0.82rem;
    cursor: pointer;
  }

  .merge-row {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 8px;
    align-items: center;
  }
  .merge-row input { flex: 1 1 120px; max-width: 160px; }

  .admin-filter-row {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    align-items: center;
    margin-bottom: 10px;
  }
  .admin-filter-row select { flex: 1 1 160px; max-width: 220px; min-height: 44px; }

  .mobile-cards { display: none; }

  .admin-card {
    background: rgba(255, 255, 255, 0.42);
    border: 1px solid rgba(90, 40, 55, 0.3);
    border-radius: 13px;
    padding: 12px 13px;
    margin-bottom: 10px;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.5);
  }

  .admin-card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 5px;
  }
  .admin-card-head strong { font-size: 0.94rem; line-height: 1.3; overflow-wrap: anywhere; }
  .admin-card-head .badge { flex: 0 0 auto; }
  .admin-card-date { flex: 0 0 auto; font-size: 0.72rem; color: #5a3c46; }

  .admin-card-meta {
    margin: 0 0 5px;
    font-size: 0.78rem;
    color: #5a3c46;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }

  .admin-card-text {
    margin: 0 0 8px;
    font-size: 0.87rem;
    line-height: 1.48;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  .admin-card-action {
    width: 100%;
    min-height: 44px;
    justify-content: space-between;
    margin-top: 4px;
  }

  .admin-card-buttons {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    margin-top: 6px;
  }
  .admin-card-buttons .btn { min-height: 42px; }

  .sheet-summary {
    display: flex;
    flex-direction: column;
    gap: 3px;
    padding: 10px 12px;
    margin-bottom: 12px;
    border-radius: 11px;
    background: rgba(59, 36, 44, 0.07);
  }
  .sheet-summary strong { font-size: 0.96rem; line-height: 1.3; overflow-wrap: anywhere; }
  .sheet-summary span { font-size: 0.78rem; color: #5a3c46; line-height: 1.4; overflow-wrap: anywhere; }

  .sheet-quote {
    margin: 0 0 14px;
    font-size: 0.9rem;
    line-height: 1.5;
    color: #3b2930;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }

  .sheet-actions { display: flex; flex-direction: column; gap: 9px; }
  .sheet-actions.two { display: grid; grid-template-columns: 1fr 1fr; }
  .sheet-action-btn {
    width: 100%;
    min-height: 48px;
    gap: 8px;
    font-size: 0.9rem;
  }
  .btn.danger {
    background: linear-gradient(180deg, #ff8a8a 0%, #e23c3c 48%, #a51c1c 100%);
    color: #fff;
    border-color: #3d0808;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.65), 0 3px 0 #2b0606;
    text-shadow: 1px 1px 0 #5a0f0f;
  }

  @media (max-width: 860px) {
    .desktop-table { display: none; }
    .mobile-cards { display: block; }
    .admin-head h1 { font-size: 1.3rem; }
    .admin-head .btn { min-height: 42px; }

    .admin-tabs {
      flex-wrap: nowrap;
      overflow-x: auto;
      gap: 6px;
      padding-bottom: 4px;
      margin-left: -4px;
      margin-right: -4px;
      padding-left: 4px;
      padding-right: 4px;
      scrollbar-width: none;
      -webkit-overflow-scrolling: touch;
    }
    .admin-tabs::-webkit-scrollbar { display: none; }
    .admin-tabs .tab-btn {
      flex: 0 0 auto;
      white-space: nowrap;
      min-height: 44px;
      padding: 8px 14px;
      font-size: 0.86rem;
    }

    .admin-search-btn { min-height: 44px; }
    .merge-row .btn { min-height: 44px; }
    .admin-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 12px 0; }
  }
</style>
