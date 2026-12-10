# Decisiones técnicas

Este documento registra las tecnologías y convenciones aprobadas para la primera versión. Complementa [arquitectura](arquitectura.md), [API](api.md), [diseño de entidades](diseno-clases.md) y [plan de desarrollo](plan-desarrollo.md). No introduce funcionalidades de negocio.

## Versiones y dependencias

| Área | Decisión aprobada | Dependencias y notas |
|---|---|---|
| Go | Go 1.27.4 | Un único módulo en `backend/go.mod`; registrar dependencias directas allí y conservar `go.sum`. |
| SQLite | SQLite mediante `database/sql` | Un archivo persistente y una instancia de aplicación. |
| Driver | `modernc.org/sqlite` | Driver SQLite sin CGO; mantener el acceso a la base detrás de infraestructura. |
| Migraciones | `pressly/goose` | Migraciones SQL versionadas en `backend/internal/infrastructure/sqlite/migrations`. |
| Contraseñas | `golang.org/x/crypto/bcrypt` | Usar bcrypt para el hash y la verificación de la contraseña administrativa. |
| Entrada oculta en `admin-init` | `golang.org/x/sys` v0.49.0, ya presente en el módulo | Desactivar temporalmente el eco de la terminal en las plataformas soportadas y restaurarlo luego de leer la contraseña. Se reutiliza una dependencia existente; no se añade otro módulo. |
| React | React 19.3 | JavaScript y JSX; no agregar TypeScript. |
| Desarrollo y build web | Vite 8.4.1 | Aplicación cliente React; scripts npm en `frontend/package.json`. |
| Estilos | Bootstrap 5.3.9 | Instalar como dependencia del frontend. No usar prereleases de Bootstrap 6. |
| Pruebas frontend | Vitest y React Testing Library | Dependencias de desarrollo para pruebas de componentes y comportamiento. |
| HTTP frontend | Fetch API nativa | Encapsular llamadas, credenciales, CSRF y tratamiento de errores en `frontend/src/api`. |

Las versiones de Go, React, Vite y Bootstrap quedan fijadas según esta tabla. Para los módulos Go y paquetes npm sin versión aprobada aquí, seleccionar una versión estable compatible al configurar el proyecto y fijarla en `go.mod`/`go.sum` o `package-lock.json`. No incorporar otras dependencias sin justificar su necesidad.

## Arquitectura y dependencias

- Mantener las capas de `docs/arquitectura.md`: dominio, aplicación, infraestructura SQLite, transporte HTTP y presentación React.
- El dominio no importa HTTP, SQLite ni React. Las interfaces que necesita la aplicación viven en `backend/internal/application/ports`; SQLite las implementa.
- Los DTOs HTTP son tipos separados de las entidades del dominio. La API conserva el prefijo `/api/v1`, JSON camelCase y el formato de error común documentado.
- `cmd/api` construye la configuración y conecta las implementaciones concretas con los servicios. La aplicación recibe dependencias por interfaces; no crea conexiones globales ni conoce el driver.
- Las operaciones de I/O reciben y propagan `context.Context`. Los errores se devuelven explícitamente y se envuelven conservando su causa.
- `Transactor.WithinTransaction(ctx, callback)` entrega al callback repositorios asociados al mismo `*sql.Tx`. El pedido, inventario y venta de una operación atómica usan esa unidad de trabajo; no se escribe fuera de ella.

## SQLite, concurrencia y reintentos

- Ejecutar inicialmente una sola instancia contra un archivo SQLite local persistente. No compartir el archivo entre réplicas ni asumir almacenamiento de red.
- Mantener las transacciones breves. Configurar `busy_timeout` para cada conexión física del pool; el valor será acotado y centralizado en la configuración del driver, no aplicado de forma accidental a una sola conexión. Las fechas se guardan en UTC RFC3339Nano con precisión fija de nueve dígitos, para conservar el orden lexicográfico y permitir índices de fecha.
- Tratar `SQLITE_BUSY` de acuerdo con el error tipado/código del driver. Cuando corresponda reintentar, usar un límite explícito y repetir la operación transaccional completa, nunca solo la última consulta. Agotado el límite, propagar el error.
- Mantener la actualización condicional de stock y comprobar `RowsAffected`, como ya establecen `AGENTS.md` y `docs/arquitectura.md`.
- Una instancia es el supuesto de despliegue inicial. Cualquier cambio a varias réplicas requiere revisar la estrategia de persistencia y coordinación antes de implementarlo.

## Identificadores y esquema de persistencia

