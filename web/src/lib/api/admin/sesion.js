import { api } from '../../api.js';

export function iniciarSesion(credenciales) {
  return api('/admin/sesion', { method: 'POST', body: credenciales });
}
export function cerrarSesion() {
  return api('/admin/sesion', { method: 'DELETE' });
}
export function obtenerSesion() {
  return api('/admin/sesion');
}
export function obtenerEstadisticas() {
  return api('/admin/estadisticas');
}
export function obtenerBitacora() {
  return api('/admin/bitacora');
}
export function obtenerEventosSeguridad(limite = 100) {
  return api(`/admin/eventos-seguridad?limite=${limite}`);
}
