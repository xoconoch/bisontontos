<script>
  import { run, preventDefault, createBubbler } from 'svelte/legacy';

  const bubble = createBubbler();
  import { createEventDispatcher, onDestroy, onMount, tick } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, fmtAvg } from '$lib/api.js';
  import Turnstile from '$lib/Turnstile.svelte';
  import Icon from '$lib/Icon.svelte';
  import { haptic, toast } from '$lib/ui.svelte.js';

  /**
   * @typedef {Object} Props
   * @property {boolean} [showIntro]
   * @property {boolean} [inSheet]
   */

  /** @type {Props} */
  let { showIntro = true, inSheet = false } = $props();

  const dispatch = createEventDispatcher();

  let name = $state('');
  let website = $state('');
  let token = $state('');
  let error = $state('');
  let created = $state(null);
  let existing = $state(null);
  let submitting = $state(false);

  let suggestions = $state([]);
  let searching = $state(false);
  let suggested = $state(false);
  let focused = $state(false);
  let activeIndex = $state(-1);
  let suggestSeq = 0;
  let debounceTimer = null;
  let abortCtrl = null;
  let panelEl = $state(null);
  let inputEl = $state(null);
  let panelMaxHeight = $state(380);


  function normalizeName(value) {
    return String(value || '')
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .replace(/\s+/g, ' ')
      .trim();
  }

  function rankSuggestion(p, nq) {
    const n = normalizeName(p.nombre);
    if (n === nq) return 0;
    if (n.startsWith(nq)) return 1;
    if (n.split(' ').some((word) => word.startsWith(nq))) return 2;
    return 3;
  }

  async function resetPanelScroll() {
    await tick();
    if (panelEl) panelEl.scrollTop = 0;
    updatePanelMaxHeight();
  }

  function updatePanelMaxHeight() {
    if (typeof window === 'undefined' || !inputEl) return;
    const rect = inputEl.getBoundingClientRect();
    const vv = window.visualViewport;
    const viewportBottom = vv ? vv.offsetTop + vv.height : window.innerHeight;
    const body = inputEl.closest('.sheet-body');
    const containerBottom = body ? Math.min(viewportBottom, body.getBoundingClientRect().bottom) : viewportBottom;
    const available = Math.floor(containerBottom - rect.bottom - 12);
    panelMaxHeight = Math.max(150, Math.min(420, available));
  }

  function onViewportChange() {
    if (panelVisible) updatePanelMaxHeight();
  }

  function onNameInput(value) {
    clearTimeout(debounceTimer);
    if (abortCtrl) {
      abortCtrl.abort();
      abortCtrl = null;
    }
    const seq = ++suggestSeq;
    activeIndex = -1;
    suggestions = [];
    suggested = false;
    resetPanelScroll();

    const q = String(value || '').trim();
    if (q.length < 2) {
      searching = false;
      return;
    }
    searching = true;
    debounceTimer = setTimeout(() => fetchSuggestions(q, seq), 220);
  }

  async function fetchSuggestions(q, seq) {
    abortCtrl = new AbortController();
    try {
      const params = new URLSearchParams({ buscar: q, limite: '10', orden: 'nombre' });
      const data = await api('/profesores?' + params.toString(), { signal: abortCtrl.signal });
      if (seq !== suggestSeq) return;
      const nq = normalizeName(q);
      const items = (data.elementos || [])
        .slice()
        .sort((a, b) => {
          const diff = rankSuggestion(a, nq) - rankSuggestion(b, nq);
          return diff !== 0 ? diff : a.nombre.localeCompare(b.nombre, 'es');
        })
        .slice(0, 6);
      suggestions = items;
      suggested = true;
      searching = false;
      activeIndex = items.length === 1 && normalizeName(items[0].nombre) === nq ? 0 : -1;
      resetPanelScroll();
    } catch (e) {
      if (e && e.name === 'AbortError') return;
      if (seq !== suggestSeq) return;
      searching = false;
      suggested = false;
      suggestions = [];
    }
  }

  function onFocus() {
    focused = true;
    updatePanelMaxHeight();
    if (query.length >= 2 && !suggested && !searching) {
      onNameInput(name);
    }
  }

  function onBlur() {
    focused = false;
    activeIndex = -1;
  }

  function closePanel() {
    focused = false;
    activeIndex = -1;
  }

  function onNameKeydown(event) {
    if (event.key === 'Escape') {
      if (panelVisible) {
        event.preventDefault();
        closePanel();
      }
      return;
    }
    if (!panelVisible || suggestions.length === 0) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      activeIndex = (activeIndex + 1) % suggestions.length;
      scrollActiveIntoView();
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      activeIndex = activeIndex <= 0 ? suggestions.length - 1 : activeIndex - 1;
      scrollActiveIntoView();
    } else if (event.key === 'Enter' && activeIndex >= 0) {
      event.preventDefault();
      openSuggestion(suggestions[activeIndex]);
    }
  }

  function scrollActiveIntoView() {
    tick().then(() => {
      if (!panelEl || activeIndex < 0) return;
      const el = panelEl.querySelector(`#suggestion-${CSS.escape(suggestions[activeIndex].slug)}`);
      if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest' });
    });
  }

  async function openSuggestion(p) {
    closePanel();
    haptic(6);
    await goto(`/profesor/${p.slug}`);
  }

  function onSuggestionClick(event, p) {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
      closePanel();
      return;
    }
    event.preventDefault();
    openSuggestion(p);
  }

  function subjectSummary(p) {
    if (!p.materias || p.materias.length === 0) return 'Sin materias registradas';
    const names = p.materias.slice(0, 2).map((s) => s.nombre);
    return names.join(', ') + (p.materias.length > 2 ? ` y ${p.materias.length - 2} más` : '');
  }

  async function submit() {
    error = '';
    existing = null;
    created = null;
    submitting = true;
    clearTimeout(debounceTimer);
    if (abortCtrl) abortCtrl.abort();
    try {
      created = await api('/profesores', {
        method: 'POST',
        body: { nombre: name, token_turnstile: token, sitio_web: website }
      });
      name = '';
      token = '';
      suggestions = [];
      suggested = false;
      searching = false;
      closePanel();
      haptic(10);
      toast('Profesor agregado al directorio', { type: 'success', duration: 2800 });
      dispatch('created', created);
    } catch (e) {
      error = e.message;
    } finally {
      submitting = false;
    }
  }

  onMount(() => {
    window.addEventListener('resize', onViewportChange);
    window.addEventListener('scroll', onViewportChange, true);
    window.visualViewport?.addEventListener('resize', onViewportChange);
    window.visualViewport?.addEventListener('scroll', onViewportChange);
  });

  onDestroy(() => {
    clearTimeout(debounceTimer);
    if (abortCtrl) abortCtrl.abort();
    window.removeEventListener('resize', onViewportChange);
    window.removeEventListener('scroll', onViewportChange, true);
    window.visualViewport?.removeEventListener('resize', onViewportChange);
    window.visualViewport?.removeEventListener('scroll', onViewportChange);
  });
  let query = $derived(name.trim());
  let normalizedQuery = $derived(normalizeName(query));
  let exactIndex = $derived(suggestions.findIndex((p) => normalizeName(p.nombre) === normalizedQuery));
  let exactMatch = $derived(normalizedQuery.length >= 2 && exactIndex >= 0);
  let panelVisible = $derived(focused && query.length >= 2 && (searching || suggestions.length > 0 || suggested));
  run(() => {
    if (panelVisible && typeof window !== 'undefined') {
      name;
      suggestions.length;
      updatePanelMaxHeight();
    }
  });
