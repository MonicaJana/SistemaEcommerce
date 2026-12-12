import { useEffect, useState } from 'react';
import { listProducts } from '../api/products.js';
import { useCart } from '../state/CartContext.jsx';

const currency = new Intl.NumberFormat('es-EC', {
  style: 'currency',
  currency: 'USD',
});

function formatMoney(cents) {
  // Los cálculos usan centavos enteros; la conversión ocurre solo al dar formato para pantalla.
  return currency.format(cents / 100);
}

export default function CartPage() {
  const { items, availability, unitCount, totalCents, increment, decrement, remove, refreshProducts } = useCart();
  const [verification, setVerification] = useState('loading');

  useEffect(() => {
    const controller = new AbortController();
    let current = true;

    listProducts({ signal: controller.signal })
      .then((products) => {
        if (!current) return;
        refreshProducts(products);
        setVerification('complete');
      })
      .catch((error) => {
        if (!current || error.name === 'AbortError') return;
        setVerification('failed');
      });

    return () => {
      current = false;
      controller.abort();
    };
  }, [refreshProducts]);

  return (
    <section className="cart-page" aria-labelledby="cart-title">
      <div className="container">
        <nav className="catalog-breadcrumb" aria-label="Ruta de navegación">
          <a href="/">Inicio</a><span aria-hidden="true">/</span><a href="/catalogo">Catálogo</a><span aria-hidden="true">/</span><span aria-current="page">Carrito</span>
        </nav>
        <header className="cart-heading">
          <p className="eyebrow"><span className="eyebrow__dot" /> surtiSur</p>
          <h1 id="cart-title">Tu carrito</h1>
          <p>Revisa los productos que elegiste.</p>
        </header>

        {items.length === 0 ? (
          <div className="cart-empty" role="status">
            <span className="catalog-state__symbol" aria-hidden="true">＋</span>
            <h2>Tu carrito está vacío</h2>
            <p>Todavía no agregaste productos. Explora el catálogo para encontrar lo que necesitas.</p>
            <a className="button-primary" href="/catalogo">Volver al catálogo <span aria-hidden="true">↗</span></a>
          </div>
        ) : (
          <>
            <div className="cart-verification" role="status" aria-live="polite">
              {verification === 'loading' && 'Verificando disponibilidad y precios actuales…'}
              {verification === 'failed' && 'No pudimos verificar los datos actuales. Los precios guardados son solo una referencia visual.'}
            </div>
            <div className="cart-layout">
              <div className="cart-items" aria-label="Productos en el carrito">
                {items.map((item) => {
                  const productStatus = availability[item.productId] ?? 'unverified';
                  const subtotal = item.priceCents * item.quantity;
                  return (
                    <article className={`cart-item${productStatus === 'unavailable' ? ' cart-item--unavailable' : ''}`} key={item.productId}>
                      <div className="cart-item__details">
                        <h2>{item.name}</h2>
                        {item.description && <p>{item.description}</p>}
                        <p className="cart-item__unit-price">{formatMoney(item.priceCents)} <span>por unidad</span></p>
                        {productStatus === 'unavailable' && <p className="cart-item__availability">Este producto ya no está disponible. Puedes quitarlo del carrito.</p>}
                        {productStatus === 'unverified' && verification === 'failed' && <p className="cart-item__availability">Disponibilidad sin verificar.</p>}
                        {item.stockWarning && <p className="cart-item__availability">En el último intento solicitaste {item.stockWarning.requested}; el inventario reportó {item.stockWarning.available} disponibles. Ajusta la cantidad antes de confirmar.</p>}
                      </div>
                      <div className="cart-item__actions">
                        <div className="quantity-control" aria-label={`Cantidad de ${item.name}`}>
                          <button type="button" aria-label={`Disminuir ${item.name}`} onClick={() => decrement(item.productId)} disabled={item.quantity <= 1 || productStatus === 'unavailable'}>−</button>
                          <span aria-live="polite">{item.quantity}</span>
                          <button type="button" aria-label={`Aumentar ${item.name}`} onClick={() => increment(item.productId)} disabled={productStatus === 'unavailable'}>＋</button>
                        </div>
                        <p className="cart-item__subtotal"><span>Subtotal</span>{formatMoney(subtotal)}</p>
                        <button className="cart-item__remove" type="button" onClick={() => remove(item.productId)}>Quitar</button>
                      </div>
                    </article>
                  );
                })}
              </div>

              <aside className="cart-summary" aria-labelledby="cart-summary-title">
                <h2 id="cart-summary-title">Resumen</h2>
                <p><span>Unidades</span><strong>{unitCount}</strong></p>
                <p className="cart-summary__total"><span>Total referencial</span><strong>{formatMoney(totalCents)}</strong></p>
                <small>El backend volverá a consultar disponibilidad y precios al crear el pedido.</small>
                <a className="cart-summary__continue" href="/catalogo">Seguir explorando</a>
                <a className="cart-summary__checkout" href="/checkout">Continuar con el pedido <span aria-hidden="true">↗</span></a>
              </aside>
            </div>
          </>
        )}
      </div>
    </section>
  );
}
