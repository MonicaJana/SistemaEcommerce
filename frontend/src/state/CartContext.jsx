import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';

// Clave versionada para distinguir el formato local del carrito en el navegador.
export const CART_STORAGE_KEY = 'surtisur.cart.v1';
const CartContext = createContext(null);

// Solo se restauran snapshots seguros para la vista; el backend será la autoridad al crear pedidos.
function readCart() {
  try {
    if (typeof window === 'undefined') return [];
    const stored = window.localStorage.getItem(CART_STORAGE_KEY);
    if (!stored) return [];
    const parsed = JSON.parse(stored);
    if (!Array.isArray(parsed)) return [];

    const items = [];
    for (const item of parsed) {
      if (!isValidItem(item)) continue;
      const existing = items.find((entry) => entry.productId === item.productId);
      if (existing) {
        const quantity = existing.quantity + item.quantity;
        if (Number.isSafeInteger(quantity) && Number.isSafeInteger(item.priceCents * quantity)) {
          existing.quantity = quantity;
          existing.name = item.name;
          existing.description = item.description;
          existing.priceCents = item.priceCents;
        }
      } else {
        items.push({ ...item });
      }
    }
    return hasSafeTotal(items) ? items : [];
  } catch {
    // localStorage puede estar bloqueado por el navegador o contener JSON corrupto.
    return [];
  }
}

function isValidItem(item) {
  return item !== null && typeof item === 'object' &&
    typeof item.productId === 'string' && item.productId.trim() !== '' &&
    typeof item.name === 'string' && item.name.trim() !== '' &&
    typeof item.description === 'string' &&
    Number.isSafeInteger(item.priceCents) && item.priceCents >= 0 &&
    Number.isSafeInteger(item.quantity) && item.quantity > 0 &&
    Number.isSafeInteger(item.priceCents * item.quantity);
}

function hasSafeTotal(items) {
  let total = 0;
  let units = 0;
  for (const item of items) {
    const subtotal = item.priceCents * item.quantity;
    if (!Number.isSafeInteger(subtotal) || !Number.isSafeInteger(total + subtotal) ||
      !Number.isSafeInteger(units + item.quantity)) return false;
    total += subtotal;
    units += item.quantity;
  }
  return true;
}

export function CartProvider({ children }) {
  const [items, setItems] = useState(readCart);
  const [availability, setAvailability] = useState(() => Object.fromEntries(
    items.map((item) => [item.productId, 'unverified']),
  ));

  // La escritura tolera navegadores privados o políticas que deshabilitan localStorage.
  useEffect(() => {
    try {
      window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify(items));
    } catch {
      // El carrito sigue disponible en memoria mientras esta aplicación permanezca abierta.
    }
  }, [items]);

  const addProduct = useCallback((product) => {
    if (!product || product.active !== true || !isValidItem({
      productId: product.id,
      name: product.name,
      description: product.description,
      priceCents: product.priceCents,
      quantity: 1,
    })) return false;

    setItems((current) => {
      const existing = current.find((item) => item.productId === product.id);
      const next = existing
        ? current.map((item) => item.productId === product.id
          ? { ...item, name: product.name, description: product.description, priceCents: product.priceCents, quantity: item.quantity + 1 }
          : item)
        : [...current, { productId: product.id, name: product.name, description: product.description, priceCents: product.priceCents, quantity: 1 }];
      return hasSafeTotal(next) && next.every(isValidItem) ? next : current;
    });
    setAvailability((current) => ({ ...current, [product.id]: 'available' }));
    return true;
  }, []);

  const increment = useCallback((productId) => {
    setItems((current) => {
      const next = current.map((item) => item.productId === productId
        ? { ...item, quantity: item.quantity + 1 }
        : item);
      return hasSafeTotal(next) && next.every(isValidItem) ? next : current;
    });
  }, []);

  const decrement = useCallback((productId) => {
    setItems((current) => current.map((item) => item.productId === productId && item.quantity > 1
      ? { ...item, quantity: item.quantity - 1 }
      : item));
  }, []);

  const remove = useCallback((productId) => {
    setItems((current) => current.filter((item) => item.productId !== productId));
    setAvailability((current) => {
      const next = { ...current };
      delete next[productId];
      return next;
    });
  }, []);

  const clear = useCallback(() => {
    setItems([]);
    setAvailability({});
  }, []);

  // Actualizar el snapshot visual cuando el catálogo o el carrito consulta los datos vigentes.
  const refreshProducts = useCallback((products) => {
    const currentProducts = new Map(products.map((product) => [product.id, product]));
    setItems((current) => {
      const updated = current.map((item) => {
        const product = currentProducts.get(item.productId);
        return product
          ? { ...item, name: product.name, description: product.description, priceCents: product.priceCents }
          : item;
      });
      return hasSafeTotal(updated) && updated.every(isValidItem) ? updated : current;
    });
    setAvailability((current) => {
      return Object.fromEntries(Object.keys(current).map((productId) => [
        productId,
        currentProducts.has(productId) ? 'available' : 'unavailable',
      ]));
    });
  }, []);

  const totals = useMemo(() => {
    const unitCount = items.reduce((sum, item) => sum + item.quantity, 0);
    const totalCents = items.reduce((sum, item) => sum + item.priceCents * item.quantity, 0);
    return { unitCount, totalCents };
  }, [items]);

  const value = useMemo(() => ({
    items,
    availability,
    unitCount: totals.unitCount,
    totalCents: totals.totalCents,
    addProduct,
    increment,
    decrement,
    remove,
    clear,
    refreshProducts,
  }), [items, availability, totals, addProduct, increment, decrement, remove, clear, refreshProducts]);

  return <CartContext.Provider value={value}>{children}</CartContext.Provider>;
}

export function useCart() {
  const cart = useContext(CartContext);
  if (!cart) throw new Error('useCart debe utilizarse dentro de CartProvider.');
  return cart;
}
