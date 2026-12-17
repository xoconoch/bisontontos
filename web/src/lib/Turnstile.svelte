<script>
  import { onDestroy } from 'svelte';
  import { appState } from './stores.svelte.js';

  let { onToken = () => {} } = $props();

  let container = $state();
  let widgetId = null;
  let key = $derived(appState.config.clave_sitio_turnstile || '');
  let waitTimer = null;

  function renderWidget() {
    if (!key || !container || !window.turnstile || widgetId !== null) return;
    widgetId = window.turnstile.render(container, {
      sitekey: key,
      callback: (token) => onToken(token),
      'expired-callback': () => onToken(''),
      'error-callback': () => onToken('')
    });
  }

  function ensureWidget() {
    if (!key || !container) return;
    if (window.turnstile) {
      renderWidget();
      return;
    }
    if (!document.getElementById('cf-turnstile-script')) {
      const s = document.createElement('script');
      s.id = 'cf-turnstile-script';
      s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
      s.async = true;
      s.onload = () => renderWidget();
      document.head.appendChild(s);
    }
    if (!waitTimer) {
      waitTimer = setInterval(() => {
        if (window.turnstile) {
          clearInterval(waitTimer);
          waitTimer = null;
          renderWidget();
        }
      }, 200);
    }
  }

  $effect(() => {
    if (key && container) ensureWidget();
  });

  onDestroy(() => {
    if (waitTimer) clearInterval(waitTimer);
    if (widgetId !== null && window.turnstile) {
      try { window.turnstile.remove(widgetId); } catch {}
    }
  });
</script>

{#if key}
  <div class="turnstile-wrap" bind:this={container}></div>
{/if}

<style>
  .turnstile-wrap { margin: 12px 0; min-height: 65px; }
</style>
