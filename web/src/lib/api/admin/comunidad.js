import { api } from '../../api.js';

export function listarResenas(estado = '') {
  return api('/admin/resenas' + (estado ? `?estado=${encodeURIComponent(estado)}` : ''));
}
export function actualizarResena(id, estado) {
  return api(`/admin/resenas/${id}`, { method: 'PATCH', body: { estado } });
}
export function eliminarResena(id) {
  return api(`/admin/resenas/${id}`, { method: 'DELETE' });
}

export function listarReportes(estado = '') {
  return api('/admin/reportes' + (estado ? `?estado=${encodeURIComponent(estado)}` : ''));
}
export function actualizarReporte(id, estado) {
  return api(`/admin/reportes/${id}`, { method: 'PATCH', body: { estado } });
}

export function listarSolicitudes() {
  return api('/admin/solicitudes');
}
export function actualizarSolicitud(id, estado) {
  return api(`/admin/solicitudes/${id}`, { method: 'PATCH', body: { estado } });
}

export function listarVinculaciones() {
  return api('/admin/vinculaciones');
}
export function actualizarVinculacion(id, cambios) {
  return api(`/admin/vinculaciones/${id}`, { method: 'PATCH', body: cambios });
}
