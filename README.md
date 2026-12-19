# Bisontontos

Bisontontos es un proyecto hecho por estudiantes de la FCFM de la UANL. Busca reunir en un solo lugar herramientas, recursos y espacios de apoyo para la comunidad estudiantil: por ejemplo, el directorio y las reseñas de profesores, la consulta de aulas libres, el registro de profesores que aún no están en el directorio y un formulario de contacto para correcciones o reportes. No es un sitio oficial ni intenta cubrir todo lo que necesita la facultad; es un agregado de utilidades que se mantiene con datos públicos y aportes de la comunidad.

Técnicamente, el backend está en Go con SQLite y el frontend en SvelteKit como SPA estática incrustada en el binario.

## Qué incluye

- **Directorio y reseñas:** búsqueda y filtros de profesores, perfiles con materias y horarios oficiales, reseñas anónimas con calificación, dificultad, recomendación, etiquetas y comentarios.
- **Aulas libres (`/aulas`):** consulta de aulas presenciales disponibles por día y horario según el PDF oficial de horarios, con reportes de ocupación y lectura offline de la última consulta.
- **Ejercicios (`/ejercicios`):** banco de ejercicios sin materia, nivel ni etiquetas fijas. Cada ejercicio guarda su fuente Typst, su fuente KaTeX y metadata de procedencia; la clasificación vive en un espacio vectorial (SQLite + `sqlite-vec`) y se consulta con búsqueda semántica en lenguaje natural y por ejercicios similares. Cada tarjeta permite copiar LaTeX o Typst y enlaza a la fuente y licencia originales.
- **Agregar profesores:** formulario para registrar profesores que no aparecen en el directorio, con búsqueda previa para detectar duplicados.
- **Importaciones:** PDF oficial de horarios desde el panel de admin (con previsualización y semestre activo) y reseñas de MisProfesores.com marcadas como importadas y con enlace a la fuente.
- **Administración:** edición y fusión de profesores, vínculos pendientes, administración de materias, moderación de reseñas, reportes y solicitudes.
- **Uso desde el celular:** PWA instalable con lectura offline, antiabuso con Turnstile opcional, límites por IP y panel `/admin` con contraseña y TOTP.

## Levantar con Docker

1. Ejecuta `./scripts/pre-setup.sh`: crea `.env` a partir de `.env.example` si no existe, genera `ADMIN_PASSWORD`, `SESSION_SECRET` y `ADMIN_TOTP_SECRET` (si están vacíos) y muestra la URI `otpauth://` para configurar tu aplicación TOTP. `docker-compose.yml` carga todas las variables de ambos servicios directamente desde `.env` con `env_file`, así que no hace falta duplicarlas en el compose.
2. Configura la búsqueda semántica en `.env`: `ML_API_KEY`, `ML_URL`, `EMBEDDING_MODEL` y `EMBEDDING_DIM`. Si usas el contenedor `bisontontos-ml` incluido, deja `ML_URL=http://bisontontos-ml:8000`; si corre en otra máquina, apunta `ML_URL` a su URL. Para Intel GPU con OpenVINO se usa `PRIMARY_PROVIDER=OpenVINOExecutionProvider` y `PRIMARY_PROVIDER_OPTIONS` (ver `.env.example`); en una máquina sin `/dev/dri` elimina el bloque `devices` del servicio `bisontontos-ml` o usa `CPUExecutionProvider`.
3. Ejecuta `docker compose --profile ml up -d` (o `docker compose up -d` si el servicio ML está en otra máquina y no quieres levantar el local). Si construyes las imágenes localmente, usa `docker build` en ambos repos antes de levantar.
4. Espera a que el servicio ML descargue el modelo y responde `GET http://127.0.0.1:8000/health`.
5. Abre `http://localhost:8080/admin`: en `/admin/tokens` puedes generar y revocar tokens para el pusher, y en `/admin/ejercicios` puedes insertar un ejercicio manualmente con todos sus campos (fuentes Typst/KaTeX, resumen, metadata pedagógica y procedencia). El banco público está en `/ejercicios`.

Desde el panel de admin puedes importar el PDF de horarios (previsualizar, aplicar y marcar el semestre activo) e iniciar la importación de reseñas de MisProfesores en segundo plano, repetible sin duplicar reseñas.

### Formato numérico de ejercicios

