<script module>
  let seq = 0;
  let pendingHistoryBacks = 0;
  const stack = [];

  function closeHistoryMarker() {
    pendingHistoryBacks += 1;
    history.back();
  }

  function handleGlobalPop(event) {
    if (pendingHistoryBacks > 0) {
      // Es el popstate producido por nuestro propio cierre de marcador, no un "atrás" del usuario.
      pendingHistoryBacks -= 1;
      return;
    }
    const top = stack[stack.length - 1];
    if (!top) return;
    if (event.state && event.state.__btSheet === top.id) return;
    top.onBrowserBack();
  }

  if (typeof window !== 'undefined') {
    window.addEventListener('popstate', handleGlobalPop);
  }
</script>

<script>
  import { run } from 'svelte/legacy';

  import { createEventDispatcher, onDestroy, tick } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import Icon from './Icon.svelte';


  /**
   * @typedef {Object} Props
   * @property {boolean} [open]
   * @property {string} [title]
   * @property {boolean} [fullscreen]
   * @property {string} [variant]
   * @property {boolean} [closeOnBackdrop]
   * @property {string} [closeLabel]
   * @property {any} [beforeClose] - Si se define, debe devolver true para permitir cerrar o false para mantener la hoja abierta.
   * @property {import('svelte').Snippet} [children]
   */

  /** @type {Props} */
  let {
    open = false,
    title = '',
    fullscreen = false,
    variant = 'default',
    closeOnBackdrop = true,
    closeLabel = 'Cerrar',
    beforeClose = null,
    children
  } = $props();

  const dispatch = createEventDispatcher();
  const id = `sheet-${++seq}`;
  const titleId = `${id}-title`;

  let active = $state(false);
  let pushed = false;
  let closing = false;
  let currentEntry = null;
  let previousFocus = null;
  let panelEl = $state(null);
  let reduceMotion = $state(false);

  let dragging = $state(false);
  let dragStartY = 0;
  let dragStartTime = 0;
  let dragY = $state(0);


  function getFocusable() {
    if (!panelEl) return [];
    const nodes = panelEl.querySelectorAll(
      'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
    );
    return Array.from(nodes).filter((el) => {
      if (el.hasAttribute('aria-hidden') || el.closest('[inert]')) return false;
      const style = window.getComputedStyle(el);
      return style.visibility !== 'hidden' && style.display !== 'none';
    });
  }

  function cleanupDom() {
    document.documentElement.classList.remove('sheet-open');
    window.removeEventListener('keydown', onKeydown);
    if (previousFocus && typeof previousFocus.focus === 'function') {
      try {
        previousFocus.focus({ preventScroll: true });
      } catch {
        // El elemento que abrió la hoja ya no existe.
      }
    }
    previousFocus = null;
  }

  function removeFromStack() {
    const idx = stack.indexOf(currentEntry);
    if (idx >= 0) stack.splice(idx, 1);
    currentEntry = null;
  }

  function activate() {
    active = true;
    previousFocus = document.activeElement;
    document.documentElement.classList.add('sheet-open');

    const entry = {
      id,
      onBrowserBack: async () => {
        if (!active || closing) return;
        closing = true;
        let allowed = true;
        if (beforeClose) {
          try {
            allowed = await beforeClose('back');
          } catch {
            allowed = true;
          }
        }
        closing = false;
        if (!active) return;
        if (!allowed) {
          // Si la confirmación anidada cerró su propio marcador con history.back(),
          // esperamos a que la pila de historial se estabilice antes de recuperar el nuestro.
          restoreMarker(entry, 0);
          return;
        }
        // El navegador ya consumió el marcador de historial de esta hoja.
        pushed = false;
        active = false;
        dragY = 0;
        removeFromStack();
        cleanupDom();
        dispatch('close', { reason: 'back' });
      }
    };
    currentEntry = entry;
    stack.push(entry);

    try {
      history.pushState({ ...(history.state || {}), __btSheet: id }, '');
      pushed = true;
    } catch {
      pushed = false;
    }

    window.addEventListener('keydown', onKeydown);
    tick().then(() => {
      if (!active || !panelEl) return;
      const autofocus = panelEl.querySelector('[data-autofocus]');
      const target = autofocus || getFocusable()[0] || panelEl;
      try {
        target.focus({ preventScroll: true });
      } catch {
        panelEl.focus({ preventScroll: true });
      }
    });
  }

  function restoreMarker(entry, attempt) {
    if (!active || closing) return;
    const top = stack[stack.length - 1];
    if (top !== entry || pendingHistoryBacks > 0) {
      if (attempt < 30) setTimeout(() => restoreMarker(entry, attempt + 1), 50);
      return;
    }
    if (history.state && history.state.__btSheet === id) {
      pushed = true;
      return;
    }
    try {
      history.pushState({ ...(history.state || {}), __btSheet: id }, '');
      pushed = true;
    } catch {
      pushed = false;
    }
  }

  function deactivateFromParent() {
    active = false;
    dragY = 0;
    removeFromStack();
    cleanupDom();
    if (pushed) {
      pushed = false;
      closeHistoryMarker();
    }
  }

  async function requestClose(reason = 'dismiss') {
    if (!active || closing) return;
    closing = true;
    let allowed = true;
    if (beforeClose) {
      try {
        allowed = await beforeClose(reason);
      } catch {
        allowed = true;
      }
    }
    closing = false;
    if (!allowed || !active) return;

    active = false;
    dragY = 0;
    removeFromStack();
    cleanupDom();
    if (pushed) {
      pushed = false;
      closeHistoryMarker();
    }
    dispatch('close', { reason });
  }

  function requestBackdropClose() {
    if (closeOnBackdrop) requestClose('backdrop');
  }

  function onKeydown(event) {
    if (!active) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      requestClose('escape');
      return;
    }
    if (event.key !== 'Tab') return;
    const focusables = getFocusable();
    if (focusables.length === 0) {
      event.preventDefault();
      panelEl && panelEl.focus();
      return;
    }
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const current = document.activeElement;
    if (event.shiftKey && (current === first || !panelEl.contains(current))) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && (current === last || !panelEl.contains(current))) {
      event.preventDefault();
      first.focus();
    }
  }

  function onDragStart(event) {
    if (fullscreen || !event.touches || event.touches.length !== 1) return;
    dragging = true;
    dragStartY = event.touches[0].clientY;
    dragStartTime = performance.now();
    dragY = 0;
  }

  function onDragMove(event) {
    if (!dragging || !event.touches || event.touches.length !== 1) return;
    const delta = event.touches[0].clientY - dragStartY;
    if (delta <= 0) {
      dragY = 0;
      return;
    }
    dragY = delta;
    if (delta > 6 && event.cancelable) event.preventDefault();
  }

  function onDragEnd() {
    if (!dragging) return;
    dragging = false;
    const elapsed = performance.now() - dragStartTime;
    const shouldClose = dragY > 120 || (dragY > 42 && elapsed < 260);
    if (shouldClose) {
      dragY = 0;
      requestClose('drag');
    } else {
      dragY = 0;
    }
  }

  onDestroy(() => {
    if (!active) return;
    active = false;
    removeFromStack();
    cleanupDom();
    if (pushed) {
      pushed = false;
      try {
        closeHistoryMarker();
      } catch {
        pendingHistoryBacks = Math.max(0, pendingHistoryBacks - 1);
      }
    }
  });
  run(() => {
    if (typeof window !== 'undefined') {
      reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      if (open && !active) activate();
      else if (!open && active) deactivateFromParent();
    }
  });
  let duration = $derived(reduceMotion ? 0 : 220);
