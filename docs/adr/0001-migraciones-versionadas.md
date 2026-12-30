# ADR-0001: Migraciones versionadas con golang-migrate y bloqueo en PostgreSQL

- **Estado:** Aceptado
- **Fecha:** 2026-12-30
- **Contexto / fase del roadmap:** Fase 1, Sesión 2

## Contexto

El servicio aplicaba migraciones ejecutando archivos SQL sueltos en cada arranque,
sin tabla de versiones, sin orden explícito ni coordinación entre instancias.
Con más de una tarea ECS arrancando a la vez, dos procesos podían intentar
modificar el esquema simultáneamente; el parche `DO $$` de la migración 004 era
una señal de que el esquema no tenía control de versiones real.

## Opciones consideradas

1. **`golang-migrate/migrate/v4`** — estándar de facto en Go; soporta `embed.FS`
   vía `source/iofs`, tabla `schema_migrations`, migraciones `up`/`down` y, en su
   driver PostgreSQL, bloqueo por advisory lock de sesión.
2. **`pressly/goose/v3`** — buena integración con Go y SQL/Go migrations, pero
   requiere configurar explícitamente el logger/bloqueo de sesión y un formato
   de archivo con anotaciones.
3. **Runner propio** — control total, pero reimplementar bloqueo, estado sucio,
   recuperación y migraciones `down` es trabajo no diferenciador y fuente de bugs.

## Decisión

Usar `golang-migrate/migrate/v4` con migraciones embebidas en `embed.FS`
(`iofs`) y el driver PostgreSQL sobre `database/sql`. La tabla de control es
`schema_migrations`; el driver toma un advisory lock por base de datos durante
`Up()`, de modo que arranques concurrentes se serializan. Los archivos siguen el
patrón `NNNNNN_nombre.up.sql` / `.down.sql`.

Las migraciones existentes se renombraron a ese formato conservando su carácter
idempotente para permitir que la base de desarrollo actual se registre como
versión 1–4 sin perder datos. A partir de la versión 5 las migraciones serán
estrictamente incrementales.

## Consecuencias

- **Positivas:** esquema versionado y auditable, arranque concurrente seguro,
  rollback documentado por migración, una sola fuente de verdad embebida en el
  binario y pruebas de integración deterministas sobre bases temporales.
- **Negativas / deuda aceptada:** se añade una dependencia; el driver ejecuta
  `Up()` sin contexto cancelable (el timeout de arranque aplica a la conexión,
  no a la espera del lock); si una migración falla, `schema_migrations` queda
  `dirty` y requiere intervención manual documentada en runbook.
- **Cómo se verifica:** `TestOpenMigratesEmptyDatabase` y
  `TestOpenSerializesConcurrentMigrations` en
  `internal/postgres/migrate_integration_test.go`, ejecutados en CI contra
  PostgreSQL real.