Los ejercicios nuevos deben usar formato numérico mexicano (coma para miles y punto decimal) según `docs/prompt-ejercicios.md`. Para corregir ejercicios existentes, actualízalos por lotes con `POST /api/admin/ejercicios` usando un token con scope `ejercicios:escribir` creado en `/admin/tokens`.

### Versiones y releases

La versión actual del binario se expone en `GET /api/configuracion` (`version`) y en `docs/openapi.yaml`. Las releases se marcan con tags semver `vMAJOR.MINOR.PATCH` (empezando en `v1.0.0`); el workflow de Docker publica la imagen con el tag de la versión además de `latest`. El historial de cambios vive en [`CHANGELOG.md`](CHANGELOG.md).

## Desarrollo local

Requisitos: Go 1.27.5 o superior y Node 24 o superior.

```bash
cd web && npm install && npm run build
cd .. && go run .
```

Para recarga en caliente del frontend, ejecuta `go run .` en una terminal y `cd web && npm run dev` en otra; Vite hace proxy de `/api` a `http://localhost:8080`.

### Ejercicios y búsqueda semántica

Los ejercicios viven en SQLite (no hay archivos de contenido versionados). Puedes insertarlos manualmente desde `/admin/ejercicios` o cargarlos por API con un token de scope `ejercicios:escribir` creado en `/admin/tokens`.

```bash
curl -X POST http://localhost:8080/api/admin/ejercicios \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"ejercicios": [{
    "id_externo": "algebra-1",
    "identificacion": {
      "numeros_ejercicio": ["8"], "seccion": "2.5", "capitulo": "2", "tipo_ejercicio": "regular"
    },
    "typst": "Resuelve $2x^2 + 9x - 5 = 0$.",
    "katex": "Resuelve \\(2x^2 + 9x - 5 = 0\\).",
    "resumen": "Ejercicio sobre ecuaciones cuadráticas: resolver por factorización un trinomio con coeficientes enteros.",
    "pedagogico": {
      "dominio": "Álgebra", "tema": "Ecuaciones cuadráticas", "subtema": "Factorización",
      "nivel": "introductorio", "tipo": "cálculo",
      "competencias": ["factorizar", "resolver ecuaciones"],
      "prerequisitos": ["productos notables"],
      "palabras_clave": ["ecuación cuadrática", "factorización"],
      "sinonimos": ["ecuación de segundo grado"]
    },
    "metadatos": {
      "autores": "OpenStax", "titulo": "Algebra", "edicion": "2e",
      "editorial": "OpenStax", "anio": 2020, "ubicacion": "§2.5 ej. 8",
      "url": "https://openstax.org/books/algebra", "licencia": "CC BY 4.0",
      "url_licencia": "https://creativecommons.org/licenses/by/4.0/",
      "idioma_original": "en", "atribucion": "Traducción propia"
    }
  }]}'
```

