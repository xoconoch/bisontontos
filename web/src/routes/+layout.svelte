<script>
  import '../app.css';
  import { onMount } from 'svelte';
  import { fade } from 'svelte/transition';
  import { afterNavigate } from '$app/navigation';
  import { page } from '$app/stores';
  import { loadConfig, appState } from '$lib/stores.svelte.js';
  import { initPwa, isStandalone, promptInstall } from '$lib/pwa.js';
  import { hasInternalHistory, goBack } from '$lib/navigation.js';
  import Icon from '$lib/Icon.svelte';
  import BottomNav from '$lib/BottomNav.svelte';
  import OfflineBanner from '$lib/OfflineBanner.svelte';
  import InstallPrompt from '$lib/InstallPrompt.svelte';
  import Toasts from '$lib/Toasts.svelte';
  import ConfirmHost from '$lib/ConfirmHost.svelte';
  /**
   * @typedef {Object} Props
   * @property {import('svelte').Snippet} [children]
   */

  /** @type {Props} */
  let { children } = $props();

  let reduceMotion = $state(false);

  onMount(() => {
    reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    loadConfig();
    initPwa();
  });

  afterNavigate(({ from }) => {
    if (from) hasInternalHistory.set(true);
  });

  let path = $derived($page.url.pathname);
  let isRoot = $derived(path === '/');
  let showTabs = $derived(!path.startsWith('/admin'));
  let barTitle =
    $derived(path.startsWith('/profesor/')
      ? 'Profesor'
      : path.startsWith('/contacto')
        ? 'Contacto'
        : path.startsWith('/aulas')
          ? 'Aulas libres'
        : path.startsWith('/ejercicios')
          ? 'Ejercicios'
        : path.startsWith('/admin')
          ? 'Administración'
          : path === '/terminos'
            ? 'Términos'
            : path === '/privacidad'
              ? 'Privacidad'
              : 'Bisontontos');

  function active(prefix) {
    if (prefix === '/') return path === '/';
    return path.startsWith(prefix);
  }
</script>

<div class="shell" class:no-tabs={!showTabs}>
  <div class="gloss-panel">
    <header class="logo-wrap" class:subpage={!isRoot}>
      {#if !isRoot}
        <button class="appbar-back" type="button" aria-label="Volver" onclick={() => goBack('/')}>
          <Icon name="back" size={25} strokeWidth={2.5} />
        </button>
        <span class="appbar-title">{barTitle}</span>
      {/if}
      <a class="logo" href="/" aria-label="Bisontontos inicio">
        <img class="logo-mark" src="/favicon.svg" width="78" height="78" alt="" />
        <span class="logo-text">
          BISONTONTOS
          <span class="logo-sub">cachivaches pa' la fcfm uanl</span>
        </span>
      </a>
    </header>

    <nav class="nav-row" aria-label="Navegación principal">
      <a class="nav-link" class:active={active('/')} href="/">Inicio</a>
      <a class="nav-link" class:active={active('/aulas')} href="/aulas">Aulas libres</a>
      <a class="nav-link" class:active={active('/ejercicios')} href="/ejercicios">Ejercicios</a>
    </nav>

    <OfflineBanner />

    <main class="content">
      {#key $page.url.pathname}
        <div class="page-view" in:fade={{ duration: reduceMotion ? 0 : 180 }}>
          {@render children?.()}
        </div>
      {/key}
    </main>

    <footer class="footer-area">
      <div class="footer-links">
        <a href="/terminos">Términos</a>
        <a href="/privacidad">Privacidad</a>
        <a href="/contacto">Contacto</a>
        <a href="https://github.com/xoconoch/bisontontos" target="_blank" rel="noopener noreferrer">Fuente</a>
        <a href="https://github.com/xoconoch/bisontontos-dump" target="_blank" rel="noopener noreferrer">Dump de datos</a>
        <span class="footer-version">v{appState.config.version}</span>
        {#if !$isStandalone}
          <button class="footer-install" type="button" onclick={promptInstall}>
            <Icon name="install" size={15} /> Instalar app
          </button>
        {/if}
      </div>
      <p class="disclaimer">Bisontontos es un sitio independiente. No está afiliado a la UANL, a la FCFM ni a MisProfesores.com. Las reseñas son opiniones de estudiantes y se publican de forma anónima.</p>
    </footer>
  </div>
</div>

<BottomNav hidden={!showTabs} />
<InstallPrompt />
<Toasts />
<ConfirmHost />
