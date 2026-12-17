import { api } from '../../api.js';

export function listarProfesores(params = {}) {
  const q = new URLSearchParams();
  if (params.pagina) q.set('pagina', String(params.pagina));
  if (params.limite) q.set('limite', String(params.limite));
  if (params.buscar) q.set('buscar', params.buscar);
  if (params.verificado) q.set('verificado', params.verificado);
  if (params.orden) q.set('orden', params.orden);
  const qs = q.toString();
  return api('/admin/profesores' + (qs ? `?${qs}` : ''));
}
export function actualizarProfesor(id, cambios) {
  return api(`/admin/profesores/${id}`, { method: 'PATCH', body: cambios });
}
export function eliminarProfesor(id) {
  return api(`/admin/profesores/${id}`, { method: 'DELETE' });
}
export function fusionarProfesor(idOrigen, haciaId) {
  return api(`/admin/profesores/${idOrigen}/fusionar`, { method: 'POST', body: { hacia_id: Number(haciaId) } });
}
