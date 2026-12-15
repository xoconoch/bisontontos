<script>
  import { slide } from 'svelte/transition';
  import { isOnline } from './pwa.js';
  import Icon from './Icon.svelte';
</script>

{#if !$isOnline}
  <div class="offline-banner" role="status" transition:slide={{ duration: 180 }}>
    <Icon name="wifi-off" size={16} />
    <span>Sin conexión · mostrando datos guardados</span>
  </div>
{/if}

<style>
  .offline-banner {
    position: sticky;
    top: calc(var(--appbar-h) + env(safe-area-inset-top, 0px));
    z-index: 25;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    padding: 7px 12px;
    background: #5b4216;
    color: #fff3d2;
    border-bottom: 1px solid #2f220a;
    font-size: 0.78rem;
    font-weight: 600;
    text-align: center;
  }

  @media (min-width: 861px) {
    .offline-banner {
      position: static;
    }
  }
</style>
