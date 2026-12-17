# Changelog

Todas las fechas usan formato ISO (UTC).

## [1.0.0] - 2026-12-17

Primera versión estable de Bisontontos.

### API y contrato
- API rehecha en español y organizada por recursos: lecturas públicas y escrituras ciudadanas bajo `/api`; todo lo autenticado bajo `/api/admin`.
- Errores estructurados `{"error":{"codigo","mensaje","campos"}}`.
- Paginación uniforme `{elementos,total,pagina,limite}`, `PATCH` con recurso actualizado y `DELETE` con `204`.
- Estados de reseñas, reportes, solicitudes, vinculaciones y reportes de aula normalizados en español.
- Ejercicios unificados en `/api/admin/ejercicios` con upsert por `id_externo` y validación estricta; relaciones y figuras en español; scope de tokens `ejercicios:escribir`.
- Importaciones separadas de bitácora; estadísticas y eventos de seguridad como recursos propios.
- Contrato OpenAPI 3.1 en `docs/openapi.yaml` con test de cobertura de rutas.
- Endurecimiento CSRF: solo los tokens Bearer válidos eximen la validación.

### Interfaz
- Migración completa del SPA a Svelte 5 (runes) y stores en módulos `.svelte.js`.
- Administración reorganizada en rutas hijas con login separado, navegación agrupada y cliente HTTP modular.
- Nuevas pantallas de bitácora, eventos de seguridad, estado de importaciones y gestión de ejercicios.
- Corrección de overflow horizontal en todas las secciones del panel de administración.
- Service worker y cliente HTTP adaptados al nuevo contrato.

### Versionado y despliegue
- Versión `1.0.0` visible en `-version`, `GET /api/configuracion`, OpenAPI y metadatos de imagen Docker.
- Workflow de Docker con disparo por tags `v*` y publicación de tag semver.
