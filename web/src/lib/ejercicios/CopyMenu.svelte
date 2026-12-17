<script module>
  let seq = 0;
</script>

<script>
  import { self } from 'svelte/legacy';

  import { onDestroy, onMount, tick } from 'svelte';
  import Icon from '$lib/Icon.svelte';
  import { haptic, toast } from '$lib/ui.svelte.js';
  import { copyToClipboard } from './clipboard.js';

  /**
   * @typedef {Object} Props
   * @property {string} [latex]
   * @property {string} [typst]
   * @property {string} [label]
   */

  /** @type {Props} */
  let { latex = '', typst = '', label = 'el enunciado' } = $props();

  const menuId = `copy-menu-${++seq}`;
  const fallbackTitleId = `copy-fallback-title-${seq}`;
  const fallbackAreaId = `copy-fallback-area-${seq}`;

  let open = $state(false);
  let openUp = $state(false);
  let copiedFormat = $state(null);
  let copiedTimer = null;
  let rootEl = $state();
  let triggerEl = $state();
  let latexItemEl = $state();
  let typstItemEl = $state();
  let fallback = $state(null);
  let fallbackArea = $state();

  function menuItems() {
    return [latexItemEl, typstItemEl].filter(Boolean);
  }

  function openMenu() {
    if (triggerEl) {
      const rect = triggerEl.getBoundingClientRect();
      openUp = window.innerHeight - rect.bottom < 128;
    }
    open = true;
    tick().then(() => menuItems()[0]?.focus());
  }

  function closeMenu(returnFocus = true) {
    if (!open) return;
    open = false;
    if (returnFocus) tick().then(() => triggerEl?.focus());
  }

  function toggleMenu() {
    if (open) closeMenu(true);
    else openMenu();
  }

  function onTriggerKeydown(event) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      openMenu();
    }
  }

  function onMenuKeydown(event) {
    const items = menuItems();
    const current = items.indexOf(document.activeElement);

    if (event.key === 'ArrowDown') {
      event.preventDefault();
      items[(current + 1 + items.length) % items.length]?.focus();
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      items[(current - 1 + items.length) % items.length]?.focus();
    } else if (event.key === 'Home') {
      event.preventDefault();
      items[0]?.focus();
    } else if (event.key === 'End') {
      event.preventDefault();
      items[items.length - 1]?.focus();
    } else if (event.key === 'Escape') {
      event.preventDefault();
      closeMenu(true);
    }
  }

  function onFocusOut(event) {
    if (!open || !rootEl) return;
    const next = event.relatedTarget;
    if (next && rootEl.contains(next)) return;
    closeMenu(false);
  }

  async function choose(format) {
    const text = format === 'latex' ? latex : typst;
    const formatName = format === 'latex' ? 'LaTeX' : 'Typst';
    open = false;

    const ok = await copyToClipboard(text);
    if (ok) {
      haptic(8);
      toast(`Enunciado copiado en ${formatName}`, { type: 'success', duration: 2600 });
      copiedFormat = format;
      clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => {
        copiedFormat = null;
        copiedTimer = null;
      }, 1800);
      tick().then(() => triggerEl?.focus());
      return;
    }

    fallback = { format, formatName, text };
    tick().then(() => {
      fallbackArea?.focus();
      fallbackArea?.select();
    });
  }

  function closeFallback() {
    fallback = null;
    tick().then(() => triggerEl?.focus());
  }

  function onDocumentPointerDown(event) {
    if (!open || !rootEl) return;
    if (!rootEl.contains(event.target)) closeMenu(false);
  }

  function onDocumentKeydown(event) {
    if (event.key !== 'Escape') return;
    if (fallback) {
      event.preventDefault();
      closeFallback();
    } else if (open) {
      event.preventDefault();
      closeMenu(true);
    }
  }

  onMount(() => {
    document.addEventListener('pointerdown', onDocumentPointerDown);
    document.addEventListener('keydown', onDocumentKeydown);
  });

  onDestroy(() => {
    clearTimeout(copiedTimer);
    document.removeEventListener('pointerdown', onDocumentPointerDown);
    document.removeEventListener('keydown', onDocumentKeydown);
  });
</script>

