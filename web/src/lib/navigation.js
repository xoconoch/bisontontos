import { writable, get } from 'svelte/store';
import { goto } from '$app/navigation';

export const hasInternalHistory = writable(false);

export async function goBack(fallback = '/') {
  if (get(hasInternalHistory)) {
    history.back();
    return;
  }
  await goto(fallback);
}
