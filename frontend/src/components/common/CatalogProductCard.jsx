import { useState } from 'react';
import { useCart } from '../../state/CartContext.jsx';

const currency = new Intl.NumberFormat('es-EC', {
  style: 'currency',
  currency: 'USD',
});

// La tarjeta muestra únicamente nombre, descripción y precio recibidos del backend.
export default function CatalogProductCard({ product, index }) {
  const accent = `product-card__art--${(index % 3) + 1}`;
  const { addProduct } = useCart();
  const [confirmation, setConfirmation] = useState('');

  function handleAdd() {
    setConfirmation(addProduct(product) ? `${product.name} se agregó al carrito.` : 'No se pudo agregar este producto.');
  }

  return (
    <article className="product-card" aria-labelledby={`product-${product.id}`}>
      <div className={`product-card__art ${accent}`} aria-hidden="true">
        <span className="product-card__paper">{product.name.slice(0, 1).toLocaleUpperCase('es')}</span>
        <span className="product-card__art-line" />
        <span className="product-card__art-dot" />
      </div>
      <div className="product-card__body">
        <h2 className="product-card__name" id={`product-${product.id}`}>{product.name}</h2>
        <p className="product-card__description">{product.description || ' '}</p>
        <p className="product-card__price">{currency.format(product.priceCents / 100)}</p>
        <button className="product-card__add" type="button" onClick={handleAdd} aria-label={`Agregar ${product.name} al carrito`}>
          Agregar al carrito <span aria-hidden="true">＋</span>
        </button>
        <p className="product-card__confirmation" role="status" aria-live="polite">{confirmation}</p>
      </div>
    </article>
  );
}