- Toda la API está en español (rutas, parámetros, claves de respuesta, enums y errores). El contrato completo está en [`docs/openapi.yaml`](docs/openapi.yaml); un test de Go verifica que todas las rutas registradas estén documentadas.
- Los errores usan la forma `{"error":{"codigo":"...","mensaje":"...","campos":{...}}}` (`campos` solo en validaciones). Las colecciones usan `{"elementos":[...]}`; las paginadas agregan `total`, `pagina` y `limite`.
- `POST /api/admin/ejercicios` acepta siempre `{"ejercicios":[...]}` (hasta 500, 16 MB), aplica la validación estricta documentada, crea o actualiza por `id_externo` (si se envía) y devuelve `{"elementos":[{"id","id_externo","creado"}],"creados":N,"actualizados":M}`. Requiere sesión admin o Bearer con scope `ejercicios:escribir`.
- `PUT /api/admin/ejercicios/{id}` y `DELETE /api/admin/ejercicios/{id}` (admin o Bearer `ejercicios:escribir`); `DELETE` responde `204`.
- `GET /api/ejercicios` es público (con rate limit por IP) y unifica explorar, filtrar y buscar. Parámetros: `buscar` (opcional, máx. 500), filtros pedagógicos `dominio`, `tema`, `subtema`, `nivel`, `tipo`, `competencia`, `palabra_clave`, `etiqueta` (también acepta `etiquetas`); filtros bibliográficos `autor`, `titulo`, `editorial`, `anio`, `licencia`, `idioma`; filtros de identificación `ejercicio`, `seccion`, `capitulo`; paginación uniforme `pagina`, `limite` (máx. 100); `orden=similitud|canonico|aleatorio` (por defecto `similitud`; sin `buscar` cae a `canonico`; `canonico` ordena por título, capítulo, sección y número, y `aleatorio` acepta `semilla` opcional para paginar de forma estable); y `modo=crudo|centrado|hibrido` (por defecto `crudo`). Los filtros se pueden repetir o separar con coma (OR dentro del mismo filtro, AND entre filtros) y se normalizan sin acentos ni mayúsculas. Cuando se usa `ejercicio`, primero se devuelven todas las coincidencias primarias y después los ejercicios que enlazan a alguna de ellas. Sin `buscar` explora en orden canónico (salvo `orden=aleatorio`); con `buscar` intenta búsqueda semántica y combina el ranking vectorial con el índice léxico FTS5 (BM25 con prefijos) y búsqueda difusa por trigramas/edición; si el servicio ML no está disponible degrada a búsqueda léxica y responde `degradado: true`.
- Cada ejercicio incluye `identificacion` obligatoria al crear o actualizar: `{ "numeros_ejercicio": ["384"], "seccion": "6.9", "capitulo": "6", "tipo_ejercicio": "regular|adicional|repaso" }`. `numeros_ejercicio` es un arreglo no vacío: una tarjeta puede representar un ejercicio individual o un conjunto colapsado (por ejemplo `["46", "47", "48", "49"]`). Las referencias textuales como «ejercicio anterior», «expresión anterior», «problema anterior» o «ejercicio 12» se resuelven por obra, sección y número (cualquier número del conjunto resuelve a su tarjeta) y se devuelven en `referencias` con `destino_numeros_ejercicio` para que la web las convierta en hipervínculos. Las relaciones manuales se devuelven además en `relacionados` con `numeros_ejercicio` cuando no tienen texto inline.
- Los números de ejercicio viven en la tabla normalizada `exercise_numbers`; las bases de datos anteriores a `1.0.5` se migran automáticamente al arrancar. Las migraciones y reparaciones de datos se versionan con `PRAGMA user_version` y se ejecutan una sola vez; los arranques posteriores no recorren tablas completas. La limpieza de retención se ejecuta 5 minutos después de arrancar y luego cada 24 h usando índices parciales. Al recibir `SIGTERM`/`SIGINT` el proceso hace un apagado ordenado con checkpoint WAL y cierre de SQLite.
- **Figuras:** `POST /api/admin/figuras` (sesión admin o Bearer `ejercicios:escribir`) recibe `multipart/form-data` con el campo `archivo` (JPEG, PNG o WebP, máx. 10 MB), optimiza automáticamente a WebP (máx. 1600 px de lado mayor, sin metadatos, orientación EXIF corregida) y devuelve `{id,url,ancho,alto,mime,bytes}`. Las imágenes se guardan en `<directorio de DB>/figuras/` y se sirven públicamente en `GET /api/figuras/{id}` con caché inmutable. Los ejercicios aceptan `figuras: [{id, figura_id o url, alt, leyenda?}]`; los marcadores `{{figura:fig-1}}` en `katex` insertan la figura en ese punto.
- **Relaciones manuales:** `GET/POST /api/admin/ejercicios/{id}/relaciones` y `DELETE /api/admin/ejercicios/{id}/relaciones/{relationId}` (204) permiten administrar relaciones manuales con o sin texto; las manuales con texto tienen prioridad sobre las automáticas y las manuales sin texto se muestran en «Ejercicios relacionados». Las figuras de ejercicios existentes se administran con `POST /api/admin/ejercicios/{id}/figuras` y `DELETE /api/admin/ejercicios/{id}/figuras/{figureId}`. Todos los endpoints admin de ejercicios, relaciones y figuras aceptan sesión admin o `Authorization: Bearer <token>` con scope `ejercicios:escribir`.
- `GET /api/ejercicios/facetas` devuelve conteos disyuntivos por `dominios`, `temas`, `niveles`, `tipos` e `idiomas`, aplicando el resto de filtros y `buscar`.
- `GET /api/ejercicios/{id}/similares` usa solo el vector almacenado. Las respuestas de listado usan `elementos`, `total`, `pagina`, `limite`, `modo` y `degradado`/`embebido` según corresponda.
- Al cambiar `katex`, `resumen` o los campos de `pedagogico` que alimentan el vector su vector se invalida y queda pendiente; queda excluido de resultados vectoriales hasta que se recalcule. `DELETE` es duro.
- El texto que se embebe se deriva de forma determinista desde KaTeX (se quitan comandos LaTeX), el resumen y los campos curados de `pedagogico` (`tema`, `subtema`, `palabras_clave` y `sinonimos`); la metadata de procedencia no entra al vector.
- Para generar payloads enriquecidos de forma consistente (resumen, metadata pedagógica, Typst con `dif`, KaTeX y procedencia) puedes usar el prompt de `docs/prompt-ejercicios.md`.
- Dos campos **aportados por el cliente** (no los genera el servidor):
  - `resumen`: resumen en lenguaje natural del ejercicio; se antepone al texto que se embebe y se indexa en FTS5. Cambiarlo invalida el vector para recalcularlo.
  - `pedagogico`: objeto JSON libre con metadata pedagógica (dominio, tema, subtema, nivel, tipo, competencias, palabras clave, sinónimos y, opcionalmente, `etiquetas` como `["Usar calculadora"]`); se guarda, se devuelve en la API y se indexa para filtros, facetas y búsqueda léxica. Sus campos `tema`, `subtema`, `palabras_clave` y `sinonimos` también enriquecen el texto que se embebe. Debe ser un objeto JSON (máximo 4000 caracteres en `resumen`).
