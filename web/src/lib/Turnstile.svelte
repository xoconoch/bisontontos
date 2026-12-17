<script>
  import { onDestroy } from 'svelte';
  import { siteConfig } from './stores.js';

  export let onToken = () => {};

  let container;
  let widgetId = null;
  let key = '';
  let unsub = () => {};
  let waitTimer = null;

  unsub = siteConfig.subscribe((c) => { key = c.clave_sitio_turnstile || ''; });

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

  $: if (key && container) ensureWidget();

  onDestroy(() => {
    unsub();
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
