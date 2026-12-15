import { writable } from 'svelte/store';
import { api } from './api.js';

const defaultConfig = { turnstile_site_key: '', subjects: [], departments: [] };
export const siteConfig = writable(defaultConfig);
export const stats = writable(null);

export async function loadConfig(force = false) {
  if (!force && typeof window !== 'undefined' && window.__btConfig) {
    siteConfig.set(window.__btConfig);
    return window.__btConfig;
  }
  try {
    const cfg = await api('/config');
    const normalized = { ...defaultConfig, ...cfg, departments: Array.isArray(cfg.departments) ? cfg.departments : [] };
    if (typeof window !== 'undefined') window.__btConfig = normalized;
    siteConfig.set(normalized);
    return normalized;
  } catch {
    return defaultConfig;
  }
}

export async function loadStats() {
  try {
    const st = await api('/stats');
    stats.set(st);
    return st;
  } catch {
    return null;
  }
}
