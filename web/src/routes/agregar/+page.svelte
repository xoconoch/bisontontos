<script>
  import { api } from '$lib/api.js';
  import Turnstile from '$lib/Turnstile.svelte';
  import { haptic, toast } from '$lib/ui.js';

  let name = '';
  let website = '';
  let token = '';
  let error = '';
  let created = null;
  let existing = null;
  let submitting = false;

  async function submit() {
    error = '';
    existing = null;
    created = null;
    submitting = true;
    try {
      created = await api('/professors', {
        method: 'POST',
        body: { name, turnstile_token: token, website }
      });
      name = '';
      token = '';
      haptic(10);
      toast('Profesor agregado al directorio', { type: 'success', duration: 2800 });
    } catch (e) {
      error = e.message;
      if (e.status === 409 && e.data && e.data.existing) {
        existing = e.data.existing;
      }
    } finally {
      submitting = false;
    }
  }
</script>

<svelte:head><title>Agregar profesor | Bisontontos</title></svelte:head>

<h1>Agregar un profesor</h1>
<p>¿No encuentras a tu profesor en la lista? Agrégalo aquí. Se creará con la etiqueta <span class="badge unverified">No verificado</span> y se vinculará automáticamente cuando aparezca en el PDF oficial de horarios.</p>

<form on:submit|preventDefault={submit} style="max-width:620px">
  <label class="field" for="name">Nombre completo</label>
  <input id="name" type="text" bind:value={name} placeholder="Ej. Juan Carlos Pérez López" maxlength="120" required autocomplete="name" autocapitalize="words" enterkeyhint="done" />
  <p class="hint">Escribe nombre y apellidos. No importan mayúsculas ni acentos para detectar duplicados.</p>

  <input type="text" bind:value={website} tabindex="-1" autocomplete="off" style="position:absolute;left:-9999px" aria-hidden="true" />

  <Turnstile onToken={(t) => (token = t)} />

  {#if error}
    <div class="error-box" role="alert">
      {error}
      {#if existing}
        <div style="margin-top:8px">
          ¿Ya existe? <a href={`/profesor/${existing.slug}`}>Ir al perfil de {existing.name}</a>
        </div>
      {/if}
    </div>
  {/if}

  {#if created}
    <div class="ok-box" role="status">
      Profesor agregado. <a href={`/profesor/${created.slug}`}>Ver perfil de {created.name}</a>
    </div>
  {/if}

  <button class="btn" type="submit" disabled={submitting}>{submitting ? 'Agregando...' : 'Agregar profesor'}</button>
</form>