</script>

{#if showIntro}
  <p class="add-intro">¿No encuentras a tu profesor en la lista? Agrégalo aquí. Se creará con la etiqueta <span class="badge unverified">No verificado</span> y se vinculará automáticamente cuando aparezca en el PDF oficial de horarios.</p>
{/if}

<form onsubmit={preventDefault(submit)} class="add-form" class:in-sheet={inSheet}>
  <label class="field" for="name">Nombre completo</label>
  <div class="suggest-wrap">
    <div class="suggest-input">
      <span class="suggest-search-icon" aria-hidden="true"><Icon name="search" size={19} /></span>
      <input
        id="name"
        bind:this={inputEl}
        type="text"
        bind:value={name}
        oninput={(e) => onNameInput(e.currentTarget.value)}
        onfocus={onFocus}
        onclick={() => (focused = true)}
        onblur={onBlur}
        onkeydown={onNameKeydown}
        placeholder="Ej. Juan Carlos Pérez López"
        maxlength="120"
        required
        autocomplete="off"
        autocapitalize="words"
        enterkeyhint="done"
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={panelVisible}
        aria-controls="name-suggestions"
        aria-activedescendant={panelVisible && activeIndex >= 0 && suggestions[activeIndex] ? `suggestion-${suggestions[activeIndex].slug}` : undefined}
      />
    </div>

    {#if panelVisible}
      <div
        class="suggest-panel"
        id="name-suggestions"
        role="listbox"
        aria-label="Profesores ya registrados"
        bind:this={panelEl}
        style={`max-height: ${panelMaxHeight}px`}
      >
        {#if exactMatch}
          <div class="suggest-note">
            <Icon name="info" size={16} />
            <span>Ya existe un profesor con ese nombre. Revisa su perfil antes de continuar.</span>
          </div>
        {/if}

        {#if searching && suggestions.length === 0}
          <div class="suggest-status" role="status">
            <span class="suggest-spinner" aria-hidden="true"></span>
            Buscando profesores registrados…
          </div>
        {:else if suggestions.length > 0}
          {#each suggestions as p, i (p.slug)}
            <a
              id={`suggestion-${p.slug}`}
              class="suggest-item"
              class:active={activeIndex === i}
              class:exact={normalizeName(p.nombre) === normalizedQuery}
              href={`/profesor/${p.slug}`}
              role="option"
              aria-selected={activeIndex === i}
              tabindex="-1"
              onmousedown={preventDefault(bubble('mousedown'))}
              onmouseenter={() => (activeIndex = i)}
              onclick={(e) => onSuggestionClick(e, p)}
            >
              <span class="suggest-avatar" aria-hidden="true"><Icon name={p.verificado ? 'check' : 'user'} size={17} /></span>
              <span class="suggest-copy">
                <span class="suggest-name">
                  {p.nombre}
                  {#if p.verificado}<span class="badge ok">Verificado</span>{/if}
                  {#if normalizeName(p.nombre) === normalizedQuery}<span class="badge exact-badge">Ya registrado</span>{/if}
                </span>
                <span class="suggest-meta">{subjectSummary(p)}</span>
              </span>
              <span class="suggest-score">
                {fmtAvg(p.promedio)}
                <small>{p.total_resenas} {p.total_resenas === 1 ? 'reseña' : 'reseñas'}</small>
              </span>
              <span class="suggest-chevron" aria-hidden="true"><Icon name="chevron-right" size={18} /></span>
            </a>
          {/each}
          <div class="suggest-foot">Toca un profesor para ver su perfil antes de agregarlo.</div>
        {:else if suggested}
          <div class="suggest-empty" role="status">
            <Icon name="user" size={18} />
            <span>No encontramos profesores registrados con ese nombre. Puedes agregarlo.</span>
          </div>
        {/if}
      </div>
    {/if}
  </div>
  <p class="hint">Escribe nombre y apellidos. No importan mayúsculas ni acentos para detectar duplicados.</p>

  <input type="text" bind:value={website} tabindex="-1" autocomplete="off" style="position:absolute;left:-9999px" aria-hidden="true" />

  <Turnstile onToken={(t) => (token = t)} />

  {#if error}
    <div class="error-box" role="alert">
      {error}
      {#if existing}
        <div style="margin-top:8px">
          ¿Ya existe? <a href={`/profesor/${existing.slug}`}>Ir al perfil de {existing.nombre}</a>
        </div>
      {/if}
    </div>
  {/if}

  {#if created}
    <div class="ok-box" role="status">
      Profesor agregado. <a href={`/profesor/${created.slug}`}>Ver perfil de {created.nombre}</a>
    </div>
  {/if}

  {#if inSheet}
    <div class="submit-dock">
      <button class="btn add-submit publish-btn" type="submit" disabled={submitting}>
        {submitting ? 'Agregando...' : 'Agregar profesor'}
      </button>
      <p class="dock-note"><Icon name="check" size={13} /> Se creará como profesor no verificado.</p>
    </div>
  {:else}
    <button class="btn add-submit" type="submit" disabled={submitting}>{submitting ? 'Agregando...' : 'Agregar profesor'}</button>
  {/if}
</form>

<style>
  .add-intro { margin-top: 0; }

  .add-form {
    max-width: 620px;
  }

  .suggest-wrap {
    position: relative;
  }

  .suggest-input {
    position: relative;
  }

  .suggest-search-icon {
    position: absolute;
    left: 13px;
    top: 50%;
    transform: translateY(-50%);
    display: inline-flex;
    color: #5a3d47;
    pointer-events: none;
  }

  .suggest-input input {
    padding-left: 42px;
  }

  .suggest-panel {
    position: absolute;
    top: calc(100% + 6px);
    left: 0;
    right: 0;
    z-index: 45;
    background: #fbf5f1;
    color: #1d171a;
    border: 1.5px solid #3b242c;
    border-radius: 15px;
    box-shadow: 0 16px 36px rgba(35, 12, 22, 0.32);
    max-height: min(420px, 55dvh);
    overflow-y: auto;
    overscroll-behavior: contain;
    -webkit-overflow-scrolling: touch;
  }

  .suggest-note {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    background: #fff2c9;
    color: #523c05;
    border-bottom: 1px solid rgba(82, 60, 5, 0.18);
    font-size: 0.8rem;
    font-weight: 600;
    line-height: 1.4;
  }
  .suggest-note :global(.icon) { margin-top: 1px; flex: 0 0 auto; }

  .suggest-status,
  .suggest-empty {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 13px 14px;
    font-size: 0.86rem;
    line-height: 1.4;
    color: #4b323b;
  }

  .suggest-empty {
    background: rgba(255, 255, 255, 0.35);
  }
  .suggest-empty :global(.icon) { flex: 0 0 auto; color: #7a3f59; }

  .suggest-spinner {
    width: 17px;
    height: 17px;
    flex: 0 0 auto;
    border-radius: 50%;
    border: 2.5px solid rgba(79, 48, 56, 0.22);
    border-top-color: #b81763;
    animation: suggest-spin 0.75s linear infinite;
  }

  .suggest-item {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 60px;
    padding: 9px 10px 9px 12px;
    color: #1d171a;
    text-decoration: none;
    border-bottom: 1px solid rgba(70, 30, 45, 0.12);
    -webkit-tap-highlight-color: transparent;
  }
  .suggest-item.active,
  .suggest-item:hover {
    background: rgba(255, 63, 154, 0.11);
  }
  .suggest-item.exact {
    background: rgba(255, 63, 154, 0.07);
  }
  .suggest-item.exact.active,
  .suggest-item.exact:hover {
    background: rgba(255, 63, 154, 0.16);
  }

  .suggest-avatar {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 34px;
    height: 34px;
    border-radius: 11px;
    background: #2f2f2f;
    color: #ffe0f0;
  }

  .suggest-copy {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .suggest-name {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 6px;
    font-weight: 700;
    font-size: 0.9rem;
    line-height: 1.3;
    color: #1d171a;
    text-decoration: none;
  }
  .suggest-name .badge { font-size: 0.6rem; padding: 2px 6px; }
  .suggest-name .exact-badge {
    background: #ff3f9a;
    color: #fff;
    border-color: #5a0f38;
  }

  .suggest-meta {
    font-size: 0.76rem;
    color: #5a3c46;
    line-height: 1.35;
    overflow: hidden;
    text-overflow: ellipsis;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
  }

  .suggest-score {
    flex: 0 0 auto;
    text-align: right;
    font-weight: 700;
    font-size: 0.92rem;
    color: #7a1046;
    line-height: 1.15;
    white-space: nowrap;
  }
  .suggest-score small {
    display: block;
    margin-top: 2px;
    font-weight: 400;
    font-size: 0.66rem;
    color: #5a3c46;
  }

  .suggest-chevron {
    flex: 0 0 auto;
    display: inline-flex;
    color: #6a4b56;
  }

  .suggest-foot {
    padding: 8px 12px;
    font-size: 0.72rem;
    color: #6a4b56;
    background: rgba(59, 36, 44, 0.05);
    text-align: center;
  }

  .add-submit {
    min-width: 190px;
  }

  .add-form.in-sheet {
    max-width: none;
    padding-bottom: 2px;
  }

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

  @keyframes suggest-spin {
    to { transform: rotate(360deg); }
  }

  @media (max-width: 420px) {
    .suggest-score { display: none; }
    .suggest-item { padding-right: 8px; }
  }

  @media (min-width: 861px) {
    .submit-dock {
      bottom: -22px;
      margin: 16px -20px -22px;
      padding-bottom: 12px;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .suggest-spinner { animation-duration: 2s; }
  }
</style>
