# Backend

## Backend

Servicio Go en un módulo independiente. Ver [arquitectura](../docs/arquitectura.md) y [decisiones técnicas](../docs/decisiones-tecnicas.md). En esta etapa la API valida configuración y mantiene un servidor HTTP sin rutas; `admin-init` es solo un punto de entrada.

Desde PowerShell:

```powershell
Set-Location backend
go version
go run ./cmd/api
```

La línea `toolchain` de `go.mod` selecciona Go 1.27.4 automáticamente si hace falta descargarlo. La API usa por defecto `HTTP_ADDR=:8080`; los valores pueden sobreescribirse con variables de entorno. `.env.example` es una plantilla de referencia y no se carga automáticamente.

Para compilar y comprobar los paquetes:

```powershell
go test ./...
go vet ./...
go build ./...
```
