import { requestJSON } from './client.js';

const pageSize = 200;

// La API pública filtra los productos activos; reunimos sus páginas y validamos el contrato.
export async function listProducts({ signal } = {}) {
  const products = [];
  const seenIDs = new Set();
  let page = 1;

  while (true) {
    const batch = await requestJSON(`/products?page=${page}&pageSize=${pageSize}`, { signal });
    if (!Array.isArray(batch) || !batch.every(isProduct)) {
      throw new Error('La respuesta del catálogo no tiene el formato esperado.');
    }

    for (const product of batch) {
      if (seenIDs.has(product.id)) {
        throw new Error('La API repitió un producto entre páginas del catálogo.');
      }
      seenIDs.add(product.id);
      products.push(product);
    }

    if (batch.length < pageSize) break;
    page += 1;
    if (!Number.isSafeInteger(page)) {
      throw new Error('El catálogo excedió el rango de páginas admitido.');
    }
  }

  return products.filter((product) => product.active);
}

function isProduct(product) {
  return (
    product !== null &&
    typeof product === 'object' &&
    typeof product.id === 'string' &&
    product.id.length > 0 &&
    typeof product.name === 'string' &&
    product.name.trim().length > 0 &&
    typeof product.description === 'string' &&
    Number.isSafeInteger(product.priceCents) &&
    product.priceCents >= 0 &&
    typeof product.active === 'boolean'
  );
}
