<script>
  import { createEventDispatcher } from 'svelte';
  import Sheet from './Sheet.svelte';
  import AddProfessorForm from './AddProfessorForm.svelte';

  /**
   * @typedef {Object} Props
   * @property {boolean} [open]
   */

  /** @type {Props} */
  let { open = false } = $props();

  const dispatch = createEventDispatcher();

  function forwardClose(event) {
    dispatch('close', event.detail);
  }

  function onCreated(event) {
    dispatch('created', event.detail);
  }
</script>

<Sheet open={open} title="Agregar profesor" fullscreen on:close={forwardClose}>
  <AddProfessorForm inSheet on:created={onCreated} />
</Sheet>
