import { api } from '../../api.js';

export function buscarEjercicios(params = {}) {
  const q = new URLSearchParams();
  if (params.buscar) q.set('buscar', params.buscar);
  q.set('limite', String(params.limite || 10));
  if (params.pagina) q.set('pagina', String(params.pagina));
  return api(`/ejercicios?${q}`);
}
export function obtenerEjercicio(id) {
  return api(`/ejercicios/${encodeURIComponent(id)}`);
}
export function crearEjercicios(ejercicios) {
  return api('/admin/ejercicios', { method: 'POST', body: { ejercicios } });
}
export function actualizarEjercicio(id, ejercicio) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}`, { method: 'PUT', body: ejercicio });
}
export function eliminarEjercicio(id) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
export function subirFigura(archivo) {
  const fd = new FormData();
  fd.append('archivo', archivo);
  return api('/admin/figuras', { method: 'POST', body: fd });
}
export function listarRelaciones(id) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}/relaciones`);
}
export function agregarRelacion(id, relacion) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}/relaciones`, { method: 'POST', body: relacion });
}
export function eliminarRelacion(id, relacionId) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}/relaciones/${relacionId}`, { method: 'DELETE' });
}
export function agregarFigura(id, figura) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}/figuras`, { method: 'POST', body: figura });
}
export function eliminarFigura(id, figuraId) {
  return api(`/admin/ejercicios/${encodeURIComponent(id)}/figuras/${encodeURIComponent(figuraId)}`, { method: 'DELETE' });
}