<div class="copy-wrap" bind:this={rootEl} onfocusout={onFocusOut}>
  <button
    class="copy-btn"
    class:copied={copiedFormat !== null}
    bind:this={triggerEl}
    type="button"
    aria-haspopup="menu"
    aria-expanded={open}
    aria-controls={menuId}
    aria-label={copiedFormat ? 'Enunciado copiado' : `Copiar ${label}`}
    onclick={toggleMenu}
    onkeydown={onTriggerKeydown}
  >
    <Icon name={copiedFormat ? 'check' : 'copy'} size={16} strokeWidth={2.3} />
    <span>{copiedFormat ? 'Copiado' : 'Copiar'}</span>
    <span class="copy-caret" class:rotated={open}><Icon name="chevron-down" size={14} strokeWidth={2.4} /></span>
  </button>

  {#if open}
    <div class="copy-menu" class:up={openUp} id={menuId} role="menu" aria-label="Copiar enunciado" tabindex="-1" onkeydown={onMenuKeydown}>
      <span class="copy-menu-label" aria-hidden="true">Copiar como</span>
      <button class="copy-item" bind:this={latexItemEl} type="button" role="menuitem" tabindex="-1" onclick={() => choose('latex')}>
        <span class="copy-item-name">LaTeX</span>
      </button>
      <button class="copy-item" bind:this={typstItemEl} type="button" role="menuitem" tabindex="-1" onclick={() => choose('typst')}>
        <span class="copy-item-name">Typst</span>
      </button>
    </div>
  {/if}

  {#if fallback}
    <div class="fallback-backdrop" role="presentation" onclick={self(closeFallback)}>
      <div class="fallback-panel" role="dialog" aria-modal="true" aria-labelledby={fallbackTitleId}>
        <div class="fallback-head">
          <div>
            <span class="fallback-kicker">Portapapeles no disponible</span>
            <h2 id={fallbackTitleId}>Copia el enunciado a mano</h2>
          </div>
          <button class="icon-btn fallback-close" type="button" aria-label="Cerrar" onclick={closeFallback}>
            <Icon name="close" size={20} />
          </button>
        </div>
        <label class="fallback-label" for={fallbackAreaId}>Código {fallback.formatName}</label>
        <textarea
          id={fallbackAreaId}
          class="fallback-code"
          bind:this={fallbackArea}
          readonly
          value={fallback.text}
          rows="7"
          spellcheck="false"
          onfocus={(event) => event.currentTarget.select()}
        ></textarea>
        <p class="fallback-hint">Selecciona todo el texto y cópialo con Ctrl+C o Cmd+C.</p>
      </div>
    </div>
  {/if}
</div>

<style>
  .copy-wrap {
    position: relative;
    display: inline-flex;
    flex: 0 0 auto;
  }

  .copy-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    min-height: 34px;
    padding: 5px 9px 5px 10px;
    border: 1px solid rgba(35, 23, 28, 0.38);
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.5);
    color: #4b2e36;
    font-family: var(--font-base);
    font-size: 0.76rem;
    font-weight: 600;
    letter-spacing: 0.1px;
    cursor: pointer;
    transition: background 0.12s ease, transform 0.1s ease;
  }

  .copy-btn:hover {
    background: #fff;
  }

  .copy-btn:active {
    transform: translateY(1px);
  }

  .copy-btn.copied {
    border-color: #4c8f8a;
    background: #d8f7f3;
    color: #0f2e2b;
  }

  .copy-caret {
    display: inline-flex;
    transition: transform 0.14s ease;
  }

  .copy-caret.rotated {
    transform: rotate(180deg);
  }

  .copy-menu {
    position: absolute;
    top: calc(100% + 7px);
    right: 0;
    z-index: 30;
    min-width: 142px;
    padding: 5px;
    border: 1.5px solid #23171c;
    border-radius: 10px;
    background: #fffaf6;
    box-shadow: 3px 3px 0 rgba(35, 23, 28, 0.55);
  }

  .copy-menu.up {
    top: auto;
    bottom: calc(100% + 7px);
  }

  .copy-menu-label {
    display: block;
    padding: 5px 9px 4px;
    font-family: var(--font-display);
    font-size: 0.54rem;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #6b4a56;
  }

  .copy-item {
    display: flex;
    align-items: center;
    width: 100%;
    min-height: 44px;
    padding: 7px 10px;
    border: 0;
    border-radius: 7px;
    background: transparent;
    color: #23171c;
    text-align: left;
    cursor: pointer;
  }

  .copy-item:hover,
  .copy-item:focus-visible {
    background: #ffe1ef;
    color: #5a1038;
  }

  .copy-item-name {
    font-family: var(--font-base);
    font-size: 0.9rem;
    font-weight: 700;
    line-height: 1.2;
  }

  .fallback-backdrop {
    position: fixed;
    inset: 0;
    z-index: 130;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
    background: rgba(15, 10, 12, 0.62);
  }

  .fallback-panel {
    width: min(580px, 100%);
    max-height: calc(100vh - 32px);
    overflow: auto;
    padding: 18px;
    border: 2px solid #23171c;
    border-radius: 15px;
    background: #fffaf6;
    color: #23171c;
    box-shadow: 6px 6px 0 rgba(20, 12, 15, 0.85);
  }

  .fallback-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 12px;
  }

  .fallback-kicker {
    display: block;
    margin-bottom: 4px;
    font-family: var(--font-display);
    font-size: 0.58rem;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #7a1046;
  }

  .fallback-head h2 {
    margin: 0;
    font-size: 1.15rem;
    line-height: 1.2;
    text-transform: none;
    letter-spacing: 0;
  }

  .fallback-close {
    color: #23171c;
  }

  .fallback-label {
    display: block;
    margin-bottom: 6px;
    font-size: 0.78rem;
    font-weight: 700;
  }

  .fallback-code {
    width: 100%;
    min-height: 170px;
    padding: 11px 12px;
    border: 1.5px solid #3b242c;
    border-radius: 10px;
    background: #fbf6f0;
    color: #201519;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 0.82rem;
    line-height: 1.5;
    white-space: pre;
    overflow: auto;
    resize: vertical;
  }

  .fallback-hint {
    margin: 8px 0 0;
    font-size: 0.78rem;
    color: #5f4550;
  }

  @media (prefers-reduced-motion: reduce) {
    .copy-btn,
    .copy-caret {
      transition: none;
    }
  }
</style>
