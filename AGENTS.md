# Convenciones

- Respetar docs; no asumir decisiones pendientes.
- Primera versión: retiro local; sin pagos, cuentas de compradores, carrito persistente backend, reservas, entrega, seguimiento público, devoluciones ni reembolsos.
- Omitir SKU/categorías. USD en centavos enteros.
- Estados `pending`, `completed`, `cancelled`; stock descuenta al confirmar, pendientes consumen stock y no expiran; cancelar solo pendientes.
- Agrupar líneas repetidas sumando cantidades. No exigir motivo de ajuste hasta existir auditoría persistente.
- Dominio independiente de HTTP/SQLite/React. Interfaces en application/ports donde las consume aplicación.
- DTOs separados; API /api/v1, JSON camelCase y error común.
- Go consulta precios/stock y calcula importes; no confiar en importes de React.
- Usar context.Context en I/O, errores explícitos, Go idiomático y dependencias justificadas.
- Migraciones versionadas. Una operación atómica usa una transacción compartida. Revisar RowsAffected. Cancelación restaura una sola vez; una venta por pedido.
- Sesiones SQLite de 8h absolutas; cookie HttpOnly y Secure en producción; CSRF X-CSRF-Token; CORS explícito.
- Carrito React; sin selector, modalidad única pickup.
- Sin secretos en Git. Unitarias junto a paquetes; integración en backend/tests/integration.
