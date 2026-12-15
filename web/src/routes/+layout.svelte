<script>
  import '../app.css';
  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { loadConfig } from '$lib/stores.js';

  onMount(() => { loadConfig(); });

  $: path = $page.url.pathname;
  function active(prefix) {
    if (prefix === '/') return path === '/';
    return path.startsWith(prefix);
  }
</script>

<div class="shell">
  <div class="gloss-panel">
    <header class="logo-wrap">
      <a class="logo" href="/" aria-label="Bisontontos inicio">
        <svg class="logo-mark" viewBox="0 0 180 104" role="img" aria-label="Logo de Bisontontos">
          <defs>
            <linearGradient id="ovalPink" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stop-color="#ff9bd0" />
              <stop offset="0.5" stop-color="#ff3f9a" />
              <stop offset="1" stop-color="#b81763" />
            </linearGradient>
            <linearGradient id="ovalShine" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stop-color="#ffffff" stop-opacity="0.85" />
              <stop offset="1" stop-color="#ffffff" stop-opacity="0" />
            </linearGradient>
            <linearGradient id="textFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stop-color="#ffffff" />
              <stop offset="0.55" stop-color="#f4f4f4" />
              <stop offset="1" stop-color="#bdbdbd" />
            </linearGradient>
          </defs>
          <ellipse cx="90" cy="54" rx="82" ry="44" fill="#161616" stroke="#ffffff" stroke-width="7" />
          <ellipse cx="90" cy="54" rx="72" ry="35" fill="url(#ovalPink)" stroke="#ffd1e8" stroke-width="3" />
          <ellipse cx="90" cy="39" rx="61" ry="17" fill="url(#ovalShine)" opacity="0.55" />
          <path d="M48 70 L64 26 L86 48 L108 24 L122 68 L108 70 L101 46 L87 62 L66 46 L60 70 Z" fill="url(#textFill)" stroke="#141414" stroke-width="4" stroke-linejoin="round" />
          <path d="M88 12 l5 12 13 1 -10 8 3 13 -11 -7 -11 7 3 -13 -10 -8 13 -1 z" fill="#fff7cc" stroke="#141414" stroke-width="3" />
          <path d="M145 78 l4 9 10 1 -8 6 3 10 -9 -5 -9 5 3 -10 -8 -6 10 -1 z" fill="#fff7cc" stroke="#141414" stroke-width="2.5" />
        </svg>
        <span class="logo-text">
          BISONTONTOS
          <span class="logo-sub">reseñas fcfm uanl</span>
        </span>
      </a>
    </header>

    <nav class="nav-row" aria-label="Navegación principal">
      <a class="nav-link" class:active={active('/')} href="/">Inicio</a>
      <a class="nav-link" class:active={active('/agregar')} href="/agregar">Agregar profesor</a>
      <a class="nav-link" class:active={active('/contacto')} href="/contacto">Contacto</a>
    </nav>

    <main class="content">
      <slot />
    </main>

    <footer class="footer-area">
      <div class="footer-links">
        <a href="/">Inicio</a>
        <a href="/agregar">Agregar profesor</a>
        <a href="/contacto">Contacto</a>
        <a href="/terminos">Términos</a>
        <a href="/privacidad">Privacidad</a>
        <a href="mailto:contacto@cordovault.com">contacto@cordovault.com</a>
      </div>
      <p class="disclaimer">Bisontontos es un sitio independiente. No está afiliado a la UANL, a la FCFM ni a MisProfesores.com. Las reseñas son opiniones de estudiantes y se publican de forma anónima.</p>
    </footer>
  </div>
</div>
