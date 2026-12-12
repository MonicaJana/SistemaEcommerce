# API REST

Prefijo /api/v1, JSON camelCase, DTOs separados. Importes USD en centavos. Error:
```json
{"error":{"code":"validation_error","message":"Solicitud inválida","details":[]}}
```
Las respuestas de error pueden incluir el campo opcional `data` para entregar información estructurada y segura de un conflicto. Los campos comunes `code`, `message` y `details` se conservan.

Público: GET /products?q=&page=&pageSize=; GET /products/{id}; POST /orders.
POST recibe items [{productId,quantity}], customer {name,phone,email?}, delivery {method:"pickup"}. Nombre, teléfono, líneas y pickup requeridos; correo opcional. No aceptar precio/total de React. Go agrupa IDs repetidos y calcula. Sin API carrito ni seguimiento público.

En `POST /orders`, los conflictos previsibles se distinguen con códigos estables:

- `409 insufficient_stock`: la cantidad solicitada supera el stock visto por la transacción. `data` incluye `productId`, `productName`, `requested` y `available`. El pedido y todos los descuentos de stock se revierten juntos.
- `409 product_unavailable`: el producto existe pero está inactivo; `data` identifica el producto.
- `404 not_found`: el producto solicitado ya no existe; `data.productId` identifica la línea.
- `409 price_changed`: el precio cambió entre la consulta inicial y la transacción; `data` incluye producto, precio anterior y precio actual en centavos. El cliente debe revisar el resumen y volver a confirmar.
- `409 conflict`: otro conflicto de estado no clasificado. `business_conflict` se conserva para otros casos de negocio, pero la falta de stock en creación de pedidos usa `insufficient_stock`.

Ejemplo de stock insuficiente:

```json
{"error":{"code":"insufficient_stock","message":"No hay suficientes unidades disponibles","details":[],"data":{"productId":"00000000-0000-4000-8000-000000000001","productName":"Esfero","requested":2,"available":1}}}
```

Ejemplo de precio modificado:

```json
{"error":{"code":"price_changed","message":"El precio de un producto cambió","details":[],"data":{"productId":"00000000-0000-4000-8000-000000000001","productName":"Esfero","previousPriceCents":50,"currentPriceCents":60}}}
```

Admin: POST /admin/auth/login; GET /admin/auth/session; POST /admin/auth/logout; GET/POST /admin/products; GET/PATCH /admin/products/{id}; GET/PATCH /admin/inventory/{productId}; GET /admin/orders; GET /admin/orders/{id}; POST /admin/orders/{id}/cancel; POST /admin/orders/{id}/complete; GET /admin/sales; GET /admin/sales/{id}.

Las rutas anteriores se sirven bajo `/api/v1`. Login recibe `{ "username": "...", "password": "..." }`; establece la cookie `ecommerce_session` (HttpOnly, SameSite=Lax y Secure en producción) y responde con el administrador y `csrfToken`, nunca con el token de sesión. La duración es absoluta: ocho horas desde la creación y las solicitudes no la extienden. Al expirar, la API rechaza la sesión con 401 y elimina la cookie del navegador; el registro vencido de SQLite permanece hasta que se ejecute la limpieza de expiradas. `GET /admin/auth/session` requiere cookie y entrega `adminId`, `csrfToken` y `expiresAt`. Logout requiere `X-CSRF-Token`, elimina la fila de sesión del servidor usando el hash del token, borra la cookie y responde 204.

SQLite almacena un UUID técnico para la fila, el hash SHA-256 del token opaco, el ID del administrador asociado, el token CSRF y las fechas UTC de creación y expiración. El token de sesión en claro solo se entrega al navegador dentro de la cookie; no se persiste para que una lectura de la base no revele credenciales de sesión reutilizables. El token CSRF es distinto, se almacena junto a la sesión y se devuelve en JSON para que el cliente lo conserve en memoria y lo envíe como `X-CSRF-Token` en cada mutación administrativa.

Limitación actual: la validación comprueba la sesión y su vigencia, pero no consulta si el administrador asociado sigue activo. `AdminRepository` no ofrece búsqueda por ID y el middleware no puede comprobar ese estado; si el administrador se desactiva por otro medio, una sesión existente conserva acceso hasta que expire o se cierre. No existe una operación HTTP para desactivar administradores en esta versión.

Todas las rutas `/admin` requieren autenticación. Los métodos POST/PATCH requieren además `X-CSRF-Token` igual al token de la sesión. CORS acepta únicamente los orígenes configurados en `CORS_ALLOWED_ORIGINS` y permite credenciales.

`GET /products` acepta `q`, `page` y `pageSize`; lista solo productos activos. En administración, `PATCH /admin/products/{id}` acepta cambios de `name`, `description` y/o `priceCents`, o un campo `active` para activar/desactivar; no se mezclan ambos tipos en una sola solicitud. `POST /admin/products` recibe además `initialStock`. `PATCH /admin/inventory/{productId}` recibe `{ "delta": entero }`.

Los cuerpos JSON rechazan campos desconocidos y se limitan a 1 MiB. Las respuestas de error usan el objeto común `error` definido arriba y no exponen detalles de persistencia.
Vista de pedido muestra datos cliente y pickup. Cancelar solo pending; completar registra venta atómicamente. Ajuste de inventario por delta, sin motivo requerido antes de auditoría persistente.
Login/session devuelve token CSRF JSON. React conserva en memoria y manda X-CSRF-Token. Cookie HttpOnly. Sesión 8h absoluta. CORS con origen y credenciales explícitos.
Códigos: 200, 201, 204, 400, 401, 403, 404, 409, 500.
