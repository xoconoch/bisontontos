<script>
  import { goto } from '$app/navigation';
  import { iniciarSesion } from '$lib/api/admin/sesion.js';

  let password = $state('');
  let totp = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(event) {
    event.preventDefault();
    if (busy) return;
    error = '';
    const code = totp.replace(/\s+/g, '');
    if (!/^\d{6}$/.test(code)) {
      error = 'Ingresa los 6 dígitos del autenticador.';
      return;
    }
    busy = true;
    try {
      await iniciarSesion({ password, totp: code });
      await goto('/admin', { replaceState: true });
    } catch (e) {
      totp = '';
      error = e.message || 'No se pudo iniciar sesión';
    } finally {
      busy = false;
    }
  }
</script>

<div class="admin-shell" style="max-width: 420px;">
  <div class="admin-card">
    <h2>Iniciar sesión</h2>
    <form onsubmit={submit} style="display: grid; gap: 12px;">
      <label class="admin-field">Contraseña
        <input type="password" bind:value={password} autocomplete="current-password" required />
      </label>
      <label class="admin-field">Código TOTP
        <input inputmode="numeric" bind:value={totp} autocomplete="one-time-code" maxlength="6" required />
      </label>
      {#if error}<p class="admin-error" role="alert">{error}</p>{/if}
      <button class="admin-btn" type="submit" disabled={busy}>{busy ? 'Entrando…' : 'Entrar'}</button>
    </form>
    <p class="admin-muted" style="margin-top: 12px;"><a href="/">Volver al sitio</a></p>
  </div>
</div>
