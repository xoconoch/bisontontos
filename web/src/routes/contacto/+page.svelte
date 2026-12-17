<script>
  import { preventDefault } from 'svelte/legacy';

  import { api } from '$lib/api.js';
  import Turnstile from '$lib/Turnstile.svelte';
  import { haptic, toast } from '$lib/ui.svelte.js';

  let name = $state('');
  let email = $state('');
  let message = $state('');
  let website = $state('');
  let token = $state('');
  let turnstileKey = $state(0);
  let error = $state('');
  let sent = $state(false);
  let submitting = $state(false);

  async function submit() {
    error = '';
    sent = false;
    submitting = true;
    try {
      await api('/solicitudes', {
        method: 'POST',
        body: { nombre: name, correo: email, mensaje: message, sitio_web: website, token_turnstile: token }
      });
      sent = true;
      name = '';
      email = '';
      message = '';
      token = '';
      turnstileKey += 1;
      haptic(10);
      toast('Solicitud enviada', { type: 'success', duration: 2800 });
    } catch (e) {
      error = e.message;
    } finally {
      submitting = false;
      token = '';
      turnstileKey += 1;
    }
  }
</script>

<svelte:head><title>Contacto y correcciónes | Bisontontos</title></svelte:head>

<h1>Contacto</h1>
<p>¿Eres profesor y quieres corregir o eliminar una reseña? ¿Encontraste un error en el directorio o en las aulas libres, o quieres reportar un problema general del sitio? Escríbenos por este formulario o al correo <a href="mailto:contacto@cordovault.com">contacto@cordovault.com</a>.</p>

<form onsubmit={preventDefault(submit)} style="max-width:640px">
  <label class="field" for="name">Tu nombre</label>
  <input id="name" type="text" bind:value={name} maxlength="100" required autocomplete="name" autocapitalize="words" enterkeyhint="next" />

  <label class="field" for="email">Tu correo</label>
  <input id="email" type="email" bind:value={email} maxlength="120" required autocomplete="email" inputmode="email" autocapitalize="none" spellcheck="false" enterkeyhint="next" />

  <label class="field" for="message">Mensaje</label>
  <textarea id="message" bind:value={message} maxlength="1500" required placeholder="Incluye el nombre del profesor o la liga del perfil si aplica." enterkeyhint="enter"></textarea>

  <input type="text" bind:value={website} tabindex="-1" autocomplete="off" style="position:absolute;left:-9999px" aria-hidden="true" />

  {#key turnstileKey}
    <Turnstile onToken={(t) => (token = t)} />
  {/key}

  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {#if sent}<div class="ok-box" role="status">Solicitud recibida. Te contactaremos al correo que proporcionaste si hace falta.</div>{/if}

  <button class="btn" type="submit" disabled={submitting}>{submitting ? 'Enviando...' : 'Enviar solicitud'}</button>
</form>
