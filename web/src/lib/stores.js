import { writable } from 'svelte/store';
import { api } from './api.js';

export const siteConfig = writable({ turnstile_site_key: '', departments: [] });
export const stats = writable(null);

export async function loadConfig(force = false) {
  if (!force && typeof window !== 'undefined' && window.__btConfig) {
    siteConfig.set(window.__btConfig);
    return window.__btConfig;
  }
  try {
    const cfg = await api('/config');
    if (typeof window !== 'undefined') window.__btConfig = cfg;
    siteConfig.set(cfg);
    return cfg;
  } catch {
    return { turnstile_site_key: '', departments: [] };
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
