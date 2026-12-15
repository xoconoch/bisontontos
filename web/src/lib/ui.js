import { writable, get } from 'svelte/store';

export const toasts = writable([]);
let nextToastId = 1;

export function toast(message, options = {}) {
  const id = nextToastId++;
  const item = {
    id,
    message,
    type: 'info',
    duration: 4500,
    action: null,
    ...options
  };
  toasts.update((list) => [...list.slice(-2), item]);
  if (item.duration > 0) {
    setTimeout(() => dismissToast(id), item.duration);
  }
  return id;
}

export function dismissToast(id) {
  toasts.update((list) => list.filter((t) => t.id !== id));
}

export function haptic(pattern = 8) {
  try {
    if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') {
      navigator.vibrate(pattern);
    }
  } catch {
    // La vibración es una mejora progresiva.
  }
}

export const confirmRequest = writable(null);

export function confirmSheet(options = {}) {
  return new Promise((resolve) => {
    confirmRequest.set({
      title: '¿Continuar?',
      message: '',
      confirmLabel: 'Confirmar',
      cancelLabel: 'Cancelar',
      danger: false,
      ...options,
      resolve
    });
  });
}

export function settleConfirm(value) {
  const current = get(confirmRequest);
  confirmRequest.set(null);
  if (value) haptic(8);
  if (current && typeof current.resolve === 'function') current.resolve(value);
}
