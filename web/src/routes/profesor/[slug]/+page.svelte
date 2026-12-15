<script>
  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { api, fmtAvg, fmtDate } from '$lib/api.js';
  import Turnstile from '$lib/Turnstile.svelte';
  import { siteConfig } from '$lib/stores.js';

  let slug = '';
  let professor = null;
  let reviews = [];
  let loading = true;
  let error = '';
  let message = '';
  let formError = '';
  let submitting = false;

  let rating = 8;
  let difficulty = 3;
  let wouldTakeAgain = '1';
  let subject = '';
  let period = 'Ago-Dic 2026';
  const periods = ['Ago-Dic 2026', 'Ene-Jun 2027'];
  let tags = '';
  let comment = '';
  let alias = '';
  let website = '';
  let turnstileToken = '';

  let reportOpen = null;
  let reportReason = 'Ofensivo o insultante';
  let reportDetails = '';
  let reportMsg = '';

  async function load() {
    loading = true;
    error = '';
    try {
      professor = await api(`/professors/${slug}`);
      const data = await api(`/professors/${slug}/reviews`);
      reviews = data.items || [];
      if (!subject && professor.subjects && professor.subjects.length) {
        subject = professor.subjects[0].name;
      }
    } catch (e) {
      error = e.message;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    slug = $page.params.slug;
    load();
  });

  async function submitReview() {
    formError = '';
    message = '';
    submitting = true;
    try {
      await api(`/professors/${slug}/reviews`, {
        method: 'POST',
        body: {
          rating: Number(rating),
          difficulty: Number(difficulty),
          would_take_again: Number(wouldTakeAgain),
          subject,
          period,
          tags: tags.split(',').map((t) => t.trim()).filter(Boolean),
          comment,
          alias,
          turnstile_token: turnstileToken,
          website
        }
      });
      message = 'Reseña publicada. Gracias por compartir tu experiencia.';
      comment = '';
      alias = '';
      tags = '';
      turnstileToken = '';
      await load();
    } catch (e) {
      formError = e.message;
    } finally {
      submitting = false;
    }
  }

  async function sendReport(reviewId) {
    reportMsg = '';
    try {
      await api(`/reviews/${reviewId}/report`, {
        method: 'POST',
        body: { reason: reportReason, details: reportDetails }
      });
      reportMsg = 'Reporte enviado. El equipo lo revisará.';
      reportOpen = null;
      reportDetails = '';
    } catch (e) {
      reportMsg = e.message;
    }
  }

  $: avg = professor ? fmtAvg(professor.average) : '';
  $: profSubjectNames = professor && professor.subjects ? professor.subjects.map((s) => s.name) : [];
  $: profSubjectSet = new Set(profSubjectNames);
  $: otherSubjects = $siteConfig.subjects.filter((s) => !profSubjectSet.has(s.name));

  function cleanTags(tags) {
    if (!Array.isArray(tags)) return [];
    return tags
      .map((t) => String(t).trim())
      .filter((t) => t && !/^[-–—_.\s]+$/.test(t));
  }
</script>

<svelte:head><title>{professor ? professor.name + ' | Bisontontos' : 'Profesor | Bisontontos'}</title></svelte:head>

