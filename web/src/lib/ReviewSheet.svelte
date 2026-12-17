<script>
  import { run, preventDefault } from 'svelte/legacy';

  import { createEventDispatcher, onDestroy } from 'svelte';
  import { api } from './api.js';
  import { appState } from './stores.svelte.js';
  import Sheet from './Sheet.svelte';
  import Icon from './Icon.svelte';
  import Turnstile from './Turnstile.svelte';
  import { confirmSheet, haptic, toast } from './ui.svelte.js';
  import { readSession, writeSession, removeSession } from './prefs.js';

  /**
   * @typedef {Object} Props
   * @property {boolean} [open]
   * @property {any} [professor]
   */

  /** @type {Props} */
  let { open = false, professor = null } = $props();

  const dispatch = createEventDispatcher();
  const periods = ['Ago-Dic 2026', 'Ene-Jun 2027'];
  const qualityOptions = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
  const difficultyOptions = [1, 2, 3, 4, 5];

  let rating = $state(null);
  let difficulty = $state(null);
  let wouldTakeAgain = $state('');
  let subject = $state('');
  let period = $state(periods[0]);
  let tags = $state('');
  let comment = $state('');
  let alias = $state('');
  let website = $state('');
  let turnstileToken = $state('');
  let submitting = $state(false);
  let formError = $state('');
  let fieldErrors = $state({});
  let initialized = $state(false);
  let wasOpen = $state(false);
  let submitted = $state(false);
  let draftTimer = null;




  function defaults() {
    return {
      rating: null,
      difficulty: null,
      wouldTakeAgain: '',
      subject: profSubjectNames[0] || '',
      period: periods[0],
      tags: '',
      comment: '',
      alias: ''
    };
  }

  function applyFields(values) {
    rating = values.rating ?? null;
    difficulty = values.difficulty ?? null;
    wouldTakeAgain = values.wouldTakeAgain === '1' || values.wouldTakeAgain === '0' ? values.wouldTakeAgain : '';
    subject = typeof values.subject === 'string' ? values.subject : '';
    period = periods.includes(values.period) ? values.period : periods[0];
    tags = typeof values.tags === 'string' ? values.tags : '';
    comment = typeof values.comment === 'string' ? values.comment.slice(0, 2000) : '';
    alias = typeof values.alias === 'string' ? values.alias.slice(0, 40) : '';
  }

  function openSession() {
    submitted = false;
    formError = '';
    fieldErrors = {};
    turnstileToken = '';
    website = '';
    const base = defaults();
    const saved = readSession(draftKey, null);
    if (saved && typeof saved === 'object') {
      applyFields({
        ...base,
        rating: qualityOptions.includes(Number(saved.rating)) ? Number(saved.rating) : null,
        difficulty: difficultyOptions.includes(Number(saved.difficulty)) ? Number(saved.difficulty) : null,
        wouldTakeAgain: saved.wouldTakeAgain,
        subject: allSubjectNames.includes(saved.subject) ? saved.subject : base.subject,
        period: saved.period,
        tags: saved.tags,
        comment: saved.comment,
        alias: saved.alias
      });
    } else {
      applyFields(base);
    }
    initialized = true;
  }

  function hasContent() {
    const base = defaults();
    return (
      rating !== null ||
      difficulty !== null ||
      wouldTakeAgain !== '' ||
      tags.trim() !== '' ||
      comment.trim() !== '' ||
      alias.trim() !== '' ||
      subject !== base.subject ||
      period !== base.period
    );
  }

  function saveDraftNow() {
    if (!draftKey || submitted || !hasContent()) {
      if (draftKey && !submitted) removeSession(draftKey);
      return;
    }
    writeSession(draftKey, {
      rating,
      difficulty,
      wouldTakeAgain,
      subject,
      period,
      tags,
      comment,
      alias
    });
  }

  function scheduleDraftSave() {
    clearTimeout(draftTimer);
    draftTimer = setTimeout(saveDraftNow, 160);
  }

  function flushDraft() {
    clearTimeout(draftTimer);
    draftTimer = null;
  }

  function selectQuality(n) {
    rating = n;
    fieldErrors = { ...fieldErrors, rating: '' };
    haptic(6);
  }

  function selectDifficulty(n) {
    difficulty = n;
    fieldErrors = { ...fieldErrors, difficulty: '' };
    haptic(6);
  }

  function selectRecommend(value) {
    wouldTakeAgain = value;
    fieldErrors = { ...fieldErrors, wouldTakeAgain: '' };
    haptic(6);
  }

  function validate() {
    const errors = {};
    if (!qualityOptions.includes(Number(rating))) errors.rating = 'Elige una calidad del 1 al 10.';
    if (!difficultyOptions.includes(Number(difficulty))) errors.difficulty = 'Elige una dificultad del 1 al 5.';
    if (wouldTakeAgain !== '1' && wouldTakeAgain !== '0') errors.wouldTakeAgain = 'Indica si recomiendas al profesor.';
    const cleanComment = comment.trim();
    if (cleanComment.length < 20) errors.comment = 'Escribe al menos 20 caracteres.';
    else if (cleanComment.length > 2000) errors.comment = 'El comentario no puede pasar de 2000 caracteres.';
    fieldErrors = errors;
    return Object.keys(errors).length === 0;
  }

  async function submit() {
    if (submitting) return;
    formError = '';
    if (!validate()) {
      haptic([10, 40, 10]);
      requestAnimationFrame(() => {
        const firstError = document.querySelector('.review-form .field-error');
        if (firstError) firstError.scrollIntoView({ behavior: 'smooth', block: 'center' });
      });
      return;
    }
    submitting = true;
    try {
      await api(`/profesores/${professor.slug}/resenas`, {
        method: 'POST',
        body: {
          calificacion: Number(rating),
          dificultad: Number(difficulty),
          volveria_a_tomar: Number(wouldTakeAgain),
          materia: subject,
          periodo: period,
          etiquetas: tags.split(',').map((t) => t.trim()).filter(Boolean),
          comentario: comment.trim(),
          alias: alias.trim(),
          token_turnstile: turnstileToken,
          sitio_web: website
        }
      });
      submitted = true;
      clearTimeout(draftTimer);
      removeSession(draftKey);
      haptic(14);
      toast('Reseña publicada. Gracias por compartir tu experiencia.', { type: 'success', duration: 3600 });
      dispatch('published');
    } catch (e) {
      formError = e.message || 'No se pudo publicar la reseña. Intenta de nuevo.';
      haptic([12, 40, 12]);
    } finally {
      submitting = false;
    }
  }

  async function guardClose() {
    flushDraft();
    saveDraftNow();
    if (submitted || !hasContent()) return true;
    const discard = await confirmSheet({
      title: '¿Descartar tu reseña?',
      message: 'Tienes cambios sin publicar. Si cierras ahora, se borrará el borrador de esta sesión.',
      confirmLabel: 'Descartar',
      cancelLabel: 'Seguir escribiendo',
      danger: true
    });
    if (discard) {
      clearTimeout(draftTimer);
      removeSession(draftKey);
      applyFields(defaults());
      submitted = true;
      return true;
    }
    return false;
  }

  function forwardClose(event) {
    dispatch('close', event.detail);
  }

  onDestroy(() => clearTimeout(draftTimer));
  let draftKey = $derived(professor ? `bt_review_draft:${professor.slug}` : '');
  let profSubjectNames = $derived(professor && professor.materias ? professor.materias.map((s) => s.nombre) : []);
  let profSubjectSet = $derived(new Set(profSubjectNames));
  let otherSubjects = $derived((appState.config.materias || []).filter((s) => !profSubjectSet.has(s.nombre)));
  let allSubjectNames = $derived([...profSubjectNames, ...otherSubjects.map((s) => s.nombre)]);
  run(() => {
    if (open && professor && !wasOpen) {
      wasOpen = true;
      openSession();
    } else if (!open && wasOpen) {
      wasOpen = false;
      flushDraft();
      initialized = false;
    }
  });
  run(() => {
    if (open && initialized && !submitted) {
      // Dependencias explícitas para guardar el borrador cuando cambie cualquier campo.
      rating;
      difficulty;
      wouldTakeAgain;
      subject;
      period;
      tags;
      comment;
      alias;
      scheduleDraftSave();
    }
  });
