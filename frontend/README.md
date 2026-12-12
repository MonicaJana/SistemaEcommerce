# Frontend

## Frontend

Cliente React 19.3 en JavaScript/JSX con Vite 8.4.1 y Bootstrap 5.3.9. La estructura separa API, componentes, páginas, estado y estilos. `/catalogo` consulta productos activos; `/carrito` conserva la selección en React y `localStorage`; `/checkout` envía los datos del cliente y las cantidades a `POST /api/v1/orders`.

## Estructura de interfaz

- `src/components/layout`: encabezado responsive y pie de página compartidos.
- `src/pages`: composición de páginas para bienvenida, catálogo, carrito y checkout.
- `src/state`: estado compartido del carrito y persistencia bajo la clave `surtisur.cart.v1`; el servidor sigue siendo la autoridad para precios y disponibilidad al crear pedidos.
- `src/styles/main.css`: variables de color, tipografía y reglas responsive globales.
- `src/api`: cliente Fetch compartido, consulta de productos y creación de pedidos. El frontend no envía precios ni totales; el servidor recalcula los valores definitivos.

## Administración

- `/admin/login` inicia sesión y `/admin/productos` valida la sesión con `GET /api/v1/admin/auth/session` antes de mostrar el panel. La cookie HttpOnly la gestiona Fetch con `credentials: include`; el token CSRF se conserva solo en memoria y se envía en `X-CSRF-Token` para POST/PATCH.
- Productos usa `GET/POST /api/v1/admin/products` y `PATCH /api/v1/admin/products/{id}` para edición y estado. Inventario consulta `GET /api/v1/admin/inventory/{productId}` y aplica cambios con `PATCH` `{ "delta": entero }`. La API actual no ofrece consulta de stock en lote.
- El cierre de sesión usa `POST /api/v1/admin/auth/logout`. Si una solicitud protegida responde 401, el panel vuelve al acceso.

Desde PowerShell:

```powershell
Set-Location frontend
npm ci
npm run dev
```

Vite sirve el cliente en `http://localhost:5173` y reenvía `/api` a `http://localhost:8080`. La configuración de la API usa Fetch API nativa en `src/api`.

Comprobaciones:

```powershell
npm run test
npm run build
```

Ver [API](../docs/api.md) y [decisiones técnicas](../docs/decisiones-tecnicas.md).
