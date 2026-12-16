# Bisontontos

Bisontontos es un proyecto hecho por estudiantes de la FCFM de la UANL. Busca reunir en un solo lugar herramientas, recursos y espacios de apoyo para la comunidad estudiantil: por ejemplo, el directorio y las reseñas de profesores, la consulta de aulas libres, el registro de profesores que aún no están en el directorio y un formulario de contacto para correcciones o reportes. No es un sitio oficial ni intenta cubrir todo lo que necesita la facultad; es un agregado de utilidades que se mantiene con datos públicos y aportes de la comunidad.

Técnicamente, el backend está en Go con SQLite y el frontend en SvelteKit como SPA estática incrustada en el binario.

## Qué incluye

- **Directorio y reseñas:** búsqueda y filtros de profesores, perfiles con materias y horarios oficiales, reseñas anónimas con calificación, dificultad, recomendación, etiquetas y comentarios.
- **Aulas libres (`/aulas`):** consulta de aulas presenciales disponibles por día y horario según el PDF oficial de horarios, con reportes de ocupación y lectura offline de la última consulta.
- **Ejercicios (`/ejercicios`):** catálogo de enunciados de matemáticas de primer semestre, filtrable por materia y tipo (Demostraciones y Macheteo), con copiado a LaTeX o Typst y referencia a la fuente abierta de cada ejercicio.
- **Agregar profesores:** formulario para registrar profesores que no aparecen en el directorio, con búsqueda previa para detectar duplicados.
- **Importaciones:** PDF oficial de horarios desde el panel de admin (con previsualización y semestre activo) y reseñas de MisProfesores.com marcadas como importadas y con enlace a la fuente.
- **Administración:** edición y fusión de profesores, vínculos pendientes, administración de materias, moderación de reseñas, reportes y solicitudes.
- **Uso desde el celular:** PWA instalable con lectura offline, antiabuso con Turnstile opcional, límites por IP y panel `/admin` con contraseña y TOTP.

## Levantar con Docker

1. Copia `.env.example` a `.env` y define `ADMIN_PASSWORD` (mínimo 16 caracteres), `SESSION_SECRET` (mínimo 32 caracteres) y `ADMIN_TOTP_SECRET` (genéralo con `go run . -totp-setup`).
2. Ejecuta `docker compose up -d --build`.
3. Abre `http://localhost:8080`; el panel de admin está en `/admin`.

Desde el panel de admin puedes importar el PDF de horarios (previsualizar, aplicar y marcar el semestre activo) e iniciar la importación de reseñas de MisProfesores en segundo plano, repetible sin duplicar reseñas.

También se puede importar por línea de comandos:

```bash
go run . -import-horarios "<url-del-pdf>" -semester <etiqueta> -apply -activate
go run . -import-misprofesores
go run . -import-misprofesores -only-verified
```

La opción `-only-verified` importa únicamente reseñas de profesores ya verificados en el directorio oficial.

## Desarrollo local

Requisitos: Go 1.27.5 o superior y Node 24 o superior.

```bash
cd web && npm install && npm run build
cd .. && go run .
```

Para recarga en caliente del frontend, ejecuta `go run .` en una terminal y `cd web && npm run dev` en otra; Vite hace proxy de `/api` a `http://localhost:8080`.

### Ejercicios

El contenido vive versionado en `web/content/ejercicios/`: `catalog.json` define materias, tipos y datos bibliográficos de las fuentes, y cada materia tiene su propio archivo de ejercicios con el enunciado en español, su versión LaTeX y su versión Typst. Cada materia numera sus ejercicios de forma consecutiva desde 1 en el campo `number`; el identificador estable del ejercicio se forma como `<materia>-<número>` (por ejemplo, `algebra-1`). Los archivos que consume el sitio (`web/static/ejercicios/data/`) y los recursos de KaTeX (`web/static/katex/`) se generan en cada build y no se versionan.

```bash
cd web
npm run ejercicios:build      # valida esquema y LaTeX, genera datos y sincroniza KaTeX
npm run ejercicios:validate   # además compila cada enunciado Typst (requiere el binario typst)
```

Las validaciones comprueban el esquema, los campos bibliográficos obligatorios, que cada bloque matemático de LaTeX renderice con KaTeX y que cada enunciado de Typst compile. El precache del service worker excluye la página de Ejercicios, sus datos y KaTeX; esos recursos solo se guardan cuando el usuario los descarga.

## Configuración, TOTP y seguridad

Las variables disponibles y sus valores por defecto están documentadas en `.env.example`. Las obligatorias son `ADMIN_PASSWORD`, `SESSION_SECRET` y `ADMIN_TOTP_SECRET`; opcionales frecuentes: `PORT`, `DB_PATH`, `DATA_RETENTION_DAYS` y las credenciales de Turnstile.

El panel `/admin` requiere contraseña y un código TOTP de 6 dígitos. Para configurarlo:

```bash
go run . -totp-setup   # genera un secreto nuevo y su URI otpauth://
go run . -totp-uri     # muestra la URI del ADMIN_TOTP_SECRET actual
```

La seguridad incluye CSRF con doble cookie y validación de `Origin`, sesiones admin hasheadas y revocables, rate limiting por IP confiable, cabeceras CSP/HSTS/COOP/CORP y registro de eventos en `security_events`.

## Notas

- Las reseñas importadas de MisProfesores.com se muestran con atribución y enlace a la fuente; el operador del sitio asume la responsabilidad de su uso.
- Los profesores que solo existen en MisProfesores o fueron agregados por usuarios llevan la etiqueta "No verificado"; la lista verificada se deriva del PDF de horarios de la FCFM.
- Los datos viven en `./bisontontos_data/bisontontos.db`; haz respaldos periódicos del archivo SQLite.
- Contacto: contacto@cordovault.com

## Licencia

Este proyecto se distribuye bajo la licencia GNU General Public License v3.0 (GPL-3.0). Consulta el archivo [LICENSE](LICENSE) para más detalles.
