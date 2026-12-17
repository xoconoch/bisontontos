<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, fmtDateTime, fmtAvg } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import { confirmSheet, haptic, toast } from '$lib/ui.js';
  import { DAY_NAMES, formatMinutes, formatTimeRange } from '$lib/aulas.js';

  let authed = false;
  let checking = true;
  let password = '';
  let totpCode = '';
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
  let horActivate = false;
  let semesters = [];
  let activatingSemester = '';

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

  let adminSubjects = [];
  let subjectQuery = '';
  let newSubjectName = '';
  let newSubjectAliases = '';
  let subjectBusy = '';
  let mergeSourceId = null;
  let mergeTargetId = '';

  let aulaReports = [];
  let aulaHistory = [];
  let aulaOccupancies = [];
  let aulaMeta = {};
  let reportEdits = {};
  let occEdits = {};
  let aulaBusy = '';
  let occForm = { semester: '', room: '', day: 1, start_min: 420, end_min: 480, note: '' };

  let actionSheet = null;

  const emptyPedagogical = () => ({
    dominio: '', tema: '', subtema: '', nivel: 'introductorio', tipo: 'cálculo',
    competencias: '', prerequisitos: '', palabras_clave: '', sinonimos: ''
  });
  const emptyExerciseForm = () => ({
    external_id: '', typst: '', katex: '', summary: '',
    identification: { numero_ejercicio: '', seccion: '', capitulo: '', tipo_ejercicio: 'regular' },
    figures: [],
    pedagogical: emptyPedagogical(),
    metadata: {
      authors: '', title: '', edition: '', publisher: '', year: '',
      locator: '', url: '', license: '', license_url: '',
      original_language: 'es', attribution: 'Traducción propia'
    }
  });

  let exerciseForm = emptyExerciseForm();
  let exerciseBusy = false;
  let exerciseFigureBusy = false;
  let createdExerciseId = '';
  let adminExerciseQuery = '';
  let adminExerciseResults = [];
  let adminExerciseSelected = null;
  let adminExerciseRelations = [];
  let adminExerciseSearchBusy = false;
  let adminExerciseDetailBusy = false;
  let adminTargetQuery = '';
  let adminTargetResults = [];
  let adminTargetBusy = false;
  let adminRelationForm = { destino_id: '', destino_label: '', texto: '', ocurrencia: 1 };
  let adminRelationBusy = false;
  let adminFigureForm = { id: '', alt: '', leyenda: '' };
  let adminFigureFile = null;
  let adminFigureFileEl = null;
  let adminFigureUploadBusy = false;
  let apiTokens = [];
  let tokenForm = { name: '', scopes: 'exercises:write' };
  let tokenBusy = false;
  let createdToken = '';
  let revokingTokenId = null;

  const tabs = [
    ['resumen', 'Resumen'],
    ['pendientes', 'Vinculaciones'],
    ['profesores', 'Profesores'],
    ['reseñas', 'Reseñas'],
    ['materias', 'Materias'],
    ['aulas', 'Aulas'],
    ['reportes', 'Reportes'],
    ['solicitudes', 'Solicitudes'],
    ['ejercicios', 'Ejercicios'],
    ['tokens', 'Tokens API']
  ];


  $: mergeSource = adminSubjects.find((s) => s.id === Number(mergeSourceId)) || null;
  $: mergeTargets = adminSubjects.filter((s) => s.id !== Number(mergeSourceId));
  $: filteredAdminSubjects = filterAdminSubjects(adminSubjects, subjectQuery);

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

  function filterAdminSubjects(list, query) {
    const q = String(query || '').trim().toLowerCase();
    if (!q) return list;
    return list.filter((s) => {
      if (s.name.toLowerCase().includes(q) || s.normalized_name.includes(q)) return true;
      return (s.aliases || []).some((alias) => alias.includes(q));
    });
  }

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
    const code = totpCode.replace(/\s+/g, '');
    if (!/^\d{6}$/.test(code)) {
      loginError = 'Ingresa los 6 dígitos del autenticador.';
      return;
    }
    try {
      await api('/admin/login', { method: 'POST', body: { password, totp: code } });
      password = '';
      totpCode = '';
      authed = true;
      await loadTab();
      startPolling();
    } catch (e) {
      totpCode = '';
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
        const sem = await api('/admin/semesters');
        semesters = sem.items || [];
        if (!semesters.some((s) => s.is_active)) horActivate = true;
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
      } else if (tab === 'materias') {
        const data = await api('/admin/subjects');
        adminSubjects = data.items || [];
      } else if (tab === 'aulas') {
        const [pendingRes, historyRes, occRes, metaRes, semRes] = await Promise.all([
          api('/admin/aula-reports?status=pending'),
          api('/admin/aula-reports?status=resolved'),
          api('/admin/aula-occupancies'),
          api('/admin/aulas/meta'),
          api('/admin/semesters')
        ]);
        aulaReports = pendingRes.items || [];
        aulaHistory = historyRes.items || [];
        aulaOccupancies = occRes.items || [];
        semesters = semRes.items || [];
        const map = {};
        for (const meta of metaRes.items || []) map[meta.semester] = meta;
        aulaMeta = map;
        reportEdits = {};
        for (const report of aulaReports) reportEdits[report.id] = makeReportEdit(report);
        occEdits = {};
        for (const occ of aulaOccupancies) occEdits[occ.id] = makeOccEdit(occ);
        initOccForm();
      } else if (tab === 'reportes') {
        const data = await api('/admin/reports');
        reports = data.items || [];
      } else if (tab === 'solicitudes') {
        const data = await api('/admin/requests');
        requests = data.items || [];
      } else if (tab === 'tokens') {
        const data = await api('/admin/tokens');
        apiTokens = data.items || [];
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
          body: { url: horUrl, semester: horSemester, apply: false, activate: false }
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
      message: horActivate
        ? 'Se actualizarán profesores, materias y el horario de aulas del semestre, y se marcará como semestre activo.'
        : 'Se actualizarán profesores, materias y el horario de aulas del semestre sin cambiar el semestre activo.',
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
        fd.append('activate', horActivate ? '1' : '0');
        res = await api('/admin/import/horarios', { method: 'POST', body: fd });
      } else {
        res = await api('/admin/import/horarios', {
          method: 'POST',
          body: { url: horUrl, semester: horSemester, apply: true, activate: horActivate }
        });
      }
      horPreview = res;
      showOk(`Importación aplicada: ${res.rows} clases, ${res.teachers.length} profesores, ${res.new_teachers.length} nuevos, ${res.linked_teachers.length} vinculados, ${res.sessions} sesiones de aula en ${res.rooms.length} aulas.`);
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      horBusy = false;
    }
  }

  async function createSubject() {
    const name = newSubjectName.trim();
    if (!name) {
      showError('Escribe el nombre de la materia');
      return;
    }
    const aliases = newSubjectAliases
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
    subjectBusy = 'create';
    error = '';
    try {
      await api('/admin/subjects', { method: 'POST', body: { name, aliases } });
      showOk('Materia agregada. Las variantes se aplicarán también en futuras importaciones.');
      newSubjectName = '';
      newSubjectAliases = '';
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      subjectBusy = '';
    }
  }

  function beginMerge(subject) {
    mergeSourceId = subject.id;
    mergeTargetId = '';
  }

  function cancelMerge() {
    mergeSourceId = null;
    mergeTargetId = '';
  }

  async function confirmMergeSubjects() {
    const source = adminSubjects.find((s) => s.id === Number(mergeSourceId));
    const target = adminSubjects.find((s) => s.id === Number(mergeTargetId));
    if (!source || !target || source.id === target.id) {
      showError('Selecciona una materia destino distinta');
      return;
    }
    const confirmed = await confirmSheet({
      title: '¿Mezclar materias?',
      message: `«${source.name}» se fusionará en «${target.name}». Sus profesores, cursos y reseñas se sumarán al destino, y «${source.name}» quedará como variante permanente para futuras importaciones del PDF.`,
      confirmLabel: 'Mezclar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    subjectBusy = 'merge';
    error = '';
    try {
      await api('/admin/subjects/merge', {
        method: 'POST',
        body: { source_id: source.id, target_id: target.id }
      });
      showOk(`«${source.name}» se mezcló en «${target.name}».`);
      cancelMerge();
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      subjectBusy = '';
    }
  }

  function aulaMetaFor(semester) {
    return aulaMeta[semester] || { semester, available: false, rooms: [], days: [1, 2, 3, 4, 5, 6], start_min: 420, end_min: 1320 };
  }

  function aulaDays(meta) {
    return meta && meta.days && meta.days.length ? meta.days : [1, 2, 3, 4, 5, 6];
  }

  function aulaHours(meta) {
    if (!meta || !meta.available) return [];
    const out = [];
    for (let t = meta.start_min; t + 60 <= meta.end_min; t += 60) out.push(t);
    return out;
  }

  function aulaEndHours(meta, start) {
    if (!meta || !meta.available) return [];
    const out = [];
    for (let t = start + 60; t <= meta.end_min; t += 60) out.push(t);
    if (out.length === 0) out.push(meta.end_min);
    return out;
  }

  function makeReportEdit(report) {
    return { room: report.room, day: report.day, start_min: report.start_min, end_min: report.end_min, note: report.note || '' };
  }

  function makeOccEdit(occ) {
    return { room: occ.room, day: occ.day, start_min: occ.start_min, end_min: occ.end_min, note: occ.note || '' };
  }

  function initOccForm(forceSemester = null) {
    const list = Object.values(aulaMeta);
    if (list.length === 0) return;
    const active = semesters.find((s) => s.is_active)?.name;
    let target = forceSemester || occForm.semester;
    if (!target || !aulaMeta[target]) target = active && aulaMeta[active] ? active : list[0].semester;
    const meta = aulaMetaFor(target);
    const rooms = meta.rooms || [];
    const days = aulaDays(meta);
    const start = meta.available ? meta.start_min : 420;
    const end = meta.available ? Math.min(start + 60, meta.end_min) : 480;
    occForm = {
      semester: target,
      room: rooms.includes(occForm.room) ? occForm.room : rooms[0] || '',
      day: days.includes(Number(occForm.day)) ? Number(occForm.day) : days[0],
      start_min: start,
      end_min: end,
      note: occForm.note || ''
    };
  }

  function updateReportEdit(id, patch) {
    reportEdits = { ...reportEdits, [id]: { ...reportEdits[id], ...patch } };
  }

  function updateReportStart(id, semester, raw) {
    const meta = aulaMetaFor(semester);
    const value = Number(raw);
    if (!Number.isFinite(value)) return;
    const current = reportEdits[id];
    let end = current.end_min;
    if (end <= value) end = Math.min(value + 60, meta.end_min);
    if (end > meta.end_min) end = meta.end_min;
    updateReportEdit(id, { start_min: value, end_min: end });
  }

  function updateOccEdit(id, patch) {
    occEdits = { ...occEdits, [id]: { ...occEdits[id], ...patch } };
  }

  function updateOccEditStart(id, semester, raw) {
    const meta = aulaMetaFor(semester);
    const value = Number(raw);
    if (!Number.isFinite(value)) return;
    const current = occEdits[id];
    let end = current.end_min;
    if (end <= value) end = Math.min(value + 60, meta.end_min);
    if (end > meta.end_min) end = meta.end_min;
    updateOccEdit(id, { start_min: value, end_min: end });
  }

  function changeOccSemester(name) {
    occForm = { ...occForm, semester: name };
    initOccForm(name);
  }

  function updateOccFormStart(raw) {
    const meta = aulaMetaFor(occForm.semester);
    const value = Number(raw);
    if (!Number.isFinite(value)) return;
    let end = occForm.end_min;
    if (end <= value) end = Math.min(value + 60, meta.end_min);
    if (end > meta.end_min) end = meta.end_min;
    occForm = { ...occForm, start_min: value, end_min: end };
  }

  async function approveAulaReport(report) {
    const edit = reportEdits[report.id];
    if (!edit) return;
    const confirmed = await confirmSheet({
      title: '¿Aprobar reporte de aula?',
      message: `Se publicará como ocupación manual: aula ${edit.room}, ${DAY_NAMES[edit.day]} ${formatTimeRange(Number(edit.start_min), Number(edit.end_min))} (${report.semester}).`,
      confirmLabel: 'Aprobar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    aulaBusy = `report-${report.id}`;
    error = '';
    try {
      await api(`/admin/aula-reports/${report.id}/approve`, {
        method: 'POST',
        body: {
          room: edit.room,
          day: Number(edit.day),
          start_min: Number(edit.start_min),
          end_min: Number(edit.end_min),
          note: edit.note
        }
      });
      showOk('Reporte aprobado y publicado como ocupación manual.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      aulaBusy = '';
    }
  }

  async function rejectAulaReport(report) {
    const confirmed = await confirmSheet({
      title: '¿Rechazar reporte de aula?',
      message: 'El reporte quedará en el historial como rechazado y no se modificará la disponibilidad pública.',
      confirmLabel: 'Rechazar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    aulaBusy = `report-${report.id}`;
    error = '';
    try {
      await api(`/admin/aula-reports/${report.id}/reject`, { method: 'POST' });
      showOk('Reporte rechazado.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      aulaBusy = '';
    }
  }

  async function createAulaOccupancy() {
    if (!occForm.semester || !occForm.room) {
      showError('Selecciona un semestre con aulas disponibles.');
      return;
    }
    aulaBusy = 'occ-create';
    error = '';
    try {
      await api('/admin/aula-occupancies', {
        method: 'POST',
        body: {
          semester: occForm.semester,
          room: occForm.room,
          day: Number(occForm.day),
          start_min: Number(occForm.start_min),
          end_min: Number(occForm.end_min),
          note: occForm.note
        }
      });
      showOk('Ocupación manual creada.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      aulaBusy = '';
    }
  }

  async function saveAulaOccupancy(occ) {
    const edit = occEdits[occ.id];
    if (!edit) return;
    aulaBusy = `occ-${occ.id}`;
    error = '';
    try {
      await api(`/admin/aula-occupancies/${occ.id}/update`, {
        method: 'POST',
        body: {
          room: edit.room,
          day: Number(edit.day),
          start_min: Number(edit.start_min),
          end_min: Number(edit.end_min),
          note: edit.note
        }
      });
      showOk('Ocupación manual actualizada.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      aulaBusy = '';
    }
  }

  async function deleteAulaOccupancy(occ) {
    const confirmed = await confirmSheet({
      title: '¿Eliminar ocupación manual?',
      message: `El aula ${occ.room} dejará de aparecer ocupada en ${DAY_NAMES[occ.day]} ${formatTimeRange(occ.start_min, occ.end_min)} (${occ.semester}).`,
      confirmLabel: 'Eliminar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    aulaBusy = `occ-${occ.id}`;
    error = '';
    try {
      await api(`/admin/aula-occupancies/${occ.id}`, { method: 'DELETE' });
      showOk('Ocupación manual eliminada.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      aulaBusy = '';
    }
  }

  async function activateSemester(name) {
    if (!name) return;
    const confirmed = await confirmSheet({
      title: '¿Activar este semestre?',
      message: `Aulas libres y los horarios de los profesores usarán ${name}. Los demás semestres se conservan fuera de la vista pública.`,
      confirmLabel: 'Activar',
      cancelLabel: 'Cancelar'
    });
    if (!confirmed) return;
    activatingSemester = name;
    error = '';
    try {
      const res = await api('/admin/semesters/active', { method: 'POST', body: { semester: name } });
      semesters = res.items || [];
      showOk(`Semestre activo: ${name}`);
    } catch (e) {
      showError(e.message);
    } finally {
      activatingSemester = '';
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

  function splitList(raw) {
    return String(raw || '')
      .split(/[\n,]+/)
      .map((item) => item.trim())
      .filter(Boolean);
  }

  async function createExerciseManual() {
    const f = exerciseForm;
    const p = f.pedagogical;
    const m = f.metadata;
    const listFields = {
      competencias: splitList(p.competencias),
      prerequisitos: splitList(p.prerequisitos),
      palabras_clave: splitList(p.palabras_clave),
      sinonimos: splitList(p.sinonimos)
    };
    const i = f.identification;
    const requiredStrings = {
      typst: f.typst, katex: f.katex, summary: f.summary,
      numero_ejercicio: i.numero_ejercicio, seccion: i.seccion,
      capitulo: i.capitulo, tipo_ejercicio: i.tipo_ejercicio,
      dominio: p.dominio, tema: p.tema, subtema: p.subtema, nivel: p.nivel, tipo: p.tipo,
      authors: m.authors, title: m.title, edition: m.edition, publisher: m.publisher,
      locator: m.locator, url: m.url, license: m.license, license_url: m.license_url,
      original_language: m.original_language, attribution: m.attribution
    };
    const missing = Object.entries(requiredStrings).find(([, value]) => !String(value || '').trim());
    if (missing) {
      showError(`Falta el campo obligatorio: ${missing[0]}`);
      return;
    }
    const figs = f.figures || [];
    if (figs.some((fig) => !String(fig.id || '').trim() || !String(fig.alt || '').trim())) {
      showError('Cada figura necesita id y texto alternativo');
      return;
    }
    if (!Number.isFinite(Number(m.year)) || Number(m.year) <= 0) {
      showError('El año debe ser un número válido');
      return;
    }
    for (const [key, list] of Object.entries(listFields)) {
      if (list.length === 0) {
        showError(`Agrega al menos un elemento en ${key}`);
        return;
      }
    }
    const payload = {
      external_id: f.external_id.trim(),
      typst: f.typst,
      katex: f.katex,
      summary: f.summary,
      identification: {
        numero_ejercicio: i.numero_ejercicio.trim(),
        seccion: i.seccion.trim(),
        capitulo: i.capitulo.trim(),
        tipo_ejercicio: i.tipo_ejercicio
      },
      figures: figs.map((fig) => ({
        id: String(fig.id || '').trim(),
        figura_id: fig.figura_id || undefined,
        url: fig.url || undefined,
        alt: String(fig.alt || '').trim(),
        leyenda: String(fig.leyenda || '').trim() || undefined
      })),
      pedagogical: {
        dominio: p.dominio.trim(),
        tema: p.tema.trim(),
        subtema: p.subtema.trim(),
        nivel: p.nivel,
        tipo: p.tipo,
        ...listFields
      },
      metadata: {
        authors: m.authors.trim(),
        title: m.title.trim(),
        edition: m.edition.trim(),
        publisher: m.publisher.trim(),
        year: Number(m.year),
        locator: m.locator.trim(),
        url: m.url.trim(),
        license: m.license.trim(),
        license_url: m.license_url.trim(),
        original_language: m.original_language.trim(),
        attribution: m.attribution.trim()
      }
    };
    exerciseBusy = true;
    error = '';
    try {
      const res = await api('/admin/exercises', { method: 'POST', body: payload });
      createdExerciseId = res.id;
      showOk(`Ejercicio creado (${res.id}). El worker lo embebirá en segundo plano.`);
      exerciseForm = emptyExerciseForm();
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      exerciseBusy = false;
    }
  }

  function nextLocalFigureID(existing) {
    const ids = new Set((existing || []).map((f) => String(f.id || '')));
    let i = 1;
    while (ids.has(`fig-${i}`)) i++;
    return `fig-${i}`;
  }

  async function uploadAdminFigureFile(file) {
    const fd = new FormData();
    fd.append('archivo', file);
    return await api('/admin/figuras', { method: 'POST', body: fd });
  }

  async function onExerciseFormFigures(event) {
    const files = [...(event.currentTarget.files || [])];
    if (!files.length) return;
    exerciseFigureBusy = true;
    error = '';
    try {
      for (const file of files) {
        if ((exerciseForm.figures || []).length >= 8) {
          showError('Máximo 8 figuras por ejercicio');
          break;
        }
        const res = await uploadAdminFigureFile(file);
        const id = nextLocalFigureID(exerciseForm.figures);
        exerciseForm = {
          ...exerciseForm,
          figures: [
            ...(exerciseForm.figures || []),
            {
              id,
              figura_id: res.id,
              url: res.url,
              alt: file.name.replace(/\.[^.]+$/, ''),
              leyenda: ''
            }
          ]
        };
      }
    } catch (e) {
      showError(e.message);
    } finally {
      exerciseFigureBusy = false;
      event.currentTarget.value = '';
    }
  }

  function removeExerciseFormFigure(id) {
    exerciseForm = { ...exerciseForm, figures: (exerciseForm.figures || []).filter((f) => f.id !== id) };
  }

  async function searchAdminExercises() {
    const query = adminExerciseQuery.trim();
    adminExerciseSearchBusy = true;
    error = '';
    try {
      const params = new URLSearchParams();
      if (query) params.set('texto', query);
      params.set('limite', '10');
      const res = await api(`/ejercicios?${params}`);
      adminExerciseResults = res.elementos || [];
    } catch (e) {
      showError(e.message);
      adminExerciseResults = [];
    } finally {
      adminExerciseSearchBusy = false;
    }
  }

  async function selectAdminExercise(id) {
    adminExerciseDetailBusy = true;
    error = '';
    try {
      const ex = await api(`/ejercicios/${encodeURIComponent(id)}`);
      const rel = await api(`/admin/exercises/${encodeURIComponent(id)}/relations`);
      adminExerciseSelected = ex;
      adminExerciseRelations = rel.elementos || [];
      adminTargetQuery = '';
      adminTargetResults = [];
      adminRelationForm = { destino_id: '', destino_label: '', texto: '', ocurrencia: 1 };
      adminFigureForm = { id: '', alt: '', leyenda: '' };
      adminFigureFile = null;
      if (adminFigureFileEl) adminFigureFileEl.value = '';
    } catch (e) {
      showError(e.message);
    } finally {
      adminExerciseDetailBusy = false;
    }
  }

  async function refreshAdminSelected() {
    if (!adminExerciseSelected) return;
    await selectAdminExercise(adminExerciseSelected.id);
  }

  async function searchAdminTargets() {
    const query = adminTargetQuery.trim();
    if (!query) {
      adminTargetResults = [];
      return;
    }
    adminTargetBusy = true;
    error = '';
    try {
      const params = new URLSearchParams();
      params.set('texto', query);
      params.set('limite', '8');
      const res = await api(`/ejercicios?${params}`);
      adminTargetResults = res.elementos || [];
    } catch (e) {
      showError(e.message);
    } finally {
      adminTargetBusy = false;
    }
  }

  function chooseAdminTarget(ex) {
    const ref = [ex.metadatos?.titulo, ex.metadatos?.ubicacion].filter(Boolean).join(' · ');
    adminRelationForm = {
      ...adminRelationForm,
      destino_id: ex.id,
      destino_label: `${ref || ex.id} (${ex.id})`
    };
    adminTargetResults = [];
  }

  async function addManualRelation() {
    if (!adminExerciseSelected) return;
    if (!adminRelationForm.destino_id) {
      showError('Selecciona un ejercicio destino');
      return;
    }
    adminRelationBusy = true;
    error = '';
    try {
      await api(`/admin/exercises/${encodeURIComponent(adminExerciseSelected.id)}/relations`, {
        method: 'POST',
        body: {
          destino_id: adminRelationForm.destino_id,
          texto: adminRelationForm.texto,
          ocurrencia: Number(adminRelationForm.ocurrencia) || 1
        }
      });
      showOk('Relación manual agregada');
      adminRelationForm = { destino_id: '', destino_label: '', texto: '', ocurrencia: 1 };
      await refreshAdminSelected();
    } catch (e) {
      showError(e.message);
    } finally {
      adminRelationBusy = false;
    }
  }

  async function deleteManualRelation(relId) {
    if (!adminExerciseSelected) return;
    try {
      await api(`/admin/exercises/${encodeURIComponent(adminExerciseSelected.id)}/relations/${relId}`, {
        method: 'DELETE'
      });
      showOk('Relación manual eliminada');
      await refreshAdminSelected();
    } catch (e) {
      showError(e.message);
    }
  }

  async function addAdminFigure() {
    if (!adminExerciseSelected) return;
    if (!adminFigureFile) {
      showError('Selecciona una imagen');
      return;
    }
    adminFigureUploadBusy = true;
    error = '';
    try {
      const uploaded = await uploadAdminFigureFile(adminFigureFile);
      const existing = adminExerciseSelected.figuras || [];
      const localID = adminFigureForm.id.trim() || nextLocalFigureID(existing);
      const alt = adminFigureForm.alt.trim() || adminFigureFile.name.replace(/\.[^.]+$/, '');
      const res = await api(`/admin/exercises/${encodeURIComponent(adminExerciseSelected.id)}/figures`, {
        method: 'POST',
        body: {
          id: localID,
          figura_id: uploaded.id,
          url: uploaded.url,
          alt,
          leyenda: adminFigureForm.leyenda.trim() || undefined
        }
      });
      adminExerciseSelected = res;
      adminFigureForm = { id: '', alt: '', leyenda: '' };
      adminFigureFile = null;
      if (adminFigureFileEl) adminFigureFileEl.value = '';
      showOk('Figura agregada al ejercicio');
    } catch (e) {
      showError(e.message);
    } finally {
      adminFigureUploadBusy = false;
    }
  }

  async function removeAdminFigure(localID) {
    if (!adminExerciseSelected) return;
    try {
      const res = await api(
        `/admin/exercises/${encodeURIComponent(adminExerciseSelected.id)}/figures/${encodeURIComponent(localID)}`,
        { method: 'DELETE' }
      );
      adminExerciseSelected = res;
      showOk('Figura quitada del ejercicio');
    } catch (e) {
      showError(e.message);
    }
  }

  async function createApiToken() {
    const name = tokenForm.name.trim();
    if (!name) {
      showError('Escribe un nombre para el token');
      return;
    }
    tokenBusy = true;
    error = '';
    try {
      const res = await api('/admin/tokens', {
        method: 'POST',
        body: { name, scopes: tokenForm.scopes.trim() || 'exercises:write' }
      });
      createdToken = res.token || '';
      tokenForm = { name: '', scopes: 'exercises:write' };
      showOk('Token creado. Cópialo ahora: no se volverá a mostrar.');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      tokenBusy = false;
    }
  }

  async function copyCreatedToken() {
    if (!createdToken) return;
    try {
      await navigator.clipboard.writeText(createdToken);
      toast('Token copiado', { type: 'success', duration: 2400 });
    } catch {
      showError('No se pudo copiar; selecciona el token manualmente');
    }
  }

  async function revokeApiToken(tok) {
    const confirmed = await confirmSheet({
      title: '¿Revocar token?',
      message: `El token «${tok.name}» dejará de funcionar inmediatamente.`,
      confirmLabel: 'Revocar',
      cancelLabel: 'Cancelar',
      danger: true
    });
    if (!confirmed) return;
    revokingTokenId = tok.id;
    try {
      await api(`/admin/tokens/${tok.id}`, { method: 'DELETE' });
      showOk('Token revocado');
      await loadTab();
    } catch (e) {
      showError(e.message);
    } finally {
      revokingTokenId = null;
    }
  }

</script>

<svelte:head><title>Admin | Bisontontos</title></svelte:head>

{#if checking}
  <p>Verificando sesión...</p>
{:else if !authed}
  <h1>Panel de administración</h1>
  <form on:submit|preventDefault={login} class="admin-login" novalidate>
    <label class="field" for="pw">Contraseña de administrador</label>
    <input id="pw" type="password" bind:value={password} required autocomplete="current-password" enterkeyhint="next" />
    <label class="field" for="totp">Código del autenticador (6 dígitos)</label>
    <input id="totp" type="text" bind:value={totpCode} required inputmode="numeric" maxlength="6" autocomplete="one-time-code" enterkeyhint="go" placeholder="000000" />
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
    <label class="admin-check">
      <input type="checkbox" bind:checked={horActivate} />
      <span>Marcar como semestre activo al aplicar</span>
    </label>
    <div class="admin-btn-row">
      <button class="btn aqua" type="button" disabled={horBusy} on:click={previewHorarios}>{horBusy ? 'Procesando...' : 'Previsualizar PDF'}</button>
      <button class="btn" type="button" disabled={horBusy} on:click={applyHorarios}>Aplicar importación</button>
    </div>

    {#if horPreview}
      <div class="lead-box" style="margin-top:14px">
        <strong>Semestre {horPreview.semester}:</strong> {horPreview.rows} clases, {horPreview.teachers.length} profesores, {horPreview.new_teachers.length} nuevos, {horPreview.linked_teachers.length} vinculados.
        <br />
        <strong>Aulas libres:</strong> {horPreview.sessions ?? 0} sesiones de aula en {(horPreview.rooms && horPreview.rooms.length) || 0} aulas presenciales.
        {#if horPreview.applied}<span class="badge ok">Aplicado</span>{/if}
        {#if horPreview.activated}<span class="badge ok">Semestre activo</span>{/if}
        {#if horPreview.rooms && horPreview.rooms.length}
          <details style="margin-top:8px">
            <summary>Ver aulas detectadas ({horPreview.rooms.length})</summary>
            <p class="hint">{horPreview.rooms.join(', ')}</p>
          </details>
        {/if}
        {#if horPreview.warnings && horPreview.warnings.length}
          <details style="margin-top:8px" open>
            <summary>Advertencias de la importación ({horPreview.warnings.length})</summary>
            <ul class="hint" style="margin:6px 0 0; padding-left:18px">
              {#each horPreview.warnings as warning}
                <li>{warning}</li>
              {/each}
            </ul>
          </details>
        {/if}
        {#if horPreview.new_teachers.length}
          <details style="margin-top:8px">
            <summary>Ver profesores nuevos ({horPreview.new_teachers.length})</summary>
            <p class="hint">{horPreview.new_teachers.slice(0, 120).join(', ')}</p>
          </details>
        {/if}
      </div>
    {/if}

    <h2>Semestre activo</h2>
    <p class="hint">Elige qué semestre importado se muestra en Aulas libres y en los horarios de los profesores. Puedes importar otro semestre sin publicarlo todavía.</p>
    {#if semesters.length === 0}
      <p class="hint">Aún no hay semestres con horario de aulas importado.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>Semestre</th><th>Importado</th><th>Aulas</th><th>Sesiones</th><th>Estado</th></tr></thead>
          <tbody>
            {#each semesters as sem}
              <tr>
                <td><strong>{sem.name}</strong></td>
                <td>{fmtDateTime(sem.imported_at)}</td>
                <td>{sem.rooms}</td>
                <td>{sem.sessions}</td>
                <td>
                  {#if sem.is_active}
                    <span class="badge ok">Activo</span>
                  {:else}
                    <button class="btn small" type="button" disabled={activatingSemester === sem.name} on:click={() => activateSemester(sem.name)}>
                      {activatingSemester === sem.name ? 'Activando...' : 'Activar'}
                    </button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each semesters as sem}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{sem.name}</strong>
              {#if sem.is_active}<span class="badge ok">Activo</span>{/if}
            </div>
            <p class="admin-card-meta">Importado {fmtDateTime(sem.imported_at)} · {sem.rooms} aulas · {sem.sessions} sesiones</p>
            {#if !sem.is_active}
              <button class="btn small" type="button" disabled={activatingSemester === sem.name} on:click={() => activateSemester(sem.name)}>
                {activatingSemester === sem.name ? 'Activando...' : 'Activar semestre'}
              </button>
            {/if}
          </article>
        {/each}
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
  {:else if tab === 'materias'}
    <h2>Agregar materia manualmente</h2>
    <p class="hint">Crea una materia canónica con el nombre correcto. Las variantes opcionales (una por línea) se resolverán a esta materia al importar horarios y en reseñas.</p>
    <label class="field" for="subname">Nombre de la materia</label>
    <input id="subname" type="text" maxlength="200" bind:value={newSubjectName} placeholder="Ej. Introducción a la Geometría Algebráica" autocomplete="off" />
    <label class="field" for="subaliases">Variantes o alias (opcional, una por línea)</label>
    <textarea id="subaliases" rows="3" bind:value={newSubjectAliases} placeholder="Ej. INTRODUCCIÓN A LA GEOMETRÍA ALGE&#10;Otra variante del PDF"></textarea>
    <div class="admin-btn-row">
      <button class="btn aqua small" type="button" disabled={subjectBusy === 'create'} on:click={createSubject}>
        {subjectBusy === 'create' ? 'Agregando...' : 'Agregar materia'}
      </button>
    </div>

    <h2>Mezclar materias</h2>
    <p class="hint">Fusiona una materia o variante con su materia correcta. La materia origen se convierte en alias persistente: aunque se reimporte el PDF con el nombre original, seguirá apareciendo como la materia destino.</p>
    {#if mergeSource}
      <div class="lead-box subject-merge-box">
        <strong>Mezclando «{mergeSource.name}»</strong>
        <label class="field" for="mergetarget">Mezclar en (materia destino)</label>
        <select id="mergetarget" bind:value={mergeTargetId} disabled={subjectBusy === 'merge'}>
          <option value="">Selecciona una materia…</option>
          {#each mergeTargets as subject}
            <option value={String(subject.id)}>{subject.name}</option>
          {/each}
        </select>
        <div class="admin-btn-row">
          <button class="btn aqua small" type="button" disabled={!mergeTargetId || subjectBusy === 'merge'} on:click={confirmMergeSubjects}>
            {subjectBusy === 'merge' ? 'Mezclando...' : 'Confirmar mezcla'}
          </button>
          <button class="btn small" type="button" disabled={subjectBusy === 'merge'} on:click={cancelMerge}>Cancelar</button>
        </div>
      </div>
    {/if}

    <div class="admin-filter-row">
      <input type="search" bind:value={subjectQuery} placeholder="Buscar materia o variante…" aria-label="Buscar materia" autocomplete="off" />
    </div>
    {#if filteredAdminSubjects.length === 0}
      <p class="hint">No hay materias que coincidan con la búsqueda.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>Materia</th><th>Profesores</th><th>Cursos</th><th>Variantes</th><th>Acción</th></tr></thead>
          <tbody>
            {#each filteredAdminSubjects as subject}
              <tr>
                <td><strong>{subject.name}</strong></td>
                <td>{subject.professor_count}</td>
                <td>{subject.course_count}</td>
                <td>{subject.aliases && subject.aliases.length ? subject.aliases.join(', ') : '—'}</td>
                <td>
                  <button class="btn small" type="button" disabled={subjectBusy === 'merge'} on:click={() => beginMerge(subject)}>Mezclar…</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each filteredAdminSubjects as subject}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{subject.name}</strong>
              <span class="badge">{subject.professor_count} prof.</span>
            </div>
            <p class="admin-card-meta">{subject.course_count} cursos · {subject.aliases && subject.aliases.length ? `${subject.aliases.length} variantes` : 'Sin variantes'}</p>
            {#if subject.aliases && subject.aliases.length}
              <p class="admin-card-meta">{subject.aliases.join(', ')}</p>
            {/if}
            <button class="btn small admin-card-action" type="button" disabled={subjectBusy === 'merge'} on:click={() => beginMerge(subject)}>Mezclar esta materia…</button>
          </article>
        {/each}
      </div>
    {/if}
  {:else if tab === 'aulas'}
    <div class="aula-admin-head">
      <div>
        <h2>Reportes de aula pendientes</h2>
        <p class="hint">Reportes enviados por estudiantes para el semestre activo al momento de enviarse. Aprobar publica una ocupación manual; rechazar solo conserva el historial.</p>
      </div>
      <span class="badge">{aulaReports.length} pendientes</span>
    </div>
    {#if aulaReports.length === 0}
      <p class="hint">No hay reportes de aula pendientes.</p>
    {:else}
      {#each aulaReports as report (report.id)}
        {@const meta = aulaMetaFor(report.semester)}
        {@const edit = reportEdits[report.id]}
        {#if edit}
          <article class="admin-card aula-admin-card">
            <div class="admin-card-head">
              <strong>Reporte #{report.id} · {report.semester}</strong>
              <span class="admin-card-date">{fmtDateTime(report.created_at)}</span>
            </div>
            {#if report.overlap_warning}
              <p class="aula-warning"><Icon name="alert" size={14} /> {report.overlap_warning}</p>
            {/if}
            {#if report.note}
              <p class="admin-card-text"><strong>Motivo del usuario:</strong> {report.note}</p>
            {/if}
            <div class="aula-edit-grid">
              <label class="field">
                Aula
                <select value={edit.room} disabled={aulaBusy === `report-${report.id}`} on:change={(e) => updateReportEdit(report.id, { room: e.currentTarget.value })}>
                  {#each meta.rooms as room}
                    <option value={room}>{room}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                Día
                <select value={String(edit.day)} disabled={aulaBusy === `report-${report.id}`} on:change={(e) => updateReportEdit(report.id, { day: Number(e.currentTarget.value) })}>
                  {#each aulaDays(meta) as day}
                    <option value={String(day)}>{DAY_NAMES[day]}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                De
                <select value={String(edit.start_min)} disabled={aulaBusy === `report-${report.id}`} on:change={(e) => updateReportStart(report.id, report.semester, e.currentTarget.value)}>
                  {#each aulaHours(meta) as hour}
                    <option value={String(hour)}>{formatMinutes(hour)}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                A
                <select value={String(edit.end_min)} disabled={aulaBusy === `report-${report.id}`} on:change={(e) => updateReportEdit(report.id, { end_min: Number(e.currentTarget.value) })}>
                  {#each aulaEndHours(meta, Number(edit.start_min)) as hour}
                    <option value={String(hour)}>{formatMinutes(hour)}</option>
                  {/each}
                </select>
              </label>
            </div>
            <label class="field">
              Nota pública (opcional)
              <input type="text" maxlength="300" value={edit.note} placeholder="Se mostrará en el detalle del aula si la dejas escrita" disabled={aulaBusy === `report-${report.id}`} on:input={(e) => updateReportEdit(report.id, { note: e.currentTarget.value })} />
            </label>
            <div class="admin-btn-row">
              <button class="btn aqua small" type="button" disabled={aulaBusy === `report-${report.id}`} on:click={() => approveAulaReport(report)}>
                {aulaBusy === `report-${report.id}` ? 'Procesando...' : 'Aprobar y publicar'}
              </button>
              <button class="btn danger small" type="button" disabled={aulaBusy === `report-${report.id}`} on:click={() => rejectAulaReport(report)}>Rechazar</button>
            </div>
          </article>
        {/if}
      {/each}
    {/if}

    <h2>Crear ocupación manual</h2>
    <p class="hint">Agrega directamente un bloque ocupado sin esperar un reporte. Solo se permiten aulas, días y bloques válidos del semestre elegido.</p>
    {#if Object.keys(aulaMeta).length === 0}
      <p class="hint">Primero importa un horario de aulas.</p>
    {:else}
      {@const createMeta = aulaMetaFor(occForm.semester)}
      <article class="admin-card aula-admin-card">
        <div class="aula-edit-grid">
          <label class="field">
            Semestre
            <select value={occForm.semester} disabled={aulaBusy === 'occ-create'} on:change={(e) => changeOccSemester(e.currentTarget.value)}>
              {#each semesters as sem}
                <option value={sem.name}>{sem.name}{sem.is_active ? ' (activo)' : ''}</option>
              {/each}
            </select>
          </label>
          <label class="field">
            Aula
            <select value={occForm.room} disabled={aulaBusy === 'occ-create' || !createMeta.rooms.length} on:change={(e) => (occForm = { ...occForm, room: e.currentTarget.value })}>
              {#each createMeta.rooms as room}
                <option value={room}>{room}</option>
              {/each}
            </select>
          </label>
          <label class="field">
            Día
            <select value={String(occForm.day)} disabled={aulaBusy === 'occ-create'} on:change={(e) => (occForm = { ...occForm, day: Number(e.currentTarget.value) })}>
              {#each aulaDays(createMeta) as day}
                <option value={String(day)}>{DAY_NAMES[day]}</option>
              {/each}
            </select>
          </label>
          <label class="field">
            De
            <select value={String(occForm.start_min)} disabled={aulaBusy === 'occ-create'} on:change={(e) => updateOccFormStart(e.currentTarget.value)}>
              {#each aulaHours(createMeta) as hour}
                <option value={String(hour)}>{formatMinutes(hour)}</option>
              {/each}
            </select>
          </label>
          <label class="field">
            A
            <select value={String(occForm.end_min)} disabled={aulaBusy === 'occ-create'} on:change={(e) => (occForm = { ...occForm, end_min: Number(e.currentTarget.value) })}>
              {#each aulaEndHours(createMeta, Number(occForm.start_min)) as hour}
                <option value={String(hour)}>{formatMinutes(hour)}</option>
              {/each}
            </select>
          </label>
        </div>
        <label class="field">
          Nota pública (opcional)
          <input type="text" maxlength="300" value={occForm.note} placeholder="Ej. evento, examen, clase no publicada…" disabled={aulaBusy === 'occ-create'} on:input={(e) => (occForm = { ...occForm, note: e.currentTarget.value })} />
        </label>
        <div class="admin-btn-row">
          <button class="btn aqua small" type="button" disabled={aulaBusy === 'occ-create' || !createMeta.rooms.length} on:click={createAulaOccupancy}>
            {aulaBusy === 'occ-create' ? 'Creando...' : 'Agregar ocupación manual'}
          </button>
        </div>
      </article>
    {/if}

    <h2>Ocupaciones manuales publicadas</h2>
    <p class="hint">Ajustes que actualmente modifican la disponibilidad de aulas libres. Puedes editar aula, día, horario o nota, o eliminarlos.</p>
    {#if aulaOccupancies.length === 0}
      <p class="hint">Todavía no hay ocupaciones manuales.</p>
    {:else}
      {#each aulaOccupancies as occ (occ.id)}
        {@const meta = aulaMetaFor(occ.semester)}
        {@const edit = occEdits[occ.id]}
        {#if edit}
          <article class="admin-card aula-admin-card">
            <div class="admin-card-head">
              <strong>Aula {occ.room} · {occ.semester}</strong>
              <span class="badge">{occ.report_id ? `Reporte #${occ.report_id}` : 'Manual'}</span>
            </div>
            <p class="admin-card-meta">Actualizado {fmtDateTime(occ.updated_at)}</p>
            <div class="aula-edit-grid">
              <label class="field">
                Aula
                <select value={edit.room} disabled={aulaBusy === `occ-${occ.id}`} on:change={(e) => updateOccEdit(occ.id, { room: e.currentTarget.value })}>
                  {#each meta.rooms as room}
                    <option value={room}>{room}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                Día
                <select value={String(edit.day)} disabled={aulaBusy === `occ-${occ.id}`} on:change={(e) => updateOccEdit(occ.id, { day: Number(e.currentTarget.value) })}>
                  {#each aulaDays(meta) as day}
                    <option value={String(day)}>{DAY_NAMES[day]}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                De
                <select value={String(edit.start_min)} disabled={aulaBusy === `occ-${occ.id}`} on:change={(e) => updateOccEditStart(occ.id, occ.semester, e.currentTarget.value)}>
                  {#each aulaHours(meta) as hour}
                    <option value={String(hour)}>{formatMinutes(hour)}</option>
                  {/each}
                </select>
              </label>
              <label class="field">
                A
                <select value={String(edit.end_min)} disabled={aulaBusy === `occ-${occ.id}`} on:change={(e) => updateOccEdit(occ.id, { end_min: Number(e.currentTarget.value) })}>
                  {#each aulaEndHours(meta, Number(edit.start_min)) as hour}
                    <option value={String(hour)}>{formatMinutes(hour)}</option>
                  {/each}
                </select>
              </label>
            </div>
            <label class="field">
              Nota pública (opcional)
              <input type="text" maxlength="300" value={edit.note} placeholder="Sin nota: solo se mostrará como Ocupación reportada" disabled={aulaBusy === `occ-${occ.id}`} on:input={(e) => updateOccEdit(occ.id, { note: e.currentTarget.value })} />
            </label>
            <div class="admin-btn-row">
              <button class="btn aqua small" type="button" disabled={aulaBusy === `occ-${occ.id}`} on:click={() => saveAulaOccupancy(occ)}>
                {aulaBusy === `occ-${occ.id}` ? 'Guardando...' : 'Guardar cambios'}
              </button>
              <button class="btn danger small" type="button" disabled={aulaBusy === `occ-${occ.id}`} on:click={() => deleteAulaOccupancy(occ)}>Eliminar</button>
            </div>
          </article>
        {/if}
      {/each}
    {/if}

    {#if aulaHistory.length}
      <h2>Historial de reportes revisados</h2>
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>ID</th><th>Semestre</th><th>Aula / horario</th><th>Motivo</th><th>Estado</th><th>Revisado</th></tr></thead>
          <tbody>
            {#each aulaHistory as report}
              <tr>
                <td>#{report.id}</td>
                <td>{report.semester}</td>
                <td>{report.room} · {DAY_NAMES[report.day]} {formatTimeRange(report.start_min, report.end_min)}</td>
                <td>{report.note || '—'}</td>
                <td><span class="badge" class:ok={report.status === 'approved'} class:hidden={report.status === 'rejected'}>{report.status === 'approved' ? 'Aprobado' : 'Rechazado'}</span></td>
                <td>{fmtDateTime(report.reviewed_at)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each aulaHistory as report}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>Reporte #{report.id}</strong>
              <span class="badge" class:ok={report.status === 'approved'} class:hidden={report.status === 'rejected'}>{report.status === 'approved' ? 'Aprobado' : 'Rechazado'}</span>
            </div>
            <p class="admin-card-meta">{report.semester} · Aula {report.room} · {DAY_NAMES[report.day]} {formatTimeRange(report.start_min, report.end_min)}</p>
            {#if report.note}<p class="admin-card-text">{report.note}</p>{/if}
            <p class="admin-card-meta">Revisado {fmtDateTime(report.reviewed_at)}</p>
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
  {:else if tab === 'ejercicios'}
    <h2>Insertar ejercicio manualmente</h2>
    <p class="hint">Todos los campos son obligatorios. En Typst usa <code>dif x</code> para diferenciales (no <code>d x</code>). El ejercicio se guardará y el worker lo embebirá en segundo plano.</p>
    {#if createdExerciseId}
      <div class="lead-box" style="margin-bottom:12px">
        <strong>Último ejercicio creado:</strong> <code>{createdExerciseId}</code>
        <span class="badge ok">Guardado</span>
      </div>
    {/if}
    <form class="exercise-admin-form" on:submit|preventDefault={createExerciseManual} novalidate>
      <h3>Fuentes</h3>
      <label class="field" for="ex-extid">ID externo (opcional, para upsert por API)</label>
      <input id="ex-extid" type="text" bind:value={exerciseForm.external_id} autocapitalize="none" spellcheck="false" placeholder="opcional" />

      <h3>Identificación</h3>
      <div class="exercise-admin-grid">
        <div>
          <label class="field" for="ex-numero">Número de ejercicio *</label>
          <input id="ex-numero" type="text" required bind:value={exerciseForm.identification.numero_ejercicio} placeholder="384 o 21(A)" />
        </div>
        <div>
          <label class="field" for="ex-seccion">Sección *</label>
          <input id="ex-seccion" type="text" required bind:value={exerciseForm.identification.seccion} placeholder="6.9" />
        </div>
        <div>
          <label class="field" for="ex-capitulo">Capítulo *</label>
          <input id="ex-capitulo" type="text" required bind:value={exerciseForm.identification.capitulo} placeholder="6" />
        </div>
        <div>
          <label class="field" for="ex-tipo-ejercicio">Tipo de ejercicio *</label>
          <select id="ex-tipo-ejercicio" required bind:value={exerciseForm.identification.tipo_ejercicio}>
            <option value="regular">Regular</option>
            <option value="adicional">Adicional</option>
            <option value="repaso">Repaso</option>
          </select>
        </div>
      </div>

      <h3>Figuras (opcional)</h3>
      <p class="hint">Hasta 8 figuras. Sube JPEG, PNG o WebP; se optimizan automáticamente. Puedes insertar una figura en el enunciado con <code>&#123;&#123;figura:fig-1&#125;&#125;</code>.</p>
      <label class="field" for="ex-figures">Subir figuras</label>
      <input id="ex-figures" type="file" accept="image/png,image/jpeg,image/webp" multiple on:change={onExerciseFormFigures} disabled={exerciseFigureBusy} />
      {#if exerciseFigureBusy}<p class="hint">Optimizando y subiendo figuras...</p>{/if}
      {#if (exerciseForm.figures || []).length}
        <div class="admin-card-buttons" style="flex-direction:column;align-items:stretch;gap:8px;margin-top:8px">
          {#each exerciseForm.figures as fig (fig.id)}
            <div class="lead-box" style="align-items:flex-start;gap:10px;flex-wrap:wrap">
              {#if fig.url}<img src={fig.url} alt={fig.alt} style="max-width:140px;max-height:100px;border-radius:6px" />{/if}
              <div class="exercise-admin-grid" style="flex:1;min-width:220px">
                <div>
                  <label class="field">ID local *</label>
                  <input type="text" bind:value={fig.id} />
                </div>
                <div>
                  <label class="field">Texto alternativo *</label>
                  <input type="text" bind:value={fig.alt} />
                </div>
                <div>
                  <label class="field">Leyenda</label>
                  <input type="text" bind:value={fig.leyenda} />
                </div>
              </div>
              <button class="btn small" type="button" on:click={() => removeExerciseFormFigure(fig.id)}>Quitar</button>
            </div>
          {/each}
        </div>
      {/if}

      <label class="field" for="ex-typst">Fuente Typst *</label>
      <textarea id="ex-typst" rows="8" required bind:value={exerciseForm.typst} spellcheck="false" placeholder="Resuelve $x^2 - 9 = 0$."></textarea>
      <label class="field" for="ex-katex">Fuente KaTeX *</label>
      <textarea id="ex-katex" rows="8" required bind:value={exerciseForm.katex} spellcheck="false" placeholder="Resuelve \(x^2 - 9 = 0\)."></textarea>
      <label class="field" for="ex-summary">Resumen para búsqueda *</label>
      <textarea id="ex-summary" rows="3" required maxlength="4000" bind:value={exerciseForm.summary} placeholder="Problema de álgebra sobre ecuaciones cuadráticas: ..."></textarea>

      <h3>Metadata pedagógica</h3>
      <div class="exercise-admin-grid">
        <div>
          <label class="field" for="ex-dominio">Dominio *</label>
          <input id="ex-dominio" type="text" required bind:value={exerciseForm.pedagogical.dominio} placeholder="Álgebra" />
        </div>
        <div>
          <label class="field" for="ex-tema">Tema *</label>
          <input id="ex-tema" type="text" required bind:value={exerciseForm.pedagogical.tema} placeholder="Ecuaciones cuadráticas" />
        </div>
        <div>
          <label class="field" for="ex-subtema">Subtema *</label>
          <input id="ex-subtema" type="text" required bind:value={exerciseForm.pedagogical.subtema} placeholder="Factorización" />
        </div>
        <div>
          <label class="field" for="ex-nivel">Nivel *</label>
          <select id="ex-nivel" required bind:value={exerciseForm.pedagogical.nivel}>
            <option value="introductorio">Introductorio</option>
            <option value="intermedio">Intermedio</option>
            <option value="avanzado">Avanzado</option>
          </select>
        </div>
        <div>
          <label class="field" for="ex-tipo">Tipo *</label>
          <select id="ex-tipo" required bind:value={exerciseForm.pedagogical.tipo}>
            <option value="cálculo">Cálculo</option>
            <option value="demostración">Demostración</option>
            <option value="problema verbal">Problema verbal</option>
            <option value="conceptual">Conceptual</option>
          </select>
        </div>
        <div>
          <label class="field" for="ex-origlang">Idioma original *</label>
          <input id="ex-origlang" type="text" required bind:value={exerciseForm.metadata.original_language} placeholder="es o en" autocapitalize="none" spellcheck="false" />
        </div>
      </div>
      <label class="field" for="ex-comp">Competencias * (separadas por coma o salto de línea)</label>
      <input id="ex-comp" type="text" required bind:value={exerciseForm.pedagogical.competencias} placeholder="resolver ecuaciones cuadráticas, factorizar" />
      <label class="field" for="ex-prereq">Prerrequisitos * (separados por coma o salto de línea)</label>
      <input id="ex-prereq" type="text" required bind:value={exerciseForm.pedagogical.prerequisitos} placeholder="factorización, productos notables" />
      <label class="field" for="ex-palabras">Palabras clave * (separadas por coma o salto de línea)</label>
      <input id="ex-palabras" type="text" required bind:value={exerciseForm.pedagogical.palabras_clave} placeholder="ecuación cuadrática, raíces" />
      <label class="field" for="ex-sinonimos">Sinónimos * (separados por coma o salto de línea)</label>
      <input id="ex-sinonimos" type="text" required bind:value={exerciseForm.pedagogical.sinonimos} placeholder="ecuación de segundo grado" />

      <h3>Procedencia y licencia</h3>
      <div class="exercise-admin-grid">
        <div>
          <label class="field" for="ex-authors">Autores *</label>
          <input id="ex-authors" type="text" required bind:value={exerciseForm.metadata.authors} />
        </div>
        <div>
          <label class="field" for="ex-title">Obra / título *</label>
          <input id="ex-title" type="text" required bind:value={exerciseForm.metadata.title} />
        </div>
        <div>
          <label class="field" for="ex-edition">Edición *</label>
          <input id="ex-edition" type="text" required bind:value={exerciseForm.metadata.edition} />
        </div>
        <div>
          <label class="field" for="ex-publisher">Editorial / institución *</label>
          <input id="ex-publisher" type="text" required bind:value={exerciseForm.metadata.publisher} />
        </div>
        <div>
          <label class="field" for="ex-year">Año *</label>
          <input id="ex-year" type="number" min="1" max="3000" required bind:value={exerciseForm.metadata.year} />
        </div>
        <div>
          <label class="field" for="ex-locator">Localizador *</label>
          <input id="ex-locator" type="text" required bind:value={exerciseForm.metadata.locator} placeholder="§2.5, ejercicio 8" />
        </div>
        <div>
          <label class="field" for="ex-url">URL de la fuente *</label>
          <input id="ex-url" type="url" required bind:value={exerciseForm.metadata.url} placeholder="https://..." autocapitalize="none" spellcheck="false" />
        </div>
        <div>
          <label class="field" for="ex-license">Licencia *</label>
          <input id="ex-license" type="text" required bind:value={exerciseForm.metadata.license} placeholder="CC BY 4.0" />
        </div>
        <div>
          <label class="field" for="ex-license-url">URL de la licencia *</label>
          <input id="ex-license-url" type="url" required bind:value={exerciseForm.metadata.license_url} placeholder="https://creativecommons.org/..." autocapitalize="none" spellcheck="false" />
        </div>
        <div>
          <label class="field" for="ex-attribution">Atribución *</label>
          <input id="ex-attribution" type="text" required bind:value={exerciseForm.metadata.attribution} />
        </div>
      </div>
      <div class="admin-btn-row">
        <button class="btn aqua" type="submit" disabled={exerciseBusy}>{exerciseBusy ? 'Guardando...' : 'Crear ejercicio'}</button>
      </div>
    </form>

    <hr style="margin:28px 0;border:0;border-top:1px solid rgba(35,23,28,.2)" />
    <h2>Relaciones manuales y figuras de ejercicios existentes</h2>
    <p class="hint">Busca un ejercicio, revisa sus referencias automáticas y agrega o quita referencias manuales y figuras.</p>
    <form class="admin-search-row" style="display:flex;gap:8px;margin-bottom:10px" on:submit|preventDefault={searchAdminExercises}>
      <input type="search" bind:value={adminExerciseQuery} placeholder="Buscar ejercicio por texto..." style="flex:1" />
      <button class="btn aqua small" type="submit" disabled={adminExerciseSearchBusy}>
        {adminExerciseSearchBusy ? 'Buscando...' : 'Buscar ejercicio'}
      </button>
    </form>
    {#if adminExerciseResults.length}
      <div class="admin-card-buttons" style="flex-direction:column;align-items:stretch;gap:6px;margin-bottom:14px">
        {#each adminExerciseResults as ex (ex.id)}
          <div class="lead-box" style="gap:10px;align-items:center">
            <div style="flex:1;min-width:0">
              <strong>{ex.metadatos?.titulo}</strong> · {ex.metadatos?.ubicacion}
              <div class="hint"><code>{ex.id}</code></div>
            </div>
            <button class="btn small" type="button" on:click={() => selectAdminExercise(ex.id)}>Seleccionar</button>
          </div>
        {/each}
      </div>
    {/if}

    {#if adminExerciseSelected}
      <div class="lead-box" style="flex-direction:column;align-items:stretch;gap:8px">
        <div>
          <strong>{adminExerciseSelected.metadatos?.titulo}</strong> · {adminExerciseSelected.metadatos?.ubicacion}
          <div class="hint"><code>{adminExerciseSelected.id}</code></div>
        </div>
        <pre style="white-space:pre-wrap;overflow-wrap:anywhere;margin:0;font-size:.8rem;background:rgba(255,255,255,.5);padding:10px;border-radius:8px">{adminExerciseSelected.katex}</pre>

        <h4>Figuras del ejercicio</h4>
        {#if (adminExerciseSelected.figuras || []).length === 0}
          <p class="hint">Sin figuras.</p>
        {:else}
          <div class="admin-card-buttons" style="flex-direction:column;align-items:stretch;gap:6px">
            {#each adminExerciseSelected.figuras as fig (fig.id)}
              <div class="lead-box" style="gap:10px;align-items:center">
                <img src={fig.url} alt={fig.alt} style="max-width:90px;max-height:70px;border-radius:6px" />
                <div style="flex:1;min-width:0">
                  <strong>{fig.id}</strong> · {fig.alt}
                  {#if fig.leyenda}<div class="hint">{fig.leyenda}</div>{/if}
                </div>
                <button class="btn small" type="button" on:click={() => removeAdminFigure(fig.id)}>Quitar</button>
              </div>
            {/each}
          </div>
        {/if}
        <div class="exercise-admin-grid">
          <div>
            <label class="field" for="admin-fig-file">Subir imagen</label>
            <input id="admin-fig-file" type="file" accept="image/png,image/jpeg,image/webp" bind:this={adminFigureFileEl} on:change={(e) => (adminFigureFile = e.currentTarget.files?.[0] || null)} />
          </div>
          <div>
            <label class="field" for="admin-fig-id">ID local (opcional)</label>
            <input id="admin-fig-id" type="text" bind:value={adminFigureForm.id} placeholder="fig-1" />
          </div>
          <div>
            <label class="field" for="admin-fig-alt">Texto alternativo</label>
            <input id="admin-fig-alt" type="text" bind:value={adminFigureForm.alt} />
          </div>
          <div>
            <label class="field" for="admin-fig-caption">Leyenda</label>
            <input id="admin-fig-caption" type="text" bind:value={adminFigureForm.leyenda} />
          </div>
        </div>
        <div>
          <button class="btn aqua small" type="button" disabled={adminFigureUploadBusy} on:click={addAdminFigure}>
            {adminFigureUploadBusy ? 'Subiendo...' : 'Subir y agregar figura'}
          </button>
        </div>

        <h4>Referencias (automáticas y manuales)</h4>
        {#if adminExerciseRelations.length === 0}
          <p class="hint">Sin referencias.</p>
        {:else}
          <div class="admin-card-buttons" style="flex-direction:column;align-items:stretch;gap:6px">
            {#each adminExerciseRelations as rel (rel.id)}
              <div class="lead-box" style="gap:10px;align-items:center">
                <span class="badge">{rel.origen}</span>
                <div style="flex:1;min-width:0">
                  {#if rel.texto}<code>{rel.texto}</code>{:else}<em>Sin texto inline</em>{/if}
                  → {rel.destino_titulo || 'sin resolver'}
                  {#if rel.destino_seccion} · §{rel.destino_seccion}{/if}
                  {#if rel.destino_numero_ejercicio} · ej. {rel.destino_numero_ejercicio}{/if}
                </div>
                {#if rel.origen === 'manual'}
                  <button class="btn small" type="button" on:click={() => deleteManualRelation(rel.id)}>Quitar</button>
                {/if}
              </div>
            {/each}
          </div>
        {/if}

        <h4>Agregar relación manual</h4>
        <div class="exercise-admin-grid">
          <div>
            <label class="field" for="admin-rel-target">Buscar ejercicio destino</label>
            <div style="display:flex;gap:6px">
              <input id="admin-rel-target" type="text" bind:value={adminTargetQuery} placeholder="Texto del ejercicio destino..." style="flex:1" />
              <button class="btn small" type="button" disabled={adminTargetBusy} on:click={searchAdminTargets}>Buscar</button>
            </div>
          </div>
          <div>
            <label class="field" for="admin-rel-texto">Texto exacto a enlazar (opcional)</label>
            <input id="admin-rel-texto" type="text" bind:value={adminRelationForm.texto} placeholder="ejercicio anterior" />
          </div>
          <div>
            <label class="field" for="admin-rel-occ">Ocurrencia</label>
            <input id="admin-rel-occ" type="number" min="1" bind:value={adminRelationForm.ocurrencia} />
          </div>
        </div>
        {#if adminTargetResults.length}
          <div class="admin-card-buttons" style="flex-direction:column;align-items:stretch;gap:4px">
            {#each adminTargetResults as target (target.id)}
              <button class="btn small" type="button" on:click={() => chooseAdminTarget(target)}>
                {target.metadatos?.titulo} · {target.metadatos?.ubicacion} ({target.id})
              </button>
            {/each}
          </div>
        {/if}
        {#if adminRelationForm.destino_id}
          <p class="hint">Destino: <strong>{adminRelationForm.destino_label}</strong></p>
        {/if}
        <div>
          <button class="btn aqua small" type="button" disabled={adminRelationBusy} on:click={addManualRelation}>
            {adminRelationBusy ? 'Agregando...' : 'Agregar relación manual'}
          </button>
        </div>
      </div>
    {/if}
  {:else if tab === 'tokens'}
    <h2>Tokens de API</h2>
    <p class="hint">Los tokens permiten enviar ejercicios por <code>POST /api/ejercicios</code> con <code>Authorization: Bearer ...</code>. Se muestran en claro una sola vez al crearlos.</p>
    <form class="token-create-form" on:submit|preventDefault={createApiToken} novalidate>
      <div class="exercise-admin-grid">
        <div>
          <label class="field" for="token-name">Nombre *</label>
          <input id="token-name" type="text" required bind:value={tokenForm.name} placeholder="pusher" />
        </div>
        <div>
          <label class="field" for="token-scopes">Scopes *</label>
          <input id="token-scopes" type="text" required bind:value={tokenForm.scopes} placeholder="exercises:write" autocapitalize="none" spellcheck="false" />
        </div>
      </div>
      <div class="admin-btn-row">
        <button class="btn aqua" type="submit" disabled={tokenBusy}>{tokenBusy ? 'Generando...' : 'Generar token'}</button>
      </div>
    </form>

    {#if createdToken}
      <div class="token-reveal">
        <strong>Token creado — cópialo ahora:</strong>
        <code class="token-value">{createdToken}</code>
        <button class="btn small" type="button" on:click={copyCreatedToken}><Icon name="copy" size={14} /> Copiar token</button>
      </div>
    {/if}

    <h3>Tokens existentes</h3>
    {#if apiTokens.length === 0}
      <p class="hint">Aún no hay tokens creados.</p>
    {:else}
      <div class="table-scroll desktop-table">
        <table class="admin-table">
          <thead><tr><th>ID</th><th>Nombre</th><th>Scopes</th><th>Creado</th><th>Último uso</th><th>Estado</th><th></th></tr></thead>
          <tbody>
            {#each apiTokens as tok}
              <tr>
                <td>{tok.id}</td>
                <td><strong>{tok.name}</strong></td>
                <td>{tok.scopes}</td>
                <td>{fmtDateTime(tok.created_at)}</td>
                <td>{tok.last_used_at ? fmtDateTime(tok.last_used_at) : '—'}</td>
                <td>{#if tok.revoked_at}<span class="badge">Revocado</span>{:else}<span class="badge ok">Activo</span>{/if}</td>
                <td>
                  {#if !tok.revoked_at}
                    <button class="btn small danger" type="button" disabled={revokingTokenId === tok.id} on:click={() => revokeApiToken(tok)}>
                      {revokingTokenId === tok.id ? 'Revocando...' : 'Revocar'}
                    </button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="mobile-cards">
        {#each apiTokens as tok}
          <article class="admin-card">
            <div class="admin-card-head">
              <strong>{tok.name}</strong>
              {#if tok.revoked_at}<span class="badge">Revocado</span>{:else}<span class="badge ok">Activo</span>{/if}
            </div>
            <p class="admin-card-meta">#{tok.id} · {tok.scopes} · creado {fmtDateTime(tok.created_at)}{#if tok.last_used_at} · último uso {fmtDateTime(tok.last_used_at)}{/if}</p>
            {#if !tok.revoked_at}
              <button class="btn small danger" type="button" disabled={revokingTokenId === tok.id} on:click={() => revokeApiToken(tok)}>
                {revokingTokenId === tok.id ? 'Revocando...' : 'Revocar token'}
              </button>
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

  .subject-merge-box { margin-top: 12px; }
  .subject-merge-box select { width: 100%; min-height: 42px; }
  .admin-filter-row input[type="search"] { flex: 1 1 220px; max-width: 360px; min-height: 42px; }

  .aula-admin-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
  }
  .aula-admin-head .badge { flex: 0 0 auto; margin-top: 6px; }
  .aula-admin-card { margin-bottom: 12px; }
  .aula-edit-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
    gap: 8px;
    margin-bottom: 4px;
  }
  .aula-edit-grid .field { margin: 6px 0 4px; font-size: 0.76rem; }
  .aula-edit-grid select,
  .aula-admin-card input[type="text"] {
    width: 100%;
    min-height: 40px;
    padding: 7px 9px;
    font-size: 0.86rem;
  }
  .aula-edit-grid select { padding-right: 28px; }
  .aula-warning {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    margin: 0 0 8px;
    padding: 7px 9px;
    border-radius: 9px;
    background: #fff0a9;
    border: 1px solid #8a6d1d;
    color: #3a2b0b;
    font-size: 0.78rem;
    line-height: 1.35;
  }
  .aula-warning :global(.icon) { margin-top: 1px; flex: 0 0 auto; }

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

  .exercise-admin-form h3,
  .token-create-form h3 { margin: 18px 0 4px; font-size: 0.88rem; letter-spacing: 0.01em; }
  .exercise-admin-form textarea {
    width: 100%;
    min-height: 110px;
    padding: 10px 12px;
    border: 1.5px solid #2a1820;
    border-radius: 10px;
    background-color: #fff8f4;
    color: #2a1820;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 0.84rem;
    line-height: 1.45;
    resize: vertical;
  }
  .exercise-admin-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    gap: 4px 12px;
  }
  .exercise-admin-grid .field { margin: 6px 0 2px; }
  .token-reveal {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    margin: 14px 0;
    padding: 12px 14px;
    border: 1.5px solid rgba(90, 16, 56, 0.4);
    border-radius: 12px;
    background: rgba(255, 225, 239, 0.5);
    color: #3b242c;
    font-size: 0.84rem;
  }
  .token-value {
    display: block;
    width: 100%;
    padding: 9px 10px;
    border: 1px solid rgba(35, 23, 28, 0.3);
    border-radius: 8px;
    background: #fff;
    color: #23171c;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 0.78rem;
    overflow-wrap: anywhere;
    user-select: all;
  }
</style>
