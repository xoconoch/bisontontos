<script>
  import { page } from '$app/stores';
  import Icon from './Icon.svelte';
  import { haptic } from './ui.svelte.js';

  /**
   * @typedef {Object} Props
   * @property {boolean} [hidden]
   */

  /** @type {Props} */
  let { hidden = false } = $props();

  const tabs = [
    { href: '/', label: 'Inicio', icon: 'home', match: (path) => path === '/' },
    { href: '/aulas', label: 'Aulas', icon: 'aulas', match: (path) => path.startsWith('/aulas') },
    { href: '/ejercicios', label: 'Ejercicios', icon: 'ejercicios', match: (path) => path.startsWith('/ejercicios') },
    { href: '/contacto', label: 'Contacto', icon: 'mail', match: (path) => path.startsWith('/contacto') }
  ];

  let path = $derived($page.url.pathname);

  function onTabClick(isActive, tab) {
    if (!isActive) {
      haptic(8);
      return;
    }
    if (isActive && tab.href === '/' && window.scrollY > 0) {
      window.scrollTo({ top: 0, behavior: 'smooth' });
      haptic(6);
    }
  }
</script>

{#if !hidden}
  <nav class="bottom-nav" aria-label="Navegación principal">
    {#each tabs as tab}
      {@const isActive = tab.match(path)}
      <a
        class="bottom-tab"
        class:active={isActive}
        href={tab.href}
        aria-current={isActive ? 'page' : undefined}
        onclick={() => onTabClick(isActive, tab)}
      >
        <span class="bottom-tab-icon"><Icon name={tab.icon} size={23} strokeWidth={isActive ? 2.7 : 2.1} /></span>
        <span>{tab.label}</span>
      </a>
    {/each}
  </nav>
{/if}

<style>
  .bottom-nav {
    display: none;
  }

  @media (max-width: 860px) {
    .bottom-nav {
      position: fixed;
      left: 0;
      right: 0;
      bottom: 0;
      z-index: 50;
      display: grid;
      grid-template-columns: repeat(4, 1fr);
      align-items: stretch;
      height: calc(var(--tabbar-h) + env(safe-area-inset-bottom, 0px));
      padding: 4px 8px env(safe-area-inset-bottom, 0px);
      background: linear-gradient(180deg, #3b3b3b 0%, #262626 100%);
      border-top: 1px solid #111;
      box-shadow: 0 -8px 24px rgba(0, 0, 0, 0.32);
    }
  }

  .bottom-tab {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-height: 48px;
    border-radius: 14px;
    color: #cfc6c2;
    text-decoration: none;
    font-family: var(--font-base);
    font-size: 0.72rem;
    font-weight: 600;
    letter-spacing: 0.2px;
    -webkit-tap-highlight-color: transparent;
    transition: color 0.16s ease, background 0.16s ease;
  }

  .bottom-tab:active {
    background: rgba(255, 255, 255, 0.08);
    transform: scale(0.97);
  }

  .bottom-tab-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 46px;
    height: 27px;
    border-radius: 999px;
    transition: background 0.16s ease, color 0.16s ease;
  }

  .bottom-tab.active {
    color: #fff;
  }

  .bottom-tab.active .bottom-tab-icon {
    color: #ff8cc6;
    background: rgba(255, 63, 154, 0.18);
  }
</style>
