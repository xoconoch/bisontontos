# Bisontontos

Sitio de reseñas anónimas de profesores de la FCFM de la UANL. Usa una interfaz inspirada en el estilo Frutiger Metro / Y2K glossy de lucida.to, con backend en Go, SQLite y frontend en SvelteKit (SPA estática incrustada en el binario).

## Funciones

- Directorio de profesores con búsqueda por nombre, materia o departamento, filtros por Verificado / No Verificado y orden por promedio o número de reseñas.
- Perfiles con materias y grupos del PDF oficial de horarios, promedio general, desglose de reseñas nuevas e importadas y lista de reseñas.
- Reseñas anónimas sin cuenta: calidad 1 a 10, dificultad 1 a 5, recomendación, etiquetas, materia, periodo, alias opcional y comentario.
- Alta inmediata de profesores no verificados por parte de usuarios, con detección de duplicados y vinculación automática al PDF oficial normalizando mayúsculas y acentos.
- Sección pública de **Aulas libres** (`/aulas`): consulta por día y rango de horas qué aulas presenciales no tienen clase según el PDF oficial, con búsqueda por código, detalle de clases ocupadas, aviso de fecha de importación y lectura offline de la última consulta. Solo considera aulas que aparecen en al menos una entrada `PRESENCIAL`; las filas `EN LINEA` no ocupan aula física.
- Administración de materias en el panel de admin (pestaña "Materias"): alta manual con nombre canónico y variantes opcionales, y mezcla de materias que mueve profesores, cursos y reseñas al destino y guarda el nombre origen como alias persistente, de modo que futuras importaciones del PDF sigan mostrando la materia canónica.
- Reportes anónimos de aulas ocupadas desde el detalle de un aula libre (con aula, día y horario precargados, motivo opcional, honeypot y límite de 10 envíos/hora por IP). El admin los revisa en la pestaña "Aulas" y puede aprobarlos como ocupaciones manuales, rechazarlos o administrar ocupaciones manuales directamente; los reportes pendientes no afectan la disponibilidad pública.
- Importación manual del PDF oficial de horarios desde el panel de admin, con previsualización antes de aplicar, conteo de aulas/sesiones, advertencias de filas dudosas y selección explícita del semestre activo (usado en Aulas libres y en los horarios de los perfiles de profesores).
- Importación de las reseñas existentes de MisProfesores.com (escuela UANL FCFM), marcadas como importadas y con enlace a la fuente.
- Cola de vinculaciones pendientes para nombres ambiguos o parecidos, fusión y edición de profesores, moderación de reseñas, reportes y solicitudes de contacto.
- Anti abuso: Cloudflare Turnstile opcional, honeypot y límite de intentos por IP hasheada.
- Experiencia móvil tipo app: PWA instalable, navegación inferior, hojas táctiles, gestos de actualización, fuentes autoalojadas y lectura offline del contenido público ya visitado.

## Levantar con Docker

1. Copia `.env.example` a `.env` y define `ADMIN_PASSWORD` (mínimo 16 caracteres) y `SESSION_SECRET` (mínimo 32 caracteres); puedes generarlos con `openssl rand -base64 24` y `openssl rand -hex 32`.
2. Ejecuta `docker compose up -d --build`.
3. Abre `http://localhost:8080`. El panel de admin está en `/admin`.

Para importar datos entra al panel de admin:

- En "Resumen e importaciones" pega la URL del aviso de horarios de la FCFM y usa "Previsualizar PDF" y luego "Aplicar importación". Marca "Marcar como semestre activo al aplicar" si quieres publicarlo, o actívalo después en la sección "Semestre activo". El semestre activo se usa tanto en Aulas libres como en los horarios que se muestran en el perfil de cada profesor.
- Usa "Iniciar importación de MisProfesores" para copiar las reseñas existentes. Se ejecuta en segundo plano y se puede repetir sin duplicar reseñas.

También se puede importar por línea de comandos dentro del contenedor o en local:

```bash
go run . -import-horarios "https://www.fcfm.uanl.mx/avisos/horarios-de-clase-semestre-enero-junio-2027/" -semester enero-junio-2027 -apply -activate
go run . -import-misprofesores
go run . -import-misprofesores -only-verified
```

La opción `-only-verified` (o la casilla equivalente en el panel de admin) importa únicamente reseñas de profesores que ya existen como verificados en el directorio oficial, omitiendo el resto sin crear perfiles no verificados.

## Desarrollo local

Requisitos: Go 1.27.5 o superior, Node 24 o superior.

```bash
cd web
npm install
npm run build
cd ..
go run .
```

Para desarrollar el frontend con recarga en caliente:

```bash
# terminal 1
go run .
# terminal 2
cd web && npm run dev
```

Vite hace proxy de `/api` hacia `http://localhost:8080`.

## Variables de entorno

