# ADR-0002: Idempotencia transaccional, estado `pending` y limpieza diferida

- **Estado:** Aceptado
- **Fecha:** 2026-12-30
- **Contexto / fase del roadmap:** Fase 1, Sesión 3

## Contexto

La idempotencia de creación y descuento de stock reclamaba la clave, ejecutaba la
operación y guardaba el resultado dentro de la misma transacción PostgreSQL.
Dos problemas quedaban abiertos:

1. El código de replay no contemplaba el resultado `pending`: cualquier registro
   persistido en ese estado terminaba como error interno `500` en lugar de una
   respuesta de conflicto comprensible.
2. Cada petición idempotente ejecutaba un `DELETE` de todas las claves expiradas
   dentro de su propia transacción, acoplando una tarea de mantenimiento al
   camino caliente y añadiendo contención de escrituras innecesaria.

## Opciones consideradas

1. **Reclamación en dos transacciones** (insertar `pending` confirmado, ejecutar
   la operación y finalizar después). Permite responder `409` inmediato a
   duplicados concurrentes, pero deja filas `pending` huérfanas si el proceso
   falla entre ambas transacciones y exige leases/reintentos para recuperarlas.
2. **Mantener una sola transacción atómica** para reclamar, ejecutar y finalizar.
   Los duplicados concurrentes esperan en el índice único y luego reciben el
   resultado original; si el proceso cae, todo hace rollback y no queda estado
   huérfano. Los registros `pending` persistidos solo pueden venir de estados
   heredados o datos corruptos, y se tratan como conflicto recuperable.
3. **Limpieza en el camino caliente** (`DELETE` en cada petición). Simple, pero
   innecesariamente costoso y propenso a contención.

## Decisión

- Se conserva la **transacción única** (opción 2) porque garantiza que el efecto
  de negocio y el resultado idempotente se confirmen o reviertan juntos.
- Si un replay encuentra un registro con `outcome = 'pending'`, el store
  devuelve `inventory.ErrIdempotencyInProgress`; los handlers responden `409`
  con `Retry-After: 1` y el mensaje `idempotency request is still in progress`.
- Se elimina el `DELETE` de expirados de `claimIdempotency`. Un worker en
  segundo plano (`internal/maintenance`) ejecuta la purga al arrancar y cada
  hora, en lotes de 500 claves mediante `FOR UPDATE SKIP LOCKED` para no
  bloquear reclamaciones en curso ni ser bloqueado por ellas.

## Consecuencias

- **Positivas:** nunca hay `500` por un estado `pending`; las operaciones siguen
  siendo atómicas; el camino caliente solo hace el trabajo de la petición; la
  purga no compite con las transacciones activas; comportamiento determinista
  ante duplicados concurrentes (un efecto y respuestas equivalentes).
- **Negativas / deuda aceptada:** un duplicado concurrente puede esperar lo que
  dure la transacción original (acotado por timeouts HTTP y de base de datos) en
  lugar de recibir un `409` inmediato; la limpieza es eventual (hasta una hora de
  retraso para claves expiradas, sin impacto funcional porque la reclamación ya
  sobrescribe claves expiradas); el intervalo y tamaño de lote no son
  configurables todavía por entorno.
- **Cómo se verifica:** pruebas de integración
  `TestCommittedPendingIdempotencyRecordsReturnInProgress`,
  `TestPurgeExpiredIdempotencyRequestsRemovesOnlyExpiredKeysInBatches` y la
  prueba existente de 20 reintentos idempotentes concurrentes; pruebas unitarias
  del worker y de los handlers (`409` + `Retry-After`).