</script>

<Sheet open={open} title="Escribir reseña" fullscreen on:close={forwardClose} beforeClose={guardClose}>
  {#if professor}
    <form class="review-form" onsubmit={preventDefault(submit)} novalidate>
      <div class="review-for">
        <span class="review-for-label">Reseña anónima para</span>
        <strong>{professor.nombre}</strong>
      </div>

      <fieldset class="rating-block" class:has-error={fieldErrors.rating}>
        <legend>
          Calidad general
          <small>1 a 10 · obligatorio</small>
        </legend>
        <div class="quality-grid" role="group" aria-label="Calidad general del 1 al 10">
          {#each qualityOptions as n}
            <button
              class="rating-pill"
              class:active={rating === n}
              type="button"
              aria-pressed={rating === n}
              onclick={() => selectQuality(n)}
            >{n}</button>
          {/each}
        </div>
        {#if fieldErrors.rating}<p class="field-error">{fieldErrors.rating}</p>{/if}
      </fieldset>

      <fieldset class="rating-block" class:has-error={fieldErrors.difficulty}>
        <legend>
          Dificultad
          <small>1 a 5 · obligatorio</small>
        </legend>
        <div class="difficulty-grid" role="group" aria-label="Dificultad del 1 al 5">
          {#each difficultyOptions as n}
            <button
              class="rating-pill"
              class:active={difficulty === n}
              type="button"
              aria-pressed={difficulty === n}
              onclick={() => selectDifficulty(n)}
            >{n}</button>
          {/each}
        </div>
        {#if fieldErrors.difficulty}<p class="field-error">{fieldErrors.difficulty}</p>{/if}
      </fieldset>

      <fieldset class="rating-block" class:has-error={fieldErrors.wouldTakeAgain}>
        <legend>
          ¿Lo recomiendas?
          <small>obligatorio</small>
        </legend>
        <div class="recommend-grid" role="group" aria-label="¿Recomiendas a este profesor?">
          <button class="segment-btn" class:active={wouldTakeAgain === '1'} type="button" aria-pressed={wouldTakeAgain === '1'} onclick={() => selectRecommend('1')}>
            Sí, lo recomiendo
          </button>
          <button class="segment-btn" class:active={wouldTakeAgain === '0'} type="button" aria-pressed={wouldTakeAgain === '0'} onclick={() => selectRecommend('0')}>
            No lo recomiendo
          </button>
        </div>
        {#if fieldErrors.wouldTakeAgain}<p class="field-error">{fieldErrors.wouldTakeAgain}</p>{/if}
      </fieldset>

      <div class="form-grid review-selects">
        <div>
          <label class="field" for="review-subject">Materia (opcional)</label>
          <select id="review-subject" bind:value={subject}>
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
                  <option value={s.nombre}>{s.nombre}</option>
                {/each}
              </optgroup>
            {/if}
          </select>
        </div>
        <div>
          <label class="field" for="review-period">Periodo</label>
          <select id="review-period" bind:value={period}>
            {#each periods as p}
              <option value={p}>{p}</option>
            {/each}
          </select>
        </div>
      </div>

      <label class="field" for="review-tags">Etiquetas separadas por coma (opcional)</label>
      <input id="review-tags" type="text" bind:value={tags} placeholder="Ej. explica bien, estricto, buen material" autocomplete="off" />

      <div class="label-row">
        <label class="field" for="review-comment">Comentario</label>
        <span class="char-count" class:over={comment.length >= 2000}>{comment.length}/2000</span>
      </div>
      <textarea
        id="review-comment"
        class:has-error={fieldErrors.comment}
        bind:value={comment}
        placeholder="Cuenta tu experiencia con el profesor. No incluyas nombres de otras personas, correos, teléfonos ni enlaces."
        maxlength="2000"
        rows="6"
        enterkeyhint="enter"
      ></textarea>
      <p class="hint">Entre 20 y 2000 caracteres. Tu reseña se publica como anónima.</p>
      {#if fieldErrors.comment}<p class="field-error">{fieldErrors.comment}</p>{/if}

      <label class="field" for="review-alias">Alias (opcional)</label>
      <input id="review-alias" type="text" bind:value={alias} maxlength="40" placeholder="Si lo dejas vacío sale como Anónimo" autocomplete="off" autocapitalize="sentences" />

      <input type="text" bind:value={website} tabindex="-1" autocomplete="off" style="position:absolute;left:-9999px" aria-hidden="true" />

      <Turnstile onToken={(t) => (turnstileToken = t)} />

      {#if formError}
        <div class="error-box inline-error" role="alert">
          <span>{formError}</span>
        </div>
      {/if}

      <div class="submit-dock">
        <button class="btn publish-btn" type="submit" disabled={submitting}>
          {#if submitting}<span class="btn-spinner" aria-hidden="true"></span>{/if}
          {submitting ? 'Publicando…' : 'Publicar reseña anónima'}
        </button>
        <p class="dock-note"><Icon name="lock" size={13} /> No guardamos tu identidad.</p>
      </div>
    </form>
  {/if}
</Sheet>

<style>
  .review-form {
    display: flex;
    flex-direction: column;
    padding-bottom: 2px;
  }

  .review-for {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 10px 13px;
    margin-bottom: 14px;
    border-radius: 12px;
    background: rgba(255, 63, 154, 0.09);
    border: 1px solid rgba(122, 16, 70, 0.18);
  }

  .review-for-label {
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    font-weight: 700;
    color: #7a3f59;
  }

  .review-for strong {
    font-size: 1rem;
    line-height: 1.3;
  }

  .rating-block {
    border: 0;
    padding: 0;
    margin: 0 0 15px;
    min-width: 0;
  }

  .rating-block legend {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    padding: 0;
    margin-bottom: 7px;
    font-weight: 700;
    font-size: 0.9rem;
  }

  .rating-block legend small {
    font-weight: 500;
    font-size: 0.74rem;
    color: #6a4b56;
  }

  .quality-grid {
    display: grid;
    grid-template-columns: repeat(10, minmax(0, 1fr));
    gap: 4px;
  }

  .difficulty-grid {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 6px;
  }

  .rating-pill {
    min-width: 0;
    height: 46px;
    padding: 0;
    border-radius: 11px;
    border: 1.5px solid #3b242c;
    background: #fffaf5;
    color: #2a1b20;
    font-family: var(--font-base);
    font-size: 0.92rem;
    font-weight: 700;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(59, 36, 44, 0.28);
    -webkit-tap-highlight-color: transparent;
    transition: transform 0.1s ease, background 0.12s ease;
  }

  .rating-pill:active {
    transform: translateY(1px) scale(0.97);
    box-shadow: none;
  }

  .rating-pill.active {
    border-color: #5a0f38;
    background: linear-gradient(180deg, #ff9bd0 0%, #ff3f9a 52%, #cf1f75 100%);
    color: #fff;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.7), 0 2px 0 #4b0c29;
    text-shadow: 0 1px 0 rgba(80, 10, 45, 0.5);
  }

  .recommend-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }

  .segment-btn {
    min-height: 48px;
    padding: 8px 10px;
    border-radius: 12px;
    border: 1.5px solid #3b242c;
    background: #fffaf5;
    color: #2a1b20;
    font-family: var(--font-base);
    font-size: 0.86rem;
    font-weight: 700;
    line-height: 1.2;
    cursor: pointer;
    box-shadow: 0 2px 0 rgba(59, 36, 44, 0.28);
    -webkit-tap-highlight-color: transparent;
  }
  .segment-btn:active { transform: translateY(1px) scale(0.98); box-shadow: none; }
  .segment-btn.active {
    border-color: #5a0f38;
    background: linear-gradient(180deg, #ff9bd0 0%, #ff3f9a 52%, #cf1f75 100%);
    color: #fff;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.7), 0 2px 0 #4b0c29;
  }

  .rating-block.has-error .quality-grid,
  .rating-block.has-error .difficulty-grid,
  .rating-block.has-error .recommend-grid {
    padding: 4px;
    margin: -4px;
    border-radius: 14px;
    box-shadow: 0 0 0 2px #b42323;
  }

  .field-error {
    margin: 7px 0 0;
    color: #8f1414;
    font-size: 0.8rem;
    font-weight: 600;
  }

  .review-selects { margin-bottom: 2px; }

  .label-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 10px;
  }

  .char-count {
    font-size: 0.74rem;
    color: #6a4b56;
    font-variant-numeric: tabular-nums;
  }
  .char-count.over { color: #a31313; font-weight: 700; }

  textarea.has-error { border-color: #b42323; box-shadow: 0 0 0 2px rgba(180, 35, 35, 0.28); }

  .review-form textarea { min-height: 150px; }

  .inline-error { margin-top: 4px; }

  .submit-dock {
    position: sticky;
    bottom: -20px;
    z-index: 5;
    margin: 16px -20px -20px;
    padding: 12px 20px calc(12px + env(safe-area-inset-bottom, 0px));
    background: linear-gradient(180deg, rgba(251, 245, 241, 0.9) 0%, #fbf5f1 38%);
    border-top: 1px solid rgba(59, 36, 44, 0.16);
  }

  .publish-btn {
    width: 100%;
    min-height: 50px;
    font-size: 0.95rem;
    gap: 8px;
  }

  .dock-note {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    margin: 8px 0 0;
    font-size: 0.72rem;
    color: #5f444d;
  }

  .btn-spinner {
    width: 16px;
    height: 16px;
    border-radius: 50%;
    border: 2px solid rgba(255, 255, 255, 0.4);
    border-top-color: #fff;
    animation: btn-spin 0.7s linear infinite;
  }

  @keyframes btn-spin { to { transform: rotate(360deg); } }

  @media (max-width: 420px) {
    .quality-grid { gap: 3px; }
    .rating-pill { height: 44px; font-size: 0.86rem; border-radius: 9px; }
  }

  @media (min-width: 861px) {
    .submit-dock {
      bottom: -22px;
      margin: 16px -20px -22px;
      padding-bottom: 12px;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .btn-spinner { animation-duration: 2s; }
  }
</style>
