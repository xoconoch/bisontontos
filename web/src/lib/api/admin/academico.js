import { api } from '../../api.js';

export function listarMaterias() {
  return api('/admin/materias');
}
export function crearMateria({ nombre, alias }) {
  return api('/admin/materias', { method: 'POST', body: { nombre, alias } });
}
export function fusionarMateria(idOrigen, haciaId) {
  return api(`/admin/materias/${idOrigen}/fusionar`, { method: 'POST', body: { hacia_id: Number(haciaId) } });
}

export function listarSemestres() {
  return api('/admin/semestres');
}
export function activarSemestre(nombre) {
  return api(`/admin/semestres/${encodeURIComponent(nombre)}`, { method: 'PATCH', body: { activo: true } });
}

export function obtenerMetaAulas() {
  return api('/admin/aulas/meta');
}
export function listarReportesAula(estado = '') {
  return api('/admin/reportes-aula' + (estado ? `?estado=${encodeURIComponent(estado)}` : ''));
}
export function actualizarReporteAula(id, cambios) {
  return api(`/admin/reportes-aula/${id}`, { method: 'PATCH', body: cambios });
}
export function listarOcupaciones() {
  return api('/admin/ocupaciones');
}
export function crearOcupacion(cambios) {
  return api('/admin/ocupaciones', { method: 'POST', body: cambios });
}
export function actualizarOcupacion(id, cambios) {
  return api(`/admin/ocupaciones/${id}`, { method: 'PATCH', body: cambios });
}
export function eliminarOcupacion(id) {
  return api(`/admin/ocupaciones/${id}`, { method: 'DELETE' });
}
