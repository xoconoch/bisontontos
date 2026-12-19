# Changelog

Todas las fechas usan formato ISO (UTC).

## [1.5.3] - 2026-12-19

### Página de profesor
- Las reseñas comparten un solo fondo uniforme con separadores internos, en lugar de tarjetas independientes.
- La cabecera muestra la verificación como una palomita accesible junto al nombre y mueve el botón «Compartir» debajo del título.
- La calificación gana protagonismo con escala `/10` sobre una mancha pixelada, sin tarjeta ni título «Calificación».

### Docker y desarrollo
- El `Dockerfile` copia solo fuentes Go en la etapa de backend y usa cachés de compilación para npm y Go, manteniendo el mismo tamaño de imagen.
- `AGENTS.md` documenta levantar un contenedor Docker fresco al terminar cada tarea.

### Versión
- Versión `1.5.3`.

## [1.5.2] - 2026-12-19

### Pie de página y navegación
- El pie de página muestra la versión en ejecución del sitio (`v1.5.2`).
- Nuevo enlace «Dump de datos» en el pie de página al repositorio público `xoconoch/bisontontos-dump`.
- Se retira «Contacto» de la navegación superior y el correo del pie de página se reemplaza por un enlace a la sección `/contacto`.

### Versión
- Versión `1.5.2`.

## [1.5.1] - 2026-12-19

### Dump público diario a GitHub
- Nuevo dump diario de los datos públicamente accesibles del sitio hacia un repositorio de GitHub (`dump.sql` con esquema e `INSERT` deterministas + `figuras/`), subido en un commit atómico.
- Se habilita solo al definir `DUMP_REPO` y `DUMP_TOKEN` (opcionalmente `DUMP_BRANCH`, por defecto `main`); se ejecuta a las 03:00 `America/Monterrey` con catch-up al arrancar y reintentos con backoff.
- Lista blanca de tablas y columnas públicas: excluye sesiones admin, tokens, TOTP, eventos de seguridad, reportes, solicitudes, vínculos pendientes, importaciones, embeddings, `ip_hash`, `raw_json`, reseñas ocultas y reportes de aula no aprobados.
- Nuevo endpoint admin `POST /api/admin/dump` y botón «Subir dump ahora» en `/admin/importaciones`.
- Nueva migración de esquema (`user_version = 3`) con la tabla `dump_state` para registrar el último dump exitoso.
- Script `scripts/restore-dump.sh` para restaurar un dump en una base SQLite nueva y documentación en README y `.env.example`.

### Versión
- Versión `1.5.1`.

## [1.5.0] - 2026-12-18

### Concurrencia de SQLite
- Separación de pools lector/escritor sobre la misma base SQLite en WAL: el escritor usa una conexión serializada con `_txlock=immediate` y las lecturas concurrentes usan un pool lector con `query_only=1`.
- Nuevo parámetro opcional `DB_READ_CONNS` (1–16, por defecto 4) para ajustar el número de conexiones lectoras.
- Los métodos de solo lectura del store usan el pool lector; escrituras, transacciones de escritura, migraciones y mantenimiento permanecen en el escritor.
- `Store.Close()` cierra primero el pool lector, ejecuta `wal_checkpoint(TRUNCATE)` y después cierra el escritor.
- Se mantienen `synchronous=FULL` y `busy_timeout=5000` en todas las conexiones.

### Versión
- Versión `1.5.0`.

## [1.4.1] - 2026-12-18

### Retención y arranque
- La limpieza de retención ya no se ejecuta inmediatamente al arrancar: espera 5 minutos y luego se repite cada 24 horas, evitando bloquear la primera petición en discos lentos.
- Nuevos índices parciales para las consultas de retención en `reviews`, `aula_reports`, `requests` y `reports`, de modo que cada limpieza toca solo filas candidatas en lugar de recorrer tablas completas.
- Migración incremental de esquema (`user_version = 2`): las bases existentes en `v1.4.0` solo crean los índices nuevos sin repetir migraciones ni reparaciones anteriores.

### Versión
- Versión `1.4.1`.

## [1.4.0] - 2026-12-18

### Arranque y SQLite
- Las migraciones y reparaciones de datos se ejecutan una sola vez y quedan versionadas con `PRAGMA user_version`; los arranques normales ya no recorren completas las tablas `reviews`, `exercise_numbers`, FTS5, trigramas ni `exercise_meta`.
- La verificación del índice de embeddings se separa del arranque pesado y sigue invalidando y recreando vectores solo cuando cambia el modelo, la dimensión o la versión del texto embebido.
- Nuevo índice parcial para reseñas importadas pendientes de reparar.
- Apagado ordenado con `SIGTERM`/`SIGINT`: cancela el worker y la limpieza, cierra el servidor HTTP con timeout de 10 s, ejecuta `wal_checkpoint(TRUNCATE)` y cierra SQLite.
- El primer arranque sobre una base existente realiza una única migración; los siguientes leen solo unas pocas páginas de la base.

### Versión
- Versión `1.4.0`.

## [1.3.0] - 2026-12-18

