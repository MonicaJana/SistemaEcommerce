# Arquitectura

## Alcance
Monorepo cliente-servidor para papelería: Go, React/JavaScript, SQLite, Bootstrap, API REST JSON. Incluye catálogo, carrito local, pedidos anónimos con retiro y administración de productos, inventario, pedidos y ventas. Excluye pagos, cuentas de compradores, carrito servidor, entrega a domicilio, seguimiento público, devoluciones y reembolsos. Solo documentación/estructura en esta etapa.

## Estructura
```text
SistemaEcommerce/
├── backend/
│   ├── cmd/{api,admin-init}/
│   ├── internal/
│   │   ├── domain/{product,cart,order,inventory,sale,admin}/
│   │   ├── application/{ports,services}/
│   │   ├── infrastructure/sqlite/{migrations,repositories}/
│   │   └── transport/http/{dto,handlers,middleware,routes}/
│   ├── tests/integration/
│   ├── .env.example
│   └── go.mod
├── frontend/src/{api,components,pages,state,styles}/
├── docs/
└── AGENTS.md
```
Paquetes funcionales; sin fragmentar excesivamente. Sin config separado inicialmente: cmd/api lee configuración y la inyecta.

Las versiones y dependencias aprobadas, junto con las convenciones de configuración y pruebas, están registradas en [decisiones técnicas](decisiones-tecnicas.md): Go 1.27.4, `modernc.org/sqlite`, Goose, bcrypt, React 19.3, Vite 8.4.1, JavaScript/JSX y Bootstrap 5.3.9.

## Capas
Dominio: entidades/reglas/errores sin dependencias externas. Aplicación: casos de uso. Puertos: interfaces consumidoras. Infraestructura: SQLite/migraciones/repositorios. HTTP: rutas/DTO/validación/middleware/mapeo errores. Presentación React: interfaz y estado local. Dependencias HTTP → aplicación → dominio/puertos; SQLite implementa puertos.

## Decisiones y concurrencia
Carrito React/localStorage, sin tabla/repositorio/endpoints. Confirmación envía IDs/cantidades; Go recalcula con SQLite. USD, centavos enteros. CustomerInfo exige nombre/teléfono, correo opcional. DeliveryInfo representa pickup sin dirección; React no muestra selector. Preparar extensión futura de modalidad sin añadir campos de domicilio ahora. Versiones de herramientas y configuración del entorno están en [decisiones técnicas](decisiones-tecnicas.md).
Estados `pending`, `completed`, `cancelled`; stock descuenta al confirmar y los pendientes consumen stock sin vencimiento automático. Solo cancelar pending. Completar retiro y crear venta en misma transacción. Omitir SKU/categorías. No exigir motivo de ajuste mientras no exista auditoría persistente. Las líneas conservan instantáneas de precio/descripción.
Agrupar productos repetidos y sumar cantidades antes de validar/descontar. Actualización condicional stock >= cantidad, revisar RowsAffected: 1 éxito, 0 insuficiente/inexistente, >1 anomalía. Rechazar cantidad no positiva y desbordamiento. SQLite serializa escritores: una instancia, archivo persistente único, transacciones breves y `busy_timeout` configurado por conexión. Tratar `SQLITE_BUSY` explícitamente; si se reintenta, repetir transacción completa con límite. Ver [decisiones técnicas](decisiones-tecnicas.md).

## Transacciones
Transactor.WithinTransaction(ctx, callback) entrega repositorios atados al mismo *sql.Tx. Pedido, inventario y venta comparten unidad de trabajo. Error callback => rollback y propagación; éxito => commit; propagar también error de commit. context.Context fluye por servicios/repositorios. Sin escrituras fuera de la transacción para una operación atómica.

## Seguridad
Sesiones SQLite, expiración absoluta 8h; ID aleatorio del cliente, guardar hash y nunca el valor claro. `sessions.id` es un UUID técnico de la fila; `sessions.id_hash` identifica el token opaco recibido por la aplicación. Cookie HttpOnly, Secure en producción, SameSite=Lax inicial. CSRF asociado a sesión: login o GET /admin/auth/session devuelve token JSON; React lo guarda en memoria y lo manda en X-CSRF-Token para mutaciones. Middleware valida token y origen; CORS explícito.
Bcrypt, sin registro público. El punto de entrada `cmd/admin-init` actualmente abre la base y aplica migraciones; la solicitud oculta de contraseña y persistencia del administrador se completará junto con el servicio de aplicación, para no incorporar lógica de negocio dentro de esta etapa de infraestructura.

## Despliegue
Variables de entorno, .env.example sin secretos, SQLite en volumen persistente; no compartir archivo entre réplicas. Docker futuro. Producción: HTTPS, cookie Secure, CORS limitado, secretos externos, migraciones controladas. Una instancia como supuesto inicial.

## Persistencia implementada

Los IDs persistidos son UUID v4 en `TEXT`; el dominio mantiene sus aliases `string` tipados. La generación está aislada en `application/identity` y no usa SQLite. La migración inicial crea productos/inventario, pedidos/líneas, ventas/líneas, administradores y sesiones con claves foráneas, checks de importes/estados, inventario no negativo y unicidad de venta por pedido. Las lecturas de venta reconstruyen la instantánea de `sale_items`, no la del pedido actual. SQLite se abre desde `cmd/api` y `cmd/admin-init`, habilita claves foráneas y `busy_timeout` por conexión, y ejecuta Goose al iniciar.
