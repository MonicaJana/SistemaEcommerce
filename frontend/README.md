# Frontend

## Frontend

Cliente React 19.3 en JavaScript/JSX con Vite 8.4.1 y Bootstrap 5.3.9. La estructura deja separados API, componentes, páginas, estado y estilos. Aún no hay catálogo ni carrito.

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
