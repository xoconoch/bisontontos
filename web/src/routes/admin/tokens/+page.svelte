<script>
  import { onMount } from 'svelte';
  import { listarTokens, crearToken, revocarToken } from '$lib/api/admin/sistema.js';
  import { confirmSheet, toast } from '$lib/ui.svelte.js';
  import { ok, fail, camposDe } from '$lib/admin/feedback.svelte.js';

  let tokens = $state([]);
  let nombre = $state('');
  let scopes = $state('ejercicios:escribir');
  let errores = $state({});
  let busy = $state(false);
  let createdToken = $state('');

  async function load() {
    try {
      const data = await listarTokens();
      tokens = data.elementos || [];
    } catch (e) { fail(e); }
  }
  onMount(load);

  async function crear() {
    errores = {};
    busy = true;
    try {
      const res = await crearToken({ nombre, scopes });
      createdToken = res.token || '';
      nombre = '';
      ok('Token creado. Cópialo ahora: no se volverá a mostrar.');
      await load();
    } catch (e) {
      errores = camposDe(e);
      fail(e);
    } finally { busy = false; }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(createdToken);
      toast('Token copiado', { type: 'success', duration: 2400 });
    } catch {
      fail(new Error('No se pudo copiar; selecciónalo manualmente'));
    }
  }

  async function revocar(t) {
    const sure = await confirmSheet({
      title: '¿Revocar token?',
      message: `El token «${t.nombre}» dejará de funcionar inmediatamente.`,
      confirmLabel: 'Revocar', danger: true
    });
    if (!sure) return;
    try {
      await revocarToken(t.id);
      ok('Token revocado');
      await load();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Nuevo token de API</h2>
  <form class="admin-row" onsubmit={(e) => { e.preventDefault(); crear(); }}>
    <label class="admin-field">Nombre
      <input bind:value={nombre} required />
      {#if errores.nombre}<span class="admin-error">{errores.nombre}</span>{/if}
    </label>
    <label class="admin-field">Scopes
      <input bind:value={scopes} />
      {#if errores.scopes}<span class="admin-error">{errores.scopes}</span>{/if}
    </label>
    <button class="admin-btn" type="submit" disabled={busy}>{busy ? 'Creando…' : 'Crear token'}</button>
  </form>
  {#if createdToken}
    <div class="admin-item" style="margin-top: 12px;">
      <p class="admin-muted">Copia este token ahora; no se volverá a mostrar:</p>
      <p class="admin-code">{createdToken}</p>
      <button class="admin-btn secondary small" type="button" onclick={copy}>Copiar</button>
    </div>
  {/if}
</div>

<div class="admin-card">
  <h2>Tokens existentes</h2>
  <div class="admin-table-wrap">
    <table class="admin-table">
      <thead><tr><th>ID</th><th>Nombre</th><th>Scopes</th><th>Creado</th><th>Último uso</th><th>Estado</th><th>Acciones</th></tr></thead>
      <tbody>
        {#each tokens as t (t.id)}
          <tr>
            <td>{t.id}</td>
            <td>{t.nombre}</td>
            <td>{t.scopes}</td>
            <td>{t.creado_en}</td>
            <td>{t.ultimo_uso_en || '—'}</td>
            <td><span class="admin-badge" class:error={t.revocado_en}>{t.revocado_en ? 'Revocado' : 'Activo'}</span></td>
            <td>
              {#if !t.revocado_en}
                <button class="admin-btn danger small" type="button" onclick={() => revocar(t)}>Revocar</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>
