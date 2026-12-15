<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, fmtDateTime, fmtAvg } from '$lib/api.js';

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

  const tabs = [
    ['resumen', 'Resumen e importaciones'],
    ['pendientes', 'Vinculaciones pendientes'],
    ['profesores', 'Profesores'],
    ['reseñas', 'Reseñas'],
    ['reportes', 'Reportes'],
    ['solicitudes', 'Solicitudes']
  ];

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
  onDestroy(() => { if (polling) clearInterval(polling); });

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
      if (e.status === 401) authed = false;
    }
  }

  async function switchTab(t) {
    tab = t;
    message = '';
    await loadTab();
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
      error = e.message;
    } finally {
      horBusy = false;
    }
  }

  async function applyHorarios() {
    if (!confirm('¿Aplicar la importación del PDF de horarios? Se agregarán profesores verificados y materias.')) return;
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
      message = `Importación aplicada: ${res.rows} clases, ${res.teachers.length} profesores, ${res.new_teachers.length} nuevos, ${res.linked_teachers.length} vinculados.`;
      await loadTab();
    } catch (e) {
      error = e.message;
    } finally {
      horBusy = false;
    }
  }

  async function startMisProfesores() {
    if (!confirm('¿Iniciar la importación de MisProfesores? Puede tardar varios minutos. No cierres el servidor.')) return;
    error = '';
    message = '';
    mpBusy = true;
    try {
      await api('/admin/import/misprofesores', { method: 'POST', body: { limit: Number(mpLimit) || 0, only_verified: mpOnlyVerified } });
      message = 'Importación de MisProfesores iniciada en segundo plano.';
      job = { running: true, message: 'iniciando...', done: 0, total: 0 };
    } catch (e) {
      error = e.message;
    } finally {
      mpBusy = false;
    }
  }

  async function resolvePending(item) {
    const pid = Number(targetIds[item.id]);
    if (!pid) {
      error = 'Escribe el ID del profesor oficial de destino';
      return;
    }
    try {
      await api(`/admin/pending-links/${item.id}/resolve`, { method: 'POST', body: { professor_id: pid } });
      message = 'Vinculación resuelta';
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function dismissPending(id) {
    try {
      await api(`/admin/pending-links/${id}/dismiss`, { method: 'POST' });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function searchProfessors() {
    await loadTab();
  }

  async function toggleVerified(p) {
    try {
      await api(`/admin/professors/${p.id}/update`, { method: 'POST', body: { verified: !p.verified } });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function deleteProfessor(p) {
    if (!confirm(`¿Eliminar a ${p.name} y todas sus reseñas?`)) return;
    try {
      await api(`/admin/professors/${p.id}`, { method: 'DELETE' });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function mergeProfessors() {
    const target_id = Number(mergeTarget);
    const source_id = Number(mergeSource);
    if (!target_id || !source_id) {
      error = 'Escribe ambos IDs';
      return;
    }
    if (!confirm(`¿Fusionar profesor ${source_id} dentro de ${target_id}? Las reseñas se moverán y el origen se eliminará.`)) return;
    try {
      await api('/admin/professors/merge', { method: 'POST', body: { target_id, source_id } });
      message = 'Profesores fusionados';
      mergeTarget = '';
      mergeSource = '';
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function setReviewStatus(r, status) {
    try {
      await api(`/admin/reviews/${r.id}/status`, { method: 'POST', body: { status } });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function deleteReview(r) {
    if (!confirm('¿Eliminar esta reseña definitivamente?')) return;
    try {
      await api(`/admin/reviews/${r.id}`, { method: 'DELETE' });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function resolveReport(r) {
    try {
      await api(`/admin/reports/${r.id}/resolve`, { method: 'POST' });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }

  async function resolveRequest(r) {
    try {
      await api(`/admin/requests/${r.id}/resolve`, { method: 'POST' });
      await loadTab();
    } catch (e) {
      error = e.message;
    }
  }
</script>

<svelte:head><title>Admin | Bisontontos</title></svelte:head>

{#if checking}
  <p>Verificando sesión...</p>
{:else if !authed}
  <h1>Panel de administración</h1>
  <form on:submit|preventDefault={login} style="max-width:420px">
    <label class="field" for="pw">Contraseña de administrador</label>
    <input id="pw" type="password" bind:value={password} required />
    {#if loginError}<div class="error-box">{loginError}</div>{/if}
    <div style="margin-top:12px"><button class="btn" type="submit">Entrar</button></div>
  </form>
{:else}
  <div style="display:flex; justify-content:space-between; align-items:center; gap:10px; flex-wrap:wrap;">
    <h1 style="margin-bottom:0">Panel de administración</h1>
    <button class="btn dark small" type="button" on:click={logout}>Cerrar sesión</button>
  </div>

  <div class="tabs" style="margin-top:16px">
    {#each tabs as [key, label]}
      <button class="tab-btn" class:active={tab === key} type="button" on:click={() => switchTab(key)}>{label}</button>
    {/each}
  </div>

  {#if error}<div class="error-box">{error}</div>{/if}
  {#if message}<div class="ok-box">{message}</div>{/if}

  {#if tab === 'resumen'}
    <div class="rating-grid">
      <div class="stat-box"><b>{stats.professors ?? 0}</b><span>Profesores</span></div>
      <div class="stat-box"><b>{stats.reviews ?? 0}</b><span>Reseñas visibles</span></div>
      <div class="stat-box"><b>{stats.pending_links ?? 0}</b><span>Pendientes</span></div>
      <div class="stat-box"><b>{stats.open_reports ?? 0}</b><span>Reportes abiertos</span></div>
    </div>

    <h2>Importar horarios oficiales (PDF)</h2>
    <p class="hint">Pega la URL del aviso de horarios o sube el PDF. Primero previsualiza y luego aplica.</p>
    <label class="field" for="horurl">URL del aviso o del PDF</label>
    <input id="horurl" type="url" bind:value={horUrl} />
    <label class="field" for="horsem">Semestre (etiqueta)</label>
    <input id="horsem" type="text" bind:value={horSemester} placeholder="enero-junio-2027" />
    <label class="field" for="horfile">O sube el PDF directamente</label>
    <input id="horfile" type="file" accept="application/pdf" on:change={(e) => (horFile = e.currentTarget.files[0] || null)} />
    <div style="display:flex; gap:8px; flex-wrap:wrap; margin-top:12px;">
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
    <input id="mplimit" type="number" min="0" bind:value={mpLimit} style="max-width:180px" />
    <label style="display:flex; align-items:center; gap:8px; margin-top:12px; font-size:0.85rem;">
      <input type="checkbox" bind:checked={mpOnlyVerified} style="width:auto;" />
      Importar solo profesores verificados (vinculados a horarios oficiales)
    </label>
    <p class="hint">Omite profesores de MisProfesores que no coincidan con un profesor verificado y evita crear perfiles no verificados.</p>
    <div style="margin-top:10px;">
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
      <div class="table-scroll">
        <table class="admin-table">
          <thead><tr><th>Fecha</th><th>Tipo</th><th>Resumen</th></tr></thead>
          <tbody>
            {#each imports as im}
              <tr><td>{fmtDateTime(im.created_at)}</td><td>{im.kind}</td><td>{im.summary}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {:else if tab === 'pendientes'}
    <h2>Vinculaciones pendientes</h2>
    <p class="hint">Perfiles de MisProfesores con nombre ambiguo o parecido a un profesor oficial. Escribe el ID del profesor oficial de destino y vincula.</p>
    {#if pending.length === 0}
      <p>No hay vinculaciones pendientes.</p>
    {:else}
      <div class="table-scroll">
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
                <td><input type="number" placeholder="ID profesor" bind:value={targetIds[p.id]} style="min-width:110px" /></td>
                <td style="display:flex; gap:6px; flex-wrap:wrap;">
                  <button class="btn small" type="button" on:click={() => resolvePending(p)}>Vincular</button>
                  <button class="btn dark small" type="button" on:click={() => dismissPending(p.id)}>Descartar</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  {:else if tab === 'profesores'}
    <h2>Profesores</h2>
    <form class="search-grid two" on:submit|preventDefault={searchProfessors} style="margin-bottom:10px">
      <input type="search" bind:value={profQuery} placeholder="Buscar por nombre o materia" />
      <select bind:value={profVerified}>
        <option value="">Todos</option>
        <option value="verified">Verificados</option>
        <option value="unverified">No verificados</option>
      </select>
      <div style="grid-column:1/-1"><button class="btn small" type="submit">Buscar</button></div>
    </form>

    <div class="lead-box">
      <strong>Fusionar profesores:</strong> mueve las reseñas del origen al destino y elimina el origen.
      <div style="display:flex; gap:8px; flex-wrap:wrap; margin-top:8px; align-items:center;">
        <input type="number" placeholder="ID destino" bind:value={mergeTarget} style="max-width:150px" />
        <input type="number" placeholder="ID origen" bind:value={mergeSource} style="max-width:150px" />
        <button class="btn small" type="button" on:click={mergeProfessors}>Fusionar</button>
      </div>
    </div>

    <p class="hint">{profTotal} profesores. Mostrando hasta 50.</p>
    <div class="table-scroll">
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
  {:else if tab === 'reseñas'}
    <h2>Reseñas</h2>
    <div style="display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-bottom:10px;">
      <select bind:value={reviewStatus} on:change={loadTab} style="max-width:200px">
        <option value="">Todas</option>
        <option value="visible">Visibles</option>
        <option value="hidden">Ocultas</option>
      </select>
      <button class="btn dark small" type="button" on:click={loadTab}>Recargar</button>
    </div>
    <div class="table-scroll">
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
  {:else if tab === 'reportes'}
    <h2>Reportes de reseñas</h2>
    {#if reports.length === 0}
      <p>No hay reportes.</p>
    {:else}
      <div class="table-scroll">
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
    {/if}
  {:else if tab === 'solicitudes'}
    <h2>Solicitudes de contacto</h2>
    {#if requests.length === 0}
      <p>No hay solicitudes.</p>
    {:else}
      <div class="table-scroll">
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
    {/if}
  {/if}
{/if}
