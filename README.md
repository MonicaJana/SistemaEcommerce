# SistemaEcommerce

## Presentación del proyecto

| Dato | Información |
|---|---|
| **Nombre del proyecto** | SistemaEcommerce |
| **Papelería** | surtiSur |
| **Desarrolladora** | Monica Jaña |
| **Fecha** | 12 de diciembre de 2026 |
| **Asignatura** | Programación Orientada a Objetos (POO) |

## Descripción

SistemaEcommerce es una aplicación web académica desarrollada para gestionar las operaciones principales de la papelería surtiSur. Permite consultar el catálogo, mantener un carrito de compras, administrar productos e inventario, gestionar pedidos de clientes y consultar las ventas desde un panel administrativo.

## Objetivo general

Facilitar y organizar la gestión de la papelería surtiSur mediante una aplicación web que centraliza la administración de productos, el control del inventario, los pedidos y las ventas, reduciendo la gestión manual y mejorando el control de las operaciones del negocio.

## Principales funcionalidades

- **Catálogo de productos:** consulta productos activos, sus descripciones y precios.
- **Carrito de compras:** agrega productos, modifica cantidades, elimina artículos y consulta el total estimado de la compra. El carrito se mantiene en el navegador.
- **Gestión de pedidos:** registra pedidos anónimos con retiro en el establecimiento. El backend valida la disponibilidad y consulta los precios vigentes antes de confirmar el pedido.
- **Administración de productos:** permite crear y editar productos, además de activarlos o desactivarlos.
- **Control de inventario:** permite consultar existencias y aplicar ajustes de stock.
- **Autenticación administrativa:** permite iniciar y cerrar sesión para acceder al panel protegido.
- **Gestión administrativa de pedidos:** permite consultar pedidos y sus detalles, y completar o cancelar pedidos pendientes.
- **Consulta de ventas:** permite revisar las ventas persistidas que se generan al completar pedidos.

## Tecnologías utilizadas

- **Backend:** Go 1.27.4.
- **Base de datos:** SQLite mediante `modernc.org/sqlite`.
- **Frontend:** React 19.3 y JavaScript/JSX.
- **Herramientas de desarrollo y compilación:** Vite 8.4.1.
- **Estilos:** Bootstrap 5.3.9 y CSS personalizado.
- **Comunicación:** API REST JSON y Fetch API nativa.

## Alcance de la primera versión

El sistema está orientado a pedidos con retiro local. No incluye pagos, cuentas de compradores, carrito persistente en el backend, reservas, entrega a domicilio, seguimiento público de pedidos, devoluciones ni reembolsos.

## Ejecución, configuración y pruebas

Consulta [backend/README.md](backend/README.md) y [frontend/README.md](frontend/README.md) para las instrucciones de configuración, ejecución y pruebas de cada parte del monorepo. Las decisiones técnicas están registradas en [docs/decisiones-tecnicas.md](docs/decisiones-tecnicas.md).
