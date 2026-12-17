# Pipeline local de ejercicios de OpenStax

Este directorio contiene las herramientas para preparar ejercicios de OpenStax
sin volver a descargar ni consultar el sitio en cada ejecución.

## Copia local (ya descargada una sola vez)

Todo vive bajo `data/openstax/calculus-volume-1/` (ignorado por git gracias a
`/data/`):

- `calculus-volume-1_WEB.pdf`: PDF oficial de Calculus Volume 1 (una descarga).
- `html/`: páginas locales del capítulo 1 (`1-1` a `1-5` y `1-review-exercises`).
- `figures/`: las 33 imágenes únicas de los ejercicios del capítulo 1.
- `metadata.json`: respuesta del API de metadatos de OpenStax.
- `source/exercises.json`: ejercicios extraídos con MathML → KaTeX/Typst ya
  convertido y normalizado.
- `source/statements_en.json` y `source/batches/`: enunciados de trabajo con
  marcadores para traducción.
- `curated/parts/`: lotes curados (traducción, resumen y metadata pedagógica).
- `curated/chapter-1-payload.json`: payload listo para
  `POST /api/admin/ejercicios`.

Para el resto del libro, descarga una sola vez el HTML de cada sección y sus
figuras a `data/openstax/...` y ejecuta el mismo pipeline local; los scripts no
hacen peticiones a OpenStax.

## Flujo

```bash
# 1. Extraer ejercicios del HTML local (sin red; requiere bs4, lxml y pandoc)
python3 scripts/openstax/extract.py \
  --html-dir data/openstax/calculus-volume-1/html \
  --out data/openstax/calculus-volume-1/source/exercises.json \
  --slug-prefix openstax-calculus-volume-1

# 2. Generar enunciados de trabajo y lotes
python3 scripts/openstax/prepare_source.py

# 3. Curar los lotes (ver data/openstax/calculus-volume-1/CURATION_SPEC.md)
#    Resultado esperado: data/openstax/calculus-volume-1/curated/parts/batch-XX.json

# 4. Construir y validar el payload
python3 scripts/openstax/build_payload.py
python3 scripts/openstax/validate_payload.py

# 5. Subir figuras y ejercicios a Bisontontos (token con ejercicios:escribir)
python3 scripts/openstax/push_chapter.py \
  --endpoint "$BISONTO_ENDPOINT" --token "$BISONTO_TOKEN"
```

`extract.py` incluye los rangos explícitos de instrucciones compartidas del
capítulo 1 en `CHAPTER1_GROUP_RANGES`, porque el HTML de OpenStax no envuelve
cada conjunto de ejercicios en un contenedor propio. Al añadir otros capítulos
hay que declarar sus rangos (o inferirlos de la fuente) para no arrastrar
instrucciones a ejercicios independientes.

`push_chapter.py` sube primero cada figura local con
`POST /api/admin/figuras`, guarda el mapa `local_file → figura_id` en
`curated/figuras_subidas.json`, reconstruye el payload con `figura_id` y luego
envía los ejercicios en lotes de 100 con
`POST /api/admin/ejercicios` (upsert por `id_externo`).
