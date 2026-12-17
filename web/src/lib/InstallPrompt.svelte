<script>
  import { page } from '$app/stores';
  import { fly } from 'svelte/transition';
  import Sheet from './Sheet.svelte';
  import Icon from './Icon.svelte';
  import {
    installBannerVisible,
    installHelpOpen,
    closeInstallHelp,
    promptInstall,
    dismissInstallBanner
  } from './pwa.js';

  function platform() {
    if (typeof navigator === 'undefined') return 'other';
    const ua = navigator.userAgent || '';
    if (/iPad|iPhone|iPod/.test(ua) || (ua.includes('Macintosh') && navigator.maxTouchPoints > 1)) return 'ios';
    if (/Android/i.test(ua)) return 'android';
    return 'desktop';
  }

  let onAdmin = $derived($page.url.pathname.startsWith('/admin'));
  let currentPlatform = $derived($installHelpOpen ? platform() : 'other');
</script>

{#if $installBannerVisible && !onAdmin}
  <div class="install-banner" role="region" aria-label="Instalar aplicación" transition:fly={{ y: 24, duration: 220 }}>
    <img src="/favicon.svg" alt="" width="40" height="40" class="install-icon" />
    <div class="install-copy">
      <strong>Instala Bisontontos</strong>
      <span>Más rápida y directa desde tu inicio</span>
    </div>
    <button class="btn install-go" type="button" onclick={promptInstall}>Instalar</button>
    <button class="icon-btn install-dismiss" type="button" aria-label="Ahora no" onclick={dismissInstallBanner}>
      <Icon name="close" size={19} />
    </button>
  </div>
{/if}

<Sheet open={$installHelpOpen} title="Instalar Bisontontos" on:close={closeInstallHelp}>
  {#if currentPlatform === 'ios'}
    <p class="help-lead">Safari no muestra un botón automático, pero puedes agregar Bisontontos a tu pantalla de inicio en unos pasos:</p>
    <ol class="help-steps">
      <li><span class="step-num">1</span><span>Toca el botón <strong>Compartir</strong> <span class="inline-share"><Icon name="share" size={16} /></span> en la barra de Safari.</span></li>
      <li><span class="step-num">2</span><span>Desliza y elige <strong>Agregar a inicio</strong>.</span></li>
      <li><span class="step-num">3</span><span>Toca <strong>Agregar</strong> en la esquina superior derecha.</span></li>
    </ol>
  {:else if currentPlatform === 'android'}
    <p class="help-lead">Tu navegador no mostró el diálogo automático. Puedes instalar la app desde el menú:</p>
    <ol class="help-steps">
      <li><span class="step-num">1</span><span>Abre el menú <strong>⋮</strong> de Chrome.</span></li>
      <li><span class="step-num">2</span><span>Elige <strong>Instalar app</strong> o <strong>Agregar a pantalla principal</strong>.</span></li>
      <li><span class="step-num">3</span><span>Confirma con <strong>Instalar</strong>.</span></li>
    </ol>
  {:else}
    <p class="help-lead">Puedes instalar Bisontontos como aplicación desde tu navegador:</p>
    <ol class="help-steps">
      <li><span class="step-num">1</span><span>Busca el icono de instalación en la barra de direcciones o abre el menú del navegador.</span></li>
      <li><span class="step-num">2</span><span>Elige <strong>Instalar Bisontontos</strong>.</span></li>
      <li><span class="step-num">3</span><span>Confirma la instalación.</span></li>
    </ol>
  {/if}
  <button class="btn help-ok" type="button" onclick={closeInstallHelp}>Entendido</button>
</Sheet>

<style>
  .install-banner {
    position: fixed;
    left: 10px;
    right: 10px;
    bottom: calc(var(--tabbar-h) + env(safe-area-inset-bottom, 0px) + 10px);
    z-index: 45;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 10px 10px 12px;
    background: #fbf5f1;
    color: #1d171a;
    border: 2px solid #1d171a;
    border-radius: 16px;
    box-shadow: 0 12px 28px rgba(0, 0, 0, 0.36);
  }

  :global(html.sheet-open) .install-banner {
    display: none;
  }

  .install-icon {
    width: 40px;
    height: 40px;
    border-radius: 10px;
    flex: 0 0 auto;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.15);
  }

  .install-copy {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    line-height: 1.2;
  }

  .install-copy strong {
    font-size: 0.88rem;
  }

  .install-copy span {
    font-size: 0.72rem;
    color: #5b4650;
  }

  .install-go {
    flex: 0 0 auto;
    min-height: 38px;
    padding: 8px 11px;
    font-size: 0.8rem;
  }

  .install-dismiss {
    flex: 0 0 auto;
    width: 38px;
    height: 38px;
    color: #4f3a43;
  }

  .help-lead {
    margin: 0 0 14px;
    line-height: 1.5;
    font-size: 0.94rem;
  }

  .help-steps {
    list-style: none;
    padding: 0;
    margin: 0 0 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .help-steps li {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    line-height: 1.45;
    font-size: 0.93rem;
  }

  .step-num {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 25px;
    height: 25px;
    border-radius: 999px;
    background: #2b2b2b;
    color: #fff;
    font-size: 0.76rem;
    font-weight: 700;
  }

  .inline-share {
    display: inline-flex;
    vertical-align: -3px;
    color: #1a6bd6;
  }

  .help-ok {
    width: 100%;
    min-height: 46px;
  }
</style>
