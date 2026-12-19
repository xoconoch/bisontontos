<script>
  import { preventDefault } from 'svelte/legacy';

  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { api, fmtAvg, fmtDate } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import PullToRefresh from '$lib/PullToRefresh.svelte';
  import ReviewSheet from '$lib/ReviewSheet.svelte';
  import Turnstile from '$lib/Turnstile.svelte';
  import { haptic, toast } from '$lib/ui.svelte.js';

  let slug = '';
  let professor = $state(null);
  let reviews = $state([]);
  let loading = $state(true);
  let error = $state('');

  let reviewOpen = $state(false);
  let reportTarget = $state(null);
  let reportReason = $state('Ofensivo o insultante');
  let reportDetails = $state('');
  let reportError = $state('');
  let reportToken = $state('');
  let reportKey = $state(0);
  let reporting = $state(false);
  let expanded = $state({});
  let shareFallbackOpen = $state(false);
  let shareUrl = $state('');
  let shareInputEl = $state(null);

  async function load(silent = false) {
    if (!silent && !professor) loading = true;
    if (!silent) error = '';
    try {
      const [prof, data] = await Promise.all([
        api(`/profesores/${slug}`),
        api(`/profesores/${slug}/resenas`)
      ]);
      professor = prof;
      reviews = data.elementos || [];
      error = '';
    } catch (e) {
      if (!professor) error = e.message || 'No se pudo cargar el perfil';
      else toast(e.message || 'No se pudo actualizar el perfil', { type: 'error' });
    } finally {
      loading = false;
    }
  }

  async function refreshProfile() {
    try {
      await load(true);
      if (professor) toast('Perfil actualizado', { type: 'success', duration: 2200 });
    } catch {
      // load ya notifica el error.
    }
  }

  onMount(() => {
    slug = $page.params.slug;
    load();
  });

  async function shareProfile() {
    if (!professor || typeof window === 'undefined') return;
    const url = window.location.href;
    const title = `${professor.nombre} | Bisontontos`;
    if (navigator.share) {
      try {
        await navigator.share({ title, text: `Reseñas de ${professor.nombre} en Bisontontos`, url });
        return;
      } catch (e) {
        if (e && e.name === 'AbortError') return;
      }
    }
    const copied = await copyText(url);
    if (copied) {
      haptic(8);
      toast('Enlace copiado al portapapeles', { type: 'success', duration: 2600 });
    } else {
      shareUrl = url;
      shareFallbackOpen = true;
    }
  }

  async function copyText(text) {
    let copied = false;
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
        copied = true;
      }
    } catch {
      copied = false;
    }
    if (!copied) {
      try {
        const area = document.createElement('textarea');
        area.value = text;
        area.setAttribute('readonly', '');
        area.style.position = 'fixed';
        area.style.top = '0';
        area.style.left = '0';
        area.style.opacity = '0';
        document.body.appendChild(area);
        area.focus();
        area.select();
        area.setSelectionRange(0, text.length);
        copied = document.execCommand('copy');
        document.body.removeChild(area);
      } catch {
        copied = false;
      }
    }
    return copied;
  }

  async function retryCopyShare() {
    const copied = await copyText(shareUrl);
    if (copied) {
      shareFallbackOpen = false;
      haptic(8);
      toast('Enlace copiado al portapapeles', { type: 'success', duration: 2600 });
    } else {
      toast('Mantén presionado el enlace y elige Copiar', { type: 'info', duration: 3200 });
    }
  }

  function selectShareInput() {
    try {
      shareInputEl && shareInputEl.select();
      shareInputEl && shareInputEl.setSelectionRange(0, shareUrl.length);
    } catch {
      // Selección manual disponible.
    }
  }

  function openReport(review) {
    reportTarget = review;
    reportReason = 'Ofensivo o insultante';
    reportDetails = '';
    reportError = '';
    reportToken = '';
    reportKey += 1;
  }

  function closeReport() {
    if (reporting) return;
    reportTarget = null;
  }

  async function sendReport() {
    if (!reportTarget || reporting) return;
    reportError = '';
    reporting = true;
    try {
      await api(`/resenas/${reportTarget.id}/reportes`, {
        method: 'POST',
        body: { motivo: reportReason, detalles: reportDetails, token_turnstile: reportToken }
      });
      reportTarget = null;
      haptic(8);
      toast('Reporte enviado. El equipo lo revisará.', { type: 'success', duration: 3200 });
    } catch (e) {
      reportError = e.message || 'No se pudo enviar el reporte';
    } finally {
      reporting = false;
      reportToken = '';
      reportKey += 1;
    }
  }

  async function onReviewPublished() {
    reviewOpen = false;
    expanded = {};
    await load(true);
  }

  let avg = $derived(professor ? fmtAvg(professor.promedio) : '');

  function cleanTags(tags) {
    if (!Array.isArray(tags)) return [];
    return tags
      .map((t) => String(t).trim())
      .filter((t) => t && !/^[-–—_.\s]+$/.test(t));
  }

  function isLongReview(text) {
    if (!text) return false;
    return text.length > 360 || (text.match(/\n/g) || []).length >= 5;
  }

  function toggleExpanded(id) {
    expanded = { ...expanded, [id]: !expanded[id] };
  }

  const DAY_SHORT = { 1: 'Lun', 2: 'Mar', 3: 'Mié', 4: 'Jue', 5: 'Vie', 6: 'Sáb', 7: 'Dom' };
  const DAY_TOKENS = {
    L: 1, LU: 1, LUN: 1, LUNES: 1,
    M: 2, MA: 2, MAR: 2, MARTES: 2,
    MI: 3, MIE: 3, MIERCOLES: 3,
    J: 4, JU: 4, JUE: 4, JUEVES: 4,
    V: 5, VI: 5, VIE: 5, VIERNES: 5,
    S: 6, SA: 6, SAB: 6, SABADO: 6,
    D: 7, DO: 7, DOM: 7, DOMINGO: 7
  };
  const SORT_COLLATOR = new Intl.Collator('es-MX', { numeric: true, sensitivity: 'base' });

  function normalizeDayToken(token) {
    return String(token || '')
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toUpperCase()
      .replace(/[^A-Z]/g, '');
  }

  function parseDayToken(token) {
    const t = normalizeDayToken(token);
    if (!t) return null;
    if (/^[1-7]$/.test(t)) return Number(t);
    return DAY_TOKENS[t] || null;
  }

  function parseDays(freq) {
    const raw = String(freq || '').trim();
    if (!raw) return null;
    const range = raw.match(/^([A-Za-zÁÉÍÓÚáéíóú]+)\s*[-–]\s*([A-Za-zÁÉÍÓÚáéíóú]+)$/);
    if (range) {
      const start = parseDayToken(range[1]);
      const end = parseDayToken(range[2]);
      if (!start || !end) return null;
      const days = [];
      if (start <= end) {
        for (let d = start; d <= end; d++) days.push(d);
      } else {
        for (let d = start; d <= 7; d++) days.push(d);
        for (let d = 1; d <= end; d++) days.push(d);
      }
      return [...new Set(days)].sort((a, b) => a - b);
    }
    const tokens = raw.split(/[,\s/]+/).filter(Boolean);
    if (!tokens.length) return null;
    const days = [];
    for (const token of tokens) {
      const day = parseDayToken(token);
      if (!day) return null;
      days.push(day);
    }
    return [...new Set(days)].sort((a, b) => a - b);
  }

  function parseClock(text) {
    const m = String(text || '').trim().match(/^(\d{1,2}):(\d{2})$/);
    if (!m) return null;
    const h = Number(m[1]);
    const min = Number(m[2]);
    if (h > 23 || min > 59) return null;
    return h * 60 + min;
  }

  function parseSchedule(raw) {
    const text = String(raw || '').trim();
    if (!text) return null;
    const m = text.match(/^(\d{1,2}:\d{2})\s*[-–]\s*(\d{1,2}:\d{2})\s*(.*)$/);
    if (!m) return null;
    const start = parseClock(m[1]);
    const end = parseClock(m[2]);
    const days = parseDays(m[3]);
    if (start === null || end === null || end <= start || !days || !days.length) return null;
    return { start, end, days };
  }

  function formatClock(minutes) {
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`;
  }

  function formatDays(days) {
    const sorted = [...days].sort((a, b) => a - b);
    const runs = [];
    for (const d of sorted) {
      const last = runs[runs.length - 1];
      if (last && d === last[last.length - 1] + 1) last.push(d);
      else runs.push([d]);
    }
    return runs
      .map((run) =>
        run.length >= 3
          ? `${DAY_SHORT[run[0]]}–${DAY_SHORT[run[run.length - 1]]}`
          : run.map((d) => DAY_SHORT[d]).join(', ')
      )
      .join(', ');
  }

  function buildCourseBlocks(courses, subjects) {
    const bySubject = new Map();
    for (const c of courses || []) {
      const name = c.materia_canonica || c.materia || 'Sin materia';
      if (!bySubject.has(name)) bySubject.set(name, []);
      bySubject.get(name).push(c);
    }
    const names = [];
    for (const s of subjects || []) {
      if (bySubject.has(s.nombre) && !names.includes(s.nombre)) names.push(s.nombre);
    }
    for (const name of bySubject.keys()) {
      if (!names.includes(name)) names.push(name);
    }
    return names.map((name) => {
      const rows = bySubject.get(name);
      const slotMap = new Map();
      for (const c of rows) {
        const parsed = parseSchedule(c.horario);
        const label = parsed
          ? `${formatDays(parsed.days)} ${formatClock(parsed.start)}–${formatClock(parsed.end)}`
          : c.horario || 'Horario no disponible';
        const key = parsed ? `${parsed.days.join(',')}|${parsed.start}|${parsed.end}` : `raw|${label}`;
        if (!slotMap.has(key)) {
          slotMap.set(key, { key, label, parsed, groups: new Set(), modalities: new Set() });
        }
        const slot = slotMap.get(key);
        if (c.grupo) slot.groups.add(String(c.grupo));
        if (c.modalidad) slot.modalities.add(String(c.modalidad));
      }
      const modalities = [...new Set(rows.map((r) => r.modalidad).filter(Boolean))];
      const semesters = [...new Set(rows.map((r) => r.semestre).filter(Boolean))];
      const slots = [...slotMap.values()]
        .map((slot) => ({
          key: slot.key,
          label: slot.label,
          parsed: slot.parsed,
          groups: [...slot.groups].sort((a, b) => SORT_COLLATOR.compare(a, b)),
          modalities: [...slot.modalities].sort((a, b) => SORT_COLLATOR.compare(a, b))
        }))
        .sort((a, b) => {
          const aDay = a.parsed ? a.parsed.days[0] : 99;
          const bDay = b.parsed ? b.parsed.days[0] : 99;
          if (aDay !== bDay) return aDay - bDay;
          const aStart = a.parsed ? a.parsed.start : 9999;
          const bStart = b.parsed ? b.parsed.start : 9999;
          if (aStart !== bStart) return aStart - bStart;
          const aEnd = a.parsed ? a.parsed.end : 9999;
          const bEnd = b.parsed ? b.parsed.end : 9999;
          if (aEnd !== bEnd) return aEnd - bEnd;
          return SORT_COLLATOR.compare(a.label, b.label);
        });
      return {
        name,
        slots,
        modality: modalities.length === 1 ? modalities[0] : '',
        semester: semesters.length === 1 ? semesters[0] : semesters.join(', ')
      };
    });
  }

  let courseBlocks = $derived(professor ? buildCourseBlocks(professor.cursos || [], professor.materias || []) : []);
  let blockNames = $derived(new Set(courseBlocks.map((b) => b.name)));
  let courseSemesters = $derived([
    ...new Set((professor?.cursos || []).map((c) => c.semestre).filter(Boolean))
  ]);
  let sectionSemester = $derived(courseSemesters.length === 1 ? courseSemesters[0] : '');
  let reviewOnlySubjects = $derived(professor
    ? (professor.materias || []).filter((s) => !blockNames.has(s.nombre))
    : []);
</script>

<svelte:head><title>{professor ? professor.nombre + ' | Bisontontos' : 'Profesor | Bisontontos'}</title></svelte:head>

{#if loading && !professor}
  <div class="profile-skeleton" aria-busy="true" aria-label="Cargando perfil">
    <span class="skeleton sk-name"></span>
    <span class="skeleton sk-sub"></span>
    <span class="skeleton sk-block"></span>
    <span class="skeleton sk-block short"></span>
    <p class="sr-only">Cargando perfil...</p>
  </div>
{:else if error && !professor}
  <div class="error-box inline-error" role="alert">
    <span>{error}</span>
    <button class="btn dark small" type="button" onclick={() => load()}>Reintentar</button>
  </div>
  <p><a href="/">Volver al directorio</a></p>
{:else if professor}
  <PullToRefresh onRefresh={refreshProfile}>
    <div class="profile-page">
      <p class="back-link desktop-back"><a href="/">← Volver al directorio</a></p>

      <div class="prof-head">
        <div class="prof-title-block">
          <div class="prof-title-row">
            <h1>{professor.nombre}</h1>
            {#if professor.verificado}
              <span class="verified-mark" role="img" aria-label="Profesor verificado" title="Profesor verificado">
                <Icon name="check" size={15} strokeWidth={3} />
              </span>
            {/if}
          </div>
          <button class="share-btn" type="button" onclick={shareProfile} aria-label={`Compartir perfil de ${professor.nombre}`}>
            <Icon name="share" size={19} />
            <span>Compartir</span>
          </button>
        </div>
        <div class="prof-score" class:no-score={professor.promedio === null}>
          <b>{avg}{#if professor.promedio !== null}<small>/10</small>{/if}</b>
          <span class="prof-score-count">{professor.total_resenas} {professor.total_resenas === 1 ? 'reseña' : 'reseñas'}</span>
        </div>
      </div>

      {#if !professor.verificado}
        <div class="lead-box">
          Este profesor todavía no aparece en el PDF oficial de horarios. Puedes reseñarlo igual, pero su información puede estar incompleta o duplicada.
        </div>
      {/if}

      {#if (professor.materias && professor.materias.length) || courseBlocks.length}
        <section class="subjects-section">
          <div class="subjects-head">
            <h2>Materias y horarios</h2>
            {#if sectionSemester}<span class="section-semester">{sectionSemester}</span>{/if}
          </div>

          {#if courseBlocks.length}
            <div class="subject-blocks">
              {#each courseBlocks as block (block.name)}
                <article class="subject-block">
                  <header class="subject-block-head">
                    <h3>{block.name}</h3>
                    {#if block.modality}<span class="modality-badge">{block.modality}</span>{/if}
                    {#if block.semester && block.semester !== sectionSemester}
                      <span class="modality-badge">{block.semester}</span>
                    {/if}
                  </header>
                  <ul class="slot-list">
                    {#each block.slots as slot (slot.key)}
                      <li class="slot-row">
                        <span class="slot-time">{slot.label}</span>
                        <span class="slot-groups">
                          {#each slot.groups as group (group)}
                            <span class="group-pill">{group}</span>
                          {/each}
                          {#if !block.modality}
                            {#each slot.modalities as modality (modality)}
                              <span class="modality-badge">{modality}</span>
                            {/each}
                          {/if}
                        </span>
                      </li>
                    {/each}
                  </ul>
                </article>
              {/each}
            </div>
          {:else}
            <p class="hint">No hay grupos oficiales registrados en el semestre activo.</p>
          {/if}

          {#if reviewOnlySubjects.length}
            <div class="review-only">
              <span class="review-only-label">También en reseñas</span>
              <div class="review-only-chips">
                {#each reviewOnlySubjects as s (s.id_materia || s.nombre)}
                  <span class="tag">{s.nombre}</span>
                {/each}
              </div>
            </div>
          {/if}
        </section>
      {:else}
        <h2>Materias</h2>
        <p class="hint">Todavía no hay materias asociadas a este profesor.</p>
      {/if}

      <div class="profile-cta">
        <button class="btn cta-review" type="button" onclick={() => (reviewOpen = true)}>
          <Icon name="edit" size={19} />
          Escribir reseña
        </button>
      </div>

      <h2 id="resenas">Reseñas ({reviews.length})</h2>
      {#if reviews.length === 0}
        <div class="lead-box empty-reviews">
          <strong>Todavía no hay reseñas de este profesor.</strong>
          <p>Sé la primera persona en escribir una.</p>
        </div>
      {/if}

      {#if reviews.length > 0}
        <div class="reviews-list">
          {#each reviews as r (r.id)}
        {@const tags = cleanTags(r.etiquetas)}
        {@const long = isLongReview(r.comentario)}
        {@const isExpanded = Boolean(expanded[r.id])}
        <article class="review">
          <div class="review-head">
            <strong>{r.alias || 'Anónimo'}</strong>
            <span>{fmtDate(r.creado_en)}</span>
            {#if r.origen === 'misprofesores'}
              <span>Importada de MisProfesores</span>
            {/if}
            {#if r.estado === 'hidden'}
              <span class="badge hidden">Oculta</span>
            {/if}
          </div>

          <div class="review-meta">
            {#if r.calificacion !== null}<span>Calidad {r.calificacion}/10</span>{/if}
            {#if r.dificultad !== null}<span>Dificultad {r.dificultad}/5</span>{/if}
            {#if r.volveria_a_tomar !== null}
              <span>{r.volveria_a_tomar ? 'Sí lo recomienda' : 'No lo recomienda'}</span>
            {/if}
            {#if r.materia_canonica}<span>{r.materia_canonica}</span>{/if}
            {#if r.periodo}<span>{r.periodo}</span>{/if}
          </div>

          <p class="body review-body" class:collapsed={long && !isExpanded} id={`review-body-${r.id}`}>{r.comentario}</p>
          {#if long}
            <button
              class="link-btn read-more"
              type="button"
              aria-expanded={isExpanded}
              aria-controls={`review-body-${r.id}`}
              onclick={() => toggleExpanded(r.id)}
            >
              {isExpanded ? 'Leer menos' : 'Leer más'}
              <Icon name="chevron-down" size={15} />
            </button>
          {/if}

          {#if tags.length}
            <div class="review-tags">{#each tags as t}<span>#{t}</span>{/each}</div>
          {/if}

          <div class="review-actions">
            {#if r.origen === 'misprofesores' && r.url_origen}
              <a href={r.url_origen} target="_blank" rel="noopener noreferrer">Ver reseña original</a>
            {/if}
            <button class="link-btn report-btn" type="button" onclick={() => openReport(r)}>
              <Icon name="flag" size={15} />
              Reportar
            </button>
          </div>
        </article>
          {/each}
        </div>
      {/if}
    </div>
  </PullToRefresh>

  <ReviewSheet open={reviewOpen} {professor} on:published={onReviewPublished} on:close={() => (reviewOpen = false)} />

  <Sheet open={Boolean(reportTarget)} title="Reportar reseña" on:close={closeReport} beforeClose={() => !reporting}>
    {#if reportTarget}
      <form class="report-form" onsubmit={preventDefault(sendReport)}>
        <p class="report-context">
          Reseña de <strong>{reportTarget.alias || 'Anónimo'}</strong> · {fmtDate(reportTarget.creado_en)}
        </p>
        <label class="field" for="report-reason">Motivo</label>
        <select id="report-reason" bind:value={reportReason}>
          <option>Ofensivo o insultante</option>
          <option>Datos personales o acoso</option>
          <option>Spam o publicidad</option>
          <option>Contenido falso</option>
          <option>Otro</option>
        </select>
        <label class="field" for="report-details">Detalles (opcional)</label>
        <textarea id="report-details" bind:value={reportDetails} maxlength="500" rows="3" placeholder="Cuéntanos qué problema tiene esta reseña."></textarea>
        {#key reportKey}
          <Turnstile onToken={(t) => (reportToken = t)} />
        {/key}
        {#if reportError}<div class="error-box" role="alert">{reportError}</div>{/if}
        <div class="report-actions">
          <button class="btn dark" type="button" disabled={reporting} onclick={closeReport}>Cancelar</button>
          <button class="btn" type="submit" disabled={reporting}>{reporting ? 'Enviando…' : 'Enviar reporte'}</button>
        </div>
      </form>
    {/if}
  </Sheet>

  <Sheet open={shareFallbackOpen} title="Compartir perfil" on:close={() => (shareFallbackOpen = false)}>
    <p class="share-lead">Copia este enlace para compartir el perfil de <strong>{professor.nombre}</strong>:</p>
    <input
      class="share-url-input"
      type="text"
      readonly
      value={shareUrl}
      bind:this={shareInputEl}
      onfocus={selectShareInput}
      onclick={selectShareInput}
      aria-label="Enlace del perfil"
    />
    <p class="hint">Mantén presionado el enlace para copiarlo manualmente si el botón no funciona.</p>
    <div class="report-actions">
      <button class="btn dark" type="button" onclick={() => (shareFallbackOpen = false)}>Cerrar</button>
      <button class="btn" type="button" onclick={retryCopyShare}>Copiar enlace</button>
    </div>
  </Sheet>
{/if}

<style>
  .profile-page {
    padding-bottom: 4px;
  }

  .desktop-back { display: none; }

  .prof-title-block { min-width: 0; }

  .prof-title-row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin-bottom: 8px;
  }

  .prof-title-row h1 {
    flex: 1 1 auto;
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .prof-title-row .verified-mark {
    margin-top: 4px;
  }

  .share-btn {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    min-height: 44px;
    padding: 0 11px;
    border-radius: 11px;
    border: 1.5px solid #3b242c;
    background: rgba(255, 255, 255, 0.5);
    color: #2a1b20;
    font-family: var(--font-base);
    font-size: 0.8rem;
    font-weight: 700;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
  }
  .share-btn:active { transform: scale(0.97); background: rgba(255, 255, 255, 0.75); }

  .subjects-section {
    margin-bottom: 6px;
  }

  .subjects-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px 12px;
  }

  .section-semester {
    font-size: 0.78rem;
    font-weight: 600;
    color: #5a3c46;
  }

  .subject-blocks {
    display: flex;
    flex-direction: column;
    gap: 10px;
    margin-top: 10px;
  }

  .subject-block {
    background: rgba(255, 255, 255, 0.42);
    border: 1px solid rgba(90, 40, 55, 0.28);
    border-radius: 14px;
    padding: 12px 13px;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.5);
  }

  .subject-block-head {
    display: flex;
    align-items: flex-start;
    flex-wrap: wrap;
    gap: 6px 8px;
    margin-bottom: 8px;
  }

  .subject-block-head h3 {
    flex: 1 1 auto;
    min-width: 0;
    margin: 0;
    font-size: 0.95rem;
    line-height: 1.3;
  }

  .modality-badge {
    flex: 0 0 auto;
    padding: 2px 8px;
    border-radius: 999px;
    border: 1px solid rgba(59, 36, 44, 0.35);
    background: rgba(255, 255, 255, 0.65);
    color: #4b323b;
    font-size: 0.64rem;
    font-weight: 700;
    letter-spacing: 0.4px;
    text-transform: uppercase;
    white-space: nowrap;
  }

  .slot-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .slot-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 4px 10px;
    padding-top: 6px;
    border-top: 1px solid rgba(90, 40, 55, 0.14);
  }

  .slot-row:first-child {
    padding-top: 0;
    border-top: 0;
  }

  .slot-time {
    font-family: var(--font-display);
    font-size: 0.84rem;
    font-weight: 600;
    color: #35242a;
  }

  .slot-groups {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
  }

  .group-pill {
    display: inline-block;
    padding: 2px 8px;
    border-radius: 999px;
    background: #2f2f2f;
    color: #fff;
    font-size: 0.72rem;
    font-weight: 700;
    white-space: nowrap;
  }

  .review-only {
    margin-top: 12px;
  }

  .review-only-label {
    display: block;
    margin-bottom: 6px;
    font-size: 0.72rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    color: #6a3a4b;
  }

  .review-only-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .review-only-chips .tag { margin: 0; }

  .profile-cta {
    position: fixed;
    left: 0;
    right: 0;
    bottom: calc(var(--tabbar-h) + env(safe-area-inset-bottom, 0px));
    z-index: 40;
    padding: 9px 14px;
    background: linear-gradient(180deg, rgba(226, 169, 180, 0) 0%, rgba(216, 148, 163, 0.92) 35%, #d48d9b 100%);
    pointer-events: none;
  }

  .cta-review {
    pointer-events: auto;
    width: 100%;
    min-height: 50px;
    gap: 8px;
    font-size: 0.96rem;
    border-radius: 14px;
    background: linear-gradient(180deg, #ff9bd0 0%, #ff3f9a 48%, #cf1f75 100%);
  }

  .review-body {
    margin: 8px 0;
    font-size: 0.95rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .review-body.collapsed {
    display: -webkit-box;
    -webkit-line-clamp: 6;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .read-more {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    min-height: 44px;
    margin: -2px 0 4px;
    font-size: 0.84rem;
  }
  .read-more :global(.icon) { transition: transform 0.15s ease; }
  .read-more[aria-expanded='true'] :global(.icon) { transform: rotate(180deg); }

  .review-actions { gap: 6px 16px; }

  .report-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    min-height: 44px;
    padding: 0 2px;
  }
  .review-actions a { display: inline-flex; align-items: center; min-height: 44px; }

  .share-lead {
    margin: 0 0 10px;
    font-size: 0.94rem;
    line-height: 1.5;
  }

  .share-url-input {
    font-size: 0.9rem;
    background: #fff;
  }

  .report-form { display: flex; flex-direction: column; }
  .report-context {
    margin: 0 0 10px;
    padding: 9px 11px;
    border-radius: 10px;
    background: rgba(59, 36, 44, 0.07);
    font-size: 0.82rem;
    color: #4b323b;
  }
  .report-form textarea { min-height: 92px; }
  .report-actions {
    display: grid;
    grid-template-columns: 1fr 1.3fr;
    gap: 10px;
    margin-top: 16px;
  }
  .report-actions .btn { min-height: 46px; }

  .empty-reviews p { margin-bottom: 0; }

  .inline-error {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }

  .sk-name, .sk-sub, .sk-block {
    display: block;
    border-radius: 9px;
    background: linear-gradient(90deg, rgba(255,255,255,0.28) 25%, rgba(255,255,255,0.62) 50%, rgba(255,255,255,0.28) 75%);
    background-size: 220% 100%;
    animation: shimmer 1.25s ease-in-out infinite;
  }
  .sk-name { width: 55%; height: 26px; margin-bottom: 10px; }
  .sk-sub { width: 30%; height: 14px; margin-bottom: 24px; }
  .sk-block { width: 100%; height: 86px; margin-bottom: 12px; }
  .sk-block.short { width: 78%; }

  @keyframes shimmer {
    0% { background-position: 200% 0; }
    100% { background-position: -200% 0; }
  }

  @media (max-width: 860px) {
    .profile-page { padding-bottom: 66px; }
    .desktop-back { display: none; }
    .share-btn {
      width: 44px;
      height: 44px;
      padding: 0;
      border-radius: 50%;
      background: rgba(255, 255, 255, 0.52);
    }
    .share-btn span { display: none; }
    .prof-head { flex-direction: row; align-items: flex-start; gap: 12px; }
    .prof-score { flex: 0 0 auto; min-width: 92px; padding: 10px 12px 11px; text-align: right; }
    .prof-score b { font-size: 2rem; }
    .prof-score.no-score b { font-size: 1.05rem; }
  }

  @media (min-width: 861px) {
    .desktop-back { display: block; }
    .profile-cta {
      position: static;
      padding: 0;
      margin: 20px 0 4px;
      background: none;
      pointer-events: auto;
    }
    .cta-review { width: auto; min-height: 44px; padding: 0 18px; }
    .profile-page { padding-bottom: 0; }
  }

  @media (prefers-reduced-motion: reduce) {
    .sk-name, .sk-sub, .sk-block { animation: none; }
  }
</style>
