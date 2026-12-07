# Diseño de entidades

- Product: ID, nombre, descripción, precio vigente centavos USD, activo; sin SKU/categoría.
- Cart/CartItem: auxiliares de validación; carrito real en React, no persistido.
- CustomerInfo: parte de Order; nombre/teléfono obligatorios, email opcional.
- DeliveryInfo: parte de Order; method pickup; sin dirección/sector/referencia, sin tabla. Extensible a modalidad futura.
- Order: cliente, modalidad, estado, importes, fechas y líneas.
- OrderItem: producto, descripción histórica, cantidad, precio de confirmación.
- InventoryItem: producto y stock.
- Sale/SaleItem: venta al completar pedido, líneas históricas, una venta por pedido.
- Admin: usuario, hash bcrypt, activo.
- Session: admin, expiración, hash ID aleatorio, dato CSRF.

Los IDs persistidos de producto, pedido, venta y administrador son UUID v4 almacenados como `TEXT`; los tipos específicos del dominio continúan siendo aliases de `string`. La sesión conserva `IDHash()` y no incorpora el token del cliente en claro. SQLite usa un UUID técnico separado como clave de fila de sesión.

Relaciones: Product 1:1 InventoryItem; Order 1:N OrderItem; Sale 1:N SaleItem y N:1 Order con unicidad; Admin 1:N Session. CustomerInfo y DeliveryInfo son valores dentro de Order. Carrito no se persiste. Las líneas conservan historia al cambiar producto.

Dinero: USD como entero de centavos (1.25 = 125), nunca float.

Puertos en application/ports: ProductRepository (consulta); InventoryRepository (consultar/descontar condicional/incrementar/ajustar delta); OrderRepository (crear/consultar/transicionar); SaleRepository (crear/consultar, unicidad); AdminRepository (buscar/crear inicial); SessionRepository (guardar/validar/invalidar/purgar); Transactor (callback con repositorios transaccionales). I/O acepta context.Context. DTOs HTTP separados del dominio.
