import { requestJSON } from './client.js';

// El CSRF solo vive en memoria; la cookie de sesión permanece HttpOnly en el navegador.
let csrfToken = '';
export function setAdminCSRFToken(token) { csrfToken = typeof token === 'string' ? token : ''; }
export function clearAdminCSRFToken() { csrfToken = ''; }

function mutate(path, method, body) {
  return requestJSON(path, {
    method,
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken },
    body: JSON.stringify(body),
  });
}

export async function login(username, password) {
  const result = await mutate('/admin/auth/login', 'POST', { username, password });
  setAdminCSRFToken(result.csrfToken);
  return result.admin;
}

export async function currentSession() {
  const session = await requestJSON('/admin/auth/session');
  setAdminCSRFToken(session.csrfToken);
  return session;
}

export async function logout() {
  try { return await mutate('/admin/auth/logout', 'POST', {}); }
  finally { clearAdminCSRFToken(); }
}

export async function listAdminProducts({ signal } = {}) {
  const all = [];
  const pageSize = 200;
  for (let page = 1; ; page += 1) {
    const batch = await requestJSON(`/admin/products?page=${page}&pageSize=${pageSize}`, { signal });
    if (!Array.isArray(batch) || !batch.every(isProduct)) throw new Error('Respuesta de productos inválida.');
    all.push(...batch);
    if (batch.length < pageSize) return all;
  }
}

export function createProduct(input) { return mutate('/admin/products', 'POST', input); }
export function updateProduct(id, input) { return mutate(`/admin/products/${encodeURIComponent(id)}`, 'PATCH', input); }
export function setProductActive(id, active) { return mutate(`/admin/products/${encodeURIComponent(id)}`, 'PATCH', { active }); }
export async function getInventory(id) {
  const result = await requestJSON(`/admin/inventory/${encodeURIComponent(id)}`);
  if (!isInventory(result) || result.productId !== id) throw new Error('Respuesta de inventario inválida.');
  return result;
}
export async function adjustInventory(id, delta) {
  const result = await mutate(`/admin/inventory/${encodeURIComponent(id)}`, 'PATCH', { delta });
  if (!isInventory(result) || result.productId !== id) throw new Error('Respuesta de inventario inválida.');
  return result;
}

function isProduct(value) {
  return value && typeof value.id === 'string' && typeof value.name === 'string' &&
    typeof value.description === 'string' && Number.isSafeInteger(value.priceCents) &&
    typeof value.active === 'boolean';
}

function isInventory(value) {
  return value && typeof value.productId === 'string' && Number.isSafeInteger(value.stock) && value.stock >= 0;
}