### Orden de ejercicios y problemas al azar
- Nuevo parámetro `orden=similitud|canonico|aleatorio` en `GET /api/ejercicios`, con `similitud` por defecto; sin `buscar` cae a `canonico`.
- El orden canónico ordena por título, capítulo, sección y número de ejercicio con comparación numérica natural; los faltantes quedan al final.
- Con `buscar`, `canonico` y `aleatorio` conservan el conjunto de coincidencias y solo cambian su orden; `similitud` mantiene el ranking semántico.
- `orden=aleatorio` acepta `semilla` opcional para mantener estable la paginación; un `orden` inválido responde `400` con error de validación.
- La interfaz de `/ejercicios` reconoce `orden:` en la sintaxis del buscador y en la URL, y documenta los tres valores en la ayuda de filtros.
- La vista por defecto de `/ejercicios` usa `orden=similitud` (canónico sin búsqueda); el botón con ícono de dados activa `orden: aleatorio` manteniendo búsqueda y filtros, y vuelve a mezclar los resultados al pulsarlo.

### Etiquetas y referencias
- La etiqueta `"*"` marca ejercicios particularmente difíciles con estilo y descripción propios en la tarjeta.
- Mejor detección y enlazado automático de rangos y listas de problemas; `docs/prompt-ejercicios.md` detalla las formas canónicas aceptadas.

### Versión
- Versión `1.3.0`.

## [1.2.1] - 2026-12-18

### Búsqueda de ejercicios
- El texto que se embebe ahora incluye los campos curados de `pedagogico` (`tema`, `subtema`, `palabras_clave` y `sinonimos`), además del resumen y el enunciado normalizado desde KaTeX.
- Nueva versión del formato de texto embebido (`embedding_settings.text_version = 2`): al arrancar sobre una base de `1.2.0`, todos los vectores se invalidan automáticamente, se recalcula `content_hash` y el worker vuelve a embeber los ejercicios pendientes sin pasos manuales.
- Cambiar los campos de `pedagogico` que alimentan el embedding invalida el vector del ejercicio igual que cambiar `katex` o `resumen`.
- Documentación actualizada sobre el contenido del embedding, versión de índice y reembebido forzado completo con `EMBEDDING_MODEL` versionado.

### Prompt de curación
- `docs/prompt-ejercicios.md` exige priorizar siempre el método más simple en `resumen`, `pedagogico` y sinónimos; por ejemplo, para \(\int x e^{-x^2}\,dx\) indica la sustitución \(u=-x^2\), \(du=-2x\,dx\) en lugar de integración por partes u otra técnica más elaborada.

### Versión
- Versión `1.2.1`.

## [1.2.0] - 2026-12-18

### Búsqueda de ejercicios
- La búsqueda semántica ya no recorta el ranking con un umbral relativo de RRF: devuelve el ranking completo y permite paginar todos los resultados.
- Con filtros activos (dominio, tema, nivel, etc.) el ranking vectorial se calcula sobre todos los ejercicios permitidos en lugar de filtrar el top-k global; se corrigen los falsos `total: 0` y mejora la relevancia de las búsquedas filtradas.
- La búsqueda difusa (trigramas + Levenshtein) solo se ejecuta cuando el índice FTS5 no cubre todos los términos de la consulta; los errores de escritura siguen resolviéndose por similitud de edición.
- Los resultados léxicos fuera del top vectorial cargan sus vectores en lote en vez de una consulta por ejercicio; el `k` mínimo de candidatos vectoriales sube de 128 a 256.
- Nueva caché de embeddings de consulta (512 entradas, TTL de 15 minutos) para búsquedas repetidas y paginación.
- Pruebas nuevas de búsqueda filtrada exacta, ranking híbrido sin truncado y caché de consultas.

### Versión
- Versión `1.2.0`.

## [1.1.2] - 2026-12-17

### Referencias a ejercicios
- Las referencias con «el problema anterior» se detectan y enlazan igual que «el ejercicio anterior», «la expresión anterior», etc. (por ejemplo, el ejercicio 510 enlaza con 509 y el 512 con 511).
- `docs/prompt-ejercicios.md` incluye «el problema anterior» entre las referencias enlazables.

### Versión
- Versión `1.1.2`.

## [1.1.1] - 2026-12-17

### Interfaz de ejercicios
- Nueva leyenda arriba de la barra de búsqueda con el total de ejercicios disponible (contando cada número dentro de tarjetas colapsadas): «¡Busca entre 1,511 ejercicios!» en los datos actuales.
- El campo de búsqueda ahora sugiere «Integral por partes trigonométrica...».
- Nuevo endpoint público `GET /api/ejercicios/estadisticas` con los totales de ejercicios y tarjetas.

### Documentación
- `docs/prompt-ejercicios.md` añade el apartado de reglas de formato para leyes, fórmulas principales y sugerencias.

### Versión
- Versión `1.1.1`.

## [1.1.0] - 2026-12-17