- **Rutas públicas:** `GET /api/configuracion`, `GET /api/estadisticas`, `GET /api/resenas/recientes`, `GET/POST /api/profesores`, `GET /api/profesores/{slug}`, `GET/POST /api/profesores/{slug}/resenas`, `POST /api/resenas/{id}/reportes`, `POST /api/solicitudes`, `GET /api/aulas`, `POST /api/reportes-aula`, `GET /api/ejercicios`, `GET /api/ejercicios/facetas`, `GET /api/ejercicios/{id}`, `GET /api/ejercicios/{id}/similares` y `GET /api/figuras/{id}`.
- **Rutas admin:** todo lo autenticado vive bajo `/api/admin` (sesión, estadísticas, bitácora, eventos-seguridad, tokens, profesores, reseñas, reportes, solicitudes, vinculaciones, materias, semestres, aulas/meta, reportes-aula, ocupaciones, importaciones, ejercicios y figuras). Consulta `docs/openapi.yaml` para métodos, payloads y códigos.

#### Servicio ML (`bisontontos-ml`)

Bisontontos no ejecuta el modelo de embeddings: llama por HTTP a un servicio externo (estilo Immich) configurado con `ML_URL` y opcional `ML_API_KEY`. El contrato es:

- `POST {ML_URL}/embed` con `{"texts": ["..."], "input_type": "query"|"passage"}` y encabezado opcional `Authorization: Bearer {ML_API_KEY}`; responde `{"embeddings": [[...]], "model": "...", "dim": N}`. Bisontontos manda `query` al buscar y `passage` al embeber ejercicios.
- `GET {ML_URL}/health` para verificar disponibilidad.

El servicio `bisontontos-ml` usa ONNX Runtime en CPU por defecto (<1 GB de RAM con `intfloat/multilingual-e5-base` cuantizado a int8, ~700 MB de RSS) y puede acelerarse con OpenVINO (Intel GPU/CPU/NPU) o CUDA usando `PRIMARY_PROVIDER`/`PRIMARY_PROVIDER_OPTIONS`; su imagen OpenVINO se compila con `--build-arg DEVICE=openvino` y `--device /dev/dri`. Consulta `../bisontontos-ml/README.md`.

