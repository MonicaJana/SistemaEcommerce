# Frontend

## Frontend

Cliente React 19.3 en JavaScript/JSX con Vite 8.4.1 y Bootstrap 5.3.9. La estructura separa API, componentes, páginas, estado y estilos. La página `/catalogo` consulta los productos activos en `/api/v1/products`; `/carrito` mantiene la selección en estado React y `localStorage`.

## Estructura de interfaz

- `src/components/layout`: encabezado responsive y pie de página compartidos.
- `src/pages`: composición de páginas para bienvenida, catálogo y carrito.
- `src/state`: estado compartido del carrito y persistencia bajo la clave `surtisur.cart.v1`; el servidor sigue siendo la autoridad para precios y disponibilidad al crear pedidos.
- `src/styles/main.css`: variables de color, tipografía y reglas responsive globales.
- `src/api`: cliente Fetch compartido y consulta de productos; el catálogo gestiona carga, respuesta vacía, errores y reintentos.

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
