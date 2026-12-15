<script>
  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { api, fmtAvg, fmtDate } from '$lib/api.js';
  import Icon from '$lib/Icon.svelte';
  import Sheet from '$lib/Sheet.svelte';
  import PullToRefresh from '$lib/PullToRefresh.svelte';
  import ReviewSheet from '$lib/ReviewSheet.svelte';
  import Turnstile from '$lib/Turnstile.svelte';
  import { haptic, toast } from '$lib/ui.js';

  let slug = '';
  let professor = null;
  let reviews = [];
  let loading = true;
  let error = '';

  let reviewOpen = false;
  let reportTarget = null;
  let reportReason = 'Ofensivo o insultante';
  let reportDetails = '';
  let reportError = '';
  let reportToken = '';
  let reportKey = 0;
  let reporting = false;
  let expanded = {};
  let shareFallbackOpen = false;
  let shareUrl = '';
  let shareInputEl = null;

  async function load(silent = false) {
    if (!silent && !professor) loading = true;
    if (!silent) error = '';
    try {
      const [prof, data] = await Promise.all([
        api(`/professors/${slug}`),
        api(`/professors/${slug}/reviews`)
      ]);
      professor = prof;
      reviews = data.items || [];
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
    const title = `${professor.name} | Bisontontos`;
    if (navigator.share) {
      try {
        await navigator.share({ title, text: `Reseñas de ${professor.name} en Bisontontos`, url });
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
      await api(`/reviews/${reportTarget.id}/report`, {
        method: 'POST',
        body: { reason: reportReason, details: reportDetails, turnstile_token: reportToken }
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

  $: avg = professor ? fmtAvg(professor.average) : '';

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
</script>

<svelte:head><title>{professor ? professor.name + ' | Bisontontos' : 'Profesor | Bisontontos'}</title></svelte:head>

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
    <button class="btn dark small" type="button" on:click={() => load()}>Reintentar</button>
  </div>
  <p><a href="/">Volver al directorio</a></p>
{:else if professor}
  <PullToRefresh onRefresh={refreshProfile}>
    <div class="profile-page">
      <p class="back-link desktop-back"><a href="/">← Volver al directorio</a></p>

      <div class="prof-head">
        <div class="prof-title-block">
          <div class="prof-title-row">
            <h1>{professor.name}</h1>
            <button class="share-btn" type="button" on:click={shareProfile} aria-label={`Compartir perfil de ${professor.name}`}>
              <Icon name="share" size={19} />
              <span>Compartir</span>
            </button>
          </div>
          {#if professor.verified}
            <span class="badge ok">Verificado</span>
          {/if}
        </div>
        <div class="prof-score">
          <b>{avg}</b>
          <span>{professor.review_count} {professor.review_count === 1 ? 'reseña' : 'reseñas'}</span>
        </div>
      </div>

      <h2>Materias</h2>
      {#if professor.subjects && professor.subjects.length}
        <div class="subject-tags">
          {#each professor.subjects as s}
            <span class="tag" title={s.inferred ? 'Inferida a partir de las reseñas' : `Horario oficial (${s.official_count} grupo(s))`}>
              {s.name}
              {#if s.inferred}<small style="opacity:0.75"> (inferida)</small>{/if}
            </span>
          {/each}
        </div>
      {:else}
        <p class="hint">Todavía no hay materias asociadas a este profesor.</p>
      {/if}

      {#if !professor.verified}
        <div class="lead-box">
          Este profesor todavía no aparece en el PDF oficial de horarios. Puedes reseñarlo igual, pero su información puede estar incompleta o duplicada.
        </div>
      {/if}

      {#if professor.courses && professor.courses.length}
        <h2>Grupos en horarios oficiales</h2>
        <div class="table-scroll desktop-courses">
          <table class="admin-table">
            <thead><tr><th>Materia</th><th>Grupo</th><th>Horario</th><th>Modalidad</th><th>Semestre</th></tr></thead>
            <tbody>
              {#each professor.courses.slice(0, 30) as c}
                <tr>
                  <td>{c.canonical_subject || c.subject}</td>
                  <td>{c.group_name}</td>
                  <td>{c.schedule}</td>
                  <td>{c.modality}</td>
                  <td>{c.semester}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <div class="mobile-courses">
          {#each professor.courses.slice(0, 30) as c}
            <article class="course-card">
              <div class="course-card-head">
                <strong>{c.canonical_subject || c.subject}</strong>
                <span class="course-group">Grupo {c.group_name}</span>
              </div>
              <div class="course-schedule">
                <Icon name="clock" size={16} />
                <span>{c.schedule}</span>
              </div>
              <div class="course-meta">
                <span>{c.modality}</span>
                <span>{c.semester}</span>
              </div>
            </article>
          {/each}
        </div>
        {#if professor.courses.length > 30}
          <p class="hint">Mostrando 30 de {professor.courses.length} grupos.</p>
        {/if}
      {/if}

      <div class="profile-cta">
        <button class="btn cta-review" type="button" on:click={() => (reviewOpen = true)}>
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

      {#each reviews as r (r.id)}
        {@const tags = cleanTags(r.tags)}
        {@const long = isLongReview(r.comment)}
        {@const isExpanded = Boolean(expanded[r.id])}
        <article class="review">
          <div class="review-head">
            <strong>{r.alias || 'Anónimo'}</strong>
            <span>{fmtDate(r.created_at)}</span>
            {#if r.source === 'misprofesores'}
              <span>Importada de MisProfesores</span>
            {/if}
            {#if r.status === 'hidden'}
              <span class="badge hidden">Oculta</span>
            {/if}
          </div>

          <div class="review-meta">
            {#if r.rating !== null}<span>Calidad {r.rating}/10</span>{/if}
            {#if r.difficulty !== null}<span>Dificultad {r.difficulty}/5</span>{/if}
            {#if r.would_take_again !== null}
              <span>{r.would_take_again ? 'Sí lo recomienda' : 'No lo recomienda'}</span>
            {/if}
            {#if r.canonical_subject}<span>{r.canonical_subject}</span>{/if}
            {#if r.period}<span>{r.period}</span>{/if}
          </div>

          <p class="body review-body" class:collapsed={long && !isExpanded} id={`review-body-${r.id}`}>{r.comment}</p>
          {#if long}
            <button
              class="link-btn read-more"
              type="button"
              aria-expanded={isExpanded}
              aria-controls={`review-body-${r.id}`}
              on:click={() => toggleExpanded(r.id)}
            >
              {isExpanded ? 'Leer menos' : 'Leer más'}
              <Icon name="chevron-down" size={15} />
            </button>
          {/if}

          {#if tags.length}
            <div class="review-tags">{#each tags as t}<span>#{t}</span>{/each}</div>
          {/if}

          <div class="review-actions">
            {#if r.source === 'misprofesores' && r.source_url}
              <a href={r.source_url} target="_blank" rel="noopener noreferrer">Ver reseña original</a>
            {/if}
            <button class="link-btn report-btn" type="button" on:click={() => openReport(r)}>
              <Icon name="flag" size={15} />
              Reportar
            </button>
          </div>
        </article>
      {/each}
    </div>
  </PullToRefresh>

  <ReviewSheet open={reviewOpen} {professor} on:published={onReviewPublished} on:close={() => (reviewOpen = false)} />

  <Sheet open={Boolean(reportTarget)} title="Reportar reseña" on:close={closeReport} beforeClose={() => !reporting}>
    {#if reportTarget}
      <form class="report-form" on:submit|preventDefault={sendReport}>
        <p class="report-context">
          Reseña de <strong>{reportTarget.alias || 'Anónimo'}</strong> · {fmtDate(reportTarget.created_at)}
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
          <button class="btn dark" type="button" disabled={reporting} on:click={closeReport}>Cancelar</button>
          <button class="btn" type="submit" disabled={reporting}>{reporting ? 'Enviando…' : 'Enviar reporte'}</button>
        </div>
      </form>
    {/if}
  </Sheet>

  <Sheet open={shareFallbackOpen} title="Compartir perfil" on:close={() => (shareFallbackOpen = false)}>
    <p class="share-lead">Copia este enlace para compartir el perfil de <strong>{professor.name}</strong>:</p>
    <input
      class="share-url-input"
      type="text"
      readonly
      value={shareUrl}
      bind:this={shareInputEl}
      on:focus={selectShareInput}
      on:click={selectShareInput}
      aria-label="Enlace del perfil"
    />
    <p class="hint">Mantén presionado el enlace para copiarlo manualmente si el botón no funciona.</p>
    <div class="report-actions">
      <button class="btn dark" type="button" on:click={() => (shareFallbackOpen = false)}>Cerrar</button>
      <button class="btn" type="button" on:click={retryCopyShare}>Copiar enlace</button>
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
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 5px;
  }

  .prof-title-row h1 {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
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

  .subject-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 8px 0 4px;
  }
  .subject-tags .tag { margin: 0; }

  .mobile-courses { display: none; }

  .course-card {
    background: rgba(255, 255, 255, 0.42);
    border: 1px solid rgba(90, 40, 55, 0.3);
    border-radius: 13px;
    padding: 12px 13px;
    margin-bottom: 9px;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.5);
  }

  .course-card-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
    margin-bottom: 7px;
  }
  .course-card-head strong { font-size: 0.94rem; line-height: 1.3; }

  .course-group {
    flex: 0 0 auto;
    padding: 3px 8px;
    border-radius: 999px;
    background: #2f2f2f;
    color: #fff;
    font-size: 0.72rem;
    font-weight: 700;
    white-space: nowrap;
  }

  .course-schedule {
    display: flex;
    align-items: flex-start;
    gap: 7px;
    font-size: 0.86rem;
    font-weight: 600;
    color: #35242a;
    line-height: 1.4;
  }
  .course-schedule :global(.icon) { margin-top: 2px; color: #7a1046; }

  .course-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin-top: 6px;
    font-size: 0.78rem;
    color: #5a3c46;
  }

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
    .desktop-courses { display: none; }
    .mobile-courses { display: block; margin-top: 4px; }
    .share-btn {
      width: 44px;
      height: 44px;
      padding: 0;
      border-radius: 50%;
      background: rgba(255, 255, 255, 0.52);
    }
    .share-btn span { display: none; }
    .prof-head { flex-direction: row; align-items: flex-start; gap: 12px; }
    .prof-score { flex: 0 0 auto; text-align: right; }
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