Un worker interno en Bisontontos revisa cada pocos segundos los ejercicios pendientes, los manda en lotes al servicio y guarda los vectores normalizados en la tabla virtual `exercise_vectors` de `sqlite-vec` (la dimensión fija se configura con `EMBEDDING_DIM`, por defecto 768, y `EMBEDDING_MODEL`, por defecto `intfloat/multilingual-e5-base`). Si cambia el modelo, la dimensión o la versión del formato de texto embebido (`embedding_settings.text_version`), todos los vectores se invalidan y se reembeben automáticamente al arrancar. Para forzar un reembebido completo sin cambiar de modelo, usa una etiqueta versionada en `EMBEDDING_MODEL` (p. ej. `intfloat/multilingual-e5-base#reembed-2026-12-18`) y reinicia el contenedor; conserva esa etiqueta en arranques posteriores. Si el servicio no está disponible, la búsqueda por texto devuelve 503 controlado y «similares» por id sigue funcionando con el vector almacenado.

La tabla `exercise_vectors` es consultable directamente con SQL usando las funciones de `sqlite-vec` (`MATCH`, `k`, `distance`). Por defecto el ranking vectorial usa la similitud cruda (`modo=crudo`); `modo=centrado` y `modo=hibrido` (coseno centrado + penalización de hubness, como abspitch) quedan disponibles como parámetros opcionales.

## Configuración, TOTP y seguridad

Las variables disponibles y sus valores por defecto están documentadas en `.env.example`. Las obligatorias son `ADMIN_PASSWORD`, `SESSION_SECRET` y `ADMIN_TOTP_SECRET`; opcionales frecuentes: `PORT`, `DB_PATH`, `DATA_RETENTION_DAYS`, `DB_READ_CONNS` (conexiones lectoras de SQLite, por defecto 4), las credenciales de Turnstile y la configuración de búsqueda semántica (`ML_URL`, `ML_API_KEY`, `EMBEDDING_DIM`, `EMBEDDING_MODEL`).

El panel `/admin` requiere contraseña y un código TOTP de 6 dígitos. Para generar los secretos iniciales y la URI `otpauth://` del autenticador, ejecuta `./scripts/pre-setup.sh`; si ya tienes `.env`, el script no sobrescribe secretos existentes y vuelve a mostrar la URI actual.

La seguridad incluye CSRF con doble cookie y validación de `Origin`, sesiones admin hasheadas y revocables, rate limiting por IP confiable, cabeceras CSP/HSTS/COOP/CORP y registro de eventos en `security_events`.

## Dump público diario a GitHub

Si defines `DUMP_REPO` (por ejemplo `xoconoch/bisontontos-datos`) y `DUMP_TOKEN` (token con permiso de escritura de contenidos sobre ese repositorio), Bisontontos sube cada día a las 03:00 (`America/Monterrey`) un dump de los datos públicamente accesibles del sitio. Al arrancar hace catch-up si nunca se ha subido o si pasaron más de 24 h desde el último envío exitoso. La rama se puede ajustar con `DUMP_BRANCH` (por defecto `main`); los errores se reintentan con backoff y solo quedan en los logs.

El dump escribe `dump.sql` (esquema e `INSERT` deterministas) y `figuras/` en el repositorio, reemplazando el snapshot anterior en un único commit atómico. Incluye solo tablas y columnas públicas: profesores, materias, cursos, sesiones de clase, semestres, aulas, reseñas visibles (sin `ip_hash` ni `raw_json`), reportes de aula aprobados, ocupaciones, ejercicios, números, referencias, metadatos y figuras. Quedan fuera sesiones admin, tokens, TOTP, eventos de seguridad, reportes, solicitudes, vínculos pendientes, importaciones y embeddings.

También puedes disparar una subida manual desde `/admin/importaciones` con el botón «Subir dump ahora» o con `POST /api/admin/dump` (requiere sesión admin).

Para restaurar un dump en una base SQLite nueva (requiere `sqlite3`):

```bash
./scripts/restore-dump.sh /ruta/al/dump /ruta/destino/bisontontos.db
```

## Notas

- Las reseñas importadas de MisProfesores.com se muestran con atribución y enlace a la fuente; el operador del sitio asume la responsabilidad de su uso.
- Los profesores que solo existen en MisProfesores o fueron agregados por usuarios llevan la etiqueta "No verificado"; la lista verificada se deriva del PDF de horarios de la FCFM.
- Los datos viven en `./bisontontos_data/bisontontos.db`; haz respaldos periódicos del archivo SQLite.
- Contacto: contacto@cordovault.com

## Licencia

Este proyecto se distribuye bajo la licencia GNU General Public License v3.0 (GPL-3.0). Consulta el archivo [LICENSE](LICENSE) para más detalles.
