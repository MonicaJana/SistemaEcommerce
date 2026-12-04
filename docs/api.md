# API REST

Prefijo /api/v1, JSON camelCase, DTOs separados. Importes USD en centavos. Error:
```json
{"error":{"code":"validation_error","message":"Solicitud inválida","details":[]}}
```

Público: GET /products?q=&page=&pageSize=; GET /products/{id}; POST /orders.
POST recibe items [{productId,quantity}], customer {name,phone,email?}, delivery {method:"pickup"}. Nombre, teléfono, líneas y pickup requeridos; correo opcional. No aceptar precio/total de React. Go agrupa IDs repetidos y calcula. Sin API carrito ni seguimiento público.

Admin: POST /admin/auth/login; GET /admin/auth/session; POST /admin/auth/logout; GET/POST /admin/products; GET/PATCH /admin/products/{id}; GET/PATCH /admin/inventory/{productId}; GET /admin/orders; GET /admin/orders/{id}; POST /admin/orders/{id}/cancel; POST /admin/orders/{id}/complete; GET /admin/sales; GET /admin/sales/{id}.
Vista de pedido muestra datos cliente y pickup. Cancelar solo pending; completar registra venta atómicamente. Ajuste de inventario por delta, sin motivo requerido antes de auditoría persistente.
Login/session devuelve token CSRF JSON. React conserva en memoria y manda X-CSRF-Token. Cookie HttpOnly. Sesión 8h absoluta. CORS con origen y credenciales explícitos.
Códigos: 200, 201, 204, 400, 401, 403, 404, 409, 500.
