<script>
  import { onMount } from 'svelte';
  import { fly } from 'svelte/transition';
  import { uiState, dismissToast } from './ui.svelte.js';
  import Icon from './Icon.svelte';

  let reduceMotion = $state(false);
  onMount(() => {
    reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  });

  function runAction(item) {
    if (item.action && typeof item.action.onClick === 'function') item.action.onClick();
    dismissToast(item.id);
  }
</script>

<div class="toast-host" aria-live="polite" aria-atomic="false">
  {#each uiState.toasts as item (item.id)}
    <div class="toast toast-{item.type}" role="status" transition:fly={{ y: reduceMotion ? 0 : 18, duration: reduceMotion ? 0 : 200 }}>
      <span class="toast-icon">
        <Icon name={item.type === 'success' ? 'check' : item.type === 'error' ? 'alert' : item.type === 'update' ? 'refresh' : 'info'} size={19} />
      </span>
      <span class="toast-msg">{item.message}</span>
      {#if item.action}
        <button class="toast-action" type="button" onclick={() => runAction(item)}>{item.action.label}</button>
      {/if}
      {#if !item.action}
        <button class="toast-close" type="button" aria-label="Cerrar aviso" onclick={() => dismissToast(item.id)}>
          <Icon name="close" size={17} />
        </button>
      {/if}
    </div>
  {/each}
</div>

<style>
  .toast-host {
    position: fixed;
    left: 50%;
    bottom: calc(var(--tabbar-h, 62px) + env(safe-area-inset-bottom, 0px) + 74px);
    transform: translateX(-50%);
    z-index: 90;
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: min(480px, calc(100vw - 24px));
    pointer-events: none;
  }

  .toast {
    pointer-events: auto;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 11px 12px 11px 14px;
    border-radius: 14px;
    background: #262223;
    color: #fff;
    border: 1px solid #0e0c0d;
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.38);
    font-size: 0.9rem;
    line-height: 1.3;
  }

  .toast-success { background: #163d2c; border-color: #0b2419; }
  .toast-error { background: #5a1717; border-color: #2c0909; }
  .toast-update { background: #2c2140; border-color: #140d21; }

  .toast-icon {
    display: inline-flex;
    color: #ffd1e8;
    flex: 0 0 auto;
  }
  .toast-success .toast-icon { color: #9fe8c5; }
  .toast-error .toast-icon { color: #ffc1c1; }

  .toast-msg {
    flex: 1 1 auto;
    min-width: 0;
  }

  .toast-action {
    flex: 0 0 auto;
    border: 0;
    border-radius: 10px;
    padding: 8px 12px;
    min-height: 38px;
    font-weight: 700;
    font-size: 0.86rem;
    color: #2c2140;
    background: #ffe0f0;
    cursor: pointer;
  }
  .toast-action:active { transform: translateY(1px); }

  .toast-close {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    border: 0;
    border-radius: 10px;
    background: transparent;
    color: #e9dfe3;
    cursor: pointer;
  }
  .toast-close:hover { background: rgba(255, 255, 255, 0.1); }

  @media (min-width: 861px) {
    .toast-host {
      bottom: 22px;
    }
  }

  @media (max-width: 860px) {
    .toast-host {
      bottom: calc(var(--tabbar-h, 62px) + env(safe-area-inset-bottom, 0px) + 16px);
    }
  }
</style>
