import { api } from './api.js';

const defaultConfig = { version: '', clave_sitio_turnstile: '', materias: [] };

export const appState = $state({
  config: defaultConfig,
  stats: null
});

export async function loadConfig(force = false) {
  if (!force && typeof window !== 'undefined' && window.__btConfig) {
    appState.config = window.__btConfig;
    return window.__btConfig;
  }
  try {
    const cfg = await api('/configuracion');
    const normalized = { ...defaultConfig, ...cfg };
    if (typeof window !== 'undefined') window.__btConfig = normalized;
    appState.config = normalized;
    return normalized;
  } catch {
    return defaultConfig;
  }
}

export async function loadStats() {
  try {
    const st = await api('/estadisticas');
    appState.stats = st;
    return st;
  } catch {
    return null;
  }
}