</script>

{#if open}
  <div class="sheet-layer" class:fullscreen class:confirm={variant === 'confirm'} transition:fade={{ duration }}>
    <div class="sheet-backdrop" aria-hidden="true" onclick={requestBackdropClose}></div>
    <div
      class="sheet-anim"
      in:fly={{ y: fullscreen ? 36 : 320, duration }}
      out:fly={{ y: fullscreen ? 24 : 280, duration: Math.min(duration, 180) }}
    >
      <section
        class="sheet-panel"
        class:fullscreen
        class:confirm={variant === 'confirm'}
        class:dragging
        style={`--drag:${dragY}px`}
        bind:this={panelEl}
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        tabindex="-1"
      >
        {#if !fullscreen}
          <div
            class="sheet-grab-zone"
            role="presentation"
            ontouchstart={onDragStart}
            ontouchmove={onDragMove}
            ontouchend={onDragEnd}
            ontouchcancel={onDragEnd}
          >
            <span class="sheet-grabber" aria-hidden="true"></span>
            {#if title}
              <header class="sheet-head">
                <h2 id={titleId}>{title}</h2>
                <button class="icon-btn sheet-close" type="button" aria-label={closeLabel} onclick={() => requestClose('button')}>
                  <Icon name="close" size={22} />
                </button>
              </header>
            {:else}
              <button class="icon-btn sheet-close alone" type="button" aria-label={closeLabel} onclick={() => requestClose('button')}>
                <Icon name="close" size={22} />
              </button>
            {/if}
          </div>
        {:else}
          <header class="sheet-head fullscreen-head">
            <h2 id={titleId}>{title}</h2>
            <button class="icon-btn sheet-close" type="button" aria-label={closeLabel} onclick={() => requestClose('button')}>
              <Icon name="close" size={22} />
            </button>
          </header>
        {/if}

        <div class="sheet-body">
          {@render children?.()}
        </div>
      </section>
    </div>
  </div>
{/if}

<style>
  .sheet-layer {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    padding-top: env(safe-area-inset-top, 0px);
  }

  .sheet-backdrop {
    position: absolute;
    inset: 0;
    background: rgba(10, 8, 10, 0.58);
    -webkit-backdrop-filter: blur(2px);
    backdrop-filter: blur(2px);
  }

  .sheet-anim {
    position: relative;
    width: 100%;
    max-width: 620px;
    display: flex;
    justify-content: center;
    pointer-events: none;
  }

  .sheet-panel {
    pointer-events: auto;
    width: 100%;
    max-height: min(88dvh, 760px);
    background: #fbf5f1;
    color: #1d171a;
    border: 2px solid #1d171a;
    border-bottom: 0;
    border-radius: 24px 24px 0 0;
    box-shadow: 0 -12px 40px rgba(0, 0, 0, 0.35);
    display: flex;
    flex-direction: column;
    overflow: hidden;
    transform: translateY(var(--drag, 0px));
    transition: transform 0.22s cubic-bezier(0.2, 0.8, 0.2, 1);
    outline: none;
    padding-bottom: env(safe-area-inset-bottom, 0px);
  }

  .sheet-panel.dragging {
    transition: none;
  }

  .sheet-grab-zone {
    position: relative;
    flex: 0 0 auto;
    padding-top: 10px;
    touch-action: none;
  }

  .sheet-grabber {
    display: block;
    width: 44px;
    height: 5px;
    border-radius: 999px;
    background: #b7a6ab;
    margin: 0 auto 6px;
  }

  .sheet-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 16px 10px 20px;
    border-bottom: 1px solid rgba(70, 30, 45, 0.16);
  }

  .sheet-head h2 {
    font-size: 1.08rem;
    margin: 0;
    line-height: 1.25;
  }

  .sheet-close {
    margin-left: auto;
  }

  .sheet-close.alone {
    position: absolute;
    right: 12px;
    top: 8px;
  }

  .fullscreen-head {
    flex: 0 0 auto;
    padding-top: calc(10px + env(safe-area-inset-top, 0px));
    padding-bottom: 10px;
    background: #2f2f2f;
    color: #fff;
    border-bottom-color: #111;
  }

  .fullscreen-head .sheet-close {
    color: #fff;
    background: rgba(255, 255, 255, 0.1);
  }

  .sheet-body {
    overflow-y: auto;
    overscroll-behavior: contain;
    -webkit-overflow-scrolling: touch;
    padding: 14px 20px 20px;
    min-height: 0;
  }

  .sheet-panel.confirm .sheet-body {
    padding-top: 4px;
  }

  .sheet-layer.fullscreen {
    padding-top: 0;
    align-items: stretch;
  }

  .sheet-layer.fullscreen .sheet-anim {
    height: 100%;
    max-width: none;
  }

  .sheet-panel.fullscreen {
    height: 100%;
    max-height: none;
    border: 0;
    border-radius: 0;
    padding-bottom: 0;
  }

  .sheet-panel.fullscreen .sheet-body {
    flex: 1 1 auto;
    padding-bottom: calc(20px + env(safe-area-inset-bottom, 0px));
  }

  @media (min-width: 861px) {
    .sheet-layer {
      align-items: center;
      padding: 24px;
    }

    .sheet-layer.fullscreen {
      align-items: center;
      padding: 24px;
    }

    .sheet-anim {
      max-width: 560px;
    }

    .sheet-layer.fullscreen .sheet-anim {
      height: auto;
      max-width: 720px;
    }

    .sheet-panel {
      max-height: min(86vh, 760px);
      border: 2px solid #1d171a;
      border-radius: 22px;
      padding-bottom: 0;
    }

    .sheet-anim:has(:global(.sheet-panel.confirm)) {
      max-width: 430px;
    }

    .sheet-panel.fullscreen {
      width: min(720px, calc(100vw - 48px));
      height: auto;
      max-height: min(88vh, 820px);
      border: 2px solid #1d171a;
      border-radius: 22px;
    }

    .sheet-panel.fullscreen .sheet-body {
      padding-bottom: 22px;
    }

    .sheet-panel.fullscreen .fullscreen-head {
      padding-top: 10px;
      border-radius: 20px 20px 0 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .sheet-panel {
      transition: none;
    }
  }
</style>
