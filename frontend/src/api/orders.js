import { requestJSON } from './client.js';

// El contrato de POST /orders acepta líneas, datos del cliente y el retiro pickup.
// El frontend no envía precios ni totales: la API los reconstruye con sus datos actuales.
export async function createOrder({ items, customer }) {
  const body = {
    items: items.map(({ productId, quantity }) => ({ productId, quantity })),
    customer: {
      name: customer.name,
      phone: customer.phone,
      ...(customer.email ? { email: customer.email } : {}),
    },
    delivery: { method: 'pickup' },
  };
  const order = await requestJSON('/orders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });

  if (!isCreatedOrder(order)) {
    throw new Error('La respuesta del pedido no tiene el formato esperado.');
  }
  return order;
}

function isCreatedOrder(order) {
  return order !== null && typeof order === 'object' &&
    typeof order.id === 'string' && order.id.trim() !== '' &&
    typeof order.status === 'string' &&
    Number.isSafeInteger(order.totalCents) && order.totalCents >= 0;
}