{#if loading}
  <p>Cargando perfil...</p>
{:else if error}
  <div class="error-box">{error}</div>
  <p><a href="/">Volver al directorio</a></p>
{:else if professor}
  <p class="back-link"><a href="/">← Volver al directorio</a></p>
  <div class="prof-head">
    <div>
      <h1>{professor.name}</h1>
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
    <div style="display:flex; flex-wrap:wrap; gap:6px; margin: 8px 0 4px;">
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
    <div class="table-scroll">
      <table class="admin-table">
        <thead><tr><th>Materia</th><th>Grupo</th><th>Horario</th><th>Modalidad</th><th>Semestre</th></tr></thead>
        <tbody>
          {#each professor.courses.slice(0, 30) as c}
            <tr>
              <td>{c.subject}</td>
              <td>{c.group_name}</td>
              <td>{c.schedule}</td>
              <td>{c.modality}</td>
              <td>{c.semester}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if professor.courses.length > 30}
      <p class="hint">Mostrando 30 de {professor.courses.length} grupos.</p>
    {/if}
  {/if}

  <h2>Escribir una reseña</h2>
  <form on:submit|preventDefault={submitReview}>
    <div class="form-grid">
      <div>
        <label class="field" for="rating">Calidad general (1 a 10)</label>
        <select id="rating" bind:value={rating}>
          {#each Array.from({ length: 10 }, (_, i) => 10 - i) as n}
            <option value={n}>{n}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="field" for="difficulty">Dificultad (1 a 5)</label>
        <select id="difficulty" bind:value={difficulty}>
          {#each [1, 2, 3, 4, 5] as n}
            <option value={n}>{n}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="field" for="subject">Materia (opcional)</label>
        <select id="subject" bind:value={subject}>
          <option value="">Selecciona una materia</option>
          {#if profSubjectNames.length}
            <optgroup label="Materias de este profesor">
              {#each profSubjectNames as name}
                <option value={name}>{name}</option>
              {/each}
            </optgroup>
          {/if}
          {#if otherSubjects.length}
            <optgroup label="Todas las materias">
              {#each otherSubjects as s}
                <option value={s.name}>{s.name}</option>
              {/each}
            </optgroup>
          {/if}
        </select>
      </div>
      <div>
        <label class="field" for="period">Periodo</label>
        <select id="period" bind:value={period}>
          {#each periods as p}
            <option value={p}>{p}</option>
          {/each}
        </select>
      </div>
    </div>

    <span class="field-label">¿Lo recomiendas?</span>
    <div style="display:flex; gap:16px; flex-wrap:wrap;">
      <label><input type="radio" name="recommend" value="1" bind:group={wouldTakeAgain} /> Sí</label>
      <label><input type="radio" name="recommend" value="0" bind:group={wouldTakeAgain} /> No</label>
    </div>

    <label class="field" for="tags">Etiquetas separadas por coma (opcional)</label>
    <input id="tags" type="text" bind:value={tags} placeholder="Ej. explica bien, estricto, buen material" />

    <label class="field" for="comment">Comentario (20 a 2000 caracteres)</label>
    <textarea id="comment" bind:value={comment} placeholder="Cuenta tu experiencia con el profesor. No incluyas nombres de otras personas, correos, teléfonos ni enlaces." maxlength="2000" required></textarea>

    <label class="field" for="alias">Alias (opcional, si lo dejas vacío sale como Anónimo)</label>
    <input id="alias" type="text" bind:value={alias} maxlength="40" placeholder="Anónimo" />

    <input type="text" bind:value={website} tabindex="-1" autocomplete="off" style="position:absolute;left:-9999px" aria-hidden="true" />

    <Turnstile onToken={(t) => (turnstileToken = t)} />

    {#if formError}<div class="error-box">{formError}</div>{/if}
    {#if message}<div class="ok-box">{message}</div>{/if}

    <button class="btn" type="submit" disabled={submitting}>{submitting ? 'Publicando...' : 'Publicar reseña anónima'}</button>
  </form>

  <h2>Reseñas ({reviews.length})</h2>
  {#if reportMsg}<div class="ok-box">{reportMsg}</div>{/if}
  {#if reviews.length === 0}
    <p>Todavía no hay reseñas de este profesor. Sé la primera persona en escribir una.</p>
  {/if}

  {#each reviews as r (r.id)}
    {@const tags = cleanTags(r.tags)}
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

      <p class="body">{r.comment}</p>

      {#if tags.length}
        <div class="review-tags">{#each tags as t}<span>#{t}</span>{/each}</div>
      {/if}

      <div class="review-actions">
        {#if r.source === 'misprofesores' && r.source_url}
          <a href={r.source_url} target="_blank" rel="noopener noreferrer">Ver reseña original</a>
        {/if}
        <button class="link-btn" type="button" on:click={() => (reportOpen = reportOpen === r.id ? null : r.id)}>Reportar</button>
      </div>

      {#if reportOpen === r.id}
        <div class="lead-box" style="margin-top:10px;">
          <label class="field" for={`reason-${r.id}`}>Motivo</label>
          <select id={`reason-${r.id}`} bind:value={reportReason}>
            <option>Ofensivo o insultante</option>
            <option>Datos personales o acoso</option>
            <option>Spam o publicidad</option>
            <option>Contenido falso</option>
            <option>Otro</option>
          </select>
          <label class="field" for={`details-${r.id}`}>Detalles (opcional)</label>
          <input id={`details-${r.id}`} type="text" bind:value={reportDetails} maxlength="500" />
          <div style="margin-top:10px;">
            <button class="btn small" type="button" on:click={() => sendReport(r.id)}>Enviar reporte</button>
          </div>
        </div>
      {/if}
    </article>
  {/each}
{/if}