- Los identificadores persistidos de producto, pedido, venta, administrador y fila de sesión son UUID v4 en texto canónico minúsculo (`TEXT`). Los tipos del dominio continúan como aliases `string` específicos por agregado; el dominio no depende de SQLite ni crea IDs.
- La generación se mantiene en `application/identity`, usando `crypto/rand` de la biblioteca estándar. La aplicación genera IDs de agregados al crear entidades; la infraestructura genera únicamente el UUID técnico de la fila de sesión, porque `admin.Session` identifica la sesión por el hash y no expone un ID público.
- La cookie/token de sesión del cliente nunca se guarda en claro. `sessions.id_hash` guarda el digest ya recibido en `admin.Session`; `sessions.id` es un UUID interno independiente. `csrf_token` es un secreto distinto asociado a la sesión.
- Las tablas de líneas guardan instantáneas históricas, clave primaria compuesta por agregado y producto. `sales.order_id` es único persistente y solo admite pedidos completados. Triggers limitan transiciones persistidas desde `pending` a `completed` o `cancelled`. Inventario referencia producto uno a uno. Índices cubren orden por nombre de producto, fecha de pedidos/ventas y expiración/administrador de sesiones. Las claves foráneas están habilitadas en cada conexión.
- El pool SQLite se limita a una conexión en esta primera versión; `busy_timeout` por conexión es 5 segundos. Ante `SQLITE_BUSY`/`SQLITE_LOCKED`, el transactor reintenta hasta tres veces la transacción completa con pausa incremental. Si el contexto se cancela no comienza otro intento. Los IDs estables se generan antes de entrar al callback; la única excepción es el UUID técnico de sesión, que se regenera en un intento fallido y no queda visible porque la transacción se revierte. El callback debe mantener sus efectos dentro de la transacción.

## Configuración y secretos

- `cmd/api` lee configuración del entorno y la inyecta; no crear un paquete de configuración separado al inicio.
- Crear `backend/.env.example` solo con nombres, descripciones o valores locales inocuos. Nunca guardar contraseñas, claves de sesión ni secretos reales en Git.
- Variables iniciales del backend: `APP_ENV`, `HTTP_ADDR`, `DB_PATH`, `CORS_ALLOWED_ORIGINS`, `SESSION_COOKIE_SECURE` y `LOG_LEVEL`. Validar al inicio las variables obligatorias y los formatos; no usar valores inseguros silenciosamente en producción.
- En desarrollo, configurar variables en el entorno local del proceso. `.env.example` sirve como referencia; no se añade un cargador dotenv como dependencia sin aprobación/justificación independiente.
- En producción, usar HTTPS, cookie `Secure`, orígenes CORS explícitos, archivo SQLite en almacenamiento persistente de una sola instancia y secretos inyectados por el entorno de despliegue o un gestor externo.
- Las variables `VITE_*` se incorporan al bundle y son públicas. Solo se permite allí configuración no secreta, por ejemplo `VITE_API_BASE_URL` si se necesita; nunca credenciales ni claves privadas.
- El frontend usa la configuración estándar de Vite. Mantener `.env.local` fuera de Git y no duplicar secretos en archivos del cliente.
- `admin-init` prepara la base y aplica migraciones. La captura oculta de contraseña y creación del administrador inicial queda para la etapa del servicio de aplicación; nunca obtenerla del código ni versionarla.

## Organización y pruebas

- Backend: lógica en paquetes funcionales dentro de `backend/internal`; pruebas unitarias estándar de Go junto a los paquetes como `*_test.go`.
- Integración: `backend/tests/integration`, usando una base SQLite temporal aislada por prueba. Verificar transacciones, rollback, restricciones y concurrencia con el driver real.
- Frontend: mantener `frontend/src/{api,components,pages,state,styles}`. El carrito vive en estado React y `localStorage`; no agregar estado persistente en backend ni una biblioteca global de estado.
- Pruebas frontend con Vitest y React Testing Library. Mantener código y pruebas en JavaScript/JSX.
- Comandos de referencia una vez creados los manifiestos: `cd backend; go test ./...`; `cd frontend; npm ci`, `npm run test` y `npm run build`. Los scripts concretos deben quedar definidos en `package.json` durante la configuración inicial.
- Las pruebas no deben depender de una base local compartida ni de servicios externos. No sumar contenedores de prueba para SQLite.

## Decisiones de producto que permanecen vigentes

Esta selección técnica no altera el alcance existente: pickup único; carrito local; sin pagos, cuentas de compradores, reservas independientes, entrega, seguimiento público, devoluciones o reembolsos; dinero como centavos enteros; precios calculados por Go; pedidos `pending`, `completed`, `cancelled`; sin expiración automática de pendientes.
