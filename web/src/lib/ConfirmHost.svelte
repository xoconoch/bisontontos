<script>
  import { uiState, settleConfirm } from './ui.svelte.js';
  import Sheet from './Sheet.svelte';

  function onClose() {
    settleConfirm(false);
  }
</script>

<Sheet open={Boolean(uiState.confirmRequest)} title={uiState.confirmRequest?.title || '¿Continuar?'} variant="confirm" on:close={onClose}>
  {#if uiState.confirmRequest}
    <p class="confirm-message">{uiState.confirmRequest.message}</p>
    <div class="confirm-actions">
      <button class="btn dark sheet-btn" type="button" onclick={() => settleConfirm(false)}>
        {uiState.confirmRequest.cancelLabel || 'Cancelar'}
      </button>
      <button
        class="btn sheet-btn"
        class:danger={uiState.confirmRequest.danger}
        type="button"
        data-autofocus
        onclick={() => settleConfirm(true)}
      >
        {uiState.confirmRequest.confirmLabel || 'Confirmar'}
      </button>
    </div>
  {/if}
</Sheet>

<style>
  .confirm-message {
    margin: 2px 0 18px;
    font-size: 0.96rem;
    line-height: 1.5;
    color: #3a2a30;
  }

  .confirm-actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }

  .sheet-btn {
    min-height: 46px;
    width: 100%;
  }

  .btn.danger {
    background: linear-gradient(180deg, #ff8a8a 0%, #e23c3c 48%, #a51c1c 100%);
    border-color: #3d0808;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.65), 0 3px 0 #2b0606;
    text-shadow: 1px 1px 0 #5a0f0f;
  }
</style>