| Variable | Valor por defecto | Uso |
| --- | --- | --- |
| `PORT` | `8080` | Puerto HTTP |
| `DB_PATH` | `./data/bisontontos.db` | Ruta del archivo SQLite |
| `ADMIN_PASSWORD` | obligatoria | Contraseña del panel de admin. Mínimo 16 caracteres; el servidor no arranca con valores vacíos o de ejemplo |
| `SESSION_SECRET` | obligatoria | Secreto para firmar hashes de IP y etiquetar sesiones. Mínimo 32 caracteres; el servidor no arranca con valores vacíos o de ejemplo |
| `ADMIN_TOTP_SECRET` | obligatoria | Secreto TOTP base32 (mínimo 160 bits) para el autenticador. Genéralo con `go run . -totp-setup` |
| `ADMIN_TOTP_ISSUER` | `Bisontontos` | Nombre del emisor en la URI `otpauth://` del autenticador |
| `ADMIN_TOTP_ACCOUNT` | `admin` | Cuenta mostrada en el autenticador |
| `DATA_RETENTION_DAYS` | `180` | Días de retención de solicitudes/reportes resueltos y hashes de IP |
| `TURNSTILE_SITE_KEY` | vacío | Site key de Cloudflare Turnstile. Si está vacío no se muestra captcha |
| `TURNSTILE_SECRET_KEY` | vacío | Secret key de Cloudflare Turnstile |
| `CLIENT_IP_HEADER` | `x-real-ip` | Header del proxy con la IP real (`x-real-ip`, `cf-connecting-ip`, `x-forwarded-for` o `none`). Solo se confía si la conexión viene de `TRUSTED_PROXY_CIDRS` |
| `TRUSTED_PROXY_CIDRS` | `127.0.0.0/8,::1/128,172.16.0.0/12` | CIDRs de proxies de confianza (nginx local y red Docker) |
| `IMPORT_ALLOWED_HOSTS` | `www.fcfm.uanl.mx,fcfm.uanl.mx,www.uanl.mx,uanl.mx` | Dominios permitidos para importar el PDF de horarios por URL |
| `WEB_DIR` | vacío | Carpeta con el build de Svelte para servir desde disco en desarrollo |

## Autenticación en dos pasos (TOTP)

El panel `/admin` requiere contraseña y un código TOTP de 6 dígitos de una app autenticadora (Google Authenticator, Aegis, 1Password, etc.). Para configurarlo:

```bash
# Genera un secreto nuevo y la URI otpauth:// para importarla en el autenticador
go run . -totp-setup

# Si ya tienes ADMIN_TOTP_SECRET en el entorno, muestra su URI otpauth://
go run . -totp-uri
```

Copia el `ADMIN_TOTP_SECRET` a tu `.env` (y a producción) y escanea/importa la URI. Cada código solo puede usarse una vez.

## Seguridad

- CSRF con doble cookie (`csrf_token` + header `X-CSRF-Token`) y validación de `Origin` en peticiones mutantes.
- Sesiones admin opacas guardadas hasheadas en SQLite, revocables en logout y al rotar `ADMIN_PASSWORD`.
- Rate limiting por IP confiable y global, con límites acotados en memoria.
- CSP con nonce por petición, HSTS en HTTPS, COOP/CORP y cabeceras de endurecimiento.
- Eventos de seguridad (login fallido/exitoso, logout, bloqueos, acciones admin, CSRF rechazado) en la tabla `security_events`, consultables en `GET /api/admin/security-events`.
- Retención configurable con `DATA_RETENTION_DAYS` para solicitudes/reportes resueltos y hashes de IP.

## Notas

- Las reseñas importadas de MisProfesores.com se muestran con atribución y enlace a la fuente. El operador del sitio asume la responsabilidad de su uso.
- Aulas libres requiere reimportar el PDF después de actualizar el sitio si la base venía de una versión anterior: los cursos previos no guardaban aula ni día, así que el semestre activo debe importarse de nuevo (sin duplicar profesores ni reseñas) para poblar las sesiones de aula.
- La lista verificada se deriva del PDF de horarios publicado por la FCFM. Los profesores que solo existen en MisProfesores o fueron agregados por usuarios llevan la etiqueta "No verificado".
- Los datos se guardan en un volumen Docker persistente. Respalda el archivo SQLite de forma periódica.
- Contacto del sitio: contacto@cordovault.com

## Volumen y respaldos

El `docker-compose.yml` usa el volumen nombrado `bisontes_bisontontos_data` montado en `/data`. Ahí vive el archivo `bisontontos.db`. Antes de hacer cambios masivos de vinculación se guardó un respaldo en `/data/backups/bisontontos-before-links-20261214.db` dentro del mismo volumen.

Los profesores pueden tener varias fuentes de MisProfesores vinculadas mediante la tabla `professor_sources`, así que al fusionar perfiles o reimportar MisProfesores no se vuelven a crear duplicados para los identificadores ya vinculados.
