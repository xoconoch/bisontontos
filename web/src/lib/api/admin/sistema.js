import { api } from '../../api.js';

export function listarImportaciones() {
  return api('/admin/importaciones');
}
export function previsualizarHorarios(formData) {
  return api('/admin/importaciones/horarios', { method: 'POST', body: formData });
}
export function importarHorarios(payload) {
  return api('/admin/importaciones/horarios', { method: 'POST', body: payload });
}
export function iniciarImportacionMisProfesores(payload) {
  return api('/admin/importaciones/misprofesores', { method: 'POST', body: payload });
}
export function estadoImportacionMisProfesores() {
  return api('/admin/importaciones/misprofesores');
}
export function listarTokens() {
  return api('/admin/tokens');
}
export function crearToken(payload) {
  return api('/admin/tokens', { method: 'POST', body: payload });
}
export function revocarToken(id) {
  return api(`/admin/tokens/${id}`, { method: 'DELETE' });
}
export function subirDump() {
  return api('/admin/dump', { method: 'POST' });
}