### Etiquetas de ejercicios y calculadora
- Nuevo campo opcional `pedagogico.etiquetas` (arreglo de textos) para etiquetas visibles en la UI.
- Nueva columna `exercise_meta.etiquetas` con migración automática al arrancar y filtro `etiqueta` / `etiquetas` en `GET /api/ejercicios` (normalizado sin acentos ni mayúsculas).
- La tarjeta muestra las etiquetas adicionales junto a los chips existentes; `Usar calculadora` se destaca con ícono y color propios.
- El formulario de alta del admin incluye el campo **Etiquetas (coma)** y valida la lista opcional.
- `build_payload.py` migra automáticamente cualquier `[T]` de OpenStax al construir un payload: lo quita del enunciado y agrega `etiquetas: ["Usar calculadora"]` en `pedagogico`. `validate_payload.py` valida las etiquetas.
- `docs/prompt-ejercicios.md`, `docs/openapi.yaml` y la especificación de curación del capítulo 4 documentan la nueva etiqueta y la prohibición de dejar `[T]` en el enunciado.

### Pipeline de contenido
- `scripts/openstax/extract.py` incluye los rangos explícitos de instrucciones compartidas del capítulo 4 (Aplicaciones de la derivada).
- Nuevo `scripts/openstax/postprocess_ch4.py` para limpiar fórmulas del capítulo 4 (signos de interrogación de extracción, palabras en inglés dentro de fórmulas, primos y unidades).

### Versión
- Versión `1.1.0`.

## [1.0.5] - 2026-12-17

### Identificación de ejercicios con varios números
- `identificacion.numero_ejercicio` (cadena) se reemplaza por `identificacion.numeros_ejercicio` (arreglo de cadenas), sin compatibilidad con el campo anterior.
- Nueva tabla normalizada `exercise_numbers` y migración automática al arrancar; se añade el script manual `scripts/migrations/001_exercise_numbers.sql` para bases de datos de `1.0.4` o anteriores.
- Los filtros `ejercicio` y las referencias («el ejercicio 47», «el ejercicio anterior») resuelven cualquier número de una tarjeta colapsada. Las referencias y relacionados exponen `destino_numeros_ejercicio` / `numeros_ejercicio`.
- La tarjeta muestra la ubicación en plural (`§2.2, ejercicios 46–49`) y el formulario admin acepta varios números separados por coma.
- `docs/prompt-ejercicios.md` añade la regla de colapso de conjuntos numerados con contexto compartido (como 46–49) y conservación de la numeración original.

### Versión
- Versión `1.0.5`.

## [1.0.4] - 2026-12-17

### Interfaz
- Las fórmulas desplegadas solas se muestran centradas y con mayor tamaño (`1.2em`).
- Los incisos se muestran con indentación (`padding-left: 1.5em`) y los saltos de línea se conservan.
- Se corrigió el renderizado de fórmulas multilínea (matrices, funciones por partes y arreglos): el manejo de líneas ya no parte `\(...\)` ni `\[...\]` en varios bloques.

### Contenido y documentación
- `docs/prompt-ejercicios.md` añade reglas para escribir variables y ejes en modo matemático (`eje \(y\)`) y para usar matemática desplegada cuando una fórmula ocupa sola su línea.
- El generador de payload convierte las fórmulas que ocupan solas su línea a matemática desplegada y elimina saltos de línea internos en KaTeX.

### Versión
- Versión `1.0.4`.

## [1.0.3] - 2026-12-17

### Interfaz
- Los enunciados de ejercicios conservan los saltos de línea (`white-space: pre-wrap` en `MathText`), mostrando cada inciso e ítem en su propia línea.

### Contenido y documentación
- `docs/prompt-ejercicios.md` ahora exige concordancia singular/plural al integrar instrucciones generales, formato de incisos en líneas separadas y evitar calcos como «Evalúa los valores funcionales dados en …».
- Pipeline local de extracción, curación, validación y carga de OpenStax en `scripts/openstax/`.

### Versión
- Versión `1.0.3`.

## [1.0.2] - 2026-12-17

### Docker
- El binario se empaqueta con UPX LZMA en el stage de build para reducir la imagen final `scratch` de ~19.7 MB a menos de 8 MB.
- Versión `1.0.2`.

## [1.0.1] - 2026-12-17

### Contenido
- Regla de formato numérico mexicano en `docs/prompt-ejercicios.md`: coma para miles y punto decimal en texto, KaTeX (`250{,}000`) y Typst (`"250,000"` dentro de matemáticas).
- Los ejercicios existentes se actualizan por lotes mediante la API de administración (`POST /api/admin/ejercicios`).

### Binario y pre-setup
- Se eliminó toda la CLI del binario (`-import-*`, `-token-*`, `-totp-*`, `-version`, `-migrar-numeros`, `-db`, `-port`); ahora el proceso solo inicia el servidor leyendo `DB_PATH` y `PORT` del entorno.
- Nuevo `scripts/pre-setup.sh` para generar `ADMIN_PASSWORD`, `SESSION_SECRET`, `ADMIN_TOTP_SECRET` y mostrar la URI TOTP.

### Interfaz
- El aviso de filtros de búsqueda se cierra al hacer clic o tap fuera de su área.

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
