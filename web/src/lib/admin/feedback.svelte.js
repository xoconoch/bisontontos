import { toast } from '$lib/ui.svelte.js';

export function ok(message) {
  toast(message, { type: 'success', duration: 3200 });
}

export function fail(err, fallback = 'Ocurrió un error') {
  toast((err && err.message) || fallback, { type: 'error', duration: 6000 });
}

export function camposDe(err) {
  return (err && err.campos) || {};
}
