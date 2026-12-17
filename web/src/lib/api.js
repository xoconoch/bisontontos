export class ApiError extends Error {
  constructor(message, status, data) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.data = data;
    const err = data && data.error && typeof data.error === 'object' ? data.error : null;
    this.codigo = err?.codigo || '';
    this.campos = err?.campos || {};
  }
}

function cookieValue(name) {
  if (typeof document === 'undefined') return '';
  const prefix = name + '=';
  for (const part of document.cookie.split(';')) {
    const item = part.trim();
    if (item.startsWith(prefix)) {
      try { return decodeURIComponent(item.slice(prefix.length)); } catch { return item.slice(prefix.length); }
    }
  }
  return '';
}

export function errorMessage(data, fallback = 'Error de conexión') {
  const err = data && data.error;
  if (err && typeof err === 'object') return err.mensaje || fallback;
  if (typeof err === 'string') return err;
  return fallback;
}

export async function api(path, options = {}) {
  const opts = { credentials: 'include', ...options };
  const method = String(opts.method || 'GET').toUpperCase();
  opts.headers = { ...(opts.headers || {}) };
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    opts.headers['X-CSRF-Token'] = cookieValue('csrf_token');
  }
  if (opts.body && !(opts.body instanceof FormData)) {
    opts.headers = { 'Content-Type': 'application/json', ...opts.headers };
    if (typeof opts.body !== 'string') opts.body = JSON.stringify(opts.body);
  }
  const res = await fetch('/api' + path, opts);
  if (res.status === 204) return null;
  let data = null;
  try { data = await res.json(); } catch { data = null; }
  if (!res.ok) {
    throw new ApiError(errorMessage(data, 'Error de conexión'), res.status, data);
  }
  return data;
}

export function fmtAvg(v) {
  if (v === null || v === undefined) return 'Sin datos';
  return Number(v).toFixed(1);
}

export function fmtDate(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString('es-MX', { year: 'numeric', month: 'short', day: 'numeric' });
}

export function fmtDateTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('es-MX', { dateStyle: 'medium', timeStyle: 'short' });
}
