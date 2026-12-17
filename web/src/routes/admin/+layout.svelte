<script>
  import '$lib/admin/admin.css';
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/stores';
  import { cerrarSesion, obtenerSesion } from '$lib/api/admin/sesion.js';
  import { confirmSheet, toast } from '$lib/ui.svelte.js';

  let { children } = $props();
  let checking = $state(true);
  let authed = $state(false);
  let closing = $state(false);

  const groups = [
    { title: 'Resumen', links: [['/admin', 'Resumen']] },
    { title: 'Contenido', links: [['/admin/ejercicios', 'Ejercicios']] },
    { title: 'Comunidad', links: [
      ['/admin/profesores', 'Profesores'],
      ['/admin/resenas', 'Reseñas'],
      ['/admin/reportes', 'Reportes'],
      ['/admin/solicitudes', 'Solicitudes'],
      ['/admin/vinculaciones', 'Vinculaciones']
    ] },
    { title: 'Académico', links: [
      ['/admin/materias', 'Materias'],
      ['/admin/semestres', 'Semestres'],
      ['/admin/aulas', 'Aulas'],
      ['/admin/reportes-aula', 'Reportes de aula'],
      ['/admin/ocupaciones', 'Ocupaciones']
    ] },
    { title: 'Sistema', links: [
      ['/admin/importaciones', 'Importaciones'],
      ['/admin/bitacora', 'Bitácora'],
      ['/admin/tokens', 'Tokens API'],
      ['/admin/eventos-seguridad', 'Eventos de seguridad']
    ] }
  ];

  onMount(async () => {
    try {
      await obtenerSesion();
      authed = true;
    } catch {
      authed = false;
      if ($page.url.pathname !== '/admin/login') await goto('/admin/login', { replaceState: true });
    } finally {
      checking = false;
    }
  });

  async function logout() {
    const ok = await confirmSheet({ title: '¿Cerrar sesión?', confirmLabel: 'Cerrar sesión', danger: true });
    if (!ok) return;
    closing = true;
    try {
      await cerrarSesion();
    } catch {}
    closing = false;
    authed = false;
    toast('Sesión cerrada', { type: 'info' });
    await goto('/admin/login');
  }

  let path = $derived($page.url.pathname);
  let isLogin = $derived(path === '/admin/login');
</script>

{#if isLogin}
  {@render children()}
{:else if checking}
  <div class="admin-shell"><p class="admin-muted">Verificando sesión…</p></div>
{:else if !authed}
  <div class="admin-shell"><p class="admin-muted">Redirigiendo al inicio de sesión…</p></div>
{:else}
  <div class="admin-shell">
    <div class="admin-top">
      <h1>Administración</h1>
      <button class="admin-btn secondary" type="button" onclick={logout} disabled={closing}>Cerrar sesión</button>
    </div>
    <div class="admin-layout">
      <nav class="admin-nav" aria-label="Secciones de administración">
        {#each groups as group}
          <h3>{group.title}</h3>
          {#each group.links as [href, label]}
            <a href={href} class:active={path === href || (href !== '/admin' && path.startsWith(href + '/'))}>{label}</a>
          {/each}
        {/each}
      </nav>
      <main class="admin-main">
        {@render children()}
      </main>
    </div>
  </div>
{/if}
