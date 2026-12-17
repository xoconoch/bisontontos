<script>
  import { preventDefault } from 'svelte/legacy';

  import { onMount, onDestroy } from 'svelte';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import Turnstile from '$lib/Turnstile.svelte';
  import { api, errorMessage } from '$lib/api.js';
  import { isOnline } from '$lib/pwa.js';
  import { haptic, toast } from '$lib/ui.svelte.js';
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

  const CACHE_KEY = 'bt-aulas-v2';

  let data = $state(null);
  let loading = $state(true);
  let error = $state('');
  let fromCache = $state(false);

  let nowInfo = $state(nowInMonterrey());
  let selectedDay = $state(1);
  let startMin = $state(420);
  let endMin = $state(480);
  let adjustedNotice = $state('');

  let query = $state('');
  let detailRoom = $state(null);
  let sourceOpen = $state(false);
  let refreshing = $state(false);

  let reporting = $state(false);
  let reportBusy = $state(false);
  let reportError = $state('');
  let reportToken = $state('');
  let reportKey = $state(0);
  let reportForm = $state({ room: '', day: 1, start_min: 420, end_min: 480, note: '', website: '' });

  let clockTimer = null;

  let available = $derived(Boolean(data && data.disponible));
  let roomList = $derived(available ? sortRooms(data.aulas || []) : []);
  let sessions = $derived(available ? data.sesiones || [] : []);
  let blocks = $derived(available ? blockStarts(data) : []);
  let endChoices = $derived(available ? endOptions(data, startMin) : []);
  let freeRooms = $derived(available ? roomList.filter((room) => roomIsFree(sessions, room, selectedDay, startMin, endMin)) : []);
  let normalizedQuery = $derived(query.trim().toLowerCase());
  let nowSelection = $derived(available ? resolveInitialSelection(data, nowInfo) : null);
  let viewingNow = $derived(Boolean(
    nowSelection &&
      selectedDay === nowSelection.day &&
      startMin === nowSelection.start &&
      endMin === nowSelection.end
  ));
  let matchingRooms = $derived(normalizedQuery
    ? roomList.filter((room) => room.toLowerCase().includes(normalizedQuery))
    : []);
  let visibleRooms = $derived(!available
    ? []
    : normalizedQuery
      ? [...matchingRooms].sort(
          (a, b) =>
            Number(roomIsFree(sessions, b, selectedDay, startMin, endMin)) -
            Number(roomIsFree(sessions, a, selectedDay, startMin, endMin))
        )
      : freeRooms);
  let daySessions = $derived(detailRoom && available
    ? roomSessionsForDay(sessions, detailRoom, selectedDay)
    : []);
  let blockingSessions = $derived(detailRoom && available
    ? roomSessionsInRange(sessions, detailRoom, selectedDay, startMin, endMin)
    : []);
  let detailFree = $derived(blockingSessions.length === 0);
  let reportOffline = $derived(fromCache || !$isOnline);
  let reportEndChoices = $derived(available ? endOptions(data, reportForm.start_min) : []);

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
    if (payload && payload.disponible) {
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
        throw new Error(errorMessage(payload, 'No se pudo cargar el horario de aulas'));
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
        if (data && data.disponible) {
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
    if (endMin <= startMin) endMin = Math.min(startMin + 60, data.fin_min);
    if (endMin > data.fin_min) endMin = data.fin_min;
    adjustedNotice = '';
    detailRoom = null;
  }

  function chooseEnd(raw) {
    const value = Number(raw);
    if (!Number.isFinite(value) || value <= startMin) return;
    endMin = Math.min(value, data.fin_min);
    adjustedNotice = '';
    detailRoom = null;
  }

  function quickDuration(hours) {
    if (!available) return;
    endMin = Math.min(startMin + hours * 60, data.fin_min);
    if (endMin <= startMin) endMin = Math.min(startMin + 60, data.fin_min);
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
    if (nextEnd <= value) nextEnd = Math.min(value + 60, data.fin_min);
    if (nextEnd > data.fin_min) nextEnd = data.fin_min;
    updateReport({ start_min: value, end_min: nextEnd });
  }

  async function submitReport() {
    if (reportBusy || reportOffline) return;
    reportBusy = true;
    reportError = '';
    try {
      const res = await api('/reportes-aula', {
        method: 'POST',
        body: {
          aula: reportForm.room,
          dia: Number(reportForm.day),
          inicio_min: Number(reportForm.start_min),
          fin_min: Number(reportForm.end_min),
          nota: reportForm.note,
          sitio_web: reportForm.website,
          token_turnstile: reportToken
        }
      });
      toast(res.mensaje || 'Reporte enviado. Quedará pendiente de revisión.', { type: 'success', duration: 3800 });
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

  let duration = $derived(endMin - startMin);
</script>

<header class="aulas-hero">
  <h1>Aulas libres</h1>
  <p class="sub">Aulas sin clase según el horario oficial.</p>
</header>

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
    <button class="btn-aqua" type="button" onclick={() => loadAulas()}>Reintentar</button>
  </div>
{:else if !available}
  <div class="state-card">
    <Icon name="info" size={26} />
    <h2>Horario no disponible</h2>
    <p>Todavía no hay un semestre activo con clases presenciales cargadas. No se asume ninguna aula como libre sin datos oficiales.</p>
    {#if data && data.semestre}
      <p class="state-meta">Semestre activo: {data.semestre}</p>
    {/if}
  </div>
{:else}
  <section class="controls-bar" aria-label="Elegir día y horario">
    <div class="day-scroll" role="group" aria-label="Día de consulta">
      {#each data.dias as day}
        <button
          class="day-chip"
          class:active={selectedDay === day}
          type="button"
          aria-pressed={selectedDay === day}
          onclick={() => chooseDay(day)}
        >
          {DAY_SHORT[day] || DAY_NAMES[day]}
        </button>
      {/each}
    </div>

    <div class="time-row">
      <label class="time-select">
        <span class="sr-only">Hora de inicio</span>
        <select value={String(startMin)} onchange={(e) => chooseStart(e.currentTarget.value)} aria-label="Hora de inicio">
          {#each blocks as block}
            <option value={String(block)}>{formatMinutes(block)}</option>
          {/each}
        </select>
      </label>
      <span class="time-sep" aria-hidden="true">–</span>
      <label class="time-select">
        <span class="sr-only">Hora de fin</span>
        <select value={String(endMin)} onchange={(e) => chooseEnd(e.currentTarget.value)} aria-label="Hora de fin">
          {#each endChoices as option}
            <option value={String(option)}>{formatMinutes(option)}</option>
          {/each}
        </select>
      </label>

      <div class="time-actions">
        <button
          class="now-chip"
          class:active={viewingNow}
          type="button"
          aria-pressed={viewingNow}
          onclick={goNow}
        >Ahora</button>
        <div class="duration-seg" role="group" aria-label="Duración">
          <button
            class:active={duration === 60}
            type="button"
            aria-pressed={duration === 60}
            onclick={() => quickDuration(1)}
          >1 h</button>
          <button
            class:active={duration === 120}
            type="button"
            aria-pressed={duration === 120}
            onclick={() => quickDuration(2)}
          >2 h</button>
        </div>
      </div>
    </div>
  </section>

  {#if fromCache || !$isOnline}
    <p class="offline-chip"><Icon name="wifi-off" size={13} /> Sin conexión · datos del {formatImportDate(data.importado_en)}</p>
  {/if}

  {#if adjustedNotice}
    <p class="adjusted-note" role="status">
      <Icon name="clock" size={14} />
      <span>{adjustedNotice}</span>
    </p>
  {/if}

  <section class="results-section" aria-live="polite">
    <div class="results-head">
      <h2>
        {DAY_NAMES[selectedDay]} · {formatTimeRange(startMin, endMin)}
        <span class="results-count">— {freeRooms.length} {freeRooms.length === 1 ? 'libre' : 'libres'}</span>
      </h2>
      <button class="icon-refresh" type="button" aria-label="Actualizar horario" title="Actualizar horario" disabled={refreshing} onclick={() => loadAulas(true)}>
        <Icon name="refresh" size={16} />
      </button>
    </div>

    <div class="search-field">
      <Icon name="search" size={17} />
      <input
        type="search"
        bind:value={query}
        placeholder="Buscar aula (ej. 101, L208)"
        aria-label="Buscar aula por código"
        autocomplete="off"
        autocapitalize="characters"
        spellcheck="false"
        enterkeyhint="search"
      />
      {#if query}
        <button class="clear-search" type="button" aria-label="Limpiar búsqueda" onclick={clearQuery}>
          <Icon name="close" size={15} />
        </button>
      {/if}
    </div>

    {#if normalizedQuery}
      <p class="search-hint">
        {#if visibleRooms.length}
          {visibleRooms.length} {visibleRooms.length === 1 ? 'aula' : 'aulas'} · toca una para ver su horario.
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
          <button
            class="room-chip"
            class:occupied={!roomFree}
            type="button"
            aria-label={`Aula ${room}, ${roomFree ? 'libre' : 'ocupada'}`}
            onclick={() => openRoom(room)}
          >
            <span class="room-code">{room}</span>
            {#if normalizedQuery && !roomFree}
              <span class="room-occupied">Ocupada</span>
            {/if}
          </button>
        {/each}
      </div>
    {/if}

    <button class="source-link" type="button" onclick={() => (sourceOpen = true)}>
      Fuente y limitaciones
    </button>
  </section>
{/if}

<Sheet
  open={Boolean(detailRoom)}
  title={detailRoom ? (reporting ? `Reportar ocupación · Aula ${detailRoom}` : `Aula ${detailRoom}`) : ''}
  on:close={closeDetail}
>
  {#if detailRoom && reporting}
    <form class="report-form" onsubmit={preventDefault(submitReport)}>
      <p class="report-intro">Tu reporte quedará pendiente de revisión del admin. No cambia la disponibilidad hasta que sea aprobado.</p>

      <div class="report-grid">
        <label class="report-field">
          <span>Aula</span>
          <select
            value={reportForm.room}
            onchange={(e) => updateReport({ room: e.currentTarget.value })}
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
            onchange={(e) => updateReport({ day: Number(e.currentTarget.value) })}
            disabled={reportBusy}
          >
            {#each data.dias as day}
              <option value={String(day)}>{DAY_NAMES[day]}</option>
            {/each}
          </select>
        </label>

        <label class="report-field">
          <span>De</span>
          <select
            value={String(reportForm.start_min)}
            onchange={(e) => updateReportStart(e.currentTarget.value)}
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
            onchange={(e) => updateReport({ end_min: Number(e.currentTarget.value) })}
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
          oninput={(e) => updateReport({ note: e.currentTarget.value })}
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
          oninput={(e) => updateReport({ website: e.currentTarget.value })}
        />
      </label>

      {#key reportKey}
        <Turnstile onToken={(t) => (reportToken = t)} />
      {/key}

      {#if reportError}
        <div class="report-error" role="alert">{reportError}</div>
      {/if}

      <div class="report-actions">
        <button class="report-cancel" type="button" disabled={reportBusy} onclick={() => (reporting = false)}>Volver</button>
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
            <div class="session-row blocking" class:manual={s.tipo === 'manual'}>
              <span class="session-time">{formatTimeRange(s.inicio_min, s.fin_min)}</span>
              {#if s.tipo === 'manual'}
                <span class="session-info">
                  <b>Ocupación reportada</b>
                  <small>{s.nota ? s.nota : 'Ajuste manual revisado por el admin.'}</small>
                </span>
              {:else}
                <span class="session-info">
                  <b>{s.materia}</b>
                  <small>
                    {#if s.grupo}Grupo {s.grupo}{/if}{#if s.grupo && s.profesor} · {/if}{s.profesor}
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
        <button class="report-btn" type="button" onclick={startReport}>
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
          {@const conflicts = s.inicio_min < endMin && s.fin_min > startMin}
          <div class="session-row" class:blocking={conflicts} class:manual={s.tipo === 'manual'}>
            <span class="session-time">{formatTimeRange(s.inicio_min, s.fin_min)}</span>
            {#if s.tipo === 'manual'}
              <span class="session-info">
                <b>Ocupación reportada</b>
                <small>{s.nota ? s.nota : 'Ajuste manual revisado por el admin.'}</small>
              </span>
            {:else}
              <span class="session-info">
                <b>{s.materia}</b>
                <small>
                  {#if s.grupo}Grupo {s.grupo}{/if}{#if s.grupo && s.profesor} · {/if}{s.profesor}
                  {#if s.modalidad && s.modalidad !== 'PRESENCIAL'} · {s.modalidad}{/if}
                </small>
              </span>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  {/if}
</Sheet>

<Sheet open={sourceOpen} title="Fuente y limitaciones" on:close={() => (sourceOpen = false)}>
  <div class="source-sheet">
    <div class="source-row">
      <span class="semester-pill">{data?.semestre}</span>
      <span>Actualizado {formatImportDate(data?.importado_en)}</span>
    </div>
    {#if data?.url_fuente && /^https?:\/\//i.test(data.url_fuente)}
      <a class="source-pdf" href={data.url_fuente} target="_blank" rel="noopener noreferrer">
        Ver PDF oficial <Icon name="external" size={14} />
      </a>
    {/if}
    <p class="source-note">
      La disponibilidad se calcula con el PDF oficial de horarios y las ocupaciones reportadas por estudiantes y revisadas por el admin. Clases extraordinarias, exámenes o cambios no publicados pueden alterar la disponibilidad real.
    </p>
    <p class="source-note">Los horarios se muestran en hora de Monterrey (America/Monterrey).</p>
  </div>
</Sheet>

<style>
  .aulas-hero {
    margin-bottom: 12px;
  }

  .aulas-hero h1 {
    margin: 0 0 4px;
    font-size: clamp(1.75rem, 4vw, 2.2rem);
    letter-spacing: -0.02em;
  }

  .sub {
    margin: 0;
    color: #3d242c;
    font-size: 0.88rem;
  }

  .controls-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    margin-bottom: 10px;
    border-radius: 14px;
    border: 2px solid #1d171a;
    background: linear-gradient(180deg, #fdf8f4 0%, #f1e5df 100%);
    box-shadow: 0 3px 0 rgba(59, 24, 39, 0.35), inset 0 1px 0 #fff;
  }

  .day-scroll {
    display: flex;
    gap: 6px;
    overflow-x: auto;
    padding-bottom: 2px;
    scrollbar-width: thin;
    min-width: 0;
  }

  .day-chip {
    flex: 0 0 auto;
    min-width: 48px;
    padding: 7px 11px;
    border-radius: 10px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #1d171a;
    font-weight: 700;
    font-size: 0.82rem;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(59, 24, 39, 0.3);
    transition: transform 0.1s ease, background 0.1s ease, color 0.1s ease;
  }

  .day-chip.active {
    background: linear-gradient(180deg, #3a3236 0%, #1c1719 100%);
    color: #ffe1ef;
    box-shadow: 0 2px 0 #a92568;
  }

  .day-chip:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .time-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-left: auto;
  }

  .time-select {
    display: flex;
  }

  .time-select select {
    min-width: 82px;
    min-height: 38px;
    padding: 6px 26px 6px 10px;
    border-radius: 10px;
    border: 2px solid #1d171a;
    background-color: #fff;
    color: #1d171a;
    font-family: var(--font-display);
    font-size: 0.85rem;
    letter-spacing: 0.4px;
    cursor: pointer;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
    border: 0;
  }

  .time-sep {
    color: #4b2e36;
    font-weight: 700;
  }

  .time-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-left: 4px;
  }

  .now-chip {
    min-height: 38px;
    padding: 7px 12px;
    border-radius: 10px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #1d171a;
    font-weight: 700;
    font-size: 0.8rem;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(59, 24, 39, 0.3);
    transition: transform 0.1s ease, background 0.1s ease, color 0.1s ease;
  }

  .now-chip.active {
    background: linear-gradient(180deg, #3a3236 0%, #1c1719 100%);
    color: #ffe1ef;
    box-shadow: 0 2px 0 #a92568;
  }

  .now-chip:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .duration-seg {
    display: inline-flex;
    border: 2px solid #1d171a;
    border-radius: 10px;
    overflow: hidden;
    background: #fff;
    box-shadow: 0 2px 0 rgba(59, 24, 39, 0.3);
  }

  .duration-seg button {
    min-height: 38px;
    padding: 7px 11px;
    border: 0;
    background: transparent;
    color: #1d171a;
    font-weight: 700;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .duration-seg button + button {
    border-left: 2px solid #1d171a;
  }

  .duration-seg button.active {
    background: #1d171a;
    color: #fff;
  }

  .offline-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    margin: 0 0 8px;
    padding: 4px 10px;
    border-radius: 999px;
    background: #5b4216;
    color: #fff3d2;
    font-size: 0.72rem;
    font-weight: 600;
  }

  .adjusted-note {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0 0 8px;
    font-size: 0.78rem;
    color: #4b2e36;
  }

  .adjusted-note :global(.icon) {
    flex: 0 0 auto;
    color: #6a3a4b;
  }

  .results-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }

  .results-head h2 {
    margin: 0;
    font-size: 1rem;
    text-transform: none;
    letter-spacing: 0;
    line-height: 1.3;
  }

  .results-count {
    font-weight: 500;
    color: #4b2e36;
  }

  .icon-refresh {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    border-radius: 9px;
    border: 2px solid #1d171a;
    background: #f5efe8;
    color: #2a1a1f;
    cursor: pointer;
  }

  .icon-refresh:disabled {
    opacity: 0.55;
  }

  .search-field {
    position: relative;
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 0 10px;
    margin-bottom: 8px;
    border-radius: 12px;
    border: 2px solid #1d171a;
    background: #fff;
    color: #2a1a1f;
    box-shadow: inset 0 2px 4px rgba(59, 24, 39, 0.1);
  }

  .search-field :global(.icon) {
    color: #6a3a4b;
  }

  .search-field input {
    flex: 1 1 auto;
    min-width: 0;
    min-height: 40px;
    padding: 7px 0;
    border: 0;
    background: transparent;
    color: #1d171a;
    font-size: 0.9rem;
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
    width: 26px;
    height: 26px;
    border: 0;
    border-radius: 7px;
    background: rgba(59, 29, 39, 0.1);
    color: #2a1a1f;
    cursor: pointer;
  }

  .search-hint {
    margin: 0 0 8px;
    font-size: 0.76rem;
    color: #4b2e36;
  }

  .room-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
    gap: 8px;
  }

  .room-chip {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-height: 46px;
    padding: 7px 6px;
    border-radius: 12px;
    border: 2px solid #175c46;
    background: #e6f5ec;
    color: #0b3527;
    cursor: pointer;
    box-shadow: 0 3px 0 rgba(14, 70, 51, 0.32);
    transition: transform 0.1s ease, box-shadow 0.1s ease;
  }

  .room-chip:hover {
    background: #d8efe2;
  }

  .room-chip:active {
    transform: translateY(2px);
    box-shadow: none;
  }

  .room-chip.occupied {
    border-color: #6a5a5e;
    background: #efe7e4;
    color: #5d4a50;
    box-shadow: 0 3px 0 rgba(59, 29, 39, 0.2);
  }

  .room-code {
    font-family: var(--font-display);
    font-size: 1rem;
    letter-spacing: 0.4px;
    line-height: 1.1;
    overflow-wrap: anywhere;
  }

  .room-occupied {
    font-size: 0.58rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    color: #6a2a3c;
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

  .source-link {
    display: block;
    margin: 18px auto 0;
    padding: 6px 8px;
    border: 0;
    background: none;
    color: #5a2a3c;
    font-size: 0.76rem;
    text-decoration: underline;
    cursor: pointer;
  }

  /* ----- Sheet de fuente ----- */

  .source-sheet {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .source-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 0.85rem;
    color: #332026;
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

  .source-pdf {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    align-self: flex-start;
    color: #5a1038;
    font-weight: 700;
    font-size: 0.85rem;
    text-decoration: none;
  }

  .source-pdf:hover {
    text-decoration: underline;
  }

  .source-note {
    margin: 0;
    font-size: 0.82rem;
    line-height: 1.5;
    color: #3d242c;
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
    .time-row {
      margin-left: 0;
      width: 100%;
    }

    .time-actions {
      margin-left: auto;
    }

    .room-grid {
      grid-template-columns: repeat(auto-fill, minmax(76px, 1fr));
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
    }
    .room-chip,
    .day-chip,
    .now-chip {
      transition: none;
    }
  }
</style>
