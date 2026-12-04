# Conceptos de Go

| Concepto | Paquete | Aplicación demostrable |
|---|---|---|
| Estructuras de control | services/HTTP | Validar líneas, stock, estados y autorización |
| Funciones y paquetes | internal | Descomponer responsabilidades |
| Orden superior | ports/services | Transactor recibe callback |
| Anónimas | servicio pedidos | Callback transaccional local |
| Literales de funciones | servicio pedidos | En Go anónima se expresa como literal `func(...) error { ... }` |
| Punteros | dominio/repositorios | Receptor *Order; Go pasa valor, puntero copiado refiere mismo objeto |
| Arrays | donde exista dato fijo | [N]byte para digest/nonce si aplica; no forzar |
| Slices | dominio/DTO | Líneas/resultados variables |
| Maps | pedido | map[ProductID]Product para indexar |
| Structs | dominio/DTO | Entidades y contratos tipados |
| Constructores | dominio | New... valida invariantes |
| Métodos | dominio | Transiciones y operaciones stock |
| Encapsulación | dominio | Campos privados y comportamiento explícito |
| Setters | dominio | Cambios específicos validados, no setter genérico stock |
| Errores | todas capas | explícitos, %w, mapeo HTTP |
| Interfaces | application/ports | Repositorios y Transactor |
| Polimorfismo | aplicación/infra | Servicio consume interfaz, SQLite implementa |

Go idiomático prevalece; arrays solo si longitud fija tiene significado. No forzar ejemplos artificiales.
