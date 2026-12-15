const KEY_RECENT = 'bt_recent_searches';
const KEY_PREFS = 'bt_directory_prefs';
const KEY_VISITS = 'bt_visits';
const KEY_INSTALL_SNOOZE = 'bt_install_snoozed_until';

function safeParse(raw, fallback) {
  if (!raw) return fallback;
  try {
    const value = JSON.parse(raw);
    return value ?? fallback;
  } catch {
    return fallback;
  }
}

export function readJSON(key, fallback = null) {
  if (typeof localStorage === 'undefined') return fallback;
  try {
    return safeParse(localStorage.getItem(key), fallback);
  } catch {
    return fallback;
  }
}

export function writeJSON(key, value) {
  if (typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Almacenamiento no disponible o lleno.
  }
}

export function readSession(key, fallback = null) {
  if (typeof sessionStorage === 'undefined') return fallback;
  try {
    return safeParse(sessionStorage.getItem(key), fallback);
  } catch {
    return fallback;
  }
}

export function writeSession(key, value) {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Almacenamiento no disponible o lleno.
  }
}

export function removeSession(key) {
  if (typeof sessionStorage === 'undefined') return;
  try {
    sessionStorage.removeItem(key);
  } catch {
    // Sin acceso.
  }
}

export function getRecentSearches() {
  const list = readJSON(KEY_RECENT, []);
  return Array.isArray(list) ? list.filter((x) => typeof x === 'string' && x.trim()).slice(0, 5) : [];
}

export function addRecentSearch(query) {
  const clean = String(query || '').trim();
  if (clean.length < 2) return;
  const lower = clean.toLocaleLowerCase('es');
  const next = [clean, ...getRecentSearches().filter((item) => item.toLocaleLowerCase('es') !== lower)].slice(0, 5);
  writeJSON(KEY_RECENT, next);
}

export function clearRecentSearches() {
  writeJSON(KEY_RECENT, []);
}

export function getDirectoryPrefs() {
  const prefs = readJSON(KEY_PREFS, {});
  return {
    sort: typeof prefs.sort === 'string' && prefs.sort ? prefs.sort : 'reviews',
    verified: prefs.verified === 'verified' || prefs.verified === 'unverified' ? prefs.verified : '',
    department: typeof prefs.department === 'string' ? prefs.department : ''
  };
}

export function saveDirectoryPrefs(prefs) {
  writeJSON(KEY_PREFS, {
    sort: prefs.sort || 'reviews',
    verified: prefs.verified || '',
    department: prefs.department || ''
  });
}

export function registerVisit() {
  if (typeof sessionStorage === 'undefined') return 0;
  try {
    const already = sessionStorage.getItem('bt_visit_counted');
    let visits = Number(localStorage.getItem(KEY_VISITS) || 0) || 0;
    if (!already) {
      visits += 1;
      localStorage.setItem(KEY_VISITS, String(visits));
      sessionStorage.setItem('bt_visit_counted', '1');
    }
    return visits;
  } catch {
    return 0;
  }
}

export function getInstallSnoozedUntil() {
  const value = Number(readJSON(KEY_INSTALL_SNOOZE, 0));
  return Number.isFinite(value) ? value : 0;
}

export function snoozeInstall(days = 14) {
  writeJSON(KEY_INSTALL_SNOOZE, Date.now() + days * 24 * 60 * 60 * 1000);
}

// Estado en memoria del directorio para restaurar resultados y scroll al volver de un perfil.
export const directoryMemory = {
  loaded: false,
  search: '',
  items: [],
  total: 0,
  page: 1,
  loadedPages: 1,
  scrollY: 0,
  q: '',
  sort: 'reviews',
  verified: '',
  department: ''
};
