<script>
  import { onMount, onDestroy } from 'svelte';
  import { haptic } from './ui.svelte.js';
  import Icon from './Icon.svelte';

  /**
   * @typedef {Object} Props
   * @property {any} [onRefresh]
   * @property {boolean} [disabled]
   * @property {import('svelte').Snippet} [children]
   */

  /** @type {Props} */
  let { onRefresh = async () => {}, disabled = false, children } = $props();

  const THRESHOLD = 58;
  const MAX_PULL = 104;

  let root = $state();
  let pulling = $state(false);
  let refreshing = $state(false);
  let pull = $state(0);
  let triggered = false;
  let startY = 0;

  let active = $derived(pull > 0.5 || refreshing);
  let indicatorText = $derived(refreshing ? 'Actualizando…' : pull >= THRESHOLD ? 'Suelta para actualizar' : 'Desliza para actualizar');

  function onTouchStart(event) {
    if (disabled || refreshing || event.touches.length !== 1) return;
    if (window.scrollY > 1) return;
    const target = event.target;
    if (target && target.closest && target.closest('input, textarea, select, [data-no-ptr]')) return;
    pulling = true;
    triggered = false;
    startY = event.touches[0].clientY;
    pull = 0;
  }

  function onTouchMove(event) {
    if (!pulling || event.touches.length !== 1) return;
    const delta = event.touches[0].clientY - startY;
    if (delta <= 0 || window.scrollY > 1) {
      pull = 0;
      if (window.scrollY > 1) pulling = false;
      return;
    }
    const damped = Math.min(MAX_PULL, delta * 0.48);
    pull = damped;
    if (!triggered && damped >= THRESHOLD) {
      triggered = true;
      haptic(6);
    }
    if (delta > 6 && event.cancelable) event.preventDefault();
  }

  async function onTouchEnd() {
    if (!pulling) return;
    pulling = false;
    if (pull >= THRESHOLD) {
      refreshing = true;
      pull = 52;
      const started = Date.now();
      try {
        await onRefresh();
      } finally {
        const remaining = Math.max(0, 420 - (Date.now() - started));
        if (remaining) await new Promise((resolve) => setTimeout(resolve, remaining));
        refreshing = false;
        pull = 0;
      }
    } else {
      pull = 0;
    }
  }

  function onTouchCancel() {
    pulling = false;
    if (!refreshing) pull = 0;
  }

  onMount(() => {
    root.addEventListener('touchstart', onTouchStart, { passive: true });
    root.addEventListener('touchmove', onTouchMove, { passive: false });
    root.addEventListener('touchend', onTouchEnd, { passive: true });
    root.addEventListener('touchcancel', onTouchCancel, { passive: true });
  });

  onDestroy(() => {
    if (!root) return;
    root.removeEventListener('touchstart', onTouchStart);
    root.removeEventListener('touchmove', onTouchMove);
    root.removeEventListener('touchend', onTouchEnd);
    root.removeEventListener('touchcancel', onTouchCancel);
  });
</script>

<div class="ptr" bind:this={root}>
  <div class="ptr-indicator" class:visible={active} class:ready={pull >= THRESHOLD} aria-hidden={!active}>
    <span class="ptr-bubble" class:spinning={refreshing}>
      <Icon name={refreshing ? 'refresh' : 'chevron-down'} size={18} strokeWidth={2.5} />
    </span>
    <span>{indicatorText}</span>
  </div>
  <div class="ptr-inner" class:pulling={pulling} style={pull > 0 ? `transform: translateY(${pull}px)` : ''}>
    {@render children?.()}
  </div>
</div>

<style>
  .ptr {
    position: relative;
  }

  .ptr-indicator {
    position: fixed;
    top: calc(var(--appbar-h) + env(safe-area-inset-top, 0px) + 10px);
    left: 50%;
    z-index: 42;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px 6px 6px;
    border-radius: 999px;
    background: #2b2b2b;
    color: #fff;
    border: 1px solid #111;
    box-shadow: 0 6px 18px rgba(0, 0, 0, 0.28);
    font-size: 0.76rem;
    font-weight: 600;
    white-space: nowrap;
    opacity: 0;
    pointer-events: none;
    transform: translate(-50%, -12px) scale(0.94);
    transition: opacity 0.16s ease, transform 0.16s ease;
  }

  .ptr-indicator.visible {
    opacity: 1;
    transform: translate(-50%, 0) scale(1);
  }

  .ptr-bubble {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: 999px;
    background: #ff3f9a;
    color: #fff;
    transition: transform 0.16s ease;
  }

  .ptr-indicator.ready .ptr-bubble {
    transform: rotate(180deg);
  }

  .ptr-bubble.spinning {
    animation: ptr-spin 0.8s linear infinite;
  }

  .ptr-inner {
    transition: transform 0.22s cubic-bezier(0.2, 0.8, 0.2, 1);
  }

  .ptr-inner.pulling {
    transition: none;
  }

  @keyframes ptr-spin {
    to { transform: rotate(360deg); }
  }

  @media (min-width: 861px) {
    .ptr-indicator {
      display: none;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .ptr-inner { transition: none; }
    .ptr-indicator { transition: none; }
    .ptr-bubble.spinning { animation-duration: 2s; }
  }
</style>
