# Plan de desarrollo

1. Estructura monorepo/configuración y selección driver SQLite/dependencias.
2. Dominio, puertos, DTOs y unitarias.
3. Migraciones, repositorios, sesiones, Transactor e integración SQLite/rollback.
4. Catálogo/pedido; React carrito local; revalidar precio/stock, agrupar duplicados y descontar condicionalmente.
5. Administración: admin-init, auth/CSRF, productos, inventario, pedidos pickup, cancelación/completado.
6. Venta atómica al completar y consultas.
7. Endurecimiento y despliegue; Docker tras definir destino.

Pruebas *_test.go junto a paquetes; integración en backend/tests/integration. Cubrir dinero, validaciones, stock, duplicados, concurrencia, rollback, cancelación repetida, venta duplicada, sesiones y CSRF.
