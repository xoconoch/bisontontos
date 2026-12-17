-- Migración 001: de numero_ejercicio singular a la tabla exercise_numbers.
-- Aplicar una sola vez sobre una base de datos creada con la versión 1.0.4
-- o anterior. La aplicación también aplica esta migración automáticamente al
-- arrancar, por lo que este script sirve para migrar manualmente una copia.
BEGIN;

CREATE TABLE IF NOT EXISTS exercise_numbers (
    exercise_id TEXT NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
    numero TEXT NOT NULL,
    numero_normalizado TEXT NOT NULL,
    orden INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (exercise_id, numero_normalizado)
);
CREATE INDEX IF NOT EXISTS idx_exercise_numbers_numero
    ON exercise_numbers(numero_normalizado);

INSERT OR IGNORE INTO exercise_numbers (exercise_id, numero, numero_normalizado, orden)
SELECT
    id,
    TRIM(numero_ejercicio),
    REPLACE(
        REPLACE(
            REPLACE(LOWER(TRIM(numero_ejercicio)), ' (', '('),
            '( ',
            '('
        ),
        ' )',
        ')'
    ),
    0
FROM exercises
WHERE TRIM(numero_ejercicio) != '';

DROP INDEX IF EXISTS idx_exercise_meta_numero;
ALTER TABLE exercise_meta DROP COLUMN numero_ejercicio;
ALTER TABLE exercises DROP COLUMN numero_ejercicio;

COMMIT;
