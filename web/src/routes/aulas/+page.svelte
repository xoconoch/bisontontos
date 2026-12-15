<script>
  import { onMount, onDestroy } from 'svelte';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import Turnstile from '$lib/Turnstile.svelte';
  import { api } from '$lib/api.js';
  import { isOnline } from '$lib/pwa.js';
  import { haptic, toast } from '$lib/ui.js';
  import {
    DAY_NAMES,
    DAY_SHORT,
    blockStarts,
    endOptions,
    formatImportDate,
    formatMinutes,
    formatTimeRange,
    nowInMonterrey,
    resolveInitialSelection,
    roomIsFree,
    roomSessionsForDay,
    roomSessionsInRange,
    sortRooms
  } from '$lib/aulas.js';

  const CACHE_KEY = 'bt-aulas-v1';

  let data = null;
  let loading = true;
  let error = '';
  let fromCache = false;

  let nowInfo = nowInMonterrey();
  let selectedDay = 1;
  let startMin = 420;
  let endMin = 480;
  let adjustedNotice = '';

  let query = '';
  let detailRoom = null;
  let refreshing = false;

  let reporting = false;
  let reportBusy = false;
  let reportError = '';
  let reportToken = '';
  let reportKey = 0;
  let reportForm = { room: '', day: 1, start_min: 420, end_min: 480, note: '', website: '' };

  let clockTimer = null;

  $: available = Boolean(data && data.available);
  $: roomList = available ? sortRooms(data.rooms || []) : [];
  $: sessions = available ? data.sessions || [] : [];
  $: blocks = available ? blockStarts(data) : [];
  $: endChoices = available ? endOptions(data, startMin) : [];
  $: freeRooms = available ? roomList.filter((room) => roomIsFree(sessions, room, selectedDay, startMin, endMin)) : [];
  $: normalizedQuery = query.trim().toLowerCase();
  $: visibleRooms = !available
    ? []
    : normalizedQuery
      ? roomList.filter((room) => room.toLowerCase().includes(normalizedQuery))
      : freeRooms;
  $: daySessions = detailRoom && available
    ? roomSessionsForDay(sessions, detailRoom, selectedDay)
    : [];
  $: blockingSessions = detailRoom && available
    ? roomSessionsInRange(sessions, detailRoom, selectedDay, startMin, endMin)
    : [];
  $: detailFree = blockingSessions.length === 0;
  $: reportOffline = fromCache || !$isOnline;
  $: reportEndChoices = available ? endOptions(data, reportForm.start_min) : [];

  onMount(() => {
    clockTimer = setInterval(() => {
      nowInfo = nowInMonterrey();
    }, 30000);
    loadAulas();
    window.addEventListener('online', onOnline);
  });

  onDestroy(() => {
    if (clockTimer) clearInterval(clockTimer);
    window.removeEventListener('online', onOnline);
  });

  function onOnline() {
    if (fromCache) loadAulas(true);
  }

  function noticeFor(selection) {
    if (!selection || !selection.adjusted) return '';
    switch (selection.reason) {
      case 'before_first_class':
        return 'Aún no empiezan las clases de hoy; mostrando el primer bloque del día.';
      case 'after_last_class':
        return 'Ya terminaron las clases de hoy; mostrando el siguiente día con clases.';
      case 'next_week':
        return 'No hay más clases esta semana; mostrando el siguiente día con clases.';
      default:
        return 'A esta hora no hay clases; mostrando el siguiente día con clases.';
    }
  }

  function applyData(payload, cached) {
    data = payload;
    fromCache = cached;
    if (payload && payload.available) {
      nowInfo = nowInMonterrey();
      const selection = resolveInitialSelection(payload, nowInfo);
      if (selection) {
        selectedDay = selection.day;
        startMin = selection.start;
        endMin = selection.end;
        adjustedNotice = noticeFor(selection);
      }
    }
  }

  async function loadAulas(quiet = false) {
    if (!quiet) loading = !data;
    refreshing = quiet;
    error = '';
    try {
      const res = await fetch('/api/aulas', {
        headers: { Accept: 'application/json' },
        cache: 'no-store'
      });
      let payload = null;
      try {
        payload = await res.json();
      } catch {
        payload = null;
      }
      if (!res.ok || !payload) {
        throw new Error((payload && payload.error) || 'No se pudo cargar el horario de aulas');
      }
      const cacheHit = res.headers.get('X-BT-From-Cache') === '1';
      const offlineNow = typeof navigator !== 'undefined' && navigator.onLine === false;
      applyData(payload, cacheHit || offlineNow);
      try {
        localStorage.setItem(CACHE_KEY, JSON.stringify(payload));
      } catch {
        // Almacenamiento no disponible.
      }
    } catch (e) {
      let restored = false;
      try {
        const raw = localStorage.getItem(CACHE_KEY);
        if (raw) {
          const payload = JSON.parse(raw);
          if (payload) {
            applyData(payload, true);
            restored = true;
          }
        }
      } catch {
        restored = false;
      }
      if (!restored) {
        if (data && data.available) {
          fromCache = true;
        } else {
          error = e && e.message ? e.message : 'No se pudo cargar el horario de aulas';
        }
      }
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  function goNow() {
    if (!available) return;
    nowInfo = nowInMonterrey();
    const selection = resolveInitialSelection(data, nowInfo);
    if (selection) {
      selectedDay = selection.day;
      startMin = selection.start;
      endMin = selection.end;
      adjustedNotice = noticeFor(selection);
    }
    detailRoom = null;
    haptic(6);
  }

  function chooseDay(day) {
    selectedDay = day;
    adjustedNotice = '';
    detailRoom = null;
    haptic(4);
  }

  function chooseStart(raw) {
    const value = Number(raw);
    if (!Number.isFinite(value)) return;
    startMin = value;
    if (endMin <= startMin) endMin = Math.min(startMin + 60, data.end_min);
    if (endMin > data.end_min) endMin = data.end_min;
    adjustedNotice = '';
    detailRoom = null;
  }

  function chooseEnd(raw) {
    const value = Number(raw);
    if (!Number.isFinite(value) || value <= startMin) return;
    endMin = Math.min(value, data.end_min);
    adjustedNotice = '';
    detailRoom = null;
  }

  function quickDuration(hours) {
    if (!available) return;
    endMin = Math.min(startMin + hours * 60, data.end_min);
    if (endMin <= startMin) endMin = Math.min(startMin + 60, data.end_min);
    adjustedNotice = '';
    detailRoom = null;
    haptic(5);
  }

  function clearQuery() {
    query = '';
  }

  function openRoom(room) {
    detailRoom = room;
    reporting = false;
    reportError = '';
    haptic(6);
  }

  function closeDetail() {
    detailRoom = null;
    reporting = false;
    reportBusy = false;
    reportError = '';
  }

  function startReport() {
    if (!detailRoom || reportOffline) return;
    reportForm = {
      room: detailRoom,
      day: selectedDay,
      start_min: startMin,
      end_min: endMin,
      note: '',
      website: ''
    };
    reportError = '';
    reportToken = '';
    reportKey += 1;
    reporting = true;
    haptic(6);
  }

  function updateReport(patch) {
    reportForm = { ...reportForm, ...patch };
    reportError = '';
  }

  function updateReportStart(raw) {
    const value = Number(raw);
    if (!Number.isFinite(value)) return;
    let nextEnd = reportForm.end_min;
    if (nextEnd <= value) nextEnd = Math.min(value + 60, data.end_min);
    if (nextEnd > data.end_min) nextEnd = data.end_min;
    updateReport({ start_min: value, end_min: nextEnd });
  }

  async function submitReport() {
    if (reportBusy || reportOffline) return;
    reportBusy = true;
    reportError = '';
    try {
      const res = await api('/aulas/report', {
        method: 'POST',
        body: {
          room: reportForm.room,
          day: Number(reportForm.day),
          start_min: Number(reportForm.start_min),
          end_min: Number(reportForm.end_min),
          note: reportForm.note,
          website: reportForm.website,
          turnstile_token: reportToken
        }
      });
      toast(res.message || 'Reporte enviado. Quedará pendiente de revisión.', { type: 'success', duration: 3800 });
      haptic(8);
      detailRoom = null;
      reporting = false;
    } catch (e) {
      reportError = e && e.message ? e.message : 'No se pudo enviar el reporte';
    } finally {
      reportBusy = false;
      reportToken = '';
      reportKey += 1;
    }
  }

  $: duration = endMin - startMin;
</script>

<section class="aulas-hero">
  <div class="hero-copy">
    <p class="eyebrow">FCFM · UANL</p>
    <h1>Aulas libres</h1>
    <p class="sub">Encuentra un aula sin clase según el horario oficial del semestre.</p>
  </div>
  <div class="clock-pill" aria-label={`Hora de Monterrey ${nowInfo.label}`}>
    <span class="clock-label"><Icon name="clock" size={14} /> Monterrey</span>
    <b>{nowInfo.label}</b>
  </div>
</section>

{#if loading}
  <div class="state-card">
    <div class="spinner" aria-hidden="true"></div>
    <p>Cargando horario de aulas…</p>
  </div>
{:else if error && !available}
  <div class="state-card error-card" role="alert">
    <Icon name="alert" size={26} />
    <h2>No se pudo cargar el horario</h2>
    <p>{error}</p>
    <button class="btn-aqua" type="button" on:click={() => loadAulas()}>Reintentar</button>
  </div>
{:else if !available}
  <div class="state-card">
    <Icon name="info" size={26} />
    <h2>Horario no disponible</h2>
    <p>Todavía no hay un semestre activo con clases presenciales cargadas. No se asume ninguna aula como libre sin datos oficiales.</p>
    {#if data && data.semester}
      <p class="state-meta">Semestre activo: {data.semester}</p>
    {/if}
  </div>
{:else}
  <div class="source-strip">
    <div class="source-meta">
      <span class="semester-pill">{data.semester}</span>
      <span>Actualizado {formatImportDate(data.imported_at)}</span>
      {#if data.source_url && /^https?:\/\//i.test(data.source_url)}
        <a href={data.source_url} target="_blank" rel="noopener noreferrer">
          Ver PDF oficial <Icon name="external" size={13} />
        </a>
      {/if}
    </div>
    <div class="source-actions">
      {#if fromCache || !$isOnline}
        <span class="offline-chip"><Icon name="wifi-off" size={13} /> Sin conexión · datos del {formatImportDate(data.imported_at)}</span>
      {/if}
      <button class="icon-refresh" type="button" aria-label="Actualizar horario" title="Actualizar horario" disabled={refreshing} on:click={() => loadAulas(true)}>
        <Icon name="refresh" size={16} />
      </button>
    </div>
  </div>

  <div class="reliability-note" role="note">
    <Icon name="info" size={16} />
    <span>La disponibilidad se calcula con el PDF oficial de horarios y las ocupaciones reportadas por estudiantes y revisadas por el admin. Clases extraordinarias, exámenes o cambios no publicados pueden alterar la disponibilidad real.</span>
  </div>

  <section class="controls-card" aria-label="Elegir día y horario">
    <div class="control-block">
      <span class="control-label">Día</span>
      <div class="day-scroll" role="group" aria-label="Día de consulta">
        {#each data.days as day}
          <button
            class="day-chip"
            class:active={selectedDay === day}
            type="button"
            aria-pressed={selectedDay === day}
            on:click={() => chooseDay(day)}
          >
            {DAY_SHORT[day] || DAY_NAMES[day]}
          </button>
        {/each}
      </div>
    </div>

    <div class="control-block time-block">
      <span class="control-label">Horario</span>
      <div class="time-row">
        <label class="time-select">
          <span>De</span>
          <select value={String(startMin)} on:change={(e) => chooseStart(e.currentTarget.value)} aria-label="Hora de inicio">
            {#each blocks as block}
              <option value={String(block)}>{formatMinutes(block)}</option>
            {/each}
          </select>
        </label>
        <label class="time-select">
          <span>A</span>
          <select value={String(endMin)} on:change={(e) => chooseEnd(e.currentTarget.value)} aria-label="Hora de fin">
            {#each endChoices as option}
              <option value={String(option)}>{formatMinutes(option)}</option>
            {/each}
          </select>
        </label>
        <div class="quick-buttons">
          <button class="quick-btn now" type="button" on:click={goNow}>Ahora</button>
          <button class="quick-btn" class:active={duration === 60} type="button" on:click={() => quickDuration(1)}>1 hora</button>
          <button class="quick-btn" class:active={duration === 120} type="button" on:click={() => quickDuration(2)}>2 horas</button>
        </div>
      </div>
    </div>
  </section>

  {#if adjustedNotice}
    <div class="adjusted-note" role="status">
      <Icon name="clock" size={15} />
      <span>{adjustedNotice}</span>
    </div>
  {/if}

  <section class="results-section" aria-live="polite">
    <div class="results-head">
      <div>
        <h2>{DAY_NAMES[selectedDay]} · {formatTimeRange(startMin, endMin)}</h2>
        <p class="results-count">
          <b>{freeRooms.length}</b> {freeRooms.length === 1 ? 'aula libre' : 'aulas libres'} de {roomList.length}
        </p>
      </div>
      <span class="tz-chip">Hora de Monterrey</span>
    </div>

    <div class="search-field">
      <Icon name="search" size={18} />
      <input
        type="search"
        bind:value={query}
        placeholder="Buscar aula por código (ej. 101, L208)"
        aria-label="Buscar aula por código"
        autocomplete="off"
        autocapitalize="characters"
        spellcheck="false"
        enterkeyhint="search"
      />
      {#if query}
        <button class="clear-search" type="button" aria-label="Limpiar búsqueda" on:click={clearQuery}>
          <Icon name="close" size={16} />
        </button>
      {/if}
    </div>

    {#if normalizedQuery}
      <p class="search-hint">
        {#if visibleRooms.length}
          {visibleRooms.length} {visibleRooms.length === 1 ? 'aula encontrada' : 'aulas encontradas'} · toca una para ver su horario y estado en este bloque.
        {:else}
          No hay aulas con ese código en el semestre activo.
        {/if}
      </p>
    {/if}

    {#if visibleRooms.length === 0}
      <div class="empty-card">
        <Icon name={normalizedQuery ? 'search' : 'check'} size={24} />
        {#if normalizedQuery}
          <p>Ningún aula coincide con “{query.trim()}”.</p>
        {:else}
          <p>No hay aulas libres en este bloque. Prueba con otro horario o día.</p>
        {/if}
      </div>
    {:else}
      <div class="room-grid">
        {#each visibleRooms as room (room)}
          {@const roomFree = roomIsFree(sessions, room, selectedDay, startMin, endMin)}
          {@const blockers = normalizedQuery && !roomFree ? roomSessionsInRange(sessions, room, selectedDay, startMin, endMin) : []}
          <button class="room-card" class:occupied={!roomFree} type="button" on:click={() => openRoom(room)}>
            <span class="room-code">{room}</span>
            <span class="room-side">
              <span class="status-pill" class:free={roomFree}>{roomFree ? 'Libre' : 'Ocupada'}</span>
              {#if !roomFree && blockers.length}
                <span class="room-sub">{blockers[0].subject}{#if blockers[0].group_name} · {blockers[0].group_name}{/if}</span>
              {:else if !roomFree}
                <span class="room-sub">Sin clase en este bloque</span>
              {:else}
                <span class="room-sub">Sin clase en este bloque</span>
              {/if}
            </span>
            <Icon name="chevron-right" size={18} />
          </button>
        {/each}
      </div>
    {/if}
  </section>
{/if}

<Sheet
  open={Boolean(detailRoom)}
  title={detailRoom ? (reporting ? `Reportar ocupación · Aula ${detailRoom}` : `Aula ${detailRoom}`) : ''}
  on:close={closeDetail}
>
  {#if detailRoom && reporting}
    <form class="report-form" on:submit|preventDefault={submitReport}>
      <p class="report-intro">Tu reporte quedará pendiente de revisión del admin. No cambia la disponibilidad hasta que sea aprobado.</p>

      <div class="report-grid">
        <label class="report-field">
          <span>Aula</span>
          <select
            value={reportForm.room}
            on:change={(e) => updateReport({ room: e.currentTarget.value })}
            disabled={reportBusy}
          >
            {#each roomList as room}
              <option value={room}>{room}</option>
            {/each}
          </select>
        </label>

        <label class="report-field">
          <span>Día</span>
          <select
            value={String(reportForm.day)}
            on:change={(e) => updateReport({ day: Number(e.currentTarget.value) })}
            disabled={reportBusy}
          >
            {#each data.days as day}
              <option value={String(day)}>{DAY_NAMES[day]}</option>
            {/each}
          </select>
        </label>

        <label class="report-field">
          <span>De</span>
          <select
            value={String(reportForm.start_min)}
            on:change={(e) => updateReportStart(e.currentTarget.value)}
            disabled={reportBusy}
          >
            {#each blocks as block}
              <option value={String(block)}>{formatMinutes(block)}</option>
            {/each}
          </select>
        </label>

        <label class="report-field">
          <span>A</span>
          <select
            value={String(reportForm.end_min)}
            on:change={(e) => updateReport({ end_min: Number(e.currentTarget.value) })}
            disabled={reportBusy}
          >
            {#each reportEndChoices as option}
              <option value={String(option)}>{formatMinutes(option)}</option>
            {/each}
          </select>
        </label>
      </div>

      <label class="report-field report-note-field">
        <span>Motivo o comentario (opcional)</span>
        <textarea
          rows="3"
          maxlength="300"
          placeholder="Ej. clase no publicada, evento, examen…"
          value={reportForm.note}
          on:input={(e) => updateReport({ note: e.currentTarget.value })}
          disabled={reportBusy}
        ></textarea>
      </label>

      <label class="hp-field" aria-hidden="true">
        <span>No llenar este campo</span>
        <input
          type="text"
          tabindex="-1"
          autocomplete="off"
          value={reportForm.website}
          on:input={(e) => updateReport({ website: e.currentTarget.value })}
        />
      </label>

      {#key reportKey}
        <Turnstile onToken={(t) => (reportToken = t)} />
      {/key}

      {#if reportError}
        <div class="report-error" role="alert">{reportError}</div>
      {/if}

      <div class="report-actions">
        <button class="report-cancel" type="button" disabled={reportBusy} on:click={() => (reporting = false)}>Volver</button>
        <button class="report-submit" type="submit" disabled={reportBusy || reportOffline}>
          {reportBusy ? 'Enviando…' : 'Enviar reporte'}
        </button>
      </div>
    </form>
  {:else if detailRoom}
    <div class="detail-top">
      <div class="detail-status" class:free={detailFree}>
        <span class="status-pill" class:free={detailFree}>{detailFree ? 'Libre' : 'Ocupada'}</span>
        <span>{DAY_NAMES[selectedDay]} · {formatTimeRange(startMin, endMin)}</span>
      </div>
      {#if !detailFree}
        <div class="detail-blocking">
          <p class="detail-label">Ocupada por</p>
          {#each blockingSessions as s}
            <div class="session-row blocking" class:manual={s.kind === 'manual'}>
              <span class="session-time">{formatTimeRange(s.start_min, s.end_min)}</span>
              {#if s.kind === 'manual'}
                <span class="session-info">
                  <b>Ocupación reportada</b>
                  <small>{s.note ? s.note : 'Ajuste manual revisado por el admin.'}</small>
                </span>
              {:else}
                <span class="session-info">
                  <b>{s.subject}</b>
                  <small>
                    {#if s.group_name}Grupo {s.group_name}{/if}{#if s.group_name && s.teacher} · {/if}{s.teacher}
                  </small>
                </span>
              {/if}
            </div>
          {/each}
        </div>
      {:else}
        <p class="detail-free-msg">Esta aula no tiene clases presenciales ni ocupaciones reportadas en el bloque seleccionado.</p>
      {/if}
    </div>

    {#if detailFree}
      {#if reportOffline}
        <div class="report-offline">
          <Icon name="wifi-off" size={15} />
          <span>Necesitas conexión para reportar una ocupación.</span>
        </div>
      {:else}
        <button class="report-btn" type="button" on:click={startReport}>
          <Icon name="flag" size={16} /> Reportar ocupación
        </button>
      {/if}
    {:else}
      <p class="report-hint">Esta aula ya figura como ocupada en este bloque. Cambia el día o el horario para reportar otro bloque.</p>
    {/if}

    <p class="detail-label">Horario del día · {DAY_NAMES[selectedDay]}</p>
    {#if daySessions.length === 0}
      <p class="detail-empty">Sin clases ni ocupaciones registradas para esta aula este día.</p>
    {:else}
      <div class="session-list">
        {#each daySessions as s}
          {@const conflicts = s.start_min < endMin && s.end_min > startMin}
          <div class="session-row" class:blocking={conflicts} class:manual={s.kind === 'manual'}>
            <span class="session-time">{formatTimeRange(s.start_min, s.end_min)}</span>
            {#if s.kind === 'manual'}
              <span class="session-info">
                <b>Ocupación reportada</b>
                <small>{s.note ? s.note : 'Ajuste manual revisado por el admin.'}</small>
              </span>
            {:else}
              <span class="session-info">
                <b>{s.subject}</b>
                <small>
                  {#if s.group_name}Grupo {s.group_name}{/if}{#if s.group_name && s.teacher} · {/if}{s.teacher}
                  {#if s.modality && s.modality !== 'PRESENCIAL'} · {s.modality}{/if}
                </small>
              </span>
            {/if}
          </div>
        {/each}
      </div>
    {/if}

    <p class="detail-foot">
      Información basada en el PDF oficial del semestre {data?.semester || ''} y ocupaciones reportadas revisadas por el admin. Puede haber cambios no publicados.
    </p>
  {/if}
</Sheet>

<style>
  .aulas-hero {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 14px;
    margin-bottom: 14px;
  }

  .eyebrow {
    margin: 0 0 4px;
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 1.6px;
    text-transform: uppercase;
    color: #6d1b45;
  }

  .aulas-hero h1 {
    margin: 0 0 6px;
    font-size: clamp(1.9rem, 4vw, 2.5rem);
    letter-spacing: -0.02em;
  }

  .sub {
    margin: 0;
    max-width: 44ch;
    color: #3d242c;
    font-size: 0.92rem;
  }

  .clock-pill {
    flex: 0 0 auto;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 2px;
    padding: 10px 14px;
    border-radius: 16px;
    background: linear-gradient(180deg, #2f2a2c 0%, #1c1719 100%);
    color: #fff;
    border: 1px solid #111;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.2), 0 4px 0 rgba(40, 12, 24, 0.28);
  }

  .clock-label {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 0.65rem;
    font-weight: 700;
    letter-spacing: 1.1px;
    text-transform: uppercase;
    color: var(--aqua);
  }

  .clock-pill b {
    font-family: var(--font-display);
    font-size: 1.25rem;
    letter-spacing: 1px;
    line-height: 1.1;
    color: #ffd6e8;
    text-shadow: 0 2px 0 #7c1d4c;
  }

  .source-strip {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 12px;
    margin-bottom: 8px;
    padding: 9px 12px;
    border-radius: 12px;
    background: rgba(255, 255, 255, 0.34);
    border: 1px solid rgba(255, 255, 255, 0.55);
    font-size: 0.78rem;
    color: #332026;
  }

  .source-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px 10px;
  }

  .semester-pill {
    display: inline-block;
    padding: 2px 9px;
    border-radius: 999px;
    background: #2ea895;
    color: #062b25;
    border: 1px solid #0b3d35;
    font-weight: 700;
    font-size: 0.72rem;
    letter-spacing: 0.3px;
  }

  .source-meta a {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: #5a1038;
    font-weight: 700;
    text-decoration: none;
  }

  .source-meta a:hover {
    text-decoration: underline;
  }

  .source-actions {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .offline-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 9px;
    border-radius: 999px;
    background: #5b4216;
    color: #fff3d2;
    font-size: 0.7rem;
    font-weight: 600;
  }

  .icon-refresh {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    border-radius: 9px;
    border: 1px solid #3b1d27;
    background: #f5efe8;
    color: #2a1a1f;
    cursor: pointer;
  }

  .icon-refresh:disabled {
    opacity: 0.55;
  }

  .reliability-note {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin-bottom: 14px;
    padding: 10px 12px;
    border-radius: 12px;
    border: 1px solid rgba(59, 29, 39, 0.45);
    background: rgba(255, 240, 169, 0.6);
    color: #3a2b0b;
    font-size: 0.78rem;
    line-height: 1.45;
  }

  .reliability-note :global(.icon) {
    margin-top: 2px;
    flex: 0 0 auto;
  }

  .controls-card {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 16px;
    margin-bottom: 12px;
    border-radius: 18px;
    background: linear-gradient(180deg, #fdf8f4 0%, #f1e5df 100%);
    border: 2px solid #1d171a;
    box-shadow: 0 5px 0 rgba(59, 24, 39, 0.45), inset 0 1px 0 #fff;
  }

  .control-block {
    display: flex;
    flex-direction: column;
    gap: 7px;
    min-width: 0;
  }

  .control-label {
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 1.2px;
    color: #633445;
  }

  .day-scroll {
    display: flex;
    gap: 7px;
    overflow-x: auto;
    padding-bottom: 2px;
    scrollbar-width: thin;
  }

  .day-chip {
    flex: 0 0 auto;
    min-width: 62px;
    padding: 9px 14px;
    border-radius: 12px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #1d171a;
    font-weight: 700;
    font-size: 0.86rem;
    cursor: pointer;
    box-shadow: 0 3px 0 rgba(59, 24, 39, 0.35);
    transition: transform 0.1s ease, background 0.1s ease, color 0.1s ease;
  }

  .day-chip.active {
    background: linear-gradient(180deg, #3a3236 0%, #1c1719 100%);
    color: #ffe1ef;
    box-shadow: 0 3px 0 #a92568;
  }

  .day-chip:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .time-row {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 10px;
  }

  .time-select {
    display: flex;
    flex-direction: column;
    gap: 3px;
    font-size: 0.7rem;
    font-weight: 700;
    color: #633445;
    text-transform: uppercase;
    letter-spacing: 0.6px;
  }

  .time-select select {
    min-width: 104px;
    min-height: 42px;
    padding: 8px 32px 8px 11px;
    border-radius: 11px;
    border: 2px solid #1d171a;
    background-color: #fff;
    color: #1d171a;
    font-family: var(--font-display);
    font-size: 0.9rem;
    letter-spacing: 0.5px;
    cursor: pointer;
  }

  .quick-buttons {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    margin-left: auto;
  }

  .quick-btn {
    min-height: 42px;
    padding: 8px 12px;
    border-radius: 11px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #1d171a;
    font-weight: 700;
    font-size: 0.8rem;
    cursor: pointer;
    box-shadow: 0 3px 0 rgba(59, 24, 39, 0.3);
  }

  .quick-btn.now {
    background: #2ea895;
    color: #04241f;
  }

  .quick-btn.active:not(.now) {
    background: #ffd0e2;
  }

  .quick-btn:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .adjusted-note {
    display: flex;
    align-items: flex-start;
    gap: 7px;
    margin-bottom: 12px;
    padding: 9px 12px;
    border-radius: 12px;
    background: #2f2a2c;
    color: #ffe1ef;
    font-size: 0.8rem;
    border: 1px solid #111;
  }

  .adjusted-note :global(.icon) {
    margin-top: 2px;
    color: var(--aqua);
  }

  .results-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
    margin-bottom: 10px;
  }

  .results-head h2 {
    margin: 0 0 2px;
    font-size: 1.05rem;
    text-transform: none;
    letter-spacing: 0;
  }

  .results-count {
    margin: 0;
    font-size: 0.84rem;
    color: #3d242c;
  }

  .results-count b {
    font-size: 1.05rem;
  }

  .tz-chip {
    flex: 0 0 auto;
    padding: 4px 9px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.4);
    border: 1px solid rgba(59, 29, 39, 0.3);
    font-size: 0.68rem;
    font-weight: 600;
    color: #4a2a35;
    white-space: nowrap;
  }

  .search-field {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px;
    margin-bottom: 10px;
    border-radius: 14px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #2a1a1f;
    box-shadow: inset 0 2px 4px rgba(59, 24, 39, 0.12);
  }

  .search-field :global(.icon) {
    color: #6a3a4b;
  }

  .search-field input {
    flex: 1 1 auto;
    min-width: 0;
    min-height: 44px;
    padding: 9px 0;
    border: 0;
    background: transparent;
    color: #1d171a;
    font-size: 0.95rem;
    outline: none;
  }

  .search-field input::-webkit-search-cancel-button {
    -webkit-appearance: none;
    display: none;
  }

  .search-field:focus-within {
    outline: 2px solid #ffe45c;
    outline-offset: 2px;
  }

  .clear-search {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 8px;
    background: rgba(59, 29, 39, 0.1);
    color: #2a1a1f;
    cursor: pointer;
  }

  .search-hint {
    margin: 0 0 10px;
    font-size: 0.78rem;
    color: #4b2e36;
  }

  .room-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(148px, 1fr));
    gap: 10px;
  }

  .room-card {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 76px;
    padding: 12px 10px 12px 14px;
    border-radius: 16px;
    border: 2px solid #1d171a;
    background: linear-gradient(180deg, #ffffff 0%, #f5e9e3 100%);
    color: #1d171a;
    text-align: left;
    cursor: pointer;
    box-shadow: 0 4px 0 rgba(59, 24, 39, 0.4), inset 0 1px 0 #fff;
    transition: transform 0.1s ease, box-shadow 0.1s ease;
  }

  .room-card:hover {
    background: linear-gradient(180deg, #ffffff 0%, #ffe9f2 100%);
  }

  .room-card:active {
    transform: translateY(3px);
    box-shadow: 0 1px 0 rgba(59, 24, 39, 0.4);
  }

  .room-card.occupied {
    background: linear-gradient(180deg, #f4edea 0%, #e4d6d0 100%);
  }

  .room-code {
    font-family: var(--font-display);
    font-size: 1.12rem;
    letter-spacing: 0.5px;
    line-height: 1;
    flex: 0 1 auto;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .room-side {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    margin-left: auto;
    min-width: 0;
  }

  .status-pill {
    display: inline-block;
    padding: 2px 7px;
    border-radius: 999px;
    border: 1px solid #5a172f;
    background: #ffd0e2;
    color: #5a1030;
    font-size: 0.64rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    white-space: nowrap;
  }

  .status-pill.free {
    background: #9fe0c4;
    border-color: #0e4633;
    color: #0b3527;
  }

  .room-sub {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
    font-size: 0.66rem;
    line-height: 1.25;
    color: #5d3a46;
    max-width: 82px;
  }

  .empty-card,
  .state-card {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 8px;
    padding: 26px 18px;
    border-radius: 18px;
    border: 2px solid #1d171a;
    background: linear-gradient(180deg, #fdf8f4 0%, #f1e5df 100%);
    box-shadow: 0 4px 0 rgba(59, 24, 39, 0.35);
    color: #2a1a1f;
  }

  .state-card {
    margin-top: 14px;
  }

  .state-card h2 {
    margin: 0;
    font-size: 1.05rem;
  }

  .state-card p {
    margin: 0;
    max-width: 48ch;
    font-size: 0.88rem;
    color: #4b2e36;
  }

  .state-meta {
    font-size: 0.78rem !important;
    color: #6a4552 !important;
  }

  .error-card {
    border-color: #5a172f;
  }

  .spinner {
    width: 26px;
    height: 26px;
    border-radius: 50%;
    border: 3px solid rgba(59, 29, 39, 0.2);
    border-top-color: #5a1038;
    animation: spin 0.8s linear infinite;
  }

  @keyframes spin {
    to { transform: rotate(360deg); }
  }

  .btn-aqua {
    margin-top: 4px;
    padding: 10px 18px;
    border-radius: 12px;
    border: 2px solid #1d171a;
    background: linear-gradient(180deg, #baf0eb 0%, #8ed6cf 100%);
    color: #062b27;
    font-weight: 700;
    cursor: pointer;
    box-shadow: 0 3px 0 #0e463d;
  }

  .btn-aqua:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  /* ----- Detalle dentro del Sheet ----- */

  .detail-top {
    margin-bottom: 16px;
  }

  .detail-status {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 10px;
    font-weight: 700;
    font-size: 0.9rem;
    color: #3b1d27;
  }

  .detail-status.free {
    color: #0b3527;
  }

  .detail-label {
    margin: 14px 0 6px;
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 1px;
    color: #6a3a4b;
  }

  .detail-free-msg,
  .detail-empty {
    margin: 4px 0 0;
    font-size: 0.88rem;
    color: #4b2e36;
  }

  .session-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .session-row {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border-radius: 12px;
    border: 1px solid rgba(59, 29, 39, 0.28);
    background: #fff;
  }

  .session-row.blocking {
    background: #ffe5ee;
    border-color: #a92568;
  }

  .session-time {
    flex: 0 0 auto;
    font-family: var(--font-display);
    font-size: 0.76rem;
    color: #5a1038;
    padding-top: 2px;
    white-space: nowrap;
  }

  .session-info {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .session-info b {
    font-size: 0.86rem;
    line-height: 1.3;
  }

  .session-info small {
    font-size: 0.76rem;
    color: #4b2e36;
    line-height: 1.35;
  }

  .detail-foot {
    margin: 18px 0 0;
    font-size: 0.75rem;
    color: #6a4552;
    line-height: 1.45;
  }

  .session-row.manual {
    background: #e4f6f3;
    border-color: #1f7c70;
  }

  .report-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    width: 100%;
    min-height: 44px;
    margin: 4px 0 6px;
    padding: 10px 14px;
    border-radius: 12px;
    border: 2px solid #1d171a;
    background: linear-gradient(180deg, #ffd0e2 0%, #f4a9c5 100%);
    color: #3b0d23;
    font-weight: 700;
    font-size: 0.88rem;
    cursor: pointer;
    box-shadow: 0 3px 0 #7a1c48;
  }

  .report-btn:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .report-offline,
  .report-hint {
    display: flex;
    align-items: flex-start;
    gap: 7px;
    margin: 4px 0 12px;
    padding: 9px 11px;
    border-radius: 11px;
    background: rgba(59, 29, 39, 0.08);
    color: #4b2e36;
    font-size: 0.78rem;
    line-height: 1.4;
  }

  .report-offline :global(.icon) {
    margin-top: 1px;
    flex: 0 0 auto;
  }

  .report-form {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .report-intro {
    margin: 0;
    padding: 9px 11px;
    border-radius: 11px;
    background: #e4f6f3;
    border: 1px solid #1f7c70;
    color: #0e3d36;
    font-size: 0.8rem;
    line-height: 1.45;
  }

  .report-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .report-field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 0.72rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    color: #5b3140;
  }

  .report-field select,
  .report-field textarea {
    width: 100%;
    min-height: 42px;
    padding: 8px 10px;
    border-radius: 10px;
    border: 2px solid #1d171a;
    background-color: #fff;
    color: #1d171a;
    font-family: var(--font-base);
    font-size: 0.88rem;
    text-transform: none;
    letter-spacing: 0;
  }

  .report-field select {
    padding-right: 30px;
  }

  .report-field textarea {
    resize: vertical;
    min-height: 82px;
    line-height: 1.4;
  }

  .report-note-field {
    margin-top: 2px;
  }

  .hp-field {
    position: absolute;
    left: -9999px;
    width: 1px;
    height: 1px;
    overflow: hidden;
  }

  .report-error {
    padding: 9px 11px;
    border-radius: 10px;
    background: #ffe0e6;
    border: 1px solid #a92544;
    color: #5b1020;
    font-size: 0.82rem;
    font-weight: 600;
  }

  .report-actions {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    margin-top: 2px;
  }

  .report-cancel,
  .report-submit {
    min-height: 42px;
    padding: 9px 16px;
    border-radius: 11px;
    border: 2px solid #1d171a;
    font-weight: 700;
    font-size: 0.85rem;
    cursor: pointer;
  }

  .report-cancel {
    background: #fff;
    color: #1d171a;
  }

  .report-submit {
    background: linear-gradient(180deg, #3a3236 0%, #1c1719 100%);
    color: #ffe1ef;
    box-shadow: 0 3px 0 #a92568;
  }

  .report-submit:disabled,
  .report-cancel:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  @media (max-width: 620px) {
    .aulas-hero {
      flex-direction: column;
    }

    .clock-pill {
      flex-direction: row;
      align-items: center;
      gap: 8px;
      padding: 7px 12px;
    }

    .clock-pill b {
      font-size: 1.02rem;
    }

    .quick-buttons {
      margin-left: 0;
      width: 100%;
    }

    .quick-btn {
      flex: 1 1 0;
    }

    .room-grid {
      grid-template-columns: repeat(auto-fill, minmax(136px, 1fr));
    }

    .tz-chip {
      display: none;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
    }
    .room-card,
    .day-chip,
    .quick-btn {
      transition: none;
    }
  }
</style>
